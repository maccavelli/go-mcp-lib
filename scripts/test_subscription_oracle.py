"""Positive/plant qualification of the independent L01–L07 lifecycle oracle."""

import json
from pathlib import Path
import sys
import unittest

from subscription_oracle import ACK, CANCELLED, LifecycleOracle, ObservationError, SUBSCRIPTION_ID, UPDATED
from subscription_oracle import decode_frame, identity
from subscription_peers import DEADLINE, PeerProcess, SCENARIOS, SSEObserver, URI, exercise_peer


def notification(method, request_id, **params):
    return {"jsonrpc": "2.0", "method": method, "params": {"_meta": {SUBSCRIPTION_ID: request_id}, **params}}


def acknowledgment(request_id, **filters):
    return notification(ACK, request_id, notifications=filters or {"resourceSubscriptions": [URI]})


def completion(request_id):
    return {"jsonrpc": "2.0", "id": request_id,
            "result": {"resultType": "complete", "_meta": {SUBSCRIPTION_ID: request_id}}}


def initialized(mode="stdio", request_id="one"):
    oracle = LifecycleOracle(mode)
    oracle.open(request_id, {"resourceSubscriptions": [URI]}, "one")
    oracle.observe(acknowledgment(request_id), "one")
    return oracle


def finish_client(oracle, request_id="one"):
    oracle.client_cancel(request_id, "notification" if oracle.transport == "stdio" else "stream-close")
    oracle.cleanup(request_id)
    return oracle.finish({request_id: "client-cancel"})


