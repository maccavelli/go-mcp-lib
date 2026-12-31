"""Local CI/CD contract (0002 MADR LC01-LC16): profile, graph, scaffold, fleet and readiness.

Every case runs on scratch fixtures or mocks; no unit test starts a fleet or heavy job.
Each negative control prints a CONTROL line naming the rejected input.
"""

from __future__ import annotations

import contextlib
import copy
import io
import json
import os
from pathlib import Path
import re
import stat
import subprocess
import sys
import tempfile
import threading
import time
import unittest
from unittest.mock import patch

import cicd_profile
import cicd_runtime
import cicd_scaffold
import gate_common
import make_tasks

ROOT = Path(__file__).resolve().parent.parent
PROFILE = ROOT / "tools/cicd-profile.json"
GIT_ENV = {"GIT_AUTHOR_NAME": "fixture", "GIT_AUTHOR_EMAIL": "fixture@example.invalid",
           "GIT_COMMITTER_NAME": "fixture", "GIT_COMMITTER_EMAIL": "fixture@example.invalid",
           "GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_NOSYSTEM": "1"}


def control(name: str, detail: str) -> None:
    print(f"CONTROL {name}: FAIL {detail}")


def write_lf(path: Path, text: str) -> None:
    """Write text byte-exact LF on every host: the scaffold's managed section is compared as bytes."""
    path.write_text(text, newline="\n")


def real_profile() -> dict:
    return json.loads(PROFILE.read_text())


def git(repo: Path, *args: str, stdin: str | None = None) -> str:
    # stdin is sent as LF bytes: text mode would write CRLF on Windows and `git mktag` rejects that (0034 W12)
    data = None if stdin is None else stdin.encode()
    result = subprocess.run(["git", "-C", str(repo), *args], input=data, capture_output=True,
                            env={**os.environ, **GIT_ENV}, check=True)
    return result.stdout.decode().strip()


def fixture_repo(root: Path, files: dict[str, str]) -> tuple[Path, str]:
    """A local repository with one commit, created through plumbing (no hooks, no remote)."""
    root.mkdir(parents=True, exist_ok=True)
    git(root, "init", "--quiet")
    return root, commit_files(root, files)


def commit_files(root: Path, files: dict[str, str], parent: str | None = None) -> str:
    for relative, body in files.items():
        path = root / relative
        path.parent.mkdir(parents=True, exist_ok=True)
        write_lf(path, body)
    git(root, "add", "--all")
    tree = git(root, "write-tree")
    args = ["commit-tree", tree] + (["-p", parent] if parent else [])
    commit = git(root, *args, stdin="fixture\n")
    git(root, "update-ref", "HEAD", commit)
    return commit


def tree_state(root: Path) -> dict[str, tuple]:
    """Bytes, mode, link target and mtime of every path, for no-op proofs."""
    state = {}
    for directory, names, files in os.walk(root):
        names[:] = sorted(name for name in names if name != ".git")
        for name in sorted(names + files):
            path = Path(directory) / name
            info = path.lstat()
            body = os.readlink(path) if path.is_symlink() else (path.read_bytes() if path.is_file() else b"")
            state[str(path.relative_to(root))] = (body, info.st_mode, info.st_mtime_ns)
    return state


def passing_results(profile: dict) -> list[dict]:
    return [dict(cell, status="pass", duration=1.0) for cell in cicd_profile.required_cells(profile)]


class TestLC01LocalBoundary(unittest.TestCase):
    def test_snapshot_identity_ignores_remote_and_upstream_files(self):
        with tempfile.TemporaryDirectory(prefix="mcp-lc01-") as temporary:
            repo, commit = fixture_repo(Path(temporary) / "repo", {"Makefile": "x\n", "tools/cicd-profile.json": "{}\n",
                                                                   ".github/workflows/verify.yml": "on: push\n"})
            self.assertEqual(git(repo, "remote"), "", "fixture must have no remote")
            paths = ["Makefile", "tools/cicd-profile.json"]
            before = cicd_runtime.input_hashes(repo, commit, paths)
            self.assertEqual(set(before), set(paths))
            changed = commit_files(repo, {".github/workflows/verify.yml": "on: pull_request\n"}, commit)
            self.assertEqual(cicd_runtime.input_hashes(repo, changed, paths), before,
                             "FAIL upstream workflow content changed the local policy identity")
            snapshot = Path(temporary) / "snapshot"
            cicd_runtime.snapshot(repo, changed, snapshot)
            self.assertEqual(git(snapshot, "rev-parse", "HEAD"), changed)
            self.assertEqual(git(snapshot, "remote"), "", "FAIL snapshot keeps a remote")
            self.assertEqual(git(snapshot, "status", "--porcelain"), "")

    def test_policy_and_selection_exclude_upstream_configuration(self):
        profile = real_profile()
        inputs = profile["receipt"]["policy-inputs"]
        self.assertFalse([path for path in inputs if path.startswith(".github")], "FAIL forge files are local policy inputs")
        leaves = cicd_profile.resolve(profile, ["preflight"])
        self.assertTrue(leaves)
        for name in ("cicd_profile.py", "cicd_runtime.py", "cicd_receipt.py", "cicd_scaffold.py", "cicd_cell.py", "preflight.py"):
            source = (ROOT / "scripts" / name).read_text()
            for forbidden in ("api.github.com", '"push"', '"gh"', ".github/"):
                self.assertNotIn(forbidden, source, f"FAIL {name} depends on an upstream service: {forbidden}")
        control("lc01-upstream", "forge file and service references are excluded from local policy")


class TestLC02Ownership(unittest.TestCase):
    def test_apply_preserves_product_targets_and_rejects_duplicates(self):
        makefile = (ROOT / "Makefile").read_text()
        self.assertEqual(cicd_scaffold.ownership_errors(makefile), [], "FAIL real Makefile ownership")
        self.assertIn("pre-add-check: _local-checks\n", makefile, "FAIL hook-discovered literal target lost")
        managed = cicd_scaffold.section(makefile)
        self.assertIsNotNone(managed)
        cases = {
            "duplicate-section": (makefile + "\n" + managed, "duplicate managed section"),
            "duplicate-target": (makefile + "\npreflight:\n\t$(PYTHON) scripts/other.py\n", "conflicting definition of managed target preflight"),
            "second-runner": (makefile + "\nextra: _local-checks\n\tpython3 scripts/gates.py\n", "expected one dispatcher recipe"),
        }
        for name, (body, reason) in cases.items():
            with self.subTest(case=name):
                errors = cicd_scaffold.ownership_errors(body)
                self.assertTrue(any(reason in error for error in errors), f"FAIL {name} not rejected for its reason: {errors}")
                control(f"lc02-{name}", reason)

    def test_hooks_and_owner_tools_are_never_written(self):
        sources = "".join((ROOT / "scripts" / name).read_text() for name in
                          ("cicd_profile.py", "cicd_runtime.py", "cicd_receipt.py", "cicd_scaffold.py", "cicd_cell.py", "preflight.py"))
        for forbidden in ("core.hooksPath", "hooks/pre-push", ".global-git-hooks", "go install golang.org/x/vuln", "go env -w"):
            self.assertNotIn(forbidden, sources, f"FAIL CI/CD tooling touches owner-managed {forbidden}")
        with tempfile.TemporaryDirectory(prefix="mcp-lc02-") as temporary:
            root = Path(temporary)
            write_lf(root / "Makefile", (ROOT / "Makefile").read_text().replace("race: _local-checks", "race: _local-checks\n# product override", 1))
            (root / "hooks").mkdir()
            (root / "hooks/pre-push").write_text("owner hook\n")
            (root / "tools").mkdir()
            write_lf(root / "tools/cicd-managed.json", (ROOT / "tools/cicd-managed.json").read_text())
            before = tree_state(root)
            cicd_scaffold.apply(root, state=root / ".state")
            after = tree_state(root)
            after = {key: value for key, value in after.items() if not key.startswith(".state")}
            self.assertEqual(after, before, "FAIL apply changed product or owner files")


