"""Portable Make dispatch; existing Python gates own each validation leaf."""

from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile

import gate
from gate_common import (MODULES, TEST_TIMEOUTS, TIMEOUT_GRACE, linter_executable, npm_entry, npm_prefix, precheck, race_module,
                         report, revive_executable, run, selected_modules)

ROOT = Path(__file__).resolve().parent.parent
MODULE_GOALS = {"fmt-check": {"fmt"}, "lint": {"lint"}, "vet": {"vet"},
                "test": {"vet", "test"}, "pre-add-check": {"fmt", "vet", "test", "lint"}}
# tools/cicd-profile.json declares the same goal-to-leaf graph; test_cicd_contract.py
# rejects any difference (0002 LC13).
LEAF_GOALS = {"setup": {"setup"}, "setup-network": {"setup"}, "setup-ci-npm": {"ci-npm"},
              "check-records": {"records"}, "markdownlint": {"markdown"},
              "docs-check": {"records", "markdown"}, "inventory-check": {"inventory"},
              "generate-check": {"generated"}, "build-check": {"generated"},
              "gate-selftest": {"selftest", "lint-controls"}, "lint-selftest": {"lint-controls"},
              "coverage-check": {"coverage"}, "conformance": {"conformance"}, "race": {"race"},
              "preflight": {"preflight"}, "verify-receipt": {"verify-receipt"},
              "vuln-evidence": {"vuln-evidence"}, "cicd-inspect": {"scaffold"},
              "help": set(), "all": set()}
COVERAGE_FLOOR = 80
# conformance builds the fixtures and runs the prepared official runner under node; it is
# never part of pre-add-check. race is the only leaf that enables CGO, inside its go test child.
HEAVY_LEAVES = {"generated", "selftest", "setup", "lint-controls", "coverage", "conformance", "race", "vuln-evidence"}
# preflight queues each of its own host jobs, so it never runs inside another queued worker.
ORCHESTRATORS = {"preflight"}
SELFTESTS = ("test_gate.py", "test_r2_evidence.py", "test_make_tasks.py", "test_library_layout.py",
             "test_coverage_report.py", "test_conformance.py", "test_ci_summary.py", "test_verify_workflow.py",
             "test_cicd_contract.py", "test_cicd_receipt.py", "test_refresh_generation_pins.py", "test_bench_medians.py",
             "test_qualify_r2_product.py")
GOALS = {**MODULE_GOALS, **LEAF_GOALS}


MARKDOWN_PROBE_TARGET = ".setup-probe-no-such-file.md"


def selections(goals: list[str]) -> tuple[frozenset[str], frozenset[str]]:
    checks, leaves = set(), set()
    for goal in goals:
        if goal not in GOALS:
            raise ValueError(f"unknown Make goal: {goal}")
        if goal in MODULE_GOALS:
            checks.update(MODULE_GOALS[goal])
        else:
            leaves.update(LEAF_GOALS[goal])
    return frozenset(checks), frozenset(leaves)


def print_help() -> None:
    print("Local validation: make <target> [MODULE=" + "|".join(("all", *MODULES)) + "]")
    print("Normal Go checks use CGO=0, readonly independent modules and offline dependencies.")
    print("lint covers the native host; the native fleet qualification covers every supported tuple.")
    for name in GOALS:
        if name != "all":
            print("  " + name)
    print("setup-network explicitly prepares pinned dependencies and the Markdown tool.")
    print("setup-ci-npm installs the pinned npm on a CI runner (CI and GITHUB_ACTIONS true) and refuses elsewhere.")
    print("Heavy goals queue through run-heavy; a single-tenant CI runner sets CI=true and GO_MCP_DEDICATED_RUNNER=1.")
    print("race runs the preferred-Go -race lane with CGO only inside its go test child.")
    print("preflight runs the native fleet matrix from an exact-commit snapshot and writes a readiness receipt;")
    print("verify-receipt reads pre-push ref lines on stdin; vuln-evidence records the owner's govulncheck scan.")
    print("Deferred product gates (fuzz, budgets, API, wire) stay listed in tools/cicd-profile.json.")


def command(case: str, args: list[str], cwd: Path = ROOT, *, network: bool = False) -> int:
    result = run(args, cwd, network=network, timeout=1800)
    print(result.stdout, end="", flush=True)
    print(result.stderr, end="", file=sys.stderr, flush=True)
    return report(case, [] if result.returncode == 0 else [f"exit {result.returncode}"])


