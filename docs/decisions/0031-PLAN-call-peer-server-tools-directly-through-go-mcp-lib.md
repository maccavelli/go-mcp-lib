---
status: proposed
date: 2026-12-28
associated-madr: "0031-MADR-call-peer-server-tools-directly-through-go-mcp-lib.md"
---

# Implement: call peer servers' tools directly through go-mcp-lib

Associated MADR: [0031-MADR-call-peer-server-tools-directly-through-go-mcp-lib.md](0031-MADR-call-peer-server-tools-directly-through-go-mcp-lib.md)

*Release note, 2026-12-27: the go-sdk v1.9.1 bump ships first as `v0.3.0` and record 0029's releases become `v0.3.1` and `v0.3.2`, so this plan's release moves to `v0.4.0`; the `v0.3.0` and `v0.4.0` numbers below are superseded.*

*Amendment, 2026-12-28: the MADR is re-grounded on 0030's consumer-declared identity (0030 S2 and S7 ruled). A
peer is named by the caller's declared peer name: `Set.Peer(name string)`, `Set.Configured(name string)`, and
`ErrUndeclared` for a name the declaration does not list. PA1, PA3, PA16 and PA28 change their tests as the map
shows; PA9's unknown-member test moves to PA31. New rows PA29 to PA32 are open, so the prerequisites, the test map
and the plants carry them "as ruled".*

