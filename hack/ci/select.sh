#!/usr/bin/env bash
# Copyright 2026 High Five Labs
# SPDX-License-Identifier: Apache-2.0
#
# What a pull request must run, from the paths it changes (decided
# 2026-11-10: the whole suite nightly, otherwise only what changed).
#
#   hack/ci/select.sh plan BASE HEAD   the plan for git diff BASE...HEAD
#   hack/ci/select.sh plan-files       the plan for the paths on stdin
#   hack/ci/select.sh run GROUP...     check:static, build, the groups' tests
#   hack/ci/select.sh full             task check
#   hack/ci/select.sh tests GROUP...   the groups' test/e2e tests
#
# run and full do one shard's part when krm-ci splits the test job (its
# test_shards; KRM_SHARD of KRM_SHARDS, HFL-1800): every shard tests its
# share of the packages (krm-ci's ci/krm/shard.sh: each package in exactly
# one shard), shard 1 also does everything that is not a package's tests,
# and the last shard always has test/e2e.
#
# The plan, as GITHUB_OUTPUT lines:
#   mode=none    docs only: nothing heavy runs
#   mode=groups  check:static, build and the tests of the groups only
#   mode=full    task check
#   groups=...   the groups (mode=groups)
#   e2e=true     task operator-e2e runs too
#
# Each path is one of:
#   docs      *.md, docs/, LICENSE, NOTICE; UPSTREAM.md unless a row
#             with a commit (the pin) changed
#   group G   apis/arm/G/ and generator/azure-arm/G.yaml (group arm-G:
#             ./apis/arm/G/... and the test/e2e tests in files that import
#             it), and the conformance test of G's kinds; apis/G/ and pkg/reconcilers/G/ (group G, the same way);
#             test/e2e/F_test.go with tests (group e2e:F: that file's
#             tests); pkg/fakecloud/ (group fakecloud: its own tests and the
#             conformance test, of every kind when no service changed);
#             hack/coverage/ (group coverage)
#   adjacent  what a kind's pull request also touches and check:static or
#             the operator e2e covers: config/crds/, generator/reports/,
#             pkg/controllers/arm_resources_gen.go, tests/operator/; and
#             .github/ (the lint job checks the workflows; hack/ci/ stays
#             full: its tool pins and test settings act only while the
#             tests run)
#   full      everything else: go.mod, patches/, the pin, upstream.yaml,
#             cmd/, pkg/ (the rest), generator/ (the rest), hack/ (the
#             rest), a test/e2e file without tests (the harness),
#             Taskfile.yml, taskfiles/, config/ (the rest)
# A pull request is full if any path is; else groups if any path is a
# group or adjacent; else none. The nightly run (nightly.yml) runs
# everything on main, which catches what a group's tests miss.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"
MODULE="$(sed -n "s/^module //p" go.mod)"

# classify PATH: prints "docs", "adjacent", "full" or "group G".
classify() {
  local p="$1" g
  case "$p" in
    # UPSTREAM.md holds the pin (a table row with a commit) and prose that
    # a kind's pull request updates; only a changed pin row is full.
    UPSTREAM.md) if [[ "${PIN_CHANGED:-1}" == 1 ]]; then echo full; else echo docs; fi ;;
    *.md|docs/*|LICENSE|NOTICE) echo docs ;;
    apis/arm/*/*)
      g="${p#apis/arm/}"; echo "group arm-${g%%/*}" ;;
    generator/azure-arm/*.yaml)
      g="${p#generator/azure-arm/}"; echo "group arm-${g%.yaml}" ;;
    apis/*/*)
      g="${p#apis/}"; echo "group ${g%%/*}" ;;
    pkg/reconcilers/*/*)
      g="${p#pkg/reconcilers/}"; echo "group ${g%%/*}" ;;
    test/e2e/*_test.go)
      if [[ -f "$p" ]] && grep -q '^func Test' "$p"; then
        g="${p#test/e2e/}"; echo "group e2e:${g%_test.go}"
      else
        echo full
      fi ;;
    pkg/fakecloud/*) echo "group fakecloud" ;;
    hack/coverage/*) echo "group coverage" ;;
    config/crds/*|generator/reports/*|pkg/controllers/arm_resources_gen.go|tests/operator/*) echo adjacent ;;
    .github/*) echo adjacent ;;
    *) echo full ;;
  esac
}

# pkgs GROUP: the group's Go packages (tested whole).
pkgs() {
  local d
  case "$1" in
    e2e:*) ;;
    fakecloud) echo ./pkg/fakecloud/... ;;
    coverage) echo ./hack/coverage/... ;;
    arm-*) [[ -d "apis/arm/${1#arm-}" ]] && echo "./apis/arm/${1#arm-}/..." ;;
    *) for d in "apis/$1" "pkg/reconcilers/$1"; do [[ -d "$d" ]] && echo "./$d/..."; done ;;
  esac
  return 0
}

# e2e_tests GROUP: the group's test/e2e tests (names, one a line).
e2e_tests() {
  local files
  case "$1" in
    e2e:*) files="test/e2e/${1#e2e:}_test.go" ;;
    fakecloud|coverage) return 0 ;;
    arm-*) files="$(grep -lF "\"$MODULE/apis/arm/${1#arm-}/" test/e2e/*_test.go 2>/dev/null || true)" ;;
    *) files="$(grep -lE "\"$MODULE/(apis|pkg/reconcilers)/$1[/\"]" test/e2e/*_test.go 2>/dev/null || true)" ;;
  esac
  [[ -n "$files" ]] || return 0
  # shellcheck disable=SC2086
  sed -nE 's/^func (Test[A-Za-z0-9_]*)\(t \*testing\.T\).*/\1/p' $files
}

