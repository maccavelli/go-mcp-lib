"""Readiness receipts, pre-push validation and fleet lifecycle (0002 CI01, CI03-CI05, CI07, LC09).

All fleet work is a recorded fake; receipts and evidence live in scratch state directories.
"""

from __future__ import annotations

import contextlib
import copy
import io
import json
import os
from pathlib import Path
import stat
import subprocess
import sys
import tempfile
import time
import unittest
from unittest.mock import patch

import cicd_profile
import cicd_receipt
import cicd_runtime
import make_tasks
import preflight
from test_cicd_contract import (GIT_ENV, ROOT, FakeRunner, commit_files, control, fixture_repo, git,
                                passing_results, real_profile)

ZERO = "0" * 40
NOW = 2_000_000_000.0
TOOLS = {"go": "go version go1.27.5 darwin/arm64", "golangci-lint": "2.15.0"}


def fixture_profile() -> dict:
    profile = real_profile()
    profile["receipt"]["policy-inputs"] = ["Makefile", "tools/cicd-managed.json", "tools/cicd-profile.json"]
    return profile


def candidate(temporary: str) -> tuple[Path, str, Path]:
    files = {"Makefile": (ROOT / "Makefile").read_text(),
             "tools/cicd-managed.json": (ROOT / "tools/cicd-managed.json").read_text(),
             "tools/cicd-profile.json": json.dumps(fixture_profile(), indent=2) + "\n",
             "README.md": "candidate\n"}
    repo, commit = fixture_repo(Path(temporary) / "repo", files)
    return repo, commit, Path(temporary) / "state"


def stamp(seconds: float) -> str:
    return cicd_receipt.timestamp(seconds)


def write_receipt(repo: Path, commit: str, state: Path, completed: float, **changes) -> Path:
    profile = cicd_receipt.commit_profile(repo, commit)
    key = cicd_receipt.load_key(state, create=True)
    receipt = cicd_receipt.build_receipt(
        repo, commit, profile, results=passing_results(profile), tools={"darwin-session": dict(TOOLS)},
        cost={"launches": 1}, started_at=stamp(completed - 600), completed_at=stamp(completed))
    receipt.update(changes)
    return cicd_receipt.write_receipt(state, receipt, key)


def write_evidence(repo: Path, commit: str, state: Path, completed: float, **changes) -> dict:
    key = cicd_receipt.load_key(state, create=True)
    profile = cicd_receipt.commit_profile(repo, commit)
    modules = {name: {"exit": 0, "called": 0, "total": 0, "report-sha256": "0" * 64} for name in profile["modules"]}
    evidence = cicd_receipt.build_evidence(repo, commit, scanner={"name": "govulncheck", "version": "v1.9.0", "db": "fixture",
                                                                  "db-updated": "fixture"},
                                           modules=modules, started_at=stamp(completed - 30), completed_at=stamp(completed))
    evidence.update(changes)
    cicd_receipt.write_evidence(state, evidence, key)
    return evidence


def push_line(commit: str, ref: str = "refs/heads/main") -> str:
    return f"{ref} {commit} {ref} {ZERO}\n"


def verify(repo: Path, state: Path, text: str, now: float = NOW, tools=None) -> tuple[int, list[str]]:
    return cicd_receipt.verify_push(repo, text, now=now, state=state, probe_tools=lambda: dict(tools or TOOLS))


