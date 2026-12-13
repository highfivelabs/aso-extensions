#!/usr/bin/env bash
# Copyright 2026 High Five Labs
# SPDX-License-Identifier: Apache-2.0
#
# What stock Azure Service Operator does when a spec field Azure treats as
# immutable changes, on kind against this repository's fake Resource Manager
# and fake Entra (docs/fake-cloud.md, "Stock ASO against the fake cloud").
# Our manager is not installed and nothing reaches real Azure.
#
# The chart's NetworkPolicy allows egress to port 443 only and the fakes
# listen on 8443, so it is off here.
#
# The fake checks no immutability, so the refusals are chosen here
# (fakearm --refuse): they show how ASO treats a refusal of a given status
# and code, not what Azure sends. docs/immutable-fields.md says what the
# results mean.
#
#   tests/immutable/run.sh          create the cluster, run, delete it
#   KEEP=1 tests/immutable/run.sh   leave the cluster up
#   ONLY=VirtualNetwork ...         run only the cases whose label holds it
#
# Needs docker, kind, kubectl, helm, ko, go, openssl, curl and python3, and
# third_party/ (hack/upstream.sh).
set -o errexit -o nounset -o pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "${ROOT}"
export GOTOOLCHAIN=local
CLUSTER="${CLUSTER:-aso-immutable}"
NODE_IMAGE="${NODE_IMAGE:-kindest/node:v1.37.0}"
ASO_VERSION="${ASO_VERSION:-2.22.0}"
CERT_MANAGER_VERSION="${CERT_MANAGER_VERSION:-v1.18.2}"
KEEP="${KEEP:-0}"
SETTLE="${SETTLE:-60}"
ASO_NS=azureserviceoperator-system
TENANT=00000000-0000-0000-0000-00000000000a
CLIENT=00000000-0000-0000-0000-0000000000c1
SUB=00000000-0000-0000-0000-0000000000f1
SUBJECT="system:serviceaccount:${ASO_NS}:azureserviceoperator-default"
ARM=https://fakearm.fake-cloud.svc

[[ -d third_party/azure-service-operator ]] || hack/upstream.sh

work="$(mktemp -d)"
export KUBECONFIG="${work}/kubeconfig"
mkdir -p "${work}/docker"
echo '{}' >"${work}/docker/config.json"
pids=()
cleanup() {
  # Each step may fail (a port-forward already gone); the rest still run.
  for p in "${pids[@]:-}"; do [[ -n "${p}" ]] && kill "${p}" 2>/dev/null || true; done
  [[ "${KEEP}" == 1 ]] || kind delete cluster --name "${CLUSTER}" >/dev/null 2>&1 || true
  # A kept cluster keeps the only kubeconfig written for it.
  if [[ "${KEEP}" == 1 ]]; then echo "kept: KUBECONFIG=${work}/kubeconfig"; else rm -rf "${work}"; fi
}
trap cleanup EXIT
fail() { echo "FAIL: $*" >&2; exit 1; }
ok() { echo "ok: $*"; }
failed=0
# expect <what> <actual> <bash pattern>: record a mismatch and go on.
expect() {
  # shellcheck disable=SC2053
  if [[ "$2" == $3 ]]; then ok "$1"; else echo "MISMATCH: $1: got '$2', want '$3'"; failed=1; fi
}

echo "== cluster"
kind get clusters | grep -qx "${CLUSTER}" && kind delete cluster --name "${CLUSTER}"
kind create cluster --name "${CLUSTER}" --image "${NODE_IMAGE}" --kubeconfig "${KUBECONFIG}" --wait 120s
NODE_ARCH="$(docker exec "${CLUSTER}-control-plane" uname -m)"
case "${NODE_ARCH}" in aarch64 | arm64) NODE_ARCH=arm64 ;; *) NODE_ARCH=amd64 ;; esac

echo "== fake cloud"
go run ./tests/operator/fixtures --out "${work}/fixtures" --tenant "${TENANT}" --client "${CLIENT}" --namespace default
kubectl create namespace fake-cloud >/dev/null
kubectl create namespace "${ASO_NS}" >/dev/null
for s in fakearm fakeentra; do
  kubectl -n fake-cloud create secret tls "${s}-tls" --cert "${work}/fixtures/${s}.crt" --key "${work}/fixtures/${s}.key" >/dev/null
