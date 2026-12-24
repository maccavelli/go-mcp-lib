"""One preflight job: every required cell of one environment role, run inside its snapshot.

preflight.py routes this script through run-heavy (session role) or run-on-host
(fleet roles). It verifies that the transferred snapshot is the exact candidate and
that it runs in the declared environment, prepares pinned Go inputs explicitly, then
runs the canonical leaves: vet and fresh tests per module at both compilers with CGO
off, the race leaf at the preferred compiler where the role is race-eligible, the
single-cpu consumer leaf (0028 MADR K25) at the preferred compiler, and the
session-only leaves on the session role. The last stdout line is
`CICD-CELL-RESULT <json>`; the exit status is nonzero unless every cell passed.
"""

from __future__ import annotations

import argparse
import contextlib
import json
import os
from pathlib import Path
import platform
import subprocess
import tempfile
import time

import cicd_profile
from cicd_runtime import CostRecorder, SharedExecutor, environment_errors
from gate_common import environment, linter, precheck, race_module, run, single_cpu_consumer, test_module

ROOT = Path(__file__).resolve().parent.parent
RESULT_PREFIX = "CICD-CELL-RESULT "
SESSION_GOALS = {"generated": "generate-check", "inventory": "inventory-check", "records": "check-records",
                 "markdown": "markdownlint", "selftest": "gate-selftest", "lint-controls": "lint-selftest",
                 "conformance": "conformance"}


def snapshot_errors(root: Path, commit: str, tree: str) -> list[str]:
    """Incomplete transfer, a wrong snapshot or local edits make every result meaningless."""
    errors = []
    for args, expected in ((["rev-parse", "HEAD"], commit), (["rev-parse", "HEAD^{tree}"], tree)):
        result = subprocess.run(["git", "-C", str(root), *args], capture_output=True, text=True, check=False)
        if result.returncode or result.stdout.strip() != expected:
            errors.append(f"snapshot {' '.join(args)} is {result.stdout.strip() or result.stderr.strip()!r}, expected {expected}")
    # Native Windows cannot represent POSIX exec bits; content is still compared byte for byte.
    mode = ["-c", "core.fileMode=false"] if os.name == "nt" else []
    status = subprocess.run(["git", "-C", str(root), *mode, "status", "--porcelain"], capture_output=True, text=True, check=False)
    if status.returncode or status.stdout.strip():
        errors.append(f"snapshot differs from its commit: {(status.stdout + status.stderr).strip()[:500]}")
    return errors


def environment_evidence(root: Path) -> dict:
    goos = run(["go", "env", "GOOS", "GOARCH"], root).stdout.split()
    try:
        wsl = "microsoft" in Path("/proc/version").read_text().lower()
    except OSError:
        wsl = False
    return {"platform": "/".join(goos) if len(goos) == 2 else "unknown", "wsl": wsl,
            "go": run(["go", "env", "GOVERSION"], root).stdout.strip(), "python": platform.python_version()}


@contextlib.contextmanager
def compiler(version: str, preferred: str, network: bool):
    """Put the requested compiler first on PATH for this process only; restore it afterwards."""
    saved = os.environ.get("PATH", "")
    try:
        if version != preferred:
            env = environment(network=network)
            env["GOTOOLCHAIN"] = "go" + version
            if network:
                env.update(GOPROXY="https://proxy.golang.org", GOSUMDB="sum.golang.org")
            with tempfile.TemporaryDirectory(prefix="mcp-compiler-") as temporary:
                selected = subprocess.run(["go", "env", "-json", "GOROOT", "GOVERSION"], cwd=temporary, env=env,
                                          capture_output=True, text=True, timeout=900, check=False)
            if selected.returncode:
                raise ValueError(f"go{version} unavailable: {(selected.stdout + selected.stderr).strip()[-500:]}")
            goroot = Path(json.loads(selected.stdout)["GOROOT"])
            os.environ["PATH"] = str(goroot / "bin") + os.pathsep + saved
        actual = run(["go", "env", "GOVERSION"], ROOT).stdout.strip()
        if actual != "go" + version:
            raise ValueError(f"compiler is {actual!r}, cell requires go{version}")
        yield actual
    finally:
        os.environ["PATH"] = saved


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--role", required=True)
    parser.add_argument("--commit", required=True)
    parser.add_argument("--tree", required=True)
    parser.add_argument("--offline", action="store_true", help="skip network acquisition in explicit preparation")
    args = parser.parse_args(argv)
    started = time.monotonic()
    report = {"role": args.role, "status": "fail", "environment": {}, "tools": {}, "results": [], "errors": [],
              "events": []}
    try:
        profile = cicd_profile.load_profile(ROOT / "tools/cicd-profile.json")
        role = profile["roles"][args.role]
        report["errors"] += snapshot_errors(ROOT, args.commit, args.tree)
        report["environment"] = environment_evidence(ROOT)
        report["errors"] += environment_errors(role, report["environment"])
        if not report["errors"]:
            run_cells(profile, args.role, role, args.tree, not args.offline, report)
    except (OSError, ValueError, KeyError, TypeError) as exc:
        report["errors"].append(f"cell aborted: {exc}")
    failed = report["errors"] or not report["results"] or any(row["status"] != "pass" for row in report["results"])
    report["status"] = "fail" if failed else "pass"
    report["seconds"] = round(time.monotonic() - started, 3)
    for error in report["errors"]:
        print(f"FAIL cell.{args.role}: {error}")
    print(RESULT_PREFIX + json.dumps(report, sort_keys=True), flush=True)
    return 0 if report["status"] == "pass" else 1


