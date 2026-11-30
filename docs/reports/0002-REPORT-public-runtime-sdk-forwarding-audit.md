# Audit public runtime forwarding against the pinned modern protocol

Date: 2026-11-28. Associated decision:
[0002-MADR-build-schema-driven-mcp-framework.md](../decisions/0002-MADR-build-schema-driven-mcp-framework.md).
Execution and proposed repairs:
[0002-PLAN-build-schema-driven-mcp-framework.md](../decisions/0002-PLAN-build-schema-driven-mcp-framework.md).

## Scope and evidence

The owner selected B after Stage 7 pass 1: inspect every public runtime
forwarding operation and option before further source changes. This report
records observations; the associated MADR contains the proposed decisions.
R1–R5 remain qualified at commit
`be8bbcf476a54a26c7affb1d7728a6808ec83740`. Stage 7 remains unqualified.

The review includes that commit and the existing, uncommitted Stage 7 draft.
An inventory of 37 production/input files has aggregate SHA-256
`f43d33154c889eecdf894e2da5ca7aedc4940f37e4b659e872f3bff43a611db6`.
The digest covers sorted relative paths, a NUL, file bytes and a NUL per file:
production Go files under `mcp`, `transport`, `internal/transporthandle` and
`codec`; `go.mod`, `go.sum`, `protocol/codecs.go`, `protocol/constants.go`,
`schema/semantics.json` and the pinned schema. Documentation and tests are
excluded. It identifies the inspected draft, not a qualified release.

Offline `go doc -all ./mcp` and `go doc -all ./transport`, with a scratch Go
cache, enumerate 58 public functions/methods and four transport constructors.
The `transport.Error` alias additionally exposes three inherited methods;
generic request aliases inherit the six `RequestContext` methods. Reading
those aliases closes the inventory rather than treating declaration counts as
the entire instantiated API. All option fields, callbacks and registration
records below were inspected through their owned implementation and SDK bridge.
Generated data definitions retain the R2/R4/G18 qualification baseline; this
review does not requalify every generated definition.

Sources are the pinned `github.com/modelcontextprotocol/go-sdk` v1.8.0 and
the pinned 2026-07-28 specification, not a hypothetical dependency upgrade.
No suite, build pass, source repair, staging or commit was performed for this
audit. The only live failures cited are the already recorded Stage 7 pass 1.
Static findings require the positive controls and deliberate defects specified
in the amended PLAN before an implementation can be called qualified.

Evidence labels below: **P** = present at committed HEAD; **W** = in the Stage 7
working draft; **T** = missing qualification. A static source path establishes
what requires investigation or repair, not a newly executed reproduction.

## Complete public inventory

