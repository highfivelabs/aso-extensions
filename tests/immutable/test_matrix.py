# Copyright 2026 High Five Labs
# SPDX-License-Identifier: Apache-2.0
"""The matrix's read-back (BND-512): the cloud is read only after ASO has
answered the new generation, and the table keeps the value after the change
apart from the value after the change is changed back. No cluster, no network.

    python3 -m unittest discover -s tests/immutable
"""

import os
import sys
import unittest
from unittest import mock

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
with mock.patch.object(sys, "argv", ["matrix.py", "/nonexistent", "t"]):
    import matrix


def ready(generation, observed, status="True"):
    return {"metadata": {"generation": generation},
            "status": {"conditions": [{"type": "Ready", "status": status, "observedGeneration": observed}]}}


class Settled(unittest.TestCase):
    def state(self, o):
        obj = matrix.Obj("NatGateway", "network.azure.com", "v1", "n", {}, "2024-03-01")
        with mock.patch.object(obj, "get", return_value=o):
            return obj.state()

    def test_ready_for_the_old_generation_is_not_settled(self):
        settled, is_ready, line = self.state(ready(2, 1))
        self.assertFalse(settled)
        self.assertTrue(is_ready)
        self.assertIn("not answered", line)

    def test_ready_for_the_new_generation_is_settled(self):
        self.assertEqual(self.state(ready(2, 2))[:2], (True, True))


class Table(unittest.TestCase):
    def test_after_is_not_the_reverted_value(self):
        r = {"kind": "NatGateway", "class": "in-place", "field": "idleTimeoutInMinutes", "admission": "accepted",
             "says": "Ready=True", "before": 4, "after": 10, "outcome": "applied",
             "revert_says": "Ready=True", "reverted": 4}
        row = matrix.table([r]).splitlines()[-1]
        self.assertIn("`4` → `10`", row)
        self.assertTrue(row.endswith("Ready=True, cloud `4` |"))
        self.assertIn("After revert", matrix.table([r]).splitlines()[0])


if __name__ == "__main__":
    unittest.main()
