# Changelog

All notable changes to this project are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/spec/v2.0.0.html). Before 1.0, a minor
version may change public API; pin exact versions.

The repository holds two modules:

- `github.com/maccavelli/go-mcp-lib` (root, tag `vX.Y.Z`).
- `github.com/maccavelli/go-mcp-lib/cmd/mcpgen`, the maintainer generator. It
  is not tagged.

Until the removal below it also held `github.com/maccavelli/go-mcp-lib/fleet`
(tag `fleet/vX.Y.Z`); its last tag here is `fleet/v0.1.0`.

## [Unreleased]

## [0.3.0] - 2026-12-31

The decision records for this release are
[0029-MADR-fix-stream-large-frame-throughput-and-bounded-session-close.md](docs/decisions/0029-MADR-fix-stream-large-frame-throughput-and-bounded-session-close.md)
(stream framing, bounded close, shutdown and session expiry),
[0032-MADR-move-the-go-sdk-pin-to-1-9-1.md](docs/decisions/0032-MADR-move-the-go-sdk-pin-to-1-9-1.md)
(go-sdk `v1.9.1`),
[0034-MADR-fix-windows-test-defects-before-v0-3-0.md](docs/decisions/0034-MADR-fix-windows-test-defects-before-v0-3-0.md)
(Windows test and script defects),
[0035-MADR-add-a-root-licence.md](docs/decisions/0035-MADR-add-a-root-licence.md)
(the licence) and
[0036-MADR-add-stdio-streams-initialized-hook-and-notify-tools-changed.md](docs/decisions/0036-MADR-add-stdio-streams-initialized-hook-and-notify-tools-changed.md)
(caller-stream stdio, an initialized hook and `NotifyToolsChanged`).
`v0.3.0` adds five exported declarations: `ClientOptions.ListenFailed` and
`ListenFailure` from the go-sdk move, and `transport.StdioStreams`,
`ServerOptions.Initialized` and `Server.NotifyToolsChanged` from record 0036.
The changes of record 0029 add, remove and change no exported declaration of
`v0.2.1`; `go doc` prints `ClientSession.Close` as `Close() error` with a new
doc comment, and its type is unchanged.

### Added

- `LICENSE` (Apache License 2.0) and `NOTICE` at the repository root. Releases
  before this one carry no licence file; use this release or a later one.
- `ClientOptions.ListenFailed` reports, with a `ListenFailure`, a background
  `subscriptions/listen` stream (the list-changed listen `Connect` opens, or a
  `Subscribe` stream) that ended with an error while the session still wanted
  it. `Close` and `Unsubscribe` are not reported.
- `transport.StdioStreams` serves stdio over caller-supplied files, with
  `transport.Stdio`'s ownership and close contract, for a process that has
  moved `os.Stdout` (record 0036, rows ST1 to ST14).
- `ServerOptions.Initialized` runs once per session when the handshake is
  done; on a 2026-07-28 stream connection, before its first request (rows IH1
  to IH10).
- `Server.NotifyToolsChanged` tells clients to re-read the tool list without
  changing it (rows NT0 to NT11).

### Changed

- On Windows, closing a `transport.Stdio` session with a read or write pending
  now reports a clean local close, as on darwin and linux: `Shutdown` returns
  nil instead of `mcp: transport error: connection terminated`.

- go-sdk moves to `v1.9.1`. go-mcp-lib sets none of go-sdk's compatibility
  flags; a consumer may still set one in its own process.
- Pairing: go-sdk `>= v1.9.0` needs go-mcp-lib `>= v0.3.0`. With go-sdk
  `v1.9`, go-mcp-lib `v0.2.1` and older fail every 2026-07-28 `tools/call`,
  `prompts/get` and `resources/read`.
- Code that decodes into go-sdk's `CallToolResult` sees structured-content
  numbers as `json.Number`; go-mcp-lib's own results carry raw JSON and are
  unchanged.
- Error codes: a request before `initialize` on legacy HTTP is answered
  `-32600`; handler failures stay `-32603`; a stream request without the
  2026-07-28 revision before any handshake still ends the connection.
- `Client.Connect` no longer fails when its list-changed `subscriptions/listen`
  fails; set `ClientOptions.ListenFailed` to learn of it.
