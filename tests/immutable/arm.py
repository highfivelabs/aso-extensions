# Copyright 2026 High Five Labs
# SPDX-License-Identifier: Apache-2.0
"""Resource Manager for the mutation matrix (matrix.sh, matrix.py): the
federated token, reads and writes, scrubbing and the cleanup sweep.

    python3 arm.py guard       check only that this environment may start a run
    python3 arm.py assertion   print the federated token (never to a log)
    python3 arm.py preflight   check the target and that it can be read
    python3 arm.py sweep       delete what the runs made; fail if the live
                               resource group holds anything afterwards

Stdlib and curl only. MATRIX_MODE is fake (default: the fake cloud, through
matrix.sh's port-forwards) or live (the public Resource Manager, from the
GitHub Actions job in the `live` environment only; docs/live-runs.md).
"""

import json
import os
import re
import subprocess
import sys
import time
from urllib.parse import quote

LIVE = os.environ.get("MATRIX_MODE", "fake") == "live"
# The live identity's only role assignment is on this group (tf-infra,
# terraform/azure/live-test-identity). A constant, so that a change is a
# reviewed change.
LIVE_GROUP = "rg-hfl-live-aso"
# What marks a resource as a run's: the tag, or the name prefix (a storage
# account's name takes no hyphens).
TAG, TAG_VALUE = "hfl-live", "aso-extensions"
PREFIXES = ("hfl-live-aso-", "hfllive")
AUDIENCE = "api://AzureADTokenExchange"
GROUP_API = "2020-06-01"
# The newest stable version the matrix's specs use, per type. The identity
# holds nothing at the subscription, so it cannot ask the provider.
APIS = {
    "microsoft.network/virtualnetworks": "2024-03-01",
    "microsoft.network/networksecuritygroups": "2024-03-01",
    "microsoft.network/routetables": "2024-03-01",
    "microsoft.network/natgateways": "2024-03-01",
    "microsoft.network/publicipaddresses": "2024-03-01",
    "microsoft.storage/storageaccounts": "2023-01-01",
    "microsoft.keyvault/vaults": "2023-07-01",
    "microsoft.containerservice/managedclusters": "2024-09-01",
    "microsoft.dbforpostgresql/flexibleservers": "2024-08-01",
}
GUID = re.compile(r"[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}")


def env(name):
    v = os.environ.get(name)
    if not v:
        raise SystemExit(f"matrix: {name} is not set")
    return v


def scrub(text):
    """The repository and its logs are public: no subscription, tenant,
    client or principal ID leaves a run."""
    return GUID.sub("<id>", str(text))


def group_id():
    return f"/subscriptions/{env('AZURE_SUBSCRIPTION_ID')}/resourceGroups/{env('MATRIX_GROUP')}"


def refuse():
    """Why this environment may not start a run, or ''."""
    for v in ("AZURE_CLIENT_SECRET", "AZURE_CLIENT_CERTIFICATE_PATH", "AZURE_CLIENT_CERTIFICATE", "AZURE_PASSWORD"):
        if os.environ.get(v):
            return f"{v} is set: federated credentials only"
    if not LIVE:
        return ""
    for name, want in (("ASO_EXT_LIVE", "create-real-azure-resources"), ("GITHUB_ACTIONS", "true"),
                       ("GITHUB_REF", "refs/heads/main"), ("MATRIX_GROUP", LIVE_GROUP)):
        if os.environ.get(name) != want:
            return f"a live run needs {name}={want}"
    return ""


def urlquote(v):
    return quote(v, safe="")


def curl(args, stdin=None):
    p = subprocess.run(["curl", "-sS", "--max-time", "120", *args], input=stdin, capture_output=True, text=True)
    if p.returncode:
        raise RuntimeError(scrub(f"curl: {p.stderr.strip()}"))
    return p.stdout


def fake_args():
    """curl arguments that reach the fake cloud through the port-forwards."""
    if LIVE:
        return []
    return ["--cacert", env("MATRIX_CA"),
            "--connect-to", f"fakeentra.fake-cloud.svc:443:127.0.0.1:{env('MATRIX_ENTRA_PORT')}",
            "--connect-to", f"fakearm.fake-cloud.svc:443:127.0.0.1:{env('MATRIX_ARM_PORT')}"]


def assertion():
    """The federated token: GitHub's OIDC token for this job, or, for the
    fake, the ASO service account's token."""
    if LIVE:
        url = env("ACTIONS_ID_TOKEN_REQUEST_URL")
        header = f"Authorization: bearer {env('ACTIONS_ID_TOKEN_REQUEST_TOKEN')}\n"
        return json.loads(curl(["-f", "-H", "@-", f"{url}&audience={urlquote(AUDIENCE)}"], stdin=header))["value"]
    p = subprocess.run(["kubectl", "-n", env("MATRIX_ASO_NAMESPACE"), "create", "token",
                        "azureserviceoperator-default", "--audience", AUDIENCE], capture_output=True, text=True, check=True)
    return p.stdout.strip()


_token = {"value": "", "until": 0.0}


