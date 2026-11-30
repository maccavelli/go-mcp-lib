"""L1 public-SDK and native-fault feasibility; run through the fleet queue.

The native cleanup owner and repeated-error deduplication are isolated design
proofs. No result here certifies the unfinished production lifecycle/native
repair or adopts the candidate SDK into the root module.
"""

import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import sys
import tempfile

from gate_common import account_tests, failed_test_diagnostics, report, run
from probe_sdk_subscriptions import prepare_candidate

PREFIX = "github.com/maccavelli/go-mcp-lib/"
SDK_PACKAGE = PREFIX + "internal/contracttest"
NATIVE_PACKAGE = PREFIX + "internal/transporthandle"
SDK_TESTS = {"TestL1PublicCarrierFacts", "TestL1PublicPublicationSeam", "TestL1PublicSDKWriteAbort"}
NATIVE_TESTS = {"TestL1NativeFaultOwnership", "TestL1NativeStreamKinds", "TestNativeOutputAbort",
                "TestNativeInputAbort", "TestNativeStreamOwnership", "TestStdioBlockedProcess", "TestTransportCleanupCauses"}
REQUIRED = {(SDK_PACKAGE, name) for name in SDK_TESTS} | {(NATIVE_PACKAGE, name) for name in NATIVE_TESTS}
IGNORE = shutil.ignore_patterns(".git", ".cache", "node_modules", "__pycache__", ".agents", ".claude")


def replace(path: Path, before: str, after: str) -> None:
    body = path.read_text()
    if body.count(before) != 1:
        raise ValueError(f"{path.name}: missing/duplicated mutation anchor")
    changed = body.replace(before, after, 1)
    path.write_text(changed)
    if path.read_text() != changed:
        raise ValueError(f"{path.name}: mutation did not land")


def install_native_fixtures(root: Path, scratch: Path) -> int:
    windows = os.name == "nt"
    fixture_root = root / "scripts/testdata"
    fixtures = {
        "lifecycle_native_test.go.txt": "internal/transporthandle/lifecycle_native_test.go",
        "lifecycle_native_windows_test.go.txt" if windows else "lifecycle_native_unix_test.go.txt":
            "internal/transporthandle/lifecycle_native_fault_test.go",
    }
    for name, target in fixtures.items():
        shutil.copyfile(fixture_root / name, scratch / target)
    native = scratch / "internal/transporthandle" / ("stdio_windows.go" if windows else "stdio_unix.go")
    if windows:
        replace(native, "err = windows.ReadFile(s.handle, body, &n, nil)", "err = l1ReadFile(s.handle, body, &n, nil)")
        replace(native, "cancelSynchronousIO.Call(uintptr(call.thread))", "l1Cancel(uintptr(call.thread))")
        replace(native, "if ok == 0 && !errors.Is(err, windows.ERROR_NOT_FOUND) {",
                "if ok == 0 && !errors.Is(err, windows.ERROR_NOT_FOUND) && !errors.Is(s.err, err) {")
        print("l1.native.prototype: scratch-only deduplication of a repeated permanent cancellation error", flush=True)
    else:
        replace(native, "unix.Poll(poll, -1)", "l1Poll(poll, -1)")
    result = run(["gofmt", "-w", str(native)], scratch)
    failures = report("l1.prototype-format", [] if not result.returncode else [result.stdout + result.stderr])
    result = run(["gofmt", "-l", *(str(scratch / name) for name in fixtures.values())], scratch)
    return failures + report("l1.fixture-format", [] if not result.returncode and not result.stdout.strip()
                             else [result.stdout + result.stderr])


def check(module: Path, selected: set[tuple[str, str]], *, race: bool = False) -> tuple[list[str], str]:
    command = ["env", "CGO_ENABLED=1", "go", "test", "-race"] if race else ["go", "test"]
    result = run([*command, "-vet=off", "-count=1", "-json", "-timeout=30s",
                  "-run=^(" + "|".join(sorted({name for _, name in selected})) + ")$",
                  *sorted({"./" + package.removeprefix(PREFIX) for package, _ in selected})], module, timeout=180)
    errors, passed = account_tests(result.stdout, {package for package, _ in selected}, required_tests=selected)
    errors += failed_test_diagnostics(result.stdout)
    if result.returncode:
        errors.append(f"go test exit {result.returncode}; retained logs: {getattr(result, 'log_directory', 'unavailable')}")
    if result.stderr:
        errors.append(result.stderr)
    print(f"l1.executed: {passed} passing tests/subtests; {len(selected)} required groups", flush=True)
    return errors, result.stdout + result.stderr


