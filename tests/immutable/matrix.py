# Copyright 2026 High Five Labs
# SPDX-License-Identifier: Apache-2.0
"""The ASO mutation matrix's cases and runner (tests/immutable/matrix.sh).

    matrix.py OUT_DIR RUN_ID

One object per kind (two for the subnet, with its own network). The kinds run
beside each other; a kind's changes run one after another: change, wait until
ASO has answered the new generation, read Resource Manager, change back, wait
and read again. Writes OUT_DIR/matrix.md and results.json, IDs scrubbed.
"""

import json
import os
import secrets
import subprocess
import sys
import threading
import time
from concurrent.futures import ThreadPoolExecutor

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import arm  # noqa: E402

OUT, RUN = sys.argv[1], sys.argv[2]
LIVE = arm.LIVE
ONLY = [s for s in os.environ.get("ONLY", "").replace(",", " ").split() if s]
MIN_SETTLE = int(os.environ.get("SETTLE") or (60 if LIVE else 20))
LOCATION = os.environ.get("MATRIX_LOCATION") or "eastus2"
# PostgreSQL has refused Burstable servers in eastus2 (docs/live-runs.md).
PG_LOCATION = os.environ.get("MATRIX_PG_LOCATION") or "centralus"
OTHER = "westus2"
AKS_SIZE = os.environ.get("MATRIX_AKS_VM_SIZE") or "Standard_D2s_v3"
NAME = f"hfl-live-aso-{RUN}"
TAGS = {arm.TAG: arm.TAG_VALUE, "hfl-live-run": RUN}
printing = threading.Lock()


def say(msg):
    with printing:
        print(arm.scrub(msg), flush=True)


def kubectl(*args, stdin=None):
    p = subprocess.run(["kubectl", *args], input=stdin, capture_output=True, text=True)
    return p.returncode, (p.stdout + p.stderr).strip()


class Obj:
    def __init__(self, kind, group, version, name, spec, api, settle=600, annotations=None):
        self.kind, self.name, self.spec, self.api, self.settle = kind, name, spec, api, settle
        self.resource = f"{kind.lower()}.{group}"
        self.manifest = {"apiVersion": f"{group}/{version}", "kind": kind,
                         "metadata": {"name": name, "annotations": annotations or {}}, "spec": spec}
        self.cases = []

    def apply(self):
        for _ in range(30):  # ASO's webhooks take a moment to answer
            code, out = kubectl("apply", "-f", "-", stdin=json.dumps(self.manifest))
            if not code:
                return
            time.sleep(5)
        raise RuntimeError(f"apply {self.kind}/{self.name}: {out}")

    def get(self):
        code, out = kubectl("get", self.resource, self.name, "-o", "json")
        return json.loads(out) if code == 0 else {}

    def state(self):
        """(settled, ready, one line) for the object's current generation."""
        o = self.get()
        c = next((c for c in o.get("status", {}).get("conditions", []) if c["type"] == "Ready"), None)
        if not c:
            return False, False, "no Ready condition"
        answered = c.get("observedGeneration") == o.get("metadata", {}).get("generation")
        ready = c["status"] == "True"
        settled = answered and (ready or c.get("severity") in ("Warning", "Error"))
        line = f"Ready={c['status']}"
        if not ready:
            line += f" {c.get('severity', '')} {c.get('reason', '')}: {c.get('message', '')[:160]}"
        if not answered:
            line += " (the new generation is not answered)"
        return settled, ready, line

    def wait(self, minimum=0):
        start = time.time()
        time.sleep(minimum)
        while True:
            settled, ready, line = self.state()
            if settled or time.time() - start > self.settle:
                return settled, ready, line
            time.sleep(5)

    def cloud(self):
        rid = self.get().get("status", {}).get("id")
        if not rid:
            raise RuntimeError("no status.id")
        status, body = arm.request("GET", rid, self.api)
        if status != 200:
            raise RuntimeError(f"GET {status} {(body.get('error') or {}).get('code', '')}")
        return body


def path(*names, fold=False):
    def read(body):
        v = body
        for n in names:
            v = (v or {}).get(n)
        return v.lower().replace(" ", "") if fold and isinstance(v, str) else v
    return read


def name_of(body):
    return (body or {}).get("name")


def case(obj, cls, field, change, want, read, revert):
    """change and revert are spec merge patches; want is what read gives once
    Azure holds the change."""
    obj.cases.append({"class": cls, "field": field, "change": change, "revert": revert, "want": want, "read": read})


def renamed(obj, azure_name):
    case(obj, "name", "azureName", {"azureName": azure_name + "x"}, azure_name + "x", name_of, {"azureName": azure_name})


def moved(obj, cls, home=LOCATION):
    case(obj, cls, "location", {"location": OTHER}, OTHER, path("location", fold=True), {"location": home})


