"""Per-package statement coverage from Go coverprofiles with an optional floor.

A profile written with -coverpkg can list one block from several test binaries,
so each block keeps its maximum count. Packages without statements are not
reported and never count against the floor.
"""

from __future__ import annotations

import argparse
import sys
from collections.abc import Iterable

Blocks = dict[str, tuple[int, int]]


def parse(lines: Iterable[str], blocks: Blocks | None = None) -> Blocks:
    """Merge one profile into blocks: location -> (statements, max count)."""
    merged = {} if blocks is None else blocks
    for number, raw in enumerate(lines, 1):
        line = raw.rstrip("\n")
        if number == 1:
            if not line.startswith("mode:"):
                raise ValueError("line 1: not a coverprofile (missing mode: header)")
            continue
        if not line:
            continue
        fields = line.rsplit(" ", 2)
        if len(fields) != 3 or ":" not in fields[0]:
            raise ValueError(f"line {number}: malformed block {line!r}")
        try:
            statements, count = int(fields[1]), int(fields[2])
        except ValueError:
            raise ValueError(f"line {number}: malformed block {line!r}") from None
        if statements < 0 or count < 0:
            raise ValueError(f"line {number}: negative number in {line!r}")
        previous = merged.get(fields[0])
        merged[fields[0]] = (statements, max(count, previous[1] if previous else 0))
    return merged


def package_totals(blocks: Blocks) -> dict[str, tuple[int, int]]:
    """Return package -> (covered, total) statements, skipping empty packages."""
    totals: dict[str, list[int]] = {}
    for location, (statements, count) in blocks.items():
        file_name = location.split(":", 1)[0]
        package = file_name.rsplit("/", 1)[0] if "/" in file_name else "."
        entry = totals.setdefault(package, [0, 0])
        entry[1] += statements
        if count > 0:
            entry[0] += statements
    return {name: (covered, total) for name, (covered, total) in totals.items() if total}


def percent(covered: int, total: int) -> float:
    return 100.0 * covered / total


def below_floor(covered: int, total: int, floor: float) -> bool:
    return covered * 100 < floor * total


def report(totals: dict[str, tuple[int, int]], floor: float | None) -> int:
    all_covered = sum(covered for covered, _ in totals.values())
    all_total = sum(total for _, total in totals.values())
    if not all_total:
        print("FAIL coverage: profile contains no statements", file=sys.stderr)
        return 1
    rows = [*sorted(totals.items()), ("TOTAL", (all_covered, all_total))]
    failures = []
    for name, (covered, total) in rows:
        print(f"{name}\t{covered}/{total}\t{percent(covered, total):.1f}%")
        if floor is not None and below_floor(covered, total, floor):
            failures.append(f"FAIL {name} {covered}/{total} {percent(covered, total):.2f}% below {floor:g}")
    for failure in failures:
        print(failure, file=sys.stderr)
    return int(bool(failures))


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("profiles", nargs="+", help="Go coverprofile files, merged by maximum count")
    parser.add_argument("--min", type=float, default=None, dest="floor",
                        help="fail when a package or the total is below this percent")
    args = parser.parse_args(argv)
    blocks: Blocks = {}
    try:
        for path in args.profiles:
            with open(path, encoding="utf-8") as handle:
                parse(handle, blocks)
    except (OSError, ValueError) as exc:
        print(f"FAIL coverage: {exc}", file=sys.stderr)
        return 1
    return report(package_totals(blocks), args.floor)


if __name__ == "__main__":
    raise SystemExit(main())