class TestLC03StandardsCoverage(unittest.TestCase):
    def test_real_profile_covers_every_area(self):
        profile = real_profile()
        self.assertEqual(cicd_profile.validate_profile(profile), [])
        self.assertEqual(cicd_profile.ledger_errors(profile, ROOT), [])
        areas = {row["area"] for row in profile["obligations"]}
        self.assertEqual(areas, set(cicd_profile.AREAS))
        incomplete = [row["id"] for row in profile["obligations"] if row["applicability"] == "incomplete"]
        self.assertEqual(incomplete, [], "FAIL required obligation without implementation")

    def test_planted_omissions_are_reported(self):
        profile = real_profile()
        plants = {}
        omitted_area = copy.deepcopy(profile)
        omitted_area["obligations"] = [row for row in omitted_area["obligations"] if row["area"] != "Formatting"]
        plants["omitted-area"] = omitted_area
        no_reason = copy.deepcopy(profile)
        row = next(row for row in no_reason["obligations"] if row["applicability"] != "required")
        row.pop("reason")
        plants["inapplicable-without-reason"] = no_reason
        omitted_module = copy.deepcopy(profile)
        omitted_module["modules"].pop("generator")
        plants["omitted-module"] = omitted_module
        omitted_gate = copy.deepcopy(profile)
        omitted_gate["aliases"].pop("coverage-check")
        plants["omitted-gate"] = omitted_gate
        missing_case = copy.deepcopy(profile)
        next(row for row in missing_case["obligations"] if row["applicability"] == "required")["acceptance"] = "scripts/test_cicd_contract.py::TestLC99Invented"
        plants["missing-case"] = missing_case
        incomplete = copy.deepcopy(profile)
        incomplete["obligations"][0]["applicability"] = "incomplete"
        plants["incomplete"] = incomplete
        reasons = {"omitted-area": "no obligation for area 'Formatting'", "inapplicable-without-reason": "without a reason",
                   "omitted-module": "differ from the gated modules", "omitted-gate": "Make goals and profile aliases differ",
                   "missing-case": "TestLC99Invented is not defined", "incomplete": "incomplete obligation"}
        for name, plant in plants.items():
            with self.subTest(plant=name):
                errors = cicd_profile.validate_profile(plant) + cicd_profile.ledger_errors(plant, ROOT)
                self.assertTrue(any(reasons[name] in error for error in errors), f"FAIL {name} not reported for its reason: {errors}")
                control(f"lc03-{name}", reasons[name])

    def test_acceptance_inventory_registers_every_lc_and_ci_owner(self):
        import acceptance_inventory
        pins = json.loads((ROOT / "tools/versions.json").read_text())
        built = acceptance_inventory.build_inventory(ROOT, pins)
        rows = {row["id"]: row for row in built["obligations"]}
        for number in range(1, 17):
            self.assertIn(f"LC{number:02}", rows, "FAIL LC row not registered")
        self.assertEqual(acceptance_inventory.owner_errors(ROOT, built), [])
        with tempfile.TemporaryDirectory(prefix="mcp-lc03-") as temporary:
            scratch = Path(temporary)
            (scratch / "scripts").mkdir()
            for path in (ROOT / "scripts").glob("test_*.py"):
                body = path.read_text()
                if path.name == "test_cicd_receipt.py":
                    body = body.replace("class TestCI07FleetLifecycle", "class Renamed")
                (scratch / "scripts" / path.name).write_text(body)
            errors = acceptance_inventory.owner_errors(scratch, built)
            self.assertTrue(any("TestCI07FleetLifecycle" in error for error in errors), errors)
            (scratch / "tools").mkdir()
            (scratch / acceptance_inventory.INVENTORY).write_text(json.dumps(built))
            with patch.object(acceptance_inventory, "build_inventory", return_value=built), \
                    contextlib.redirect_stdout(io.StringIO()) as output:
                self.assertGreater(acceptance_inventory.check_inventory(scratch, pins), 0, "FAIL inventory gate passed a missing owner")
            self.assertIn("TestCI07FleetLifecycle", output.getvalue())
            control("lc03-missing-owner-test", errors[0])

    def test_unknown_fields_and_versions_are_rejected(self):
        for name, mutate in (("unknown-top", lambda doc: doc.update(extra=1)),
                             ("misspelled-role-field", lambda doc: doc["roles"]["windows-native"].update(rcae=True)),
                             ("unsupported-version", lambda doc: doc.update(version=2)),
                             ("wrong-schema", lambda doc: doc.update(schema="other"))):
            profile = real_profile()
            mutate(profile)
            with self.subTest(case=name):
                errors = cicd_profile.validate_profile(profile)
                self.assertTrue(errors, f"FAIL {name} accepted")
                control(f"lc03-{name}", errors[0])


class ScaffoldFixture:
    def make(self, temporary: str) -> tuple[Path, Path]:
        root = Path(temporary) / "repo"
        (root / "tools").mkdir(parents=True)
        write_lf(root / "Makefile", (ROOT / "Makefile").read_text())
        write_lf(root / "tools/cicd-managed.json", (ROOT / "tools/cicd-managed.json").read_text())
        (root / "README.md").write_text("unrelated\n")
        return root, Path(temporary) / "state"


class TestFixtureMakefilesAreLF(unittest.TestCase, ScaffoldFixture):
    """0034 W1, W2: fixtures are byte-exact LF on every host."""

    def test_fixture_makefile_bytes_carry_no_carriage_return(self):
        with tempfile.TemporaryDirectory(prefix="mcp-w1-") as temporary:
            committed, _ = fixture_repo(Path(temporary) / "committed", {"Makefile": "a:\n\tb\n", "tools/x.json": "{}\n"})
            made, _ = self.make(temporary)
            for name, path in (("commit_files", committed / "Makefile"), ("write_lf", made / "Makefile"),
                               ("record", made / "tools/cicd-managed.json")):
                with self.subTest(writer=name):
                    self.assertNotIn(b"\r", path.read_bytes(), f"FAIL {name} wrote a carriage return")

    def test_the_fixture_scaffold_is_clean(self):
        with tempfile.TemporaryDirectory(prefix="mcp-w1-") as temporary:
            root, state = self.make(temporary)
            self.assertEqual(cicd_scaffold.ownership_errors((root / "Makefile").read_text()), [])
            self.assertEqual(cicd_scaffold.inspect(root, state=state)["status"], "clean")


class TestLC02CRLFRefusal(unittest.TestCase, ScaffoldFixture):
    """0034 W7: a CRLF Makefile is refused by name, with nothing written."""

    def test_crlf_makefile_is_refused_by_name(self):
        reason = "Makefile has CRLF line endings; the managed section is byte-exact LF"
        with tempfile.TemporaryDirectory(prefix="mcp-w7-") as temporary:
            root, state = self.make(temporary)
            makefile = root / "Makefile"
            makefile.write_bytes(makefile.read_bytes().replace(b"\n", b"\r\n"))
            before = tree_state(root)
            report = cicd_scaffold.inspect(root, state=state)
            self.assertEqual(report["status"], "invalid", f"FAIL CRLF Makefile not refused: {report}")
            self.assertIn(reason, report["error"])
            self.assertNotIn("found", report["error"], "FAIL the misleading recipe count is back")
            with self.assertRaises(cicd_scaffold.ScaffoldError) as error:
                cicd_scaffold.apply(root, state=state)
            self.assertEqual(str(error.exception), reason)
            self.assertEqual(tree_state(root), before, "FAIL a refused CRLF Makefile was written")
            self.assertFalse(state.exists(), "FAIL a refused CRLF Makefile created state")
            control("lc02-crlf-makefile", reason)


class TestLC02CRLFNamedEverywhere(unittest.TestCase, ScaffoldFixture):
    """0034 W16: inspect and rollback name the CRLF reason too, not "missing" or "changed during application"."""

    reason = "Makefile has CRLF line endings; the managed section is byte-exact LF"

    @staticmethod
    def to_crlf(makefile: Path) -> None:
        makefile.write_bytes(makefile.read_bytes().replace(b"\n", b"\r\n"))

    def test_inspect_names_crlf_when_there_is_no_managed_section(self):
        with tempfile.TemporaryDirectory(prefix="mcp-w17-") as temporary:
            root, state = self.make(temporary)
            text = (root / "Makefile").read_text()
            write_lf(root / "Makefile", text.replace(cicd_scaffold.section(text), ""))
            self.to_crlf(root / "Makefile")
            before = tree_state(root)
            report = cicd_scaffold.inspect(root, state=state)
            self.assertEqual(report["status"], "invalid", f"FAIL CRLF Makefile without a section reported as {report['status']}")
            self.assertIn(self.reason, report["error"])
            self.assertEqual(tree_state(root), before, "FAIL inspect wrote")
            control("w17-inspect-crlf", report["error"])

    def test_rollback_names_crlf(self):
        with tempfile.TemporaryDirectory(prefix="mcp-w17-") as temporary:
            root, state = self.make(temporary)
            upgraded = cicd_scaffold.TEMPLATES["1.0.0"].replace("cicd-inspect", "cicd-inspect cicd-report")
            templates = {**cicd_scaffold.TEMPLATES, "1.1.0": upgraded}
            with patch.dict(cicd_scaffold.TEMPLATES, templates), \
                    patch.object(cicd_scaffold, "MIGRATIONS", {("1.0.0", "1.1.0"), ("1.1.0", "1.0.0")}):
                cicd_scaffold.migrate(root, "1.1.0", state=state)
                self.to_crlf(root / "Makefile")
                before = tree_state(root)
                with self.assertRaises(cicd_scaffold.ScaffoldError) as error:
                    cicd_scaffold.rollback(root, state=state)
                self.assertEqual(str(error.exception), self.reason)
                self.assertEqual(tree_state(root), before, "FAIL a refused CRLF rollback wrote")
                control("w17-rollback-crlf", self.reason)