def build():
    """(parents, objects): every object, its cases on it."""
    rg_id = arm.group_id()
    owner = {"armId": rg_id}

    def obj(kind, group, version, azure_name, spec, api, **kw):
        spec = {"azureName": azure_name, **spec}
        spec.setdefault("owner", owner)
        return Obj(kind, f"{group}.azure.com", version, kw.pop("name", kind.lower()), spec, api, **kw)

    def net(kind, azure_name, spec, **kw):
        spec = {"location": LOCATION, "tags": dict(TAGS), **spec}
        return obj(kind, "network", "v1api20240301", azure_name, spec, "2024-03-01", **kw)

    def tags(o):
        case(o, "in-place", "tags", {"tags": {"hfl-matrix": "b"}}, "b", path("tags", "hfl-matrix"),
             {"tags": {"hfl-matrix": "a"}})
        o.spec["tags"]["hfl-matrix"] = "a"

    parents, objects = [], []

    # The live group is adopted, never made or deleted: detach-on-delete, and
    # its own tags and location are what the object starts with.
    status, group = arm.request("GET", rg_id, arm.GROUP_API)
    if status != 200:
        raise SystemExit(arm.scrub(f"matrix: reading the resource group: {status} {group}"))
    group_tags = group.get("tags") or {}
    rg = Obj("ResourceGroup", "resources.azure.com", "v1api20200601", "resourcegroup",
             {"azureName": os.environ["MATRIX_GROUP"], "location": group["location"], "tags": dict(group_tags)},
             arm.GROUP_API, annotations={"serviceoperator.azure.com/reconcile-policy": "detach-on-delete"})
    tags(rg)
    moved(rg, "create-only (unmarked)", group["location"])
    renamed(rg, os.environ["MATRIX_GROUP"])
    objects.append(rg)

    vnet = net("VirtualNetwork", f"{NAME}-vnet", {"addressSpace": {"addressPrefixes": ["10.80.0.0/16"]}})
    tags(vnet)
    moved(vnet, "create-only (unmarked)")
    renamed(vnet, f"{NAME}-vnet")
    objects.append(vnet)

    sn_vnet = net("VirtualNetwork", f"{NAME}-snvnet", {"addressSpace": {"addressPrefixes": ["10.81.0.0/16"]}},
                  name="subnet-parent")
    parents.append(sn_vnet)
    sn = obj("VirtualNetworksSubnet", "network", "v1api20240301", f"{NAME}-subnet",
             {"owner": {"name": "subnet-parent"}, "addressPrefix": "10.81.1.0/24",
              "privateEndpointNetworkPolicies": "Disabled"}, "2024-03-01")
    case(sn, "in-place", "privateEndpointNetworkPolicies", {"privateEndpointNetworkPolicies": "Enabled"}, "Enabled",
         path("properties", "privateEndpointNetworkPolicies"), {"privateEndpointNetworkPolicies": "Disabled"})
    case(sn, "conditional", "addressPrefix (empty subnet)", {"addressPrefix": "10.81.2.0/24"}, "10.81.2.0/24",
         path("properties", "addressPrefix"), {"addressPrefix": "10.81.1.0/24"})
    renamed(sn, f"{NAME}-subnet")
    objects.append(sn)

    nsg = net("NetworkSecurityGroup", f"{NAME}-nsg", {})
    tags(nsg)
    moved(nsg, "create-only (unmarked)")
    renamed(nsg, f"{NAME}-nsg")
    objects.append(nsg)

    rt = net("RouteTable", f"{NAME}-rt", {"disableBgpRoutePropagation": False})
    case(rt, "in-place", "disableBgpRoutePropagation", {"disableBgpRoutePropagation": True}, True,
         path("properties", "disableBgpRoutePropagation"), {"disableBgpRoutePropagation": False})
    moved(rt, "create-only (unmarked)")
    renamed(rt, f"{NAME}-rt")
    objects.append(rt)

    nat = net("NatGateway", f"{NAME}-nat", {"sku": {"name": "Standard"}, "zones": ["1"], "idleTimeoutInMinutes": 4})
    case(nat, "in-place", "idleTimeoutInMinutes", {"idleTimeoutInMinutes": 10}, 10,
         path("properties", "idleTimeoutInMinutes"), {"idleTimeoutInMinutes": 4})
    case(nat, "create-only (unmarked)", "zones", {"zones": ["2"]}, ["2"], path("zones"), {"zones": ["1"]})
    renamed(nat, f"{NAME}-nat")
    objects.append(nat)

    st_name = f"hfllive{RUN}st"
    st = obj("StorageAccount", "storage", "v1api20230101", st_name,
             {"location": LOCATION, "kind": "StorageV2", "sku": {"name": "Standard_LRS"}, "tags": dict(TAGS),
              "accessTier": "Hot", "isHnsEnabled": False, "allowBlobPublicAccess": False,
              "minimumTlsVersion": "TLS1_2"}, "2023-01-01")
    case(st, "in-place", "accessTier", {"accessTier": "Cool"}, "Cool", path("properties", "accessTier"),
         {"accessTier": "Hot"})
    case(st, "create-only (unmarked)", "isHnsEnabled", {"isHnsEnabled": True}, True,
         path("properties", "isHnsEnabled"), {"isHnsEnabled": False})
    case(st, "conditional", "kind", {"kind": "BlobStorage"}, "BlobStorage", path("kind"), {"kind": "StorageV2"})
    moved(st, "create-only (unmarked)")
    renamed(st, st_name)
    objects.append(st)

    kv_name = f"{NAME}-kv"
    # Seven days is the least soft delete allows; a deleted vault's name stays
    # taken until then, and purging needs a role the identity does not hold.
    kv = obj("Vault", "keyvault", "v1api20230701", kv_name,
             {"location": LOCATION, "tags": dict(TAGS), "properties": {
                 "tenantId": os.environ["AZURE_TENANT_ID"], "sku": {"family": "A", "name": "standard"},
                 "enableRbacAuthorization": True, "softDeleteRetentionInDays": 7, "enabledForDeployment": False}},
             "2023-07-01")
    case(kv, "in-place", "enabledForDeployment", {"properties": {"enabledForDeployment": True}}, True,
         path("properties", "enabledForDeployment"), {"properties": {"enabledForDeployment": False}})
    case(kv, "create-only (unmarked)", "softDeleteRetentionInDays", {"properties": {"softDeleteRetentionInDays": 30}},
         30, path("properties", "softDeleteRetentionInDays"), {"properties": {"softDeleteRetentionInDays": 7}})
    moved(kv, "create-only (unmarked)")
    renamed(kv, kv_name)
    objects.append(kv)

    aks = obj("ManagedCluster", "containerservice", "v1api20240901", f"{NAME}-aks",
              {"location": LOCATION, "tags": dict(TAGS), "dnsPrefix": f"hfllive{RUN}",
               "identity": {"type": "SystemAssigned"}, "agentPoolProfiles": [
                   {"name": "pool1", "count": 1, "vmSize": AKS_SIZE, "osType": "Linux", "mode": "System"}]},
              "2024-09-01", settle=1800)
    tags(aks)
    moved(aks, "create-only (ARM)")
    case(aks, "create-only (unmarked)", "dnsPrefix", {"dnsPrefix": f"hfllive{RUN}x"}, f"hfllive{RUN}x",
         path("properties", "dnsPrefix"), {"dnsPrefix": f"hfllive{RUN}"})
    renamed(aks, f"{NAME}-aks")
    objects.append(aks)

    code, out = kubectl("create", "secret", "generic", "pg-admin", "--from-file=password=/dev/stdin",
                        stdin="Aa1-" + secrets.token_urlsafe(24))
    if code and "AlreadyExists" not in out:
        raise RuntimeError(out)
    pg = obj("FlexibleServer", "dbforpostgresql", "v1api20240801", f"{NAME}-pg",
             {"location": PG_LOCATION, "tags": dict(TAGS), "version": "16",
              "sku": {"name": "Standard_B1ms", "tier": "Burstable"}, "administratorLogin": "matrixadmin",
              "administratorLoginPassword": {"name": "pg-admin", "key": "password"},
              "storage": {"storageSizeGB": 32}, "backup": {"backupRetentionDays": 7}}, "2024-08-01", settle=1800)
    case(pg, "in-place", "backup.backupRetentionDays", {"backup": {"backupRetentionDays": 10}}, 10,
         path("properties", "backup", "backupRetentionDays"), {"backup": {"backupRetentionDays": 7}})
    case(pg, "create-only (ARM)", "administratorLogin", {"administratorLogin": "matrixadmin2"}, "matrixadmin2",
         path("properties", "administratorLogin"), {"administratorLogin": "matrixadmin"})
    moved(pg, "create-only (ARM)", PG_LOCATION)
    renamed(pg, f"{NAME}-pg")
    objects.append(pg)

    if ONLY:
        objects = [o for o in objects if o.kind in ONLY]
        if not objects:
            raise SystemExit(f"matrix: ONLY={' '.join(ONLY)} names no kind")
        if not any(o.kind == "VirtualNetworksSubnet" for o in objects):
            parents = []
    return parents, objects, group_tags


