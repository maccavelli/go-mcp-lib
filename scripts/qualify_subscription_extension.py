"""Qualify subscription extension prerequisites in an isolated candidate copy.

Run through the fleet queue. Native pipes exercise production adapters in a
candidate copy. The unchanged pass-7 fixture is a separate broken-contract
diagnostic, never evidence that a non-conforming writer is supported.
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

PACKAGE = "github.com/maccavelli/go-mcp-lib/internal/transporthandle"
NATIVE_TESTS = {"TestNativeOutputAbort", "TestNativeInputAbort",
                "TestNativeStreamOwnership", "TestStdioBlockedProcess", "TestTransportCleanupCauses"}


def broken_contract_control(scratch: Path) -> int:
    result = run(["go", "test", "-vet=off", "-count=1", "-json", "-timeout=15s",
                  "-run=^TestSE09IOAbortFeasibility$", "./internal/transporthandle"], scratch, timeout=180)
    expected = {
        "TestSE09IOAbortFeasibility": "fail",
        "TestSE09IOAbortFeasibility/close-unblocks-write": "pass",
        "TestSE09IOAbortFeasibility/plain-writecloser-has-no-abort-contract": "fail",
    }
    terminals, package_terminal, errors = {}, [], []
    for line in result.stdout.splitlines():
        try:
            event = json.loads(line)
        except ValueError:
            errors.append("malformed diagnostic event")
            continue
        if not isinstance(event, dict) or event.get("Package") != PACKAGE:
            errors.append("unknown diagnostic package/event")
            continue
        action, name = event.get("Action"), event.get("Test")
        if action in {"pass", "fail", "skip"}:
            if name:
                if name in terminals:
                    errors.append("duplicate diagnostic terminal test")
                terminals[name] = action
            else:
                package_terminal.append(action)
    if result.returncode != 1 or terminals != expected or package_terminal != ["fail"]:
        errors.append("broken-contract diagnostic did not preserve its exact passing/failing controls")
    if "FAIL SE09.abort: caller canceled and Connection.Close returned, but Write remains blocked" not in result.stdout:
        errors.append("broken-contract diagnostic failed at an unexpected boundary")
    failures = report("se09.broken-contract-control", errors,
                      "raw exit 1 preserved; cooperative control passed; non-conforming writer failed")
    for detail in failed_test_diagnostics(result.stdout):
        print("CONTROL " + detail, flush=True)
    if result.stderr:
        print(result.stderr, flush=True)
    return failures


def plant(scratch: Path, name: str) -> None:
    windows = os.name == "nt"
    target = scratch / "internal/transporthandle" / ("stdio_windows.go" if windows else "stdio_unix.go")
    body = target.read_text()
    if name == "abort":
        before = "ok, _, err := cancelSynchronousIO.Call(uintptr(call.thread))" if windows else "_, wakeErr := unix.Write(s.wake[1], []byte{1})"
        after = "ok, _, err := uintptr(1), uintptr(0), error(nil)" if windows else "var wakeErr error"
    elif name == "close-borrowed":
        before, after = "if owned {", "if true {"
    elif name == "retain-owned-input":
        before, after = "if s.owned != nil {", "if false {"
    elif name == "drop-close-cause":
        target = scratch / "internal/transporthandle/failure.go"
        body = target.read_text()
        before, after = "f.closeErr = errors.Join(f.closeErr, err)", "f.closeErr = f.closeErr"
    elif name == "drop-body-close-cause":
        target = scratch / "internal/transporthandle/http_client.go"
        body = target.read_text()
        before, after = "returned = errors.Join(returned, body.Close())", "returned = errors.Join(returned, nil)"
    elif name == "borrowed-state" and not windows:
        before, after = "flags&^unix.O_NONBLOCK|s.flags&unix.O_NONBLOCK", "flags"
    else:
        raise ValueError("unsupported plant for this native platform")
    if body.count(before) != 1:
        raise ValueError("plant anchor missing or duplicated")
    target.write_text(body.replace(before, after, 1))
    if after not in target.read_text():
        raise ValueError("plant did not land")


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--allow-network", action="store_true", help="official candidate acquisition only")
    parser.add_argument("--plant", choices=("abort", "close-borrowed", "borrowed-state", "retain-owned-input", "drop-close-cause", "drop-body-close-cause"), help="deliberate scratch defect; qualifier must fail")
    args = parser.parse_args()
    root = Path(__file__).resolve().parent.parent
    original = {name: (root / name).read_bytes() for name in ("go.mod", "go.sum", "tools/versions.json")}
    pins = json.loads(original["tools/versions.json"])
    compiler = run(["go", "version"], root)
    fields = compiler.stdout.split()
    failures = report("se09.compiler", [] if not compiler.returncode and len(fields) == 4
                      and fields[2] == pins["go"]["toolchain"] else [compiler.stdout + compiler.stderr],
                      compiler.stdout.strip())
    if failures:
        return 1
    fixture = root / "scripts/testdata/subscription_abort_test.go.txt"
    print("abort fixture sha256=" + hashlib.sha256(fixture.read_bytes()).hexdigest(), flush=True)
    sources = [*root.glob("internal/transporthandle/*.go"), root / "transport/transport.go",
               Path(__file__).resolve(), fixture, root / "tools/test-inventory.json",
               root / "go.mod", root / "go.sum", root / "tools/versions.json"]
    digest = hashlib.sha256()
    for source in sorted(sources):
        digest.update(source.relative_to(root).as_posix().encode() + b"\0" + source.read_bytes() + b"\0")
    print("native stdio source sha256=" + digest.hexdigest(), flush=True)
    with tempfile.TemporaryDirectory(prefix="mcp-subscription-extension-") as temporary:
        scratch = Path(temporary) / "module"
        shutil.copytree(root, scratch, ignore=shutil.ignore_patterns(
            ".git", ".cache", "node_modules", "__pycache__", ".agents", ".claude"))
        target = scratch / "internal/transporthandle/subscription_abort_test.go"
        shutil.copyfile(fixture, target)
        acquired, _ = prepare_candidate(scratch, allow_network=args.allow_network)
        failures += acquired
        if acquired:
            return 1
        formatting = run(["gofmt", "-l", str(target)], scratch)
        failures += report("se09.fixture-format", [] if not formatting.returncode and not formatting.stdout.strip()
                           else [formatting.stdout + formatting.stderr])
        if args.plant:
            plant(scratch, args.plant)
        required = {(PACKAGE, name) for name in NATIVE_TESTS}
        pattern = "^(" + "|".join(sorted(NATIVE_TESTS)) + ")$"
        result = run(["go", "test", "-vet=off", "-count=1", "-json", "-timeout=30s",
                      "-run=" + pattern, "./internal/transporthandle"], scratch, timeout=180)
        errors, passed = account_tests(result.stdout, {PACKAGE}, required_tests=required)
        errors.extend(failed_test_diagnostics(result.stdout))
        if result.returncode:
            errors.append(f"go test exit {result.returncode}; full logs: {result.log_directory}")
        if result.stderr:
            print(result.stderr, flush=True)
        failures += report("se09.native-stdio", errors, f"{passed} independently required native tests passed")
        for line in result.stdout.splitlines():
            event = json.loads(line)
            if event.get("Action") == "pass" and event.get("Test"):
                print("pass se09.executed." + event["Test"], flush=True)
        failures += broken_contract_control(scratch)
    failures += report("se09.root-pin-preservation", [name + " changed" for name, body in original.items()
                                                     if (root / name).read_bytes() != body])
    print("Subscription extension feasibility failures", failures, flush=True)
    return int(bool(failures))


if __name__ == "__main__":
    raise SystemExit(main())