class TestLC02ApplyWritesLF(unittest.TestCase, ScaffoldFixture):
    """0034 W10: a real apply writes byte-exact LF even where text mode translates newlines (Windows)."""

    def test_apply_writes_no_carriage_return_under_newline_translation(self):
        real = Path.write_text

        def translating(path, data, encoding=None, errors=None, newline=None):
            # What Windows does for newline=None: "\n" becomes "\r\n". An explicit newline is honoured.
            if newline is None:
                data = data.replace("\n", "\r\n")
                newline = ""
            return real(path, data, encoding=encoding, errors=errors, newline=newline)

        with tempfile.TemporaryDirectory(prefix="mcp-w10-") as temporary:
            root, state = self.make(temporary)
            text = (root / "Makefile").read_text()
            stripped = text.replace(cicd_scaffold.section(text), "")
            write_lf(root / "Makefile", stripped)
            (root / "tools/cicd-managed.json").unlink()
            with patch.object(Path, "write_text", translating):
                result = cicd_scaffold.apply(root, state=state)
            self.assertIn("Makefile", result["changed"])
            for name in ("Makefile", "tools/cicd-managed.json"):
                self.assertNotIn(b"\r", (root / name).read_bytes(), f"FAIL apply wrote a carriage return into {name}")
            self.assertEqual(cicd_scaffold.inspect(root, state=state)["status"], "clean")
            control("lc02-apply-lf", "apply wrote CRLF")


class TestLC04Idempotence(unittest.TestCase, ScaffoldFixture):
    def test_inspection_and_repeated_application_write_nothing(self):
        with tempfile.TemporaryDirectory(prefix="mcp-lc04-") as temporary:
            root, state = self.make(temporary)
            os.symlink("README.md", root / "link")
            before = tree_state(root)
            report = cicd_scaffold.inspect(root, state=state)
            self.assertEqual(report["status"], "clean", report)
            self.assertEqual(tree_state(root), before, "FAIL inspection wrote")
            self.assertFalse(state.exists(), "FAIL inspection created state")
            for attempt in (1, 2):
                result = cicd_scaffold.apply(root, state=state)
                self.assertEqual(result["changed"], [], f"FAIL apply {attempt} changed files")
                self.assertEqual(tree_state(root), before, f"FAIL apply {attempt} touched bytes, modes, links or mtimes")

    def test_first_application_then_noop(self):
        with tempfile.TemporaryDirectory(prefix="mcp-lc04-") as temporary:
            root, state = self.make(temporary)
            text = (root / "Makefile").read_text()
            write_lf(root / "Makefile", text.replace(cicd_scaffold.section(text), ""))
            (root / "tools/cicd-managed.json").unlink()
            self.assertEqual(cicd_scaffold.inspect(root, state=state)["status"], "missing")
            first = cicd_scaffold.apply(root, state=state)
            self.assertEqual(sorted(first["changed"]), ["Makefile", "tools/cicd-managed.json"])
            after_first = tree_state(root)
            self.assertEqual(cicd_scaffold.apply(root, state=state)["changed"], [])
            self.assertEqual(tree_state(root), after_first, "FAIL second application is not a filesystem no-op")
            self.assertEqual(cicd_scaffold.ownership_errors((root / "Makefile").read_text()), [])


class TestLC05Drift(unittest.TestCase, ScaffoldFixture):
    def test_override_survives_and_conflict_stops_publication(self):
        with tempfile.TemporaryDirectory(prefix="mcp-lc05-") as temporary:
            root, state = self.make(temporary)
            makefile = root / "Makefile"
            write_lf(makefile, makefile.read_text() + "\n# repository override\nlocal-target: _local-checks\n")
            before = tree_state(root)
            self.assertEqual(cicd_scaffold.apply(root, state=state)["changed"], [])
            self.assertEqual(tree_state(root), before, "FAIL override outside the managed section rewritten")
            text = makefile.read_text()
            body = cicd_scaffold.section(text)
            write_lf(makefile, text.replace(body, body.replace("preflight", "preflight user-edit", 1)))
            edited = makefile.read_text()
            report = cicd_scaffold.inspect(root, state=state)
            self.assertEqual(report["status"], "conflict")
            self.assertIn("user-edit", report["diff"])
            with self.assertRaisesRegex(cicd_scaffold.ScaffoldError, "conflict") as error:
                cicd_scaffold.apply(root, state=state)
            self.assertIn("+", str(error.exception), "FAIL conflict without a concrete diff")
            self.assertEqual(makefile.read_text(), edited, "FAIL user content lost")
            control("lc05-managed-edit", "conflicting managed edit stopped publication")

    def test_concurrent_base_change_is_detected_before_publish(self):
        with tempfile.TemporaryDirectory(prefix="mcp-lc05-") as temporary:
            root, state = self.make(temporary)
            text = (root / "Makefile").read_text()
            write_lf(root / "Makefile", text.replace(cicd_scaffold.section(text), ""))
            original = cicd_scaffold.read_base

            def racing(path):
                body = original(path)
                if path.name == "Makefile":
                    path.write_text(path.read_text() + "# concurrent\n")
                return body
            with patch.object(cicd_scaffold, "read_base", side_effect=racing), \
                    self.assertRaisesRegex(cicd_scaffold.ScaffoldError, "changed during application"):
                cicd_scaffold.apply(root, state=state)
            self.assertTrue((root / "Makefile").read_text().endswith("# concurrent\n"), "FAIL concurrent edit lost")
            control("lc05-base-change", "concurrent base change stopped publication")


class TestLC06FailureRecovery(unittest.TestCase, ScaffoldFixture):
    def test_invalid_records_and_unsafe_paths_fail_with_evidence(self):
        with tempfile.TemporaryDirectory(prefix="mcp-lc06-") as temporary:
            root, state = self.make(temporary)
            record = root / "tools/cicd-managed.json"
            good = record.read_text()
            outside = Path(temporary) / "outside"
            outside.write_text("x\n")
            cases = {
                "malformed": lambda: record.write_text("{"),
                "unsupported": lambda: record.write_text(good.replace('"version": 1', '"version": 99')),
                "path-escape": lambda: record.write_text(good.replace('"path": "Makefile"', '"path": "../Makefile"')),
                "absolute": lambda: record.write_text(good.replace('"path": "Makefile"', '"path": "/etc/Makefile"')),
                "external-symlink": lambda: (root / "Makefile").unlink() or os.symlink(outside, root / "Makefile"),
            }
            for name, plant in cases.items():
                with self.subTest(case=name):
                    record.write_text(good)
                    if (root / "Makefile").is_symlink():
                        (root / "Makefile").unlink()
                        write_lf(root / "Makefile", (ROOT / "Makefile").read_text())
                    plant()
                    before = tree_state(root)
                    with self.assertRaises(cicd_scaffold.ScaffoldError) as error:
                        cicd_scaffold.apply(root, state=state)
                    self.assertEqual(tree_state(root), before, f"FAIL {name} partially published")
                    self.assertEqual(outside.read_text(), "x\n")
                    control(f"lc06-{name}", str(error.exception))

    def test_denied_write_and_interruption_keep_recoverable_state(self):
        with tempfile.TemporaryDirectory(prefix="mcp-lc06-") as temporary:
            root, state = self.make(temporary)
            text = (root / "Makefile").read_text()
            stripped = text.replace(cicd_scaffold.section(text), "")
            write_lf(root / "Makefile", stripped)
            with patch.object(cicd_scaffold.os, "replace", side_effect=PermissionError("denied fixture")), \
                    self.assertRaisesRegex(cicd_scaffold.ScaffoldError, "denied"):
                cicd_scaffold.apply(root, state=state)
            self.assertEqual((root / "Makefile").read_text(), stripped, "FAIL denied write changed the file")
            self.assertTrue(cicd_scaffold.journal_path(state).exists(), "FAIL no recoverable journal retained")
            self.assertEqual(cicd_scaffold.inspect(root, state=state)["status"], "interrupted")
            with self.assertRaisesRegex(cicd_scaffold.ScaffoldError, "interrupted"):
                cicd_scaffold.apply(root, state=state)
            control("lc06-denied-write", "journal retained; further application refused")
            self.assertTrue(cicd_scaffold.readiness_errors(root, state=state), "FAIL readiness with an interrupted application")
            cicd_scaffold.recover(root, state=state)
            self.assertFalse(cicd_scaffold.journal_path(state).exists())
            self.assertEqual((root / "Makefile").read_text(), stripped, "FAIL recovery overwrote content")
            (root / "README.md").write_text("later user edit\n")
            cicd_scaffold.apply(root, state=state)
            self.assertEqual((root / "README.md").read_text(), "later user edit\n")
            self.assertEqual(cicd_scaffold.inspect(root, state=state)["status"], "clean")

    def test_killed_process_mid_publication(self):
        with tempfile.TemporaryDirectory(prefix="mcp-lc06-") as temporary:
            root, state = self.make(temporary)
            text = (root / "Makefile").read_text()
            write_lf(root / "Makefile", text.replace(cicd_scaffold.section(text), ""))
            calls = []
            real_replace = os.replace

            def die_after_first(source, target):
                calls.append(target)
                real_replace(source, target)
                if len(calls) == 1:
                    raise KeyboardInterrupt("killed fixture")
            with patch.object(cicd_scaffold.os, "replace", side_effect=die_after_first), self.assertRaises(KeyboardInterrupt):
                cicd_scaffold.apply(root, state=state)
            self.assertEqual(cicd_scaffold.inspect(root, state=state)["status"], "interrupted")
            self.assertTrue(cicd_scaffold.readiness_errors(root, state=state))
            cicd_scaffold.recover(root, state=state)
            self.assertEqual(cicd_scaffold.inspect(root, state=state)["status"], "clean", "FAIL recovery did not finish publication")
            control("lc06-killed", "interrupted publication detected and recovered")

    def test_concurrent_application_is_rejected(self):
        with tempfile.TemporaryDirectory(prefix="mcp-lc06-") as temporary:
            root, state = self.make(temporary)
            state.mkdir()
            (state / "apply.lock").write_text(f"pid={os.getpid()}\n")
            with self.assertRaisesRegex(cicd_scaffold.ScaffoldError, "concurrent"):
                cicd_scaffold.apply(root, state=state)
            self.assertTrue((state / "apply.lock").exists(), "FAIL another application's lock removed")
            control("lc06-concurrent", "concurrent application rejected")