*Amendment, 2026-12-28 (final): PA4 ("Connect on first call (Recommended)"), PA29 ("Reconnect + resend once
(Recommended)"), PA30 ("Off the call path, in parallel (Recommended)"), PA31 ("Caller chooses per call") and PA32
("Keep check exact; recall fixes its names (Recommended)") are ruled and the MADR is `accepted`. Phase 1 gains the
`DecodeMode` parameter of `CallToolAs` and `codec.UnmarshalStrict` (`codec/v2.go`, `codec/v2_test.go`), and Phase 0
confirms the pinned JSON v2 has `RejectUnknownMembers`. The test map rows and plants PP16 to PP26 follow. This PLAN
stays `proposed` until the owner approves it.*

## Goal

Add the public package `peer`: a `Set` built from 0030's `*identity.Identity`, one `Peer` per configured endpoint,
and `CallTool`, `CallToolAs[Out]`, `ListTools`, `Probe` and `Close` over the existing runtime client and HTTP
transport, both eras. Every decided row maps to a named test and a plant. Ship in `v0.3.0` with 0030, or `v0.4.0`
after it (PA26).

## Scope

In, by phase:

* Phase 1: `peer/doc.go`, `peer/set.go`, `peer/peer.go`, `peer/errors.go`, `peer/decode.go` (new);
  `peer/peer_test.go`, `peer/errors_test.go`, `peer/decode_test.go` (new); `tools/test-inventory.json`.
* Phase 2: `peer/lifecycle.go` (new, as PA4 is ruled); `peer/lifecycle_test.go`, `peer/era_test.go` (new; the era
  test reuses `internal/contracttest/legacypeer/` fixtures read only); `tools/test-inventory.json`.
* Phase 3: `scripts/library_layout.py` (`PACKAGES` gains `peer`), `scripts/test_library_layout.py` (case
  `runtime-peer`); `docs/guides/migrate-from-mcplib.md` (the `RecallClient` and `SocraticClient` rows, PA25);
  `docs/guides/server-identity.md` (a "Calling a peer" section); `docs/architecture.md`; `README.md`;
  `CHANGELOG.md`; `docs/README.md` rows.
* Phase 4: release preparation, joined with 0030's Phase 5 when both are ready.

Out: any 0029 file; any adopter repository; mcplib; recall's server code.

## Grounding Reference

Cited at `0b3f473` (2026-12-27). Phase 0 re-reads each, and 0030's landed package, at the head it starts from.

| Cite | Used by |
| :--- | :--- |
| `mcp/client.go:29-61`, `:99-164` (`ClientOptions`, `NewClient`) | PA3, PA22 |
| `mcp/client.go:174-192` (`Connect`, era selection, error classes) | PA5, PA10, PA19 |
| `mcp/client.go:327`, `:354`, `:371`, `:482` (`Probe`, `Close`, `ListTools`, `CallTool`) | PA13, PA16, PA17 |
| `mcp/transport_lifecycle.go:80-93` (`Wait`, `Err`) | PA4, PA5 |
| `transport/transport.go:127-135`; `internal/transporthandle/http_client.go:21-32` | PA2, PA18, PA19 |
| `mcp/errors.go:32` (`ErrTransport`); `transport/transport.go:79` (`ErrLimit`) | PA5, PA18 |
| `mcp/diagnostics.go:9` (`Diagnostic`) | PA11, PA22 |
| `internal/contracttest/consumers/recall_test.go:300-480` (recall fixture, legacy client) | PA10 |
| mcp-server-recall `0018-MADR-serve-http-endpoints-on-api.md` A3, A10–A25, A39 | PA7, PA8, PA19, PA21 |
| mcplib `recall_client.go`, `socratic_client.go` method list | PA25 |

## Prerequisites

1. This MADR is `accepted` with PA4 ruled *(and, 2026-12-28, PA29 to PA32, and 0030's S33 and S34; all done 2026-12-28 (final))*; the
   missing-case record review done.
2. 0030's Phase 3 has landed (the `identity` package exists).
3. This PLAN is approved and the owner says `proceed`, `execute the plan` or `do phase N`.
4. The owner's word lifting go-mcp-lib's pause for this record.

## Phase 0: re-ground

1. Re-read every cite; record held, moved, changed or gone in the Execution Record. A changed cite under a decided
   row stops the phase.
2. Confirm the runtime still classifies the HTTP statuses of PA19 as the MADR states, by reading the code.
3. Confirm the pinned JSON v2 exposes `RejectUnknownMembers` and that it applies to nested objects (PA31), and
   that `ErrSessionMissing` is still returned for a 404 to a request carrying a session id (PA29), by reading the code.

**Exit:** every cite recorded; no blocker.

## Phase 1: the package and its calls

1. `New`, `Set.Peer`, `Set.Configured`, `Peer.CallTool`, `CallToolAs` with its `DecodeMode` parameter (PA31),
   `codec.UnmarshalStrict`, `Peer.ListTools`, `Peer.Probe`, the errors (including `ErrDecodeMode`),
   with one connection per call path for now (Phase 2 adds the lifecycle).
2. Tests against an `httptest` server running this library's `mcp.Server` (modern era), one per Phase 1 test-map
   entry.

**Exit:** no blocker; Phase 1 rows tested; plants PP1 to PP8, PP15 and PP22 to PP25 (2026-12-28) caught.

## Phase 2: lifecycle, concurrency and eras

1. Implement PA4 (`Available`, `Known`), PA5's discard-and-reconnect, PA29's single resend on `ErrSessionMissing`,
   PA30's background close and parallel `Set.Close`, PA32's unchanged exact check, PA12's single connection attempt and PA13's `Close`.
2. Era tests against the retained legacy fixture (PA10).
3. `-race` on the package; `TestConcurrentFirstCalls` and PA4's test repeat under
   `env GOMAXPROCS=2 go test -race -count=50` on one host before the phase commit; the Linux repeat runs in the pre-push host run. No fixed
   wall-clock deadline decides any of them: they wait on channels and counters.

**Exit:** no blocker; Phase 2 rows tested; plants PP9 to PP13, PP16 to PP21 and PP26 caught; the repeat-race run clean, covering PA30's two tests.

## Phase 3: gates and docs

1. Layout: `peer` in `PACKAGES`; case `runtime-peer` (a planted `mcp` → `peer` import fails).
2. Migration map (PA25): every `RecallClient` and `SocraticClient` method to its `peer` call, or to "the caller's
   own worker" for the queued writes (PA14); the stale `fleet/recall` rows go (0030 S26).
3. `CHANGELOG.md` `## Unreleased`; README rows.

**Exit:** no blocker; G-docs and G-layout pass; plant PP14 caught.

## Phase 4: release preparation

1. Joined with 0030's Phase 5: one pre-push host run (this macOS machine, the Linux machine, the native Windows
   laptop; never WSL), then `v0.3.0` on the owner's word; or this record alone as `v0.4.0` (PA26).

**Exit:** preflight green on the three hosts; the owner's tag word recorded.

## Test map

| Row | Phase | Test |
| :--- | :--- | :--- |
| PA1 | 1 | `TestNewMakesNoCall` (2026-12-28: plus one set and one unset optional peer yield one `Peer`) |
| PA2 | 1 | `TestPeerUsesHTTP` |
| PA3, PA27 | 1, 2 | `TestClientInfoFromIdentity` (both eras; 2026-12-28: the declared name received) |
| PA4 | 2 | `TestAvailableTracksLastOutcome`, `TestAvailableUnknownBeforeFirstCall` |
| PA5 | 2 | `TestCallPeerDown` |
| PA6 | 1 | `TestCallTimeoutDefault`, `TestCallerDeadlineWins` |
| PA7 | 1 | `TestCallToolError` |
| PA8 | 1 | `TestCallUnknownTool`, `TestCallInvalidArguments` |
| PA9 | 1 | `TestCallToolAsDecodes`, `TestCallToolAsNoStructured`; ~~`TestCallToolAsUnknownField`~~ (moved to PA31, 2026-12-28) |
| PA10 | 2 | `TestPeerBothEras` |
| PA11 | 2 | `TestServerInfoMismatchDiagnostic` |
| PA12 | 2 | `TestConcurrentFirstCalls` |
| PA13 | 2 | `TestSetClose` |
| PA14, PA15 | 1 | `TestPeerAPIIsGeneric` |
| PA16 | 1 | `TestConfigured` (2026-12-28: declared and set; declared, optional, unset; undeclared), `TestPeerUndeclared`, `TestProbe` |
| PA17 | 1 | `TestListTools` |
| PA18 | 1 | `TestCallOversizeResult` |
| PA19 | 1 | `TestCallHTTPStatuses` |
| PA22 | 1 | `TestDiagnosticsCarryNoPayload` |
| PA23 | 1 | `TestPeerIgnoresOrchestratorSignals` |
| PA24 | 3 | layout case `runtime-peer` |
| PA25 | 3 | G-docs |
| PA26 | 4 | release checklist |
| PA28 | (0030) | 0030 `TestLoadRefusesSelfPeer` (name and env subtests, 2026-12-28) |
| PA29 | 2 | `TestLegacySessionMissingResendsOnce`, `TestLegacyOtherFailureNoResend` |
| PA30 | 2 | `TestDiscardClosesOffPath`, `TestSetCloseParallel` (both `-race -count=50`, `GOMAXPROCS=2`) |
| PA31 | 1 | `TestCallToolAsUnknownField` (subtests `default-tolerant`, `tolerant-explicit`, `strict`), `TestCallToolAsDuplicateMember` (both modes), `TestCallToolAsModeConflict`; `codec` `TestUnmarshalStrictRejectsUnknown`, `TestUnmarshalStillTolerant` |
| PA32 | 2 | `TestServerInfoMismatchDiagnostic` (unchanged, plus a `-readonly`-suffixed fixture subtest) |

PA20 is out of scope; PA21 is covered by PA7 and PA8.

## Plants

| Plant | Change | Must fail |
| :--- | :--- | :--- |
| PP1 | `New` probes each peer | `TestNewMakesNoCall` |
| PP2 | the caller's `Implementation` replaced by a fixed one | `TestClientInfoFromIdentity` |
| PP3 | an `isError` result returned as success | `TestCallToolError` |
| PP4 | a JSON-RPC error mapped to `ErrUnavailable` | `TestCallUnknownTool` |
| PP5 | `CallToolAs` decodes the text content when structured content is absent | `TestCallToolAsNoStructured` |
| PP6 | the default HTTP client follows redirects | `TestCallHTTPStatuses/redirect` |
| PP7 | `CallTimeout` ignored | `TestCallTimeoutDefault` |
| PP8 | a diagnostic includes the arguments | `TestDiagnosticsCarryNoPayload` |
| PP9 | a failed session kept instead of discarded | `TestCallPeerDown` |
| PP10 | the single-flight guard removed | `TestConcurrentFirstCalls` (more than one connect) |
| PP11 | `Close` leaves later calls working | `TestSetClose` |
| PP12 | the identity mismatch refuses the call | `TestServerInfoMismatchDiagnostic` |
| PP13 | PA4's state not updated on `ErrUnavailable`, or `Available()` true before any call | `TestAvailableTracksLastOutcome`, `TestAvailableUnknownBeforeFirstCall` |
| PP14 | `mcp/doc.go` imports `peer` | layout case `runtime-peer` |
| PP15 | *(added 2026-12-28)* `Set.Peer` returns `ErrNotConfigured` for an undeclared name | `TestPeerUndeclared` |
| PP16 | *(added 2026-12-28 (final), PA29)* the resend also fires on a transport failure other than `ErrSessionMissing` | `TestLegacyOtherFailureNoResend` |
| PP17 | *(PA29)* no resend on `ErrSessionMissing` | `TestLegacySessionMissingResendsOnce` |
| PP18 | *(PA29)* the resend loops until success instead of once | `TestLegacySessionMissingResendsOnce` (second 404) |
| PP19 | *(PA30)* a discarded session closes on the call path | `TestDiscardClosesOffPath` |
| PP20 | *(PA30)* `Set.Close` closes peers in sequence | `TestSetCloseParallel` |
| PP21 | *(PA30)* `Set.Close` returns without waiting for off-path closes | `TestSetCloseParallel` (goroutine baseline) |
| PP22 | *(PA31)* the default mode is strict | `TestCallToolAsUnknownField/default-tolerant` |
| PP23 | *(PA31)* `DecodeStrict` is ignored | `TestCallToolAsUnknownField/strict` |
| PP24 | *(PA31)* tolerant mode skips the duplicate-member guard | `TestCallToolAsDuplicateMember` |
| PP25 | *(PA31)* two modes in one call accepted, last wins | `TestCallToolAsModeConflict` |
| PP26 | *(PA32)* PA11 compares by prefix, so `mcp-server-recall-readonly` raises no event | `TestServerInfoMismatchDiagnostic` |

Plant runs follow the coordinator's standing plant-run ruling in force at execution time; each runs on a scratch
copy, and the failure it produced is recorded.

## Gates

| Gate | Command | When |
| :--- | :--- | :--- |
| G-pre-add | `make pre-add-check MODULE=runtime` | every phase |
| G-tests | `go test ./peer/...` | every phase from 1 |
| G-race | `go test -race ./peer/...`; the repeat run of Phase 2 | Phase 2 |
| G-layout | `make gate-selftest` | Phase 3 |
| G-inventory | `make inventory-check` | every phase that adds a test |
| G-docs | `make docs-check` | every phase |
| G-coverage | `make coverage-check` (the package at or above 80%) | Phases 2 and 3 |
| G-preflight | the repository preflight on the three hosts | Phase 4, before the push |

Heavy targets run as this repository routes them (`run-heavy`) or through `run-on-host` per the fleet rule, one per
host at a time; never WSL.

## Rollout to adopters

Each caller migrates in its own small record, after its 0030 adoption or in the same record, using the migration map:

| Adopter | Calls to move | Status |
| :--- | :--- | :--- |
| mcp-server-socratic-thinker | `save_to_recall`, `search` on recall | on hold; the owner's word |
| mcp-server-go-modernizer | `search`, `get`, `save_to_recall` on recall; `socratic_thinker` on socratic-thinker | on hold |
| mcp-server-brainstorm | `save_to_recall`, `get`, `list` on recall; drop the orchestrator gate; fix the `run_pipeline` call | on hold |
| mcp-server-magicdev | `list`, `save_to_recall`, `get`, `search` on recall | on hold |
| mcp-server-evolve-plan | `search`, `save_to_recall` on recall | on hold |
| mcp-server-magictools | none after its 0062 | focus; no change |

Dependency (PA32): mcp-server-recall's adopter record sets `serverInfo.name` to `mcp-server-recall` on every endpoint and
lands before any caller above adopts.

mcplib's two clients are left as they are; their retirement is a separate question for the owner once no fleet
caller remains.

## Rollback

* Before a tag: revert the phase commits.
* After a tag: an adopter returns to its previous go-mcp-lib version and mcplib client; the environment variables
  are unchanged, so no configuration changes with it.

## Completion Criteria

* The MADR is `accepted` and every decided row has its test passing.
* Plants PP1 to ~~PP14~~ PP26 *(2026-12-28)*, each caught on a scratch copy.
* The Phase 2 repeat-race run clean on the Mac before the commit and on the Linux machine in the pre-push run.
* G-docs, G-layout and G-inventory pass; G-preflight green on the three hosts.
* The release tagged by the owner.

## Execution Record

Not started. Each pass of each phase is numbered here when it runs.
