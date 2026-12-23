"""0028 K3: the benchmark median comparator, its noise rule, its targets and its sample count.

Each case prints a CONTROL line; a failure names its case as FAIL <case>.
"""

import contextlib
import io
from pathlib import Path
import tempfile
import unittest

import bench_medians as bench


def log(name: str, ns: list[float], bytes_: list[float], allocs: list[float], suffix: str = "-10") -> str:
    rows = [f"{name}{suffix}  \t     100\t {n:.0f} ns/op\t {b:.0f} B/op\t {a:.0f} allocs/op"
            for n, b, a in zip(ns, bytes_, allocs)]
    return "goos: darwin\npkg: example\n" + "\n".join(rows) + "\nPASS\n"


def steady(value: float, count: int = 10) -> list[float]:
    return [value] * count


def run(text: str, *targets: str) -> tuple[int, str]:
    with tempfile.TemporaryDirectory() as scratch:
        path = Path(scratch) / "bench.log"
        path.write_text(text)
        arguments = [str(path)]
        for target in targets:
            arguments += ["--target", target]
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            code = bench.main(arguments)
        return code, out.getvalue()


class TestBenchMedians(unittest.TestCase):
    def test_median_and_suffix(self):
        ns = [100, 110, 120, 130, 140, 150, 160, 170, 180, 190]
        code, out = run(log("BenchmarkX", ns, steady(1000), steady(10)))
        self.assertEqual(code, 0, out)
        self.assertIn("MEDIAN BenchmarkX ns/op 145 spread=62.1%", out)
        self.assertIn("MEDIAN BenchmarkX B/op 1000 spread=0.0%", out)
        self.assertNotIn("NOISY", out)
        print("CONTROL median: ns/op spread printed, not judged")

    def test_noisy_gated_metric(self):
        noisy = steady(1000)
        noisy[0], noisy[1] = 940, 1060  # (1060-940)/1000 = 12%
        code, out = run(log("BenchmarkX", steady(5), noisy, steady(10)))
        self.assertNotEqual(code, 0)
        self.assertIn("NOISY BenchmarkX B/op", out)
        print("CONTROL noisy: FAIL NOISY BenchmarkX B/op")

    def test_spread_just_inside_the_rule_passes(self):
        inside = steady(1000)
        inside[0], inside[1] = 950, 1050  # 10.0%, not over
        code, out = run(log("BenchmarkX", steady(5), inside, steady(10)))
        self.assertEqual(code, 0, out)

    def test_target_pass_and_fail(self):
        text = log("BenchmarkX", steady(5), steady(700), steady(40))
        code, out = run(text, "BenchmarkX:B/op<=700", "BenchmarkX:allocs/op<=45")
        self.assertEqual(code, 0, out)
        self.assertEqual(out.count("PASS BenchmarkX"), 2, out)
        code, out = run(text, "BenchmarkX:B/op<=699")
        self.assertNotEqual(code, 0)
        self.assertIn("FAIL BenchmarkX B/op median 700 <= 699", out)
        print("CONTROL over-target: FAIL BenchmarkX B/op median 700 <= 699")

    def test_target_on_missing_benchmark(self):
        code, out = run(log("BenchmarkX", steady(5), steady(1), steady(1)), "BenchmarkY:B/op<=1")
        self.assertNotEqual(code, 0)
        self.assertIn("FAIL BenchmarkY B/op", out)

    def test_short_sample_set(self):
        code, out = run(log("BenchmarkX", steady(5, 9), steady(1000, 9), steady(10, 9)))
        self.assertNotEqual(code, 0)
        self.assertIn("FAIL BenchmarkX count=[9] want 10", out)
        print("CONTROL short: FAIL BenchmarkX count=[9] want 10")

    def test_two_logs_group_by_name(self):
        with tempfile.TemporaryDirectory() as scratch:
            first, second = Path(scratch) / "a.log", Path(scratch) / "b.log"
            first.write_text(log("BenchmarkA", steady(5), steady(1), steady(1)))
            second.write_text(log("BenchmarkB", steady(5), steady(2), steady(2), suffix=""))
            out = io.StringIO()
            with contextlib.redirect_stdout(out):
                code = bench.main([str(first), str(second)])
        self.assertEqual(code, 0, out.getvalue())
        self.assertIn("MEDIAN BenchmarkA B/op 1", out.getvalue())
        self.assertIn("MEDIAN BenchmarkB B/op 2", out.getvalue())

    def test_bad_inputs(self):
        code, out = run("PASS\n")
        self.assertNotEqual(code, 0)
        self.assertIn("FAIL no benchmark lines found", out)
        code, out = run(log("BenchmarkX", steady(5), steady(1), steady(1)), "nonsense")
        self.assertEqual(code, 2)
        self.assertIn("FAIL bad target", out)
        with contextlib.redirect_stdout(io.StringIO()) as missing:
            self.assertEqual(bench.main(["/nonexistent/bench.log"]), 2)
        self.assertIn("FAIL", missing.getvalue())


if __name__ == "__main__":
    unittest.main()