class TestLC07Migration(unittest.TestCase, ScaffoldFixture):
    def test_upgrade_then_rollback_preserves_unrelated_edits(self):
        with tempfile.TemporaryDirectory(prefix="mcp-lc07-") as temporary:
            root, state = self.make(temporary)
            original = (root / "Makefile").read_text()
            upgraded = cicd_scaffold.TEMPLATES["1.0.0"].replace("cicd-inspect", "cicd-inspect cicd-report")
            templates = {**cicd_scaffold.TEMPLATES, "1.1.0": upgraded}
            with patch.dict(cicd_scaffold.TEMPLATES, templates), \
                    patch.object(cicd_scaffold, "MIGRATIONS", {("1.0.0", "1.1.0"), ("1.1.0", "1.0.0")}):
                cicd_scaffold.migrate(root, "1.1.0", state=state)
                self.assertIn("cicd-report", (root / "Makefile").read_text())
                self.assertEqual(cicd_scaffold.inspect(root, state=state)["status"], "clean")
                makefile = root / "Makefile"
                write_lf(makefile, "# unrelated concurrent edit\n" + makefile.read_text())
                cicd_scaffold.rollback(root, state=state)
                self.assertEqual(makefile.read_text(), "# unrelated concurrent edit\n" + original,
                                 "FAIL rollback lost the unrelated edit or the prior managed state")
                record = json.loads((root / "tools/cicd-managed.json").read_text())
                self.assertEqual(record["scaffold-version"], "1.0.0")
                with self.assertRaisesRegex(cicd_scaffold.ScaffoldError, "unsupported migration"):
                    cicd_scaffold.migrate(root, "9.9.9", state=state)
                control("lc07-unsupported", "unsupported migration rejected")
                with self.assertRaisesRegex(cicd_scaffold.ScaffoldError, "no recorded prior"):
                    cicd_scaffold.rollback(root, state=state)
                control("lc07-no-prior", "rollback without recorded prior state rejected")


class TestLC08HonestReadiness(unittest.TestCase):
    def test_complete_results_certify(self):
        profile = real_profile()
        self.assertEqual(cicd_profile.certify(profile, passing_results(profile)), [])
        cells = cicd_profile.required_cells(profile)
        roles = {cell["role"] for cell in cells}
        self.assertEqual(roles, {"darwin-session", "linux-standalone", "windows-native"})
        baseline = [cell for cell in cells if cell["leaf"] == "test"]
        self.assertEqual(len(baseline), 3 * 1 * 2, "FAIL three environment cells times one compiler times two modules")
        race = [cell for cell in cells if cell["leaf"] == "race"]
        self.assertEqual({(cell["role"], cell["go"]) for cell in race},
                         {(role, "1.27.5") for role in ("darwin-session", "linux-standalone", "windows-native")})

    def test_compiler_versions_collapse_equal_pins(self):
        """0020 S22: equal floor and preferred are one compiler; unequal are the floor then the preferred."""
        self.assertEqual(cicd_profile.compiler_versions("1.27.5", "1.27.5"), ["1.27.5"])
        self.assertEqual(cicd_profile.compiler_versions("1.27.0", "1.27.5"), ["1.27.0", "1.27.5"])

    def test_floor_below_preferred_keeps_two_compilers(self):
        profile = copy.deepcopy(real_profile())
        profile["go"]["floor"] = "1.27.0"
        cells = cicd_profile.required_cells(profile)
        baseline = [cell for cell in cells if cell["leaf"] == "test"]
        self.assertEqual(len(baseline), 3 * 2 * 2, "FAIL three environment cells times two compilers times two modules")
        self.assertEqual({cell["go"] for cell in baseline}, {"1.27.0", "1.27.5"})
        race = [cell for cell in cells if cell["leaf"] == "race"]
        self.assertEqual({cell["go"] for cell in race}, {"1.27.5"}, "FAIL race runs at the preferred Go only")
        self.assertEqual(cicd_profile.certify(profile, passing_results(profile)), [])

    def test_every_incomplete_or_wrong_result_prevents_readiness(self):
        profile = real_profile()

        def mutate(change):
            results = passing_results(profile)
            change(results)
            return results
        plants = {
            "missing-module": lambda rs: rs.remove(next(r for r in rs if r["module"] == "generator")),
            "wrong-architecture": lambda rs: rs[0].update(platform="linux/arm64"),
            "wrong-compiler": lambda rs: next(r for r in rs if r["leaf"] == "test").update(go="1.26.0"),
            "cgo-on-baseline": lambda rs: next(r for r in rs if r["leaf"] == "test").update(cgo="1"),
            "failed": lambda rs: rs[3].update(status="fail"),
            "skipped": lambda rs: rs[4].update(status="skip"),
            "malformed": lambda rs: rs[5].pop("status"),
            "empty-selection": lambda rs: rs.clear(),
            "timeout": lambda rs: rs[6].update(status="timeout"),
            "cancelled-host": lambda rs: [r.update(status="cancelled") for r in rs if r["role"] == "windows-native"],
        }
        for name, plant in plants.items():
            with self.subTest(plant=name):
                errors = cicd_profile.certify(profile, mutate(plant))
                self.assertTrue(errors, f"FAIL {name} certified readiness")
                control(f"lc08-{name}", errors[0])

    def test_failed_formatter_with_empty_output_fails(self):
        pins = json.loads((ROOT / "tools/versions.json").read_text())
        with patch.object(gate_common, "run", return_value=subprocess.CompletedProcess([], 2, "", "")), \
                contextlib.redirect_stdout(io.StringIO()) as output:
            failures = gate_common.precheck(ROOT, "runtime", pins, frozenset({"fmt"}))
        self.assertGreater(failures, 0, "FAIL gofmt exit 2 with empty output passed")
        self.assertIn("gofmt exit 2", output.getvalue())
        control("lc08-gofmt-empty", "nonzero formatter exit with empty output")

    def test_unfinished_skipped_and_malformed_test_streams_fail(self):
        start = json.dumps({"Action": "start", "Package": "p"})
        run = json.dumps({"Action": "run", "Package": "p", "Test": "T"})
        for name, stream in (("unfinished", "\n".join((start, run))),
                             ("skip", "\n".join((start, run, json.dumps({"Action": "skip", "Package": "p", "Test": "T"}),
                                                 json.dumps({"Action": "pass", "Package": "p"})))),
                             ("malformed", start + "\n{not json")):
            with self.subTest(stream=name):
                errors, _ = gate_common.account_tests(stream, {"p"})
                self.assertTrue(errors, f"FAIL {name} stream accepted")

    def test_cell_worker_reports_a_wrong_snapshot_as_a_failed_result_line(self):
        result = subprocess.run([sys.executable, "-B", str(ROOT / "scripts/cicd_cell.py"), "--role", "wsl-linux",
                                 "--commit", "0" * 40, "--tree", "0" * 40, "--offline"],
                                capture_output=True, text=True, timeout=300)
        self.assertEqual(result.returncode, 1, result.stdout + result.stderr)
        lines = [line for line in result.stdout.splitlines() if line.startswith("CICD-CELL-RESULT ")]
        self.assertEqual(len(lines), 1, "FAIL worker emitted no result line")
        report = json.loads(lines[0][len("CICD-CELL-RESULT "):])
        self.assertEqual(report["status"], "fail")
        self.assertTrue(any("snapshot" in error for error in report["errors"]), report["errors"])
        self.assertEqual(report["results"], [], "FAIL cells ran on an unverified snapshot")
        control("lc08-wrong-snapshot", report["errors"][0])

    def test_cell_report_requires_tools_and_terminal_results(self):
        report = {"role": "linux-standalone", "results": [], "tools": {}, "environment": {}}
        errors = cicd_runtime.cell_report_errors(report)
        self.assertTrue(any("tool" in error for error in errors), errors)
        self.assertTrue(any("empty" in error for error in errors), errors)
        control("lc08-missing-tool", errors[0])