plan() {
  local p c mode=none groups="" full="" lines=""
  while IFS= read -r p; do
    [[ -n "$p" ]] || continue
    c="$(classify "$p")"
    lines="$lines$c	$p
"
    case "$c" in
      full) full=1 ;;
      group*) groups="$groups ${c#group }"; [[ "$mode" == none ]] && mode=groups ;;
      adjacent) [[ "$mode" == none ]] && mode=groups ;;
    esac
  done
  [[ -n "$full" ]] && mode=full
  groups="$(echo "$groups" | tr ' ' '\n' | sed '/^$/d' | sort -u | tr '\n' ' ' | sed 's/ $//')"
  [[ "$mode" == groups ]] || groups=""
  local e2e=false
  [[ "$mode" == none ]] || e2e=true
  echo "mode=$mode"
  echo "groups=$groups"
  echo "e2e=$e2e"
  {
    echo "### What this pull request runs: $mode${groups:+ ($groups)}"
    echo
    echo "| Class | Paths | Example |"
    echo "| --- | --- | --- |"
    printf '%s' "$lines" | awk -F'\t' 'NF == 2 { n[$1]++; if (!($1 in ex)) ex[$1] = $2 } END { for (c in n) printf "| %s | %d | `%s` |\n", c, n[c], ex[c] }' | sort
  } >&2
}

sharded() { [[ "${KRM_SHARDS:-1}" != 1 ]]; }
first() { ! sharded || [[ "${KRM_SHARD:?}" == 1 ]]; }
last() { ! sharded || [[ "${KRM_SHARD:?}" == "$KRM_SHARDS" ]]; }

# share PATTERN...: this shard's packages of the patterns, those with tests.
share() { "${KRM_CI_DIR:?}/ci/krm/shard.sh" "$@"; }

run_full() {
  if ! sharded; then task check; return; fi
  local mine
  # test/e2e, about 23 minutes and by far the slowest package, goes to the
  # last shard whatever its place in the list, so that it never lands on
  # shard 1 beside the static checks and the build.
  mine="$(share ./... | sed "\\|^$MODULE/test/e2e\$|d" | xargs)"
  if last; then mine="$mine $MODULE/test/e2e"; fi
  # The module has far more packages with tests than there are shards.
  [[ -n "$mine" ]] || { echo "select.sh full: shard ${KRM_SHARD} of ${KRM_SHARDS} has no packages" >&2; exit 1; }
  if first; then task check:untested; fi
  echo "select.sh: shard ${KRM_SHARD} of ${KRM_SHARDS} tests $(wc -w <<<"$mine" | xargs) packages"
  task test PKGS="$mine"
}

run_groups() {
  [[ $# -gt 0 ]] || echo "select.sh run: no groups; running check:static and build only"
  local g units="" tests=""
  for g in "$@"; do
    units="$units $(pkgs "$g" | tr '\n' ' ')"
    tests="$tests $(e2e_tests "$g" | tr '\n' ' ')"
  done
  # A service's kinds, and a change to the fake they all run against, also
  # get the conformance test: of the services named, or else of every kind.
  local services="" conformance=""
  for g in "$@"; do
    case "$g" in
      arm-*) services="$services${services:+,}${g#arm-}"; conformance=1 ;;
      fakecloud) conformance=1 ;;
    esac
  done
  if [[ -n "$conformance" ]]; then
    # Asked for by its own file, it runs whole.
    if [[ " $* " == *" e2e:arm_conformance "* ]]; then services=""; fi
    tests="$tests TestGeneratedKindsConformance"
  fi
  units="$(echo "$units" | xargs)"
  tests="$(echo "$tests" | tr ' ' '\n' | sed '/^$/d' | sort -u | paste -sd'|' -)"
  if first; then
    task check:static
    task build
  fi
  # hack/coverage is a module of its own: go can't test it beside the
  # root module's packages, and share can't list it.
  local cov=" ./hack/coverage/... "
  if [[ " $units " == *"$cov"* ]]; then
    units=" $units "
    units="$(echo "${units//"$cov"/ }" | xargs)"
    if first; then task test:pkgs PKGS=./hack/coverage/...; fi
  fi
  if sharded; then
    # shellcheck disable=SC2086
    if [[ -n "$units" ]]; then units="$(share $units | xargs)"; fi
    if ! last; then tests=""; fi
  fi
  if [[ -n "$units" ]]; then
    echo "select.sh: the packages of $*: $units"
    task test:pkgs PKGS="$units"
  fi
  if [[ -n "$tests" ]]; then
    echo "select.sh: the end-to-end tests of $*: $tests"
    ASO_EXT_CONFORMANCE_SERVICES="$services" task test:pkgs PKGS=./test/e2e RUN="^($tests)\$"
  fi
}

case "${1:-}" in
  plan)
    [[ $# -eq 3 ]] || { echo "usage: hack/ci/select.sh plan BASE HEAD" >&2; exit 2; }
    # A diff that fails must fail the plan, never read as "nothing changed".
    files="$(git diff --name-only --no-renames "$2...$3")"
    pin="$(git diff "$2...$3" -- UPSTREAM.md)"
    PIN_CHANGED=0
    if grep -qE '^[-+][|].*[0-9a-f]{40}' <<<"$pin"; then PIN_CHANGED=1; fi
    PIN_CHANGED="$PIN_CHANGED" plan <<<"$files" ;;
  plan-files) plan ;;
  run) shift; run_groups "$@" ;;
  full) run_full ;;
  tests) shift; for g in "$@"; do e2e_tests "$g"; done ;;
  *) echo "usage: hack/ci/select.sh plan BASE HEAD | plan-files | run GROUP... | full | tests GROUP..." >&2; exit 2 ;;
esac