- On a 2026-07-28 stdio or IO session, a call the client cancels with
  `notifications/cancelled` gets no reply; legacy sessions and HTTP still
  reply.
- A client operation returns a reply that arrived even if its context ended
  before go-sdk checked it.
- `protocol.Annotations` gains go-sdk's priority methods (an explicit `0`
  priority can be sent); `protocol.ResourceContents` keeps empty text on the
  wire.
- `ClientSession.Close()` waits at most 5 s for in-flight work to drain. It
  then aborts the carrier and returns `mcp.ErrCancelled` wrapping
  `context.DeadlineExceeded`, instead of waiting indefinitely; this includes
  `transport.Command` children. A consumer that relied on `Close()` waiting for
  a slow call must wait for that call before closing. The bound covers the
  drain only: once the carrier's own close has started, `Close()` waits for it
  and returns its result as `v0.2.1` did, so an idle close can take longer
  than 5 s (for a `transport.Command` child that ignores stdin EOF, up to two
  `WaitDelay` grace periods plus kill, about 10 s at the default; for a legacy
  HTTP session, up to 5 s of `DELETE`). One `Close()` takes about 15 s at
  worst.
- When that bound ends an HTTP `Close()`, every request still pending in the
  transport is cancelled: each such call returns the session's closed error at
  once, with no cancel notice and no retry.
- A server stops the result passes of a cancelled call at the next pass
  boundary.
- On a legacy session (a negotiated revision before `2026-07-28`), over HTTP
  and stream carriers, a client's requests carry none of
  `io.modelcontextprotocol/protocolVersion`, `clientCapabilities` or
  `clientInfo` in `_meta`, including values the caller set; the caller's other
  `_meta` members are sent as before. A library server on such a session gives
  its handlers the view it gives every legacy client. Modern sessions are
  unchanged.
- A legacy HTTP client session whose server answers 404 to a request of the
  session, a GET stream reopen included, admits no new operation (it fails at
  once with `mcp.ErrTransport` and sends nothing), lets the operations already
  in flight finish with their own outcome, and then fails as expired with the
  first 404's error, sending no `DELETE`. A 404 whose body is a JSON-RPC error
  response stays that call's own error. Modern and stream sessions are
  unchanged.

### Fixed

- A reply finished during `ServerSession.Shutdown`'s 5 s grace window now
  reaches the client instead of being refused, on stream transports and on
  modern and legacy streamable HTTP.
- `ServerSession.Shutdown` and `ClientSession.Close()` return only after the
  SDK connection's error is recorded, so their result no longer depends on
  goroutine order.
- `TestLargeResultsFollowFrame` no longer collides with `go test -timeout`: it
  keeps a 15 s margin, fails at once on a shorter budget and caps
  `GOMAXPROCS`, closing issue #2.
- Maintainers: the repository's tests and preflight scripts are repaired for
  native Windows, and a `Makefile` with CRLF line endings is refused by name.

### Performance

- Stream framing reads and writes in bulk and scans the outbound value cap
  once. Measured with the repository's benchmarks (median of 10 runs on one
  macOS host, before and after): a stream frame round trip went from 13.99 ms
  to 6.25 ms at 1 MiB (21,262,633 B and 303 allocations to 12,086,427 B and
  175) and from 276.1 ms to 125.7 ms at 20 MiB (547,402,880 B and 348
  allocations to 316,656,438 B and 204.5). A `tools/call` returning a 5 MiB
  image, end to end, went from 424.3 ms to 390.7 ms (725,848,455 B and 4,037
  allocations to 597,202,496 B and 3,696.5).

## [0.2.1] - 2026-12-23

The decision record for this release is
[0028-MADR-stop-recomputing-the-validation-cache-key-per-message.md](docs/decisions/0028-MADR-stop-recomputing-the-validation-cache-key-per-message.md).
No exported declaration of `v0.2.0` is added, removed or changed.

### Changed

- The protocol validation cache is keyed per binding, and its key carries a
  digest of the registered schemas kept with the registry, so a lookup no
  longer re-encodes and hashes the 181,976-byte protocol schema. Repeated
  messages reuse a generation-checked memo of each binding's compilation and
  take no adapter lock; a registration since a compile makes the next message
  compile again, and a failed compilation is not kept. Validation error text
  is unchanged. Measured with the repository's benchmarks over the in-memory
  transport (median of 10 runs on one host), a `tools/call` round trip went
  from 6,201,300 B and 4,282 allocations to 549,551 B and 2,859 allocations.