def read(obj, c):
    try:
        return c["read"](obj.cloud())
    except Exception as e:  # not found, or Resource Manager refused
        return f"error: {e}"


def outcome(c, r):
    if r["admission"] != "accepted":
        return "refused at admission"
    if not r["settled"]:
        return "not settled: " + ("applied so far" if r["after"] == c["want"] else "not applied so far")
    if r["after"] == c["want"]:
        return "applied" if r["ready"] else "applied, reported failed"
    if isinstance(r["after"], str) and r["after"].startswith("error"):
        return "cloud not readable"
    return "**silent false success**" if r["ready"] else "not applied, reported"


def patch(obj, spec):
    code, out = kubectl("patch", obj.resource, obj.name, "--type=merge", "-p", json.dumps({"spec": spec}))
    return "accepted" if code == 0 else "refused: " + out.split("webhook ")[-1][:200]


def run(obj, emit):
    """Emit the kind's records, each as it is made; a kind whose object never
    gets Ready has one."""
    try:
        obj.apply()
        settled, ready, line = obj.wait()
        if not ready:
            say(f"{obj.kind}: NEVER READY: {line}")
            emit({"kind": obj.kind, "class": "-", "field": "create", "failed": line})
            return
        say(f"{obj.kind}: ready")
        for c in obj.cases:
            r = {"kind": obj.kind, "class": c["class"], "field": c["field"], "before": read(obj, c)}
            r["admission"] = patch(obj, c["change"])
            r["settled"], r["ready"], r["says"] = obj.wait(MIN_SETTLE if r["admission"] == "accepted" else 0)
            r["after"] = read(obj, c)
            r["outcome"] = outcome(c, r)
            r["revert_admission"] = patch(obj, c["revert"])
            _, _, r["revert_says"] = obj.wait(MIN_SETTLE if r["admission"] == "accepted" else 0)
            r["reverted"] = read(obj, c)
            say(f"{obj.kind} {c['class']} {c['field']}: {r['outcome']}")
            emit(r)
    except Exception as e:  # one kind's failure leaves the others' results
        say(f"{obj.kind}: FAILED: {e}")
        emit({"kind": obj.kind, "class": "-", "field": "run", "failed": str(e)})