class TestLC10RepositoryProfile(unittest.TestCase):
    def test_product_values_live_in_the_profile(self):
        profile = real_profile()
        floor = profile["extensions"]["coverage-floor"]
        self.assertEqual(floor["value"], make_tasks.COVERAGE_FLOOR, "FAIL coverage floor differs from its owner")
        self.assertEqual(floor["applicability"], "required")
        for name in ("cicd_profile.py", "cicd_runtime.py", "cicd_receipt.py", "cicd_scaffold.py"):
            source = (ROOT / "scripts" / name).read_text()
            self.assertNotRegex(source, r"\b80\b", f"FAIL {name} embeds the product coverage floor")
            self.assertNotIn("conformance-", source, f"FAIL {name} embeds product conformance identity")

    def test_missing_extension_or_budget_failure_prevents_readiness(self):
        profile = real_profile()
        missing = copy.deepcopy(profile)
        missing["extensions"].pop("coverage-floor")
        errors = cicd_profile.validate_profile(missing) + cicd_profile.ledger_errors(missing, ROOT)
        self.assertTrue(any("missing repository extension 'coverage-floor'" in error for error in errors),
                        f"FAIL missing required extension not reported: {errors}")
        control("lc10-missing-extension", "missing repository extension 'coverage-floor'")
        results = passing_results(profile)
        next(r for r in results if r["leaf"] == "coverage")["status"] = "fail"
        errors = cicd_profile.certify(profile, results)
        self.assertTrue(errors, "FAIL failed budget certified readiness")
        control("lc10-budget", errors[0])
        unowned = copy.deepcopy(profile)
        unowned["extensions"]["coverage-floor"]["owner"] = "invented"
        self.assertTrue(cicd_profile.validate_profile(unowned), "FAIL extension without an owning leaf accepted")

    def test_module_bounds_are_declared_and_reconciled(self):
        profile = real_profile()
        for name, owner, leaf in (("test-timeout", gate_common.TEST_TIMEOUTS, "test"),
                                  ("race-timeout", gate_common.RACE_TIMEOUTS, "race")):
            declared = profile["extensions"][name]
            self.assertEqual((declared["value"], declared["owner"], declared["applicability"]), (owner, leaf, "required"),
                             f"FAIL {name} differs from its owner")
            self.assertEqual(set(owner), set(profile["modules"]), f"FAIL {name} does not bound every module")
        errors = [error for error in cicd_profile.ledger_errors(profile, ROOT) if "timeout" in error]
        self.assertEqual(errors, [], "FAIL real module bounds rejected")
        plants = (
            ("lc10-bound-drift", lambda p: p["extensions"]["test-timeout"]["value"].update(generator=600), {},
             "test-timeout extension differs"),
            ("lc10-bound-missing", lambda p: p["extensions"].pop("race-timeout"), {}, "race-timeout extension differs"),
            ("lc10-bound-unbounded-module", lambda p: p["extensions"]["test-timeout"].update(value={"runtime": 600}),
             {"runtime": 600}, "test-timeout extension needs one whole-second bound above the kill grace per module"),
            ("lc10-bound-zero", lambda p: p["extensions"]["test-timeout"].update(value={"runtime": 0, "generator": 600}),
             {"runtime": 0, "generator": 600}, "test-timeout extension needs one whole-second bound above the kill grace per module"),
            ("lc10-bound-at-grace", lambda p: p["extensions"]["test-timeout"].update(value={"runtime": 60, "generator": 600}),
             {"runtime": 60, "generator": 600}, "test-timeout extension needs one whole-second bound above the kill grace per module"),
        )
        for label, mutate, owner, want in plants:
            planted = copy.deepcopy(profile)
            mutate(planted)
            with patch.object(gate_common, "TEST_TIMEOUTS", owner or gate_common.TEST_TIMEOUTS):
                errors = cicd_profile.ledger_errors(planted, ROOT)
            self.assertTrue(any(want in error for error in errors), f"FAIL {label} not reported: {errors}")
            control(label, want)


class FakeRunner:
    """Records per-physical-host overlap; never launches a process."""

    def __init__(self, delay: float = 0.05, outcomes: dict | None = None):
        self.delay, self.outcomes = delay, outcomes or {}
        self.active: dict[str, int] = {}
        self.overlap: list[str] = []
        self.calls: list[str] = []
        self.lock = threading.Lock()

    def __call__(self, job):
        with self.lock:
            self.calls.append(job["role"])
            physical = job["physical"]
            self.active[physical] = self.active.get(physical, 0) + 1
            if self.active[physical] > 1:
                self.overlap.append(physical)
        time.sleep(self.delay)
        with self.lock:
            self.active[physical] -= 1
        return self.outcomes.get(job["role"], {"status": "pass", "role": job["role"]})