### Fixed

- A resource update sent right after the client received a subscription's
  acknowledgement could be dropped on the server, which had not yet marked the
  subscription ready. With one CPU it was dropped almost every time. The server
  now holds the subscription's send gate while it sends the acknowledgement, so
  such an update waits for the acknowledgement and is then delivered.

## [0.2.0] - 2026-12-21

The decision record for the result helpers, the frame-following codec and the
stdio constructor is
[0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md](docs/decisions/0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md).
No exported declaration of `v0.1.0` is removed or changes signature.

### Added

- `mcp.ImageResult(mimeType, data)` returns a complete tool result holding one
  `image` block. `data` must be canonical standard base64 and non-empty, and
  `mimeType` must parse with `mime.ParseMediaType` and have a media type that
  begins `image/`; the caller's spelling is kept on the block. Each rejection
  returns a nil result and an `mcp.ErrProtocol` error, never
  `mcp.ErrResourceLimit`. The block carries no annotations or `_meta`, and
  `data` is never truncated.
- `mcp.ResourceLinkResult(link, summary)` returns a complete tool result
  holding the `resource_link` block, then one text block. The link's `type` is
  always set to `resource_link`. `uri` must be an absolute URI, `mimeType`, when
  present, must parse and have the `type/subtype` form, and `size`, when
  present, must be an integer; each rejection is a nil result and an
  `mcp.ErrProtocol` error. The link's other members, including unknown ones
  and `_meta`, arrive as given. The summary is always a block, even when empty;
  invalid UTF-8 in it becomes U+FFFD. A summary whose block encodes beyond the
  in-process codec bound (64 MiB) is an `mcp.ErrProtocol` error, and the helper
  never panics. Neither helper sets the result's `_meta`.
- `mcp.ResourceError(uri)` is the error a resource handler returns for an
  unknown, expired, foreign or out-of-range read. The wire error is JSON-RPC
  `-32602` with `data` exactly `{"uri": <uri>}`, and the handler's message is
  kept: an error that wraps it answers `mcp: protocol error: <message>`. Its
  kind is `mcp.ErrProtocol`. The `uri` is not validated, and invalid UTF-8 in
  it becomes U+FFFD. Every other handler error keeps today's wrapping.
- `transport.StdioWithLimits(limits)` is `transport.Stdio` with explicit
  `Limits`, so a stdio server can raise its frame above 4 MiB. A nil `limits`
  selects the defaults, and an invalid value returns the resolution error and
  no handle. The values are read once, at construction. `transport.Stdio()` is
  unchanged and behaves as `StdioWithLimits(nil)`.
- `(*mcp.Server).RedactMeta(keys...)` and `mcp.RedactedMeta(ctx, key)` carry a
  per-call secret in params `_meta` to the handler and to no layer. A
  registered key is removed from every request and notification before
  Observation, the mandatory checks, Authorize, Admission, user middleware and
  the SDK dispatch, and from the handler's params; `RedactedMeta` returns the
  removed value only in a tool, prompt, resource or completion handler, as the
  params would have held it (numbers through `float64`, `<`, `>` and `&`
  escaped, members sorted, whitespace dropped). A key outside the `_meta`
  grammar, under a reserved prefix, or `progressToken` is refused. The
  context holds the value in an unexported struct, so `fmt` of it prints no
  value. The decision record is
  [0025-MADR-add-a-pre-observation-request-hook.md](docs/decisions/0025-MADR-add-a-pre-observation-request-hook.md).

### Removed

- The fleet helper module `github.com/maccavelli/go-mcp-lib/fleet` (`recall`,
  `diagnostics`, `orchestrator`, `stdio`) and its gate wiring. It moved to
  `mcp-server-magictools` as `github.com/maccavelli/mcp-server-magictools/fleet`,
  starting at `fleet/v0.2.0`; import that path from now on. The tag
  `fleet/v0.1.0` stays and still resolves, so a consumer pinned to it keeps
  building, but no later version is published at the old path.