class TestCI01SharedGateContract(unittest.TestCase):
    def test_make_goals_and_preflight_select_the_same_leaves(self):
        profile = real_profile()
        cells = cicd_profile.required_cells(profile)
        selected = set(cicd_profile.resolve(profile, ["preflight"]))
        produced = {cell["leaf"] for cell in cells}
        self.assertEqual(produced, selected, "FAIL preflight cells and the Make graph select different leaves")
        for goal in ("pre-add-check", "test", "race", "coverage-check", "conformance", "docs-check", "gate-selftest"):
            checks, leaves = make_tasks.selections([goal])
            self.assertEqual(set(checks | leaves), set(cicd_profile.resolve(profile, [goal])), f"FAIL {goal} selection differs")
        self.assertEqual({cell["module"] for cell in cells if cell["leaf"] == "test"}, set(profile["modules"]))

    def test_planted_command_failure_propagates(self):
        with patch.object(make_tasks, "command", return_value=1):
            self.assertEqual(make_tasks.execute(["check-records"], "all", frozenset(), frozenset({"records"})), 1)
        control("ci01-make-failure", "failed leaf command propagated")
        with tempfile.TemporaryDirectory(prefix="mcp-ci01-") as temporary:
            repo, commit, state = candidate(temporary)
            runner = PreflightFake(fixture_profile(), outcomes={"linux-standalone": "fail"})
            with contextlib.redirect_stdout(io.StringIO()) as output:
                code = preflight.preflight(repo, state=state, runner=runner, clock=lambda: NOW, snapshot_parent=Path(temporary))
            self.assertEqual(code, 1, output.getvalue())
            self.assertFalse(cicd_receipt.receipt_path(state, commit).exists(), "FAIL receipt after a failed cell")
            control("ci01-cell-failure", "failed cell prevented the receipt")


class PreflightFake:
    """Answers each planned job with complete, correct cell reports unless an outcome is planted."""

    def __init__(self, profile: dict, outcomes: dict | None = None, raise_for: str | None = None):
        self.profile, self.outcomes, self.raise_for = profile, outcomes or {}, raise_for
        self.jobs = []

    def __call__(self, job: dict) -> dict:
        self.jobs.append(job)
        role = job["role"]
        if role == self.raise_for:
            raise KeyboardInterrupt("cancelled fixture")
        spec = self.profile["roles"][role]
        status = self.outcomes.get(role, "pass")
        results = [dict(cell, status=status if status in {"pass", "fail"} else status, duration=1.0)
                   for cell in cicd_profile.required_cells(self.profile) if cell["role"] == role]
        return {"role": role, "status": "pass" if status == "pass" else status,
                "environment": {"platform": spec["platform"], "wsl": spec["environment"] == "wsl", "go": "go1.27.5"},
                "tools": dict(TOOLS), "results": results,
                "timing": {"queue_wait": 1.0, "transfer": 1.0, "execution": 2.0, "wall": 4.0},
                "launches": [{"leaf": r["leaf"], "key": cicd_runtime.identity(r["leaf"], r), "seconds": 1.0} for r in results],
                "log": str(job.get("log", ""))}


class TestCI03FreshReceipt(unittest.TestCase):
    def test_complete_receipt_below_one_hour_with_fresh_evidence(self):
        with tempfile.TemporaryDirectory(prefix="mcp-ci03-") as temporary:
            repo, commit, state = candidate(temporary)
            write_receipt(repo, commit, state, NOW - 3599)
            write_evidence(repo, commit, state, NOW - 10)
            code, messages = verify(repo, state, push_line(commit))
            self.assertEqual(code, 0, messages)
            self.assertTrue(any("accept" in line for line in messages), messages)

    def test_preflight_writes_a_receipt_that_verifies(self):
        with tempfile.TemporaryDirectory(prefix="mcp-ci03-") as temporary:
            repo, commit, state = candidate(temporary)
            runner = PreflightFake(fixture_profile())
            with contextlib.redirect_stdout(io.StringIO()) as output:
                code = preflight.preflight(repo, state=state, runner=runner, clock=lambda: NOW - 100, snapshot_parent=Path(temporary))
            self.assertEqual(code, 0, output.getvalue())
            receipt = json.loads(cicd_receipt.receipt_path(state, commit).read_text())
            self.assertEqual(receipt["candidate"]["commit"], commit)
            self.assertIn("cost", receipt)
            self.assertEqual(sorted(p.name for p in Path(temporary).iterdir() if p.name.startswith("mcp-preflight-")), [],
                             "FAIL owned snapshot left behind")
            write_evidence(repo, commit, state, NOW - 5)
            code, messages = verify(repo, state, push_line(commit))
            self.assertEqual(code, 0, messages)