class TestLC11FleetRunners(unittest.TestCase):
    def test_routes_pin_roles_without_private_identifiers(self):
        profile = real_profile()
        runners = Path("/fixture/scripts")
        command = ["python3", "-B", "scripts/cicd_cell.py"]
        argv = {role: cicd_runtime.route(profile["roles"][role], command, label="mcp-preflight", max_wait=60,
                                         runner_dir=runners, distro="FixtureDistro")
                for role in profile["roles"]}
        self.assertIn(str(runners / "run-heavy"), argv["darwin-session"])
        self.assertNotIn(str(runners / "run-on-host"), argv["darwin-session"])
        for role, need in (("linux-standalone", "linux"), ("windows-native", "windows")):
            self.assertIn(str(runners / "run-on-host"), argv[role])
            self.assertEqual(argv[role][argv[role].index("--need") + 1], need)
            self.assertIn("--race", argv[role], f"FAIL {role} has no race admission")
            self.assertNotIn("--distro", argv[role])
        # A WSL distro holds race admission, so only --no-wsl pins the native Linux role to native Linux.
        self.assertIn("--no-wsl", argv["linux-standalone"], "FAIL linux-standalone can land on WSL")
        for role in ("darwin-session", "windows-native", "wsl-linux"):
            self.assertNotIn("--no-wsl", argv[role], f"FAIL {role} gained --no-wsl")
        wsl = argv["wsl-linux"]
        self.assertEqual(wsl[wsl.index("--distro") + 1], "FixtureDistro")
        self.assertNotIn("--race", wsl, "FAIL WSL admitted to race")
        for value in argv.values():
            self.assertEqual(value[-3:], command)
            self.assertIn("--max-wait", value)
        text = PROFILE.read_text()
        self.assertNotIn("FixtureDistro", text)
        self.assertFalse(re.search(r'"(host|alias|hostname|address|user)"\s*:', text), "FAIL profile carries private host fields")

    def test_distro_comes_from_the_private_inventory(self):
        output = "pick-host: need=linux race=False ram_floor=2GiB session=s targets=alpha,wsl:Fixture-1.0\n"
        with patch.object(cicd_runtime.subprocess, "run", return_value=subprocess.CompletedProcess([], 0, "", output)):
            self.assertEqual(cicd_runtime.resolve_distro(Path("/fixture")), "Fixture-1.0")
        with patch.object(cicd_runtime.subprocess, "run", return_value=subprocess.CompletedProcess([], 0, "", "targets=alpha\n")), \
                self.assertRaisesRegex(ValueError, "WSL"):
            cicd_runtime.resolve_distro(Path("/fixture"))
        control("lc11-no-distro", "routing cannot express the WSL role")

    def test_shared_laptop_queue_serializes_and_physical_hosts_overlap(self):
        profile = real_profile()
        jobs = cicd_runtime.plan_jobs(profile)
        physical = {job["role"]: job["physical"] for job in jobs}
        self.assertNotIn("wsl-linux", physical, "FAIL a WSL job is planned while the role is deferred (0022)")
        self.assertIn("windows-native", physical)
        self.assertNotEqual(physical["linux-standalone"], physical["windows-native"])
        runner = FakeRunner(delay=0.1)
        results = cicd_runtime.run_jobs(jobs, runner)
        self.assertEqual(runner.overlap, [], "FAIL shared Windows/WSL queue overlapped")
        self.assertEqual(sorted(results), sorted(job["role"] for job in jobs))

    def test_wrong_environment_substitution_and_unreachable_host_fail(self):
        profile = real_profile()
        good = {"platform": "linux/amd64", "wsl": False, "go": "go1.27.5"}
        self.assertEqual(cicd_runtime.environment_errors(profile["roles"]["linux-standalone"], good), [])
        cases = {
            "wsl-substitutes-linux": ("linux-standalone", dict(good, wsl=True)),
            "linux-substitutes-wsl": ("wsl-linux", good),
            "wrong-platform": ("windows-native", good),
        }
        for name, (role, evidence) in cases.items():
            with self.subTest(case=name):
                errors = cicd_runtime.environment_errors(profile["roles"][role], evidence)
                self.assertTrue(errors, f"FAIL {name} accepted")
                control(f"lc11-{name}", errors[0])
        log = 'RUN-ON-HOST-RESULT {"need":"windows","ran":false,"why":"no host"}\n'
        parsed = cicd_runtime.parse_runner_log(log, 75)
        self.assertFalse(parsed["ran"])
        self.assertEqual(parsed["status"], "not-run")
        restored = copy.deepcopy(profile)
        restored["roles"]["wsl-linux"]["applicability"] = "required"
        results = [r for r in passing_results(restored) if r["role"] != "wsl-linux"]
        self.assertTrue(cicd_profile.certify(restored, results), "FAIL omitted WSL result certified")
        control("lc11-omitted-wsl", "missing WSL cells")


class TestWSLRoleDeferred(unittest.TestCase):
    """0022: the wsl-linux role stays defined but is not required, and every way back to required is tested."""

    def test_deferred_role_is_valid_and_not_planned(self):
        profile = real_profile()
        self.assertEqual(profile["roles"]["wsl-linux"]["applicability"], "deferred")
        self.assertEqual(cicd_profile.validate_profile(profile), [])
        self.assertNotIn("wsl-linux", {job["role"] for job in cicd_runtime.plan_jobs(profile)})

    def test_stray_wsl_result_is_refused(self):
        profile = real_profile()
        restored = copy.deepcopy(profile)
        restored["roles"]["wsl-linux"]["applicability"] = "required"
        stray = [r for r in passing_results(restored) if r["role"] == "wsl-linux"]
        self.assertTrue(stray, "FAIL the restored role holds no WSL results to plant")
        errors = cicd_profile.certify(profile, passing_results(profile) + stray)
        self.assertTrue(any("unexpected result" in error for error in errors), "FAIL a stray WSL result certified")
        control("0022-stray-wsl-row", errors[0])

    def test_deferred_role_without_a_reason_is_refused(self):
        profile = copy.deepcopy(real_profile())
        del profile["roles"]["wsl-linux"]["reason"]
        errors = cicd_profile.validate_profile(profile)
        self.assertIn("roles.wsl-linux: deferred without a reason", errors, "FAIL a reasonless deferred role validated")
        control("0022-no-reason", errors[0])

    def test_restored_role_with_three_host_results_is_refused(self):
        profile = real_profile()
        restored = copy.deepcopy(profile)
        restored["roles"]["wsl-linux"]["applicability"] = "required"
        errors = cicd_profile.certify(restored, passing_results(profile))
        self.assertTrue(any("missing result" in error and "wsl-linux" in error for error in errors),
                        "FAIL a restored WSL role certified without WSL cells")
        self.assertIn("wsl-linux", {job["role"] for job in cicd_runtime.plan_jobs(restored)})
        control("0022-restored-wsl", errors[0])


class TestLC12CGOIsolation(unittest.TestCase):
    def test_baseline_forces_cgo_off_and_race_is_scoped(self):
        with patch.dict(os.environ, {"CGO_ENABLED": "1", "GOFLAGS": "-race"}):
            self.assertEqual(gate_common.environment()["CGO_ENABLED"], "0")
            self.assertEqual(gate_common.environment(race=True)["CGO_ENABLED"], "1")
            self.assertEqual(gate_common.environment()["CGO_ENABLED"], "0", "FAIL race setting leaked")
        for args in (["go", "build", "./..."], ["go", "test", "./..."], ["go", "vet", "-race"], ["sh", "-c", "go test -race"]):
            with self.subTest(args=args), self.assertRaisesRegex(ValueError, "race context"):
                gate_common.run(args, ROOT, race=True)
        control("lc12-non-race-cgo", "CGO on for a non-race command rejected")

    def test_race_child_and_following_command_observe_modes(self):
        probe = [sys.executable, "-c", "import os; print(os.environ['CGO_ENABLED'])"]
        observed = []
        real_popen = subprocess.Popen

        def capture(args, **kwargs):
            observed.append(kwargs["env"]["CGO_ENABLED"])
            return real_popen(probe, **kwargs)
        with patch.object(gate_common.subprocess, "Popen", side_effect=capture):
            gate_common.run(["go", "test", "-race", "-count=1", "./..."], ROOT, race=True)
            gate_common.run(["go", "build", "./..."], ROOT)
        self.assertEqual(observed, ["1", "0"], "FAIL CGO mode leaked into the following command")

    def test_race_module_requires_c_toolchain_and_preferred_go(self):
        pins = json.loads((ROOT / "tools/versions.json").read_text())
        calls = []

        def execute(args, cwd, **kwargs):
            calls.append((args, kwargs.get("race", False)))
            if args[:2] == ["go", "version"]:
                return subprocess.CompletedProcess(args, 0, f"go version {pins['go']['toolchain']} darwin/arm64\n", "")
            if args[:3] == ["go", "env", "CC"]:
                return subprocess.CompletedProcess(args, 0, "cc\n", "")
            if args[0] == "cc":
                return subprocess.CompletedProcess(args, 1, "", "no compiler")
            raise AssertionError(f"unexpected command {args}")
        with patch.object(gate_common, "run", side_effect=execute), contextlib.redirect_stdout(io.StringIO()) as output:
            self.assertGreater(gate_common.race_module(ROOT, "runtime", pins), 0)
        self.assertIn("C toolchain", output.getvalue())
        self.assertFalse(any(race for _, race in calls), "FAIL race context used before qualification")
        control("lc12-no-c-toolchain", "race lane refused without qualified C tools")

    def test_race_artifact_rejected_as_baseline_evidence(self):
        profile = real_profile()
        results = passing_results(profile)
        baseline = next(r for r in results if r["leaf"] == "test" and r["role"] == "linux-standalone")
        baseline.update(race=True, cgo="1")
        errors = cicd_profile.certify(profile, results)
        self.assertTrue(errors, "FAIL race result accepted as baseline")
        control("lc12-race-as-baseline", errors[0])

    def test_make_race_is_a_heavy_leaf_with_count_one(self):
        self.assertEqual(make_tasks.selections(["race"]), (frozenset(), frozenset({"race"})))
        self.assertIn("race", make_tasks.HEAVY_LEAVES)
        for goal in ("pre-add-check", "test", "coverage-check", "gate-selftest"):
            self.assertNotIn("race", make_tasks.selections([goal])[1], f"FAIL {goal} runs race")
        with patch.object(make_tasks, "race_module", return_value=0) as race:
            self.assertEqual(make_tasks.execute(["race"], "all", frozenset(), frozenset({"race"})), 0)
        self.assertEqual([call.args[1] for call in race.call_args_list], ["runtime", "generator"])
        captured = []
        pins = json.loads((ROOT / "tools/versions.json").read_text())

        def execute(args, cwd, **kwargs):
            captured.append((args, kwargs.get("race", False)))
            if args[:2] == ["go", "version"]:
                return subprocess.CompletedProcess(args, 0, f"go version {pins['go']['toolchain']} x/y\n", "")
            if args[:3] == ["go", "env", "CC"]:
                return subprocess.CompletedProcess(args, 0, sys.executable + "\n", "")
            if args[0] == sys.executable:
                return subprocess.CompletedProcess(args, 0, "", "")
            return subprocess.CompletedProcess(args, 0, "", "")
        with patch.object(gate_common, "run", side_effect=execute), \
                patch.object(gate_common, "package_inventory", return_value=({"p"}, set(), [])), \
                patch.object(gate_common, "required_inventory", return_value=set()), \
                patch.object(gate_common, "account_tests", return_value=([], 1)), contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(gate_common.race_module(ROOT, "runtime", pins), 0)
        race_calls = [args for args, race in captured if race]
        bound = gate_common.RACE_TIMEOUTS["runtime"]
        self.assertEqual(race_calls, [["go", "test", "-race", "-vet=off", "-count=1", "-json", f"-timeout={bound - gate_common.TIMEOUT_GRACE}s", "./..."]])


