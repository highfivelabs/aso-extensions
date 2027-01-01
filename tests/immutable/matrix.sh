#!/usr/bin/env bash
# Copyright 2026 High Five Labs
# SPDX-License-Identifier: Apache-2.0
#
# The ASO mutation matrix (BND-502, docs/mutation-matrix.md): for each kind,
# an in-place change, a change to a property Azure fixes at creation where
# there is one, and a change of name, made to stock Azure Service Operator on
# kind. Each case records admission, conditions, the value Resource Manager
# holds, and the same after the change is changed back.
#
#   tests/immutable/matrix.sh        against the fake cloud (the dry run of
#                                    a live run; nothing reaches Azure)
#   MATRIX_MODE=live ... matrix.sh   against real Azure; a person starts it,
#                                    on an offload VM of the live-test
#                                    identity (docs/live-runs.md). Follow it
#                                    with `arm.py sweep`, whatever it returned
#
# Both modes give ASO its federated token the same way, as a Secret this
# script refreshes: the VM's Google ID token live, a ServiceAccount token fake.
#
# ONLY="VirtualNetwork StorageAccount" runs some kinds, OUT=<dir> writes the
# results there, KEEP=1 leaves the cluster up (fake only). Needs docker,
# kind, kubectl, helm, curl and python3; the fake mode also go, ko and
# third_party/ (hack/upstream.sh).
set -o errexit -o nounset -o pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "${ROOT}"
export GOTOOLCHAIN=local
export MATRIX_MODE="${MATRIX_MODE:-fake}"
CLUSTER="${CLUSTER:-aso-matrix}"
NODE_IMAGE="${NODE_IMAGE:-kindest/node:v1.37.0}"
# A live run hands these a signed-in cluster, so each is pinned by its sha256.
ASO_VERSION=2.22.0
ASO_SHA256=21d57e8b5fdd42b56a242b774bbdaea83101d0d0dc50962ece6e2607050a56d4
CERT_MANAGER_VERSION=v1.18.2
CERT_MANAGER_SHA256=0546b64bc806237885ccc80e345bce1585eb2ec2f476a7af593f030abdb3a16f
KEEP="${KEEP:-0}"
export MATRIX_ASO_NAMESPACE=azureserviceoperator-system
ASO_NS="${MATRIX_ASO_NAMESPACE}"
OUT="${OUT:-${ROOT}/offload-artifacts/matrix}"
RUN_ID="${RUN_ID:-$(od -An -N3 -tx1 /dev/urandom | tr -d ' \n')}"
ARM_PY=tests/immutable/arm.py

case "${MATRIX_MODE}" in
  fake)
    export AZURE_TENANT_ID=00000000-0000-0000-0000-00000000000a
    export AZURE_CLIENT_ID=00000000-0000-0000-0000-0000000000c1
    export AZURE_SUBSCRIPTION_ID=00000000-0000-0000-0000-0000000000f1
    export MATRIX_GROUP=rg-hfl-live-aso
    export MATRIX_ARM_URL=https://fakearm.fake-cloud.svc
    export MATRIX_ARM_PORT=18443 MATRIX_ENTRA_PORT=18444
    ;;
  live)
    [[ "${KEEP}" != 1 ]] || { echo "matrix: KEEP=1 is for the fake only" >&2; exit 2; }
    export MATRIX_GROUP="${MATRIX_GROUP:-rg-hfl-live-aso}"
    for v in AZURE_TENANT_ID AZURE_CLIENT_ID AZURE_SUBSCRIPTION_ID; do
      [[ -n "${!v:-}" ]] || { echo "matrix: ${v} is not set (a live run needs the identity's three IDs)" >&2; exit 2; }
    done
    # Refuses a run without the opt-in or on another group, before anything
    # is built.
    # (arm.py guard prints why and exits 2. Not sys.exit(why): an empty why
    # made that exit 1 with a blank line, BND-512.)
    python3 -I tests/immutable/arm.py guard
    ;;
  *) echo "matrix: MATRIX_MODE is fake or live" >&2; exit 2 ;;
esac

[[ "${MATRIX_MODE}" != fake || -d third_party/azure-service-operator ]] || hack/upstream.sh

