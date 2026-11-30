"""Coverage report parsing, max-merge of duplicate blocks and the percent floor."""

import contextlib
import io
from pathlib import Path
import tempfile
import unittest

import coverage_report


def profile(*blocks: str) -> str:
    return "mode: set\n" + "".join(block + "\n" for block in blocks)


def write(directory: str, text: str) -> str:
    path = Path(directory) / "cover.out"
    path.write_text(text, encoding="utf-8")
    return str(path)


def run(text: str, *extra: str) -> tuple[int, str, str]:
    with tempfile.TemporaryDirectory(prefix="mcp-coverage-") as directory:
        out, err = io.StringIO(), io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            code = coverage_report.main([write(directory, text), *extra])
        return code, out.getvalue(), err.getvalue()


class TestCoverageReport(unittest.TestCase):
    def test_duplicate_blocks_take_the_maximum_count(self):
        text = profile("m/a/x.go:1.1,2.2 4 0", "m/a/x.go:1.1,2.2 4 3", "m/a/x.go:1.1,2.2 4 0",
                       "m/a/x.go:5.1,6.2 6 0", "m/a/x.go:5.1,6.2 6 0")
        totals = coverage_report.package_totals(coverage_report.parse(text.splitlines()))
        self.assertEqual(totals, {"m/a": (4, 10)})
        code, out, _ = run(text)
        self.assertEqual(code, 0)
        self.assertIn("m/a\t4/10\t40.0%", out)
        self.assertIn("TOTAL\t4/10\t40.0%", out)
        print("CONTROL duplicate-blocks: max count 3 beats count 0")

    def test_package_exactly_at_floor_passes_and_one_below_fails(self):
        at = profile("m/ok/a.go:1.1,2.2 8 1", "m/ok/a.go:3.1,4.2 2 0")
        code, out, err = run(at, "--min", "80")
        self.assertEqual(code, 0, out + err)
        self.assertIn("m/ok\t8/10\t80.0%", out)
        below = profile("m/low/a.go:1.1,2.2 79 1", "m/low/a.go:3.1,4.2 21 0")
        code, out, err = run(below, "--min", "80")
        self.assertEqual(code, 1)
        self.assertIn("FAIL m/low 79/100 79.00% below 80", err)
        self.assertIn("FAIL TOTAL 79/100 79.00% below 80", err)
        print("CONTROL below-floor: FAIL m/low below 80")

    def test_failure_lines_do_not_round_up_to_the_floor(self):
        code, _, err = run(profile("m/a/a.go:1.1,2.2 7996 1", "m/a/a.go:3.1,4.2 2004 0"), "--min", "80")
        self.assertEqual(code, 1)
        self.assertIn("FAIL m/a 7996/10000 79.96% below 80", err)

    def test_failures_name_every_package_and_the_total(self):
        text = profile("m/a/a.go:1.1,2.2 1 0", "m/b/b.go:1.1,2.2 1 0", "m/c/c.go:1.1,2.2 3 1")
        code, _, err = run(text, "--min", "80")
        self.assertEqual(code, 1)
        self.assertIn("FAIL m/a ", err)
        self.assertIn("FAIL m/b ", err)
        self.assertNotIn("FAIL m/c ", err)
        self.assertIn("FAIL TOTAL ", err)

    def test_no_floor_never_fails_on_low_coverage(self):
        code, out, _ = run(profile("m/a/a.go:1.1,2.2 5 0"))
        self.assertEqual(code, 0)
        self.assertIn("m/a\t0/5\t0.0%", out)

    def test_packages_without_statements_are_excluded_from_the_floor(self):
        text = profile("m/a/a.go:1.1,2.2 5 1", "m/empty/e.go:1.1,2.2 0 0")
        code, out, err = run(text, "--min", "80")
        self.assertEqual(code, 0, err)
        self.assertNotIn("m/empty", out)
        self.assertIn("TOTAL\t5/5\t100.0%", out)

    def test_empty_profile_is_rejected(self):
        for text in ("", "mode: set\n"):
            with self.subTest(text=text):
                code, _, err = run(text, "--min", "80")
                self.assertEqual(code, 1)
                self.assertTrue(err.strip(), "an unusable profile must explain itself")
        print("CONTROL empty-profile: FAIL no statements")

    def test_malformed_lines_are_rejected_with_their_line_number(self):
        for bad in ("garbage", "m/a/a.go:1.1,2.2 x 1", "m/a/a.go:1.1,2.2 1", "m/a/a.go:1.1,2.2 -1 1", "nocolon 1 1"):
            with self.subTest(bad=bad):
                code, out, err = run(profile("m/a/a.go:1.1,2.2 1 1", bad), "--min", "80")
                self.assertEqual(code, 1)
                self.assertIn("line 3", err)
                self.assertEqual(out, "")
        code, _, err = run("not a profile\n")
        self.assertEqual(code, 1)
        self.assertIn("mode:", err)
        print("CONTROL malformed-line: FAIL line 3")

    def test_multiple_profiles_merge_by_maximum(self):
        with tempfile.TemporaryDirectory(prefix="mcp-coverage-") as directory:
            first = Path(directory) / "a.out"
            second = Path(directory) / "b.out"
            first.write_text(profile("m/a/x.go:1.1,2.2 3 1", "m/a/x.go:3.1,4.2 3 0"), encoding="utf-8")
            second.write_text(profile("m/a/x.go:3.1,4.2 3 2", "m/a/x.go:1.1,2.2 3 0"), encoding="utf-8")
            out = io.StringIO()
            with contextlib.redirect_stdout(out):
                self.assertEqual(coverage_report.main([str(first), str(second), "--min", "100"]), 0)
            self.assertIn("m/a\t6/6\t100.0%", out.getvalue())

    def test_missing_file_is_a_failure(self):
        err = io.StringIO()
        with contextlib.redirect_stderr(err):
            self.assertEqual(coverage_report.main(["/nonexistent/cover.out"]), 1)
        self.assertIn("cover.out", err.getvalue())


if __name__ == "__main__":
    unittest.main(verbosity=2)