class TestLC13SharedExecution(unittest.TestCase):
    def test_profile_aliases_match_make_and_graph_is_sound(self):
        profile = real_profile()
        self.assertEqual(cicd_profile.graph_errors(profile), [])
        expected = {goal: sorted(leaves) for goal, leaves in {**make_tasks.MODULE_GOALS, **make_tasks.LEAF_GOALS}.items()}
        self.assertEqual({goal: sorted(leaves) for goal, leaves in profile["aliases"].items()}, expected,
                         "FAIL Make goals and the profile graph disagree")
        self.assertEqual(cicd_profile.resolve(profile, ["generate-check", "build-check"]), ["generated"])
        self.assertEqual(cicd_profile.resolve(profile, ["pre-add-check", "test", "vet"]), cicd_profile.resolve(profile, ["pre-add-check"]))

    def test_aliases_and_concurrent_requests_launch_once(self):
        recorder = cicd_runtime.CostRecorder()
        executor = cicd_runtime.SharedExecutor(recorder)
        launches = []
        gate = threading.Event()

        def action():
            launches.append(1)
            gate.wait(2)
            return {"status": "pass"}
        context = {"module": "runtime", "go": "1.27.5", "cgo": "0"}
        threads = [threading.Thread(target=executor.request, args=("generated", context, consumer, action))
                   for consumer in ("generate-check", "build-check", "preflight")]
        for thread in threads:
            thread.start()
        time.sleep(0.1)
        gate.set()
        for thread in threads:
            thread.join(5)
        self.assertEqual(len(launches), 1, "FAIL equivalent leaf launched more than once")
        report = recorder.report()
        self.assertEqual(report["launches"], 1)
        self.assertEqual(report["reused"], 2)
        ids = {row["result"] for row in report["consumers"]}
        self.assertEqual(len(ids), 1, "FAIL consumers cite different results")
        self.assertEqual(cicd_runtime.CostRecorder.validate(report), [])

    def test_shared_failure_fails_every_consumer(self):
        executor = cicd_runtime.SharedExecutor(cicd_runtime.CostRecorder())
        context = {"module": "generator"}
        first = executor.request("test", context, "pre-add-check", lambda: {"status": "fail"})
        second = executor.request("test", context, "preflight", lambda: {"status": "pass"})
        self.assertEqual((first["status"], second["status"]), ("fail", "fail"), "FAIL failed shared result promoted")

    def test_planted_cycle_missing_owner_and_duplicate_fail(self):
        profile = real_profile()
        cycle = copy.deepcopy(profile)
        cycle["leaves"]["records"]["requires"] = ["preflight"]
        owner = copy.deepcopy(profile)
        owner["leaves"]["markdown"]["owner"] = ""
        orphan = copy.deepcopy(profile)
        orphan["leaves"]["orphan"] = dict(profile["leaves"]["records"])
        for name, plant in (("cycle", cycle), ("missing-owner", owner), ("unexplained-leaf", orphan)):
            with self.subTest(plant=name):
                errors = cicd_profile.graph_errors(plant)
                self.assertTrue(errors, f"FAIL {name} accepted")
                control(f"lc13-{name}", errors[0])
        report = {"launches": 2, "reused": 0, "consumers": [],
                  "events": [{"kind": "launch", "leaf": "test", "key": "k", "seconds": 1.0},
                             {"kind": "launch", "leaf": "test", "key": "k", "seconds": 1.0}], "jobs": [], "wall": 2.0}
        errors = cicd_runtime.CostRecorder.validate(report)
        self.assertTrue(any("duplicate" in error for error in errors), errors)
        control("lc13-duplicate-execution", errors[0])


class TestLC14CoverageEquivalence(unittest.TestCase):
    def test_before_after_ledger_must_preserve_coverage(self):
        before = real_profile()
        self.assertEqual(cicd_profile.coverage_diff(before, copy.deepcopy(before)), [])
        plants = {}
        gap = copy.deepcopy(before)
        gap["leaves"]["lint"]["predicates"] = [p for p in gap["leaves"]["lint"]["predicates"] if "revive" not in p]
        plants["analyzer-gap"] = gap
        merged = copy.deepcopy(before)
        next(row for row in merged["obligations"] if row["leaf"] == "fmt")["leaf"] = "lint"
        plants["formatter-merged-into-lint"] = merged
        nested = copy.deepcopy(before)
        nested["modules"].pop("generator")
        plants["missing-nested-module"] = nested
        scope = copy.deepcopy(before)
        scope["leaves"]["coverage"]["coverpkg"] = "./mcp/..."
        plants["coverage-scope"] = scope
        for name, after in plants.items():
            with self.subTest(plant=name):
                errors = cicd_profile.coverage_diff(before, after)
                self.assertTrue(errors, f"FAIL {name} accepted as equivalent")
                control(f"lc14-{name}", errors[0])

    def test_profile_matches_the_executing_owners(self):
        profile = real_profile()
        self.assertEqual(profile["modules"], gate_common.MODULES)
        self.assertEqual(profile["leaves"]["coverage"]["coverpkg"], "./...")
        source = (ROOT / "scripts/make_tasks.py").read_text()
        self.assertIn('"-coverpkg=./..."', source)
        self.assertIn('"-count=1"', source)
        self.assertIn('bound = TEST_TIMEOUTS[name]', source, "FAIL coverage leaf does not take the declared module bound")
        self.assertIn('f"-timeout={bound - TIMEOUT_GRACE}s"', source, "FAIL coverage leaf has no per-binary timeout")
        self.assertIn('timeout=bound', source, "FAIL coverage leaf has no process kill at the bound")
        common = (ROOT / "scripts/gate_common.py").read_text()
        self.assertIn('["go", "test", "-vet=off", "-count=1", "-json", f"-timeout={bound - TIMEOUT_GRACE}s", "./..."]', common)
        self.assertIn('["go", "test", "-race", "-vet=off", "-count=1", "-json", f"-timeout={bound - TIMEOUT_GRACE}s", "./..."]', common)


class TestLC15ReuseInvalidation(unittest.TestCase):
    def test_every_context_field_changes_identity(self):
        base = {"snapshot": "t1", "inputs": "i1", "tool": "lint-2.15.0", "platform": "linux/amd64", "role": "linux-standalone",
                "go": "1.27.5", "tags": "", "cgo": "0", "race": False, "workspace": "off", "fixture": "clean",
                "history": "c1", "modules": ["runtime", "generator"], "count": "1"}
        key = cicd_runtime.identity("test", base)
        for field, value in (("snapshot", "t2"), ("inputs", "i2"), ("tool", "lint-2.16.0"), ("platform", "windows/amd64"),
                             ("role", "wsl-linux"), ("go", "1.27.0"), ("tags", "integration"), ("cgo", "1"), ("race", True),
                             ("workspace", "on"), ("fixture", "mutant-1"), ("history", "c2"), ("modules", ["runtime"]), ("count", "3")):
            with self.subTest(field=field):
                self.assertNotEqual(cicd_runtime.identity("test", dict(base, **{field: value})), key)
        self.assertNotEqual(cicd_runtime.identity("race", base), key)

    def test_partial_failed_and_expired_results_cannot_certify(self):
        profile = real_profile()
        partial = [r for r in passing_results(profile) if r["module"] == "runtime"]
        self.assertTrue(cicd_profile.certify(profile, partial), "FAIL partial selection certified")
        control("lc15-partial", "partial module selection")

    def test_document_change_in_commit_changes_tree_identity(self):
        with tempfile.TemporaryDirectory(prefix="mcp-lc15-") as temporary:
            repo, first = fixture_repo(Path(temporary) / "repo", {"README.md": "a\n", "x.go": "package x\n"})
            second = commit_files(repo, {"README.md": "b\n"}, first)
            self.assertNotEqual(git(repo, "rev-parse", first + "^{tree}"), git(repo, "rev-parse", second + "^{tree}"),
                                "FAIL safe-looking document change kept the tree identity")


