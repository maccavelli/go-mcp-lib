"""Bounded native output-retention comparison; no product gate is relaxed."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import time

from cicd_profile import compiler_versions
from gate_common import environment, report, run, terminate_tree


def mismatch(expected: bytes, actual: bytes) -> list[str]:
    if actual == expected:
        return []
    first = next((index for index, pair in enumerate(zip(expected, actual)) if pair[0] != pair[1]), min(len(expected), len(actual)))
    record = expected[:first].count(b"\n")
    return [f"retained bytes differ at byte {first}, record {record}; expected={len(expected)} actual={len(actual)}; "
            f"expected-sha256={hashlib.sha256(expected).hexdigest()} actual-sha256={hashlib.sha256(actual).hexdigest()}"]


def capture(command: list[str], cwd: Path, mode: str, directory: Path, expected: bytes) -> tuple[int, bytes, bytes]:
    if mode == "runner":
        result = run(command, cwd)
        output, error = result.stdout.encode(), result.stderr.encode()
        if result.returncode == 0 and not error and output == expected:
            # Only this known synthetic transcript is disposable. Retain
            # unexpected/corrupt output and all ordinary product-test logs.
            shutil.rmtree(result.log_directory)
        return result.returncode, output, error
    if mode == "pipe":
        # This producer has no children and emits less than 8 MiB by contract.
        result = subprocess.run(command, cwd=cwd, env=environment(), capture_output=True, timeout=120, check=False)
        return result.returncode, result.stdout, result.stderr
    options = {"start_new_session": True} if os.name != "nt" else {"creationflags": subprocess.CREATE_NEW_PROCESS_GROUP}
    with (directory / "stdout").open("wb") as out, (directory / "stderr").open("wb") as err:
        process = subprocess.Popen(command, cwd=cwd, env=environment(), stdout=out, stderr=err, **options)
        deadline = time.monotonic() + 120
        while process.poll() is None:
            if time.monotonic() >= deadline or os.fstat(out.fileno()).st_size + os.fstat(err.fileno()).st_size > 8 * 1024 * 1024:
                terminate_tree(process)
                return 124, b"", b"bounded producer exceeded time/output contract"
            time.sleep(0.05)
        code = process.wait()
    return code, (directory / "stdout").read_bytes(), (directory / "stderr").read_bytes()


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--rounds", type=int, default=3)
    args = parser.parse_args()
    if not 1 <= args.rounds <= 5:
        parser.error("rounds must be between one and five")
    root = Path(__file__).resolve().parent.parent
    pins = json.loads((root / "tools/versions.json").read_text())["go"]
    count = 65536
    expected = b"".join(f"{index:08d} ".encode() + b"x" * 96 + b"\n" for index in range(count))
    if not mismatch(expected, expected.split(b"\n", 1)[1]):
        return report("retention.oracle", ["deliberately removed record was accepted"])
    print("CONTROL FAIL retention.oracle: deliberately removed record rejected", flush=True)
    failures = 0
    with tempfile.TemporaryDirectory(prefix="mcp-retention-") as temporary:
        base = Path(temporary)
        (base / "go.mod").write_text("module example.invalid/retention\n\ngo 1.27.0\n")
        (base / "producer.go").write_bytes((root / "scripts/testdata/event_producer.go.txt").read_bytes())
        selected = run(["go", "env", "-json", "GOROOT", "GOVERSION", "GOOS", "GOARCH", "GOMODCACHE"], base)
        if selected.returncode:
            return report("retention.compiler", [selected.stdout + selected.stderr])
        metadata = json.loads(selected.stdout)
        native = metadata["GOOS"] + "/" + metadata["GOARCH"]
        for version in compiler_versions(pins["floor"], pins["toolchain"].removeprefix("go")):
            # Official preparation already acquired the floor. Address the
            # installed executable directly: offline GOTOOLCHAIN selection can
            # demand checksum-database verification even for a cached download.
            goroot = Path(metadata["GOROOT"]) if metadata["GOVERSION"] == "go" + version else (
                Path(metadata["GOMODCACHE"]) / ("golang.org/toolchain@v0.0.1-go" + version + "." + native.replace("/", "-")))
            compiler = goroot / "bin" / ("go.exe" if os.name == "nt" else "go")
            identity = run([str(compiler), "version"], base)
            if identity.returncode or identity.stdout.strip().split() != ["go", "version", "go" + version, native]:
                failures += report("retention.compiler", ["prepared native compiler missing or wrong: " + identity.stdout + identity.stderr])
                continue
            binary = base / ("producer-" + version + (".exe" if os.name == "nt" else ""))
            build = run([str(compiler), "build", "-o", str(binary), "producer.go"], base)
            if build.returncode:
                failures += report("retention.build", [build.stdout + build.stderr])
                continue
            print("PRODUCER", "go" + version, native, "compiler-sha256=" + hashlib.sha256(compiler.read_bytes()).hexdigest(),
                  "sha256=" + hashlib.sha256(binary.read_bytes()).hexdigest(), flush=True)
            for mode in ("runner", "metadata", "pipe"):
                for iteration in range(args.rounds):
                    directory = base / f"capture-{version}-{mode}-{iteration}"
                    directory.mkdir()
                    code, output, error = capture([str(binary), str(count)], base, mode, directory, expected)
                    errors = mismatch(expected, output)
                    if code or error:
                        errors.append(f"exit={code} stderr={error[:1000]!r}")
                    failures += report(f"retention.{version}.{mode}.{iteration}", errors,
                                       f"{count} exact records retained; sha256={hashlib.sha256(output).hexdigest()}")
                    sys.stdout.flush()
    return int(bool(failures))


if __name__ == "__main__":
    raise SystemExit(main())