| Public declarations | Binding and audit disposition |
| :--- | :--- |
| `NewClient`, `Client.Options`, `Client.Connect` | Owned snapshots, callback-derived capabilities, modern discovery and SDK connection. Inspect capability precision and shared lifecycle: F03/F05. |
| `NewServer`, `Server.Options`, `Server.Connect`, `Server.Run`, `Server.HTTPHandler` | Owned options, SDK dispatcher, opaque transport and guarded HTTP seam. Legacy keepalive and bounded termination need repair: F01/F03/F08. |
| `ClientSession.ListTools`, `ListResources`, `ListPrompts`, `ListResourceTemplates` | Modern list operations with request metadata and owned conversions. Capability enforcement stays; cancellation classification, header metadata and budgets: F03/F06/F07. |
| `ClientSession.CallTool`, `CallToolWithParams` | Actual SDK tool call with Option D input fulfillment; preserve side-effect and error semantics. Capability subsets, header declarations and budgets: F05/F06/F07. |
| `ClientSession.ReadResource`, `ReadResourceWithParams`, `GetPrompt`, `GetPromptWithParams`, `Complete` | Modern SDK requests with owned params/results; preserve canonical validation, cancellation and input handling. F03/F05/F06. |
| `ClientSession.Discover`, `Capabilities` | Explicit discovery sends metadata through SDK custom-method dispatch; capabilities are an owned snapshot. No missing-metadata finding on `Discover`. F06 applies. |
| `ClientSession.Subscribe`, `Unsubscribe` | SDK modern branches use `subscriptions/listen` and cancellation, not legacy subscribe RPCs. Lifetime/acknowledgment/correlation gaps: F04. |
| `ClientSession.NotifyProgress`, `ServerSession.NotifyProgress`, `NotifyProgressWithParams` | Schema validation followed by SDK notification; direction and active-token rules are not fully enforced. F02. |
| `ClientSession.Ping`, `ServerSession.Ping`, `ServerSession.Elicit` | Forward to removed RPC or rejected server-initiated operation. Exact API contracts require review: F01. |
| `ClientSession.ID`, `ServerSession.ID` | SDK session identifiers do not establish a modern protocol connection identity. F03. |
| `ClientSession.Close`, `Wait`, `Err`; `ServerSession.Close`, `Wait`, `Err` | Close delegates to SDK; new observation depends on a latch absent from callback-created session views. F03. |
| `AddTool`, `AddPrompt`, `AddResource`, `AddResourceTemplate` | Owned validation, schemas and handlers composed with public SDK registration. Preserve inference, exactness and capability derivation; header declarations/budgets: F06/F07. |
| `Server.ResourceUpdated` | SDK notification to subscribed recipients; shared-stream subscription ownership needs F04 controls. |
| `Server.Admission`, `Authorize`, `Observation`, `UseMiddleware` | Owned middleware order and one-time SDK bridge; callback views need shared lifecycle F03. Concrete quotas remain Stage 8. |
| `RequestContext[P].Session`, `ClientConnection` | Owned views of SDK callback sessions; canonical lifecycle propagation is incomplete: F03. |
| `RequestContext[P].Parameters`, `Headers`, `ProtocolVersion` | Owned parameter/header snapshots and per-request revision; retain isolation. Budget/header authority: F06/F07. |
| `RequestContext[P].RequireInput` | Qualified Option D result-based input path. Preserve stable envelopes and discriminators; refine subcapability enforcement: F05. |
| `TypedError.Error`, `Unwrap`, `Is`, `As` | Local typed error behavior, bounded display and private cause. Preserve; normalize operation/transport mappings: F03/F08. |
| `Pins`, `InMemoryTransport` | Local pin snapshot and opaque in-memory constructor; no separate wire operation. End-to-end codec/role checks still apply. |
| `transport.InMemory`, `HTTPClient`, `IO`, `Stdio` | Opaque constructors using the shared internal seam. Ordinary operations remain CGO off. F03/F06/F08. |
| `transport.Error.Error`, `Unwrap`, `Is` (inherited) | New alias to transport failure type; display currently lacks the owned error's sanitization/bound. F08. |

| Public data/configuration surface | Coverage |
| :--- | :--- |
| `ClientOptions` | All ten fields: `SubscriptionsAcknowledged`; `Sampling`, `Roots`, `Elicitation`; `ResourceUpdated`, `Progress`; `ToolsChanged`, `PromptsChanged`, `ResourcesChanged`; `Implementation`. F02/F04/F05; implementation snapshots preserved. |
| `ServerOptions` | All eight fields: `ResourceSubscriptions`, `Completion`, `Progress`, `Implementation`, `Instructions`, `PageSize`, `KeepAlive`, `KeepAliveFailureThreshold`. F01/F02/F04; retain genuine capability and page-size validation. |
| `HTTPServerOptions` | `JSONResponse`, `Limits`, `TrustedOrigins`, `Middleware`: both response modes, security ordering and post-middleware byte validation. F06/F07/F08. |
| `HTTPClientOptions` | `Client`, `Limits`: caller-owned HTTP/TLS configuration and guarded round trips. F06/F08. |
| `Limits` | `FrameBytes`, `EventBytes`, `Depth`, `AllowLargeFrames`, `AllowLargeEvents`: nil/zero/negative/ceiling/hard-cap and real payload cases. F06/F08. |
| Registration records | All fields of `ToolRegistration` (name/title/description/input schema/output schema/annotations), `PromptRegistration` (name/title/description/arguments), `ResourceRegistration` (name/title/URI/description/MIME type), `ResourceTemplateRegistration` (name/URI template/description/MIME type). F06/F07; registration remains public-SDK composition. |
| Handler/context aliases | `ToolHandler`, `PromptHandler`, `ResourceHandler`, `InputHandler`, `MethodHandler`, `Middleware`, sealed `Request`, request aliases and `RequestContext.Params`: owned closure/conversion boundaries inspected; no raw SDK runtime accessor added. |
| Error and transport aliases | `TypedError.Kind/Cause/Msg`, transport `Error.Kind/Cause/Message/OutcomeUnknown`, opaque `Transport`/`Handle`, limit/HTTP option aliases and error sentinels. F03/F08; identity and outcome are not authorization or retry permissions. |

