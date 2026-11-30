"""Qualify SA21 HTTP abort binding in an isolated SDK candidate; queue this gate."""

import argparse
import hashlib
import json
from pathlib import Path
import shutil
import tempfile

from gate_common import account_tests, failed_test_diagnostics, report, run
from probe_sdk_subscriptions import prepare_candidate

PREFIX = "github.com/maccavelli/go-mcp-lib/"
INTERNAL_TESTS = {
    "TestHTTPAbortHA02Capability", "TestHTTPAbortHA03Ownership", "TestHTTPAbortHA04Emission",
    "TestHTTPAbortHA04Join", "TestHTTPAbortHA05Assembly", "TestHTTPAbortHA04WriteTimeout",
    "TestHTTPAbortHA01HTTP2Isolation",
}
REQUIRED_TESTS = {(PREFIX + "internal/transporthandle", name) for name in INTERNAL_TESTS}
REQUIRED_TESTS.add((PREFIX + "mcp", "TestHTTPAbortBoundarySubscription"))
REQUIRED_TESTS.add((PREFIX + "mcp", "TestHTTPAbortBoundaryMissingCapability"))
REQUIRED_TESTS.add((PREFIX + "mcp", "TestHTTPAbortBoundaryOrdinaryWrite"))
IGNORE = shutil.ignore_patterns(".git", ".cache", "node_modules", "__pycache__", ".agents", ".claude")


def check(module: Path, required: set[tuple[str, str]] | None = None, *, race: bool = False) -> tuple[int, list[str], str]:
    selected = REQUIRED_TESTS if required is None else required
    names = sorted({name for _, name in selected})
    command = (["env", "CGO_ENABLED=1", "go", "test", "-race"] if race else ["go", "test"])
    result = run([*command, "-vet=off", "-count=1", "-json", "-timeout=30s",
                  "-run=^(" + "|".join(names) + ")$", *sorted({"./" + package.removeprefix(PREFIX) for package, _ in selected})], module)
    errors, passed = account_tests(result.stdout, {package for package, _ in selected}, required_tests=selected)
    errors += failed_test_diagnostics(result.stdout)
    if result.returncode:
        errors.append(f"go test exit {result.returncode}; logs: {getattr(result, 'log_directory', 'unavailable')}")
    if result.stderr:
        errors.append(result.stderr)
    return passed, errors, result.stdout + result.stderr


