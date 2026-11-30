"""Bounded real-pipe/HTTP observers for independent subscription evidence."""

import http.client
import json
from pathlib import Path
import queue
import socket
import subprocess
import threading
import time
from urllib.parse import urlencode, urlsplit

from subscription_oracle import ACK, ObservationError, SUBSCRIPTION_ID, decode_frame, identity
from subscription_oracle import LifecycleOracle, UPDATED

DEADLINE = 5.0
LIMIT = 1024 * 1024
STDERR_LIMIT = 64 * 1024
URI = "test://subscription-control"
OTHER_URI = "test://secondary"
SCENARIOS = ("single", "overlap", "filters", "identities", "server-end", "completion-first", "interrupt", "reconnect")


def request(request_id: object, method: str, params: dict) -> dict:
    value = {"jsonrpc": "2.0", "method": method, "params": params}
    if request_id is not None:
        value["id"] = request_id
    return value


def meta(token: str = "") -> dict:
    result = {"io.modelcontextprotocol/protocolVersion": "2026-07-28",
              "io.modelcontextprotocol/clientCapabilities": {}}
    if token:
        result["test/oracle"] = token
    return result


class SSEObserver:
    """Frame events at LF/CRLF/CR, including CR ending an open stream."""

    def __init__(self):
        self.line = bytearray()
        self.data = []
        self.size = 0
        self.after_cr = False

    def feed(self, body: bytes) -> list[tuple[str, object]]:
        events = []
        for value in body:
            if self.after_cr and value == 10:
                self.after_cr = False
                continue
            self.after_cr = False
            self.size += 1
            if self.size > LIMIT:
                raise ObservationError("SSE observation event exceeds limit")
            if value in (10, 13):
                line = bytes(self.line)
                self.line.clear()
                self.after_cr = value == 13
                if not line:
                    if self.data:
                        events.append(("message", decode_frame(b"\n".join(self.data))))
                    self.data.clear()
                    self.size = 0
                elif line.startswith(b": oracle-barrier "):
                    events.append(("barrier", line.removeprefix(b": oracle-barrier ").decode("ascii")))
                elif line.startswith(b"data:"):
                    self.data.append(line[5:].removeprefix(b" "))
            else:
                self.line.append(value)
        return events

    def end(self) -> None:
        if self.line or self.data:
            raise ObservationError("incomplete SSE event at closure")


