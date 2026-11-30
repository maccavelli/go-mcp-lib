"""Run the prepared official MCP conformance runner offline and reconcile the inventory.

The prepared runner (scripts/prepare.py, never the -invalid- copy) runs both legs
at the 2026-07-28 wire against fixtures built from internal/conformance/: the
server leg against the server fixture over Streamable HTTP, the client leg
spawning the client adapter. Every one of the 89 frozen inventory scenarios is
then reconciled as pass, fail or not-applicable with a reason. Unscored and
unadvertised scenarios run and are reported, but are never counted as passes.

Run it through the heavy-run queue; it starts node and Go builds:
run-heavy -- python3 -B scripts/conformance.py [--output DIR]
"""

from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile
import threading
import time
from typing import Callable

from gate_common import environment
from prepare import verify_prepared

ROOT = Path(__file__).resolve().parent.parent
INVENTORY = "tools/acceptance-inventory.json"
REVISION = "2026-07-28"
SERVER_PACKAGE = "./internal/conformance/server"
CLIENT_PACKAGE = "./internal/conformance/client"
EXPECTED_CLASSES = {("server", "required"): 37, ("client", "required"): 32, ("server", "extension"): 10,
                    ("client", "extension"): 6, ("server", "pending"): 3, ("client", "added-after-release"): 1}
STATUSES = {"SUCCESS", "FAILURE", "WARNING", "SKIPPED", "INFO"}
TIMESTAMP = re.compile(r"-\d{4}-\d{2}-\d{2}T\d{2}-\d{2}-\d{2}-\d{3}Z$")
NO_OAUTH = ("the library ships no OAuth client; authorization is application-owned "
            "through transport.HTTPClientOptions.Client, so the library does not advertise it")
NO_TASKS = "the library implements and advertises no io.modelcontextprotocol/tasks extension"
# Scenarios whose feature the library does not advertise. Every other scenario
# names an advertised feature (C2, C4 in the stream 5B classification table).
UNADVERTISED = {**{("client", name): NO_OAUTH for name in (
    "auth/metadata-default", "auth/metadata-var1", "auth/metadata-var2", "auth/metadata-var3",
    "auth/basic-cimd", "auth/scope-from-www-authenticate", "auth/scope-from-scopes-supported",
    "auth/scope-omitted-when-undefined", "auth/scope-step-up", "auth/scope-retry-limit",
    "auth/token-endpoint-auth-basic", "auth/token-endpoint-auth-post", "auth/token-endpoint-auth-none",
    "auth/pre-registration", "auth/resource-mismatch", "auth/offline-access-scope",
    "auth/offline-access-not-supported", "auth/authorization-server-migration", "auth/iss-supported",
    "auth/iss-not-advertised", "auth/iss-supported-missing", "auth/iss-wrong-issuer", "auth/iss-unexpected",
    "auth/iss-normalized", "auth/metadata-issuer-mismatch", "auth/client-credentials-jwt",
    "auth/client-credentials-basic", "auth/enterprise-managed-authorization", "auth/dpop", "auth/dpop-nonce",
    "auth/wif-jwt-bearer")},
    **{("server", name): NO_TASKS for name in (
        "tasks-lifecycle", "tasks-capability-negotiation", "tasks-wire-fields", "tasks-request-state-removal",
        "tasks-mrtr-input", "tasks-request-headers", "tasks-dispatch-and-envelope", "tasks-status-notifications",
        "tasks-required-task-error", "tasks-mrtr-composition")}}


def load_rows(rows: list[dict]) -> list[dict]:
    """Hold the frozen inventory to its six classes before anything runs."""
    counts: dict[tuple[str, str], int] = {}
    for value in rows:
        key = (value["role"], value["scoring"])
        counts[key] = counts.get(key, 0) + 1
    if counts != EXPECTED_CLASSES or len({(value["role"], value["name"]) for value in rows}) != len(rows):
        raise ValueError(f"inventory class counts changed: {sorted(counts.items())}")
    return rows


def advertisement_errors(rows: list[dict], unadvertised: dict) -> list[str]:
    known = {(value["role"], value["name"]) for value in rows}
    return [f"unadvertised entry not in inventory: {role} {name}" for role, name in sorted(set(unadvertised) - known)]


