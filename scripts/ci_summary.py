"""CI plumbing for .github/workflows/verify.yml; it runs no gate itself (CI01).

summary  The final job (CI06). Reads `toJSON(needs)` from CI_NEEDS and the required job set
         from the workflow file. It fails when any required job failed, was cancelled, was
         skipped, is missing, or reports anything but success, and when needs names an
         undeclared job. Every bad job is reported; one does not hide another.
native   Each cell's identity (CI02). The Go toolchain on PATH must be the cell's version,
         native to the runner's OS and architecture (no emulation), with the expected CGO mode.

python scripts/ci_summary.py summary --workflow .github/workflows/verify.yml
python scripts/ci_summary.py native --goos linux --goarch amd64 --go 1.27.4 --cgo 0
"""

from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
import platform
import subprocess
import sys

from gate_common import report
from verify_workflow import parse

MACHINES = {"x86_64": "amd64", "amd64": "amd64", "x64": "amd64", "arm64": "arm64", "aarch64": "arm64"}
GO_ENV = ("GOOS", "GOARCH", "GOHOSTOS", "GOHOSTARCH", "GOVERSION", "CGO_ENABLED")


def required_jobs(document: dict, summary_job: str) -> list[str]:
    jobs = document.get("jobs")
    if not isinstance(jobs, dict):
        raise ValueError("workflow has no jobs mapping")
    return sorted(set(jobs) - {summary_job})


def evaluate(needs: object, required: list[str]) -> list[str]:
    """Return one error per bad, missing or undeclared job; an empty list only for full success."""
    if not required:
        return ["workflow declares no required job"]
    if not isinstance(needs, dict):
        return [f"needs is not an object: {type(needs).__name__}"]
    errors = []
    for name in required:
        if name not in needs:
            errors.append(f"{name}: required job missing from needs")
            continue
        entry = needs[name]
        if not isinstance(entry, dict) or "result" not in entry:
            errors.append(f"{name}: malformed needs entry {entry!r}")
        elif entry["result"] != "success":
            errors.append(f"{name}: result {entry['result']!r}")
    errors.extend(f"{name}: job is not declared in the workflow" for name in sorted(set(needs) - set(required)))
    return errors


def summary(workflow: Path, job: str) -> int:
    try:
        raw = os.environ.get("CI_NEEDS")
        if raw is None:
            raise ValueError("CI_NEEDS is not set; pass ${{ toJSON(needs) }}")
        needs = json.loads(raw)
        required = required_jobs(parse(workflow.read_text()), job)
    except (OSError, ValueError) as exc:
        return int(bool(report("summary", [str(exc)])))
    errors = evaluate(needs, required)
    return int(bool(report("summary", errors, f"{len(required)} required jobs succeeded: {', '.join(required)}")))


def native_errors(expected: dict, go_env: dict, machine: str) -> list[str]:
    goos, goarch = expected["goos"], expected["goarch"]
    wants = {"GOOS": goos, "GOHOSTOS": goos, "GOARCH": goarch, "GOHOSTARCH": goarch,
             "GOVERSION": "go" + expected["go"], "CGO_ENABLED": expected["cgo"]}
    errors = [f"{key} is {go_env.get(key)!r}, want {value!r}" for key, value in wants.items() if go_env.get(key) != value]
    if MACHINES.get(machine.lower()) != goarch:
        errors.append(f"host machine {machine!r} is not native {goarch}")
    return errors


def native(expected: dict) -> int:
    try:
        result = subprocess.run(["go", "env", "-json", *GO_ENV], capture_output=True, text=True, timeout=120, check=False)
        if result.returncode:
            raise ValueError(f"go env exit {result.returncode}: {result.stderr.strip()}")
        go_env = json.loads(result.stdout)
        if not isinstance(go_env, dict):
            raise ValueError("go env output is not an object")
    except (OSError, ValueError, subprocess.TimeoutExpired) as exc:
        return int(bool(report("native", [str(exc)])))
    machine = platform.machine()
    errors = native_errors(expected, go_env, machine)
    detail = f"{go_env.get('GOOS')}/{go_env.get('GOARCH')} {go_env.get('GOVERSION')} CGO_ENABLED={go_env.get('CGO_ENABLED')} machine={machine}"
    return int(bool(report("native", errors, detail)))


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    commands = parser.add_subparsers(dest="command", required=True)
    final = commands.add_parser("summary")
    final.add_argument("--workflow", type=Path, required=True)
    final.add_argument("--job", default="summary")
    identity = commands.add_parser("native")
    for name in ("goos", "goarch", "go"):
        identity.add_argument("--" + name, required=True)
    identity.add_argument("--cgo", choices=("0", "1"), required=True)
    args = parser.parse_args(argv)
    if args.command == "summary":
        return summary(args.workflow, args.job)
    return native({"goos": args.goos, "goarch": args.goarch, "go": args.go, "cgo": args.cgo})


if __name__ == "__main__":
    sys.exit(main())
