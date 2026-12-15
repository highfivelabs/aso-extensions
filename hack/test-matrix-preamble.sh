#!/usr/bin/env bash
# Copyright 2026 High Five Labs
# SPDX-License-Identifier: Apache-2.0
#
# Runs the live path's preamble of tests/immutable/matrix.sh (BND-512): the
# checks before anything is built, with kind, docker and kubectl replaced by
# stubs that stop the script. Needs no Azure, cluster or credentials. The
# script must reach the stub (so the preamble passed), and must say why when
# it refuses; it must never end silently.
set -o errexit -o nounset -o pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
dir="$(mktemp -d)"
trap 'rm -rf "${dir}"' EXIT
mkdir "${dir}/bin"
for t in kind docker kubectl; do
  printf '#!/bin/sh\necho "STUB-%s $*"\nexit 97\n' "${t}" >"${dir}/bin/${t}"
  chmod +x "${dir}/bin/${t}"
done

run() { # run <env assignments...>; sets out and rc
  rc=0
  out="$(env -i PATH="${dir}/bin:${PATH}" HOME="${dir}" OUT="${dir}/out" "$@" tests/immutable/matrix.sh 2>&1)" || rc=$?
}
fail() { echo "FAIL: $*" >&2; echo "${out}" >&2; exit 1; }

live=(MATRIX_MODE=live MATRIX_GROUP=rg-hfl-live-aso ASO_EXT_LIVE=create-real-azure-resources
  GITHUB_ACTIONS=true GITHUB_REF=refs/heads/main AZURE_TENANT_ID=t AZURE_CLIENT_ID=c AZURE_SUBSCRIPTION_ID=s
  ONLY=VirtualNetwork)

# The workflow's environment passes the preamble and reaches the first kind call.
run "${live[@]}"
[[ "${out}" == *"STUB-kind"* ]] || fail "live preamble did not reach the cluster step (exit ${rc})"
[[ "${out}" == *"matrix: guard ok"* ]] || fail "guard did not report"

# Each refusal names itself, and none is silent.
for bad in GITHUB_REF=refs/heads/x ASO_EXT_LIVE=no MATRIX_GROUP=other AZURE_CLIENT_SECRET=x AZURE_TENANT_ID=; do
  run "${live[@]}" "${bad}"
  [[ "${rc}" != 0 ]] || fail "${bad}: expected a refusal"
  [[ "${out}" == *matrix:* ]] || fail "${bad}: refused without a message (exit ${rc})"
  [[ "${out}" != *STUB-* ]] || fail "${bad}: went past the preamble"
done

# A failing command under errexit is named.
run MATRIX_MODE=bogus
[[ "${rc}" == 2 && "${out}" == *"fake or live"* ]] || fail "bad mode"

echo "ok: matrix.sh live preamble"