### Changed

- The minimum Go version of every module is now 1.27.5, for the Go security
  advisories of 2026-12-11; the development and CI toolchain is go1.27.5.
- `github.com/yosida95/uritemplate/v3` and `golang.org/x/sys` are now direct
  requirements of the root module, as the code imports them. Their versions
  are unchanged, and no dependency is added.
- In-process encoding and decoding of a message follow the session's
  `FrameBytes`, up to the 64 MiB hard cap, instead of a fixed 4 MiB codec
  bound. This covers tool arguments (client and server), typed `In` and `Out`,
  `JSONResult`, results, request snapshots, progress and cancellation
  notifications, peer `tools/list` results, and the generated owned types. A
  content block over 4 MiB is therefore no longer rejected at construction: a
  value over the sender's frame is built, and then fails when sent, for that
  request only, and the sender's session survives. Construction fails only
  above 64 MiB, with `mcp.ErrProtocol`; `TextResult` and `ErrorResult`, which
  return no error, panic there, and a tool handler's panic is recovered as
  before. With no frame set, the default stays 4 MiB, and `codec.DefaultBounds`
  and `codec.DuplicateNames` keep their 4 MiB limit. Both peers must raise
  `FrameBytes` together: a message over the receiver's frame still ends the
  receiver's session. The `Limits` documentation says so.
- A frame that holds more than 2,097,152 JSON values (every token other than a
  closing bracket or brace, member names included) is refused in both
  directions, at every frame size. Inbound, it is rejected like an over-frame
  frame, before any decode: it ends the connection, as `transport.ErrLimit`
  and `mcp.ErrResourceLimit`. Outbound, it takes the sender's over-frame path:
  a response becomes the transport's `-32603` reply for that request, any other
  message is refused to its caller as `mcp.ErrResourceLimit`, and the sender's
  session survives. A large string, such as base64 content, is one value. At
  the default 4 MiB frame the cap is never reached.
- Error kinds of over-frame messages, at every frame: every outbound message
  the library sends that the transport refuses as over the sender's frame
  (or over the value cap) returns an error for which both
  `errors.Is(err, mcp.ErrResourceLimit)` and `errors.Is(err, transport.ErrLimit)`
  hold, and the session survives. Over-frame tool arguments and an over-frame
  progress notification were `mcp.ErrProtocol` and `mcp.ErrTransport`, and are
  now `mcp.ErrResourceLimit`; so are server progress, client progress, the
  server's elicitation request (was `mcp.ErrToolCall`) and the subscription-end
  notification (was `mcp.ErrTransport`). An over-frame tool or resource-read
  result is not refused to its caller: the client receives the transport's
  `-32603` reply "result exceeds the transport frame limit", and returns it as
  `mcp.ErrToolCall`, as before.
- A notification over a stream or HTTP carrier's limit is refused before the
  strict wire check and before the write, as `transport.ErrLimit` with a known
  outcome. Previously the strict check returned `mcp.ErrWire`, so the
  subscription-end call returned `mcp.ErrTransport`, and an over-limit write
  was treated as outcome-unknown and ended the session.
- `TextResult` and `ErrorResult` document that a block over the 64 MiB bound
  panics when called directly (a tool handler recovers it). `ImageResult` and
  `ResourceLinkResult` return errors instead.

### Fixed

- A legacy-era server answers `ping`, and accepts `notifications/initialized`
  and `notifications/roots/list_changed`, when `params` is absent or `null`,
  with or without middleware, `Observation`, `Authorize` or `Admission`
  layers installed. Previously `ping` without `params` was refused with
  `canonical request rejected`, and, once any such layer was installed,
  these three requests were refused before any user layer, so `Observation`
  recorded a false rejection for each. A request whose `params` is `{}` or
  populated, and every other method, is unchanged. This does not extend to a
  modern-negotiated session, where the revision removes `ping`.

- An operation whose response arrived keeps its result when the transport
  fails afterwards, for example a `transport.Command` child that answers and
  then exits. Only an operation that itself failed is reclassified by the
  retained transport cause; `Wait` and `Err` still report the session's
  failure.
