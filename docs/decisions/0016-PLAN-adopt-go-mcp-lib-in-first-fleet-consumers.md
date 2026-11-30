---
status: in-progress
date: 2026-11-29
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
* go-sdk v1.6.1 is added to the pinned tool/dependency metadata and fetched by
  `make setup-network` for the legacy-peer fixture.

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
v1.6.1 as the legacy peer), and `tools/versions.json`.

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
   delivery on modern (`subscriptions/listen`) and legacy sessions.
3. FA07/FA08: always-on panic recovery and nil-result normalization inside the
   trusted bridge, with sanitized public errors.
4. FA01, FA04–FA06: tests only, unless they expose a defect.
5. FA15 (option A): add `ClientSession.Probe`, era-dispatched; remove public
   `Ping` from `ClientSession` and `ServerSession`; update the API inventory.
6. FA14 (option B): confirm the public API has no log-notification handler.
   Add a test showing that a legacy peer's `notifications/message` is dropped
   and does not disturb the session.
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

## Verification

| Phase | Gate | Evidence retained |
| :--- | :--- | :--- |
| 0 | Spike commands and outputs | scratch logs referenced in the execution record |
| 1–4 | Row tests green on three native hosts with `-race`; plants caught | per-pass execution entry with exit codes |
| 5 | Acceptance suite, conformance subset, floor compile, repository gates | release-candidate entry; conformance report |
| 6 | Consumer acceptance against the tag | consumer PLAN references |

## Rollout

Rollout is consumer-by-consumer, in the MADR's order. A consumer stays on
mcplib until its own acceptance passes against an exact go-mcp-lib tag.

## Rollback

* For a library phase: revert that phase's commit. Phases are committed only
  after their exit criterion holds.
* For a consumer: revert its dependency change. mcplib is untouched by this PLAN.
* For a defective v0.x tag: never move it. A patch tag supersedes it, with
  `retract` in `go.mod` when a version is unsafe.

## Completion Criteria

* Every decided EI and FA row has a passing test, and each new gate was seen to
  fail on its plant.
* Phase 5's release candidate passed its gates, and the owner has tagged it on
  explicit instruction.
* duckduckgo, recall and magictools each record an accepted migration against
  the tag in their own repositories.
* `docs/architecture.md`, the migration guide and the changelog describe what
  was built.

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
when the owner says "do phase 1" after that commit. It will run on a feature
branch, never on `main`.
