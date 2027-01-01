---
status: implemented
date: 2026-12-31
associated-madr: "0029-MADR-fix-stream-large-frame-throughput-and-bounded-session-close.md"
---

# Implement: fix stream large-frame throughput, bounded session close, and test deadline margin

Associated MADR: [0029-MADR-fix-stream-large-frame-throughput-and-bounded-session-close.md](0029-MADR-fix-stream-large-frame-throughput-and-bounded-session-close.md)

**Amended 2026-12-27 (record pass 5, owner rulings on the delta review against go-sdk `v1.9.1`; MADR R45, R50, R52,
R53, R55, R56).** (1) The go-sdk `v1.9.1` bump (`0032-MADR-move-the-go-sdk-pin-to-1-9-1.md`) ships first, alone, as
`v0.3.0`, so this PLAN's release is ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0` and the second PLAN's is ~~`v0.2.3`~~ ~~`v0.3.2`~~ `v0.3.1`; every
release mention in the steps, tables, Rollout, Rollback and Completion Criteria below is struck and followed by the
new number, and the Execution Record keeps its original words. (2) Phase 3 pass 2 rebases onto the 0032 commit and
re-grounds on `v1.9.1` (go-sdk issue #1370 is on the list). After the bump `Request.GetID` exists, but R53 stands:
the transport is the only source of ledger entries. (3) Phase 3 step 5 gains R55's cancel handling, step 8 its legs
and `TestServerShutdownAfterCancelledCall`, and the plants gain PL49–PL52; `TestReplyKeyMatchesWireID` computes each
expected key with the pinned decoder and PL45 keeps the forms `1.0`, `1e0`, `1.5`, `-0`.

**Ruling 2026-12-27 (owner, verbatim: "include completing P 3-5, then ship it v0.3.0"; MADR R45).** `v0.3.0` ships after
this PLAN's Phases 3–5 complete, so the tag carries 0029 Phase 2 (already on `main`), the go-sdk `v1.9.1` bump
(`0032-MADR-move-the-go-sdk-pin-to-1-9-1.md`) and Phases 3–5. The tag waits for Phase 5's gates. This PLAN's release
moves from ~~`v0.3.1`~~ to `v0.3.0`, and the second PLAN's from ~~`v0.3.2`~~ to `v0.3.1`. Paragraph (1)'s "alone" is
superseded for the release contents only; 0032's own record is not edited by this note.

## Goal

Implement parts 1–3 of Option F as ruled in
[0029-MADR-fix-stream-large-frame-throughput-and-bounded-session-close.md](0029-MADR-fix-stream-large-frame-throughput-and-bounded-session-close.md)
(rows R1–R5 ruled 2026-12-26; R21–R25 and R30 ruled later that day; R31 decided in record pass 2; the missing-case
review's rulings, recorded in record pass 3, amend R2, R4, R13, R17, R24, R25 and R31 and add R47 and R48). Part 4
(rows R32–R46) belongs to
[0029-PLAN-optimise-owned-validation-passes.md](0029-PLAN-optimise-owned-validation-passes.md), which lands after this
PLAN (see PLAN ordering).

1. Replace the byte-by-byte loops in `frameReader.line` and `frameWriter.write` with bulk slice scans, scale
   `frameReader`'s `bufio.Reader` buffer size with the active frame/event limit (`R4` option b: `clamp(limit / 16,
   4 KiB, 4 MiB)`, capped by `len(frame)` for in-memory outbound SSE checks), and eliminate the duplicate outbound
   `overValueCap` scan on stream frames (`R8`). R21 (b) keeps this part; its claim is what the Phase 1 and Phase 4
   benchmarks measure.
2. Bound the drain of `ClientSession.Close()` internally at `shutdownLimit` (5 s, `R2` option a as amended — no
   exported symbol added), aborting the underlying carrier when the drain expires so blocked `io.Pipe` and OS-pipe
   writes cannot deadlock `jsonrpc2.Connection.Close()` (R14, R24), and waiting for the carrier's own close once it
   has started (R2, R13); stop the owned server passes at the first pass boundary after cancellation (R23); and make
   `ServerSession.Shutdown`'s 5 s grace window (`R3` option a) deliver replies by waiting on the reply ledger's
   pending entries before `c.sdk.Close()` (R30, R31, R47, R48); *amended 2026-12-27 (record pass 4):* the guarded
   transport begins those entries from the calls it reads, keyed by go-sdk's own reading of the ID (R49–R53).
3. Widen `consumerDeadline(t)`'s margin from 5 s to 15 s and fail at once with a `FAIL` line when 15 s or less
   remain (`R17`, `R25`), cap `TestLargeResultsFollowFrame`'s concurrency by `min(largeResultsParallel, max(1,
   runtime.GOMAXPROCS(0)))` (`R18`), commit a stream large-frame benchmark with before/after medians (`R5` option a),
   qualify `TestLargeResultsFollowFrame` under `-race` with `GOMAXPROCS=2` at the gate's `-timeout=1140s` on native
   Linux, macOS and native Windows (R22), release ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0` ~~as a patch with no exported API change~~ (amended 2026-12-30, Phase 3, pass 8: see Phase 4 step 2), and close issue
   #2.

Every decided row maps to a named test or gate and a plant in the Row-to-test map. R20's bridge restructuring, R41 and
R42 are out of scope. The MADR passed its missing-case record review and is `accepted` (2026-12-26); no phase starts
until the owner approves this PLAN.

## PLAN ordering

This PLAN lands first and ships ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0`; the second PLAN ships ~~`v0.2.3`~~ ~~`v0.3.2`~~ `v0.3.1` after it. Reasons:

* This PLAN changes issue #2's outcome (the harness collision, the bounded closes, the cancelled pipeline, replies in
  the grace window, the qualification); the second PLAN changes only how long the 20 MiB call takes, by about a tenth.
* R23 adds cancellation checks at the owned pass boundaries that part 4 must keep (R43). With R23 in place first, the
  second PLAN's equivalence and cancellation tests run against the final boundaries, and its benchmark baseline
  includes R23's checks.
* Two releases keep the rollback units apart: a defect in the regenerated codecs does not hold back or pull back the
  lifecycle fixes, and consumers can adopt `ClientSession.Close()`'s behaviour change (R2) on its own.
* The second PLAN's end-to-end measurement reuses this PLAN's `BenchmarkStreamLargeImageCall` (Phase 1).

The two PLANs never run heavy work at the same time on one host; the second starts its Phase 1 only after this PLAN's
Phase 5 has published ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0`.

## Scope

In, by phase:

* Phase 1 (baseline benchmarks): `internal/transporthandle/stream_bench_test.go` (new),
  `mcp/stream_large_bench_test.go` (new). Benchmarks are not top-level tests, so `tools/test-inventory.json` does not
  change in this phase.
* Phase 2 (stream framing bulk I/O, scaled buffer, single outbound value-cap check; kept by R21 (b)):
  `internal/transporthandle/stream.go`, `internal/transporthandle/policy.go`, `internal/transporthandle/era.go`,
  `internal/transporthandle/http_server.go` (the `:389` reader-size cap only; the outbound SSE pair at `:386` stays,
  MADR R8), `internal/transporthandle/stream_bulk_test.go` (new), `tools/test-inventory.json`, and (added 2026-12-27,
  Phase 1 pass 2) `internal/transporthandle/stream_bench_test.go`, which calls `newFrameReader` at ~~`:43`~~ `:51`
  (corrected 2026-12-27, Phase 2 pass 1: `:43` is `newStreamBenchPair`'s signature) and so changes with it if Phase 2
  changes that signature. Added 2026-12-27 (Phase 2 pass 1, Phase 1 delta-review minor): `mcp/stream_large_bench_test.go`,
  whose `streamLargePair` called `b.Fatal` before registering its cleanup, so a failed `transport.IO` or
  `client.Connect` left the server session and the pipes open. Added 2026-12-27 (Phase 2 pass 2, code review Minor):
  `internal/transporthandle/era_http.go` (`:99`) and `http_server.go:158`, the two outside callers of `limits.raw`,
  which now pass the named `capScan` value `scanValueCap`.
* Phase 3 (bounded `ClientSession.Close()`, cancelled pipeline, replies in the grace window, test-harness margin,
  concurrency cap, lifecycle regression tests): `mcp/client.go`; `mcp/tools.go`, `mcp/middleware.go`,
  `mcp/dispatch.go` (R23's three boundaries); `mcp/subscriptions.go` (R30's wait, R47's entries); the reply ledger of
  R31, R47 and R48 in `internal/transporthandle` (a new `internal/transporthandle/replies.go`; the ledger field and the
  close-started mark of R2 on `Failure` in `failure.go`; the stream mark in `frameWriter.write` and the close-started
  mark in `frameReader.Close` in `stream.go`; the JSON mark in `responseGuard.finish`, the SSE mark in
  `responseGuard.write` and the exchange index in `http_server.go`; the close-started mark on the DELETE path in
  `http_client.go`); `mcp/consumer_server_test.go` (package `mcp_test`, with `TestConsumerDeadlineMargin`),
  `mcp/message_bound_live_test.go`, `mcp/close_bound_test.go` (new, package `mcp` as `connect_close_test.go` is, so
  it sets the nil-outside-tests hooks directly; with the R24 and R13 helper children), `mcp/close_bound_windows_test.go`
  (new, `//go:build windows`), `mcp/pipeline_cancel_test.go` (new), `internal/transporthandle/replies_test.go` (new),
  `tools/test-inventory.json`. *Amended 2026-12-27 (record pass 4, R49–R53):* added `mcp/server.go` (`Server.Connect`
  marks the handle's `Failure` as a server carrier before `s.sdk.Connect`); `stream.go` also begins entries in
  `frameReader.frame()`; `http_server.go` also begins entries in `guardedServer.serve` and indexes live exchanges by
  session ID only; `replies.go` also holds the go-sdk key function (R50) and the shutdown wait; `mcp/subscriptions.go`
  loses pass 1's entry set and begin (`replies`, `beginReplyLocked`) and calls the transport's wait. The
  `GetID` branch in `beginOperation` stays for `op.expected` only (R53). `mcp/close_bound_windows_test.go`'s test is
  not added to `tools/test-inventory.json` (R24 as amended).
* Phase 4 (after-fix benchmarks, API stability check, `CHANGELOG.md`, release prep): `CHANGELOG.md` (~~`[0.2.2]`~~ ~~`[0.3.1]`~~ `[0.3.0]`). *(2026-12-30: `[0.3.1]` was a stale typo; the release is `v0.3.0`.)*
* Phase 5 (three-OS preflight, Linux repeat-race, owner's annotated ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0` tag, push, proxy check, issue #2 close):
  records only.
* Every phase: this pair's statuses and Execution Record, and their rows in `docs/README.md`.

Out: any exported Go symbol (`R2` option a, `R5` option a); `go.mod` and `go.sum` of both modules; generated protocol
files (`protocol/codecs.go`, `protocol/owned.go`, `cmd/mcpgen/`), `codec/` and every part 4 change (R32–R46: the
second PLAN's scope); restructuring the `sdkbridge` conversions (R20); `modelcontextprotocol/go-sdk`;
`.github/workflows/verify.yml`, `tools/cicd-profile.json` and `scripts/gate_common.py` (R22 uses the declared bound);
`TestLargeResultsFollowFrame`
matrix coverage or assertions (all 26 cases stay intact); downstream `go.mod` bumps (each consumer's own change).

## Grounding Reference

Re-verify every line at HEAD in Phase 0 before the first edit. Drift that preserves meaning is recorded with updated
line numbers; drift that contradicts a cited fact is a deviation and stops. All at
`e069dea4c575f2be53cbf086d571478aa2193631`, re-grounded 2026-12-26:

* `internal/transporthandle/stream.go:60-62` (`newFrameReader`, `bufio.NewReaderSize(source, 4096)`), `:64-67`
  (`frameReader.Close`), `:69-101` (`frameReader.line`, byte-by-byte `ReadByte()` + `append`; SSE `\r` peek `:87-98`),
  `:103-161` (`frameReader.frame`, NDJSON at `:104-115`, SSE at `:116-160`), `:163-230` (`frameReader.Read`;
  `ErrInterrupted` wrap at `:214-216`), `:267-281` (`frameWriter.Write`), `:331-391` (`frameWriter.write`, byte loop
  `:339-347`, `raw.strip` `:351`, `overValueCap(frame)` `:357`, oversize reset `:365`, `w.limits.check(frame, w.era,
  true)` `:371`, `bytes.Clone` + one `w.source.Write` `:380-381`).
* `internal/transporthandle/policy.go:50-75` (`resolveLimits`, defaults 4 MiB frame and event, ceilings 16/8 MiB,
  hard caps 64/16 MiB), `:77` (`maxJSONValues = 2_097_152`), `:79-89` (`limits.raw`: `overValueCap(body)` `:80`,
  `codec.DefaultBounds()` `:83`, `codec.ValidateRaw(body, bounds)` `:85`), `:94-114` (`overValueCap`).
* `internal/transporthandle/era.go:207-231` (`limits.check`: `l.raw(body)` `:208`, `json.Unmarshal` into the envelope
  `:212`).
* `internal/transporthandle/http_server.go:367-405` (`responseGuard.write`: bulk `append` `:378`, outbound SSE
  `overValueCap` `:386`, per-event `newFrameReader` over `bytes.NewReader(frame)` `:389-391`).
* `newFrameReader` call sites: `internal/transporthandle/io.go:50`, `stdio.go:33`, `command.go:74`,
  `http_client.go:393`, `legacy_get.go:121`, `http_server.go:389`; `sdk.IOTransport` wiring `io.go:48-56`,
  `stdio.go:35-39`, `command.go:76`.
* `internal/transporthandle/failure.go:57-76` (`record` closes the attached carrier), `:87-100` (`Finish`), `:119-123`
  (`BeginShutdown`).
* `mcp/client.go:252-253` (`ClientSession` construction in `ConnectWithOptions`), `:287-292` (`ClientSession` struct),
  `:353-368` (`ClientSession.Close`, nil guard `:356-358`, `BeginShutdown` `:361-363`, unbounded `s.sdk.Close()`
  `:364`).
* `mcp/subscriptions.go:19` (`shutdownLimit = 5 * time.Second`), `:28-41` (`serverConnection`, `closeOnce` / `closed` /
  `closeErr`), `:392-415` (`ServerSession.Shutdown`; incomplete error `:413`), `:417-483` (`serverConnection.shutdown`,
  `context.AfterFunc` `:465-472`, `c.sdk.Close()` `:476`).
* `mcp/session.go:104-109` (`ServerSession.Close` -> `Shutdown(context.Background())`).
* `mcp/dispatch.go:163-199` (owned chain: `finalResultCheck` `:168`, `ErrCancelled` on `ctx.Err()` `:194-195`);
  `mcp/tools.go:148`, `:341` (`ownedToolResult`); `mcp/client.go:509` (`convertClientResult`).
* R23's boundaries: `mcp/tools.go:129-152` (handler call `:129`, the only context check today on a handler error
  `:131-132`, `ownedToolResult` `:148`); `mcp/middleware.go:66-107` (`outputValidation`, `next` at `:69`);
  `mcp/dispatch.go:135-171` (`beginOperation` `:135`, `defer operation.finish()` `:139`, `snapshot.wrap` `:163`,
  `finalResultCheck` `:167-170`), `:191-192` (a `*TypedError` keeps its kind on the wire).
* R30/R31: `mcp/subscriptions.go:169` (request-ID key), `:175-183` (operations refused once `c.closing`), `:186-197`
  (`finish` signals `c.changed`), `:423-461` (listen loop), `:464-483` (`AfterFunc`, `BeginShutdown`, `c.sdk.Close()`);
  go-sdk `internal/jsonrpc2/conn.go:694-746` (`processResult`: `NewResponse` `:709`, write `:718`), `:750-761`
  (`write` refuses once shutting down); `internal/transporthandle/era.go:207-231` (envelope decode `:212`, where a
  stream reply's ID is known); `internal/transporthandle/http_server.go:367-405` (`responseGuard.write`).
* R24: `internal/transporthandle/command.go:61-77` (`Connect`), `:98-125` (`startChild`, `os.Pipe` pairs
  `:102-110`), `:146-161` (`stop`), `command_unix.go:12` (SIGTERM), `command_windows.go:12` (`errors.ErrUnsupported`);
  `mcp/connect_close_test.go:16-41` (helper child precedent); `internal/transporthandle/command_windows_test.go:55-85`
  (Windows file-handle count); go-sdk `mcp/transport.go:807` (the blocking `rwc.Write`).
* Missing-case review (record pass 3), all at `e069dea4`:
  * R2/R13 (case 1): `command.go:20` (`defaultGrace = 5 * time.Second`), `:99-101` (default `WaitDelay`), `:149-161`
    (stop sequence); `mcp/client.go:354-368` (`Close`, `typed(ErrTransport, "close failed", err)` `:364-365`);
    `internal/transporthandle/stream.go:64-67` (`frameReader.Close`); `internal/transporthandle/http_client.go:183-192`
    (modern DELETE answered locally), `:199-206` (legacy DELETE forwarded); go-sdk `mcp/streamable.go:2023`
    (`closeDeleteTimeout`), `:2774-2802` (`streamableClientConn.Close`, DELETE `:2782-2795`, returns `closeErr`
    `:2802`), `mcp/transport.go:439-445` (`rwc.Close`), `:811-816` (`ioConn.Close`), `internal/jsonrpc2/conn.go:119-123`
    (the carrier's close runs once the connection is idle).
  * R17 (margin recheck): `mcp/consumer_server_test.go:91` (stream pair cleanup), `mcp/consumer_client_test.go:46`
    (`httptest` listener close), `:64` (HTTP pair client close).
  * R47 (case 3): `mcp/subscriptions.go:151-184` (`beginOperation`, `c.closing` check `:175-181`), `:186-197`
    (`finish`); go-sdk `internal/jsonrpc2/conn.go:709-723` (`NewResponse`, ID freed `:714-716`, write `:718`,
    malformed result `:722-723`).
  * R48 (case 4): `mcp/client.go:385` and `mcp/fulfillment.go:179` (`RawResultsOf`, client only);
    `mcp/subscriptions.go:63-73` (`connectionForLocked` keeps the first `Failure`);
    `internal/transporthandle/http_server.go:223-274` (`serve`: per-POST `NewFailure` `:227`, POSTed ID `:229-234`,
    `WithFailure` `:266`, `guard.finish` `:271`), `:378` (JSON buffered), `:396-401` (SSE event written), `:513-556`
    (`finish`: `Failure.Finish` `:519`, JSON body written `:548-555`); go-sdk `mcp/streamable.go:703` (session connected
    with the first POST's context), `:1802-1814` (later messages read from `incoming`).
  * R34 (case 5): `cmd/mcpgen/internal/emit/compiler.go:149` (union from a type list, `anyOf` or `oneOf`), `:311-313`
    (branches from `anyOf`, else `oneOf`); `protocol/schema.json` (24 `anyOf` keywords, no `oneOf` keyword).
  * R25 (small gap): `mcp/consumer_server_test.go:25` (10-minute limit with no deadline).
* Record pass 4 (2026-12-27, R49–R54), at `e521376` for go-mcp-lib and in the module cache for go-sdk `v1.8.0`:
  * The missing accessor: `mcp/subscriptions.go:159-161` (`GetID` assertion); `go.mod:7` (go-sdk `v1.8.0`); go-sdk
    `mcp/server.go:2010` (`idContextKey`, read at `:1212`, `:1257`); no `GetID()` declared in the module's `mcp`
    package.
  * Server carrier: `mcp/server.go:267-292` (`Server.Connect`: `transporthandle.State` `:283`, `ConfigureServer`
    `:284-286`, `s.sdk.Connect` `:287`).
  * Stream begin site: `internal/transporthandle/stream.go:215-219` (`frameReader.frame()`, NDJSON: `limits.check`,
    `raw.record`); `:103` (`frameReader.Close`). HTTP begin site: `http_server.go:227` (per-POST `NewFailure`),
    `:229-234` (POSTed ID), `:270` (`next.ServeHTTP`), `:519` (`finish` defers `Failure.Finish`).
  * Envelope and batch guard: `internal/transporthandle/era.go:220` (`json.Unmarshal` into `envelope`), `:82-88`
    (every SDK revision a legacy candidate), `:110-112` (`ValidateVersions` requires the modern revision);
    `era_http.go:27-49` (`legacyRoute` decodes a batch body); `policy.go:143-150` (`envelope`).
  * go-sdk ID reading: `jsonrpc/jsonrpc.go:28-41` (public `MakeID`, `DecodeMessage`); `internal/jsonrpc2/messages.go:30-40`
    (`MakeID`: `float64` -> `Int64ID(int64(v))`), `:177-209` (`DecodeMessage`); `mcp/transport.go:739-757` (`readBatch`);
    `mcp/streamable.go:1439-1451` (POST `readBatch`, batches refused from `2025-06-18`), `:417-423` (ephemeral session
    IDs).
  * go-sdk duplicate ID: `internal/jsonrpc2/conn.go:583-586` (ID cleared), `:601-603`, `:704`, `:725-731` (no reply).
  * Client era cache for the legacy fixtures: `mcp/client.go:213-220`, `:256` (`cachedEra`).
  * Deviation cites: `mcp/errors.go:127-132` (`operationError`); `mcp/middleware_bridge.go:419`
    (`restoreMiddlewareResult`); `scripts/gate_common.py:268-270` (required tests must pass on every OS).
* `mcp/errors.go:42` (`ErrCancelled`), `:127-132` (`operationError`); `mcp/fulfillment.go:110-112`, `:147-170`
  (`requestFailure`).
* `mcp/consumer_server_test.go:23-35` (`consumerDeadline(t)` subtracting `5 * time.Second`, fallback `:28-30`),
  `:60-93` (`connectEnds`, `t.Cleanup` at `:91`).
* `mcp/live_pair_test.go:72-81` (`hangGuard(t)` subtracting `10 * time.Second` at `:75`).
* `mcp/message_bound_live_test.go:24-26` (`frameOf`), `:59-63` (`connectBounded`), `:65-68` (`largeResultsParallel =
  4`), `:70-185` (`TestLargeResultsFollowFrame`, `wide` handler `:92`, `stream-wide-64` appended at `:137`, `slots` at
  `:144-149`, failing `CallTool` assertion at `:178-181`).
* `mcp/oversize_test.go:51-64` (`streamEnds` over two `io.Pipe()` pairs).
* `mcp/message_bound_test.go:245-302` (`reviewedBounds`; `internal/transporthandle/policy.go limits.raw
  codec.DefaultBounds #1` and `codec.ValidateRaw #1` at `:247-248` must stay exact).
* `scripts/bench_medians.py` (medians and `--target NAME:METRIC<=VALUE`; 0028 K3 noise rule) and
  `scripts/gate_common.py:28-30` (`TEST_TIMEOUTS["runtime"] = 600`, `RACE_TIMEOUTS["runtime"] = 1200`,
  `TIMEOUT_GRACE = 60`).
* Pinned `github.com/modelcontextprotocol/go-sdk@v1.8.0`: `mcp/transport.go:30` (`notifyCancellationTimeout = 5 *
  time.Second`), `:294-328` (`call`; async `notifications/cancelled` at `:314-322`), `:500-560` (`newIOConnLimited`
  read goroutine, `json.NewDecoder`), `:760-809` (`ioConn.Write`, `ctx.Done()` check `:762-766`, `rwc.Write` `:807`);
  `internal/jsonrpc2/conn.go:98-137` (`updateInFlight`), `:144-146` (`idle`), `:266-301` (`Notify`), `:504-509`
  (`Connection.Close`), `:656-691` (`handleAsync`, handler goroutine `:684-688`), `:694-746` (`processResult`, write
  `:718`, `incoming--` `:743`).

## Prerequisites

* [0029-MADR-fix-stream-large-frame-throughput-and-bounded-session-close.md](0029-MADR-fix-stream-large-frame-throughput-and-bounded-session-close.md)
  is `accepted` (2026-12-26) after its missing-case record review (R21–R25 and R30 were ruled and R31–R46 decided on
  2026-12-26; the review's five cases and two small gaps were ruled the same day; this PLAN is amended to all of
  them). Met.
* This PLAN is approved by the owner and the owner says `proceed`, `execute the plan`, or `do phase N`.
* `main` is protected: the agent stages by path; the owner commits (`git commit --no-edit`), tags (~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0`), and
  pushes only on an explicit per-turn ask (or quoted session grant for commit/push, never for tags or releases).
* Heavy runs (`go test -race`, `make race`, `make preflight`, benchmark sets) run one per host via
  `~/.agents/skills/available-dev-hosts/scripts/run-on-host` or `run-heavy`. Never brief two heavy runs onto one host
  at once. Nothing runs on WSL (MADR R27).

## Implementation Steps

Every checking command writes full output to `<scratch>` and captures `$?` before any filter. Every plant runs on a
scratch clone or scratch copy (never dirtying the working tree) and must be observed failing with a `FAIL` line, race
report, or non-zero exit before the phase passes; the Execution Record quotes the failure. Every new test prints one
`FAIL` line per failing case and continues to the next case. Every new top-level test is added to
`tools/test-inventory.json` in the same phase. No new test asserts elapsed time (MADR R29; *amended 2026-12-31:*
wall-clock time, a `synctest` bubble's time may be asserted): waits are bounded by
`consumerDeadline(t)` or `hangGuard(t)`, and product bounds are pinned by the typed error and its cause.

### Gates (every code phase)

Run one heavy job at a time per host, each exiting 0:

* G1 `make pre-add-check` (fmt, vet, test, and lint across both modules).
* G2 `make coverage-check` (every package >= 80%).
* G3 `make race` (`-race`, both modules, `-timeout=1140s` for the runtime module).
* G4 `make conformance`.
* G5 `make generate-check`.
* G6 `make inventory-check`.
* G7 `make gate-selftest` and `make cicd-inspect`.
* G8 `make check-records` and `make markdownlint`.
* G9 `go mod tidy -diff` in `.` and `cmd/mcpgen` (`GOWORK=off`, `GOPROXY=off`), exit 0; and
  `git diff --exit-code e069dea4 -- go.mod go.sum cmd/mcpgen/go.mod cmd/mcpgen/go.sum`, exit 0.
* G10 (Phase 3) repeat-race for the new goroutine and timer tests (`TestClientCloseBoundedOnBlockedPipe`,
  `TestClientCloseConcurrentIdempotent`, `TestClientCloseBoundedOnCommandPipe`, `TestClientCloseIdleWaitsForCarrier`,
  `TestServerShutdownAfterAbortedCall`, `TestServerPipelineStopsAfterCancel`, `TestReplyLedgerMarksWrittenOrClosed`):
  `GOMAXPROCS=2 go test -race -count=50 -run '^(TestClientClose|TestServerShutdownAfterAbortedCall|TestServerPipelineStopsAfterCancel)' ./mcp`
  and `GOMAXPROCS=2 go test -race -count=50 -run '^TestReplyLedger' ./internal/transporthandle` (*amended
  2026-12-27, record pass 4:* `-run '^TestReply(Ledger|Key)'`, so R50's end-to-end key legs repeat too). Each test carries
  at most about 1 MiB (R24's stalled `tools/call`) except the R31 reply-window legs, which carry enough for go-sdk's
  marshal to outlast the owned chain and stay under 4 MiB, so 0024 V36's large-payload count of six does not apply.
  The close legs wait out the product's 5 s bound, a child's stop sequence at the default `WaitDelay` or go-sdk's 5 s
  DELETE bound on every repeat, so the `./mcp` repeat takes about half an hour; it runs under `run-heavy`'s default
  7,200 s cap. Commit gate: this macOS machine
  (`run-heavy`); pre-push: the native Linux host (`run-on-host --host <linux-alias> --race`). The native Windows host
  runs every new test, the Windows leg included, once per `make race` inside its `make preflight` leg (R27).

Where gates run:

| Gate | Phase commit (this macOS machine) | Before push (once, at candidate C) |
| :--- | :--- | :--- |
| G1–G9 | `run-heavy`, each phase | inside the three `make preflight` legs (macOS, native Linux, native Windows) |
| G10 | `run-heavy`, Phase 3 | the native Linux host (`run-on-host --race`) |
| R22 qualification | — | `-timeout=1140s` on the native Linux host, this macOS machine and the native Windows host, one host at a time |

### Phase 0: re-ground and baseline diagnostics (read-only plus scratch clones)

1. Confirm `git rev-parse HEAD` is `e069dea4` (or the records commit carrying this pair) and `git diff --name-only
   54881b52 HEAD` names only files under `docs/`.
2. Re-verify every line cited in Grounding Reference at HEAD and record any line drift.
3. Verify `TestMessageBoundSites` keys for `internal/transporthandle/policy.go` (`limits.raw` must keep its function
   name and call ordinals; a helper that does not call `codec.*` leaves `reviewedBounds` untouched).
4. Carry the pre-execution evidence E1–E3 (Execution Record) forward; re-profile only if Go code changed since
   `e069dea4`. Add a Linux CPU profile of the isolated subtest (`-cpuprofile`, `-o` into `<scratch>`) so Phase 2's
   before/after attribution is measured on both platforms. Also:
   * Confirm, by reading at HEAD, the R31 premise: `defer operation.finish()` (`dispatch.go:139`) runs before go-sdk's
     `processResult` builds and writes the reply (`conn.go:709`, `:718`). If the order differs, stop: R31 rests on it.
   * Confirm the native Windows host is reachable with a CGO toolchain for `-race` (`run-on-host --need windows
     --race` running `go version` and `go env CGO_ENABLED`); R22 and R24 need it. If it is not, stop and report.
   * Missing-case review premises (record pass 3), each confirmed by reading at HEAD; a premise that does not hold
     stops the PLAN as a deviation:
     * R2: every carrier close go-sdk starts reaches a library-owned entry point that can set the close-started mark
       (`ioConn.Close` -> `rwc.Close` -> `frameReader.Close` for `transport.IO`, `transport.Stdio` and
       `transport.Command`; the DELETE path or the local modern answer in `checkedRoundTripper` for HTTP).
     * R48: go-sdk routes the reply to request ID K to the POST that carried K; a modern exchange's operation sees its
       own exchange's `Failure`; every non-initialize POST of a legacy session carries `Mcp-Session-Id`, and
       `ServerSession.ID()` on the operation's side returns the same value, so the exchange index can be keyed by
       session ID and request-ID key.
   * *Added 2026-12-27 (record pass 4, MADR R54; Phase 0 pass 1 did not do this, and Phase 3 pass 1 stopped on it):*
     dependency API premises. List every method, interface assertion, exported function, field and documented
     behaviour of go-sdk or the Go standard library that a decided row or a PLAN step relies on, and find each one in
     the module source at the pinned version (`go env GOMODCACHE`), recording file and line. An interface assertion
     (for example `request.(interface{ GetID() jsonrpc.ID })`) counts only when the pinned module declares a type
     with that method that reaches the asserting code. A premise not found stops the PLAN as a deviation before any
     code. The same check runs as the first step of any phase that starts after the module's go-sdk pin moves.
   * In a scratch clone at HEAD, run the `stalled-delete` leg of `TestClientCloseIdleWaitsForCarrier` (Phase 3 step 6)
     against today's unbounded `Close()` and record the returned error, its kind and its chain; R13's amended
     `stalled-delete` outcome is that error.
5. In a scratch clone at HEAD, write `TestClientCloseBoundedOnBlockedPipe` (R14) against the unbounded
   `ClientSession.Close()`: the client calls a tool on a hand-rolled server end (as `TestElicitOverFrame` does,
   `message_bound_live_test.go:391-437`) that answers `initialize`, reads the `tools/call` frame, and never answers;
   the caller cancels the call explicitly (`context.WithCancel`); the server end reads exactly one byte of the
   following `notifications/cancelled` frame and then stops reading, which proves that write is in progress and
   blocked on the `io.Pipe` (a `Close()` issued before go-sdk's `Notify` starts would see `ErrClientClosing` and
   write nothing, `conn.go:277-292`); `Close()` then runs in a goroutine. Red is `Close()` still blocked when the
   test's `hangGuard` ends, reported as a `FAIL` line. Record the output.
6. In a scratch clone at HEAD, measure the pre-fix baseline of
   `GOMAXPROCS=2 go test -race -count=1 -timeout 1140s -run '^TestLargeResultsFollowFrame$' -v ./mcp/` on the native
   Linux host (`run-on-host --host <linux-alias> --race`), recording per-subtest timings (especially `stream-wide-64`,
   `stream-audio-64`, and `http-json-wide-64`) and total elapsed time.

Exit criterion: no blocker; line numbers re-grounded; pre-fix `ClientSession.Close()` hang reproduced in scratch;
pre-fix Linux `-race` `TestLargeResultsFollowFrame` timings recorded; working tree clean of source edits.

### Phase 1: commit stream large-frame benchmarks and record baseline medians (MADR R5)

1. Add `internal/transporthandle/stream_bench_test.go`:
   * `BenchmarkStreamFrameRoundTrip1MiB` and `BenchmarkStreamFrameRoundTrip20MiB`: one `frameWriter.Write` ->
     `frameReader.Read` round trip of a valid JSON-RPC response over an `io.Pipe` at a 64 MiB frame
     (`AllowLargeFrames: true`) with `b.ReportAllocs()` and `b.SetBytes`, isolating the stream framing and validation
     path.
2. Add `mcp/stream_large_bench_test.go`:
   * `BenchmarkStreamLargeImageCall`: one `CallTool` round trip returning a 5 MiB `mcp.ImageResult` over `streamEnds`
     at a 16 MiB frame (warm-up call first, `b.ReportAllocs()`), exercising the full end-to-end stream large-result
     path, so the framing share of the end-to-end cost is visible beside the framing-only benchmark.
3. Run 10-sample baseline benchmarks on this macOS machine via `run-heavy`:
   `env GOWORK=off go test -run '^$' -bench 'BenchmarkStream' -benchmem -count 10 ./internal/transporthandle ./mcp`
   to `<scratch>/bench-0029-phase1.log`, and summarize with `python3 -B scripts/bench_medians.py
   <scratch>/bench-0029-phase1.log`. Record all baseline medians (ns/op, B/op, allocs/op, spread) in this PLAN's
   Execution Record.
4. Plant PL18 (R5): a benchmark that calls `b.Fatal` when the round trip returns an error, run against a scratch copy
   whose frame limit is 16 MiB for the 20 MiB case, must exit non-zero.
5. Run Gates G1, G6, G8, G9. Update `docs/README.md` and Execution Record. Stage by path for owner commit.

Exit criterion: benchmarks compile and run cleanly; 10-run baseline medians recorded under the 0028 K3 noise rule
(spread <= 10%); PL18 caught; G1, G6, G8, G9 exit 0.

### Phase 2: bulk stream framing, scaled reader buffer, and single outbound value-cap check (MADR R1, R4, R6–R11, R19, R21, R26)

1. `internal/transporthandle/stream.go`:
   * Add `frameReaderBufferSize(bounds limits, sse bool, hint int) int` implementing R4 option b:
     select `limit = bounds.frame` (or `bounds.event` when `sse`), compute `size = clamp(limit / 16, 4 << 10,
     4 << 20)`, and when `hint > 0` (in-memory slice such as outbound SSE validation in `http_server.go:389`) cap
     `size = min(size, max(16, hint))`.
   * Update `newFrameReader` (and add `newBoundedFrameReader` or pass the hint from `http_server.go:389`) to allocate
     `bufio.NewReaderSize(source, frameReaderBufferSize(...))`; the other five call sites (R26) keep their signatures.
   * Rewrite `frameReader.line(remaining int)` to scan in bulk using ~~`r.reader.ReadSlice('\n')`~~ a scan of the
     buffered window (`Peek(Buffered())` and `bytes.IndexByte`, refilling with one read only when nothing is buffered;
     amended 2026-12-27, Phase 2 pass 2: `ReadSlice` keeps reading past a stalled over-limit peer, see the deviation
     entry) (for NDJSON, `!r.sse`)
     and bulk scanning for `\r`/`\n` (for SSE, `r.sse`), tracking exact `count` against `remaining`, returning
     `ErrLimit` as soon as `count > remaining` without buffering past `remaining`, handling `\r\n` split across
     `bufio.Reader` refills, handling `bufio.ErrBufferFull` by accumulating, trimming trailing `\r` on NDJSON, and
     preserving `io.ErrUnexpectedEOF` on non-empty EOF.
   * Rewrite `frameWriter.write(body []byte)` to scan for `'\n'` in bulk using `bytes.IndexByte(rest, '\n')`:
     * When `w.oversized` is true, advance straight to `'\n'` without copying bytes.
     * When `len(w.pending) + len(chunk) > capacity`, copy only up to `capacity - len(w.pending)` bytes (preserving
       the prefix `oversizeHead` needs) and set `w.oversized = true`.
     * Otherwise bulk-append `w.pending = append(w.pending, chunk...)` (pre-sizing when a full frame arrives in one
       write), and keep the returned offsets identical to the byte loop's on every error path.
2. `internal/transporthandle/policy.go` and `internal/transporthandle/era.go`:
   * Eliminate the duplicate outbound `overValueCap(frame)` scan (R8) without changing `limits.raw`'s
     `codec.DefaultBounds()` / `codec.ValidateRaw` AST sites in `TestMessageBoundSites` (R19): add an internal helper
     (for example `limits.rawChecked(body, valueCapChecked bool)`) so `frameWriter.write` checks `overValueCap(frame)`
     once (at `:357`, taking the FA21 oversize-reply / `oversizeLimitError` path if over cap) and passes
     `valueCapChecked = true` so `limits.raw` skips repeating `overValueCap`, while every inbound path and
     `limits.message` still runs `overValueCap`.
   * Add a test-only counter hook (zero overhead when nil) or white-box instrumentation to verify `overValueCap` runs
     exactly once per outbound stream frame (`R8`).
3. `internal/transporthandle/stream_bulk_test.go` (new):
   * `TestFrameReaderBufferScaling` (R4, R26): buffer sizes at 16 KiB (`4 KiB`), 4 MiB (`256 KiB`), 16 MiB (`1 MiB`),
     64 MiB (`4 MiB`), SSE event limits, the small in-memory SSE slice hint cap (leg `in-memory-hint`: a 100-byte SSE
     event under a 16 MiB event limit gets a buffer of at most `max(16, 100)` bytes, through the
     `http_server.go:389` constructor path), and one leg per constructor path of R26.
   * `TestStreamFramingBulkBoundaries` (R6, R9, R11): exact `frame`, `frame + 1` (with and without a trailing `\r`),
     `\r\n` vs `\n`, multi-chunk writes splitting frames and `\r\n` across chunks, oversized response replacement plus
     subsequent valid frame, oversized request refusal plus subsequent valid frame, a frame longer than the
     `bufio.Reader` buffer, and partial line at EOF.
   * `TestStreamBulkMarkerAllowance` (R7): outbound frame at `frame + rawMarkerAllowance` whose stripped length is
     `<= frame` passes; stripped length `frame + 1` is refused as `ErrLimit`.
   * `TestStreamSSEBulkCRSplitAcrossBuffer` (R10): SSE `\r\n`, bare `\r`, and `\n` where `\r` lands on the last byte
     of the `bufio.Reader` buffer and `\n` is the first byte of the next refill, plus `EventBytes` exact limit and
     limit + 1.
   * `TestOutboundValueCapRunsOnce` (R8): asserts `overValueCap` is called exactly once on an outbound stream frame.
4. Register all new top-level tests in `tools/test-inventory.json`.
5. Plants on scratch copies (each must FAIL):
   * PL01 (R4, R26): hardcode `4096` in `newFrameReader` -> `TestFrameReaderBufferScaling` fails.
   * PL37 (R4, missing-case review): ignore `hint` in `frameReaderBufferSize` -> the `in-memory-hint` leg of
     `TestFrameReaderBufferScaling` fails (the buffer is the event limit's 1 MiB, not the event's size).
   * PL02 (R6): off-by-one `count >= remaining` in `frameReader.line` -> `TestStreamFramingBulkBoundaries` fails on
     the exact-limit case.
   * PL03 (R7): drop `w.raw.allowance()` from `frameWriter.write` -> `TestStreamBulkMarkerAllowance` fails.
   * PL04 (R8): restore the duplicate `overValueCap` call for outbound frames -> `TestOutboundValueCapRunsOnce` fails
     (`count == 2`).
   * PL05 (R9): omit `w.oversized = false` after discarding an oversized frame -> `TestStreamFramingBulkBoundaries`
     fails on the subsequent valid frame.
   * PL06 (R10): drop the SSE `\r\n` peek across a buffer refill -> `TestStreamSSEBulkCRSplitAcrossBuffer` fails.
   * PL12 (R11): return `io.EOF` instead of `io.ErrUnexpectedEOF` for a non-empty partial line ->
     `TestStreamFramingBulkBoundaries` (partial-EOF leg) and `TestG08PredecodeGuards` fail.
   * PL13 (R19): call `codec.ValidateRaw` from the new helper instead of `limits.raw` -> `TestMessageBoundSites` fails
     on an unreviewed site.
   * Added 2026-12-27 (Phase 2 pass 2, code review): PL39 (R6): restore `ReadSlice('\n')` in the stream line ->
     `TestFrameReaderLimitBeforeNextRead` fails (the source is read again after the over-limit bytes). PL40 (R9):
     append every chunk to `w.pending` while oversized, and PL41 (R9): append the whole chunk instead of `chunk[:room]`
     -> `TestStreamFramingBulkBoundaries` fails on the `oversize-pending-*` legs (`pending` past the capacity).
6. Run Gates G1–G9. Update Execution Record and stage by path for owner commit.

Exit criterion: no blocker; R4, R6–R11, R19 and R26 tested; PL01–PL06, PL12, PL13 and PL37 (and, from pass 2, PL39–PL41)
caught on scratch copies; G1–G9 exit 0.

### Phase 3: bounded closes, cancelled pipeline, grace-window replies, test-harness margin, and concurrency cap (MADR R2, R3, R12–R18, R22–R25, R29–R31, R47, R48)

*Added 2026-12-27 (record pass 4; MADR R49–R54 join this phase).* Before step 1 of the next pass, re-ground at HEAD
and at the go-sdk version the module then pins (if the go-sdk bump of the owner's option 2 has landed, at that
version), and record file and line for each; a premise that does not hold stops the pass before code (R54):

* go-sdk's public `jsonrpc.DecodeMessage` calls the same decoder its read paths use, and a request's ID reads as R50
  states (`jsonrpc/jsonrpc.go:39-41`, `internal/jsonrpc2/messages.go:30-40`, `:177-209`, `mcp/transport.go:739-757`,
  `mcp/streamable.go:1439`); go-sdk writes a reply with that normalised ID.
* go-sdk answers a duplicate in-flight ID with no reply, and frees an ID before writing its reply
  (`internal/jsonrpc2/conn.go:583-586`, `:704`, `:714-716`).
* go-sdk's read goroutine starts inside `s.sdk.Connect` (`mcp/server.go:287`), so a mark set before it is in place
  for the first read.
* Every call the server-side stream reader admits is answered, if at all, through `frameWriter.write` (go-sdk's reply,
  or a transport-local answer such as an oversize replacement); a call answered by any other path would leave its
  entry pending until close, and is a deviation if found.
* On HTTP, each POST's call is answered through that exchange's `responseGuard` (Phase 0's R48 premise), and the
  session ID go-sdk gives an operation (`ServerSession.ID()`) equals the request's `Mcp-Session-Id` on a legacy
  exchange and is empty on a modern one (`mcp/streamable.go:417-423`).
* The pinned go-sdk still has no `Request.GetID` (on `v1.8.0`), or has it (after the bump); either way the ledger's
  source is the transport (R53), and PL48 is applicable only in the second case.
* *Added 2026-12-27 (record pass 5).* Pass 2 starts by rebasing onto the 0032 commit (go-sdk `v1.9.1`, release
  `v0.3.0`) and re-grounds on that tree, with file and line: (a) a stream session at `2026-07-28` or later sends no
  reply to a call cancelled by `notifications/cancelled` (`mcp/transport.go:281`, `:724-734`, `:902-904`; R55); (b)
  `jsonrpc.DecodeMessage` decodes an ID with `UseNumber`, so 9007199254740993 is exact (R50); (c) go-sdk issue #1370:
  `v1.9.1` returns a reply that arrived even after the caller's context ended, which touches Context item 4 and the
  Facts row "Origin of `mcp: cancelled: operation cancelled`" (MADR Facts, "`v1.9.1` replies to a call whose caller's
  context has ended"): record whether `requestFailure`'s premise (`ctx.Err() != nil`) still holds for
  `TestClientCloseBoundedOnBlockedPipe` and the R14/R24 legs, and whether any leg expects `CallTool` to fail on an
  ended context. A premise that does not hold stops the pass before code (R54).

1. `mcp/client.go`:
   * Add a small private close state to `ClientSession` (`closeOnce sync.Once`, `closed chan struct{}`, `closeErr
     error`), allocated in `ConnectWithOptions` (`client.go:253`) and tolerated as absent on a zero-value session.
   * Bound `ClientSession.Close()` internally at `shutdownLimit` (5 s, `R2` option a — no new exported method):
     * Keep the nil guard and call `s.failure.BeginShutdown()` (FA32 local-close semantics, R13).
     * Inside `closeOnce.Do`, start one goroutine that runs `s.sdk.Close()`, records its error, and closes `closed`;
       arm `context.AfterFunc` on a `shutdownLimit` timeout context that calls `s.failure.Finish(&transporthandle.Error{
       Kind: transporthandle.ErrInterrupted, Cause: ctx.Err(), Message: "client close incomplete", OutcomeUnknown:
       true})`, which closes the carrier (`failure.go:57-76`) and releases a writer blocked on it.
     * Select on `<-closed` or `<-ctx.Done()`; on expiry return `operationError(ctx, ErrTransport, "close incomplete",
       ...)`, which is `ErrCancelled` wrapping `context.DeadlineExceeded` exactly as `subscriptions.go:413`; an idle
       close returns `nil` (R13); repeated and concurrent calls wait on the same `closed` and return the same result
       (R15).
     * *Amended in record pass 3 (R2, R13; owner ruling "Bound the drain only (Recommended)"):* the bound covers the
       drain only. `transporthandle.Failure` gains a close-started mark, set under its lock by the carrier's own close
       entry points: `frameReader.Close` (`stream.go:64-67`) for stream carriers, and `checkedRoundTripper` when it
       forwards a legacy DELETE or answers a modern one locally (`http_client.go:183-206`). The `AfterFunc` takes the
       same lock: when the mark is not set it records an "aborted" state, calls `s.failure.Finish(...)` and lets
       `Close()` return `ErrCancelled` as above; when the mark is set it stands down, and `Close()` keeps waiting on
       `closed` and returns `s.sdk.Close()`'s result exactly as `v0.2.1` does (`client.go:364-367`). A close-started
       mark set after "aborted" changes nothing. A nil-outside-tests hook `clientCloseBoundFired func(stoodDown bool)`,
       called from the `AfterFunc` after that choice, lets tests order events without a clock. No timer other than the
       existing 5 s bound is added.
     * *Amended 2026-12-27 (record pass 4, Phase 3 pass 1 deviation; MADR R14, R13):* the bound's result is
       `operationError(ctx, ErrTransport, "close incomplete", errors.Join(ctx.Err(), abortErr))`, which with the ended
       context is `typed(ErrCancelled, "operation cancelled", …)` (`mcp/errors.go:127-132`): the message is "operation
       cancelled", not "close incomplete". Tests assert the kind, `context.DeadlineExceeded` and the abort cause (a
       `*transporthandle.Error` with the message "client close incomplete") in the chain, never the text "close
       incomplete" as the message.
2. `mcp/consumer_server_test.go`:
   * Split `consumerDeadline(t)` (`:23-35`) into a pure helper `consumerBudget(now, deadline time.Time, ok bool)
     (time.Duration, error)` and the wrapper. The helper reserves `15 * time.Second` before the deadline (`> 2 *
     shutdownLimit`, R17) and returns an error when 15 s or less remain (R25); the wrapper calls `t.Fatalf("FAIL
     consumer budget: %s left before the test deadline; at least 15s required", remaining)` on that error, before any
     live work. No fallback remains. With `ok == false` (no test deadline) the helper returns today's 10-minute limit
     (`consumer_server_test.go:25`) and no error (R25 as amended).
   * The 15 s margin was rechecked against R2 as amended (MADR R17): a stream pair's client and server closes and an
     HTTP pair's client close take about 10 s at worst, so 15 s stands.
3. `mcp/message_bound_live_test.go`:
   * Size `TestLargeResultsFollowFrame`'s `slots` channel through a helper returning `min(largeResultsParallel, max(1,
     runtime.GOMAXPROCS(0)))` (R18). Keep all 26 cases and every assertion unchanged.
4. R23 (a), three pass boundaries, each returning `typed(ErrCancelled, "operation cancelled", ctx.Err())` when
   `ctx.Err() != nil`:
   * `mcp/tools.go`: in the bridge, after `handler` returns without error and before `ownedToolResult` (`:142-148`).
   * `mcp/middleware.go`: in `outputValidation`, after `next` returns without error and before the structured-content
     check (`:69-73`).
   * `mcp/dispatch.go`: in `guarded`, after `snapshot.wrap(...)` returns without error and before `finalResultCheck`
     (`:163-168`). *Amended 2026-12-27 (record pass 4, Phase 3 pass 1 deviation; MADR R23):* skipped for
     `subscriptions/listen` (`!operation.listen`): `EndSubscription` ends a listen through the same operation
     context, and that end is its ordinary completion.
   A call that is not cancelled runs every pass exactly as today.
5. R30 (a), R31 (owner ruling 2026-12-26: "Add the reply ledger (Recommended)"), R47 ("Begin-to-mark entries
   (Recommended)") and R48 ("Ledger per exchange (Recommended)"). *Rewritten in record pass 3:* the record-pass-2 text
   (an `Expect`/`Forget` ledger per handle, reached from `mcp` the way `RawResultsOf` is, with HTTP marks in
   `responseGuard.write` only and late registrations closed at once) is superseded by the MADR's R31 amendment, R47
   and R48.
   * `internal/transporthandle/replies.go` (new): a reply ledger held by each `*Failure` (stream carriers: one per
     handle; HTTP: one per exchange, `http_server.go:227`). `begin(key)` starts an entry and returns it; an entry's
     `Done()` channel closes when a mark ends it or when the ledger closes. Entries are counted per key: `mark(key)`
     ends the oldest pending entry for that key and is dropped when none is pending; a reused ID therefore needs two
     marks (R47). `close()` ends every pending entry and makes later `begin` calls return an ended entry (the carrier
     is gone, so no reply can be written). Channels and a mutex only: no timer, no clock. There is no `Forget`.
   * Marks: the stream writer marks after `limits.check` has decoded the envelope of a response frame and the frame
     has been written to the carrier (`era.go:212`, inside `frameWriter.write`), an `oversizeReply` replacement
     included; requests and notifications never mark. On HTTP, `responseGuard.finish` marks the POSTed ID after the
     JSON body has been written (`http_server.go:548-555`), and `responseGuard.write` marks the ID of the response an
     SSE event carries after the event has been written (`:396-401`); a JSON body buffered by `write` (`:378`) is not
     marked there (R48). The `Failure`'s `Finish`, or an abort that closes its carrier, closes its ledger.
   * ~~The exchange index (R48): `guardedServer.serve` publishes its exchange's `Failure` in an index shared by the
     handler's exchanges, under the request's `Mcp-Session-Id` and the POSTed request-ID key (`:229-234`), from the
     start of the exchange until its `finish`; every `Failure` that `serve` creates carries a pointer to that index.
     `Failure.ledgerFor(sessionID, key)` returns the ledger of the indexed exchange on a legacy session, and the
     `Failure`'s own ledger on a stream carrier or a modern exchange (Phase 0 confirms the premises).~~
   * ~~`mcp/subscriptions.go`: `beginOperation` begins an entry for each non-listen operation with a request ID
     (`op.expected`, `:169`), after the `c.closing` check passes (`:175-181`), in the ledger its context `Failure`
     returns for (`ServerSession.ID()`, `op.expected`). `serverConnection` keeps its begun entries in a set apart from
     `c.operations`; an entry leaves the set when its `Done()` closes, signalling `c.changed`, so `finish()` (which
     still deletes the operation, `:186-197`) does not end the wait.~~ In `serverConnection.shutdown`, after the listen
     loop (`:461`) and before the `AfterFunc` (`:464`), wait on the same `ctx` until ~~that set is empty, re-scanning on
     `c.changed`~~ no entry is pending (as amended below); on `ctx.Done()` fall through to today's path (R16). Two
     nil-outside-tests hooks, `shutdownAwaitingReplies` and `shutdownBeforeSDKClose`, make the R31 legs deterministic.
   * *Amended 2026-12-27 (record pass 4; owner ruling "options 1 and 2 both"; MADR R49–R53). The two struck bullets
     above assumed `beginOperation` could read a request ID, which go-sdk `v1.8.0` does not offer (Phase 3 pass 1
     item 2). They are replaced by:*
     * **Key (R50)** in `replies.go`: `replyKey(raw json.RawMessage) (string, bool)` wraps the raw ID in
       `{"jsonrpc":"2.0","id":<raw>,"method":"k"}`, decodes it with go-sdk's `jsonrpc.DecodeMessage`, and returns
       `ReplyKey(id.Raw())` only for a `*jsonrpc.Request` with a valid ID. Begin and mark both use it, replacing pass 1's
       `replyKeyOf`. The ledger's `begin` stays unexported; pass 1's exported `Failure.BeginReply` is removed.
     * **Server carrier (R49)**: `Failure.TrackReplies()` (internal package), called by `Server.Connect` after
       `transporthandle.State` (`mcp/server.go:283`) and before `s.sdk.Connect` (`:287`). Client carriers never call it.
     * **Stream begin (R49, R51)**: in `frameReader.frame()`'s NDJSON path, after `limits.check` and `raw.record`
       (`stream.go:215-219` at `e521376`) and before the frame is returned, when the reader's `Failure` tracks replies
       and the envelope has a non-empty method other than `subscriptions/listen` and `replyKey(message.ID)` is ok,
       begin one entry in that `Failure`'s ledger. Nothing else in the reader changes; the SSE path begins nothing.
     * **HTTP begin (R49, R51)**: in `guardedServer.serve`, after `NewFailure` (`:227`) and before `next.ServeHTTP`
       (`:270`), unless `listen` is set: decode the body as one envelope or, when it is a JSON array, as a list of
       envelopes, and begin one entry in the exchange's own ledger for each member with a non-empty method other than
       `subscriptions/listen` and an ok `replyKey`. A notification, a `null` ID and a client response begin nothing.
     * **Index (R48 as amended)**: `serve` publishes the exchange's `Failure` under the request's `Mcp-Session-Id`
       only (no request-ID part), when the header is present, and retires it when `serve` returns; publishing and
       retiring raise the index's change signal.
     * **Wait (R30, R49)**: `(*Failure).AwaitReplies(ctx context.Context, sessionID string, onPending func()) bool`
       in `replies.go`. It scans the `Failure`'s own ledger and, when the `Failure` carries the index and `sessionID`
       is not empty, the ledgers of every exchange indexed under `sessionID`; returns `true` when none has a pending
       entry, `false` when `ctx` ends first; calls `onPending` once, the first time it finds an entry pending. Every
       ledger begin, end and close, and every index change, closes and replaces a change channel the wait selects on
       beside `ctx.Done()`; no timer, no clock. `serverConnection.shutdown` calls
       `c.failure.AwaitReplies(ctx, c.sdk.ID(), hook)` where pass 1 called `awaitReplies`.
     * **Cancel (R55, added 2026-12-27, record pass 5)** in `frameReader.frame()`'s NDJSON path, beside the begin and in
       the same place (after `limits.check` and `raw.record`, before the frame is returned): when the reader's
       `Failure` tracks replies and the envelope's method is `notifications/cancelled` (no ID), decode only
       `params.requestId`'s raw bytes and, when `replyKey` reads them as an ID, end the oldest pending entry for that key
       in the ledger (`cancel`, unexported, counted per key as a mark is; an absent entry is dropped, not remembered).
       A client-carrier reader, a `requestId` that is absent, `null` or not an ID, and the SSE and HTTP paths do
       nothing (R56). The same code serves both pins: on `v1.9.1` the call gets no reply, on `v1.8.0` its later reply's
       mark finds no entry and is dropped.
     * **Removed from pass 1's tree**: `serverConnection.replies`, `beginReplyLocked`, the `wireID` capture and the
       ledger call in `beginOperation`, `Failure.ledgerFor`'s request-ID lookup and `exchangeKey.request`.
       `beginOperation`'s `GetID` branch stays for `op.expected` only (R53).
6. `mcp/close_bound_test.go` (new):
   * `TestClientCloseBoundedOnBlockedPipe` (R14): the Phase 0 step 5 design. Asserts, under `hangGuard(t)` and with no
     elapsed-time check, that `Close()` returns `ErrCancelled` wrapping `context.DeadlineExceeded`, that the stalled
     server end's next read sees the carrier closed, and that the session's `Err()` names the incomplete close.
   * `TestClientCloseConcurrentIdempotent` (R15): `Close()` from 16 goroutines at once, then twice sequentially; every
     result equal; nil and zero-value `*ClientSession` return `nil`.
   * `TestServerShutdownAfterAbortedCall` (R3, R16, R17): a tool handler signals it started and blocks on a channel.
     Legs: (grace, R3) the handler selects on the release channel or `ctx.Done()` and returns `ctx.Err()` on the
     latter; with the client open and its call live, `ServerSession.Shutdown` starts in a goroutine and the test
     releases the handler when either hook `shutdownAwaitingReplies` or `shutdownBeforeSDKClose` fires (so a plant that
     removes the wait fails deterministically); the handler returns its result, not `ctx.Err()` (a premature cancel would fail it),
     `Shutdown` returns `nil`, and the client's `CallTool` returns that result (R30);
     (reply window, R31, R47 leg `finish-then-shutdown`, R48; run three times, over `transport.IO`, over modern
     streamable HTTP, and as leg `legacy-across-exchanges` on a legacy streamable-HTTP session where `initialize` and
     one completed call travel on earlier exchanges and the held call on a later one, so each writer's mark and the
     exchange index are exercised) the handler returns at once with a result of about 2 MiB; an `Observation` middleware
     installed by the test holds the reply after `guarded` (and so after `finish()`) until either test hook
     `shutdownAwaitingReplies` or `shutdownBeforeSDKClose` fires, then releases it; the client's `CallTool` must return
     the result. With R31 the first hook fires and the reply is written before `c.sdk.Close()`; without it the second
     fires first and go-sdk refuses the reply, so the leg is deterministic both ways;
     (expiry, R16) with the client open and its call live, the handler records `ctx.Done()` but keeps blocking on the
     channel (as the CPU-bound pipeline ignores its context); `Shutdown` returns `ErrCancelled` wrapping
     `context.DeadlineExceeded`; the `AfterFunc` cancels the handler's context and closes the carrier, so the
     client's session ends (`ClientSession.Wait` returns under `hangGuard(t)`); the test then releases the handler and
     the server session's `Wait` returns under `hangGuard(t)`. (A client that closes first ends the server's read loop,
     which cancels the request itself, so that order cannot pin the `AfterFunc`; E1 already shows it.)
     *Amended 2026-12-27 (record pass 4, Phase 3 pass 1 deviations; MADR R48, R49):* the `legacy-across-exchanges`
     leg reaches a legacy session through the client's per-origin era cache (`Client.cachedEra`,
     `mcp/client.go:213-220`, `:256` at `e521376`), which the test, in package `mcp`, seeds with a legacy revision as
     a client holds it after one legacy negotiation; the client's `ProtocolVersions` keep the modern revision, which
     `ValidateVersions` requires (`internal/transporthandle/era.go:110-112`). The grace leg and each reply-window leg
     also assert that `shutdownAwaitingReplies` fired before `shutdownBeforeSDKClose` (pass 1 saw the reverse,
     because no entry was begun).
   * `TestConsumerDeadlineMargin` (R17, R25; in `mcp/consumer_server_test.go`, package `mcp_test`, beside the helper):
     `consumerBudget` over absolute times returns a limit 15 s before the deadline when more than 15 s remain (legs:
     16 s, 60 s, 1140 s), an error naming the remaining time at 15 s, 10 s and 0 s, and, with `ok == false` (leg
     `no-deadline`), the 10-minute limit and no error; no leg reads the clock.
   * `TestClientCloseBoundedOnCommandPipe` (R24 as amended, three OSes): the helper child is this test binary
     re-executed with `GO_MCP_LIB_MCP_STALLED_CHILD=1` (pattern of `connect_close_test.go:16-41`); it answers
     `initialize`, reads `notifications/initialized`, reads the first byte of the next frame (the `tools/call`), writes
     one marker line to its stderr and then blocks without reading. The parent leaves `cmd.WaitDelay` at its default,
     sets `cmd.Stderr` to a writer that reports the marker, and calls a tool whose arguments make the `tools/call` frame
     about 1 MiB (larger than the default pipe buffer on each OS, under the 4 MiB default frame), so go-sdk's
     `rwc.Write` stays blocked. After the marker arrives (waited under `hangGuard(t)`), the test cancels the call and
     calls `Close()`. Asserts, under `hangGuard(t)`: `Close()` returns `ErrCancelled` wrapping
     `context.DeadlineExceeded`; `clientCloseBoundFired` reported `stoodDown == false`; the child is reaped
     (`cmd.ProcessState` non-nil after the carrier's close); the `CallTool` goroutine has returned with an error and the
     session's `Wait` returns. No elapsed-time check, and no production hook beyond `clientCloseBoundFired`.
   * `TestClientCloseIdleWaitsForCarrier` (R2 and R13 as amended), three legs, each on an idle session (initialized,
     no call in flight), each wait under `hangGuard(t)`, no elapsed-time check:
     * `child-ignores-stdin-eof` (three OSes): a helper child (`GO_MCP_LIB_MCP_IGNORE_EOF_CHILD=1`) answers
       `initialize`, then keeps running after stdin EOF; `cmd.WaitDelay` stays at its default. `Close()` returns `nil`;
       the child is reaped, by SIGTERM on unix and by `Kill` on Windows; the session's `Err()` is nil.
     * `child-outlives-bound`: the same child with `cmd.WaitDelay` set to `hangGuard(t)`, so the stop sequence cannot
       end it first. When `clientCloseBoundFired` reports, the test asserts `stoodDown == true` and only then kills the
       child with `cmd.Process.Kill()`; `Close()` returns `nil`. The ordering comes from the hook, not from a clock, so a
       bound that still covers the carrier's close fails deterministically (PL29).
     * `stalled-delete`: a legacy streamable-HTTP session against an `httptest` server whose handler wraps the library's
       HTTP handler and holds every DELETE until the request's context ends. ~~`Close()` returns the error recorded in
       Phase 0 for today's `Close()` (kind `ErrTransport`, "close failed", go-sdk's DELETE error with
       `context.DeadlineExceeded` in its chain), never `ErrCancelled`; if `clientCloseBoundFired` reported, it reported
       `stoodDown == true`.~~ *Restated 2026-12-27 (deviation entry "Phase 0, stalled-DELETE leg restated"):* `Close()`
       returns today's observed result: kind `ErrCancelled` with the message "connection terminated", wrapping
       `context.DeadlineExceeded` (go-sdk's 5 s DELETE bound), as `client.go:355` maps it; `errors.Is(err, ErrTransport)`
       is false. The leg also asserts the message is not the bound's "close incomplete", and that if
       `clientCloseBoundFired` reported, it reported `stoodDown == true`. The error kind alone does not pin the leg.
       *Amended 2026-12-27 (record pass 4, Phase 3 pass 1 deviations):* the bound's message is "operation cancelled"
       (step 1 as amended), so the leg asserts the message is "connection terminated" and that no `*transporthandle.Error`
       "client close incomplete" is in the chain; its fixture reaches the legacy session through the client's era
       cache, as the `legacy-across-exchanges` leg does.
     The worst case these legs wait (MADR R2: just under 5 s of drain plus up to two `WaitDelay` grace periods and
     kill, about 15 s, or plus a 5 s DELETE) is far inside `hangGuard(t)` at the gate's bounds (`-timeout=540s`
     non-race, `-timeout=1140s` race); a hang guard that ends first reports a `FAIL` line, never a silent hang.
7. `mcp/close_bound_windows_test.go` (new, `//go:build windows`): `TestClientCloseBoundedOnCommandPipeWindows`
   repeats the scenario with the same helper child and also asserts that the child ended by `Kill`
   (`ProcessState.Success()` false; there is no SIGTERM step on Windows, `command_windows.go:12`) and that the
   parent's open file-object handle count returns to its pre-connect value, counted as
   `internal/transporthandle/command_windows_test.go:55-85` counts it (a copy local to the test, since that helper is
   unexported in another package). *Amended 2026-12-27 (record pass 4, Phase 3 pass 1 deviation; MADR R24):* this
   test is not registered in `tools/test-inventory.json` (step 8's "Register all new top-level tests" excludes it):
   the inventory is shared by every OS, and a required test that does not pass on one OS fails the accounting
   (`scripts/gate_common.py:268-270`). It runs in the native Windows `make race` leg of `make preflight` (Phase 5
   step 1) and the Execution Record quotes its `--- PASS` line from that leg's log; PL21 runs on the native Windows
   host as before.
8. `mcp/pipeline_cancel_test.go` (new), `TestServerPipelineStopsAfterCancel` (R23): an `Observation` middleware records
   the error of each `tools/call`. Legs: (before `ownedToolResult`) the handler waits until its context is cancelled
   by the client's cancellation and then returns a result that `ownedToolResult` would reject; the recorded error is
   `ErrCancelled`, not "tool result rejected"; (before the structured-content check) a tool with an output schema whose
   handler returns, after cancellation, structured content that violates it; `ErrCancelled`, not the schema
   violation; (before `finalResultCheck`) ~~a user middleware that waits for cancellation and then returns a result
   `finalResultCheck` would reject; `ErrCancelled`, not "final result rejected"~~ *(amended 2026-12-27, record pass 4,
   Phase 3 pass 1 deviation; MADR R23: a user middleware's result is converted and checked inside its own link,
   `mcp/middleware_bridge.go:419`, so it never reaches `guarded` in a shape `finalResultCheck` would reject)* a
   `prompts/get` handler, which neither of the other two boundaries checks, waits for its context to be cancelled
   and then returns a valid result; the recorded error is `ErrCancelled` instead of that result; and, added in record
   pass 4, (`listen-ended-normally`) a `subscriptions/listen` ended by `EndSubscription` returns its ordinary result,
   not `ErrCancelled` — unless pass 2 names an existing listen test that PL42 makes fail, in which case that test pins
   it and the leg is not added. Each wait is bounded by `hangGuard(t)`.
   `internal/transporthandle/replies_test.go` (new), `TestReplyLedgerMarksWrittenOrClosed` (R31, R47, R48), legs:
   (stream) a begun entry's `Done()` closes when a response frame with that ID passes `frameWriter.write` over an
   `io.Pipe`, and stays open for a response with another ID, a request with the same ID, a notification, and an
   oversized response replaced by `oversizeReply` until that reply is written; (http-json) an entry in an exchange's
   ledger stays open after `responseGuard.write` has buffered the JSON body and closes after `finish` has written it;
   (http-sse) an entry closes after `responseGuard.write` has sent the SSE event carrying its response; (closed) an
   open entry closes when the carrier closes (the `Failure` finishes), and an entry begun after the close is ended at
   once; (`unregistered-mark`, R47) a mark for a key with no entry, then `begin` of that key: the entry stays open;
   (`reused-id`, R47) two entries for one key: one mark leaves exactly one open, the second mark ends it;
   (`empty-after-many`, R47) 1,000 entries begun and marked through the stream writer leave the ledger with no pending
   entry; (concurrent) 16 goroutines begin and mark distinct keys. "Stays open" is asserted with a non-blocking
   `select` after the write call has returned, never by waiting; every wait for "closed" is bounded by `hangGuard(t)`.
   *Added 2026-12-27 (record pass 4; MADR R49–R52).* Legs that begin entries now go through the transport's begin
   (the unit legs above call the unexported ledger directly, as pass 1 did), plus:
   (`server-begin`, R49) a server-carrier stream reader (its `Failure` tracking replies) reads a call and its entry is
   pending when `Read` returns; the same frame read by a client-carrier reader begins none;
   (`listen-excluded`, R49) a `subscriptions/listen` call begins nothing, through a server-carrier reader and through
   `serve`;
   (`http-begin`, R49) a handler passed to `serve` observes, when it starts, one pending entry for the POSTed call in
   its exchange's ledger;
   (`notification-and-response`, R51) a notification, a `null`-ID request and a client response begin nothing, on a
   server-carrier reader and through `serve`;
   (`legacy-batch`, R51) a legacy POST carrying a batch of two calls and one notification begins two entries; two SSE
   reply events end both;
   (`reader-reused-id`, R52) a server-carrier reader that reads two calls with one ID begins two entries;
   (`duplicate-in-flight`, R52) through a go-sdk server over `transport.IO`, a second call with the ID of a call still
   in flight begins a second entry; the first call's reply ends one entry, and the carrier's close ends the other;
   (`await`, R30, R49) `AwaitReplies` returns `true` at once with nothing pending, calls `onPending` once and returns
   `true` after the last pending entry ends (on the own ledger, and on two exchanges indexed under one session ID),
   and returns `false` when its context is cancelled first; ordering by channels, never by a clock.
   `TestReplyKeyMatchesWireID` (pass 1's test, R50) is extended to a key table over `"1"`, `1`, `1.0`, `1e0`, `1.5`,
   `-0`, `9007199254740993`, `9223372036854775808`, `null`, `true`, `{}` and `[]` (the last four have no key), and to
   an end-to-end leg per number form and one string: a call through a go-sdk server over `transport.IO` whose reply
   ends its entry. *Amended 2026-12-27 (record pass 5, R50):* ~~the table's expected keys are written out~~ each
   expected key is computed in the test by the pinned `jsonrpc.DecodeMessage` on a call carrying that ID (so the
   table is right on `v1.8.0` and on `v1.9.1`), and the table also asserts, for `1.0`, `1e0`, `1.5` and `-0`, that the
   key differs from the compacted raw bytes; no 2^53 key is written out.
   *Added 2026-12-27 (record pass 5; MADR R55):* legs of `TestReplyLedgerMarksWrittenOrClosed` that read frames
   through a server-carrier reader: (`cancel-ends-entry`, the `v1.9.1` wire behaviour) a call, then its
   `notifications/cancelled`, and no reply: the entry is not pending and `AwaitReplies` returns `true` at once;
   (`cancel-then-late-reply`, the `v1.8.0` wire behaviour) a call, its cancel, then the writer marks the reply: nothing
   is pending, and a later call with the same ID is begun and stays pending (the mark left nothing behind);
   (`cancel-reused-id`) two pending calls with one key: one cancel leaves exactly one pending, a second ends it;
   (`cancel-id-forms`) a cancel by `1.0`, `1e0` and `-0` ends the entries of `1` and `0` (keys computed by the pinned
   decoder), and a cancel by `"1"` does not end the entry of `1`; (`cancel-nothing`) a cancel with no `requestId`, a
   `null` one, an object, an unknown key, a cancel that arrives before its call, and a cancel read by a client-carrier
   reader end nothing, and the later call stays pending. `TestServerShutdownAfterCancelledCall` (new, in
   `mcp/close_bound_test.go`): a client over `transport.IO` calls a tool whose handler waits for its context, the
   client cancels the call, and `Shutdown` returns `nil` under `hangGuard(t)`, with no elapsed-time check; it runs on
   the tree's pin (`v1.9.1`) and once on a scratch clone at `e521376` (`v1.8.0`), where it passes because the reply
   is written and its mark is dropped; both runs are recorded in the Execution Record.
   Register all new top-level tests of this phase in `tools/test-inventory.json` (*amended 2026-12-27:* except
   `TestClientCloseBoundedOnCommandPipeWindows`, step 7).
9. Plants on scratch copies (each must FAIL):
   * PL07 (R14): remove the `shutdownLimit` timer and `failure.Finish` abort from `ClientSession.Close()` ->
     `TestClientCloseBoundedOnBlockedPipe` fails when its hang guard ends.
   * PL08 (R15): drop `closeOnce` synchronization -> `TestClientCloseConcurrentIdempotent` fails under `-race`.
   * PL09 (R17): restore the `5 * time.Second` margin in `consumerDeadline` -> `TestConsumerDeadlineMargin` fails.
   * PL10 (R18): ignore `runtime.GOMAXPROCS(0)` in the slot helper -> the helper's unit check fails at
     `GOMAXPROCS=2`.
   * PL14 (R3): call `c.cancelOperations()` at the start of `serverConnection.shutdown` -> the grace leg of
     `TestServerShutdownAfterAbortedCall` fails (and `TestServerShutdownLive` is run on the same copy; its result is
     recorded).
   * PL15 (R13): omit `BeginShutdown()` from the new `Close()` -> `TestServerRunLifecycle/peer-close` or the
     `peer-close` leg in `mcp/client_guards_test.go` fails with a spurious interruption.
   * PL16 (R16): remove `c.failure.Finish(...)` from the `AfterFunc` in `serverConnection.shutdown` -> the expiry leg
     of `TestServerShutdownAfterAbortedCall` fails (carrier not closed).
   * ~~PL17 (R23, R24, R25, R30): one plant per ruled option, written when the ruling lands.~~ Replaced 2026-12-26 by
     PL19–PL28, now that the rows are ruled:
   * PL19 (R23): remove the boundary before `ownedToolResult` -> `TestServerPipelineStopsAfterCancel` records "tool
     result rejected" and fails; PL19b and PL19c remove the other two boundaries, each failing its own leg.
   * PL20 (R24): make the carrier's close skip `child.stop()` (close stdout only) -> `TestClientCloseBoundedOnCommandPipe`
     fails when its hang guard ends with the child unreaped.
   * PL21 (R24, Windows): skip `Kill` after the unsupported `terminate` -> `TestClientCloseBoundedOnCommandPipeWindows`
     fails on the native Windows host (run there on the scratch copy).
   * PL22 (R25): restore the fallback to `time.Until(deadline)` -> the short-budget legs of
     `TestConsumerDeadlineMargin` fail.
   * PL23 (R30): delete the tracked-operation wait -> the grace leg of `TestServerShutdownAfterAbortedCall` fails (the
     client sees `ErrTransport`).
   * PL24 (R31): wait for `finish()` instead of the ledger mark -> the reply-window leg fails. *Restated 2026-12-27
     (record pass 4, R49):* make `serverConnection.shutdown` wait on `c.operations` (tracked operations, which
     `finish()` ends) instead of `AwaitReplies` -> the reply-window legs fail (`shutdownBeforeSDKClose` fires first
     and go-sdk refuses the held reply).
   * PL25 (R31): never mark on carrier close -> `TestReplyLedgerMarksWrittenOrClosed` fails on its closed leg.
   * PL26 (R31, stream writer): remove the mark from `frameWriter.write` -> the stream leg of
     `TestReplyLedgerMarksWrittenOrClosed` and the `transport.IO` reply-window leg fail.
   * PL27 (R31, R48, HTTP writer): remove the marks from `responseGuard` (`finish` and `write`) -> the `http-json` and
     `http-sse` legs of `TestReplyLedgerMarksWrittenOrClosed` and the streamable-HTTP reply-window legs fail.
   * PL28 (R31): mark on any frame carrying the ID, requests included -> the stream leg's "request with the same ID"
     case fails.
   * Added in record pass 3 (missing-case review rulings):
   * PL29 (R2, R13): let the drain bound abort the carrier and return `ErrCancelled` even when the close-started mark
     is set (the record-pass-2 bound over the whole close) -> the `child-outlives-bound` leg of
     `TestClientCloseIdleWaitsForCarrier` fails (`stoodDown == false`, `ErrCancelled` instead of `nil`).
   * PL30 (R2, R13): do not set the close-started mark on the legacy DELETE path -> ~~the `stalled-delete` leg fails with
     `ErrCancelled` (the drain bound, armed before the DELETE starts, fires before go-sdk's DELETE bound).~~ *Restated
     2026-12-27:* the error kind and cause match today's correct result, so the `stalled-delete` leg detects PL30 through
     `clientCloseBoundFired` (reported with `stoodDown == false`, where the correct build reports nothing or
     `stoodDown == true`) and through the message ("close incomplete" from the bound, against "connection terminated").
     *Restated again 2026-12-27 (record pass 4):* the bound's message is "operation cancelled", not "close
     incomplete" (step 1 as amended); the leg detects PL30 by `stoodDown == false`, by "operation cancelled" against
     "connection terminated", and by the abort cause "client close incomplete" in the chain.
   * PL31 (R47): let one mark end every pending entry of its key -> the `reused-id` leg fails.
   * PL32 (R47): keep ended entries in the set -> the `empty-after-many` leg fails.
   * PL33 (R47): keep a mark that found no entry and let it end the next entry begun for that key -> the
     `unregistered-mark` leg fails.
   * PL34 (R48): mark a JSON reply in `responseGuard.write` when it is buffered instead of in `finish` -> the
     `http-json` leg fails (the entry closes before the body is written).
   * PL35 (R48): ~~begin a legacy session's entries in the context's `Failure` instead of through the exchange index~~
     *restated 2026-12-27 (record pass 4, R49): make `AwaitReplies` scan only the `Failure` it is called on, ignoring
     the session's indexed exchanges* -> the `legacy-across-exchanges` leg fails (the first exchange's ledger is closed,
     so the wait ends at once and go-sdk refuses the held reply).
   * PL36 (R24): make the stalled `tools/call` about 100 bytes -> `TestClientCloseBoundedOnCommandPipe` fails (the
     write completes, the close is idle, and `Close()` returns `nil` after the stop sequence instead of
     `ErrCancelled`).
   * PL38 (R25): make `consumerBudget` return an error when `ok == false` -> the `no-deadline` leg of
     `TestConsumerDeadlineMargin` fails.
   * PL37 (R4) belongs to Phase 2.
   * Added in record pass 4 (2026-12-27; MADR R23 as amended, R49–R53):
   * PL42 (R23): apply the `guarded` boundary to `subscriptions/listen` too -> the `listen-ended-normally` leg (or
     the existing listen test pass 2 names) fails with `ErrCancelled` instead of the listen's result.
   * PL43 (R49): let every carrier track replies (begin on client carriers too) -> the `server-begin` leg fails.
   * PL44 (R49): begin an entry for `subscriptions/listen` -> the `listen-excluded` leg fails.
   * PL45 (R50): key the begin by the compacted raw ID bytes instead of go-sdk's reading -> `TestReplyKeyMatchesWireID`
     fails for `1.0`, `1e0`, `1.5`, ~~`-0` and `9007199254740993`~~ and `-0` (an entry stays pending after its reply).
     *Amended 2026-12-27 (record pass 5, R50):* the 2^53 + 1 case is removed from the plant: on `v1.9.1` its raw
     bytes and its key agree, so the plant cannot fire there; the forms kept differ from their raw bytes on both pins.
   * PL46 (R51): begin only the first member of a batch -> the `legacy-batch` leg fails.
   * PL47 (R52): skip the begin when the key already has a pending entry -> the `reader-reused-id` leg fails.
   * PL48 (R53, only on a tree that pins go-sdk `v1.9.0` or later): export the ledger's begin and also call it from
     `beginOperation` through `GetID` -> the grace leg of `TestServerShutdownAfterAbortedCall` fails (`Shutdown`
     returns `ErrCancelled` at its bound, not `nil`). On `v1.8.0` it cannot fire; the Execution Record says so.
   * Added 2026-12-27 (record pass 5; MADR R55), each on a scratch copy:
   * PL49 (R55): the reader ignores a `notifications/cancelled` -> the `cancel-ends-entry` leg fails (the entry stays
     pending), and on `v1.9.1` `TestServerShutdownAfterCancelledCall` returns `ErrCancelled` at its bound, not `nil`.
   * PL50 (R55): a cancel ends every pending entry of its key -> the `cancel-reused-id` leg fails.
   * PL51 (R55): key the cancel by the compacted raw `requestId` bytes -> the `cancel-id-forms` leg fails for `1.0`,
     `1e0` and `-0`.
   * PL52 (R55): remember a cancel that finds no entry, so it ends a later call's entry -> the `cancel-nothing` leg
     fails (the later call is not pending).
10. Run G10 and Gates G1–G9.
11. Run the R22 qualification (option a): `GOMAXPROCS=2 go test -race -count=1 -timeout 1140s -run
    '^TestLargeResultsFollowFrame$' -v ./mcp/` and the isolated `'^TestLargeResultsFollowFrame$/^stream-wide-64$'`
    with the same bound, on the native Linux host (`run-on-host --host <linux-alias> --race`), this macOS machine
    (`run-heavy`) and the native Windows host (`run-on-host --need windows --race`), one at a time; zero `WARNING: DATA
    RACE`; per-subtest timings recorded against Phase 0. A run that reaches the cap on any host is a deviation.

Exit criterion: no blocker; R2, R3, R12–R18, R22–R25, R30, R31, R47 and R48 tested; PL07–PL10, PL14–PL16, PL19–PL36
and PL38 caught on scratch copies; G10 and G1–G9 exit 0; the R22 qualification passes on all three hosts. *Amended
2026-12-27 (record pass 4):* also R49–R54 tested or recorded (R54 by the re-ground before step 1), PL42–PL47 caught,
and PL48 caught when the tree pins go-sdk `v1.9.0` or later, otherwise recorded not applicable; *amended 2026-12-27
(record pass 5):* also R55 tested on both pins' wire behaviours and PL49–PL52 caught, R50's table computed by the pinned
decoder, and the #1370 re-ground recorded;
`TestClientCloseBoundedOnCommandPipeWindows`'s `--- PASS` quoted from the native Windows `make race` log.

### Phase 4: after-fix benchmarks, API stability check, and `CHANGELOG.md` (MADR R2, R5)

1. Run the same 10-sample benchmark set as Phase 1 on this macOS machine via `run-heavy`. Note (Phase 1 pass 2):
   `scripts/bench_medians.py` merges samples across the logs it is given, so summarise each log separately (one
   invocation per log) and compare the two medians tables; never pass both logs to one call:
   `env GOWORK=off go test -run '^$' -bench 'BenchmarkStream' -benchmem -count 10 ./internal/transporthandle ./mcp`
   to `<scratch>/bench-0029-phase4.log`, summarize with `python3 -B scripts/bench_medians.py
   <scratch>/bench-0029-phase4.log` and, separately, the Phase 1 baseline log (the pass-2 log, whose medians
   supersede pass 1's), and record before/after medians. The record
   states the measured change, whatever it is: the 20 MiB framing benchmark shows Phase 2's change and the end-to-end
   benchmark shows its share (R21 (b) claims no more than this). Note (2026-12-27, Phase 2 pass 1): `go test` exits 0
   even when a later `-count` iteration of a benchmark fails, because `testing/benchmark.go` (`processBench`,
   go1.27.5 `:741-772`) rebuilds each later iteration as a `B` with no parent and only prints its `--- FAIL`; so this
   step gates on `bench_medians.py`'s exit status for the Phase 4 log (its exactly-10-samples rule turns a dropped
   sample into a `FAIL` and exit 1), never on `go test`'s `ok`.
2. Verify ~~patch-level~~ API compatibility (`R2` option a, `R5` option a): in scratch clones of `v0.2.1` and HEAD, run
   `go doc -all` for every exported package outside `internal/` and `cmd/` and ~~confirm `git diff --no-index` is
   empty~~. *Amended 2026-12-30 (Phase 3, pass 8; MADR, Decision Drivers):* `git diff --no-index` shows exactly three
   hunks, all in `./mcp`, and nothing else: the `ClientOptions.ListenFailed` field and `type ListenFailure` (both 0032,
   U21), and `ClientSession.Close`, whose doc comment states the drain bound and whose signature prints `Close() error`
   for `Close() (returnedErr error)`. *Amended 2026-12-31 (deviation "record 0036 ships inside `v0.3.0`"):* at the
   final candidate the diff shows exactly seven hunks: those three, and 0036's `func StdioStreams` in `./transport`,
   `ServerOptions.Initialized`, `func (s *Server) NotifyToolsChanged()` and the doc comment of
   `DiagnosticHandlerPanic` in `./mcp`.
   Plant PL11: one dummy exported method on `*ClientSession` in a scratch copy makes the diff report it.
3. Update `CHANGELOG.md` with ~~`## [0.2.2] - <date>`~~ ~~`## [0.3.1] - <date>`~~ `## [0.3.0] - <date>` *(2026-12-30: `[0.3.1]` was a stale typo; the release is `v0.3.0`.)* (matching the expected commit date, subject to 0024 V41 if the
   certified commit lands on a different day), linking
   `docs/decisions/0029-MADR-fix-stream-large-frame-throughput-and-bounded-session-close.md`, stating (amended 2026-12-30: of this record's own changes) that no exported
   declaration of `v0.2.1` is added, removed, or changed, and listing:
   * `### Changed`: `ClientSession.Close()` now returns `ErrCancelled` (wrapping `context.DeadlineExceeded`) and aborts
     the carrier when in-flight work has not drained within 5 s, instead of waiting indefinitely, including for
     `transport.Command` children (R2, R24); the 5 s bound covers the drain only: once the carrier's own close has
     started, `Close()` waits for it and returns its result as `v0.2.1` did, so an idle close can take longer than 5 s
     (up to two `WaitDelay` grace periods plus kill for a `transport.Command` child that ignores stdin EOF, about 10 s
     at the default; up to 5 s for a legacy HTTP session's DELETE), and one `Close()` takes about 15 s at worst (R2,
     R13, missing-case review); a server stops a cancelled call's result passes at the next pass boundary (R23).
   * `### Fixed`: a reply finished during `ServerSession.Shutdown`'s 5 s grace window now reaches the client instead of
     being refused, on stream transports and on modern and legacy streamable HTTP (R30, R31, R47, R48);
     `TestLargeResultsFollowFrame` no longer collides with `go test -timeout` (15 s margin, immediate `FAIL` on a short
     budget, `GOMAXPROCS` cap; R17, R18, R25), closing issue #2.
   * `### Performance`: stream framing reads and writes in bulk and scans the outbound value cap once (R4, R8), with the
     Phase 4 medians quoted as measured.
   The ~~`[0.2.3]`~~ `[0.3.2]` section belongs to the second PLAN.
4. Draft release notes to ~~`<scratch>/v0.2.2-notes.txt`~~ ~~`<scratch>/v0.3.1-notes.txt`~~ `<scratch>/v0.3.0-notes.txt` (uncommitted) for the owner's review.
5. Run Gates G1–G9 and verify `git diff --name-only e069dea4` names only Scope files and records. Stage by path for
   owner commit (candidate C). *Amended 2026-12-31 (deviation "record 0036 ships inside `v0.3.0`"):* the scope check
   skips record 0036's commits by SHA (~~`217d520`, `2d91d05`, `d4a6061`, `db5e025`, `abf323d`~~ ~~`2ad9020`,
   `5cdfa00`, `fc51c7c`, `1b7d5f0`, `7b90f0a`~~ `9799688`, `114edbe`, `cdcc6fd`, `0a24274`, `6d2ff70`), as 0024 V35
   did. *(2026-12-31: SHAs after the history rewrite; see "History rewrite (2026-12-31)" in the Execution Record.
   Re-cited the same day after the second rewrite; see "History rewrite 2 (2026-12-31)".)*

Exit criterion: after-fix medians recorded; PL11 caught; `go doc -all` diff ~~empty~~ as step 2 says (2026-12-30); `CHANGELOG.md` read back in full,
its `### Changed` entry stating the drain-only bound and the idle-close worst case; G1–G9 exit 0.

### Phase 5: three-OS preflight, Linux repeat-race, owner's ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0` tag, push, and proxy check (MADR R5, R12, R22, R27)

1. At candidate C, run `make preflight` unwrapped from this macOS machine (three legs: macOS, native Linux, native
   Windows, including the `single-cpu` leaf), exit 0.
2. Run G10's Linux pre-push leg (`GOMAXPROCS=2 go test -race -count=50` of the Phase 3 lifecycle tests on the native
   Linux host) and confirm the R22 qualification at C on the three hosts (re-run only on a host whose Phase 3 run was
   at a different commit than C's Go sources).
3. Run `make vuln-evidence`, exit 0.
4. Confirm `git rev-parse HEAD` equals C and `CHANGELOG.md`'s ~~`[0.2.2]`~~ ~~`[0.3.1]`~~ `[0.3.0]` *(2026-12-30: `[0.3.1]` was a stale typo; the release is `v0.3.0`.)* date equals `git show -s --format=%cs C`.
   On the owner's explicit per-turn word, create annotated tag ~~`git tag -a v0.2.2 C`~~ ~~`git tag -a v0.3.1 C`~~ `git tag -a v0.3.0 C`, feed both `main` and ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0`
   ref lines in one file to `make verify-receipt` (exit 0, two `accept` lines), and run the global pre-push disclosure
   guard over outgoing commits.
5. On the owner's explicit per-turn word, push `main` within the receipt/evidence hour; wait for a green GitHub
   Actions `verify` run on C with its macOS jobs run and passed; then on the owner's explicit per-turn word, push
   ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0`.
6. Verify ~~`git ls-remote --tags origin refs/tags/v0.2.2 'refs/tags/v0.2.2^{}'`~~ ~~`git ls-remote --tags origin refs/tags/v0.3.1 'refs/tags/v0.3.1^{}'`~~ `git ls-remote --tags origin refs/tags/v0.3.0 'refs/tags/v0.3.0^{}'` peels to C, and verify in a scratch
   module against `proxy.golang.org` that ~~`go list -m github.com/maccavelli/go-mcp-lib@v0.2.2`~~ ~~`go list -m github.com/maccavelli/go-mcp-lib@v0.3.1`~~ `go list -m github.com/maccavelli/go-mcp-lib@v0.3.0` resolves, has no
   `Retracted` field, and `@latest` names ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0`.
7. This PLAN owns issue #2's closing. On the owner's word, comment on GitHub issue #2 with: the diagnosis (the failing
   runs were under budget; the 5 s-vs-5 s collision; the server pipeline that ignored cancellation; the profile's 4%
   framing share), what ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0` changes (R2, R17, R18, R23–R25, R30, R31, part 1), the R22 qualification results on
   the three hosts, C and ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0`, and that the owned validation passes are optimised separately in
   `0029-PLAN-optimise-owned-validation-passes.md` for ~~`v0.2.3`~~ ~~`v0.3.2`~~ `v0.3.1`; then close it.
8. Record the downstream follow-ups in the Execution Record: `mcp-server-duckduckgo` (`v0.2.1`) and the
   `mcp-server-magictools` fleet module (`v0.2.0`) adopt ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0` in their own changes, each noting R2's
   `ClientSession.Close()` behaviour change (a close that meets a slow in-flight call, or a `transport.Command` child
   that stops reading, now returns `ErrCancelled` after 5 s and stops the child; an idle close still waits for the
   child's stop sequence, as in `v0.2.1`) and that ~~`v0.2.3`~~ ~~`v0.3.2`~~ `v0.3.1` follows with no behaviour change.
9. Mark this PLAN `implemented`, update `docs/README.md`, and stage for owner commit.

Exit criterion: three-leg preflight certified; G10 Linux leg and R22 qualification green; `verify` CI green on C;
~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0` annotated and resolved on the Go module proxy; GitHub issue #2 closed referencing C and ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0`.

### Row-to-test map

| Row | Named test or check | Plant | Phase |
| :--- | :--- | :--- | :--- |
| R1 | All Phase 1–4 tests and gates | every plant of Phases 1–4 | 1–4 |
| R2 | `TestClientCloseBoundedOnBlockedPipe`; `TestClientCloseIdleWaitsForCarrier` (`child-outlives-bound`, `stalled-delete`); `go doc -all` diff vs `v0.2.1`; `TestOwnedPublicAPI` | PL07, PL11; PL29: the bound aborts after the close-started mark; PL30: no close-started mark on the DELETE path | 3, 4 |
| R3 | `TestServerShutdownAfterAbortedCall` (grace leg, handler not cancelled); existing `TestServerRunLifecycle` (`TestServerShutdownLive` has no in-flight call) | PL14: cancel operations at the start of `serverConnection.shutdown` | 3 |
| R4 | `TestFrameReaderBufferScaling` (with the `in-memory-hint` leg); `BenchmarkStreamFrameRoundTrip20MiB` | PL01: fixed `4096` buffer in `newFrameReader`; PL37: the in-memory hint ignored | 2, 4 |
| R5 | `BenchmarkStreamFrameRoundTrip1MiB`, `BenchmarkStreamFrameRoundTrip20MiB`, `BenchmarkStreamLargeImageCall`; ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0` release checks | PL18: benchmark fails on a round-trip error; PL11 | 1, 4, 5 |
| R6 | `TestStreamFramingBulkBoundaries`; `TestFrameReaderLimitBeforeNextRead` (over the limit, then a stalled peer; added 2026-12-27, Phase 2 pass 2); existing `TestG08PredecodeGuards`, `TestTransportLimits` | PL02: off-by-one `count >= remaining` in `frameReader.line`; PL39: `ReadSlice` restored | 2 |
| R7 | `TestStreamBulkMarkerAllowance`; existing `TestDefaultFrameErrorKinds`, `TestOutboundOversizePerRequest` | PL03: drop `w.raw.allowance()` in `frameWriter.write` | 2 |
| R8 | `TestOutboundValueCapRunsOnce`; existing `TestInboundValueBound`, `TestOutboundValueBound` | PL04: restore the duplicate outbound `overValueCap` | 2 |
| R9 | `TestStreamFramingBulkBoundaries` (oversize discard + recovery; the `oversize-pending-*` legs bound `w.pending` by the capacity, added 2026-12-27, Phase 2 pass 2); existing `TestOverFrameResultFailsRequest`, `TestSubscriptionEndOverFrame` | PL05: omit the `w.oversized = false` reset; PL40: append every chunk while oversized; PL41: append the whole chunk, not `chunk[:room]` | 2 |
| R10 | `TestStreamSSEBulkCRSplitAcrossBuffer`; existing `TestG08PredecodeGuards`, `TestHTTPAbort*`, `TestLegacyGet*` | PL06: omit cross-buffer `\r\n` peek handling | 2 |
| R11 | `TestStreamFramingBulkBoundaries` (partial EOF); existing `TestG08PredecodeGuards`, `TestServerRunLifecycle/peer-close` | PL12: `io.EOF` for a non-empty partial line | 2 |
| R12 | R22 qualification (as amended) | — (qualification run; measured against the Phase 0 baseline) | 0, 3, 5 |
| R13 | Existing `TestServerRunLifecycle/peer-close`, `peer-close` in `mcp/client_guards_test.go`, `TestConnectFailureClosesTransport`; `TestClientCloseIdleWaitsForCarrier` (`child-ignores-stdin-eof` on three OSes, `child-outlives-bound`, `stalled-delete`) + G10 | PL15: omit `BeginShutdown()` in the new `Close()`; PL29; PL30 (*restated 2026-12-27:* detected by `stoodDown == false`, "operation cancelled" and the abort cause; legacy fixture through the client's era cache) | 0 (stalled-DELETE result recorded), 3 |
| R14 | `TestClientCloseBoundedOnBlockedPipe` + G10 (*amended 2026-12-27:* asserts "operation cancelled", `context.DeadlineExceeded` and the abort cause in the chain) | PL07: remove the timer and carrier abort | 0 (red), 3 |
| R15 | `TestClientCloseConcurrentIdempotent` + G10 | PL08: remove `closeOnce` | 3 |
| R16 | `TestServerShutdownAfterAbortedCall` (expiry leg) + G10 | PL16: remove `c.failure.Finish(...)` from the `AfterFunc` | 3 |
| R17 | `TestConsumerDeadlineMargin` (long-budget legs); `TestServerShutdownAfterAbortedCall`; the margin recheck of Phase 3 step 2 (MADR R17) | PL09: restore the 5 s margin | 3 |
| R18 | Slot helper unit check + `TestLargeResultsFollowFrame` under `GOMAXPROCS=2` | PL10: ignore `runtime.GOMAXPROCS(0)` | 3 |
| R19 | Existing `TestMessageBoundSites`, `TestMessageBoundsKeepDefaults` | PL13: `codec.ValidateRaw` called outside `limits.raw` | 2 |
| R20 | Out of scope (bridge restructuring); the implied validations are part 4, second PLAN | none | none |
| R21 | (b) Phase 2's tests and Phase 4's medians; (c) the second PLAN | PL01–PL06, PL12, PL13 | 2, 4 |
| R22 | Phase 3 step 11 and Phase 5 step 2 qualification on the three hosts | — (qualification run, not a behaviour test) | 3, 5 |
| R23 | `TestServerPipelineStopsAfterCancel` (three legs; *amended 2026-12-27:* the third over `prompts/get`, plus `listen-ended-normally` unless an existing listen test is named); `TestServerShutdownAfterAbortedCall` expiry leg + G10 | PL19, PL19b, PL19c; PL42: the boundary applied to a listen | 3 |
| R24 | `TestClientCloseBoundedOnCommandPipe` (three OSes; ~1 MiB stalled `tools/call`, default `WaitDelay`) + G10; `TestClientCloseBoundedOnCommandPipeWindows` (*amended 2026-12-27:* outside `tools/test-inventory.json`; its `--- PASS` quoted from the native Windows `make race` log) | PL20; PL21 (on the native Windows host); PL36: a ~100-byte `tools/call` | 3, 5 |
| R25 | `TestConsumerDeadlineMargin` short-budget and `no-deadline` legs | PL22: restore the fallback; PL38: an error with no deadline | 3 |
| R30 | `TestServerShutdownAfterAbortedCall` grace leg (client receives the result; *amended 2026-12-27:* `shutdownAwaitingReplies` fires first) + G10; `TestReplyLedgerMarksWrittenOrClosed` leg `await` | PL23: delete the tracked-operation wait | 3 |
| R31 | `TestServerShutdownAfterAbortedCall` reply-window legs (`transport.IO`, modern streamable HTTP, `legacy-across-exchanges`); `TestReplyLedgerMarksWrittenOrClosed` (stream, http-json, http-sse, closed, concurrent) + G10; all in `make race` on the three preflight legs | PL24: end entries at `finish()` instead of the mark (*restated 2026-12-27:* shutdown waits on `c.operations` instead of `AwaitReplies`); PL25: no mark on carrier close; PL26: no stream-writer mark; PL27: no HTTP-writer marks; PL28: mark on a request | 3, 5 |
| R47 | `TestServerShutdownAfterAbortedCall` leg `finish-then-shutdown` (the reply-window legs); `TestReplyLedgerMarksWrittenOrClosed` legs `empty-after-many`, `reused-id`, `unregistered-mark` + G10 | PL24; PL31: one mark ends every entry of its key; PL32: ended entries kept; PL33: a mark with no entry kept | 3 |
| R48 | `TestReplyLedgerMarksWrittenOrClosed` legs `http-json` (marked in `finish`, not in `write`) and `http-sse`; `TestServerShutdownAfterAbortedCall` legs modern streamable HTTP and `legacy-across-exchanges` + G10 | PL27; PL34: JSON marked in `write`; PL35: ~~legacy entry begun in the context's `Failure`~~ *restated 2026-12-27:* `AwaitReplies` ignores the session's indexed exchanges | 0 (premises), 3 |
| R49 | `TestReplyLedgerMarksWrittenOrClosed` legs `server-begin`, `listen-excluded`, `http-begin`; `TestServerShutdownAfterAbortedCall` grace and reply-window legs (`shutdownAwaitingReplies` first) + G10 | PL24 (restated); PL43: client carriers begin; PL44: a listen begins | 3 (re-ground before step 1), 3 |
| R50 | `TestReplyKeyMatchesWireID` (key table with each expected key computed by the pinned `jsonrpc.DecodeMessage`, and end-to-end legs per ID form) + G10 | PL45: key by the compacted raw bytes (forms `1.0`, `1e0`, `1.5`, `-0`) | 3 |
| R51 | `TestReplyLedgerMarksWrittenOrClosed` legs `notification-and-response`, `legacy-batch` | PL46: only the first batch member begins | 3 |
| R52 | `TestReplyLedgerMarksWrittenOrClosed` legs `duplicate-in-flight`, `reader-reused-id`; `TestServerShutdownAfterAbortedCall` expiry leg; *(amended 2026-12-27, R55)* `TestReplyLedgerMarksWrittenOrClosed` leg `cancel-ends-entry` | PL47: no begin when the key is pending; PL49 | 3 |
| R53 | `TestServerShutdownAfterAbortedCall` grace leg on a tree pinning go-sdk `v1.9.0` or later | PL48 (applicable only after the bump; otherwise recorded not applicable) | 3 |
| R55 | `TestReplyLedgerMarksWrittenOrClosed` legs `cancel-ends-entry` (v1.9.1 wire), `cancel-then-late-reply` (v1.8.0 wire), `cancel-reused-id`, `cancel-id-forms`, `cancel-nothing`; `TestServerShutdownAfterCancelledCall` (tree's pin, and once on `e521376`) | PL49: cancel ignored; PL50: cancel ends every entry of its key; PL51: cancel keyed by raw bytes; PL52: unmatched cancel remembered | 3 |
| R56 | — (out of scope: HTTP keeps go-sdk's reply; reason in the MADR) | — | — |
| R57 | `TestLegacySessionCarriesNoRequestMeta` legs `http`, `stream`; `legacy-across-exchanges` | PL54, PL57 | 3 |
| R58 | `TestLegacySessionCarriesNoRequestMeta` leg `modern-unchanged` | PL55 | 3 |
| R59 | `TestLegacySessionCarriesNoRequestMeta` leg `one-client-both-eras` | PL59 | 3 |
| R60 | `TestLegacySessionCarriesNoRequestMeta` (caller-set members) | PL56 | 3 |
| R61 | `TestEraLegacyRevisionInMetaRoutesModern` | PL58 | 3 |
| R62 | `TestServerShutdownCancelledStillRunning` legs `wait-held`, `wait-held-past-bound` | PL60 | 3 |
| R63 | `TestClientCloseIdleWaitsForCarrier` leg `stalled-delete-record-held` | PL61 | 3 |
| R64 | `TestLegacySessionExpiryLetsInFlightFinish` (`ok`, `error-reply`, `post-dropped`, `post-404`, `cancel`, `close`, `concurrent`); `TestExpiredLegacySessionSendsNothing`; `legacy-across-exchanges` (*added 2026-12-30, pass 7; the row was missing*) | PL62 to PL68 | 3 |
| R65 | `TestLegacySessionExpiryLetsInFlightFinish` legs `post-404-first`, `notice-404`, `post-404-then-reopen`; `TestLegacy404StartsExpiry` | PL69 to PL74 | 3 |
| R66 | `TestClientCloseEndsPendingPOST` (`legacy`, `modern`, `idle`); `TestLegacySessionExpiryLetsInFlightFinish` leg `close`; `TestClosedSessionEndsPendingPOST` | PL75 to PL78 | 3 |
| R54 | Phase 0 step 4 dependency-premise check; Phase 3's re-ground before step 1 of the next pass; recorded in the Execution Record | — (record check, not behaviour) | 0, 3 |
| R32–R46 | Part 4: [0029-PLAN-optimise-owned-validation-passes.md](0029-PLAN-optimise-owned-validation-passes.md) Row-to-test map | there | — |
| R26 | `TestFrameReaderBufferScaling` (one leg per constructor path) | PL01 | 2 |
| R27 | `make preflight` legs; G10 logs | — (platform coverage, not behaviour) | 3, 5 |
| R28 | G1 `make pre-add-check`, G2 `make coverage-check` | — (existing gates) | every code phase |
| R29 | Review of every new test against "no elapsed-time assertion"; G10 | — (review rule) | 2, 3 |

## Verification

* Phase 0: re-grounded line numbers, pre-fix scratch hang reproduction of `ClientSession.Close()`, pre-fix Linux
  `-race` timings for `TestLargeResultsFollowFrame` at the declared bound, the R2 and R48 premises confirmed by
  reading, and today's stalled-DELETE `Close()` error recorded.
* Phase 1: committed benchmarks green, 10-run baseline medians recorded under the noise rule; PL18 caught; G1, G6, G8,
  G9 exit 0.
* Phase 2: stream bulk framing, scaled buffer (in-memory hint leg included), SSE split-CRLF, and
  single-`overValueCap` tests green; PL01–PL06, PL12, PL13, PL37 caught; G1–G9 exit 0.
* Phase 3: the drain-bounded `ClientSession.Close()` on `io.Pipe` and on a child process stalled inside a ~1 MiB
  write, idle closes that wait for the carrier (child ignoring stdin EOF, stalled DELETE), cancelled-pipeline
  boundaries, grace-window replies on stream, modern HTTP and across legacy exchanges, the ledger's begin-to-mark
  lifecycle, `consumerDeadline` margin, short-budget `FAIL` and no-deadline legs, `largeResultsParallel` cap green;
  PL07–PL10, PL14–PL16, PL19–PL36, PL38 caught; G10 green; R22 qualification passes on the three hosts; G1–G9 exit 0.
  No test is decided by elapsed time: orderings come from hooks, outcomes from typed errors and their causes.
  *Amended 2026-12-27 (record pass 4):* the transport begins ledger entries (server carriers, HTTP exchanges, ID
  forms, batches, duplicates; R49–R52) and shutdown reaches "awaiting replies" first; PL42–PL47 caught, PL48 caught
  or recorded not applicable (R53); the dependency premises re-grounded before code (R54).
* Phase 4: after-fix medians recorded; PL11 caught; `go doc -all` diff vs `v0.2.1` ~~empty~~ as Phase 4 step 2 says (2026-12-30); `CHANGELOG.md` verified,
  including the drain-only bound and the idle-close worst case; G1–G9 exit 0.
* Phase 5: three-leg `make preflight` certified; `make verify-receipt` accepts `main` and ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0`; disclosure guard
  clean; GitHub Actions `verify` green on C; ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0` resolved on `proxy.golang.org`; issue #2 closed.

## Rollout

~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0` ~~is a backwards-compatible patch release with no exported API change~~ (amended 2026-12-30: it changes what Phase 4 step 2 and the MADR's Decision Drivers list). Consumers adopt it with
~~`go get github.com/maccavelli/go-mcp-lib@v0.2.2`~~ ~~`go get github.com/maccavelli/go-mcp-lib@v0.3.1`~~ `go get github.com/maccavelli/go-mcp-lib@v0.3.0`. No configuration or migration is required, but
`ClientSession.Close()` now gives up with `ErrCancelled` and closes the carrier when in-flight work has not drained
within 5 s (R2); a consumer that relied on `Close()` waiting for a slow in-flight call must wait for that call before
closing. An idle close still waits for the carrier's own close, as in `v0.2.1` (R13). Known consumers:
`mcp-server-duckduckgo` (`v0.2.1`) and the `mcp-server-magictools` fleet module (`v0.2.0`, which closes
`transport.Command` child sessions: a child that stops reading is now stopped and reaped after the bound, R24). A
server shut down with calls in flight now delivers replies finished inside the 5 s window (R30, R31). ~~`v0.2.3`~~ ~~`v0.3.2`~~ `v0.3.1`
(second PLAN) follows with no behaviour change.

## Rollback

* Before pushing `main`: revert individual phase commits in reverse order (Phase 3's bounded `ClientSession.Close()`
  is independent of Phase 2's stream framing, so either can be reverted cleanly without affecting the other).
* After pushing `main`, before tagging ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0`: land a revert commit on `main`; do not cut the tag.
* After pushing ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0`: never move or delete the published tag; ship a ~~`v0.2.3`~~ ~~`v0.3.2`~~ `v0.3.1` fix (or retract ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0` in the next
  release's `go.mod` if defective), and tell the two known consumers.

## Completion Criteria

* [x] R21–R25 and R30 ruled (2026-12-26) and this PLAN amended to them and to R31.
* [x] The MADR's missing-case record review done, its cases ruled and the MADR `accepted` (2026-12-26, record pass 3).
* [x] This PLAN approved by the owner (2026-12-27; see the Execution Record's "Owner approval" entry).
* [x] Every decided row has its named test or check green; R20 recorded out of scope
  (R29, R54 and R55: "Completion evidence (2026-12-31)").
* [x] Every plant of the phases that ran observed failing on a scratch copy without dirtying the working tree
  (PL18: "Phase 1, pass 2"; Phase 2's: "Phase 2, pass 2"; Phase 3's: "Phase 3, pass 8", with PL21 in passes 6
  and 7; PL11: "Phase 4, pass 2").
* [x] 10-run before-fix and after-fix benchmark medians recorded in the Execution Record under the noise rule.
* [x] G10 repeat-race passed on this macOS machine and the native Linux host for all new lifecycle tests (Linux at
  `53f965b`: "Phase 5, steps 1 and 2"; this macOS machine: "Phase 3, pass 6", "pass 7" and "pass 8").
* [x] The R22 qualification of `TestLargeResultsFollowFrame` (isolated `stream-wide-64` and full 26-case parent)
  passes under `-race` with `GOMAXPROCS=2` at `-timeout=1140s` on the native Linux host, this macOS machine and the
  native Windows host (at `53f965b`: "Phase 5, steps 1 and 2").
* [x] `go doc -all` diff against `v0.2.1` ~~is empty across all exported packages~~ is as Phase 4 step 2 says (amended 2026-12-30; seven hunks at C, Phase 4 pass 2, 2026-12-31).
* [x] `make preflight` certifies C on all three OS roles; `verify` CI is green on C (C is `0d57bb1`:
  "Phase 5, steps 4–6 (2026-12-31): tag, push and proxy check").
* [x] ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0` annotated tag pushed on origin, peeled to C, and verified on `proxy.golang.org`; issue #2 closed
  ("Phase 5, steps 4–6" and "Phase 5, steps 4 and 5 gaps, and steps 7–9").
* [x] This PLAN marked `implemented` and `docs/README.md` updated.

## Execution Record

### Owner approval (2026-12-27)

On 2026-12-27 the owner chose, in answer to which work to start, "go-mcp-lib 0029 build (closes #2) (Recommended)",
the option described as "You approve its two PLANs; Phase 0 and the v0.2.2 fix build start". This records the owner's
approval of this PLAN and of
[0029-PLAN-optimise-owned-validation-passes.md](0029-PLAN-optimise-owned-validation-passes.md), and the owner's word to
start Phase 0 of this PLAN. This PLAN moves from `proposed` to `in-progress`. The second PLAN is approved (`accepted`)
and not started: it begins only after this PLAN's Phase 5 has published `v0.2.2`. The approval covers Phase 0 only
for now; the later phases run on the owner's `do phase N` word as the Prerequisites state. Commit, tag and push stay
the owner's.

Phase 0 has run (pass 1, below). The entries after it are pre-execution evidence from the 2026-12-26 assessment, at
`e069dea4`, run from scratch locations with nothing written to the working tree.

Record pass 2 (2026-12-26, records only): the owner's rulings on R21–R25 and R30 were applied; R31 was found by
reading (`dispatch.go:139` against go-sdk `conn.go:709-761`) and decided; part 4 moved to
[0029-PLAN-optimise-owned-validation-passes.md](0029-PLAN-optimise-owned-validation-passes.md). Plants PL19–PL25
replace PL17. No command was run against the tree.

Owner rulings, 2026-12-26 (after record pass 2): R31 "Add the reply ledger (Recommended)" and R45 "Two releases:
v0.2.2 then v0.2.3 (Recommended)". Phase 3 step 5 and step 8 were extended for the ledger (per-writer and
carrier-close legs, a streamable-HTTP reply-window leg, no clocks), and plants PL26–PL28 were added, one per writer
plus a request-ID false mark.

Record pass 3 (2026-12-26, records only): a missing-case record review of R21–R46 at `e069dea4` raised five cases
and two small gaps; every cite was re-verified at the same revision (no drift beyond the schema's `anyOf` count, 24
keywords, not 25). The owner's rulings, verbatim: case 1 "Bound the drain only (Recommended)"; case 2 and case 5 and
the small gaps "All recommended (Recommended)"; case 3 "Begin-to-mark entries (Recommended)"; case 4 "Ledger per
exchange (Recommended)". Applied here: Phase 0 premises and the stalled-DELETE baseline; Phase 2's `in-memory-hint`
leg and PL37; Phase 3 step 1 (drain-only bound, close-started mark, `clientCloseBoundFired`), step 2 (no-deadline
leg, margin recheck), step 5 rewritten (ledger on `Failure`, begin-to-mark counted entries, no `Forget`, JSON marked
in `finish`, SSE in `write`, exchange index for legacy sessions), step 6 (R24's ~1 MiB stalled write at the default
`WaitDelay`, `TestClientCloseIdleWaitsForCarrier`, the `legacy-across-exchanges` leg), step 8 (R47 and R48 legs) and
plants PL29–PL36 and PL38; G10, the `CHANGELOG.md` note, the Row-to-test map and Verification. The MADR is
`accepted`. No command was run against the tree.

### E1: Linux reproduction of the cleanup collision (2026-12-26)

* Command, on the native Linux host through `run-on-host --host <linux-alias> --race --with-git`:
  `env GOMAXPROCS=2 go test -race -count=1 -timeout 45s -run '^TestLargeResultsFollowFrame$/^stream-wide-64$' -v
  ./mcp/`. Exit 1, `FAIL github.com/maccavelli/go-mcp-lib/mcp 45.230s`.
* Output: `message_bound_live_test.go:180: FAIL large-results stream-wide-64: mcp: cancelled: operation cancelled`,
  then `panic: test timed out after 45s`, running `TestLargeResultsFollowFrame/stream-wide-64 (44s)`.
* Goroutines at the panic: the cleanup in `ServerSession.Shutdown` `select` (`subscriptions.go:409`, via
  `session.go:109` and `consumer_server_test.go:91`); `serverConnection.shutdown` in `c.sdk.Close()`
  (`subscriptions.go:476`) -> go-sdk `jsonrpc2.Connection.Close` -> `wait` (`conn.go:508`, `:480`); `observe` and its
  `Wait` goroutine (`subscriptions.go:102`, `:120`); one goroutine created by `handleAsync` (`conn.go:684`) running
  on another thread. No client goroutine remained: `ClientSession.Close()` had returned.
* Reading: the caller's context ended at 40 s (`t.Deadline() - 5s`), the cleanup's 5 s `Shutdown` bound could not
  return before the 45 s panic, and the server handler pipeline was still on CPU. Issue #2's mechanism, reproduced on
  the first run.

### E2: darwin CPU profile of the isolated subtest (2026-12-26)

* Command, on this macOS machine through `run-heavy --timeout 1800`: `env GOMAXPROCS=2 go test -race -count=1
  -timeout 900s -run '^TestLargeResultsFollowFrame$/^stream-wide-64$' -v -o <scratch>/mcp.test -cpuprofile
  <scratch>/cpu-mac.out ./mcp/`. Exit 0; `--- PASS: TestLargeResultsFollowFrame/stream-wide-64 (54.00s)`.
* `go tool pprof -top -cum`: 49.47 s of samples over 54.21 s; `__tsan_read` 21.36 s flat with no Go caller
  (`runtime._System`). Attributed race instrumentation (`racecalladdr`, 12.71 s) by caller: `jsontext` decode
  9.76 s, `jsontext` re-encode 1.47 s, `bufio.(*Reader).ReadByte` 0.03 s.
* Cumulative: `protocol.validateBinding` 8.72 s; `Server.outputValidation` 5.92 s; `CallToolResult.UnmarshalJSONFrom`
  4.62 s; `convertClientResult` 3.59 s; `ownedToolResult` 3.40 s; `finalResultCheck` 2.94 s; `ImageResult` 2.52 s;
  `assertDelivered` 2.22 s; go-sdk `internal/json.Unmarshal` 2.11 s.
* `internal/transporthandle` (focus): 2.05 s in total; `limits.check` 1.31 s, `frameReader.Read` 1.12 s,
  `frameWriter.write` 0.73 s, `limits.raw` 0.49 s, `RawResults.record` 0.40 s, `overValueCap` 0.17 s,
  `frameReader.line` 0.05 s.

### E3: Linux stream vs. HTTP JSON at 20 MiB (2026-12-26)

* Command, on the native Linux host through `run-on-host --host <linux-alias> --race --with-git` (queued 736 s
  behind another repository's `make race`; load average 3.2 when claimed): `env GOMAXPROCS=2 go test -race -count=1
  -parallel 1 -timeout 600s -run '^TestLargeResultsFollowFrame$/^(stream|http-json)-wide-64$' -v ./mcp/`. Exit 0,
  `ok github.com/maccavelli/go-mcp-lib/mcp 169.965s`.
* `--- PASS: TestLargeResultsFollowFrame/http-json-wide-64 (85.46s)`; `--- PASS:
  TestLargeResultsFollowFrame/stream-wide-64 (82.75s)`, one after the other (`-parallel 1`).
* Reading: the HTTP JSON path, which has no byte-by-byte framing loop, takes as long as the stream path; the stream
  cases are not stragglers because of framing. Both pass at HEAD when the budget allows.

### Phase 0, pass 1 (2026-12-27)

Run at `14b5fb9` (the 0029 records commit) on this macOS machine, the native Linux host and the native Windows
laptop, one heavy run per host. Scratch work was in a clone of HEAD outside the tree; nothing in the working tree
changed except these records.

1. Step 1: `git rev-parse HEAD` is `14b5fb9`; `git diff --name-only 54881b52 HEAD` names only `docs/` files; and
   `git diff --name-only e069dea4 HEAD` names only `docs/README.md` and the three 0029 records. No Go file changed
   since `e069dea4`, so no cite can have drifted in go-mcp-lib code.
2. Step 2 (re-ground): a Python check of 74 cites (go-mcp-lib at HEAD and go-sdk `v1.8.0` in the module cache; the
   module pins `v1.8.0`, `go.mod:7`) matched on 72. The two misses were my needles, not drift:
   `internal/transporthandle/http_server.go:367` is inside `responseGuard.write` (the signature is at `:360`, and the
   cited range `:367-405` is its body), and `mcp/live_pair_test.go:75` spells the margin `10*time.Second`. Line
   drift: none. The remaining cites (R2, R13, R24, R30, R31, R47, R48 reads, `consumerDeadline`, `hangGuard`,
   `TestLargeResultsFollowFrame`) were not each re-read; they stand on the empty Go diff since `e069dea4`.
3. Step 3: `TestMessageBoundSites` and `TestMessageBoundsKeepDefaults` pass at HEAD (exit 0); `limits.raw` keeps its
   `codec.DefaultBounds #1` and `codec.ValidateRaw #1` keys.
4. Step 4, E1-E3: carried forward (no Go change). Linux CPU profile of the isolated subtest on the native Linux host,
   `GOMAXPROCS=2 go test -race -count=1 -timeout 1140s -run '^TestLargeResultsFollowFrame$/^stream-wide-64$' -o
   <scratch> -cpuprofile <scratch>`: exit 0, 90.71 s; 92.27 s of samples; `__tsan_read` 41.34 s flat;
   `encoding/json/v2.Unmarshal` 15.10 s cum; `codec.Unmarshal` 12.70 s; `protocol.validateBinding` 12.41 s;
   `internal/transporthandle` focus: 1.88 s of 92.27 s (2.04%), `frameReader.Read` 1.73 s. Framing is about 2% on
   Linux, as about 4% on the macOS profile (E2).
   * R31 premise holds: `defer operation.finish()` (`mcp/dispatch.go:139`) runs when the handler chain returns, before
     go-sdk's `processResult` builds the reply (`conn.go:709`) and writes it (`:718`); `write` refuses once
     shutting down (`:750-761`).
   * Native Windows laptop: `go version` go1.27.5 windows/amd64; `go env CGO_ENABLED CC` is `1` and `gcc`;
     `gcc --version` runs (MinGW-W64). All through `run-on-host --need windows --race`, exit 0. R22 and R24 can run
     there.
   * R2 premise holds: `ioConn.Close` -> `rwc.Close` -> the carrier's reader close (go-sdk `transport.go:439-445`,
     `:811-816`), which is `frameReader.Close` for the stream carriers; for HTTP the go-sdk DELETE is made inside
     `streamableClientConn.Close` (`streamable.go:2774-2802`) and reaches `checkedRoundTripper` (`http_client.go:183-206`:
     a modern DELETE is answered locally, a legacy one forwarded).
   * R48 premise holds by reading: `streamableServerConn.Write` routes a reply by `requestStreams` to the POST that
     carried the ID (`streamable.go:1862`); a stateless exchange makes its own temporary session from `req.Context()`
     (`:405-440`), so its operation sees that exchange's `Failure`; a stateful session connects with the first POST's
     context (`:703`); legacy POSTs carry `Mcp-Session-Id` (`:2466`) and `ServerSession.ID()` returns the transport's
     session ID (`server.go:1606`).
5. Step 4, stalled DELETE (a scratch test at HEAD, a legacy-only go-sdk peer behind an `httptest` server that holds
   every DELETE until its context ends; the PLAN names the library's HTTP handler, the peer here is the go-sdk handler
   `TestLegacyHTTPSessionIdentity` uses, and only the DELETE hold matters): `go test -count=1 -run
   '^TestPhase0StalledDelete$' -v ./mcp/` exit 0. `Close()` took 5.001 s and returned `mcp: cancelled: connection
   terminated`, a `*TypedError` of kind `ErrCancelled`, `errors.Is(err, ErrTransport)` false, `ErrCancelled` true,
   `context.DeadlineExceeded` true; its cause is `Delete "<url>": context deadline exceeded` (go-sdk's 5 s DELETE bound).
   **This differs from the PLAN's expectation** (Phase 3 step 6, `stalled-delete`: kind `ErrTransport`, "close failed",
   "never `ErrCancelled`"). Cause: `ClientSession.Close()` returns `typed(ErrTransport, "close failed", err)`
   (`client.go:364-365`), but its deferred `s.transportFailure(...)` (`client.go:355`, `transport_lifecycle.go:26-43`)
   replaces that with the `Failure`'s recorded cause, and a `context.DeadlineExceeded` cause is classed `ErrCancelled`
   ("connection terminated").
6. Step 5, red for R14: scratch `TestPhase0ClientCloseBlockedPipe` (a byte relay between the client and a real server over
   `io.Pipe`: after the `tools/call` frame it reads exactly one byte of the next frame, the cancellation, and stops;
   the caller cancels; `Close()` runs in a goroutine): exit 0 with the line `Close() still blocked after 30s
   observation window (red)`, then `Close returned after pipes closed: mcp: transport error: connection terminated`.
   The 30 s window is a scratch observation, not a product bound; the committed test uses `hangGuard(t)`.
7. Step 6, pre-fix `-race` baseline on the native Linux host, `GOMAXPROCS=2 go test -race -count=1 -timeout 1140s -run
   '^TestLargeResultsFollowFrame$' -v ./mcp/`: exit 0, `ok ... 431.837s`, no `DATA RACE`. All 26 subtests
   passed. Slowest: `stream-wide-64` 101.92 s, `http-json-wide-64` 84.48 s, `stream-blob-64` 33.35 s,
   `http-sse-blob-16` 32.99 s; `stream-audio-64` 27.02 s; the rest 22.4-30.8 s (`http-sse-*` and `http-json-*`
   included). The full per-subtest timings are in the scratch log.

**Phase 0 exit criterion: ~~not met as written; stopped for the owner.~~ Met 2026-12-27:** the only miss, the
stalled-DELETE premise, was resolved by the owner's ruling (deviation entry "Phase 0, stalled-DELETE leg restated"
below); no blocker remains. *Original pass-1 wording follows.* Met: no blocker among the cites; line numbers
re-grounded (no drift); the pre-fix `ClientSession.Close()` hang reproduced; Linux `-race` timings recorded; the
tree holds no source edits. Not met: the stalled-DELETE premise.

What moved and which rows it touches. Today's stalled-DELETE `Close()` returns `ErrCancelled` wrapping
`context.DeadlineExceeded`, not the `ErrTransport` "close failed" the PLAN and MADR R13 (amended) assume. R13's
outcome ("returns what `v0.2.1` returns") still holds, but the PLAN's stated shape of that result is wrong in two
places: the `stalled-delete` leg's "never `ErrCancelled`" check, and PL30's detection ("fails with `ErrCancelled`"):
a bound that wrongly fires before go-sdk's DELETE bound returns the same kind and cause as today's correct result,
so the error alone cannot tell PL30's broken build from the fixed one. The leg would have to tell them apart by
`clientCloseBoundFired` (`stoodDown == true` on the correct build, never reported or `false` on the broken one) and
by the error's message ("connection terminated" from `transportFailure`, against the bound's "close incomplete"). The owner decides
how R13's `stalled-delete` outcome and PL30 are restated before Phase 1 runs. No code was changed.

### Deviation, 2026-12-27: Phase 0, stalled-DELETE leg restated

Found: Phase 0 pass 1, step 5 (the stalled-DELETE scratch run, log `delete.log`): `Close()` after 5.001 s returns
`ErrCancelled` ("connection terminated") wrapping `context.DeadlineExceeded`. Cause: `client.go:355` defers
`transportFailure`, which maps a deadline cause to `ErrCancelled`, replacing the `ErrTransport` "close failed" built at
`client.go:364-365`. Pre-existing at `v0.2.1`; no code changed.

Owner ruling (2026-12-27), verbatim: "Restate the leg to today's error (Recommended)".

Applied: R13's `stalled-delete` outcome (MADR amendment of the same date) and Phase 3 step 6's `stalled-delete` leg now
expect `ErrCancelled` ("connection terminated") wrapping `context.DeadlineExceeded`; the earlier `ErrTransport` "close
failed" / "never `ErrCancelled`" expectation is struck through, not erased. PL30 is restated to be detected through
`clientCloseBoundFired` (`stoodDown == false`) and the message ("close incomplete" against "connection terminated"),
because the error kind and cause are the same on the broken and the fixed build. R13's rule (an idle close returns the
carrier's own result, as `v0.2.1` does) is unchanged. Files added to scope: none. Phase 0 exit criterion: met
(2026-12-27, see Phase 0 pass 1).

### Phase 1, pass 1 (2026-12-27)

Run at `3afe946` plus this pass's two new benchmark files, on this macOS machine only (`run-heavy`; the gates and the
benchmarks on one host). The owner's 2026-12-27 approval chose the option described as "Phase 0 and the v0.2.2 fix
build start"; the coordinator briefed this pass on that word. No production file changed.

1. Step 1: `internal/transporthandle/stream_bench_test.go` (new) adds `BenchmarkStreamFrameRoundTrip1MiB` and
   `BenchmarkStreamFrameRoundTrip20MiB`. Each builds one guarded direction wired as `transport.IO` wires it (a
   `frameWriter` and a `frameReader`, each with its own `Failure`, `Era` and `RawResults`) over one `io.Pipe` at a
   64 MiB frame (`AllowLargeFrames: true`), and times one `frameWriter.Write` -> `frameReader.Read` round trip of a
   modern `tools/call` response of exactly 1 MiB or 20 MiB carrying one image block (`b.ReportAllocs()`,
   `b.SetBytes`). A round trip is an error when either side fails or when the frame delivered is not the frame sent
   (length, first and last 64 bytes), so an FA21 oversize reply that replaces the response fails the benchmark.
2. Step 2: `mcp/stream_large_bench_test.go` (new) adds `BenchmarkStreamLargeImageCall`: one `CallTool` round trip
   returning a 5 MiB `mcp.ImageResult` at a 16 MiB frame on both ends, `b.ReportAllocs()`. The warm-up call checks the
   image arrives byte for byte (`AsImageContent`); each timed call checks the error, `isError` and one content block.
   Note: `streamEnds` (`mcp/oversize_test.go:51-64`) takes `*testing.T`, so the benchmark repeats its wiring
   (`transport.IO` over two `io.Pipe` pairs) in a local helper rather than editing a file outside this phase's scope;
   the transport path is the same.
3. Step 3, baseline: `run-heavy --label mcplib-0029-p1-bench -- env GOWORK=off go test -run '^$' -bench
   BenchmarkStream -benchmem -count 10 ./internal/transporthandle ./mcp` to `<scratch>/bench-0029-phase1.log`: exit 0
   (both packages `ok`, 42 s). `python3 -B scripts/bench_medians.py <scratch>/bench-0029-phase1.log`: exit 0, every
   benchmark 10 samples, no `NOISY` line:

   | Benchmark | ns/op (spread) | B/op (spread) | allocs/op (spread) |
   | :--- | ---: | ---: | ---: |
   | `BenchmarkStreamFrameRoundTrip1MiB` | 13,484,622.5 (2.4%) | 21,262,728.5 (0.0%) | 303 (1.0%) |
   | `BenchmarkStreamFrameRoundTrip20MiB` | 271,144,203 (3.4%) | 547,402,860 (0.0%) | 348 (1.7%) |
   | `BenchmarkStreamLargeImageCall` | 423,802,812.5 (2.8%) | 725,845,573 (2.7%) | 4,024.5 (1.7%) |

   Non-race, darwin/arm64, default `GOMAXPROCS`. The 20 MiB framing round trip runs at about 77 MB/s and allocates
   about 26 times its frame per round trip.
4. Step 4, PL18 (R5), on a scratch clone of HEAD with the benchmark file copied in and `streamBenchFrameLimit` set to
   16 MiB: `env GOWORK=off go test -run '^$' -bench BenchmarkStreamFrameRoundTrip -benchtime 1x -benchmem
   ./internal/transporthandle` exit 1. The 1 MiB case passed; the 20 MiB case failed with
   `stream_bench_test.go:103: FAIL stream round trip 20971520 bytes: delivered 102 bytes, sent 20971521:
   "{\"error\":{\"code\":-32603,\"message\":\"result exceeds the transport frame limit\"},\"i"`, then `FAIL` and `exit
   status 1`. Caught.
5. Step 5, gates (this macOS machine):
   * G1 `make pre-add-check` (queued itself through `run-heavy`, 416 s): exit 0. `unit.runtime: 3197 tests passed;
     13 packages accounted`, `lint.runtime: 0 issues`, `unit.generator: 636 tests passed; 12 packages accounted`,
     `lint.generator: 0 issues`, every gofmt and vet leaf `pass`.
   * G6 `make inventory-check`: exit 0 (`gate inventory: all cases pass`). `tools/test-inventory.json` unchanged, as
     the Scope states (it lists no benchmark).
   * G8 `make check-records`: exit 0 (`pass records`); `make markdownlint`: exit 0 (`Linting: 70 files`, `Summary:
     0 issues`), both run after this entry was written.
   * G9 `env GOWORK=off GOPROXY=off go mod tidy -diff` in `.` and in `cmd/mcpgen`: exit 0 and exit 0; `git diff
     --exit-code e069dea4 -- go.mod go.sum cmd/mcpgen/go.mod cmd/mcpgen/go.sum`: exit 0.

Phase 1 exit criterion: met. The benchmarks compile and run cleanly; the 10-run baseline medians are recorded with
every spread at or under 3.4% (the 0028 K3 rule allows 10%); PL18 caught; G1, G6, G8 and G9 exit 0.

### Deviation, 2026-12-27: Phase 1, benchmark wiring copied instead of built over `streamEnds`

Found in the Phase 1 pass 1 code review: PLAN Phase 1 step 2 says `BenchmarkStreamLargeImageCall` runs "over
`streamEnds`". `streamEnds` (`mcp/oversize_test.go:51-64`) takes `*testing.T`, which a benchmark cannot supply, and
changing it would edit a file outside Phase 1's scope. Decision: the benchmark keeps its own local helper
(`streamLargePair`) that repeats the same wiring (`transport.IO` over two `io.Pipe` pairs with one shared `*Limits`).
The reviewer confirmed the wiring matches `streamEnds` exactly (`transport.IO` copies the `*Limits`). Files added to
scope: none. The MADR is unchanged: no decision or asserted fact moves.

### Phase 1, pass 2 (2026-12-27)

Run at `3afe946` plus pass 1's files and this pass's edits, on this macOS machine only (`run-heavy`). Owner approval:
the owner's 2026-12-27 answer "Yes, all v0.2.2 phases (Recommended)" covers every v0.2.2 phase of this PLAN, not Phase 0
only; the Owner approval entry's narrower wording (Phase 0, later phases on "do phase N") is superseded by it. Pass 2
fixes the code review's findings; no production file changed.

1. Important (`stream_bench_test.go`, round trip): only a read error released the pipe, so a writer that refused before
   writing (a recorded failure, or a `limits.check` rejection) left `Read` blocked forever (the reviewer saw `fatal
   error: all goroutines are asleep - deadlock!` with no FAIL line). Fixed: `streamBenchPair` keeps the `*io.PipeWriter`
   and the writer goroutine calls `CloseWithError(err)` on it when `Write` fails, so the reader returns that error and
   the benchmark fails as `FAIL stream round trip <n> bytes: write: <err>`.
2. Minor (`stream_bench_test.go`): the payload was all `"A"` and only the length plus 128 bytes were compared. The frame
   body is now a deterministic varied pattern of 64 JSON-safe characters (`streamBenchAlphabet`, index `(i*7+i/61)`),
   and the delivered frame is compared in full with `bytes.Equal`. Medians re-recorded (below): ~~they moved by about 2%
   or less, inside the spreads.~~ *Corrected 2026-12-27 (Phase 2 pass 1, delta review):* the 20 MiB framing ns/op
   moved 1.8% (spread 2.6%) and the end-to-end ns/op 0.1% (spread 1.9%), inside their spreads, but the 1 MiB framing
   ns/op moved 3.8% (13,484,622.5 to 13,994,385.5), beyond its 3.3% spread. B/op and allocs/op moved 0.3% or less.
3. Minor (`mcp/stream_large_bench_test.go`): `context.Background()` at the two connects and the calls is replaced by
   `streamLargeDeadline(b)`, which mirrors `consumerDeadline` (the binary's timeout less 5 s, the whole timeout when
   that leaves nothing, else 10 minutes; `testing.B` has no `Deadline` method, so it reads the `test.timeout` flag),
   so a later-phase stall fails with a named FAIL instead of hanging. It is a hang guard, never a speed assertion.
4. Records: the wiring deviation above; `internal/transporthandle/stream_bench_test.go` added to Phase 2's Scope row
   (it calls `newFrameReader` at `:43`); a Phase 4 step 1 note that `scripts/bench_medians.py` merges samples across
   logs, so each log is summarised separately.
5. Baseline re-record: `run-heavy -- env GOWORK=off go test -run '^$' -bench BenchmarkStream -benchmem -count 10
   ./internal/transporthandle ./mcp` to `<scratch>/bench-0029-phase1-pass2.log`: exit 0. `python3 -B
   scripts/bench_medians.py <that log>`: exit 0, no `NOISY` line. These supersede pass 1's table:

   | Benchmark | ns/op (spread) | B/op (spread) | allocs/op (spread) |
   | :--- | ---: | ---: | ---: |
   | `BenchmarkStreamFrameRoundTrip1MiB` | 13,994,385.5 (3.3%) | 21,262,632.5 (0.0%) | 303 (1.0%) |
   | `BenchmarkStreamFrameRoundTrip20MiB` | 276,095,078.5 (2.6%) | 547,402,880 (0.0%) | 348 (1.4%) |
   | `BenchmarkStreamLargeImageCall` | 424,266,034.5 (1.9%) | 725,848,454.5 (2.7%) | 4,037 (2.4%) |

6. Plants, on a scratch clone of HEAD with the pass-2 benchmark file copied in (`-benchtime 1x -timeout 60s`):
   * PL18 (frame limit 16 MiB): exit 1; the 1 MiB case passed; the 20 MiB case failed with `FAIL stream round trip
     20971520 bytes: delivered 102 bytes, sent 20971521: "{\"error\":{\"code\":-32603,\"message\":\"result exceeds the
     transport frame limit\"},\"i"`. Caught.
   * Writer-failure plant (`writer.failure.Fail(errors.New("planted writer failure"))` before the first write): exit 1;
     both cases failed with `FAIL stream round trip <n> bytes: write: planted writer failure`, no deadlock. Caught.
7. Gates (this macOS machine):
   * G1 `make pre-add-check`: the first run (exit 1) failed in `unit.generator` `TestRepairA11ActualProduct` with
     `qualify: source changed during qualification` because this pass edited this PLAN while the gate ran; no code
     failure. Re-run with the tree untouched: exit 0 (398 s; `unit.runtime: 3197 tests passed`, `lint.runtime: 0
     issues`, `lint.generator: 0 issues`). Recorded as a pass-2 process finding: do not edit records during G1.
   * G6 `make inventory-check`: exit 0 (`gate inventory: all cases pass`).
   * G9 `go mod tidy -diff` in `.` and `cmd/mcpgen`: exit 0 and exit 0; `git diff --exit-code e069dea4 -- go.mod go.sum
     cmd/mcpgen/go.mod cmd/mcpgen/go.sum`: exit 0.
   * G8 `make check-records`: exit 0 (`pass records`); `make markdownlint`: exit 0 (`pass markdown`), both run after
     this entry was written (the entry's own text is not touched by a later gate).

Phase 1 exit criterion (unchanged): met after pass 2.

### Phase 2, pass 1 (2026-12-27)

Run at `0b3f473` plus this pass's edits, on this macOS machine only (`run-heavy`; gates, plants and the repeat-race on
one host). Owner approval: "Yes, all v0.2.2 phases (Recommended)" (2026-12-27). Nothing was staged or committed.

1. Phase 1 delta-review minors, folded in first:
   * `mcp/stream_large_bench_test.go` (added to Phase 2's Scope row, dated): `streamLargePair` registers the cleanup
     (client session, server session, all four pipe ends) right after the client transport is built, and a failed
     `transport.IO`, `NewClient` or `client.Connect` closes the pipes and drains `ready` before `b.Fatal`. Seen on a
     scratch clone with `client.Connect` given a cancelled context: exit 1 in 0.58 s with `--- FAIL:
     BenchmarkStreamLargeImageCall` / `stream_large_bench_test.go:141: mcp: cancelled: operation cancelled`, no hang
     (line 141 is the helper's call site; `b.Helper`).
   * Phase 2's Scope row: `newFrameReader` is called at `stream_bench_test.go:51`, not `:43` (struck and corrected).
   * Phase 1 pass 2 item 2: the 1 MiB ns/op moved 3.8%, beyond its 3.3% spread (struck and corrected).
   * Phase 4 step 1: gate on `bench_medians.py`'s exit status, not `go test`'s `ok`; confirmed by reading
     `testing/benchmark.go` (go1.27.5 `processBench`, `:741-772`: each later `-count` iteration is a new `B` with no
     parent, and a failure only prints `--- FAIL`).
2. Step 1, `internal/transporthandle/stream.go`: `frameReaderBufferSize(bounds, sse, hint)` (R4 option b:
   `clamp(limit / 16, 4 KiB, 4 MiB)` of the frame limit, or the event limit on SSE; a positive hint caps it at
   `max(16, hint)`); `newFrameReader` keeps its signature (the five other call sites and `stream_bench_test.go` are
   unchanged, R26) and calls the new `newSizedFrameReader(..., hint)`, which only `http_server.go:389` calls, with
   `len(frame)`. `frameReader.line` reads stream lines with `ReadSlice('\n')` (accumulating on `bufio.ErrBufferFull`)
   and SSE lines in `eventLine`, scanning the buffered window with `bytes.IndexByte` for `\n` and `\r` and peeking
   (with a refill) after a `\r` that ends the window. Both check `count + len(chunk) > remaining` before keeping a
   chunk, trim one `\r` on stream lines and map a non-empty EOF to `io.ErrUnexpectedEOF`. `frameWriter.write` scans
   with `bytes.IndexByte(rest, '\n')`, appends whole chunks, copies at most `capacity - len(pending)` bytes before
   marking `oversized`, skips an oversized frame's rest without copying, and reports the same offsets as the byte loop
   (the `\n`'s index, or one past it for a refused request).
3. Step 2, R8 and R19: `frameWriter.write` scans `overValueCap(frame)` once and calls the new
   `limits.checkScanned(frame, era, true, valueCapChecked)` (`era.go`); `check` is `checkScanned(..., false)`.
   `limits.raw` gains a variadic `valueCapChecked ...bool` so its two other callers (`era_http.go:99`,
   `http_server.go:158`, outside this phase's Files) are unchanged, and its `codec.DefaultBounds` / `codec.ValidateRaw`
   calls stay in `limits.raw` (PLAN step 2 named `rawChecked` only as an example). An oversize reply is a new frame and
   is scanned by `check`.
4. Test hooks (zero cost when nil, `atomic.Pointer` so a leaked goroutine never races a test): `overValueCapScanned`
   (`policy.go`, the R8 counter step 2 names) and `frameReaderBuilt` (`stream.go`), told each reader's mode and buffer
   size, so `TestFrameReaderBufferScaling` sees the reader each constructor path builds inside `Connect` or
   `RoundTrip`. The second hook is not named in the PLAN; it is the white-box instrumentation step 2 allows, applied to
   R26's per-path legs, in a file already in scope. No decision or file list changes.
5. Step 3, `internal/transporthandle/stream_bulk_test.go` (new; one `FAIL` line per case, continuing):
   * `TestFrameReaderBufferScaling` (R4, R26): 11 size cases checked through `frameReaderBufferSize`,
     `newSizedFrameReader` and `newFrameReader`; legs `io` (16 MiB frame, 1 MiB), `stdio` (this test binary
     re-executed as a stdio server at a 2 MiB frame, 128 KiB, reported on its stderr), `command` (`cat` child, 8 MiB,
     512 KiB), `http-client` (8 MiB event limit, 512 KiB, not the frame's 256 KiB), `legacy-get` (2 MiB event, 128 KiB)
     and `in-memory-hint` (a 100-byte SSE event through `responseGuard.write` under a 16 MiB event limit: at most
     100 bytes).
   * `TestStreamFramingBulkBoundaries` (R6, R9, R11) at a 512-byte frame, each read case over a whole and a
     one-byte-per-read source: exact `\n`, exact with `\r\n`, `frame + 1`, `frame` + `\r\n` (over), two frames,
     empty stream, partial line at EOF alone and after a frame; a 20,000-byte, a 64 KiB and a 64 KiB + 1 line at a
     64 KiB frame (4 KiB buffer); writer splits (whole, split, `\r\n` split across writes, one byte per write), exact,
     exact with `\r\n`, `frame` + `\r\n` replaced (as the byte loop did), an oversized response replaced then the next
     frame sent (one write, two writes, three chunks), an oversized request refused at `len + 1` then the next frame
     sent, and a rejected frame reporting its own newline's offset.
   * `TestStreamBulkMarkerAllowance` (R7): a marked notification of `frame + rawMarkerAllowance` stripping to the frame
     is sent stripped; one byte more is `ErrLimit`; with an existing `_meta`, a stripped frame of exactly the limit is
     sent and one whose stripped length is `frame + 1` (read inside the allowance) is `ErrLimit`.
   * `TestStreamSSEBulkCRSplitAcrossBuffer` (R10): a 4 KiB buffer with its last byte `\r` and the refill starting
     `\n`; a bare `\r` and a `\n` there; the same bytes in one chunk; each at an event limit of exactly its bytes
     (passes) and one less (`ErrLimit`, through the main check and through the `\r\n` peek's check).
   * `TestOutboundValueCapRunsOnce` (R8): one scan per outbound stream frame, one on an oversize reply, one on an
     inbound frame, one in `limits.message`.
   * First run: one `FAIL fixture: event is 101 bytes, want 100` (my fixture arithmetic); the event is now a 93-byte
     padded response, exactly 100 bytes. Then exit 0.
6. Step 4: the five tests registered in `tools/test-inventory.json` after `TestInboundValueBound`; `make
   inventory-check` exit 0 (`gate inventory: all cases pass`).
7. Step 5, plants, by a scratch harness on a clone of HEAD with this pass's files copied in; a control run of every
   named test passed first, and a build failure does not count as a catch:
   * PL01 (`bufio.NewReaderSize(source, 4096)`): exit 1, `FAIL buffer-size frame-4MiB: built reader buffer 4096, want
     262144` and the same for every other size and constructor path. Caught.
   * PL37 (`_ = hint` in place of the hint cap): exit 1, `FAIL buffer-size hint-100: frameReaderBufferSize = 1048576,
     want 100`, and `TestFrameReaderBufferScaling/in-memory-hint` failed. Caught.
   * PL02 (`count+len(chunk) >= remaining`): exit 1, `FAIL read exact-lf/whole: transport: frame or event limit
     exceeded`. Caught.
   * PL03 (`capacity := w.limits.frame`): exit 1, `FAIL marker-at-allowance: ... (0 bytes sent): part 0: transport:
     outbound message exceeds the transport frame limit`. Caught.
   * PL04: the first attempt (passing `false` from `frameWriter.write`) left a variable unused, a build failure, so not
     a catch; re-planted in `limits.raw` (`scanned := ... && false`): exit 1, `FAIL value-cap outbound: overValueCap
     ran 2 times on one outbound stream frame, want 1`. Caught.
   * PL05 (`w.pending = nil` without `w.oversized = false`): exit 1, `FAIL oversize-response-then-frame: ... part 0:
     transport: outbound message exceeds the transport frame limit`. Caught.
   * PL06 (`Peek(min(1, r.reader.Buffered()))`, no refill): exit 1, `FAIL sse crlf-split: delivered 4198 bytes ...,
     want 4197 bytes`, and `FAIL sse crlf-split limit+1 (event limit 4199): want ErrLimit, got <nil>`. Caught.
   * PL12 (`io.EOF` for a non-empty partial stream line): `TestStreamFramingBulkBoundaries` exit 1, `FAIL read
     partial-eof/whole: want ErrInterrupted wrapping io.ErrUnexpectedEOF, got <nil>`; `TestG08PredecodeGuards` exit 1,
     `guards_test.go:64: FAIL incomplete stdio frame accepted: <nil>`. Caught.
   * PL13 (`codec.ValidateRaw(body, codec.DefaultBounds())` called from `checkScanned`): `TestMessageBoundSites` exit
     1, `FAIL sites: unreviewed internal/transporthandle/era.go limits.checkScanned codec.ValidateRaw #1 bounds
     "codec.DefaultBounds()"`. Caught.
8. Step 6, gates, one `run-heavy` job on this macOS machine (queued 232 s behind another job; 1,802 s), each exit 0:
   * G1 `make pre-add-check` (401 s): `unit.runtime: 3212 tests passed; 13 packages accounted`, `lint.runtime: 0
     issues`, `unit.generator: 636 tests passed`, `lint.generator: 0 issues`. No record was edited while it ran.
   * G2 `make coverage-check` (406 s): `internal/transporthandle 1729/1938 89.2%`; `pass coverage.runtime`, `pass
     coverage.generator`.
   * G3 `make race` (819 s): `race.runtime: 3212 tests passed under -race`, `race.generator: 636 tests passed under
     -race`.
   * G4 `make conformance`, G5 `make generate-check`, G6 `make inventory-check`, G7 `make gate-selftest` and `make
     cicd-inspect`: exit 0 each.
   * G9 `env GOWORK=off GOPROXY=off go mod tidy -diff` in `.` and `cmd/mcpgen`: exit 0 and exit 0; `git diff
     --exit-code e069dea4 -- go.mod go.sum cmd/mcpgen/go.mod cmd/mcpgen/go.sum`: exit 0.
   * Repeat-race for the new tests (the `command`, `stdio` and `legacy-get` legs start goroutines and child processes):
     `env GOWORK=off GOMAXPROCS=2 go test -race -count=50 -run '^(TestFrameReaderBufferScaling|...|TestOutboundValueCapRunsOnce)$'
     ./internal/transporthandle`: exit 0, `ok ... 109.120s`, no `DATA RACE`.
   * G8 `make check-records` and `make markdownlint`: run after this entry was written (results in the hand-back; the
     entry's text is not touched by a later gate).
   * Smoke: `go test -run '^$' -bench BenchmarkStream -benchtime 1x -benchmem` exit 0 in both packages (single samples,
     not a measurement; Phase 4 measures).
9. R29: no new test asserts elapsed time; every wait is a bounded child run (`commandGuard`) or a synchronous call.
10. Re-grounded for Phase 3 (line drift, meaning kept): `frameReader.Close` is now `stream.go:103-106` (was `:64-67`);
    `frameWriter.write` is `stream.go:423-507`, its `checkScanned` call `:487` and its carrier write `:497`; the
    envelope decode Phase 3's stream mark follows is `era.go:220` (was `:212`), inside `limits.checkScanned`
    (`era.go:215`). `http_server.go` line numbers are unchanged (one line edited at `:389`).

Phase 2 exit criterion: met, subject to G8 (run next). No blocker; R4, R6–R11, R19 and R26 tested; PL01–PL06, PL12,
PL13 and PL37 caught on a scratch clone; G1–G7 and G9 exit 0.

### Phase 2, pass 2 (2026-12-27)

Run at `0b3f473` plus pass 1's files and this pass's edits, on this macOS machine only (`run-heavy`; gates, plants and
the repeat-race on one host). Owner approval: "Yes, all v0.2.2 phases (Recommended)" (2026-12-27). Pass 2 fixes the
Phase 2 code review (FIX REQUIRED: two Importants, one Minor). Nothing was staged or committed.

1. Important, R6 (`stream.go`, `frameReader.line`): `bufio.Reader.ReadSlice('\n')` keeps reading until it sees a `\n`,
   a full buffer or EOF, so a peer that went over the limit and then stalled left the read blocked before the
   `count + len(chunk) > remaining` check ran. The reviewer's probe (600 bytes over an `io.Pipe` against a 512-byte frame,
   pipe held open) was still blocked after 2 s, while HEAD's byte loop and the SSE `eventLine` returned `ErrLimit` at
   once. That contradicted step 1 ("`ErrLimit` as soon as `count > remaining`") and the doc comment. Fixed: the stream
   line now scans the buffered window as `eventLine` does (one `Peek(1)` refill only when nothing is buffered, then
   `Peek(Buffered())` and `bytes.IndexByte` for `\n`), checks `count + len(window) > remaining` (or `count + end + 1`)
   before keeping any byte, and never reads the source again once the byte past the limit is buffered. Exact
   accounting, one-`\r` trimming and `io.ErrUnexpectedEOF` on a non-empty EOF are unchanged.
2. Pin for item 1: `TestFrameReaderLimitBeforeNextRead` (new, registered in `tools/test-inventory.json` after
   `TestStreamFramingBulkBoundaries`). Its `stallSource` returns its chunks one per `Read`; a `Read` after the last chunk
   is the read a stalled peer would block, so it logs `FAIL ... the reader read again after the over-limit bytes` and
   returns an error instead of blocking. No goroutine, no clock. Legs, each whole and one byte per read: a stream line
   of exactly `frame + 2` bytes (the first over-limit byte), a stream line of 600 bytes (the reviewer's case), an SSE
   line of exactly `event + 1` bytes and an SSE line of 605 bytes; each must return `ErrLimit` with no further read.
3. Important, R9 (`stream.go`, `frameWriter.write`): "skip without growing `w.pending`" had no test. Fixed in
   `TestStreamFramingBulkBoundaries`: a 2,048-byte response at a 512-byte frame with a `RawResults` (capacity 601 =
   `frame + rawMarkerAllowance`) is written in parts, crossing the capacity inside one write
   (`oversize-pending-one-write`: 1,500 + 300 + 248 bytes) and across writes (`oversize-pending-across-write`: 200 +
   700 + 500 + 648 bytes); after every part `len(w.pending)` must be at most the capacity and, once oversized, equal the
   frame's first 601 bytes (the prefix `oversizeHead` reads); then the newline and the next frame send the oversize
   reply and that frame, leaving `pending` empty and `oversized` false.
4. Minor (`policy.go`, `era.go`): the variadic `valueCapChecked ...bool` on `limits.raw` is replaced by a **named type**,
   `type capScan bool`, with the constants `scanValueCap` and `valueCapScanned`. `limits.raw(body, scan capScan)` and
   `limits.checkScanned(body, era, outbound bool, scan capScan)` take exactly one; `check` passes `scanValueCap`,
   `frameWriter.write` passes `valueCapScanned` only after its own scan found the frame under the cap, and the two
   outside callers, `era_http.go:99` and `http_server.go:158`, now pass `scanValueCap`. A stray argument, a missing one
   and a typed `bool` are build errors (checked below). `era_http.go` and `http_server.go:158` are added to Phase 2's
   Scope row (dated). `limits.raw` keeps its name and its `codec.DefaultBounds` / `codec.ValidateRaw` calls (R19).
5. Follow-ups, recorded and not fixed (outside R8's wording, which covers the outbound stream frame's duplicate
   `overValueCap` only): (a) `frameWriter.emit` checks a notification with `w.limits.message(body)` and then `w.write`
   checks the same frame again (`overValueCap` plus strict JSON twice per emitted notification); (b) `http_client.go:222`
   and `:225` scan the same body twice. Both belong to a later record.
6. Records: a dated deviation entry below (step 1's `ReadSlice` wording, annotated in place); step 5 and the exit
   criterion list PL39–PL41; the Row-to-test map's R6 and R9 rows name the new test, legs and plants; the Scope row adds
   the two `limits.raw` callers; the MADR's Decision Outcome part 1 and rows R6 and R9 carry dated amendments (mechanism
   and tests only; no decision changes); both `docs/README.md` rows note the pass.
7. Plants, by a scratch harness on a clone of HEAD with this pass's files copied in; a control run of every named test
   passed first (exit 0 each), and a build failure does not count as a catch. Phase 2's plants re-run against the
   rewritten code (PL02, PL04, PL12 and PL13 re-targeted to the new text), plus the new ones:
   * PL01: exit 1, `FAIL buffer-size frame-4MiB: built reader buffer 4096, want 262144`. Caught.
   * PL37: exit 1, `FAIL buffer-size hint-100: frameReaderBufferSize = 1048576, want 100`. Caught.
   * PL02 (`count+end+1 >= remaining` in the stream line): exit 1, `FAIL read exact-lf/whole: transport: frame or event
     limit exceeded`. Caught.
   * PL03: exit 1, `FAIL marker-at-allowance: ... (0 bytes sent): part 0: transport: outbound message exceeds the
     transport frame limit`. Caught.
   * PL04 (`scan = scanValueCap` where the writer sets `valueCapScanned`): exit 1, `FAIL value-cap outbound:
     overValueCap ran 2 times on one outbound stream frame, want 1`. Caught.
   * PL05: exit 1, `FAIL oversize-response-then-frame-writes: ... part 1: transport: outbound message exceeds the
     transport frame limit`. Caught.
   * PL06: exit 1, `FAIL sse crlf-split: delivered 4198 bytes ..., want 4197 bytes`. Caught.
   * PL12 (`io.EOF` for a non-empty partial stream line): `TestStreamFramingBulkBoundaries` exit 1, `FAIL read
     partial-eof/whole: want ErrInterrupted wrapping io.ErrUnexpectedEOF, got <nil>`; `TestG08PredecodeGuards` exit 1,
     `FAIL incomplete stdio frame accepted: <nil>`. Caught.
   * PL13: `TestMessageBoundSites` exit 1, `FAIL sites: unreviewed internal/transporthandle/era.go limits.checkScanned
     codec.ValidateRaw #1 bounds "codec.DefaultBounds()"`. Caught.
   * PL39 (R6, pass 1's `ReadSlice` line restored): exit 1, `FAIL limit-before-read stream-first-byte-over/whole: the
     reader read again after the over-limit bytes, a read a stalled peer would block`, and the same for every stream
     leg; the SSE legs passed (`eventLine` is unchanged). Caught.
   * PL40 (R9, append every chunk while oversized): exit 1, `FAIL oversize-pending-one-write: part 1: pending grew to
     901 bytes, past the capacity 601`. Caught.
   * PL41 (R9, append the whole chunk instead of `chunk[:room]`): exit 1, `FAIL oversize-pending-one-write: part 0:
     pending grew to 1500 bytes, past the capacity 601`. Caught.
   * Minor, build checks (`go build ./internal/transporthandle` must fail): a stray argument, `era_http.go:99:43: too
     many arguments in call to bounds.raw`; a missing one, `not enough arguments in call to bounds.raw`; a typed bool,
     `cannot use bool(len(body) > 0) (value of type bool) as capScan value`. Each caught. The harness's first version
     passed an untyped comparison (`len(body) > 0`), which Go assigns to any bool-kinded type, so it compiled: a wrong
     expectation in the harness, corrected to a typed `bool`, not a product gap.
8. Gates, one `run-heavy` job on this macOS machine (queued 273 s behind other jobs; 535 s), each exit 0; no record
   was edited while it ran:
   * G1 `make pre-add-check` (400 s): `unit.runtime: 3213 tests passed; 13 packages accounted`, `lint.runtime: 0
     issues`, `unit.generator: 636 tests passed`, `lint.generator: 0 issues`.
   * G6 `make inventory-check`: `gate inventory: all cases pass`.
   * The changed package's tests: `env GOWORK=off go test -count=1 ./internal/transporthandle` (3 s) and the same under
     `-race` (21 s).
   * Repeat-race for Phase 2's tests, the new one included: `env GOWORK=off GOMAXPROCS=2 go test -race -count=50 -run
     '^(TestFrameReaderBufferScaling|TestStreamFramingBulkBoundaries|TestFrameReaderLimitBeforeNextRead|...|TestOutboundValueCapRunsOnce)$'
     ./internal/transporthandle`: `ok ... 110.136s`, no `DATA RACE`.
   * G9 `env GOWORK=off GOPROXY=off go mod tidy -diff` in `.` and `cmd/mcpgen`: exit 0 and exit 0; `git diff
     --exit-code e069dea4 -- go.mod go.sum cmd/mcpgen/go.mod cmd/mcpgen/go.sum`: exit 0.
   * G8 `make check-records` and `make markdownlint`: run after this entry was written (results in the hand-back; the
     entry's text is not touched by a later gate).
   * G2–G5 and G7 were not re-run for this pass (the brief's pass gates are G1, the inventory check, the changed
     package's tests, the repeat-race, the plants, G8 and G9); pass 1 ran them, and the coordinator's pre-push run
     covers the whole tree.
9. R29: no new test asserts elapsed time; the stall pin is a source that reports the read instead of blocking.

Phase 2 exit criterion: met after pass 2, subject to G8 (run next). No blocker; R4, R6–R11, R19 and R26 tested, with
R6's stall case and R9's pending bound now pinned; PL01–PL06, PL12, PL13, PL37 and the new PL39–PL41 caught on a scratch
clone; G1, G6 and G9 exit 0 this pass, G2–G5 and G7 from pass 1.

### Deviation, 2026-12-27: Phase 2, stream line scan replaces `ReadSlice`

Found (Phase 2 code review, R6): step 1 named `r.reader.ReadSlice('\n')` for the stream line, but `ReadSlice` reads
until a `\n` or a full buffer, so it cannot return `ErrLimit` "as soon as `count > remaining`" when the peer stalls
after the limit; the step's own requirement and its named mechanism conflict. Decision (the brief for pass 2, under the
owner's approval of every v0.2.2 phase): keep the requirement and scan the buffered window, as the SSE path already
did. Step 1's wording is annotated; no file is added to the phase beyond those in pass 2 item 4.

### Phase 3, pass 1 (2026-12-27)

Run at `e521376` plus this pass's edits, on this macOS machine only. Owner approval: "approve all v0.2.2 phases"
(2026-12-27). Nothing was staged or committed. **The pass stopped at a premise that does not hold** (stop rule:
unexpected state); the gates, the plants, G10 and the R22 qualification were not run.

1. Re-grounding (Phase 2 pass 1 item 10 carried forward; Go files unchanged since `e521376`): `ClientSession.Close`
   `mcp/client.go:353-368`; `serverConnection.shutdown` `mcp/subscriptions.go:417-483`; `guarded`
   `mcp/dispatch.go:125-173`; the tool bridge `mcp/tools.go:129-152`; `outputValidation` `mcp/middleware.go:66-107`;
   `frameReader.Close` `internal/transporthandle/stream.go:103-106`; `responseGuard.write` and `finish`
   `internal/transporthandle/http_server.go:360-406`, `:513-556`. Meaning unchanged.
2. **Blocker: no operation can learn its request ID at the pinned go-sdk.** R31, R47 and R48 begin each non-listen
   operation's reply-ledger entry in `beginOperation` under the operation's request-ID key (MADR R31 "registers its ID
   key (`subscriptions.go:169`)", R47 "`beginOperation` begins one entry for each non-listen operation that has a
   request ID"). The key comes only from `request.(interface{ GetID() jsonrpc.ID })` (`mcp/subscriptions.go:161` at
   `e521376`), whose comment at `:159-160` already says the baseline has no such accessor. Evidence: the module pins
   `github.com/modelcontextprotocol/go-sdk v1.8.0` (`go.mod:7`), and a search of that module (non-test files) for
   `GetID()` finds nothing; go-sdk keeps the ID in its unexported `idContextKey` (`mcp/server.go:2010`), which no
   caller outside go-sdk can read. So `op.expected` is always empty, no entry is ever begun, and R30's wait has nothing
   to wait on. Observed: in a non-race run of this pass's tests, the R30 grace leg and the R31 reply-window legs over
   `transport.IO` and modern streamable HTTP all reported `shutdown reached "before-sdk-close" first` (no pending
   entry), and the client got `mcp: transport error: connection terminated` / `mcp: tool call error: request failed`
   instead of the result (log `p3-mcp-1.log` in the pass's scratch directory). Not a regression: at `e521376` R3's
   window delivers no reply either (R30's finding). Not checked by Phase 0, whose premise list covered R2, R31's
   ordering and R48's routing, not the ID's availability.
3. Built before the blocker was found (uncommitted, in the working tree; not gated, no plant run):
   * R2, R13, R14, R15 (`mcp/client.go`): `Close()` runs once under `sync.Once`; the SDK close runs in a goroutine;
     a `shutdownLimit` `context.AfterFunc` asks `Failure.AbortUnlessCloseStarted()` (under the failure's lock) and
     either aborts (`Failure.Finish` with a `transporthandle.Error` "client close incomplete", returning
     `operationError(ctx, ErrTransport, "close incomplete", …)` at once) or stands down and waits;
     `clientCloseBoundFired` hook. Close-started marks: `frameReader.Close` on the three stream carriers only (a new
     `carrier` field; HTTP SSE readers also close and must not set it), and both DELETE paths of
     `checkedRoundTripper`.
   * R23 (`mcp/tools.go`, `mcp/middleware.go`, `mcp/dispatch.go`): the three boundaries.
   * R17, R18, R25: `consumerBudget` / `consumerDeadline` with `TestConsumerDeadlineMargin`; `largeResultsSlots` with
     `TestLargeResultsSlots`.
   * The ledger, marks and exchange index (`internal/transporthandle/replies.go`, `failure.go`, `stream.go`,
     `http_server.go`) and `mcp/subscriptions.go`'s entry set, `awaitReplies` and two shutdown hooks, as step 5
     describes; they compile and their unit tests pass, but no operation begins an entry (item 2).
   * Tests: `mcp/close_bound_test.go`, `mcp/close_bound_windows_test.go`, `mcp/pipeline_cancel_test.go`,
     `internal/transporthandle/replies_test.go`. `go vet` exit 0 for `./mcp ./internal/transporthandle` on darwin, and
     with `GOOS=windows` and `GOOS=linux CGO_ENABLED=0`.
4. One non-race run on this macOS machine (`go test -count=1 -timeout 600s -run
   '^(TestClientClose|TestServerShutdownAfterAbortedCall|TestServerPipelineStopsAfterCancel|TestConsumerDeadlineMargin|TestLargeResultsSlots)'
   -v ./mcp`, exit 1): PASS `TestClientCloseBoundedOnBlockedPipe` (5.00 s), `TestClientCloseConcurrentIdempotent`,
   `TestClientCloseBoundedOnCommandPipe` (10.10 s), `TestClientCloseIdleWaitsForCarrier/child-ignores-stdin-eof`
   (5.07 s) and `/child-outlives-bound` (5.08 s), `TestServerShutdownAfterAbortedCall/expiry` (5.05 s), all three
   `TestServerPipelineStopsAfterCancel` legs, `TestConsumerDeadlineMargin`, `TestLargeResultsSlots`. FAIL: `grace`,
   `reply-window-stream`, `reply-window-modern-http` (item 2); `legacy-across-exchanges` and `stalled-delete` failed in
   their fixture (`client protocol versions rejected`: a client's `ProtocolVersions` must include the modern revision,
   `internal/transporthandle/era.go:110-112`, so the next pass reaches a legacy session through the client's era cache,
   as a client does after one legacy negotiation). `TestReplyLedgerMarksWrittenOrClosed` and
   `TestReplyKeyMatchesWireID` passed (`go test -count=1 -run … ./internal/transporthandle`, exit 0).
5. Found while building, to record as deviations when the pass resumes (no decision taken here):
   * R23's `guarded` boundary skips `subscriptions/listen`: `EndSubscription` ends a listen through the same
     operation context, and that end is its ordinary completion.
   * Step 8's third R23 leg cannot be built as written: a user middleware's result is converted and checked inside its
     own link (`restoreMiddlewareResult`, `mcp/middleware_bridge.go:419`), so a result `finalResultCheck` would reject
     never reaches it. The leg built uses `prompts/get` (outside the structured-content boundary) and is pinned by the
     outcome the boundary changes: `ErrCancelled` instead of the result.
   * Step 1's bound result: `operationError` with an ended context returns the message "operation cancelled"
     (`mcp/errors.go:127-132`), so "close incomplete" is not the message; the abort cause "client close incomplete"
     sits in the chain, and PL30 is detected by the `stalled-delete` leg's message "connection terminated" and the
     abort cause's absence.
   * `TestClientCloseBoundedOnCommandPipeWindows` cannot enter `tools/test-inventory.json`: the inventory is shared by
     every OS, and a test absent or skipped on one fails the accounting (`scripts/gate_common.py:243-270`).
6. Decision needed (put to the owner by the coordinator): how R31, R47 and R48 get a request ID, or what replaces
   them. Until then Phase 3's exit criterion is not met. *Ruled 2026-12-27; see "Phase 3, deviation (2026-12-27)".*

### Phase 3, deviation (2026-12-27)

Found: Phase 3 pass 1, item 2. R31, R47 and R48 began each reply-ledger entry in `beginOperation` under a request ID
read through `request.(interface{ GetID() jsonrpc.ID })` (`mcp/subscriptions.go:161` at `e521376`). The pinned go-sdk
`v1.8.0` (`go.mod:7`) declares no `GetID()`; the ID sits in its unexported `idContextKey` (`mcp/server.go:2010`). No
entry was ever begun, so R30's grace leg and R31's reply-window legs failed (`p3-mcp-1.log` in pass 1's scratch
directory). Not a regression: at `e521376` R3's window delivers no reply either. Phase 0 did not check the premise.

Owner ruling (2026-12-27), verbatim: "options 1 and 2 both. … put all focus on getting us on go-sdk 1.9.1 now."
Option 1 (this record): the guarded transport begins the entries from the calls its readers decode, and shutdown
waits on the connection's ledger, with HTTP exchanges indexed under `ServerSession.ID()`. Option 2: a go-sdk `v1.9.1`
bump, which brings `Request.GetID`, runs in parallel under its own record and may land before `v0.2.2`.

Decided in the MADR (record pass 4): R49 (where and when entries are begun, the wait, concurrency), R50 (the key is
go-sdk's own reading of the ID, through `jsonrpc.DecodeMessage`; every ID form), R51 (batches, notifications, client
responses), R52 (a call go-sdk never answers, duplicate in-flight IDs, calls read during the wait), R53 (when the bump
lands, the transport stays the only source; `GetID` is not used for the ledger), R54 (dependency API premises are
checked in the pinned module source). R30, R31, R47 and R48 are amended; no row is open and the MADR stays accepted.

Applied here: Phase 0 step 4 gains the dependency-premise check (R54); Phase 3 gains a re-ground before step 1 of the
next pass; step 5's two bullets that began entries in `beginOperation` are struck and replaced (server-carrier mark in
`Server.Connect`, stream begin in `frameReader.frame()`, HTTP begin in `serve`, go-sdk key function, session-only
index, `AwaitReplies`, pass 1's `mcp`-side entry set removed); step 6's reply-window legs assert "awaiting replies"
first; step 8 gains legs `server-begin`, `listen-excluded`, `http-begin`, `notification-and-response`, `legacy-batch`,
`reader-reused-id`, `duplicate-in-flight` and `await`, and `TestReplyKeyMatchesWireID` is extended; PL24 and PL35 are
restated and PL43–PL48 added (PL42 is R23's, below); G10's `./internal/transporthandle` pattern adds `TestReplyKey`; the Row-to-test map,
Verification and the exit criterion follow. Files added to the phase: `mcp/server.go`.

Pass 1's other findings (item 5), each recorded with its resolution:

* R23's `guarded` boundary skips `subscriptions/listen` (MADR R23 amended; step 4 annotated; leg
  `listen-ended-normally` or a named existing listen test; PL42).
* Step 8's third R23 leg cannot use a user middleware (`restoreMiddlewareResult`, `mcp/middleware_bridge.go:419`); it
  runs over `prompts/get`, observed as `ErrCancelled` instead of the prompt's result (MADR R23 amended; step 8
  annotated).
* The client close bound's result reads "operation cancelled", not "close incomplete" (`operationError`,
  `mcp/errors.go:127-132`); tests assert the kind, `context.DeadlineExceeded` and the abort cause "client close
  incomplete" in the chain, and PL30 is detected by `stoodDown == false`, the message and the abort cause (MADR R13
  and R14 amended; step 1, step 6's `stalled-delete` leg and PL30 annotated).
* `TestClientCloseBoundedOnCommandPipeWindows` stays out of `tools/test-inventory.json`, which every OS shares
  (`scripts/gate_common.py:268-270`); its `--- PASS` is quoted from the native Windows `make race` log (MADR R24
  amended; step 7 and step 8 annotated).
* The legacy fixtures (`legacy-across-exchanges`, `stalled-delete`) failed with `client protocol versions rejected`:
  a client's `ProtocolVersions` must include the modern revision (`era.go:110-112`). They reach a legacy session
  through the client's per-origin era cache (`Client.cachedEra`, `mcp/client.go:213-220`, `:256`), seeded in package
  `mcp` as a client holds it after one legacy negotiation (MADR R13 and R48 amended; step 6 annotated).

Pass 1's uncommitted code stays in the tree for pass 2, which changes it to step 5 as amended; nothing was staged or
committed by this record pass. The next pass is Phase 3 pass 2.

### Phase 3, deviation (2026-12-27, record pass 5: delta review against go-sdk `v1.9.1`)

Found: the go-sdk `v1.9.1` bump (record 0032) was ruled to ship first, alone, as `v0.3.0`, and a delta review of the
MADR against `v1.9.1` raised two cases (MADR, "Owner rulings, 2026-12-27 (delta review ...)"). Evidence: on `v1.9.1` a
2026-07-28 or later stream session sends no reply to a call cancelled by `notifications/cancelled`
(`go-sdk@v1.9.1 mcp/transport.go:281`, `:724-734`, `:902-904`), so the ledger entry is never marked; `v1.9.1` decodes
request IDs with `UseNumber`, so 9007199254740993 is exact and R50's hard-coded table and PL45's 2^53 + 1 case fail
after the bump. Both are cites from the owner-ruling record, to be re-read in the module source in pass 2's re-ground
(R54); nothing was run for this record pass.

Owner rulings (2026-12-27), verbatim: "Cancel ends the entry (Recommended)" (R55: the server-carrier stream reader
ends the oldest pending entry for the cancel's `requestId`, keyed by R50, on both pins; a test leg per pin; plants
PL49–PL52; amends R52 and R53; R56 records HTTP as out of scope) and "Compute keys with the pinned decoder
(Recommended)" (R50 reworded; the table's keys are computed by the pinned decoder; PL45 keeps `1.0`, `1e0`, `1.5`,
`-0`). Release renumbering (owner ruling, the bump first as `v0.3.0`): this PLAN ~~`v0.2.2`~~ `v0.3.1`, the second PLAN
~~`v0.2.3`~~ `v0.3.2`, R45 and R5 amended; 0030 and 0031 move to `v0.4.0`.

Applied here: the amendment block before "Goal"; Phase 3's re-ground list (rebase onto the 0032 commit, the `v1.9.1`
cites, go-sdk issue #1370); step 5's cancel bullet; step 8's legs, `TestServerShutdownAfterCancelledCall` and the
computed key table; step 9's PL45 amendment and PL49–PL52; the Row-to-test map (R50, R52, R55, R56) and the exit
criterion; every release mention outside the Execution Record struck and renumbered. The Execution Record's earlier
entries keep the old version numbers as written. Phase 3 pass 2 rebases onto the 0032 commit; its uncommitted pass 1
code is rebased with it, not discarded. Files added to the phase: none beyond pass 1's list (the cancel handling is in
`internal/transporthandle/stream.go` and `replies.go`; the new test is in `mcp/close_bound_test.go`). No row is open.

### Phase 3, deviation (2026-12-29, record pass 6: OC1 and OC2 ruled)

Found: Phase 3 pass 2, OC1 and OC2 (below). Owner rulings (2026-12-29), verbatim: OC1 "Keep it, document and pin
(Recommended)"; OC2 "Fix the client before v0.3.0". Decided in the MADR (record pass 6): R55 amended (OC1) and R57 to
R61 (OC2).

Applied here:

* `mcp/operations.go` gains `omitLegacyRequestMeta`, a sending middleware `mcp/client.go`'s `NewClient` installs: on a
  session whose negotiated revision is not modern it removes the three library `_meta` members from a request.
* New tests: `TestServerShutdownCancelledStillRunning` (`mcp/shutdown_cancelled_test.go`),
  `TestLegacySessionCarriesNoRequestMeta` and `TestEraLegacyRevisionInMetaRoutesModern`
  (`mcp/legacy_meta_test.go`), each in `tools/test-inventory.json`.
* Step 8's `legacy-across-exchanges` leg runs as written, through the library client.
* Plants, each on a scratch copy:
  * PL53 (R55): `Shutdown` discards go-sdk's close error -> `TestServerShutdownCancelledStillRunning` fails.
  * PL54 (R57): the middleware is not installed -> the legacy legs and `legacy-across-exchanges` fail.
  * PL55 (R58): the members are removed on every session -> `modern-unchanged` fails.
  * PL56 (R60): all `_meta` is removed on a legacy session -> the caller-member assertions fail.
  * PL57 (R57): only the protocol version is removed -> the legacy legs fail.
  * PL58 (R61): the predicate requires a modern revision -> `TestEraLegacyRevisionInMetaRoutesModern` fails.
  * PL59 (R59): once one legacy session has sent, all are legacy -> `one-client-both-eras` fails.
* Files added to the phase: `mcp/legacy_meta_test.go`, `tools/test-inventory.json`, this record's MADR.

**Case table, extended (rows 1 to 17 are pass 2's, below; row 9 is now decided).**

| # | Condition | Outcome | Test |
| --- | --- | --- | --- |
| 9 | Cancel in flight; handler still returning when the shutdown closes go-sdk | `ErrTransport`, "connection is closing" (OC1, kept); ~~**open: OC1b, pass 3**~~ `Shutdown` waits for the record of that error (R62) | ~~none yet~~ `TestServerShutdownCancelledStillRunning` |
| 18 | Legacy session over HTTP: a request | no library `_meta` member; caller's others kept | `TestLegacySessionCarriesNoRequestMeta/http` |
| 19 | Legacy session over a stream (`IO`, `Stdio`, `Command` share the client path) | the same | `.../stream` |
| 20 | Modern session | all three members, unchanged | `.../modern-unchanged` |
| 21 | Cached legacy revision for a server that speaks modern (the session stays legacy) | as row 18 | `.../http`, `legacy-across-exchanges` |
| 22 | One client, a legacy and a modern session, interleaved | each by its own revision | `.../one-client-both-eras` |
| 23 | Caller sets a library member, `progressToken` or its own key | library member: as rows 18 and 20; the rest sent | `.../http`, `.../stream`, `.../modern-unchanged` |
| 24 | During `Connect` (`server/discover`, `initialize`): no negotiated revision yet | untouched | every leg connects |
| 25 | A notification | untouched | existing progress tests |
| 26 | A foreign client's legacy `_meta` revision (mixed request) | routed modern, 400 `-32022`, unchanged | `TestEraLegacyRevisionInMetaRoutesModern` |

### Phase 3, deviation (2026-12-29, record pass 7: OC1b ruled)

Found: Phase 3 pass 3 (below). Owner ruling (2026-12-29), verbatim: "Shutdown waits for close (Recommended)". Decided
in the MADR (row R62). Applied here:

* `mcp/subscriptions.go`: `serverConnection.shutdown` waits for `c.done` after go-sdk's `Close`, ended by the existing
  expiry path; a test-only hook `shutdownBeforeWaitRecorded` in `finish`, beside the two R31 hooks.
* `TestServerShutdownCancelledStillRunning` also has, per era, `wait-held` and `wait-held-past-bound`, which hold the
  record back with the hook, so they do not depend on scheduling.
* Plant PL60 (R62): remove the wait -> the `wait-held` legs fail.
* `TestServerShutdownCancelledStillRunning` and `TestLegacySessionCarriesNoRequestMeta` join G10's `./mcp` pattern.

### Phase 3, pass 2 (2026-12-29)

Resumed after a stop: the first run of this pass was paused mid-work by the owner. Run at `fb7357a` plus the
uncommitted pass 1 and pass 2 edits, on this macOS machine only. Nothing was staged or committed. **The pass stopped on
two cases (OC1, OC2 below)**; the gates, the remaining plants, G10 and the R22 qualification were not run.

**Re-ground (go-sdk `v1.9.1`).** `go build ./...` and `go vet ./...` exit 0.

1. A `2026-07-28` stream session drops the reply of a cancelled call (`internal/jsonrpc2/conn.go:486`,
   `mcp/transport.go:724`), so R55 is needed and holds.
2. IDs decode with `UseNumber` (`internal/jsonrpc2/messages.go:199-201`), so R50's keys are computed, not written out.
3. go-sdk issue #1370: `case err == nil` precedes `case ctx.Err() != nil` (`mcp/transport.go:310`, `:321`). No R14 or
   R24 leg expects a failure on a call whose reply arrived; both pass.
4. `Request.GetID` exists (`mcp/shared.go:766-767`). R53 stands, and PL48 is now applicable.

**Built by the first run of this pass:** `TrackReplies` in `Server.Connect`; `replies.go` as step 5 describes
(`replyKey`, `observeInbound` with R55, `AwaitReplies`); the step 8 legs; `replies_server_test.go`;
`mcp/shutdown_cancelled_test.go`. Its scratch logs show 37 plants caught; PL21, PL48 and PL49b have no result there;
none of this is gate evidence. `tools/test-inventory.json` is not yet updated.

**Tests run on resume.** `go test -run 'TestReply|TestLegacyBatch' ./internal/transporthandle` exit 0. `go test -run
'^(TestClientClose|TestServerShutdown|TestServerPipelineStopsAfterCancel|TestConsumerDeadlineMargin|TestLargeResultsSlots|TestCancelledCall)'
./mcp` exit 1: one failure, `TestServerShutdownAfterAbortedCall/legacy-across-exchanges` (OC2).

**Case table.** An inbound call's reply entry goes none -> pending -> ended (reply written, call cancelled, or carrier
closed). A shutdown waits until no entry is pending or its 5 s bound ends.

| # | Condition | Outcome | Test |
| --- | --- | --- | --- |
| 1 | Notification, client response, `null` ID, or listen | no entry | `listen-excluded`, `notification-and-response` |
| 2 | In flight, context live, completes within the bound | reply delivered, `Shutdown` nil | `grace` |
| 3 | Reply ready, not yet written | shutdown waits; reply delivered | `reply-window-stream`, `-modern-http`; `legacy-across-exchanges` (OC2) |
| 4 | In flight past the shutdown bound | `ErrCancelled`, carrier closed | `expiry` |
| 5 | Context ended before an owned pipeline boundary | `ErrCancelled` at that boundary | `TestServerPipelineStopsAfterCancel` |
| 6 | Client: reply ready and the caller's context ended | the reply wins | `TestReplyBeatsEndedContext` (0032 U36) |
| 7 | Cancel before its call, after its reply, or with no usable ID | ends nothing, not remembered | `cancel-nothing`, `cancel-then-late-reply` |
| 8 | Cancel in flight; handler returned before the shutdown | entry ended, `Shutdown` nil | `TestServerShutdownAfterCancelledCall` |
| 9 | Cancel in flight; handler still returning when the shutdown closes go-sdk | **OPEN (OC1)** | none |
| 10 | Cancel with two pending calls of one ID | ends the oldest only | `cancel-reused-id` |
| 11 | Duplicate ID in flight | two entries; reply ends one, carrier close the other | `TestReplyDuplicateInFlight` |
| 12 | Carrier closed or session ended with entries pending | all end; later begins are ended | `closed` |
| 13 | HTTP exchange returns | leaves the session index | `TestReplyAwait/retired-exchange` |
| 14 | Cancel read by a client carrier, or over HTTP | ends nothing (R56) | `cancel-nothing` |
| 15 | Client close: bound ends before the carrier's close starts | abort, `ErrCancelled` | `TestClientCloseBoundedOnBlockedPipe`, `...OnCommandPipe` |
| 16 | Client close: carrier's close already started | waits; the carrier's own result | `TestClientCloseIdleWaitsForCarrier` |
| 17 | Repeated or concurrent close | one result | `TestClientCloseConcurrentIdempotent` |

**OC1 (row 9), undecided.** Cancel a call, then `Shutdown` while its handler has not yet returned: `Shutdown` returns
`ErrTransport` "connection terminated", wrapping go-sdk's "connection is closing", on both eras (29 or 30 of 30 runs in
a scratch probe). A hook-free probe at `fb7357a` without this phase's code returns the same error in most of 300 runs,
so it is not a regression. R55 says a later reply is "delivered or refused as go-sdk decides" but does not say what
`Shutdown` returns; its test passes only because a `synctest.Wait` lets the handler's response path finish first.

**OC2 (row 3, legacy), a premise that does not hold.** A library client on a legacy session stamps `_meta`
`protocolVersion` on its calls (`mcp/operations.go:21-34`); the library's HTTP handler routes any such POST as modern
(EI06, `internal/transporthandle/era_http.go`) and answers 400 "Unsupported protocol version". So step 6's fixture for
`legacy-across-exchanges` (a library client with a seeded era cache) cannot make its warm-up call. A scratch probe
reproduces it at `fb7357a` and at `e521376` (go-sdk `v1.8.0`): it predates this phase and the bump. It reaches a user
whose client cached a legacy revision for an origin that now runs this library's server.

### Phase 3, pass 3 (2026-12-29)

Run at `fb7357a` plus the uncommitted Phase 3 edits, on this macOS machine only. Nothing was staged or committed.
**The pass stopped at a premise that does not hold, before any product code** (stop rule; program rules).

1. Recorded: the OC1 and OC2 rulings (MADR record pass 6, rows R57 to R61, R55's note; the deviation entry above).
2. OC1's pin, written as `TestServerShutdownCancelledStillRunning` (`synctest` bubble; the handler held until
   `Shutdown` is blocked in go-sdk's `Close`), failed intermittently: `go test -count=2000 -run
   '^TestServerShutdownCancelledStillRunning$' ./mcp` exit 1, 7 `Shutdown returned <nil>` (5 on `2026-07-28`, 2 on
   `legacy`). The same test on a clone of `fb7357a` without this phase's code: 5 (4 and 1).
3. Cause: `serverConnection.shutdown` returns `s.transportFailure(c.closeErr)` (`mcp/subscriptions.go`), and go-sdk's
   `Close` returns no error here; "connection is closing" is the connection's `writeErr`, which only `Wait` returns and
   `serverConnection.observe` records on the `Failure` through `c.finish`. `Shutdown` does not wait for `observe`.
   `observe` is unchanged from `fb7357a`. On a scratch copy whose `shutdown` waits for `c.done` (bounded by the same
   context) before returning, the same 4,000 runs gave 0 `nil` results. No other test was run on that copy.
4. The unfinished test is out of the tree (the file is as pass 2 left it). Not done: OC2's tests and client fix, the
   legacy leg, PL21/48/49b, the inventory, R22, and every Phase 3 gate. The names R57 to R61 and the deviation entry
   give for tests and plants are planned, not present.

**OC1b (open), for the owner.** (a) Recommended: `shutdown` waits for `c.done` within its 5 s context, so `Shutdown`
always reports `ErrTransport` in this case; a small change to `mcp/subscriptions.go`, to be run against the module's
tests, with the pin kept strict. (b) Keep the code; R55 records that the result is `ErrTransport` or, rarely, `nil`,
and the pin accepts both and rejects `ErrCancelled`; it then pins only that the 5 s bound is not hit. (c) Change
`Shutdown` to return `nil` here always (discard the write refusal of a cancelled call); changes what HEAD mostly
returns and needs care not to hide other write failures.

### Phase 3, pass 4 (2026-12-29)

Run at `fb7357a` plus the uncommitted Phase 3 edits. Nothing was staged or committed. **Phase 3 is not finished: the
Linux repeat-race fails on two legs built in passes 1 to 3.** Hosts: this macOS machine, the Linux machine, the second
Windows laptop.

**Built.** `serverConnection.shutdown` waits for the record of go-sdk `Wait`'s error (R62) and the client's sending
middleware `omitLegacyRequestMeta` omits the library `_meta` members on legacy sessions (R57 to R61). Test-only hook
`shutdownBeforeWaitRecorded`. Tests: `TestServerShutdownCancelledStillRunning`, `mcp/legacy_meta_test.go`; the
inventory gains 19 tests. R61's test also reads the supported list, because go-sdk's legacy handler answers the same
400 `-32022` (PL58 was not caught without it). Two unchecked `within` results in `mcp/close_bound_test.go`, from an
earlier pass, failed `errcheck` in the first pre-add run and are now assigned to `_`.

**Red, then green.**

* OC1, `go test -count=4000 -run '^TestServerShutdownCancelledStillRunning$' ./mcp` before the wait: the four
  `wait-held` legs failed 4,000 of 4,000, the two unheld legs 7 and 5 times. After: exit 0.
* OC2, before the middleware: the `http`, `stream` and `one-client-both-eras` legs and
  `legacy-across-exchanges` (at its warm-up call) failed. After: exit 0 on this machine.

**Plants,** scratch copies: PL07 to PL10, PL14 to PL16, PL19 to PL20, PL22 to PL36, PL38 and PL42 to PL60 each failed
on a test assertion or, for PL08, a data race report; PL21 on the Windows laptop failed `command-pipe-windows` ("still
blocked when the hang guard ended").

**Gates.**

| Check | Result |
| --- | --- |
| `go test ./...`, this machine | exit 0 (run outside `run-heavy`, by mistake) |
| `go test -v ./mcp ./internal/transporthandle`, Windows | exit 0; `TestClientCloseBoundedOnCommandPipeWindows` PASS |
| `make check-records markdownlint` | exit 0 |
| `make pre-add-check`, this machine | first run exit 2 (the two `errcheck` lines); second run exit 0: 3,299 runtime and 639 generator tests, lint 0 issues |
| R22, full and `stream-wide-64`, three hosts | all six exit 0, 26 of 26 subtests in each full run, no data race |
| `-race -count=50`, `GOMAXPROCS=2`, Linux | `./internal/transporthandle` ok; `./mcp` **FAIL** |

R22 and the Windows test run predate the two test-only edits (R61's assertion and the `errcheck` lines).

**The failure.** In the 50-repeat run, `TestServerShutdownAfterAbortedCall/legacy-across-exchanges` failed 50 times
(`close_bound_test.go:526`: the client got "connection terminated", first hook "awaiting-replies", want the 2 MiB
result) and `TestClientCloseIdleWaitsForCarrier/stalled-delete` 12 times (`:863`: `Close` returned "transport error:
close failed" wrapping the DELETE's `context deadline exceeded`, not `ErrCancelled`). Isolated, `-race -count=5`:
5 and 1 failures on this tree, 5 and 2 on a copy without R62's wait, so R62 does not cause them. Neither leg had run
on Linux before. Not checked: without `-race`. Unproven reading of the first: the 2 MiB reply under `-race` outlasts
`Shutdown`'s 5 s bound (each failing run takes 6 to 7 s), which would let a wall clock decide the leg.

**Not run:** `-race -count=50` on this machine; G2 to G7 and G9.

### Phase 3, pass 5 (2026-12-29)

Run at `fb7357a` plus the uncommitted Phase 3 edits. Owner approval, verbatim: "Pass 5: diagnose and fix
(Recommended)". Nothing was staged or committed. **One of the two failures is fixed; the other needs a decision, so
Phase 3 is not finished.** Pass 4's reading (the 2 MiB reply outlasting `Shutdown`'s 5 s bound) is wrong for both.

**Diagnosis** (the Linux machine, `-race -count=4`, timed logging on a scratch copy).

1. `stalled-delete`: go-sdk's `Close` returns the DELETE's deadline error while the session's `Wait` goroutine
   records the same error on the `Failure`. `closeResult` reads the `Failure` at once. Read after the record:
   `ErrCancelled` "connection terminated". Read before it: `ErrTransport` "close failed" (3 of 4 runs). Goroutine
   order decides, not a clock; the same read is in `v0.2.1`'s `Close`.
2. `legacy-across-exchanges`: the server wrote the whole 2 MiB reply and `Shutdown` returned `nil` with its context
   live. The client's GET stream then ended, its reopen was answered 404 about 0.2 s later, and FA37b (record 0016)
   failed the session while the client was still reading the POST reply (4 of 4 runs). The client's reopen backoff
   against its own read time decides. Forced on a scratch copy without `-race`: holding the reply's body until the
   404 is seen fails with the same error; holding the reopen until the call returns passes.

**Case table, extended** (timing states; rows 1 to 26 above).

| # | Condition | Outcome | Test |
| --- | --- | --- | --- |
| 27 | Client close: DELETE fails; `Wait`'s error recorded before the result is read | `ErrCancelled`, "connection terminated" | `stalled-delete` |
| 28 | The same; record not yet made when go-sdk's `Close` returns | the same; the close waits (R63) | `stalled-delete-record-held` |
| 29 | Carrier close returns no error; record pending | waits, same result | the idle close legs |
| 30 | Drain bound aborts | no wait for the record (R14) | `TestClientCloseBoundedOnBlockedPipe` |
| 31 | Legacy client has read a reply before the reopen's 404 | delivered; session then expires (FA37b) | `legacy-across-exchanges` (this order only) |
| 32 | Legacy client still reading a written reply at the reopen's 404 | **OPEN (OC3)** | `legacy-across-exchanges` fails |

**Built (rows 27 to 29).** `ClientSession.recordEnd` records `Wait`'s error and closes `recorded`; `closeResult` waits
for it. Test-only hooks `clientBeforeWaitRecorded` and `clientCloseAwaitingRecord`. Leg
`stalled-delete-record-held`. Red before the wait: "Close returned before go-sdk Wait's error was recorded" and the
Linux failure's own error. After: every `TestClientClose` test passes on this macOS machine. The case rows were added
after the edit, not before it.

**OC3 (row 32), for the owner.** (a) Recommended: the client, on a reopen 404, refuses new requests but lets the POST
exchanges already in flight finish reading before the session fails; amends FA37b; a client change with in-flight
tracking, bounded by each caller's context. (b) No product change: the leg holds the reopen until the call returns,
and R48 is narrowed to the server writing the reply; a slow legacy client can still lose a delivered reply when the
server ends its session. (c) The library's server answers a reopen for a session it has shut down with 405, not 404,
so the client goes idle (FA37c) and reads its reply; needs a list of ended sessions, and helps only against this
library's server. `legacy-across-exchanges` is unchanged and fails on Linux under `-race` until this is ruled.

**Gates.**

| Check | Host | Result |
| --- | --- | --- |
| `-race -count=50`, `GOMAXPROCS=2`, `^(TestClientClose\|TestServerShutdown\|TestServerPipelineStopsAfterCancel\|TestLegacySessionCarriesNoRequestMeta\|TestReply)` | Linux | `./internal/transporthandle` ok; `./mcp` exit 1: only `legacy-across-exchanges`, 50 of 50; every other leg 50 of 50, both `stalled-delete` legs included; no data race |
| `make pre-add-check` | this macOS machine (`run-heavy`) | exit 0: 3,300 runtime and 639 generator tests, lint 0 issues |
| `go test -count=1 ./mcp ./internal/transporthandle` | Windows | exit 0 |
| `make check-records markdownlint` | this macOS machine | exit 0 |
| PL61 (R63), scratch copy, `-count=5` | this macOS machine | `stalled-delete-record-held` failed 5 of 5 ("Close returned before go-sdk Wait's error was recorded") |

Not run this pass: the earlier plants, the R22 qualification, `-race -count=50` on this macOS machine.

**One unexplained variant.** In the 50-repeat run, 49 `legacy-across-exchanges` failures read "connection
terminated" and 1 read "tool call error: request failed". A further logged run of that leg alone, 100 repeats, gave
"connection terminated" wrapping the reopen's 404 all 100 times, so the variant's error chain was not captured.

### Phase 3, pass 6 (2026-12-29)

Run at `fb7357a` plus the uncommitted Phase 3 edits. Owner ruling on OC3, verbatim: "Let in-flight requests finish
(Recommended)" (MADR R64, amending 0016 FA37b). Nothing was staged or committed.

**Case table, decided before any code or test of this pass** (rows 32 and before above; row 32 is closed by these).

| # | Condition (legacy HTTP client; the reopen was answered 404) | Outcome | Test leg |
| --- | --- | --- | --- |
| 33 | No operation in flight | session fails at once, as before | `TestClientLegacyGetStreamReopen404EndsSession` |
| 34 | Operations in flight finish OK | each gets its result; then the session fails as expired; no DELETE | `ok` |
| 35 | An in-flight call is answered with a JSON-RPC error | the call returns that error; the others are delivered | `error-reply` |
| 36 | An in-flight POST is dropped before its headers | that call alone fails; the others are delivered | `post-dropped` |
| 37 | An in-flight POST is answered 404 | that call alone fails, wrapping session-missing; the others are delivered | `post-404` |
| 38 | A new operation after the 404 (call, probe, notification) | `ErrTransport` wrapping session-missing, at once; nothing sent | `ok` |
| 39 | The caller cancels an in-flight call | `ErrCancelled`; no cancel notice sent; the others are delivered | `cancel` |
| 40 | An operation that never ends | no bound of its own: it ends with its caller's context or `Client.Timeout` ~~or `Close`~~, then the session fails | `cancel`, `close` |
| 41 | `Close` while an operation is still in flight | `Close` returns within its R2 bound ~~and the call ends~~; the call ends with its caller's context; no DELETE | `close` |
| 42 | Many operations in flight, new ones arriving as they finish | all admitted delivered, all later refused, one session failure | `concurrent` + `-race -count=50` |
| 43 | Modern session | no GET reopen, so never expires: unchanged | existing modern tests |
| 44 | Stream session (`transport.IO`, stdio, command) | never expires: unchanged | existing stream tests |
| 45 | Reopen answered 401 or 403, or attempts exhausted | unchanged: fails at once (FA37a, FA37g) | existing FA37a, FA37g tests |
| 46 | A POST answered 404 before the reopen's 404 | unchanged (FA33): the ruling is the reopen's 404 only | none (not changed) |

**Built.** `Failure.Admit`, `Expire`, `Expired` and `Expiring`; the reopen's 404 waits for the admitted operations in
`legacyGetStream.expire`; `checkedRoundTripper.afterExpiry` keeps an expiring session's POSTs and DELETE local, and a
404 or a dropped POST then fails only its own call; the library's cancel notice is not sent; every sending
`ClientSession` method admits itself before its classifying `defer`. Tests: `mcp/legacy_expiry_test.go` and
`internal/transporthandle/expiry_test.go`, both in the inventory.

**Red, then green.** The case table and MADR R64 were written first. `TestLegacySessionExpiryLetsInFlightFinish`
against a build that only signals the expiry: every leg failed on an assertion. With the change: exit 0.
`TestExpiredLegacySessionSendsNothing` was written after the code; plants PL63, PL64 and PL67 are its red.

**Corrected during the pass.** Rows 40 and 41 first said `Close` ends a held call. It does not: a POST still awaiting
its response headers ends only with its caller's context, with or without expiry (scratch copy, the `close` leg with
no expiry: the call was still blocked when the hang guard ended). The rows and R64 are struck and corrected.

**Follow-ups (not changed; outside the ruling).**

* An HTTP client's `Close` that reaches its R2 bound returns `ErrCancelled` but leaves a call whose POST awaits its
  headers blocked until that call's context ends.
* A POST answered 404 before the reopen's 404 still fails the whole session at once (row 46, FA33), so a server
  shutdown can still lose replies in that order; a cancel notice sent in that window can do the same.

**Plants,** scratch copies on this macOS machine: PL07 to PL10, PL14 to PL16, PL19 to PL20, PL22 to PL36, PL38, PL42
to PL68 each failed on a test assertion or, for PL08, a data race report; PL21 on the Windows laptop failed
`command-pipe-windows` ("still blocked when the hang guard ended").

**Gates.**

| Check | Host | Result |
| --- | --- | --- |
| `-race -count=200`, `GOMAXPROCS=2`, `legacy-across-exchanges` | Linux | exit 0, 200 of 200 (1,790 s) |
| `-race -count=50`, `GOMAXPROCS=2`, `./mcp ./internal/transporthandle`, `-skip` R22's test | Linux | **did not finish**: `./internal/transporthandle` ok; `./mcp` reached `-timeout=7000s`. No data race and no failure but the test-budget refusals as the deadline neared |
| The same repeat, G10's pattern with the expiry and unit tests | Linux | exit 0: `./mcp` 2,291 s, `./internal/transporthandle` ok, no data race |
| `-race -count=50`, `GOMAXPROCS=2`, G10's pattern | this macOS machine | exit 0: `./mcp` 1,999 s, `./internal/transporthandle` ok |
| R22, full and `stream-wide-64` | Linux | exit 0, 26 of 26 subtests in the full run, no data race |
| R22, full and `stream-wide-64` | this macOS machine, Windows | exit 0, 26 of 26 subtests in each full run, no data race |
| `make pre-add-check` | this macOS machine (`run-heavy`) | exit 0: 3,309 runtime and 639 generator tests, lint 0 issues |
| `go test -v -count=1 ./mcp ./internal/transporthandle` | Windows | exit 0; `TestClientCloseBoundedOnCommandPipeWindows` PASS |
| `make check-records markdownlint` | this macOS machine | exit 0 |

**Deviation from the gate as briefed.** The full `./mcp` package cannot repeat 50 times: `TestLargeResultsFollowFrame`
alone takes 481 to 530 s a run under `-race`, about 7 hours for 50, against the queue's 7,200 s cap. The run without
it also did not fit. G10's pattern is what this PLAN defines and what ran to completion.

**The "request failed" variant of pass 5** did not recur in the 200 runs; its cause is **not established**. The leg
now prints the whole error chain on failure.

**Not run:** G2 to G7 and G9.

### Phase 3, pass 7 (2026-12-30)

Run at `fb7357a` plus the uncommitted Phase 3 edits. Owner rulings (2026-12-30), verbatim: "Same rule for any 404
(Recommended)" (MADR R65, amending R64 and 0016 FA33), "Fix in pass 7 (Recommended)" (MADR R66) and "Follow-up, keep
the trace (Recommended)" (below). Nothing was staged or committed.

**Case table, decided before any code or test of this pass** (rows 46 and before above; row 46 is superseded by rows
47 to 50; rows 40 and 41 are amended by rows 61 and 62). Legacy HTTP client unless stated; "expiry" is R64's state.

| # | Condition | Outcome | Test leg |
| --- | --- | --- | --- |
| 47 | A call's POST answered 404 (body not a JSON-RPC error) before any other 404 | expiry starts; that call alone fails, wrapping session-missing (as row 37); no new operation is admitted; the others finish with their own outcome; then the session fails with this 404's error; no DELETE | `post-404-first`; unit `call` |
| 48 | A notification's POST (go-sdk's own cancel notice included) answered 404 first | accepted locally (202); expiry as row 47 | unit `notification` |
| 49 | The library's own cancel notice answered 404 first | the cancelled call has already returned `ErrCancelled`; expiry as row 47 | `notice-404`; unit `library-notice` |
| 50 | A POST answered 404, then the reopen's 404 | one expiry; the first error is kept and the session fails with it once drained | `post-404-then-reopen` |
| 51 | The reopen's 404 first, then a POST's 404 | as rows 34 to 37, unchanged | `post-404` |
| 52 | Several in flight when a POST's 404 starts the expiry; one ends with a JSON-RPC error | each keeps its own outcome; the others are delivered | `post-404-first` |
| 53 | A new operation after the first 404, whichever 404 it was | refused at once, `ErrTransport` wrapping session-missing; nothing sent | `ok`, `post-404-first`, `notice-404`; unit `call` |
| 54 | The caller cancels during a drain, whichever 404 started it | as row 39 (the drain state does not depend on the trigger) | `cancel` |
| 55 | A 404 whose body is a JSON-RPC error response | unchanged: handed to go-sdk, which fails that call alone with the server's error; no expiry | unit `jsonrpc-error-404` |
| 56 | A 404 on a POST with no session ID (`initialize`), or on the protocol probe | unchanged: not an expiry | unit `no-session-id` |
| 57 | A modern session's POST answered 404 | unchanged: handed to go-sdk; no expiry | unit `modern` |
| 58 | The first GET answered 404; a DELETE answered 404 | unchanged and out of scope (R65): neither fails a session today | none (not changed) |
| 59 | The drain ends after `Close` has begun | not failed as expired; the close ends the session (FA37d) | unit `closing` |
| 60 | The drain ends with no GET stream left to fail the session (it is open, or idle after a 405) | the transport fails the session itself | `post-404-first` (GET stays open); unit `call` |
| 61 | `Close` reaches its R2 bound with a POST awaiting response headers (legacy or modern, expiring or not) | `Close` returns `ErrCancelled` (R2); the pending call returns the session's closed error (`ErrCancelled` "connection terminated" wrapping "client close incomplete") at once; no cancel notice | `TestClientCloseEndsPendingPOST` `legacy`, `modern`; unit `headers` |
| 62 | `Close` during the expiry's drain | `Close` wins: calls finished inside its bound are delivered; those still pending at the bound end as row 61; the session's error is the abort's; no DELETE | `close` (rewritten) |
| 63 | `Close` with no operation in flight | unchanged (R13): `nil`, nothing cancelled | `TestClientCloseEndsPendingPOST` `idle` |
| 64 | `Close` racing a POST whose headers just arrived, its JSON body still being read | the read is cancelled too; the call returns the session's closed error | unit `json-body` |
| 65 | `Close` after a POST's JSON reply has been read | the reply is unaffected (go-sdk delivers or drops it) | unit `reply-read` |
| 66 | `Close` with a call's SSE response stream still open | the stream is cancelled; the call ends as row 61, no notice | unit `sse` |
| 67 | The caller's own context ends a pending POST (no `Close`) | unchanged FA38d: `ErrCancelled`, legacy notice sent | unit `caller-cancel` |
| 68 | A session failed for another reason with a POST awaiting headers, no `Close` | unchanged (R66): ends with the caller's context | none (follow-up) |
| 69 | A modern session meets any 404 | R65 does not apply (row 57); R66 applies (row 61) | rows 57, 61 |

**Built.**

* `internal/transporthandle/http_client.go`: `checkedRoundTripper.expire` starts or joins the one expiry and, once, a
  drain watcher (`failWhenDrained`) that fails the session with the first error when the drain ends, unless `Close`
  has begun. `send` (the former body of `forward`) treats a 404 on a legacy request that carries the session ID as
  R65 says, unless its body is a JSON-RPC error response (`sessionRequest`, `errorResponse`, go-sdk's own reading).
  `forward` runs each POST under its own context, which `Failure.EndRequests` cancels with `errRequestsEnded`; that
  cause returns `closedError` (the session's recorded error) and is never taken for the caller's cancel. The context
  is released when the response body closes. Pass 6's "expired and 404" branch is folded into the R65 branch.
* `internal/transporthandle/legacy_get.go`: the reopen's 404 joins the expiry through `expire`; it fails the session
  with the kept first error.
* `internal/transporthandle/cancel_notice.go`: the library's notice answered 404 starts the expiry.
* `internal/transporthandle/failure.go`: `EndRequests` and the requests context.
* `mcp/client.go`: the drain bound's abort calls `EndRequests` after it records the abort cause.
* Tests: `TestLegacy404StartsExpiry`, `TestClosedSessionEndsPendingPOST` (`internal/transporthandle/expiry404_test.go`),
  `TestClientCloseEndsPendingPOST` (`mcp/close_pending_test.go`), four new or rewritten legs of
  `TestLegacySessionExpiryLetsInFlightFinish`; the three tests are in `tools/test-inventory.json`. The fixture's held
  calls now run under a context with no deadline, so only an event ends them (below, PL75).

**Red, then green.** The case table and MADR R65 and R66 were written first; the tests were then run against a build
with the new names as empty scaffolds (`EndRequests` a no-op, `expire` without a watcher, no 404 handling):

* `TestLegacy404StartsExpiry` legs `call`, `notification`, `library-notice`, `closing` and
  `TestClosedSessionEndsPendingPOST` legs `headers`, `json-body`, `sse` failed on their assertions ("FAIL call
  answered 404: <nil>; want the missing session", "FAIL the pending call's end: not seen before the hang guard
  ended"). The unchanged-behaviour legs (`jsonrpc-error-404`, `no-session-id`, `modern`, `reply-read`,
  `caller-cancel`) passed, as they must; plants PL72, PL76 and PL77 are their red.
* `TestClientCloseEndsPendingPOST` `legacy` and `modern` ("held call 0's outcome: still blocked when the hang guard
  ended"); `TestLegacySessionExpiryLetsInFlightFinish` `close`, `post-404-first`, `notice-404` and
  `post-404-then-reopen` failed. `idle` passed (row 63, unchanged).
* After the change: `go test ./internal/transporthandle` exit 0; the new and related `./mcp` tests exit 0.

**Corrected during the pass.** PL75 (no `EndRequests`) was first not caught: the held calls ran under the hang
guard's context, so they ended at that deadline and, the session having failed, still read as the closed error. The
fixture's calls now have no deadline; PL75 is caught. Row 47 first said `ErrTransport`; a POST's own 404 reads as the
call's error wrapping session-missing, as row 37 already says, and the row and R65 were corrected before green.

**Follow-up, kept open (owner ruling "Follow-up, keep the trace (Recommended)").** Pass 5's one "tool call error:
request failed" in `legacy-across-exchanges` is not explained. The leg keeps printing the whole error chain. Observed
this pass, not a conclusion: on the red build, a POST answered 404 before any reopen gave exactly that shape ("mcp:
tool call error: request failed ... failed to connect (session ID: ...): session not found"), so the variant may have
been R65's order (the server ended the session and answered a later POST 404 before the reopen). That reading is
unproven.

**Follow-ups (not changed; outside the rulings).**

* Row 68: a session that fails for a reason other than `Close` (for example a GET answered 401) while a POST awaits
  its headers still leaves that call to its own context until the caller's `Close` aborts.
* G5 on this macOS machine's working tree fails on local, git-ignored generator state, not on this phase: the
  publish journal `protocol/.mcpgen-journal.json` (2026-12-23) records an `api.json` digest older than the 0032
  commit's, so `make generate-check` reports "publish: terminal output changed: api.json". Left in place (not this
  pass's file); the owner may delete it or re-publish.

**Plants,** scratch copies: PL07 to PL10, PL14 to PL16, PL19, PL19b, PL19c, PL20, PL22 to PL36, PL38, PL42 to PL78
(65 plants) on this macOS machine each failed on a test assertion or, for PL08, a data race report; PL62 and PL65 are
re-anchored to this pass's code. PL21 on the Windows laptop failed `command-pipe-windows` ("still blocked when the hang
guard ended"). The new plants:

* PL69 (R65): a POST's 404 counts only after an earlier expiry -> `post-404-first` ("the expiry after the POST's 404:
  not seen").
* PL70 (R65): no drain watcher -> unit `call` ("the drained session's failure: not seen").
* PL71 (R65): the library notice's 404 ignored -> unit `library-notice`.
* PL72 (R65): a JSON-RPC error 404 counted as the end -> unit `jsonrpc-error-404`.
* PL73 (R65): the watcher fails a closing session -> unit `closing` ("a closing session was failed as expired").
* PL74 (R65): `Expire` keeps the last error -> unit `call` (the session fails with the reopen's message).
* PL75 (R66): the bound's abort does not call `EndRequests` -> `TestClientCloseEndsPendingPOST/legacy` ("held call
  0's outcome: still blocked when the hang guard ended").
* PL76 (R66): the POST's context is not tied to `EndRequests` -> unit `headers`.
* PL77 (R66): an ended request taken for the caller's cancel -> unit `headers` ("FAIL pending call: context
  canceled").
* PL78 (R66): the cancel disarmed when `forward` returns -> unit `sse`.

**Gates.**

| Check | Host | Result |
| --- | --- | --- |
| `-race -count=50`, `GOMAXPROCS=2`, the four new tests | this macOS machine (`run-heavy`) | exit 0: `./mcp` 509 s, `./internal/transporthandle` 2 s |
| `-race -count=50`, `GOMAXPROCS=2`, G10's `./mcp` pattern (`^(TestClientClose\|TestServerShutdown\|TestServerPipelineStopsAfterCancel\|TestLegacySessionCarriesNoRequestMeta\|TestLegacySessionExpiryLetsInFlightFinish)`, the new `./mcp` test included) | Linux | exit 0, 2,645 s, no data race |
| `-race -count=50`, `GOMAXPROCS=2`, the whole `./internal/transporthandle` (G10's pattern and the new unit tests included) | Linux | exit 0, 1,284 s, no data race |
| `-race -count=200`, `GOMAXPROCS=2`, `legacy-across-exchanges` | Linux | exit 0, 200 of 200 (1,928 s), no data race |
| `go test -v -count=1 ./mcp ./internal/transporthandle` | Windows | exit 0; the three new tests and `TestClientCloseBoundedOnCommandPipeWindows` PASS |
| G1 `make pre-add-check` | this macOS machine (`run-heavy`) | exit 0: 3,330 runtime and 639 generator tests, lint 0 issues |
| G2 `make coverage-check` | this macOS machine | exit 0: runtime 90.1 %, generator 87.1 % |
| G3 `make race` | this macOS machine | exit 0: 3,330 runtime and 639 generator tests under `-race` |
| G4 `make conformance`, G7 `make gate-selftest cicd-inspect` | this macOS machine | pass (`conformance`, the self-tests, `lint-controls`, `scaffold`) |
| G5 `make generate-check` | this macOS machine | working tree: **exit 1**, the stale ignored journal above; a clean clone of `fb7357a`: exit 0. This phase changes nothing under `protocol/`, `cmd/mcpgen/`, `schema/` or `codec/` (`git diff --stat fb7357a` over them is empty) |
| G6 `make inventory-check` | this macOS machine | exit 0 |
| G8 `make check-records markdownlint` | this macOS machine | exit 0 |
| G9 `go mod tidy -diff` in `.` and `cmd/mcpgen` (`GOWORK=off`, `GOPROXY=off`) | this macOS machine | exit 0, no diff; `git diff --exit-code fb7357a` of the four module files exit 0. Against `e069dea4`, as the gate is written, `go.mod` and `go.sum` differ by the committed 0032 go-sdk bump, not by this phase |

G3 was first sent to the second Windows laptop; its module cache lacked the pinned modules under `GOPROXY=off` ("go:
module lookup disabled by GOPROXY=off"), a host state, so it was run on this macOS machine instead.

**Deviation from the gate as briefed (pass 6), recorded.** Pass 6's brief asked for the full `./mcp` package at 50
repeats; that does not fit the queue's 7,200 s cap (`TestLargeResultsFollowFrame` alone is 481 to 530 s a run under
`-race`). The coordinator recorded it as its over-ask: the race gate is G10's own pattern at 50 repeats plus the whole
`./internal/transporthandle` at 50, as run above.

**Not run:** the R22 qualification (not in this pass's brief; pass 6's runs stand, on a tree before this pass's
transport change). Everything else named in the brief ran.

### Phase 3, pass 8 (2026-12-30)

Run at `fb7357a` plus the uncommitted Phase 3 edits. Owner ruling (2026-12-30), verbatim: "Pass 8 + finish review
(Recommended)". Nothing was staged or committed.

**Built.**

* One admission per operation (R64). `CallTool`, `ReadResource` and `GetPrompt` admitted and then called their
  `*WithParams` method, which admitted again, so an expiry between the two refused an admitted call. Each now calls the
  unexported body (`callToolWithParams`, `readResourceWithParams`, `getPromptWithParams`). The other thirteen client
  operations admit once; `Subscribe`'s `Capabilities` call admits nothing.
* The 5 s bound's seam: `ClientSession.drainBound`, set only by tests; zero means `shutdownLimit`. The server's and
  `EndSubscription`'s uses of `shutdownLimit` are unchanged. A test-only `clientAdmitted` hook lands an expiry just
  after an admission.
* Tests in `synctest` bubbles over `httptest.NewTestServer`'s in-memory network: `TestClientCloseEndsPendingPOST`
  and `TestLegacySessionExpiryLetsInFlightFinish` leg `close` (bound injected at 2 min, elapsed bubble time asserted);
  new `TestClientCloseDrainBoundIsFiveSeconds` (the literal 5 s, on the constant and on an uninjected `Close`). A
  bubble's hang guard is 10 min of its own time, as `t.Deadline` panics there.
* New `TestAdmittedOperationOutlivesALaterExpiry` and `TestEveryClientOperationAdmitsOnce`; the three new tests are in
  `tools/test-inventory.json`.
* Records: `v0.3.0`'s exported documentation and behaviour changes (MADR, Decision Drivers) and Phase 4 step 2's
  expected `go doc -all` diff. That diff was taken in scratch copies of `v0.2.1`, `HEAD` and the working tree.

**Red, then green.** With only the test-only hook and the unused field: the three admission legs failed ("sent []"),
`TestEveryClientOperationAdmitsOnce` failed for `CallTool`, `GetPrompt` and `ReadResource` ("admitted 2 times"), and
the injected legs failed ("Close took 5s; want the injected bound, 2m0s"). The 5 s pin passed, as unchanged behaviour
must; PL82 is its red. After the change, `go test ./mcp ./internal/transporthandle` exit 0.

**Plants,** scratch copy, this macOS machine: PL07 to PL10, PL14 to PL16, PL19 to PL19c, PL20, PL22 to PL36, PL38,
PL42 to PL83, 70 in all, each caught on a test assertion or, for PL08, a data race report. New: PL79, PL80, PL81
(`CallTool`, `ReadResource`, `GetPrompt` admit twice again), PL82 (the bound is 4 s), PL83 (`Close` ignores the seam).
PL21 (Windows) was not rerun; `command.go` is unchanged this pass.

| Gate | Where | Result |
| --- | --- | --- |
| `-race -count=50`, `GOMAXPROCS=2`, the five new or changed tests | this macOS machine (`run-heavy`) | exit 0, `./mcp` 11.6 s |
| The same | Linux (`run-on-host`) | exit 0, `./mcp` 25.4 s |
| `make pre-add-check` | this macOS machine (`run-heavy`) | exit 0: 3,336 runtime and 639 generator tests, lint 0 issues |
| `make check-records markdownlint` | this macOS machine | exit 0 |
| G5, `make generate-check` | this macOS machine (`run-heavy`) | exit 0 |

**Noted, not changed.** Phase 4 step 3 still names the `CHANGELOG.md` heading `## [0.3.1]`; the release is `v0.3.0`
(R45), and `CHANGELOG.md` holds `[Unreleased]` for it.

### Phase 4, pass 1 (2026-12-30)

Run at `987f967` plus this pass's `CHANGELOG.md` edit, on this macOS machine only (`run-heavy`). Owner ruling
(2026-12-27), verbatim: "include completing P 3-5, then ship it v0.3.0". Nothing was pushed or tagged.

**Owner ruling (2026-12-30), during the pass,** verbatim: "New record, inside v0.3.0 (Recommended)".
`0036-MADR-add-stdio-streams-initialized-hook-and-notify-tools-changed.md`, drafted while this pass ran, adds three
additive APIs that ship in `v0.3.0`. So step 3's dated `## [0.3.0]` heading is not written here: the entries sit under
`## [Unreleased]`, stated to ship as `v0.3.0`, and the section is dated at the release step, after that record lands.
This pass's commit is therefore not candidate C, and step 2's expected diff is today's; 0036 adds its own differences.

**Step 1, benchmarks.** The Phase 1 command, exit 0; `scripts/bench_medians.py` exit 0 on each log separately, 10
samples each, no `NOISY` line. Before is the Phase 1 pass 2 log (`3afe946`, 2026-12-27), after is this pass.

| Benchmark | ns/op before -> after (spread) | B/op before -> after | allocs/op before -> after |
| :--- | :--- | :--- | :--- |
| `BenchmarkStreamFrameRoundTrip1MiB` | 13,994,385.5 -> 6,246,309.5 (-55.4%; 3.1%) | 21,262,632.5 -> 12,086,427 (-43.2%) | 303 -> 175 |
| `BenchmarkStreamFrameRoundTrip20MiB` | 276,095,078.5 -> 125,748,927 (-54.5%; 3.6%) | 547,402,880 -> 316,656,437.5 (-42.2%) | 348 -> 204.5 |
| `BenchmarkStreamLargeImageCall` | 424,266,034.5 -> 390,696,368 (-7.9%; 2.4%) | 725,848,454.5 -> 597,202,496 (-17.7%) | 4,037 -> 3,696.5 |

The framing benchmarks show Phase 2's change. The end-to-end figure also spans the go-sdk move (0032) and Phase 3, so
it is not the framing's share alone.

**Step 2, API.** `go doc -all` of the four exported packages (`codec`, `mcp`, `protocol`, `transport`) in scratch
clones of `v0.2.1` and `HEAD`: `git diff --no-index` shows exactly three hunks, all in `./mcp`, those step 2 names.
PL11 (a `PlantPL11` method on `*ClientSession`, in a scratch clone): caught, one new hunk printing
`func (s *ClientSession) PlantPL11()`.

**Step 3, `CHANGELOG.md`.** One `[Unreleased]` section for 0029, 0032, 0034 and 0035, with the medians above.
`README.md` has no status line and is unchanged; 0035 Phase 2 (push, zip read, hand-off) follows the tag.

**Step 4.** Draft release notes written outside the repository, provisional until 0036 lands.

**Step 5, gates.**

| Gate | Result |
| --- | --- |
| G1 `make pre-add-check`; `make test` | exit 0; exit 0 |
| G2 `make coverage-check` | first run exit 2, `TestRepairA11ActualProduct`: "source inventory changed during qualification", as the 0036 records were being written into the tree; run again, exit 0 |
| G3 `make race`; G4 `make conformance`; G5 `make generate-check` | exit 0 |
| G6 `make inventory-check`; G7 `make gate-selftest`, `make cicd-inspect` | exit 0 |
| G8 `make check-records`, `make markdownlint` | run on the staged index before the commit |
| G9 `go mod tidy -diff` in `.` and `cmd/mcpgen` | exit 0, no diff. The four module files are unchanged since `ce833c0`; against `e069dea4`, as the gate is written, `go.mod` and `go.sum` differ by 0032's go-sdk bump |

`git diff --name-only e069dea4 HEAD` outside `docs/`: 91 files, each from a commit of 0029, 0032, 0034 or 0035; the
repository has no changelog check.

**For Phase 5.** The Windows leg of the pre-push run uses the second Windows laptop: the first lacks the pinned linter
and Revive, and the generator tests need modules under `GOPROXY=off` (0035, Execution Record).

### Deviation (2026-12-31): record 0036 ships inside `v0.3.0`

Text handed over by `0036-PLAN-add-stdio-streams-initialized-hook-and-notify-tools-changed.md` (Phase 2, step 5),
recorded here as written (0036 MADR X2, X7; owner: "New record, inside v0.3.0 (Recommended)", "Let Phase 4 finish,
then rerun (Recommended)", "Accept 7, amend records (Recommended)"). At the final candidate C, Phase 4 steps 2, 3 and
5 re-run once. Step 2 expects seven hunks, not three: 0036 adds `func StdioStreams` in `./transport`, and
`ServerOptions.Initialized` and `func (s *Server) NotifyToolsChanged()` in `./mcp`, and changes the doc comment of
`DiagnosticHandlerPanic` in `./mcp`. Step 3 keeps 0036's `CHANGELOG.md` entries (its three `### Added` entries, the
Windows `Stdio` entry under `### Changed`, and the count of five added declarations). Step 5's scope check skips
0036's commits by SHA, as 0024 V35 did: ~~`217d520`, `2d91d05`, `d4a6061`, `db5e025`~~ ~~`2ad9020`, `5cdfa00`,
`fc51c7c`, `1b7d5f0`~~ `9799688`, `114edbe`, `cdcc6fd`, `0a24274` and 0036's Phase 2 commit, ~~`abf323d`~~
~~`7b90f0a`~~ `6d2ff70` *(2026-12-31: SHAs after the history rewrite below, then after history rewrite 2)*. Steps 2
and 5 carry dated notes pointing here.

### Phase 4, pass 2 (2026-12-31): steps 2, 3 and 5 at the final candidate

Run at ~~`abf323d`~~ ~~`7b90f0a`~~ `6d2ff70` (0036 Phase 2 on top of 0036 Phase 1, this PLAN's Phase 4 pass 1, and 0035) plus this
pass's `CHANGELOG.md` and record edits, on this macOS machine, under the deviation above. This pass's commit
(~~`faf1af2`~~ ~~`fe2cad6`~~ `2957537`) was candidate C until the history rewrite below, whose commit is candidate C now
*(2026-12-31: after history rewrite 2, the last commit of this Execution Record is candidate C)*;
it changes no Go source, so steps 2 and 5 read the same Go tree as C. Nothing was pushed or tagged.

**Step 2, API.** `go doc -all` of the four exported packages (`codec`, `mcp`, `protocol`, `transport`) in scratch
clones of `v0.2.1` and the candidate: `git diff --no-index` exit 1 with exactly seven hunks, six in `./mcp`
(`DiagnosticHandlerPanic`'s doc comment, `ClientOptions.ListenFailed`, `ClientSession.Close`, `type ListenFailure`,
`func (s *Server) NotifyToolsChanged()`, `ServerOptions.Initialized`) and one in `./transport`
(`func StdioStreams(in, out *os.File, limits *Limits) (Handle, error)`); `codec` and `protocol` unchanged. PL11 (a
`PlantPL11` method on `*ClientSession`, in a scratch clone): caught, an eighth hunk printing
`func (s *ClientSession) PlantPL11()`.

**Step 3, `CHANGELOG.md`.** `## [Unreleased]` becomes empty, and its entries move under `## [0.3.0] - 2026-12-31`,
opening "The decision records for this release are" (the records of 0029, 0032, 0034, 0035 and 0036). The section
keeps the count of five added declarations, the statement that 0029's own changes add, remove and change no exported
declaration of `v0.2.1`, 0036's three `### Added` entries and the Windows `Stdio` entry, `### Changed` with the
drain-only bound and the idle-close worst case, `### Fixed` (issue #2) and `### Performance` (the pass 1 medians).
Read back in full. The repository has no changelog check (no target in `Makefile` or `scripts/make_tasks.py`, no
script under `scripts/`); `make check-records` and `make markdownlint` run on the commit's index.

**Step 5, scope.** Of the 22 commits in `e069dea4..abf323d` (now `e069dea4..6d2ff70`), the five of 0036 are skipped
by SHA; each of the 17 kept commits touches a record of 0029, 0032, 0034 or 0035 or changes only `docs/`. Files
outside `docs/` from the kept commits: 91, the same set as pass 1. Without the skip list the check fails on ~~`db5e025`
and `abf323d`~~ ~~`1b7d5f0` and `7b90f0a`~~ `0a24274` and `6d2ff70` (0036's two commits outside `docs/`), its negative control. G1–G7 at C run
inside Phase 5's three `make preflight` legs (the Gates table); G8 on the commit's index; G9 in Phase 5's pre-push run.

### History rewrite (2026-12-31): a host name redacted from 0034's PLAN, candidate C re-made

The pre-push disclosure guard refused the outgoing range: three unpushed commits of
`0034-PLAN-fix-windows-test-defects-before-v0-3-0.md` named the Linux host in a `run-on-host --host` example (one
line each in `de87e62`, `f01afd9` and `707a8fc`; none was the tip). Owner ruling (2026-12-31), verbatim: "Fixup +
non-interactive autosquash (Recommended)". One `git commit --fixup=<sha> --no-edit` per commit, each replacing the
name with `<linux-host>` on that commit's line only, then `git rebase --autosquash 0b3f473` with no `-i` (the
installed git applies `--autosquash` to a non-interactive rebase; shown first on a throwaway repository). Only the
unpushed range moved; nothing was pushed.

Proof: `git diff` from the old candidate `faf1af2` to its rewrite `fe2cad6` changes three lines of the 0034 PLAN, each
the host name to `<linux-host>`, and nothing else; each old and new commit pair has the same subject and differs only
by those lines; `git log -S` over `0b3f473..fe2cad6` finds the name in no commit (over `0b3f473..faf1af2`, the
control, it finds the three); the guard's dry run over `0b3f473..fe2cad6` exits 0 (over `faf1af2`, the control, 1).

Old to new (the seven commits before `de87e62` are unchanged):

| Old | New | Old | New |
| --- | --- | --- | --- |
| `de87e62` | `44d8073` | `217d520` | `2ad9020` |
| `f01afd9` | `539cd25` | `2d91d05` | `5cdfa00` |
| `707a8fc` | `fa97aab` | `d4a6061` | `fc51c7c` |
| `fb7357a` | `10d9f37` | `db5e025` | `1b7d5f0` |
| `8d75a52` | `065f26c` | `abf323d` | `7b90f0a` |
| `987f967` | `c78071a` | `faf1af2` | `fe2cad6` |
| `4efb643` | `6c3d091` | | |

Older records (0029's earlier Execution Record, 0035, 0036, `docs/README.md`) cite the old SHAs as history; read them
through this table. Step 5's skip list and the pass 2 entry above carry the new SHAs. Step 5 re-run over
`e069dea4..fe2cad6` with the new skip list: 23 commits, 5 skipped, 18 kept, every kept one in scope, 91 files outside
`docs/`; without the skip list it fails on `1b7d5f0` and `7b90f0a`. This section's commit is candidate C. It changes
only this PLAN, so step 2's API diff and the Go tree are those of pass 2.

**Paused (2026-12-31, owner: pause all work gracefully).** Phase 5 has not started. To resume: (1) set up the first
Windows laptop for this repository (Revive `v1.17.1` from `tools/documentation-lint.json` into its Go bin directory,
and its Go module cache filled for the root and `cmd/mcpgen` modules so `GOPROXY=off` builds pass; owner ruling of
2026-12-31, its host name left out here); (2) Phase 5 steps 1 and 2 at candidate C.

### History rewrite 2 (2026-12-31): a Windows laptop alias redacted from 0034's PLAN, candidate C re-made

After the first rewrite, line 278 of `0034-PLAN-fix-windows-test-defects-before-v0-3-0.md`, added by unpushed
`fa97aab`, still named the first Windows laptop by its ssh alias in a `run-on-host --host` example. The disclosure
guard does not flag that alias, and the first ruling covered only the Linux host. Owner ruling (2026-12-31), verbatim:
"Redact it now (Recommended)". Before the fix, the lines every unpushed commit (`0b3f473..210d02d`) adds were scanned
for each fleet host's ssh alias (the Linux host and both Windows laptops) and for each one's configured host name: line
278 was the only hit. The same scan over the pre-rewrite range `0b3f473..faf1af2`, the control, also finds the first
rewrite's three Linux lines. One `git commit --fixup=fa97aab --no-edit` replaced the alias with `<windows-laptop>` on
that line only (no later commit touches that file), then `git rebase --autosquash 0b3f473` with no `-i`. Nothing was
pushed.

Proof: `git diff 210d02d 8f08985` changes that one line, the alias to `<windows-laptop>`, and nothing else; each of the
21 old and new commit pairs has the same subject and differs at most by that line; `git log -S` over `0b3f473..8f08985`
finds no commit for any fleet host alias (over `0b3f473..210d02d`, the control, it finds `fa97aab`); the scan above
finds nothing over `0b3f473..8f08985`; the guard's dry run over `0b3f473..8f08985` exits 0.

Old to new (the nine commits up to `539cd25` are unchanged):

| Old | New | Old | New |
| --- | --- | --- | --- |
| `fa97aab` | `4142d6b` | `5cdfa00` | `114edbe` |
| `10d9f37` | `8891c1f` | `fc51c7c` | `cdcc6fd` |
| `065f26c` | `e2fbdeb` | `1b7d5f0` | `0a24274` |
| `c78071a` | `fb27d08` | `7b90f0a` | `6d2ff70` |
| `6c3d091` | `7c10556` | `fe2cad6` | `2957537` |
| `2ad9020` | `9799688` | `210d02d` | `8f08985` |

Read older citations, the first rewrite's section included, through both tables. Step 5's skip list, the 0036
deviation and the pass 2 entry above carry the new SHAs. Step 5 re-run over `e069dea4..8f08985` with the new skip
list: 24 commits, 5 skipped, 19 kept, every kept one in scope, 91 files outside `docs/`; without the skip list it
fails on `0a24274` and `6d2ff70`. This section's commit changes only this PLAN, so step 2's API diff and the Go tree
are those of pass 2.

### Phase 5, steps 1 and 2 (2026-12-31): the full host run

Run at `53f965b`: history rewrite 2's record (`bbd58b4`) plus 0022's route fix (`53f965b`, "pass --no-wsl for the
native Linux preflight role", `0022-MADR-make-wsl-linux-preflight-role-non-required.md` W16), which changes
`scripts/cicd_runtime.py`, `scripts/test_cicd_contract.py` and 0022's records. `git diff --stat 6d2ff70 53f965b` names
no Go file, so the Go tree is Phase 4 pass 2's. One heavy run per host at a time; no WSL target; no exit 75 and no ssh
drop. Nothing was pushed or tagged. This section's commit is candidate C.

**Step 1, `make preflight`,** unwrapped from this macOS machine: exit 0, `pass preflight: 38 results`, wall 3,641 s, a
receipt for `53f965b`. Each leg ran setup, vet, the tests of both modules (3,381 runtime and 639 generator tests), the
same under `-race` with `CGO_ENABLED=1`, and the `single-cpu` leaf; each passed.

| Leg | Where it ran | Result |
| --- | --- | --- |
| `darwin-session` | this macOS machine (606 s in its queue) | pass, 1,747 s; also pre-add (gofmt, lint and documentation lint, 0 issues each), coverage, generated, inventory, records, markdown, the gate self-tests, `lint-controls` and conformance |
| `linux-standalone` | the native Linux host; `pick-host`'s only candidate, no WSL target offered (W16's `--no-wsl`) | pass, 3,634 s |
| `windows-native` | the first Windows laptop, native, chosen by `pick-host` over the second | pass, 2,781 s |

R24, quoted from the Windows leg's runtime `-race` log: `--- PASS: TestClientCloseBoundedOnCommandPipeWindows
(12.09s)`.

**Step 2, G10's Linux pre-push leg,** on the native Linux host (`run-on-host --need linux --no-wsl --race`),
`GOMAXPROCS=2 go test -race -count=50 -timeout=7000s`, one run after the other:

1. `./mcp ./transport` with `-run` over this PLAN's `./mcp` pattern as amended through pass 7
   (`TestClientClose`, `TestServerShutdown`, `TestServerPipelineStopsAfterCancel`,
   `TestLegacySessionCarriesNoRequestMeta`, `TestLegacySessionExpiryLetsInFlightFinish`), pass 8's
   `TestAdmittedOperationOutlivesALaterExpiry` and `TestEveryClientOperationAdmitsOnce`, and 0036's G10 pattern
   (`TestStdioStreams`, `TestInitializedHook`, `TestNotifyToolsChanged`): exit 0, `./mcp` 2,439.9 s, `./transport`
   1,424.3 s, no data race.
2. The whole `./internal/transporthandle`, as pass 7 ran it (this PLAN's `^TestReply(Ledger|Key)` and 0036's
   native stream tests included): exit 0, 1,396.6 s, no data race.

**Step 2, the R22 qualification** at C on the three hosts, re-run on each because no host's Phase 3 run (pass 6) was at
C's Go sources: `GOMAXPROCS=2 go test -race -count=1 -timeout 1140s -v ./mcp/`, the full `'^TestLargeResultsFollowFrame$'`
and the isolated `'^TestLargeResultsFollowFrame$/^stream-wide-64$'`, one at a time per host. All six exit 0, 26 of 26
subtests in each full run, no `WARNING: DATA RACE`.

| Host | Full run (package) | `stream-wide-64` in the full run | Isolated `stream-wide-64` | Slowest subtests of the full run |
| --- | --- | --- | --- | --- |
| the native Linux host (`run-on-host --need linux --no-wsl --race`) | 501.6 s | 105.79 s | 103.26 s | `http-json-wide-64` 111.94 s, `stream-wide-64` 105.79 s, `http-json-blob-64` 40.37 s; fastest 24.75 s |
| this macOS machine (`run-heavy`) | 237.7 s | 53.01 s | 51.87 s | `stream-wide-64` 53.01 s, `http-json-wide-64` 51.37 s, `http-sse-blob-16` 17.35 s; fastest 12.74 s |
| the first Windows laptop, native (`run-on-host --need windows --race`) | 406.6 s | 88.87 s | 89.77 s | `stream-wide-64` 88.87 s, `http-json-wide-64` 87.29 s, `http-sse-blob-64` 30.56 s; fastest 21.73 s |

Against Phase 0's pre-fix Linux baseline (`ok ... 431.837s`, `stream-wide-64` 101.92 s, `http-json-wide-64`
84.48 s), the Linux full run is 69.8 s longer and `http-json-wide-64` 27.5 s longer; every run stays far inside the
1,140 s bound. The per-subtest timings of all six runs are in the scratch logs.

**Not run here.** Step 3 (`make vuln-evidence`) and step 4's `make verify-receipt` and disclosure guard: the receipt
and the evidence are valid for 3,600 s each and bound to the exact commit (`tools/cicd-profile.json`), and the
receipt above names `53f965b`, not this section's commit, so a fresh `make preflight` and `make vuln-evidence` at C
precede the tag and the push. G9 (`go mod tidy -diff`) was not run in this pass.

*2026-12-31, after steps 1 and 2.* G9, `go mod tidy -diff` at `ad752c0` on this macOS machine: exit 0, no output.
Owner ruling (2026-12-31), "Finish records, then timed preflight (Recommended)": a fresh `make preflight` and
`make vuln-evidence` run at the commit that adds this entry, which changes records only and is the candidate C to
certify. They are timed so that the owner pushes within the hour, as the receipt is bound to one commit and expires
after 3,600 s. Steps 3 and 4 are still open.

### Phase 5, steps 4–6 (2026-12-31): tag, push and proxy check

Run by the coordinator on this macOS machine; its logs are the evidence and stay in the coordinator's scratch area.
C is `0d57bb1`. Its commit date, 2026-12-31, equals the `CHANGELOG.md` `[0.3.0]` date.

* **Before the `main` push.** `make preflight` at `0d57bb1`: pass, 38 results. `make vuln-evidence`: pass (runtime
  module 0 called of 3 known, generator module 0 of 0).
* **Push of `main`.** `main` was pushed at `0d57bb1`, inside the receipt and evidence hour.
* **CI.** The GitHub Actions `verify` run on `0d57bb1` was green on every job, the macOS native and race jobs
  included.
* **Owner's word for the tag.** Verbatim: "Tag and push v0.3.0 (Recommended)".
* **Receipt check.** `make verify-receipt` first refused: the preflight receipt was 4,334 s old and the vulnerability
  evidence 4,202 s, both over the 3,600 s limit. Owner ruling, verbatim: "Fresh preflight now, then push
  (Recommended)". Second run at `0d57bb1`: `make preflight` pass, 38 results; `make vuln-evidence` pass;
  `make verify-receipt` over the `main` and `v0.3.0` ref lines gave two `accept` lines, exit 0.
* **Tag.** The annotated tag `v0.3.0` (message "go-mcp-lib v0.3.0", following the form of `v0.2.1`) was pushed.
  `git ls-remote` shows `refs/tags/v0.3.0` peeling to `0d57bb1`.
* **Proxy (step 6).** `go list -m github.com/maccavelli/go-mcp-lib@v0.3.0` through `proxy.golang.org` resolves, with
  origin hash `0d57bb1` and no `Retracted` field; `@latest` is `v0.3.0`.

**Deviations.**

1. Step 4's `make verify-receipt` was not run before the `main` push. This was the coordinator's omission. The push
   was inside the receipt hour.
2. The first receipt and evidence had expired by the tag step, so `verify-receipt` refused. A second preflight and
   vulnerability run, by the owner's ruling above, preceded the tag push.

**Not done.** Step 7 (the comment on GitHub issue #2 and its closing) needs the owner's word and is open. Step 8
(recording the downstream follow-ups) and step 9 are open. So the Completion Criteria row for the tag stays unticked
(its issue #2 clause is not met), and this PLAN stays `in-progress`.

### Phase 5, steps 4 and 5 gaps, and steps 7–9 (2026-12-31)

**Step 4, the disclosure guard.** The global pre-push disclosure guard runs as the pre-push hook on every push. The
`main` push and the tag push both succeeded, so it passed both times; the tag push carried no new commits. The manual
`make verify-receipt` before the `main` push stays the recorded omission (deviation 1 above).

**Step 5, the owner's word for the `main` push,** verbatim: "Proceed with op we need items 1-3". Items 1 to 3 were
the preflight, `make vuln-evidence` and the push of `main`.

**Step 7, issue #2.** Done on the owner's word, verbatim: "Yes". A comment was posted to issue #2
(<https://github.com/maccavelli/go-mcp-lib/issues/2#issuecomment-8272201565>) with the diagnosis, the `v0.3.0` changes
(R2, R17, R18, R23–R25, R30, R31, part 1), the R22 qualification table on the three hosts and the follow-up pointer to
[0029-PLAN-optimise-owned-validation-passes.md](0029-PLAN-optimise-owned-validation-passes.md) for `v0.3.1`. The issue
was closed as completed.

**Step 8, downstream follow-ups.** Each is the consumer's own change; none is made here.

* `mcp-server-duckduckgo`, at `v0.2.1`, adopts `v0.3.0`.
* The `mcp-server-magictools` fleet module, at `v0.2.0`, adopts `v0.3.0`.
* Each notes R2's `ClientSession.Close()` behaviour change: a close that meets a slow in-flight call, or a
  `transport.Command` child that stops reading, now returns `ErrCancelled` after 5 s and stops the child; an idle close
  still waits for the child's stop sequence, as in `v0.2.1`.
* `v0.3.1` follows with no behaviour change.
* `mcp-server-magictools` record 0053 (S4) now builds on `v0.3.0`.

**Step 9, not marked `implemented`.** The Completion Criteria were checked against the entries of this Execution
Record. The plant row and the tag row are met and are ticked. The row "Every decided row has its named test or check
green" is not met by the record for three rows:

| Row | What the record holds | Evidence missing |
| --- | --- | --- |
| R29 | "no new test asserts elapsed time" for Phase 2 (passes 1 and 2) | the review of Phase 3's new tests against that rule, including the `synctest` legs of pass 8 that assert elapsed bubble time |
| R54 | Phase 3 pass 2's re-ground: four items, with file and line | file and line for the other premises of Phase 3's re-ground list (the duplicate and freed ID, the read goroutine's start in `Server.Connect`, every admitted call answered through the writer, the HTTP session ID) |
| R55 | the ledger legs and PL49 to PL52; `TestServerShutdownAfterCancelledCall` on the tree's pin | the one run of that test on a scratch clone at `e521376` (go-sdk `v1.8.0`) |

So the last row stays unticked and this PLAN stays `in-progress`.

### Completion evidence (2026-12-31)

Records and read-only review at `02e6684`; no code changed and no test was run.

**R29, reviewed: green (ruling below).** The row read: "no new or changed test is decided by elapsed time; product bounds
(`shutdownLimit`) are pinned by the typed error and its `context.DeadlineExceeded` cause; every wait is bounded by
`consumerDeadline(t)` or `hangGuard(t)`". Reviewed: the 28 new and 1 changed top-level tests of Phase 3 (`e2fbdeb`).

| Test | Asserts elapsed time |
| --- | --- |
| `TestClientCloseEndsPendingPOST`, legs `legacy` and `modern` | **yes**, bubble time equal to the injected 2 min (`mcp/close_pending_test.go`) |
| `TestClientCloseDrainBoundIsFiveSeconds` | **yes**, bubble time equal to 5 s (`mcp/close_pending_test.go`) |
| `TestLegacySessionExpiryLetsInFlightFinish`, leg `close` | **yes**, bubble time equal to the injected 2 min (`testExpiryCloseDuringDrain`, `mcp/legacy_expiry_test.go`) |
| `TestClientCloseBoundedOnBlockedPipe`, `TestClientCloseConcurrentIdempotent`, `TestClientCloseBoundedOnCommandPipe`, `TestClientCloseBoundedOnCommandPipeWindows`, `TestClientCloseIdleWaitsForCarrier`, `TestServerShutdownAfterAbortedCall` | no |
| `TestServerShutdownAfterCancelledCall`, `TestServerShutdownCancelledStillRunning`, `TestServerPipelineStopsAfterCancel`, `TestAdmittedOperationOutlivesALaterExpiry`, `TestEveryClientOperationAdmitsOnce` | no |
| `TestConsumerDeadlineMargin` (arithmetic over given times), `TestLegacySessionCarriesNoRequestMeta`, `TestEraLegacyRevisionInMetaRoutesModern`, `TestLargeResultsSlots`, `TestLargeResultsFollowFrame` (changed) | no |
| `TestLegacy404StartsExpiry`, `TestClosedSessionEndsPendingPOST`, `TestExpiredLegacySessionSendsNothing`, `TestReplyKeyEndToEnd`, `TestReplyDuplicateInFlight` | no |
| `TestReplyLedgerMarksWrittenOrClosed`, `TestLegacyBatchSSERepliesEndEntries`, `TestReplyAwait`, `TestReplyCancelEndsEntry`, `TestReplyKeyMatchesWireID` | no |

No test asserts wall-clock elapsed time. The three tests marked "yes" assert time on the `testing/synctest` bubble's
fake clock, beside the typed error and its causes. The row's words had no exception for a fake clock, so this was first
recorded as a finding. The owner ruled the same day, verbatim: "Amend R29: bubble time is allowed (Recommended)" (MADR
R29 as amended). The three tests stay, and R29 is green.

Noted: `internal/transporthandle` bounds its waits with its own hang guards (`replyGuard`, `awaitClosed`), derived
from `t.Deadline()`, not the two helpers the row names, which are in other packages.

**R54, the four remaining premises: all hold.** Read at `02e6684`; `git diff --name-only 0d57bb1 02e6684` names only
files under `docs/`, so the lines are the same at `0d57bb1`. go-sdk lines are `v1.9.1` in the module cache.

| Premise | Evidence |
| --- | --- |
| A duplicate in-flight ID gets no reply; an ID is freed before its reply is written | `internal/jsonrpc2/conn.go:612-614` clears the duplicate's ID, and `processResult` writes only for a call (`:733`); `:747-749` deletes the ID, `:750` writes |
| go-sdk's read goroutine starts inside `s.sdk.Connect`, after the mark | `mcp/server.go:341` (`TrackReplies`), `:345` (`s.sdk.Connect`); go-sdk `mcp/server.go:1570`, `mcp/transport.go:202` (`t.Connect`, whose `ioConn` goroutine starts at `:604`), `:224` (`NewConnection`), `internal/jsonrpc2/conn.go:259` (`go c.readIncoming`) |
| Every admitted call on a stream is answered, if at all, through `frameWriter.write` | go-sdk `conn.go:750` to `ioConn.Write` (`mcp/transport.go:882`) to the `IOTransport` writer, which is the `frameWriter` (`internal/transporthandle/io.go:48`, `:52-54`; `command.go:76`); `stream.go:530` is its only carrier write, the oversize replacement (`:518`) takes it too, and `:542` marks. No other path in the package answers a stream call |
| The operation's session ID is the request's `Mcp-Session-Id` on a legacy exchange and empty on a modern one | go-sdk `mcp/server.go:1857-1862` to `mcp/streamable.go:978`; an existing session is looked up by the header (`:668-672`), a new one takes `GetSessionID` (`:694-696`); the stateless path uses `""` (`:457`). Here: `internal/transporthandle/http_server.go:102-104` (modern is stateless), `:249` (publish), `mcp/subscriptions.go:535` (`c.sdk.ID()`). The `initialize` exchange has no request header and publishes nothing; its ledger is the connection's own |

**R55: not green.** Run as the step states, on a separate scratch clone at `e521376`:
`GOWORK=off go test -run '^TestServerShutdownAfterCancelledCall$' ./mcp` printed
`ok github.com/maccavelli/go-mcp-lib/mcp 0.702s [no tests to run]`, exit 0. The test is not in that tree:
`git ls-tree e521376` lists neither `mcp/shutdown_cancelled_test.go` (where it is now) nor `mcp/close_bound_test.go`
(where step 8 placed it), and R55's code came later. So the expected result ("passes because the reply is written and
its mark is dropped") cannot be observed at that commit. Nothing was ported or re-pinned. Resolutions for the owner:
(a) recommended: one run on a scratch clone of `main` with the go-sdk pin set back to `v1.8.0`, the "other pin" of the
MADR's row; whether that tree builds has not been tried; (b) amend R55's check to rest on the `v1.8.0` wire leg
`cancel-then-late-reply` alone; (c) leave it open.

The criteria row stays unticked and this PLAN stays `in-progress`: R55's other-pin run is the one item missing.

**R55, closed the same day: green.** Resolution (a) was ruled first, verbatim: "Run on main with go-sdk v1.8.0
(Recommended)". On a throwaway clone of `main` at `02e6684`, `go get github.com/modelcontextprotocol/go-sdk@v1.8.0`
downgraded the pin and `go build ./...` exited 1 with `mcp/operations.go:166:64: undefined: sdk.HasParams`, an API
used since `e2fbdeb`. The test was not run and no shim was added. `v0.3.0`'s `go.mod` requires go-sdk `v1.9.1`, so no
consumer can build it against `v1.8.0`. The owner then ruled, verbatim: "Amend R55: no subject (Recommended)" (MADR
R55 as amended). The other-pin run in step 8 and in the Row-to-test map is dropped. R55 rests on its ledger legs,
PL49 to PL52, `TestServerShutdownAfterCancelledCall` on the tree's pin and the `v1.8.0` wire leg
`cancel-then-late-reply`, run at `32134fb` on go-sdk `v1.9.1`:
`go test -count=1 -run '^TestReplyCancelEndsEntry$/^cancel-then-late-reply$' -v ./internal/transporthandle`, PASS.

Every Completion Criteria row is now met. This PLAN is `implemented`.