- A client on a legacy HTTP session survives the end of its GET
  server-to-client stream, whether the server ends it or the connection is
  cut. The client reopens the stream without `Last-Event-ID`. It waits
  100 ms, or the server's SSE `retry`, doubling after each failed attempt up
  to 5 s. Notifications sent while the stream is down are lost. After five
  consecutive failed attempts the session fails with a transport error that
  names the GET stream. Only a reopened stream that delivers an event resets
  the count, so a server that keeps closing the stream at once still
  exhausts it. Each reopen goes through the application's `http.Client`, so
  its redirect policy, cookie jar and `Timeout` apply, and a stream ended by
  `Client.Timeout` is reopened like any other. A reopen that gets no
  response headers within 10 s is a failed attempt. A reopen answered 404
  ends the session as expired. A reopen answered 405, or 2xx without an SSE
  body, stops reopening and the session continues without notifications.
  Closing the session never reopens the stream or waits out the backoff.
  Modern connections are unchanged. Previously, a cut stream failed the
  session.
- A GET stream answered 401 or 403, on the first GET or on a reopen, fails
  the legacy session at once with a transport error whose cause names the
  status, as the protocol probe does. Previously the first GET's refusal
  left the session running without notifications, and a reopen's was
  retried.
- An HTTP response stream that ends after its request's response arrived,
  cleanly, by a cut or because the caller's context ended, no longer fails
  the session: the call returns its result. A response stream, or an
  `application/json` body, cut before the response fails only that call,
  with a typed transport interruption (`mcp.ErrTransport`, cause
  `transport.ErrInterrupted`); it is not replayed, and other calls and the
  session continue. This holds on legacy sessions and modern connections
  alike. Previously any such cut failed the whole session.
- `Subscribe`, `Unsubscribe` and `Probe` on a legacy session classify a
  transport failure as every other client operation does: a cut response is
  `mcp.ErrTransport` with cause `transport.ErrInterrupted`, never
  `mcp.ErrToolCall`.
- An HTTP call whose context is cancelled or reaches its deadline before
  the response, including the application `http.Client`'s `Timeout`, ends
  only that call: it returns `mcp.ErrCancelled` with the context's error
  (`context.Canceled` or `context.DeadlineExceeded`), never an
  interruption, and later calls and `Close` succeed. Previously it ended the
  whole session. On a legacy session the library sends the server one
  `notifications/cancelled` for that request, including when only
  `Client.Timeout` ended it, and go-sdk's own duplicate is not sent. The
  notice is sent in the background, so it never delays the call's return
  or `Close`, and it is never sent for a reply the client returns to a
  server request.

## [0.1.0] - 2026-11-30

First release, for the first fleet consumers: `mcp-server-duckduckgo`,
`mcp-server-recall` and `mcp-server-magictools`. The decision record is
[0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md](docs/decisions/0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md).
Moving from `mcplib`: see the
[migration guide](docs/guides/migrate-from-mcplib.md).

### Protocol

- MCP `2026-07-28` (modern), wrapping go-sdk v1.8.0, with types generated
  from the pinned specification schema by `cmd/mcpgen`.
- Dual-era interoperability with legacy peers (`2025-11-25` and earlier), as
  the specification defines, on stdio and Streamable HTTP:
  - The client probes `server/discover` and falls back to `initialize` only on
    the specification's legacy signals. Local, transport and authorization
    failures are typed errors, and the probe is bounded.
  - One HTTP endpoint serves legacy sessions and modern stateless requests
    concurrently. Legacy sessions expire after 30 minutes idle by default
    (`HTTPServerOptions.LegacySessionTimeout`).
  - The strict wire policy is era-aware.
  - `ServerOptions.ProtocolVersions` and `ClientOptions.ProtocolVersions`
    narrow support to modern only.

### Runtime API (`mcp`)

- Typed `AddTool[In, Out]` with inferred or explicit schemas. Invalid
  arguments produce an `isError` tool result naming the location and keyword.
  A malformed request is a JSON-RPC -32602.
- `Server.RemoveTools`. The tool order is deterministic, list changes are
  delivered to modern and legacy clients, and in-flight calls finish on the
  handler that admitted them.
- Always-on panic recovery: tools return a sanitized `isError` result, and
  other methods return -32603. Diagnostics go through the
  `ServerOptions.Diagnostics` and `ClientOptions.Diagnostics` callbacks.