class PeerProcess:
    """Own a fixture process; never supervise a consumer application's process."""

    def __init__(self, command: list[str], mode: str, *, cwd: Path | None = None):
        self.mode = mode
        self.process = subprocess.Popen([*command, "--mode", mode], cwd=cwd,
                                        stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        self.events = queue.Queue(maxsize=256)
        self.workers = []
        self.streams = {}
        self.serial = 0
        self.stopped = False
        self.observer_error = ""
        self.injected_cuts = set()
        self.stderr_lock = threading.Lock()
        self.stderr_tail = bytearray()
        self.stderr_bytes = 0
        self.stderr_error = ""
        self.returncode_before_cleanup = None
        self.termination_requested = False
        startup = queue.Queue(maxsize=1)

        def read_stderr() -> None:
            try:
                first = self.process.stderr.readline(4097)
                self._retain_stderr(first)
                startup.put(first, timeout=DEADLINE)
                while True:
                    body = self.process.stderr.read(4096)
                    if not body:
                        return
                    self._retain_stderr(body)
            except (OSError, ValueError, queue.Full) as error:
                self.stderr_error = type(error).__name__ + ": " + str(error)

        worker = threading.Thread(target=read_stderr, name="oracle-stderr", daemon=True)
        self.workers.append(worker)
        worker.start()
        try:
            raw = startup.get(timeout=DEADLINE)
            if not raw or len(raw) > 4096:
                raise ObservationError("missing/oversized fixture startup record")
            endpoint = json.loads(raw)["url"]
            parsed = urlsplit(endpoint)
            if parsed.scheme != "http" or parsed.hostname != "127.0.0.1" or not parsed.port:
                raise ObservationError("fixture control endpoint must be loopback HTTP")
            self.address = (parsed.hostname, parsed.port)
            if mode == "stdio":
                worker = threading.Thread(target=self._stdio_reader, name="oracle-stdio", daemon=True)
                self.workers.append(worker)
                worker.start()
        except BaseException:
            self.close()
            raise

    def __enter__(self):
        return self

    def __exit__(self, _kind, error, _traceback):
        cleanup = None
        try:
            self.close()
        except (OSError, ObservationError) as cause:
            cleanup = cause
        if isinstance(error, (ObservationError, OSError, http.client.HTTPException)):
            detail = str(error) + "; fixture=" + json.dumps(self.diagnostics(), sort_keys=True)
            if cleanup is not None:
                detail += "; cleanup=" + str(cleanup)
            raise ObservationError(detail) from error
        if cleanup is not None:
            raise cleanup

    def _retain_stderr(self, body: bytes) -> None:
        with self.stderr_lock:
            self.stderr_bytes += len(body)
            self.stderr_tail.extend(body)
            del self.stderr_tail[:-STDERR_LIMIT]

    def diagnostics(self) -> dict:
        with self.stderr_lock:
            return {"returncode": self.process.poll(),
                    "returncode_before_cleanup": self.returncode_before_cleanup,
                    "termination_requested": self.termination_requested,
                    "stderr": self.stderr_tail.decode("utf-8", errors="replace"),
                    "stderr_bytes": self.stderr_bytes,
                    "stderr_truncated": self.stderr_bytes > STDERR_LIMIT,
                    "stderr_error": self.stderr_error}

    def _put(self, kind: str, value: object, stream: str) -> None:
        try:
            self.events.put((kind, value, stream), timeout=DEADLINE)
        except queue.Full:
            # A full queue is observable on the owner's next read, not a retry
            # loop or an indefinitely blocked background writer.
            self.observer_error = "bounded fixture observation queue overflow"
            if self.process.poll() is None:
                self.process.kill()

    def _stdio_reader(self) -> None:
        try:
            while True:
                raw = self.process.stdout.readline(LIMIT + 1)
                if not raw:
                    self._put("closed", None, "shared")
                    return
                if len(raw) > LIMIT or not raw.endswith(b"\n"):
                    raise ObservationError("oversized or incomplete stdio frame")
                self._put("message", decode_frame(raw), "shared")
        except (OSError, ObservationError) as error:
            self._put("error", str(error), "shared")

    def _http_reader(self, connection, response, sock, token: str, closing) -> None:
        decoder = SSEObserver()
        try:
            while True:
                body = response.read1(4096)
                if not body:
                    decoder.end()
                    self._put("closed", None, token)
                    return
                for kind, value in decoder.feed(body):
                    self._put(kind, value, token)
        except http.client.IncompleteRead as error:
            self._http_interruption(decoder, error.partial, error, token, closing)
        except OSError as error:
            self._http_interruption(decoder, b"", error, token, closing)
        except (ValueError, http.client.HTTPException) as error:
            self._put("error", str(error), token)
        finally:
            response.close()
            connection.close()
            sock.close()

    def _http_interruption(self, decoder, partial: bytes, error, token: str, closing) -> None:
        try:
            for kind, value in decoder.feed(partial):
                self._put(kind, value, token)
            decoder.end()
        except ObservationError as malformed:
            self._put("error", str(malformed), token)
            return
        cause = type(error).__name__ + ": " + str(error)
        if token in self.injected_cuts or closing.is_set():
            # This named test fault is retained as interruption evidence,
            # never discarded or converted to a successful completion.
            self._put("closed", cause, token)
        else:
            self._put("error", cause, token)

    def send(self, message: dict) -> None:
        if self.mode != "stdio":
            raise ObservationError("shared-channel send only applies to stdio")
        body = json.dumps(message, separators=(",", ":")).encode() + b"\n"
        self.process.stdin.write(body)
        self.process.stdin.flush()

    def open(self, oracle, request_id: str | int, filters: dict, token: str) -> None:
        stream = token if self.mode == "http" else "shared"
        oracle.open(request_id, filters, stream)
        message = request(request_id, "subscriptions/listen", {"_meta": meta(token), "notifications": filters})
        if self.mode == "stdio":
            self.send(message)
        else:
            connection = http.client.HTTPConnection(*self.address, timeout=DEADLINE)
            connection.connect()
            sock = connection.sock
            connection.request("POST", "/mcp", json.dumps(message).encode(), {
                "Content-Type": "application/json", "Accept": "application/json, text/event-stream",
                "MCP-Protocol-Version": "2026-07-28", "Mcp-Method": "subscriptions/listen",
            })
            response = connection.getresponse()
            if response.status != 200 or response.getheader("Content-Type", "").split(";")[0] != "text/event-stream":
                connection.close()
                raise ObservationError("listen did not return a successful SSE stream")
            closing = threading.Event()
            self.streams[token] = (connection, response, sock, closing)
            worker = threading.Thread(target=self._http_reader,
                                      args=(connection, response, sock, token, closing),
                                      name="oracle-http-" + token, daemon=True)
            self.workers.append(worker)
            worker.start()
        self.until(oracle, lambda kind, value, _: kind == "message" and value.get("method") == ACK
                   and identity(value["params"]["_meta"][SUBSCRIPTION_ID]) == identity(request_id))

    def event(self, deadline: float, *, raise_errors: bool = True) -> tuple:
        if self.observer_error:
            raise ObservationError(self.observer_error)
        try:
            value = self.events.get(timeout=max(0.001, deadline - time.monotonic()))
        except queue.Empty as error:
            raise ObservationError("bounded observation deadline expired") from error
        if value[0] == "error" and raise_errors:
            raise ObservationError(str(value[1]))
        return value

    def until(self, oracle, predicate) -> tuple:
        deadline = time.monotonic() + DEADLINE
        while True:
            kind, value, stream = self.event(deadline)
            if kind == "message":
                before = len(oracle.failures)
                oracle.observe(value, stream)
                if len(oracle.failures) != before:
                    raise ObservationError(oracle.failures[-1])
            elif kind == "closed":
                oracle.closed(stream, cause=value)
            if predicate(kind, value, stream):
                return kind, value, stream
            if time.monotonic() >= deadline:
                raise ObservationError("bounded matching observation deadline expired")

    def control(self, action: str, **parameters) -> dict:
        connection = http.client.HTTPConnection(*self.address, timeout=DEADLINE)
        try:
            connection.request("GET", "/" + action + "?" + urlencode(parameters))
            response = connection.getresponse()
            body = response.read(LIMIT + 1)
            if response.status != 200 or len(body) > LIMIT:
                detail = {"status": response.status, "body": body[:LIMIT].decode("utf-8", errors="replace"),
                          "oversized": len(body) > LIMIT}
                raise ObservationError(f"control {action} failed: " + json.dumps(detail, sort_keys=True))
            value = json.loads(body)
            if not isinstance(value, dict):
                raise ObservationError("control record must be an object")
            return value
        finally:
            connection.close()

    def witness_cleanup(self, oracle, token: str, request_id: str | int) -> None:
        value = self.control("wait", token=token)
        if identity(value.get("id")) != identity(request_id) or value.get("cleaned") is not True:
            raise ObservationError("wrong/missing exact handler cleanup witness")
        oracle.cleanup(value["id"])

    def cancel(self, oracle, request_id: str | int, token: str) -> None:
        signal = "notification" if self.mode == "stdio" else "stream-close"
        if not oracle.client_cancel(request_id, signal):
            return
        if self.mode == "stdio":
            self.send(request(None, "notifications/cancelled", {"requestId": request_id}))
        else:
            self.close_stream(token)
        self.witness_cleanup(oracle, token, request_id)

    def close_stream(self, token: str) -> None:
        _, _, sock, closing = self.streams[token]
        closing.set()
        try:
            sock.shutdown(socket.SHUT_RDWR)
        except OSError:
            # shutdown on an already EOF-closed fixture socket is idempotent;
            # this operation is only transport ownership cleanup.
            pass
        sock.close()

    def publish(self, oracle, uri: str) -> None:
        self.serial += 1
        barrier = "checkpoint-" + str(self.serial)
        self.control("publish", uri=uri, barrier=barrier)
        deadline = time.monotonic() + DEADLINE
        if self.mode == "stdio":
            self.send(request(barrier, "server/discover", {"_meta": meta()}))
            while True:
                kind, value, stream = self.event(deadline)
                if kind == "message" and value.get("id") == barrier:
                    if "error" in value or "result" not in value:
                        raise ObservationError("discovery ordering barrier failed")
                    return
                if kind == "message":
                    oracle.observe(value, stream)
                elif kind == "closed":
                    oracle.closed(stream, cause=value)
        else:
            pending = {state.stream for state in oracle.listens.values()
                       if not (state.client_cancelled or state.completed or state.closed or state.rejected)}
            while pending:
                kind, value, stream = self.event(deadline)
                if kind == "barrier" and value == barrier:
                    pending.discard(stream)
                elif kind == "message":
                    oracle.observe(value, stream)
                elif kind == "closed":
                    oracle.closed(stream, cause=value)
                    if stream in pending:
                        raise ObservationError("active stream closed before publication barrier")

    def end(self, oracle, request_id: str | int, token: str, *, order: str = "cancel-first") -> None:
        oracle.server_end(request_id)
        self.control("end", token=token, order=order)
        self.witness_cleanup(oracle, token, request_id)
        if self.mode == "http":
            self.until(oracle, lambda kind, _, stream: kind == "closed" and stream == token)
        else:
            self.until(oracle, lambda kind, value, _: kind == "message" and value.get("id") == request_id)
            self.serial += 1
            barrier = "end-checkpoint-" + str(self.serial)
            self.send(request(barrier, "server/discover", {"_meta": meta()}))
            deadline = time.monotonic() + DEADLINE
            while True:
                kind, value, stream = self.event(deadline)
                if kind == "message" and value.get("id") == barrier:
                    if "error" in value or "result" not in value:
                        raise ObservationError("terminal discovery barrier failed")
                    break
                if kind == "message":
                    oracle.observe(value, stream)
                elif kind == "closed":
                    oracle.closed(stream, cause=value)

    def interrupt(self, oracle, token: str) -> None:
        if self.mode == "stdio":
            self.process.kill()
            self.until(oracle, lambda kind, _, __: kind == "closed")
        else:
            self.injected_cuts.add(token)
            self.control("break", token=token)
            self.until(oracle, lambda kind, _, stream: kind == "closed" and stream == token)

    def close(self) -> None:
        if self.stopped:
            return
        self.stopped = True
        for token in self.streams:
            self.close_stream(token)
        self.returncode_before_cleanup = self.process.poll()
        if self.process.poll() is None:
            self.termination_requested = True
            self.process.terminate()
        try:
            self.process.wait(timeout=DEADLINE)
        except subprocess.TimeoutExpired:
            self.process.kill()
            self.process.wait(timeout=DEADLINE)
        for worker in self.workers:
            worker.join(timeout=DEADLINE)
        alive = any(worker.is_alive() for worker in self.workers)
        for pipe in (self.process.stdin, self.process.stdout, self.process.stderr):
            pipe.close()
        if alive:
            raise ObservationError("fixture observer thread survived cleanup")
        if self.stderr_error:
            raise ObservationError("fixture stderr reader failed: " + self.stderr_error)

    def collect_terminal(self, oracle) -> list[str]:
        """Retain terminal events even after a control fails; never infer success."""
        errors = []
        deadline = time.monotonic() + DEADLINE
        while time.monotonic() < deadline:
            states = oracle.listens.values()
            terminal = all(state.closed or state.completed for state in states)
            if terminal and (self.mode == "stdio" or all(state.closed for state in oracle.listens.values())):
                return errors
            try:
                kind, value, stream = self.event(deadline, raise_errors=False)
            except ObservationError as error:
                errors.append(str(error))
                return errors
            if kind == "error":
                errors.append("stream " + stream + ": " + str(value))
                oracle.closed(stream, cause=str(value))
                continue
            if kind == "message":
                oracle.observe(value, stream)
            elif kind == "closed":
                oracle.closed(stream, cause=value)
        errors.append("terminal observation deadline expired")
        return errors


def exercise_shutdown(command: list[str], mode: str, trace: list) -> list[str]:
    """Observe shutdown, cleanup and wire outcomes independently of control status."""
    oracle = LifecycleOracle(mode)
    oracle.trace = trace
    errors = []
    with PeerProcess(command, mode) as peer:
        peer.open(oracle, "one", {"resourceSubscriptions": [URI]}, "one")
        peer.open(oracle, "two", {"resourceSubscriptions": [OTHER_URI]}, "two")
        oracle.server_end("one")
        oracle.server_end("two")
        try:
            peer.control("shutdown")
        except (ObservationError, OSError, http.client.HTTPException) as error:
            errors.append("shutdown control: " + str(error))
        for token in ("one", "two"):
            try:
                peer.witness_cleanup(oracle, token, token)
            except (ObservationError, OSError, http.client.HTTPException) as error:
                errors.append("cleanup " + token + ": " + str(error))
        errors += peer.collect_terminal(oracle)
    errors += oracle.finish({"one": "graceful", "two": "graceful"})
    if errors:
        errors.append("fixture=" + json.dumps(peer.diagnostics(), sort_keys=True))
    return errors


def exercise_peer(command: list[str], mode: str, scenario: str, *, trace: list | None = None) -> list[str]:
    """Use identical assertions against controlled peers and actual SDK bytes."""
    if scenario not in SCENARIOS:
        raise ValueError("unknown lifecycle scenario")
    if scenario == "reconnect":
        return (exercise_peer(command, mode, "interrupt", trace=trace)
                + exercise_peer(command, mode, "single", trace=trace))
    oracle = LifecycleOracle(mode)
    if trace is not None:
        oracle.trace = trace
    first, second = (9007199254740993, "9007199254740993") if scenario == "identities" else ("one", "two")
    expected = {first: "client-cancel"}
    with PeerProcess(command, mode) as peer:
        wanted = {"resourceSubscriptions": [URI]}
        if scenario == "filters":
            wanted["toolsListChanged"] = True
        peer.open(oracle, first, wanted, "one")
        if scenario in {"server-end", "completion-first"}:
            peer.end(oracle, first, "one", order="completion-first" if scenario == "completion-first" else "cancel-first")
            if oracle.client_cancel(first, "notification" if mode == "stdio" else "stream-close"):
                oracle.fail("L05.completion-race", "client sent a new cancel after observed completion")
            return oracle.finish({first: "graceful"})
        if scenario == "interrupt":
            peer.interrupt(oracle, "one")
            return oracle.finish({first: "interrupted"})
        overlap = scenario in {"overlap", "filters", "identities"}
        if overlap:
            peer.open(oracle, second, {"resourceSubscriptions": [OTHER_URI if scenario == "filters" else URI]}, "two")
            expected[second] = "client-cancel"
        peer.publish(oracle, URI)
        deliveries = {(identity(first), UPDATED, URI): 1}
        if overlap and scenario != "filters":
            deliveries[(identity(second), UPDATED, URI)] = 1
        oracle.deliveries(deliveries)
        peer.cancel(oracle, first, "one")
        if overlap:
            target = OTHER_URI if scenario == "filters" else URI
            peer.publish(oracle, target)
            oracle.deliveries({(identity(second), UPDATED, target): 1})
            peer.cancel(oracle, second, "two")
        return oracle.finish(expected)