done
kubectl -n "${ASO_NS}" create configmap fake-cloud-ca --from-file=ca.crt="${work}/fixtures/ca.crt" >/dev/null
# The refusals: <resource>:<property>:<status>:<code>.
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
        - --audience=${ARM}
        - --tenant=${TENANT}
        - --trust=${CLIENT}=${SUBJECT}
        - --refuse=immsaloc:location:409:InvalidResourceLocation
        - --refuse=immsafatal:kind:409:PropertyChangeNotAllowed
        - --refuse=immsaunknown:kind:400:SomeUnlistedCode
        - --refuse=imm-vnet-loc:location:409:InvalidResourceLocation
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

echo "== cert-manager ${CERT_MANAGER_VERSION} and Azure Service Operator ${ASO_VERSION}"
kubectl apply -f "https://github.com/cert-manager/cert-manager/releases/download/${CERT_MANAGER_VERSION}/cert-manager.yaml" >/dev/null
for d in cert-manager cert-manager-webhook cert-manager-cainjector; do
  kubectl -n cert-manager rollout status "deploy/${d}" --timeout=300s >/dev/null
done
sleep 20
helm repo add aso2 https://raw.githubusercontent.com/Azure/azure-service-operator/main/v2/charts >/dev/null
helm repo update aso2 >/dev/null
helm upgrade --install aso2 aso2/azure-service-operator --version "v${ASO_VERSION}" -n "${ASO_NS}" \
  --set azureSubscriptionID="${SUB}" \
  --set azureTenantID="${TENANT}" \
  --set azureClientID="${CLIENT}" \
  --set useWorkloadIdentityAuth=true \
  --set replicaCount=1 \
  --set networkPolicies.enable=false \
  --set azureResourceManagerEndpoint="${ARM}" \
  --set azureResourceManagerAudience="${ARM}" \
  --set crdPattern='resources.azure.com/*;storage.azure.com/*;network.azure.com/*' >/dev/null
kubectl -n "${ASO_NS}" patch deploy azureserviceoperator-controller-manager --type=json -p '[
  {"op":"add","path":"/spec/template/spec/containers/0/env/-","value":{"name":"SSL_CERT_FILE","value":"/fake-cloud-ca/ca.crt"}},
  {"op":"add","path":"/spec/template/spec/containers/0/volumeMounts/-","value":{"name":"fake-cloud-ca","mountPath":"/fake-cloud-ca","readOnly":true}},
  {"op":"add","path":"/spec/template/spec/volumes/-","value":{"name":"fake-cloud-ca","configMap":{"name":"fake-cloud-ca"}}}
]' >/dev/null
kubectl -n "${ASO_NS}" rollout status deploy/azureserviceoperator-controller-manager --timeout=420s >/dev/null
ok "ASO ${ASO_VERSION} running against the fake cloud"
sleep 20

echo "== objects"
rg() { printf 'apiVersion: resources.azure.com/v1api20200601\nkind: ResourceGroup\nmetadata: {name: %s}\nspec: {location: eastus}\n' "$1"; }
sa() { # sa <name>
  cat <<EOF
apiVersion: storage.azure.com/v1api20230101
kind: StorageAccount
metadata: {name: $1}
spec:
  owner: {name: imm-rg}
  location: eastus
  kind: StorageV2
  sku: {name: Standard_LRS}
EOF
}
vnet() { # vnet <name>
  cat <<EOF
apiVersion: network.azure.com/v1api20240301
kind: VirtualNetwork
metadata: {name: $1}
spec:
  owner: {name: imm-rg}
  location: eastus
  addressSpace: {addressPrefixes: ["10.20.0.0/16"]}
EOF
}
apply() { local out; for _ in $(seq 1 30); do out="$(kubectl apply -f - 2>&1)" && return 0; sleep 5; done; fail "apply: ${out}"; }
rg imm-rg | apply
rg imm-rg2 | apply
for n in immsaloc immsafatal immsaunknown immsaplain immsaname immsaowner; do sa "${n}" | apply; done
for n in imm-vnet-loc imm-vnet-plain; do vnet "${n}" | apply; done
for n in imm-rg imm-rg2; do kubectl wait resourcegroup/"${n}" --for=condition=Ready --timeout=600s >/dev/null || { kubectl get resourcegroup "${n}" -o yaml; kubectl -n "${ASO_NS}" logs deploy/azureserviceoperator-controller-manager --tail=60; fail "${n} never Ready"; }; done
for n in immsaloc immsafatal immsaunknown immsaplain immsaname immsaowner; do kubectl wait storageaccount/"${n}" --for=condition=Ready --timeout=600s >/dev/null || { kubectl get storageaccount "${n}" -o yaml; fail "${n} never Ready"; }; done
for n in imm-vnet-loc imm-vnet-plain; do kubectl wait virtualnetwork/"${n}" --for=condition=Ready --timeout=600s >/dev/null || { kubectl get virtualnetwork "${n}" -o yaml; fail "${n} never Ready"; }; done
ok "every object Ready"

