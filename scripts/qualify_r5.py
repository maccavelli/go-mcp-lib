"""Run one R5 qualification pass through existing check owners and fleet queues."""

import argparse
from pathlib import Path
import sys

from gate_common import report, run
from qualify_r1 import source_identity


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--allow-network", action="store_true", help="pinned preparation only")
    args = parser.parse_args()
    root = Path(__file__).resolve().parent.parent
    before = source_identity(root)
    print("R5 qualification identity", before, flush=True)
    failures = 0
    steps = (
        ("preparation", [sys.executable, "-B", "scripts/gate.py", "setup", *(["--allow-network"] if args.allow_network else [])]),
        ("pre-add", [sys.executable, "-B", "scripts/go-precheck.py", "--module", "all"]),
        ("layout-controls", [sys.executable, "-B", "-m", "unittest", "discover", "-s", "scripts", "-p", "test_library_layout.py"]),
        ("review-controls", [sys.executable, "-B", "-m", "unittest", "discover", "-s", "scripts", "-p", "test_r5_review.py"]),
        ("runtime-plants", [sys.executable, "-B", "scripts/verify_runtime_guards.py"]),
        ("raw-plants", [sys.executable, "-B", "scripts/verify_raw_guards.py"]),
        ("validator-plants", [sys.executable, "-B", "scripts/verify_mutations.py"]),
        ("sdk-plants", [sys.executable, "-B", "scripts/verify_sdk_guards.py"]),
        ("generated-check", ["go", "run", ".", "check", "--repo", "../..", "--format", "json"]),
    )
    for name, arguments in steps:
        print("R5 qualification check", name, flush=True)
        result = run(arguments, root / "cmd/mcpgen" if name == "generated-check" else root,
                     network=name == "preparation" and args.allow_network, timeout=1800)
        print(result.stdout, end="", flush=True)
        print(result.stderr, end="", file=sys.stderr, flush=True)
        failures += report("r5." + name, [] if result.returncode == 0 else [f"exit {result.returncode}"])
    failures += report("r5.source-preservation", [] if before == source_identity(root) else ["source changed"])
    print("R5 qualification failures", failures, flush=True)
    return int(bool(failures))


if __name__ == "__main__":
    raise SystemExit(main())