class TestCI04ReceiptRejection(unittest.TestCase):
    def test_age_boundaries(self):
        for age, accepted in ((3599, True), (3600, False), (3601, False), (-1, False)):
            with self.subTest(age=age), tempfile.TemporaryDirectory(prefix="mcp-ci04-") as temporary:
                repo, commit, state = candidate(temporary)
                write_receipt(repo, commit, state, NOW - age)
                write_evidence(repo, commit, state, NOW - 1)
                code, messages = verify(repo, state, push_line(commit))
                self.assertEqual(code == 0, accepted, messages)
                if not accepted:
                    control(f"ci04-age-{age}", messages[-1])

    def test_missing_malformed_altered_and_mismatched(self):
        with tempfile.TemporaryDirectory(prefix="mcp-ci04-") as temporary:
            repo, commit, state = candidate(temporary)
            write_evidence(repo, commit, state, NOW - 1)
            code, messages = verify(repo, state, push_line(commit))
            self.assertEqual(code, 1)
            self.assertTrue(any("missing receipt" in line for line in messages), messages)
            control("ci04-missing", "missing receipt")
            path = write_receipt(repo, commit, state, NOW - 10)
            good = path.read_text()
            plants = {
                "malformed": "{",
                "altered": good.replace('"status": "pass"', '"status": "fail"', 1),
                "unknown-field": json.dumps(dict(json.loads(good), extra=1)),
                "wrong-tree": good.replace(git(repo, "rev-parse", commit + "^{tree}"), "f" * 40),
            }
            for name, body in plants.items():
                with self.subTest(plant=name):
                    path.write_text(body)
                    code, messages = verify(repo, state, push_line(commit))
                    self.assertEqual(code, 1, f"FAIL {name} accepted")
                    control(f"ci04-{name}", messages[-1])
            path.write_text(good)
            self.assertEqual(verify(repo, state, push_line(commit))[0], 0)

    def test_receipt_for_another_commit_and_every_outgoing_tip(self):
        with tempfile.TemporaryDirectory(prefix="mcp-ci04-") as temporary:
            repo, commit, state = candidate(temporary)
            other = commit_files(repo, {"README.md": "changed\n"}, commit)
            write_receipt(repo, commit, state, NOW - 10)
            write_evidence(repo, commit, state, NOW - 1)
            copy_path = cicd_receipt.receipt_path(state, other)
            copy_path.write_text(cicd_receipt.receipt_path(state, commit).read_text())
            write_evidence(repo, other, state, NOW - 1)
            code, messages = verify(repo, state, push_line(other))
            self.assertEqual(code, 1, "FAIL receipt for another commit accepted")
            control("ci04-mismatched-commit", messages[-1])
            two = push_line(commit) + push_line(other, "refs/heads/feature")
            code, messages = verify(repo, state, two)
            self.assertEqual(code, 1, "FAIL one unqualified tip in a multi-ref push accepted")
            control("ci04-one-bad-tip", messages[-1])

    def test_prepush_input_forms(self):
        with tempfile.TemporaryDirectory(prefix="mcp-ci04-") as temporary:
            repo, commit, state = candidate(temporary)
            write_receipt(repo, commit, state, NOW - 10)
            write_evidence(repo, commit, state, NOW - 1)
            tag = git(repo, "mktag", stdin=f"object {commit}\ntype commit\ntag v0.0.0\ntagger fixture <fixture@example.invalid> 0 +0000\n\nfixture\n")
            code, messages = verify(repo, state, f"refs/tags/v0.0.0 {tag} refs/tags/v0.0.0 {ZERO}\n"
                                                 f"(delete) {ZERO} refs/heads/old {commit}\n")
            self.assertEqual(code, 0, messages)
            for name, text in (("empty", ""), ("malformed", "refs/heads/main\n"), ("bad-sha", "a b c d\n")):
                with self.subTest(stdin=name):
                    code, messages = verify(repo, state, text)
                    self.assertEqual(code, 1, f"FAIL {name} pre-push input accepted")
                    control(f"ci04-stdin-{name}", messages[-1])


