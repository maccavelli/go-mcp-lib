---
status: proposed
date: 2026-12-10
decision-makers: repository owner
consulted: "this repository at 2773211 and at the v0.1.0 tag; the live logs of the mcp-server-magictools gateway of 2026-12-10; a scratch copy of both trees (nothing written to either)"
informed: "consumers of go-mcp-lib: mcp-server-duckduckgo, and any gateway that health-checks a sub-server with ping"
---

# Accept a legacy ping whose params are absent or null

## Context and Problem Statement

A gateway (`mcp-server-magictools`) health-checks each sub-server with a
`ping` every ten seconds. For the sub-server `mcp-server-duckduckgo`, built on
go-mcp-lib `v0.1.0`, every one of those pings fails in 2 to 6 ms with
`mcp: protocol error: canonical request rejected`. Three consecutive failures
make the gateway restart the healthy sub-server, which then fails the next
three pings. The sub-server answered tool calls normally throughout. The
gateway-side half of this (a restart loop that never backed off) is recorded in
that repository, in its record 0040.

The cause is in this library, and it is reproducible without the gateway.
Pinned at `2773211` (the same code is in `v0.1.0`, where the line numbers are
two higher):

* `checkIngress` (`mcp/dispatch.go:216-222`) calls `middlewareRequest` and
  turns any error into `canonical request rejected`, code `-32602`.
* `middlewareRequest` (`mcp/middleware_bridge.go:41-89`) has no case for
  `ping`; it reaches the `default` branch, which binds the request's params as
  the opaque `p.JSONValue` through `ownedMiddlewareRequest`.
* `ownedMiddlewareRequest` (`mcp/middleware_bridge.go:16-22`) encodes
  `source.GetParams()` and decodes it as the owned type. A `ping` that sends no
  `params`, or `"params": null`, has no value to bind, and the decode fails.
  This is the inferred mechanism; the observed behaviour below does not depend
  on it.

Observed on a server built from `2773211` and from the `v0.1.0` tag, over a
newline-framed stdio pipe, after a legacy `initialize` at `2025-06-18`:

| Request | `v0.1.0` and `2773211` |
| :--- | :--- |
| `{"method":"ping"}` (no `params`) | `-32602 canonical request rejected` |
| `"params":null` | `-32602 canonical request rejected` |
| `"params":{}` | `{}` (success) |
| `"params":{"_meta":{"progressToken":"t"}}` | `{}` (success) |
| `"params":"x"` and `"params":[1]` | the connection is terminated (EOF) |