def observe(checks: list[dict] | None) -> tuple[str, list[str], list[str], str]:
    """Return (pass|fail|missing, failures, warnings, reason) for one runner result."""
    if not checks:
        return "missing", [], [], "no result: the runner produced no checks"
    failures, warnings, successes = [], [], 0
    for item in checks:
        status, label = item.get("status"), f"{item.get('id', '?')}: {item.get('errorMessage') or item.get('description', '')}".rstrip(": ")
        if status not in STATUSES:
            failures.append(f"{label} (unknown check status {status!r})")
        elif status == "FAILURE":
            failures.append(label)
        elif status == "WARNING":
            warnings.append(label)
        elif status == "SUCCESS":
            successes += 1
    if failures:
        unknown = any("unknown check status" in failure for failure in failures)
        return "fail", failures, warnings, "unknown check status" if unknown else f"{len(failures)} failing check(s)"
    if not successes:
        return "fail", [], warnings, "no successful check among the runner's checks"
    return "pass", [], warnings, f"{successes} successful check(s)"


def disposition(row: dict, checks: list[dict] | None) -> dict:
    observation, failures, warnings, reason = observe(checks)
    key = (row["role"], row["name"])
    result = {"role": row["role"], "name": row["name"], "scoring": row["scoring"], "observation": observation,
              "failures": failures, "warnings": warnings, "needs-local-test": False}
    if key in UNADVERTISED:
        verdict = "not-applicable"
        reason = f"{row['scoring']}: {UNADVERTISED[key]}; runner observed {observation}"
    elif row["scoring"] != "required":
        verdict = "not-applicable"
        reason = (f"{row['scoring']}: not scored for {REVISION}; advertised feature, runner observed "
                  f"{observation}; requires a local test (PLAN 0016 Phase 5 step 2)")
        result["needs-local-test"] = True
    else:
        verdict = "pass" if observation == "pass" else "fail"
    result.update(disposition=verdict, reason=reason)
    return result


def collect_results(directory: Path, leg: str) -> dict[str, list[dict]]:
    """Map each scenario name to its checks.json content under one leg's output directory."""
    results: dict[str, list[dict]] = {}
    if not directory.is_dir():
        return results
    for path in sorted(directory.rglob("checks.json")):
        relative = path.parent.relative_to(directory).as_posix()
        name = TIMESTAMP.sub("", relative)
        if leg == "server":
            name = name.removeprefix("server-")
        if name in results:
            raise ValueError(f"duplicate result: {name}")
        try:
            value = json.loads(path.read_text())
        except (OSError, ValueError) as exc:
            raise ValueError(f"unreadable result: {name}: {exc}") from exc
        if not isinstance(value, list):
            raise ValueError(f"unreadable result: {name}: checks are not a list")
        results[name] = value
    return results


def reconcile(rows: list[dict], results: dict[str, dict[str, list[dict]]]) -> tuple[list[dict], list[str]]:
    dispositions = [disposition(value, results.get(value["role"], {}).get(value["name"])) for value in rows]
    known = {(value["role"], value["name"]) for value in rows}
    errors = [f"unexpected {role} result: {name}" for role in ("server", "client")
              for name in sorted(results.get(role, {})) if (role, name) not in known]
    return dispositions, errors


def exit_status(dispositions: list[dict], errors: list[str]) -> int:
    return 1 if errors or any(value["disposition"] == "fail" for value in dispositions) else 0


def summary(dispositions: list[dict]) -> dict:
    counts: dict[str, int] = {}
    for value in dispositions:
        key = f"{value['role']} {value['scoring']} {value['disposition']}"
        counts[key] = counts.get(key, 0) + 1
    return dict(sorted(counts.items()))


def print_report(dispositions: list[dict], errors: list[str]) -> None:
    labels = {"pass": "PASS", "fail": "FAIL", "not-applicable": "N/A"}
    for value in dispositions:
        print(f"{labels[value['disposition']]} {value['role']} {value['name']} [{value['scoring']}]: {value['reason']}")
        for failure in value["failures"]:
            print(f"    failure {failure}")
        for warning in value["warnings"]:
            print(f"    warning {warning}")
    for error in errors:
        print(f"FAIL reconciliation: {error}")
    for key, count in summary(dispositions).items():
        print(f"count {key}: {count}")


def prepared_source(root: Path, pin: dict, verify: Callable = verify_prepared) -> Path:
    """Return the verified prepared runner; the -invalid- copies are never candidates."""
    source = root / ".cache/prepared" / ("conformance-" + pin["commit"])
    if not (source / "prepared.json").is_file():
        raise ValueError("conformance not prepared; run setup --allow-network explicitly")
    receipt = json.loads((source / "prepared.json").read_text())
    verify(source, pin, receipt.get("tools"))
    return source