class TestLC16CostAccounting(unittest.TestCase):
    def test_report_counts_launches_reuse_and_separates_costs(self):
        recorder = cicd_runtime.CostRecorder()
        executor = cicd_runtime.SharedExecutor(recorder)
        executor.request("test", {"go": "1.27.0"}, "matrix", lambda: {"status": "pass"})
        executor.request("test", {"go": "1.27.5"}, "matrix", lambda: {"status": "pass"})
        executor.request("test", {"go": "1.27.5"}, "pre-add-check", lambda: {"status": "pass"})
        recorder.job("linux-standalone", queue_wait=12.0, transfer=3.0, execution=100.0, wall=115.0, status="pass")
        report = recorder.report()
        self.assertEqual((report["launches"], report["reused"]), (2, 1))
        self.assertEqual(report["jobs"][0]["queue_wait"], 12.0)
        self.assertEqual(cicd_runtime.CostRecorder.validate(report), [])
        log = "run-heavy: started 2026 ticket=t label=l waited=42s\nrun-heavy: finished 2026 ticket=t status=0 elapsed=301s\n"
        parsed = cicd_runtime.parse_runner_log(log, 0)
        self.assertEqual((parsed["queue_wait"], parsed["execution"], parsed["status"]), (42.0, 301.0, "pass"))

    def test_missing_timing_or_concealed_duplicate_fails(self):
        base = {"launches": 1, "reused": 1, "wall": 3.0,
                "events": [{"kind": "launch", "leaf": "test", "key": "k", "seconds": 1.0},
                           {"kind": "reuse", "leaf": "test", "key": "k", "consumer": "x", "reason": "identical context"}],
                "consumers": [], "jobs": [{"role": "r", "queue_wait": 0.0, "transfer": 0.0, "execution": 1.0, "wall": 1.0, "status": "pass"}]}
        self.assertEqual(cicd_runtime.CostRecorder.validate(base), [])
        plants = {}
        timing = copy.deepcopy(base)
        timing["events"][0].pop("seconds")
        plants["missing-timing"] = timing
        concealed = copy.deepcopy(base)
        concealed["events"][1]["key"] = "never-executed"
        plants["reuse-without-execution"] = concealed
        count = copy.deepcopy(base)
        count["launches"] = 5
        plants["count-mismatch"] = count
        job = copy.deepcopy(base)
        job["jobs"][0].pop("queue_wait")
        plants["missing-queue"] = job
        duplicate = copy.deepcopy(base)
        duplicate["events"][1] = dict(duplicate["events"][0])
        duplicate.update(launches=2, reused=0)
        plants["duplicate-launch"] = duplicate
        reasons = {"missing-timing": "has no timing", "reuse-without-execution": "reuse without execution",
                   "count-mismatch": "differ from events", "missing-queue": "has no queue_wait",
                   "duplicate-launch": "duplicate execution"}
        for name, report in plants.items():
            with self.subTest(plant=name):
                errors = cicd_runtime.CostRecorder.validate(report)
                self.assertTrue(any(reasons[name] in error for error in errors), f"FAIL {name} not reported: {errors}")
                control(f"lc16-{name}", reasons[name])


class TestSingleCPUConsumerLeg(unittest.TestCase):
    """0028 MADR K25: every required role's preflight cell runs the public consumer once with GOMAXPROCS=1."""

    PACKAGE = "github.com/maccavelli/go-mcp-lib/internal/contracttest"

    def stream(self, test_action: str | None) -> str:
        events = [{"Action": "start", "Package": self.PACKAGE}]
        if test_action is not None:
            events += [{"Action": "run", "Package": self.PACKAGE, "Test": gate_common.SINGLE_CPU_TEST},
                       {"Action": test_action, "Package": self.PACKAGE, "Test": gate_common.SINGLE_CPU_TEST}]
        events.append({"Action": "pass" if test_action in (None, "pass") else "fail", "Package": self.PACKAGE})
        return "\n".join(json.dumps(event) for event in events) + "\n"

    def leaf(self, test_action: str | None, code: int) -> tuple[int, list]:
        calls = []

        def fake(args, cwd, **kwargs):
            calls.append((args, kwargs))
            if args[:2] == ["go", "list"]:
                return subprocess.CompletedProcess(args, 0, self.PACKAGE + "\n", "")
            return subprocess.CompletedProcess(args, code, self.stream(test_action), "")
        with patch.object(gate_common, "run", side_effect=fake), contextlib.redirect_stdout(io.StringIO()):
            failures = gate_common.single_cpu_consumer(ROOT)
        return failures, calls

    def test_every_required_role_needs_one_passing_result(self):
        profile = real_profile()
        cells = [cell for cell in cicd_profile.required_cells(profile) if cell["leaf"] == "single-cpu"]
        self.assertEqual({(cell["role"], cell["go"], cell["module"], cell["cgo"], cell["race"]) for cell in cells},
                         {(role, profile["go"]["preferred"], "*", "0", False)
                          for role in ("darwin-session", "linux-standalone", "windows-native")},
                         "FAIL single-cpu runs once per required role at the preferred Go with CGO off")
        self.assertIn("single-cpu", profile["leaves"]["preflight"]["requires"])
        self.assertEqual(cicd_profile.certify(profile, passing_results(profile)), [])
        for role in ("darwin-session", "linux-standalone", "windows-native"):
            with self.subTest(missing=role):
                results = [row for row in passing_results(profile)
                           if not (row["leaf"] == "single-cpu" and row["role"] == role)]
                errors = cicd_profile.certify(profile, results)
                self.assertIn(f"missing result {(role, profile['go']['preferred'], '*', 'single-cpu')}", errors)
                control(f"single-cpu-missing-{role}", "readiness without the role's single-cpu result")
        failed = passing_results(profile)
        next(row for row in failed if row["leaf"] == "single-cpu").update(status="fail")
        self.assertTrue(any(error.endswith(": fail") for error in cicd_profile.certify(profile, failed)))
        control("single-cpu-failed", "readiness with a failed single-cpu result")

    def test_leaf_runs_the_consumer_with_one_cpu(self):
        failures, calls = self.leaf("pass", 0)
        self.assertEqual(failures, 0)
        tests = [(args, kwargs) for args, kwargs in calls if args[:2] == ["go", "test"]]
        self.assertEqual(len(tests), 1, "FAIL exactly one go test run")
        args, kwargs = tests[0]
        self.assertEqual(kwargs.get("env_updates"), {"GOMAXPROCS": "1"}, "FAIL the leaf must run with GOMAXPROCS=1")
        self.assertEqual(args[args.index("-run") + 1], "^TestPublicConsumer$")
        self.assertEqual(args[-1], "./internal/contracttest")
        for flag in ("-count=1", "-json", "-vet=off",
                     f"-timeout={gate_common.SINGLE_CPU_TIMEOUT - gate_common.TIMEOUT_GRACE}s"):
            self.assertIn(flag, args)
        self.assertEqual(kwargs.get("timeout"), gate_common.SINGLE_CPU_TIMEOUT)

    def test_leaf_fails_unless_the_consumer_test_passes(self):
        for name, action, code in (("test-failed", "fail", 1), ("test-not-run", None, 0), ("exit-nonzero", "pass", 1)):
            with self.subTest(plant=name):
                failures, _ = self.leaf(action, code)
                self.assertGreater(failures, 0, f"FAIL {name} accepted")
                control(f"single-cpu-{name}", "the leaf passed without a passing TestPublicConsumer")

    def test_cpu_count_reaches_the_child(self):
        result = gate_common.run([sys.executable, "-c", "import os; print(os.environ.get('GOMAXPROCS'))"], ROOT,
                                 timeout=60, env_updates={"GOMAXPROCS": "1"})
        self.assertEqual((result.returncode, result.stdout.strip()), (0, "1"))
        with self.assertRaisesRegex(ValueError, "execution overrides"):
            gate_common.run([sys.executable, "-c", "pass"], ROOT, env_updates={"GOFLAGS": "-mod=mod"})
        control("single-cpu-override", "an override other than tool selection and the CPU count")


if __name__ == "__main__":
    unittest.main(verbosity=2)
