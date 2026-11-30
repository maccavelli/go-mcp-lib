"""Independent subscription lifecycle assertions for the pinned MCP revision.

Intent, decoded wire messages, handler-cleanup witnesses and carrier closure
are separate observations. No SDK result or silence is a cleanup witness.
"""

from collections import Counter
from dataclasses import dataclass, field
import copy
import json

SUBSCRIPTION_ID = "io.modelcontextprotocol/subscriptionId"
ACK = "notifications/subscriptions/acknowledged"
UPDATED = "notifications/resources/updated"
CANCELLED = "notifications/cancelled"
FILTERS = {
    "notifications/tools/list_changed": "toolsListChanged",
    "notifications/prompts/list_changed": "promptsListChanged",
    "notifications/resources/list_changed": "resourcesListChanged",
}


class ObservationError(ValueError):
    """A malformed, unbounded or missing transport observation."""


def identity(value: object) -> tuple[str, str | int]:
    """Keep strings, integers and large integer identities exact; reject bool."""
    if type(value) not in (str, int):
        raise ObservationError("request/subscription ID must be a string or integer")
    return ("string" if isinstance(value, str) else "integer", value)


def decode_frame(body: bytes) -> dict:
    """Reject ambiguity before using a frame as evidence."""
    if not body or len(body) > 1024 * 1024:
        raise ObservationError("empty or oversized observation frame")

    def pairs(items: list[tuple[str, object]]) -> dict:
        result = {}
        for key, value in items:
            if key in result:
                raise ObservationError("duplicate JSON member")
            result[key] = value
        return result

    def constant(value: str) -> None:
        raise ObservationError("non-JSON number: " + value)

    try:
        value = json.loads(body.decode("utf-8"), object_pairs_hook=pairs, parse_constant=constant)
    except (ValueError, UnicodeError, RecursionError) as error:
        raise ObservationError("invalid observation JSON: " + str(error)) from error
    if not isinstance(value, dict) or value.get("jsonrpc") != "2.0":
        raise ObservationError("JSON-RPC 2.0 object required")
    return value


def notification_filter(value: object) -> dict:
    if not isinstance(value, dict):
        raise ObservationError("notification filter object required")
    result = {}
    for key, enabled in value.items():
        if key == "resourceSubscriptions":
            if not isinstance(enabled, list) or any(not isinstance(uri, str) for uri in enabled):
                raise ObservationError("resource subscription URIs must be strings")
            if len(set(enabled)) != len(enabled):
                raise ObservationError("duplicate resource filter")
            result[key] = tuple(sorted(enabled))
        elif key in FILTERS.values():
            if type(enabled) is not bool:
                raise ObservationError("notification filter flag must be boolean")
            if enabled:
                result[key] = True
        else:
            raise ObservationError("unknown standard notification filter")
    return result


@dataclass
class Listen:
    request_id: str | int
    requested: dict
    stream: str
    accepted: dict | None = None
    client_cancelled: bool = False
    server_ending: bool = False
    server_cancelled: bool = False
    completed: bool = False
    rejected: bool = False
    cleaned: bool = False
    closed: bool = False
    closure_cause: str | None = None
    late_responses: int = 0
    deliveries: Counter = field(default_factory=Counter)


