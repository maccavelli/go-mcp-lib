"""Qualify both modules natively with the exact minimum compiler, CGO off.

Invoke through run-on-host. Only explicit preparation may use the network;
all functional, publication and compilation checks are offline and readonly.
"""

import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile

from gate_common import environment, report, run, test_module
from qualify_r1 import source_identity
from verify_runtime_guards import empty_round_contract


def compiler_identity(version: str, floor: str, native: str) -> None:
    if version.strip().split() != ["go", "version", "go" + floor, native]:
        raise ValueError("minimum compiler/version/native target mismatch")


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--allow-network", action="store_true", help="pinned preparation and official Go toolchain acquisition only")
    parser.add_argument("--race-after", action="store_true", help="physical Linux only: restore preferred Go, verify empty rounds, then run an explicit race child; queue with --race")
    args = parser.parse_args()
    root = Path(__file__).resolve().parent.parent
    before = source_identity(root)
    print("R5 minimum qualification identity", before, flush=True)
    pins = json.loads((root / "tools/versions.json").read_text())
    floor = pins["go"]["floor"]
    setup = run([sys.executable, "-B", "scripts/gate.py", "setup", *(["--allow-network"] if args.allow_network else [])], root,
                network=args.allow_network, timeout=1800)
    print(setup.stdout + setup.stderr, flush=True)
    failures = report("r5.minimum.preparation", [] if setup.returncode == 0 else [f"exit {setup.returncode}"])
    preferred = run(["go", "version"], root)
    preferred_path = os.environ.get("PATH", "")
    fields = preferred.stdout.split()
    native = fields[3] if len(fields) == 4 else ""
    if preferred.returncode or native not in {"darwin/arm64", "linux/amd64", "windows/amd64"}:
        return int(bool(failures + report("r5.minimum.native", [preferred.stdout + preferred.stderr])))
    if args.race_after and native != "linux/amd64":
        return int(bool(failures + report("r5.race.native", ["race-after requires the physical Linux race-aware queue"])))
    valid = "go version go" + floor + " " + native
    compiler_identity(valid, floor, native)
    for case, broken in (("wrong-version", valid.replace(floor, "0.0.0")), ("wrong-target", valid.replace(native, "invalid/target")), ("missing-output", "")):
        try:
            compiler_identity(broken, floor, native)
        except ValueError as error:
            print("CONTROL FAIL r5.minimum." + case + ": " + str(error), flush=True)
        else:
            failures += report("r5.minimum." + case, ["malformed compiler identity accepted"])
    try:
        acquisition = environment(network=args.allow_network)
        acquisition["GOTOOLCHAIN"] = "go" + floor
        if args.allow_network:
            acquisition.update(GOPROXY="https://proxy.golang.org", GOSUMDB="sum.golang.org")
        with tempfile.TemporaryDirectory(prefix="mcp-minimum-select-") as temporary:
            selected = subprocess.run(["go", "env", "-json", "GOROOT", "GOVERSION", "GOOS", "GOARCH"], cwd=temporary,
                                      env=acquisition, capture_output=True, text=True, timeout=600, check=False)
        if selected.returncode:
            raise ValueError(selected.stdout + selected.stderr)
        metadata = json.loads(selected.stdout)
        compiler_identity("go version " + metadata["GOVERSION"] + " " + metadata["GOOS"] + "/" + metadata["GOARCH"], floor, native)
        binary = Path(metadata["GOROOT"]) / "bin" / ("go.exe" if os.name == "nt" else "go")
        if not binary.is_file():
            raise ValueError("verified minimum compiler executable missing")
        os.environ["PATH"] = str(binary.parent) + os.pathsep + os.environ.get("PATH", "")
        actual = run(["go", "version"], root)
        compiler_identity(actual.stdout, floor, native)
        failures += report("r5.minimum.compiler", [], actual.stdout.strip() + "; executable sha256=" + hashlib.sha256(binary.read_bytes()).hexdigest())
    except (OSError, ValueError, KeyError, subprocess.TimeoutExpired) as error:
        return int(bool(failures + report("r5.minimum.compiler", [str(error)])))
    for name, relative in (("runtime", "."), ("generator", "cmd/mcpgen")):
        failures += test_module(root / relative, name)
    generated = run(["go", "run", ".", "check", "--repo", "../..", "--format", "json"], root / "cmd/mcpgen", timeout=1800)
    print(generated.stdout + generated.stderr, flush=True)
    failures += report("r5.minimum.generated", [] if generated.returncode == 0 else [f"exit {generated.returncode}"])
    if args.race_after:
        os.environ["PATH"] = preferred_path
        selected = run(["go", "version"], root)
        try:
            compiler_identity(selected.stdout, pins["go"]["toolchain"].removeprefix("go"), native)
        except ValueError as error:
            failures += report("r5.race.compiler", [str(error)])
        else:
            failures += report("r5.race.compiler", [], selected.stdout.strip())
            with tempfile.TemporaryDirectory(prefix="mcp-r5-empty-rounds-") as temporary:
                failures += empty_round_contract(root, Path(temporary))
            # This explicit child is the only CGO-enabled execution here.
            # Preparation, vet, floor tests and the public empty-round proof
            # all use gate_common's ordinary CGO=0 environment.
            race = run(["env", "CGO_ENABLED=1", "go", "test", "-race", "-vet=off", "-count=1", "-timeout=180s", "./..."], root)
            print(race.stdout + race.stderr, flush=True)
            failures += report("r5.race.runtime", [] if race.returncode == 0 else [f"exit {race.returncode}"])
    failures += report("r5.minimum.source-preservation", [] if before == source_identity(root) else ["source changed"])
    print("R5 minimum qualification failures", failures, flush=True)
    return int(bool(failures))


if __name__ == "__main__":
    raise SystemExit(main())
