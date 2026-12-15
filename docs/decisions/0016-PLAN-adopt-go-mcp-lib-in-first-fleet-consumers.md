---
status: in-progress
date: 2026-12-15
associated-madr: "0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md"
---

# Implement go-mcp-lib adoption in the first fleet consumers

Associated MADR: [0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md](0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md)

## Goal

Ship a tagged v0.x pre-release of go-mcp-lib that `mcp-server-duckduckgo`,
`mcp-server-recall` and `mcp-server-magictools` can adopt in the MADR's order.
It interoperates with the legacy fleet as the 2026-07-28 specification defines,
and every v0.x gate traces to a decided row in the MADR.

## Grounding Reference

Grounded 2026-11-29 on go-mcp-lib `be8bbcf` plus the staged and unstaged
working tree, and on read-only inspection of the three consumers and mcplib.
The MADR's grounding table holds every cited file and line. Phase 0 step 1
re-grounds them at HEAD before any change.

## Scope

In scope, this repository only:

* Era interoperability rows EI01–EI10.
* Consumer adoption rows FA01–FA13 and FA17–FA19, plus FA14–FA16 and FA20 once
  the owner decides them.
* A consumer acceptance suite, era-interop matrix, conformance subset and
  migration guide.
* The v0.x release candidate. A tag is created only on an explicit owner
  instruction in the same turn.
* 2026-12-10, GitHub issue 1: FA39–FA45, the FA29 helper extension, and the
  two FA14 tests absent at `d3e08cc`. Phase 8. No logging sender, no
  `ClientOptions.LegacyLog`, and no `mcplib/hfsc` dependency.
* 2026-12-13, proposed: removing the fleet module after its move to
  mcp-server-magictools (FR10–FR58). Phase 9. go-sdk stays (FR04).
  2026-12-15, record pass 3: Phase 9 follows 0022's build (FR62).

Out of scope:

* Editing mcplib or any consumer repository. Each consumer migrates under its
  own MADR/PLAN.
* 0002 Stage 8–10 work and L2–L4 lifecycle ownership. These move to the v1.0
  track if FA20 A is accepted.
* SDK adoption beyond the go-sdk v1.8.0 stable pin.

## Prerequisites

* The MADR is `accepted`. All rows were decided on 2026-11-29.
* This PLAN is approved, and the owner says `proceed`, `execute the plan` or
  `do phase N`.
* The existing staged and unstaged Stage 7 work in the tree is committed or set
  aside by the owner. This PLAN does not stage or discard it.
* ~~go-sdk v1.6.1 is added to the pinned tool/dependency metadata and fetched by
  `make setup-network` for the legacy-peer fixture.~~ Superseded on 2026-11-29:
  the pin lives in the fixture, and qualification hosts must already have it
  cached (execution record, "where the v1.6.1 pin lives").

## Implementation Steps

Every phase follows the same rules. Its exit criterion is no blocker, every row
in the phase tested, and every plant caught. Two build passes are allowed; a
third is a deviation that stops for the owner. Suite and heavy runs go through
`~/.agents/skills/available-dev-hosts/scripts/pick-host` and `run-on-host`, or
through `run-heavy` on the session host, one heavy run per host. Normal builds
use CGO=0; only `-race` lanes use CGO=1. Plants run on scratch copies, never in
the tree. New tests are reconciled into `tools/test-inventory.json`.

### Phase 0 — Re-ground and spikes (read-only plus scratch)

1. Re-ground every line cited in the MADR's grounding table at HEAD, in this
   repository and the three consumers. Record the drift.
2. **S1, dual-era Streamable HTTP.** In a scratch module on go-sdk v1.8.0,
   find out whether one handler can serve legacy stateful sessions and modern
   stateless requests at once (the SDK requires `Stateless = true` for modern
   requests; a stateful handler answers modern requests with -32022). Outcome:
   either SDK-native, or a library dispatcher that routes by era (an
   `initialize` body or no modern `_meta`/`MCP-Protocol-Version` means legacy).
3. **S2, lossless raw arguments.** In scratch, register
   `AddTool[jsontext.Value, any]` with an explicit schema and forward an int64
   above 2^53, a decimal with 30 digits, and an unknown member. Outcome:
   whether FA02 needs `AddRawTool`.
4. **S3, stdio probe on a silent legacy server.** Observe go-sdk v1.8.0
   `Client.Connect` against a peer that never answers `server/discover`.
   Outcome: whether EI08's timeout must be supplied by the library.
5. **S4, consumer compile probe.** In a scratch clone of duckduckgo, port one
   tool to the current `mcp.AddTool` in-memory. Record any API friction as
   rows, not fixes.
6. Present the spike results. Any result that changes a decided row amends the
   MADR before Phase 1.

Exit: four spike records with commands and outputs; drift recorded; no tree change.

### Phase 1 — Era interoperability (EI01–EI16, FA23)

Files: `mcp/server.go`, `mcp/client.go`, `internal/transporthandle/io.go`,
`internal/transporthandle/policy.go`, `internal/transporthandle/http_server.go`,
`internal/transporthandle/http_client.go`, `internal/transporthandle/stream.go`,
a new `internal/contracttest/legacypeer/` module (own `go.mod`, pinning go-sdk
v1.6.1 as the legacy peer), and ~~`tools/versions.json`~~. Amended
2026-11-29 (see execution record): the peer is `.txt` fixtures, not a module;
`tools/versions.json` is untouched. Files added: `mcp/dispatch.go`,
`mcp/session.go`, `mcp/middleware_bridge.go`, `mcp/transport_lifecycle.go` and
the API inventory. FA15 and FA31 joined this phase.

1. Replace the modern-only pins (`mcp/server.go:131`,
   `internal/transporthandle/io.go:29`) with the SDK's supported list, narrowed
   by new `ServerOptions.ProtocolVersions` / `ClientOptions.ProtocolVersions`
   (EI07). Add `ClientOptions.DiscoverTimeout`, default 5 s (EI08).
2. Implement the HTTP dual-era path chosen by S1 (EI06) and the client HTTP
   fallback (EI03), reusing the SDK's behavior where S1/S3 show it complies.
3. Find the existing tests that assert legacy rejection, which encode 0002 G12.
   Re-express them under EI07 as modern-only narrowing tests, and record each
   in the execution record. Under the owner ruling the contract changed; no
   assertion is dropped.
4. Make the wire policy era-aware (EI13): thread the negotiated era into
   `policy.go` and the HTTP gate. Legacy shapes are accepted only on legacy
   connections, and a missing `resultType` there reads as `complete`.
5. HTTP rejections carry JSON-RPC bodies, `-32020` or `-32022` with
   `supported` (EI16). Unknown legacy session IDs get 404 (EI12). Legacy
   disconnects do not cancel; a `notifications/cancelled` POST is accepted
   (EI14).
6. Classify probe failures before any fallback (EI11). Add the per-`Connect`
   `DiscoverTimeout` and discard late discovery responses (EI15).
   Per the Phase 0 amendment:
   * EI08: a connection wrapper ends `server/discover` after the timeout,
     because the SDK has no knob.
   * EI04: after one retry, a recognized modern error ends `Connect` with a
     typed error before the SDK's `initialize` fallback.
   * EI06: the HTTP era dispatcher routes to a stateful (legacy) and a
     stateless (modern) SDK handler over one SDK server, using the recorded
     predicate. It reads the body under `http.MaxBytesReader`, with 413 on
     overflow.
   * FA30: the guarded gate passes `Mcp-Param-*` headers, and tools with
     invalid `x-mcp-header` values are excluded on HTTP.
7. Add the era matrix tests named in EI01–EI16 and FA23, on stdio and HTTP,
   against the legacy fixture and a modern peer.
8. Plants:
   * re-pin modern-only: EI02 and EI05 must fail;
   * remove the probe timeout: EI08 must hang to its test deadline and fail;
   * on a -32022 listing only modern versions, fall back to `initialize`:
     EI04 Modern must fail;
   * on a -32022 listing only legacy versions, never fall back: EI04 Legacy
     must fail;
   * cache legacy after a 403: EI11 must fail;
   * answer an unknown session with 400: EI12 must fail;
   * restore plain-text rejection: EI16 must fail;
   * restore the strict policy on legacy connections: EI13 must fail;
   * route legacy traffic to the stateless handler: EI06, EI12 and EI14 must
     fail;
   * read the dispatcher body with a truncating reader: the oversize-body
     test (413) must fail;
   * strip `Mcp-Param-*` at the gate: FA30 must fail.

Exit: EI rows green on the three native hosts at Go 1.27.4 with `-race`; plants caught.

### Phase 2 — Registration and handler safety (FA01–FA08, FA14, FA15, FA21, FA24, GC01, GC04)

Files: `mcp/tools.go`, `mcp/schema.go`, `mcp/server.go`, `mcp/output.go`,
`mcp/middleware_bridge.go`, plus tests.

1. FA02: `AddRawTool`, only if S2 requires it. Otherwise document the
   `jsontext.Value` pattern.
2. FA03: `Server.RemoveTools`, deterministic `tools/list` order, and list-change
   delivery on modern (`subscriptions/listen`) and legacy sessions. Includes
   FA31's `TestRemoveAllToolsListsEmpty`: removing every tool on a server with
   the declared capability lists empty.
3. FA07/FA08: always-on panic recovery and nil-result normalization inside the
   trusted bridge, with sanitized public errors.
4. FA01, FA04–FA06: tests only, unless they expose a defect.
5. ~~FA15 (option A): add `ClientSession.Probe`, era-dispatched; remove public
   `Ping` from `ClientSession` and `ServerSession`; update the API inventory.~~
   Moved to Phase 1 (owner ruling 2026-11-29, D06 deviation).
6. FA14 (option B): confirm the public API has no log-notification handler.
   Add a test showing that a legacy peer's `notifications/message` is dropped
   and does not disturb the session. Deviation 2026-12-10: `TestNoLogHandlerAPI`
   and `TestClientIgnoresLegacyLogNotification` are named by FA14 and were
   absent from every `*_test.go` at `d3e08cc`. Phase 8 adds them. This step's
   2026-11-29 wording stays. The Phase 2 execution entry is not rewritten.
7. FA21: an outbound result over `FrameBytes` becomes a per-request error and
   the connection survives; an inbound oversized frame stays a classified
   `ErrLimit`. FA24: a removal leaves in-flight calls running on their
   original handler.
8. GC01 and GC04: lenient per-tool schema delivery with diagnostics, and
   content-type and pagination round-trips.
9. FA25–FA29:
   * FA25: keep raw result bytes per request ID in the guarded transport and
     restore exact `structuredContent` at the bridge;
   * FA26: input-schema violations become `isError` results with bounded,
     actionable messages;
   * FA27: omit zero `structuredContent` on `isError` results;
   * FA28: document `outputSchema` inference;
   * FA29: add the `TextResult`, `JSONResult` and `ErrorResult` helpers.
10. Plants:
   * use the SDK-decoded `structuredContent`: FA25 must fail;
   * return input violations as protocol errors: FA26 must fail;
   * emit zero `structuredContent` on `isError`: FA27 must fail;
   * validate foreign tool schemas strictly: GC01 must fail;
   * drop recovery: the panic reaches the transport;
   * reorder list output: the determinism test fails;
   * round-trip raw arguments through `any`: the lossless test fails;
   * restore connection-fatal outbound oversize: FA21 must fail;
   * cancel in-flight calls on removal: FA24 must fail.

Exit: FA rows for this phase green; plants caught; API inventory and generated drift checks updated and passing.

### Phase 3 — Transports (FA09, FA11, FA22)

Files: `transport/transport.go`, `internal/transporthandle/` (new `command.go`
with Unix/Windows files as needed), plus tests.

1. `transport.Command(*exec.Cmd, *Limits)`: spawn, stderr hook, `Close`
   with a bounded grace period, then kill and reap; no zombie on any native host.
2. FA11: two `Server` instances serving two HTTP handlers in one process,
   with no shared state.
3. FA22: typed exec errors before probing (missing binary, not executable);
   a mid-call child exit becomes a classified interruption per in-flight call,
   with the stderr tail passed to the hook; no automatic restart.
4. Plants:
   * skip the reap: the zombie/handle-leak test fails;
   * share a registry across servers: the isolation test fails;
   * probe before checking the exec error: FA22 must fail.

Exit: green on the three native hosts; plants caught.

### Phase 4 — Fleet helpers (FA16, FA17)

FA16 option A (owner, 2026-11-29): a new nested module `fleet/` with its own
`go.mod`, which imports `mcp` and is never imported by it.

*(Annotation, 2026-12-13: FA16 is superseded by owner ruling. The module moves
to mcp-server-magictools, and Phase 9 removes it here. This phase's text and
its execution entries stay as written.)*

1. `fleet/recall`: a recall client over the library client (dual-era),
   replacing `mcplib.RecallClient` / `WaitForRecallServer`. It calls `get`,
   `list`, `search`, `save_to_recall` and `get_metrics` and prefers
   `structuredContent.data`.
2. `fleet/diagnostics`: `get_internal_logs` tool plus a bounded log buffer.
3. `fleet/orchestrator`: the signal in `_meta` (FA17) and owned-mode detection.
4. `fleet/stdio`: expected-shutdown classification, if the core's errors do not
   already cover it.
5. Plants: emit the signal as content (FA17 fails); exceed the log buffer
   bound (the bound test fails).

Exit: fleet tests green; the core `mcp` dependency closure is unchanged
(dependency check passes, plant: import `fleet` from `mcp`).

### Phase 5 — v0.x qualification and release candidate

1. Consumer acceptance suite under `internal/contracttest/consumers/`: one
   fixture per consumer, shaped from its real registrations (three duckduckgo
   tools, recall's read-only/admin split and reload, magictools' proxy, resource
   template and prompt, including a downstream with non-conforming tool schemas
   and every content type). Run in-memory, stdio and Streamable HTTP.
2. Official conformance (prepared runner, release-preparation ledger) for the
   advertised server and client features. Every advertised but unscored feature
   needs a local test.
3. `-race` suite on the three native hosts at Go 1.27.4; Go 1.27.0 floor
   compile of both modules (and `fleet` under FA16 A).
4. Existing gates: `make pre-add-check`, `make lint`, `make generate-check`,
   `make docs-check`.
5. Write `docs/guides/migrate-from-mcplib.md` (symbol-by-symbol map) and a
   `CHANGELOG.md`. Update `docs/architecture.md` (dual-era, release tracks).
6. Known issues: list the SDK lifecycle defects carried from 0002 Stage 7 with
   their evidence.
7. Present the candidate commit for the owner's tag instruction. Module tags:
   `v0.1.0`, and `fleet/v0.1.0` under FA16 A.

Exit: every decided row tested and green; conformance has no failing or
unscored advertised case; release notes present.

### Phase 6 — Consumer handoff (not executed from this repository)

For each consumer in order (duckduckgo, recall, magictools), the consumer
repository writes its own dependency MADR and migration PLAN. Those raise `go`
to at least 1.27.0 where needed (FA18) and pin the exact tag. This repository records each
consumer's acceptance outcome in this PLAN's execution record, and feeds
defects back as new rows.

### Phase 8 — Large binary delivery without a logging channel (FA39–FA45, FA14 gap)

