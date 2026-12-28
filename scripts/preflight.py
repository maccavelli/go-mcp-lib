#!/usr/bin/env python3
"""Local CI/CD entry points: preflight, verify-receipt, vuln-evidence and the scaffold commands.

preflight qualifies the exact HEAD commit: it refuses drifted gate tooling or an
unclean scaffold, clones the commit once per role into owned scratch space, routes
each role's job through the fleet queues (run-heavy for the session host,
run-on-host for the others; Windows and its WSL share one queue), certifies every
required cell and only then writes a sealed readiness receipt. Failures keep their
logs and results under the git common directory; owned snapshots are always removed.
"""

from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
import shutil
import stat
import subprocess
import sys
import tempfile
import threading
import time

import cicd_profile
import cicd_receipt
import cicd_runtime
import cicd_scaffold
from gate_common import terminate_tree

ROOT = Path(__file__).resolve().parent.parent
RESULT_PREFIX = "CICD-CELL-RESULT "


def tooling_drift(root: Path, commit: str, paths: list[str]) -> list[str]:
    """Exact-commit qualification runs the committed gates; working-tree gate edits must be committed first."""
    errors = []
    for path in paths:
        committed = cicd_runtime.git_blob(root, commit, path)
        current = (root / path).read_bytes() if (root / path).is_file() else None
        if committed != current:
            errors.append(f"gate tooling {path} differs from candidate {commit[:12]}; commit it before preflight")
    return errors


def _stop(process: subprocess.Popen) -> None:
    """Interrupt first so the queue wrappers release leases and remote scratch, then force."""
    if os.name != "nt":
        try:
            os.killpg(process.pid, 2)
            process.wait(timeout=120)
            return
        except (ProcessLookupError, subprocess.TimeoutExpired):
            pass
    if process.poll() is None:
        terminate_tree(process)


def execute_job(job: dict, *, cwd: Path, log_dir: Path, timeout: float, cancel: threading.Event | None = None) -> dict:
    """Run one routed job with a bounded lifetime; its complete output is retained as a log."""
    log_dir.mkdir(parents=True, exist_ok=True)
    log = log_dir / f"{job['role']}.log"
    started = time.monotonic()
    options = {"start_new_session": True} if os.name != "nt" else {"creationflags": subprocess.CREATE_NEW_PROCESS_GROUP}
    reason = ""
    with log.open("wb") as handle:
        process = subprocess.Popen(job["argv"], cwd=cwd, stdout=handle, stderr=subprocess.STDOUT, **options)
        try:
            while process.poll() is None:
                if time.monotonic() - started > timeout:
                    reason = "timeout"
                elif cancel is not None and cancel.is_set():
                    reason = "cancelled"
                if reason:
                    _stop(process)
                    break
                time.sleep(0.5)
        except BaseException:
            _stop(process)
            raise
        code = process.wait()
    wall = time.monotonic() - started
    text = log.read_text(errors="replace")
    runner = cicd_runtime.parse_runner_log(text, code)
    lines = [line for line in text.splitlines() if line.startswith(RESULT_PREFIX)]
    report: dict = {"role": job["role"], "results": []}
    if lines:
        try:
            report = json.loads(lines[-1][len(RESULT_PREFIX):])
        except ValueError:
            report = {"role": job["role"], "results": [], "status": "malformed"}
    status = reason or (runner["status"] if runner["status"] != "pass" else report.get("status", "malformed"))
    if not lines and not reason and runner["status"] == "pass":
        status = "malformed"
    execution = runner["execution"] if runner["execution"] is not None else wall - runner["queue_wait"]
    report.update(status=status, exit=code, log=str(log),
                  timing={"queue_wait": runner["queue_wait"], "execution": round(execution, 3),
                          "transfer": round(max(0.0, wall - runner["queue_wait"] - execution), 3), "wall": round(wall, 3)})
    return report


def _lock(state: Path, clock) -> Path:
    state.mkdir(parents=True, exist_ok=True)
    lock = state / "preflight.lock"
    try:
        with lock.open("x") as handle:
            handle.write(json.dumps({"pid": os.getpid(), "started": clock()}))
    except FileExistsError as exc:
        raise ValueError(f"concurrent preflight in progress: {lock} ({lock.read_text().strip()})") from exc
    return lock


