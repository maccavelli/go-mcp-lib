"""Qualify the owned extension against the independent real-wire observer.

The pinned root dependency remains unchanged. This isolated candidate lane is
not controlled adoption or a consumer readiness claim. Run via the fleet queue.
"""

import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import sys
import tempfile
import unittest

from gate_common import account_tests, failed_test_diagnostics, report, run
from probe_sdk_subscriptions import prepare_candidate
from qualify_subscription_lifecycle import qualify_oracle
from subscription_oracle import ObservationError
from subscription_peers import SCENARIOS, exercise_peer, exercise_shutdown

PACKAGE = "github.com/maccavelli/go-mcp-lib/mcp"
REQUIRED_TESTS = {"TestSubscriptionEndParameters", "TestSubscriptionEndConcurrency", "TestSubscriptionReadyReentrant"}
EVIDENCE_TESTS = {"test_LO10_control_body_and_stderr", "test_LO10_natural_exit",
                  "test_LO10_shutdown_positive", "test_LO10_failed_control_keeps_wire", "test_LO10_inventory",
                  "test_LO10_independent_stream_after_error"}
REQUIRED_CASES = {"owned.wire." + mode + "." + scenario for mode in ("stdio", "http")
                  for scenario in ("single", "overlap", "filters", "identities", "server-end",
                                   "completion-first", "interrupt", "reconnect")}
REQUIRED_CASES |= {"owned.shutdown." + mode for mode in ("stdio", "http")}
REQUIRED_CASES |= {"owned.http-opaque-end", "owned.shutdown.session", "owned.shutdown.run",
                   "owned.shutdown.expired", "owned.shutdown.observers", "owned.shutdown.uncooperative-handler",
                   "owned.shutdown.blocked-sdk-write", "owned.shutdown.ordinary-drain", "owned.shutdown.cleanup-fault",
                   "owned.shutdown.eof-before-dispatch", "owned.shutdown.readiness-race", "owned.shutdown.id-reuse"}


def missing_cases(observed: set[str]) -> list[str]:
    missing = ["unexecuted required case " + case for case in sorted(REQUIRED_CASES - observed)]
    return missing + ["unexpected case " + case for case in sorted(observed - REQUIRED_CASES)]


def qualify_evidence() -> int:
    from test_subscription_evidence import EvidenceTests
    names = set(unittest.defaultTestLoader.getTestCaseNames(EvidenceTests))
    failures = report("owned.evidence.inventory", [] if names == EVIDENCE_TESTS else ["missing/extra LO10 test"])
    suite = unittest.defaultTestLoader.loadTestsFromTestCase(EvidenceTests)
    result = unittest.TextTestRunner(verbosity=2, stream=sys.stdout).run(suite)
    errors = [test.id() + ": " + detail for test, detail in result.failures + result.errors]
    errors += [test.id() + ": unexpected skip: " + reason for test, reason in result.skipped]
    if result.testsRun != len(EVIDENCE_TESTS) or result.expectedFailures or result.unexpectedSuccesses:
        errors.append("incomplete or expected-failure LO10 execution")
    return failures + report("owned.evidence", errors, f"{result.testsRun} independently required evidence groups")


def qualify_evidence_plants(root: Path) -> int:
    mutations = {
        "drop-control-body": ("subscription_peers.py", '"body": body[:LIMIT].decode("utf-8", errors="replace")', '"body": ""', "FAIL LO10.control-body-lost"),
        "drop-stderr": ("subscription_peers.py", "self.stderr_tail.extend(body)", "self.stderr_tail.extend(b'')", "FAIL LO10.stderr-lost"),
        "drop-exit": ("subscription_peers.py", '"returncode": self.process.poll()', '"returncode": 0', "FAIL LO10.natural-exit-lost"),
        "drop-terminal-events": ("subscription_peers.py", "errors += peer.collect_terminal(oracle)", "errors += []", "FAIL LO10.failure-masked-wire"),
        "stop-at-first-stream-error": ("subscription_peers.py", "oracle.closed(stream, cause=str(value))\n                continue", "oracle.closed(stream, cause=str(value))\n                return errors", ("FAIL LO10.independent-wire-hidden", "FAIL LO10.independent-closure-hidden")),
        "missing-case": ("qualify_owned_subscriptions.py", '\n    return missing + ["unexpected case " + case for case in sorted(observed - REQUIRED_CASES)]', "\n    return []", "FAIL LO10.omitted-shutdown-not-detected"),
    }
    failures = 0
    for name, (file, before, after, expected) in mutations.items():
        with tempfile.TemporaryDirectory(prefix="mcp-evidence-plant-") as temporary:
            scratch = Path(temporary) / "scripts"
            shutil.copytree(root / "scripts", scratch, ignore=shutil.ignore_patterns("__pycache__"))
            target = scratch / file
            body = target.read_text()
            if body.count(before) != 1:
                failures += report("owned.evidence.plant." + name, ["missing or duplicated mutation anchor"])
                continue
            modified = body.replace(before, after, 1)
            target.write_text(modified)
            if target.read_text() != modified:
                failures += report("owned.evidence.plant." + name, ["mutation failed to land"])
                continue
            result = run([sys.executable, "-B", "-u", "qualify_owned_subscriptions.py", "--evidence-only"], scratch)
            assertions = (expected,) if isinstance(expected, str) else expected
            caught = [assertion for assertion in assertions if assertion in result.stdout + result.stderr]
            errors = [] if result.returncode == 1 and caught else [
                f"plant not caught by its assertion: exit={result.returncode}; {result.stdout}{result.stderr}"]
            failures += report("owned.evidence.plant." + name, errors, "child exit 1; " + ", ".join(caught))
    return failures


