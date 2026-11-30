"""Official conformance reconciliation, fixture start-up and offline runner controls."""

import contextlib
import io
import json
from pathlib import Path
import sys
import tempfile
import unittest

import conformance

ROOT = Path(__file__).resolve().parent.parent


def inventory_rows() -> list[dict]:
    return json.loads((ROOT / conformance.INVENTORY).read_text())["scenarios"]


def row(name: str, role: str = "server", scoring: str = "required") -> dict:
    return {"name": name, "role": role, "scoring": scoring}


def check(status: str, ident: str = "c", message: str = "") -> dict:
    value = {"id": ident, "name": ident, "status": status}
    if message:
        value["errorMessage"] = message
    return value


def write_result(directory: Path, relative: str, checks: list[dict] | str) -> None:
    target = directory / relative
    target.mkdir(parents=True, exist_ok=True)
    body = checks if isinstance(checks, str) else json.dumps(checks)
    (target / "checks.json").write_text(body)


class TestReconciliation(unittest.TestCase):
    def test_required_advertised_pass(self):
        result = conformance.disposition(row("tools-list"), [check("SUCCESS"), check("WARNING", "w", "should")])
        self.assertEqual(result["disposition"], "pass")
        self.assertEqual(result["warnings"], ["w: should"])

    def test_required_failure_fails(self):
        result = conformance.disposition(row("tools-list"), [check("SUCCESS"), check("FAILURE", "bad", "broken")])
        self.assertEqual(result["disposition"], "fail", "FAIL a FAILURE check must fail the row")
        self.assertEqual(result["failures"], ["bad: broken"])
        print("CONTROL required-failure: FAIL tools-list bad: broken")

    def test_missing_or_empty_result_fails(self):
        for case, checks in (("missing", None), ("empty", [])):
            with self.subTest(case=case):
                result = conformance.disposition(row("tools-list"), checks)
                self.assertEqual(result["disposition"], "fail", f"FAIL {case} result must fail")
                self.assertIn("no result", result["reason"])
                print(f"CONTROL {case}-result: FAIL no result")

    def test_no_success_fails(self):
        result = conformance.disposition(row("http-standard-headers", "client"),
                                         [check("SKIPPED"), check("INFO"), check("WARNING")])
        self.assertEqual(result["disposition"], "fail", "FAIL a row with no SUCCESS check must not pass")
        self.assertIn("no successful check", result["reason"])
        print("CONTROL no-success: FAIL no successful check")

    def test_unknown_status_fails(self):
        result = conformance.disposition(row("tools-list"), [check("SUCCESS"), check("PASSED", "odd")])
        self.assertEqual(result["disposition"], "fail")
        self.assertIn("unknown check status", result["reason"])
        print("CONTROL unknown-status: FAIL unknown check status")

    def test_unadvertised_required_not_applicable(self):
        for checks in ([check("SUCCESS")], [check("FAILURE", "x")], None):
            with self.subTest(observed=checks):
                result = conformance.disposition(row("auth/metadata-default", "client"), checks)
                self.assertEqual(result["disposition"], "not-applicable")
                self.assertIn("OAuth", result["reason"])
                self.assertIn(result["observation"], {"pass", "fail", "missing"})
        print("CONTROL unadvertised-required: FAIL never counted as pass")

    def test_unscored_never_pass(self):
        cases = (row("tasks-lifecycle", "server", "extension"), row("json-schema-2020-12", "server", "pending"),
                 row("auth/dpop", "client", "extension"),
                 row("json-schema-2020-12-preservation", "client", "added-after-release"))
        for value in cases:
            with self.subTest(name=value["name"]):
                result = conformance.disposition(value, [check("SUCCESS")])
                self.assertEqual(result["disposition"], "not-applicable", f"FAIL unscored {value['name']} counted")
                self.assertEqual(result["observation"], "pass")
                self.assertIn(value["scoring"], result["reason"])
        advertised = conformance.disposition(row("json-schema-2020-12", "server", "pending"), [check("SUCCESS")])
        unadvertised = conformance.disposition(row("tasks-lifecycle", "server", "extension"), [check("SUCCESS")])
        self.assertTrue(advertised["needs-local-test"])
        self.assertFalse(unadvertised["needs-local-test"])
        print("CONTROL unscored: FAIL unscored success is not a pass")

    def test_unexpected_result_fails(self):
        rows = [row("tools-list")]
        dispositions, errors = conformance.reconcile(rows, {"server": {"tools-list": [check("SUCCESS")],
                                                                       "invented": [check("SUCCESS")]},
                                                            "client": {}})
        self.assertEqual([value["disposition"] for value in dispositions], ["pass"])
        self.assertEqual(errors, ["unexpected server result: invented"])
        self.assertEqual(conformance.exit_status(dispositions, errors), 1)
        print("CONTROL unexpected-result: FAIL unexpected server result")

    def test_duplicate_result_fails(self):
        with tempfile.TemporaryDirectory(prefix="mcp-conformance-") as directory:
            base = Path(directory)
            write_result(base, "server-tools-list-2026-11-30T10-00-00-000Z", [check("SUCCESS")])
            write_result(base, "server-tools-list-2026-11-30T10-00-01-000Z", [check("SUCCESS")])
            with self.assertRaisesRegex(ValueError, "duplicate result: tools-list"):
                conformance.collect_results(base, "server")
        print("CONTROL duplicate-result: FAIL duplicate result")

    def test_collect_results_names(self):
        with tempfile.TemporaryDirectory(prefix="mcp-conformance-") as directory:
            base = Path(directory)
            write_result(base / "server", "server-input-required-result-basic-elicitation-2026-11-30T10-00-00-000Z",
                         [check("SUCCESS")])
            write_result(base / "client", "auth/metadata-default-2026-11-30T10-00-00-000Z", [check("FAILURE")])
            write_result(base / "client", "tools_call-2026-11-30T10-00-00-000Z", [check("SUCCESS")])
            self.assertEqual(list(conformance.collect_results(base / "server", "server")),
                             ["input-required-result-basic-elicitation"])
            self.assertEqual(sorted(conformance.collect_results(base / "client", "client")),
                             ["auth/metadata-default", "tools_call"])
            write_result(base / "client", "request-metadata-2026-11-30T10-00-00-000Z", "{not json")
            with self.assertRaisesRegex(ValueError, "unreadable result: request-metadata"):
                conformance.collect_results(base / "client", "client")
        print("CONTROL unreadable-result: FAIL unreadable result")

    def test_inventory_counts(self):
        rows = conformance.load_rows(inventory_rows())
        self.assertEqual(len(rows), 89)
        broken = inventory_rows()[:-1]
        with self.assertRaisesRegex(ValueError, "inventory class counts"):
            conformance.load_rows(broken)
        with self.assertRaisesRegex(ValueError, "inventory class counts"):
            conformance.load_rows(inventory_rows() + [row("extra")])
        print("CONTROL inventory-counts: FAIL inventory class counts")

    def test_advertisement_covers_inventory(self):
        rows = conformance.load_rows(inventory_rows())
        self.assertEqual(conformance.advertisement_errors(rows, conformance.UNADVERTISED), [])
        planted = dict(conformance.UNADVERTISED)
        planted[("server", "invented")] = "plant"
        self.assertEqual(conformance.advertisement_errors(rows, planted), ["unadvertised entry not in inventory: server invented"])
        print("CONTROL advertisement: FAIL unadvertised entry not in inventory")

    def test_exit_status(self):
        passing = [conformance.disposition(row("tools-list"), [check("SUCCESS")]),
                   conformance.disposition(row("auth/dpop", "client", "extension"), [check("FAILURE")])]
        self.assertEqual(conformance.exit_status(passing, []), 0)
        failing = passing + [conformance.disposition(row("prompts-list"), [check("FAILURE")])]
        self.assertEqual(conformance.exit_status(failing, []), 1)
        self.assertEqual(conformance.exit_status(passing, ["unexpected client result: x"]), 1)
        print("CONTROL exit-status: FAIL scored failure exits 1")