def preflight(root: Path, *, state: Path | None = None, runner=None, clock=time.time,
              snapshot_parent: Path | None = None, runner_dir: Path = cicd_runtime.RUNNERS) -> int:
    root = root.resolve()
    try:
        state = state or cicd_receipt.state_dir(root)
        lock = _lock(state, clock)
    except (OSError, ValueError) as exc:
        print(f"FAIL preflight: {exc}")
        return 1
    started = clock()
    recorder = cicd_runtime.CostRecorder()
    scratch = None
    run_dir = state / "runs" / f"{cicd_receipt.timestamp(started).replace(':', '')}-{os.getpid()}"
    run_dir.mkdir(parents=True, exist_ok=True)
    summary: dict = {"jobs": [], "errors": []}
    try:
        commit = cicd_receipt.git(root, "rev-parse", "HEAD^{commit}")
        tree = cicd_receipt.tree_of(root, commit)
        summary.update(commit=commit, tree=tree)
        profile = cicd_receipt.commit_profile(root, commit)
        errors = tooling_drift(root, commit, profile["receipt"]["policy-inputs"])
        errors += cicd_scaffold.readiness_errors(root, state=state)
        if errors:
            summary["errors"] = errors
            return _finish(summary, run_dir, 1)
        scratch = Path(tempfile.mkdtemp(prefix="mcp-preflight-", dir=snapshot_parent))
        jobs = cicd_runtime.plan_jobs(profile)
        fleet = profile["fleet"]
        distro = None
        for job in jobs:
            role = profile["roles"][job["role"]]
            job["cwd"] = cicd_runtime.snapshot(root, commit, scratch / job["role"])
            if role["route"] == "session" and (root / ".cache/prepared").is_dir():
                # Reuse the verified, integrity-checked conformance runner read-only (git-ignored).
                (job["cwd"] / ".cache").mkdir(exist_ok=True)
                os.symlink(root / ".cache/prepared", job["cwd"] / ".cache/prepared")
            if runner is None:
                if role["environment"] == "wsl" and distro is None:
                    distro = cicd_runtime.resolve_distro(runner_dir)
                command = ["python3", "-B", "scripts/cicd_cell.py", "--role", job["role"], "--commit", commit, "--tree", tree]
                job["argv"] = cicd_runtime.route(role, command, label=f"mcp-preflight {job['role']}",
                                                 max_wait=fleet["max-wait-seconds"], runner_dir=runner_dir, distro=distro)
        cancel = threading.Event()

        def execute(job: dict) -> dict:
            if runner is not None:
                return runner(job)
            return execute_job(job, cwd=job["cwd"], log_dir=run_dir / "logs", timeout=fleet["job-timeout-seconds"], cancel=cancel)
        print(f"preflight {commit} tree {tree}: {len(jobs)} jobs", flush=True)
        try:
            reports = cicd_runtime.run_jobs(jobs, execute, cancel)
        except KeyboardInterrupt:
            summary["errors"] = ["cancelled: no receipt"]
            return _finish(summary, run_dir, 130)
        results, tools = [], {}
        for job in jobs:
            report = reports.get(job["role"], {"status": "not-run", "results": []})
            role = profile["roles"][job["role"]]
            timing = report.get("timing", {})
            recorder.job(job["role"], queue_wait=timing.get("queue_wait"), transfer=timing.get("transfer"),
                         execution=timing.get("execution"), wall=timing.get("wall"), status=report.get("status", "malformed"))
            recorder.absorb(report.get("events", []) + [dict(event, kind="launch", consumer="cell")
                                                       for event in report.get("launches", [])])
            summary["jobs"].append({"role": job["role"], "status": report.get("status"), "exit": report.get("exit"),
                                    "log": report.get("log"), "timing": timing, "errors": report.get("errors", [])})
            job_errors = [] if report.get("status") == "pass" else [f"job {job['role']}: {report.get('status')}"]
            job_errors += cicd_runtime.cell_report_errors(report)
            job_errors += cicd_runtime.environment_errors(role, report.get("environment", {}))
            errors += [f"{job['role']}: {error}" if not error.startswith("job ") else error for error in job_errors]
            results += [row for row in report.get("results", []) if isinstance(row, dict)]
            tools[job["role"]] = report.get("tools", {})
        errors += cicd_profile.certify(profile, results)
        cost = recorder.report()
        errors += cicd_runtime.CostRecorder.validate(cost)
        summary.update(results=results, cost=cost, errors=errors)
        print_cost(cost)
        if errors:
            return _finish(summary, run_dir, 1)
        receipt = cicd_receipt.build_receipt(root, commit, profile, results=results, tools=tools, cost=cost,
                                             started_at=cicd_receipt.timestamp(started),
                                             completed_at=cicd_receipt.timestamp(clock()))
        path = cicd_receipt.write_receipt(state, receipt, cicd_receipt.load_key(state, create=True))
        summary["receipt"] = str(path)
        print(f"pass preflight: {len(results)} results; receipt {path}")
        return _finish(summary, run_dir, 0)
    except (OSError, ValueError, KeyError, TypeError) as exc:
        summary["errors"] = summary.get("errors", []) + [f"preflight aborted: {exc}"]
        return _finish(summary, run_dir, 1)
    finally:
        try:
            if scratch is not None:
                for leftover in remove_tree(scratch):
                    print(f"WARN preflight: could not remove {leftover}")
        except Exception as exc:  # reported, never raised past the lock release below (0034 W13)
            print(f"WARN preflight: could not remove {scratch}: {exc}")
        finally:
            lock.unlink()