def run_cells(profile: dict, role_name: str, role: dict, tree: str, network: bool, report: dict) -> None:
    from prepare import prepare_go
    import make_tasks
    pins = json.loads((ROOT / profile["go"]["pins"]).read_text())
    floor, preferred = profile["go"]["floor"], profile["go"]["preferred"]
    recorder = CostRecorder()
    executor = SharedExecutor(recorder)
    base = {"role": role_name, "platform": role["platform"], "environment": role["environment"]}

    def record(leaf: str, go: str, module: str, outcome: dict, *, race: bool = False) -> None:
        report["results"].append(dict(base, leaf=leaf, go=go, module=module, cgo="1" if race else "0", race=race,
                                      status=outcome["status"], duration=outcome.get("seconds", 0.0),
                                      result=outcome["id"]))

    def timed(function):
        def action():
            begin = time.monotonic()
            failures = function()
            return {"status": "pass" if failures == 0 else "fail", "seconds": round(time.monotonic() - begin, 3)}
        return action

    def context(leaf: str, go: str, module: str, **extra) -> dict:
        return dict(base, leaf=leaf, go=go, module=module, snapshot=tree, cgo="1" if leaf == "race" else "0",
                    race=leaf == "race", count="1", workspace="off", **extra)

    setup = executor.request("setup", context("setup", preferred, "*", network=network), "preflight",
                             timed(lambda: prepare_go(ROOT, pins, network)[0]))
    record("setup", preferred, "*", setup)
    version = run(["go", "version"], ROOT).stdout.strip()
    _, lint_errors = linter(ROOT, pins)
    report["tools"] = {"go": version, "golangci-lint": pins["lint"]["golangci-lint"]["version"] if not lint_errors else "unavailable",
                       "python": platform.python_version()}
    for go in cicd_profile.compiler_versions(floor, preferred):
        try:
            with compiler(go, preferred, network) as identity:
                report["tools"]["go-" + go] = identity
                for name, relative in profile["modules"].items():
                    parts: dict[str, int] = {}
                    module_root = ROOT / relative

                    def unit(module_root=module_root, name=name, parts=parts):
                        begin = time.monotonic()
                        test_module(module_root, name, parts)
                        return {"parts": parts, "seconds": round(time.monotonic() - begin, 3)}
                    key_context = context("test", go, name)
                    outcome = executor.request("test", key_context, "matrix", unit)
                    if role["session"] and go == preferred:
                        # pre-add-check consumes the same vet/test leaf instead of a second run (LC13).
                        executor.request("test", key_context, "pre-add-check", lambda: {"parts": {}})
                    parts_result = outcome.get("parts", {})
                    for leaf in ("vet", "test"):
                        status = "pass" if parts_result.get(leaf) == 0 else "fail"
                        record(leaf, go, name, {"status": status, "id": outcome["id"], "seconds": outcome.get("seconds", 0.0)})
        except ValueError as exc:
            report["errors"].append(str(exc))
            for name in profile["modules"]:
                for leaf in ("vet", "test"):
                    record(leaf, go, name, {"status": "not-run", "id": "", "seconds": 0.0})
    if role["race"]:
        cc = run(["go", "env", "CC"], ROOT).stdout.strip()
        report["tools"]["cc"] = (run([cc, "--version"], ROOT).stdout.splitlines() or ["unavailable"])[0] if cc else "unavailable"
        for name, relative in profile["modules"].items():
            outcome = executor.request("race", context("race", preferred, name), "race-lane",
                                       timed(lambda r=ROOT / relative, n=name: race_module(r, n, pins)))
            record("race", preferred, name, outcome, race=True)
    # 0028 MADR K25: every role runs the public consumer once with one CPU, at the preferred Go.
    outcome = executor.request("single-cpu", context("single-cpu", preferred, "*"), "preflight",
                               timed(lambda: single_cpu_consumer(ROOT / profile["modules"]["runtime"])))
    record("single-cpu", preferred, "*", outcome)
    if role["session"]:
        import cicd_scaffold
        for name in profile["modules"]:
            for leaf, checks in (("fmt", frozenset({"fmt"})), ("lint", frozenset({"lint"}))):
                outcome = executor.request(leaf, context(leaf, preferred, name), "pre-add-check",
                                           timed(lambda n=name, c=checks: precheck(ROOT, n, pins, c)))
                record(leaf, preferred, name, outcome)
            outcome = executor.request("coverage", context("coverage", preferred, name), "coverage-check",
                                       timed(lambda n=name: make_tasks.coverage(n)))
            record("coverage", preferred, name, outcome)
        for leaf, goal in SESSION_GOALS.items():
            outcome = executor.request(leaf, context(leaf, preferred, "*"), goal,
                                       timed(lambda goal=goal, leaf=leaf: make_tasks.execute([goal], "all", frozenset(), frozenset({leaf}))))
            record(leaf, preferred, "*", outcome)
        outcome = executor.request("scaffold", context("scaffold", preferred, "*"), "cicd-inspect",
                                   timed(lambda: len(cicd_scaffold.readiness_errors(ROOT))))
        record("scaffold", preferred, "*", outcome)
    report["events"] = recorder.report()["events"]


if __name__ == "__main__":
    raise SystemExit(main())
