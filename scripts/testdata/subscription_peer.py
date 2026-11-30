"""Controlled protocol peer; independent of the lifecycle assertion model."""

import argparse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
import socket
import sys
import threading
from urllib.parse import parse_qs, urlsplit

KEY = "io.modelcontextprotocol/subscriptionId"
LOCK = threading.RLock()
OUTPUT = threading.Lock()
LISTENS = {}
PLANT = ""
CHUNKED = True


def encoded(message):
    body = json.dumps(message, separators=(",", ":")).encode()
    if message.get("method") == "notifications/subscriptions/acknowledged" and PLANT == "duplicate-json":
        body = b'{"jsonrpc":"2.0",' + body[1:]
    return body


def frame(method, request_id, **parameters):
    return {"jsonrpc": "2.0", "method": method,
            "params": {"_meta": {KEY: request_id}, **parameters}}


def complete(request_id):
    return {"jsonrpc": "2.0", "id": request_id,
            "result": {"resultType": "complete", "_meta": {KEY: request_id}}}


class Listen:
    def __init__(self, message, emit, barrier, disconnect):
        self.request_id = message["id"]
        self.filters = message["params"]["notifications"]
        self.token = message["params"]["_meta"]["test/oracle"]
        self.emit = emit
        self.barrier = barrier
        self.disconnect = disconnect
        self.done = threading.Event()
        self.http = False
        self.finish_stream = lambda: None

    def acknowledge(self):
        accepted = {}
        if "resourceSubscriptions" in self.filters:
            accepted["resourceSubscriptions"] = self.filters["resourceSubscriptions"]
        self.emit(frame("notifications/subscriptions/acknowledged", self.request_id,
                        notifications=accepted))


def stdout_emit(message):
    body = encoded(message) + (b"" if PLANT == "truncated" else b"\n")
    with OUTPUT:
        sys.stdout.buffer.write(body)
        sys.stdout.buffer.flush()
        if PLANT == "truncated":
            # Standard stdout's Python wrapper does not own its OS descriptor.
            # The plant needs a real EOF after the incomplete frame.
            os.close(sys.stdout.fileno())