The 1.6.1 and 1.8.0 SDK clients both send a `ping` with no `params` for
`Ping(ctx, nil)` (the 1.8.0 frame was captured on the wire; the 1.6.1 outcome
is the gateway's live failure), so the common case of a ping is the one the
library refuses. A `ping` is an ordinary legacy-era request; the 2026-07-28
revision removes it, so this concerns legacy-negotiated sessions only.

*Amendment 2026-12-10 (owner asked for S5 to be scoped in and for the
schema question):*

* The upstream schemas for revisions `2025-06-18` and `2025-03-26` both define
  `PingRequest` with `required: ["method"]` and `params` of `type: object`.
  So an absent `params` **must** be accepted, and `params`, when present, must
  be an object. `"params": null` is not an object: accepting it (S2) is a
  tolerance for lenient peers, not a protocol requirement.
* The library's schema input is the single upstream file
  `schema/inputs/2026-07-28/schema.json`, which has no `Ping` definition
  because that revision removes `ping`. The generated `protocol` package
  therefore has no ping type, which is why `ping` binds as `p.JSONValue`.
  Legacy-revision schemas are not vendored. I did not read the generator to
  confirm it is single-revision; the generated headers and the single input
  directory point that way.
* The termination in the last row of the table above is not specific to
  `ping`. `internal/transporthandle/era.go:207-213` (`check`) decodes every
  inbound frame into the `envelope` of `internal/transporthandle/policy.go:70-77`,
  whose `Params` is `map[string]json.RawMessage`. A string or an array does
  not decode into it, the frame is rejected as `invalid JSON-RPC object`, and
  the connection ends. Reproduced on `2773211` for `ping`, `tools/list` and an
  unknown method alike.

`recall`, built on the SDK alone, answers the same ping in 1 ms. The difference
is the library's extra ingress validation, which the SDK server does not have.

## Decision Drivers

* A conformant legacy client's ping must be answered. A health check that the
  library itself fails is a defect of the library, not of the client.
* Keep the validation that protects the other methods: this is a ping fix, not
  a loosening of the canonical-request gate.
* No new dependency, no change to the generated `protocol` package.
* Whatever changes is pinned by a test that fails on the old code.

## Considered Options

* Give `ping` its own case in `middlewareRequest`, tolerating absent or null
  params
* Tolerate absent or null params for the whole `default` branch
* Leave the library as it is and have each consumer send `"params": {}`
* Add a standard ping schema to the generated `protocol` package

## Decision Outcome

Chosen option: "Give `ping` its own case in `middlewareRequest`, tolerating
absent or null params", because it fixes exactly the observed defect, leaves the
validation of every other method untouched, and needs no change outside
`mcp/middleware_bridge.go`. The other options either widen the loosening to
methods nobody has reported (option 2), or push a library defect onto every
client, including ones the owner does not control (option 3).

The schema option is rejected for now. The only vendored input is the
`2026-07-28` schema, which has no ping, so a ping schema is either a hand-written
type in a package marked `DO NOT EDIT`, or a second vendored upstream revision
and generator support for it. Either is a larger change than the defect, and the
legacy schema it would encode is `params: {additionalProperties: {}, type:
object}` with an optional `_meta.progressToken`, which validates almost nothing
that the fix does not already accept. Revisit it if the library starts vendoring
legacy-revision schemas for other legacy-only methods; ping would then come
with them.

The state table below is the contract. Rows S1 and S2 are the fix; the others
pin what must not change.

| ID | Condition | Outcome | Test | Plant |
| :--- | :--- | :--- | :--- | :--- |
| S1 | legacy `ping`, `params` absent | decided: answered with `{}` | `TestLegacyPingWithoutParams` | remove the `ping` case |
| S2 | legacy `ping`, `"params": null` | decided: answered with `{}`. **Amended 2026-12-10:** this is a tolerance, not a protocol requirement (the upstream schemas make `params` an object when present); **owner ruling 2026-12-10: accept** | `TestLegacyPingWithNullParams` | remove the `ping` case |
| S3 | legacy `ping`, `"params": {}` | decided: unchanged, answered with `{}` | `TestLegacyPingWithEmptyParams` | none (characterization; passes before and after) |
| S4 | legacy `ping`, `"params": {"_meta": {"progressToken": …}}` | decided: unchanged, answered with `{}` | `TestLegacyPingWithMetaParams` | none (characterization) |
| S5 | ~~legacy `ping`, params that are neither an object nor null (`"x"`, `[1]`)~~ **amended 2026-12-10:** any request, of any method, whose `params` is neither an object nor null (`"x"`, `[1]`) | **owner ruling 2026-12-10: option (b).** Today the connection is terminated, in `v0.1.0` and `2773211` (a library-wide strict wire policy, not a ping defect). Options: (a) keep terminating, and document it; (b) answer a frame that has an `id` with `-32602 Invalid params` and keep the connection, dropping a notification silently. (b) was recommended and chosen: JSON-RPC 2.0 defines the error response for exactly this, and one malformed request should not cost the session. (b) is feasible but is a transport-core design change, not a small edit: see the S5 design below. **Phase 4 step 1 result, 2026-12-10:** the reader can reach `Failure.Emit`; the pieces it lacks are listed below. No transport code is written until the owner approves that design | `TestMalformedParamsKeepTheConnection` (written only once the ruling is made) | none yet |
| S6 | a method other than `ping` with absent params | decided: unchanged (`logging/setLevel` stays `-32600 missing required "params"`; an unknown method stays `-32601`) | `TestAuxiliaryMethodsKeepRejectingAbsentParams` (wire) and `TestMiddlewareRequestAbsentParams` (function; **amended 2026-12-10:** the wire test alone cannot catch a widened tolerance, because the methods that reach the default branch are rejected by an earlier layer when their params are absent) | apply the tolerance to the whole `default` branch (caught by the function test only) |
| S7 | `ping` on a modern-negotiated session | out of scope: the 2026-07-28 revision removes `ping`; behaviour on that path is unchanged | none | none |
| S8 | `ping` before `initialize` completes | out of scope: ordering is enforced by the SDK layer, which this record does not touch | none | none |

### S5 design (proposed 2026-12-10, Phase 4 step 1; every row open until the owner approves it)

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

## Consequences

* Good, because a stock legacy client's health ping succeeds against a server
  built on this library, which ends the restart loop it caused in the gateway.
* Good, because the change is one case and one helper in one file, with the
  generated and protocol packages untouched.
* Bad, because tolerating absent params for `ping` is a deliberate asymmetry
  with the rest of the `default` branch; the helper is named for it and S6 pins
  that it does not spread.
* Bad, because consumers only benefit after a release containing the fix and a
  rebuild against it; tagging and the consumer bump are separate acts that this
  record does not authorise (see the plan's scope).
* Neutral, because S5 is ruled (b) but its feasibility is unchecked. Phase 4
  starts with a read-only check of the stdio read path; if it cannot reply, the
  row reopens before any code. Until S5 is done this record stays `proposed`.
* Bad, because S2 accepts `"params": null`, which the upstream schema does not
  allow. It is the lenient choice; the owner ruled to accept it.