def cell(v):
    return "`" + json.dumps(v, sort_keys=True, default=str)[:120].replace("|", "\\|") + "`"


def table(records):
    lines = ["| Kind | Class | Field | Admission | Object after | Cloud before → after | Outcome | After revert: conditions, cloud value |",
             "| --- | --- | --- | --- | --- | --- | --- | --- |"]
    for r in records:
        if "failed" in r:
            lines.append(f"| {r['kind']} | - | {r['field']} | - | {r['failed'][:200]} | - | **not measured** | - |")
            continue
        flat = {k: str(v).replace("|", "\\|").replace("\n", " ") for k, v in r.items()}
        lines.append(f"| {r['kind']} | {r['class']} | `{r['field']}` | {flat['admission']} | {flat['says']} | "
                     f"{cell(r['before'])} → {cell(r['after'])} | {r['outcome']} | "
                     f"{flat['revert_says']}, cloud {cell(r['reverted'])} |")
    return "\n".join(lines) + "\n"


def write(records):
    os.makedirs(OUT, exist_ok=True)
    with open(os.path.join(OUT, "results.json"), "w") as f:
        f.write(arm.scrub(json.dumps({"mode": "live" if LIVE else "fake", "run": RUN, "records": records},
                                     indent=2, default=str)))
    with open(os.path.join(OUT, "matrix.md"), "w") as f:
        where = "real Azure" if LIVE else "the fake Resource Manager (not evidence of what Azure does)"
        f.write(arm.scrub(f"Run `{RUN}`, stock ASO against {where}.\n\n" + table(records)))


def main():
    parents, objects, group_tags = build()
    records, lock = [], threading.Lock()

    def emit(record):
        with lock:  # written as it goes: a run cut short still has results
            records.append(record)
            write(records)

    try:
        for p in parents:
            p.apply()
            _, ready, line = p.wait()
            if not ready:
                say(f"{p.kind}/{p.name}: NEVER READY: {line}")
        with ThreadPoolExecutor(max_workers=len(objects)) as pool:
            list(pool.map(lambda o: run(o, emit), objects))
    finally:
        # The group outlives the run: give it back the tags it had.
        rg = arm.group_id()
        status, now = arm.request("GET", rg, arm.GROUP_API)
        if status == 200 and (now.get("tags") or {}) != group_tags:
            status, _ = arm.request("PUT", rg, arm.GROUP_API, {"location": now["location"], "tags": group_tags})
            say(f"restored the group's tags: {status}")
    order = [o.kind for o in objects]
    records.sort(key=lambda r: order.index(r["kind"]))
    write(records)
    say(table(records))
    failed = [r for r in records if "failed" in r]
    if failed:
        say(f"matrix: not measured: {', '.join(r['kind'] for r in failed)}")
        return 1
    say(f"matrix: {len(records)} cases recorded")
    return 0


if __name__ == "__main__":
    sys.exit(main())