# A token for the fake Resource Manager, to read what it stores.
kubectl -n fake-cloud port-forward svc/fakeentra 18444:443 >/dev/null 2>&1 &
pids+=($!)
kubectl -n fake-cloud port-forward svc/fakearm 18443:443 >/dev/null 2>&1 &
pids+=($!)
sleep 3
assertion="$(kubectl -n "${ASO_NS}" create token azureserviceoperator-default --audience api://AzureADTokenExchange)"
token="$(curl -sS --cacert "${work}/fixtures/ca.crt" --connect-to fakeentra.fake-cloud.svc:443:127.0.0.1:18444 \
  "https://fakeentra.fake-cloud.svc/${TENANT}/oauth2/v2.0/token" \
  --data-urlencode grant_type=client_credentials --data-urlencode "client_id=${CLIENT}" \
  --data-urlencode client_assertion_type=urn:ietf:params:oauth:client-assertion-type:jwt-bearer \
  --data-urlencode "client_assertion=${assertion}" --data-urlencode "scope=${ARM}/.default" \
  | python3 -c 'import sys,json; print(json.load(sys.stdin)["access_token"])')"
cloud() { # cloud <ARM ID>
  curl -sS --cacert "${work}/fixtures/ca.crt" --connect-to fakearm.fake-cloud.svc:443:127.0.0.1:18443 \
    -H "Authorization: Bearer ${token}" "${ARM}$1?api-version=2023-01-01" \
    | python3 -c 'import sys,json; d=json.load(sys.stdin); print("cloud:", json.dumps({k: d.get(k) for k in ("id","location","kind","error") if d.get(k) is not None}))'
}

# show <resource> <name> <jsonpath> <ARM ID>
show() {
  echo "spec $3: $(kubectl get "$1" "$2" -o jsonpath="{$3}")"
  echo "generation: $(kubectl get "$1" "$2" -o jsonpath='{.metadata.generation}')  observed: $(kubectl get "$1" "$2" -o jsonpath='{.status.conditions[?(@.type=="Ready")].observedGeneration}')"
  kubectl get "$1" "$2" -o jsonpath='{range .status.conditions[*]}condition: {.type}={.status} severity={.severity} reason={.reason} message={.message}{"\n"}{end}' | cut -c1-500
  cloud "$4" | tee "${work}/cloud"
}
ready() { kubectl get "$1" "$2" -o jsonpath='{range .status.conditions[?(@.type=="Ready")]}{.status}/{.severity}/{.reason}{end}'; }
puts() { kubectl -n fake-cloud logs deploy/fakearm | grep -cE "request PUT .*/$1 [0-9]+" || true; }
events() { kubectl get events --field-selector "involvedObject.name=$1" -o custom-columns=TYPE:.type,REASON:.reason,MESSAGE:.message --no-headers 2>/dev/null | sed 's/^/event: /' | cut -c1-300 | grep . | tail -4 || echo "events: none"; }
logs_since() { # logs_since <name> <since>
  kubectl -n "${ASO_NS}" logs deploy/azureserviceoperator-controller-manager --since-time="$2" >"${work}/log"
  grep -E "\"?$1\"?" "${work}/log" | grep -iE 'error|refus|fail|webhook|PUT' >"${work}/lines" || true
  echo "controller log lines (error/refusal/PUT): $(wc -l <"${work}/lines")"
  cut -c1-400 "${work}/lines" | sed 's/^/log: /' | head -4
}
# change <label> <resource> <name> <jsonpath> <patch> <revert> <ARM ID> \
#        <admission: accepted|refused> <Ready status/severity/reason after the change> <text the stored resource holds after it>
change() {
  local label="$1" res="$2" name="$3" field="$4" patch="$5" revert="$6" id="$7" since out before after admission
  local want_admission="$8" want_ready="$9" want_cloud="${10}"
  [[ "${label}" == *"${ONLY:-}"* ]] || return 0
  echo
  echo "######## ${label}"
  echo "--- before"; show "${res}" "${name}" "${field}" "${id}"
  since="$(date -u +%Y-%m-%dT%H:%M:%SZ)"; before="$(puts "${name}")"
  echo "--- change: ${patch}"
  if out="$(kubectl patch "${res}" "${name}" --type=merge -p "${patch}" 2>&1)"; then admission=accepted; else admission=refused; fi
  echo "admission: ${admission}: ${out}"
  sleep "${SETTLE}"
  show "${res}" "${name}" "${field}" "${id}"; events "${name}"; logs_since "${name}" "${since}"
  after="$(puts "${name}")"; echo "PUTs to the fake for ${name} in ${SETTLE}s after the change: $((after - before))"
  expect "${label}: admission" "${admission}" "${want_admission}"
  expect "${label}: Ready after the change" "$(ready "${res}" "${name}")" "${want_ready}"
  expect "${label}: stored after the change" "$(cat "${work}/cloud")" "*${want_cloud}*"
  since="$(date -u +%Y-%m-%dT%H:%M:%SZ)"; before="${after}"
  echo "--- revert: ${revert}"
  if out="$(kubectl patch "${res}" "${name}" --type=merge -p "${revert}" 2>&1)"; then echo "admission: accepted: ${out}"; else echo "admission: REFUSED: ${out}"; fi
  sleep "${SETTLE}"
  show "${res}" "${name}" "${field}" "${id}"
  echo "PUTs to the fake for ${name} in ${SETTLE}s after the revert: $(($(puts "${name}") - before))"
  expect "${label}: Ready after the revert" "$(ready "${res}" "${name}")" 'True/*'
}

