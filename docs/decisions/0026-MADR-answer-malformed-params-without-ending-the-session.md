---
status: proposed
date: 2026-12-19
decision-makers: repository owner
consulted: "0019-MADR-accept-a-legacy-ping-that-carries-no-params.md (row S5, its 2026-12-10 amendment and the S5 design of its Phase 4 step 1), moved here word for word on 2026-12-19; no new probe"
informed: "consumers of go-mcp-lib; go-mcp-lib's 0024 release stream (row V35 keeps this work paused)"
---

# Answer a request with malformed params without ending the session

## Context and Problem Statement

This record carries row S5 of
[0019-MADR-accept-a-legacy-ping-that-carries-no-params.md](0019-MADR-accept-a-legacy-ping-that-carries-no-params.md),
moved here on 2026-12-19 by the owner's ruling on that record's row R19,
verbatim: "Move S5 to a new pair 0026 (Recommended)". The move lets 0019 (the
legacy ping fix and the `v0.1.1` patch release) be accepted without waiting for
a transport-core design. The row, its ruling, its design and its phase are
carried as 0019 had them; nothing was re-probed for the move, so the cited lines
are re-grounded by the PLAN's first step.

What happens today, observed by 0019 on `2773211` and the `v0.1.0` tag: a
request whose `params` is neither an object nor null (`"params":"x"`,
`"params":[1]`) terminates the connection (EOF). It is not specific to `ping`.
`internal/transporthandle/era.go:207-213` (`check`) decodes every inbound frame
into the `envelope` of `internal/transporthandle/policy.go:70-77`, whose
`Params` is `map[string]json.RawMessage`. A string or an array does not decode
into it, the frame is rejected as `invalid JSON-RPC object`, and the connection
ends. 0019 reproduced this on `2773211` for `ping`, `tools/list` and an unknown
method alike.

The upstream schemas for revisions `2025-06-18` and `2025-03-26` make `params`
an object when present (0019, amendment of 2026-12-10). JSON-RPC 2.0 defines an
error response for a request whose parameters are invalid, so one malformed
request need not cost the session.

## Decision Drivers

* One malformed request should not end a session that serves other requests.
* Keep the strict wire policy for every frame that is not a recoverable request:
  a frame that is not JSON, or whose `id` cannot be read, still ends the
  connection.
* The reader is shared by the stdio, command and HTTP/SSE paths and by the
  client direction; the change must be scoped to inbound requests on a server
  connection.
* Whatever changes is pinned by a test that fails on the old code.

## Considered Options

* (a) Keep terminating the connection, and document it with a characterization
  test
* (b) Answer a frame that has an `id` with an error and keep the connection;
  drop a notification silently

## Decision Outcome

Chosen option: "(b) Answer a frame that has an `id` with an error and keep the
connection; drop a notification silently", by the owner's ruling of
2026-12-10 on 0019's S5, because JSON-RPC 2.0 defines the error response for
exactly this, and one malformed request should not cost the session.

The ruling is decided. Its design is not: 0019's Phase 4 step 1 (2026-12-10)
found that (b) is a transport-core design change, and the design rows S5a to
S5g below are open until the owner approves them. This record is therefore
`proposed`. No transport code is written until the owner approves the design.

### State table