def coverage(module: str) -> int:
    """Measure each module cross-package and hold every package and the total to the floor."""
    tools = {"GO_MCP_LINTER": linter_executable(ROOT), "GO_MCP_REVIVE": revive_executable(ROOT)}
    failures = 0
    with tempfile.TemporaryDirectory(prefix="mcp-coverage-") as directory:
        for name, relative in selected_modules(module):
            profile = Path(directory) / f"{name}.out"
            # The same tests as the test leaf, so the same declared module bound (gate_common TEST_TIMEOUTS):
            # the process is killed at the bound and each binary's -timeout is the bound minus the grace.
            bound = TEST_TIMEOUTS[name]
            result = run(["go", "test", "-vet=off", "-count=1", f"-timeout={bound - TIMEOUT_GRACE}s", "-coverpkg=./...",
                          f"-coverprofile={profile}", "./..."],
                         ROOT / relative, timeout=bound, env_updates=tools)
            if result.returncode:
                # Report the module's complete output: a fixed tail slice hides the failing cases it exists to name (0023 Q7).
                failures += report(f"coverage.{name}.test", [f"go test exit {result.returncode}: {result.stdout}{result.stderr}"])
                continue
            failures += command(f"coverage.{name}", [sys.executable, "-B", "scripts/coverage_report.py",
                                                     "--min", str(COVERAGE_FLOOR), str(profile)])
    return failures


def install_ci_npm(pins: dict) -> int:
    """0027 N9: install the pinned npm globally on a CI runner and require it to report the pin.

    Both CI and GITHUB_ACTIONS must be "true", so the goal never changes a developer host (their npm is the
    owner's). The install runs from an argument list; the version is read back, never assumed.
    """
    if any(os.environ.get(name) != "true" for name in ("CI", "GITHUB_ACTIONS")):
        return report("setup-ci-npm", ["refused: it runs only on a CI runner (CI and GITHUB_ACTIONS must both be true)"])
    want = pins["conformance"]["npm"]
    # 0027 N16: install into the prefix of the npm the gates run, never npm's configured global prefix, which
    # differs from it on the Windows runners; then require PATH to resolve that same entry point.
    entry = npm_entry("npm")
    if entry is None or not entry.is_file():
        return report("setup-ci-npm", ["the npm entry point on PATH is unavailable"])
    try:
        prefix = npm_prefix(entry)
    except ValueError as exc:
        return report("setup-ci-npm", [str(exc)])
    print(f"setup-ci-npm: npm entry point {entry}; --prefix {prefix}", flush=True)
    failed = command("setup-ci-npm.install", ["npm", "install", "-g", "--prefix", str(prefix), f"npm@{want}"], network=True)
    if failed:
        return failed
    after = npm_entry("npm")
    if after != entry:
        return report("setup-ci-npm", [f"the npm on PATH moved during the install: {after} is not {entry}"])
    result = run(["npm", "--version"], ROOT)
    got = result.stdout.strip()
    return report("setup-ci-npm", [] if result.returncode == 0 and got == want else [f"want {want}; got {got!r}"], want)


