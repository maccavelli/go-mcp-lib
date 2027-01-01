---
status: accepted
date: 2026-12-31
decision-makers: repository owner
consulted: "this repository at 0d57bb1 (main, the v0.3.0 candidate; v0.3.0's release under 0029 Phase 5 in progress); go-sdk v1.9.1 at the pin; Go 1.27.5 standard library; mcp-server-magictools 0057-MADR-tool-call-learning-intelligence.md row D38 and its internal/intelligence/self_correct.go at its HEAD; the S4 re-ground of mcp-server-magictools 0053-MADR-move-the-magictools-runtime-onto-go-mcp-lib.md (finding C2); owner ruling of 2026-12-31; record pass 2: the MCP schema.ts of revisions 2024-11-05, 2025-03-26, 2025-06-18 and 2025-11-25 in the upstream specification repository (web, for WC2) and the owner's rulings of 2026-12-31 on WC1, WC2, WC14, WC30 and WC31; record pass 3: the record review of 2026-12-31 (gaps 1 to 8 and its plant fixes), this repository at fa4734e, go-sdk v1.9.1's jsonrpc.DecodeMessage probed in a scratch module, and the owner's rulings of 2026-12-31 on gaps 1, 2 and 6 and on the review's proposals"
informed: "mcp-server-magictools (0057 D38 and 0053 S4 adopt the accessor in their own change; its 0053 row R30 and gate G8 pin v0.4.0); 0029-PLAN-optimise-owned-validation-passes.md (keeps v0.3.1, row WC30); 0030-MADR-define-a-canonical-server-identity-and-peer-endpoint-schema.md and 0031-MADR-call-peer-server-tools-directly-through-go-mcp-lib.md and their PLANs (their release moves from v0.4.0 to v0.5.0, row WC30)"
---

# Add a public accessor for the JSON-RPC error code of a peer's error, released after v0.3.0

## Amendment 2026-12-31: record pass 4, WC39 ruled

The owner ruled row WC39 on 2026-12-31, verbatim: "(0,false), no change (Recommended)". An id-less 4xx error body and a
non-200 answer dropped by a modern HTTP `Probe` put no code in a chain, and `WireCode` returns `(0, false)`. No
production change. No row is open, and this record is `accepted`. Record pass 3's statements that WC39 is `open`
and the record `proposed` are history.

## Amendment 2026-12-31: record pass 3, the record review's gaps

A record review found eight gaps and five plant defects. The owner ruled on 2026-12-31, verbatim:

* Gap 1 (a relayed stand-in leaves the process): "Strip on the way out (Recommended)". Row WC38.
* Gap 2 (`Connect` loses the peer's `-32020`, `-32021` and `-32022`): "Keep the peer's error as Cause (Recommended)".
  Row WC17, amended.
* Gap 6 (a reply with no `code` member decodes as `0`): "(0,false) for absent or 0 (Recommended)". Rows WC4
  (amended) and WC42.
* Gaps 3, 4, 5, 7 and 8 and the plant fixes: "Adopt, bring any doubt back". Rows WC15, WC16 and WC26 (amended),
  WC40, WC41 and WC43, and the PLAN's plants.

Each ruling is a row below; every cited line was re-read at `fa4734e` and go-sdk `v1.9.1` (the "Record pass 3
grounding" table). Two rulings change production code, so the "no chain changes" boundary of this record is narrowed
to two named changes: the server strips a stand-in from the error it sends (WC38, `mcp/capabilities.go` and
`mcp/dispatch.go`), and the client's era keeps a peer's error reply as the cause of the rejection it derives from it
(WC17, `internal/transporthandle/era.go` and `policy.go`). No exported declaration changes.

The code contradicted part of two proposals. The go-sdk decoder accepts a reply only when it carries a valid `id`
(`internal/jsonrpc2/messages.go:223-226`), so an id-less JSON-RPC error body, such as the library's own `413` before
the body is read (`http_server.go:140`), never puts a code in a chain; and a modern HTTP `Probe` drops a non-200
answer's body (`http_client.go:107-109`). Those cases are row WC39, `open` with three options, so this record is
`proposed` until it is ruled. The expectation relayed with the gap 6 ruling, that a malformed `code` surfaces as
`ErrProtocol`, does not hold either: go-sdk's decode failure ends a `transport.IO` session and fails one HTTP call with an unclassified error
(WC42); `WireCode` reports `(0, false)` on every carrier, as ruled.

### Record pass 3 grounding (at `fa4734e`, go-sdk `v1.9.1`)

| Fact | Evidence |
| :--- | :--- |
| `requestFailure` keeps the original error as the cause in every branch; `Interruption` wraps the synthesised reply as its own cause, so a relayed interruption's chain still holds the `-32603` stand-in and its `interruptionMark` | `mcp/fulfillment.go:147-170`; `internal/transporthandle/rawresult.go:292-298` |
| `wireError` forwards an explicit `*jsonrpc.Error` found in the chain: with data, as a new error carrying its code and `Data`; without, unchanged, and go-sdk keeps its code (`toWireError`); a bare `*jsonrpc.Error` a handler returns leaves as it is | `mcp/capabilities.go:145-159`; `mcp/dispatch.go:191-206`; go-sdk `internal/jsonrpc2/messages.go:140-157` |
| A tool handler's error becomes an `isError` result unless its chain holds `ErrProtocol` or `ErrStateOversized`; a prompt, resource or completion handler's error goes through `wireError` | `mcp/tools.go:129-140`; `mcp/errors.go:137-139` |
| The era reads only the code of a peer's `server/discover` error: `-32020` and `-32021` become a code-less `rejection`, `-32022` a code-less version failure; `permitInitializeLocked` returns that rejection to the fallback `initialize` | `internal/transporthandle/era.go:323-345`, `:352-384`, `:408-418`, `:477-492`; `policy.go:155` |
| go-sdk's `Connect` drops the `server/discover` error and returns only the fallback `initialize` error | go-sdk `mcp/client.go:328-380`, `:393-396` |
| `Connect` wraps the era's version failure with go-sdk's error (`ErrProtocol`) or classifies the rest as `ErrTransport` | `mcp/client.go:235-254` |
| A reply's `code` decodes into `int64` with no presence check: absent, `null` and `0` all give `0`; a fraction, an exponent, a string and an out-of-range integer fail the whole message. Probed with `jsonrpc.DecodeMessage` in a scratch module (output: `absent: code 0`, `zero: code 0`, `null-code: code 0`, `fraction: decode error`, `exponent: decode error`, `string: decode error`, `oversized: decode error`) | go-sdk `internal/jsonrpc2/wire.go:64-72`, `messages.go:188-236` |
| A response with a `null` or absent `id` does not decode (`invalid request`; probed as `id-null` and `id-absent`) | go-sdk `internal/jsonrpc2/messages.go:223-226`, `:32-51` |
| A decode failure on `transport.IO` ends the read loop: every pending call retires with `ErrConnClosing`, which go-sdk's `call` turns into `ErrConnectionClosed`. On HTTP it fails that call alone, or the connection when the call cannot fail independently | go-sdk `mcp/transport.go:819-822`, `:861-880`; `internal/jsonrpc2/conn.go:543-580`; `mcp/transport.go:316-320`; `mcp/streamable.go:2735-2738`, `:2900-2903`, `:2458-2464` |
| go-sdk's `checkResponse` answers 429, 500, 502, 503 and 504 with `ErrRejected` alone, before the body is read; another non-2xx status joins the body's JSON-RPC error only when the body decodes as a response | go-sdk `mcp/streamable.go:2816-2848`, `:3054-3062` |
| The library's HTTP client hands go-sdk a 5xx body only when it is an error reply whose `id` matches the request's; any other 5xx becomes `rejectedByTransport`. A non-probe 4xx goes to go-sdk unchanged | `internal/transporthandle/http_client.go:477-505` |
| The library's HTTP server writes the request's `id` in a rejection once the envelope is read (`-32020`, `-32022`, `-32602` missing `_meta`, `-32601` for a modern `initialize`, `-32600` at `era_http.go:107`, `:150`, `:152`) and none before it (`-32700` at `era_http.go:100`, `http_server.go:143`, `:159`; `-32600` at `era_http.go:104`, `:162`, and the `413` at `http_server.go:140`) | `internal/transporthandle/era_http.go:78-176`; `http_server.go:127-176` |
| go-sdk's `call` checks the caller's context before the reply's error: a call whose context ended before that check returns `ctx.Err()` alone, even when the peer's error had arrived (`Await` also prefers `ctx.Done()`) | go-sdk `mcp/transport.go:305-346`; `internal/jsonrpc2/conn.go:434-447` |
| `requestFailure` checks the caller's context first and joins it with the original error (`operationError`), so a context that ends after go-sdk returned the peer's error keeps the peer's code under `ErrCancelled` | `mcp/fulfillment.go:147-150`; `mcp/errors.go:127-132` |
| On `-32020`, go-sdk's `CallTool` re-lists tools and retries once when the tool's header annotations changed, returning the retry's outcome; otherwise it returns the first error | go-sdk `mcp/client.go:1236-1267`, `:1286-1299` |
| A legacy `Probe` classifies go-sdk's ping error through `requestFailure`; a modern `Probe` returns the peer's `*jsonrpc.Error` from the private probe (stream) or from the decoded body of a 200 answer (HTTP), under `operationError`; a non-200 HTTP answer is a code-less error | `mcp/client.go:410-422`; `internal/transporthandle/probe.go:79-107`; `http_client.go:85-131` |
| go-sdk's client does not intercept `-32042`; `ParseURLElicitationRequiredError` reads it from the chain | go-sdk `mcp/shared.go:428-431`, `:443-490` |

## Amendment 2026-12-31: record pass 2, the owner's rulings

The owner ruled the five open rows on 2026-12-31, verbatim:

* WC1: "func WireCode(err) (int64, bool) (Recommended)".
* WC2: "All standard + MCP codes".
* WC14: "Skip locally made ones (Recommended)".
* WC30: "v0.4.0 per precedent (Recommended)".
* WC31: "One timed preflight (Recommended)".

Each is recorded below as a decided row with its outcome, its test and, in the PLAN, its plant. WC30 supersedes the
version label of the earlier ruling on magictools 0053 S4 finding C2 ("accessor in v0.3.1"): the accessor ships in
`v0.4.0`. `0030-MADR-define-a-canonical-server-identity-and-peer-endpoint-schema.md`,
`0031-MADR-call-peer-server-tools-directly-through-go-mcp-lib.md` and their PLANs move from `v0.4.0` to `v0.5.0` in
dated release notes; `0029-PLAN-optimise-owned-validation-passes.md` keeps `v0.3.1`. WC2 adds nine named constants
(the "Named codes" table under the state table) and rows WC36 and WC37. WC14 fixes the stand-in rule and the
inventory test that guards it. No row is open, so the record is `accepted`.

## Context and Problem Statement

mcp-server-magictools classifies a failed tool call by its JSON-RPC code: `0057-MADR-tool-call-learning-intelligence.md`
row D38 files a `-32602` (invalid params) as `SCHEMA_MISMATCH`, through go-sdk's `*jsonrpc.Error` and `errors.As`
(magictools `internal/intelligence/self_correct.go:182-185`). Its runtime is moving onto go-mcp-lib
(`0053-MADR-move-the-magictools-runtime-onto-go-mcp-lib.md`, stage S4), and after that move it may not import go-sdk.

go-mcp-lib's `mcp` package carries go-sdk's `*jsonrpc.Error` inside its error chains (grounding below), but exports no
way to read the code. The S4 re-ground (finding C2) put this to the owner, who ruled on 2026-12-31, verbatim: "Ship
v0.3.0, accessor in v0.3.1 (Recommended)". `v0.3.0` is being released as it stands under
`0029-PLAN-fix-stream-large-frame-throughput-and-bounded-session-close.md` Phase 5; this record adds nothing to it.

This record decides the accessor's shape, what it reports for every chain and origin the review asked about, the
tests and plants that pin it, and the release that carries it.

### Grounding facts (at `0d57bb1`, go-sdk `v1.9.1`, Go 1.27.5)

**Where a code enters a chain.**

| Fact | Evidence |
| :--- | :--- |
| `TypedError` holds `Kind`, `Cause` and `Msg`; `Unwrap` returns `Cause`; its `As` method answers only a `**TypedError` target and returns false for any other, so `errors.As` goes on through `Unwrap` | `mcp/errors.go:70-119` (`:105`, `:113-119`) |
| The missing-capability refusal is a `TypedError` (`ErrProtocol`) whose cause is `&jsonrpc.Error{Code: -32021, Data: …}` | `mcp/capabilities.go:122-133`; `CodeMissingCapabilities` at `internal/transporthandle/era.go:25` |
| FA35's `wireError` keeps an explicit `*jsonrpc.Error` found in the chain; otherwise it joins a new `*jsonrpc.Error` with `-32602` (protocol and request-state failures) or `-32603` (anything else) in front of the typed error; `serverFault` joins `-32603` | `mcp/capabilities.go:141-166` |
| A `tools/call` that fails the `CallToolRequest` schema joins `-32602` "Invalid params"; a list method whose capability is not declared returns a bare `-32601` "Method not found" | `mcp/dispatch.go:241-257` |
| The unknown-tool error is a bare `*jsonrpc.Error` (`-32602`); `sdkUnknownTool` matches go-sdk's own unknown-tool answer by code and message | `mcp/dispatch.go:320-330` |
| `ResourceError` is a `TypedError` whose cause joins `&jsonrpc.Error{Code: -32602, Data: {"uri": …}}` with a private marker | `mcp/resource_error.go:24-33`; reply built at `:38-57` |
| A modern-only server answers a legacy `initialize` with a bare `-32022` "Unsupported protocol version", in a go-sdk middleware registered beside `liveReceiving` | `mcp/server.go:148-167`, `:299-307` |
| The receiving middleware turns a handler panic into a bare `-32603`, and maps every other failure through `wireError` after the user middleware chain has returned | `mcp/dispatch.go:101-110`, `:191-206` |

**What a client sees.**

| Fact | Evidence |
| :--- | :--- |
| go-sdk's client `call` wraps a peer's error reply with `%w` ("The "%w"s in this function expose jsonrpc.Error as part of the API") | go-sdk `mcp/transport.go:305-348` (`:306`, `:345`) |
| go-sdk removes `-32004` (`ErrConnClosing`) from every call error, a peer's own `-32004` included (`WireError.Is` compares codes), and returns `ErrConnectionClosed` instead | go-sdk `mcp/transport.go:316-320`, `:350-369`; `internal/jsonrpc2/wire.go:89-95` |
| A call whose own context ended returns `ctx.Err()`, with no wire error | go-sdk `mcp/transport.go:321-343` |
| go-mcp-lib classifies every client request failure in `requestFailure`, which keeps the original error as the cause in every branch | `mcp/fulfillment.go:139-170`; callers `mcp/client.go:412`, `:562`, `:590`, `:646`, `:667`, `mcp/operations.go:75`, `:99`, `:322`, `mcp/fulfillment.go:112`, `mcp/listen_failure.go:41` |
| A failed `Connect` wraps go-sdk's error as the cause of a `TypedError` (`ErrTransport`, or `ErrProtocol` joined with the era's version failure) | `mcp/client.go:235-254` |
| A legacy `Probe` classifies a peer's ping failure with the default kind `ErrTransport` | `mcp/client.go:410-413` |
| A 5xx whose body is a JSON-RPC error for this request is delivered to go-sdk as an ordinary reply | `internal/transporthandle/http_client.go:477-493` |
| A non-probe 4xx response goes to go-sdk, whose check joins the body's JSON-RPC error, when there is one, in front of `ErrRejected` (`-32005`) | `internal/transporthandle/http_client.go:502-505`; go-sdk `mcp/streamable.go:2825-2833` |

**Stand-ins: wire-shaped errors made locally for a failure that never reached the peer.**

| Stand-in | Code | Marker today | Evidence |
| :--- | :--- | :--- | :--- |
| The HTTP client's reply for a response stream cut before its response (FA38a) | `-32603` | private `interruptionMark` in `data.interrupted` | `internal/transporthandle/rawresult.go:232-257`, `:289-298`; `stream.go:328-331` |
| The HTTP client's reply for a request whose own context ended mid-stream (FA38d) | `-32603` | private `interruptionMark` in `data.cancelled` | `rawresult.go:259-268`, `:300-312`; `stream.go:318-327` |
| `rejectedByTransport`: an HTTP 5xx with no reply, a cut JSON body, an outbound message over the frame limit | `-32005` | the package variable's identity | `rawresult.go:178-187`; `http_client.go:495-500`, `:531-536` |
| The unanswered `server/discover` probe's local answer | `-32603` | none (message only) | `internal/transporthandle/probe.go:132-146` |
| go-sdk's `ErrRejected` (transport rejection, HTTP 4xx, closed stream) | `-32005` | go-sdk's unexported sentinel; `go-sdk/jsonrpc` exports only the type alias and five code constants | go-sdk `internal/jsonrpc2/wire.go:41-48`; `mcp/streamable.go:2023`, `:2085`, `:2825-2833`; `jsonrpc/jsonrpc.go:11-58` |

An outbound reply over the limit is replaced with `-32603` by the *sending* side (`stream.go:518`;
`http_server.go:474`, `:489`, `:597`), so on the receiving side it is a genuine peer reply, not a stand-in.

**Consumer and API facts.**

| Fact | Evidence |
| :--- | :--- |
| magictools classifies `errors.As(err, &rpcErr) && rpcErr.Code == jsonrpc.CodeInvalidParams` as `SCHEMA_MISMATCH`, typed errors before any message | magictools `internal/intelligence/self_correct.go:162-194` |
| `TestOwnedPublicAPI` fails on any exported declaration not in its registry, and walks the public types so that only an allowed go-sdk subset is reachable | `mcp/api_external_test.go:19-94` |
| `go-sdk/jsonrpc.Error` is a type alias of go-sdk's internal `jsonrpc2.WireError` (`Code int64`, `Message string`, `Data json.RawMessage`) | go-sdk `jsonrpc/jsonrpc.go:20-21`; `internal/jsonrpc2/wire.go:64-72` |
| `CHANGELOG.md`: "versions follow Semantic Versioning. Before 1.0, a minor version may change public API; pin exact versions" | `CHANGELOG.md:3-6` |
| The repository's precedent for an additive export: "A new exported declaration, so the release is minor" | `0032-MADR-move-the-go-sdk-pin-to-1-9-1.md` rows U21 and U31 |
| `v0.3.1` is already the planned label of `0029-PLAN-optimise-owned-validation-passes.md`, "a patch with no exported API change"; 0030 and 0031 hold `v0.4.0` | that PLAN, lines 13-20 and 362; `0030-MADR-…` and `0031-MADR-…` line 11 |
| A preflight receipt and the vulnerability evidence are each bound to one commit and expire after 3,600 s | `tools/cicd-profile.json:653`, `:687`; 0029 PLAN, "Phase 5, steps 1 and 2" (`make preflight` took 3,641 s wall) |
| Next record number | `python3 scripts/check_records.py --next` printed `0037` |

## Decision Drivers

* The owner's ruling of 2026-12-31 (rows WC1 and WC30): an accessor, after `v0.3.0`.
* Additive only: no existing exported declaration ~~or behaviour~~ changes; every existing test passes unchanged.
  Record pass 3: two behaviours change by the owner's rulings, a stand-in no longer leaves the process (WC38) and a
  failed `Connect` keeps the peer's refusal in its chain (WC17); an existing test that pins the old behaviour stops
  the phase for the owner.
* No go-sdk type reachable from the new name (magictools may not import go-sdk; `TestOwnedPublicAPI`'s audit).
* Minimal surface, stdlib style: the smallest API that answers magictools D38; no peer text exposed.
* Never classify by message (the rule of magictools 0053 R24, widened in its S4): the accessor reads no `Message` ~~or
  `Data`~~ to decide anything, and no `Data` beyond WC14's process-private marker (WC26, record pass 2).
* Every decided row pinned by a test seen to fail on a plant; tests decide by events, never by elapsed time.
* Local first: this macOS machine per pass; the native Linux host and the native Windows laptop once, before the push;
  never WSL.

## Considered Options

* **W-A.** `func WireCode(err error) (code int64, ok bool)` in package `mcp`.
* **W-B.** An owned exported struct `type WireError struct{ Code int64 }`, found with `errors.As`.
* **W-C.** A method `func (e *TypedError) WireCode() (int64, bool)`.
* **W-D.** An exported alias `type WireError = jsonrpc.Error` in package `mcp`.

## Decision Outcome

~~Proposed:~~ Chosen option (owner, 2026-12-31, row WC1): "W-A", because it is one pure function over any chain,
reaches a bare `*jsonrpc.Error` as well as one under a `TypedError`, adds one declaration (WC2's nine constants are a
separate ruling), and exposes no go-sdk type. W-B needs every site that returns a bare
`*jsonrpc.Error` (`dispatch.go:257`, `:321-323`; `server.go:164`) rewrapped, or a second adaptor type. W-C misses bare
errors and leaves the caller to choose among nested `TypedError`s. W-D exposes go-sdk's type through `mcp`, which the
public-API audit and magictools' no-go-sdk rule forbid.

~~This record is `proposed`: rows WC1, WC2, WC14, WC30 and WC31 are open.~~ Record pass 2 (2026-12-31): all five
are ruled (the amendment above); no row is open, and the record is `accepted`. The accessor ships with nine named
codes (WC2), skips locally made stand-ins (WC14), and is released as `v0.4.0` (WC30) under one timed preflight (WC31).

Record pass 3 (2026-12-31): the review's gaps are ruled and recorded (rows WC4, WC15 to WC17, WC26 and WC29 amended;
WC38 and WC40 to WC43 added). ~~Row WC39 is `open`, so the record is `proposed` again until the owner rules it.~~

Record pass 4 (2026-12-31): WC39 is ruled "(0,false), no change (Recommended)". No row is open, and the record is `accepted`.

### State table

Status `decided` rows name the pinning test (PLAN Phases 1 and 2); ~~`open` rows list options, recommended first,
each with its cost~~ a row ruled in record pass 2 quotes the ruling and keeps its struck options. Record pass 3: a row
ruled or amended in this pass quotes its ruling and marks the added text "record pass 3"; the one row then `open`, WC39 (ruled in record pass 4),
lists its options, recommended first, each with its cost.

#### The API

| Row | Input or state | Status | Outcome | Test |
| :--- | :--- | :--- | :--- | :--- |
| WC1 | The API shape | ~~**open**~~ decided 2026-12-31 | Owner: "func WireCode(err) (int64, bool) (Recommended)". W-A: `func WireCode(err error) (code int64, ok bool)` in package `mcp`. It walks the chain as `errors.As` does (WC8 to WC13) and returns the first code found after WC14's skip; it exposes no go-sdk type and no message or data (WC3, WC25). ~~(a) **Recommended:** W-A, `func WireCode(err error) (code int64, ok bool)`. Cost: one exported function. (b) W-B, an owned `WireError` struct found with `errors.As`. Cost: a new type, a change to `TypedError.As`, and every bare-`*jsonrpc.Error` site rewrapped. (c) W-C, a method on `TypedError`. Cost: bare errors are missed; nested `TypedError`s are the caller's problem~~ | `TestWireCodeChain` (every leg); `TestOwnedPublicAPI` (plant PW11) |
| WC2 | Named constants for the codes | ~~**open**~~ decided 2026-12-31 | Owner: "All standard + MCP codes". Nine untyped integer constants in package `mcp`, one per code that JSON-RPC 2.0 defines as standard or that an MCP schema revision the library supports defines: the five standard codes and MCP's `-32020`, `-32021`, `-32022` and `-32042` (the "Named codes" table below, with names and sources). Each is registered in `TestOwnedPublicAPI` and appears in the API diff (WC27). Codes outside that set stay out (WC37). ~~(a) **Recommended:** none. The doc comment lists the codes the library itself sends (`-32601`, `-32602`, `-32603`, `-32021`, `-32022`) and the caller compares integers. Cost: each consumer names its own constant (magictools D38 needs one). (b) Five untyped constants in `mcp` for those codes (`CodeMethodNotFound`, `CodeInvalidParams`, `CodeInternalError`, `CodeMissingClientCapability`, `CodeUnsupportedProtocolVersion`). Cost: five more exported declarations and API-diff hunks, and names frozen by the tag. (c) Every JSON-RPC standard code (`-32700`, `-32600` to `-32603`) and MCP's `-32020` to `-32022`. Cost: eight declarations, some the library never sends~~ | `TestWireCodeConstants` (legs `schema-value`, `sdk-value`, `internal-value`; plant PW15); `TestOwnedPublicAPI` (plant PW16) |
| WC3 | Message and data | decided | Not exposed: the code only. Peer text stays out of the API (the sanitised public message is `TypedError.Error()`'s), and data, when a consumer needs it, is a later additive record | WC27's API diff (one function, no struct) |
| WC4 | A peer's code `0` ~~(a valid JSON-RPC integer)~~, and a reply whose `code` member is absent or `null` (record pass 3) | decided, amended 2026-12-31 (record pass 3) | ~~`(0, true)`; `ok`, not the code, says whether one was found~~ Owner: "(0,false) for absent or 0 (Recommended)". `(0, false)`: code `0` is treated as no code. go-sdk decodes an absent or `null` member as `0` with no presence check (record pass 3 grounding), so a real `0` cannot be told from a missing one, and JSON-RPC 2.0 defines no code `0`. The walk goes on past a `0` node, as past a typed-nil one (WC12), so a later non-zero code in the chain is reported | `TestWireCodeChain` leg `zero-code` (a chain holding only code `0`, `(0, false)`; a `0` node in front of `-32602`, `-32602`); `TestWireCodeFromPeer` legs `code-absent`, `code-null` (raw `transport.IO` frames, `(0, false)`); plant PW20 |

#### The chain

| Row | Input or state | Status | Outcome | Test |
| :--- | :--- | :--- | :--- | :--- |
| WC5 | `nil` | decided | `(0, false)`, no panic | `TestWireCodeNil` |
| WC6 | No JSON-RPC error in the chain (`errors.New`, a `TypedError` with no code, `context.Canceled`, `ErrConnectionClosed`) | decided | `(0, false)` | `TestWireCodeAbsent` |
| WC7 | A bare `*jsonrpc.Error` (the unknown-tool error) | decided | Its code | `TestWireCodeChain` leg `bare` |
| WC8 | Under a `TypedError` (whose `As` declines other targets) | decided | Reached through `Unwrap`; its code | `TestWireCodeChain` leg `typed` |
| WC9 | Under `errors.Join`, and under nested `TypedError`s (FA35's `typed(kind, msg, errors.Join(code, typed(…)))`, `ResourceError`'s join with its marker) | decided | Reached; its code | `TestWireCodeChain` legs `join`, `nested-typed`, `resource-error` |
| WC10 | Wrapped by `fmt.Errorf` with one `%w`, and with several | decided | Reached; its code | `TestWireCodeChain` legs `wrapf`, `wrapf-multi` |
| WC11 | Two or more codes in one chain | decided | The first in `errors.As`'s order (depth first, pre-order), after WC14's skip. FA35 puts its derived code in front, so the code reported is the one `wireError` would send | `TestWireCodeChain` leg `first-of-two` |
| WC12 | A typed-nil `*jsonrpc.Error` in the chain | decided | That node counts as no code; the walk goes on; no panic | `TestWireCodeChain` leg `typed-nil` |
| WC13 | An error type whose `As` method fills a `*jsonrpc.Error` target | decided | Honoured, as `errors.As` honours it | `TestWireCodeChain` leg `as-method` |

#### Origin

| Row | Input or state | Status | Outcome | Test |
| :--- | :--- | :--- | :--- | :--- |
| WC14 | A local stand-in (the stand-in table) versus a reply the peer sent | ~~**open**~~ decided 2026-12-31 | Owner: "Skip locally made ones (Recommended)". `WireCode` reports only codes that crossed, or will cross, the wire: it skips each stand-in and walks on, so a chain holding only stand-ins gives `(0, false)`. Recognition is by identity or a private marker, never by message (WC26): the `-32603` reply for a cut HTTP response stream and for a request whose own context ended mid-stream (their private `interruptionMark`); the `-32005` `rejectedByTransport` value (its identity); the `-32603` probe-timeout reply, which gains the same kind of private marker in `probe.go`; and go-sdk's `ErrRejected`, recognised by its code `-32005`, because go-sdk exports no handle to its unexported sentinel and its own `WireError.Is` compares codes, so a peer's own `-32005` is not reported either. An internal predicate in `internal/transporthandle` holds the rule. `TestWireCodeStandInInventory` parses the non-test Go files of `mcp/` and `internal/transporthandle/` with `go/parser` and fails, naming file and line, on any construction of a wire-shaped error not in its reviewed list. The forms at `0d57bb1` are three: a `jsonrpc.Error` composite literal (e.g. `probe.go:142`, `rawresult.go:181`, `dispatch.go:322`), a map literal with a `"code"` key (`rawresult.go:227`, `:248`; `era_http.go:79`), and an `rpcRejection` literal (`era_http.go:100-162`, `http_server.go:140-159`). Each reviewed entry is marked either a stand-in (skipped by the predicate) or a reply sent to the peer, so a new unmarked stand-in fails before it ships; a further form found by the PLAN's Phase 0 inventory joins the test before Phase 1. ~~(a) **Recommended:** report only codes that crossed, or will cross, the wire: skip each stand-in and go on walking. Recognise them by identity or a private marker, never by message (WC26): the two `interruptionMark` replies, the `rejectedByTransport` value, the probe-timeout reply (given the same kind of private marker in `probe.go`), and go-sdk's `ErrRejected` by its code `-32005`, which go-sdk uses only as a local signal, so a peer's own `-32005` is not reported. A source-inventory test fails when a new `jsonrpc.Error` literal appears in `internal/transporthandle` outside the reviewed list. Cost: an internal predicate, one marker in `probe.go`, the inventory test, and every future stand-in must be marked. (b) Report any code in the chain; the doc comment tells callers to test `ErrTransport`, `ErrCancelled` and `ErrResourceLimit` first. Cost: a cut HTTP stream reads as the peer's `-32603` to a caller that skips the check, and the contract exposes library internals. (c) Any code, but `(0, false)` whenever the kind is `ErrTransport`, `ErrCancelled` or `ErrResourceLimit`. Cost: drops real peer replies that carry those kinds by default (a peer's `server/discover` refusal under `Connect`'s `ErrTransport`, `client.go:245`; a legacy `Probe`'s ping refusal, `:412`)~~ | `TestWireCodeStandIns` (one leg per stand-in, each `(0, false)`; leg `peer-own-32005`, `(0, false)`; a 4xx leg where the peer's code precedes `ErrRejected` reports the peer's code; plant PW8) and `TestWireCodeStandInInventory` (plants PW14, PW14b; record pass 3: PW14c, the `rpcRejection` form). Record pass 3: PW8 also fails WC16's `http-429-reply`, `http-5xx-null-id` and `http-5xx-other-id`, and PW2 is re-run in Phase 2 so leg `peer-own-32005` is seen to fail |
| WC15 | A peer's error reply, client side, on every carrier (`InMemoryTransport`, `transport.IO`, modern HTTP, legacy HTTP) | decided, amended 2026-12-31 (record pass 3) | The peer's code, for each code the library's server sends: `-32602` (a `tools/call` failing the request schema, an unknown tool, `ResourceError`), `-32601` (a list method without its capability), `-32021` (a missing client capability), `-32603` (a panicking prompt handler; a reply the peer replaced because it was over the limit), across `CallTool`, `GetPrompt`, `ReadResource`, a list method and `Subscribe`. Record pass 3 (owner: "Adopt, bring any doubt back"; review gaps 5 and 8): each HTTP rejection the library's server writes with the request's `id` is reported with its code: `-32020` (a missing or mismatched `MCP-Protocol-Version`, `Mcp-Method` or `Mcp-Name` header), `-32022` (an unsupported `MCP-Protocol-Version`), `-32602` (a modern request without its `_meta` protocol version), `-32601` (a modern `initialize`, answered `404`) and `-32600` (an envelope the server read but rejected, `era_http.go:150`, `:152`); the rejections written before the `id` is read are WC39's. A `-32020` on `CallTool` goes through go-sdk's one retry (`client.go:1261-1265`): when the re-listed tool's header annotations are unchanged, go-sdk returns the first reply and its `-32020` is reported; when they changed, go-sdk retries and returns the retry's outcome, whose code is reported. A peer's `-32042` (URL elicitation required) is reported, and go-sdk's `ParseURLElicitationRequiredError` still reads the same chain | `TestWireCodeFromPeer` (carrier by code matrix; record pass 3 legs `http-reject-header-mismatch`, `http-reject-unsupported-version`, `http-reject-missing-meta`, `http-reject-modern-initialize`, `http-reject-invalid-request`, `header-mismatch-no-retry`, `header-mismatch-retry`, `url-elicitation-required`; plant PW23) |
| WC16 | A peer's reply delivered with an HTTP error status | decided, amended 2026-12-31 (record pass 3) | A 5xx whose body is the JSON-RPC reply to this request (its `id` matches): the peer's code (`http_client.go:477-493`). A 4xx with a JSON-RPC body that carries the request's `id`: the peer's code, which go-sdk places before `ErrRejected`. Record pass 3 (owner: "Adopt, bring any doubt back"; review gap 3): a `429` (and a `502`, `503` or `504` that reaches go-sdk) is answered by go-sdk's `checkResponse` with `ErrRejected` before its body is read (`streamable.go:2822-2826`), so `(0, false)` whatever the body holds; a 5xx whose body is an error reply with a `null` or another request's `id` becomes `rejectedByTransport` (`http_client.go:495-500`), a stand-in, so `(0, false)`. An id-less 4xx body is WC39's | `TestWireCodeFromPeer` legs `http-5xx-reply`, `http-4xx-reply`, `http-429-reply`, `http-5xx-null-id`, `http-5xx-other-id` (plants PW7, PW8) |
| WC17 | `Connect` refused by the peer | decided, amended 2026-12-31 (record pass 3) | The peer's code: `-32021` for a refused `server/discover`, `-32022` for a modern-only server's answer to a legacy `initialize`. Record pass 3 (owner: "Keep the peer's error as Cause (Recommended)"; review gap 2): the premise failed at `fa4734e`, because the era reduces a `server/discover` refusal to a code-less rejection and go-sdk's `Connect` returns only the fallback `initialize` error (record pass 3 grounding). Production change, in scope: every rejection the era derives from a peer's error object keeps that object, decoded as a `*jsonrpc.Error` with its code, message and data, as the `Cause` of its `transporthandle.Error` (`-32020` and `-32021` at `era.go:377-380`; each `-32022` version failure at `:341`, `:356`, `:370`, `:376`; the post-retry failure at `:393` when a peer's reply caused it), on the stream and HTTP probe paths alike (`classifyRawErrorLocked` serves both). A rejection from a local event (the probe bound, the version narrowing, a transport failure, an HTTP status the era reads no body for) keeps none and reports `(0, false)`. The public message is unchanged: `transporthandle.Error.Error()` prints only its own message. A server that relays such a `Connect` failure now forwards the peer's code, as it forwards a relayed call's (WC21, WC38) | `TestWireCodeFromPeer` legs `connect-discover-refused` (`-32021`), `connect-header-mismatch` (`-32020`), `connect-discover-unsupported-version` (`-32022`, no mutual revision), `connect-unsupported-version` (legacy `initialize`), `connect-local-rejection` (a client narrowed to the modern revision whose probe goes unanswered, so the era fails with no peer error: `(0, false)`), each on `transport.IO` and modern HTTP; plant PW19 |
| WC18 | `ListenFailure.Err` (0032 U21) | decided | The peer's code | `TestWireCodeListenFailure` |
| WC19 | A peer's `-32004` | out of scope | go-sdk removes every `-32004` from a call error before go-mcp-lib sees it (`transport.go:316-320`); `WireCode` reports what reaches it, so `(0, false)`. Nothing of this library's to pin | — |
| WC20 | A call ended by the caller's own context on a stream carrier | decided | `(0, false)`: go-sdk returns `ctx.Err()`, with no wire error. The HTTP cancelled stand-in is WC14's. Record pass 3: this also holds when the peer's error had arrived but go-sdk saw the ended context first (WC40) | `TestWireCodeAbsent` leg `stream-cancelled` (record pass 3: plant PW2 re-run in Phase 2 against it) |
| WC21 | Server side: the error a user middleware receives from `next`, or a handler returns, when the library or go-sdk composed a code (unknown tool, missing capability, `Method not found`, `ResourceError`, go-sdk's invalid params) | decided | That code, equal to the code the client receives | `TestWireCodeServerSide` (one leg per code; the client's code recorded beside it) |
| WC22 | Server side: an error with no code yet (a plain handler error, a `TypedError` of kind `ErrProtocol`) | decided | `(0, false)`. FA35 chooses `-32602` or `-32603` after the user middleware returns (`dispatch.go:191-206`); `WireCode` reports codes carried, it does not predict that mapping | `TestWireCodeServerSide` leg `derived` |
| WC23 | Server side: the `-32022` of a modern-only `initialize` | out of scope | Composed in a separate go-sdk middleware (`server.go:148-167`, `:307`), not in the user chain; the client side is WC17 | — |

#### Cross-cutting

| Row | Input or state | Status | Outcome | Test |
| :--- | :--- | :--- | :--- | :--- |
| WC24 | Concurrency | decided | A pure function: no state, no lock, safe from any goroutine on a shared error | `TestWireCodeConcurrent` (`-race -count=50`, `GOMAXPROCS=2`) |
| WC25 | No go-sdk type reachable | decided | ~~The new name is registered~~ The new names (`WireCode` and WC2's nine constants, record pass 2) are registered in `TestOwnedPublicAPI`; ~~its~~ the function's signature names only `error`, `int64` and `bool`, and the constants are untyped integer constants | `TestOwnedPublicAPI` |
| WC26 | No decision by message | decided | The accessor never reads `Message` ~~or `Data`~~ to decide, so a peer reply whose message matches a stand-in's text is still reported. Record pass 2 (WC14): the one read of `Data` is WC14's comparison with the process-private random `interruptionMark` (`rawresult.go:232-240`) and the probe reply's marker of the same kind, values a peer cannot reproduce; no other `Data` content decides anything. Record pass 3 (owner: "Adopt, bring any doubt back"; review plant fixes): recognition compares the marker's value, never the presence of its key, so a peer reply whose data carries `interrupted` or `cancelled` with another value is still reported | `TestWireCodeFromPeer` legs `peer-message-like-probe-timeout`, `peer-message-like-interruption`, `peer-data-like-interruption` (record pass 3: a peer's `-32603` whose data is `{"interrupted": <another 32-digit hex value>}`, reported); plants PW9, PW9b, PW9c |
| WC27 | API compatibility against `v0.3.0` | decided | Additive: `go doc -all` of `codec`, `mcp`, `protocol` and `transport` between `v0.3.0` and the candidate shows exactly WC1's and WC2's additions ~~(one hunk under WC1 (a) and WC2 (a))~~ (record pass 2: `WireCode` and the nine constants with their doc comments, every added line belonging to one of those ten declarations; the hunk count is recorded, not predicted) and nothing else: no removed or changed line | PLAN Phase 3's diff; plant PX1 |
| WC28 | Dependencies | decided | None added: `go.mod` and `go.sum` of both modules unchanged from `v0.3.0` | G9 |
| WC29 | Consumer contract | decided, amended 2026-12-31 (record pass 3) | `internal/contracttest/consumers/magictools_test.go` gains D38's shape: a peer's `-32602` is classified through `WireCode` with no go-sdk import, and a `-32603` is not. Record pass 3 (review gap 4, WC40): the classifier checks the error's kind before its code, as WC43's doc comment says, so a call cancelled after the peer's `-32602` arrived is filed as cancelled, not as a schema mismatch | `TestConsumerMagicToolsWireCode` (record pass 3 leg `cancelled-first`) |
| WC30 | The release version | ~~**open**~~ decided 2026-12-31 | Owner: "v0.4.0 per precedent (Recommended)". The release is `v0.4.0`: a new exported declaration is a minor bump (`0032-MADR-move-the-go-sdk-pin-to-1-9-1.md` U21 and U31). `0030-MADR-define-a-canonical-server-identity-and-peer-endpoint-schema.md` and `0031-MADR-call-peer-server-tools-directly-through-go-mcp-lib.md`, which held `v0.4.0`, move to `v0.5.0` in dated release notes in those records and their PLANs and in their `docs/README.md` rows (this record pass). `0029-PLAN-optimise-owned-validation-passes.md` keeps `v0.3.1`. Cross-repository pointer only: mcp-server-magictools `0053-MADR-move-the-magictools-runtime-onto-go-mcp-lib.md` row R30 and gate G8 pin `v0.4.0`. ~~(a) **Recommended:** `v0.3.1`, as ruled. `0029-PLAN-optimise-owned-validation-passes.md`, which holds `v0.3.1` for a patch with no API change, moves to `v0.3.2` in a dated note; `CHANGELOG.md` says this patch adds one export, which its pre-1.0 rule allows. Cost: departs from 0032 U31's precedent ("A new exported declaration, so the release is minor"), and `go get -u=patch` brings in new API. (b) `v0.4.0`, following 0032 U31; 0030 and 0031, which hold `v0.4.0`, move to `v0.5.0` in dated notes. Cost: changes the ruling's version label and two accepted records' release. (c) One `v0.3.1` shared with the optimise PLAN. Cost: that PLAN's "no exported API change" criterion (its R44) no longer holds, and the accessor waits for its phases~~ | PLAN Phase 4: the tag, `CHANGELOG.md` heading (`[0.4.0]`) and proxy check name `v0.4.0` |
| WC31 | How the release is certified, given the one-hour, one-commit receipt | ~~**open**~~ decided 2026-12-31 | Owner: "One timed preflight (Recommended)". One three-host `make preflight` at the final commit C, which already holds every record edit; the Linux repeat-race of WC24 before it, on the same Go tree; `make vuln-evidence` right after; the pushes inside the hour. The release results land in the next docs commit, one commit after the tag. ~~(a) **Recommended:** one timed `make preflight` (the full three-host run) at the final commit C, which already holds every record edit; the Linux repeat-race of WC24 before it, on the same Go tree; `make vuln-evidence` right after; the pushes inside the hour; the release's Execution Record entry lands in the next docs commit. Cost: that entry trails the tag by one commit. (b) 0029's pattern: a full host run, its record committed, then a second timed `make preflight` and `make vuln-evidence` at that records commit. Cost: a second three-host run of about an hour. (c) As (a), with the results written into the annotated tag's message instead of a later commit. Cost: the evidence lives outside the tree's records~~ | PLAN Phase 4 |
| WC32 | The release steps | decided | As 0029 Phase 5: `make verify-receipt` fed the `main` and tag ref lines in one file; the disclosure guard over the outgoing commits; the owner's per-turn word for the tag, the `main` push and the tag push; `verify` green on C with its macOS jobs run; the tag peels to C on `origin`; the version resolves on the public proxy with no `Retracted` field and `@latest` names it | PLAN Phase 4 |
| WC33 | `CHANGELOG.md` | decided | A dated section for the ruled version (`[0.4.0]`, WC30), linking this record, stating the added declaration(s) (`WireCode` and WC2's nine constants) and that no existing declaration changes, with one `### Added` entry naming the rows. Record pass 3: also a `### Changed` entry for WC17 and a `### Fixed` entry for WC38, the two behaviour changes | PLAN Phase 3, read back in full |
| WC34 | Hosts | decided | A pass gates on this macOS machine; the native Linux host and the native Windows laptop run once, in the pre-push run; no WSL | PLAN Phase 4 |
| WC35 | magictools' adoption | out of scope | magictools' own change under its 0053 S4 and 0057 D38 replaces `*jsonrpc.Error` with `mcp.WireCode` | — |
| WC36 | A code-bearing error definition in the vendored schema with no named constant (a later schema revision adds a code) | decided 2026-12-31 (record pass 2, from WC2) | Caught before release: `TestWireCodeConstants` reads every error definition of `schema/inputs/2026-07-28/schema.json` whose `code` is a `const` and fails, naming the definition, when no constant of the "Named codes" table carries that code | `TestWireCodeConstants` leg `schema-complete` (plant PW17, record pass 3: a code-bearing definition added to a copy of the schema) |
| WC37 | Codes that are neither JSON-RPC 2.0 standard codes nor defined by a supported MCP revision: go-sdk's `-32001` (`ErrUnknown`), `-32004` (`ErrConnClosing`) and `-32005` (`ErrRejected`) | out of scope (record pass 2, from WC2) | No constants. They lie in JSON-RPC 2.0's `-32000` to `-32099` range, reserved for implementation-defined server errors; go-sdk calls `-32001` and `-32004` "not part of the json specification, but compliant extensions specific to this implementation" and `-32005` a transport signal (go-sdk `internal/jsonrpc2/wire.go:28-48`); no MCP `schema.ts` of 2024-11-05, 2025-03-26, 2025-06-18 or 2025-11-25, nor the vendored 2026-07-28 schema, defines them. go-sdk removes `-32004` before go-mcp-lib sees it (WC19), and `-32005` is a stand-in (WC14). go-sdk's deprecated `CodeResourceNotFound` variable equals `-32602` (SEP-2164; go-sdk `mcp/shared.go:434-441`), so it needs no constant of its own | — |

#### Record pass 3

| Row | Input or state | Status | Outcome | Test |
| :--- | :--- | :--- | :--- | :--- |
| WC38 | Server side: a handler's or middleware's error whose chain holds a stand-in (WC14's list: the two `interruptionMark` replies, `rejectedByTransport`, the probe-timeout reply, go-sdk's `ErrRejected`), such as a prompt, resource or completion handler relaying a child call's interruption | decided 2026-12-31 (record pass 3) | Owner: "Strip on the way out (Recommended)". The server never sends a stand-in. When the `*jsonrpc.Error` that `wireError` would forward (the first in the chain, `capabilities.go:146`) is a stand-in, it sends a fresh `-32603` with the typed error's public message and no `Data`; a bare stand-in that reaches the pass-through at `dispatch.go:192-196` becomes a fresh `-32603` "Internal error" with no `Data`. Recognition is WC14's internal predicate, so a peer's genuine reply in the chain is forwarded as today (WC21). Production change, in scope: `mcp/capabilities.go` (`wireError`) and `mcp/dispatch.go` (the bare pass-through). A tool handler's error is already an `isError` result, except for an `ErrProtocol` or `ErrStateOversized` chain, which reaches `wireError` and is covered | `TestWireCodeServerSide` legs `relayed-stand-in` (a prompt handler returns the error of an upstream call whose modern HTTP SSE stream was cut: the client gets `-32603`, and its data holds no mark), `relayed-rejected-by-transport` (an upstream 5xx with no body: `-32603`, not `-32005`), `relayed-stand-in-bare` (the handler returns the extracted `*jsonrpc.Error`: `-32603`, no data), `relayed-peer-reply` (an upstream peer's `-32602` with data: forwarded unchanged); plant PW18 |
| WC39 | A JSON-RPC error body that never enters a chain: an id-less 4xx body (the library server's `-32700` at `era_http.go:100`, `http_server.go:143`, `:159`; `-32600` at `era_http.go:104`, `:162`; the `413` `-32600` at `http_server.go:140`), and a non-200 answer to a modern HTTP `Probe` (`http_client.go:107-109`) | decided 2026-12-31 (record pass 4) | Owner: "(0,false), no change (Recommended)". `(0, false)` for each: an id-less error body (the library server's `413` `-32600`, every `-32700`, the id-less `-32600`s) and a non-200 body that `httpDiscover` drops never put a code in a chain, and `WireCode` reports what reaches it (as WC19). No production change. The doc comment says an HTTP rejection written before the request was read carries no code (WC43). Cost accepted: an oversized request cannot be told apart from other failures by code; its kind still says so. ~~The review proposed `-32600` for the id-less `413`; the code contradicts it. go-sdk decodes a response only with a valid `id` (`messages.go:223-226`; probed `id-null` and `id-absent`: `invalid request`), so `checkResponse` joins no code (`streamable.go:2829-2834`, `:2845-2846`), and `httpDiscover` returns `transport: probe answered HTTP <status>` without reading the body's error. (a) **Recommended:** `(0, false)` for each. The code never reaches a chain and `WireCode` reports what reaches it (as WC19); the doc comment says an HTTP rejection written before the request was read carries no code. Legs `http-413-no-id`, `http-400-parse-error` and `probe-modern-http-refused` pin `(0, false)`. Cost: a caller cannot tell an oversized request from other failures by code and reads the kind instead; no production change. (b) The library's HTTP client recovers the code: a non-2xx JSON-RPC error body with a `null` or absent `id` is handed to go-sdk with the request's `id`, as the 5xx path does at `http_client.go:477-493`, and `httpDiscover` decodes a non-200 body's error. Cost: a third production change, in `http_client.go`; binding an id-less reply to the request rests on the HTTP exchange, not the body; WC16's `http-5xx-null-id` leg changes with it. (c) Only the library's own `Probe` is changed: `httpDiscover` decodes the JSON-RPC error of a non-200 answer (the library's server writes the probe's `id` in its `-32020` and `-32022` rejections), and the id-less 4xx bodies stay `(0, false)` as in (a). Cost: one production change in `http_client.go`, and `Probe` and a call then differ on the same id-less answer~~ | `TestWireCodeFromPeer` legs `http-413-no-id`, `http-400-parse-error`, `probe-modern-http-refused`, each `(0, false)`; plants PW26, PW27 |
| WC40 | A call whose own context ends after the peer's error reply arrived | decided 2026-12-31 (record pass 3) | Owner: "Adopt, bring any doubt back" (review gap 4). When the context ends after go-sdk returned the peer's error, `requestFailure` answers `ErrCancelled` joined with that error (`fulfillment.go:149-150`, `errors.go:127-132`), and `WireCode` reports the peer's code; callers check the kind first (WC43). When go-sdk sees the ended context before it reads the reply's error (`transport.go:321-343`; `Await` at `conn.go:434-438`), it returns `ctx.Err()` alone and the result is WC20's `(0, false)`. The review's citation (`transport.go:310-314`) is the success case: a result that arrived is returned despite a later cancel | `TestWireCodeFromPeer` leg `cancelled-after-reply` (an in-package client sending middleware, as `admit_once_test.go:54` adds one, cancels the caller's context after `next` returns the peer's `-32602`: `errors.Is(err, ErrCancelled)` and `-32602`); plant PW21 |
| WC41 | `Probe` refused by the peer | decided 2026-12-31 (record pass 3) | Owner: "Adopt, bring any doubt back" (review gap 7). A legacy `Probe`'s ping refusal (`client.go:410-413`, through `requestFailure`) and a modern `Probe`'s `server/discover` refusal on a stream carrier (`probe.go:99-101`) or in a 200 HTTP answer (`http_client.go:117-126`), both under `operationError` (`client.go:420-421`), report the peer's code. A non-200 HTTP answer is WC39's | `TestWireCodeFromPeer` legs `probe-legacy-refused`, `probe-modern-refused` (`transport.IO`), `probe-modern-refused-http` (a 200 error reply); plant PW22 |
| WC42 | A peer reply whose `code` is not a JSON integer within `int64`: a fraction, an exponent, a string, an out-of-range integer | decided 2026-12-31 (record pass 3) | Owner: "(0,false) for absent or 0 (Recommended)", which leaves a malformed code a decode failure. go-sdk fails the whole message (record pass 3 grounding), so no code enters any chain and `WireCode` reports `(0, false)` on every carrier. The failure's kind is the carrier's and this record does not change it: on `transport.IO` the session's read loop ends and pending calls fail as a closed connection; on HTTP the one call fails with go-sdk's decode error, or the connection when the call cannot fail independently. The expectation relayed with the ruling was `ErrProtocol`; the code does not give it, and a change of kind would be a separate record | `TestWireCodeFromPeer` legs `code-fraction`, `code-exponent`, `code-string`, `code-oversized` (raw `transport.IO` frames) and `code-fraction-http` (a modern HTTP JSON body), each `(0, false)`, the returned kind recorded in the Execution Record; plant PW25 |
| WC43 | `WireCode`'s doc comment | decided 2026-12-31 (record pass 3) | Owner: "Adopt, bring any doubt back" (review gaps 4 and 8). The doc comment states that a caller checks the error's kind (`ErrCancelled`, `ErrTransport`, `ErrResourceLimit`) before the code, because a cancelled call or a failed `Connect` may still carry a peer's code (WC17, WC40); and that the walk follows `errors.As`, so a cyclic chain never terminates, as with `errors.As`. Record pass 4 (WC39): and that an HTTP rejection written before the request was read carries no code | `TestWireCodeDoc` (reads the doc comment with `go/doc` and requires ~~both~~ all three statements); plant PW24 |

#### Named codes (row WC2)

Untyped integer constants in package `mcp`. The names follow go-sdk's exported constants, so a consumer's migration
from `jsonrpc.CodeInvalidParams` is a package rename, except `-32021`, which takes the vendored schema's singular
definition name (`MissingRequiredClientCapabilityError`, against go-sdk's plural
`CodeMissingRequiredClientCapabilities`). Each doc comment names its source definition. The library's supported
revisions are go-sdk's list, 2026-07-28 down to 2024-11-05 (go-sdk `mcp/shared.go:51-65`, used at
`internal/transporthandle/era.go:84`, `:99` and `mcp/server.go:140`).

| Constant | Code | Defined by | Evidence |
| :--- | :--- | :--- | :--- |
| `CodeParseError` | `-32700` | JSON-RPC 2.0, section 5.1; MCP `ParseError` | `schema/inputs/2026-07-28/schema.json:2313-2317`; `PARSE_ERROR` in every earlier `schema.ts`; go-sdk `jsonrpc/jsonrpc.go:49` |
| `CodeInvalidRequest` | `-32600` | JSON-RPC 2.0, section 5.1; MCP `InvalidRequestError` | `schema.json:1407-1411`; `INVALID_REQUEST`; go-sdk `jsonrpc/jsonrpc.go:51` |
| `CodeMethodNotFound` | `-32601` | JSON-RPC 2.0, section 5.1; MCP `MethodNotFoundError` | `schema.json:2068-2072`; `METHOD_NOT_FOUND`; go-sdk `jsonrpc/jsonrpc.go:53` |
| `CodeInvalidParams` | `-32602` | JSON-RPC 2.0, section 5.1; MCP `InvalidParamsError` | `schema.json:1385-1389`; `INVALID_PARAMS`; go-sdk `jsonrpc/jsonrpc.go:55` |
| `CodeInternalError` | `-32603` | JSON-RPC 2.0, section 5.1; MCP `InternalError` | `schema.json:1363-1367`; `INTERNAL_ERROR`; go-sdk `jsonrpc/jsonrpc.go:57` |
| `CodeHeaderMismatch` | `-32020` | MCP 2026-07-28 `HeaderMismatchError` | `schema.json:1133-1144`; `internal/transporthandle/era.go:22-23`; go-sdk `mcp/shared.go:419-421` |
| `CodeMissingRequiredClientCapability` | `-32021` | MCP 2026-07-28 `MissingRequiredClientCapabilityError` | `schema.json:2090-2101`; `era.go:24-25`; go-sdk `mcp/shared.go:422-424` |
| `CodeUnsupportedProtocolVersion` | `-32022` | MCP 2026-07-28 `UnsupportedProtocolVersionError` | `schema.json:3813-3824`; `era.go:26-27`; go-sdk `mcp/shared.go:425-427` |
| `CodeURLElicitationRequired` | `-32042` | MCP 2025-11-25 `URLElicitationRequiredError` (`URL_ELICITATION_REQUIRED`, tagged `@internal` in `schema.ts`; absent from the vendored 2026-07-28 schema) | 2025-11-25 `schema.ts` in the upstream specification repository; go-sdk `mcp/shared.go:428-431` and `docs/client.md:445-446`; a client with an elicitation handler advertises URL elicitation (`mcp/fulfillment.go:22-23`), so a peer may send it |

The 2024-11-05, 2025-03-26 and 2025-06-18 `schema.ts` export only the five standard codes; 2025-11-25 adds
`-32042`; the vendored 2026-07-28 schema adds `-32020` to `-32022` and does not carry `-32042`. `schema.json` above
is the vendored `schema/inputs/2026-07-28/schema.json`; `protocol/schema.json` holds the same standard-code lines.

## Consequences

* Good, because magictools can classify by code without importing go-sdk, closing 0053 S4's finding C2.
* Good, because the contract is one pure function over the existing chains; ~~no chain changes shape~~ (WC8 to
  WC13). Record pass 3: one chain changes, a failed `Connect`'s, which now holds the peer's refusal (WC17).
* Bad, because an oversized request, answered `413` before its body is read, cannot be told apart by code; its
  kind still says so (WC39, record pass 4; cost accepted).
* Good, because a stand-in no longer leaves the process in a server's reply (WC38), so the rule at
  `rawresult.go:232-235` holds for relayed errors too.
* Bad, because the record now carries two production changes (WC17, WC38) beside the accessor, each with its own
  plant, and a server relaying a failed `Connect` forwards the peer's code where it sent `-32603` before.
* Bad, because code `0` is indistinguishable from an absent code and is never reported (WC4), and a malformed code
  still ends a `transport.IO` session (WC42).
* ~~Neutral, because the ruled version label conflicts with both the optimise PLAN's `v0.3.1` and 0032 U31's precedent
  (WC30); either way one other record's release label moves.~~
* Neutral, because 0030 and 0031 move from `v0.4.0` to `v0.5.0` (WC30, record pass 2); the optimise PLAN keeps
  `v0.3.1`.
* Good, because consumers compare against named codes (WC2) instead of integers or go-sdk's constants.
* Bad, because nine constant names are frozen by the tag, and `CodeURLElicitationRequired` names a code that only the
  2025-11-25 revision defines (WC2's table).
* Bad, ~~under WC14 (a),~~ because every future locally made wire-shaped error must carry a marker, guarded by the
  inventory test (WC14).
* Bad, because a peer's own `-32005` is not reported: go-sdk's `ErrRejected` can only be recognised by that code
  (WC14).
* Bad, because a code is not the whole story: the same `-32602` covers a schema failure, an unknown tool and an
  unknown resource, and `WireCode` does not tell them apart (WC3).

## Confirmation

Every decided row's test exists, fails on its plant in a scratch clone (PLAN plants), and passes at the candidate;
the `go doc -all` diff against `v0.3.0` shows exactly WC27's hunks; the three-host `make preflight` and the Linux
repeat-race pass at the certified commit; the ruled tag (`v0.4.0`) resolves on the public proxy.

## Pros and Cons of the Options

### W-A: `func WireCode(err error) (code int64, ok bool)`

* Good, because it reaches bare and wrapped errors alike, in `errors.As`'s order.
* Good, because it is one declaration with stdlib-style `(value, ok)`.
* Bad, because it is a function to remember rather than a type `errors.As` finds.

### W-B: owned `WireError` struct with `errors.As`

* Good, because `errors.As` is the idiom Go callers reach for.
* Bad, because a bare go-sdk error has no `As` method to produce it, so every site that returns one changes.
* Bad, because it is a type whose fields become API.

### W-C: `TypedError.WireCode()`

* Good, because it sits on the library's own error type.
* Bad, because the server-side unknown-tool and `Method not found` errors are not `TypedError`s.
* Bad, because a chain may hold several `TypedError`s.

### W-D: alias of go-sdk's `jsonrpc.Error`

* Good, because it needs no code.
* Bad, because it makes go-sdk's type part of `mcp`'s API, which `TestOwnedPublicAPI`'s audit and magictools' rule
  forbid, and exposes the peer's message and data.

## More Information

* Implementation plan: [0037-PLAN-add-a-json-rpc-error-code-accessor.md](0037-PLAN-add-a-json-rpc-error-code-accessor.md).
* Related records: [0032-MADR-move-the-go-sdk-pin-to-1-9-1.md](0032-MADR-move-the-go-sdk-pin-to-1-9-1.md) (U21, U31:
  the additive-export precedent and `ListenFailure`);
  [0029-MADR-fix-stream-large-frame-throughput-and-bounded-session-close.md](0029-MADR-fix-stream-large-frame-throughput-and-bounded-session-close.md)
  (the `v0.3.0` release steps this record's release follows; FA38's stand-ins);
  [0036-MADR-add-stdio-streams-initialized-hook-and-notify-tools-changed.md](0036-MADR-add-stdio-streams-initialized-hook-and-notify-tools-changed.md)
  (the last additive API record).
* Consumer records: mcp-server-magictools `0057-MADR-tool-call-learning-intelligence.md` (D38) and
  `0053-MADR-move-the-magictools-runtime-onto-go-mcp-lib.md` (S4, finding C2).