class LifecycleOracle:
    """Collect all failures; a bad event never hides later independent checks."""

    def __init__(self, transport: str):
        if transport not in {"stdio", "http"}:
            raise ValueError("unknown transport")
        self.transport = transport
        self.listens: dict[tuple, Listen] = {}
        self.failures: list[str] = []
        self.trace: list[dict] = []

    def fail(self, case: str, detail: str) -> None:
        self.failures.append(f"FAIL {case}: {detail}")

    def get(self, request_id: object) -> Listen:
        key = identity(request_id)
        if key not in self.listens:
            raise ObservationError("unknown subscription identity")
        return self.listens[key]

    def open(self, request_id: str | int, requested: dict, stream: str = "shared") -> None:
        key = identity(request_id)
        if key in self.listens:
            raise ObservationError("request identity reused; fresh connection/oracle required")
        self.listens[key] = Listen(request_id, notification_filter(copy.deepcopy(requested)), stream)
        self.trace.append({"kind": "open", "id": request_id, "filters": copy.deepcopy(requested), "stream": stream})

    def client_cancel(self, request_id: str | int, signal: str) -> bool:
        state = self.get(request_id)
        if state.completed or state.rejected or state.client_cancelled or state.closed:
            return False
        expected = "notification" if self.transport == "stdio" else "stream-close"
        if signal != expected:
            self.fail("L03.cancel-signal", f"{request_id!r}: got {signal}; need {expected}")
        state.client_cancelled = True
        self.trace.append({"kind": "client-cancel", "id": request_id, "signal": signal})
        return True

    def server_end(self, request_id: str | int) -> None:
        state = self.get(request_id)
        if state.client_cancelled or state.completed or state.rejected or state.closed:
            self.fail("L04.end-state", repr(request_id))
        state.server_ending = True
        self.trace.append({"kind": "server-end", "id": request_id})

    def cleanup(self, request_id: object) -> None:
        self.trace.append({"kind": "cleanup", "id": request_id})
        try:
            state = self.get(request_id)
            if state.cleaned:
                raise ObservationError("duplicate cleanup witness")
            if not (state.client_cancelled or state.server_ending or state.closed):
                raise ObservationError("cleanup of an unrelated active listener")
            state.cleaned = True
        except ObservationError as error:
            self.fail("L03.cleanup-identity", str(error))

    def closed(self, stream: str = "shared", *, cause: str | None = None) -> None:
        self.trace.append({"kind": "closed", "stream": stream, "cause": cause})
        found = False
        for state in self.listens.values():
            if self.transport == "stdio" or state.stream == stream:
                state.closed = True
                state.closure_cause = cause
                found = True
        if not found:
            self.fail("L06.close-identity", stream)

    def observe(self, message: dict, stream: str = "shared") -> None:
        self.trace.append({"kind": "wire", "message": copy.deepcopy(message), "stream": stream})
        try:
            self._observe(message, stream)
        except (ObservationError, KeyError, TypeError) as error:
            self.fail("L01.wire", str(error))

    def _observe(self, message: dict, stream: str) -> None:
        if not isinstance(message, dict) or message.get("jsonrpc") != "2.0":
            raise ObservationError("JSON-RPC 2.0 object required")
        method = message.get("method")
        if method is not None:
            if "id" in message or "result" in message or "error" in message:
                raise ObservationError("subscription notification has call/result fields")
            params = message.get("params")
            if not isinstance(params, dict):
                raise ObservationError("notification parameters required")
            if method == CANCELLED:
                request_id = params["requestId"]
                if identity(params["_meta"][SUBSCRIPTION_ID]) != identity(request_id):
                    raise ObservationError("server cancellation metadata mismatch")
            else:
                request_id = params["_meta"][SUBSCRIPTION_ID]
            state = self.get(request_id)
            if self.transport == "http" and state.stream != stream:
                raise ObservationError("notification delivered on another POST stream")
            if method == ACK:
                if state.accepted is not None or state.client_cancelled or state.completed or state.closed:
                    raise ObservationError("duplicate or terminal acknowledgment")
                accepted = notification_filter(params["notifications"])
                for key, value in accepted.items():
                    if key == "resourceSubscriptions":
                        if not set(value).issubset(state.requested.get(key, ())):
                            raise ObservationError("acknowledgment adds unrequested URI")
                    elif not state.requested.get(key):
                        raise ObservationError("acknowledgment adds unrequested notification")
                state.accepted = accepted
                return
            if state.accepted is None:
                raise ObservationError("notification before this subscription's acknowledgment")
            if method == CANCELLED:
                if state.server_cancelled or state.closed:
                    raise ObservationError("duplicate or closed server cancellation")
                state.server_cancelled = True
                return
            if state.client_cancelled or state.server_cancelled or state.completed or state.rejected or state.closed:
                raise ObservationError("notification after terminal transition")
            if method == UPDATED:
                uri = params["uri"]
                if uri not in state.accepted.get("resourceSubscriptions", ()):
                    raise ObservationError("unrequested resource update")
                state.deliveries[(method, uri)] += 1
            elif method in FILTERS:
                if not state.accepted.get(FILTERS[method]):
                    raise ObservationError("unrequested list-change notification")
                state.deliveries[(method, "")] += 1
            else:
                raise ObservationError("unknown subscription notification")
            return

        if ("result" in message) == ("error" in message):
            raise ObservationError("response requires exactly one result/error")
        state = self.get(message["id"])
        if self.transport == "http" and state.stream != stream:
            raise ObservationError("response delivered on another POST stream")
        if "error" in message:
            error = message["error"]
            if not isinstance(error, dict) or type(error.get("code")) is not int or not isinstance(error.get("message"), str):
                raise ObservationError("malformed JSON-RPC error")
            if state.client_cancelled:
                state.late_responses += 1
                return
            if state.completed or state.rejected or state.closed:
                raise ObservationError("duplicate or terminal response")
            state.rejected = True
            return
        result = message["result"]
        if not isinstance(result, dict) or result.get("resultType") != "complete":
            raise ObservationError("completion without complete discriminator")
        if identity(result["_meta"][SUBSCRIPTION_ID]) != identity(state.request_id):
            raise ObservationError("completion subscription metadata mismatch")
        if state.client_cancelled:
            # Only a structurally valid reply with this exact ID is ignored;
            # cancellation never permits malformed wire evidence.
            state.late_responses += 1
            return
        if state.completed or state.rejected or state.closed or state.accepted is None:
            raise ObservationError("completion before ack or after terminal response")
        state.completed = True

    def deliveries(self, expected: dict[tuple, int]) -> None:
        observed = Counter()
        for key, state in self.listens.items():
            for (method, uri), count in state.deliveries.items():
                observed[(key, method, uri)] += count
            state.deliveries.clear()
        if observed != Counter(expected):
            self.fail("L02.delivery-counts", f"got {dict(observed)!r}; want {expected!r}")

    def finish(self, expected: dict[str | int, str]) -> list[str]:
        if {identity(key) for key in expected} != set(self.listens):
            self.fail("L07.inventory", "expected terminal identities differ from opened listens")
        for request_id, outcome in expected.items():
            try:
                state = self.get(request_id)
            except ObservationError as error:
                self.fail("L07.inventory", str(error))
                continue
            actual = "active"
            if state.client_cancelled:
                actual = "client-cancel"
                if not state.cleaned:
                    self.fail("L03.cleanup-missing", repr(request_id))
            elif state.rejected:
                actual = "rejected"
            elif state.completed:
                actual = "graceful"
                if not state.server_cancelled:
                    self.fail("L04.server-cancel-missing", repr(request_id))
                if state.server_ending and not state.cleaned:
                    self.fail("L04.cleanup-missing", repr(request_id))
                if self.transport == "http" and not state.closed:
                    self.fail("L04.stream-open", repr(request_id))
                if state.closure_cause:
                    self.fail("L04.transport-failure", state.closure_cause)
            elif state.closed:
                actual = "interrupted"
            if actual != outcome:
                self.fail("L06.terminal-state", f"{request_id!r}: {actual}; expected {outcome}")
        if any(state.deliveries for state in self.listens.values()):
            self.fail("L07.unchecked-deliveries", "wire notifications were not accounted")
        return self.failures