def go_environment() -> dict[str, str]:
    return environment(network=False)


def runner_commands(source: Path, url: str, client: str, output: Path) -> list[list[str]]:
    """The two runner legs; the client command is split on spaces by the runner."""
    if any(character.isspace() for character in client):
        raise ValueError("client command path contains whitespace; the runner splits it")
    common = ["--requirements", REVISION, "--verbose"]
    return [["node", "dist/index.js", "server", "--url", url, "-o", str(output / "server"), *common],
            ["node", "dist/index.js", "client", "--command", client, "-o", str(output / "client"), *common]]


def start_server(args: list[str], timeout: float = 30) -> tuple[subprocess.Popen, str]:
    """Start the fixture and wait for its single url= line."""
    process = subprocess.Popen(args, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, text=True,
                               start_new_session=True)
    found: list[str] = []

    def read() -> None:
        line = process.stdout.readline()
        if line.startswith("url="):
            found.append(line[4:].strip())
    reader = threading.Thread(target=read, daemon=True)
    reader.start()
    reader.join(timeout)
    if not found:
        stop_server(process)
        raise ValueError(f"fixture server printed no URL within {timeout}s")
    return process, found[0]


def stop_server(process: subprocess.Popen) -> None:
    if process.poll() is None:
        process.terminate()
        try:
            process.wait(10)
        except subprocess.TimeoutExpired:
            process.kill()
            process.wait()
    if process.stdout:
        process.stdout.close()


def build(output: Path) -> tuple[Path, Path]:
    binaries = (output / "bin/conformance-server", output / "bin/conformance-client")
    for binary, package in zip(binaries, (SERVER_PACKAGE, CLIENT_PACKAGE)):
        result = subprocess.run(["go", "build", "-o", str(binary), package], cwd=ROOT, env=go_environment(),
                                capture_output=True, text=True, timeout=600, check=False)
        if result.returncode:
            raise ValueError(f"go build {package} exit {result.returncode}: {(result.stdout + result.stderr)[-2000:]}")
    return binaries


def run_leg(command: list[str], source: Path, log: Path, timeout: int) -> int:
    with log.open("w") as handle:
        result = subprocess.run(command, cwd=source, stdout=handle, stderr=subprocess.STDOUT, timeout=timeout,
                                env=dict(os.environ), check=False)
    return result.returncode


def execute(output: Path) -> int:
    pins = json.loads((ROOT / "tools/versions.json").read_text())
    rows = load_rows(json.loads((ROOT / INVENTORY).read_text())["scenarios"])
    problems = advertisement_errors(rows, UNADVERTISED)
    if problems:
        for problem in problems:
            print(f"FAIL advertisement: {problem}")
        return 1
    source = prepared_source(ROOT, pins["conformance"])
    if shutil.which("node") is None:
        raise ValueError("node is not on PATH")
    server_binary, client_binary = build(output)
    process, url = start_server([str(server_binary)])
    statuses = {}
    try:
        commands = runner_commands(source, url, str(client_binary), output)
        for leg, command in zip(("server", "client"), commands):
            started = time.monotonic()
            statuses[leg] = run_leg(command, source, output / f"{leg}.log", timeout=1800)
            print(f"runner {leg}: exit {statuses[leg]} in {time.monotonic() - started:.1f}s; log {output / (leg + '.log')}")
    finally:
        stop_server(process)
    results = {leg: collect_results(output / leg, leg) for leg in ("server", "client")}
    dispositions, errors = reconcile(rows, results)
    (output / "reconciliation.json").write_text(json.dumps(
        {"runner-exit": statuses, "summary": summary(dispositions), "errors": errors,
         "dispositions": dispositions}, indent=2, sort_keys=True) + "\n")
    print_report(dispositions, errors)
    print(f"reconciliation: {output / 'reconciliation.json'}")
    return exit_status(dispositions, errors)


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--output", type=Path, help="retained result directory (default: a new temporary directory)")
    args = parser.parse_args(argv)
    output = args.output.resolve() if args.output else Path(tempfile.mkdtemp(prefix="mcp-conformance-"))
    output.mkdir(parents=True, exist_ok=True)
    try:
        return execute(output)
    except (OSError, ValueError, subprocess.TimeoutExpired) as exc:
        print(f"FAIL conformance: {exc}")
        return 1


if __name__ == "__main__":
    sys.exit(main())