work="$(mktemp -d)"
export KUBECONFIG="${work}/kubeconfig"
pids=()
cleanup() {
  # Each step may fail (a port-forward already gone); the rest still run.
  for p in "${pids[@]:-}"; do [[ -n "${p}" ]] && kill "${p}" 2>/dev/null || true; done
  sort "${work}/refresh.log" 2>/dev/null | uniq -c || true
  [[ "${KEEP}" == 1 ]] || kind delete cluster --name "${CLUSTER}" >/dev/null 2>&1 || true
  if [[ "${KEEP}" == 1 ]]; then echo "kept: KUBECONFIG=${work}/kubeconfig"; else rm -rf "${work}"; fi
}
trap cleanup EXIT
# Under errexit a failing command would end the script with no word; say where.
trap 'rc=$?; echo "matrix: line ${LINENO} failed (exit ${rc}): ${BASH_COMMAND}" >&2' ERR
fail() { echo "FAIL: $*" >&2; exit 1; }
ok() { echo "ok: $*"; }

echo "== cluster (run ${RUN_ID}, ${MATRIX_MODE})"
kind get clusters | grep -qx "${CLUSTER}" && kind delete cluster --name "${CLUSTER}"
kind create cluster --name "${CLUSTER}" --image "${NODE_IMAGE}" --kubeconfig "${KUBECONFIG}" --wait 120s

# A live run's VM has the live identity: nothing in the cluster may ask the
# metadata server for its tokens.
if [[ "${MATRIX_MODE}" == live ]]; then
  for node in $(kind get nodes --name "${CLUSTER}"); do
    for chain in FORWARD OUTPUT; do
      docker exec "${node}" iptables -I "${chain}" -d 169.254.169.254 -p tcp -m multiport --dports 80,443 -j DROP
    done
    docker exec "${node}" bash -c 'command -v curl >/dev/null && ! curl -s -o /dev/null -m 5 http://169.254.169.254/' \
      || { echo "matrix: ${node} still reaches the metadata server" >&2; exit 1; }
  done
fi
kubectl create namespace "${ASO_NS}" >/dev/null

if [[ "${MATRIX_MODE}" == fake ]]; then
  echo "== fake cloud"
  mkdir -p "${work}/docker"
  echo '{}' >"${work}/docker/config.json"
  NODE_ARCH="$(docker exec "${CLUSTER}-control-plane" uname -m)"
  case "${NODE_ARCH}" in aarch64 | arm64) NODE_ARCH=arm64 ;; *) NODE_ARCH=amd64 ;; esac
  go run ./tests/operator/fixtures --out "${work}/fixtures" --tenant "${AZURE_TENANT_ID}" --client "${AZURE_CLIENT_ID}" --namespace default
  export MATRIX_CA="${work}/fixtures/ca.crt"
  kubectl create namespace fake-cloud >/dev/null
  for s in fakearm fakeentra; do
    kubectl -n fake-cloud create secret tls "${s}-tls" --cert "${work}/fixtures/${s}.crt" --key "${work}/fixtures/${s}.key" >/dev/null
  done
  kubectl -n "${ASO_NS}" create configmap fake-cloud-ca --from-file=ca.crt="${MATRIX_CA}" >/dev/null
  # One refusal, so that the dry run also shows a change Azure refuses.
  cat >"${work}/fake.yaml" <<EOF
apiVersion: apps/v1
kind: Deployment
metadata: {name: fakearm, namespace: fake-cloud}
spec:
  selector: {matchLabels: {app: fakearm}}
  template:
    metadata: {labels: {app: fakearm}}
    spec:
      containers:
      - name: fakearm
        image: ko://github.com/highfivelabs/aso-extensions/cmd/fakearm
        args:
        - --listen=:8443
        - --audience=${MATRIX_ARM_URL}
        - --tenant=${AZURE_TENANT_ID}
        - --trust=${AZURE_CLIENT_ID}=system:serviceaccount:${ASO_NS}:azureserviceoperator-default
        - --refuse=hfllive${RUN_ID}st:location:409:InvalidResourceLocation
        volumeMounts: [{name: tls, mountPath: /tls, readOnly: true}]
      volumes: [{name: tls, secret: {secretName: fakearm-tls}}]