def plants(sdk_module: Path, native_module: Path, qualified: set[str]) -> int:
    sdk = "internal/contracttest/lifecycle_seams_test.go"
    native = "internal/transporthandle/lifecycle_native_test.go"
    mutations = {
        "lost-context": (sdk, "next(op.ctx, method, request)", "next(ctx, method, request)",
                         "TestL1PublicPublicationSeam", "FAIL L1.publication-context-error-attribution"),
        "lost-error": (sdk, "if err != nil {\n\t\top.errors = append(op.errors, err)",
                       "if false && err != nil {\n\t\top.errors = append(op.errors, err)",
                       "TestL1PublicPublicationSeam", "FAIL L1.publication-context-error-attribution"),
        "marker-leak": (sdk, "delete(meta, l1Marker)", "// marker deliberately retained",
                        "TestL1PublicPublicationSeam", "FAIL L1.publication-context-error-attribution"),
        "wrong-recipient": (sdk, "op := &l1Publication{ctx: ctx}",
                            'snapshot.URI = "test://two"\n\top := &l1Publication{ctx: ctx}',
                            "TestL1PublicPublicationSeam", "FAIL L1.publication-filter-marker"),
        "lost-carrier-facts": (sdk, "c.receipts++", "c.receipts += 0",
                               "TestL1PublicCarrierFacts", "FAIL L1.public-carrier-facts-missing"),
        "missing-early-close": (sdk, "go func() { closed <- p.session.Close() }()",
                                "closed <- nil // actual early Close deliberately removed",
                                "TestL1PublicCarrierFacts", "FAIL L1.held-close-state-not-observed"),
        "missing-sdk-abort": (sdk, "transporthandle.State(handle).Fail(ctx.Err())", "// abort deliberately removed",
                              "TestL1PublicSDKWriteAbort", "FAIL L1.sdk-active-write-not-joined"),
        "false-native-completion": (native, "defer close(a.done)", "close(a.done)",
                                    "TestL1NativeFaultOwnership", "FAIL L1.native-false-completion"),
    }
    if os.name == "nt":
        mutations["unbounded-native-retention"] = (
            "internal/transporthandle/stdio_windows.go", " && !errors.Is(s.err, err)", "",
            "TestL1NativeFaultOwnership", "FAIL L1.native-permanent-error-retention")
    failures = 0
    for name, (file, before, after, test, expected) in mutations.items():
        family = "sdk" if (SDK_PACKAGE, test) in REQUIRED else "native"
        if family not in qualified:
            failures += report("l1.plant." + name, ["unexecuted: positive " + family + " qualification failed"])
            continue
        module = sdk_module if family == "sdk" else native_module
        try:
            with tempfile.TemporaryDirectory(prefix="mcp-l1-seam-plant-") as temporary:
                scratch = Path(temporary) / "module"
                shutil.copytree(module, scratch, ignore=IGNORE)
                replace(scratch / file, before, after)
                selected = {(package, case) for package, case in REQUIRED if case == test}
                errors, output = check(scratch, selected)
                failures += report("l1.plant." + name, [] if errors and expected in output else [
                    "defect not caught by its intended assertion", *errors], "broken scratch rejected: " + expected)
        except (OSError, ValueError) as error:
            failures += report("l1.plant." + name, [str(error)])
    return failures


