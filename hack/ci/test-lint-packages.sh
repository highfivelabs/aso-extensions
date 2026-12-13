#!/usr/bin/env bash
# Copyright 2026 High Five Labs
# SPDX-License-Identifier: Apache-2.0
#
# Unit tests for hack/ci/lint-packages.sh. Needs no upstream checkout.
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "${REPO_ROOT}"

expect_pkgs() {
  local name="$1" want="$2" input="$3" got
  got="$(hack/ci/lint-packages.sh --files <<<"${input}")"
  if [[ "${got}" != "${want}" ]]; then
    echo "FAIL: ${name}: got '${got}', want '${want}'" >&2
    exit 1
  fi
  echo "ok: ${name}"
}

expect_pkgs "PR #172 changed files" \
  "./cmd/fakearm ./pkg/fakecloud/arm" \
  $'cmd/fakearm/main.go\ndocs/fake-cloud.md\ndocs/immutable-fields.md\npkg/fakecloud/arm/computed.go\npkg/fakecloud/arm/refuse.go\npkg/fakecloud/arm/refuse_test.go\ntests/immutable/run.sh'

expect_pkgs "non-Go files only" \
  "" \
  $'.github/workflows/hfl-ci.yml\nhack/ci/lint-packages.sh\nTaskfile.yml\nREADME.md'

expect_pkgs "nested Go modules ignored" \
  "" \
  $'hack/coverage/main.go\nhack/upstream-yaml/main.go\nhack/upstream-yaml/pins/pins.go'

expect_pkgs "underscore and third_party paths ignored" \
  "" \
  $'generator/_extensions/authorization/customizations/access_review_extensions.go\nthird_party/azure-service-operator/v2/main.go'

expect_pkgs "deleted package directory ignored" \
  "./pkg/slot" \
  $'pkg/nonexistent/foo.go\npkg/slot/deleted_file.go'

expect_pkgs "single generated ARM package" \
  "./apis/arm/authorization/v20201001" \
  $'apis/arm/authorization/v20201001/role_assignment_types.go'

expect_pkgs "root-module hack and operator fixture packages" \
  "./hack/autolabel ./tests/operator/fixtures" \
  $'hack/autolabel/main.go\ntests/operator/fixtures/main.go'

expect_pkgs "golangci config only validates config on a small package" \
  "./pkg/util/set" \
  $'.golangci.yml'

expect_pkgs "golangci config plus Go package lints the Go package" \
  "./pkg/slot" \
  $'.golangci.yml\npkg/slot/slot.go'

# git diff mode against HEAD (empty diff -> empty output).
got="$(hack/ci/lint-packages.sh HEAD HEAD)"
if [[ -n "${got}" ]]; then
  echo "FAIL: empty git diff: got '${got}', want ''" >&2
  exit 1
fi
echo "ok: empty git diff"

echo "all lint-packages tests passed"
