"""Probe the pinned SDK's public subscription seam in an isolated Go module.

Run through the fleet queue. This is feasibility evidence, not a waiver of
failing contracts or a change to SDK/product source.
"""

import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import tempfile

from gate_common import account_tests, failed_test_diagnostics, report, run

SDK_MODULE = "github.com/modelcontextprotocol/go-sdk"
SDK_CANDIDATE = "v1.9.0-pre.1"


def prepare_candidate(scratch: Path, *, allow_network: bool) -> tuple[int, dict]:
    """Acquire the approved immutable candidate; functional runs stay offline."""
    changed = run(["go", "mod", "edit", "-require=" + SDK_MODULE + "@" + SDK_CANDIDATE], scratch)
    failures = report("sa13.isolated-require", [] if not changed.returncode else [changed.stdout + changed.stderr])
    if failures:
        return failures, {}
    if allow_network:
        os.environ.update(GOPROXY="https://proxy.golang.org", GOSUMDB="sum.golang.org",
                          GOPRIVATE="", GONOPROXY="", GONOSUMDB="")
    acquired = run(["go", "mod", "download", "-json", SDK_MODULE + "@" + SDK_CANDIDATE],
                   scratch, network=allow_network)
    failures += report("sa13.acquisition", [] if not acquired.returncode else [acquired.stdout + acquired.stderr])
    if acquired.returncode:
        return failures, {}
    try:
        metadata = json.loads(acquired.stdout)
        if metadata.get("Path") != SDK_MODULE or metadata.get("Version") != SDK_CANDIDATE:
            raise ValueError("unexpected acquired module identity")
        if any(not isinstance(metadata.get(key), str) or not metadata[key].startswith("h1:")
               for key in ("Sum", "GoModSum")):
            raise ValueError("missing verified module checksums")
        origin = metadata.get("Origin", {})
        if origin.get("VCS") != "git" or not origin.get("Hash"):
            raise ValueError("missing immutable upstream origin")
        print("candidate " + json.dumps({key: metadata[key] for key in
                                        ("Path", "Version", "Sum", "GoModSum", "Origin")}, sort_keys=True), flush=True)
    except (ValueError, KeyError, TypeError) as error:
        return failures + report("sa13.identity", [str(error)]), {}
    tidy = run(["go", "mod", "tidy"], scratch, network=allow_network)
    failures += report("sa13.isolated-tidy", [] if not tidy.returncode else [tidy.stdout + tidy.stderr])
    verified = run(["go", "mod", "verify"], scratch)
    failures += report("sa13.checksums", [] if not verified.returncode else [verified.stdout + verified.stderr])
    source = Path(metadata["Dir"]) / "mcp"
    for filename in ("server.go", "client.go", "shared.go", "streamable.go", "streamable_headers.go", "transport.go"):
        path = source / filename
        print("candidate-source " + filename + " sha256=" + hashlib.sha256(path.read_bytes()).hexdigest(), flush=True)
        for number, line in enumerate(path.read_text().splitlines(), 1):
            if line.startswith("func ") and any(token in line for token in
                                               ("GetID(", "NotifyResourceUpdated(", "NotifyToolListChanged(",
                                                "NotifyPromptListChanged(", "NotifyResourceListChanged(", "Discover(")):
                print(f"candidate-hook {filename}:{number}: {line}", flush=True)
    return failures, metadata


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--candidate", action="store_true", help="evaluate approved v1.9.0-pre.1 in isolation")
    parser.add_argument("--allow-network", action="store_true", help="official module acquisition only; tests stay offline")
    args = parser.parse_args()
    if args.allow_network and not args.candidate:
        parser.error("--allow-network is only for candidate acquisition")
    root = Path(__file__).resolve().parent.parent
    inputs = ("go.mod", "go.sum", "tools/versions.json")
    original = {name: (root / name).read_bytes() for name in inputs}
    pins = json.loads((root / "tools/versions.json").read_text())
    compiler = run(["go", "version"], root)
    fields = compiler.stdout.split()
    errors = []
    if compiler.returncode or len(fields) != 4 or fields[2] != pins["go"]["toolchain"]:
        errors.append("required preferred compiler unavailable: " + compiler.stdout + compiler.stderr)
    failures = report("sa06.compiler", errors, compiler.stdout.strip())
    if errors:
        return 1

    fixture = root / "scripts/testdata/sdk_subscriptions_test.go.txt"
    print("fixture sha256=" + hashlib.sha256(fixture.read_bytes()).hexdigest(), flush=True)
    with tempfile.TemporaryDirectory(prefix="mcp-sdk-subscription-probe-") as temporary:
        scratch = Path(temporary)
        for filename in ("go.mod", "go.sum"):
            shutil.copyfile(root / filename, scratch / filename)
        target = scratch / "subscriptions_test.go"
        shutil.copyfile(fixture, target)
        if args.candidate:
            candidate_failures, _ = prepare_candidate(scratch, allow_network=args.allow_network)
            failures += candidate_failures
            if candidate_failures:
                return int(bool(failures))
        formatting = run(["gofmt", "-l", str(target)], scratch)
        failures += report("sa06.fixture.format", [formatting.stdout + formatting.stderr]
                           if formatting.returncode or formatting.stdout.strip() else [])
        result = run(["go", "test", "-vet=off", "-count=1", "-json", "-timeout=20s", "."],
                     scratch, timeout=180)
        package = (root / "go.mod").read_text().splitlines()[0].removeprefix("module ")
        required = {(package, name) for name in (
            "TestSA06SingleListen", "TestSA06ConcurrentListens", "TestSA06DeliveryOraclePlants",
        )}
        errors, passed = account_tests(result.stdout, {package}, required_tests=required)
        errors.extend(failed_test_diagnostics(result.stdout))
        if result.returncode:
            errors.append(f"go test exit {result.returncode}; retained logs: {result.log_directory}")
        if result.stderr:
            print(result.stderr, flush=True)
        failures += report("sa06.public-sdk", errors, f"{passed} test/subtest passes")
        # Retain successful control/plant evidence even when another test fails.
        for line in result.stdout.splitlines():
            try:
                event = json.loads(line)
            except json.JSONDecodeError:
                failures += report("sa06.events", ["malformed test event; accounting also rejected the stream"])
                continue
            if not isinstance(event, dict):
                failures += report("sa06.events", ["non-object test event; accounting also rejected the stream"])
                continue
            if event.get("Action") == "pass" and event.get("Test"):
                print("pass sa06.executed." + event["Test"], flush=True)
            if event.get("Action") == "output" and "CONTROL FAIL" in event.get("Output", ""):
                print(event["Output"].strip(), flush=True)
    failures += report("sa13.root-pin-preservation", [name + " changed" for name in inputs
                                                     if (root / name).read_bytes() != original[name]])
    print("SA06 feasibility failures", failures, flush=True)
    return int(bool(failures))


if __name__ == "__main__":
    raise SystemExit(main())