def remove_tree(root: Path) -> list[str]:
    """Remove `root`, clearing the read-only bit of an entry that blocks removal (0034 W11).

    Windows refuses to delete a read-only file, and a POSIX directory without the write bit refuses its entries;
    `ignore_errors=True` left both behind silently. Returns what still could not be removed, with the reason.
    """
    failed: list[str] = []
    tried: set[tuple[str, str]] = set()
    # Functions that read a directory: re-running the call is not the retry, the removal of that path is.
    reading = (os.open, os.scandir, os.lstat, os.listdir)

    def restore(target: Path) -> None:
        """Make `target` owner-accessible, never through a symlink or junction, and only inside `root`."""
        if target != root and root not in target.parents:
            return
        try:
            info = target.lstat()
            if stat.S_ISLNK(info.st_mode) or os.path.isjunction(target):
                return
            if os.chmod in os.supports_follow_symlinks:
                os.chmod(target, stat.S_IRWXU, follow_symlinks=False)
            else:
                os.chmod(target, stat.S_IRWXU)
        except (OSError, NotImplementedError):
            pass

    def retry(function, name, error: BaseException) -> None:
        if isinstance(error, FileNotFoundError):
            return  # already gone: an earlier retry removed it
        try:
            entry = Path(name)
            restore(entry.parent)
            restore(entry)
            if function in reading:
                if (function.__name__, name) in tried:
                    failed.append(f"{name}: {error}")
                    return
                tried.add((function.__name__, name))
                shutil.rmtree(name, onexc=retry)
            else:
                function(name)
        except FileNotFoundError:
            pass
        except Exception as exc:  # the handler never raises: a failure is reported with its path
            failed.append(f"{name}: {exc}")

    try:
        if root.exists():
            shutil.rmtree(root, onexc=retry)
    except Exception as exc:
        failed.append(f"{root}: {exc}")
    return failed


def _finish(summary: dict, run_dir: Path, code: int) -> int:
    for error in summary.get("errors", []):
        print(f"FAIL preflight: {error}")
    summary["exit"] = code
    (run_dir / "results.json").write_text(json.dumps(summary, indent=2, sort_keys=True, default=str) + "\n")
    print(f"preflight evidence retained in {run_dir}")
    return code


def print_cost(cost: dict) -> None:
    print(f"cost: {cost['launches']} leaf launches, {cost['reused']} reused, wall {cost['wall']:.0f}s")
    for job in cost["jobs"]:
        print(f"cost {job['role']}: status={job['status']} queue={job['queue_wait']}s transfer/setup={job['transfer']}s "
              f"execution={job['execution']}s wall={job['wall']}s")


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("mode", choices=("preflight", "verify-receipt", "vuln-evidence", "cicd-inspect", "cicd-apply",
                                         "cicd-recover"))
    parser.add_argument("remote", nargs="*", help="pre-push hook arguments (remote name and URL); unused")
    parser.add_argument("--repo", type=Path, default=ROOT)
    parser.add_argument("--state", type=Path)
    parser.add_argument("--now", type=float)
    parser.add_argument("--no-tool-probe", action="store_true")
    args = parser.parse_args(argv)
    repo = args.repo.resolve()
    try:
        if args.mode == "preflight":
            return preflight(repo, state=args.state)
        if args.mode == "verify-receipt":
            probe = None if args.no_tool_probe else (lambda: cicd_receipt.probe_local_tools(repo))
            code, messages = cicd_receipt.verify_push(repo, sys.stdin.read(), now=args.now, state=args.state, probe_tools=probe)
            for message in messages:
                print(message)
            print("verify-receipt: " + ("all outgoing tips qualified" if code == 0 else "push not qualified"))
            return code
        if args.mode == "vuln-evidence":
            commit = cicd_receipt.git(repo, "rev-parse", "HEAD^{commit}")
            evidence = cicd_receipt.produce_evidence(repo, commit, args.state or cicd_receipt.state_dir(repo),
                                                     scanner=cicd_receipt.scanner_path())
            print(f"vuln-evidence {commit}: {evidence['status']} ({evidence['scanner'].get('version')})")
            return 0 if evidence["status"] == "pass" else 1
        state = args.state or cicd_scaffold.default_state(repo)
        if args.mode == "cicd-inspect":
            report = cicd_scaffold.inspect(repo, state)
            print(json.dumps(report, indent=2))
            return 0 if report["status"] == "clean" else 1
        if args.mode == "cicd-apply":
            print(json.dumps(cicd_scaffold.apply(repo, state)))
            return 0
        print(json.dumps(cicd_scaffold.recover(repo, state)))
        return 0
    except (OSError, ValueError, KeyError, cicd_scaffold.ScaffoldError) as exc:
        print(f"FAIL {args.mode}: {exc}")
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
