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
import tempfile

from gate_common import account_tests, failed_test_diagnostics, report, run
from probe_sdk_subscriptions import prepare_candidate
from qualify_subscription_lifecycle import qualify_oracle
from subscription_oracle import LifecycleOracle, ObservationError
from subscription_peers import OTHER_URI, URI, PeerProcess, SCENARIOS, exercise_peer

PACKAGE = "github.com/maccavelli/go-mcp-lib/mcp"
REQUIRED_TESTS = {"TestSubscriptionEndParameters", "TestSubscriptionEndConcurrency", "TestSubscriptionReadyReentrant"}


def exercise_shutdown(command: list[str], mode: str, trace: list) -> list[str]:
    oracle = LifecycleOracle(mode)
    oracle.trace = trace
    with PeerProcess(command, mode) as peer:
        peer.open(oracle, "one", {"resourceSubscriptions": [URI]}, "one")
        peer.open(oracle, "two", {"resourceSubscriptions": [OTHER_URI]}, "two")
        oracle.server_end("one")
        oracle.server_end("two")
        peer.control("shutdown")
        for token in ("one", "two"):
            peer.witness_cleanup(oracle, token, token)
        peer.until(oracle, lambda *_: all(state.completed for state in oracle.listens.values()))
        if mode == "http":
            peer.until(oracle, lambda *_: all(state.closed for state in oracle.listens.values()))
    return oracle.finish({"one": "graceful", "two": "graceful"})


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
    args = parser.parse_args()
    root = Path(__file__).resolve().parent.parent
    original = {name: (root / name).read_bytes() for name in ("go.mod", "go.sum", "tools/versions.json")}
    pins = json.loads(original["tools/versions.json"])
    compiler = run(["go", "version"], root)
    fields = compiler.stdout.split()
    failures = report("owned.compiler", [] if not compiler.returncode and len(fields) == 4
                      and fields[2] == pins["go"]["toolchain"] else [compiler.stdout + compiler.stderr], compiler.stdout.strip())
    sources = [*root.glob("mcp/*.go"), *root.glob("internal/transporthandle/*.go"),
               *root.glob("transport/*.go"), Path(__file__).resolve(),
               root / "scripts/testdata/owned_lifecycle.go.txt", root / "tools/test-inventory.json",
               *(root / name for name in original)]
    digest = hashlib.sha256()
    for source in sorted(sources):
        digest.update(source.relative_to(root).as_posix().encode() + b"\0" + source.read_bytes() + b"\0")
    print("owned subscription source sha256=" + digest.hexdigest(), flush=True)
    print("raw SDK control sha256=" + hashlib.sha256((root / "scripts/testdata/sdk_lifecycle.go.txt").read_bytes()).hexdigest(), flush=True)
    failures += qualify_oracle()
    if failures:
        return 1
    with tempfile.TemporaryDirectory(prefix="mcp-owned-subscriptions-") as temporary:
        scratch = Path(temporary) / "module"
        shutil.copytree(root, scratch, ignore=shutil.ignore_patterns(
            ".git", ".cache", "node_modules", "__pycache__", ".agents", ".claude"))
        acquired, _ = prepare_candidate(scratch, allow_network=args.allow_network)
        failures += acquired
        if acquired:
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
        if not built.returncode:
            observed = set()
            for mode in ("stdio", "http"):
                for scenario in SCENARIOS:
                    observed.add((mode, scenario))
                    trace = []
                    name = "owned.wire." + mode + "." + scenario
                    try:
                        errors = exercise_peer([str(binary)], mode, scenario, trace=trace)
                    except (ObservationError, OSError, ValueError, KeyError, TypeError) as error:
                        errors = [str(error)]
                    failures += report(name, errors)
                    if errors:
                        print("owned trace " + name + " " + json.dumps(trace, sort_keys=True), flush=True)
            expected = {(mode, scenario) for mode in ("stdio", "http") for scenario in SCENARIOS}
            failures += report("owned.wire.inventory", [] if observed == expected else ["missing/extra wire case"])
            for mode in ("stdio", "http"):
                trace = []
                try:
                    errors = exercise_shutdown([str(binary)], mode, trace)
                except (ObservationError, OSError, ValueError, KeyError, TypeError) as error:
                    errors = [str(error)]
                failures += report("owned.shutdown." + mode, errors)
                if errors:
                    print("owned shutdown trace " + mode + " " + json.dumps(trace, sort_keys=True), flush=True)
        else:
            failures += report("owned.wire.inventory", ["fixture build failed; all 16 wire cases unexecuted"])
    failures += report("owned.root-pin-preservation", [name + " changed" for name, body in original.items()
                                                      if (root / name).read_bytes() != body])
    print("Owned subscription qualification failures", failures, flush=True)
    return int(bool(failures))


if __name__ == "__main__":
    raise SystemExit(main())
