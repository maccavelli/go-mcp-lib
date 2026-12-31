"""Shared execution, cost accounting and the fleet adapter for the local CI/CD gates.

* SharedExecutor runs each leaf/context once and hands every consumer the same
  identified result, failures included (0002 LC13, LC15).
* CostRecorder reports actual launches, reuse, queue wait, transfer and execution
  time, and rejects incomplete or concealed accounting (LC16).
* The fleet adapter builds run-heavy / run-on-host argument lists for profile roles,
  resolves the WSL distribution from the private fleet inventory at run time,
  serializes jobs per physical machine and validates environment evidence (LC11, CI07).
  No host name, account or address is held here or written to evidence.
"""

from __future__ import annotations

import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import threading
import time

RUNNERS = Path.home() / ".agents/skills/available-dev-hosts/scripts"


def canonical(value) -> bytes:
    return json.dumps(value, sort_keys=True, separators=(",", ":"), default=str).encode()


def identity(leaf: str, context: dict) -> str:
    """A result key over every input that can change a leaf's meaning."""
    return hashlib.sha256(canonical({"leaf": leaf, "context": context})).hexdigest()


class CostRecorder:
    def __init__(self) -> None:
        self.started = time.monotonic()
        self.events: list[dict] = []
        self.consumers: list[dict] = []
        self.jobs: list[dict] = []
        self.lock = threading.Lock()

    def launch(self, leaf: str, key: str, seconds: float, consumer: str) -> None:
        with self.lock:
            self.events.append({"kind": "launch", "leaf": leaf, "key": key, "seconds": round(seconds, 3)})
            self.consumers.append({"consumer": consumer, "leaf": leaf, "result": key})

    def reuse(self, leaf: str, key: str, consumer: str, reason: str) -> None:
        with self.lock:
            self.events.append({"kind": "reuse", "leaf": leaf, "key": key, "consumer": consumer, "reason": reason})
            self.consumers.append({"consumer": consumer, "leaf": leaf, "result": key})

    def absorb(self, events: list[dict]) -> None:
        """Merge a remote cell's own recorded launches and reuse."""
        with self.lock:
            for event in events:
                self.events.append(dict(event))
                if event.get("kind") in ("launch", "reuse"):
                    self.consumers.append({"consumer": event.get("consumer", event.get("leaf")), "leaf": event.get("leaf"),
                                           "result": event.get("key")})

    def job(self, role: str, *, queue_wait: float, transfer: float, execution: float, wall: float, status: str) -> None:
        with self.lock:
            self.jobs.append({"role": role, "queue_wait": queue_wait, "transfer": transfer, "execution": execution,
                              "wall": wall, "status": status})

    def report(self) -> dict:
        with self.lock:
            launches = sum(1 for event in self.events if event["kind"] == "launch")
            reused = sum(1 for event in self.events if event["kind"] == "reuse")
            return {"launches": launches, "reused": reused, "events": list(self.events), "consumers": list(self.consumers),
                    "jobs": list(self.jobs), "wall": round(time.monotonic() - self.started, 3)}

    @staticmethod
    def validate(report: dict) -> list[str]:
        errors = []
        executed: set[str] = set()
        launches = reused = 0
        for event in report.get("events", []):
            kind = event.get("kind")
            if kind == "launch":
                launches += 1
                if not isinstance(event.get("seconds"), (int, float)):
                    errors.append(f"launch of {event.get('leaf')} has no timing")
                if event.get("key") in executed:
                    errors.append(f"duplicate execution of {event.get('leaf')} {event.get('key')}")
                executed.add(event.get("key"))
            elif kind == "reuse":
                reused += 1
                if not event.get("reason"):
                    errors.append(f"reuse of {event.get('leaf')} without a reason")
            else:
                errors.append(f"unknown cost event {kind!r}")
        for event in report.get("events", []):
            if event.get("kind") == "reuse" and event.get("key") not in executed:
                errors.append(f"reuse without execution: {event.get('leaf')} {event.get('key')}")
        if (launches, reused) != (report.get("launches"), report.get("reused")):
            errors.append(f"reported counts {report.get('launches')}/{report.get('reused')} differ from events {launches}/{reused}")
        for job in report.get("jobs", []):
            for field in ("queue_wait", "transfer", "execution", "wall"):
                if not isinstance(job.get(field), (int, float)):
                    errors.append(f"job {job.get('role')} has no {field}")
        if not isinstance(report.get("wall"), (int, float)):
            errors.append("no end-to-end wall time")
        return errors


