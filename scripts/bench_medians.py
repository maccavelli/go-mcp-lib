#!/usr/bin/env python3
"""Medians and targets for `go test -bench -benchmem -count 10` logs (0028 K3; go-schemagen S43 noise rule).

Reads one or more benchmark logs, groups samples by benchmark name (the `-N` GOMAXPROCS suffix is dropped), and
requires exactly 10 samples per benchmark. Per benchmark and metric it prints

    MEDIAN <name> <metric> <value> spread=<pct>

where the spread is (maximum - minimum) / median. The gated metrics (B/op, allocs/op) are noisy over 10%:
`NOISY <name> <metric>`. ns/op spread is printed and never judged. Each `--target NAME:METRIC<=VALUE` prints
PASS or FAIL. The exit status is 0 only when every count is 10, no gated metric is noisy and every target passes.
"""

from __future__ import annotations

import argparse
from pathlib import Path
import re
import statistics
import sys

SAMPLES = 10
NOISE_LIMIT = 10.0
METRICS = ("ns/op", "B/op", "allocs/op")
GATED = ("B/op", "allocs/op")
LINE = re.compile(r"^(Benchmark\S+?)(?:-\d+)?\s+\d+\s+(.*)$")
FIELD = re.compile(r"([0-9][0-9.eE+-]*)\s+(ns/op|B/op|allocs/op)")
TARGET = re.compile(r"^(?P<name>[^:]+):(?P<metric>ns/op|B/op|allocs/op)<=(?P<value>[0-9.]+)$")


def parse(text: str) -> dict[str, dict[str, list[float]]]:
    """Benchmark name -> metric -> samples, in log order."""
    result: dict[str, dict[str, list[float]]] = {}
    for line in text.splitlines():
        match = LINE.match(line.strip())
        if not match:
            continue
        samples = result.setdefault(match.group(1), {metric: [] for metric in METRICS})
        for value, metric in FIELD.findall(match.group(2)):
            samples[metric].append(float(value))
    return result


def spread(values: list[float]) -> float:
    median = statistics.median(values)
    if median == 0:
        return 0.0 if max(values) == min(values) else float("inf")
    return (max(values) - min(values)) / median * 100


def number(value: float) -> str:
    """Plain decimal text: an integer when the value is whole, else one decimal place."""
    return f"{value:.0f}" if value == int(value) else f"{value:.1f}"


def parse_target(text: str) -> tuple[str, str, float]:
    match = TARGET.match(text)
    if not match:
        raise ValueError(f"bad target {text!r}: want NAME:METRIC<=VALUE")
    return match.group("name"), match.group("metric"), float(match.group("value"))


def evaluate(data: dict[str, dict[str, list[float]]], targets: list[tuple[str, str, float]]) -> tuple[list[str], bool]:
    lines: list[str] = []
    ok = True
    for name in sorted(data):
        counts = {len(values) for values in data[name].values()}
        if counts != {SAMPLES}:
            lines.append(f"FAIL {name} count={sorted(counts)} want {SAMPLES}")
            ok = False
            continue
        for metric in METRICS:
            values = data[name][metric]
            lines.append(f"MEDIAN {name} {metric} {number(statistics.median(values))} spread={spread(values):.1f}%")
            if metric in GATED and spread(values) > NOISE_LIMIT:
                lines.append(f"NOISY {name} {metric}")
                ok = False
    for name, metric, limit in targets:
        values = data.get(name, {}).get(metric, [])
        if len(values) != SAMPLES:
            lines.append(f"FAIL {name} {metric} target {number(limit)}: {len(values)} samples")
            ok = False
            continue
        median = statistics.median(values)
        verdict = "PASS" if median <= limit else "FAIL"
        ok = ok and verdict == "PASS"
        lines.append(f"{verdict} {name} {metric} median {number(median)} <= {number(limit)}")
    return lines, ok


def main(argv: list[str]) -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("logs", nargs="+", type=Path)
    parser.add_argument("--target", action="append", default=[], metavar="NAME:METRIC<=VALUE")
    args = parser.parse_args(argv)
    try:
        targets = [parse_target(text) for text in args.target]
        text = "\n".join(path.read_text() for path in args.logs)
    except (OSError, ValueError) as error:
        print(f"FAIL {error}")
        return 2
    data = parse(text)
    if not data:
        print("FAIL no benchmark lines found")
        return 1
    lines, ok = evaluate(data, targets)
    print("\n".join(lines))
    return 0 if ok else 1


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