class TestCI05LocalSecurityBoundary(unittest.TestCase):
    def test_missing_failed_reused_expired_and_forged_evidence(self):
        with tempfile.TemporaryDirectory(prefix="mcp-ci05-") as temporary:
            repo, commit, state = candidate(temporary)
            write_receipt(repo, commit, state, NOW - 10)
            code, messages = verify(repo, state, push_line(commit))
            self.assertEqual(code, 1)
            control("ci05-missing", messages[-1])
            write_evidence(repo, commit, state, NOW - 1, status="fail")
            self.assertEqual(verify(repo, state, push_line(commit))[0], 1, "FAIL failed scan accepted")
            control("ci05-failed", "failed scan evidence")
            write_evidence(repo, commit, state, NOW - 3600)
            self.assertEqual(verify(repo, state, push_line(commit))[0], 1, "FAIL expired scan accepted")
            control("ci05-expired", "expired scan evidence")
            evidence = write_evidence(repo, commit, state, NOW - 1)
            path = cicd_receipt.evidence_path(state, commit)
            forged = json.loads(path.read_text())
            forged["modules"]["runtime"]["called"] = 0
            forged["nonce"] = "f" * 32
            path.write_text(json.dumps(forged))
            self.assertEqual(verify(repo, state, push_line(commit))[0], 1, "FAIL forged evidence accepted")
            control("ci05-forged", "evidence integrity")
            write_evidence(repo, commit, state, NOW - 1)
            self.assertEqual(verify(repo, state, push_line(commit))[0], 0)
            code, messages = verify(repo, state, push_line(commit))
            self.assertEqual(code, 1, "FAIL scan evidence reused by a second push")
            self.assertTrue(any("already consumed" in line for line in messages), messages)
            control("ci05-reused", messages[-1])
            self.assertTrue(evidence["nonce"])

    def test_scan_parser_and_absent_scanner(self):
        stream = "\n".join(json.dumps(item, indent=2) for item in (
            {"config": {"scanner_name": "govulncheck", "scanner_version": "v1.9.0", "db": "https://vuln.example",
                        "db_last_modified": "2026-11-24T00:00:00Z", "go_version": "go1.27.5"}},
            {"progress": {"message": "Scanning"}},
            {"finding": {"osv": "GO-0000-0001", "trace": [{"module": "m", "version": "v1"}]}},
            {"finding": {"osv": "GO-0000-0002", "trace": [{"module": "m", "package": "m/p", "function": "F"}]}}))
        parsed = cicd_receipt.parse_govulncheck(stream)
        self.assertEqual((parsed["called"], parsed["total"], parsed["scanner"]["version"]), (1, 2, "v1.9.0"))
        self.assertTrue(cicd_receipt.parse_govulncheck("{")["errors"])
        self.assertTrue(cicd_receipt.parse_govulncheck("")["errors"], "FAIL empty scan accepted")
        with tempfile.TemporaryDirectory(prefix="mcp-ci05-") as temporary:
            repo, commit, state = candidate(temporary)
            with self.assertRaisesRegex(ValueError, "govulncheck"):
                cicd_receipt.produce_evidence(repo, commit, state, scanner=None)
            control("ci05-no-scanner", "owner-managed scanner absent; nothing installed")
            calls = []

            def scan(args, cwd, **kwargs):
                calls.append(args)
                return subprocess.CompletedProcess(args, 0, stream, "")
            with patch.object(cicd_receipt, "run", side_effect=scan):
                evidence = cicd_receipt.produce_evidence(repo, commit, state, scanner="/owner/govulncheck", clock=lambda: NOW)
            self.assertEqual(evidence["status"], "fail", "FAIL called vulnerability recorded as passing")
            self.assertEqual(len(calls), len(real_profile()["modules"]))
            self.assertTrue(all(args[0] == "/owner/govulncheck" for args in calls))

    def test_hooks_untouched_and_disclosure_failure_remains_effective(self):
        with tempfile.TemporaryDirectory(prefix="mcp-ci05-") as temporary:
            repo, commit, state = candidate(temporary)
            before = subprocess.run(["git", "-C", str(repo), "config", "--get", "core.hooksPath"], capture_output=True,
                                    text=True, env={**os.environ, **GIT_ENV}).stdout
            write_receipt(repo, commit, state, NOW - 10)
            write_evidence(repo, commit, state, NOW - 1)
            chain = Path(temporary) / "owner-chain.py"
            chain.write_text(
                "import subprocess, sys\n"
                "data = sys.stdin.read()\n"
                "disclosure = 1  # owner's guard result, simulated as failing\n"
                f"verify = subprocess.run([sys.executable, {str(ROOT / 'scripts/preflight.py')!r}, 'verify-receipt', "
                f"'--repo', {str(repo)!r}, '--state', {str(state)!r}, '--now', '{NOW}', '--no-tool-probe'], input=data, text=True).returncode\n"
                "raise SystemExit(disclosure or verify)\n")
            result = subprocess.run([sys.executable, str(chain)], input=push_line(commit), text=True, capture_output=True)
            self.assertNotEqual(result.returncode, 0, "FAIL disclosure failure masked by a passing receipt")
            self.assertIn("accept", result.stdout + result.stderr, "receipt itself should have validated")
            after = subprocess.run(["git", "-C", str(repo), "config", "--get", "core.hooksPath"], capture_output=True,
                                   text=True, env={**os.environ, **GIT_ENV}).stdout
            self.assertEqual(before, after, "FAIL hooks configuration changed")
            self.assertFalse((repo / ".git/hooks/pre-push").exists())


