---
status: accepted
date: 2026-12-15
decision-makers: repository owner
consulted: read-only inspection of mcplib, mcp-server-duckduckgo, mcp-server-recall and mcp-server-magictools
---

# Adopt go-mcp-lib in the first fleet consumers through a consumer-gated v0.x release

## Context and Problem Statement

[0002-MADR-build-schema-driven-mcp-framework.md](0002-MADR-build-schema-driven-mcp-framework.md)
chose a generated, schema-governed framework composed with the upstream MCP Go
SDK. The aim is to replace the MCP-facing part of `mcplib` across the fleet.
That architecture still holds. The release path does not. Since 2026-11-22 the
pair has grown to 36 dated amendments and 130 execution entries. Stage 7's L1
lifecycle feasibility sub-phase has reached pass 17 of a 24-pass ceiling.
Stages 8–10 are unstarted: FIFO quotas, numerical performance budgets, an
eight-cell platform matrix, and evidence receipts no older than one hour. All of
them must pass before any tag
([0002-REPORT-v010-critical-path.md](../reports/0002-REPORT-v010-critical-path.md)).
No consumer can depend on an untagged tree. So the fleet keeps running
`mcplib` on go-sdk v1.6.1, and every consumer with it.

The owner has named three servers for initial adoption: `mcp-server-duckduckgo`,
`mcp-server-recall` and `mcp-server-magictools`. The question is which release
gate, protocol policy and API additions let those three consumers move to
go-mcp-lib soonest. Any of them must stay spec-compliant and leave
the library extensible toward a stable v1.0.

### Grounding facts (2026-11-29, working tree on `be8bbcf`)