def stdio():
    for raw in sys.stdin.buffer:
        message = json.loads(raw)
        if message["method"] == "subscriptions/listen":
            state = Listen(message, stdout_emit, lambda _: None, lambda: None)
            with LOCK:
                LISTENS[state.token] = state
            state.acknowledge()
        elif message["method"] == "notifications/cancelled":
            with LOCK:
                states = list(LISTENS.values())
            for state in states:
                if type(state.request_id) is type(message["params"]["requestId"]) and state.request_id == message["params"]["requestId"]:
                    state.done.set()
        elif message["method"] == "server/discover":
            stdout_emit({"jsonrpc": "2.0", "id": message["id"],
                         "result": {"resultType": "complete", "capabilities": {}}})


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *_):
        return

    def json_response(self, value, status=200):
        body = json.dumps(value).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_POST(self):
        message = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.send_header("Connection", "close")
        if CHUNKED:
            self.send_header("Transfer-Encoding", "chunked")
        self.end_headers()
        writer_lock = threading.Lock()

        def write(body):
            with writer_lock:
                if CHUNKED:
                    self.wfile.write(f"{len(body):x}\r\n".encode() + body + b"\r\n")
                else:
                    self.wfile.write(body)
                self.wfile.flush()

        def emit(value):
            if PLANT == "malformed-chunk":
                with writer_lock:
                    self.wfile.write(b"invalid-size\r\n")
                    self.wfile.flush()
                return
            write(b"data: " + encoded(value) + (b"" if PLANT == "truncated" else b"\n\n"))

        def barrier(label):
            write(b": oracle-barrier " + label.encode("ascii") + b"\n\n")

        def disconnect():
            self.connection.shutdown(socket.SHUT_RDWR)

        def finish_stream():
            if CHUNKED:
                with writer_lock:
                    self.wfile.write(b"0\r\n\r\n")
                    self.wfile.flush()

        state = Listen(message, emit, barrier, disconnect)
        state.http = True
        state.finish_stream = finish_stream
        with LOCK:
            LISTENS[state.token] = state
        state.acknowledge()
        if PLANT == "truncated":
            disconnect()
        self.connection.settimeout(5)
        try:
            self.connection.recv(1)
        except (OSError, TimeoutError):
            # The parent fixture owns this connection and verifies exact
            # closure/cleanup; no protocol result is inferred from this read.
            pass
        finally:
            state.done.set()
            self.close_connection = True

    def do_GET(self):
        parsed = urlsplit(self.path)
        query = {key: values[0] for key, values in parse_qs(parsed.query).items()}
        with LOCK:
            states = list(LISTENS.values())
            state = LISTENS.get(query.get("token"))
        if parsed.path == "/control-error":
            sys.stderr.buffer.write(b"diagnostic-start\n" + b"x" * (256 * 1024) + b"\ndiagnostic-end\n")
            sys.stderr.buffer.flush()
            self.json_response({"error": "deliberate-control-failure"}, 503)
        elif parsed.path == "/exit":
            sys.stderr.write("deliberate-exit-23\n")
            sys.stderr.flush()
            os._exit(23)
        elif parsed.path == "/shutdown":
            for index, current in enumerate(states):
                if PLANT == "interrupted-shutdown-stream" and index == 0:
                    current.done.set()
                    current.disconnect()
                    continue
                current.emit(frame("notifications/cancelled", current.request_id, requestId=current.request_id))
                current.emit(complete(current.request_id))
                current.done.set()
                current.finish_stream()
                current.disconnect()
            if PLANT in {"failed-shutdown-control", "interrupted-shutdown-stream"}:
                self.json_response({"error": "shutdown-control-failed-after-terminal-wire"}, 500)
            else:
                self.json_response({"shutdown": True})
        elif parsed.path == "/publish":
            for current in states:
                if PLANT != "lost-delivery" and not current.done.is_set() and query["uri"] in current.filters.get("resourceSubscriptions", []):
                    current.emit(frame("notifications/resources/updated", current.request_id, uri=query["uri"]))
            for current in states:
                if not current.done.is_set():
                    current.barrier(query["barrier"])
            self.json_response({"published": True})
        elif state is None:
            self.json_response({"error": "unknown fixture token"}, 404)
        elif parsed.path == "/wait":
            if not state.done.wait(5):
                self.json_response({"error": "cleanup deadline"}, 408)
            else:
                self.json_response({"id": state.request_id, "cleaned": PLANT != "missing-cleanup"})
        elif parsed.path == "/end":
            cancellation = frame("notifications/cancelled", state.request_id, requestId=state.request_id)
            messages = [cancellation, complete(state.request_id)]
            if query.get("order") == "completion-first":
                messages.reverse()
            for message in messages:
                state.emit(message)
            if not state.http:
                state.done.set()
            state.finish_stream()
            state.disconnect()
            self.json_response({"ended": True})
        elif parsed.path == "/late":
            state.emit(complete(state.request_id))
            self.json_response({"sent": True})
        elif parsed.path == "/break":
            state.disconnect()
            self.json_response({"broken": True})
        else:
            self.json_response({"error": "unknown fixture action"}, 404)


def main():
    global PLANT, CHUNKED
    parser = argparse.ArgumentParser()
    parser.add_argument("--mode", choices=("stdio", "http"), required=True)
    parser.add_argument("--plant", choices=("duplicate-json", "truncated", "missing-cleanup", "lost-delivery", "malformed-chunk", "failed-shutdown-control", "interrupted-shutdown-stream"), default="")
    parser.add_argument("--unchunked", action="store_true")
    args = parser.parse_args()
    PLANT = args.plant
    CHUNKED = not args.unchunked
    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    server.daemon_threads = True
    sys.stderr.write(json.dumps({"url": "http://127.0.0.1:" + str(server.server_port)}) + "\n")
    sys.stderr.flush()
    if args.mode == "stdio":
        threading.Thread(target=server.serve_forever, daemon=True).start()
        stdio()
        server.shutdown()
    else:
        server.serve_forever()
    server.server_close()


if __name__ == "__main__":
    main()
