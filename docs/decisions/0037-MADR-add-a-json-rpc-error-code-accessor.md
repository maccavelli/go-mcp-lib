---
status: proposed
date: 2026-12-31
decision-makers: repository owner
consulted: "this repository at 0d57bb1 (main, the v0.3.0 candidate; v0.3.0's release under 0029 Phase 5 in progress); go-sdk v1.9.1 at the pin; Go 1.27.5 standard library; mcp-server-magictools 0057-MADR-tool-call-learning-intelligence.md row D38 and its internal/intelligence/self_correct.go at its HEAD; the S4 re-ground of mcp-server-magictools 0053-MADR-move-the-magictools-runtime-onto-go-mcp-lib.md (finding C2); owner ruling of 2026-12-31"
informed: "mcp-server-magictools (0057 D38 and 0053 S4 adopt the accessor in their own change); 0029-PLAN-optimise-owned-validation-passes.md (it holds the v0.3.1 label today, row WC30); 0030 and 0031 (they hold v0.4.0, row WC30)"
---

# Add a public accessor for the JSON-RPC error code of a peer's error, released after v0.3.0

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
* Additive only: no existing exported declaration or behaviour changes; every existing test passes unchanged.
* No go-sdk type reachable from the new name (magictools may not import go-sdk; `TestOwnedPublicAPI`'s audit).
* Minimal surface, stdlib style: the smallest API that answers magictools D38; no peer text exposed.
* Never classify by message (the rule of magictools 0053 R24, widened in its S4): the accessor reads no `Message` or
  `Data` to decide anything.
* Every decided row pinned by a test seen to fail on a plant; tests decide by events, never by elapsed time.
* Local first: this macOS machine per pass; the native Linux host and the native Windows laptop once, before the push;
  never WSL.

## Considered Options

* **W-A.** `func WireCode(err error) (code int64, ok bool)` in package `mcp`.
* **W-B.** An owned exported struct `type WireError struct{ Code int64 }`, found with `errors.As`.
* **W-C.** A method `func (e *TypedError) WireCode() (int64, bool)`.
* **W-D.** An exported alias `type WireError = jsonrpc.Error` in package `mcp`.

## Decision Outcome

Proposed: "W-A", because it is one pure function over any chain, reaches a bare `*jsonrpc.Error` as well as one under a
`TypedError`, adds one declaration, and exposes no go-sdk type. W-B needs every site that returns a bare
`*jsonrpc.Error` (`dispatch.go:257`, `:321-323`; `server.go:164`) rewrapped, or a second adaptor type. W-C misses bare
errors and leaves the caller to choose among nested `TypedError`s. W-D exposes go-sdk's type through `mcp`, which the
public-API audit and magictools' no-go-sdk rule forbid.

This record is `proposed`: rows WC1, WC2, WC14, WC30 and WC31 are open.

### State table

Status `decided` rows name the pinning test (PLAN Phases 1 and 2); `open` rows list options, recommended first, each
with its cost.

#### The API

| Row | Input or state | Status | Outcome | Test |
| :--- | :--- | :--- | :--- | :--- |
| WC1 | The API shape | **open** | (a) **Recommended:** W-A, `func WireCode(err error) (code int64, ok bool)`. Cost: one exported function. (b) W-B, an owned `WireError` struct found with `errors.As`. Cost: a new type, a change to `TypedError.As`, and every bare-`*jsonrpc.Error` site rewrapped. (c) W-C, a method on `TypedError`. Cost: bare errors are missed; nested `TypedError`s are the caller's problem | `TestWireCodeChain` (every leg) |
| WC2 | Named constants for the codes | **open** | (a) **Recommended:** none. The doc comment lists the codes the library itself sends (`-32601`, `-32602`, `-32603`, `-32021`, `-32022`) and the caller compares integers. Cost: each consumer names its own constant (magictools D38 needs one). (b) Five untyped constants in `mcp` for those codes (`CodeMethodNotFound`, `CodeInvalidParams`, `CodeInternalError`, `CodeMissingClientCapability`, `CodeUnsupportedProtocolVersion`). Cost: five more exported declarations and API-diff hunks, and names frozen by the tag. (c) Every JSON-RPC standard code (`-32700`, `-32600` to `-32603`) and MCP's `-32020` to `-32022`. Cost: eight declarations, some the library never sends | under (b) or (c): `TestWireCodeConstants` (each constant equals the code the library sends) |
| WC3 | Message and data | decided | Not exposed: the code only. Peer text stays out of the API (the sanitised public message is `TypedError.Error()`'s), and data, when a consumer needs it, is a later additive record | WC27's API diff (one function, no struct) |
| WC4 | A peer's code `0` (a valid JSON-RPC integer) | decided | `(0, true)`; `ok`, not the code, says whether one was found | `TestWireCodeChain` leg `zero-code` |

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
| WC14 | A local stand-in (the stand-in table) versus a reply the peer sent | **open** | (a) **Recommended:** report only codes that crossed, or will cross, the wire: skip each stand-in and go on walking. Recognise them by identity or a private marker, never by message (WC26): the two `interruptionMark` replies, the `rejectedByTransport` value, the probe-timeout reply (given the same kind of private marker in `probe.go`), and go-sdk's `ErrRejected` by its code `-32005`, which go-sdk uses only as a local signal, so a peer's own `-32005` is not reported. A source-inventory test fails when a new `jsonrpc.Error` literal appears in `internal/transporthandle` outside the reviewed list. Cost: an internal predicate, one marker in `probe.go`, the inventory test, and every future stand-in must be marked. (b) Report any code in the chain; the doc comment tells callers to test `ErrTransport`, `ErrCancelled` and `ErrResourceLimit` first. Cost: a cut HTTP stream reads as the peer's `-32603` to a caller that skips the check, and the contract exposes library internals. (c) Any code, but `(0, false)` whenever the kind is `ErrTransport`, `ErrCancelled` or `ErrResourceLimit`. Cost: drops real peer replies that carry those kinds by default (a peer's `server/discover` refusal under `Connect`'s `ErrTransport`, `client.go:245`; a legacy `Probe`'s ping refusal, `:412`) | under (a): `TestWireCodeStandIns` (one leg per stand-in, each `(0, false)`; a 4xx leg where the peer's code precedes `ErrRejected` reports the peer's code) and `TestWireCodeStandInInventory` |
| WC15 | A peer's error reply, client side, on every carrier (`InMemoryTransport`, `transport.IO`, modern HTTP, legacy HTTP) | decided | The peer's code, for each code the library's server sends: `-32602` (a `tools/call` failing the request schema, an unknown tool, `ResourceError`), `-32601` (a list method without its capability), `-32021` (a missing client capability), `-32603` (a panicking prompt handler; a reply the peer replaced because it was over the limit), across `CallTool`, `GetPrompt`, `ReadResource`, a list method and `Subscribe` | `TestWireCodeFromPeer` (carrier by code matrix) |
| WC16 | A peer's reply delivered with an HTTP error status | decided | A 5xx whose body is the JSON-RPC reply: the peer's code (`http_client.go:477-493`). A 4xx with a JSON-RPC body: the peer's code, which go-sdk places before `ErrRejected` | `TestWireCodeFromPeer` legs `http-5xx-reply`, `http-4xx-reply` |
| WC17 | `Connect` refused by the peer | decided | The peer's code: `-32021` for a refused `server/discover`, `-32022` for a modern-only server's answer to a legacy `initialize` | `TestWireCodeFromPeer` legs `connect-discover-refused`, `connect-unsupported-version` |
| WC18 | `ListenFailure.Err` (0032 U21) | decided | The peer's code | `TestWireCodeListenFailure` |
| WC19 | A peer's `-32004` | out of scope | go-sdk removes every `-32004` from a call error before go-mcp-lib sees it (`transport.go:316-320`); `WireCode` reports what reaches it, so `(0, false)`. Nothing of this library's to pin | — |
| WC20 | A call ended by the caller's own context on a stream carrier | decided | `(0, false)`: go-sdk returns `ctx.Err()`, with no wire error. The HTTP cancelled stand-in is WC14's | `TestWireCodeAbsent` leg `stream-cancelled` |
| WC21 | Server side: the error a user middleware receives from `next`, or a handler returns, when the library or go-sdk composed a code (unknown tool, missing capability, `Method not found`, `ResourceError`, go-sdk's invalid params) | decided | That code, equal to the code the client receives | `TestWireCodeServerSide` (one leg per code; the client's code recorded beside it) |
| WC22 | Server side: an error with no code yet (a plain handler error, a `TypedError` of kind `ErrProtocol`) | decided | `(0, false)`. FA35 chooses `-32602` or `-32603` after the user middleware returns (`dispatch.go:191-206`); `WireCode` reports codes carried, it does not predict that mapping | `TestWireCodeServerSide` leg `derived` |
| WC23 | Server side: the `-32022` of a modern-only `initialize` | out of scope | Composed in a separate go-sdk middleware (`server.go:148-167`, `:307`), not in the user chain; the client side is WC17 | — |

#### Cross-cutting

| Row | Input or state | Status | Outcome | Test |
| :--- | :--- | :--- | :--- | :--- |
| WC24 | Concurrency | decided | A pure function: no state, no lock, safe from any goroutine on a shared error | `TestWireCodeConcurrent` (`-race -count=50`, `GOMAXPROCS=2`) |
| WC25 | No go-sdk type reachable | decided | The new name is registered in `TestOwnedPublicAPI`; its signature names only `error`, `int64` and `bool` | `TestOwnedPublicAPI` |
| WC26 | No decision by message | decided | The accessor never reads `Message` or `Data` to decide, so a peer reply whose message matches a stand-in's text is still reported | `TestWireCodeFromPeer` legs `peer-message-like-probe-timeout`, `peer-message-like-interruption` |
| WC27 | API compatibility against `v0.3.0` | decided | Additive: `go doc -all` of `codec`, `mcp`, `protocol` and `transport` between `v0.3.0` and the candidate shows exactly WC1's and WC2's additions (one hunk under WC1 (a) and WC2 (a)) and nothing else | PLAN Phase 3's diff; plant PX1 |
| WC28 | Dependencies | decided | None added: `go.mod` and `go.sum` of both modules unchanged from `v0.3.0` | G9 |
| WC29 | Consumer contract | decided | `internal/contracttest/consumers/magictools_test.go` gains D38's shape: a peer's `-32602` is classified through `WireCode` with no go-sdk import, and a `-32603` is not | `TestConsumerMagicToolsWireCode` |
| WC30 | The release version | **open** | (a) **Recommended:** `v0.3.1`, as ruled. `0029-PLAN-optimise-owned-validation-passes.md`, which holds `v0.3.1` for a patch with no API change, moves to `v0.3.2` in a dated note; `CHANGELOG.md` says this patch adds one export, which its pre-1.0 rule allows. Cost: departs from 0032 U31's precedent ("A new exported declaration, so the release is minor"), and `go get -u=patch` brings in new API. (b) `v0.4.0`, following 0032 U31; 0030 and 0031, which hold `v0.4.0`, move to `v0.5.0` in dated notes. Cost: changes the ruling's version label and two accepted records' release. (c) One `v0.3.1` shared with the optimise PLAN. Cost: that PLAN's "no exported API change" criterion (its R44) no longer holds, and the accessor waits for its phases | PLAN Phase 4: the tag, `CHANGELOG.md` heading and proxy check name the ruled version |
| WC31 | How the release is certified, given the one-hour, one-commit receipt | **open** | (a) **Recommended:** one timed `make preflight` (the full three-host run) at the final commit C, which already holds every record edit; the Linux repeat-race of WC24 before it, on the same Go tree; `make vuln-evidence` right after; the pushes inside the hour; the release's Execution Record entry lands in the next docs commit. Cost: that entry trails the tag by one commit. (b) 0029's pattern: a full host run, its record committed, then a second timed `make preflight` and `make vuln-evidence` at that records commit. Cost: a second three-host run of about an hour. (c) As (a), with the results written into the annotated tag's message instead of a later commit. Cost: the evidence lives outside the tree's records | PLAN Phase 4 |
| WC32 | The release steps | decided | As 0029 Phase 5: `make verify-receipt` fed the `main` and tag ref lines in one file; the disclosure guard over the outgoing commits; the owner's per-turn word for the tag, the `main` push and the tag push; `verify` green on C with its macOS jobs run; the tag peels to C on `origin`; the version resolves on the public proxy with no `Retracted` field and `@latest` names it | PLAN Phase 4 |
| WC33 | `CHANGELOG.md` | decided | A dated section for the ruled version, linking this record, stating the added declaration(s) and that no existing declaration changes, with one `### Added` entry naming the rows | PLAN Phase 3, read back in full |
| WC34 | Hosts | decided | A pass gates on this macOS machine; the native Linux host and the native Windows laptop run once, in the pre-push run; no WSL | PLAN Phase 4 |
| WC35 | magictools' adoption | out of scope | magictools' own change under its 0053 S4 and 0057 D38 replaces `*jsonrpc.Error` with `mcp.WireCode` | — |

## Consequences

* Good, because magictools can classify by code without importing go-sdk, closing 0053 S4's finding C2.
* Good, because the contract is one pure function over the existing chains; no chain changes shape (WC8 to WC13).
* Neutral, because the ruled version label conflicts with both the optimise PLAN's `v0.3.1` and 0032 U31's precedent
  (WC30); either way one other record's release label moves.
* Bad, under WC14 (a), because every future locally made wire-shaped error must carry a marker, guarded by the
  inventory test.
* Bad, because a code is not the whole story: the same `-32602` covers a schema failure, an unknown tool and an
  unknown resource, and `WireCode` does not tell them apart (WC3).

## Confirmation

Every decided row's test exists, fails on its plant in a scratch clone (PLAN plants), and passes at the candidate;
the `go doc -all` diff against `v0.3.0` shows exactly WC27's hunks; the three-host `make preflight` and the Linux
repeat-race pass at the certified commit; the ruled tag resolves on the public proxy.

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
</content>
</invoke>