Owner ruling 2026-12-10, [GitHub issue 1](https://github.com/maccavelli/go-mcp-lib/issues/1). MADR section [Binary delivery amendment 2026-12-10](0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md#binary-delivery-amendment-2026-12-10). Same topic as FA14. This PLAN stays `in-progress`. Phase 7 is the CI/CD work already in the execution record and has no heading here, so this phase is 8.

Do not add a logging sender, `ClientOptions.LegacyLog`, or an `mcplib/hfsc` dependency (FA43–FA45). Do not add a function that splits a blob into parts (FA42). Package tests `go test ./mcp` and `go test ./transport` may stay on the session host. A module suite uses `run-heavy` or `run-on-host`, one heavy run per host.

Red-first, as the 2026-11-29 TDD directive. For each new helper or behavior, write the test, run it, and see it fail for the reason the row names before changing production code. The FA14 tests are the gap in the deviation below: write them first against unmodified source. If they already pass, the gap was the missing tests and the behavior was already present; record that and do not break the code to manufacture a red run. If they fail, fix until green. Plants run on a scratch copy, never in the tree, and each must be seen to fail.

1. Re-ground every line this phase cites, at the execution HEAD, before any edit. Record drift in the execution record. Lines read while writing this phase, at `d3e08cc`:
   * `mcp/session.go:13-15` and `ServerSession` methods at lines 23, 32, 49, 71 and 98. No `Log`. Further methods are `Wait` and `Err` (`mcp/transport_lifecycle.go`) and `EndSubscription` and `Shutdown` (`mcp/subscriptions.go`).
   * `mcp/results.go:11-37`: `TextResult`, `JSONResult`, `ErrorResult` only.
   * `protocol/owned.go`: `BlobResourceContents` 50-56, `ContentBlockFromImageContent` 857, `ContentBlockFromResourceLink` 889, `ImageContent` 1728-1735, `LoggingMessageNotification` 2759, `LoggingMessageNotificationParams` 2779, `ResourceLink` 3726-3737 (`Meta` at 3727). Issue 1 cited 2758 and 2778.
   * `mcp/resources.go`: `AddResource` 133, `AddResourceTemplate` 187, bridge `ToSDK` 215-230.
   * `mcp/request.go:187` `ResourceHandler`. `mcp/client.go:419` `ReadResource`.
   * `codec/codec.go:23-25` `DefaultBounds` `MaxFrameBytes` `4 << 20`. `internal/transporthandle/policy.go:11-18` `Limits`, and `resolveLimits` 22-30 (default `4 << 20`, frame ceiling `16 << 20`, hard cap `64 << 20`, `AllowLargeFrames`). `transport/transport.go:29-30` is the public alias.
   * `mcp/oversize_test.go:85` `TestOutboundOversizePerRequest`.
   * No `hfsc` and no `LegacyLog` in `go.mod` or `*.go`.
2. FA39. Write `TestImageResultOneBlock` and see it fail, then add `mcp.ImageResult` in `mcp/results.go`. The helper builds one block and does not take or check a frame limit. Then write `TestImageResultOversizePerRequest` against a small `FrameBytes`, in the shape of `TestOutboundOversizePerRequest`: the image result is a per-request error and a later call on the same session succeeds. Use a small limit, not a 10 MiB fixture. See the oversize test fail before relying on FA21.
3. FA40. Write `TestResourceLinkResult` and see it fail, then add `mcp.ResourceLinkResult`. The fixture puts a SHA-256 in the link's `_meta` and a summary that does not contain that digest or any file bytes. The result is one `resource_link` plus that text, and `_meta` still holds the digest.
4. FA41. Write `TestBlobResourceRoundTrip` and `TestBlobResourceTemplateRoundTrip` and see them fail. A handler returns `BlobResourceContents` for a JPEG fixture (bytes beginning `FF D8 FF`). `ReadResource` returns those bytes, the same URI and the same `mimeType`, not a text resource. Cover `AddResource` and `AddResourceTemplate`. The URIs are fixtures. This repository does not choose a consumer URI scheme.
5. FA42. Write `TestBlobReadOversizePerRequest` and `TestBlobPartReadsConcatenate` and see them fail. The oversize read's encoded form exceeds the test's `FrameBytes`, fails that request (FA21), and the session survives. The same bytes, registered by the test as two part resources, succeed and concatenate to the original. No production split helper. Then document the FA42 arithmetic on the `Limits` comments in `transport/transport.go` and `internal/transporthandle/policy.go`: 4 MiB default, 4/3 base64, explicit `FrameBytes` up to 16 MiB without permission and up to the 64 MiB hard cap with `AllowLargeFrames`, the HTTP SSE `EventBytes` bound (8 MiB without permission, 16 MiB with `AllowLargeEvents`), and the 10 MiB image (10,485,760 bytes, 13,981,016 base64 characters) does not fit in 4 MiB and is 2,796,200 bytes under 16 MiB before the JSON wrapper. State that part reads remain the supported path and raised limits are an optional configuration.
6. FA43–FA45 and the FA14 gap. Write `TestNoLoggingSender`, `TestNoLegacyLogOption`, `TestNoHFSCDependency`, `TestNoLogHandlerAPI` and `TestClientIgnoresLegacyLogNotification`. The inventory tests fail if a `Log` method, a `LegacyLog` option, a log-notification handler, or an hfsc import appears. The legacy-notification test shows a `notifications/message` from a peer is dropped and the session stays usable.
7. Plants, each on a scratch copy, each seen to fail:
   * make `ImageResult` return an error or truncate when `data` is long: `TestImageResultOneBlock` fails;
   * deliver the oversized image result and keep the session only if the call succeeded: `TestImageResultOversizePerRequest` fails;
   * drop the link `_meta` and put the digest only in the text: `TestResourceLinkResult` fails;
   * return `TextResourceContents` for the JPEG: both FA41 tests fail;
   * accept the oversize blob read, or end the session: `TestBlobReadOversizePerRequest` fails;
   * return one part twice: `TestBlobPartReadsConcatenate` fails;
   * add `ServerSession.Log`: `TestNoLoggingSender` and `TestNoLogHandlerAPI` fail;
   * add `ClientOptions.LegacyLog`: `TestNoLegacyLogOption` fails;
   * import an hfsc package: `TestNoHFSCDependency` fails;
   * handle `notifications/message` instead of dropping it: `TestClientIgnoresLegacyLogNotification` fails.
8. Reconcile the new tests into `tools/test-inventory.json` when that gate still lists them.

Exit: no blocker; FA39–FA45 green; `TestClientIgnoresLegacyLogNotification` and `TestNoLogHandlerAPI` green; every plant caught on its scratch copy.

Out of this phase: `fetch_image` and the magictools artifact store, the numeric HFSC cap, harness scratch directories, and any reversal of FA13 or FA14.

### Phase 9 — Remove the fleet module after its move to magictools (FR10–FR58)

**Approved 2026-12-15.** The owner, verbatim: "do this: approved and accepted: Do you approve the 0048 PLAN and 0016 Phase 9, and should I start 0048 Phase 0 once magictools is pushed?". This approves the phase. It does not start it. Phase 9 still waits on everything listed under "Waits on" below, including the owner's separate `do phase 9`.

Proposed 2026-12-13. MADR section [Fleet relocation amendment 2026-12-13](0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md#fleet-relocation-amendment-2026-12-13). Owner rulings FR01–FR04, and record pass 2's FR05–FR08, FR60 and FR61. This is the only go-mcp-lib work the owner resumed (FR01). *Record pass 3, 2026-12-15:* re-grounded at `ce43c67`; FR62 (owner, 2026-12-15) orders 0022 before this phase, and this phase is written against the tree after 0022's build. *Record pass 4, 2026-12-15:* the annotated tag (0048 P8) changes the SHA comparison of FR50 (1) and FR59 to two SHAs; the `@latest` read has one 300-second wait; the cross-repository order below states the commit order here; the row-to-check map gains FR06 to FR08, FR30, FR32 and FR40 to FR43, and FR21 a plant.

**Waits on, all of them:** the amendment `accepted` and pushed (FR05)~~, with FR60 and FR61 ruled~~ (both ruled in record pass 2); the magictools move landed under magictools record 0048; the tag `fleet/v0.2.0` on magictools' origin and passing the P2 evidence (FR50, FR59); ~~`fleet/v0.1.1` on origin before step 4 when FR60 selects A or C (FR51);~~ *record pass 3:* [0022-MADR-make-wsl-linux-preflight-role-non-required.md](0022-MADR-make-wsl-linux-preflight-role-non-required.md) built and committed on `main` (FR62); and the owner's `do phase 9`. At `ce43c67` FR05 holds (`cd69f75` on `origin/main`); the magictools move, `fleet/v0.2.0` and 0022's build do not exist yet.

**Cross-repository order (record pass 3; amended in record pass 4).** (1) ~~Both repositories' record passes of 2026-12-15 committed and pushed by the owner.~~ *Record pass 4:* magictools' record pass 5 is committed and pushed by the owner; this repository's record passes are not a gate for it (magictools 0048 E1 holds: the accepted amendment is on this repository's `origin/main`). Here the order is: 0022's build is committed first (when this pass was drafted the index held it staged; by the end of the pass it was committed as `c070de7`, so this step holds); then this pair's record passes (3 and 4) are committed, staged by path, with only `docs/README.md`'s 0016 hunk (0022's files and its `docs/README.md` hunk belong to 0022's commit and are not restaged here). (2) In parallel: 0022's build here (another stream, its own pair), and magictools 0048 Phases 0 to 3, with magictools' E7 freeze of its other streams from Phase 1's commit to the pushed tag. (3) magictools pushes the move, CI green, tags `fleet/v0.2.0`, records the P2 evidence and the tag SHA, and hands them to the coordinator (0048 Phase 4). (4) This phase, when every "Waits on" item holds. (5) mcp-server-duckduckgo moves to the new path under its own record; it is the only importer of the old path and builds on `fleet/v0.1.0` from the proxy until then (FR30, FR31, FR33; greenfield, FR06).

**Files.** Deleted: the 22 tracked files under `fleet/` (FR10). Edited: `scripts/gate_common.py`, `scripts/library_layout.py`, `scripts/prepare.py` (FR11, FR25); `tools/test-inventory.json` (FR12); `tools/cicd-profile.json` (FR13); `scripts/test_gate.py`, `scripts/test_make_tasks.py`, `scripts/test_library_layout.py`, `scripts/test_cicd_contract.py` (FR15, FR25); `docs/architecture.md`, `docs/guides/migrate-from-mcplib.md`, `docs/guides/runtime-import-migration.md`, `CHANGELOG.md` (FR16); this pair and `docs/README.md`. ~~Under FR60 A or C, `fleet/go.mod` in its own earlier commit. Under FR61 A, 0020's MADR and PLAN for the S18 annotation.~~ (Struck, record pass 2: FR60 ruled no tag; the 0020 annotation was written in record pass 2, so Phase 9 edits no 0020 file.) Nothing else: no `.go` file outside `fleet/`, no root or `cmd/mcpgen` `go.mod` or `go.sum` (FR20, FR21). *Record pass 3:* the lines inside those files, at `ce43c67` and re-grounded on 0022's build in step 0: `tools/cicd-profile.json:12,361,365,378-379,665,671` and the module factor of `:416`; `scripts/test_cicd_contract.py:178,438,453,467,569-572,733,795,863`; `scripts/test_make_tasks.py:43-45,102,111,126,143-145,280-351`; `docs/architecture.md:5-6,25-29,38-40,58-61,146-147,161-162`; `docs/guides/runtime-import-migration.md:10,21-22,32`. No `0022-*` file, and none of 0022's own lines (`tools/cicd-profile.json` `wsl-linux` `applicability` and `reason`, `:414`, `:418`; `scripts/test_cicd_contract.py:436`, `:644`, `:669-670`; `tools/acceptance-inventory.json:3020`; `docs/architecture.md:176`) beyond the shared module factor (FR62). *Phase 9 pass 2, 2026-12-15 (FR63, Phase 9 deviation 1; owner: "Teach inventory-check"):* the list gains `scripts/acceptance_inventory.py` (`check_inventory` reads `tools/test-inventory.json` and refuses a stray or missing `modules` key). Its test file is `scripts/test_gate.py` (`import acceptance_inventory as inventory`, `TestRepairA01Evidence`), already listed; no new test file.

**Hosts (FR07).** WSL is out of test rotation. Tests run on this macOS machine, the Linux machine and the Windows laptop in native Windows. Every `run-on-host` call names `--need darwin`, `--need windows` or `--need linux --race` (`--race` keeps placement off WSL), never `--distro`. `make preflight` is not a Phase 9 command (its WSL dispatch is 0020 row S33's question). *Record pass 3:* 0022's Phase 2 `make preflight` dispatches legs to all three hosts; no Phase 9 heavy run starts while it runs (`run-heavy --status` before each), and no `-race` run ever targets WSL.

Not in this phase: any magictools or duckduckgo change (FR30), a root tag (FR40), go-sdk (FR04), the owner's 0021 report (FR43).

Red-first, as the 2026-11-29 TDD directive. Every new or changed gate test is run against the pre-removal tree and seen to fail for the reason its row names before the removal. Plants run on scratch copies, never in the tree. Heavy targets queue through `run-heavy` themselves (`docs/architecture.md`); any other suite run uses `~/.agents/skills/available-dev-hosts/scripts/run-heavy` or `run-on-host`, one heavy run per host. Each command's output goes to a scratch log and its exit status is captured before any filter.

**Step 0 — Re-ground (read-only).** Stop on any failure below and report it; do not work around it.

* *Record pass 3, first:* 0022 built and committed (FR62). `git log --oneline -- tools/cicd-profile.json scripts/test_cicd_contract.py docs/architecture.md` names 0022's build commit, an ancestor of `HEAD`. Re-ground on its committed edits: `tools/cicd-profile.json` has `wsl-linux` `"applicability": "deferred"` with a `reason`, and three required roles; `test_complete_results_certify` asserts the roles `{darwin-session, linux-standalone, windows-native}` and `3 * 1 * 3` `test` cells, and `test_floor_below_preferred_keeps_two_compilers` `3 * 2 * 3`; the `native.matrix` strings and `docs/architecture.md:176` read as 0022 W12 left them. Record each line number as it now stands; the step-3 and step-4 edits use those numbers. 0022 not committed, or its edits other than W01 to W12 describe, stops step 0.
* Re-read every line the amendment's grounding table cites, at the execution `HEAD`. Record drift. *Record pass 3:* the citations re-made at `ce43c67` are the MADR's (`scripts/test_make_tasks.py:280-351`, `scripts/test_cicd_contract.py:438,453`, `docs/guides/runtime-import-migration.md:32`, `tools/cicd-profile.json:416`, `scripts/cicd_profile.py:150`); every line cited after `scripts/test_make_tasks.py:151` moved +14 with 0023.
* Re-run the removal inventory: `git grep -n -i fleet -- ':!fleet' ':!docs/decisions' ':!docs/reports'`. Classify every hit as the module or the build-host fleet (FR14). A module hit outside the Files list is a deviation that stops for the owner.
* Tags: `v0.1.0` and `fleet/v0.1.0` resolve to `e63626a`, locally and in `git ls-remote --tags origin` (FR22).
* `fleet/v0.2.0`: ~~`git ls-remote --tags <magictools origin> refs/tags/fleet/v0.2.0` prints one line, and in a scratch module `go list -m <new fleet path>@v0.2.0` exits 0 (FR50).~~ the P2 evidence, (1) to (3), in FR50's pinned environment (`GOPROXY=https://proxy.golang.org`, `GOSUMDB=sum.golang.org`, `GOPRIVATE`, `GONOPROXY`, `GONOSUMDB` empty, `GOFLAGS=-mod=mod`, `GOWORK=off`), in an empty scratch module; the `ls-remote` SHA equals the one magictools 0048 Phase 3 recorded (FR59). *Record pass 4 (0048 P8):* the tag is annotated, so the read is `git ls-remote --tags <magictools origin> refs/tags/fleet/v0.2.0 'refs/tags/fleet/v0.2.0^{}'`, exactly two lines, and each of the two SHAs (tag object, peeled commit) equals the one 0048 Phase 3 recorded under that name; the tag-object SHA is never compared with a commit. `@latest` (P2 evidence (2)) is read once; when stale, after one bounded wait of 300 seconds it is read once more; stale twice stops step 0.
* Order: the commit date of the commit that set this amendment `accepted` on `origin/main` (FR05) and magictools' first fleet commit date, both recorded; the first precedes the second (FR02).
* `git diff --stat <copy source commit> HEAD -- fleet` is empty, with the source commit read from `fleet/CHANGELOG.md` at magictools' `fleet/v0.2.0`, equal to 0048's execution record, and an ancestor of `origin/main` (FR56).
* The `func Test*` list under `fleet/` equals the 39 inventory entries plus `TestMain`, and magictools' list at `fleet/v0.2.0` equals it minus the five names of FR57 (35 names) (FR57).
* duckduckgo's `go.mod:3,5` and `:11-12` read and recorded (FR33). *Record pass 3:* at duckduckgo `320409b`: `go 1.27.0`, `toolchain go1.27.4`, `go-mcp-lib v0.1.0`, `go-mcp-lib/fleet v0.1.0`, seven Go files importing the fleet module. Re-run the dependants search (every `go.mod`, `go.sum`, `go.work` under the local checkout of the fleet repositories, read-only): duckduckgo stays the only importer of either go-mcp-lib module; a second importer stops step 0. *Phase 9 pass 2, 2026-12-15 (Phase 9 deviation 2; owner: "Fleet module only (Recommended)"):* the stop is narrowed to the fleet module. duckduckgo stays the only importer of `github.com/maccavelli/go-mcp-lib/fleet`; any other importer of that path stops step 0. Importers of the root module `github.com/maccavelli/go-mcp-lib`, such as magictools' moved `fleet/go.mod:5`, are expected and allowed (FR21) and are recorded, not a stop. duckduckgo stays on `fleet/v0.1.0` from the proxy (greenfield, FR06); its refactor is its own record.
* 0020's MADR holds the "Amendment, 2026-12-13 (WSL out of test rotation)" section (FR61). *Record pass 3:* matched by that prefix; the heading reads "… (WSL out of test rotation; proposed while S33 is open)" at `0020-MADR-move-go-toolchain-pin-to-1-27-5.md:174`.
* No `presentation` package under `fleet/` (FR42). No `go.work` (FR55).
* `git status --short` is empty, or the owner has said how the listed paths are handled.

1. **Baseline gate (FR52), on the pre-removal `HEAD`.** `make pre-add-check`, `make inventory-check`, `make gate-selftest`, `make coverage-check`, `make docs-check`, `make check-records`, `make markdownlint`. Record each exit status and log path. All exit 0, or stop: a red baseline is a pre-existing defect for the owner, not for this phase.
2. ~~**Deprecation commit (FR60 A or C only).** Add `// Deprecated: moved to <new fleet path>; use fleet/v0.2.0 or later there.` above the `module` line of `fleet/go.mod`. Nothing else changes. Run the step-1 gate on it. Stage by path; the owner commits. The owner tags `fleet/v0.1.1` and pushes on an explicit instruction in the same turn. Then check: `git ls-remote --tags origin refs/tags/fleet/v0.1.1` prints one line (FR51); `git show fleet/v0.1.1:fleet/go.mod` requires root `v0.1.0` (FR40) and says `go 1.27.5` (FR41); in a scratch module, `go list -m -u -json github.com/maccavelli/go-mcp-lib/fleet@v0.1.0` reports the `Deprecated` text once the proxy serves `v0.1.1`.~~ *(Struck, record pass 2: FR60 ruled "No tag; remove directly". No deprecation commit, no tag, no wait on the proxy. Step 3 follows step 1.)*
3. **Red first.** Change the script tests for the two-module state, then run them against the unmodified pre-removal tree. Each must fail for the reason named:
   * `TestModuleSelection` (was `TestFleetModuleSelection`) expects `[("runtime", "."), ("generator", "cmd/mcpgen")]` and rejects `--module fleet`: fails because `fleet` is still selected (FR11).
   * The layout test expects "module boundary inventory must be root and cmd/mcpgen only": fails while `fleet/go.mod` exists (FR11).
   * `test_prepare_rejects_every_replacement`: fails because the fleet `replace` is still reviewed (FR11).
   * The FR25 layout tests: a core package importing the new fleet path, and a `go.mod` requiring either fleet module, each rejected with a named reason. They fail because the gate does not yet check them. The old-path import case already passes at `scripts/library_layout.py:78-79`; record that and do not break the gate to manufacture a red run.
   * `test_gate.py:400` expects the fixture list without `fleet/recall/testdata/legacyrecall`: fails while the fixture exists.
   * The `test_cicd_contract.py` cases at the grounded lines, re-expressed for two modules: record which fail and why. *Record pass 3 (FR15, FR62):* `test_complete_results_certify` expects `3 * 1 * 2` `test` cells ("three environment cells times one compiler times two modules") and `test_floor_below_preferred_keeps_two_compilers` `3 * 2 * 2`: both fail on the pre-removal tree, which has 9 and 18; the `missing-module` plant re-pointed at a remaining module.
   * *Phase 9 pass 2 (FR63):* a `scripts/test_gate.py` test plants a `modules.fleet` key (and an invented one) in a scratch `tools/test-inventory.json` beside a matching acceptance inventory and expects `check_inventory` to fail naming the key: fails because the leaf never reads the test inventory.
   * Record each script test file's test-method count before the change (FR15).
4. **Removal, one change (FR53).** Delete `fleet/` (FR10). Edit the wiring (FR11), add the FR25 checks, delete `modules.fleet` from the inventory (FR12), teach the inventory leaf to read the test inventory's module keys (FR63, Phase 9 pass 2), edit the profile and its acceptance and control names (FR13, FR15), keep the host-fleet wiring (FR14), and edit the docs and `CHANGELOG.md` (FR16).
5. **Green.** The step-3 tests pass. Then:
   * the step-1 gate on the candidate, every command exit 0, with no lane ending in `.fleet` (such as `coverage.fleet`) in the logs, where the step-1 logs show one (FR52);
   * FR54: in root and `cmd/mcpgen`, `GOWORK=off GOFLAGS=-mod=readonly GOPROXY=off go list -deps -test ./...` names no package under either fleet path; `go list -m all` names neither fleet module; `git grep -n -E 'go-mcp-lib/fleet' -- '*.go' '*.mod' '*.sum' '*.txt'` prints nothing, after the same command shows a control match on the pre-removal tree;
   * FR16: `git grep -n -E 'go-mcp-lib/fleet|fleet/go\.mod' -- ':!docs/decisions' ':!docs/reports' ':!CHANGELOG.md'` prints nothing, after a control match on the pre-removal tree;
   * FR20, FR21: `git diff --exit-code <pre-removal> -- go.mod go.sum cmd/mcpgen/go.mod cmd/mcpgen/go.sum` and `git diff --exit-code <pre-removal> -- '*.go' ':!fleet'` exit 0; FR04's `go list -m github.com/modelcontextprotocol/go-sdk` exits 0 in the root module;
   * FR12: the inventory's `modules` keys are `runtime` (322) and `generator` (130);
   * FR22: both tags still resolve to `e63626a`;
   * FR15: each script test file's test-method count after the change, beside the step-3 count, with every removed method named with its replacement.
6. **Plants, each on a scratch copy of the candidate, each seen to fail:**
   * restore `fleet/` with the wiring removed: the layout gate fails on the module inventory (FR53);
   * restore the `fleet` key in `MODULES` with the tree gone: the gate fails (FR53);
   * leave one `modules.fleet` entry in the inventory: `make inventory-check` fails (FR53); *Phase 9 pass 2, 2026-12-15 (FR63, deviation 1):* this holds only once `check_inventory` reads `tools/test-inventory.json`, which FR63 adds in step 4; at pass 1 the leaf did not read it and the plant passed;
   * leave `modules.fleet` in the profile: the ledger check fails (FR53);
   * a core test file importing `github.com/maccavelli/go-mcp-lib/fleet/stdio`: the layout gate fails with "core imports fleet helpers" (FR25);
   * a core file importing the new fleet path: the layout gate fails (FR25);
   * a root `go.mod` `require` of either fleet module: the layout gate fails (FR25);
   * a `replace` in the root `go.mod`: preparation fails (FR11);
   * delete the go-sdk requirement from the root `go.mod`: FR04's `go list -m` check fails;
   * *record pass 4 (FR21):* delete one exported identifier from a root `.go` file outside `fleet/` (the `mcp` package, say): `git diff --exit-code <pre-removal> -- '*.go' ':!fleet'` exits 1 naming the file;
   * step 0's checks, each run once against a planted input in scratch (added in record pass 2): the P2 evidence at `v0.9.9` fails at resolution, naming `v0.9.9` (FR50); an altered recorded SHA fails the tag comparison (FR59); a scratch clone with one `fleet/` `.go` line changed after the copy source commit gives a non-empty diff (FR56); magictools' test list with one carried name removed prints `FAIL` naming it (FR57); the acceptance read of FR05 at `3bb7dcd` fails (FR05); *record pass 4:* the FR59 comparison with the recorded tag-object SHA replaced by the commit's SHA fails, and with a lightweight tag (one line, no `^{}` line) fails; the FR21 plant below; *record pass 3:* step 0's 0022 read run against a scratch checkout of `ce43c67` (`wsl-linux` still `required`) stops step 0 (FR62).
7. **FR61, as ruled.** ~~Under A, add the dated S18 annotation to 0020's MADR and a matching PLAN entry, worded as the owner approved. Under B this phase does not start until 0020 closes. Under C, record in 0020's PLAN which commit its WSL leg must run on.~~ *(Struck, record pass 2: the owner ruled WSL out of test rotation and Phase 9 does not wait. The 0020 annotation was written in record pass 2. This step only confirms, in step 0, that it exists.)*
8. **Records and staging.** Write the execution entry with every command, exit status and log path, and what was not done. Update the 0016 rows of `docs/README.md`. Run `make check-records` and `make markdownlint`. Stage by path only the Files list; show `git diff --cached --stat`. The owner commits, and pushes on an explicit ask. *Record pass 3:* the owner's actions for this phase are: `do phase 9` at the start; the commit at this step; the push on an explicit ask; nothing is tagged (FR40, FR60).
9. **After the owner's push (FR31).** In a scratch clone of duckduckgo at its `HEAD`, with `GOWORK=off`: `go mod download github.com/maccavelli/go-mcp-lib/fleet@v0.1.0` and `go build ./...`, both exit 0. Record the result. Nothing is written to duckduckgo.

**Row-to-check map (record pass 3; rows FR06 to FR08, FR30, FR32 and FR40 to FR43 added in record pass 4, each pointing at its existing check in the MADR).** One line per decided FR row Phase 9 checks; each check is seen failing on its plant (step 3 red runs, step 6 plants) before it counts. A row whose plant column says "—" is a state read or a review, not a gate that can fail on a planted input.

| Row | Check | Plant or red run | Step |
| :--- | :--- | :--- | :--- |
| FR01 | `git diff --name-only <pre-removal>..<removal>` names only the Files list | — | 8 |
| FR02, FR05 | the acceptance commit's date before magictools' first fleet commit; FR05's Python read at `origin/main` | the read at `3bb7dcd` | 0, 6 |
| FR06 | FR57's comparison of test names (35 carried, the legacy tests and fixture dropped) and FR10's `git ls-files fleet` printing nothing | one carried name removed (FR57); `fleet/` restored (FR53) | 0, 5, 6 |
| FR07 | every `run-on-host` line of the execution entry names `--need darwin`, `--need windows` or `--need linux --race`, none `--distro`; 0020's "Amendment, 2026-12-13" heading present by prefix (FR61) | — (a read of the execution entry) | 0, 8 |
| FR08 | `git diff --name-only <pre-removal>..<removal>` names no `LICENSE` file; none exists at the root or in `fleet/` | — (a read) | 8 |
| FR03, FR22, FR60 | `git tag -l 'fleet/*'` and `git ls-remote --tags origin 'refs/tags/fleet/*'` list only `fleet/v0.1.0` at `e63626a` | — | 0, 5 |
| FR04, FR20 | `go list -m github.com/modelcontextprotocol/go-sdk` exit 0; `git diff --exit-code <pre-removal> -- go.mod go.sum cmd/mcpgen/go.mod cmd/mcpgen/go.sum` | the go-sdk requirement deleted | 5, 6 |
| FR10 | `git ls-files fleet` prints nothing | `fleet/` restored with the wiring removed | 5, 6 |
| FR11 | `TestModuleSelection`, the two-module layout test, `test_prepare_rejects_every_replacement` | red on the pre-removal tree; a root `replace` | 3, 6 |
| FR12 | inventory keys `runtime` 322, `generator` 130; `make inventory-check` (*Phase 9 pass 2:* it reads the test inventory's keys, FR63) | one `modules.fleet` entry left | 5, 6 |
| FR13 | `cicd_profile.ledger_errors` (`scripts/cicd_profile.py:150`) empty through `make gate-selftest` | `modules.fleet` left in the profile | 5, 6 |
| FR14 | the host-fleet adapter, `fleet.lifecycle` and the `fleet` routes still present | — | 5 |
| FR15 | `make gate-selftest`; the method counts before and after; the `3 * 1 * 2` and `3 * 2 * 2` cell counts | red on the pre-removal tree | 3, 5 |
| FR16 | the `git grep` of FR16 prints nothing after a control match; `make docs-check` | the control match on the pre-removal tree | 5 |
| FR21 | `git diff --exit-code <pre-removal> -- '*.go' ':!fleet'`; `TestOwnedPublicAPI` | one exported identifier deleted from a root `.go` file in scratch: the `git diff` exits 1 (record pass 4) | 5, 6 |
| FR25 | the FR25 layout tests | the three scratch imports or requires | 3, 6 |
| FR30 | `git diff --name-only <pre-removal>..<removal>` names no path outside this repository; the hand-off names the duckduckgo follow-up | — (a read) | 8 |
| FR32 | nothing in Phase 9: it removes no identifier duckduckgo uses (FR21's diff); a later root tag's record carries the compile check | FR21's plant | 5 |
| FR40 | `git tag -l 'v*'` unchanged and `git tag -l 'fleet/*'` lists only `fleet/v0.1.0`, before and after | — (a read) | 0, 5 |
| FR41 | magictools 0048 M4's `go-line` check and `fleet-go-line` (G21) in its CI; FR40's tag listing | — (magictools' check) | 0 |
| FR42 | no `presentation` package under `fleet/` | `fleet/presentation` restored in scratch: the listing is non-empty | 0 |
| FR43 | `git diff --name-only <pre-removal>..<removal>` does not name `docs/reports/0021-REPORT-owned-schema-types-and-sdk-bridge.md` | — (a read) | 8 |
| FR31 | duckduckgo scratch clone: `go mod download …/fleet@v0.1.0` and `go build ./...` | — | 9 |
| FR33 | duckduckgo `go.mod:3,5` recorded; *Phase 9 pass 2 (deviation 2):* the dependants search stops only on a second importer of the fleet module; root-module importers are recorded (FR21) | — | 0 |
| FR50, FR59 | the P2 evidence (1) to (3); *record pass 4 (P8):* the two-line `ls-remote` read, each of the tag-object and peeled SHAs equals 0048's record under that name; `@latest` one read, one 300-second wait, one read | `v0.9.9`; an altered SHA; the tag-object SHA replaced by the commit's; a lightweight tag | 0, 6 |
| FR52 | the step-1 gate before and the step-5 gate after, no `.fleet` lane after | — | 1, 5 |
| FR53 | the four partial-state plants (*Phase 9 pass 2:* the inventory plant's `make inventory-check` holds through FR63) | each fails | 6 |
| FR54 | `go list -deps -test ./...` and `go list -m all` name no fleet module; the `git grep` after a control | a core import of `go-mcp-lib/fleet/stdio` | 5, 6 |
| FR55 | no `go.work` | — | 0, 5 |
| FR56 | `git diff --stat <copy source> HEAD -- fleet` empty | a scratch `fleet/` line changed | 0, 6 |
| FR57 | the Python comparison of test names | one carried name removed | 0, 6 |
| FR61 | 0020's amendment heading present by prefix | — | 0 |
| FR62 | 0022's build commit an ancestor of `HEAD`; the three-role profile and contract test as 0022 left them | the read at `ce43c67` | 0, 6 |
| FR63 | `scripts/test_gate.py` test of `check_inventory` against the test inventory's keys; `make inventory-check` | red on the pre-removal tree; a scratch clone of the candidate with a `modules.fleet` entry left: `make inventory-check` fails | 3, 5, 6 |

Exit: no blocker; every FR row whose outcome Phase 9 owns is checked, none open; every plant in step 6 caught on its scratch copy; the before and after gate runs both exit 0.

## Verification

| Phase | Gate | Evidence retained |
| :--- | :--- | :--- |
| 0 | Spike commands and outputs | scratch logs referenced in the execution record |
| 1–4 | Row tests green on three native hosts with `-race`; plants caught | per-pass execution entry with exit codes |
| 5 | Acceptance suite, conformance subset, floor compile, repository gates | release-candidate entry; conformance report |
| 6 | Consumer acceptance against the tag | consumer PLAN references |
| 8 | FA39–FA45 and the two FA14 tests green; plants caught on scratch copies | execution entry with the red runs, the green runs, and each plant's failure |
| 9 | Step-0 re-ground; the gate before and after the removal; FR54's no-import checks; plants caught on scratch copies; duckduckgo's pinned build after the push | execution entry with every command, exit status and log path, the red runs, and each plant's failure |

## Rollout

Rollout is consumer-by-consumer, in the MADR's order. A consumer stays on
mcplib until its own acceptance passes against an exact go-mcp-lib tag.

## Rollback

* For a library phase: revert that phase's commit. Phases are committed only
  after their exit criterion holds.
* For a consumer: revert its dependency change. mcplib is untouched by this PLAN.
* For a defective v0.x tag: never move it. A patch tag supersedes it, with
  `retract` in `go.mod` when a version is unsafe.
* For Phase 9 (FR58): revert the removal commit, which restores the three
  modules and their gate wiring. Tags stay as they are~~; a `fleet/v0.1.1` tag is
  never moved or deleted~~ (struck, record pass 2: FR60 ruled no tag). Then
  re-run the step-1 gate.

## Completion Criteria

* Every decided EI and FA row has a passing test, and each new gate was seen to
  fail on its plant.
* Phase 5's release candidate passed its gates, and the owner has tagged it on
  explicit instruction.
* duckduckgo, recall and magictools each record an accepted migration against
  the tag in their own repositories.
* `docs/architecture.md`, the migration guide and the changelog describe what
  was built.
* Phase 8 (added 2026-12-10) meets its exit: FA39–FA45 and
  `TestClientIgnoresLegacyLogNotification` and `TestNoLogHandlerAPI` are green,
  and every Phase 8 plant was seen to fail on a scratch copy.
* Phase 9 (added 2026-12-13, proposed) meets its exit once the amendment is
  accepted and the phase is approved: the fleet module is gone from this
  repository, nothing here imports or requires either fleet module, and the
  gate passes before and after the removal.

## Execution Record

### 2026-11-29 — Owner rulings recorded

FA20 A, FA16 A and FA15 A were selected. For FA14 the owner asked for an
explanation of moving HFSC to resource links; the MADR now carries it. The
owner then selected FA14 B: no log handler in the library, and magictools moves
HFSC to resource links in its own migration PLAN. Every row is decided. No
phase has started. The PLAN awaits MADR acceptance and the owner's execution
approval.

### 2026-11-29 — Record review applied

The MADR's "Record Review 2026-11-29" section lists the rows added (EI11–EI16
and FA21–FA24), the EI04 correction and the grounding correction. Phases 1–3
now carry those files, steps, tests and plants. No source has changed. All rows
are decided.

### 2026-11-29 — gobble-cli added as a consumer

The owner added `gobble-cli`. Read-only inspection: go-sdk v1.8.0, no mcplib,
and the `mcpclient` package (stdio children, Streamable HTTP with a header
round tripper, roots, resources, every content type, foreign-schema
normalization). The owner chose GC01 (accept and flag) and GC05 (OAuth hook
only in v0.x). GC02–GC04 follow existing rows and the spec. Phases 2, 3, 5 and 6
now carry them. All rows are decided.

### 2026-11-29 — gobble-cli removed as a consumer

The assessment found that go-mcp-lib v0.x would give gobble-cli parity at best
over go-sdk v1.8.0 and would lose the SDK's OAuth packages. The owner then
ruled: "gobble is not going to adopt go-mcp-lib." GC01 and GC04 stay, now
justified by magictools as a proxy client. GC02, GC03 and GC05 are out of scope.
Their Phase 2 and Phase 3 steps and plants are removed, along with gobble-cli
from Phases 5 and 6. All remaining rows are decided.

### 2026-11-29 — MADR accepted, PLAN approved; Phase 0 pass 1 begins

The owner said: "accept the madr/approve the plan, proceed". Phase 0 (re-ground
and spikes S1–S4) starts. It runs read-only and in scratch copies, and changes
nothing in the tree.

Phase 1's prerequisite is still unmet. The existing staged and unstaged Stage 7
work must be committed or set aside by the owner before the first source change.

### 2026-11-29 — Phase 0 pass 1 results: exit met

Every task ran in scratch under the session scratchpad, offline
(`GOPROXY=off GOFLAGS=-mod=mod GOTOOLCHAIN=local`), with no tree change. The
coordinator re-read the decisive log lines of each.

| Task | Executor (tier) | Result | Decisive evidence |
| :--- | :--- | :--- | :--- |
| Re-ground | general-purpose (Sonnet) | 62 citations: 58 hold, 4 drifted (wording or line range), 0 missing | Repository HEADs: go-mcp-lib `be8bbcf` (dirty), duckduckgo `b71ebee`, recall `aeb12ae`, magictools `2ee96e7`, mcplib `b4eac52` |
| S1 dual-era HTTP | general-purpose (Opus) | No single SDK handler serves both eras; a library dispatcher does | Harness exit 0. Dispatcher run: `LEGACY connected session="4WMI…" protocol=2025-11-25` and `MODERN … protocol=2026-07-28`, both `fails=0`. P1 → 404, P4/P5 → -32020, P6 → -32602, P8 → 202 with the call cancelled, P9 disconnect → call completed |
| S2 raw arguments | general-purpose (Sonnet) | Arguments exact for `jsontext.Value`, `json.RawMessage` and `map[string]any`; client `structuredContent` lossy | `go test` exit 0, 3 PASS; `client structuredContent: {"big":9007199254740992,"dec":0.12345678901234568,…}` |
| S3 stdio probe | general-purpose (Sonnet) | Library must bound the probe; SDK falls back on any non-modern error, including after a second modern -32022 | Scenario a `elapsed=3001ms`, no `initialize`. Scenario d: `initialize id=3` after two -32022 responses. Scenario h: real v1.6.1 child `negotiated=2025-11-25` in 428 ms |
| S4 duckduckgo probe | general-purpose (Sonnet) | `search_web` ports with no logic changes; friction recorded | `go test` exit 0, 2 PASS. Under `-mod=readonly` at `go 1.26.11`: "updates to go.mod needed". Input violations surface as `mcp: tool call error: request failed` |

MADR amended ("Phase 0 Amendment 2026-11-29"):

* EI04, EI06, EI08, EI11, EI12, EI14, EI15 and EI16 refined.
* FA02 and FA18 confirmed.
* New rows FA25–FA30. FA25 is the owner's choice (restore from the raw
  frame); FA26 follows the spec's Tool Execution Errors rule; FA27–FA30 follow
  evidence or the spec.
* 4 grounding corrections.

Phase 1 and Phase 2 steps and plants updated. All rows are decided.

Scratch evidence paths, under the session scratchpad:

* `phase0/reground/drift.md`
* `phase0/s1/out/harness.log`
* `phase0/s2/log.txt`
* `phase0/s3/log-sim.txt` and `phase0/s3/log-h.txt`
* `phase0/s4/s4-test.log`

These are scratch, not durable. The tables above carry the decisive lines.

Exit criterion: four spike records with commands and outputs, drift recorded,
no tree change. Met. Phase 1 is blocked only by its prerequisite (Stage 7
working-tree disposition by the owner).

### 2026-11-29 — Phase 1 prerequisite: owner commits the Stage 7 work

Offered the choice, the owner said: "I'll commit it myself". Phase 1 starts
when the owner says "do phase 1" after that commit.

The owner committed the staged Stage 7 work as `783359d` on `main`. The L1
source drafts and the record changes stayed uncommitted, and Phase 1 edits
`http_server.go`, so it was not started on top of them. The owner then
committed everything as `c2495eb` on `main` ("the tree was a mess, so i just
committed it all"). That includes the L1 HTTP-abort drafts, which remain
unqualified and belong to the v1.0 track (FA20 A). Phase 1 builds on
`c2495eb`.

Owner ruling, the same day: "i do not want to use a feature branch". Phases
commit on `main`, one commit per phase after its exit criterion and pre-add
checks pass. The earlier note that Phase 1 would run on a feature branch came
from the agent's default git guidance, not from the PLAN or the owner, and is
withdrawn.

### 2026-11-29 — Phase 1 begins

The owner said "proceed". The work is delegated to one implementation agent
(general-purpose, Opus) under the scope box in the session's Phase 1 brief:

* the Phase 1 file list;
* no commits, staging or branches by the implementer;
* two qualification passes: the `-race` suite at Go 1.27.4 on darwin through
  `run-heavy`, and on linux and windows through `run-on-host --race`, one
  heavy run per host;
* plants run on scratch copies.

The coordinator reviews and re-runs the gates before the phase commit on `main`.

Owner authorization for this session: "you are approved to stage, commit, and
push to main for this session." Each phase commit is followed by a push to
`origin/main`. The global disclosure guard runs over the outgoing commits first.
Tags are not covered by this authorization.

### 2026-11-29 — Owner directive: test-driven development

The owner said: "it needs to be test-driven development." This binds every
phase from Phase 1 on. For each row:

* **Red:** write its test first and run it against unchanged production code.
  Record the failing output, the command and the exit status. A row already met
  natively still gets its test first, recorded as "passes at red: native", and
  is then shown to fail on a scratch plant.
* **Green:** make the smallest production change that passes.
* **Refactor:** tidy with the test green.

Each phase's return table gains Row → red evidence → green evidence. The
existing plants are still required. Relayed to the Phase 1 implementer before
it changed any production file.

### 2026-11-29 — Phase 1 deviations (owner rulings)

1. **Legacy peer location.** The implementer found that
   `scripts/library_layout.py` (`validate()`) requires the module set to be
   exactly `go.mod` and `cmd/mcpgen/go.mod`. A real
   `internal/contracttest/legacypeer/go.mod` therefore fails pre-add-check.
   This predates Phase 1. Owner ruling: store the go-sdk v1.6.1 peer as `.txt`
   fixtures under `internal/contracttest/legacypeer/` and build them into a
   temporary module at test time, as `TestPublicConsumer` does. No third module
   and no layout-gate change. ~~"a new `internal/contracttest/legacypeer/`
   module (own `go.mod`, pinning go-sdk v1.6.1 as the legacy peer)"~~ in the
   Phase 1 file list is superseded by this ruling.
2. **Pre-existing failing test pulled into Phase 1.**
   `TestD06TransportQualification` (`mcp/transport_external_test.go:60-66`)
   was introduced in `783359d`. It fails 3 of 3 runs there and at `c2495eb`, in
   a clean clone with `GOFLAGS=-mod=readonly`. Both its SSE and JSON subtests
   fail with "modern HTTP tools: mcp: tool call error: list tools" and
   "connection terminated". Owner ruling: Phase 1 diagnoses and fixes it test
   first, as part of the HTTP dispatcher and gate work, recording the root
   cause. If the cause lies outside the Phase 1 file list, the implementer
   stops and reports first.

Coordinator measurement notes, scratch clone at `c2495eb`:

* `GOFLAGS=-mod=mod` rewrites `go.mod`, promoting `golang.org/x/sys` and
  `github.com/yosida95/uritemplate/v3` from indirect to direct. HEAD's `go.mod`
  is therefore not tidy, a follow-up. The generator then correctly rejects the
  changed `go.mod` as unreviewed input.
* `cmd/mcpgen` `TestRepairA11ActualProduct` and `TestRepairA13Recovery` fail in
  a fresh clone ("ownership: prior output missing or changed: coverage.json")
  back to `d1276de`. The suspected cause is the clone lacking the git-ignored
  `.cache/` that `make setup-network` prepares; unverified.

### 2026-11-29 — Phase 1 deviation: D06 root causes (owner rulings)

The implementer confirmed D06 red in the real tree. The client-side
round-tripper trace lives in the session scratchpad: `phase1/logs/d06-red.log`
and `phase1/logs/d06-diag.log`. It found two causes, neither an HTTP defect.
The coordinator re-read both cited locations.

1. `mcp/dispatch.go:115-127` rejects list methods on a server with no
   registration of that kind, and D06's fixture (`transport_external_test.go:19-26`)
   registers none. Owner ruling: new MADR row **FA31**, list methods follow the
   declared capability, possibly with an empty set. Without the capability, the
   answer is -32601. D06's fixture declares the capabilities. `mcp/dispatch.go`
   and `mcp/server.go` (for the capability declaration option) join the
   Phase 1 file list.
2. `ClientSession.Ping` (`mcp/client.go:172`) sends `ping` without modern
   `_meta`. The client wire policy (`policy.go:84-88`) rejects it before send
   and fails the connection. Owner ruling: **FA15** (era-aware `Probe`, public
   `Ping` removed) moves from Phase 2 into Phase 1. `mcp/session.go` and the
   API inventory join the file list. D06's ping assertion becomes a `Probe`
   assertion, written test first. Phase 2 step 5 is superseded.

Correction, same day: the coordinator first placed FA31's
`TestRemoveAllToolsListsEmpty` in Phase 1. Removal does not exist until FA03's
`Server.RemoveTools` in Phase 2, as the implementer reported, so the test moves
to Phase 2 with FA03. In Phase 1, `TestListEmptyWithCapability` covers the
empty-set case with a declared capability and zero registrations. No decision
changes; only the test's phase.

### 2026-11-29 — Phase 1 file-list additions and standing rule

1. `mcp/middleware_bridge.go`, owner-approved. go-sdk v1.8.0 sets
   `resultType` only for new-protocol requests (`server.go:2042-2044`). The
   owned result validation therefore rejected every legacy result ("final
   result rejected"). The legacy projection required by EI13 goes into
   `middlewareResult`, covering both the final-result path (`mcp/dispatch.go`)
   and the application-middleware path. Its test is
   `TestEraServerLegacyWithMiddleware`, plus a plant.
2. `mcp/transport_lifecycle.go:16`, a one-line call change. The HTTP dispatcher
   receives the server's validated protocol-version narrowing (EI07/EI16),
   because go-sdk exposes no accessor. A package-global registry was rejected
   under FA11.
3. **Standing rule (owner, 2026-11-29).** For this PLAN, the coordinator may
   approve a file-list addition that only implements an already decided row,
   with no new public API, no behavior beyond the rows, and no gate, CI or
   dependency change. Each one is recorded here as a dated entry and listed in
   the phase report. Every other addition goes to the owner.

### 2026-11-29 — Phase 1 deviation: where the v1.6.1 pin lives (owner ruling)

`tools/versions.json` is a byte-pinned, reviewed generator input:
`schema/generation-profile.json:33-36` records its size and sha256, and
`cmd/mcpgen/internal/profile/profile.go:34-36` requires it. Editing it would
fail the generator profile check.

Owner ruling: the go-sdk v1.6.1 pin lives only in the legacy-peer fixture
(`internal/contracttest/legacypeer/go.mod.txt` and `go.sum.txt` with `h1:`
hashes), which is built with `-mod=readonly` on every run. `tools/versions.json`
is untouched, and its Phase 1 file-list entry is dropped. The Prerequisites
line "go-sdk v1.6.1 is added to the pinned tool/dependency metadata and fetched
by `make setup-network`" is superseded.
Before the first linux or windows qualification run, the implementer checks
that those hosts already have v1.6.1 in their module cache, and stops if not.

### 2026-11-29 — Phase 1 qualification pass 1, and the close-race deviation

Pass 1 ran the full runtime module with `-race` at Go 1.27.4. Results:

* linux: exit 0.
* darwin: exit 1.
* windows: exit 1.

Every Phase 1 row test passed on all three hosts. Both failures are one
pre-existing test, `mcp/roundtrip_test.go:139` `TestCallToolAfterClose`:
"FAIL close: mcp: transport error: connection terminated". At `c2495eb`, in a
clean `git archive` copy under `-race`, it failed 25 of 30 runs on darwin and
76 of 100 on windows. The coordinator re-counted both logs in the session
scratchpad.

The cause: `ClientSession.Close` (`mcp/client.go:311-320`) never calls
`BeginShutdown`. The transport reader's closed-pipe read is therefore recorded
as "stream interrupted; caller recovery required", and `Close` returns it when
that read wins the race.

Owner ruling: pull the fix into Phase 1 as new MADR row **FA32**. Red is the
existing test at HEAD. Green is `-race -count=100` with zero failures on darwin
and windows. The plant removes the call. Pass 2 follows.

### 2026-11-29 — Phase 1 qualification pass 2, review, and pass 3 (deviation)

**Implementer's return, pass 2.** All three hosts exited 0, using the full
runtime module command `go test -race -vet=off -count=1 ./...` at go1.27.4:
darwin on the session host through `run-heavy`, and linux and windows on fleet
hosts through `run-on-host --race`. The coordinator re-read each log's
`run-heavy: finished … status=0`. The windows run needed a second attempt:
the first copy to the host failed, so nothing ran and the exit was 75. Red
evidence was recorded per row in the scratchpad's `phase1/logs/red.md`. Of 34
plants, 33 were caught. The miss, "eof-falls-back", was a badly designed
plant: the SDK cannot write `initialize` after EOF. It was replaced by
"reset-falls-back" on HTTP, which was caught.

**Coordinator gate.** `make pre-add-check` through `run-heavy` exited 0:

* runtime: 2266 tests passed, 8 packages accounted, lint 0, documentation lint 0;
* generator: 347 tests passed, 12 packages accounted, lint 0.

**Code review (code-reviewer, one full review).** No blockers, five
should-fix, four nits, three questions. The coordinator verified the
should-fix items in source. They are recorded as the MADR's "Phase 1 Review
Amendment 2026-11-29" and new rows FA33 and FA34. The owner approved a third
build pass: "Approve pass 3". The owner also chose:

* EI03 keeps the 4xx rule, with 3xx, 407, 408 and 429 as failures;
* FA33 sets a 30-minute idle default, configurable.

Pass 3 scope:

* EI03, EI04/EI11, EI13/D02 legacy HTTP guard, EI15 race, FA33, FA34;
* test gaps for FA15 and EI16;
* nits: `DiscoverTimeout` on HTTP documented at its field, and the legacy-peer
  build run with `GOPROXY=off`.

Each fix is test first with a plant. Then a delta-only re-review on a fixed
question list, the gate, and the commit.

Follow-ups, outside the record:

* `go.mod` tidiness, as noted earlier.
* Bound the dispatcher's pre-auth body buffer per endpoint.
* Legacy requests from the library client still carry modern `_meta` keys.
  This is harmless to v1.6.1, but noted.
* FA30's exclusion diagnostic is discarded because `ClientOptions` has no
  logger. It belongs with GC01 diagnostics in Phase 2.
* Connection-fatal outbound paths at `stream.go:180,217` and
  `http_client.go:179-181` belong to FA21 in Phase 2.

### 2026-11-29 — Phase 1 pass 3 results, delta re-review, pass 4 (record failure)

**Pass 3.** Every review item was fixed test first, and 13 of 13 plants were
caught. All three hosts exited 0; the coordinator re-read each log's
`run-heavy: finished … status=0`. `make pre-add-check` exited 0: runtime 2289
tests, generator 347 tests, lint 0.

**Docs audit (docs-auditor).** Seven rows fixed:

* `docs/architecture.md` in three places: the transport line, the
  constructors paragraph plus a new dual-era paragraph, and completion status;
* `transport/transport.go` package doc and `HTTPClient` doc;
* `internal/transporthandle/handle.go` package doc;
* `mcp/client.go` `ClientOptions` doc.

The auditor reported two items open. The coordinator checked both as
non-issues: the 0016 records are indexed at `docs/README.md:43-44`, and
`Pins()` v1.8.0 matches `go.mod`.

**Delta re-review (code-reviewer, fixed questions Q1–Q8).** Q3–Q6 confirmed.
One code blocker on Q1, verified by the coordinator: at `era.go:310-311` and
`era.go:421/425`, a -32020, -32021 or -32022 with an unexpected `data` shape
fails to decode and selects legacy. One doc and record blocker on Q2: the
Connect doc omits EI04's legacy-list case, and the coordinator's amendment
wording contradicted EI04. Since corrected in the MADR.

**Record failure.** A fourth build pass is a failure of the record under the
pass rule. The era classification rows (EI03, EI04, EI11) were worded loosely
enough that each review found another gap. Lesson for the next phases:
classification rows get one explicit reply-to-outcome table before code.

The owner approved pass 4: "Approve pass 4". Scope:

* decode the code separately; malformed or absent `supported` → typed failure;
* tests for each modern code with malformed `data`, plus a plant;
* the Connect doc states the -32022 legacy-list case;
* the stale comment at `http_client.go:~255`;
* a test pinning the 30-minute `DefaultLegacySessionTimeout`.

Then the qualification run on three hosts, the gate, a one-question re-check,
the commit and the push.

### 2026-11-29 — Phase 1 pass 4 results: exit met

* **Blocker fixed.** One decoder, `Era.classifyRawErrorLocked`, now serves the
  stream path (`era.go:304`) and the HTTP path (`era.go:438`). It reads `code`
  whatever shape `data` has. -32020 and -32021 are typed failures. -32022 reads
  only `data.supported`; when that is absent or malformed, the result is a
  typed failure.
* **Tests and plants.** `TestEraModernErrorMalformedDataNeverFallsBack` covers
  5 shapes on both stdio and HTTP. At red, 8 of 10 subtests failed; the
  absent-`supported` case already failed correctly. The plants restored the
  fallback on each path, and both were caught.
  `TestDefaultLegacySessionTimeout` pins the 30-minute default; its plant,
  deleting the default, was caught.
* **Doc and comment.** The Connect doc and the `http_client.go` comment were
  corrected.
* **Qualification.** Pass 4, the full runtime module with `-race` at go1.27.4:
  darwin, linux and windows each exit 0. The coordinator re-read each log's
  `run-heavy: finished … status=0`.
* **Gate.** `make pre-add-check` exit 0: runtime 2301 tests, generator 347
  tests, lint and documentation lint 0.
* **Re-check.** The coordinator confirmed in source that both paths use the
  single decoder. The only remaining legacy outcomes are the spec's: an error
  reply without a code, a non-JSON 4xx body, and the EI08 timeout.

**Phase 1 exit criterion met.** No blocker. Every row in the phase (EI01–EI16,
FA15, FA23, FA30–FA34, D06) is tested, with red evidence recorded and plants
caught.

### 2026-11-29 — Phase 1 commit blocked by gate routing (deviation, owner ruling)

The Phase 1 commit was refused by the owner's pre-commit hook, which runs
`make pre-add-check`. Nothing was committed. The cause predates Phase 1:

* `scripts/make_tasks.py:103-107` sends every heavy gate run without a queue
  ticket to `run-on-host --need any`.
* The host picker chose the windows fleet host. The remote copy carries only
  git-tracked files (`selection=git files=1441`).
* On that host the run failed with "required Revive v1.17.1 … cannot find the
  file" and with `cmd/mcpgen` `TestRepairA11ActualProduct` and
  `TestRepairA13Recovery`: "ownership: prior output missing or changed:
  coverage.json". The generator tests need the git-ignored `.cache/` prepared
  state.

The same gate passed twice on the session host under `run-heavy`. This also
explains the coordinator's earlier fresh-clone failures of A11 and A13.

Owner ruling: route the gate goals that need the session host's prepared state
and pinned tools to the session host under its local queue (`run-heavy`),
instead of `--need any`. This is a gate-script change approved by the owner,
done test first in `scripts/test_make_tasks.py` with a plant. Then the gate
re-runs through the hook and Phase 1 is committed and pushed. Bypassing the
hook was not considered.

**Gate fix.** Done by an implementation agent (general-purpose, Sonnet).
`scripts/make_tasks.py:103-107` now dispatches heavy goals without a ticket
through `run-heavy --label mcp-make` on the session host. The missing-runner
error and the worker and ticket check are unchanged. Every heavy leaf (`test`,
`generated`, `selftest`, `setup`, `lint-controls`) is routed this way.

* Red: `test_heavy_goal_without_ticket_runs_on_session_host_queue` failed, its
  argv still showing `run-on-host --need any`.
* Green: `python3 -B test_make_tasks.py` exits 0 with 9 tests. The coordinator
  re-ran it.
* Plant: reverting the dispatch on a scratch copy fails the new test.

Pre-existing follow-up, outside this record: `scripts/test_gate.py` fails one
test, `test_complete_inventory_and_missing_owner_plant` ("missing or duplicate
decision/qualification obligation", `acceptance_inventory.py:126`). It already
fails in a pristine clone of `c2495eb` (1 error in 25 tests), so this work
neither causes nor fixes it.

### 2026-11-29 — Coverage to 80% (owner directive)

The owner said: "Coverage is shit. Make it 80% or better. Test driven
development." The owner also asked for results rather than further questions
or record pairs. This work runs under this PLAN as a same-topic amendment,
without asking further questions.

**Baseline at `f1798a8`.** Statement coverage counting tests from every
package (`-coverpkg=./...`, `GOFLAGS=-mod=readonly`):

* runtime module 57.9% (2973/5135);
* `mcp` 66.9%;
* `protocol` 13.8%;
* generator module 84.2%, with `publish` 79.4% and `testenv` 75.8%.

**Target.** Every package in both modules, and each module's total, reaches at
least 80%, measured that way. A committed `scripts/coverage_report.py` reports
it, and `make coverage-check` fails below the floor. The script and its gate
have tests of their own, and each is shown to fail on a plant.

**Test rules.**

* A test that finds a defect is red until the fix makes it green.
* A test that pins behavior that already works passes at red. It must be shown
  to fail on a scratch mutation of the code it covers (a plant).
* Tests assert observable outcomes, never coverage for its own sake.
* Generated `protocol` code is not hand-edited. A defect found there is
  reported for the emitter, not patched in output.

**Streams.** Each owns disjoint files:

* (A) `mcp` package tests, and fixes to `mcp/*.go` for defects they find;
* (B) `protocol` round-trip tests, in a test package outside generator-owned
  output;
* (C) the generator packages below 80%, plus the coverage script and gate.

The coordinator integrates the streams. It then runs the `-race` suite on the
three native hosts and `make pre-add-check`, and commits and pushes on `main`.

**Results: target met.** Measured by the committed gate, `make coverage-check`
(exit 0), at integration:

| Package | Before | After |
| :--- | ---: | ---: |
| `codec` | 93.6% | 94.9% |
| `internal/transporthandle` | 86.1% | 86.0% |
| `internal/validation` | 89.5% | 89.5% |
| `mcp` | 66.9% | 88.4% |
| `mcp/internal/sdkbridge` | 85.0% | 87.5% |
| `protocol` | 13.8% | 92.3% |
| `transport` | 87.5% | 87.5% |
| **Runtime total** | **57.9%** | **89.1%** (4582/5144) |
| `cmd/mcpgen/internal/publish` | 79.4% | 87.9% |
| `cmd/mcpgen/internal/testenv` | 75.8% | 87.9% |
| **Generator total** | **84.2%** | **85.9%** (2807/3269) |

Every package is at or above 80%. The lowest is `cmd/mcpgen` at 80.4%.

Streams, each general-purpose:

* **A (Opus).** 8 new `mcp` test files and 35 plants, all caught. One defect,
  red to green: `ClientSession.Probe` on an ended session wrote to the dead
  connection and turned a clean `Err()`/`Wait()` into "connection terminated".
  Its red was `client_guards_test.go:176,179`.
* **B (Sonnet).** New `internal/contracttest/protocoltest/`, holding
  schema-driven round-trip tables over 314 types and 52 unions, generated by
  `tools/gen_protocol_cases.py`. Plants caught. One defect, red to green:
  `codec.Marshal` used JSON v2 `omitempty`, so SDK-aliased structs lost their
  v1 omit semantics, and an absent progress `total` went out as `"total":0`.
  Red was `contract_test.go:173,191`. The fix uses
  `OmitEmptyWithLegacySemantics(true)`; owned types use only `omitzero`. A
  forgiving helper the stream first added was rejected and deleted, because
  it loosened an assertion. Lapse: the codec-level test was written after the
  fix, so its failure is shown by the plant only.
* **C (Sonnet).** Publish fault sweeps and journal and testenv tests, with 6
  plants caught. One defect, red to green: a sync or close failure on the
  first journal write left an unowned `.mcpgen-journal.pending` that blocked
  every later publish and recovery. Also new: `scripts/coverage_report.py`
  with 9 tests, the `coverage-check` goal with 3 make_tasks tests, and a floor
  failure shown on the baseline profile (exit 1 naming `publish` 79.4% and
  `testenv` 75.8%).

Pre-existing gate failure closed by the coordinator: the inventory check's
duplicate G25. A historical R5 evidence table in the 0002 PLAN (from `be8bbcf`)
labelled a row "G25", which the obligation parser counted twice. Relabelled
"G25 evidence (R5)". `scripts/test_gate.py` now passes, 25 tests.

Follow-up, outside the record: a `RequireInput` result that carries only
`requestState` cannot complete a round trip, because the pinned SDK treats a
result with no `inputRequests` as complete.

**Integration review (code-reviewer).** Verdict: OK to commit. Item 1 found no
blocker: every schema-required member of the 14 SDK aliases is either untagged
or a string, so the legacy rule drops no required field. Follow-on work:

* **Codec scope, coordinator decision.** The legacy `omitempty` rule also
  applies to user values encoded by `codec.Marshal`: tool `Out`
  (`mcp/tools.go:123,139`) and schema documents (`mcp/output.go:75`). It is
  kept. Consumers migrating from go-sdk, which encodes `Out` with
  `encoding/json` v1, keep their current wire output, and owned protocol types
  use `omitzero`. It is documented as public behavior in the `codec` and
  `AddTool` godoc and pinned by an `mcp` round-trip test. The owner may
  overrule.
* **`publish/io.go:48`.** Cleanup now removes the file only after an identity
  check (`os.SameFile`), the file's own pattern. The reviewer's open question
  was already answered: reverting the `io.go` fix fails sweep case 036.
* **Nits.** The `io.go:46` comment is made exact, and the coverage FAIL lines
  print two decimals.

**Race integration.** On linux, two new `mcp` tests failed under `-race`
(`fulfillment_live_test.go:174,270-273`, "operation cancelled" at about 5 s,
8 of 10 rounds) because fixed wall-clock budgets ran out on the slower host.
Stream A makes them deterministic: deadlines come from `t.Deadline()`, a
generous context serves only as a hang guard, and no count is lowered and
nothing is skipped. It also audits its other new tests for the same pattern.
After the fixes, the full three-host race run is repeated.

**Final integration: exit met.** On the final tree:

* The full runtime `-race` suite at go1.27.4 exited 0 on darwin (`run-heavy`),
  linux and windows (`run-on-host --race`). The coordinator re-read each log's
  `run-heavy: finished … status=0`.
* `make coverage-check` exited 0: runtime 89.0% (4579/5144), generator 85.8%
  (2815/3280). All 21 package rows are at or above 80%; the lowest is 80.4%.

The commit goes through the owner's pre-commit gate on `main` and is pushed
under the session authorization.

### 2026-11-29 — requestState continuation and sealing helper (owner directive)

The owner said: "Write a helper for requireinput and requeststate or develop
an api extension." This resolves the follow-up above. Grounding, verified in
source and in the 2026-07-28 MRTR specification:

* The spec allows a state-only result. `inputRequests` and `requestState` are
  both optional, and servers "MUST include at least one". A client that gets a
  result without `inputRequests` "MAY retry the original request immediately",
  and "MUST echo back the exact value" of `requestState`.
* go-sdk v1.8.0 marks a result input-required only when `inputRequests` is
  non-nil (`mrtr.go:43,57`). The library bridge (`sdkbridge/input.go`) drops
  an absent map, so a state-only result goes out as complete.
* The library client's `rounds` loop (`mcp/fulfillment.go`) rejects a missing
  map with "input-required result omitted requests".
* The spec's state integrity rules: servers "MUST treat `requestState` as an
  attacker-controlled input", MUST protect its integrity when it influences
  authorization, resource access or business logic, and SHOULD bind it to the
  principal, a short expiry, and the originating request.

Coordinator decisions, under the owner's results directive:

* **Wire.** A state-only `RequireInput` reaches the client as input-required.
  The client retries immediately, echoing the state exactly and sending no
  inputs. A round that carries new state counts as progress. The existing
  10-round cap and the 3 no-progress-round bound stay. `RequireInput` rejects
  a result that carries neither field. Legacy-session behavior is bounded and
  tested.
* **Helper API.** A new `mcp.StateSealer`:
  * AES-256-GCM over a versioned payload with an expiry;
  * associated data binding it to the method, a digest of the request's own
    parameters (excluding `inputResponses`, `requestState` and `_meta`), and an
    optional caller-supplied principal;
  * key rotation: the first key seals, all keys open;
  * a size bound on incoming state;
  * typed errors for tampering, expiry, mismatch and oversize.

  Request-context helpers seal and open state. The godoc states the spec's
  single-use caveat.

All of it is done test first with plants, followed by a security-focused
review, the three-host `-race` suite, `make coverage-check` and the commit.

**Results.** One implementation agent (general-purpose, Opus) did the work;
every behavior went red to green and 22 plants were caught.

* **Wire.** The bridge gives the SDK an empty, non-nil map, so a state-only
  result is marked input-required (`TestInputRequiredStateOnlyMarksInput`).
  Tool, prompt and resource continuations round-trip with the state echoed
  byte-exact (`TestStateOnlyContinuationLive`). No state from the server means
  no state on the retry. Changing state completes or stops at the 10-call cap,
  and an alternating state stops at the cap. A result with neither field is
  rejected.
* **Legacy sessions.** Before the change, a 2025-11-25 client got an empty
  success with the state leaked into it. A state-only result now fails once
  with a typed protocol error naming the required 2026-07-28 session
  (`TestEraServerLegacyStateOnlyBounded`).
* **API.** `NewStateSealer`, `StateSealerOptions`, `SealState`, `OpenState`,
  `InputRequired`, and the sentinels `ErrStateInvalid`, `ErrStateMismatch`,
  `ErrStateExpired` and `ErrStateOversized`.
* **Security review (code-reviewer).** OK to commit, with no blockers. The
  should-fix was non-strict base64 decoding, which let up to 16 spellings open
  as the same state. It is fixed with strict decoding and a trailing-bit
  tamper test. The nits are also fixed:
  * zero-value sealer guard;
  * TTL capped at 24h;
  * number-spelling binding pinned by a test;
  * rotation guidance before 2^32 seals per key;
  * leak checks now walk the full error chain, since the earlier checks could
    never fail.
* **Found and fixed during the work.** `CallToolWithParams` sent an absent
  `arguments` field as `null`, which servers reject, and go-sdk itself
  substitutes `{}`. A narrow client sending middleware now omits the field for
  such calls only (`TestWithParamsOmitAbsentFields`). magictools forwards
  calls through this API.
* **Recorded TDD lapses.** The `InputRequired` builder was written before its
  test; a plant shows its test catches a broken builder. The existing
  `TestInputRequiredRoundBounds` three-empty case now sends no state, because
  changing state now counts as progress.

Committed as `db2a6ca` and pushed after the three-host `-race` suite, which
exited 0 on all hosts, and `make coverage-check`, which exited 0 at runtime
89.1% and generator 85.8%.

### 2026-11-30 — Phases 2, 3 and 4 begin in parallel

The owner said "proceed". Phases 2, 3 and 4 run as three parallel streams with
disjoint file sets, under the standing TDD, plant and results directives.
Lesson applied from Phase 1: each stream writes its classification tables
(input or reply, then outcome, then test) before code.

* **Phase 2, registration and handler safety.** Remaining rows FA01, FA03
  (with FA31's `TestRemoveAllToolsListsEmpty`), FA04–FA08, FA21, FA24–FA29,
  GC01 and GC04. FA02 is settled: Phase 0 S2 showed no new function is needed.
  FA14 is settled: no log handler. FA15 was done in Phase 1. It owns `mcp/`
  and, for FA21 and FA25, `internal/transporthandle/{stream.go,http_client.go}`
  and the raw-result path.
* **Phase 3, transports.** FA09, FA11 and FA22. It owns `transport/` and new
  files in `internal/transporthandle/` (for example `command*.go`).
* **Phase 4, fleet helpers.** FA16 option A and FA17: a nested `fleet` module.
  `scripts/library_layout.py` currently admits only `go.mod` and
  `cmd/mcpgen/go.mod`. FA16 A decided a third module, so Phase 4 amends the
  layout gate and its test, test first with a plant, under that ruling. It owns
  `fleet/`, the layout gate and the module selection in the gate scripts.

Integration: the coordinator reviews each stream, then runs the three-host
`-race` suite, `make coverage-check` (extended to the `fleet` module) and
`make pre-add-check` through the commit hook, then pushes.

**Phase 3 result: exit met.** Rows FA09, FA11 and FA22 are green, and 11
plants were caught. A `-race` run on a tree holding only `db2a6ca` plus the
Phase 3 files exited 0 on darwin, linux and windows. Coverage: `transport`
91.7%, `transporthandle` 86.9%. The new API is `transport.Command(cmd, limits)`
and `transport.ErrExec`.

Choices recorded in the stream's table:

* The stderr hook is `cmd.Stderr`.
* The grace period is `cmd.WaitDelay`, with zero meaning 5 s.
* Shutdown follows the stdio binding: close stdin, wait the grace period,
  SIGTERM (TerminateProcess on windows), then kill and reap.
* Any exit the caller did not request is `ErrInterrupted`, with
  `*exec.ExitError` in the chain.
* There are no automatic restarts.

Recorded lapse: six `transporthandle` mechanics tests were written after the
implementation; each is shown by a plant to catch a broken change.

Handed to Phase 2:

* Close the claimed transport when `Connect` fails. go-sdk v1.8.0
  `client.go:356-358` and `mcp.ConnectWithOptions` leak it, which leaves a
  child process running under `Command`.
* Wire FA25's raw-result store into `command.go`.

**Phase 4 result: exit met for the fleet module.** New nested module
`github.com/maccavelli/go-mcp-lib/fleet` (FA16 A), with four packages:

* `recall`: a dual-era client with bounded reconnect and `WaitReady`,
  qualified against a go-sdk v1.6.1 recall peer fixture, including a server
  restart;
* `diagnostics`: a bounded, redacting log buffer and the `get_internal_logs`
  tool;
* `orchestrator`: the FA17 signal in `_meta` under
  `io.github.maccavelli/orchestratorSignal`, plus a middleware;
* `stdio`: `ExpectedShutdown`, matched with `errors.Is` only.

20 plants were caught. The fleet `-race` run exited 0. `make coverage-check
MODULE=fleet` passed at 96.5%, with every package at least 90.5%.

Gates:

* `scripts/library_layout.py` admits exactly three modules, and a fourth is
  still rejected.
* The core is checked never to import `fleet`.
* `--module fleet` is part of `all`, so fleet runs through pre-add-check,
  lint, unit and coverage-check.
* 37 fleet inventory rows were added.

Recorded lapse: the stdio and orchestrator tests were written with their code
in one pass; plants show the tests catch broken changes.

Handed to Phase 2:

* FA26 changes the contract that 0002's consumer fixture tests encode
  (`TestRepairA18LiveEnforcement/invalid-input`,
  `TestRepairA20RuntimeContracts`). Phase 2 re-expresses them under FA26
  without weakening them.
* An HTTP 503 on a modern call surfaces as `ErrToolCall` rather than
  `ErrTransport`; it must be classified as a transport failure.

**Phase 2 result: exit met.** Every row has red and green evidence, and 46
plants were caught. New API:

* `Server.RemoveTools`;
* `TextResult`, `JSONResult` and `ErrorResult`;
* `Diagnostic`, with its event constants and the `ServerOptions.Diagnostics`
  and `ClientOptions.Diagnostics` callbacks.

It also closed the four hand-offs:

* `Connect` failure now closes the transport;
* FA25 is wired into `Command`;
* the FA26 consumer-fixture assertions are re-expressed, with the handler
  still never reached;
* HTTP 5xx is `ErrTransport`.

Recorded lapse: `rawresult_test.go` was written after its code; plants show
it catches broken changes.

**Integration.** The `-race` suite on the root and fleet modules exited 0 on
darwin, linux and windows. `make coverage-check` exited 0: runtime 89.3%,
generator 85.8%, fleet 96.5%, with the lowest of all 26 packages at 80.4%.
The first coverage run failed `TestRepairA11ActualProduct` with "source
inventory changed during qualification" while the docs auditor was editing
`docs/README.md`. The rerun on the quiet tree passed.

The docs audit fixed 10 rows, among them the three-module layout in
`docs/architecture.md`, `Command`, the Phase 2 runtime behavior, and a new
`docs/guides/migrate-from-mcplib.md`.

**Cross-phase review (code-reviewer): OK to commit, no blockers.** Follow-ups
go to the next commit:

* **S1.** A panicking Diagnostics sink can crash the server, because it is
  called inside the recovery defers (`mcp/diagnostics.go:43`).
* **S2.** Admission and dispatch are not atomic around `RemoveTools`
  (`dispatch.go:234`).
* **N1.** The frame limit is checked before the FA25 marker is stripped.
* **N2.** `schema_live_test.go:68-74` checks only `isError`.
* **N3.** recall's reconnect delay resets after every connect.
* **N4.** Nothing stops `fleet` importing core `internal/...`.
* **Questions.**
  * `fleet/go.mod` pins core at `db2a6ca`, which predates this work; the pin
    must be bumped before `fleet` is tagged.
  * A 5xx carrying a JSON-RPC error body now loses the peer's error.

Committed as `c2d1365` and pushed. The review follow-ups are under way as a
separate fix pass.

**Fix pass result (one implementation agent, Opus).** All eight items were
fixed test first, and all 18 plants were caught.

* **S1.** A panicking Diagnostics sink is recovered and its event dropped, on
  both server and client.
* **S2.** The tool handler is fixed at admission alongside its output schema.
  A tool removed before dispatch gets "Unknown tool: x" (-32602).
* **N1.** The frame limit is checked after the marker is stripped.
* **N2.** The FA26 assertions now name the location and the keyword, within
  512 runes.
* **5xx error bodies.** A 5xx whose body is a JSON-RPC error with the same
  request id is delivered as that call's error. Any other 5xx stays
  `ErrTransport`.
* **N3.** recall's backoff resets only after a call is answered.
* **N4.** `validate_fleet` limits fleet's core imports to mcp, codec, protocol
  and transport.
* **Fleet pin.** `fleet/go.mod` now pins the core at
  `v0.0.0-20261130154446-c2d1365f7603`, with the replace kept.

Gates:

* `make pre-add-check` exited 0: runtime 2818, generator 574 and fleet 42
  tests, lint 0.
* `make coverage-check` exited 0.
* `-race` exited 0 for the root and fleet modules on the session host.

Recorded lapses:

* The N3 fix and the recall test for the 5xx bodies were written before their
  tests; plants show the tests catch broken changes.
* One plant, which drops the request-id check, is caught only when a hang
  guard expires.

### 2026-11-30 — Phase 5 begins (owner: "proceed with phase 5")

Phase 5 runs alongside the review fix pass, using new files only.

* **Stream 5A, consumer acceptance suite.** Step 1:
  `internal/contracttest/consumers/`, with fixtures shaped from duckduckgo,
  recall and magictools, run in-memory, over stdio and over Streamable HTTP.
* **Stream 5B, official conformance.** Step 2: a server fixture and a client
  adapter for the prepared runner (source `96a6f947…`, 2026-07-28
  requirements: 37 scored server and 32 scored client requirements). The
  scored requirements are run against the advertised v0.x features. Each
  unscored or unadvertised requirement is reconciled explicitly, never
  counted as a pass.

Defects in core files are reported to the coordinator, not patched by these
streams, because the fix pass owns those files. Steps 3–6 (the three-host race
run, the Go 1.27.0 floor compile, `CHANGELOG.md` and the known-issues list)
follow once 5A, 5B and the fix pass are integrated. Step 7, the tag, needs an
explicit owner instruction.

**Owner authorization (2026-11-30).** "when ready, you are approved to tag and
push to main or master." "Ready" means every Phase 5 exit holds on the release
candidate:

* every decided row is tested and green;
* the conformance subset has no failing or unscored advertised case;
* the three-host `-race` suite, the Go 1.27.0 floor compile,
  `make pre-add-check` and `make coverage-check` all pass;
* `CHANGELOG.md` and the known-issues list exist.

Tags:

* `v0.1.0` on the root module;
* `fleet/v0.1.0` on the same commit, whose `fleet/go.mod` requires the root at
  `v0.1.0` (Go's nested-module tag mapping).
* `cmd/mcpgen` is maintainer tooling and is not tagged.

The tags are pushed with the commit, after the disclosure guard.

**Stream 5A result (consumer acceptance).** 7 top-level tests in
`internal/contracttest/consumers/` cover duckduckgo-, recall- and
magictools-shaped fixtures in memory, over stdio and over HTTP. They include
legacy go-sdk v1.6.1 peers, a proxy over `Command`, and recall reloading while
a client is connected. All passed on the first run: no library defects. 9
plants were caught, and the race run exited 0.

**Stream 5B result (official conformance, runner `96a6f947…`).** Server
fixture and client adapter in `internal/conformance/`, plus
`scripts/conformance.py`, with 17 Python tests written first and plants
caught.

* Scored server: 36 of 37 pass.
* Scored client: 4 pass, 3 fail, and 25 are auth scenarios that are not
  applicable. The library ships no OAuth client; authorization is the
  caller's, through `HTTPClientOptions.Client`.
* Unscored: 20, none counted as a pass. The tasks extension and auth
  extensions are not advertised. Four advertised unscored cases need local
  tests.

Library defects found, all handed to a conformance fix pass:

1. The client rejects a modern response that carries `Mcp-Session-Id`
   (`http_client.go:264-267`) instead of ignoring the header. A latent
   deadlock follows when the SDK's DELETE on `Close` hits the POST-only path
   (`http_client.go:166-176`, `failure.go:70-74`).
2. EI06's predicate sends every `initialize` to the legacy handler. The
   scored check `sep-2575-http-server-method-not-found-404-initialize`
   requires HTTP 404 and -32601 for an `initialize` that carries the modern
   `MCP-Protocol-Version` header or `_meta`.
   * Coordinator decision, under the owner's "follow the spec" ruling: amend
     EI06 so a modern header or modern `_meta` takes precedence over an
     `initialize` body.
   * Legacy clients do not send a modern protocol header on `initialize`, so
     EI05 and EI06 are unaffected.
3. The server must reject a request that needs a client capability the client
   did not declare with -32021 and HTTP 400 (`sep-2575-server-rejects-...`).
   `RequireInput` must enforce this for the input requests it sends (MRTR
   server requirement 7). Separately, an `ErrProtocol` `TypedError` returned
   by a handler goes out as JSON-RPC code 0 (`mcp/tools.go:132-135`). Typed
   kinds must map to meaningful codes.

Also: local tests for the four advertised unscored cases, and a `conformance`
make leaf. Phase 5 holds until conformance has no failing advertised case.

Checkpoint `ae7898d` (fix pass, 5A, 5B, changelog draft) was committed and
pushed.

**Conformance fix pass result (one implementation agent, Opus).** All five
items were done test first, and 18 plants were caught.

* **FA36.** The client strips `Mcp-Session-Id` on modern exchanges. A modern
  DELETE is a local 204 that never fails the connection, which fixes the
  deadlock.
* **EI06 amendment.** A modern marker routes `initialize` to the modern
  handler, which answers HTTP 404 and -32601. EI05 and EI06 legacy tests stay
  green.
* **FA35.** `mcp/capabilities.go` rejects undeclared elicitation, sampling and
  roots input with -32021, HTTP 400 and `data.requiredCapabilities`. Typed
  errors map to -32602 or -32603, never 0.
* **Unscored-case tests.** Local tests cover the four advertised unscored
  cases.
* **Make wiring.** `make conformance` is a heavy leaf outside pre-add-check.

Conformance run 2: 37 of 37 scored server and 7 of 7 applicable scored client
requirements pass. The 25 auth scenarios are not applicable, and no unscored
case is counted as a pass. The coordinator re-counted the reconciliation.

Recorded choices:

* On legacy sessions, roots is not enforced, because go-sdk exposes legacy
  roots declarations only through deprecated fields.
* A modern request with no capability information is not checked.

Recorded lapse: `TestHTTPModernSessionHeaderIgnored` was written after its
fix; plants show it catches a broken change.

**Release candidate.**

* `fleet/go.mod` requires the root at `v0.1.0`, with the replace kept.
  `TestFleetModuleRequiresRoot` requires a `v0.` version and the `../`
  replace.
* Go 1.27.0 floor: `go test -run '^$' ./...` (packages and tests compile)
  exited 0 for the root, `cmd/mcpgen` and `fleet` modules under `go1.27.0
  darwin/arm64`.
* `CHANGELOG.md` is dated 2026-11-30, with conformance results and known
  issues.

Released: `v0.1.0` and `fleet/v0.1.0` on `e63626a`, pushed after the
disclosure guard covered `main` and both tags. The public proxy resolves the
root `v0.1.0`. `GOPROXY=direct` resolves both modules. The proxy's first fetch
of `fleet/v0.1.0` failed on its side (it could not connect to github.com) and
is to be rechecked.

### 2026-11-30 — Phase 7: adopt the local CI/CD standard (owner directive)

The owner said: "assess the ~/dotfiles repo docs, there's a cicd standards
pair. we need to implement and adopt that in this repo as the first".

Assessment:

* The dotfiles pair `docs/decisions/0034-MADR-local-cicd-scaffolding-fleet-registration.md`
  (`proposed`; S6, S11 and S12 open) only registers the `local-cicd-scaffolding`
  skill for agent discovery. The skill (dotfiles `fd7af2b`: `SKILL.md` plus
  four references) states that each adopting repository "must implement and
  demonstrate its own contract", and that gates run without the skill
  installed.
* This repository already holds the accepted contract: LC01–LC16 and CI01–CI08
  in `0002-MADR-build-schema-driven-mcp-framework.md`, and the owner rulings in
  `0009-REPORT-cicd-standardization-assessment.md` (D1 A, D3 C).
  * D1 A: extend the Python gates behind a thin Makefile.
  * D3 C: one-hour exact-commit receipts, with fresh local vulnerability
    evidence on each push.
  * GitHub CI on all three targets is kept. GitHub enforcement and security-scan
    jobs are excluded.
* Nothing of it is implemented. No `TestLC*` exists, and the `TestCI*` tests
  are only acceptance-inventory entries. There is no readiness or receipt gate
  and no `.github/` workflow.
* FA20 had moved Stage 9 to the v1.0 track. The owner's directive pulls this
  CI/CD portion forward into v0.x. Stage 9's other obligations (budgets, fuzz,
  the full receipt-based release policy) stay on the v1.0 track unless they are
  part of LC or CI.

Scope:

* **7A, local contract.** LC01–LC16 and CI01, CI03, CI04, CI05 and CI07:
  * a versioned, machine-readable repository profile;
  * one gate graph with shared execution;
  * `make preflight`, which runs the native matrix through the fleet queues
    and writes an exact-commit readiness receipt;
  * receipt validation with the one-hour rule and fresh local vulnerability
    evidence;
  * the named tests, each with a plant.
* **7B, GitHub verify workflow.** CI01, CI02 and CI06: one `verify` workflow
  on pull requests and on pushes to `main`. It calls the same Make gates on
  linux, macOS and windows at Go 1.27.0 and 1.27.4, with race lanes at the
  preferred version and a summary job that fails on any missing, cancelled or
  skipped result. Actions are pinned to commit SHAs.
* **Excluded:**
  * branch protection, rulesets and required checks (CI08);
  * GitHub security-scan jobs;
  * registering the skill in dotfiles (`0034` is that repository's own pair);
  * wiring receipt validation into the owner's global pre-push hook, which
    0009 requires to be reviewed in the hooks' owning repository.
  This repository provides the validator command that hook would call.

**7B result (GitHub verify workflow).** `.github/workflows/verify.yml` has
four jobs: `native` (six cells: linux, macOS arm64 and windows × Go 1.27.0 and
1.27.4, running pre-add-check and coverage-check), `race` (three operating
systems at 1.27.4, with CGO on that step only), `conformance` (once, on linux)
and `summary`. The summary job runs `scripts/ci_summary.py` and fails on any
failed, cancelled, skipped or missing job (CI06).

* Actions are pinned to commit SHAs, with `contents: read` and no secrets.
* A dispatch switch (`GO_MCP_DEDICATED_RUNNER=1` together with `CI=true`)
  makes a CI runner its own admitted queue.
* `scripts/verify_workflow.py` checks the matrix, the CGO setting on each step
  and every Make goal. 21 plants were caught.
* Things only a GitHub run can prove: the macOS arm64 label, `make` on
  windows, a race toolchain on windows, and conformance preparation on
  windows.

**7A result (local contract).**

* New scripts: `cicd_profile`, `cicd_runtime`, `cicd_receipt`,
  `cicd_scaffold`, `cicd_cell` and `preflight`, with
  `tools/cicd-profile.json` and `tools/cicd-managed.json`.
* New targets: `make race` (the single race leaf, Go 1.27.4, CGO on only in
  that test child), `preflight`, `verify-receipt`, `vuln-evidence` and
  `cicd-inspect`.
* Tests: `TestLC01`–`TestLC16` and `TestCI01`, `CI03`, `CI04`, `CI05` and
  `CI07` are green; 23 plants were caught. The acceptance inventory grows from
  39 to 55 obligations.
* Receipt: an HMAC-sealed, exact-commit record under the git common
  directory. It is accepted only below 3600 s and only with fresh, single-use
  govulncheck evidence for the same commit.
* Choices recorded in the stream's table:
  * WSL is a required cell (the MADR's eight-cell rule) but not a race lane;
  * each job gets its own snapshot clone;
  * fuzz, budgets and the full Stage 9 matrix are deferred, with reasons.

**The first real `make preflight` refused a receipt, correctly.** The run took
2189 s in wall time.

| Cell | Result |
| :--- | :--- |
| darwin | 33 of 33 pass |
| WSL | 13 of 13 pass |
| Linux | 5 fail |
| windows | 4 fail |

These are product failures that earlier qualification never reached: those
runs covered only the runtime module's `-race` tests on the remote hosts.

* **Linux:**
  * `TestCommandExitMidCall/idle` fails at both Go versions with "connection
    terminated".
  * The generator suite exceeds the 600 s per-module bound in
    `gate_common.test_module` on a 4-CPU host.
  * Generator race fails in `TestRepairA11ActualProduct`.
* **windows:**
  * `TestFailedWriteCleanupSparesAReplacedFile` fails at both versions and
    under race ("swap not reported").
  * `TestRepairA11ActualProduct` fails with "parallel golangci-lint is
    running".
  * `TestCommandStartFailure` "leaked 48 descriptors" at 1.27.4.

Also found: `protocol/coverage.json` was git-ignored by `coverage.*` and was
never committed, so every fresh clone failed the generator ownership tests
(A11 and A13). This is also what the coordinator's earlier fresh-clone A11 and
A13 failures were, wrongly attributed to a missing `.cache/`. The runtime
embeds only `schema.json` and `bindings.json`, so `v0.1.0` consumers are
unaffected. The file is now tracked through a `.gitignore` exception.

Next: a fix pass for the linux and windows failures, then a fresh preflight,
a real receipt, and the `verify-receipt` demonstrations.

### 2026-11-30 — Phase 7 pass 2: platform fix pass

All six failures from the first preflight are fixed. Each one is green on the
host where it failed. The evidence is in the stream's scratch notes, and each
fix has a plant that the tests catch.

| Failure | Cause | Fix |
| :--- | :--- | :--- |
| Linux `TestCommandExitMidCall/idle` | Product: each operation's deferred classifier rewrote a received result as "connection terminated" when the transport failed before the call returned. Test: under load, the child's 50 ms timer fired before it wrote its answer | `operationFailure` reclassifies errors only, so a completed operation keeps its result, while `Wait` and `Err` still report the failure (FA22). The child now exits right after writing its answer. New `TestCompletedOperationKeepsItsOutcome`, red then green. Linux passed the runtime suite at 1.27.0 and 1.27.4 and 20 repeats |
| Linux generator over 600 s | `TestRepairA13Recovery` alone takes 650–677 s on a 4-CPU host. The suite took 819 s and the race run 866 s | Per-module bounds in `gate_common` (test: runtime 600, generator 1800, fleet 300; race: 1200, 2400, 300), mirrored in the profile as `test-timeout` and `race-timeout`. `go test -timeout` carries each bound, and the process is killed 60 s after it. A ledger check rejects drift |
| Linux generator race in A11 | Same cause as idle, reached through A11's embedded runtime pre-add | Fixed by the idle fix |
| windows "swap not reported" | Test: windows refuses to rename over an open handle, so the injected swap never happened. The product's `os.SameFile` check is correct | The swap now happens after close on every platform, and a while-open case asserts each platform's outcome. Passed on windows 3 of 3 runs |
| windows "parallel golangci-lint is running" | golangci-lint gives up its runner lock after 5 s, and A11 and `internal/emit` lint in parallel packages | `.golangci.yml` `run.allow-serial-runners: true`. New `TestRepairA11LintRunnersSerialize`, red then green |
| windows "leaked 48 descriptors" | Measurement: the whole-process handle count includes a new runtime thread | The counter counts file-object handles only. A planted pipe leak shows +16 |

Departure from red first: in the timeout plumbing, the code came before the
test edits. The plants show those tests catch the defect.

**Preflight 2 (candidate tree, HEAD plus this pass) refused a receipt.**

| Cell | Result | Time |
| :--- | :--- | :--- |
| darwin | 33 of 33 pass | 1308 s |
| windows | 16 of 16 pass, including generator race | 926 s |
| Linux | 15 of 16. `TestClientLegacyHTTPGetStream` failed twice in a row inside A11's embedded pre-add at 1.27.4. Its three `list_changed` waits time out at a fixed 5 s, then the legacy GET stream fails the session | 2804 s |
| WSL | no result: `run-on-host` terminated the distribution after 481 s | 481 s |

`TestRepairA13Recovery/cleanup-restore` also failed with "complete candidate
qualification required": under windows race in preflight 1, and on WSL in
preflight 2. The test discards the qualification detail.

**Code review before commit.** The reviewer found the `mcp` classifier change
correct, with no failure it hides. It found these, all fixed before the commit:

* **Critical: the setup probe.** It used `npm cache add`, which stores only
  the named package, not its dependencies. The offline `npx` that follows
  then fails with `ENOTCACHED` on any empty cache, which includes every
  GitHub runner. The online step now runs the pinned package once through
  `npx` (installing its whole tree), and the offline run stays as the check.
  On an empty scratch npm cache, the online and offline commands both exited 0.
* **Important: the timeout bounds.** `go test -timeout` limits each test
  binary, not the module run. The declared bound is now the whole-module
  kill. Each binary's `-timeout` is the bound minus the 60 s grace, so a hang
  dumps its goroutines first. The ledger rejects a bound at or below the
  grace; the plant `lc10-bound-at-grace` is caught.
* **Minor: the shared lint lock.** `TestRepairA11LintRunnersSerialize` held
  the host-wide golangci-lint lock for 10 s. It now gives the child a private
  `TMPDIR`. The test still fails against HEAD's configuration ("parallel
  golangci-lint is running" after 5 s), which also proves golangci-lint
  follows that directory.
* **Question: `Capabilities()`.** It is a snapshot, not an operation with a
  response, so it keeps reporting the session's transport failure, as before
  this pass.

`make pre-add-check` and `make coverage-check` exit 0 on the real tree.
Because no receipt exists, the `verify-receipt` demonstrations and
`make vuln-evidence` were not run.

The pass-2 fixes are committed. The two remaining failures and the WSL
termination would need a third build pass on Phase 7. That is a deviation,
and it is put to the owner.

### 2026-11-30 — Deviation: Phase 7 pass 3 approved

The owner chose "Approve pass 3" over deferring the receipt and starting
Phase 6.

Pass 3 scope:

* find out whether `TestClientLegacyHTTPGetStream`'s failure is a product
  defect or a timing defect in the test, and fix it test first;
* make `TestRepairA13Recovery/cleanup-restore` keep its qualification detail
  when it fails, then fix the cause;
* find out why `run-on-host` ended the WSL cell after 481 s;
* run preflight 3, then the `verify-receipt` accept, tampered, expired and
  mismatched demonstrations and `make vuln-evidence`.

**GitHub run 2 (3252e76, run 46567696086).** Setup now passes on every job,
and conformance passes. Every native and race job failed on causes the fleet
hosts cannot show, because their module caches are warm and their clones are
full:

* The go-sdk v1.6.1 legacy-peer fixtures build with `GOPROXY=off`, and
  `setup-network` never downloads their requirements. The error is "module
  lookup disabled by GOPROXY=off". Every legacy-era contract and consumer
  test fails.
* `TestRepairA13Recovery` fails with "frozen Git evidence unavailable"
  (git exit 128), probably because `actions/checkout` clones shallow by
  default.
* On darwin go1.27.4, `TestRepairA11ActualProduct` failed through the
  embedded `TestR5RuntimeEdges`. Whether one of the two causes above explains
  it is still unconfirmed.

Under the standing rule on file-list additions that only implement decided
rows (CI01 and CI02), pass 3 also takes a CI stream on disjoint files: the
fixture prefetch in setup, `fetch-depth` in the workflow, and their checks.

### 2026-11-30 — Phase 7 pass 3 results and the FA37 decision

**CI stream.** Both causes were confirmed and fixed, red first, with plants
caught.

* **Cold module cache.** With an empty `GOMODCACHE` and `GOPROXY=off`, the
  fixture build failed with the CI error. `scripts/prepare.py` now discovers
  every tracked `go.mod.txt` fixture. Online, it prefetches each fixture's
  requirements, checked against the fixture's own `go.sum.txt`. It then
  builds the fixture offline, the way the tests do, and fails if the lock
  changes. This is reported as `setup.fixtures.dependencies`.
* **Shallow clone.** A `--depth 1` clone fails `TestRepairA13Recovery` with
  git exit 128, and the unshallowed clone passes. Every job that runs Go now
  checks out with `fetch-depth: 0`, and `verify_workflow.py` rejects a job
  that lacks it.
* **Darwin `TestR5RuntimeEdges`.** Neither cause explains it. The test is
  in memory, and the log keeps no reason. It stays open for GitHub run 3.

**Pass-3 stream.**

* **`TestRepairA13Recovery/cleanup-restore`.** The child CLI had a fixed
  150 s budget, and the WSL failure took 150.14 s. The plant
  `cleanup-budget-expires` reproduces the failure. The bounds now nest
  inside the test deadline, and a missed checkpoint reports each
  qualification target with its detail. New tests:
  `TestCLIChildBudgetFollowsDeadline` and
  `TestCheckpointFailureKeepsQualificationDetail`. Four plants were caught.
* **WSL at 481 s.** The WSL2 VM crashed (Hyper-V-Worker event 18590, a
  fatal guest error). It is the only guest crash in 45 VM shutdowns since
  2026-11-23. `run-on-host` did not stop the run. Nothing in this
  repository caused it. The fleet tool's silent finish failure and its
  misleading reap message are follow-ups for the tool's owner.
* **`TestClientLegacyHTTPGetStream`.** The session really failed: the test
  proxy's upstream read was cut 22 ms in. It did not reproduce in 800
  stressed runs, 300 paired runs or three full generator suites. FA34 does
  not decide what a cut legacy GET stream does. The owner chose "Reopen,
  session survives", recorded as FA37–FA37e in the MADR's Legacy GET Stream
  Amendment. FA37 is a product change in pass 3.

**Code review of the CI and A13 changes.**

* Fixed before the commit: fixture discovery walked ignored trees, such as
  `.worktrees/`, so it now uses `git ls-files`. The plant that includes
  untracked files is caught. The "not covered" check could never fire in
  setup, so it was removed.
* Carried into the FA37 stream:
  * the A13 floor puts the child bounds past a deadline shorter than 40 s;
  * the A13 child is killed before its envelope is read to EOF, which could
    truncate a large qualification detail.

### 2026-12-01 — GitHub run 3, FA37 results, preflight 3, and pass 4 (deviation)

**GitHub run 3 (7eb634a, run 46656181843).** Seven of ten jobs passed:
conformance, all three race jobs, both darwin native cells and windows
go1.27.4. The darwin `TestR5RuntimeEdges` failure did not recur. All three
failures were in the coverage leaf.

* **linux/amd64, both versions: `TestEraClientLegacyHTTP`.** It became
  FA38; see below.
* **linux/amd64, both versions: `cmd/mcpgen/internal/acquire` at 78.52%.**
  macOS `os.TempDir()` is a symlink, so only darwin ran `Candidate`'s
  aliased-ancestor branch. The new `alias_test.go` builds the alias on every
  platform. Coverage is 86.6% on linux and on darwin, with no production
  change. The plant (alias check removed) is caught.
* **windows/amd64 go1.27.0: the generator coverage run.** It ran with Go's
  default 10-minute per-binary timeout, and A13's deadline-derived budget
  expired. The coverage leaf now takes the declared `TEST_TIMEOUTS` bound,
  like the test leaf. The CI timings leave about 3x headroom. The plant is
  caught.

**FA37 stream.** Every FA37 row is tested, red against unchanged code then
green, and 13 of 13 plants are caught.

* **Backoff:** 100 ms, or the server's SSE `retry` (capped at 30 s). It
  doubles after each consecutive failure up to 5 s, or up to `retry` if that
  is larger. There are 5 attempts, and a success resets the count.
* **Ownership:** go-sdk v1.8.0 reopens on its own. The library used to
  override it on a cut, where `stream.go` recorded a session failure and
  `http_client.go` refused the reconnect. The library now owns the reopen.
* **A13 review findings fixed:** the child bounds scale to the remaining
  deadline, and the test fails under 4 s. The envelope is read to EOF before
  the kill; a 2 MiB envelope test was red, then green.
* **Gates:** `make pre-add-check` and `make coverage-check` exit 0. The
  lowest package is `cmd/mcpgen` at 80.4%.
* **`make vuln-evidence`:** exit 0. No known vulnerability is called.

**Preflight 3 (candidate 97cce59) refused a receipt.**

| Cell | Result |
| :--- | :--- |
| darwin | 33 of 33 pass |
| windows | 16 of 16 pass |
| linux standalone | 11 pass, 5 fail: the host's data volume is full ("no space left on device") |
| WSL | 12 pass, 1 fail: `cmd/link` crashed in A13's darwin/arm64 cross-link (`TestRepairA13Recovery/after-replace-complete`) |

**Owner decisions.**

* **FA38:** "Session survives", recorded as FA38–FA38c in the MADR.
* **Pass 4:** approved, with "you find space". The coordinator surveys the
  full host read-only and reports what is safe to delete; nothing is deleted
  without the owner's approval. Then FA38 and the review fixes land, and
  preflight 4 runs. If the `cmd/link` crash recurs, its panic is captured
  and reported, not retried.

### 2026-12-01 — Pass 4 scope: disk freed, FA37 committed, FA37f–j adopted

* **Disk.** The survey found the standalone Linux host's 100 GB data volume
  full. The Go build cache held 79 GB, 76.7 GB of it under 6 days old, so the
  fleet's age-based trim could not have helped. The module cache held 5 GB
  and the shared temp directory 4 GB. With the owner's approval ("Clear Go
  build cache"), `go clean -cache` ran through that host's heavy-run queue
  (48 s, exit 0). The volume is now 22% used. Nothing else was deleted.
* **FA37 committed** as 0eacc8d, together with the coverage-leaf and
  acquire fixes. The code review's verdict was commit: no race, leak,
  unclosed body or hidden failure. GitHub run 4 covers this commit.
* **Review findings.**
  * Adopted by the owner as MADR rows FA37f–j:
    * a reopen goes through the caller's `http.Client`;
    * 401/403 fails the session at once;
    * a non-SSE 2xx ends the stream and the session survives;
    * each attempt has a header timeout;
    * only a reopen that delivers an event resets the count.
  * Test gaps fixed in pass 4:
    * no table test pinned the backoff numbers;
    * `TestClientLegacyHTTPGetStream` neither drained its signal channels
      between rounds nor logged its reopen count;
    * `alias_test.go` shared a plain bool across goroutines.
* **Pass 4 work:** FA38–FA38c, FA37f–j and the test gaps, red first, then
  preflight 4, then the `verify-receipt` demonstrations.

### 2026-12-01 — Pass 4 results: FA38d, FA38d-1, FA38e and `go fix`

* **Owner rulings during pass 4**, recorded in the MADR before any code:
  * FA38c: "Both eras, one path".
  * FA37g: "Probe precedent, GET too".
  * FA38d-1: "Library sends the cancel".
* **Code review of pass 4** found two client defects, which the coordinator
  recorded under the owner's standing "follow the spec" ruling:
  * FA38d: a caller's deadline or cancel ended the whole HTTP session. This
    defect predates the 0016 work.
  * FA38e: `Subscribe`, `Unsubscribe` and the legacy probe skipped the
    cut-stream classification.
* **FA38d's own test** then found the `Client.Timeout` case, which became
  FA38d-1.
* **The delta review of FA38d-1** found two defects, both fixed red first:
  * A reply to a server request that ran past `Client.Timeout` sent a
    cancel notice naming the server's request ID.
    `TestClientReplyTimeoutSendsNoCancel` pins the fix.
  * The notice was sent on the caller's path, so a 300 ms call returned
    after about 5.3 s. `TestClientCancelNoticeOffCallerPath` pins the fix.
* **Classification question.** A third review question asked whether a
  session failure could be reported as a cancellation. The agent answered
  with evidence that it cannot: `requestFailure` checks the session
  failure first.
* **Plants:** 17 of 17 were caught in the last round.
* **`go fix`.** The owner ran `go fix ./...` and committed the tree locally
  as 5856e12. That commit also carried the pass-4 work as it then stood,
  including the two red tests above. Those two tests were the failures
  seen after `go fix`; `go fix` itself broke nothing. It did leave one test
  helper with no callers (`integer` in `guards_test.go`), and lint's
  `unused` check flagged it, so it was deleted.
* **Gates on a quiet tree:** `make pre-add-check` and
  `make coverage-check` both exit 0. Total coverage is 86.1% for the
  generator module and 96.5% for the fleet module.
* **Next:** commit and push, which starts GitHub run 5. Then preflight 4
  runs directly on that commit in the working repository, so its receipt
  binds the pushed commit; the owner approved this ("Yes, run it
  directly"). If a receipt is written, the four `verify-receipt`
  demonstrations and `make vuln-evidence` follow.

### 2026-12-02 — GitHub run 5, preflight 4, and pass 5 (deviation)

**GitHub run 5 (6927f9b, run 46812258229).** Nine of ten jobs passed. The
failure was in native linux/amd64 go1.27.0. Inside A11's nested runtime
pre-add, the `contracttest` binary died on an unrecovered
`panic(http.ErrAbortHandler)` at `legacy_post_stream_test.go:40`. The stack
ran through `httputil.(*maxLatencyWriter).delayedFlush` and
`time.goFunc`.

* **Cause:** a race in the pass-4 test fixture `abortAfterFlush`. It is
  not a product defect. With `FlushInterval = -1`,
  `httputil.ReverseProxy` also calls `Flush` once from a timer goroutine.
  When the body write lands first, the fixture panics off the handler
  goroutine, where no server recovers the panic.
* **Owner decision:** "Land fix; preflight 5 if needed". The fix is
  test-only: the fixture now aborts only on the handler goroutine, at the
  next write or right after the proxy returns.
* **Evidence:**
  * The new `TestAbortAfterFlushNeverPanicsOffHandler` failed on the old
    fixture with `net/http: abort Handler`, then passed.
  * With FA38's stream handling disabled in a scratch clone, the `cut` and
    `cut-initialize` subtests still fail with "connection terminated", so
    the fixed fixture still produces a real cut.

**Preflight 4 (6927f9b) refused a receipt.** Run evidence:
`.git/go-mcp-cicd/runs/2026-12-02T044630Z-8395`.

| Cell | Result |
| :--- | :--- |
| darwin | pass |
| linux standalone | pass |
| windows | `race.runtime` failed: `TestCommandStructuredContentExact`, where `CallTool` over `transport.Command` returned "connection terminated" after 0.35 s |
| WSL go1.27.0 | `TestRepairA13Recovery`: the Go 1.27.0 compiler crashed with an internal compiler error (nil dereference) at `iter/iter.go:223` while building for darwin/arm64 |
| WSL go1.27.4 | `TestRepairA13Recovery/cleanup-restore`: the darwin/arm64 qualification was killed at its time limit after 614 s |

* **The `abortAfterFlush` race did not occur** in preflight 4.
* **The windows failure** was a first occurrence. It did not appear in
  preflights 1–3 or in the windows race jobs of GitHub runs 2–5. The test
  does not keep the child's stderr when the call fails, so the cause is not
  yet visible.
* **WSL:** this is the second toolchain crash on this host; preflight 3 had
  a `cmd/link` crash. The host's event log shows no VM crash and no
  hardware error during the run.

### 2026-12-02 — Pass 5 results: receipt written and verified

* **Gate.** The fixture fix was committed as 3f66ba2. `make pre-add-check`
  passed on that commit (20 checks, 0 failures) before the push.
* **Windows stress.** `TestCommandStructuredContentExact` ran 200 times
  under `-race` on the windows host, alone, and passed every time. The
  preflight 4 failure did not reproduce, and its cause is still unknown.
* **GitHub run 6 (3f66ba2, run 46886045672) passed: 10 of 10 test jobs.**
  On the first attempt, the three darwin jobs were cancelled after 15
  minutes without being assigned a runner. Rerunning them with
  `gh run rerun --failed` passed all three. Linux go1.27.0, the cell that
  failed in run 5, passed.
* **Preflight 5 (3f66ba2) passed** in all four cells, with 78 results
  (darwin, linux standalone, windows, WSL). Receipt:
  `.git/go-mcp-cicd/receipts/3f66ba2….json`, completed 2026-12-02T13:47:18Z.
* **Vulnerability evidence.** `make vuln-evidence` waited 27 minutes in the
  session host's heavy-run queue, behind other repositories' jobs. The
  owner then said to bypass the queue, and
  `scripts/preflight.py vuln-evidence` ran directly. Result: pass,
  govulncheck v1.9.0. No known vulnerability is called: 0 of 3 in the
  runtime module, 0 of 0 in the generator module, 0 of 3 in the fleet
  module.
* **`verify-receipt` demonstrations.** Each ran on its own scratch copy of
  the state directory, so none consumed the real evidence. Each case
  checks its exit status and its message:

  | Case | Result |
  | :--- | :--- |
  | accept (3f66ba2) | exit 0, "all outgoing tips qualified" |
  | tampered (receipt content altered) | exit 1, "integrity seal does not match the content" |
  | expired (`--now` = completion + 3600 s) | exit 1, "receipt: expired, age 3600 s is at least 3600 s" |
  | mismatched (3f66ba2's receipt presented for 6927f9b) | exit 1, "mismatched candidate" |

**Follow-ups, outside this phase's record:**

* The windows `TestCommandStructuredContentExact` failure in preflight 4.
  The test does not keep the child's stderr when the call fails.
* WSL toolchain crashes on the Windows laptop's WSL distro: `cmd/link` in
  preflight 3, and a Go 1.27.0 internal compiler error in preflight 4.
* On the same laptop, a Windows service outside this repository has
  crash-looped every 30 s, more than 7,000 restarts so far.
* The fleet tool's silent finish failure and misleading reap message,
  carried from pass 3.
* The modern child whose discover reply misses the connect time limit,
  carried from pass 4.
* h2c qualification: option A (tests and a guide), not adopted.

### 2026-12-10 — Deviation: FA14 tests named and absent

Found while taking in GitHub issue 1, at `d3e08cc` (`main` equal to `origin/main`, clean). FA14 names `TestNoLogHandlerAPI` and `TestClientIgnoresLegacyLogNotification`. A search of every `*_test.go` for those two names plus `TestResultHelpers` and `TestOutboundOversizePerRequest` matched only `TestResultHelpers` (`mcp/consumer_api_test.go:354`) and `TestOutboundOversizePerRequest` (`mcp/oversize_test.go:85`). The two FA14 names are absent. This predates Phase 8. Phase 2's execution entry says FA14 was settled and that the phase exit was met. That entry is left as written.

Decision: do not open a new record and do not change FA14's outcome. Phase 8 step 6 adds the two tests as a gap fix, test first against unmodified source. Files added to that phase for this gap: a new or existing `mcp` test file for the two tests, and `tools/test-inventory.json` if the inventory gate lists them. No production change unless a test is red for a missing behavior.

Phase 2 step 6 is annotated and not rewritten.

### 2026-12-10 — Phase 8 pass 1

Owner said proceed, commit, and push to main. Execution HEAD `990474f` (`main` equal to `origin/main`, clean). Every line Phase 8 cites was re-read there. No drift: `mcp/session.go` 13-15 and methods 23, 32, 49, 71, 98; `Wait` and `Err` at `mcp/transport_lifecycle.go` 96 and 109; `EndSubscription` and `Shutdown` at `mcp/subscriptions.go` 297 and 364; `mcp/results.go` 11-37 held only `TextResult`, `JSONResult` and `ErrorResult`; protocol types at the cited `protocol/owned.go` lines; `AddResource` 133, `AddResourceTemplate` 187, bridge `ToSDK` 230; `ResourceHandler` at `mcp/request.go` 187; `ReadResource` at `mcp/client.go` 419; `DefaultBounds` at `codec/codec.go` 23-25; `Limits` and `resolveLimits` at `internal/transporthandle/policy.go` 11-18 and 22; the public alias at `transport/transport.go` 29-30; `TestOutboundOversizePerRequest` at `mcp/oversize_test.go` 85. No `hfsc` and no `LegacyLog` in `go.mod` or `*.go`.

Red, green, and plants ran on a scratch clone of that HEAD. Package tests stayed on the session host.

* **FA39 red.** `go test -count=1 -timeout 60s -run 'TestImageResultOneBlock|TestImageResultOversizePerRequest|TestResourceLinkResult' ./mcp/` exited 1: `undefined: mcp.ImageResult` and `undefined: mcp.ResourceLinkResult` (build failed). After `ImageResult` and `ResourceLinkResult` existed, `TestOwnedPublicAPI` exited 1: unreviewed public declarations `ImageResult` and `ResourceLinkResult`. Adding both to that registry made it pass.
* **FA39 green.** `TestImageResultOneBlock` and `TestImageResultOversizePerRequest` passed on the first run after the helper. The oversize image is rejected by the existing per-request limit (FA21); that path was not broken to manufacture a red run. The helper does not read `FrameBytes` and does not truncate `data`.
* **FA40.** Same compile failure, then `TestResourceLinkResult` green. The result is one `resource_link` plus the caller's text. The fixture digest stays in the link `_meta` and is not the text.
* **FA41, FA42 behavior, FA43–FA45, FA14.** Written against unmodified production and already green: blob and template round trips, oversize blob read with the session surviving, part reads concatenating, and the guard tests. No production behavior change for those rows. FA42's production change is the `Limits` comment on `transport.Limits` and `transporthandle.Limits`, in the wording the MADR row requires. No split helper.
* **FA14 legacy notification.** `TestClientIgnoresLegacyLogNotification` was green on unmodified source: the peer writes `notifications/message`, the owned client does not surface the marker, and `Probe` still succeeds. Not broken to manufacture a red run. The peer is a scripted pipe. The deprecated SDK logging methods are not called: staticcheck SA1019 reports them, and this repository's lint configuration has no exclusion and no nolint directive.
* **Green, scratch, after the plants were restored.** `go test -count=1 -timeout 180s` of the twelve Phase 8 tests plus `TestOwnedPublicAPI` in `./mcp/` exited 0 (`ok`, 0.959s). `gofmt -l` on the touched files was empty.

Plants, one at a time, each restored before the next. All caught:

| Plant | Failing assertion |
| :--- | :--- |
| `ImageResult` keeps only the first 32 data characters | `TestImageResultOneBlock`: `FAIL image block` with data truncated to 32 |
| oversized image sent on an unlimited stream | `TestImageResultOversizePerRequest/stream`: `FAIL oversized image delivered: 1 blocks` |
| digest removed from link `_meta` and placed only in the text | `TestResourceLinkResult`: `FAIL digest missing from link meta` |
| JPEG handler returns text | `TestBlobResourceRoundTrip` and `TestBlobResourceTemplateRoundTrip`: `FAIL jpeg returned as text` |
| oversized response fails the connection | `TestBlobReadOversizePerRequest/stream`: `FAIL connection did not survive` and `FAIL session after oversized blob read` |
| both part resources return the first half | `TestBlobPartReadsConcatenate`: `FAIL blob bytes` |
| `ServerSession.Log` added | `TestNoLoggingSender`: `FAIL *mcp.ServerSession exposes Log`; `TestNoLogHandlerAPI`: `FAIL *mcp.ServerSession.Log` |
| `ClientOptions.LegacyLog` added | `TestNoLegacyLogOption`: `FAIL ClientOptions.LegacyLog` |
| ignored file imports an hfsc package | `TestNoHFSCDependency`: `FAIL` dependency naming that file |
| receiving middleware delivers the marker for `notifications/message` | `TestClientIgnoresLegacyLogNotification`: `FAIL logging notification was delivered` |

Assigning the SDK logging handler did not fail `TestClientIgnoresLegacyLogNotification`: the owned receive middleware runs before that handler. The plant that delivers the marker from that middleware, which is handling the notification instead of dropping it, failed the test at `FAIL logging notification was delivered`. The scripted peer writes the notification and then a ping; it signals only after the client's ping result, so the receive path has run. The fixture's two halves differ, so returning one part twice is visible.

PLAN status stays `in-progress`. Phases 5 and 6 and the architecture, migration guide, and changelog criteria are not done. No decision change. No new dependency.

### 2026-12-13 — Fleet relocation amendment drafted; Phase 9 proposed

Records only. Grounded at `8df5892` (`main` equal to `origin/main`, the owner's 0021 report untracked). While drafting, the owner committed that report alone as `4108971`; no line cited here changed. The owner ruled FR01–FR04 on 2026-12-13; the MADR quotes each. The amendment supersedes FA16 and stays `proposed` while FR60 (a final `fleet/v0.1.1` deprecation tag) and FR61 (0020 S18's three-module receipt) are open. Phase 9 is written and not approved. Phase 4's text is annotated, not rewritten. No source, test, gate, tag or push. The grounding was read-only: file reads, `git ls-files`, `git tag`, `git diff --stat fleet/v0.1.0 HEAD -- fleet`, `git grep`, and a Python count of `func Test*` under `fleet/` (40, `TestMain` included) against the inventory (39).

### 2026-12-13 — Record pass 2: owner rulings and the missing-case review

Records only, at `3bb7dcd` (pass 1, pushed; `main` equal to `origin/main`, tree clean). The owner ruled six questions on 2026-12-13; the MADR quotes each in "Owner rulings (record pass 2), 2026-12-13" (FR05–FR08, FR60) and in FR61. Effects here: FR60 "No tag; remove directly" strikes step 2, FR51 and every `fleet/v0.1.1` text; FR05 makes the gate "accepted and pushed"; FR06 (greenfield) drops the recall legacy tests and fixture from what magictools carries, so FR57 counts 35 carried tests; FR07 takes WSL out of test rotation, Phase 9 no longer waits on 0020 (FR61), and the 0020 pair is annotated in this same pass, with an open row S33 for `make preflight`'s own WSL dispatch; FR08 is magictools'. Review findings resolved as rows: FR33 (X13), FR50 (X8, K3), FR56 (X5, X7, K4), FR57 (X6), FR59 (X12); step 0 gains their checks and step 6 their plants. The consistency table against magictools 0048 is in the MADR. Facts re-verified for this pass, read-only: `fleet/recall/legacy_test.go:31-37` (`TestMain` only removes the fixture directory), the recall test list (extract 1, legacy 3, `recall_test.go` 14), duckduckgo `go.mod:3,5,11-12`, `scripts/cicd_runtime.py:174-187,222-224`, `scripts/cicd_profile.py:90-91,243-249` and `tools/cicd-profile.json:50-60`. The amendment stays `proposed`; no row is open. Phase 9 is not approved. No source, test, gate, tag or push.

### 2026-12-13 — Fleet relocation amendment accepted

Records only. The owner accepted the fleet relocation amendment on 2026-12-13: "accept these", after record pass 2 and the coordinator's delta check with the verdict READY. FR05's gate for magictools 0048 Phase 1 needs this commit on `origin/main` as well, which is the owner's push. Phase 9 is not yet approved: it waits for the owner's `proceed`. No source, test, gate, tag or push.

### 2026-12-15 — Record pass 3: re-grounded at `ce43c67`; 0022 before Phase 9

Records only, at `ce43c67` (`main` equal to `origin/main`, tree clean; 7 commits since `3bb7dcd`, none under `fleet/`, `tools/`, `.github/` or the `Makefile`). The owner directed the pair be grounded in the current repository state and made actionable, and ruled on 2026-12-15, verbatim: "do this: One clean option is 0022 first: it's small and a single preflight closes 0020. Phase 9 then edits the profile once, already at three roles." Recorded as MADR row FR62; Phase 9 waits for 0022 built and committed and is written against the tree after it. Citations re-made: `scripts/test_make_tasks.py` `266-337` to `280-351` (+14, 0023's test at `154-166`); 0020's amendment heading matched by prefix (`0020-MADR-move-go-toolchain-pin-to-1-27-5.md:174`); `cicd_profile.ledger_errors` located at `scripts/cicd_profile.py:150`; lines Phase 9 must also edit and the grounding missed: `scripts/test_cicd_contract.py:438,453` (module factor), `tools/cicd-profile.json:416` (evidence string), `docs/guides/runtime-import-migration.md:32`. Facts re-read: `fleet/` 22 files, 40 `func Test*` (39 inventoried plus `TestMain`), tags `v0.1.0` and `fleet/v0.1.0` at `e63626a` locally and on origin, 26 commits since `v0.1.0`, go-sdk v1.8.0 resolvable in the root module, no `go.work`; duckduckgo (`320409b`) the only importer of either module; the new path lists no version through the proxy. Phase 9 gains step 0's 0022 re-ground, the cross-repository order, the FR62 plant and a row-to-check map. The consistency table against magictools 0048 record pass 4 is re-checked in the MADR. Phase 9 is not approved. No source, test, gate, tag or push; no `0022-*` file edited.

### 2026-12-15 — Record pass 4: the annotated tag, the commit order, the map completed

Records only; read at `c070de7` (local `main`; one commit past `ce43c67`, `git diff --stat ce43c67 c070de7 -- fleet` empty). A second missing-case review of both repositories' records, and the owner's four rulings of 2026-12-15 on it, recorded in magictools 0048 section 12 (C11 import sort, E7 CI window, P8 tag type, G21 fleet `go` line). One reaches this pair: P8, "Annotated (Recommended)", so FR50 (1) and FR59 read two SHAs from `ls-remote` (tag object, peeled commit) and compare each with the one 0048 Phase 3 recorded under that name, and Phase 9 step 0 and its plants follow. Also written in, with no ruling needed: the single 300-second wait on `@latest` (FR50 (2), step 0); the commit order here (0022's build committed first, as `c070de7` by the end of this pass; then this pair's record passes, staged by path with only `docs/README.md`'s 0016 hunk; magictools' Before-Phase-0 list no longer waits on a push from here, FR05 holding); Phase 9's row-to-check map completed with FR06 to FR08, FR30, FR32 and FR40 to FR43, each pointing at its existing check, and a plant for FR21 (a root `.go` identifier deleted in scratch; the `git diff` exits 1). The consistency table gains the rows for P8, the `@latest` read, the commit order, C11, E7 and G21. No row is open; the amendment stays `accepted`; Phase 9 is not approved. No source, test, gate, tag or push; the 0022 files (`0022-*`, `scripts/test_cicd_contract.py`, `tools/cicd-profile.json`, `docs/architecture.md`) and `docs/README.md`'s 0022 hunk were not touched by this pass (they were staged when it began and are committed in `c070de7` as it ends).

### 2026-12-15 — Phase 9, pass 1 (2026-12-15): STOPPED after step 1, deviation recorded below

The owner said "do phase 9" on 2026-12-15. Execution `HEAD` `b647f88` (local `main`, three commits ahead of `origin/main` `ce43c67`: `c070de7`, `d60a8ec`, `b647f88`), tree clean. Steps 0 and 1 ran. Step 3 did not start: a step-6 plant cannot be caught by the check the records name (Phase 9 deviation 1 below), which is a stop condition, so the tree was not changed. The only file this pass wrote is this entry. Helpers and logs are in the session scratch directory (`gml-p9/`: `step0.py`, `p2.py`, `inv_plant.py`, `count_methods.py`, and a log per command), not committed. Commands below ran from the repository root unless named otherwise.

**Step 0, re-ground (read-only). Every gate holds.**

| Check | Command | Result |
| :--- | :--- | :--- |
| FR62, 0022 built | `git log --oneline -- tools/cicd-profile.json scripts/test_cicd_contract.py docs/architecture.md`; `git merge-base --is-ancestor c070de7 HEAD` | `c070de7` named first; ancestor, exit 0 |
| FR62, 0022 state | `step0.py fr62 . HEAD` (reads `wsl-linux` `deferred` with a `reason`, required roles, the three-role set and `3 * 1 * 3`, `3 * 2 * 3` in the contract test) | `ok fr62`, exit 0 |
| Line numbers after 0022 | file reads | `tools/cicd-profile.json:12,361,365,378-379,416,665,671` unchanged; `scripts/test_cicd_contract.py:178,438,453,467,569-572` unchanged, and `:733,795,863` now `:773,835,903` (+40, 0022's `TestWSLRoleDeferred`); `scripts/test_make_tasks.py:43-45,102,111,126,143-145,280-351`, `docs/architecture.md:5-6,25-29,38-40,58-61,161-162`, `docs/guides/runtime-import-migration.md:10,21-22,32` unchanged |
| Removal inventory (FR14) | `git grep -n -i fleet -- ':!fleet' ':!docs/decisions' ':!docs/reports'` | module hits only in the Files list (`CHANGELOG.md:8-13,146-152`, `docs/architecture.md`, both guides, `docs/README.md:43-44`, `scripts/gate_common.py`, `scripts/library_layout.py`, `scripts/prepare.py`, the four script test files, `tools/cicd-profile.json`, `tools/test-inventory.json:1817-1971`); every other hit is the build-host fleet or plain text (`.github/workflows/verify.yml:5`, `.markdownlint-cli2.jsonc`, `scripts/cicd_*.py`, `scripts/make_tasks.py`, `scripts/preflight.py`, `scripts/qualify_*.py`, `scripts/probe_sdk_subscriptions.py`, `scripts/test_cicd_receipt.py`, `tools/acceptance-inventory.json:2721,3022`, the `fleet` routes and adapter of the profile) or a search query string (`internal/contracttest/consumers/recall_test.go:380`). `git grep -n -i -E "three modules"` outside the records: the cited lines only, plus `CHANGELOG.md:161,163` (v0.1.0 history, stays) |
| FR22, FR40 | `git tag -l --format=...`; `git ls-remote --tags origin` | `v0.1.0` and `fleet/v0.1.0`, both lightweight, both `e63626a`, locally and on origin; no other tag |
| FR50 (1), FR59 | `git ls-remote --tags <magictools origin> refs/tags/fleet/v0.2.0 'refs/tags/fleet/v0.2.0^{}'`; `step0.py fr59` | exit 0, two lines: tag object `3f478f972ecb699cdc8f80541bd80c811f9df7ce`, peeled `f26781a36b6cee19a2210a8d9d19d90294e6e753`, each equal to magictools 0048 Phase 3's record under that name; `ok fr59` |
| FR50 (2) | `p2.py v0.2.0` (empty scratch module, the pinned environment, a fresh scratch `GOMODCACHE`) | 2026-12-15T18:56:24Z `go list -m …/fleet@v0.2.0` printed exactly `github.com/maccavelli/mcp-server-magictools/fleet v0.2.0`, exit 0; `-retracted -json` exit 0, no `Retracted` (`Time` 2026-12-15T17:54:44Z, `GoVersion` 1.27.5); `@latest` one read, `v0.2.0`, so no 300-second wait |
| FR50 (3) | magictools `python3 -B scripts/fleet_consumer_smoke.py --version fleet/v0.2.0` | exit 0, `ok consumer-tagged` |
| FR02, FR05 | `git log -1 --format='%H %cI' cd69f75`; `git -C <magictools> log --reverse --format='%H %cI' -- fleet`; after `git fetch origin`, `step0.py fr05 . origin/main`; `git merge-base --is-ancestor cd69f75… origin/main` | acceptance `cd69f759…` 2026-12-13T20:18:16-06:00 precedes magictools' first fleet commit `f26781a…` 2026-12-15T11:54:44-06:00; `ok fr05`; ancestor, exit 0 |
| FR56 | `git -C <magictools> show fleet/v0.2.0:fleet/CHANGELOG.md`; `git diff --stat ce43c6728f33e2293aef3927bf221a194060f0b0 HEAD -- fleet`; `git merge-base --is-ancestor ce43c67… origin/main` | the CHANGELOG names `ce43c6728f33e2293aef3927bf221a194060f0b0`, equal to 0048's C9 record; diff empty, exit 0; ancestor, exit 0 |
| FR57 | `step0.py fr57 . HEAD HEAD <magictools> fleet/v0.2.0` | `ok fr57: 40 here (inventory 39 + TestMain); 35 carried` |
| FR33 and dependants | duckduckgo `go.mod` read at `320409b`; `grep -rl` of `github.com/maccavelli/go-mcp-lib` over every `go.mod`, `go.sum`, `go.work` of the local checkout of the fleet repositories | `go 1.27.0` (`:3`), `toolchain go1.27.4` (`:5`), `go-mcp-lib v0.1.0` and `go-mcp-lib/fleet v0.1.0` (`:11-12`). The old fleet module: duckduckgo only. The root module: duckduckgo, and magictools' moved `fleet/go.mod:5` (`require github.com/maccavelli/go-mcp-lib v0.1.0`), which is the state FR21 decides; see Phase 9 deviation 2 |
| FR61 | read of `0020-MADR-move-go-toolchain-pin-to-1-27-5.md` | heading at `:174` matches the prefix |
| FR42, FR55 | `step0.py fr42 . HEAD`; `git ls-files go.work fleet` | `ok fr42`; no `go.work`; `fleet/` 22 tracked files |
| Tree | `git status --short` | empty |

Script test-method counts at `HEAD` (FR15 baseline, after 0022): `test_gate.py` 31, `test_make_tasks.py` 26, `test_library_layout.py` 12, `test_cicd_contract.py` 52 (48 at `ce43c67` plus 0022's four).

**Step 1, baseline gate (FR52), on `b647f88`, this macOS machine; heavy targets queued through `run-heavy` themselves (`run-heavy --status` before: depth 0, nothing running). All exit 0.**

| Command | Exit | Result |
| :--- | :--- | :--- |
| `make pre-add-check` | 0 | `unit.runtime` 2998 tests, 13 packages; `unit.generator` 616, 12; `unit.fleet` 42, 5; gofmt, vet and both lint passes for all three modules |
| `make inventory-check` | 0 | `pass inventory: 55 obligations, 155 definitions, 21 methods, 89 scenarios` |
| `make gate-selftest` | 0 | test_gate 31, test_make_tasks 26, test_library_layout 12, test_cicd_contract 52, test_cicd_receipt 16 and the other modules OK; `pass lint-controls`. The `FAIL vuln.runtime`, `vuln.generator`, `vuln.fleet` lines are test_cicd_receipt's planted controls (that module reports OK) |
| `make coverage-check` | 0 | `pass coverage.runtime`, `coverage.generator`, `coverage.fleet` |
| `make docs-check` | 0 | 57 files, 0 issues; `pass records` |
| `make check-records` | 0 | `pass records` |
| `make markdownlint` | 0 | 57 files, 0 issues |

The `.fleet` lanes in these logs (`unit.fleet`, `lint.fleet`, `coverage.fleet`, and the planted `vuln.fleet` control line) are the before-run's lanes for step 5's comparison.

**Step-0 plants, run in scratch (step 6's list, the part that needs no candidate).** All caught:

| Plant | Result |
| :--- | :--- |
| FR50: `p2.py v0.9.9`; `fleet_consumer_smoke.py --version fleet/v0.9.9` | exit 1 both; `go list -m …/fleet@v0.9.9`: `reading https://proxy.golang.org/…/fleet/@v/v0.9.9.info: 404 Not Found … unknown revision fleet/v0.9.9` |
| FR59: recorded tag-object SHA altered in its last character | exit 1, `FAIL FR59: tag object 3f478f9… != recorded …7c0` |
| FR59: recorded tag-object SHA replaced by the commit's | exit 1, `FAIL FR59: tag object 3f478f9… != recorded f26781a…` |
| FR59: a lightweight-tag listing (one line, no `^{}`) | exit 1, `FAIL FR59: ls-remote printed 1 lines, want 2 (annotated tag)` and both SHA lines; control on a copy of the real listing: `ok fr59` |
| FR56: a scratch clone with `fleet/doc.go` changed by one line | `git diff --stat ce43c67… -- fleet`: `fleet/doc.go \| 2 +-`, non-empty |
| FR57: `TestFleetOrchestratorSignalMeta` removed from magictools' list | exit 1, `FAIL FR57: carried test missing at magictools fleet/v0.2.0: TestFleetOrchestratorSignalMeta` |
| FR05: the read at `3bb7dcd` | exit 1, `FAIL FR05: amendment status at 3bb7dcd is not accepted: "Status: **proposed**. …"` |
| FR62: the read at `ce43c67` | exit 1, `wsl-linux applicability 'required'`, four required roles, no three-role set, no `3 * 1 * 3` |

Not run in this pass: the FR42 plant (a `fleet/presentation` restored in scratch), steps 3 to 6 except the plants above, step 8's staging, step 9.

### 2026-12-15 — Phase 9 deviation 1: the inventory plant's named check cannot fail on it

**Evidence.** Step 6's third plant ("leave one `modules.fleet` entry in the inventory: `make inventory-check` fails"), FR53's check column, the map's FR12 row and FR12's "`make inventory-check` exit 0" all name `make inventory-check`. That target runs the `inventory` leaf, `scripts/acceptance_inventory.py:check_inventory` (`:174-186`), which compares `tools/acceptance-inventory.json` with the regenerated ownership inventory and never reads `tools/test-inventory.json`: `git grep -n "test-inventory" -- scripts` names only `scripts/gate_common.py:404` (`required_inventory`, which reads the selected module's rows only), three `qualify_*.py` input lists and `scripts/test_make_tasks.py:321`. Experiment, in a scratch clone of `b647f88`: `modules.fleet` cut to its first entry (`{'runtime': 322, 'generator': 130, 'fleet': 1}`), then `make inventory-check`: exit 0, `pass inventory: 55 obligations, …`. The leaf is the same in the two-module tree, so the plant is not caught there either. The one existing check that rejects a leftover key is `scripts/test_make_tasks.py:321-322` (`set(rows) == set(gate_common.MODULES)`, "FAIL every gated module needs reviewed test expectations"), run by `make gate-selftest`, which is part of FR52's gate. Pre-existing: the leaf has never read the test inventory; the records' attribution is the error, found in this pass.

**Resolutions, recommended first.**

* **A (recommended): name `make gate-selftest` as the plant's check.** Amend FR53's check column, FR12's check, step 6's third plant and the map's FR12 and FR53 rows: a leftover `modules.fleet` key fails `make gate-selftest` through the `set(rows) == set(MODULES)` assertion, kept (re-expressed for two modules) in the renamed `TestModuleSelection`; FR12 keeps `make inventory-check` exit 0 as a no-regression read beside the keys read. Cost: one record amendment (MADR and PLAN); no file outside the Files list; the plant is still caught by the FR52 gate.
* **B: make the inventory leaf read the test inventory.** Add a check that `tools/test-inventory.json`'s `modules` keys equal `gate_common.MODULES` to `scripts/acceptance_inventory.py` (or `gate.py`'s inventory mode), with a red-first test, so the records stand as written. Cost: a file outside the Files list (FR01 scope, the owner's widening), a change to a receipt policy input, and a new behaviour of `make inventory-check`.
* **C: make every test leaf reject a stray module key.** `scripts/gate_common.py:required_inventory` (in the Files list) raises when the document's `modules` keys differ from `MODULES`, so `make pre-add-check` fails on the plant; amend the records to name that target. Cost: the record amendment of A plus a behaviour change in the test leaf beyond FR11.

**Doing nothing.** Step 6's third plant cannot be seen failing under its named check, so Phase 9's exit ("every plant in step 6 caught") cannot be met.

**Resolution (owner, 2026-12-15), verbatim: "Teach inventory-check".** Option B. Recorded as MADR row FR63. `scripts/acceptance_inventory.py` `check_inventory` gains a check that reads `tools/test-inventory.json` and refuses a `modules` key set that differs from `gate_common.MODULES` (a stray or leftover key such as `modules.fleet` after the removal, or a missing one); it runs under `make inventory-check`. Phase 9's Files list gains `scripts/acceptance_inventory.py`; its test file is `scripts/test_gate.py`, already listed. The Files list, step 3, step 4, step 6's third plant and the map's FR12, FR53 and FR63 rows carry dated annotations, and the MADR's FR12 and FR53 rows likewise; the plant is a scratch clone of the candidate with a `modules.fleet` entry left, on which `make inventory-check` must fail.

### 2026-12-15 — Phase 9 deviation 2: the dependants rule reads "either go-mcp-lib module"

**Evidence.** Step 0's dependants search (record pass 3) says "duckduckgo stays the only importer of either go-mcp-lib module; a second importer stops step 0". After magictools 0048, magictools' moved module requires go-mcp-lib's root module (`fleet/go.mod:5`, `require github.com/maccavelli/go-mcp-lib v0.1.0`; its `go.sum:9-10`). That is the designed state, not an unknown importer: FR21 and the amendment's drivers say the moved module requires the root module, and magictools 0048 built it so. The old fleet module has one importer, duckduckgo. The rule was written at `ce43c67`, before the move, when no other module required either. This pass did not stop on it alone, because Phase 9 deviation 1 stops the phase in any case; it is put to the owner with deviation 1 so the next pass does not stop on the literal text.

**Resolutions, recommended first.**

* **A (recommended): amend the rule's text** to "duckduckgo stays the only importer of the fleet module (`github.com/maccavelli/go-mcp-lib/fleet`); importers of the root module other than duckduckgo and the moved module at the new path (FR21) stop step 0". Cost: one sentence in step 0 and the map's FR33 row.
* **B: keep the literal text and treat magictools' requirement as a stop** until the owner rules each time. Cost: Phase 9 cannot start while the moved module requires the root, which it always will (FR04, FR21).
* **C: drop the root module from the search** and search only the old fleet path. Cost: a new root importer would go unrecorded; FR21's diff still protects it.

**Doing nothing.** The next pass's step 0 meets the literal "second importer" and must stop again.

**Resolution (owner, 2026-12-15), verbatim: "Fleet module only (Recommended)".** Step 0's importer stop is narrowed to importers of `github.com/maccavelli/go-mcp-lib/fleet`: duckduckgo is expected, and any other importer of that path stops step 0. Importers of the root module, such as magictools' moved `fleet/go.mod:5`, are expected and allowed under FR21; they are recorded, not a stop. Step 0's dependants sentence, the map's FR33 row and the MADR's FR33 row carry dated annotations. Pass 1's search already satisfies the narrowed rule: the old fleet module's only importer is duckduckgo.

Phase 9 stays approved and not complete. No source, test, gate, inventory, profile or doc file changed; no tag moved or created; nothing staged, committed or pushed. The PLAN's status stays `in-progress`.

### 2026-12-15 — Phase 9, pass 2 (2026-12-15)

The owner said "do phase 9" on 2026-12-15 and ruled pass 1's two deviations the same day. Execution `HEAD` `b647f88` (local `main`, three ahead of `origin/main`), tree clean apart from pass 1's entry. Pass 1's step 0 and step 1 hold and are not redone: every step-0 gate held, the step-1 baseline exited 0 on all seven commands, and the step-0 plants were caught (entry "Phase 9, pass 1" above; logs in the session scratch `gml-p9/`). This pass's helpers and logs are in the session scratch `gml-p9b/` (`splice.py`, `drop_fleet_inventory.py`, `plants.py`, `indir.py`, a log per command), not committed. Commands ran from the repository root unless named otherwise.

**Step 1 of this pass: the rulings, recorded.**

* Deviation 1, owner, verbatim: "Teach inventory-check". MADR row FR63 (section "Owner rulings (Phase 9 pass 2), 2026-12-15"); FR12 and FR53 annotated. PLAN: the Files list gains `scripts/acceptance_inventory.py` (its test file is `scripts/test_gate.py`, already listed); step 3 gains the FR63 red case; step 4 names the FR63 check; step 6's third plant and the map's FR12 and FR53 rows are annotated; the map gains an FR63 row; the deviation 1 entry records the resolution.
* Deviation 2, owner, verbatim: "Fleet module only (Recommended)". Step 0's importer stop is narrowed to importers of `github.com/maccavelli/go-mcp-lib/fleet` (duckduckgo expected, nothing else); root-module importers such as magictools' moved `fleet/go.mod:5` are expected and allowed under FR21. Step 0's sentence, the map's FR33 row and the MADR's FR33 row are annotated; the deviation 2 entry records the resolution. Pass 1's search already satisfies it.

**Step 3, red first, on the pre-removal code (tests changed, `scripts/`, `tools/`, docs and `fleet/` not yet).** Method counts before (pass 1, after 0022): `test_gate.py` 31, `test_make_tasks.py` 26, `test_library_layout.py` 12, `test_cicd_contract.py` 52.

| File (log) | Exit | First failure lines, and the reason |
| :--- | :--- | :--- |
| `test_make_tasks.py` (`red-test_make_tasks.log`) | 1 | 26 run, failures 5, errors 1. `test_module_selection_is_runtime_and_generator`: `Lists differ: [('runtime', '.'), ('generator', 'cmd/mcpgen'), ('fleet', 'fleet')] != [('runtime', '.'), ('generator', 'cmd/mcpgen')]` (FR11: `fleet` still selected). `test_fleet_module_flag_rejected`: `SystemExit not raised` (`--module fleet` accepted). `test_prepare_rejects_every_replacement` case `former-fleet-review`: `FAIL former-fleet-review: []` (the fleet `replace` still reviewed). `test_lint_selects_every_module_without_hidden_tests`: `['runtime', 'generator', 'fleet'] != ['runtime', 'generator']`; `test_coverage_check_measures_each_module_…`: the third path `…/fleet`; `test_coverage_check_fails_when_a_module_is_below_the_floor…`: `StopIteration` (a third `coverage.fleet` report) |
| `test_gate.py TestRepairA01Evidence TestFixturePrefetch` (`red-test_gate.log`) | 1 | 9 run, failures 4. FR63: `test_test_inventory_module_keys_match_gated_modules` cases `leftover-fleet`, `invented`, `missing`: `0 not greater than 0 : FAIL leftover-fleet: inventory gate passed a test inventory with keys ['fleet', 'generator', 'runtime']` (the leaf never reads the test inventory). `test_discovery_finds_every_repository_fixture_by_rule`: `Lists differ: [PosixPath('fleet/recall/testdata/legacyrecall'), …` (the fixture still exists) |
| `test_library_layout.py` (`red-test_library_layout.log`) | 1 | 12 run, failures 14 (subtests). FR11: case `valid`: `Lists differ: ['library layout: module boundary inventor…`; `fleet-module-restored`: `intended diagnostic absent: []`; `extra-module`, `missing-generator-module`: the message reads "root, cmd/mcpgen and fleet only". FR25: `test_core_fleet_import_edge` for `github.com/maccavelli/mcp-server-magictools/fleet/stdio` and `…/fleet`: `intended diagnostic absent`; `test_fleet_imports_rejected_in_every_import_field`: `TestImports` and `XTestImports` of either path and `Imports` of the new path, and the `malformed import metadata` control, absent; `test_fleet_module_requirement_rejected`: the control fixture refused with the three-module message (no requirement check exists). The old path in `Imports` passed, as step 3 says (`scripts/library_layout.py:78-79` at `b647f88`); the gate was not broken to make it red |
| `test_cicd_contract.py` (`red-test_cicd_contract.log`) | 1 | 52 run, failures 4. FR15: `test_complete_results_certify`: `9 != 6 : FAIL three environment cells times one compiler times two modules`; `test_floor_below_preferred_keeps_two_compilers`: `18 != 12 : …two compilers times two modules`; `test_make_race_is_a_heavy_leaf_with_count_one`: `['runtime', 'generator', 'fleet'] != ['runtime', 'generator']`. FR13: `test_real_profile_covers_every_area`: `obligation modules.independent: acceptance case scripts/test_make_tasks.py::TestFleetModuleSelection is not defined` (and `modules.dependencies`), until the profile follows the rename |

No changed test was green before its edit where its row names a red run. Cases re-pointed with no red run of their own: `omitted-module` and `missing-module` now remove `generator`; the shared-failure context and the identity `modules` list name two modules; the `lc10-bound-zero` and `lc10-bound-at-grace` plants carry two keys. One found at green (not a red case): `lc10-bound-unbounded-module` planted `{"runtime": 600, "generator": 600}`, which bounds every module once `fleet` is gone, so the plant had become vacuous; it now plants `{"runtime": 600}`.

**Step 4, the removal.** The 22 tracked files under `fleet/` deleted (`git status --porcelain --ignored -- fleet` empty first, so nothing untracked or ignored was removed). Edited: `scripts/gate_common.py` (`MODULES`, `TEST_TIMEOUTS`, `RACE_TIMEOUTS` lose `fleet`; `check_fleet` deleted), `scripts/library_layout.py` (`MODULE_FILES` two modules with the message "module boundary inventory must be root and cmd/mcpgen only"; `validate_fleet` and `PUBLIC` deleted; FR25: `MOVED_FLEET`, a core import of either fleet path rejected in `Imports`, `TestImports` and `XTestImports` with "core imports fleet helpers", malformed import fields named, and a `require` of either fleet module in any `go.mod` rejected with "module requires a fleet module: <go.mod> -> <path>"), `scripts/prepare.py` (`REVIEWED_REPLACEMENTS` and its staging deleted: any `replace` fails with "unreviewed module replacement"), `scripts/acceptance_inventory.py` (FR63: `module_key_errors`, run by `check_inventory`), `tools/test-inventory.json` (`modules.fleet`, 39 entries, deleted with the file's own `json.dumps(indent=2)` form; now `runtime` 322, `generator` 130), `tools/cicd-profile.json` (`modules.fleet`; `modules.independent` source and inputs; both acceptances `TestModuleSelection`; control `test_prepare_rejects_every_replacement`; the `native.matrix` evidence "times two modules"; the two timeout maps; the host-fleet `fleet` routes, adapter and `fleet.lifecycle` kept, FR14), the four test files, `docs/architecture.md`, both guides, `CHANGELOG.md` (module list, an Unreleased "Removed" entry; the v0.1.0 history kept) and `docs/README.md`'s 0016 rows. To keep FR16's grep empty, the two test plants that build the old module write it from `library_layout.FLEET` rather than a literal path.

The deletion of `fleet/` was staged (`git add -A -- fleet`) during step 5, before step 8, because `prepare.fixture_modules` lists fixtures with `git ls-files`, so the unstaged deletion kept `fleet/recall/testdata/legacyrecall` in the list and failed `test_discovery_finds_every_repository_fixture_by_rule`; staging is by path and the staged set is the same as step 8's.

**Step 5, green.**

| Check | Command | Result |
| :--- | :--- | :--- |
| Changed tests | `python3 -B scripts/test_make_tasks.py`; `scripts/test_library_layout.py`; `scripts/test_cicd_contract.py`; `scripts/test_gate.py TestRepairA01Evidence TestFixturePrefetch` | exit 0 each (`green-*.log`); FR63 controls: `FAIL inventory: tools/test-inventory.json: stray module key 'fleet' is not a gated module`, the same for `'invented'`, and `gated module 'generator' has no reviewed test expectations` |
| FR15 counts | `gml-p9/count_methods.py` | `test_gate.py` 31 to 32 (adds `test_test_inventory_module_keys_match_gated_modules`, FR63); `test_make_tasks.py` 26 to 26 (`TestFleetModuleSelection` to `TestModuleSelection`; `test_module_selection_includes_fleet` to `test_module_selection_is_runtime_and_generator`; `test_fleet_module_flag_accepted` to `test_fleet_module_flag_rejected`; `test_fleet_test_module_reads_repository_inventory` to `test_each_module_reads_repository_inventory`; `test_prepare_accepts_only_reviewed_fleet_replacement` to `test_prepare_rejects_every_replacement`); `test_library_layout.py` 12 to 12 (`test_fleet_public_imports_only` to `test_fleet_imports_rejected_in_every_import_field`; `test_fleet_internal_import_live` to `test_fleet_module_requirement_rejected`; cases `missing-fleet-module` and `fleet-identity` to `fleet-module-restored` and `missing-generator-module`); `test_cicd_contract.py` 52 to 52 |
| FR54 | `GOWORK=off GOFLAGS=-mod=readonly GOPROXY=off go list -deps -test ./...` and `go list -m all`, root and `cmd/mcpgen` | exit 0 each; 0 lines naming either fleet path in the four listings (control: 11 lines name `go-mcp-lib/mcp` or go-sdk in the root deps, 1 in the root module graph) |
| FR54 grep | `git grep -n -E 'go-mcp-lib/fleet' -- '*.go' '*.mod' '*.sum' '*.txt'` | exit 1, nothing; control at `b647f88`: 8 files under `fleet/` |
| FR16 | `git grep -n -E 'go-mcp-lib/fleet\|fleet/go\.mod' -- ':!docs/decisions' ':!docs/reports' ':!CHANGELOG.md'` | exit 1, nothing; control at `b647f88`: 15 files (the docs, `fleet/`, the scripts, `tools/test-inventory.json`) |
| FR20 | `git diff --exit-code b647f88 -- go.mod go.sum cmd/mcpgen/go.mod cmd/mcpgen/go.sum` | exit 0 |
| FR21 | `git diff --exit-code b647f88 -- '*.go' ':!fleet'` | exit 0 |
| FR04 | `go list -m github.com/modelcontextprotocol/go-sdk` (root, `GOWORK=off GOFLAGS=-mod=readonly GOPROXY=off`) | exit 0, `v1.8.0` |
| FR10, FR55 | `git ls-files fleet go.work` | nothing |
| FR12 | `drop_fleet_inventory.py` output; `make inventory-check` | keys `runtime` 322, `generator` 130; exit 0, `pass inventory: 55 obligations, 155 definitions, 21 methods, 89 scenarios; 2 test-inventory modules match the gated modules; product remains unqualified` |
| FR22, FR40, FR60 | `git tag -l --format=…`; `git ls-remote --tags origin` | `fleet/v0.1.0` and `v0.1.0`, both commits at `e63626a`, locally and on origin; no other tag |

**Step 6, plants (`plants.py`, `plants.log`).** Each plant is a fresh `git clone --shared` of this repository overlaid with the candidate's changed paths, then planted; the repository was never written. Control (unplanted candidate): layout gate, `make inventory-check`, ledger check, preparation and the go-sdk read all exit 0. All 12 caught:

| Plant | Row | Check | Result |
| :--- | :--- | :--- | :--- |
| `fleet/` restored from `b647f88`, wiring removed | FR53, FR10 | layout gate (`package_inventory(check_layout=True)`, as `unit.runtime`) | exit 1, `module boundary inventory must be root and cmd/mcpgen only` |
| `fleet` restored in `MODULES`, tree gone | FR53 | `make inventory-check` | exit 2, `FAIL inventory: tools/test-inventory.json: gated module 'fleet' has no reviewed test expectations` |
| one `modules.fleet` entry left in the test inventory | FR53, FR12, FR63 | `make inventory-check` | exit 2, `FAIL inventory: tools/test-inventory.json: stray module key 'fleet' is not a gated module` |
| `modules.fleet` left in the profile | FR53, FR13 | `cicd_profile.validate_profile` and `ledger_errors` | exit 1, `profile modules ['fleet', 'generator', 'runtime'] differ from the gated modules ['generator', 'runtime']` |
| `mcp/zz_plant_test.go` importing `…/go-mcp-lib/fleet/stdio` | FR25, FR54 | layout gate | exit 1, `forbidden import: …/mcp -> …/go-mcp-lib/fleet/stdio: core imports fleet helpers` |
| `mcp/zz_plant.go` importing the new fleet path | FR25 | layout gate | exit 1, `… -> github.com/maccavelli/mcp-server-magictools/fleet: core imports fleet helpers` |
| root `go.mod` `require` of the old fleet module | FR25 | layout gate | exit 1, `module requires a fleet module: go.mod -> github.com/maccavelli/go-mcp-lib/fleet` |
| root `go.mod` `require` of the new fleet module | FR25 | layout gate | exit 1, `module requires a fleet module: go.mod -> github.com/maccavelli/mcp-server-magictools/fleet` |
| a `replace` in the root `go.mod` | FR11 | `prepare.prepare_module(…, "runtime", False)` | exit 1, `unreviewed module replacement` |
| the go-sdk requirement deleted from the root `go.mod` | FR04 | `go list -m github.com/modelcontextprotocol/go-sdk` | exit 1, `module github.com/modelcontextprotocol/go-sdk: not a known dependency` |
| `TextResult` renamed unexported in `mcp/results.go` | FR21 | `git diff --exit-code --stat b647f88 -- '*.go' ':!fleet'` | exit 1, `mcp/results.go \| 2 +-` |
| `fleet/presentation/doc.go` added in a clone at `b647f88` (the tree from `git write-tree`) | FR42 | `gml-p9/step0.py fr42 <clone> <tree>` | exit 1, `FAIL FR42: presentation package present: ['fleet/presentation/doc.go']`; control at `b647f88` was `ok fr42` (pass 1) |

The step-0 plants (FR05, FR50, FR56, FR57, FR59 three ways, FR62) were caught in pass 1 and are not rerun.

**Step 5, the step-1 gate on the candidate (FR52), this macOS machine; heavy targets queued through `run-heavy` themselves (`run-heavy --status` before: depth 0).** All exit 0. The first `make pre-add-check` (`s5-pre-add-check.log`) exited 2: `unit.generator` failed `TestRepairA11ActualProduct` with `qualify: source changed during qualification: docs/README.md`, because this pass edited `docs/README.md` while it ran; every other lane passed. It was rerun on a quiescent tree after every edit except this table, and no file was touched during the runs below.

| Command | Exit | Result (log) |
| :--- | :--- | :--- |
| `make pre-add-check` | 0 | `unit.runtime` 2998 tests, 13 packages; `unit.generator` 616, 12; gofmt, vet and both lint passes for the two modules (`s5-pre-add-check-2.log`) |
| `make inventory-check` | 0 | `pass inventory: 55 obligations, 155 definitions, 21 methods, 89 scenarios; 2 test-inventory modules match the gated modules; product remains unqualified` (`s5-inventory-check-2.log`) |
| `make gate-selftest` | 0 | `test_gate.py` 32, `test_make_tasks.py` 26, `test_library_layout.py` 12, `test_cicd_contract.py` 52, `test_cicd_receipt.py` 16 and the other modules OK; `pass lint-controls`. `FAIL vuln.runtime` and `FAIL vuln.generator` are `test_cicd_receipt.py`'s planted controls (`s5-gate-selftest.log`) |
| `make coverage-check` | 0 | `pass coverage.runtime` (TOTAL 5904/6613, 89.3%), `pass coverage.generator` (2854/3280, 87.0%) (`s5-coverage-check.log`) |
| `make docs-check` | 0 | 57 files, 0 issues; `pass records` (`s5-docs-check.log`) |
| `make check-records` | 0 | `pass records` (`s5-check-records.log`) |
| `make markdownlint` | 0 | 57 files, 0 issues (`s5-markdownlint.log`) |

No lane ending in `.fleet` in these logs (`grep -c -E "(unit|lint|coverage|vuln|pre-add|race)\.fleet"`: 0 in each), where the step-1 logs show them (5 lines in `gml-p9/s1-pre-add-check.log`, 1 in `gml-p9/s1-coverage-check.log`).

**Hosts (FR07).** Every `run-on-host` call named `--need linux --race` or `--need windows` (with `--with-git`, so `git ls-files` works in the copy); none named `--distro`; `make preflight` was not run. Command on each: `python3 -B scripts/make_tasks.py --worker --module all <setup goal> test`.

| Host | Call | Exit | Result (log) |
| :--- | :--- | :--- | :--- |
| this macOS machine | the gate above | 0 | `unit.runtime` 2998, `unit.generator` 616 |
| the Linux machine, first run | `run-on-host --need linux --race`, goal `setup` (offline) | 1 | `unit.runtime` 2998 passed; `FAIL setup.documentation-linter: required Revive v1.17.1 built with go1.27.5; … go1.27.4`, `FAIL setup.conformance: conformance not prepared`, and `unit.generator` `TestRepairA11ActualProduct` failed on the unprepared Revive (`host-linux-test.log`) |
| the Windows laptop, native, first run | `run-on-host --need windows`, goal `setup` (offline) | 1 | `unit.runtime` 2998 passed; Revive not found in the copy (`GetFileAttributesEx revive`), conformance not prepared, and the same generator test failed on it (`host-windows-test.log`) |
| the Windows laptop, native | `run-on-host --need windows`, goal `setup-network` | 0 | every `setup.*` pass; `unit.runtime` 2998 tests, 13 packages; `unit.generator` 616, 12 (`host-windows-test-2.log`) |
| the Linux machine | `run-on-host --need linux --race`, goal `setup-network` | 0 | every `setup.*` pass; `unit.runtime` 2998 tests, 13 packages; `unit.generator` 616, 12 (`host-linux-test-2.log`) |

The first remote runs used offline `setup` in a fresh copy, which carries no git-ignored `.cache/tools`, so the pinned Revive and the conformance runner were absent; `TestRepairA11ActualProduct` runs the product's own `pre-add` and needs them. Preflight cells prepare remote copies online (`scripts/cicd_cell.py`, `--offline` not set), so each host was rerun once with `setup-network`, which is that preparation; it is an environment step of this pass's invocation, not a finding against the candidate.

**Step 8, records and staging.** This entry; the 0016 rows of `docs/README.md`; the MADR's FR12, FR33 and FR53 annotations and row FR63; the PLAN annotations listed under step 1 above. `make check-records` and `make markdownlint` run once more after this entry is written (`s8-records.log`, `s8-markdownlint.log`), and their exit status goes with the staged set to the owner. Staged by path, the Files list as widened: the 22 `fleet/` deletions (staged in step 5), `scripts/acceptance_inventory.py`, `scripts/gate_common.py`, `scripts/library_layout.py`, `scripts/prepare.py`, the four script test files, `tools/cicd-profile.json`, `tools/test-inventory.json`, `docs/architecture.md`, both guides, `CHANGELOG.md`, `docs/README.md` and this pair. FR01, FR08, FR30, FR43: the staged names are only those paths; no `LICENSE`, no path outside this repository, no `0021` report, no `0022-*` or `0020-*` file, no `go.mod` or `go.sum`, no `.go` file outside `fleet/`.

**Not done.** No commit, push or tag (the owner commits; `fleet/v0.1.0` and `v0.1.0` untouched). Step 9 (FR31, duckduckgo's pinned build) waits on the owner's push. No magictools, duckduckgo or go-sdk change, and the 0021 report untouched. The step-0 plants were not rerun (pass 1 caught them).

**Deviations in this pass.** None needing the owner. Recorded above: the fleet deletion staged in step 5 rather than step 8 (`git ls-files`-based fixture discovery); the first mac `pre-add-check` invalidated by this pass's own concurrent edit and rerun; the first remote runs prepared offline and rerun once with online preparation. Phase 9's exit holds on this candidate: no blocker; every FR row Phase 9 owns checked, none open; all 12 step-6 plants caught; the before and after gates exit 0. The PLAN's status stays `in-progress` until the owner's commit and step 9.
