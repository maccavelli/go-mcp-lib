"""Required LO10 evidence controls against the existing independent peer."""

from pathlib import Path
import sys
import unittest

from subscription_oracle import ObservationError
from subscription_peers import PeerProcess, STDERR_LIMIT, exercise_shutdown


class EvidenceTests(unittest.TestCase):
    def command(self, *args) -> list[str]:
        return [sys.executable, "-B", str(Path(__file__).parent / "testdata/subscription_peer.py"), *args]

    def test_LO10_control_body_and_stderr(self):
        peer = PeerProcess(self.command(), "stdio")
        with self.assertRaises(ObservationError) as caught:
            with peer:
                peer.control("control-error")
        detail = str(caught.exception)
        self.assertIn("deliberate-control-failure", detail, "FAIL LO10.control-body-lost")
        record = peer.diagnostics()
        self.assertIn("diagnostic-end", record["stderr"], "FAIL LO10.stderr-lost")
        self.assertGreater(record["stderr_bytes"], STDERR_LIMIT, "FAIL LO10.stderr-not-drained")
        self.assertLessEqual(len(record["stderr"].encode()), STDERR_LIMIT, "FAIL LO10.stderr-unbounded")
        self.assertTrue(record["stderr_truncated"], "FAIL LO10.stderr-truncation-hidden")
        self.assertIsNotNone(record["returncode"], "FAIL LO10.missing-process-status")
        self.assertTrue(record["termination_requested"], "FAIL LO10.harness-exit-unidentified")

    def test_LO10_natural_exit(self):
        peer = PeerProcess(self.command(), "stdio")
        with self.assertRaises(ObservationError) as caught:
            with peer:
                peer.control("exit")
        self.assertEqual(peer.diagnostics()["returncode"], 23, "FAIL LO10.natural-exit-lost")
        self.assertIn("deliberate-exit-23", str(caught.exception), "FAIL LO10.exit-stderr-lost")

    def test_LO10_shutdown_positive(self):
        for mode in ("stdio", "http"):
            with self.subTest(mode=mode):
                trace = []
                self.assertEqual(exercise_shutdown(self.command(), mode, trace), [], "FAIL LO10.valid-shutdown")
                self.assertEqual(sum(item["kind"] == "cleanup" for item in trace), 2,
                                 "FAIL LO10.cleanup-observation-missing")

    def test_LO10_failed_control_keeps_wire(self):
        for mode in ("stdio", "http"):
            with self.subTest(mode=mode):
                trace = []
                errors = exercise_shutdown(self.command("--plant", "failed-shutdown-control"), mode, trace)
                self.assertTrue(errors, "FAIL LO10.failed-control-blessed")
                self.assertTrue(any("shutdown-control-failed-after-terminal-wire" in error for error in errors),
                                "FAIL LO10.shutdown-body-lost")
                self.assertEqual(sum(item["kind"] == "cleanup" for item in trace), 2,
                                 "FAIL LO10.failure-masked-cleanup")
                completed = [item for item in trace if item["kind"] == "wire" and "result" in item["message"]]
                self.assertEqual(len(completed), 2, "FAIL LO10.failure-masked-wire")

    def test_LO10_inventory(self):
        from qualify_owned_subscriptions import REQUIRED_CASES, missing_cases
        self.assertEqual(missing_cases(set(REQUIRED_CASES)), [], "FAIL LO10.complete-inventory-rejected")
        missing = missing_cases(REQUIRED_CASES - {"owned.shutdown.http"})
        self.assertEqual(missing, ["unexecuted required case owned.shutdown.http"],
                         "FAIL LO10.omitted-shutdown-not-detected")

    def test_LO10_independent_stream_after_error(self):
        trace = []
        errors = exercise_shutdown(self.command("--plant", "interrupted-shutdown-stream"), "http", trace)
        self.assertTrue(any("IncompleteRead" in error for error in errors), "FAIL LO10.stream-error-lost")
        completed = [item for item in trace if item["kind"] == "wire" and item["message"].get("id") == "two"]
        self.assertEqual(len(completed), 1, "FAIL LO10.independent-wire-hidden")
        self.assertTrue(any(item["kind"] == "closed" and item["stream"] == "two" for item in trace),
                        "FAIL LO10.independent-closure-hidden")


if __name__ == "__main__":
    unittest.main()