class LifecycleTests(unittest.TestCase):
    def plant(self, case, failures, code):
        selected = [failure for failure in failures if code in failure]
        self.assertTrue(selected, f"{case}: deliberate defect did not fail its intended assertion: {failures}")
        print("CONTROL " + selected[0] + " [" + case + "]", flush=True)

    def test_L01_interleaving_subset(self):
        for mode in ("stdio", "http"):
            with self.subTest(mode=mode):
                oracle = LifecycleOracle(mode)
                oracle.open("one", {"resourceSubscriptions": [URI], "toolsListChanged": True}, "one")
                oracle.open("two", {"resourceSubscriptions": [URI]}, "two")
                oracle.observe(acknowledgment("two"), "two")
                oracle.observe(notification(UPDATED, "two", uri=URI), "two")
                oracle.observe(acknowledgment("one"), "one")
                oracle.deliveries({(identity("two"), UPDATED, URI): 1})
                for request_id in ("one", "two"):
                    oracle.client_cancel(request_id, "notification" if mode == "stdio" else "stream-close")
                    oracle.cleanup(request_id)
                self.assertEqual([], oracle.finish({"one": "client-cancel", "two": "client-cancel"}))

    def test_L01_exact_identities(self):
        oracle = LifecycleOracle("stdio")
        for value in (1, "1", 9007199254740993):
            oracle.open(value, {"resourceSubscriptions": [URI]})
            oracle.observe(acknowledgment(value))
        self.assertEqual(3, len(oracle.listens))
        for value in (True, None, 1.0, [], {}):
            with self.subTest(value=value):
                with self.assertRaises(ObservationError):
                    identity(value)
                print("CONTROL FAIL L01.invalid-identity", repr(value), flush=True)

    def test_L01_rejection_and_empty_subset(self):
        for mode in ("stdio", "http"):
            with self.subTest(mode=mode):
                rejected = LifecycleOracle(mode)
                rejected.open("one", {"resourceSubscriptions": [URI]}, "one")
                rejected.observe({"jsonrpc": "2.0", "id": "one", "error": {"code": -32000, "message": "denied"}}, "one")
                self.assertEqual([], rejected.finish({"one": "rejected"}))
                empty = LifecycleOracle(mode)
                empty.open("one", {"toolsListChanged": True}, "one")
                empty.observe(notification(ACK, "one", notifications={}), "one")
                empty.server_end("one")
                empty.observe(notification(CANCELLED, "one", requestId="one"), "one")
                empty.observe(completion("one"), "one")
                empty.cleanup("one")
                if mode == "http":
                    empty.closed("one")
                self.assertEqual([], empty.finish({"one": "graceful"}))

    def test_L01_ack_plants(self):
        for name, frame in (
            ("before-ack", notification(UPDATED, "one", uri=URI)),
            ("foreign", acknowledgment("foreign")),
            ("unrequested-uri", acknowledgment("one", resourceSubscriptions=["test://foreign"])),
            ("unrequested-type", acknowledgment("one", toolsListChanged=True)),
        ):
            with self.subTest(plant=name):
                oracle = LifecycleOracle("stdio")
                oracle.open("one", {"resourceSubscriptions": [URI]})
                oracle.observe(frame)
                self.plant(name, oracle.failures, "L01.wire")
        oracle = initialized()
        oracle.observe(acknowledgment("one"))
        self.plant("duplicate-ack", oracle.failures, "L01.wire")

    def test_L02_delivery_plants(self):
        for count in (0, 2):
            oracle = initialized()
            for _ in range(count):
                oracle.observe(notification(UPDATED, "one", uri=URI))
            oracle.deliveries({(identity("one"), UPDATED, URI): 1})
            self.plant("delivery-" + str(count), oracle.failures, "L02.delivery-counts")
        oracle = initialized()
        oracle.observe(notification(UPDATED, "one", uri="test://foreign"))
        self.plant("wrong-uri", oracle.failures, "L01.wire")

    def test_L03_cancel_without_reply(self):
        for mode in ("stdio", "http"):
            with self.subTest(mode=mode):
                oracle = initialized(mode)
                self.assertEqual([], finish_client(oracle))

    def test_L03_cleanup_plants(self):
        for name in ("missing", "foreign", "duplicate", "unrelated", "wrong-signal"):
            with self.subTest(plant=name):
                oracle = initialized()
                if name == "unrelated":
                    oracle.cleanup("one")
                else:
                    oracle.client_cancel("one", "stream-close" if name == "wrong-signal" else "notification")
                    if name != "missing":
                        oracle.cleanup("foreign" if name == "foreign" else "one")
                    if name == "duplicate":
                        oracle.cleanup("one")
                    oracle.finish({"one": "client-cancel"})
                self.plant(name, oracle.failures, "L03.")

    def test_L04_graceful_orders(self):
        for mode in ("stdio", "http"):
            for reverse in (False, True):
                with self.subTest(mode=mode, reverse=reverse):
                    oracle = initialized(mode)
                    oracle.server_end("one")
                    frames = [notification(CANCELLED, "one", requestId="one"), completion("one")]
                    for frame in reversed(frames) if reverse else frames:
                        oracle.observe(frame, "one")
                    oracle.cleanup("one")
                    if mode == "http":
                        oracle.closed("one")
                    self.assertEqual([], oracle.finish({"one": "graceful"}))

    def test_L04_terminal_plants(self):
        for name in ("missing-cancel", "missing-completion", "wrong-final-id", "missing-discriminator", "open-stream"):
            with self.subTest(plant=name):
                oracle = initialized("http")
                oracle.server_end("one")
                if name != "missing-cancel":
                    oracle.observe(notification(CANCELLED, "one", requestId="one"), "one")
                if name != "missing-completion":
                    frame = completion("one")
                    if name == "wrong-final-id":
                        frame["result"]["_meta"][SUBSCRIPTION_ID] = "foreign"
                    if name == "missing-discriminator":
                        del frame["result"]["resultType"]
                    oracle.observe(frame, "one")
                oracle.cleanup("one")
                if name != "open-stream":
                    oracle.closed("one")
                failures = oracle.finish({"one": "graceful"})
                code = "L01.wire" if name in {"wrong-final-id", "missing-discriminator"} else (
                    "L06.terminal-state" if name == "missing-completion" else "L04.")
                self.plant(name, failures, code)

    def test_L05_completion_wins(self):
        oracle = initialized()
        oracle.observe(notification(CANCELLED, "one", requestId="one"))
        oracle.observe(completion("one"))
        self.assertFalse(oracle.client_cancel("one", "notification"))
        self.assertEqual([], oracle.finish({"one": "graceful"}))
        oracle.observe(notification(UPDATED, "one", uri=URI))
        self.plant("post-completion-notification", oracle.failures, "L01.wire")

    def test_L05_cancel_wins_late_reply(self):
        for mode in ("stdio", "http"):
            oracle = initialized(mode)
            oracle.client_cancel("one", "notification" if mode == "stdio" else "stream-close")
            oracle.observe(completion("one"), "one")
            oracle.observe({"jsonrpc": "2.0", "id": "one", "error": {"code": -32800, "message": "cancelled"}}, "one")
            oracle.cleanup("one")
            self.assertEqual(2, oracle.get("one").late_responses)
            self.assertEqual([], oracle.finish({"one": "client-cancel"}))

    def test_L05_late_response_plants(self):
        for name in ("foreign", "malformed-error", "mismatched-meta"):
            oracle = initialized()
            oracle.client_cancel("one", "notification")
            frame = completion("foreign" if name == "foreign" else "one")
            if name == "malformed-error":
                frame = {"jsonrpc": "2.0", "id": "one", "error": True}
            if name == "mismatched-meta":
                frame["result"]["_meta"][SUBSCRIPTION_ID] = "foreign"
            oracle.observe(frame)
            self.plant(name, oracle.failures, "L01.wire")

    def test_L06_interrupt_and_fresh_listen(self):
        for mode in ("stdio", "http"):
            oracle = initialized(mode)
            oracle.closed("one")
            self.assertEqual([], oracle.finish({"one": "interrupted"}))
            fresh = LifecycleOracle(mode)
            fresh.open("fresh", {"resourceSubscriptions": [URI]}, "fresh")
            fresh.observe(acknowledgment("fresh"), "fresh")
            self.assertEqual([], finish_client(fresh, "fresh"))
            with self.assertRaises(ObservationError):
                oracle.open("one", {"resourceSubscriptions": [URI]})
            print("CONTROL FAIL L06.reused-identity", flush=True)

    def test_L06_false_graceful_plant(self):
        oracle = initialized()
        oracle.closed()
        self.plant("false-graceful", oracle.finish({"one": "graceful"}), "L06.terminal-state")

    def test_L07_frames_and_sse(self):
        body = json.dumps(acknowledgment("one")).encode()
        for separator in (b"\n", b"\r\n", b"\r"):
            observer = SSEObserver()
            events = []
            for value in b"data: " + body + separator + separator:
                events.extend(observer.feed(bytes([value])))
            self.assertEqual([("message", decode_frame(body))], events)
            observer.end()
        for name, raw in (("duplicate", b'{"jsonrpc":"2.0","jsonrpc":"2.0"}'),
                          ("utf8", b'\xff'), ("constant", b'{"jsonrpc":"2.0","x":NaN}'),
                          ("empty", b''), ("non-object", b'[]')):
            with self.subTest(plant=name):
                with self.assertRaises(ObservationError):
                    decode_frame(raw)
                print("CONTROL FAIL L07.frame." + name, flush=True)
        observer = SSEObserver()
        observer.feed(b'data: {"jsonrpc":"2.0"}')
        with self.assertRaises(ObservationError):
            observer.end()
        print("CONTROL FAIL L07.partial-event", flush=True)

    def test_L07_inventory_and_carrier_plants(self):
        oracle = initialized()
        self.plant("missing-case", oracle.finish({}), "L07.inventory")
        oracle = initialized("http")
        oracle.observe(notification(UPDATED, "one", uri=URI), "foreign-post")
        self.plant("wrong-http-stream", oracle.failures, "L01.wire")
        oracle = initialized()
        oracle.observe(notification(UPDATED, "one", uri=URI))
        finish_client(oracle)
        self.plant("unchecked-delivery", oracle.failures, "L07.unchecked-deliveries")

    def peer_command(self, *extra):
        return [sys.executable, "-B", str(Path(__file__).parent / "testdata/subscription_peer.py"), *extra]

    def test_observer_stdio(self):
        for scenario in SCENARIOS:
            with self.subTest(scenario=scenario):
                self.assertEqual([], exercise_peer(self.peer_command(), "stdio", scenario))

    def test_observer_http(self):
        for scenario in SCENARIOS:
            with self.subTest(scenario=scenario):
                self.assertEqual([], exercise_peer(self.peer_command(), "http", scenario))

    def test_observer_http_unchunked(self):
        for scenario in SCENARIOS:
            with self.subTest(scenario=scenario):
                self.assertEqual([], exercise_peer(self.peer_command("--unchunked"), "http", scenario))

    def test_observer_chunked_interruption(self):
        oracle = LifecycleOracle("http")
        with PeerProcess(self.peer_command(), "http") as peer:
            peer.open(oracle, "one", {"resourceSubscriptions": [URI]}, "one")
            peer.interrupt(oracle, "one")
            self.assertIn("IncompleteRead", oracle.get("one").closure_cause)
            self.assertEqual([], oracle.finish({"one": "interrupted"}))
        with self.assertRaises(ObservationError) as caught:
            with PeerProcess(self.peer_command("--plant", "malformed-chunk"), "http") as peer:
                peer.open(LifecycleOracle("http"), "one", {"resourceSubscriptions": [URI]}, "one")
        self.assertNotIn("deadline expired", str(caught.exception))
        print("CONTROL FAIL L07.malformed-chunk: " + str(caught.exception), flush=True)
        oracle = initialized("http")
        oracle.server_end("one")
        oracle.observe(notification(CANCELLED, "one", requestId="one"), "one")
        oracle.observe(completion("one"), "one")
        oracle.cleanup("one")
        oracle.closed("one", cause="deliberate unexpected trailer failure")
        self.plant("transport-error-is-not-graceful", oracle.finish({"one": "graceful"}), "L04.transport-failure")

    def test_observer_late_response(self):
        for mode in ("stdio", "http"):
            with self.subTest(mode=mode):
                oracle = LifecycleOracle(mode)
                with PeerProcess(self.peer_command(), mode) as peer:
                    peer.open(oracle, "one", {"resourceSubscriptions": [URI]}, "one")
                    if mode == "stdio":
                        peer.cancel(oracle, "one", "one")
                    else:
                        oracle.client_cancel("one", "stream-close")
                    peer.control("late", token="one")
                    peer.until(oracle, lambda kind, value, _: kind == "message" and value.get("id") == "one")
                    if mode == "http":
                        peer.close_stream("one")
                        peer.witness_cleanup(oracle, "one", "one")
                    self.assertEqual(1, oracle.get("one").late_responses)
                    self.assertEqual([], oracle.finish({"one": "client-cancel"}))

    def test_observer_wire_plants(self):
        for mode in ("stdio", "http"):
            for plant in ("duplicate-json", "truncated"):
                with self.subTest(mode=mode, plant=plant):
                    with self.assertRaises(ObservationError) as caught:
                        with PeerProcess(self.peer_command("--plant", plant), mode) as peer:
                            oracle = LifecycleOracle(mode)
                            peer.open(oracle, "one", {"resourceSubscriptions": [URI]}, "one")
                    self.assertNotIn("deadline expired", str(caught.exception))
                    print(f"CONTROL FAIL L07.observer.{mode}.{plant}: {caught.exception}", flush=True)

    def test_observer_cleanup_plant(self):
        for mode in ("stdio", "http"):
            with self.subTest(mode=mode):
                with self.assertRaisesRegex(ObservationError, "cleanup witness"):
                    exercise_peer(self.peer_command("--plant", "missing-cleanup"), mode, "single")
                print("CONTROL FAIL L03.observer.missing-cleanup." + mode, flush=True)

    def test_observer_delivery_plant(self):
        for mode in ("stdio", "http"):
            failures = exercise_peer(self.peer_command("--plant", "lost-delivery"), mode, "single")
            self.plant("observer-lost-delivery." + mode, failures, "L02.delivery-counts")


if __name__ == "__main__":
    unittest.main(verbosity=2)