| Subject | Observation | Evidence |
| :--- | :--- | :--- |
| Current MCP revision | `2026-07-28`; stateless core, `server/discover`, MRTR, `subscriptions/listen`; Roots, Sampling and Logging deprecated; `ping`, `logging/setLevel` and SSE resumability removed | [2026-07-28 changelog](https://modelcontextprotocol.io/specification/2026-07-28/changelog) |
| Spec interoperability | Defines *modern*, *legacy* (`2025-11-25` and earlier) and *dual-era* implementations; a dual-era client probes and falls back per transport binding; a server **MAY** serve both eras on one endpoint | [Versioning and compatibility](https://modelcontextprotocol.io/specification/2026-07-28/basic/lifecycle) |
| Library protocol pin | `protocol/constants.go` `ProtocolRevision = "2026-07-28"`; schema input `schema/inputs/2026-07-28/` | repository |
| Library era policy today | Modern-only, enforced in four places. (1) `mcp/server.go:131` sets `SupportedProtocolVersions: []string{"2026-07-28"}`. (2) `internal/transporthandle/io.go:29` makes `SupportsProtocolVersion` true only for `2026-07-28`. (3) The wire policy, `internal/transporthandle/policy.go:80-104`, runs on every frame: it rejects `initialize`, a request without modern `_meta`, a result without `resultType`, and a discovery result listing more than one version. (4) The HTTP gate, `internal/transporthandle/http_server.go:43,121`, requires modern headers and answers rejections with a plain-text 400 | repository |
| SDK era behavior | go-sdk v1.8.0 `Client.Connect` tries `server/discover` and falls back to `initialize` at `2025-11-25`; supported list runs from `2026-07-28` down to `2024-11-05` | go-sdk v1.8.0 `mcp/client.go` `Connect`, `mcp/shared.go` `supportedProtocolVersions` |
| SDK releases | v1.7.0 (2026-07-28) first full `2026-07-28` support; v1.8.0 latest stable; v1.9.0-pre.1 pre-release | [go-sdk releases](https://github.com/modelcontextprotocol/go-sdk/releases) |
| duckduckgo | Server only, stdio only; three typed `mcplib.HardenedAddTool` registrations with `jsonschema.For[In]` schemas; go-sdk v1.8.0, mcplib v1.6.0, `go 1.26.11` | `internal/handler/search/tools.go:57,194`, `internal/handler/media/tools.go:49`, `cmd/mcp-server-duckduckgo/serve.go:121` |
| recall | Server only; 15 typed tools via `HardenedAddTool` + `WithSchemaDerival`, plus the diagnostic tool (16 in total); reloads with `RemoveTools`; stdio plus two Streamable HTTP endpoints (read-only `/mcp`, admin `/mcp/internal`); go-sdk v1.6.1, mcplib v1.4.1 | `internal/server/registration.go:47,100`, `cmd/mcp-server-recall/serve.go:236-263` |
| recall's callers | Every fleet server reaches recall through `mcplib.RecallClient` (go-sdk v1.6.1 Streamable HTTP client, legacy era), calling `get`, `list`, `search`, `save_to_recall`; magictools also calls `get_metrics` | mcplib `recall_client.go:48,385,459,495,653` |
| magictools server | Raw `Server.AddTool(*mcp.Tool, mcp.ToolHandler)`; three receiving middlewares (tools/list, tools/call, prompts); one resource template, one prompt; `ServerSession.Log` used for logs and for HFSC bulk payloads; list_changed forced by add/remove of a dummy tool; Streamable HTTP with `MemoryEventStore` | `internal/handler/handlers.go:232-258`, `internal/handler/list_tools_handler.go:19`, `internal/util/hfsc/dispatch.go:116-151`, `cmd/mcp-server-magictools/main.go:1563-1566,662-690` |
| magictools client | Spawns downstream servers with `os/exec` pipes and a custom `DecoderTransport` (a `json.Decoder` that accepts frames not separated by newlines); `Ping`-based health monitor; consumes downstream `notifications/message` to reassemble HFSC; downstreams are legacy (go-sdk v1.6.1 through mcplib) | `internal/client/lifecycle.go:266-319,457,484-530`, `internal/client/transport.go:33,97,154`, `internal/client/health_monitor.go:91-151` |
| mcplib residue used by the three | `HardenedAddTool` (panic recovery, nil-content safety, orchestrator signal), `NewMCPServer`/`Serve`, `RegisterDiagnosticTool`+`LogBuffer`, `NewStdioPipeline`, `SetupStandardLogging`, `IsExpectedShutdownErr`, `IsOrchestratorOwned`, `UniversalBaseInput`, `StringValue`, `schema.Derive`, `RecallClient`, `WaitForRecallServer`, `IsOptionalTelemetryField` (magictools). Usage varies by consumer: `NewMCPServer` and `IsOrchestratorOwned` are duckduckgo only; `SetupStandardLogging` and `UniversalBaseInput` are duckduckgo and recall | consumer imports; mcplib `hardened.go:95`, `diagnostic.go:66`, `stdio.go:62,185`, `recall_client.go:48,1077` |
| gobble-cli (not a consumer) | The owner added gobble-cli on 2026-11-29, then removed it the same day after this assessment: "gobble is not going to adopt go-mcp-lib." It is an MCP client for arbitrary third-party servers, on go-sdk v1.8.0 with no mcplib. Its SDK use is confined to its `mcpclient` package by its architecture test. go-sdk already gives it protocol fallback, raw tool schemas, roots, content types and OAuth packages (`auth`, `oauthex`), so go-mcp-lib v0.x offered parity at best | gobble-cli `internal/archtest/check.go:289-300`, `mcpclient/doc.go:1-25`; go-sdk v1.8.0 `auth/`, `oauthex/` |
| Already split out | `llmprovider`/`wizard` → go-llmprovider-sdk; `selfupdate` → go-selfupdate-lib. recall still imports `mcplib/selfupdate` | consumer go.mod files |
| Library panic recovery | No `recover()` in non-test `mcp/` sources | repository |
| Library Ping | `ServerSession.Ping` and `ClientSession.Ping` still exported, although 0002's Stage 7 amendment chose their removal | `mcp/session.go:31`, `mcp/client.go:172` |

## Decision Drivers

* Unblock real consumers soonest without lowering protocol correctness: follow
  the MCP specification, including the backward-compatibility behavior it defines.
* Keep the 0002 architecture: owned API, generated contracts, SDK-owned
  protocol execution. Do not build a second protocol runtime.
* Let consumer evidence decide gate scope. Every v0.x gate must trace to
  something a first consumer actually does.
* Keep application and fleet policy out of the core `mcp` dependency closure
  (0002 driver), while still giving the fleet a single replacement for `mcplib`.
* Interoperate with the legacy fleet during migration: recall serves every
  fleet server, and magictools proxies to all of them.
* Retain a credible route to v1.0 stability without re-litigating accepted
  v1.0 criteria now.

## Considered Options

* A — Consumer-gated v0.x adoption release on the 0002 architecture, dual-era per
  spec; heavy Stage 8–10 gates and library-owned lifecycle move to the v1.0 track.
* B — Keep the current 0002 critical path (L1 → L4 → Stages 8–10) before any tag
  or consumer migration.
* C — Stop the wrapper; consumers adopt go-sdk directly, with a small fleet helper
  library replacing `mcplib`.

## Decision Outcome

Chosen option: "A — Consumer-gated v0.x adoption release", because it reuses
the qualified R1–R5 foundation and puts the three consumers on a tagged,
spec-compliant library. It does so without waiting for gates that none of them
exercises. B blocks every consumer behind release engineering whose duration
the critical-path report could not estimate. C throws away the generated
contracts and owned API that 0002 chose and the R1–R5 work qualified.

Status is `accepted`. On 2026-11-29 the owner ruled on the era rows (EI) and on
FA14, FA15, FA16 and FA20. No row is open. The owner accepted the record and
approved its PLAN the same day: "accept the madr/approve the plan, proceed".
The 2026-12-10 amendment adds FA39–FA45 and extends FA29. Those rows are
decided. Status stays `accepted`. The 2026-12-13 fleet relocation amendment
supersedes FA16 by owner ruling. ~~It is `proposed` while FR60 and FR61 are open.~~ It was accepted on 2026-12-13.

### Release tracks

| Track | Gate | Includes |
| :--- | :--- | :--- |
| v0.x (adoption) | Every decided row below tested; consumer acceptance suite green in-memory, stdio and Streamable HTTP; era-interop matrix green; official conformance for in-scope server and client features; `-race` suite on the three native hosts at Go 1.27.4 plus a Go 1.27.0 floor compile; existing generate/lint/records gates | Pre-1.0 semver: minor versions may break API, documented in a changelog |
| v1.0 (stable) | 0002's accepted Stage 8–10 contract, unchanged in substance: quotas and buffer accounting, numerical performance budgets, eight-cell matrix, evidence receipts, fuzz campaigns, library-owned lifecycle (L2–L4) where still warranted by evidence | Re-baselined in a later amendment of 0002 once v0.x consumer evidence exists |

The v0.x track drops no accepted v1.0 requirement. It reorders them, so a
pre-release exists that the three consumers can test against.

### Protocol era interoperability — owner ruling 2026-11-29

The owner ruled: "follow the spec. if it maintains a fallback we need to."
This supersedes 0002's modern-only policy and its "compatibility with legacy MCP
servers is out of scope" statement, via the amendment recorded in 0002.

The "Phase 0 Amendment 2026-11-29" section below refines EI04, EI06, EI08, EI11,
EI12, EI14 and EI16 with spike evidence. Where it differs from a row here, the
amendment governs.

| ID | Input or state | Outcome | Test (PLAN Phase) |
| :--- | :--- | :--- | :--- |
| EI01 | Library client → modern server, stdio and HTTP | decided — modern `2026-07-28`; per-request `_meta`; `server/discover` optional | `TestEraModernModern{Stdio,HTTP}` (P1) |
| EI02 | Library client → legacy server, stdio | decided — probe `server/discover`; on any non-modern error or probe timeout, fall back to `initialize` at the highest mutually supported legacy revision; cache era per server process | `TestEraClientLegacyStdio` against a go-sdk v1.6.1 fixture (P1) |
| EI03 | Library client → legacy server, Streamable HTTP | decided — send a modern request; a `4xx` without a recognized modern error body falls back to `initialize`; cache era per origin | `TestEraClientLegacyHTTP` (P1) |
| EI04 | Library client → server answering `UnsupportedProtocolVersionError` (-32022) | decided (corrected 2026-11-29 after record review) — select the highest mutually supported version from `data.supported` and retry once. If that version is modern, retry the request; if it is legacy, use `initialize` at that version (go-sdk stateful handlers answer modern requests with -32022 listing only legacy versions). Surface an error only when nothing matches | `TestEraUnsupportedVersionRetry{Modern,Legacy,NoMatch}` (P1) |
| EI05 | Legacy client → library server, stdio | decided — dual-era server answers `initialize` and serves the negotiated legacy revision for the process | `TestEraServerLegacyStdio` with the v1.6.1 fixture client (P1) |
| EI06 | Legacy client → library server, Streamable HTTP | decided — the same endpoint serves legacy sessions (stateful, `Mcp-Session-Id`) and modern stateless requests concurrently; selection by how the client opens | `TestEraServerDualHTTP` (P1, after spike S1) |
| EI07 | Owner narrows support to modern only | decided — `ServerOptions.ProtocolVersions` / `ClientOptions.ProtocolVersions` narrow, never widen, the SDK list; a modern-only server's `initialize` error names its supported versions (spec SHOULD) | `TestEraModernOnlyNarrowing` (P1) |
| EI08 | Silent legacy stdio server (no reply to the probe) | decided — the probe is bounded by `DiscoverTimeout`: default 5 s, overridable per `Connect` (EI15). Then fall back per EI02 | `TestEraSilentLegacyProbeTimeout` (P1) |
| EI09 | Legacy server reachable only over deprecated HTTP+SSE | out of scope — the spec marks HTTP+SSE Deprecated ("new implementations should not adopt them"); no fleet server uses it | — |
| EI10 | Era detection cached and the cached era later fails | decided — re-probe once on the next connect; do not loop | `TestEraCacheReprobe` (P1) |
| EI11 | `server/discover` fails without a server reply: caller context cancelled or deadline hit, EOF, child exit, connection refused, HTTP 401/403 | decided (follows the spec; record review 2026-11-29) — only a JSON-RPC error reply, a non-modern 4xx body, or the EI08 probe timeout selects legacy. Local, transport and authorization failures return a typed error and write no era cache entry (go-sdk v1.8.0 `client.go` falls back on any error, so the library must classify first) | `TestEraProbeTransportErrorNoCache`, `TestEraProbeForbiddenNoFallback` (P1) |
| EI12 | Legacy HTTP request carrying an `Mcp-Session-Id` the server does not know (recall restarted, self-updated, session expired) | decided (follows the 2025-11-25 transport MUST) — the dual-era handler answers 404 so legacy clients start a new session | `TestEraLegacySessionUnknown404` across a server restart with the v1.6.1 fixture (P1) |
| EI13 | Legacy-shaped frames at the strict wire policy: `initialize`, requests without modern `_meta`, results without `resultType`, a discovery result listing several versions | decided (owner, 2026-11-29) — the wire policy becomes era-aware. Legacy shapes are accepted only on a connection that negotiated a legacy version; a result missing `resultType` there is treated as `complete` (schema MUST). Modern connections keep today's strictness. 0002 D02's strict raw-JSON checks stay on both eras | `TestPolicyLegacyShapesOnLegacyConn`, `TestPolicyLegacyShapesRejectedOnModernConn`, `TestPolicyMultiVersionDiscover` (P1) |
| EI14 | Cancellation and disconnect on a legacy HTTP session (recall `save_to_recall` writes; `RecallClient` 30 s call timeout) | decided (follows the 2025-11-25 SHOULDs) — on legacy sessions a disconnect is not a cancel, and a `notifications/cancelled` POST is accepted (202). On modern requests a closed response stream cancels the request, as today | `TestEraLegacyDisconnectNotCancel`, `TestEraLegacyCancelledNotification` (P1) |
| EI15 | Probe timeout caused by a slow-starting child, and a `DiscoverResult` that arrives after fallback | decided — `DiscoverTimeout` is overridable per `Connect` (magictools sets its startup budget). A late discovery response is discarded and the chosen era kept | `TestEraPerConnectDiscoverTimeout`, `TestEraLateDiscoverDiscarded` (P1) |
| EI16 | HTTP header or version rejection by the library server | decided (follows the spec: dual-era clients read the 400 body to tell eras apart) — rejections carry a JSON-RPC error body: `-32020` HeaderMismatch or `-32022` UnsupportedProtocolVersion with `supported`, never plain text. A modern-only server (EI07) names its versions here | `TestHTTPRejectionJSONRPCBody` (P1) |

### Consumer adoption rows

| ID | Input or state | Outcome | Test (PLAN Phase) |
| :--- | :--- | :--- | :--- |
| FA01 | Typed tool with inferred schema (duckduckgo, recall) | decided — `AddTool[In, Out]` infers the schema from `In`; unknown argument fields reject when the inferred schema closes the object (replaces recall's `DisallowUnknownFields` re-decode) | `TestConsumerTypedToolInferred`, `TestConsumerUnknownFieldRejected` (P2) |
| FA02 | Raw tool with an explicit schema and lossless arguments (magictools proxy and loopback) | decided — registration accepts an explicit `InputSchema` and delivers arguments as raw JSON with exact numbers. If spike S2 shows `AddTool[jsontext.Value, …]` already does this, no new function; otherwise add `AddRawTool` | `TestConsumerRawToolLossless` incl. int64/large-number plant (P2) |
| FA03 | Tool removal and list change (recall `ReloadTools`, magictools inventory sync) | decided — `Server.RemoveTools(names...)`; the change reaches modern clients on `subscriptions/listen` and legacy sessions as `notifications/tools/list_changed`; `tools/list` order is deterministic (spec SHOULD) | `TestConsumerRemoveToolsNotifies{Modern,Legacy}` (P2) |
| FA04 | Tool input schema missing root `type: object` | decided — registration rejects with the schema pointer; no silent patching (magictools fixes its inventory) | `TestConsumerSchemaRootRejected` (P2) |
| FA05 | Tool output validation for proxied or raw results | decided — the `CallToolResult` protocol shape is always validated. `structuredContent` is validated against `OutputSchema` only when the registration declares one | `TestConsumerProxyResultValidation` (P2) |
| FA06 | Result with `structuredContent` and empty `content` (recall) | decided — passes; the library injects no text | `TestConsumerStructuredOnlyResult` (P2) |
| FA07 | Handler panic | decided — always-on recovery in the core converts a panic into a sanitized `isError` result and a private diagnostic event; the panic value never reaches the client (replaces mcplib L1) | `TestConsumerHandlerPanicRecovered` (P2) |
| FA08 | Nil result with nil error from a handler | decided — the core returns an empty `content` array, matching mcplib L2 | `TestConsumerNilResult` (P2) |
| FA09 | Child-process downstream server (magictools) | decided — `transport.Command(*exec.Cmd, *Limits)` spawns, wires stdio, forwards stderr to a caller hook, and reaps on `Close` with a bounded grace period; framing is newline-delimited per the stdio binding | `TestTransportCommandLifecycle`, `TestTransportCommandReap` (P3) |
| FA10 | Non-newline-delimited or `jsonrpc`-less frames from a downstream | out of scope — violates the stdio binding; `Limits` covers large frames; magictools drops its tolerant decoder | — |
| FA11 | Several Streamable HTTP endpoints in one process (recall read-only and admin) | decided — independent `Server` instances, each with its own `HTTPHandler`; no package-global state couples them | `TestConsumerTwoHTTPServers` (P3) |
| FA12 | SSE resumption (`Last-Event-ID`) | out of scope — removed in `2026-07-28`; legacy clients reconnect; magictools drops `MemoryEventStore` | — |
| FA13 | Server-emitted logging (`notifications/message`) | out of scope — Logging is Deprecated (SEP-2577): "new implementations should not add support". Consumers log to stderr or OpenTelemetry; magictools moves HFSC payloads to resource links | — |
| FA14 | Client receipt of `notifications/message` from legacy downstreams (magictools HFSC reassembly) | decided (owner, 2026-11-29, option B) — the library exposes no log-notification handler; such notifications from legacy peers are dropped by the client. magictools moves HFSC emission to resource links (`mcp://magictools/raw/<id>`, parts for oversize payloads) and retires its receive path in its own migration PLAN | `TestClientIgnoresLegacyLogNotification`, `TestNoLogHandlerAPI` API inventory (P2) |
| FA15 | Liveness of a downstream session (magictools health monitor) | decided (owner, 2026-11-29, option A) — era-agnostic `ClientSession.Probe`: `server/discover` on modern sessions, `ping` on legacy sessions; public `Ping` removed from both session types, as 0002 decided. Moved to Phase 1 by the owner on 2026-11-29, because D06's ping assertion depends on it | `TestProbe{Modern,Legacy}`, `TestNoPublicPing` API inventory (P1) |
| FA16 | Home of mcplib's fleet helpers (recall client, diagnostic tool and log buffer, orchestrator signal, stdio shutdown helpers, base input) | decided (owner, 2026-11-29, option A) — nested module `github.com/maccavelli/go-mcp-lib/fleet`; imports `mcp`, never imported by it; tagged `fleet/v0.x`. Superseded 2026-12-13 (owner), without rewriting this sentence: fleet's home becomes mcp-server-magictools. See [Fleet relocation amendment 2026-12-13](#fleet-relocation-amendment-2026-12-13) | `TestCoreClosureExcludesFleet` dependency check (P4) |
| FA17 | Orchestrator signal appended as extra `TextContent` | decided — carried as a prefixed `_meta` key (`io.github.maccavelli/orchestratorSignal`), never as content; wherever FA16 lands | `TestFleetOrchestratorSignalMeta` (P4) |
| FA18 | Consumers on `go 1.26.11` | decided — consequence of 0002's JSON v2 choice: consumers raise `go` to `1.27.0` in their own dependency MADR | consumer records |
| FA19 | Sampling and elicitation | out of scope for v0.x — no first consumer uses them; 0002's MRTR `InputHandler` stays as built. Roots: see GC03 | — |
| FA20 | Release scope and lifecycle work | decided (owner, 2026-11-29, option A) — v0.x track as above; L1 stops at pass 16's recorded state; L2–L4 and Stages 8–10 move to v1.0; root pin stays go-sdk v1.8.0 stable; v1.9.0 adopted only once stable | Phase 5 release gate |
| FA21 | Frame above `FrameBytes` (4 MiB default; today connection-fatal at `stream.go:212`) | decided (owner, 2026-11-29) — an outbound result over the limit becomes a per-request error (`isError` tool result or JSON-RPC error), and the connection survives. An inbound oversized frame stays connection-fatal with a classified `ErrLimit`, because its request ID cannot be read safely. Large payloads use resource links (FA14) | `TestOutboundOversizePerRequest`, `TestInboundOversizeClassified` (P2) |
| FA22 | `transport.Command` child absent, not executable, or exiting during the probe or mid-call | decided (process supervision stays with the application, per 0002's drivers) — `Connect` returns a typed exec error before any probe. A mid-call exit becomes a classified interruption for each in-flight call, with the stderr tail passed to the hook. No automatic restart; magictools keeps its own restart policy | `TestCommandMissingBinary`, `TestCommandNotExecutable`, `TestCommandExitMidCall` (P3) |
| FA23 | Client receipt of tools, resources and prompts `list_changed` from downstreams (magictools inventory sync) | decided — `ClientOptions.ToolsChanged`/`ResourcesChanged`/`PromptsChanged` fire on modern sessions (via `subscriptions/listen`, opened only when the server advertises `listChanged`) and on legacy sessions | `TestClientListChanged{Modern,Legacy}` (P1) |
| FA24 | `RemoveTools` while a call to a removed tool is in flight (recall reload) | decided — the in-flight call completes with its original handler; calls admitted after removal get the protocol's unknown-tool error | `TestRemoveToolsInFlight` (P2) |
| FA25 | Library client receives `structuredContent` with integers above 2^53 or long decimals (magictools forwarding, recall client) | decided (owner, 2026-11-29) — the client restores `structuredContent` from the raw result bytes its guarded transport already reads, so numbers stay exact. go-sdk v1.8.0 decodes the field as `any` (`protocol.go:287`); spike S2 showed `9007199254740993` received as `9007199254740992` | `TestClientStructuredContentExact`; plant: use the SDK-decoded value (P2) |
| FA26 | Tool arguments that fail the tool's `inputSchema` (wrong type, out of range, unknown or missing field) | decided (follows the spec: "Input validation errors" are Tool Execution Errors) — an `isError: true` result with a bounded, actionable message naming the failing location and keyword. A request that fails the `CallToolRequest` schema itself stays a -32602 protocol error. Replaces today's opaque protocol error (spike S4) | `TestToolInputViolationIsError`, `TestMalformedCallToolProtocolError` (P2) |
| FA27 | Handler returns an `isError` result with a concrete `Out` | decided — `structuredContent` is omitted unless the handler set it explicitly, and output-schema validation is skipped for `isError` results (spike S4 saw a zero-valued `structuredContent`) | `TestIsErrorOmitsZeroStructured` (P2) |
| FA28 | Typed `Out` publishes an inferred `outputSchema` | decided — current behavior kept and documented: a concrete `Out` declares an `outputSchema` and its results are validated; `Out = any` declares none. The migration guide tells duckduckgo and recall which to choose | `TestOutputSchemaInferredFromOut`, `TestOutAnyDeclaresNone` (P2) |
| FA29 | Building text and error results (mcplib's `JSONTextResult`/`SetError` have no equivalent) | decided — add `mcp.TextResult`, `mcp.JSONResult` and `mcp.ErrorResult` helpers that produce spec-shaped results (text plus `structuredContent` for JSON, per the spec's SHOULD). Amended 2026-12-10 (owner), without replacing the previous sentence: `ImageResult` and `ResourceLinkResult` are also allowed. See [Binary delivery amendment 2026-12-10](#binary-delivery-amendment-2026-12-10). | `TestResultHelpers` (P2) |
| FA31 | List method (`tools/list`, `prompts/list`, `resources/list`, `resources/templates/list`) on a server with no current registration of that kind (empty fixture; recall mid-reload) | decided (owner, 2026-11-29; follows the spec: a server that declares the tools capability "MUST respond to `tools/list` requests with the set of tools currently available … This set MAY be empty"). A server declares a capability once it has registered that kind, or through an explicit `ServerOptions` declaration for servers whose sets change (recall, magictools). With the capability, list methods answer the current set, possibly empty. Without it, they answer -32601 Method not found. Replaces today's rejection at `mcp/dispatch.go:115-127`, found while diagnosing D06 | `TestListEmptyWithCapability`, `TestListWithoutCapabilityMethodNotFound`; plant: restore the registration gate (P1). `TestRemoveAllToolsListsEmpty` (P2, with FA03's `RemoveTools`) |
| FA32 | Caller closes a `ClientSession` while the transport's reader is still active | decided (owner, 2026-11-29; found in Phase 1 qualification pass 1) — `Close` marks the shutdown as local (`BeginShutdown`) before closing the SDK session, matching the server side. The transport's own closed-pipe read is never reported as an interruption to the caller. Pre-existing at `c2495eb` under `-race`: `TestCallToolAfterClose` failed 25 of 30 runs on darwin and 76 of 100 on windows | `TestCallToolAfterClose` (existing; red at HEAD), `-race -count=100` with zero failures on darwin and windows; plant: remove the call (P1) |
| FA33 | Legacy HTTP session idle with no DELETE (client crashed or restarted) | decided (owner, 2026-11-29; Phase 1 review) — legacy sessions expire after 30 minutes idle by default, configurable through an `HTTPServerOptions` field. An expired session answers 404 (EI12), so clients start a new one. go-sdk keeps sessions forever when `SessionTimeout` is zero (`streamable.go:171`). *Amended 2026-12-30, the client side (owner: "Same rule for any 404 (Recommended)"; 0029 MADR R65):* the library's client meets that 404 as FA37b as amended meets the reopen's: whichever of its session requests is answered 404 first, it admits no new operation, lets the operations in flight finish with their own outcome, then fails the session as expired, with no DELETE; before, a POST answered 404 failed the session at once | `TestLegacySessionIdleExpires404`, `TestLegacySessionTimeoutOption`; plant: zero timeout (P1); client side: `TestLegacySessionExpiryLetsInFlightFinish`, `TestLegacy404StartsExpiry` (0029) |
| FA34 | Library client on a legacy HTTP session opens the GET server-to-client stream (2025-11-25 transport) | decided (follows the spec) — GET is allowed on legacy sessions so server notifications arrive (FA23 over HTTP), with no `Last-Event-ID` replay (FA12). On modern connections GET stays rejected. Today `http_client.go:160-168` fails the connection | `TestClientLegacyHTTPGetStream`, `TestClientModernHTTPGetRejected`; plant: reject legacy GET (P1) |
| FA30 | Streamable HTTP client meets a tool whose `x-mcp-header` values violate the spec's constraints | decided (spec MUST; go-sdk v1.8.0 implements it in `streamable_headers.go`) — the tool is excluded from `tools/list` with a diagnostic, a narrow exception to GC01; `Mcp-Param-*` headers pass the guarded HTTP gate | `TestHTTPClientInvalidXMCPHeaderExcluded`, `TestHTTPGateAllowsMcpParam` (P1) |

### Client rows from the gobble-cli assessment

gobble-cli was added and then removed as a consumer on 2026-11-29. GC01 and
GC04 stay because magictools, as a proxy client, meets them with downstream
servers. GC02, GC03 and GC05 had no other consumer and are out of scope.

| ID | Input or state | Outcome | Test (PLAN Phase) |
| :--- | :--- | :--- | :--- |
| GC01 | Foreign `tools/list` whose tool schemas do not conform: missing `type: object`, root-level unions, unusual keywords (magictools proxying downstream servers) | decided (owner, 2026-11-29) — the client checks the protocol envelope strictly (well-formed JSON, exact numbers, `ListToolsResult` shape) but delivers each tool's `inputSchema` and `outputSchema` exactly as sent, with a per-tool diagnostic. Callers normalize. Strict on what library servers send (FA04), liberal on what library clients accept | `TestClientForeignSchemaDeliveredFlagged`; plant: strict per-tool validation must fail it (P2) |
| GC02 | HTTP client needing custom headers, a User-Agent and a token transport | out of scope — only gobble-cli needed it. The existing `HTTPClientOptions.Client` stays as built; no new guarantee in v0.x | — |
| GC03 | Client offers roots | out of scope — no remaining consumer offers roots. Roots is Deprecated in the specification; the existing `ClientOptions.Roots` MRTR handler stays as built, unqualified for legacy `roots/list` | — |
| GC04 | Client receives every content type (text, image, audio, resource link, embedded resource) and paginated resources and templates (magictools forwards downstream content and reads downstream resources) | decided — delivered unchanged through the protocol types; pagination cursors are followed by the caller | `TestClientContentTypesRoundTrip`, `TestClientResourcePagination` (P2) |
| GC05 | HTTP server answers 401/403 (OAuth-protected third-party server) | out of scope — only gobble-cli needed it. The fleet's HTTP peers are local recall endpoints. A library OAuth client needs its own record if a future consumer requires it | — |

### Consumer order

1. **duckduckgo** — pilot. Server only, stdio only, three typed tools, already on
   go-sdk v1.8.0. It proves FA01, FA06–FA08 and the stdio server with the least risk.
2. **recall** — the fleet hub. It proves EI05/EI06 against every legacy
   `RecallClient`, plus FA03 and FA11. Until recall is dual-era, no fleet server
   can adopt the library's recall client.
3. **magictools** — the proxy. It proves EI02–EI04, EI08, FA02, FA05 and FA09
   against legacy downstreams.
Each consumer migrates under its own MADR/PLAN in its own repository, which
also records the dependency change. This repository supplies consumer-shaped
fixtures, a migration guide and a tag. It does not edit another repository.

## Consequences

* Good, because the three consumers get a tagged, spec-compliant library built
  on the qualified R1–R5 foundation.
* Good, because the dual-era behavior is the SDK's own. The library stops
  disabling it instead of building it.
* Good, because gate scope traces to consumer behavior, and every v0.x gate has
  a named consumer row.
* Bad, because v0.x ships without a library-owned lifecycle owner, quotas or
  numerical budgets. Known SDK lifecycle defects (multi-listen shutdown,
  server-initiated cancellation) stay documented known issues until v1.0 or an
  upstream fix.
* Bad, because pre-1.0 API churn is allowed, so consumers pin exact versions.
* Neutral, because 0002's v1.0 criteria are retained but need re-baselining
  against consumer evidence later.

## Confirmation

* The PLAN's tests map one-to-one to decided rows. Each new gate is first seen
  to fail on a deliberately broken scratch input (a plant).
* The era matrix runs the library against a go-sdk v1.6.1 fixture module (legacy
  peer) and a go-sdk v1.8.0 modern peer, on stdio and HTTP.
* Official conformance runs for the server and client features the v0.x API
  advertises; an advertised but unscored feature has a local test.
* Each consumer's own migration PLAN records its acceptance run against the tag.

## Pros and Cons of the Options

### A — Consumer-gated v0.x adoption release

* Good, because it unblocks consumers in a bounded set of phases with
  consumer-traceable exits.
* Good, because it keeps 0002's architecture, generated contracts and R1–R5 evidence.
* Good, because spec-defined dual-era support removes the legacy-fleet blocker
  recorded in [0015-REPORT-magictools-adoption-assessment.md](../reports/0015-REPORT-magictools-adoption-assessment.md) G2.
* Bad, because lifecycle edge cases are accepted as known SDK issues for v0.x.
* Bad, because it amends accepted 0002 completion ordering.

### B — Keep the current critical path

* Good, because no accepted record changes.
* Good, because v0.1.0 would be a stable-quality release.
* Bad, because the L1 sub-phase alone has consumed 17 passes. L2–L4 and
  Stages 8–10 remain unestimated, and no consumer evidence exists to tune them.
* Bad, because the modern-only policy, unchanged, would still block all three
  consumers at the first legacy peer.

### C — go-sdk directly plus a fleet helper library

* Good, because it is the cheapest route: consumers already use go-sdk.
* Good, because the SDK already provides dual-era behavior.
* Bad, because it abandons the owned API, generated contracts, strict codec and
  validator that 0002 chose and R1–R5 qualified.
* Bad, because SDK API churn (seven escape-hatch flags removed in v1.9.0-pre.1)
  lands directly in every consumer.

## Open Questions

None remain. The 2026-11-29 prompt settled FA15, FA16 and FA20 with option A
each. For FA14 the owner first asked how HFSC would move to resource links.
After the explanation below, the owner selected B: no log handler in the
library, and HFSC moves to resource links. The options rejected for FA14 were
A, a consume-only `ClientOptions.LegacyLog` handler active on legacy sessions,
and C, a generic raw-notification hook. A stays the fallback if a producer
outside the local fleet is found.

### HFSC today and the resource-link alternative

HFSC streams a large payload as base64 chunks of 3,000 bytes. Each chunk
travels in a `notifications/message` whose data string is
`HFSC_STREAM|v2|<id>|<index>|<chunk>`. A final `HFSC_FINALIZE|v2|<id>|<count>|<sha256>`
closes the stream (mcplib `hfsc/dispatch.go`; magictools
`internal/util/hfsc/dispatch.go:116-151`). The receiver recognizes the prefix
in its logging handler and reassembles the stream (magictools
`internal/client/lifecycle.go:286-291`, `internal/hfsc/registry.go`).

Under `2026-07-28` this channel stops being sound. Logging is Deprecated.
Servers MUST NOT emit `notifications/message` for a request that lacks
`io.modelcontextprotocol/logLevel` in `_meta`. Request-scoped notifications
travel only on that request's response stream. No standard client understands
the HFSC framing.

The spec-native replacement already exists in magictools. The tool result
carries a `resource_link` content block, for example
`mcp://magictools/raw/<id>` with `mimeType`, `size` and a SHA-256 in `_meta`,
plus a short text summary. The client fetches the payload with `resources/read`
only when it needs it. magictools already registers that template and serves
it from its raw store (`internal/handler/resource_handlers.go:12`). Payloads
too large for one frame split into part resources
(`mcp://magictools/raw/<id>/part/<n>`), each bounded by the transport `Limits`.
0002 already names this pattern: "a resource link followed by bounded parts".

* Good, because it uses only Active spec features, works on stateless modern
  and legacy sessions alike, and any MCP client can consume it.
* Good, because the payload stays out of model context until it is read, and
  the server controls expiry. Server-minted handles in URIs are the spec's
  replacement for session state (SEP-2567).
* Bad, because the raw store needs bounded retention and expiry. The client
  pays one `resources/read` round trip per payload or part.

Local evidence on who emits HFSC (2026-11-29). Non-test Go sources of every
`mcp-server-*` repository under the local fleet checkout were searched for
`hfsc.`, `HFSC_STREAM`, `LLM_TRACE` and `LoggingMessageParams`. Only
magictools matched, and mcplib defines the encoder. No downstream fleet server
emits HFSC or `HFSC_LLM_TRACE` today, so magictools' receive path has no known
local producer. Not covered: downstream servers outside that checkout, and
non-Go servers configured in magictools. If one exists, option A is the bridge.

## Record Review 2026-11-29

One independent reviewer asked "which case is missing?" against this record,
the library source, the three consumers, go-sdk v1.8.0 and the 2026-07-28
specification. The coordinator re-checked the load-bearing citations before
acting:

* `policy.go:93-104`: the second modern-only gate.
* `http_server.go:120`: plain-text 400.
* `stream.go:212`: connection-fatal frame limit.
* go-sdk `streamable.go`: stateful -32022 lists only legacy versions.

Outcome:

* Rows added: EI11–EI16 and FA21–FA24.
* EI04 corrected: it contradicted the SDK and the spec's "select a mutually
  supported version" SHOULD, so the planned plant would have flagged correct
  behavior.
* Grounding corrected: the era-policy row now names all four modern-only
  enforcement points.
* Owner choices: EI13 (era-aware policy) and FA21 (outbound per-request).
* Applied as following the owner's "follow the spec" ruling or existing 0002
  drivers: EI11, EI12, EI14, EI15, EI16, FA22, FA23 and FA24.

## Phase 0 Amendment 2026-11-29

The four spikes and the re-grounding ran in scratch copies (PLAN execution
record, Phase 0 pass 1). Each amendment below rests on observed behavior. The
coordinator re-read the decisive log lines.

| Row | Phase 0 evidence | Amended outcome |
| :--- | :--- | :--- |
| EI04 | S3 scenario d: go-sdk v1.8.0 retries -32022 once, then falls back to `initialize` even when the server lists only modern versions (`client.go:366-381`) | Add: after one retry, a recognized modern error ends `Connect` with a typed error and never sends `initialize`. The library must stop the SDK's fallback here |
| EI06 | S1: no single go-sdk v1.8.0 handler serves both eras. Stateful rejects modern requests with -32022; stateless gives legacy clients no session, ignores unknown IDs, answers 405 to DELETE, and does not cancel | The library owns an era dispatcher that routes to a stateful SDK handler (legacy) and a stateless one (modern), sharing one SDK server. Predicate: non-POST → legacy; a body with `initialize` → legacy; `MCP-Protocol-Version` ≥ `2026-07-28` → modern; non-empty `params._meta["io.modelcontextprotocol/protocolVersion"]` → modern; anything else → legacy. The dispatcher reads the body under `http.MaxBytesReader` and answers 413 on overflow, never truncating. S1 ran a legacy (v1.6.1) and a modern (v1.8.0) client concurrently through it with `fails=0` |
| EI08 | S3 scenario a: a silent peer uses up the caller's whole deadline and `initialize` is never sent; the SDK has no discovery timeout (`client.go:319-323`, `ClientSessionOptions` holds only `ProtocolVersion`) | The library supplies the bound with a connection wrapper that ends the `server/discover` call after `DiscoverTimeout` (scenario g3 proved this). That timeout is the only local outcome that selects legacy |
| EI11 | S3 scenarios e and f: context expiry or cancel ends `Connect` without `initialize`; after EOF the SDK still attempts `initialize`, which fails on the closed connection | The library classifies the cause before any fallback and returns a typed error with no era cache entry. Only a server reply (-32601, a non-modern 4xx body, or -32022 listing legacy versions) or the EI08 probe timeout selects legacy |
| EI12 | S1 through the dispatcher: unknown `Mcp-Session-Id` → `404 text/plain 'session not found'` (`streamable.go:564`) | Confirmed and SDK-native when legacy traffic reaches the stateful handler. The 2025-11-25 transport specifies the status only, so the plain-text body is acceptable and outside EI16 |
| EI14 | S1: on the stateful handler, a `notifications/cancelled` POST returns 202 and cancels the call; a disconnect does not cancel. On the stateless handler cancel has no effect | Confirmed and SDK-native on the stateful handler. Add a plant: route legacy traffic to the stateless handler, and EI14 must fail |
| EI15 | S3 scenario g3: a late `DiscoverResult` for a retired ID is dropped by the SDK (`internal/jsonrpc2/conn.go:526-534`), and the session stays legacy | Confirmed; no library work beyond the EI08 wrapper |
| EI16 | S1 through the dispatcher: -32020 for a missing `MCP-Protocol-Version` or `Mcp-Method` and -32022 for unsupported versions, both as JSON-RPC bodies (stateless handler); a modern header with no `_meta` → -32602 | Confirmed and SDK-native once routed. Add -32602 for a modern request missing `_meta`. The unknown-session 404 (EI12) is outside EI16 |
| FA02 | S2: `AddTool[jsontext.Value, any]`, `json.RawMessage` and `map[string]any` with an explicit schema deliver argument bytes exactly (`9007199254740993`, a 30-digit decimal, an unknown member) | Confirmed. No `AddRawTool`. The guarantee covers arguments; results are FA25 |
| FA18 | S4: `-mod=readonly` with `go 1.26.11` fails: "updates to go.mod needed"; the library requires `go 1.27.0` | Confirmed |
| S4 friction | Schema inference drops `jsonschema` constraints (enum, min/max); an explicit `InputSchema` (duckduckgo's `jsonschema.For` plus mutation) ports unchanged; annotations and title map through | No row change; recorded for the migration guide. New rows FA26–FA29 came from S4 |

Grounding corrections from the re-grounding: 62 citations checked, 58 held,
4 had wording or line-range drift. Corrected in place: the policy range
(80-104), the recall tool count, the magictools decoder lines, and the mcplib
residue list.

## Phase 1 Review Amendment 2026-11-29

An independent code review of the Phase 1 tree found defects, which the
coordinator verified in source. The owner approved a third build pass to fix
them, test first. Where these amendments differ from earlier text, they govern.

| Row | Finding (verified) | Amended outcome |
| :--- | :--- | :--- |
| EI03 | `probeHTTPRejection` (`era.go:388-406`) treated any non-2xx status other than 401, 403 and 5xx as legacy evidence, so a 3xx redirect, 407, 408 or 429 selected legacy and cached the origin | Owner ruling: keep the spec's "4xx without a recognized modern error body" rule. 3xx, 407, 408 and 429 are typed failures with no fallback and no cache entry, alongside 401, 403 and 5xx |
| EI04 / EI11 | `classifyErrorLocked` (`era.go:314-343`) and `selectLegacyLocked` let a server already shown to be modern be classed legacy: a -32022 with no data, a -32021, or a timeout or other error after the one retry | Follows the spec ("a recognized modern JSON-RPC error … identifies a modern server"). Corrected after the delta re-review: the first wording, "-32022 are modern whatever their data", contradicted EI04. The rule is now three parts. (1) The error code is decoded on its own, whatever shape `data` has. (2) -32020 and -32021 are typed failures. (3) -32022 is answered from `data.supported` per EI04: the newest mutual modern version is retried once, and a list naming only legacy versions selects `initialize` at that version. An absent or malformed `supported` is a typed failure, never legacy. Once the probe has retried, no outcome selects legacy. EI11's list is reconciled with the spec: any other JSON-RPC error reply from the server, a non-modern 4xx body (EI03), or the EI08 timeout selects legacy |
| EI13 / D02 | Legacy HTTP responses bypassed the response guard (`http_server.go:144-153`), while legacy stdio frames are checked | Follows 0002 D02 and EI13 (strict raw-JSON checks on every transport and era). Legacy HTTP responses pass the same guard with the legacy-era policy |
| EI15 | `probe.go:134-146, 180-188`: a discovery reply read between `era.timedOut` and `retired[key]` could turn the session modern | The retirement and the timeout happen under one lock, so a late reply is always discarded |
| FA15 / EI16 | Test gaps: `httpDiscover` could be replaced by `return nil` with every test still passing; no EI16 case omits `MCP-Protocol-Version` | Tests added: Probe errors against a dead peer on both transports and sends `server/discover` with `Mcp-Method`; an EI16 case with no `MCP-Protocol-Version` gets -32020 |

The HTTP era cache stays keyed by origin (scheme and host), as the spec says
("for the lifetime of the server process (stdio) or origin (HTTP)").
Recommendation logged as a follow-up, outside this record: the HTTP dispatcher
buffers up to the 16 MiB frame bound before authorization middleware runs. It
should be bounded per endpoint.

## Conformance Amendment 2026-11-30

The official conformance run (PLAN Phase 5, stream 5B) produced a scored
check that refines a decided row. The change follows the owner's ruling,
"follow the spec".

| Row | Evidence | Amended outcome |
| :--- | :--- | :--- |
| EI06 | Scored check `sep-2575-http-server-method-not-found-404-initialize` expects HTTP 404 and -32601 for an `initialize` that carries the modern `MCP-Protocol-Version` header or modern `_meta`. The dispatcher predicate (`internal/transporthandle/era_http.go:39-42`) sent every `initialize` to the legacy handler | A modern `MCP-Protocol-Version` header (`2026-07-28` or later) or modern `_meta` takes precedence over an `initialize` body: the request goes to the modern handler, which answers HTTP 404 and -32601 for the removed method. An `initialize` with no modern marker still selects legacy. Legacy clients do not send a modern header on `initialize`, so EI05 and EI06 hold |
| FA35 (new) | Scored checks `sep-2575-server-rejects-undeclared-capability` and `missing-capability-http-400` received JSON-RPC code 0 | Decided (follows the spec): a request whose processing needs a client capability the client did not declare is rejected with -32021 and HTTP 400. `RequireInput` enforces this for the input requests it would send (MRTR server requirement 7). Typed library errors map to meaningful JSON-RPC codes (invalid params -32602, internal -32603), never 0 |
| FA36 (new) | Scored client checks `http-standard-headers`, `http-custom-headers` and `http-invalid-tool-headers` failed because the client rejects a modern response carrying `Mcp-Session-Id` (`http_client.go:264-267`) | Decided (follows the spec: robustness for unknown or removed headers): on a modern connection the client ignores `Mcp-Session-Id`. It neither stores the header nor treats it as a legacy signal. Closing never deadlocks: the SDK's DELETE on a modern connection is a local no-op, not a connection failure re-entering close |

## Legacy GET Stream Amendment 2026-11-30

Phase 7 pass 3 found a case FA34 does not decide. On Linux at go1.27.4,
`TestClientLegacyHTTPGetStream` failed twice: the test proxy's upstream body
read was cut 22 ms in ("use of closed network connection"). The library
ended the whole legacy session, and the three `list_changed` waits then
expired. go-sdk alone would reopen the stream. The 2025-11-25 Streamable HTTP
transport lets a server close the GET stream at any time and has the client
reconnect. The owner chose "Reopen, session survives", over keeping session
failure and isolating the test proxy's transport.

| Row | Condition | Outcome | Tests |
| :--- | :--- | :--- | :--- |
| FA37 (new) | Library client on a legacy HTTP session: the GET server-to-client stream ends, either cleanly (EOF) or by a transport error mid-stream | Decided (follows the spec). The session survives. The client reopens the GET stream without `Last-Event-ID` (FA12 holds) and with bounded backoff, honouring a server-sent SSE `retry`. Notifications sent during the gap are lost. In-flight and later POST calls are unaffected. A successful reopen resets the attempt count | `TestClientLegacyGetStreamReopensAfterCut`, `TestClientLegacyGetStreamReopensAfterEOF` |
| FA37a | Reopening keeps failing, for example connection refused or a 5xx, past the attempt bound (5 consecutive attempts) | The session fails with a typed transport error that names the GET stream. `Wait` and `Err` report it | `TestClientLegacyGetStreamReopenExhausted` |
| FA37b | A reopen is answered 404, so the server no longer knows the session | ~~The session fails as expired, as a legacy 404 does today (FA33). No further attempts~~ *Amended 2026-12-29 (owner: "Let in-flight requests finish (Recommended)"; 0029 MADR R64):* no further attempts and no new operation; the operations in flight finish with their own outcome, then the session fails as expired (FA33). With none in flight it fails at once, as before | `TestClientLegacyGetStreamReopen404EndsSession`, `TestLegacySessionExpiryLetsInFlightFinish` |
| FA37c | A reopen is answered 405, so the server offers no GET stream | No further attempts. The session survives without server-to-client notifications, as when the first GET is answered 405 | `TestClientLegacyGetStreamReopen405Survives` |
| FA37d | The session is closing, or its context is done, while the stream is down or a reopen is pending | No reopen. Close completes without waiting out the backoff, and no goroutine is left behind | `TestClientLegacyGetStreamNoReopenAfterClose` |
| FA37e | A modern (2026-07-28) connection | Not applicable: GET stays rejected on modern connections (FA34) | `TestClientModernHTTPGetRejected` (existing) |

The code review of FA37 (commit 0eacc8d) found five cases the rows above did
not decide. The owner adopted all five as recommended.

| Row | Condition | Outcome | Tests |
| :--- | :--- | :--- | :--- |
| FA37f | Any reopen | A reopen goes through the caller's `http.Client`, as the first GET does, so redirects, the cookie jar and `Client.Timeout` apply. The library owns every reopen, and go-sdk's own reconnect never runs, including after a `Client.Timeout` deadline | `TestClientLegacyGetStreamReopenUsesClient` |
| FA37g | A reopen is answered 401 or 403 | No further attempts. The session fails at once with the library's typed authorization error | `TestClientLegacyGetStreamReopenUnauthorized` |
| FA37h | A reopen is answered 2xx without an SSE body, such as a 200 `application/json` or a 204 | The same as that answer to the first GET: no stream, no further attempts, and the session survives | `TestClientLegacyGetStreamReopenNonSSE` |
| FA37i | A reopen gets no response headers within the per-attempt bound | That counts as one failed attempt, so the attempt bound (FA37a) still ends a stalled server. No reopen hangs forever | `TestClientLegacyGetStreamReopenHeaderTimeout` |
| FA37j | A reopen succeeds but the stream ends before it delivers any event | It counts as a failed attempt. Only a reopen that delivers an event resets the count (this refines FA37), so a server that keeps closing at once exhausts after 5 attempts | `TestClientLegacyGetStreamReopenNoProgress` |

GitHub run 3 then failed `TestEraClientLegacyHTTP` on Linux: "echo call" and
Close returned "connection terminated". The FA37 stream reproduced the
symptom with FA37 in place: a POST response stream cut just after its
response arrived ended the whole session. The 2025-11-25 transport has the
server close a POST's SSE stream after sending the response, so a stream that
ends after the response is normal. The owner chose "Session survives", over
keeping session failure as a known issue.

| Row | Condition | Outcome | Tests |
| :--- | :--- | :--- | :--- |
| FA38 (new) | Library client on a legacy HTTP session: a POST's SSE response stream ends, cleanly or by a cut, after that request's JSON-RPC response arrived | Decided (follows the spec). The call returns its result. The session survives, and later calls and Close succeed | `TestClientLegacyPostStreamEndsAfterResponse` (EOF and cut subcases) |
| FA38a | The POST's SSE stream is cut before that request's response arrived | That call fails with a typed transport interruption. There is no replay (FA12). The session survives, and other in-flight and later calls are unaffected | `TestClientLegacyPostStreamCutBeforeResponse` |
| FA38b | A POST answered `application/json` has its body cut mid-body | The same as FA38a | `TestClientLegacyPostJSONBodyCut` |
| FA38c | A modern (2026-07-28) connection, with any of the cuts above | Each request stands alone, so a cut fails only that request. The existing behaviour is pinned, and a difference is reported before it is changed | `TestClientModernPostCutFailsOnlyThatCall` |

The pass-4 agent found that FA38c and FA37g could not be built as written:

* **FA38c.** On a modern connection, today a cut ends the whole client
  session in 6 of 7 cases. The cause is the code both eras share
  (`stream.go:164-180`, `http_client.go:322-324`).
* **FA37g.** The library has no typed authorization error. Today:
  * a 401 on a POST becomes `ErrToolCall`, and the session then dies;
  * on the first GET it is logged, and the session survives with no stream;
  * on the protocol probe it is `ErrTransport`, with an `ErrInterrupted`
    cause.

The owner chose "Both eras, one path" and "Probe precedent, GET too". These
amended outcomes replace the ones above:

| Row | Amended outcome | Tests |
| :--- | :--- | :--- |
| FA38c (amended) | Modern connections get the FA38, FA38a and FA38b outcomes through the same shared code path, with no era guard. A cut after the response is harmless. A cut before it fails only that call, with a typed interruption, and the client stays usable | `TestClientModernPostCutFailsOnlyThatCall` |
| FA37g (amended) | A 401 or 403 on the first GET or on any reopen fails the session at once. The error is `ErrTransport` with an `ErrInterrupted` cause, and its message names "HTTP 401" or "HTTP 403" on the GET stream, following the probe's precedent. There is no new public API | `TestClientLegacyGetStreamReopenUnauthorized`, `TestClientLegacyGetStreamFirstGetUnauthorized` |

The pass-4 code review then found two client defects, and FA38d's test
found a third case. These rows are new:

| Row | Condition | Outcome | Tests |
| :--- | :--- | :--- | :--- |
| FA38d (new) | Both eras over HTTP: the caller's context for one call is cancelled or reaches its deadline before the response arrives, including a `Client.Timeout` that expires during a POST stream | Decided under the owner's standing ruling "follow the spec": a request cancelled by its sender does not end the session. That call returns the context's error (`context.Canceled` or `context.DeadlineExceeded`) and is never reclassified as an interruption. The session survives, and later calls and Close succeed. A recall client's 30 s call timeout therefore costs one call, not the session (EI14). Found in the pass-4 review; it predates FA38 | `TestClientCallDeadlineKeepsSession` (legacy and modern subcases) |
| FA38d-1 (new) | Legacy HTTP session: a call ends because only the request's HTTP context ended (`Client.Timeout`), while the caller's own context is still alive. go-sdk sends no `notifications/cancelled`, so the server keeps running the handler, and Close's DELETE waits behind it | The owner chose "Library sends the cancel". On a legacy session, whenever one of the client's own requests ends by its context before the response arrives, the library sends `notifications/cancelled` for that request ID itself. It is sent exactly once: the library claims the ID first and answers go-sdk's duplicate locally with 202. It is never sent for a response the client is returning to a server request; a reply POST ended by `Client.Timeout` fails only that reply, and the session survives. It is never sent on a modern connection, where a closed stream already cancels (EI14). The notice is sent off the caller's path, so it never delays the call's return or Close. The abandoned work stops, and Close succeeds | `TestClientCallDeadlineKeepsSession/legacy/client-timeout`, `TestClientTimeoutSendsCancelOnce` |
| FA38e (new) | An FA38a or FA38b interruption on any client operation, including `Subscribe`, `Unsubscribe` and the legacy `Probe`/ping | Every operation classifies it the same way: `ErrTransport` with an `ErrInterrupted` cause, never `ErrToolCall` | `TestClientOperationsClassifyInterruption` |

## Binary delivery amendment 2026-12-10

[GitHub issue 1](https://github.com/maccavelli/go-mcp-lib/issues/1), owner ruling 2026-12-10. This is the same topic as FA14: a large payload is a resource link plus bounded reads, and the library does not grow a logging channel. The 2026-11-29 FA29 sentence stays in the table above. The FA29 row in this section is the amendment, not a replacement of that sentence.

Issue 1 asked `ImageResult` to reject an encoded frame over `FrameBytes`. The owner ruled that the helper only builds one `ImageContent` block and does not check frame limits. FA21 rejects an oversized image result per request and the session survives. `TestImageResultOversizePerRequest` proves that. The helper does not.

Part reads are tests and a comment next to `Limits`. There is no split helper. Consumers own the URI scheme. Issue 1 says 13,981,016 base64 characters do not fit in 16 MiB. That sentence is not adopted. FA42 records the counts.

FA14's outcome is unchanged. `TestNoLogHandlerAPI` and `TestClientIgnoresLegacyLogNotification` are named on that row and are absent from every `*_test.go` at `d3e08cc`. The search that established the absence also matched `TestResultHelpers` (`mcp/consumer_api_test.go:354`) and `TestOutboundOversizePerRequest` (`mcp/oversize_test.go:85`). The PLAN deviation of this date schedules the two missing tests in Phase 8.

Checked at `d3e08cc` before this amendment: `ServerSession` has no `Log` (`mcp/session.go:13-15`, methods from line 23). `LoggingMessageNotification` is `protocol/owned.go:2759` and its params type is line 2779 (issue 1 cited 2758 and 2778). `go.mod` and `*.go` contain neither `hfsc` nor `LegacyLog`.

* Good, because a payload that does not fit one frame can move as a link and part reads, on the path FA14 already chose.
* Bad, because `ImageResult` will build an image block that FA21 then rejects. The caller learns at send time.

| Row | Condition | Outcome | Test |
| :--- | :--- | :--- | :--- |
| FA29 (amended) | Building a tool result with the helpers FA29 allows | decided 2026-12-10 (owner) — `TextResult`, `JSONResult` and `ErrorResult` stay as decided on 2026-11-29. `ImageResult` and `ResourceLinkResult` are added to that set. The historical sentence is not rewritten. FA39 and FA40 specify the new helpers. `TestResultHelpers` still covers the original three. | `TestResultHelpers` (P2); FA39 and FA40 (P8) |
| FA39 | A caller builds a tool result that is one image | decided 2026-12-10 (owner) — `mcp.ImageResult(mimeType, data string)` returns one `ImageContent` block (`type` `image`, base64 `data`, `mimeType`) and no other block. The helper does not read `FrameBytes` and does not truncate `data`. An error from the helper, if construction of the block fails, is not a limit rejection. An encoded result over the call's `FrameBytes` is FA21: a per-request error, and the session survives. The test proves the rejection. The helper does not. *Annotated 2026-12-20 (owner rulings O1, O2 and V53 of [0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md](0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md), rows V02 to V08, V46, V56):* the helper now also rejects empty `data`, non-canonical base64 and a `mimeType` that does not parse or is not an `image/` type, each as `ErrProtocol` with a nil result. A block over 4 MiB is built, and over the call's `FrameBytes` it fails that request at send (FA21); construction fails only above the 64 MiB in-process bound, with `ErrProtocol`. The decision above stands as written on 2026-12-10. | `TestImageResultOneBlock`, `TestImageResultOversizePerRequest` (P8) |
| FA40 | A caller builds a tool result that points at a payload | decided 2026-12-10 (owner) — `mcp.ResourceLinkResult(link, summary)` returns one `resource_link` block plus a short text block. `link.Type` is `resource_link`. URI, name, mimeType and size are the caller's. SHA-256 lives in the link's `_meta` and stays on the result link. The helper never pastes that digest into the text as the only copy. The result contains no file bytes. The summary may name the URI. *Annotated 2026-12-20 (owner rulings O1 and O2 of [0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md](0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md), rows V10 to V18, V56):* the link's `uri` must be absolute, its `mimeType`, when present, must parse in the `type/subtype` form, and its `size`, when present, must be an integer; each rejection is a nil result and `ErrProtocol`. The summary is always a block, invalid UTF-8 becomes U+FFFD, and a summary over the 64 MiB in-process bound is `ErrProtocol`. The decision above stands as written on 2026-12-10. | `TestResourceLinkResult` (P8) |
| FA41 | A handler registered with `AddResource` or with `AddResourceTemplate` returns `BlobResourceContents` | decided 2026-12-10 (owner) — `ClientSession.ReadResource` returns that blob, the same URI and the same `mimeType`. A JPEG fixture never comes back as text. Both registration paths are in the tests. Consumers own the URI scheme. | `TestBlobResourceRoundTrip`, `TestBlobResourceTemplateRoundTrip` (P8) |
| FA42 | A blob whose base64 form exceeds `FrameBytes`, and the same bytes offered as two part reads; frame arithmetic written next to `Limits` | decided 2026-12-10 (owner) — tests and documentation only. No split helper. The single read fails per request (FA21) and the session survives. The two part reads succeed and concatenate to the original bytes. The test registers the parts. Consumers own the URI scheme. On `transport.Limits` and `transporthandle.Limits`, document: default frame 4 MiB (`4 << 20` in `codec.DefaultBounds` and `resolveLimits`); base64 expansion is 4/3; an explicit `FrameBytes` may be set up to 16 MiB without permission, and `AllowLargeFrames` permits up to the 64 MiB hard cap (`resolveLimits`); on HTTP server-sent events `EventBytes` also bounds the payload (4 MiB default, 8 MiB without permission, 16 MiB hard cap with `AllowLargeEvents`). A 10 MiB image is 10,485,760 bytes and 13,981,016 base64 characters. That does not fit in 4 MiB (4,194,304). It is 2,796,200 bytes under 16 MiB before the JSON wrapper, so an explicit 16 MiB frame (and, on HTTP SSE, an `AllowLargeEvents` event limit) can hold it in one read; a payload above roughly 12 MiB does not fit even there. Part reads stay the supported path: they work at the default limits and at every size. Raising limits is a documented configuration, not a substitute (owner, 2026-12-10). *Annotated 2026-12-20 (owner ruling O2 of [0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md](0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md), rows V44 to V51):* the sentence that an explicit 16 MiB frame "can hold it in one read" is now true: in-process encoding and decoding follow `FrameBytes` up to the 64 MiB hard cap, so a block over 4 MiB is no longer rejected at construction. The `Limits` comments were rewritten to say so, and to add the receiver rule, `StdioWithLimits` and the value cap. The decision above stands as written on 2026-12-10. | `TestBlobReadOversizePerRequest`, `TestBlobPartReadsConcatenate` (P8) |
| FA43 | A server API that emits `notifications/message` | decided 2026-12-10 (owner) — guard. No `ServerSession.Log` and no other sender of `notifications/message`. `LoggingMessageNotification` stays a protocol type, not a server API. A sender would reverse FA13 and FA14. | `TestNoLoggingSender` (P8) |
| FA44 | A client option or handler for legacy `notifications/message`, including HFSC reassembly | decided 2026-12-10 (owner) — guard. No `ClientOptions.LegacyLog`. No handler reassembles HFSC stream or finalize frames. FA14 option A stays rejected. | `TestNoLegacyLogOption` (P8) |
| FA45 | This module's dependency graph | decided 2026-12-10 (owner) — guard. No dependency on `mcplib/hfsc` and no import of an hfsc package. At `d3e08cc`, `go.mod` and `*.go` contain neither `hfsc` nor `LegacyLog`. | `TestNoHFSCDependency` (P8) |

## Fleet relocation amendment 2026-12-13

Status: **accepted** (2026-12-13). The owner, verbatim: "accept these". ~~**proposed**.~~ No row is open. ~~FR60 and FR61 are open.~~ (Pass 1, 2026-12-13.) Record pass 2 (2026-12-13)
records the owner's rulings on FR60 and FR61 and four more (section "Owner rulings (record pass 2), 2026-12-13"), and
resolves the missing-case review's findings as decided rows. The amendment becomes `accepted` only when the owner
accepts it; by FR05 it is accepted and pushed before magictools 0048 Phase 1. The record's other rows keep their
status.

*Record pass 3, 2026-12-15.* The owner directed: "ground the madr/plans in facts and the current repo states. ensure
the plans are actionable, detailed, and comprehensive, grounded in the facts and the madr. ensure the madr is accurate
and updated. get positioned so we can execute this move." Re-grounded, read-only, at `ce43c67` (`main` equal to
`origin/main`, tree clean). Moved or changed citations are struck and re-cited in place; the owner's ruling of
2026-12-15 on the order of 0022 and Phase 9 is row FR62 (section "Owner rulings (record pass 3), 2026-12-15"). No row
is open; the amendment stays `accepted`.

*Record pass 4, 2026-12-15.* Records only, after a second missing-case review of both repositories' records. The owner
ruled four questions in magictools' 0048 (`0048-MADR-relocate-the-fleet-module-from-go-mcp-lib-into-magictools.md`,
section 12, rows C11, E7, P8 and G21). One reaches this record: **P8**, "Annotated (Recommended)" (owner, 2026-12-15):
`fleet/v0.2.0` is an annotated tag, so `git ls-remote` prints the tag object's SHA, not the commit's. FR50 (1) and FR59
are amended in place, annotated and not rewritten, to the two-line, peeled read; FR50 (2) takes 0048's single
300-second wait for `@latest`; FR21 gains a plant; Phase 9's row-to-check map gains the rows it left out (FR06 to FR08,
FR30, FR32, FR40 to FR43); and the cross-repository order states how this repository commits (below). The other three
rulings change magictools only (the consistency table lists them). No row is open; the amendment stays `accepted`.

*Phase 9 pass 2, 2026-12-15.* Phase 9 pass 1 stopped on two deviations (PLAN execution record); the owner ruled both on
2026-12-15. "Teach inventory-check" is row FR63 (section "Owner rulings (Phase 9 pass 2), 2026-12-15"), annotated into
FR12 and FR53; "Fleet module only (Recommended)" is annotated into FR33. No row is open; the amendment stays
`accepted`.

FA16 put mcplib's fleet helpers in the nested module `github.com/maccavelli/go-mcp-lib/fleet` (owner, 2026-11-29).
PLAN Phase 4 built it, and PLAN Phase 5 tagged it `fleet/v0.1.0` together with the root `v0.1.0`, both at
`e63626a`. The owner has since directed that fleet move into `mcp-server-magictools` and grow there: HFSC
(magictools `0044-MADR-build-hfsc-into-fleet-as-the-large-content-engine.md`, row P11) and CSSA (magictools
`0046-MADR-build-cssa-into-fleet-as-the-telemetry-and-logging-engine.md`, row Q27) are both blocked on the move. The
mechanical evidence is magictools `0043-REPORT-relocate-the-fleet-module-from-go-mcp-lib-into-magictools.md`
(scratch clones E1–E6, removal inventory, effort). That report decides nothing. Magictools record 0048 will decide
the move itself and the new module path. This amendment decides go-mcp-lib's side: FA16 is superseded, and the
module leaves this repository in a removal phase (PLAN Phase 9) once the move has landed.

In this section, **the new fleet path** means the module path magictools 0048 decides. magictools 0044 proposes
`github.com/maccavelli/mcp-server-magictools/fleet`. **The fleet module** means `github.com/maccavelli/go-mcp-lib/fleet`.

### Grounding, 2026-12-13 (`8df5892`, `main` equal to `origin/main`)

| Subject | Observation | Evidence |
| :--- | :--- | :--- |
| Module | `module github.com/maccavelli/go-mcp-lib/fleet`, `go 1.27.5`, `require github.com/maccavelli/go-mcp-lib v0.1.0`, `replace github.com/maccavelli/go-mcp-lib => ../` | `fleet/go.mod:1,3,5,24` |
| Tree | 22 tracked files in four packages (`diagnostics`, `orchestrator`, `recall`, `stdio`) plus `closure_test.go`, `doc.go`, `go.mod`, `go.sum` and the go-sdk v1.6.1 recall fixture as `.txt` files | `git ls-files fleet` |
| Tests | 40 `func Test*`, `TestMain` included: closure 2, diagnostics 12, orchestrator 6, recall 18, stdio 2. `tools/test-inventory.json` `modules.fleet` lists 39, every one except `TestMain` | a count of `^func Test\w*\(` per `fleet/**/*_test.go`; the inventory's `modules` keys and lengths |
| Tags | `v0.1.0` and `fleet/v0.1.0`, both lightweight, both at `e63626a`. No other tag | `git tag -l --format` |
| Sources since the tag | Only `fleet/go.mod` changed: 0020 moved it to `go 1.27.5` and removed its `toolchain` line | `git diff --stat fleet/v0.1.0 HEAD -- fleet`: `fleet/go.mod \| 4 +---`, one file |
| Gate wiring | `MODULES`, `TEST_TIMEOUTS` and `RACE_TIMEOUTS` carry a `fleet` key; `check_fleet` selects `validate_fleet` | `scripts/gate_common.py:16-18,28-29,236,265-267,287` |
| Layout gate | The module inventory is exactly root, `cmd/mcpgen` and `fleet`; a core import of fleet is forbidden; `validate_fleet` holds fleet's core imports to `mcp`, `codec`, `protocol`, `transport` | `scripts/library_layout.py:14-22,50-51,78-79,95-111` |
| Reviewed replacement | The fleet `replace` is the only reviewed one | `scripts/prepare.py:126-128` |
| Profile | `modules.fleet` (`:12`); `modules.independent` inputs and acceptance (`:361,365`); `modules.dependencies` acceptance and control (`:378-379`); the `fleet` keys of `test-timeout` and `race-timeout` (`:665,671`) | `tools/cicd-profile.json` |
| Host-fleet wiring, a different meaning of the word | The `fleet` route of the roles (`:34,44,54`), the `fleet` adapter section (`:646-650`), `fleet.lifecycle` (`:574-583`), `TestLC11FleetRunners`, `TestCI07FleetLifecycle`, and the run-heavy wording in `scripts/cicd_runtime.py`, `scripts/make_tasks.py`, `scripts/preflight.py` name the build-host fleet, not the module | `git grep -n -i fleet` over `scripts/` and `tools/` |
| Script tests naming the module | `scripts/test_gate.py:400`; `scripts/test_make_tasks.py:43-45,102,111,126,143-145,` ~~`266-337`~~ *record pass 3:* `280-351` (class `TestFleetModuleSelection` `:280` to the next class at `:356`; +14, from 0023's test at `:154-166`); `scripts/test_library_layout.py:67-71,147-173` (*record pass 3:* inside `test_fleet_internal_import_live`, `:156-174`); `scripts/test_cicd_contract.py:178,467,569-572,733,795,863`. *Record pass 3:* also the module count in `scripts/test_cicd_contract.py:438` (`4 * 1 * 3`, "times three modules") and `:453` (`4 * 2 * 3`), found by `git grep -n -i "three modules"` | the same search |
| Docs naming the module | `docs/architecture.md:5-6,25-29,38-40,58-61,146-147,161-162`; `docs/guides/migrate-from-mcplib.md:3-6,16-26`; `docs/guides/runtime-import-migration.md:10,21-22`; `CHANGELOG.md:8-13` (module list) and `:146-152` (the v0.1.0 history). *Record pass 3:* also `docs/guides/runtime-import-migration.md:32` ("all three modules") and `tools/cicd-profile.json:416` (`native.matrix` evidence, "times three modules") | `git grep -n -E 'go-mcp-lib/fleet\|fleet/v0'` outside the records; *record pass 3:* `git grep -n -i -E "three modules"` outside the records |
| Core imports of fleet | None. No Go file outside `fleet/` names `go-mcp-lib/fleet`; the layout gate forbids it | the same search; `scripts/library_layout.py:78-79` |
| Consumer | `mcp-server-duckduckgo` requires `go-mcp-lib v0.1.0` and `go-mcp-lib/fleet v0.1.0` (`go.mod:11-12`). Seven Go files import `fleet/diagnostics`, `fleet/orchestrator` or `fleet/stdio`. No other `go.mod` in the local fleet checkout requires either module | the 2026-12-13 read-only assessment |
| magictools | No `fleet/` directory yet, and no requirement on go-mcp-lib | the same assessment; *record pass 3:* held at magictools `dcf4d44` (one `go.mod`, the root's; no `go-mcp-lib` string in it); `github.com/maccavelli/mcp-server-magictools/fleet` lists no version through the proxy or `GOPROXY=direct` |
| 0019 | `proposed`; its fix `53010eb` is on `main` and untagged | [0019-MADR-accept-a-legacy-ping-that-carries-no-params.md](0019-MADR-accept-a-legacy-ping-that-carries-no-params.md); `docs/README.md:47-48` |
| 0020 | `accepted`; PLAN open only for the WSL leg of `make preflight` (S32). S18's evidence is a receipt certifying "twelve `test` cells (four environments times one compiler times three modules)". S11 and S14: the 1.27.5 floor reaches consumers with the next root or `fleet` tag. *Record pass 3:* S33 (`:445`) is now decided and carried by [0022-MADR-make-wsl-linux-preflight-role-non-required.md](0022-MADR-make-wsl-linux-preflight-role-non-required.md); 0020 closes on one three-host `make preflight` after 0022's build | [0020-MADR-move-go-toolchain-pin-to-1-27-5.md](0020-MADR-move-go-toolchain-pin-to-1-27-5.md) rows S11, S14, S18, S32, S33 |
| magictools 0033 U10 | Proposes `fleet/presentation` "in the `fleet` module (`github.com/maccavelli/go-mcp-lib/fleet`, FA16)". go-mcp-lib holds no such package and no record of the proposal | magictools `0033-MADR-standardize-the-sub-server-contract-on-declared-schemas-from-go-types.md:201-205,228-229,238-240`; `git grep -n -i -E 'fleet/presentation\|STD-HOME\|U10' -- docs` is empty |
| Preflight | Qualifies the exact `HEAD` commit | `scripts/preflight.py:4,129` |

### Decision Drivers for the amendment

* The owner's direction that fleet lives and grows in magictools.
* One canonical copy of each fleet package. Two copies drift.
* No core API is lost: the moved module still requires go-mcp-lib's root module.
* An importer pinned to `fleet/v0.1.0` keeps building.
* The 0002 architecture holds: go-mcp-lib composes go-sdk.

### Considered options for fleet's home

* A — mcp-server-magictools, at the new fleet path; go-mcp-lib removes its copy after the move (chosen by the owner's
  rulings below).
* B — keep FA16: fleet stays in go-mcp-lib, and magictools requires it.
* C — both: magictools copies fleet and go-mcp-lib keeps its copy until it resumes.

Arguments:

* Good, A, because HFSC and CSSA are built where they are released, and no second copy drifts.
* Bad, A, because go-mcp-lib does gate surgery while paused, and duckduckgo must change its import path.
* Bad, B, because every HFSC and CSSA change would wait on a go-mcp-lib release, against the owner's direction.
* Bad, C, because two canonical copies drift, and an accepted FA16 would contradict the tree (magictools
  `0036-REPORT-move-fleet-integration-into-magictools.md` advises against two copies).

### Owner rulings, 2026-12-13

Decision-maker: the owner. Each ruling is quoted verbatim.

| ID | Subject | Outcome | Test or check |
| :--- | :--- | :--- | :--- |
| FR01 | go-mcp-lib scope | decided (owner, 2026-12-13): "Resume it for this move only (Recommended)". The standing pause on active development (coordinator `fleet/rulings.md:38-44`) is lifted for the fleet move only: this amendment, PLAN Phase 9~~, and the FR60 tag if FR60 selects one~~ (struck, record pass 2: FR60 ruled no tag). Everything else stays paused: Phase 6, 0019 Phase 4, 0020's WSL leg (out of test rotation by FR07; record pass 2 annotates 0020 by that ruling), a new root tag | Phase 9's file list: `git diff --name-only <pre-removal>..<removal>` names only paths in that list |
| FR02 | Order | decided (owner, 2026-12-13): "Amend go-mcp-lib's record first (Recommended)". (1) This record commit, with FA16 superseded, lands before any magictools code. (2) The magictools move lands under magictools 0048 and tags `fleet/v0.2.0`. (3) go-mcp-lib runs Phase 9. **Record pass 2 (FR05):** step (1) means the commit that sets this amendment `accepted`, pushed, before magictools 0048 Phase 1 | ~~this record's commit is on go-mcp-lib's `origin/main` before magictools' first fleet commit~~ FR05's check; Phase 9 step 0 records both commit dates and refuses to start without FR50's evidence |
| FR03 | Versions | decided (owner, 2026-12-13): "Start at v0.2.0". The moved module starts at `fleet/v0.2.0` under the new fleet path. go-mcp-lib creates no fleet tag at the old path~~ other than the one FR60 may select~~ (struck, record pass 2: FR60 ruled no tag) | after Phase 9: `git tag -l 'fleet/*'` lists only `fleet/v0.1.0`~~, plus `fleet/v0.1.1` only if FR60 selects A or C~~ |
| FR04 | go-sdk | decided (owner, 2026-12-13), verbatim: "hell no, we will not be removing mcp go-sdk from go-mcp-lib, it will continue to exist to provide the sdk with enhanced and expanded functionality and optimizations. removing the go-sdk from go-mcp-lib should never, ever have been in scope. infact, mcp-server-magictools will migrate from mcplib to go-mcp-lib to support its mcp protocol functionality as part of its own refactoring, and mcp-server-magictools will not import the go-sdk directly, rather, leverage go-mcp-lib." This bounds go-mcp-lib's architecture: go-sdk stays a dependency of the root module for good, as 0002 chose. No record, phase or gate of this repository may plan its removal. magictools reaches the MCP protocol through go-mcp-lib and imports no go-sdk package directly; that is magictools' own record | after Phase 9, in the root module with `GOWORK=off GOFLAGS=-mod=readonly`: `go list -m github.com/modelcontextprotocol/go-sdk` exit 0; `git diff --exit-code <pre-removal> -- go.mod go.sum` exit 0 |

### Rows superseded

| Row | Amended outcome | Test or check |
| :--- | :--- | :--- |
| FA16 (superseded) | decided (owner, 2026-12-13, FR01–FR03): fleet's home becomes mcp-server-magictools, at the new fleet path. go-mcp-lib keeps no fleet module after Phase 9. The 2026-11-29 row is annotated, not rewritten. Its test `TestCoreClosureExcludesFleet`, and `TestFleetModuleRequiresRoot`, leave with the module; magictools 0048 replaces them on its side | FR10, FR25 and FR54 replace them on this side |
| FA17 | unchanged and moved: the signal stays a prefixed `_meta` key "wherever FA16 lands", now magictools. Its tests move with the module | magictools 0048 |

### What leaves go-mcp-lib

| ID | Input or state | Outcome | Test or check |
| :--- | :--- | :--- | :--- |
| FR10 | The `fleet/` tree | decided: all 22 tracked files are deleted, the `.txt` recall fixture included | `git ls-files fleet` prints nothing; `fleet` does not exist in the tree |
| FR11 | Gate wiring | decided: the `fleet` keys leave `MODULES`, `TEST_TIMEOUTS` and `RACE_TIMEOUTS`; `check_fleet` and `validate_fleet` are deleted; the module inventory becomes root and `cmd/mcpgen` only, with the message saying so; `REVIEWED_REPLACEMENTS` becomes empty, so a `replace` in any module fails preparation | red first (Phase 9 step 3): a module-selection test that expects `[runtime, generator]` and rejects `--module fleet`; a layout test that plants `fleet/go.mod` and expects the two-module message; a preparation test that fails any `replace` |
| FR12 | Test inventory | decided: `modules.fleet` (39 entries) and its key are deleted. `runtime` (322) and `generator` (130) are unchanged | `make inventory-check` exit 0; the inventory's `modules` keys are exactly `runtime` and `generator`, with 322 and 130 entries. *Phase 9 pass 2, 2026-12-15 (FR63):* `make inventory-check` did not read `tools/test-inventory.json` before (PLAN, Phase 9 deviation 1); FR63 makes it refuse a key set other than `gate_common.MODULES`, so a leftover `modules.fleet` fails it |
| FR13 | CI/CD profile | decided: `modules.fleet`, the fleet module in `modules.independent` inputs, and the `fleet` keys of `test-timeout` and `race-timeout` are deleted. The acceptance and control names of `modules.independent` and `modules.dependencies` follow the renamed tests (FR15). *Record pass 3:* after 0022's build (FR62), the `native.matrix` evidence string (`:416` at `ce43c67`) counts environments times compilers times modules; Phase 9 changes only its module factor, from three to two, and touches no field 0022 owns (`wsl-linux` `applicability` and `reason`) | the profile ledger check (`cicd_profile.ledger_errors`, *record pass 3:* `scripts/cicd_profile.py:150`) reports nothing, through `make gate-selftest` |
| FR14 | Host-fleet wiring | decided: stays. It names build hosts, not the module (grounding) | after Phase 9, the profile still has the `fleet` adapter section, `fleet.lifecycle`, and the `fleet` route on its roles |
| FR15 | Script tests naming the module | decided: each case is re-expressed for two modules. No assertion is dropped without a replacement: a case that asserted fleet's presence asserts its absence or rejection. `TestFleetModuleSelection` becomes `TestModuleSelection`; `test_prepare_accepts_only_reviewed_fleet_replacement` becomes `test_prepare_rejects_every_replacement`; `test_gate.py:400` loses `fleet/recall/testdata/legacyrecall`. The test-method count of each script test file before and after is recorded. *Record pass 3:* the cell counts of `TestLC08HonestReadiness` (`scripts/test_cicd_contract.py:438`, `:453` at `ce43c67`) lose their module factor of three for two. Against the profile after 0022's build (three required roles, FR62) that is `3 * 1 * 3` to `3 * 1 * 2` (9 to 6 `test` cells, as 0022 W03 states) and `3 * 2 * 3` to `3 * 2 * 2`, with the messages saying two modules; the race cells go from 9 to 6 likewise. The `missing-module` plant (`:467`, which removes a `fleet` result) is re-pointed at a module that remains. Counts at `ce43c67`: `test_gate.py` 31, `test_make_tasks.py` 26, `test_library_layout.py` 12, `test_cicd_contract.py` 48 test methods; Phase 9 re-counts after 0022's build | `make gate-selftest` exit 0; the counts in the execution entry |
| FR16 | Docs | decided: `docs/architecture.md`, both guides and the `CHANGELOG.md` module list describe two modules. `migrate-from-mcplib.md` keeps its core rows and points every fleet row to the new fleet path at `fleet/v0.2.0`. `CHANGELOG.md` gains an Unreleased "Removed" entry naming the new fleet path and go-mcp-lib's last fleet tag. Its v0.1.0 history stays. Decision records and reports are not edited, except this record's own pair. *Record pass 3:* also `docs/guides/runtime-import-migration.md:32` ("all three modules") and `docs/architecture.md:61` and `:161` ("three modules"); `CHANGELOG.md:161,163` ("all three modules") are v0.1.0 history and stay. `docs/architecture.md:176` is 0022's line (W12), not Phase 9's | `git grep -n -E 'go-mcp-lib/fleet\|fleet/go\.mod' -- ':!docs/decisions' ':!docs/reports' ':!CHANGELOG.md'` prints nothing (exit 1, after a control match proves the pattern); `make docs-check` exit 0 |

### What stays in go-mcp-lib

| ID | Input or state | Outcome | Test or check |
| :--- | :--- | :--- | :--- |
| FR20 | Root and `cmd/mcpgen` modules | decided: unchanged by Phase 9: no `go.mod` or `go.sum` line moves, and go-sdk v1.8.0 stays (FR04) | `git diff --exit-code <pre-removal> -- go.mod go.sum cmd/mcpgen/go.mod cmd/mcpgen/go.sum` exit 0 |
| FR21 | The core API the moved module uses (public `mcp`, `protocol`, `transport` identifiers) | decided: Phase 9 deletes no exported core identifier. The moved module requires the root module, so go-mcp-lib stays its dependency | `git diff --exit-code <pre-removal> -- '*.go' ':!fleet'` exit 0; `TestOwnedPublicAPI` (`mcp/api_external_test.go`) passes unchanged. *Record pass 4 (review nit; it had no plant):* plant, on a scratch copy of the candidate: one exported identifier deleted from a root `.go` file outside `fleet/` (the `mcp` package, say), so that the same `git diff --exit-code` exits 1 naming that file. `TestOwnedPublicAPI` is not pinned as failing on it: the plant's result is the `git diff` exit status |
| FR22 | Tags `v0.1.0` and `fleet/v0.1.0` | decided: never moved and never deleted (PLAN Rollback). An importer of `fleet/v0.1.0` keeps resolving it | before and after Phase 9: both resolve to `e63626a` locally and in `git ls-remote --tags origin` |
| FR23 | 0016's history of the module | decided: FA16's row, Phase 4 and the execution entries are annotated, not rewritten | `git diff` of the pair shows only additions and the two annotations |
| FR25 | A later import or requirement of either fleet module by this repository | decided: the layout gate keeps its forbidden-import rule (`scripts/library_layout.py:78-79`) for the old path and adds the new fleet path, which requires the root module and would make a cycle. It also rejects a `require` of either fleet module in any `go.mod` of this repository | red first: layout tests with plants on scratch copies, a core package importing `go-mcp-lib/fleet/stdio`, one importing the new fleet path, and a root `go.mod` requiring either module; each fails with a named reason |

### Consumer notice: mcp-server-duckduckgo

| ID | Input or state | Outcome | Test or check |
| :--- | :--- | :--- | :--- |
| FR30 | What go-mcp-lib does for duckduckgo | decided: go-mcp-lib edits nothing in duckduckgo ("It does not edit another repository", Consumer order above). duckduckgo moves `go.mod:11-12` and its seven Go files to the new fleet path under its own record. go-mcp-lib supplies the kept tag (FR22) and the migration-guide pointer (FR16)~~, and the notice FR60 selects~~ (struck, record pass 2: no tag; the notice is the `CHANGELOG.md` entry, the guide and the coordinator follow-up). The coordinator carries the duckduckgo follow-up. Under the greenfield ruling (FR06) go-mcp-lib does no backward-compatibility work for it | Phase 9's diff names no path outside this repository; the handoff names the follow-up |
| FR31 | duckduckgo still pinned to `fleet/v0.1.0` after the removal | decided: it keeps building. The tag and the published module are untouched (FR22) | after the owner's push: in a scratch clone of duckduckgo at its HEAD, with `GOWORK=off`, `go mod download github.com/maccavelli/go-mcp-lib/fleet@v0.1.0` exit 0 and `go build ./...` exit 0 |
| FR32 | duckduckgo raises the root module but keeps `fleet/v0.1.0` | decided: minimal version selection builds `fleet/v0.1.0` against the newer root. Phase 9 removes no identifier it uses (FR21). A later root tag's own record compiles `fleet/v0.1.0` against its candidate while any consumer still requires it | that tag record's check; nothing in Phase 9 |
| FR33 | duckduckgo's `go` line against `fleet/v0.2.0` (added in record pass 2; review X13) | decided (owner ruling FR06, greenfield): duckduckgo declares `go 1.27.0` and `toolchain go1.27.4` (its `go.mod:3,5`); `fleet/v0.2.0` declares `go 1.27.5`, so taking it raises duckduckgo's `go` line. That is duckduckgo's own record's work, on its own timeline. Its pin on `fleet/v0.1.0` at the old path keeps building meanwhile (FR31). go-mcp-lib does no backward-compatibility work | FR31's scratch build; Phase 9 step 0 reads duckduckgo's `go.mod:3,5` and records them. *Phase 9 pass 2, 2026-12-15 (PLAN Phase 9 deviation 2; owner, verbatim: "Fleet module only (Recommended)"):* step 0's dependants stop applies to importers of the fleet module only: duckduckgo is expected and no other module may import `github.com/maccavelli/go-mcp-lib/fleet`. Importers of the root module, such as magictools' moved `fleet/go.mod:5`, are expected and allowed (FR21) and are recorded, not a stop |

### Interplay with other records

| ID | Record | Outcome | Test or check |
| :--- | :--- | :--- | :--- |
| FR40 | 0019 (`proposed`; `53010eb` on `main`, untagged) | decided: Phase 9 cuts no root tag and no fleet tag, so 0019's fix stays unpublished. ~~A `fleet/v0.1.1` tag, if FR60 selects one, versions only the fleet module: its `go.mod` still requires root `v0.1.0`, so it publishes none of 0019's code~~ (struck, record pass 2: FR60 ruled no tag) *Annotated 2026-12-20 (owner ruling O4 of [0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md](0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md), row V28, verbatim "Let 0019's built rows ship (Recommended)"):* the statement that 0019's fix stays unpublished is superseded for `v0.2.0`, which tags `main` as it stands and lists the tolerance under Fixed in the CHANGELOG. The decision above stands as written. | ~~`git show fleet/v0.1.1:fleet/go.mod` requires `github.com/maccavelli/go-mcp-lib v0.1.0`;~~ `git tag -l 'v*'` is unchanged and `git tag -l 'fleet/*'` lists only `fleet/v0.1.0`, before and after Phase 9 |
| FR41 | 0020 S11 and S14 (the 1.27.5 floor rides the next root or `fleet` tag) | ~~decided: a `fleet/v0.1.1` tag would be that next fleet tag and carries `go 1.27.5`. That is a cost of FR60 A and C, recorded there~~ decided (record pass 2): no fleet tag is cut at the old path (FR60), so S11 and S14's "next `fleet` tag" never comes here. The 1.27.5 floor reaches fleet consumers through `fleet/v0.2.0` at the new fleet path, whose `go.mod` says `go 1.27.5` (magictools 0048 row M4); duckduckgo's consequence is FR33. The root floor still rides the next root tag, which is not this phase's | ~~`git show fleet/v0.1.1:fleet/go.mod` line 3~~ magictools 0048 M4's `go-line` check; FR40's tag listing |
| FR61 | 0020 S18 (receipt of twelve cells, three modules) with its WSL leg still open | ~~**open** (below)~~ decided (owner, 2026-12-13, record pass 2; ruling quoted in FR07): Phase 9 does not wait for 0020's WSL leg. WSL is out of test rotation; 0020's S18 and PLAN carry the annotation, written in record pass 2, not in Phase 9 | Phase 9 step 0: 0020's MADR holds the "Amendment, 2026-12-13 (WSL out of test rotation)" section (*record pass 3:* its heading at `ce43c67` is "Amendment, 2026-12-13 (WSL out of test rotation; proposed while S33 is open)", `0020-MADR-move-go-toolchain-pin-to-1-27-5.md:174`; the check matches the heading by that prefix); Phase 9's diff names no 0020 file |
| FR42 | magictools 0033 U10 (`fleet/presentation` proposed in the fleet module) | decided: superseded on go-mcp-lib's side. No `fleet/presentation` package is built here. go-mcp-lib does not edit magictools: annotating U10 is magictools 0048's work (magictools 0043, D7 item 5) | Phase 9 step 0: no `presentation` package exists under `fleet/` |
| FR43 | The owner's `docs/reports/0021-REPORT-owned-schema-types-and-sdk-bridge.md` | out of scope: the owner's report. It was untracked at `8df5892` and the owner committed it alone as `4108971` while this amendment was drafted. Phase 9 does not edit it | `git diff --name-only <pre-removal>..<removal>` does not name it |

### Missing cases

| ID | Input or state | Outcome | Test or check |
| :--- | :--- | :--- | :--- |
| FR50 | `fleet/v0.2.0` absent at magictools, present only in a local clone, or resolvable but not good | decided: Phase 9 does not start. Only the tag on magictools' origin counts, ~~and it must resolve as a module~~ and it must pass **the P2 evidence**, defined once in magictools 0048 row P2 and amended in record pass 2 (review X8, K3): (1) ~~`git ls-remote --tags <magictools origin> refs/tags/fleet/v0.2.0` prints exactly one line, whose SHA equals the one 0048 Phase 3 recorded (FR59)~~ *record pass 4 (0048 row P8, annotated tag):* `git ls-remote --tags <magictools origin> refs/tags/fleet/v0.2.0 'refs/tags/fleet/v0.2.0^{}'` prints exactly two lines, the tag object's SHA and the peeled commit's SHA (the `^{}` line), and each equals the one 0048 Phase 3 recorded under that name (FR59); (2) in an empty scratch module, with `GOPROXY=https://proxy.golang.org`, `GOSUMDB=sum.golang.org`, `GOPRIVATE`, `GONOPROXY` and `GONOSUMDB` empty, `GOFLAGS=-mod=mod` and `GOWORK=off`: `go list -m <new fleet path>@v0.2.0` prints exactly `github.com/maccavelli/mcp-server-magictools/fleet v0.2.0`; `go list -m -retracted -json <new fleet path>@v0.2.0` has no `Retracted` field; `go list -m -json <new fleet path>@latest` names `v0.2.0` or a later version that itself passes (1) and (2) (*record pass 4, 0048 P2(2):* read once; when stale, one bounded wait of 300 seconds and one more read; stale once is not a deviation, stale twice stops step 0); (3) 0048's `fleet_consumer_smoke.py --version fleet/v0.2.0`, case `consumer-tagged`, ok | Phase 9 step 0 runs (1) to (3) with that environment; plant: the same commands at `v0.9.9`, a version that exists at neither path, fail at resolution with a message naming `v0.9.9` |
| FR51 | ~~`fleet/v0.1.1` absent when FR60 A or C was selected~~ | ~~decided: the removal commit waits until that tag is on origin~~ struck (record pass 2): FR60 ruled no tag | ~~`git ls-remote --tags origin refs/tags/fleet/v0.1.1` prints one line before step 4~~ — |
| FR52 | The gate before and after the removal | decided: the same gate commands run on the last pre-removal `HEAD` (three modules) and on the removal candidate (two modules), with every exit status and log path recorded. Both exit 0; the after-run has no fleet lane | `make pre-add-check`, `make inventory-check`, `make gate-selftest`, `make coverage-check`, `make docs-check`, `make check-records`, `make markdownlint`: exit 0 on both; the after-run logs name no lane ending in `.fleet` (such as `coverage.fleet`), where the before-run does |
| FR53 | A partial removal (tree gone and wiring left, or the reverse) | decided: the removal is one commit holding FR10–FR16 together. A partial state fails the gate | plants on scratch copies: `fleet/` restored with the wiring removed fails the layout gate; the `fleet` key restored in `MODULES` with the tree gone fails the gate; one inventory entry left fails `make inventory-check` (*Phase 9 pass 2, 2026-12-15:* through FR63; before it the leaf did not read the test inventory and this plant passed, PLAN Phase 9 deviation 1); `modules.fleet` left in the profile fails the ledger check |
| FR54 | Something in go-mcp-lib still imports or requires the fleet module | decided: nothing does | in root and `cmd/mcpgen` with `GOWORK=off GOFLAGS=-mod=readonly GOPROXY=off`: `go list -deps -test ./...` names no package under either fleet path, and `go list -m all` names neither fleet module; `git grep -n -E 'go-mcp-lib/fleet' -- '*.go' '*.mod' '*.sum' '*.txt'` prints nothing after a control match; FR25's gate |
| FR55 | A `go.work` appears | decided: Phase 9 adds none; there is none today | `go.work` does not exist after Phase 9 |
| FR56 | fleet changed in go-mcp-lib after magictools copied it | decided: Phase 9 stops. The change is ported to magictools first, under magictools' record. Re-checked in record pass 2 without the deprecation commit (review X5): no commit of this repository touches `fleet/` between the copy and the removal, so a non-empty diff is always a real change. The copy source commit is the full 40-character go-mcp-lib SHA that magictools 0048 row C9 records (review X7, K4) | Phase 9 step 0: `git diff --stat <copy source commit> HEAD -- fleet` is empty, where the commit is read from the v0.2.0 entry of `git -C <magictools> show fleet/v0.2.0:fleet/CHANGELOG.md`, equals the SHA in 0048's PLAN execution record, and `git merge-base --is-ancestor <commit> origin/main` exits 0; plant: a scratch clone with one `fleet/` `.go` line changed after that commit gives a non-empty diff and step 0 stops |
| FR57 | The fleet tests at Phase 9 `HEAD` differ from the 39 inventoried here, or magictools carried a different set | decided: Phase 9 stops until magictools 0048 shows every one of them moved, replaced or dropped by ruling. Amended in record pass 2 (review X6): of the 40 `func Test*` (39 inventoried plus `TestMain`), magictools' `fleet/` at `fleet/v0.2.0` holds exactly 35: diagnostics 12, orchestrator 6, recall 15, stdio 2. Not carried: `TestCoreClosureExcludesFleet` and `TestFleetModuleRequiresRoot`, for which 0048's boundary cases B1 to B3 stand in; and `TestLegacyServerCalls`, `TestLegacyServerRestart` and `TestMain`, all three in `fleet/recall/legacy_test.go`, dropped with that file and the go-sdk v1.6.1 fixture by owner ruling (FR06). `TestMain` exists only to delete the fixture's build directory (`legacy_test.go:31-37`), so it goes with them | Phase 9 step 0: the `func Test*` list at `HEAD` equals the inventory plus `TestMain`; a Python comparison of that list, minus the five names above, with the `func Test*` names of `git -C <magictools> grep -h -E '^func Test' fleet/v0.2.0 -- fleet` prints no difference; 0048's `requires-core-tag`, `no-replace`, `no-host-import` and `root-not-requiring-fleet` cases are ok in the CI run of the tagged commit; plant: one carried name removed from a scratch copy of magictools' list, and the comparison prints `FAIL` naming it |
| FR58 | Phase 9 is reverted | decided: reverting the removal commit restores three modules. Tags are untouched~~; a `fleet/v0.1.1` tag stays~~ (struck, record pass 2: no such tag) | PLAN Rollback |
| FR59 | magictools' `fleet/v0.2.0` re-pointed after its first fetch (added in record pass 2; review X12) | decided: magictools 0048 row P7 forbids moving or re-pointing the tag: the checksum database pins its first content, and a moved tag fails verification for every fresh fetch *(corrected 2026-12-13, aligning with magictools 0048 record pass 3: proxy.golang.org keeps serving the cached original, so only a direct fetch, with `GOPROXY=direct` or `GOPRIVATE`, fails verification)*. go-mcp-lib's Phase 9 relies on the recorded SHA, not on the tag name. *Record pass 4 (0048 row P8):* the tag is annotated, so "the SHA" is two: the tag object's and the peeled commit's, each recorded by 0048 Phase 3 and each compared with the `ls-remote` line of the same name; a tag-object SHA is never compared with a commit | Phase 9 step 0: P2 evidence (1), both `ls-remote` SHAs equal the two 0048 Phase 3 recorded; plants: the comparison run against an altered recorded SHA prints `FAIL` and step 0 stops; *record pass 4:* the same with the recorded tag-object SHA replaced by the commit's SHA, and with a lightweight tag (one `ls-remote` line, no `^{}` line) |

### Open rows

None (record pass 2). Pass 1's two open rows are kept below as written, for the history; both are ruled in "Owner
rulings (record pass 2), 2026-12-13", and every step and text of FR60's options A and C is struck from this record and
from PLAN Phase 9.

| ID | Question | Options |
| :--- | :--- | :--- |
| FR60 | *(Ruled 2026-12-13: "No tag; remove directly". Pass 1 text follows.)* Does go-mcp-lib's copy get a final `fleet/v0.1.1` tag carrying a `Deprecated:` notice? | ~~**A (Recommended): a final `fleet/v0.1.1`.** One commit changes only `fleet/go.mod`, adding `// Deprecated: moved to <new fleet path>; use fleet/v0.2.0 or later there.` above the `module` line. Its sources are those of `fleet/v0.1.0`. The owner tags and pushes it after `fleet/v0.2.0` exists, and the removal commit follows. Go reads a deprecation from the module's latest version, so `go list -m -u` and `go get` show duckduckgo and any unknown importer where fleet went. Cost: one more commit, gate run, owner-held tag and push; the tag carries 0020's `go 1.27.5` floor (FR41), so a consumer that takes it needs Go 1.27.5. **B: no tag; remove at once.** The notice is only the CHANGELOG entry, the migration guide and the coordinator follow-up. Cost: cheapest; `go` tooling shows nothing, so an importer outside the owner's view learns only by reading this repository. duckduckgo is the only known importer. **C: tag as in A, and hold the removal until duckduckgo no longer requires the fleet module.** Cost: Phase 9 waits on duckduckgo's record, which is not yet written; go-mcp-lib keeps a deprecated copy and its gate wiring meanwhile, so two copies exist for that time~~ |
| FR61 | *(Ruled 2026-12-13: WSL out of test rotation; Phase 9 does not wait. Pass 1 text follows.)* 0020's WSL leg is open, and S18's evidence counts three modules. How does Phase 9 meet it? | **A (Recommended): Phase 9 does not wait.** Phase 9 carries a dated annotation to 0020's S18, approved with Phase 9: the WSL leg certifies the modules at the `HEAD` it runs on, eight cells (four environments, two modules) after the removal. Cost: one more amendment to an accepted record, and 0020's closing receipt proves a two-module tree, not the tree 0020 changed. **B: Phase 9 waits until 0020 closes.** Cost: the removal is held by a laptop repair with no date (0020 PLAN, "State, 2026-12-12": no WSL work is planned), and two canonical fleet copies exist meanwhile. **C: Phase 9 does not wait; 0020's WSL leg later runs from a scratch worktree at the last pre-removal commit,** so S18's twelve cells hold unchanged. Cost: preflight qualifies the exact `HEAD` (`scripts/preflight.py:4,129`), so the run needs a detached worktree, and its receipt certifies a commit that is no longer the branch tip: evidence only, not push readiness |

### Owner rulings (record pass 2), 2026-12-13

Decision-maker: the owner. Each ruling is quoted verbatim, except that the WSL ruling's two host names are replaced
by `[host]`, because this repository commits no host name. The rulings answer the missing-case review of 2026-12-13
(coordinator session scratch, not committed; findings X1 to X14 and contradictions K1 to K5). FR61's ruling is in its
Interplay row above. Every finding that touches go-mcp-lib is resolved in a row: X5 and X7 in FR56, X6 in FR57, X8 in
FR50, X12 in FR59, X13 in FR33, K1 in FR05, K2 and K5 by FR60 (struck text), K3 in FR50 and K4 in FR56. X1 to X4, X9
to X11 and X14 are magictools' or moot (magictools 0048, section 9).

| ID | Subject | Outcome | Test or check |
| :--- | :--- | :--- | :--- |
| FR60 | Deprecation tag at the old path | decided (owner, 2026-12-13): "No tag; remove directly". No `fleet/v0.1.1` and no deprecation commit. Phase 9 step 2, FR51 and every v0.1.1 text in this record are struck. Importers learn of the move from the `CHANGELOG.md` "Removed" entry and the migration guide (FR16), and duckduckgo from the coordinator follow-up (FR30) | after Phase 9: `git tag -l 'fleet/*'` and `git ls-remote --tags origin 'refs/tags/fleet/*'` list only `fleet/v0.1.0`; `git log --format=%H <pre-removal>..<removal> -- fleet/go.mod` names only the removal commit |
| FR05 | Entry gate E1 (magictools 0048 row E1; review K1) | decided (owner, 2026-12-13): "Accepted and pushed (Recommended)". This amendment is `accepted` and that commit is on go-mcp-lib's `origin/main` before magictools 0048 Phase 1. A local commit, or a pushed `proposed` amendment, does not open the gate | magictools 0048 Phase 0, after `git -C <go-mcp-lib> fetch origin`: the amendment's status line at `origin/main` (`git show origin/main:docs/decisions/0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md`, read with Python) says `accepted`, and the commit that set it passes `git merge-base --is-ancestor <commit> origin/main`; plant: the same read at `3bb7dcd`, where the line says `proposed`, fails |
| FR06 | Greenfield | decided (owner, 2026-12-13), verbatim: "consider this greenfield, the other mcp servers (recall, duckduckgo, socratic-thinker, magicdev, etc) are all going to be refactored anyway to adopt go-mcp-lib and the magictools/fleet extensions, with all of the orchestrator mode changes that involves. backwards compatibility effort and development are not required. we will address the mcp sub servers, starting with duckduckgo, in their own records on their own timelines." For go-mcp-lib: no backward-compatibility work for any consumer (FR30, FR33). The recall legacy tests and the go-sdk v1.6.1 fixture are not carried to magictools (FR57); the fixture leaves go-mcp-lib with the rest of `fleet/` in Phase 9 (FR10). Phase 6 stays paused (FR01) | FR57's comparison; FR10's check |
| FR07 | WSL test rotation | decided (owner, 2026-12-13), verbatim: "we need to figure out what we can test on the wsl, since race obviously is not going to work. i am not going to keep fixing that laptop's hardware in scope of anything, it is what it is, so we will need to figure out what we can use the wsl to test vs what to avoid running on it. this is a different scope of work, requires its own analysis and research, and until that happens just run tests on the windows laptop [host] in native windows, the linux [host] host, and this macos laptop." WSL leaves the required test hosts until a WSL-capability analysis, a future record, decides what it may run. Tests run on the Windows laptop in native Windows, the Linux machine and this macOS machine. Phase 9 does not wait for 0020's WSL leg (FR61). Record pass 2 annotates 0020's S18 and PLAN, states what 0020 needs to close, and opens 0020 row S33 for `make preflight`'s own WSL dispatch. No run of Phase 9 targets WSL | Phase 9's execution entry: every `run-on-host` line names `--need darwin`, `--need windows` or `--need linux --race` (the `--race` flag keeps placement off WSL), and none names `--distro`; 0020's "Amendment, 2026-12-13 (WSL out of test rotation)" exists (*record pass 3:* matched by heading prefix; FR61) |
| FR08 | Licence of the moved module (magictools 0048 row M6) | decided (owner, 2026-12-13): "Root LICENSE, checked in the zip (Recommended)". magictools' work: its root `LICENSE` travels in the module zip, checked at its Phase 3. go-mcp-lib has no `LICENSE` (root or `fleet/`) and adds none *(2026-12-29: for the repository root, replaced by [0035-MADR-add-a-root-licence.md](0035-MADR-add-a-root-licence.md) row LI10; the `fleet/` module's licence is unchanged.)* | magictools 0048 row P3; Phase 9's file list names no `LICENSE` |

### Owner rulings (record pass 3), 2026-12-15

Decision-maker: the owner. The ruling is quoted verbatim.

| ID | Subject | Outcome | Test or check |
| :--- | :--- | :--- | :--- |
| FR62 | The order of [0022-MADR-make-wsl-linux-preflight-role-non-required.md](0022-MADR-make-wsl-linux-preflight-role-non-required.md) and Phase 9. Both edit `tools/cicd-profile.json` (0022 W01, W02, W12: `:58`, `:59`, `:414`, `:416`, `:418`; Phase 9 FR13: `:12`, `:361`, `:365`, `:378-379`, `:416`, `:665`, `:671`), `scripts/test_cicd_contract.py` (0022 W09: `:436-438`, `:453`, `:644`, `:669-670`; Phase 9 FR15: `:178`, `:438`, `:453`, `:467`, `:569-572`, `:733`, `:795`, `:863`) and `docs/architecture.md` (0022 W12: `:176`; Phase 9 FR16: `:5-6`, `:25-29`, `:38-40`, `:58-61`, `:146-147`, `:161-162`); lines at `ce43c67`. 0022 W03 already assumes Phase 9's 9 to 6 `test` cells | decided (owner, 2026-12-15), verbatim: "do this: One clean option is 0022 first: it's small and a single preflight closes 0020. Phase 9 then edits the profile once, already at three roles." 0022 is built and committed before Phase 9 starts. Phase 9 is written against the tree after 0022's build: `wsl-linux` `deferred`, three required roles, the `test` cells going from 9 to 6 when `fleet/` leaves. Phase 9 does not edit 0022's records or the lines 0022 owns, except the module factor that both touch (`:416`, `:438`, `:453`), which Phase 9 changes from three modules to two. 0022's build widens FR01's scope by the owner's own approval (0022 W14); it is not Phase 9's work | Phase 9 step 0: `git log` shows 0022's build commit on `main` before the removal candidate; `tools/cicd-profile.json` has `wsl-linux` `"applicability": "deferred"` and three required roles; `test_complete_results_certify` asserts the three-role set and `3 * 1 * 3`; Phase 9's diff names no `0022-*` file; plant: step 0's read run against `ce43c67` (profile `required` at `:58`) stops step 0 |

### Owner rulings (Phase 9 pass 2), 2026-12-15

Decision-maker: the owner. The rulings answer PLAN Phase 9 deviations 1 and 2 of pass 1 and are quoted verbatim.
Deviation 2's ruling ("Fleet module only (Recommended)") narrows a step-0 read and is annotated in FR33; deviation 1's
changes a gate and is this row.

| ID | Subject | Outcome | Test or check |
| :--- | :--- | :--- | :--- |
| FR63 | `make inventory-check` and the test inventory (PLAN Phase 9 deviation 1). The `inventory` leaf, `scripts/acceptance_inventory.py` `check_inventory`, compared only `tools/acceptance-inventory.json` with its regenerated form and never read `tools/test-inventory.json`, so a leftover `modules.fleet` passed it (pass 1's scratch experiment at `b647f88`: exit 0) | decided (owner, 2026-12-15), verbatim: "Teach inventory-check". `check_inventory` also reads `tools/test-inventory.json` and fails when its `modules` keys differ from `gate_common.MODULES`, naming each stray key (a leftover `fleet` after the removal, or any other) and each missing one. It runs under `make inventory-check`. Phase 9's Files list gains `scripts/acceptance_inventory.py`; its test file is `scripts/test_gate.py`, already listed. FR12's and FR53's checks hold through it | red first: a `scripts/test_gate.py` test (`TestRepairA01Evidence`) that writes a scratch `tools/test-inventory.json` holding `modules.fleet`, and one holding an invented key, beside a matching acceptance inventory, and expects `check_inventory` to fail naming the key, and a control with exactly the gated keys to pass; plant: a scratch clone of the removal candidate with a `modules.fleet` entry left in `tools/test-inventory.json`, on which `make inventory-check` exits non-zero with a `FAIL inventory:` line naming `fleet` |

### Consistency with magictools 0048 (record pass 2)

Re-checked against magictools `0048-MADR-relocate-the-fleet-module-from-go-mcp-lib-into-magictools.md` and its PLAN, as
amended in their record pass 2 on the same day.

| Subject | This amendment | magictools 0048 |
| :--- | :--- | :--- |
| Tag names | `fleet/v0.1.0` at the old path, kept and never moved (FR22); no `fleet/v0.1.1` (FR60); `fleet/v0.2.0` at the new path (FR03) | M2: only `fleet/v0.2.0` at the new path; P5: no tag at the old path; P7: `fleet/v0.2.0` never moved or deleted |
| Order | (1) this amendment accepted and pushed (FR02, FR05); (2) the move, its push and green CI, then `fleet/v0.2.0`; (3) the P2 evidence (FR50); (4) Phase 9; (5) duckduckgo under its own record (FR30, FR33). *Record pass 3:* (4) also waits for 0022 built and committed (FR62, owner 2026-12-15); 0022 does not gate (2) | section 8, E1, P1, P2, P6: the same five steps; *record pass 4:* section 8 step 3 and its consistency table name FR62 |
| Copy source commit | FR56 reads the full SHA from `fleet/CHANGELOG.md` at the tag and from 0048's execution record | C9 records it in both places |
| Proxy evidence | FR50 is the P2 evidence, restated with the same three parts and the same pinned environment | P2 defines it; P6, section 8 step 3 and Rollback ("a good version") cite it |
| Rollback | revert the removal commit; tags untouched (FR58) | before the tag, revert the change; after it, never delete or move the tag, fix forward in `fleet/v0.2.1` with `retract`; go-mcp-lib's Phase 9 waits for a version that passes P2 |
| 0033 U10 | annotated by magictools 0048, not here (FR42) | R2, written in its Phase 2 |
| Test hosts (record pass 3) | FR07: this macOS machine, the Linux machine, the Windows laptop in native Windows; never WSL | H1: the same |
| Copy source definition (record pass 3) | FR56: the diff from the recorded SHA to Phase 9's `HEAD` over `fleet/` is empty; 0022's build touches no `fleet/` file | C9: go-mcp-lib `origin/main` at magictools Phase 0 (`ce43c67…` on 2026-12-15), recorded once |
| Licence (record pass 3) | FR08: magictools' root `LICENSE` in the zip; go-mcp-lib adds none | M6, P3 |
| go-sdk (record pass 3) | FR04, FR20: go-sdk v1.8.0 stays in this root module | R4, B5: no direct go-sdk import in magictools' `fleet/` |
| "Green" before the tag (record pass 3) | FR50 needs a tag only; it does not read magictools CI | G19: the run for the tagged SHA `success`, `smoke` and `publish` `skipped`; a `fleet/v*` tag starts no run |
| Tag type and its SHAs (record pass 4) | FR50 (1), FR59: `fleet/v0.2.0` is annotated; the `ls-remote` read prints two lines (tag object, peeled commit) and each equals the SHA 0048 recorded under that name | P8, P2 (1), P7: the same; every comparison with a commit uses the peeled SHA, which equals the G19 run's `headSha` |
| `@latest` read (record pass 4) | FR50 (2): read once, one bounded wait of 300 seconds, read again; stale twice stops step 0 | P2 (2): the same rule |
| Commit order here (record pass 4) | 0022's build is committed first; then this pair's record passes, staged by path with only `docs/README.md`'s 0016 hunk; neither gates magictools' Phase 0 (FR05 holds: the accepted amendment is on `origin/main`) | the Before-Phase-0 list drops "go-mcp-lib's record push" |
| Moved bytes (record pass 4) | C11 changes no input here: FR56 compares this repository's `fleet/` with itself at the copy source commit, and FR57 compares test names, so the gofmt-sorted imports in 4 magictools test files do not reach either | C11: `gofmt -w` over 4 test files; C4 accepts exactly those moved import lines |
| CI window (record pass 4) | none: Phase 9 does not read magictools CI (FR50) | E7: the coordinator holds other streams' commits and pushes on magictools `main` from Phase 1's commit to the pushed tag |
| `fleet/go.mod` `go` line (record pass 4) | FR41 cites magictools M4's `go-line` check; unchanged | G21: `fleet-go-line` compares it with the root's line in magictools CI |

Re-checked in record pass 3 (2026-12-15) against magictools 0048 record pass 4, the same day: every FR row naming a
magictools row (FR05 E1, FR08 M6, FR42 R2, FR50 P2, FR56 C9, FR57 C10, FR59 P7, FR60 P5) agrees with that row as
amended; magictools rows naming FR rows (E1 FR05, P2 FR50, P4 FR31 and FR33, P5 FR60, P6, P7 FR59, C9 FR56) agree.

Re-checked in record pass 4 (2026-12-15) against magictools 0048 record pass 5, the same day: each row added above
matches that record's consistency table in substance, and FR50 (1) and (2) and FR59 agree with 0048 rows P2 and P7 as
amended by P8.

### Consequences of the amendment

* Good, because fleet has one canonical home, where HFSC and CSSA are built.
* Good, because go-mcp-lib's core is unchanged, and the moved module keeps it as a dependency.
* Good, because `fleet/v0.1.0` stays resolvable, so duckduckgo builds until it moves.
* Bad, because go-mcp-lib does gate surgery while otherwise paused: about 13 files edited and 22 deleted in one
  commit.
* Bad, because the new module path starts at `v0.2.0` with no `v0.1.x` there, and duckduckgo must change its import
  path.
* Neutral, because no deprecation tag is cut (FR60): `go` tooling tells no importer of the old path where fleet
  went; the changelog, the migration guide and the coordinator follow-up do.
* Neutral, because go-sdk stays in go-mcp-lib for good (FR04). Records elsewhere that assume otherwise (magictools
  0044 P12 and L8, 0046 section 14) are magictools' to amend.

## More Information

* Supersedes nothing yet. If accepted, it amends 0002's completion ordering
  and is cited from 0002's amendment of the same date.
* Paired plan: [0016-PLAN-adopt-go-mcp-lib-in-first-fleet-consumers.md](0016-PLAN-adopt-go-mcp-lib-in-first-fleet-consumers.md).
* Related: [0015-REPORT-magictools-adoption-assessment.md](../reports/0015-REPORT-magictools-adoption-assessment.md),
  [0002-REPORT-v010-critical-path.md](../reports/0002-REPORT-v010-critical-path.md).
* magictools' own records already anticipate this: its 0018 pair (superseded by
  0019) names go-mcp-lib as the target, blocked on a tag and the root-mcplib
  helpers. See mcp-server-magictools
  `docs/decisions/0018-MADR-replace-mcplib-with-the-focused-fleet-libraries.md` and
  `docs/decisions/0019-MADR-adopt-go-llmprovider-sdk-for-the-provider-surface.md`.
* Consumer line references are anchors at the inspected trees and are
  re-grounded in PLAN Phase 0.
* The fleet relocation amendment (2026-12-13) rests on magictools
  `0043-REPORT-relocate-the-fleet-module-from-go-mcp-lib-into-magictools.md` and
  `0036-REPORT-move-fleet-integration-into-magictools.md`. Magictools record 0048
  decides the move on that side. Its removal phase is PLAN Phase 9.
