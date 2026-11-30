"""Qualify the independent lifecycle oracle before checking any SDK candidate.

Queue with the fleet runner. Ordinary preparation/builds/tests use CGO off;
network access is confined to explicit candidate module preparation.
"""

import argparse
import hashlib
import json
import os
from pathlib import Path
import platform
import shutil
import sys
import tempfile
import unittest

from gate_common import report, run
from probe_sdk_subscriptions import prepare_candidate
from subscription_oracle import ObservationError
from subscription_peers import SCENARIOS, exercise_peer
import test_subscription_oracle

REQUIRED_TESTS = {
    "test_L01_interleaving_subset", "test_L01_exact_identities", "test_L01_ack_plants",
    "test_L01_rejection_and_empty_subset",
    "test_L02_delivery_plants", "test_L03_cancel_without_reply", "test_L03_cleanup_plants",
    "test_L04_graceful_orders", "test_L04_terminal_plants", "test_L05_completion_wins",
    "test_L05_cancel_wins_late_reply", "test_L05_late_response_plants",
    "test_L06_interrupt_and_fresh_listen", "test_L06_false_graceful_plant",
    "test_L07_frames_and_sse", "test_L07_inventory_and_carrier_plants",
    "test_observer_stdio", "test_observer_http", "test_observer_late_response",
    "test_observer_http_unchunked", "test_observer_chunked_interruption",
    "test_observer_wire_plants", "test_observer_cleanup_plant", "test_observer_delivery_plant",
}
REQUIRED_SCENARIOS = {"single", "overlap", "filters", "identities", "server-end", "completion-first", "interrupt", "reconnect"}


def qualify_oracle() -> int:
    names = set(unittest.defaultTestLoader.getTestCaseNames(test_subscription_oracle.LifecycleTests))
    failures = report("sa14.oracle.inventory", [] if names == REQUIRED_TESTS and set(SCENARIOS) == REQUIRED_SCENARIOS
                      else ["missing/extra oracle tests or transport scenarios"])
    suite = unittest.defaultTestLoader.loadTestsFromTestCase(test_subscription_oracle.LifecycleTests)
    result = unittest.TextTestRunner(verbosity=2, stream=sys.stdout).run(suite)
    errors = [test.id() + ": " + detail for test, detail in result.failures + result.errors]
    errors += [test.id() + ": unexpected skip: " + reason for test, reason in result.skipped]
    if result.testsRun != len(REQUIRED_TESTS):
        errors.append("missing expected test execution")
    if result.expectedFailures or result.unexpectedSuccesses:
        errors.append("expected-failure annotations are not permitted")
    failures += report("sa14.oracle", errors, f"{result.testsRun} required test groups; both real transports and plants passed")
    return failures


def qualify_sdk(root: Path, *, candidate: bool, allow_network: bool) -> int:
    pins = json.loads((root / "tools/versions.json").read_text())
    compiler = run(["go", "version"], root)
    fields = compiler.stdout.split()
    if compiler.returncode or len(fields) != 4 or fields[2] != pins["go"]["toolchain"]:
        return report("sa14.sdk.compiler", [compiler.stdout + compiler.stderr])
    print("SDK oracle compiler " + compiler.stdout.strip(), flush=True)
    source = root / "scripts/testdata/sdk_lifecycle.go.txt"
    print("SDK lifecycle fixture sha256=" + hashlib.sha256(source.read_bytes()).hexdigest(), flush=True)
    failures = 0
    with tempfile.TemporaryDirectory(prefix="mcp-sdk-lifecycle-") as temporary:
        scratch = Path(temporary)
        for filename in ("go.mod", "go.sum"):
            shutil.copyfile(root / filename, scratch / filename)
        shutil.copyfile(source, scratch / "main.go")
        if candidate:
            errors, _ = prepare_candidate(scratch, allow_network=allow_network)
            failures += errors
            if errors:
                return failures
        formatting = run(["gofmt", "-l", "main.go"], scratch)
        failures += report("sa14.sdk.format", [formatting.stdout + formatting.stderr]
                           if formatting.returncode or formatting.stdout.strip() else [])
        binary = scratch / ("fixture.exe" if os.name == "nt" else "fixture")
        built = run(["go", "build", "-o", str(binary), "."], scratch)
        failures += report("sa14.sdk.build", [] if not built.returncode else [built.stdout + built.stderr])
        if built.returncode:
            return failures
        observed = set()
        for mode in ("stdio", "http"):
            for scenario in SCENARIOS:
                name = "sa14.sdk." + mode + "." + scenario
                observed.add((mode, scenario))
                trace = []
                try:
                    errors = exercise_peer([str(binary)], mode, scenario, trace=trace)
                except (ObservationError, OSError, ValueError, KeyError, TypeError) as error:
                    errors = [str(error)]
                failures += report(name, errors)
                if errors:
                    print("SDK trace " + name + " " + json.dumps(trace, sort_keys=True), flush=True)
        expected = {(mode, scenario) for mode in ("stdio", "http") for scenario in REQUIRED_SCENARIOS}
        failures += report("sa14.sdk.inventory", [] if observed == expected else ["missing/extra SDK scenario"])
    return failures


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--sdk", choices=("baseline", "candidate"), help="assess SDK only after oracle controls pass")
    parser.add_argument("--allow-network", action="store_true", help="official candidate module preparation only")
    args = parser.parse_args()
    if args.allow_network and args.sdk != "candidate":
        parser.error("network preparation applies only to the approved candidate")
    root = Path(__file__).resolve().parent.parent
    original = {name: (root / name).read_bytes() for name in ("go.mod", "go.sum", "tools/versions.json")}
    print("lifecycle qualification native " + platform.system() + "/" + platform.machine(), flush=True)
    digest = hashlib.sha256()
    sources = ("scripts/subscription_oracle.py", "scripts/subscription_peers.py", "scripts/test_subscription_oracle.py",
               "scripts/qualify_subscription_lifecycle.py", "scripts/testdata/subscription_peer.py",
               "scripts/testdata/sdk_lifecycle.go.txt", "scripts/probe_sdk_subscriptions.py", "scripts/gate_common.py")
    for name in sorted((*sources, *original)):
        digest.update(name.encode() + b"\0" + (root / name).read_bytes() + b"\0")
    print("lifecycle qualification source sha256=" + digest.hexdigest(), flush=True)
    failures = qualify_oracle()
    if not failures and args.sdk:
        failures += qualify_sdk(root, candidate=args.sdk == "candidate", allow_network=args.allow_network)
    elif failures and args.sdk:
        failures += report("sa14.sdk.prerequisite", ["oracle unqualified; SDK evaluation not started"])
    failures += report("sa14.root-pin-preservation", [name + " changed" for name, body in original.items()
                                                     if (root / name).read_bytes() != body])
    print("Subscription lifecycle qualification failures", failures, flush=True)
    return int(bool(failures))


if __name__ == "__main__":
    raise SystemExit(main())