def token():
    if time.time() < _token["until"]:
        return _token["value"]
    if LIVE:
        arm, entra = "https://management.azure.com", "https://login.microsoftonline.com"
    else:
        arm, entra = env("MATRIX_ARM_URL"), "https://fakeentra.fake-cloud.svc"
    form = {"client_id": env("AZURE_CLIENT_ID"), "grant_type": "client_credentials", "scope": f"{arm}/.default",
            "client_assertion_type": "urn:ietf:params:oauth:client-assertion-type:jwt-bearer",
            "client_assertion": assertion()}
    args = [*fake_args(), "-X", "POST", f"{entra}/{env('AZURE_TENANT_ID')}/oauth2/v2.0/token", "--data", "@-"]
    body = "&".join(f"{k}={urlquote(v)}" for k, v in form.items())
    out = json.loads(curl(args, stdin=body))
    if "access_token" not in out:
        raise RuntimeError(scrub(f"no access token: {out.get('error')}: {out.get('error_description', '')[:300]}"))
    _token.update(value=out["access_token"], until=time.time() + 600)
    return _token["value"]


def request(method, resource_id, api, body=None):
    """(status, parsed body) of one Resource Manager request."""
    base = "https://management.azure.com" if LIVE else env("MATRIX_ARM_URL")
    args = [*fake_args(), "-X", method, "-H", "@-", "-w", "\n%{http_code}", f"{base}{resource_id}?api-version={api}"]
    headers = f"Authorization: Bearer {token()}\n"
    if body is not None:
        args += ["-H", "Content-Type: application/json", "--data-binary", json.dumps(body)]
    elif method in ("PUT", "POST"):
        args += ["-H", "Content-Length: 0"]
    out, _, code = curl(args, stdin=headers).rpartition("\n")
    try:
        parsed = json.loads(out) if out.strip() else {}
    except json.JSONDecodeError:
        parsed = {"raw": out[:300]}
    return int(code), parsed


def type_of(resource_id):
    parts = resource_id.split("/providers/")[-1].split("/")
    return "/".join([parts[0], *parts[1::2]]).lower()


def listing():
    status, body = request("GET", group_id() + "/resources", "2021-04-01")
    if status != 200:
        raise RuntimeError(scrub(f"listing the resource group: {status} {body}"))
    return body.get("value", [])


def marked(r):
    return r["name"].lower().startswith(PREFIXES) or (r.get("tags") or {}).get(TAG) == TAG_VALUE


def describe(r):
    return f"{type_of(r['id'])} {r['name']}" + ("" if marked(r) else " (no mark of a run)")


def untag():
    """Take the matrix's tag off the group: a run killed before it could put
    the group's tags back leaves it there."""
    status, group = request("GET", group_id(), GROUP_API)
    tags = group.get("tags") or {}
    if status == 200 and "hfl-matrix" in tags:
        rest = {k: v for k, v in tags.items() if k != "hfl-matrix"}
        status, _ = request("PATCH", group_id(), GROUP_API, {"tags": rest})
        print(f"sweep: removed the hfl-matrix tag from the group: {status}")


def sweep(rounds=40, pause=None):
    """Delete the marked resources (a delete refused for a dependency, or one
    that failed to send, is tried again), then fail if the group holds anything
    at all: it is for these runs only, so an unmarked resource is something a
    run left."""
    pause = pause if pause is not None else (60 if LIVE else 1)
    try:
        untag()
    except (RuntimeError, ValueError) as e:
        print(scrub(f"sweep: the group's tags: {e}"))
    left = None
    for round_ in range(1, rounds + 2):  # the last one only looks
        try:
            left = listing()
        except (RuntimeError, ValueError) as e:
            left = None
            print(scrub(f"sweep round {round_}: {e}"))
        doomed = [r for r in left or [] if marked(r)]
        if round_ > rounds or (left is not None and not doomed):
            break
        print(f"sweep round {round_}: {len(doomed)} resources")
        for r in doomed:
            api = APIS.get(type_of(r["id"]))
            if not api:
                print(f"  no API version for {type_of(r['id'])}: add it to arm.py")
                continue
            try:
                status, body = request("DELETE", r["id"], api)
            except (RuntimeError, ValueError) as e:
                print(scrub(f"  delete {describe(r)}: {e}"))
                continue
            reason = "" if status < 300 else " " + str((body.get("error") or {}).get("code", ""))
            print(scrub(f"  delete {describe(r)}: {status}{reason}"))
        time.sleep(pause)
    if left is None:
        print(f"SWEEP FAILED: could not list {os.environ['MATRIX_GROUP']}")
        return 1
    if left:
        print(f"SWEEP FAILED: {len(left)} resources left in {os.environ['MATRIX_GROUP']}:")
        for r in left:
            print(scrub(f"  {describe(r)}"))
        return 1
    print(f"sweep: nothing left in {os.environ['MATRIX_GROUP']}")
    return 0


def main():
    cmd = sys.argv[1] if len(sys.argv) > 1 else ""
    why = refuse()
    if why:
        print(f"matrix: {why}", file=sys.stderr)
        return 2
    if cmd == "guard":
        print("matrix: guard ok")
        return 0
    if cmd == "assertion":
        print(assertion())
        return 0
    if cmd == "preflight":
        status, body = request("GET", group_id(), GROUP_API)
        if status != 200:
            print(scrub(f"matrix: reading the resource group: {status} {body}"), file=sys.stderr)
            return 1
        print(f"matrix: {os.environ['MATRIX_GROUP']} in {body.get('location', '?')}, {len(listing())} resources")
        return 0
    if cmd == "sweep":
        return sweep()
    print("usage: arm.py guard | assertion | preflight | sweep", file=sys.stderr)
    return 2


if __name__ == "__main__":
    sys.exit(main())
