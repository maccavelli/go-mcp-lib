---
status: in-progress
date: 2026-12-30
associated-madr: "0036-MADR-add-stdio-streams-initialized-hook-and-notify-tools-changed.md"
---

# Implement: add a caller-stream Stdio transport, an initialized hook and `NotifyToolsChanged` in v0.3.0

Associated MADR: [0036-MADR-add-stdio-streams-initialized-hook-and-notify-tools-changed.md](0036-MADR-add-stdio-streams-initialized-hook-and-notify-tools-changed.md)

## Goal

Add `transport.StdioStreams`, `ServerOptions.Initialized` and `Server.NotifyToolsChanged` as the MADR's state table
decides, each row pinned by a test seen to fail on a plant, and hand the result to 0029's Phase 4 and Phase 5 so
`v0.3.0` carries it (MADR X2). Nothing here tags or pushes; 0029 Phase 5 does, on the owner's word.

## Scope

In, by phase:

* Phase 0 (re-ground): records only.
* Phase 1 (the three APIs, red first): `transport/transport.go`, `internal/transporthandle/stdio.go`,
  `mcp/server.go`, `mcp/tools.go`; new tests `transport/stdio_streams_test.go`,
  `internal/transporthandle/stdio_streams_unix_test.go` (`//go:build darwin || linux`, the `O_NONBLOCK` leg of ST7),
  `mcp/initialized_hook_test.go`, `mcp/notify_tools_test.go`; `tools/test-inventory.json`.
* Phase 2 (consumer leg, docs, release hand-off): `internal/contracttest/consumers/magictools_test.go`,
  `docs/architecture.md`, `docs/guides/migrate-from-mcplib.md`, `CHANGELOG.md` (`[0.3.0]` only, after 0029 Phase 4's
  edit is committed), `tools/test-inventory.json`.
* Every phase: this pair's statuses and Execution Record, and their rows in `docs/README.md`.

*(Phase 1, pass 2 (2026-12-30): added to Phase 1's scope, owner "Add the file to scope (Recommended)",
`mcp/subscriptions.go` (two fields on `serverConnection`); and by the other rulings of that day
`internal/transporthandle/stdio_windows.go` (row ST14), the new test file
`internal/transporthandle/stdio_concurrent_test.go`, one helper in each of `stdio_state_unix_test.go` and
`stdio_state_windows_test.go`, and the `[Unreleased]` entries of `CHANGELOG.md` (Phase 2 step 4, brought
forward).)*

*(Phase 1, pass 4 (2026-12-30): added to Phase 1's scope by the owner's ruling "Pass 4: gate on session version
(Recommended)", the doc comment of `DiagnosticHandlerPanic` in `mcp/diagnostics.go` (no declaration changes) and one
more field on `serverConnection` in `mcp/subscriptions.go`.)*