## Findings

### F01 — Retained legacy operation contracts (P; Ping also reproduced)

`mcp/client.go:172` and `mcp/session.go:30` forward Ping to SDK Ping.
SDK `mcp/client.go:1228` emits `ping`; `mcp/shared.go:834` supplies its old empty
result. `mcp/server.go:128` forwards keepalive options; SDK
`mcp/server.go:1464,2174` starts the same ping-based loop. Adding modern metadata
does not restore an RPC removed by the pinned
[changelog](https://modelcontextprotocol.io/specification/2026-07-28/changelog).

`mcp/session.go:82` directly calls SDK Elicit; SDK
`mcp/server.go:1613,1729` rejects standalone server-initiated requests for this
revision. Existing direct-Elicit tests cover invalid inputs, not a successful
modern operation. The working Option D `RequireInput` path is separate.

The review proposes removing incompatible pre-v1 contracts, using the existing
`Discover` for an actual client request, lifecycle observation for local
connection state and request/result-based input for elicitation. A separately
named SSE comment heartbeat would keep intermediaries active; it cannot claim
remote peer health. No server-side synthetic probe or fabricated success is a
valid equivalent. The MADR presents transition options.

### F02 — Progress needs direction and active-operation correlation (P)

`mcp/notifications.go` validates the generated shape. `mcp/session.go:43,60`
and `mcp/operations.go:242` then forward notifications. SDK
`mcp/server.go:1520` / `mcp/client.go:1547` do not provide the missing owned
token registry. Core progress is server-to-client and must use a live token
offered by that operation, increase monotonically and stop at completion.
See [progress](https://modelcontextprotocol.io/specification/2026-07-28/basic/patterns/progress).

The reverse `ClientSession.NotifyProgress` / `ServerOptions.Progress` contract
therefore needs explicit revision. Correct server progress needs request/stream
ownership, exact string/integer token identity, monotonic updates and completion
cleanup. The qualified R5 numeric-token fixture offers token 7 on its request;
it is a valid control to preserve, not evidence of an unsolicited update.

### F03 — Identity, shared callback views and bounded lifecycle (P/W/T)

The two public `ID` methods return SDK session IDs. SDK
`mcp/client.go:553` returns an ID only for a connection implementing its private
session-ID hook. Modern HTTP has no protocol session ID. The owned API must
distinguish a locally assigned connection identifier from protocol session,
authentication identity and peer health.

The Stage 7 draft attaches failure state in `Connect`, but callback-created
views in `mcp/tools.go`, `mcp/resources.go`, `mcp/middleware_bridge.go` and the
client acknowledgment callback do not receive that state. New `Err`/`Wait`
therefore do not consistently observe the same underlying connection.
The HTTP server's per-request failure/cancellation path also needs proof that
it closes the original SDK connection and preserves private SDK hooks.

ListTools/ListResources/Subscribe/Unsubscribe classify errors differently from
operations using `operationError`; caller cancellation must have one documented
mapping. Direct SDK `Close` can drain application handlers without an owned
deadline; context-bounded `Wait` alone does not bound shutdown. The proposed
API requires explicit deadline-bounded shutdown and an honest incomplete
outcome if user code does not cooperate. It must not report successful cleanup
while abandoning untracked work.

### F04 — Modern subscription wrappers need observable ownership (P/W/T)

SDK `mcp/client.go:1381–1459` already maps Subscribe/Unsubscribe to modern listen
and cancellation. However, it creates a background listen context; the caller's
Subscribe context does not own the ongoing lifetime. SDK
`mcp/transport.go`, `callSubscriptionsListen`, starts the stream without awaiting
its final result; `mcp/shared.go` supplies an immediate placeholder result.
The owned wrapper cannot treat a nil Subscribe error as an acknowledgment.

The general list-change callbacks omit subscription IDs, and there is no owned
per-listen completion/error handle. SDK server subscription maps retain one
request ID per session/notification kind, or URI/session. Concurrent overlapping
listens over one stdio session can overwrite that ownership; teardown can affect
another listener. This is a source-indicated risk requiring a live same-channel
control, not an already reproduced SDK failure. R5's two-connection isolation
does not establish this case.

Required work covers initial acknowledgment, accepted-filter subsets, original
request/subscription ID correlation, unrelated listeners, graceful completion,
interruption and cancellation. The existing owner ruling remains explicit fresh
listen/state refresh, with no replay or automatic tool retry. See
[subscriptions](https://modelcontextprotocol.io/specification/2026-07-28/basic/patterns/subscriptions)
and [cancellation](https://modelcontextprotocol.io/specification/2026-07-28/basic/patterns/cancellation).
These texts describe final-completion and server-cancellation teardown differently;
the acceptance matrix must distinguish transport/mode rather than assume one
universal final notification.

An owned `Listen`/`Subscription` API is a proposed means of exposing lifecycle.
Public SDK feasibility must be demonstrated before promising that API; no SDK
fork, private connection replacement or hidden global listener is authorized.

### F05 — Callback presence overstates input subcapabilities (P)

`mcp/fulfillment.go:12` advertises both form and URL elicitation whenever its
single callback exists. It exposes no way to declare only one supported mode.
Sampling uses an empty capability object, while fulfillment does not enforce
the required rejection of tools/toolChoice without declared sampling tools.
See [sampling](https://modelcontextprotocol.io/specification/2026-07-28/client/sampling)
and [elicitation](https://modelcontextprotocol.io/specification/2026-07-28/client/elicitation).

`mcp/operations.go` derives capabilities from fixed callback presence on each
request. Precisely declared subcapabilities and their callback consistency need
an owned configuration contract. Capability metadata must remain authoritative
and immune to undeclared feature escalation through WithParams. Preserve the
stable `InputHandler` envelopes, Option D discriminators and optional roots
params projection qualified under G23–G25.

### F06 — Raised transport limits do not raise owned codec budgets (P/W)

The draft transport supports the accepted raised limits, but
`mcp/internal/sdkbridge/codec.go`, argument/default/output conversions and
`protocol/codecs.go` still use `codec.DefaultBounds` (4 MiB and depth 64).
Real payloads accepted at 16/64 MiB frame tiers or 8/16 MiB event tiers may fail
inside owned conversion. A large padding frame is not a positive payload test.

The implementation needs immutable per-operation bounds reaching every owned
conversion, including generated hooks, without changing default/hard-cap policy
or using a mutable global. Generated hooks currently bind default bounds;
context propagation alone is not an established solution. A reviewed emitter/API
change and candidate publication may be needed. Prove feasibility first and
return for review if it changes the accepted generated API. Keep current pins.

### F07 — Header declaration and encoded-name paths are incomplete (P/W/T)

`mcp/schema.go:232` and SDK `mcp/streamable_headers.go` walk properties for
`x-mcp-header`; they do not establish rejection of annotations at forbidden
array/composition/reference placements. The audit has not reproduced a new SDK
panic through that gap; registration panics must not be hidden by broad recover.

SDK `setStandardHeaders` sets `Mcp-Name` directly, while parameter headers use
its encoded-value helper. SDK validation compares the raw name. The owned
draft decodes the name for comparison but forwards the encoded header unchanged
to the SDK, which can reject a valid encoded name later. End-to-end normalization
and validation need coverage for the specification's Base64 sentinel, whitespace,
non-ASCII/control values, duplicates, parameter headers and mirrored metadata.
See [Streamable HTTP](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http).

Disabling SDK response reuse with TTL zero does not prove no declaration metadata
is retained: SDK tool lookup uses stored list metadata for header extraction,
and a first tool call without ListTools has no such declaration. Qualify first
call, changed declaration and authorization-scope isolation. A fresh authorized
declaration lookup is a candidate implementation, not permission to enable
Stage 8 caching or retry a side effect after a header failure.

### F08 — Stage 7 draft still has raw-boundary defects (W/T)

These are static findings in unqualified source, beyond the pass-1 failures:

- `internal/transporthandle/http_client.go`: non-2xx responses return before
  strict JSON validation, allowing an SDK-parsed error body to bypass that
  boundary. Classify MIME/status and bound/validate RPC bodies; legitimate
  non-RPC authentication/HTTP diagnostics need their own policy.
- `policy.go`: envelope/ID/error shapes and method roles are only partly checked.
  A legacy method with forged modern metadata is not excluded by the current
  initialize-only check. Embedded Option D input DTOs must remain distinguishable
  from forbidden standalone server requests and permitted extension methods.
- `http_server.go`: application middleware runs after request validation and can
  replace bytes before SDK parsing. Keep outer Host/Origin rejection and add the
  final incoming guard after mutable middleware. Current plaintext 400 responses
  do not implement required HeaderMismatch (-32020) and UnsupportedVersion
  (-32022) protocol errors.
- `responseGuard.Write`: checks the entire write against one event budget before
  splitting events and only recognizes LF separators. Multiple valid events in
  one write, CR/CRLF and aggregate stream size need independent controls.
- `stream.go`: CR handling peeks for another byte and can stall an otherwise
  complete event on an open stream. Any response marks completion, without
  matching the originating request ID. Writer close ignores a pending fragment.
- Flush failures are not consistently latched; short writes and optional HTTP
  interfaces need qualification. Some length/depth failures become wire errors
  rather than limit errors. Public `transport.Error.Message` is rendered without
  the owned error display's bound/sanitization.
- Real TLS trust failures, HTTP/2, subprocess stdio, SDK compatibility switches,
  independent consumer recovery and the complete native matrix remain unrun.
  Passing private focused guards is not evidence that these paths work.

## Existing behavior to preserve

Explicit Discover gets metadata through SDK `CallCustomMethod` dispatch
(`mcp/client.go:1667` in the pinned SDK). Standard list/get/read/tool/complete
operations also have modern metadata injection. Subscribe names alone do not
mean legacy wire traffic. Do not replace correct public SDK adaptations with
parallel handwritten dispatch.

The new pass-1 HTTP fixture registers no capabilities, then expects tool/resource
lists. Existing R5 enforcement correctly rejects them. Repair the fixture with
real registrations while retaining the assertions and enforcement. Preserve all
observed failures and prior corruption controls.

The review does not authorize consumer-repository changes, dependency upgrades,
Stage 8 quotas/caches, upstream-forge configuration or a release. The first
consumer checkpoint remains after qualified Stage 7; this audit has not made the
library production-ready.

## Follow-up evidence — Public SDK subscription probe, 2026-11-28

After this audit, the owner approved D1 A, D2 C and combined D3 A+B. The
approved PLAN's first feasibility check reproduced F04 independently of the
framework draft. SDK v1.8.0 on native Linux/amd64 with Go 1.27.4 acknowledged
two same-resource listens on one channel, but delivered an update only for
the second. Canceling the first then removed delivery for the second. The
single-listen control passed, and deliberate missing/duplicate/foreign delivery
plants were rejected. The driver returned exit 1; Stage 7 remains unqualified.

Reproduction:
[probe_sdk_subscriptions.py](../../scripts/probe_sdk_subscriptions.py) and
[sdk_subscriptions_test.go.txt](../../scripts/testdata/sdk_subscriptions_test.go.txt).
The PLAN retains exact failures, fixture hash, accounting and execution policy.
This changes the overlapping-listen observation from a static risk to a live
failure; it does not prove an unrelated HTTP failure or every missing lifecycle
API. The earlier audit's no-new-build statement describes the audit itself;
this later run is Stage 7 pass 2.

Read-only upstream research found a candidate, not a tested repair:
[v1.9.0-pre.1](https://github.com/modelcontextprotocol/go-sdk/releases/tag/v1.9.0-pre.1)
adds public request-ID middleware access and other relevant transport APIs.
Its [server source](https://raw.githubusercontent.com/modelcontextprotocol/go-sdk/v1.9.0-pre.1/mcp/server.go)
uses multiple IDs per session and removes an individual listen's ownership.
The related [upstream teardown issue](https://github.com/modelcontextprotocol/go-sdk/issues/1263)
also describes missing server cancellation access. No candidate test or
dependency change was performed; the MADR/PLAN propose SA13 for owner review.

## Follow-up evidence — Candidate pass 3, 2026-11-28

The owner selected SA13 A and approved passes 3–6. The isolated candidate
acquisition verified v1.9.0-pre.1 at commit
`a6e937f87440453759a4f21604ee9640372d350d`; module/checksum preparation passed.
The original fixture's overlapping-delivery assertion completed without an
error, but it then timed out waiting for a reply after client cancellation.
The cancel-one independence assertion was not reached. Single-listener and
delivery-plant controls passed; the run exited 1, so no candidate qualification
or adoption is claimed.

Source/specification review identified an extra fixture assumption: client
cancellation need not receive a final reply, and the candidate drops it. The
MADR/PLAN propose SA14 to observe exact handler cleanup through public
middleware while retaining delivery/isolation assertions and separately
testing graceful completion. The PLAN records checksums and exact failures.
The repository SDK pin remains v1.8.0; the existing runtime draft is unchanged.

## Follow-up evidence — Full lifecycle oracle, passes 4–6

The owner selected SA14 B: build and qualify the complete lifecycle oracle
before further candidate qualification. The implementation separates the
independent model, real observers, controlled broken/valid peers and an actual
public-SDK fixture:

| Artifact | Role |
| :--- | :--- |
| [subscription_oracle.py](../../scripts/subscription_oracle.py) | Per-listen state, exact IDs, filters, delivery counts, cleanup, terminal outcomes and retained interruption causes |
| [subscription_peers.py](../../scripts/subscription_peers.py) | Bounded real subprocess-pipe and loopback HTTP/SSE observers; fixture process/socket ownership |
| [subscription_peer.py](../../scripts/testdata/subscription_peer.py) | Independent controlled peer with valid lifecycle behavior and deliberate malformed/dropped-data plants |
| [test_subscription_oracle.py](../../scripts/test_subscription_oracle.py) | Required positive/negative L01–L07 qualification groups |
| [sdk_lifecycle.go.txt](../../scripts/testdata/sdk_lifecycle.go.txt) | Isolated public-SDK server, real resources, original transports and public middleware cleanup witnesses |
| [qualify_subscription_lifecycle.py](../../scripts/qualify_subscription_lifecycle.py) | Inventory/accounting and oracle-first qualification; conditional isolated SDK assessment |

The test-only HTTP control channel drives observations/actions; it introduces
no listener or process supervision requirement into the library's stdio API.
The Go SDK fixture does not create missing SDK protocol messages. HTTP ordering
markers are comments after completed writes, not manufactured MCP notifications.

Pass 4 failed one malformed-stdio plant: closing Python's buffer left the OS
descriptor open, so EOF was not observed. The gate stopped SDK assessment.
Pass 5 corrected the plant without changing its assertion or deadline; 22
groups passed, then actual SDK traffic exposed an additional chunked-cut
observation gap. Pass 6 added chunked controls while retaining unchunked ones,
and retained IncompleteRead as the cause of an explicitly injected interruption.
Incomplete SSE payloads, malformed chunk headers and false graceful closure
still fail. The PLAN preserves those earlier failures.

Final source identity:
`913217b7ac0e55a5b5797493267834313afa06531d48b254b0f02dfba1710827`.
All four environments reported that same identity:

| Environment | Independent oracle |
| :--- | :--- |
| Native Windows/amd64 | 24 required groups passed; oracle-only exit 0 |
| Physical Linux/amd64 | 24 groups passed; later candidate checks failed separately |
| Native macOS/arm64 | 24 groups passed; oracle-only exit 0 |
| Additional WSL Linux/amd64 | 24 groups passed; later baseline checks failed separately |

Both transports, chunked/unchunked HTTP, filter subsets/interleaving, exact
integer/string IDs, concurrent delivery and cancel isolation, explicit cleanup,
graceful termination, both completion/cancel race orders, real disconnects and
fresh reconnection passed the controlled tests. Deliberate malformed frames,
wrong/missing/duplicate identity or delivery, missing cleanup, missing terminal
messages and false-graceful outcomes were rejected. Fixture processes/observer
threads were bounded and joined; no skip or expected-failure waiver was used.

Additional in-memory inventory plants on unchanged pass-6 sources removed one
required test on physical Linux and skipped it on native Windows. The first
failed inventory/execution accounting (23 tests; exit 2); the second failed
the explicit no-skip check (24 tests, one skipped; exit 1). These controls used
scratch copies and left the oracle source identity unchanged.

The unchanged SDK fixture has SHA-256
`de73df9285f341b78897bbdde2f70e845c921d4041b1b0c248a370bdda76b09b`.
Its candidate run built with Go 1.27.4, CGO off and offline functional execution:
12 of 16 SDK scenarios passed, but server-end/completion-first failed on both
transports with `FAIL L04.server-cancel-missing: 'one'`. Exact handler cleanup
and a valid correlated complete result were observed; HTTP closed normally.
The required server cancellation was absent. These are four observations of
one SDK omission, not four unrelated defects or a qualified SDK upgrade.

The same observer assessed v1.8.0 as a broken baseline: nine scenarios passed
and seven failed (eight diagnostics because overlap has two assertions).
It reproduced lost overlapping stdio delivery and cancel-one interference,
and observed `9007199254740993` rounded to `9007199254740992` in acknowledgment
metadata on both transports. It also reproduced the teardown cancellation gap.
The candidate passes the exact-ID and overlap cases, but its teardown omission
still prevents adoption under SA13's qualification condition.

The related [upstream issue](https://github.com/modelcontextprotocol/go-sdk/issues/1263)
describes the missing typed server entry point. Source inspection finds a
generic send-table path, but captured-handler invocation is not being adopted
as a documented, validated termination API. The MADR proposes SA15 with upstream
repair, maintained-fork and waiting strategies. No SDK source/pin, library
runtime, consumer repository, published history or upstream application changed.
The oracle is qualified for its written cases; Stage 7 and consumer readiness
remain unqualified, and passes 3–6 are exhausted.

Subsequent owner direction selects implementing the missing cancellation inside
go-mcp-lib as an extension. The
[MADR](../decisions/0002-MADR-build-schema-driven-mcp-framework.md) records SA15
as decided and SA17 as the remaining public API review; the
[PLAN](../decisions/0002-PLAN-build-schema-driven-mcp-framework.md) describes
owned stdio/HTTP emission and separate real-library qualification. This changes
the proposed repair ownership, not the observed unmodified SDK results. No
extension source implementation or new SDK qualification occurred in that
documentation amendment.

## Follow-up evidence — SA17 A and pass-7 IO abort feasibility

The owner approved the canonical-parameter session termination method and
optional readiness callback, with source passes 7–8. Pass 7 added an isolated
IO abort probe using the real guarded transport and unchanged candidate SDK.
On native Windows/amd64 with Go 1.27.4 and CGO off, the cooperative close control
passed; a deliberately non-cooperative io.WriteCloser remained blocked after
context cancellation and connection close. Its exact failed assertion is at
`scripts/testdata/subscription_abort_test.go.txt:92`; qualifier exit 1 was kept.
The fixture explicitly released and joined that blocked write during cleanup.

That negative writer violates the additional public IO interruption contract
already documented at `transport/transport.go:46–47`, so it is not evidence of a
supported-custom-IO failure. Source inspection separately found that the built-in
stdout adapter at `transport/transport.go:22–31` has a no-op Close and hides file
deadline methods. Native blocked-stdio qualification/repair remains required;
the probe did not qualify an actual stdout abort implementation or the extension.
The paired records retain SA17 A and describe SA18's case/ownership review
before pass 8. Product runtime source and dependency pins remain unchanged.

## Follow-up evidence — SA18 A and pass-8 native stdio adapters

The owner selected preserving the public API and application-owned stdout.
Native adapters now exist under `internal/transporthandle/stdio*.go`, and the
public Stdio facade delegates to them. Unix uses nonblocking duplicated
descriptors plus a poll wake pipe and restores the original nonblocking state;
Windows uses duplicated handles and thread-scoped synchronous IO cancellation.
Original SDK connections remain unwrapped. This is a draft implementation,
not completed subscription termination or full native qualification.

At source identity
`ad388f232c884a6f8477e4d0d8468538192129054a46291088b2a3f591835eae`,
four required native tests passed on macOS/arm64, physical Linux/amd64 and WSL.
Windows/amd64 passed blocked-output abort, borrowed output and actual child
stdio, but failed the owned-input test's assumption that Stat on a closed file
wraps os.ErrClosed. Its native invalid-handle error is retained; qualifier exit
1 remains. Linux's separate four-test race lane passed with root SDK pins and
CGO on; candidate-backed functional checks used CGO off. Scratch mutations
disabling Unix/Windows abort, removing descriptor restoration and closing
borrowed output were caught at their intended assertions.

Pinned scoped lint is also failed: sixteen errcheck findings (seven new test
cleanup/channel findings, nine from the earlier transport draft) and one
existing exported-method documentation finding under Revive. The records
propose SA19 for a portable closure witness, these corrections and further
source passes. The chosen session API and SA18 ownership remain accepted.
Root dependency pins and the consumer repository remain unchanged. The owner
reaffirmed mcp-server-magictools as first consumer; this evidence does not mark
it ready to migrate.
