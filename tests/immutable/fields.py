# Copyright 2026 High Five Labs
# SPDX-License-Identifier: Apache-2.0
"""Which writable fields of the mutation matrix's kinds Azure marks create-only.

    python3 tests/immutable/fields.py [CACHE_DIR]

Prints the table in docs/mutation-matrix.md ("Every writable field"): for each
kind, the body of its PUT in the ARM specs at UPSTREAM.md's specs commit, with
each writable property sorted by its x-ms-mutability. Spec files are fetched
from Azure/azure-rest-api-specs into CACHE_DIR (.cache/matrix-specs).
"""

import json
import pathlib
import posixpath
import re
import sys
import urllib.request

ROOT = pathlib.Path(__file__).resolve().parents[2]
CACHE = pathlib.Path(sys.argv[1] if len(sys.argv) > 1 else ROOT / ".cache/matrix-specs")
COMMIT = re.search(r"^\| Specs commit \| `([0-9a-f]{40})`", (ROOT / "UPSTREAM.md").read_text(), re.M).group(1)
NET = "specification/network/resource-manager/Microsoft.Network/Network/stable/2024-03-01/"

# kind, api version's spec file, the end of the PUT's path.
KINDS = [
    ("ResourceGroup", "specification/resources/resource-manager/Microsoft.Resources/resources/stable/2020-06-01/resources.json",
     "/resourcegroups/{resourceGroupName}"),
    ("VirtualNetwork", NET + "virtualNetwork.json", "/virtualNetworks/{virtualNetworkName}"),
    ("VirtualNetworksSubnet", NET + "virtualNetwork.json", "/subnets/{subnetName}"),
    ("NetworkSecurityGroup", NET + "networkSecurityGroup.json", "/networkSecurityGroups/{networkSecurityGroupName}"),
    ("RouteTable", NET + "routeTable.json", "/routeTables/{routeTableName}"),
    ("NatGateway", NET + "natGateway.json", "/natGateways/{natGatewayName}"),
    ("StorageAccount", "specification/storage/resource-manager/Microsoft.Storage/Storage/stable/2023-01-01/storage.json",
     "/storageAccounts/{accountName}"),
    ("Vault (Key Vault)", "specification/keyvault/resource-manager/Microsoft.KeyVault/KeyVault/stable/2023-07-01/keyvault.json",
     "/vaults/{vaultName}"),
    ("ManagedCluster", "specification/containerservice/resource-manager/Microsoft.ContainerService/aks/stable/2024-09-01/managedClusters.json",
     "/managedClusters/{resourceName}"),
    ("FlexibleServer", "specification/postgresql/resource-manager/Microsoft.DBforPostgreSQL/PostgreSql/stable/2024-08-01/FlexibleServers.json",
     "/flexibleServers/{serverName}"),
]

files = {}


def load(path):
    if path not in files:
        local = CACHE / COMMIT / path
        if not local.exists():
            url = f"https://raw.githubusercontent.com/Azure/azure-rest-api-specs/{COMMIT}/{path}"
            with urllib.request.urlopen(url, timeout=120) as r:
                body = r.read()
            local.parent.mkdir(parents=True, exist_ok=True)
            local.write_bytes(body)
        files[path] = json.loads(local.read_text())
    return files[path]


def resolve(node, path):
    """Follow $ref, keeping the annotations written beside it."""
    beside = {}
    while "$ref" in node:
        beside.update({k: v for k, v in node.items() if k != "$ref"})
        ref, _, pointer = node["$ref"].partition("#")
        if ref:
            path = posixpath.normpath(posixpath.join(posixpath.dirname(path), ref))
        node = load(path)
        for part in pointer.strip("/").split("/"):
            node = node[part]
    return {**node, **beside}, path


def properties(schema, path, seen=()):
    """name -> (schema as written, file it is written in), allOf included."""
    schema, path = resolve(schema, path)
    if (path, id(schema.get("properties"))) in seen:
        return {}
    seen += ((path, id(schema.get("properties"))),)
    out = {}
    for base in schema.get("allOf", []):
        out.update(properties(base, path, seen))
    for name, p in schema.get("properties", {}).items():
        out[name] = (p, path)
    return out


def writable(schema, path, prefix, depth):
    """(dotted name, create-only) of each property a PUT may set."""
    for name, (written, where) in properties(schema, path).items():
        p, pfile = resolve(written, where)
        mutability = p.get("x-ms-mutability")
        if p.get("readOnly") or (mutability and not {"create", "update"} & set(mutability)):
            continue
        dotted = prefix + name
        create_only = bool(mutability) and "create" in mutability and "update" not in mutability
        inner = properties(p, pfile)
        if not create_only and depth > 0 and inner:
            yield from writable(p, pfile, dotted + ".", depth - 1)
        else:
            yield dotted, create_only


def put_body(path, suffix):
    spec = load(path)
    for url, item in spec["paths"].items():
        if url.lower().endswith(suffix.lower()) and "put" in item:
            for param in item["put"]["parameters"]:
                param, _ = resolve(param, path)
                if param.get("in") == "body":
                    return param["schema"]
    raise SystemExit(f"no PUT body for {suffix} in {path}")


def main():
    print("| Kind | Writable fields | Marked create-only by ARM |")
    print("| --- | --- | --- |")
    for kind, path, suffix in KINDS:
        # The body and its `properties` object; deeper values are one field.
        fields = sorted(writable(put_body(path, suffix), path, "", 1))
        create = [f"`{n.removeprefix('properties.')}`" for n, c in fields if c]
        print(f"| {kind} | {len(fields)} | {', '.join(create) or '-'} |")
    print()
    for kind, path, suffix in KINDS:
        fields = sorted(writable(put_body(path, suffix), path, "", 1))
        names = ", ".join(f"`{n.removeprefix('properties.')}`" for n, c in fields if not c)
        print(f"**{kind}**, not marked: {names}\n")


if __name__ == "__main__":
    main()