| ID | Condition | Outcome | Test | Plant |
| :--- | :--- | :--- | :--- | :--- |
| S5 | any request, of any method, whose `params` is neither an object nor null (`"x"`, `[1]`) | **owner ruling 2026-12-10 (on 0019's S5): option (b).** Today the connection is terminated, in `v0.1.0` and `2773211` (a library-wide strict wire policy, not a ping defect). Options were: (a) keep terminating, and document it; (b) answer a frame that has an `id` with `-32602 Invalid params` and keep the connection, dropping a notification silently. (b) was recommended and chosen. (b) is feasible but is a transport-core design change, not a small edit: see the design rows below. **Phase 4 step 1 result (0019, 2026-12-10):** the reader can reach `Failure.Emit`; the pieces it lacks are listed below. No transport code is written until the owner approves that design. *Moved from 0019 on 2026-12-19, ID kept* | `TestMalformedParamsKeepTheConnection` (written only once the design is approved) | none yet |

### S5 design (proposed 2026-12-10 in 0019, Phase 4 step 1; every row open until the owner approves it)

Where the behaviour lives. `transporthandle.IO` builds its reader with
`newFrameReader` (`internal/transporthandle/stream.go`); the same reader serves
the stdio, command and HTTP/SSE paths. `frame()` runs `limits.check` on each
inbound line, and `Read` turns any error into `r.failure.Fail(err)`, which ends
the connection. The writer guard's `emit` is bound to the failure with
`BindEmitter` (`internal/transporthandle/io.go:49`) and reaches the peer through
`Failure.Emit` (`internal/transporthandle/emission.go:51`), so a reply is
reachable from the reader. What is missing:

* `check` returns one generic `rejection("invalid JSON-RPC object")` for every
  envelope decode failure, so a non-object `params` cannot be told apart from a
  frame that is not JSON-RPC at all. A distinct, non-fatal rejection class is
  needed.
* The frame's `id` is needed for the reply, and the failed decode does not
  produce one. A second, lenient decode of `jsonrpc`, `id` and `method` only
  would supply it.
* `Failure.Emit` is documented and used for notifications, and the writer's
  `emit` validates the body with `limits.message` (the strict, era-less check).
  Whether that check admits an error response on a legacy session is unverified.
* `frame()` is shared with the client direction and with HTTP/SSE. The change
  must be scoped to inbound requests on a server connection.

| ID | Condition | Proposed outcome | Test |
| :--- | :--- | :--- | :--- |
| S5a | inbound request with an `id` and `params` that is a string, number or boolean | reply `-32600 Invalid Request` (JSON-RPC 2.0 section 4.2: `params` must be structured); keep the connection; do not deliver the frame to the SDK | `TestMalformedParamsKeepTheConnection` |
| S5b | inbound request with an `id` and `params` that is an array | reply `-32602 Invalid params` (structured, but MCP params are objects); keep the connection | `TestMalformedParamsKeepTheConnection` |
| S5c | inbound frame with no `id` (a notification) and malformed `params` | drop it; keep the connection; reply nothing | `TestMalformedNotificationParamsAreDropped` |
| S5d | a frame whose `id` cannot be recovered (not JSON, truncated) | unchanged: the connection ends | existing behaviour, pinned by a characterization test |
| S5e | every other rejection class (mixed request and response, era and revision violations, limits) | unchanged: the connection ends | existing contract tests stay green |
| S5f | client-direction reader and HTTP/SSE reader | unchanged | existing contract tests stay green |
| S5g | the reply passes the writer's `limits.message` check on a legacy session | open: verify before code; if it does not, the reply is emitted through a path that does not need it | decided by the feasibility probe in the plan |

Note for the owner's design review, 2026-12-19 (the move changes nothing in
the rows above): the ruling's option text answers every such request with
`-32602 Invalid params`, while the proposed S5a answers a string, number or
boolean `params` with `-32600 Invalid Request`. The design review settles which
code S5a uses; until then S5a stays open with the other design rows.

## Consequences

* Good, because, once built, one malformed request costs only its own reply
  and the session continues, as JSON-RPC 2.0 intends.
* Good, because moving the row lets 0019 close without a transport-core change.
* Bad, because the change is in the shared frame reader, which serves the
  stdio, command and HTTP/SSE paths and the client direction; S5e and S5f must
  hold, and the reply path (S5g) is unverified.
* Neutral, because 0024 row V35 keeps this work paused until the hub lifts the
  pause for it; the pause now names this record (dated note in 0024).

## More Information

* Plan:
  [0026-PLAN-answer-malformed-params-without-ending-the-session.md](0026-PLAN-answer-malformed-params-without-ending-the-session.md).
* Origin: 0019's row S5 (ruled 2026-12-10), its 2026-12-10 amendment and its
  S5 design, struck there on 2026-12-19 with a pointer here. The IDs S5 and
  S5a to S5g are kept so that 0019's history, 0024 V35 and this record name the
  same rows.
* Pause: 0024 row V35 lists "0019 Phase 4 (S5)" among the work that stays
  paused; a dated note there points to this record.