def plant(root: Path, name: str) -> None:
    path = root / "mcp/subscriptions.go"
    body = path.read_text()
    if name == "inactive-end":
        before = 'if !active {\n\t\treturn typed(ErrProtocol, "subscription unavailable or not ready", errInactiveSubscription)'
        after = before.replace("if !active {", "if !active && false {")
    elif name == "wrong-cancellation-id":
        before = 'body, err := codec.Marshal(p.CancelledNotification{JSONRPC: "2.0", Method: "notifications/cancelled", Params: *snapshot}, codec.DefaultBounds())'
        after = 'snapshot.RequestID, err = p.RequestIDFromString("wrong-listen")\n\tif err != nil { return err }\n\t' + before
    elif name == "drop-cancellation":
        before = 'if err := c.failure.Emit(ctx, body); err != nil {'
        # The actual handler is stopped but the validated message is discarded.
        # Keep body referenced so this defect compiles and fails behaviorally.
        after = 'if err := func() error { if len(body) == 0 { return io.ErrUnexpectedEOF }; return nil }(); err != nil {'
    else:
        raise ValueError("unknown scratch mutation")
    if body.count(before) != 1:
        raise ValueError("plant anchor missing or duplicated")
    modified = body.replace(before, after, 1)
    path.write_text(modified)
    if path.read_text() != modified:
        raise ValueError("plant failed to land")


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--allow-network", action="store_true", help="official candidate acquisition only")
    parser.add_argument("--plant", choices=("inactive-end", "wrong-cancellation-id", "drop-cancellation"))
    parser.add_argument("--evidence-only", action="store_true", help="qualify the LO10 observer without building Go")
    parser.add_argument("--evidence-plants", action="store_true", help="reject deliberate scratch defects in LO10")
    args = parser.parse_args()
    root = Path(__file__).resolve().parent.parent
    if args.evidence_only:
        return int(bool(qualify_evidence()))
    if args.evidence_plants:
        return int(bool(qualify_evidence_plants(root)))
    original = {name: (root / name).read_bytes() for name in ("go.mod", "go.sum", "tools/versions.json")}
    pins = json.loads(original["tools/versions.json"])
    compiler = run(["go", "version"], root)
    fields = compiler.stdout.split()
    failures = report("owned.compiler", [] if not compiler.returncode and len(fields) == 4
                      and fields[2] == pins["go"]["toolchain"] else [compiler.stdout + compiler.stderr], compiler.stdout.strip())
    sources = [*root.glob("mcp/*.go"), *root.glob("internal/transporthandle/*.go"),
               *root.glob("transport/*.go"), Path(__file__).resolve(),
               root / "scripts/testdata/owned_lifecycle.go.txt", root / "tools/test-inventory.json",
               root / "scripts/subscription_peers.py", root / "scripts/subscription_oracle.py",
               root / "scripts/test_subscription_evidence.py", root / "scripts/test_subscription_oracle.py",
               root / "scripts/testdata/subscription_peer.py", root / "scripts/gate_common.py",
               root / "scripts/qualify_http_abort.py",
               root / "scripts/qualify_subscription_lifecycle.py", root / "scripts/probe_sdk_subscriptions.py",
               *(root / name for name in original)]
    digest = hashlib.sha256()
    for source in sorted(sources):
        digest.update(source.relative_to(root).as_posix().encode() + b"\0" + source.read_bytes() + b"\0")
    print("owned subscription source sha256=" + digest.hexdigest(), flush=True)
    print("raw SDK control sha256=" + hashlib.sha256((root / "scripts/testdata/sdk_lifecycle.go.txt").read_bytes()).hexdigest(), flush=True)
    failures += qualify_oracle()
    failures += qualify_evidence()
    if failures:
        return 1
    with tempfile.TemporaryDirectory(prefix="mcp-owned-subscriptions-") as temporary:
        scratch = Path(temporary) / "module"
        shutil.copytree(root, scratch, ignore=shutil.ignore_patterns(
            ".git", ".cache", "node_modules", "__pycache__", ".agents", ".claude"))
        acquired, _ = prepare_candidate(scratch, allow_network=args.allow_network)
        failures += acquired
        if acquired:
            report("owned.case.inventory", missing_cases(set()))
            return 1
        if args.plant:
            plant(scratch, args.plant)
        pattern = "^(" + "|".join(sorted(REQUIRED_TESTS)) + ")$"
        result = run(["go", "test", "-vet=off", "-count=1", "-json", "-timeout=30s", "-run=" + pattern, "./mcp"], scratch)
        errors, passed = account_tests(result.stdout, {PACKAGE}, required_tests={(PACKAGE, name) for name in REQUIRED_TESTS})
        errors += failed_test_diagnostics(result.stdout)
        if result.returncode:
            errors.append(f"go test exit {result.returncode}; logs: {getattr(result, 'log_directory', 'unavailable')}")
        if result.stderr:
            print(result.stderr, flush=True)
        failures += report("owned.unit", errors, f"{passed} tests/subtests passed; three required groups accounted")
        fixture = scratch / "internal/contracttest/ownedfixture"
        fixture.mkdir()
        shutil.copyfile(root / "scripts/testdata/owned_lifecycle.go.txt", fixture / "main.go")
        formatting = run(["gofmt", "-l", str(fixture / "main.go")], scratch)
        failures += report("owned.fixture-format", [] if not formatting.returncode and not formatting.stdout.strip()
                           else [formatting.stdout + formatting.stderr])
        binary = Path(temporary) / ("fixture.exe" if os.name == "nt" else "fixture")
        built = run(["go", "build", "-o", str(binary), "./internal/contracttest/ownedfixture"], scratch)
        failures += report("owned.fixture-build", [] if not built.returncode else [built.stdout + built.stderr])
        observed = set()
        if not built.returncode:
            for mode in ("stdio", "http"):
                for scenario in SCENARIOS:
                    observed.add("owned.wire." + mode + "." + scenario)
                    trace = []
                    name = "owned.wire." + mode + "." + scenario
                    try:
                        errors = exercise_peer([str(binary)], mode, scenario, trace=trace)
                    except (ObservationError, OSError, ValueError, KeyError, TypeError) as error:
                        errors = [str(error)]
                    failures += report(name, errors)
                    if errors:
                        print("owned trace " + name + " " + json.dumps(trace, sort_keys=True), flush=True)
            for mode in ("stdio", "http"):
                observed.add("owned.shutdown." + mode)
                trace = []
                try:
                    errors = exercise_shutdown([str(binary)], mode, trace)
                except (ObservationError, OSError, ValueError, KeyError, TypeError) as error:
                    errors = [str(error)]
                failures += report("owned.shutdown." + mode, errors)
                if errors:
                    print("owned shutdown trace " + mode + " " + json.dumps(trace, sort_keys=True), flush=True)
            observed.add("owned.http-opaque-end")
            trace = []
            try:
                errors = exercise_peer([str(binary), "--opaque-response-writer"], "http", "server-end", trace=trace)
            except (ObservationError, OSError, ValueError, KeyError, TypeError) as error:
                errors = [str(error)]
            failures += report("owned.http-opaque-end", errors)
            if errors:
                print("owned opaque-writer trace " + json.dumps(trace, sort_keys=True), flush=True)
        failures += report("owned.case.inventory", missing_cases(observed))
    failures += report("owned.root-pin-preservation", [name + " changed" for name, body in original.items()
                                                      if (root / name).read_bytes() != body])
    print("Owned subscription qualification failures", failures, flush=True)
    return int(bool(failures))


if __name__ == "__main__":
    raise SystemExit(main())