P="/subscriptions/${SUB}/resourceGroups/imm-rg/providers"
S=storageaccounts.storage.azure.com
V=virtualnetworks.network.azure.com
loc='{"spec":{"location":"westus2"}}' locback='{"spec":{"location":"eastus"}}'
kind='{"spec":{"kind":"BlobStorage"}}' kindback='{"spec":{"kind":"StorageV2"}}'
A="$P/Microsoft.Storage/storageAccounts"
N="$P/Microsoft.Network/virtualNetworks"
east='"location": "eastus"' v2='"kind": "StorageV2"'
change "StorageAccount location, refused 409 InvalidResourceLocation" $S immsaloc .spec.location "$loc" "$locback" "$A/immsaloc" \
  accepted False/Warning/InvalidResourceLocation "$east"
change "StorageAccount kind, refused 409 PropertyChangeNotAllowed" $S immsafatal .spec.kind "$kind" "$kindback" "$A/immsafatal" \
  accepted False/Error/PropertyChangeNotAllowed "$v2"
change "StorageAccount kind, refused 400 with a code ASO does not list" $S immsaunknown .spec.kind "$kind" "$kindback" "$A/immsaunknown" \
  accepted False/Warning/SomeUnlistedCode "$v2"
change "StorageAccount kind, the fake accepts (no refusal)" $S immsaplain .spec.kind "$kind" "$kindback" "$A/immsaplain" \
  accepted 'True/*' '"kind": "BlobStorage"'
change "StorageAccount azureName (write-once)" $S immsaname .spec.azureName '{"spec":{"azureName":"immsaname2"}}' '{"spec":{"azureName":"immsaname"}}' "$A/immsaname" \
  refused 'True/*' "$east"
change "StorageAccount owner (write-once)" $S immsaowner .spec.owner.name '{"spec":{"owner":{"name":"imm-rg2"}}}' '{"spec":{"owner":{"name":"imm-rg"}}}' "$A/immsaowner" \
  refused 'True/*' "$east"
change "VirtualNetwork location, refused 409 InvalidResourceLocation" $V imm-vnet-loc .spec.location "$loc" "$locback" "$N/imm-vnet-loc" \
  accepted False/Warning/InvalidResourceLocation "$east"
change "VirtualNetwork location, the fake accepts (no refusal)" $V imm-vnet-plain .spec.location "$loc" "$locback" "$N/imm-vnet-plain" \
  accepted 'True/*' '"location": "westus2"'

echo
[[ "${failed}" == 0 ]] || fail "some outcomes differ from the ones recorded (MISMATCH above)"
echo "all checks passed"