class SharedExecutor:
    """Coalesce identical leaf/context requests, including concurrent ones, into one launch."""

    def __init__(self, recorder: CostRecorder) -> None:
        self.recorder = recorder
        self.lock = threading.Lock()
        self.results: dict[str, dict] = {}
        self.pending: dict[str, threading.Event] = {}

    def request(self, leaf: str, context: dict, consumer: str, action) -> dict:
        key = identity(leaf, context)
        with self.lock:
            if key in self.results:
                self.recorder.reuse(leaf, key, consumer, "identical leaf and context in this run")
                return self.results[key]
            waiting = self.pending.get(key)
            if waiting is None:
                self.pending[key] = threading.Event()
        if waiting is not None:
            waiting.wait()
            self.recorder.reuse(leaf, key, consumer, "coalesced concurrent request")
            return self.results[key]
        started = time.monotonic()
        try:
            outcome = dict(action())
        except Exception as exc:  # a failed producer fails every consumer
            outcome = {"status": "fail", "error": str(exc)}
        outcome["id"] = key
        with self.lock:
            self.results[key] = outcome
            self.recorder.launch(leaf, key, time.monotonic() - started, consumer)
            self.pending.pop(key).set()
        return outcome


def git_blob(repo: Path, commit: str, path: str) -> bytes | None:
    result = subprocess.run(["git", "-C", str(repo), "cat-file", "blob", f"{commit}:{path}"],
                            capture_output=True, check=False)
    return result.stdout if result.returncode == 0 else None


def input_hashes(repo: Path, commit: str, paths: list[str]) -> dict[str, str]:
    """sha256 of each declared policy input as committed; absent inputs are named, never skipped."""
    hashes = {}
    for path in paths:
        body = git_blob(repo, commit, path)
        hashes[path] = hashlib.sha256(body).hexdigest() if body is not None else "absent"
    return hashes


def snapshot(repo: Path, commit: str, destination: Path) -> Path:
    """An immutable candidate: a local clone checked out at the exact commit, with history and no remote."""
    for args in (["git", "clone", "--quiet", "--no-checkout", str(repo), str(destination)],
                 ["git", "-C", str(destination), "checkout", "--quiet", "--detach", commit],
                 ["git", "-C", str(destination), "remote", "remove", "origin"]):
        result = subprocess.run(args, capture_output=True, text=True, check=False)
        if result.returncode:
            raise ValueError(f"snapshot step {args[1:4]} failed: {result.stderr.strip()}")
    head = subprocess.run(["git", "-C", str(destination), "rev-parse", "HEAD"], capture_output=True, text=True, check=False)
    if head.stdout.strip() != commit:
        raise ValueError(f"snapshot HEAD {head.stdout.strip()} differs from candidate {commit}")
    return destination


def route(role: dict, command: list[str], *, label: str, max_wait: int, runner_dir: Path = RUNNERS,
          distro: str | None = None) -> list[str]:
    """The fleet adapter: session work queues locally; other roles are pinned by platform and role."""
    if role["route"] == "session":
        return [sys.executable, str(runner_dir / "run-heavy"), "--max-wait", str(max_wait), "--label", label, "--", *command]
    argv = [sys.executable, str(runner_dir / "run-on-host"), "--need", role["need"]]
    if role["environment"] == "wsl":
        if not distro:
            raise ValueError("WSL role requires a distribution from the private fleet inventory")
        argv += ["--distro", distro]
    else:
        if role["race"]:
            argv.append("--race")
        if role["need"] == "linux":
            # A WSL distro can hold race admission, so --race does not keep a native Linux run off it (0022 W16).
            argv.append("--no-wsl")
    return argv + ["--max-wait", str(max_wait), "--label", label, "--", *command]