class TestLC09EvidenceValidity(unittest.TestCase):
    def test_changed_policy_inputs_tools_and_tampering_fail(self):
        with tempfile.TemporaryDirectory(prefix="mcp-lc09-") as temporary:
            repo, commit, state = candidate(temporary)
            write_receipt(repo, commit, state, NOW - 10)
            write_evidence(repo, commit, state, NOW - 1)
            path = cicd_receipt.receipt_path(state, commit)
            good = json.loads(path.read_text())
            key = cicd_receipt.load_key(state)
            cases = {}
            policy = copy.deepcopy(good)
            policy["profile"]["sha256"] = "0" * 64
            cases["changed-policy"] = policy
            inputs = copy.deepcopy(good)
            inputs["inputs"]["Makefile"] = "0" * 64
            cases["changed-inputs"] = inputs
            for name, receipt in cases.items():
                with self.subTest(case=name):
                    receipt.pop("integrity")
                    cicd_receipt.write_receipt(state, receipt, key)
                    code, messages = verify(repo, state, push_line(commit))
                    self.assertEqual(code, 1, f"FAIL {name} accepted")
                    control(f"lc09-{name}", messages[-1])
            fresh = copy.deepcopy(good)
            fresh.pop("integrity")
            cicd_receipt.write_receipt(state, fresh, key)
            code, messages = verify(repo, state, push_line(commit), tools=dict(TOOLS, go="go version go1.27.6 darwin/arm64"))
            self.assertEqual(code, 1, "FAIL changed local tool accepted")
            control("lc09-changed-tool", messages[-1])
            other_key = os.urandom(32)
            cicd_receipt.write_receipt(state, copy.deepcopy(fresh), other_key)
            code, messages = verify(repo, state, push_line(commit))
            self.assertEqual(code, 1, "FAIL receipt sealed by another key accepted")
            control("lc09-tampered", messages[-1])