def execute(goals: list[str], module: str, checks: frozenset[str], leaves: frozenset[str]) -> int:
    pins = json.loads((ROOT / "tools/versions.json").read_text())
    failures = 0
    if {"help", "all"} & set(goals):
        print_help()
    if "ci-npm" in leaves:
        failures += install_ci_npm(pins)
    if "setup" in leaves:
        online = "setup-network" in goals
        failures += gate.main(["setup", *(["--allow-network"] if online else [])])
        if online:
            version = pins["lint"]["markdownlint-cli2"]["version"]
            # --help exits 2 by design, so it cannot verify the download. `npm cache add` stores only the
            # named package, not its dependencies, so the online step runs the pinned package once through
            # npx (installing its whole tree), then proves it runs offline. The target matches nothing.
            spec = f"markdownlint-cli2@{version}"
            probe = ["--no-globs", MARKDOWN_PROBE_TARGET]
            failures += command("setup.markdown.fetch", ["npx", "--yes", spec, *probe], network=True)
            failures += command("setup.markdown", ["npx", "--offline", "--yes", spec, *probe])
    if checks:
        failures += precheck(ROOT, module, pins, checks)
    if "generated" in leaves:
        failures += command("generated", ["go", "run", ".", "check", "--repo", "../..", "--format", "json"], ROOT / "cmd/mcpgen")
    if "inventory" in leaves:
        failures += gate.main(["inventory"])
    if "records" in leaves:
        failures += command("records", [sys.executable, "-B", "scripts/check_records.py", "--check-all"])
    if "markdown" in leaves:
        version = pins["lint"]["markdownlint-cli2"]["version"]
        failures += command("markdown", ["npx", "--offline", "--yes", f"markdownlint-cli2@{version}"])
    if "selftest" in leaves:
        for name in SELFTESTS:
            failures += command(name, [sys.executable, "-B", "scripts/" + name])
    if "lint-controls" in leaves:
        failures += command("lint-controls", [sys.executable, "-B", "scripts/verify_make_lint.py"])
    if "coverage" in leaves:
        failures += coverage(module)
    if "conformance" in leaves:
        failures += command("conformance", [sys.executable, "-B", "scripts/conformance.py"])
    if "race" in leaves:
        for name, relative in selected_modules(module):
            failures += race_module(ROOT / relative, name, pins)
    if leaves & {"scaffold", "vuln-evidence", "preflight", "verify-receipt"}:
        import preflight
        for leaf, mode in (("scaffold", "cicd-inspect"), ("vuln-evidence", "vuln-evidence"),
                           ("preflight", "preflight"), ("verify-receipt", "verify-receipt")):
            if leaf in leaves:
                failures += report(leaf, [] if preflight.main([mode]) == 0 else [f"{mode} failed"])
    return int(bool(failures))


DEDICATED_RUNNER = "GO_MCP_DEDICATED_RUNNER"


def dedicated_runner() -> str:
    """Return a ticket when this is a single-tenant CI runner, which is its own admitted queue.

    GO_MCP_DEDICATED_RUNNER=1 is honoured only with CI=true, so a fleet host cannot use it to
    bypass run-heavy. Any other value fails instead of quietly queueing or bypassing.
    """
    value = os.environ.get(DEDICATED_RUNNER)
    if value is None or value == "":
        return ""
    if value != "1":
        raise ValueError(f"invalid {DEDICATED_RUNNER}={value!r}; only 1 marks a dedicated CI runner")
    if os.environ.get("CI") != "true":
        raise ValueError(f"{DEDICATED_RUNNER}=1 requires CI=true; fleet hosts queue through run-heavy")
    return "dedicated-ci-runner"


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--module", choices=("all", *MODULES), default="all")
    parser.add_argument("--worker", action="store_true", help=argparse.SUPPRESS)
    parser.add_argument("goals", nargs="*", choices=None)
    args = parser.parse_args(argv)
    goals = args.goals or ["help"]
    try:
        checks, leaves = selections(goals)
        if not checks and not leaves:
            print_help()
            return 0
        heavy = bool("test" in checks or leaves & HEAVY_LEAVES)
        if leaves & ORCHESTRATORS and (heavy or args.worker or os.environ.get("DEV_HOST_QUEUE_TICKET")):
            raise ValueError("preflight queues its own host jobs; run it alone, outside a queued worker")
        ticket = os.environ.get("DEV_HOST_QUEUE_TICKET") or dedicated_runner()
        if args.worker and heavy and not ticket:
            raise ValueError("heavy worker requires an admitted host queue ticket")
        if heavy and not ticket:
            # Every heavy leaf needs session-host state (pinned tools from setup-network, git-ignored
            # .cache/), which a remote fleet host lacks, so queue locally rather than run-on-host.
            runner = Path.home() / ".agents/skills/available-dev-hosts/scripts/run-heavy"
            if not runner.is_file():
                raise ValueError("fleet runner unavailable; install the operator's available-dev-hosts tooling")
            result = subprocess.run([sys.executable, str(runner), "--label", "mcp-make",
                                     "--", "python3", "-B", "scripts/make_tasks.py", "--worker",
                                     "--module", args.module, *goals], cwd=ROOT, check=False)
            return result.returncode
        return execute(goals, args.module, checks, leaves)
    except (OSError, ValueError, KeyError, TypeError) as exc:
        return int(bool(report("make", [str(exc)])))


if __name__ == "__main__":
    raise SystemExit(main())