class TestRunnerBoundary(unittest.TestCase):
    def test_invalid_prepared_copy_rejected(self):
        pin = {"commit": "abc"}
        with tempfile.TemporaryDirectory(prefix="mcp-conformance-") as directory:
            root = Path(directory)
            (root / ".cache/prepared/conformance-abc-invalid-1").mkdir(parents=True)
            with self.assertRaisesRegex(ValueError, "conformance not prepared"):
                conformance.prepared_source(root, pin, verify=lambda *_: None)
            (root / ".cache/prepared/conformance-abc").mkdir()
            (root / ".cache/prepared/conformance-abc/prepared.json").write_text('{"tools": {}}')

            def reject(*_):
                raise ValueError("prepared runner hash mismatch")
            with self.assertRaisesRegex(ValueError, "hash mismatch"):
                conformance.prepared_source(root, pin, verify=reject)
            self.assertEqual(conformance.prepared_source(root, pin, verify=lambda *_: None),
                             root / ".cache/prepared/conformance-abc")
        print("CONTROL invalid-prepared: FAIL conformance not prepared")

    def test_commands_offline(self):
        source = Path("/prepared")
        commands = conformance.runner_commands(source, "http://127.0.0.1:1/mcp", "/bin/client", Path("/out"))
        self.assertEqual([command[:2] for command in commands], [["node", "dist/index.js"]] * 2)
        self.assertEqual([command[2] for command in commands], ["server", "client"])
        for command in commands:
            self.assertFalse({"npm", "npx", "install", "--allow-network"} & set(command))
            self.assertEqual(command[command.index("--requirements") + 1], "2026-07-28")
        env = conformance.go_environment()
        self.assertEqual((env["GOPROXY"], env["GOFLAGS"], env["GOTOOLCHAIN"]), ("off", "-mod=readonly", "local"))
        with self.assertRaisesRegex(ValueError, "whitespace"):
            conformance.runner_commands(source, "http://127.0.0.1:1/mcp", "/bin/a client", Path("/out"))
        print("CONTROL client-path-whitespace: FAIL whitespace")

    def test_server_start_timeout(self):
        silent = [sys.executable, "-c", "import time; time.sleep(30)"]
        with self.assertRaisesRegex(ValueError, "fixture server printed no URL"):
            conformance.start_server(silent, timeout=0.5)
        print("CONTROL server-silent: FAIL fixture server printed no URL")
        talking = [sys.executable, "-c", "print('url=http://127.0.0.1:9/mcp', flush=True); import time; time.sleep(30)"]
        process, url = conformance.start_server(talking, timeout=10)
        try:
            self.assertEqual(url, "http://127.0.0.1:9/mcp")
            self.assertIsNone(process.poll())
        finally:
            conformance.stop_server(process)
        self.assertIsNotNone(process.poll())

    def test_report_lines_name_every_row(self):
        values = [conformance.disposition(row("tools-list"), [check("FAILURE", "x", "m")]),
                  conformance.disposition(row("auth/dpop", "client", "extension"), None)]
        output = io.StringIO()
        with contextlib.redirect_stdout(output):
            conformance.print_report(values, ["unexpected client result: y"])
        text = output.getvalue()
        self.assertIn("FAIL server tools-list", text)
        self.assertIn("N/A client auth/dpop", text)
        self.assertIn("FAIL reconciliation: unexpected client result: y", text)


if __name__ == "__main__":
    unittest.main(verbosity=2)