- `TextResult`, `JSONResult`, `ErrorResult` and `InputRequired`.
- `ClientSession.Probe` replaces `Ping`. It uses `server/discover` on modern
  sessions and `ping` on legacy ones.
- Multi round-trip requests:
  - A state-only continuation works for tools, prompts and resources.
  - `StateSealer`, with `SealState` and `OpenState`, protects `requestState`
    with AES-256-GCM, binding to the request and principal, a TTL, and key
    rotation.
- Exact numbers end to end, in tool arguments and in `structuredContent`.
- Per-request outbound limits: an oversized response fails only its own
  request.
- Foreign tool schemas are delivered as sent, with a diagnostic. Tools with an
  invalid `x-mcp-header` are excluded on HTTP, as the specification requires.
- `ConnectWithOptions` closes the transport on failure.
- An HTTP 5xx is a transport error unless its body is the call's JSON-RPC
  error.
- A request that needs a client capability the client did not declare is
  rejected with -32021 and HTTP 400. `RequireInput` enforces this for the
  input requests it would send.
- Typed errors map to JSON-RPC codes: invalid params and rejected request
  state are -32602, server faults are -32603.
- On a modern connection the HTTP client ignores `Mcp-Session-Id`. A modern
  `initialize` (one with a modern protocol header or `_meta`) is answered with
  HTTP 404 and -32601.

### Transports (`transport`)

- `Stdio`, `IO`, `InMemory` and `HTTPClient`, plus a server `HTTPHandler` with
  an era dispatcher.
- `Command(cmd, limits)` runs a child-process MCP server and reaps it on every
  path:
  - stderr goes to `cmd.Stderr`;
  - the grace period is `cmd.WaitDelay`, 5 s by default;
  - `ErrExec` covers start failures, and an exit nobody asked for is
    `ErrInterrupted`.

### Fleet helpers (`fleet` module)

- `fleet/recall`: a dual-era recall client with bounded reconnect.
- `fleet/diagnostics`: a bounded, redacting log buffer and the
  `get_internal_logs` tool.
- `fleet/orchestrator`: the orchestrator signal in result `_meta`.
- `fleet/stdio`: expected-shutdown classification.

### Encoding

- `codec.Marshal` uses JSON v2, except that `omitempty` keeps its
  `encoding/json` v1 meaning, as go-sdk does. Use `omitzero` for v2 behaviour.

### Quality gates

- Every package in all three modules is at or above 80% statement coverage
  (`make coverage-check`). The `-race` suite passes on darwin/arm64,
  linux/amd64 and windows/amd64. All three modules and their tests compile at
  the Go 1.27.0 floor.
- Official MCP conformance (runner 0.2.0-alpha.12, 2026-07-28 requirements,
  `make conformance`):
  - all 37 scored server requirements pass;
  - all 7 applicable scored client requirements pass;
  - the 25 scored client authorization scenarios are not applicable, because
    no OAuth client is shipped;
  - none of the 20 unscored or extension scenarios is counted as a pass, and
    the four the library advertises have local tests.
- A consumer acceptance suite exercises duckduckgo-, recall- and
  magictools-shaped fixtures in memory, over stdio and over HTTP, including
  legacy go-sdk v1.6.1 peers.

### Known issues

- Deprecated features are out of scope:
  - server-emitted logging notifications are not supported;
  - roots, sampling and elicitation are not qualified for legacy sessions;
  - the HTTP+SSE legacy transport is not supported.
- A state-only input-required result fails on legacy sessions with a typed
  error, because the legacy protocol has no equivalent.
- `StateSealer` does not make state single use. One-time redemptions need
  server-side tracking.
- On legacy sessions, the -32021 capability check covers sampling and
  elicitation, not roots. go-sdk exposes legacy roots declarations only through
  deprecated fields.
- The tasks extension is not implemented.
- The 2026-07-28 lifecycle edge cases recorded in the 0002 Stage 7 work, such
  as multi-listen shutdown ordering, are SDK-owned in this release. A
  library-owned lifecycle is on the v1.0 track.
- The OAuth client flow is not included. Callers supply their own
  `*http.Client` for authorization.
