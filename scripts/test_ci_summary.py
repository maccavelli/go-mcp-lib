"""0016 Phase 7B, CI06 and CI02: the final summary fails closed and each cell proves its native identity."""

import contextlib
import io
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

import ci_summary

WORKFLOW = """name: verify
on:
  push:
jobs:
  native:
    runs-on: ubuntu-latest
  race:
    runs-on: ubuntu-latest
  conformance:
    runs-on: ubuntu-latest
  summary:
    needs:
      - native
      - race
      - conformance
    runs-on: ubuntu-latest
"""
REQUIRED = ["conformance", "native", "race"]


def needs(**results):
    return {name: {"result": result, "outputs": {}} for name, result in results.items()}


class TestCI06CISummary(unittest.TestCase):
    def test_required_jobs_are_every_job_but_the_summary(self):
        self.assertEqual(ci_summary.required_jobs(ci_summary.parse(WORKFLOW), "summary"), REQUIRED)

    def test_all_success_passes(self):
        with contextlib.redirect_stdout(io.StringIO()) as output:
            self.assertEqual(ci_summary.evaluate(needs(native="success", race="success", conformance="success"), REQUIRED), [])
        self.assertEqual(output.getvalue(), "")

    def test_each_bad_result_fails(self):
        for result in ("failure", "cancelled", "skipped", "neutral", "", None):
            with self.subTest(result=result):
                errors = ci_summary.evaluate(needs(native="success", race=result, conformance="success"), REQUIRED)
                self.assertEqual(len(errors), 1, errors)
                self.assertIn("race", errors[0])
                self.assertIn(repr(result), errors[0])
        errors = ci_summary.evaluate(needs(native="failure", race="cancelled", conformance="skipped"), REQUIRED)
        self.assertEqual(len(errors), 3, "FAIL one bad job hid the others")
        print("CONTROL summary-cancelled: FAIL race result 'cancelled'")

    def test_missing_job_fails(self):
        errors = ci_summary.evaluate(needs(native="success", race="success"), REQUIRED)
        self.assertEqual(errors, ["conformance: required job missing from needs"])
        print("CONTROL summary-missing: FAIL required job missing from needs")

    def test_unexpected_job_fails(self):
        errors = ci_summary.evaluate(needs(native="success", race="success", conformance="success", extra="success"), REQUIRED)
        self.assertEqual(errors, ["extra: job is not declared in the workflow"])

    def test_malformed_needs_fails(self):
        for value in ([], "success", None, {"native": "success", "race": {"result": "success"},
                                             "conformance": {"result": "success"}}):
            with self.subTest(value=value):
                self.assertTrue(ci_summary.evaluate(value, REQUIRED), f"FAIL malformed needs passed: {value!r}")

    def test_empty_required_fails(self):
        self.assertEqual(ci_summary.evaluate({}, []), ["workflow declares no required job"])

    def test_command_reads_needs_and_the_workflow(self):
        with tempfile.TemporaryDirectory(prefix="mcp-ci-summary-") as directory:
            workflow = Path(directory) / "verify.yml"
            workflow.write_text(WORKFLOW)
            for results, code in ((needs(native="success", race="success", conformance="success"), 0),
                                  (needs(native="success", race="success", conformance="cancelled"), 1),
                                  (needs(native="success", race="success"), 1)):
                with self.subTest(results=results), patch.dict(os.environ, {"CI_NEEDS": json.dumps(results)}, clear=True), \
                        contextlib.redirect_stdout(io.StringIO()) as output:
                    self.assertEqual(ci_summary.main(["summary", "--workflow", str(workflow)]), code, output.getvalue())
                self.assertIn("FAIL summary" if code else "pass summary", output.getvalue())
            for environment in ({}, {"CI_NEEDS": "{not json"}):
                with self.subTest(environment=environment), patch.dict(os.environ, environment, clear=True), \
                        contextlib.redirect_stdout(io.StringIO()) as output:
                    self.assertEqual(ci_summary.main(["summary", "--workflow", str(workflow)]), 1)
                self.assertIn("FAIL summary", output.getvalue())
        print("CONTROL summary-needs-absent: FAIL summary")


GO_ENV = {"GOOS": "linux", "GOARCH": "amd64", "GOHOSTOS": "linux", "GOHOSTARCH": "amd64",
          "GOVERSION": "go1.27.4", "CGO_ENABLED": "0"}
EXPECTED = {"goos": "linux", "goarch": "amd64", "go": "1.27.4", "cgo": "0"}


class TestCI02NativeIdentity(unittest.TestCase):
    def test_native_identity_passes(self):
        self.assertEqual(ci_summary.native_errors(EXPECTED, GO_ENV, "x86_64"), [])
        self.assertEqual(ci_summary.native_errors({**EXPECTED, "goos": "windows"},
                                                  {**GO_ENV, "GOOS": "windows", "GOHOSTOS": "windows"}, "AMD64"), [])
        self.assertEqual(ci_summary.native_errors({**EXPECTED, "goos": "darwin", "goarch": "arm64"},
                                                  {**GO_ENV, "GOOS": "darwin", "GOHOSTOS": "darwin", "GOARCH": "arm64",
                                                   "GOHOSTARCH": "arm64"}, "arm64"), [])

    def test_native_identity_mismatches(self):
        for name, env, machine in (("goos", {**GO_ENV, "GOOS": "windows"}, "x86_64"),
                                   ("host-os", {**GO_ENV, "GOHOSTOS": "darwin"}, "x86_64"),
                                   ("goarch", {**GO_ENV, "GOARCH": "arm64"}, "x86_64"),
                                   ("host-arch", {**GO_ENV, "GOHOSTARCH": "arm64"}, "x86_64"),
                                   ("version", {**GO_ENV, "GOVERSION": "go1.27.0"}, "x86_64"),
                                   ("cgo", {**GO_ENV, "CGO_ENABLED": "1"}, "x86_64"),
                                   ("emulated", GO_ENV, "arm64"),
                                   ("unknown-machine", GO_ENV, "sparc"),
                                   ("missing", {key: value for key, value in GO_ENV.items() if key != "GOVERSION"}, "x86_64")):
            with self.subTest(case=name):
                self.assertTrue(ci_summary.native_errors(EXPECTED, env, machine), f"FAIL {name} passed")
        print("CONTROL native-emulated: FAIL machine arm64 is not native amd64")

    def test_native_command(self):
        arguments = ["native", "--goos", "linux", "--goarch", "amd64", "--go", "1.27.4", "--cgo", "0"]
        for returncode, stdout, machine, code in ((0, json.dumps(GO_ENV), "x86_64", 0),
                                                  (0, json.dumps(GO_ENV), "aarch64", 1),
                                                  (2, "", "x86_64", 1),
                                                  (0, "not json", "x86_64", 1)):
            with self.subTest(returncode=returncode, machine=machine), \
                    patch.object(ci_summary.subprocess, "run",
                                 return_value=subprocess.CompletedProcess([], returncode, stdout, "boom")) as run, \
                    patch.object(ci_summary.platform, "machine", return_value=machine), \
                    contextlib.redirect_stdout(io.StringIO()) as output:
                self.assertEqual(ci_summary.main(arguments), code, output.getvalue())
            self.assertEqual(run.call_args.args[0][:3], ["go", "env", "-json"])
            self.assertIn("FAIL native" if code else "pass native", output.getvalue())


if __name__ == "__main__":
    unittest.main(verbosity=2)
