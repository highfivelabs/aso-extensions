#!/usr/bin/env bash
# Copyright 2026 High Five Labs
# SPDX-License-Identifier: Apache-2.0
#
# Root-module Go packages a pull request or a push changes, for golangci-lint
# (HFL-1247, HFL-1315).
#
#   hack/ci/lint-packages.sh BASE HEAD   packages touched by git diff BASE...HEAD
#   hack/ci/lint-packages.sh --files     packages for repo-relative paths on stdin
#
# Prints space-separated package paths (for example "./cmd/fakearm
# ./pkg/fakecloud/arm") on one line, or nothing when no root-module Go package
# needs linting.
#
# Why changed packages only (without reverse importers):
# - krm-ci invokes golangci-lint with --new-from-merge-base (the pull request's
#   base, or the push's before), which filters reported diagnostics to lines
#   changed in the diff while golangci-lint still loads each target package's
#   transitive imports for full type checking.
# - Including reverse importers (such as test/e2e or pkg/controllers, which
#   import all generated apis/arm packages) pulls ~222 MB of generated Go code
#   back into every pkg/ pull request and exceeds the 30-minute lint job limit.
# - Full-module compilation and vetting (task build, go vet ./...) catch
#   cross-package breaks in importers; lint-weekly.yml lints ./... in full.
#
# Why not packages with generated files only: .golangci.yml drops every
# finding in a generated file (exclusions.generated), so such a package can
# report none, and loading them takes the time: 828 changed packages outran the
# 25-minute limit, and 39 of them have a hand-written file.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "${ROOT}"

# in_nested_module DIR: succeeds when DIR or an ancestor below ROOT has go.mod.
in_nested_module() {
  local cur="$1"
  while [[ "${cur}" != "." && -n "${cur}" ]]; do
    if [[ -f "${cur}/go.mod" ]]; then
      return 0
    fi
    if [[ "${cur}" == */* ]]; then
      cur="${cur%/*}"
    else
      cur="."
    fi
  done
  return 1
}

# has_go_files DIR: succeeds when DIR exists and contains at least one .go file.
has_go_files() {
  local dir="$1" f
  [[ -d "${dir}" ]] || return 1
  for f in "${dir}"/*.go; do
    if [[ -f "${f}" ]]; then
      return 0
    fi
  done
  return 1
}

# has_handwritten_go DIR: succeeds unless every .go file in DIR, tests too, has
# Go's standard line for generated code before its package clause. That is
# narrower than what golangci-lint leaves out with generated: lax ("code
# generated" or "do not edit" in any comment there), so a file it would report
# on always counts as hand-written here, and so does any other wording. If awk
# fails, the package is linted.
has_handwritten_go() {
  local open
  open="$(awk '
    FNR == 1 { if (open != "") exit; open = FILENAME }
    /^\/\/ Code generated .* DO NOT EDIT\.\r?$/ { open = ""; nextfile }
    /^package / { exit }
    END { if (open != "") print open }
  ' "$1"/*.go)" || return 0
  [[ -n "${open}" ]]
}

select_packages() {
  local p d config_changed=0 raw="" pkgs=""
  while IFS= read -r p; do
    [[ -n "${p}" ]] || continue
    case "${p}" in
      .golangci.yml|.golangci.yaml)
        config_changed=1
        continue
        ;;
      *.go) ;;
      *) continue ;;
    esac
    # Match Go's ./... traversal: skip third_party and dot/underscore segments
    # (such as generator/_extensions templates).
    case "${p}" in
      third_party/*|.*|*/.*|_*|*/_*) continue ;;
    esac
    if [[ "${p}" == */* ]]; then
      d="${p%/*}"
    else
      d="."
    fi
    has_go_files "${d}" || continue
    if [[ "${d}" != "." ]] && in_nested_module "${d}"; then
      continue
    fi
    if [[ "${d}" == "." ]]; then
      raw="${raw}."$'\n'
    else
      raw="${raw}./${d}"$'\n'
    fi
  done

  if [[ -n "${raw}" ]]; then
    pkgs="$(printf '%s' "${raw}" | sort -u | while IFS= read -r p; do
      if has_handwritten_go "${p}"; then printf '%s\n' "${p}"; fi
    done | paste -sd' ' -)"
  fi
  if [[ -z "${pkgs}" && "${config_changed}" == 1 ]] && has_go_files "pkg/util/set"; then
    # A PR that edits .golangci.yml and nothing to lint still validates that
    # the config parses.
    pkgs="./pkg/util/set"
  fi

  if [[ -n "${pkgs}" ]]; then
    printf '%s\n' "${pkgs}"
  fi
}

case "${1:-}" in
  --files)
    select_packages
    ;;
  *)
    if [[ $# -ne 2 ]]; then
      echo "usage: hack/ci/lint-packages.sh BASE HEAD | --files" >&2
      exit 2
    fi
    files="$(git diff --name-only --no-renames "$1...$2")"
    select_packages <<<"${files}"
    ;;
esac