---
apiVersion: v1
kind: Service
metadata: {name: fakearm, namespace: fake-cloud}
spec: {selector: {app: fakearm}, ports: [{port: 443, targetPort: 8443}]}
---
apiVersion: apps/v1
kind: Deployment
metadata: {name: fakeentra, namespace: fake-cloud}
spec:
  selector: {matchLabels: {app: fakeentra}}
  template:
    metadata: {labels: {app: fakeentra}}
    spec:
      containers:
      - name: fakeentra
        image: ko://github.com/highfivelabs/aso-extensions/cmd/fakeentra
        args: [--listen=:8443]
        volumeMounts: [{name: tls, mountPath: /tls, readOnly: true}]
      volumes: [{name: tls, secret: {secretName: fakeentra-tls}}]
---
apiVersion: v1
kind: Service
metadata: {name: fakeentra, namespace: fake-cloud}
spec: {selector: {app: fakeentra}, ports: [{port: 443, targetPort: 8443}]}
EOF
  resolved="$(DOCKER_CONFIG="${work}/docker" KO_DOCKER_REPO=ko.local ko resolve --platform="linux/${NODE_ARCH}" -f "${work}/fake.yaml")"
  for image in $(grep -Eo 'image: ko\.local[^[:space:]]+' <<<"${resolved}" | awk '{print $2}' | sort -u); do
    kind load docker-image "${image}" --name "${CLUSTER}" >/dev/null
  done
  kubectl apply -f - <<<"${resolved}" >/dev/null
  kubectl -n fake-cloud rollout status deploy/fakearm --timeout=180s >/dev/null
  kubectl -n fake-cloud rollout status deploy/fakeentra --timeout=180s >/dev/null
  # MSAL asks login.microsoftonline.com whatever authority host it has.
  corefile="$(kubectl -n kube-system get configmap coredns -o jsonpath='{.data.Corefile}')"
  corefile="$(awk '{print} /^ *ready *$/ {print "    rewrite name exact login.microsoftonline.com fakeentra.fake-cloud.svc.cluster.local answer auto"}' <<<"${corefile}")"
  grep -q 'login.microsoftonline.com' <<<"${corefile}" || fail "could not add the CoreDNS rewrite"
  kubectl -n kube-system create configmap coredns --from-literal=Corefile="${corefile}" --dry-run=client -o yaml | kubectl apply -f - >/dev/null 2>&1
  kubectl -n kube-system rollout restart deploy/coredns >/dev/null
  kubectl -n kube-system rollout status deploy/coredns --timeout=120s >/dev/null
fi

echo "== cert-manager ${CERT_MANAGER_VERSION} and Azure Service Operator ${ASO_VERSION}"
fetch() { # url file sha256
  curl -fsSL --retry 3 -o "$2" "$1"
  if command -v sha256sum >/dev/null; then
    echo "$3  $2" | sha256sum -c - >/dev/null
  else
    echo "$3  $2" | shasum -a 256 -c - >/dev/null
  fi
}
fetch "https://github.com/cert-manager/cert-manager/releases/download/${CERT_MANAGER_VERSION}/cert-manager.yaml" \
  "${work}/cert-manager.yaml" "${CERT_MANAGER_SHA256}"
fetch "https://raw.githubusercontent.com/Azure/azure-service-operator/main/v2/charts/azure-service-operator-${ASO_VERSION}.tgz" \
  "${work}/aso.tgz" "${ASO_SHA256}"
kubectl apply -f "${work}/cert-manager.yaml" >/dev/null
for d in cert-manager cert-manager-webhook cert-manager-cainjector; do
  kubectl -n cert-manager rollout status "deploy/${d}" --timeout=300s >/dev/null
done
sleep 20
endpoint=()
if [[ "${MATRIX_MODE}" == fake ]]; then
  endpoint=(--set azureResourceManagerEndpoint="${MATRIX_ARM_URL}" --set azureResourceManagerAudience="${MATRIX_ARM_URL}")
