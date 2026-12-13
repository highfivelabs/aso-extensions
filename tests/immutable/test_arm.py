# Copyright 2026 High Five Labs
# SPDX-License-Identifier: Apache-2.0
"""What the live workflow relies on and the fake dry run cannot show: who may
start a live run, that no ID is written out, and that the sweep fails when it
leaves anything. No cluster and no network.

    python3 -m unittest discover -s tests/immutable
"""

import contextlib
import io
import os
import unittest
from unittest import mock

import arm

GROUP = "/subscriptions/11111111-2222-3333-4444-555555555555/resourceGroups/rg-hfl-live-aso"
LIVE_ENV = {"ASO_EXT_LIVE": "create-real-azure-resources", "GITHUB_ACTIONS": "true",
            "GITHUB_REF": "refs/heads/main", "MATRIX_GROUP": arm.LIVE_GROUP}
ENV = {"AZURE_SUBSCRIPTION_ID": "11111111-2222-3333-4444-555555555555", "MATRIX_GROUP": arm.LIVE_GROUP}


def resource(name, rtype="Microsoft.Network/virtualNetworks", tags=None):
    return {"id": f"{GROUP}/providers/{rtype}/{name}", "name": name, "tags": tags}


class Fake:
    """A resource group: a DELETE removes, unless the resource is stuck."""

    def __init__(self, resources, stuck=()):
        self.resources, self.stuck, self.deleted = list(resources), set(stuck), []

    def request(self, method, rid, api, body=None):
        if method == "GET":
            return 200, {"value": list(self.resources)}
        name = rid.rsplit("/", 1)[1]
        self.deleted.append(name)
        if name in self.stuck:
            return 409, {"error": {"code": "InUseSubnetCannotBeDeleted"}}
        self.resources = [r for r in self.resources if r["id"] != rid]
        return 200, {}


class SweepTest(unittest.TestCase):
    def sweep(self, fake):
        out = io.StringIO()
        with mock.patch.object(arm, "request", fake.request), mock.patch.dict(os.environ, ENV), \
                contextlib.redirect_stdout(out):
            return arm.sweep(rounds=3, pause=0), out.getvalue()

    def test_deletes_what_is_marked(self):
        fake = Fake([resource("hfl-live-aso-ab12cd-vnet"),
                     resource("hfllivea1b2c3st", "Microsoft.Storage/storageAccounts"),
                     resource("other", tags={"hfl-live": "aso-extensions"})])
        code, out = self.sweep(fake)
        self.assertEqual(code, 0, out)
        self.assertEqual(len(fake.deleted), 3)
        self.assertIn("nothing left", out)

    def test_a_failed_request_is_tried_again(self):
        fake = Fake([resource("hfl-live-aso-ab12cd-vnet")])
        real, failed = fake.request, set()

        def flaky(method, rid, api, body=None):
            if (method, rid) not in failed:
                failed.add((method, rid))
                raise RuntimeError("curl: timed out")
            return real(method, rid, api, body)

        fake.request = flaky
        code, out = self.sweep(fake)
        self.assertEqual((code, fake.deleted), (0, ["hfl-live-aso-ab12cd-vnet"]), out)

    def test_takes_the_matrix_tag_off_the_group(self):
        patched = []

        def request(method, rid, api, body=None):
            if method == "PATCH":
                patched.append(body)
            return 200, {"value": []} if rid.endswith("/resources") else {"tags": {"owner": "x", "hfl-matrix": "b"}}

        fake = Fake([])
        fake.request = request
        code, out = self.sweep(fake)
        self.assertEqual((code, patched), (0, [{"tags": {"owner": "x"}}]), out)

    def test_fails_on_what_will_not_go(self):
        code, out = self.sweep(Fake([resource("hfl-live-aso-ab12cd-vnet")], stuck=["hfl-live-aso-ab12cd-vnet"]))
        self.assertEqual(code, 1)
        self.assertIn("SWEEP FAILED: 1 resources left", out)
        self.assertNotIn("11111111-2222", out)

    def test_leaves_but_reports_what_it_did_not_make(self):
        fake = Fake([resource("someones-vnet", tags={"hfl-live": "ack-extensions"})])
        code, out = self.sweep(fake)
        self.assertEqual((code, fake.deleted), (1, []))
        self.assertIn("no mark of a run", out)

    def test_an_unknown_type_is_left_and_fails(self):
        fake = Fake([resource("hfl-live-aso-x", "Microsoft.Example/things")])
        code, out = self.sweep(fake)
        self.assertEqual((code, fake.deleted), (1, []))
        self.assertIn("no API version", out)


class GuardTest(unittest.TestCase):
    def refuse(self, env):
        with mock.patch.object(arm, "LIVE", True), mock.patch.dict(os.environ, env, clear=True):
            return arm.refuse()

    def test_the_workflow_on_main_may_start(self):
        self.assertEqual(self.refuse(LIVE_ENV), "")

    def test_anything_else_is_refused(self):
        for name, value in (("ASO_EXT_LIVE", ""), ("GITHUB_ACTIONS", ""), ("GITHUB_REF", "refs/heads/feat/x"),
                            ("MATRIX_GROUP", "aso-extensions-live-tests")):
            self.assertIn(name, self.refuse({**LIVE_ENV, name: value}))
        self.assertIn("AZURE_CLIENT_SECRET", self.refuse({**LIVE_ENV, "AZURE_CLIENT_SECRET": "x"}))

    def test_no_id_is_written_out(self):
        self.assertEqual(arm.scrub(f"{GROUP}: client 'AAAAAAAA-bbbb-cccc-dddd-eeeeeeeeeeee'"),
                         "/subscriptions/<id>/resourceGroups/rg-hfl-live-aso: client '<id>'")

    def test_the_type_of_a_child(self):
        self.assertEqual(arm.type_of(f"{GROUP}/providers/Microsoft.Network/virtualNetworks/v/subnets/s"),
                         "microsoft.network/virtualnetworks/subnets")


if __name__ == "__main__":
    unittest.main()