def build_diagnostic_controls(root: Path, *, with_plants: bool) -> int:
    cases = ["TestRepairA02GateAccounting.test_go_build_failure_diagnostics",
             "TestRepairA02GateAccounting.test_build_events_strict_accounting"]
    command = [sys.executable, "-B", "scripts/test_gate.py", *cases]
    result = run(command, root)
    complete = not result.returncode and "Ran 2 tests" in result.stderr and "OK" in result.stderr.splitlines()
    failures = report("l1.build-diagnostics", [] if complete else [result.stdout + result.stderr],
                      "valid compiler control passed; actual undefined-symbol build rejected with its cause retained")
    if result.stdout:
        print(result.stdout, flush=True)
    if with_plants:
        with tempfile.TemporaryDirectory(prefix="mcp-build-evidence-plant-") as temporary:
            scratch = Path(temporary) / "module"
            shutil.copytree(root, scratch, ignore=IGNORE)
            replace(scratch / "scripts/gate_common.py",
                    'if action == "build-output" and isinstance(event.get("ImportPath"), str):',
                    'if False and action == "build-output" and isinstance(event.get("ImportPath"), str):')
            result = run(command, scratch)
            caught = result.returncode == 1 and "FAIL LO10.build-diagnostics-lost" in result.stdout + result.stderr
            failures += report("l1.plant.build-diagnostics", [] if caught else [result.stdout + result.stderr],
                               "broken scratch rejected: FAIL LO10.build-diagnostics-lost")
    return failures


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--allow-network", action="store_true", help="official isolated SDK acquisition only")
    parser.add_argument("--plants", action="store_true")
    parser.add_argument("--race", action="store_true", help="only instrumented race tests enable CGO; use a race-aware host queue")
    args = parser.parse_args()
    root = Path(__file__).resolve().parent.parent
    original = {name: (root / name).read_bytes() for name in ("go.mod", "go.sum", "tools/versions.json")}
    pins = json.loads(original["tools/versions.json"])
    compiler = run(["go", "version"], root)
    fields = compiler.stdout.split()
    failures = report("l1.compiler", [] if not compiler.returncode and len(fields) == 4 and fields[2] == pins["go"]["toolchain"]
                      else [compiler.stdout + compiler.stderr], compiler.stdout.strip())
    sources = [*root.glob("internal/transporthandle/*.go"), *root.glob("mcp/*.go"), *root.glob("transport/*.go"),
               *root.glob("scripts/testdata/lifecycle_*.go.txt"), Path(__file__).resolve(), root / "scripts/gate_common.py",
               root / "scripts/test_gate.py",
               root / "scripts/probe_sdk_subscriptions.py", *(root / name for name in original)]
    digest = hashlib.sha256()
    for source in sorted(sources):
        digest.update(source.relative_to(root).as_posix().encode() + b"\0" + source.read_bytes() + b"\0")
    print("L1 feasibility source sha256=" + digest.hexdigest(), flush=True)
    failures += build_diagnostic_controls(root, with_plants=args.plants)
    with tempfile.TemporaryDirectory(prefix="mcp-l1-seams-") as temporary:
        sdk_module = Path(temporary) / "sdk"
        native_module = Path(temporary) / "native"
        shutil.copytree(root, sdk_module, ignore=IGNORE)
        sdk_fixture = Path("internal/contracttest/lifecycle_seams_test.go")
        shutil.copyfile(root / "scripts/testdata/lifecycle_seams_test.go.txt", sdk_module / sdk_fixture)
        formatting = run(["gofmt", "-l", str(sdk_module / sdk_fixture)], sdk_module)
        failures += report("l1.sdk-fixture-format", [] if not formatting.returncode and not formatting.stdout.strip()
                           else [formatting.stdout + formatting.stderr])
        acquired, _ = prepare_candidate(sdk_module, allow_network=args.allow_network)
        failures += acquired
        if not acquired:
            # The native prototype has a genuinely different compile context.
            # Do not let its test-only call rewrites contaminate SDK imports.
            shutil.copytree(sdk_module, native_module, ignore=IGNORE)
            (native_module / sdk_fixture).unlink()
            native_format_errors = install_native_fixtures(root, native_module)
            failures += native_format_errors
            qualified = set()
            for family, module, selected in (
                ("sdk", sdk_module, {(SDK_PACKAGE, name) for name in SDK_TESTS}),
                ("native", native_module, {(NATIVE_PACKAGE, name) for name in NATIVE_TESTS}),
            ):
                errors, _ = check(module, selected, race=args.race)
                failures += report("l1." + family + "-feasibility", errors)
                if not errors and (family != "native" or not native_format_errors):
                    qualified.add(family)
            if args.plants:
                failures += plants(sdk_module, native_module, qualified)
        else:
            failures += report("l1.public-and-native-feasibility", ["all ten required groups unexecuted: acquisition failed"])
    failures += report("l1.root-pin-preservation", [name + " changed" for name, body in original.items()
                                                   if (root / name).read_bytes() != body])
    return int(bool(failures))


if __name__ == "__main__":
    raise SystemExit(main())
