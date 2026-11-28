"""Qualify the output-retention repair through existing check owners."""

import argparse
from pathlib import Path
import sys

from gate_common import report, run
from qualify_r1 import source_identity


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--allow-network", action="store_true", help="pinned preparation only")
    parser.add_argument("--floor", action="store_true", help="also rerun both modules with the minimum compiler")
    args = parser.parse_args()
    root = Path(__file__).resolve().parent.parent
    before = source_identity(root)
    print("Retention qualification identity", before, flush=True)
    steps = [
        ("preparation", [sys.executable, "-B", "scripts/gate.py", "setup", *(["--allow-network"] if args.allow_network else [])]),
        ("bytes", [sys.executable, "-B", "scripts/probe_output_retention.py"]),
        ("checker-controls", [sys.executable, "-B", "scripts/test_gate.py"]),
    ]
    if args.floor:
        steps.append(("floor", [sys.executable, "-B", "scripts/qualify_r5_floor.py", *(["--allow-network"] if args.allow_network else [])]))
    failures = 0
    for name, arguments in steps:
        print("Retention qualification check", name, flush=True)
        result = run(arguments, root, network=args.allow_network and name in {"preparation", "floor"}, timeout=1800)
        print(result.stdout, end="", flush=True)
        print(result.stderr, end="", file=sys.stderr, flush=True)
        failures += report("retention." + name, [] if result.returncode == 0 else [f"exit {result.returncode}"])
    failures += report("retention.source-preservation", [] if before == source_identity(root) else ["source changed"])
    return int(bool(failures))


if __name__ == "__main__":
    raise SystemExit(main())