def resolve_distro(runner_dir: Path = RUNNERS) -> str:
    """Read the WSL target from the private fleet inventory; nothing is committed or recorded."""
    override = os.environ.get("GO_MCP_WSL_DISTRO")
    if override:
        return override
    result = subprocess.run([sys.executable, str(runner_dir / "pick-host"), "--need", "linux", "--dry-run"],
                            capture_output=True, text=True, timeout=300, check=False)
    match = re.search(r"\bwsl:([A-Za-z0-9._-]+)", result.stdout + result.stderr)
    if not match:
        raise ValueError("routing cannot express the WSL role: the fleet inventory offers no WSL target")
    return match.group(1)


def parse_runner_log(text: str, code: int) -> dict:
    """Queue wait and execution from run-heavy; whether run-on-host ran anything at all."""
    ran = not re.search(r'RUN-ON-HOST-RESULT \{[^\n]*"ran":\s*false', text)
    waited = re.findall(r"run-heavy: started .*?waited=(\d+(?:\.\d+)?)s", text)
    elapsed = re.findall(r"run-heavy: finished .*?elapsed=(\d+(?:\.\d+)?)s", text)
    if not ran or code == 75:
        status = "not-run"
    elif code == 0:
        status = "pass"
    elif code == 124:
        status = "timeout"
    elif code == 130:
        status = "cancelled"
    else:
        status = "fail"
    return {"ran": ran and code != 75, "status": status, "queue_wait": float(waited[-1]) if waited else 0.0,
            "execution": float(elapsed[-1]) if elapsed else None}


def plan_jobs(profile: dict) -> list[dict]:
    return [{"role": name, "physical": role["physical"], "route": role["route"]}
            for name, role in profile["roles"].items() if role["applicability"] == "required"]


def run_jobs(jobs: list[dict], execute, cancel: threading.Event | None = None) -> dict[str, dict]:
    """One worker per physical machine; that machine's jobs run strictly one after another."""
    cancel = cancel or threading.Event()
    groups: dict[str, list[dict]] = {}
    for job in jobs:
        groups.setdefault(job["physical"], []).append(job)
    results: dict[str, dict] = {}
    interrupted: list[BaseException] = []
    lock = threading.Lock()

    def worker(group: list[dict]) -> None:
        for job in group:
            if cancel.is_set():
                outcome = {"role": job["role"], "status": "cancelled", "results": []}
            else:
                try:
                    outcome = execute(job)
                except BaseException as exc:  # cancellation in one job cancels the rest
                    cancel.set()
                    with lock:
                        interrupted.append(exc)
                    outcome = {"role": job["role"], "status": "cancelled", "results": [], "error": str(exc)}
            with lock:
                results[job["role"]] = outcome
    threads = [threading.Thread(target=worker, args=(group,), daemon=True) for group in groups.values()]
    for thread in threads:
        thread.start()
    try:
        for thread in threads:
            while thread.is_alive():
                thread.join(0.2)
    except KeyboardInterrupt:
        cancel.set()
        for thread in threads:
            thread.join()
        raise
    if any(isinstance(exc, KeyboardInterrupt) for exc in interrupted):
        raise KeyboardInterrupt("job cancelled")
    return results


def environment_errors(role: dict, evidence: dict) -> list[str]:
    """The run must have reached the declared role, not a substitute sharing its GOOS."""
    errors = []
    if evidence.get("platform") != role["platform"]:
        errors.append(f"wrong environment: ran on {evidence.get('platform')!r}, role requires {role['platform']}")
    if bool(evidence.get("wsl")) != (role["environment"] == "wsl"):
        errors.append(f"environment substitution: WSL={bool(evidence.get('wsl'))} for a {role['environment']} role")
    if not str(evidence.get("go", "")).startswith("go"):
        errors.append("no compiler identity in environment evidence")
    return errors


def cell_report_errors(report: dict) -> list[str]:
    errors = []
    if not report.get("results"):
        errors.append("empty selection: cell reported no results")
    tools = report.get("tools") or {}
    if not tools.get("go"):
        errors.append("missing tool identity: go")
    if not report.get("environment"):
        errors.append("missing environment evidence")
    return errors