def qualify_plants(module: Path) -> int:
    mutations = {
        "wrong-owner": ("internal/transporthandle/http_abort.go",
                        "if !s.active || s.retired || s.owner != owner {",
                        "if !s.active || s.retired {", "FAIL HA03.foreign-abort"),
        "clear-deadline": ("internal/transporthandle/http_abort.go", "scope.deadline = setter",
                           "scope.deadline = setter\n\t\t\t_ = setter.SetWriteDeadline(time.Time{})",
                           "FAIL HA04.discovery-changed-deadline"),
        "missing-join": ("internal/transporthandle/http_abort.go", "s.users.Wait()", "// join deliberately removed",
                         "FAIL HA04.abort-not-joined"),
        "hidden-abort-error": ("internal/transporthandle/http_abort.go",
                               "s.abortErr = s.deadline.SetWriteDeadline(time.Unix(1, 0))",
                               "_ = s.deadline.SetWriteDeadline(time.Unix(1, 0))", "FAIL HA04.secondary-abort-cause"),
        "omitted-case": ("internal/transporthandle/http_abort_test.go", "func TestHTTPAbortHA03Ownership(",
                         "func omittedHTTPAbortHA03Ownership(", "TestHTTPAbortHA03Ownership: missing required passing test"),
    }
    focused = {
        "wrong-owner": {"TestHTTPAbortHA03Ownership"},
        "clear-deadline": {"TestHTTPAbortHA02Capability", "TestHTTPAbortHA04WriteTimeout"},
        "missing-join": {"TestHTTPAbortHA04Join"},
        "hidden-abort-error": {"TestHTTPAbortHA04Emission"},
        "omitted-case": {"TestHTTPAbortHA03Ownership", "TestHTTPAbortHA02Capability"},
        "no-boundary": {"TestHTTPAbortBoundarySubscription"},
        "missing-capability-allowed": {"TestHTTPAbortHA02Capability", "TestHTTPAbortBoundaryMissingCapability"},
        "ordinary-abort-removed": {"TestHTTPAbortBoundaryOrdinaryWrite"},
        "nil-handler-allowed": {"TestHTTPAbortHA05Assembly"},
        "abort-removed": {"TestHTTPAbortHA01HTTP2Isolation"},
    }
    mutations.update({
        "no-boundary": ("internal/transporthandle/http_abort.go",
                        "ctx := context.WithValue(request.Context(), responseScopeKey{}, scope)",
                        "ctx := context.WithValue(request.Context(), struct{ broken bool }{}, scope)", "FAIL HA01.real-http-mode"),
        "missing-capability-allowed": ("internal/transporthandle/http_abort.go",
                                       "if required && s.deadline == nil {", "if false && required && s.deadline == nil {",
                                       "FAIL HA02.missing-capability"),
        "ordinary-abort-removed": ("internal/transporthandle/http_server.go",
                                   "func() { failure.record(ctx.Err()); close(joined) }",
                                   "func() { close(joined) }", "FAIL HA04.ordinary-sdk-write-not-interrupted"),
        "nil-handler-allowed": ("internal/transporthandle/http_abort.go", "if next == nil {", "if false && next == nil {",
                                "FAIL HA05.nil-handler"),
        "abort-removed": ("internal/transporthandle/http_abort.go",
                          "s.abortErr = s.deadline.SetWriteDeadline(time.Unix(1, 0))", "s.abortErr = nil",
                          "FAIL HA01.abort-write-succeeded"),
    })
    failures = 0
    for name, (file, before, after, expected) in mutations.items():
        try:
            with tempfile.TemporaryDirectory(prefix="mcp-http-abort-plant-") as temporary:
                scratch = Path(temporary) / "module"
                shutil.copytree(module, scratch, ignore=IGNORE)
                target = scratch / file
                body = target.read_text()
                if body.count(before) != 1:
                    failures += report("http-abort.plant." + name, ["missing/duplicated mutation anchor"])
                    continue
                changed = body.replace(before, after, 1)
                target.write_text(changed)
                if target.read_text() != changed:
                    failures += report("http-abort.plant." + name, ["mutation did not land"])
                    continue
                selected = {(package, test) for package, test in REQUIRED_TESTS if test in focused[name]}
                _, errors, output = check(scratch, selected)
                caught = expected in output + "\n".join(errors)
                failures += report("http-abort.plant." + name,
                                   [] if errors and caught else ["defect not caught by its assertion", *errors],
                                   "broken scratch rejected: " + expected)
        except (OSError, ValueError) as error:
            failures += report("http-abort.plant." + name, [str(error)])
    return failures


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--allow-network", action="store_true", help="official isolated SDK acquisition only")
    parser.add_argument("--plants", action="store_true", help="reject deliberate scratch defects after the positive run")
    parser.add_argument("--race", action="store_true", help="race tests only use CGO=1; run through a race-aware physical-host queue")
    args = parser.parse_args()
    root = Path(__file__).resolve().parent.parent
    original = {name: (root / name).read_bytes() for name in ("go.mod", "go.sum", "tools/versions.json")}
    compiler = run(["go", "version"], root)
    pins = json.loads(original["tools/versions.json"])
    fields = compiler.stdout.split()
    failures = report("http-abort.compiler", [] if not compiler.returncode and len(fields) == 4
                      and fields[2] == pins["go"]["toolchain"] else [compiler.stdout + compiler.stderr], compiler.stdout.strip())
    sources = [*root.glob("internal/transporthandle/*.go"), *root.glob("mcp/*.go"), *root.glob("transport/*.go"),
               Path(__file__).resolve(), root / "scripts/gate_common.py", root / "scripts/probe_sdk_subscriptions.py",
               root / "tools/test-inventory.json", *(root / name for name in original)]
    digest = hashlib.sha256()
    for source in sorted(sources):
        digest.update(source.relative_to(root).as_posix().encode() + b"\0" + source.read_bytes() + b"\0")
    print("HTTP abort source sha256=" + digest.hexdigest(), flush=True)
    with tempfile.TemporaryDirectory(prefix="mcp-http-abort-") as temporary:
        scratch = Path(temporary) / "module"
        shutil.copytree(root, scratch, ignore=IGNORE)
        acquired, _ = prepare_candidate(scratch, allow_network=args.allow_network)
        failures += acquired
        if not acquired:
            passed, errors, _ = check(scratch, race=args.race)
            failures += report("http-abort.HA01-HA05", errors, f"{passed} tests/subtests; ten required groups")
            if args.plants and not errors:
                failures += qualify_plants(scratch)
            elif args.plants:
                failures += report("http-abort.plants", ["unexecuted: positive qualification failed"])
        else:
            failures += report("http-abort.HA01-HA05", ["all ten required groups unexecuted: acquisition failed"])
    failures += report("http-abort.root-pin-preservation", [name + " changed" for name, body in original.items()
                                                           if (root / name).read_bytes() != body])
    return int(bool(failures))


if __name__ == "__main__":
    raise SystemExit(main())