class TestCI07FleetLifecycle(unittest.TestCase):
    def run_preflight(self, temporary: str, runner) -> tuple[int, str, Path, str, Path]:
        repo, commit, state = candidate(temporary)
        with contextlib.redirect_stdout(io.StringIO()) as output:
            code = preflight.preflight(repo, state=state, runner=runner, clock=lambda: NOW, snapshot_parent=Path(temporary))
        return code, output.getvalue(), repo, commit, state

    def test_transfer_failure_and_timeout_retain_evidence(self):
        for outcome in ("not-run", "timeout"):
            with self.subTest(outcome=outcome), tempfile.TemporaryDirectory(prefix="mcp-ci07-") as temporary:
                runner = PreflightFake(fixture_profile(), outcomes={"windows-native": outcome})
                code, output, repo, commit, state = self.run_preflight(temporary, runner)
                self.assertEqual(code, 1, output)
                self.assertFalse(cicd_receipt.receipt_path(state, commit).exists())
                runs = list((state / "runs").iterdir())
                self.assertEqual(len(runs), 1, "FAIL failure evidence not retained")
                retained = json.loads((runs[0] / "results.json").read_text())
                self.assertTrue(any(job["status"] == outcome for job in retained["jobs"]), retained)
                self.assertFalse([p for p in Path(temporary).iterdir() if p.name.startswith("mcp-preflight-")],
                                 "FAIL owned snapshot not cleaned up")
                self.assertFalse((state / "preflight.lock").exists(), "FAIL lock not released")
                control(f"ci07-{outcome}", "readiness refused; evidence retained")

    def test_lock_is_released_when_snapshot_removal_raises(self):
        """0034 W13: a stale preflight.lock blocks every later run, so the lock goes even if the removal raises."""
        with tempfile.TemporaryDirectory(prefix="mcp-w14-") as temporary:
            runner = PreflightFake(fixture_profile())
            with patch.object(preflight, "remove_tree", side_effect=TypeError("handler bug")):
                code, output, repo, commit, state = self.run_preflight(temporary, runner)
            self.assertFalse((state / "preflight.lock").exists(), "FAIL a raising removal left the lock behind")
            self.assertIn("WARN preflight: could not remove", output)
            self.assertIn("handler bug", output)

    def test_cancellation_cleans_owned_resources(self):
        with tempfile.TemporaryDirectory(prefix="mcp-ci07-") as temporary:
            runner = PreflightFake(fixture_profile(), raise_for="linux-standalone")
            code, output, repo, commit, state = self.run_preflight(temporary, runner)
            self.assertEqual(code, 130, output)
            self.assertFalse(cicd_receipt.receipt_path(state, commit).exists())
            self.assertFalse([p for p in Path(temporary).iterdir() if p.name.startswith("mcp-preflight-")])
            self.assertFalse((state / "preflight.lock").exists())
            self.assertTrue(list((state / "runs").iterdir()), "FAIL cancellation evidence not retained")
            control("ci07-cancelled", "cancelled preflight left no receipt")

    def test_concurrent_preflight_and_queue_serialization(self):
        with tempfile.TemporaryDirectory(prefix="mcp-ci07-") as temporary:
            repo, commit, state = candidate(temporary)
            state.mkdir(parents=True)
            (state / "preflight.lock").write_text(json.dumps({"pid": os.getpid(), "started": NOW}))
            with contextlib.redirect_stdout(io.StringIO()) as output:
                code = preflight.preflight(repo, state=state, runner=PreflightFake(fixture_profile()), clock=lambda: NOW,
                                           snapshot_parent=Path(temporary))
            self.assertEqual(code, 1)
            self.assertIn("concurrent preflight", output.getvalue())
            self.assertTrue((state / "preflight.lock").exists(), "FAIL another run's lock removed")
            control("ci07-concurrent", "second preflight refused")
        runner = FakeRunner(delay=0.05)
        jobs = cicd_runtime.plan_jobs(real_profile())
        cicd_runtime.run_jobs(jobs, runner)
        self.assertEqual(runner.overlap, [])

    def test_real_job_execution_bounds_and_parses(self):
        job = {"role": "linux-standalone", "physical": "linux-host", "argv": [sys.executable, "-c", "import time; time.sleep(5)"]}
        with tempfile.TemporaryDirectory(prefix="mcp-ci07-") as temporary:
            report = preflight.execute_job(job, cwd=Path(temporary), log_dir=Path(temporary) / "logs", timeout=1)
            self.assertEqual(report["status"], "timeout")
            self.assertTrue((Path(temporary) / "logs/linux-standalone.log").exists(), "FAIL timeout log not retained")
            ok = {"role": "x", "physical": "p", "argv": [sys.executable, "-c",
                                                        "print('CICD-CELL-RESULT ' + __import__('json').dumps({'role': 'x', 'results': []}))"]}
            report = preflight.execute_job(ok, cwd=Path(temporary), log_dir=Path(temporary) / "logs", timeout=30)
            self.assertEqual(report["role"], "x")
            broken = {"role": "y", "physical": "p", "argv": [sys.executable, "-c", "print('no result line')"]}
            report = preflight.execute_job(broken, cwd=Path(temporary), log_dir=Path(temporary) / "logs", timeout=30)
            self.assertEqual(report["status"], "malformed")
            control("ci07-malformed", "job without a result line")


