#!/usr/bin/env python3
"""0034 W5: the product qualification selects the gate's linter and revive."""

from __future__ import annotations

import contextlib
import io
import subprocess
import unittest
from unittest.mock import patch

import qualify_r2_product


class TestProductQualificationEnvironment(unittest.TestCase):
    def test_passes_the_gate_linter_and_revive(self):
        seen = {}

        def fake_run(args, cwd, **options):
            seen.update(options)
            return subprocess.CompletedProcess(args, 0, stdout="", stderr="")

        with patch.object(qualify_r2_product, "run", fake_run), \
                patch.object(qualify_r2_product, "linter_executable", return_value="linter-sentinel"), \
                patch.object(qualify_r2_product, "revive_executable", return_value="revive-sentinel"), \
                patch.object(qualify_r2_product, "source_identity", return_value="identity"), \
                contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(qualify_r2_product.main(), 0)
        updates = seen.get("env_updates") or {}
        self.assertIn("GO_MCP_LINTER", updates, "FAIL GO_MCP_LINTER not passed to the product test")
        self.assertIn("GO_MCP_REVIVE", updates, "FAIL GO_MCP_REVIVE not passed to the product test")
        self.assertEqual(updates["GO_MCP_LINTER"], "linter-sentinel")
        self.assertEqual(updates["GO_MCP_REVIVE"], "revive-sentinel", "FAIL revive not taken from revive_executable")


if __name__ == "__main__":
    unittest.main()