*(Phase 1, pass 5 (2026-12-31): added to Phase 1's scope by the owner's ruling "Add a platforms field
(Recommended)" (MADR row X8), `scripts/gate_common.py` (`required_inventory`) and `scripts/test_gate.py`.)*

Out: any change to an existing exported declaration; `go.mod` and `go.sum` of both modules; go-sdk; 0029's records
(the owner or 0029's executor amends them, MADR X7); `.github/workflows/verify.yml`; generated files; tags and pushes;
the follow-up of MADR ST5 (shared open file descriptions in `Stdio`).

## Grounding Reference

The MADR's grounding tables hold every cited line at `987f967` and go-sdk `v1.9.1`. The ones the code changes touch:

| Site | Lines at `987f967` | Phase |
| :--- | :--- | :--- |
| `transport.Stdio`, `StdioWithLimits`, `IO` | `transport/transport.go:20-39`, `:81-89` | 1 |
| `stdioTransport` and its `Connect` | `internal/transporthandle/stdio.go:11-45` | 1 |
| `Stdio`, `StdioWithLimits` constructors | `internal/transporthandle/stdio.go:47-70` | 1 |
| Native stream acquire, transfer, close (unix, Windows) | `internal/transporthandle/stdio_unix.go:29-142`; `stdio_windows.go:35-131` | 1 (read only) |
| `ServerOptions` and `NewServer`'s go-sdk options | `mcp/server.go:33-79`, `:195-216` | 1 |
| `AddTool`'s go-sdk registration and `registration` | `mcp/tools.go:201-226`; `mcp/server.go:169-180` | 1 |
| `RemoveTools` | `mcp/tools.go:229-261` | 1 (read only) |
| Receiving-middleware panic recovery | `mcp/dispatch.go:101-110` | 1 (read only) |
| go-sdk `InitializedHandler`, `initialized`, `changeAndNotify`, `notifySessions`, `AddTool`'s change | go-sdk `mcp/server.go:98-99`, `:1601-1629`, `:771-790`, `:792-828`, `:380-385` | 1 (read only) |
| 0029 Phase 4 steps 2, 3, 5 | 0029 PLAN, Phase 4 | 2 |

## Prerequisites

* The MADR's open rows IH8, NT0, NT7 and X7 are ruled and recorded in it, and the MADR is `accepted`. *(Met
  2026-12-30, the MADR's record pass 2: NT0 "Keep it, re-register a real tool (Recommended)", IH8 "Fire on the first
  request (Recommended)", NT7 "No-op, return nil (Recommended)", X7 "Let Phase 4 finish, then rerun (Recommended)".)*
* This PLAN is approved and the owner says `proceed`, `execute the plan` or `do phase N`.
* 0029 Phase 4's state is known (MADR X7): under (a), its current pass is committed before this PLAN's Phase 1 commit
  lands on `main`; ~~under (b), it is paused~~ *(2026-12-30: X7 is ruled (a); 0029 Phase 4 finishes and is committed
  first)*.
* `main` is protected: the agent stages by path; the owner commits (`git commit --no-edit`). No tag or push here.
* Heavy runs (`make pre-add-check`, `make race`, `make coverage-check`, repeat-race) run one per host through
  `~/.agents/skills/available-dev-hosts/scripts/run-heavy` on this macOS machine or `run-on-host`; never two on one
  host; nothing on WSL. 0029's executor is told before each heavy run here, so the two never share a host.

## Implementation Steps

Every checking command writes full output to `<scratch>` and captures `$?` before any filter. Code is written in a
scratch clone of `main` and brought to the tree by path. Every plant runs in a scratch clone or copy, never the working
tree, and must be seen to fail (a `FAIL` line, a race report or a non-zero exit) before the phase passes; the
Execution Record quotes the failure. Every new test prints one `FAIL` line per failing case and goes on to the next.
Every new top-level test joins `tools/test-inventory.json` in the same phase. No test sleeps or asserts elapsed time:
waits are events bounded by `hangGuard(t)` (`mcp/live_pair_test.go:85`) or `consumerDeadline(t)`
(`mcp/consumer_server_test.go:46`), and ordering is proved by sequence marks (MADR X4).

### Gates (every code phase)

Each exits 0, one heavy job at a time:

* G1 `make pre-add-check`.
* G2 `make coverage-check` (every package at least 80%).
* G3 `make race`.
* G4 `make conformance`.
* G5 `make generate-check`.
* G6 `make inventory-check`.
* G7 `make gate-selftest` and `make cicd-inspect`.
* G8 `make check-records` and `make markdownlint`.
* G9 `go mod tidy -diff` in `.` and `cmd/mcpgen` (`GOWORK=off`, `GOPROXY=off`), and `git diff --exit-code 987f967 --
  go.mod go.sum cmd/mcpgen/go.mod cmd/mcpgen/go.sum` (MADR X3).
* G10 (Phase 1) repeat-race of the new goroutine tests on this macOS machine:
  `GOMAXPROCS=2 go test -race -count=50 -run '^(TestStdioStreams|TestInitializedHook|TestNotifyToolsChanged)' ./transport ./mcp`
  under `run-heavy`. The native Linux leg runs once before the push, inside 0029 Phase 5 step 2 (MADR X5).

### Phase 0: re-ground (read-only plus a scratch clone)

1. Re-read every site in the Grounding Reference and the MADR's grounding tables at the current `main` and go-sdk
   `v1.9.1`; record drift per site. A changed line that alters a row's premise stops the phase.
2. Confirm the open rows are ruled and the MADR amended (IH8, NT0, NT7, X7). ~~If NT0 is ruled (b) or (c), Phase 1's
   NotifyToolsChanged step is struck and this PLAN amended before Phase 1.~~ *(2026-12-30: ruled in the MADR's record
   pass 2; NT0 is (a), so Phase 1's NotifyToolsChanged step stands.)*
3. Record 0029 Phase 4's state (committed or not, which steps ran) and the agreed order (X7). *(2026-12-30: X7 (a):
   0029 Phase 4 is committed before this PLAN's Phase 1 commit lands; if it is not, Phase 1 waits.)*
4. Run `make check-records` and `make markdownlint` on the tree, exit 0.

Exit criterion: drift recorded with no premise broken; open rows ruled; order with 0029 recorded.

### Phase 1: the three APIs, red first (MADR ST, IH and NT rows)

1. **StdioStreams, red.** Add the exported stub `transport.StdioStreams` returning an error, and the tests of the
   Row-to-test map's ST rows, with `os.Pipe` pairs. Run `go test -run '^TestStdioStreams' ./transport
   ./internal/transporthandle`; every case prints `FAIL`; record them.
2. **StdioStreams, green.** Give `stdioTransport` its `in` and `out` files; `Stdio`/`StdioWithLimits` pass nil and
   read `os.Stdin`/`os.Stdout` at `Connect` as today; `StdioStreams` refuses nil and `in == out` at construction,
   resolves limits as `StdioWithLimits` does, and acquires `in` owned and `out` not owned at `Connect`. Doc comment
   states ST1–ST11. The step-1 tests pass.
3. **Initialized, red.** Add the `ServerOptions.Initialized` field unwired and the IH tests; each case prints `FAIL`.
4. **Initialized, green.** In `NewServer`, when the field is set, pass go-sdk an `InitializedHandler` that converts the
   go-sdk session to the owned `*ServerSession` and calls the hook; implement IH8 as ruled. Doc comment states IH3–IH10.
   *(2026-12-30, IH8 "Fire on the first request (Recommended)":* for a modern stream connection, a per-connection
   once-gate in the receiving path calls the hook before the first request is dispatched and holds concurrent first
   requests until it returns; the stateless modern HTTP handler never calls it. `TestInitializedHookModernFirstRequest`
   is written in step 3 with the other IH tests and must print `FAIL` there.)*
5. **NotifyToolsChanged, red.** Add the method as an empty stub and the NT tests; each case prints `FAIL`.
6. **NotifyToolsChanged, green.** Keep each tool's go-sdk `*sdk.Tool` and dispatch on its `registration`; under
   `s.mu`, re-add one current tool's go-sdk registration unchanged; implement NT7 as ruled. Doc comment states NT1–NT11.
   *(2026-12-30: NT0 (a), so the re-added registration is always one of the registry's own, recorded through an
   unexported test seam for `TestNotifyToolsChangedListUnchanged`; NT7 (a), so with no tool the call registers nothing
   and returns. `TestNotifyToolsChangedEmptyRegistry` is written in step 5; it cannot fail on the empty stub, which
   registers nothing, so plant PN7 proves it and the Execution Record says so.)*
7. Add every new top-level test to `tools/test-inventory.json`.
8. Run the plants PS1–PS10, PI1–PI6 and PN1–PN6 (table below), each in a scratch copy; record each failure.
   *(2026-12-30: also PI7–PI9, PN7 and PN8.)*
9. Run G1–G10. Verify `git diff --name-only` names only this phase's Scope files. Stage by path for the owner's commit.

Exit criterion: no blocker; every decided ST, IH and NT row has its test; every plant caught; G1–G10 exit 0.

### Phase 2: consumer leg, docs and the `v0.3.0` hand-off (MADR X1, X2, X6, X7)

1. **Consumer leg, red then green.** Add `TestConsumerMagicToolsSessionHooks` to
   `internal/contracttest/consumers/magictools_test.go`: a server over `StdioStreams` with the variable `os.Stdout`
   swapped to a pipe, an `Initialized` hook that starts work once through a `sync.Once` in the test, and
   `NotifyToolsChanged` after that work, observed by a legacy client. Run it against a scratch copy with plant PS1, then
   PN1, and record both failures; then green.
2. **Docs.** `docs/architecture.md` (transports and server options: the three names); `docs/guides/migrate-from-mcplib.md`
   (`mcplib.NewStdioPipeline` maps to `transport.StdioStreams`; go-sdk's `InitializedHandler` to
   `ServerOptions.Initialized`; a dummy add and remove to `NotifyToolsChanged`).
3. **API diff.** In scratch clones of `v0.2.1` and the candidate, run `go doc -all` for every exported package outside
   `internal/` and `cmd/`; `git diff --no-index` shows 0029's three hunks and exactly this record's ~~three~~ four (MADR X1).
   Plant PX1: one extra exported function in a scratch copy shows a ~~seventh~~ eighth hunk.
   *(Phase 2, pass 1, 2026-12-31; owner, verbatim: "Accept 7, amend records (Recommended)": the seventh hunk is the doc comment of `DiagnosticHandlerPanic` in `./mcp`, fixed in Phase 1, pass 4; no declaration changed.)*
4. **CHANGELOG.** After 0029 Phase 4's `CHANGELOG.md` edit is committed (never alongside it): in `[0.3.0]`, link this
   MADR, change "adds two exported declarations" to five and name them, and add three `### Added` entries (one per
   API, each naming its row IDs). Read the section back in full.
5. **0029 hand-off (MADR X7 as ruled).** Write, for the owner, the dated deviation text 0029's PLAN needs: Phase 4
   step 2 expects ~~six~~ seven hunks *(Phase 2, pass 1, 2026-12-31; owner, verbatim: "Accept 7, amend records (Recommended)": the seventh hunk is the doc comment of `DiagnosticHandlerPanic` in `./mcp`, fixed in Phase 1, pass 4; no declaration changed.)*; step 5's scope check skips this record's commits by SHA (as 0024 V35); steps 2, 3 and 5
   re-run once at the final candidate. This PLAN does not edit 0029's records.
6. Run G1–G9. Stage by path for the owner's commit.

Exit criterion: the consumer leg caught PS1 and PN1; PX1 caught; the diff shows exactly the ~~six~~ seven hunks *(Phase 2, pass 1, 2026-12-31; owner, verbatim: "Accept 7, amend records (Recommended)": the seventh hunk is the doc comment of `DiagnosticHandlerPanic` in `./mcp`, fixed in Phase 1, pass 4; no declaration changed.)*; `CHANGELOG.md`
read back; G1–G9 exit 0; the 0029 deviation text handed to the owner.

### Plants

| Plant | Row | Broken input (scratch copy) | Expected failure |
| :--- | :--- | :--- | :--- |
| PS1 | ST2 | `stdioTransport` ignores `out` and acquires `os.Stdout` | `TestStdioStreamsRoundTrip`: reply on the swapped `os.Stdout`, none on `out` |
| PS2 | ST3 | The nil check removed | `TestStdioStreamsRejectsInput`: handle returned or panic |
| PS3 | ST4 | The `in == out` check removed | `TestStdioStreamsRejectsInput`: handle returned |
| PS4 | ST6 | An `out` acquisition failure falls back to `os.Stdout` | `TestStdioStreamsClosedFile`: `Connect` succeeds |
| PS5 | ST7 | `out` acquired as owned | `TestStdioStreamsOwnership`: `out` closed after the session |
| PS6 | ST7 | `Close` skips the `O_NONBLOCK` restore | `stdio_streams_unix_test.go`: flag differs from its value before `Connect` |
| PS7 | ST8 | `in` read through the plain `*os.File`, not a native stream | `TestStdioStreamsCloseUnblocksRead`: `hangGuard` `FAIL` |
| PS8 | ST9 | `EPIPE` mapped to a nil error | `TestStdioStreamsWriterError`: session does not end, `hangGuard` `FAIL` |
| PS9 | ST10 | The native stream's mutex removed | ~~`TestStdioStreamsConcurrentFrames` under G10: race report or an unparsable line~~ *(Phase 1, pass 2)* `TestStdioStreamsNativeConcurrentWrites` under `-race -count=50`: interleaved bodies |
| PS11 | ST14 | The Windows mapping to `os.ErrClosed` removed (native Windows) | `TestStdioStreamsCloseError`: the cancelled operation's error; the three ST legs: `Shutdown` returns a transport error |
| PI10 | IH6 | On a 2026-07-28 session a panicking hook fails the triggering request | `TestInitializedHookPanics`: the triggering request is not served |
| PS10 | ST13 | Limits kept by pointer, not copied | `TestStdioStreamsLimits`: a later change to the caller's value takes effect |
| PI1 | IH3 | Hook called from an owned middleware before `next` | `TestInitializedHookOncePerSession`: duplicate and premature legs fire |
| PI2 | IH4 | Hook called in a new goroutine | `TestInitializedHookPrecedesLaterRequests`: a later request's mark precedes the hook's return |
| PI3 | IH5 | Hook called while holding the server's registry lock | `TestInitializedHookBlocks`: the second session is not served, `hangGuard` `FAIL` |
| PI4 | IH6 | The hook's panic recovered and dropped without a diagnostic | `TestInitializedHookPanics`: no `DiagnosticHandlerPanic` event |
| PI5 | IH7 | Hook wired for stream carriers only | `TestInitializedHookOncePerSession`: legacy HTTP leg never fires |
| PI6 | IH9 | Hook receives a nil session | `TestInitializedHookWaitInGoroutine`: nil session `FAIL` |
| PN1 | NT3 | `NotifyToolsChanged` empty | `TestNotifyToolsChangedLegacy`: no notification |
| PN2 | NT3 | Per-session go-sdk `NotifyToolListChanged` only (MADR T-B) | `TestNotifyToolsChangedLegacy` fails; `TestNotifyToolsChangedModern` passes |
| PN3 | NT2 | Re-registers a copy with a changed description | `TestNotifyToolsChangedListUnchanged`: `tools/list` differs |
| PN4 | NT9 | Registry lock not taken | `TestNotifyToolsChangedConcurrent` under G10: race report |
| PN5 | NT6 | Indexes the first go-sdk session without checking for none | `TestNotifyToolsChangedNoSessions`: panic |
| PN6 | NT8 | Iterates sessions itself and stops at the first closed one, which is first | `TestNotifyToolsChangedClosedSession`: the open session gets nothing |
| PX1 | X1 | One extra exported function | Phase 2 step 3 diff: a ~~seventh~~ eighth hunk *(Phase 2, pass 1, 2026-12-31)* |
| PI7 | IH8 | The once-gate removed, so a concurrent first request is dispatched while the hook runs | `TestInitializedHookModernFirstRequest`: a request's handler mark precedes the hook's return mark |
| PI8 | IH8 | The hook called on every modern request | `TestInitializedHookModernFirstRequest`: called twice on one connection |
| PI9 | IH8 | The hook wired into the stateless modern HTTP handler | `TestInitializedHookModernFirstRequest`: the HTTP leg sees a call |
| PN7 | NT7 | Re-registers the first registration without checking for none | `TestNotifyToolsChangedEmptyRegistry`: panic |
| PN8 | NT0 | Signals by adding and removing a reserved dummy tool in go-sdk | `TestNotifyToolsChangedListUnchanged`: the seam records a name outside the registry |
| PI11 | IH3 | *(Phase 1, pass 4)* The early gate ignores the negotiated legacy revision (`legacy := false`) | `TestInitializedHookOncePerSession`: both `legacy-session-modern-meta` legs run the hook before `notifications/initialized` |
| PI12 | IH3 | *(Phase 1, pass 4)* The legacy mark decided from the requested revision (`InitializeParams().ProtocolVersion`), not the negotiated one | `TestInitializedHookOncePerSession`: the `legacy-session-modern-meta-2026-07-28` leg fails, the 2025-11-25 leg passes |

~~NT7's test and plant are added here when the row is ruled; IH8's likewise.~~ *(2026-12-30: added above, PI7–PI9,
PN7 and PN8.)*

### Row-to-test map

| Row | Test | Phase |
| :--- | :--- | :--- |
| ST1, ST2 | `TestStdioStreamsRoundTrip` | 1 |
| ST3, ST4 | `TestStdioStreamsRejectsInput` | 1 |
| ST6 | `TestStdioStreamsClosedFile` | 1 |
| ST7 | `TestStdioStreamsOwnership`; the unix flag test in `stdio_streams_unix_test.go` | 1 |
| ST8 | `TestStdioStreamsCloseUnblocksRead` | 1 |
| ST9 | `TestStdioStreamsWriterError` | 1 |
| ST10 | `TestStdioStreamsConcurrentFrames`, `TestStdioStreamsNativeConcurrentWrites` (G10, with `./internal/transporthandle`) | 1 |
| ST14 | `TestStdioStreamsCloseError`; the three ST legs that assert `Shutdown` returns nil | 1 |
| ST12 | Windows leg of the ST tests (0029 Phase 5 `make preflight`) | 1, then 0029 Phase 5 |
| ST13 | `TestStdioStreamsLimits` | 1 |
| IH1, IH3, IH7 | `TestInitializedHookOncePerSession` | 1 |
| IH2 | existing suite (G1, G3) | 1 |
| IH4 | `TestInitializedHookPrecedesLaterRequests` | 1 |
| IH5 | `TestInitializedHookBlocks` | 1 |
| IH6 | `TestInitializedHookPanics` | 1 |
| IH8 | `TestInitializedHookModernFirstRequest` (G10) | 1 |
| IH9 | `TestInitializedHookWaitInGoroutine` | 1 |
| NT0, NT2 | `TestNotifyToolsChangedListUnchanged` (with the re-registered-name seam) | 1 |
| NT1, NT3, NT10 | `TestNotifyToolsChangedLegacy` | 1 |
| NT4 | `TestNotifyToolsChangedModern` | 1 |
| NT6 | `TestNotifyToolsChangedNoSessions` | 1 |
| NT7 | `TestNotifyToolsChangedEmptyRegistry` | 1 |
| NT8 | `TestNotifyToolsChangedClosedSession` | 1 |
| NT9 | `TestNotifyToolsChangedConcurrent` (G10) | 1 |
| X1 | Phase 2 step 3 diff | 2 |
| X6 | `TestConsumerMagicToolsSessionHooks` | 2 |
| X7 | Phase 2 steps 3 and 5: the ~~six-hunk~~ seven-hunk diff at the final candidate and the 0029 deviation text handed to the owner | 2 |

## Verification

* Phase 1: G1–G10 exit 0; ~~22~~ ~~27~~ 31 plants caught *(2026-12-30: PI7–PI9, PN7 and PN8 added; pass 2: PI10
  and PS11, PS11 on native Windows; pass 4: PI11 and PI12)*; every red step's `FAIL` lines recorded.
* Phase 2: the consumer leg red on PS1 and PN1, then green; PX1 caught; the diff has exactly ~~six~~ seven hunks *(Phase 2, pass 1, 2026-12-31; owner, verbatim: "Accept 7, amend records (Recommended)": the seventh hunk is the doc comment of `DiagnosticHandlerPanic` in `./mcp`, fixed in Phase 1, pass 4; no declaration changed.)*; G1–G9 exit 0.
* At 0029's candidate C: 0029 Phase 5's three-leg `make preflight` (macOS, native Linux, native Windows) and Linux
  repeat-race include this record's tests (MADR X5).

## Rollout

`v0.3.0` carries this record (MADR X2) through 0029 Phase 5's tag and push, each on the owner's word. magictools S4
then adopts `v0.3.0` in its own change: `transport.StdioStreams(realStdin, realStdout, limits)`, its
`InitializedHandler` body moved to `ServerOptions.Initialized` with the boot started in a goroutine (MADR IH5), and its
dummy tool replaced by `NotifyToolsChanged` (~~if NT0 stands~~ *2026-12-30: NT0 ruled (a), it stands*).

## Rollback

Before the tag: revert this record's commits (Phase 1, Phase 2) on `main` by the owner's word, and re-run 0029 Phase 4
steps 2, 3 and 5 without them. After the tag: the names stay (no exported removal in a patch); a defect is fixed
forward in `v0.3.1` under an amendment of this record.

## Completion Criteria

* Every decided row of the MADR has a passing test that was seen to fail on its plant.
* Phases 1 and 2 are committed by the owner; 0029's PLAN carries the dated deviation of X7.
* `v0.3.0` is tagged at a candidate that contains both commits, with 0029 Phase 5's gates green.
* This PLAN's status is `complete` and its `docs/README.md` row says so.

## Execution Record

~~Not started.~~

**Record pass 2, 2026-12-30 (not a phase).** The MADR's open rows were ruled (verbatim in its record pass 2) and the
MADR is `accepted`. Applied here: Prerequisites; Phase 0 steps 2 and 3; Phase 1 steps 4, 6 and 8; plants PI7–PI9,
PN7 and PN8; the Row-to-test map (IH8, NT0, NT7, X7); Verification's plant count; Rollout. This PLAN stays `proposed`
until the owner approves it.

**Approval, 2026-12-30.** The owner approved this PLAN and its build, verbatim: "Approve, build now (Recommended)".
Status `in-progress`. The coordinator's brief for the build commits each phase with `git commit --no-edit` behind
the records and markdownlint gates; nothing is pushed or tagged.

**Phase 0, 2026-12-30 (`main` at `217d520`).**

1. Re-ground. Every site in the Grounding Reference and the MADR's grounding tables re-read at `217d520` and go-sdk
   `v1.9.1`: no drift. `git log 987f967..217d520` touches only `CHANGELOG.md` (`4efb643`) and this pair (`217d520`);
   none of the cited source lines moved. Checked line by line: `transport/transport.go:20-39`, `:81-89`;
   `internal/transporthandle/stdio.go:11-70` (`:22`, `:26`); `stdio_unix.go:29-65`, `:67-121`, `:126-142` (`:40`,
   `:58`, `:68-69`, `:132-139`); `stdio_windows.go:35-53`, `:55-57`, `:100-131`; `io.go:36-60`;
   `mcp/server.go:33-79`, `:169-180`, `:195-216`; `mcp/tools.go:201-226`, `:229-261`; `mcp/dispatch.go:101-110`,
   `:261-295`; go-sdk `mcp/server.go:380-385`, `:764`, `:771-790`, `:792-828`, `:1601-1629`, `:1653-1675`,
   `:2246-2254`, `:2265-2274`, `:2291-2296`; go-sdk `mcp/shared.go:638-695` (`validateRequestMeta`: a notification
   never selects the new protocol). No row's premise changed.
2. Open rows: none. IH8, NT0, NT7 and X7 are ruled in the MADR's record pass 2.
3. 0029 Phase 4: pass 1 committed as `4efb643` (after-fix medians, API diff, `CHANGELOG.md` `[Unreleased]`); X7 (a)
   holds, so this PLAN's Phase 1 lands after it. The `CHANGELOG.md` section is `[Unreleased]` ("These entries ship as
   `v0.3.0`"), not `[0.3.0]`; Phase 2 step 4 edits that section, which is the one the PLAN means.
4. `make check-records markdownlint`: exit 0.

Exit criterion met: no drift, no open row, order with 0029 recorded.

**Host runs, 2026-12-30 (owner's standing rule).** Verbatim: "We do too many full host runs. We need to do a full
host run per phase before a push, not at every pass. A phase can take many passes to clear review that is when we
need to run full host runs not every pass." For this PLAN a pass gates on this macOS machine only: pre-add,
`make test`, the G10 repeat-race, the plants, records and markdownlint, G5 and the tidy check. The native Linux and
native Windows runs happen once, in 0029 Phase 5's pre-push run, which covers this record. Phase 1 pass 1's Linux
repeat-race was cancelled unfinished under this rule; its Windows run had already finished (below).

**Phase 1 pass 1, 2026-12-30: built in a scratch clone, stopped before the commit.** The three APIs, their 22
top-level tests and the inventory entries are built in a scratch clone of `2d91d05`; nothing is in the tree. Red:
every test printed `FAIL` against the stubs except those a stub satisfies by construction (`RejectsInput`,
`Limits/invalid`, `NoSessions`, `EmptyRegistry`, `Concurrent`), which their plants prove. Green on this macOS
machine; `go vet` clean for darwin and windows. Plants: 26 of 27 caught. Four decisions are open, put to the owner
in one prompt; Phase 1 does not commit until they are ruled and recorded here:

* D1. PS9 survives: every write reaches the native stream through go-sdk's write semaphore and `frameWriter`'s gate,
  so `TestStdioStreamsConcurrentFrames` cannot see the inner mutex go (`-race -count=20` passes with it removed). A
  direct concurrent-write test on one native stream catches it on every run (tried in scratch).
* D2. Scope: IH8's per-connection gate state is two fields on `serverConnection` in `mcp/subscriptions.go`, a file
  this PLAN's Phase 1 Scope does not list.
* D3. Native Windows: `Shutdown` after closing a pending read returns "transport error: connection terminated"
  (three ST legs assert nil). The Windows native stream returns the cancelled `ReadFile` error where unix returns
  `os.ErrClosed`; pre-existing for `transport.Stdio`, inherited by `StdioStreams`. No row decides `Shutdown`'s
  error.
* D4. IH6 on a 2026-07-28 stream: the triggering request is a call, not a notification. Built: the panic is
  recovered with a `DiagnosticHandlerPanic` event and the request is still served.

Findings that need no ruling: a stream ends the connection on `notifications/initialized` before `initialize` (the
era policy), so IH3's premature leg asserts that the connection ends and the hook does not run; `tools/list` returns
an object's members in varying order between calls with or without this record, so
`TestNotifyToolsChangedListUnchanged` compares canonically (follow-up candidate).

**Phase 1, pass 2 (2026-12-30): the four decisions ruled and built; ~~Phase 1 committed~~ stopped before the commit
on one lint finding (pass 3).** The owner, verbatim:

* D1: "Add the direct test (Recommended)". D2: "Add the file to scope (Recommended)".
* D3: "Map to os.ErrClosed on Windows (Recommended)" (MADR row ST14).
* D4: "Log it, still serve the request (Recommended)" (MADR row IH6; built that way in pass 1).

Built. `TestStdioStreamsNativeConcurrentWrites` writes three 1 MiB bodies at once through one native stream.
`TestStdioStreamsCloseError` closes a stream with a read, then a write, pending and requires `os.ErrClosed` on
every OS; the Windows native stream maps a transfer's failure after `Close` began to `os.ErrClosed`. Every caller
and test in the repository was searched for the old Windows result ("connection terminated" and the
native stream's errors): none matched it on a stdio path (the one assertion of that text is the HTTP `DELETE`
bound's, `mcp/close_bound_test.go`). `ST14` in the test text means row ST14.

Red first, native Windows without the mapping (plant PS11): `TestStdioStreamsCloseError/read` and `/write` failed
with "The I/O operation has been aborted because of either a thread exit or an application request.", and
`TestStdioStreamsRoundTrip`, `TestStdioStreamsOwnership` and `TestStdioStreamsCloseUnblocksRead` failed with
"mcp: transport error: connection terminated". With the mapping: all pass (the four tests, one run, native
Windows; the only other-host run of this pass, per the owner's host-run rule).

Plants: 28 of 28 caught on this macOS machine (PS1–PS10, PI1–PI10, PN1–PN8), and the Windows plant PS11 caught on
native Windows. The logs are in the pass's scratch build directory, outside the repository:

* 26 plants without `-race`: `plants-p2-norace.txt` (one log each under `plants-p2/`).
* PS9 and PN4 under `-race`: `gates-p1/raceplants.log`, `gates-p1/plants-race/PS9.log` (the direct test failed in all
  50 of 50 runs) and `gates-p1/plants-race/PN4.log`. PI10 is new in this pass.
* PS11 (the Windows mapping removed): `p2-win-red.log` (red), `p2-win-green.log` (with the mapping).

Follow-up, not ruled: the doc comment of `DiagnosticHandlerPanic` (`mcp/diagnostics.go`) says the client received
`-32603`, which is not so for a panicking `Initialized` hook. *(Fixed in Phase 1, pass 4.)*

**Phase 1, pass 3 (2026-12-30): the lint finding fixed; ~~Phase 1 committed~~ stopped before the commit on the delta
review (pass 4).** The owner, verbatim: "Pass 3: fix, then
Phase 2 (Recommended)". Pass 2 stopped because `make test` and pre-add failed on errcheck in
`mcp/initialized_hook_test.go`: `TestInitializedHookWaitInGoroutine` received the hook goroutine's `Wait` error and
dropped it. The test now fails when `Wait` returns an error. Seen to fail on a copy whose goroutine reports
`context.Canceled` (`gates-p1c/plant-ih9.log`). Gates on this macOS machine: `make test`, pre-add, records and
markdownlint (logs under `gates-p1c/`).

**Phase 1, pass 4 (2026-12-30): the early hook gate decided from the negotiated revision; stopped before the commit
for a delta review.** The delta review of pass 3 found that IH8's early gate (`modernCall` in `mcp/server.go`) chose
from a request's own `_meta` revision, so on a 2025-11-25 stream session a call declaring 2026-07-28 before
`notifications/initialized` ran the hook (contradicting IH3 and the doc comment). The owner, verbatim: "Pass 4: gate
on session version (Recommended)". Built:

1. The gate records, from `initialize`'s result, that a stream connection negotiated 2025-11-25 or earlier (one field
   on `serverConnection`), and never calls the hook early for such a connection. The negotiated revision is the
   result's: go-sdk negotiates an `initialize` that requests 2026-07-28 down to 2025-11-25 while `InitializeParams()`
   keeps the requested one, so a check on `InitializeParams()` would still let that session through (plant PI12).
   go-sdk handles `initialize` before reading the connection's next message, so the mark precedes every later request.
   MADR row IH3 carries the dated note.
2. Red first: `TestInitializedHookOncePerSession` gained two `legacy-session-modern-meta` legs (`initialize`
   requesting 2025-11-25, and requesting 2026-07-28). Before the fix both printed "FAIL IH3 a call with a 2026-07-28
   _meta on a 2025-11-25 session ran the hook before notifications/initialized: [hook tool]"; after it, all six
   `TestInitializedHook*` tests pass (`gates-p1d/red.log`, `gates-p1d/green.log`).
3. `reflect.ValueOf(params).IsNil()`: every params type go-sdk `v1.9.1` decodes is a pointer (each `isParams` has a
   pointer receiver), but `Params` is also satisfied by a value struct that embeds `*sdk.ParamsBase`; a scratch probe
   showed `IsNil` panics on it ("call of reflect.Value.IsNil on struct Value"). The check now tests
   `Kind() == reflect.Pointer` first. No wire path delivers such a value to the gate (it sits outside every owned
   middleware), so no test was added.
4. The `DiagnosticHandlerPanic` doc comment now also covers a panicking `Initialized` hook (no reply for it; the
   triggering request, if any, is still served).

Plants: PI11 (the legacy mark ignored) and PI12 (the mark decided from the requested revision) caught; the 28
earlier macOS plants re-run and caught, 26 on this macOS machine and PS9 and PN4 under `-race` on a Linux fleet host.
G10 (`-race -count=50`, `GOMAXPROCS=2`, the hook, stream and notify tests) re-run after passes 3 and 4: exit 0 on a
native Windows fleet host. Gates on this macOS machine: `make test` (3380 runtime and 639 generator tests), pre-add,
records and markdownlint, each exit 0. Logs under `gates-p1d/` in the pass's scratch build directory.

Finding, not ruled (from pass 1, outside this pass): `make test` and pre-add on a native Windows fleet host exit 2
with "TestStdioStreamsOutputFlagRestored: missing required passing test". `tools/test-inventory.json` requires that
`darwin || linux` test on every OS, and the inventory has no platform field; the existing Windows-only
`TestClientCloseBoundedOnCommandPipeWindows` is kept out of it. 0029 Phase 5's native Windows `make preflight` would
fail the same way. That host also lacks the pinned linter, which fails pre-add and `TestRepairA11ActualProduct` there.

**Phase 1, pass 5 (2026-12-31): the test inventory takes a per-OS `platforms` list.** The pass 4 delta review
approved pass 4 and confirmed its open finding. The owner, verbatim: "Add a platforms field (Recommended)" (MADR
row X8). Built:

1. Red first: `TestRepairA02GateAccounting.test_required_case_platforms` failed on the unchanged checker for the
   Windows case (the `darwin`/`linux` entry was still required) and for all five malformed values, which were
   accepted (`gates-p1e/red.log`). The native Windows red of `make test` is pass 4's exit 2, above.
2. `required_inventory` requires an entry with `platforms` only on the named OSes, read from `platform.system()`,
   and refuses an empty, unknown or non-list value on every OS. `TestStdioStreamsOutputFlagRestored` carries
   `["darwin", "linux"]`. The inventory is edited by hand; no generator or schema reads its entries.

Follow-up, not ruled: the Windows-only `TestClientCloseBoundedOnCommandPipeWindows` (0029 R24) is still outside
the inventory; it can now be listed with `["windows"]`. It is 0029's test, not this record's.

Gates: on this macOS machine `make test`, pre-add, records and markdownlint exit 0. On a native Windows fleet
host `make test` and pre-add exit 2: "missing required passing test" is gone and the runtime module passes (3380
tests), but `TestRepairA11ActualProduct` (generator) fails because that host has no Revive v1.17.1. ~~The exit 0 on
native Windows that this pass was to show is **not** met.~~ Logs under `gates-p1e/`.

*2026-12-31:* Revive v1.17.1 (built with go1.27.5, the version pinned in `tools/documentation-lint.json`) was then
installed on that Windows host's Go bin directory, which the gate's PATH fallback reads. Rerun on the same host:
`make test` exit 0 and `make pre-add-check` exit 0. The exit 0 on native Windows is met. Logs under `gates-p1f/`.

**Phase 2, pass 1 (2026-12-31): built in a scratch clone of `db5e025`; ~~stopped before the commit on one open
decision (the API diff has seven hunks, not six)~~ the seven-hunk diff ruled; staged for review.** Phase 2 was drafted against `d4a6061`, before Phase 1's last
passes. Its four files (`internal/contracttest/consumers/magictools_test.go`, `docs/architecture.md`,
`docs/guides/migrate-from-mcplib.md`, `tools/test-inventory.json`) were ported onto `db5e025` by applying the draft's
diff: every hunk applied cleanly, the inventory's at an offset of four lines. Re-ground at `db5e025`:
`func StdioStreams(in, out *os.File, limits *Limits) (Handle, error)` (`transport/transport.go:68`),
`ServerOptions.Initialized func(context.Context, *ServerSession)` (`mcp/server.go:108`),
`func (s *Server) NotifyToolsChanged()` (`mcp/tools.go:278`) and the acquisition of `out` in `stdioTransport.Connect`
(`internal/transporthandle/stdio.go:38`) are as the draft used them; 0029 Phase 4 steps 2, 3 and 5 read as at its
pass 1. No premise changed.

1. `TestConsumerMagicToolsSessionHooks` (MADR X6): a server over `StdioStreams` with the `os.Stdout` variable moved to
   a pipe, an `Initialized` hook that starts the boot once through a `sync.Once`, and `NotifyToolsChanged` as the
   boot's last step, read by a legacy client. Green 10 of 10 (`-count=10`). Red on scratch copies: plant PS1 failed it
   with "FAIL X6 a frame went to the moved os.Stdout" (the `initialize` reply arrived on the moved pipe); plant PN1
   failed it with "FAIL X6 notifications/tools/list_changed never arrived" (at the test's deadline). The test joins
   `tools/test-inventory.json`.
2. Docs: `docs/architecture.md` (the three names) and `docs/guides/migrate-from-mcplib.md` (three rows).
3. API diff, `v0.2.1` against the candidate, `go doc -all` of the four exported packages: **seven hunks**. Six are
   those step 3 names: 0029's `ClientOptions.ListenFailed`, `type ListenFailure` and `ClientSession.Close`'s doc,
   and this record's `func StdioStreams` (`./transport`), `ServerOptions.Initialized` and
   `func (s *Server) NotifyToolsChanged()` (`./mcp`). The seventh, in `./mcp`, is the doc comment of the constant
   `DiagnosticHandlerPanic`, changed in Phase 1, pass 4 by the owner's ruling (its text now covers a panicking
   `Initialized` hook; no declaration changed). The draft's run gave six because it predates pass 4. MADR rows X1 and
   X7, step 3, this phase's exit criterion and the 0029 hand-off text below all say six. Plant PX1 (one extra exported
   function) showed an eighth hunk, printing `func ZZPlant()`. ~~**Open, for the owner:** whether the expected diff is
   amended to seven hunks (the seventh a doc-comment change of an existing constant), with MADR X1 and X7 amended to
   match.~~ Ruled 2026-12-31, owner, verbatim: "Accept 7, amend records (Recommended)". MADR X1, X7 and Confirmation, and this
   PLAN's step 3, step 5, the plants table, the Row-to-test map, the exit criterion and Verification now say seven.
4. `CHANGELOG.md`: unchanged by this pass. Its `[Unreleased]` section (the one Phase 0 found step 4 means) already
   carries this record's entries from Phase 1, pass 2: the MADR link, the count of five added declarations naming them,
   three `### Added` entries with their row IDs, and the Windows `Stdio` entry under `### Changed`. Read back in full.
5. The text 0029's PLAN needs, for the owner; this PLAN does not edit 0029's records. ~~Its hunk count stands only if
   the owner accepts the seventh hunk (step 3):~~ It stands: the owner ruled "Accept 7, amend records (Recommended)":

   > **Deviation (<date>): record 0036 ships inside `v0.3.0`** (0036 MADR X2, X7; owner: "New record, inside v0.3.0
   > (Recommended)", "Let Phase 4 finish, then rerun (Recommended)"). At the final candidate C, Phase 4 steps 2, 3 and
   > 5 re-run once. Step 2 expects seven hunks, not three: 0036 adds `func StdioStreams` in `./transport`, and
   > `ServerOptions.Initialized` and `func (s *Server) NotifyToolsChanged()` in `./mcp`, and changes the doc comment of
   > `DiagnosticHandlerPanic` in `./mcp`. Step 3 keeps 0036's `CHANGELOG.md` entries (its three `### Added` entries, the
   > Windows `Stdio` entry under `### Changed`, and the count of five added declarations). Step 5's scope check skips
   > 0036's commits by SHA, as 0024 V35 did: `217d520`, `2d91d05`, `d4a6061`, `db5e025` and 0036's Phase 2 commit.

Gates on this macOS machine (the owner's host-run rule): `make test` exit 0 (3381 runtime tests, one more than
Phase 1's, and 639 generator tests), `make pre-add-check` exit 0, `make check-records` exit 0 and
`make markdownlint` exit 0. The native Linux and native Windows runs happen once, in 0029 Phase 5's pre-push run.
Logs under `gates-p2/` in the pass's scratch build directory. Not committed: a code review comes next.