class TestW11ScratchRemoval(unittest.TestCase):
    """0034 W11: a snapshot holding read-only entries is removed, and what cannot be removed is reported."""

    def test_read_only_file_is_removed(self):
        # Meaningful on Windows, where a read-only file cannot be deleted; on POSIX the file mode alone never blocks.
        with tempfile.TemporaryDirectory(prefix="mcp-w11-") as temporary:
            scratch = Path(temporary) / "mcp-preflight-x"
            (scratch / "role/.git").mkdir(parents=True)
            target = scratch / "role/.git/objects.pack"
            target.write_text("x")
            os.chmod(target, stat.S_IREAD)
            self.assertEqual(preflight.remove_tree(scratch), [])
            self.assertFalse(scratch.exists(), "FAIL read-only file left the snapshot behind")

    def test_read_only_directory_is_removed(self):
        # Meaningful on POSIX, where a directory without the write bit refuses removal of its entries.
        with tempfile.TemporaryDirectory(prefix="mcp-w11-") as temporary:
            scratch = Path(temporary) / "mcp-preflight-x"
            (scratch / "role/locked").mkdir(parents=True)
            (scratch / "role/locked/f").write_text("x")
            os.chmod(scratch / "role/locked", stat.S_IREAD | stat.S_IEXEC)
            try:
                self.assertEqual(preflight.remove_tree(scratch), [])
                self.assertFalse(scratch.exists(), "FAIL read-only directory left the snapshot behind")
            finally:
                if scratch.exists():
                    os.chmod(scratch / "role/locked", stat.S_IRWXU)

    def test_directory_without_the_read_bit_is_removed(self):
        # POSIX: rmtree cannot open or list such a directory; the handler must restore access and re-run the removal,
        # not call the failed `os.open(name)` again (a TypeError that escaped and left the preflight lock behind).
        with tempfile.TemporaryDirectory(prefix="mcp-w11-") as temporary:
            scratch = Path(temporary) / "mcp-preflight-x"
            (scratch / "role/sealed/inner").mkdir(parents=True)
            (scratch / "role/sealed/inner/f").write_text("x")
            (scratch / "role/sealed/g").write_text("x")
            os.chmod(scratch / "role/sealed", stat.S_IWRITE | stat.S_IEXEC)
            try:
                failed = preflight.remove_tree(scratch)
                self.assertEqual(failed, [], "FAIL an unreadable directory was reported instead of removed")
                self.assertFalse(scratch.exists(), "FAIL unreadable directory left the snapshot behind")
            finally:
                if (scratch / "role/sealed").exists():
                    os.chmod(scratch / "role/sealed", stat.S_IRWXU)

    def test_an_unreadable_directory_that_cannot_be_restored_is_reported_not_raised(self):
        with tempfile.TemporaryDirectory(prefix="mcp-w11-") as temporary:
            scratch = Path(temporary) / "mcp-preflight-x"
            (scratch / "sealed").mkdir(parents=True)
            (scratch / "sealed/f").write_text("x")
            os.chmod(scratch / "sealed", stat.S_IWRITE | stat.S_IEXEC)
            try:
                try:
                    os.listdir(scratch / "sealed")
                except PermissionError:
                    pass
                else:  # Windows, or running as root: the mode does not make the directory unreadable
                    self.skipTest("host does not enforce a directory read bit")
                with patch("os.chmod", side_effect=PermissionError("not the owner")):
                    failed = preflight.remove_tree(scratch)
                self.assertTrue(failed, "FAIL an unremovable tree was not reported")
                self.assertTrue(all(isinstance(line, str) for line in failed), failed)
            finally:
                if (scratch / "sealed").exists():
                    os.chmod(scratch / "sealed", stat.S_IRWXU)

    def test_access_is_never_changed_outside_the_snapshot(self):
        # An unreadable snapshot root makes the handler restore "the entry and its parent"; the parent of the root is
        # outside the snapshot and must keep its mode (0034 W11a). Host behaviour decides the skip, not the OS name.
        with tempfile.TemporaryDirectory(prefix="mcp-w11-") as temporary:
            parent = Path(temporary) / "tmp-parent"
            parent.mkdir()
            os.chmod(parent, 0o755)
            scratch = parent / "mcp-preflight-x"
            (scratch / "role").mkdir(parents=True)
            (scratch / "role/f").write_text("x")
            os.chmod(scratch, stat.S_IWRITE | stat.S_IEXEC)
            try:
                try:
                    os.listdir(scratch)
                except PermissionError:
                    pass
                else:  # Windows, or running as root: the mode does not make the directory unreadable
                    self.skipTest("host does not enforce a directory read bit")
                before = stat.S_IMODE(parent.stat().st_mode)
                failed = preflight.remove_tree(scratch)
                self.assertEqual(stat.S_IMODE(parent.stat().st_mode), before, "FAIL cleanup changed access outside the snapshot")
                self.assertEqual(failed, [], "FAIL an unreadable snapshot root was reported instead of removed")
                self.assertFalse(scratch.exists(), "FAIL unreadable snapshot root left behind")
            finally:
                if scratch.exists():
                    os.chmod(scratch, stat.S_IRWXU)
                os.chmod(parent, stat.S_IRWXU)

    def test_a_symlink_is_never_chmodded_through(self):
        # If unlinking the `.cache/prepared` link fails, the handler must not change the mode of the directory the link
        # points at (the real repository). Windows: os.chmod there only toggles the read-only flag; the lstat check
        # still skips a symlink, and a host that cannot create one skips this test.
        with tempfile.TemporaryDirectory(prefix="mcp-w11-") as temporary:
            outside = Path(temporary) / "outside"
            outside.mkdir()
            (outside / "keep").write_text("precious")
            os.chmod(outside, stat.S_IREAD | stat.S_IEXEC)
            scratch = Path(temporary) / "mcp-preflight-x"
            (scratch / "role/.cache").mkdir(parents=True)
            try:
                os.symlink(outside, scratch / "role/.cache/prepared", target_is_directory=True)
            except (OSError, NotImplementedError) as exc:
                os.chmod(outside, stat.S_IRWXU)
                self.skipTest(f"host cannot create a symlink: {exc}")
            mode = stat.S_IMODE(outside.stat().st_mode)  # as the host reports it (Windows maps it to 0o555)
            real, calls = os.unlink, []

            def refuse_the_link_once(path, *args, **kwargs):
                if str(path).endswith("prepared") and not calls:
                    calls.append(path)
                    raise PermissionError("link held")
                return real(path, *args, **kwargs)

            try:
                with patch("os.unlink", side_effect=refuse_the_link_once):
                    failed = preflight.remove_tree(scratch)
                self.assertTrue(calls, "FAIL the fixture never refused the link: the test proves nothing")
                self.assertEqual(stat.S_IMODE(outside.stat().st_mode), mode, "FAIL the handler chmodded through the symlink")
                self.assertNotEqual(mode & stat.S_IWRITE, stat.S_IWRITE, "FAIL the fixture's directory was never restricted")
                self.assertEqual((outside / "keep").read_text(), "precious")
                self.assertEqual(failed, [])
                self.assertFalse(scratch.exists())
            finally:
                os.chmod(outside, stat.S_IRWXU)

    def test_what_cannot_be_removed_is_reported(self):
        with tempfile.TemporaryDirectory(prefix="mcp-w11-") as temporary:
            scratch = Path(temporary) / "mcp-preflight-x"
            scratch.mkdir()
            (scratch / "stuck").write_text("x")
            with patch("os.unlink", side_effect=PermissionError("held open")):
                failed = preflight.remove_tree(scratch)
            # the file, then the directory that stays non-empty because of it
            self.assertEqual(len(failed), 2, failed)
            self.assertTrue(failed[0].endswith("stuck: held open"), failed)
            self.assertTrue(failed[1].startswith(str(scratch)), failed)


class TestW12GitStdinIsLF(unittest.TestCase):
    """0034 W12: the test helper hands git its stdin as LF bytes, never through text mode."""

    def test_stdin_reaches_git_as_bytes_without_carriage_return(self):
        seen = {}

        def fake_run(argv, **kwargs):
            seen.update(kwargs)
            return subprocess.CompletedProcess(argv, 0, stdout=b"deadbeef\n", stderr=b"")

        with patch("test_cicd_contract.subprocess.run", side_effect=fake_run):
            out = git(Path("."), "mktag", stdin="object x\ntype commit\n\nbody\n")
        self.assertEqual(out, "deadbeef")
        self.assertIsInstance(seen["input"], bytes, "FAIL stdin went through text mode")
        self.assertNotIn(b"\r", seen["input"])
        self.assertFalse(seen.get("text") or seen.get("universal_newlines"), "FAIL text mode requested")


if __name__ == "__main__":
    unittest.main(verbosity=2)