fi
# The chart's NetworkPolicy allows egress to port 443 only and the fakes
# listen on 8443, so it is off.
helm upgrade --install aso2 "${work}/aso.tgz" -n "${ASO_NS}" \
  --set azureSubscriptionID="${AZURE_SUBSCRIPTION_ID}" \
  --set azureTenantID="${AZURE_TENANT_ID}" \
  --set azureClientID="${AZURE_CLIENT_ID}" \
  --set useWorkloadIdentityAuth=true \
  --set replicaCount=1 \
  --set networkPolicies.enable=false \
  ${endpoint[@]+"${endpoint[@]}"} \
  --set crdPattern='resources.azure.com/*;network.azure.com/*;storage.azure.com/*;keyvault.azure.com/*;containerservice.azure.com/*;dbforpostgresql.azure.com/*' >/dev/null

# The federated token, in place of the chart's projected ServiceAccount
# token: the live identity trusts this job, not the cluster.
push_token() {
  python3 -I "${ARM_PY}" assertion >"${work}/token.new" && [[ -s "${work}/token.new" ]] || return 1
  mv "${work}/token.new" "${work}/token"
  kubectl -n "${ASO_NS}" create secret generic aso-federated-token --from-file=azure-identity="${work}/token" \
    --dry-run=client -o yaml | kubectl apply -f - >/dev/null
}
for _ in $(seq 1 30); do push_token 2>/dev/null && break; sleep 5; done
push_token || fail "no federated token"
# Its own log: a sleep left behind by the kill must not hold the job's output.
(while sleep 180; do push_token || echo "matrix: the federated token was not refreshed"; done) >"${work}/refresh.log" 2>&1 &
pids+=($!)
patch='{"spec":{"template":{"spec":{"volumes":[{"name":"azure-identity","projected":null,"secret":{"secretName":"aso-federated-token"}}]}}}}'
kubectl -n "${ASO_NS}" patch deploy azureserviceoperator-controller-manager --type=strategic -p "${patch}" >/dev/null
if [[ "${MATRIX_MODE}" == fake ]]; then
  kubectl -n "${ASO_NS}" patch deploy azureserviceoperator-controller-manager --type=json -p '[
    {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"SSL_CERT_FILE","value":"/fake-cloud-ca/ca.crt"}},
    {"op":"add","path":"/spec/template/spec/containers/0/volumeMounts/-","value":{"name":"fake-cloud-ca","mountPath":"/fake-cloud-ca","readOnly":true}},
    {"op":"add","path":"/spec/template/spec/volumes/-","value":{"name":"fake-cloud-ca","configMap":{"name":"fake-cloud-ca"}}}
  ]' >/dev/null
fi
kubectl -n "${ASO_NS}" rollout status deploy/azureserviceoperator-controller-manager --timeout=600s >/dev/null
ok "ASO ${ASO_VERSION} running"
sleep 20

if [[ "${MATRIX_MODE}" == fake ]]; then
  kubectl -n fake-cloud port-forward svc/fakeentra "${MATRIX_ENTRA_PORT}:443" >/dev/null 2>&1 &
  pids+=($!)
  kubectl -n fake-cloud port-forward svc/fakearm "${MATRIX_ARM_PORT}:443" >/dev/null 2>&1 &
  pids+=($!)
  sleep 3
  # The group Terraform makes live.
  python3 -I -c 'import sys; sys.path.insert(0, "tests/immutable"); import arm
status, body = arm.request("PUT", arm.group_id(), arm.GROUP_API, {"location": "eastus2", "tags": {"made-by": "fake"}})
sys.exit(status >= 300 and f"matrix: making the fake group: {status} {body}")'
fi

echo "== matrix"
status=0
python3 -I -u tests/immutable/matrix.py "${OUT}" "${RUN_ID}" || status=$?

if [[ "${MATRIX_MODE}" == fake ]]; then
  # The live workflow's cleanup, against the fake: ASO stops first.
  echo "== sweep"
  kubectl -n "${ASO_NS}" scale deploy/azureserviceoperator-controller-manager --replicas=0 >/dev/null
  kubectl -n "${ASO_NS}" wait --for=delete pod -l control-plane=controller-manager --timeout=120s >/dev/null || true
  python3 -I -u "${ARM_PY}" sweep || status=1
fi
exit "${status}"
