---
status: accepted
date: 2026-12-30
decision-makers: repository owner
consulted: "this repository at 987f967 (main, 0029 Phase 4 in progress in the working tree: CHANGELOG.md only); go-sdk v1.9.1 at the pin; Go 1.27.5 standard library; mcp-server-magictools 0053-MADR-move-the-magictools-runtime-onto-go-mcp-lib.md and its S4 record review (batches 3 to 5, questions Q9, Q13, Q18), with magictools' cmd/mcp-server-magictools/root.go and main.go at its HEAD; owner rulings of 2026-12-30; record pass 2 (2026-12-30): the owner's rulings on rows NT0, IH8, NT7 and X7"
informed: "mcp-server-magictools (0053 S4 waits on this record's release); 0029's Phase 4 and Phase 5 (the v0.3.0 API check, CHANGELOG and tag)"
---

# Add a caller-stream Stdio transport, an initialized hook and `NotifyToolsChanged`, shipped in v0.3.0

## Context and Problem Statement

mcp-server-magictools' `0053-MADR-move-the-magictools-runtime-onto-go-mcp-lib.md` moves its runtime from go-sdk onto
go-mcp-lib (stage S4). Its record review found three things go-sdk gives magictools today that go-mcp-lib's owned API
does not, and the owner ruled on 2026-12-30 to ask go-mcp-lib for each one rather than work around it in magictools:

1. **Stdio over caller streams.** Ruling, verbatim: "Ask go-mcp-lib for a Stdio with streams". magictools moves the
   Go variable `os.Stdout` to `os.Stderr` and keeps the original as `RealStdout` (magictools
   `cmd/mcp-server-magictools/root.go:26-32`, `:31` is `os.Stdout = os.Stderr`), so stray prints cannot corrupt the
   protocol stream. go-mcp-lib's `transport.Stdio` reads the variable `os.Stdout` when it connects
   (`internal/transporthandle/stdio.go:26`), so every reply would go to stderr.
2. **An initialized hook.** Ruling, verbatim: "Ask go-mcp-lib for a hook". magictools' go-sdk `InitializedHandler`
   (magictools `cmd/mcp-server-magictools/main.go:409-455`) creates the per-session tool cache (`:418`), routes
   per-session state and cleans it up through `session.Wait` (`:423-441`), and in stdio mode starts the boot on the
   first handshake (`:447-454`). go-mcp-lib's `ServerOptions` has no such field (`mcp/server.go:33-79`).
3. **A tools list-changed signal.** Ruling, verbatim: "Ask go-mcp-lib for NotifyToolsChanged". After boot, magictools
   tells clients to re-read the tool list by adding and removing a dummy tool `__magic_sync_signal__` (magictools
   `main.go:1608-1621`).

Placement, ruled the same day, verbatim: "New record, inside v0.3.0 (Recommended)". `v0.3.0` is in release
preparation under `0029-PLAN-fix-stream-large-frame-throughput-and-bounded-session-close.md` (Phase 3 complete, Phase
4 in progress: after-fix benchmarks, the API stability check, `CHANGELOG.md`).

This record decides, for each of the three, whether new API is needed at all, its shape, its behaviour in every state
the review asked about, the tests and plants that pin it, and how it joins `v0.3.0` without disturbing 0029.

### Grounding facts (at `987f967`, go-sdk `v1.9.1`, Go 1.27.5)

`0029` Phase 3 (`8d75a52`) is the only commit since `v0.2.1` that touches the files cited here (`git log --oneline
v0.2.1..HEAD` over them); it changed two lines in `stdio.go` and `io.go`, four in `mcp/server.go` (`Server.Connect`
marks the carrier, `:283-287`) and five in `mcp/tools.go` (the cancelled-call boundary, `:142-146`). None of the
behaviour below came from it.

**Stdio.**

| Fact | Evidence |
| :--- | :--- |
| `transport.Stdio` is documented as closing stdin on termination while stdout "stays application-owned", with exclusive protocol use while connected and output descriptor state restored before close returns | `transport/transport.go:20-27` |
| Its transport acquires `os.Stdin` (owned) and `os.Stdout` (not owned) as native streams at `Connect`, reading the package variables at that moment | `internal/transporthandle/stdio.go:18-29` (`:22`, `:26`) |
| On darwin and linux a native stream duplicates the descriptor, sets it non-blocking, polls it with a private wake pipe, and on `Close` wakes any blocked read or write, restores the original `O_NONBLOCK` bit and closes the duplicate (and the original file only when owned) | `internal/transporthandle/stdio_unix.go:29-65`, `:67-121`, `:126-142` |
| On Windows a native stream duplicates the handle and, on `Close`, cancels a blocked synchronous read or write with `CancelSynchronousIo` before closing | `internal/transporthandle/stdio_windows.go:35-53`, `:100-131` |
| `transport.IO(reader, writer, limits)` already frames over any caller pair, refuses a nil reader or writer, and "transfers closure": its contract is that the pair's `Close` methods unblock pending IO | `transport/transport.go:81-89`; `internal/transporthandle/io.go:36-60` (`:38-40`) |
| go-sdk's `IOTransport` connection closes both the reader and the writer | go-sdk `v1.9.1` `mcp/transport.go:521-530`, `:940-946` |
| Closing a blocking `*os.File` does not interrupt a read already blocked on it: `FD.Close` waits for the descriptor only when it is non-blocking, and otherwise the last reference (the blocked read) closes it later | Go 1.27.5 `src/internal/poll/fd_unix.go:91-118` (`:107-115`) |
| A write to a broken pipe raises `SIGPIPE` and kills the program only for writes through `os` to descriptors 1 or 2; on any other descriptor the write fails with `EPIPE` | Go 1.27.5 `src/os/signal/doc.go:93-101` |

So `transport.IO(realStdin, realStdout, limits)` frames correctly today but breaks two parts of `Stdio`'s contract: a
`Shutdown` or `Close` cannot unblock the pending read on `os.Stdin` (a pipe in blocking mode), and the session's close
closes the real stdout. The owner ruled the dedicated constructor after the review offered `transport.IO` as its
recommended option (review Q9, option A).

**Initialized hook.**

| Fact | Evidence |
| :--- | :--- |
| go-sdk's `ServerOptions.InitializedHandler` "If non-nil, called when \"notifications/initialized\" is received" | go-sdk `v1.9.1` `mcp/server.go:98-99` |
| go-sdk calls it once, after marking the session initialized, and not for a notification that arrives before `initialize` or twice | go-sdk `mcp/server.go:1601-1629` (state set `:1608-1614`, refusals `:1616-1623`, call `:1624-1626`) |
| go-mcp-lib's `NewServer` builds go-sdk options without `InitializedHandler` | `mcp/server.go:205-216` |
| The 2026-07-28 revision has no `notifications/initialized`: go-sdk answers it, sent with the new protocol, with `-32601` | go-sdk `mcp/server.go:2246-2254` |
| A modern stream session takes its protocol version from its first new-protocol request | go-sdk `mcp/server.go:2265-2274` |
| go-mcp-lib's modern HTTP handler is stateless: each POST is its own go-sdk session | `internal/transporthandle/http_server.go:101-104` |
| go-sdk gates legacy calls only on `initialize`, not on `notifications/initialized`: once `initialize` is answered a client may send calls before it sends `initialized` | go-sdk `mcp/server.go:2205`, `:2277-2289` |
| go-sdk handles calls asynchronously but notifications synchronously, and jsonrpc2 hands queued messages to the handler one at a time, waiting for each until it returns or releases the queue | go-sdk `mcp/server.go:2291-2296`; `internal/jsonrpc2/conn.go:364-373`, `:654-676`, `:683-719` |
| The handler queue is unbounded: reading continues while a handler blocks | go-sdk `internal/jsonrpc2/conn.go:654-660` |
| A panic below go-mcp-lib's receiving middleware becomes a sanitized `-32603` and a `DiagnosticHandlerPanic` event | `mcp/dispatch.go:101-110`; `mcp/diagnostics.go:25-27` |
| User middleware already sees `notifications/initialized` with its owned session: the owned request view has optional params for it, and `Session()` is set from the go-sdk session | `mcp/middleware_bridge.go:114-116`, `:27-48` (`:40-42`); `mcp/request.go:28-31`, `:58-65`; `TestLegacyNotificationThroughLinks` (`mcp/ping_params_test.go:390-436`) |

So a middleware link can emulate the hook today, if it calls `next` first and acts only on a nil error, to keep go-sdk's
premature and duplicate refusals. The review offered that as its recommended option (Q13, option A) and noted that
only middleware sees the notification; the owner ruled the library hook.

**Tools list-changed.**

| Fact | Evidence |
| :--- | :--- |
| `Server.RemoveTools`' contract: the change "reaches modern clients listening through subscriptions/listen and legacy sessions as notifications/tools/list_changed" | `mcp/tools.go:229-240` |
| Both halves are tested: `TestConsumerRemoveToolsNotifiesModern` and `TestConsumerRemoveToolsNotifiesLegacy` | `mcp/consumer_api_test.go:60-61`, `:97-99` |
| go-sdk's `changeAndNotify` debounces a change by `notificationDelay` (10 ms), stops a pending send when there is no session, and `notifySessions` sends to every legacy session on the session channel and to every modern session's open `subscriptions/listen` streams that asked for that list | go-sdk `mcp/server.go:764`, `:771-790` (`:775-781`), `:792-828` |
| Each send runs in its own goroutine with a 10 s timeout; a failure is only logged to go-sdk's logger, which go-mcp-lib does not set | go-sdk `mcp/shared.go:529`, `:537-558`; `mcp/server.go:834-858`; 0025 MADR grounding (no go-sdk `Logger`) |
| go-sdk's `AddTool` "Assume[s] there was a change, since add replaces existing tools", so re-adding an existing tool notifies | go-sdk `mcp/server.go:380-385` |
| go-sdk keeps features in a map read through sorted keys, so replacing a tool with itself changes neither the set nor the order `tools/list` answers | go-sdk `mcp/features.go:40-45` |
| go-sdk's per-session `ServerSession.NotifyToolListChanged` reaches only that session's modern listens; "nothing is sent to earlier sessions" | go-sdk `mcp/server.go:1653-1675` |
| go-sdk exports no other way to send a notification to a legacy session (its exported `Server` and `ServerSession` methods) | go-sdk `mcp/server.go:301-2483` |
| go-mcp-lib admits `tools/call` by its own registry, and answers `tools/list` from go-sdk's set | `mcp/dispatch.go:261-295` (`:271`); `:249-260` |
| go-mcp-lib's `AddTool` registers both in its registry and in go-sdk | `mcp/tools.go:201-226` |

So the review's premise for Q18, "`RemoveTools` notifies legacy sessions only", does not hold: the dummy add and
remove already reaches both eras through go-mcp-lib. What it costs is a phantom tool: between the two calls the dummy
is in go-mcp-lib's registry and go-sdk's set, so a concurrent `tools/list` lists it and a concurrent `tools/call`
is admitted to it, and each signal compiles and discards a schema. Row NT0 puts the corrected premise to the owner.
*Record pass 2, 2026-12-30:* the owner ruled NT0 on the corrected premise, "Keep it, re-register a real tool
(Recommended)".

**API stability.**

| Fact | Evidence |
| :--- | :--- |
| 0029 Phase 4 step 2 compares `go doc -all` of every exported package outside `internal/` and `cmd/` between `v0.2.1` and HEAD and, as amended 2026-12-30, expects exactly three hunks, all in `./mcp` (`ClientOptions.ListenFailed`, `type ListenFailure`, `ClientSession.Close`'s doc); plant PL11 adds a dummy method | 0029 PLAN, Phase 4 step 2 |
| 0029 Phase 4 step 5 checks that `git diff --name-only e069dea4` names only 0029's Scope files and records | 0029 PLAN, Phase 4 step 5 |
| `CHANGELOG.md` `[0.3.0]` (being edited under 0029 Phase 4) says "`v0.3.0` adds two exported declarations" and has an `### Added` section | `CHANGELOG.md:17-41` (working tree) |
| This record adds no dependency: `golang.org/x/sys` is already required by the native streams | `internal/transporthandle/stdio_unix.go:12`; `stdio_windows.go:12` |
| Next record number | `python3 scripts/check_records.py --next` printed `0036` |

## Decision Drivers

* The owner's four rulings of 2026-12-30 (rows ST1, IH1, NT1, X2).
* Additive only: no existing exported declaration or behaviour changes; with the new names unused, every test passes
  unchanged. *(Phase 1, pass 2 (2026-12-30): one behaviour change was ruled, row ST14, `transport.Stdio`'s Windows
  `Shutdown` result.)*
* No go-sdk type reachable from the new names (magictools imports go-mcp-lib, never go-sdk).
* Parity with what each replaces: `transport.Stdio`'s close and ownership contract; go-sdk's `InitializedHandler`
  timing; go-sdk's own list-changed fan-out to both eras.
* Every decided row pinned by a test that has been seen to fail on a plant; tests decide by events, never by elapsed
  time (0029 R29).
* `v0.3.0`'s release work (0029 Phases 4 and 5) is not redone more than once, and its scope check stays meaningful.
* Local first: this macOS machine, the native Linux host and the native Windows laptop; never WSL.

## Considered Options

Per API (the owner ruled each "ask go-mcp-lib"; the options below are the shapes considered for that ask).

* **Stdio.** S-A: `transport.StdioStreams(in, out *os.File, limits *Limits)` on the existing native-stream path.
  S-B: a `Stdio` variant over `io.Reader`/`io.Writer`. S-C: no new API; document `transport.IO` over the saved files.
* **Initialized hook.** I-A: `ServerOptions.Initialized func(context.Context, *ServerSession)`, wired to go-sdk's
  `InitializedHandler`. I-B: no new API; document a middleware recipe. I-C: a general session-lifecycle callback
  (started, initialized, closed).
* **Tools list-changed.** T-A: `Server.NotifyToolsChanged()`, re-registering one current tool in go-sdk unchanged so
  go-sdk's own fan-out sends the notification. T-B: per-session fan-out through go-sdk's
  `ServerSession.NotifyToolListChanged`. T-C: a hidden reserved tool added and removed in go-sdk only. T-D: an upstream
  go-sdk change.

## Decision Outcome

Chosen options: "S-A", "I-A" and "T-A" (~~all proposed; rows IH8, NT0, NT7 and X7 are open~~ *record pass 2,
2026-12-30:* rows IH8, NT0, NT7 and X7 are ruled by the owner, and no row is open, so this record is `accepted`),
because:

* **S-A** is the only shape that keeps `Stdio`'s contract. S-B cannot unblock a pending read on an arbitrary reader,
  which is `transport.IO`'s job already, with its stated precondition. S-C fails that precondition for `os.Stdin`
  (fact rows: `fd_unix.go:107-115`) and closes the real stdout, and the owner ruled against it.
* **I-A** is a few lines over go-sdk's own handler: exactly once per session, after go-sdk's refusals, with go-sdk's
  timing, which is what magictools relies on today. I-B makes every consumer re-derive the "call `next`, then act on a
  nil error" rule. I-C is wider than any ask.
* **T-A** changes nothing a client can observe except the notification itself, and uses go-sdk's fan-out, the only
  path that reaches legacy sessions (fact rows). T-B misses every legacy session. T-C needs a reserved name hidden from
  `tools/list` and `tools/call`. T-D cannot ship in `v0.3.0`.

### State table

Status `decided` rows name the pinning test (PLAN Phase 1 or 2); `open` rows list options, recommended first.

#### `transport.StdioStreams`

| Row | Input or state | Status | Outcome | Test |
| :--- | :--- | :--- | :--- | :--- |
| ST1 | The ruled API | decided (owner, 2026-12-30) | `func StdioStreams(in, out *os.File, limits *Limits) (Handle, error)` in package `transport`. `Stdio` and `StdioWithLimits` are unchanged and keep reading `os.Stdin`/`os.Stdout` at `Connect`. Both build one `stdioTransport` that holds its two files | `TestStdioStreamsRoundTrip` |
| ST2 | Replies when the process has moved `os.Stdout` | decided | Frames go to `out` only. A test that swaps the variable `os.Stdout` to a pipe sees nothing on it, and every reply on `out` | `TestStdioStreamsRoundTrip` |
| ST3 | `in` or `out` nil | decided | Construction error, no handle, as `transport.IO` (`io.go:38-40`) | `TestStdioStreamsRejectsInput` |
| ST4 | `in == out` (one `*os.File`) | decided | Construction error. Two native streams over one open file description each record and restore its `O_NONBLOCK` bit (`stdio_unix.go:40`, `:58`, `:132-135`), so the bit is left as the last close restores it | `TestStdioStreamsRejectsInput` |
| ST5 | Distinct files for one descriptor, or two descriptors sharing one description (a terminal on 0 and 1) | out of scope | Pre-existing in `Stdio` for the same reason as ST4; not a protocol use. Follow-up in the PLAN | — |
| ST6 | `in` or `out` closed before `Connect` | decided | Acquisition is deferred to `Connect`, as `Stdio`'s is (`transport.go:24`); `Connect` returns an error and nothing is served. When `out` fails, the already acquired input stream is closed, and with it `in`, which the transport owns (`stdio.go:26-29`; `stdio_unix.go:137-139`), as `Stdio` does today | `TestStdioStreamsClosedFile` (two legs) |
| ST7 | Ownership at termination | decided | As `Stdio`: `in` is closed; `out` is not, and on darwin and linux its `O_NONBLOCK` bit is the value it had before `Connect`; the caller can still write to `out` | `TestStdioStreamsOwnership` |
| ST8 | `Shutdown` or `Close` while a read on `in` is pending (the reason `transport.IO` is not enough) | decided | The pending read returns and the session ends; no goroutine stays blocked on `in` (unix wake pipe, Windows `CancelSynchronousIo`) | `TestStdioStreamsCloseUnblocksRead` |
| ST9 | Writer error (the peer closed its read end) | decided | The write fails with `EPIPE` (unix) or a broken-pipe error (Windows), never a `SIGPIPE` exit, because it goes through a duplicate descriptor; the session ends with a transport error and in-flight calls end `ErrInterrupted` | `TestStdioStreamsWriterError` |
| ST10 | Concurrent writes (replies and notifications from many goroutines) | decided | Frames never interleave: one `frameWriter` and the native stream's mutex serialise them (`stdio_unix.go:68-69`; `stdio_windows.go:56-57`). Every line on `out` parses as one message. *Phase 1, pass 2 (2026-12-30):* the serialisation is three nested guards (go-sdk's write semaphore, `frameWriter`'s gate, the native stream's mutex), so a session-level test cannot see the inner one go; owner, verbatim: "Add the direct test (Recommended)" | `TestStdioStreamsConcurrentFrames` and, on one native stream, `TestStdioStreamsNativeConcurrentWrites` (repeat-race) |
| ST11 | The application writes to `out` while connected | out of scope | The caller's contract (`transport.go:22`: exclusive use while connected); the library cannot detect it | — |
| ST12 | Windows | decided | The same constructor uses the Windows native stream; ST2, ST3, ST4, ST6, ST8, ST9 and ST10 run on native Windows in `make preflight`'s Windows leg; ST7's flag leg is unix only (Windows has no such bit) | Windows leg of the tests above |
| ST13 | Limits | decided | As `StdioWithLimits`: nil selects defaults, the value is resolved and copied at construction, an invalid value returns the error and no handle | `TestStdioStreamsLimits` |
| ST14 | What `Shutdown` reports when it closes a pending read or write (Windows returned the cancelled operation's error) | decided (owner, 2026-12-30, Phase 1, pass 2) | Ruled, verbatim: "Map to os.ErrClosed on Windows (Recommended)". On every OS a read or write pending at `Close` returns `os.ErrClosed`, which the frame reader treats as a clean local close, so `Shutdown` returns nil. The Windows native stream maps a transfer's failure after `Close` began to `os.ErrClosed`. It changes `transport.Stdio`'s Windows result too (from `mcp: transport error: connection terminated` to nil). No caller or test in this repository matched the old Windows result | `TestStdioStreamsCloseError` (read and write legs, every OS); `TestStdioStreamsRoundTrip`, `TestStdioStreamsOwnership` and `TestStdioStreamsCloseUnblocksRead` assert `Shutdown` returns nil |

#### `ServerOptions.Initialized`

| Row | Input or state | Status | Outcome | Test |
| :--- | :--- | :--- | :--- | :--- |
| IH1 | The ruled API | decided (owner, 2026-12-30) | `Initialized func(context.Context, *ServerSession)` on `ServerOptions`, passed to go-sdk's `InitializedHandler`; the go-sdk session becomes the owned `*ServerSession`. A middleware recipe exists (fact rows) but is not the API | `TestInitializedHookOncePerSession` |
| IH2 | Nil hook | decided | No `InitializedHandler` is set; behaviour is unchanged | the existing suite, unchanged |
| IH3 | Normal, duplicate and premature `notifications/initialized` (legacy) | decided | Called once per session, after go-sdk has marked it initialized; a duplicate or a notification before `initialize` does not call it (go-sdk `:1616-1623`). *Phase 1, pass 4 (2026-12-30):* on a stream connection whose `initialize` negotiated 2025-11-25 or earlier, a request whose `_meta` declares 2026-07-28 does not call it before `notifications/initialized`: IH8's early call is decided from the revision `initialize` negotiated (its result's, not the one the client requested), never from a request's `_meta`. Owner, verbatim: "Pass 4: gate on session version (Recommended)" | `TestInitializedHookOncePerSession` (~~three~~ five legs; pass 4 adds the two `legacy-session-modern-meta` legs: `initialize` requesting 2025-11-25, and requesting 2026-07-28, which go-sdk negotiates down to 2025-11-25) |
| IH4 | Ordering versus requests | decided | The hook returns before any message read after the `initialized` notification is dispatched on that session (synchronous notification, sequential queue). A call the client sent after the `initialize` reply but before `initialized` may run before or during the hook; documented | `TestInitializedHookPrecedesLaterRequests` (sequence marks, no clock) |
| IH5 | A hook that blocks | decided | That session's dispatch waits (reading continues into go-sdk's queue); other sessions are unaffected. Documented: return promptly and start long work, such as magictools' boot, in a goroutine. Closing stays bounded by 0029's bounds | `TestInitializedHookBlocks` (a second session is served while the first hook is held; the first session's queued call is answered after release) |
| IH6 | A hook that panics | decided | Recovered by the receiving middleware: a `DiagnosticHandlerPanic` event, no reply (it is a notification); the session stays initialized (go-sdk set the state before the call) and serves later requests. *Phase 1, pass 2 (2026-12-30):* on a modern (2026-07-28) session the trigger is a call, not a notification; owner, verbatim: "Log it, still serve the request (Recommended)": the diagnostic is emitted and the triggering request is still served | `TestInitializedHookPanics` (legacy and 2026-07-28 legs) |
| IH7 | Legacy sessions on every carrier | decided | Fires for legacy stream sessions (`Stdio`, `StdioStreams`, `IO`, `InMemory`) and once per legacy HTTP session | `TestInitializedHookOncePerSession` (stream and legacy HTTP legs) |
| IH8 | Modern sessions (2026-07-28: no `notifications/initialized`) | ~~**open**~~ decided (owner, 2026-12-30, record pass 2) | ~~(a) **Recommended:** fire once per modern *stream* connection, before its first new-protocol request is dispatched, through a per-connection once-gate that holds concurrent first requests until the hook returns; never for the stateless modern HTTP handler, which has no session. Cost: era-dependent semantics, more code and tests. (b) Legacy only, documented; a modern consumer starts per-connection work itself. Cost: a 2026-07-28 client over magictools' stdio would never trigger its boot. (c) Fire for every modern request. Cost: wrong for a per-session hook~~ Ruled, verbatim: "Fire on the first request (Recommended)", option (a). For a modern session the hook runs once, before the first request is dispatched: once per modern *stream* connection, through a per-connection once-gate that holds concurrent first requests until the hook returns, so none is dispatched before it returns; later requests pass the gate without calling it. Never for the stateless modern HTTP handler, which has no session. IH5, IH6, IH9 and IH10 apply to this call as to the legacy one. Cost accepted: era-dependent semantics, more code and tests | `TestInitializedHookModernFirstRequest`: a modern stream leg (the hook's return mark precedes the first request's handler mark; two concurrent first requests both wait for it; a later request does not call it again) and a modern HTTP leg (never called) |
| IH9 | The hook waits on its own session | decided | Documented: the hook must not call `Wait`, `Close` or `Shutdown` on its session synchronously (the session's queue is held by the hook); it may start them in a goroutine, magictools' cleanup pattern | `TestInitializedHookWaitInGoroutine` |
| IH10 | Context | decided | `ctx` carries the notification's values and is not for work that outlives the hook | documentation only |

#### `Server.NotifyToolsChanged`

| Row | Input or state | Status | Outcome | Test |
| :--- | :--- | :--- | :--- | :--- |
| NT0 | The ruling's premise ("`RemoveTools` notifies legacy sessions only") is contradicted by `mcp/tools.go:229-231` and the two consumer tests | ~~**open**~~ decided (owner, 2026-12-30, record pass 2) | ~~(a) **Recommended:** keep `NotifyToolsChanged`: the dummy add and remove lists and admits a phantom tool and compiles a schema per signal. Cost: one exported method. (b) Drop it; magictools keeps its dummy through go-mcp-lib's `AddTool`/`RemoveTools`, which reach both eras. Cost: the phantom window. (c) Drop it; magictools signals by re-adding one of its real tools. Cost: the trick lives in every consumer~~ Ruled, verbatim: "Keep it, re-register a real tool (Recommended)", option (a). `RemoveTools` already reaches both eras; `NotifyToolsChanged` stays, and re-registers one existing tool unchanged (NT2) so go-sdk notifies, with no phantom tool: no name outside the registry is ever in go-sdk's set or admitted to `tools/call`. Cost accepted: one exported method | `TestNotifyToolsChangedListUnchanged`, extended: the name the call re-registers in go-sdk, recorded through an unexported test seam, is one of the registry's own names |
| NT1 | The ruled API | decided (owner, 2026-12-30) | `func (s *Server) NotifyToolsChanged()`, no return value, like `RemoveTools`. A nil server is a no-op | `TestNotifyToolsChangedLegacy` |
| NT2 | Mechanism | decided | Under the registry lock, re-register one current tool's go-sdk registration unchanged (the same `*sdk.Tool` and dispatch, kept on the registration); go-sdk treats it as a change and runs its own debounced fan-out. `tools/list` content and order do not change | `TestNotifyToolsChangedListUnchanged` |
| NT3 | Legacy sessions | decided | Each gets one `notifications/tools/list_changed` on its session channel | `TestNotifyToolsChangedLegacy` |
| NT4 | Modern sessions | decided | Delivered on each open `subscriptions/listen` that asked for tool changes; a modern client with no listen receives nothing (protocol design) | `TestNotifyToolsChangedModern` (via `ClientOptions.ToolsChanged`) |
| NT5 | Coalescing | decided | Calls within go-sdk's 10 ms window, and any `AddTool` or `RemoveTools` in it, produce one notification per session; documented as asynchronous | documentation only: this is go-sdk's debounce, and proving that no second notification follows needs a clock (X4); NT3 and NT4 wait for the one event |
| NT6 | No sessions (also after `Server.Shutdown`) | decided | No-op, no error; go-sdk stops any pending send | `TestNotifyToolsChangedNoSessions` |
| NT7 | No tool registered (`DeclareTools` set, empty set) | ~~**open**~~ decided (owner, 2026-12-30, record pass 2) | ~~(a) **Recommended:** no-op, documented ("nothing to re-read"). Cost: a server whose tool list is composed by middleware over an empty registry cannot signal. (b) Add and remove a reserved tool in go-sdk only, and drop unregistered names from `tools/list` results. Cost: a filter on every `tools/list`, with paging. (c) Return an error. Cost: a signature with an error for one case~~ Ruled, verbatim: "No-op, return nil (Recommended)", option (a). The call registers nothing in go-sdk, sends nothing and returns; documented ("nothing to re-read"). NT1's signature has no return value, so "return nil" reads as: no error is reported, and none could be. Cost accepted: a server whose tool list is composed by middleware over an empty registry cannot signal | `TestNotifyToolsChangedEmptyRegistry`: with `DeclareTools` set and no tool, the call returns without a panic and the test seam records no go-sdk registration |
| NT8 | A session closing when the debounced send fires | decided | The send to it fails inside go-sdk and is dropped (no logger); other sessions still receive theirs; no panic, no deadlock | `TestNotifyToolsChangedClosedSession`, and `TestNotifyToolsChangedConcurrent` under repeat-race |
| NT9 | Concurrent `AddTool`, `RemoveTools` and `NotifyToolsChanged` | decided | Serialised by the registry lock; no race report; the registry and go-sdk's set stay equal | `TestNotifyToolsChangedConcurrent` (repeat-race) |
| NT10 | Capability | decided | Unchanged by the call. Sent with or without `DeclareTools` (go-sdk sends when the tools capability is absent or has `listChanged`) | `TestNotifyToolsChangedLegacy` (both settings) |
| NT11 | A legacy session between `initialize` and `initialized` | out of scope | go-sdk sends list-changed to it as it does for `RemoveTools` (its own TODO, `shared.go:541-542`); pre-existing | — |

#### Cross-cutting

| Row | Input or state | Status | Outcome | Test |
| :--- | :--- | :--- | :--- | :--- |
| X1 | API stability | decided | Additive: three exported declarations, no existing one changed, no go-sdk type reachable. The `v0.3.0` `go doc -all` diff gains ~~three~~ four hunks: `func StdioStreams(in, out *os.File, limits *Limits) (Handle, error)` in `./transport`, the `ServerOptions.Initialized` field and `func (s *Server) NotifyToolsChanged()` in `./mcp`, and the doc comment of `DiagnosticHandlerPanic` in `./mcp` (seven hunks in all with 0029's three). *(Phase 2, pass 1, 2026-12-31; owner, verbatim: "Accept 7, amend records (Recommended)": the seventh hunk is the doc comment of `DiagnosticHandlerPanic` in `./mcp`, fixed in Phase 1, pass 4; no declaration changed.)* | 0029 Phase 4 step 2's diff, re-run |
| X2 | Release | decided (owner, 2026-12-30, verbatim: "New record, inside v0.3.0 (Recommended)") | Inside `v0.3.0`. `CHANGELOG.md` `[0.3.0]` links this record, its count of added declarations becomes five, and `### Added` gains the three entries | PLAN Phase 2 read-back |
| X3 | No new dependency | decided | `go.mod` and `go.sum` unchanged in both modules | 0029 G9 |
| X4 | Wall-clock-free tests | decided | No sleeps and no elapsed-time assertions; waits are events bounded by `hangGuard(t)` or `consumerDeadline(t)`; the debounced send is awaited as an event; ordering is proved by sequence marks | review of each test; G10 repeat-race |
| X5 | Hosts | decided | Commit gate on this macOS machine; the native Linux and native Windows legs run in 0029 Phase 5's three-leg `make preflight` and Linux repeat-race; no WSL | 0029 Phase 5 |
| X6 | Consumer contract | decided | `internal/contracttest/consumers/magictools_test.go` gains a leg in magictools' shape: `StdioStreams` with `os.Stdout` swapped, an `Initialized` hook that starts work once, and `NotifyToolsChanged` after it | `TestConsumerMagicToolsSessionHooks` |
| X7 | Order against 0029 Phase 4, now in progress | ~~**open**~~ decided (owner, 2026-12-30, record pass 2) | ~~(a) **Recommended:** 0029 Phase 4's current pass finishes and is committed as is; this record's Phases 1 and 2 land after it; 0029 Phase 4 steps 2, 3 and 5 re-run once at the final candidate C, with a dated 0029 deviation (the API diff expects six hunks; the scope check skips this record's commits by SHA, as 0024 V35 did). Cost: one extra run of 0029's Phase 4 gates. (b) Pause 0029 Phase 4 until this record lands, then run it once. Cost: the other agent stops now. (c) Ship this record in `v0.3.1` instead. Cost: reverses the placement ruling~~ Ruled, verbatim: "Let Phase 4 finish, then rerun (Recommended)", option (a). 0029 Phase 4 completes and is committed as is; this record's Phases 1 and 2 build and land after it; 0029 Phase 4's API check, CHANGELOG and release preparation (steps 2, 3 and 5) re-run once at the final candidate C, expecting this record's three additions (~~six~~ seven hunks in all, with the `DiagnosticHandlerPanic` doc comment) *(Phase 2, pass 1, 2026-12-31; owner, verbatim: "Accept 7, amend records (Recommended)": the seventh hunk is the doc comment of `DiagnosticHandlerPanic` in `./mcp`, fixed in Phase 1, pass 4; no declaration changed.)*, under a dated 0029 deviation (the scope check skips this record's commits by SHA, as 0024 V35 did); 0029 Phase 5 then tags `v0.3.0` on the owner's word. Cost accepted: one extra run of 0029's Phase 4 gates | PLAN Phase 2 steps 3 and 5: the ~~six-hunk~~ seven-hunk diff, and the 0029 deviation text handed to the owner |
| X8 | A required test that only some OSes build (`TestStdioStreamsOutputFlagRestored` is `darwin \|\| linux`; `tools/test-inventory.json` had no platform field, so native Windows failed with "missing required passing test") | decided (owner, 2026-12-31, Phase 1, pass 5) | Ruled, verbatim: "Add a platforms field (Recommended)". An inventory entry may carry `platforms`, a non-empty list of `darwin`, `linux` and `windows`; the checker requires that test only on the OSes named. An entry without it is required everywhere, as before. An empty list, an unknown name or a value that is not a list of names is refused as a malformed inventory, on every OS. The `darwin \|\| linux` test carries `["darwin", "linux"]` | `TestRepairA02GateAccounting.test_required_case_platforms` (`scripts/test_gate.py`); `make test` on native Windows |

## Consequences

* Good, because magictools' S4 can drop its three go-sdk dependencies without workarounds that change behaviour
  (stderr replies, an unclosable stdin, a phantom tool).
* Good, because each API reuses a path that is already tested (native streams, go-sdk's handler, go-sdk's fan-out).
* Neutral, because `v0.3.0` gains three exported declarations, and 0029's API check and CHANGELOG say so.
* Bad, because `v0.3.0`'s release work runs part of 0029 Phase 4 again (X7 (a)) ~~or waits (X7 (b))~~ *(record
  pass 2, 2026-12-30: X7 ruled (a))*.
* *Record pass 2, 2026-12-30:* Bad, because the hook's timing differs by era: after `initialized` for legacy
  sessions, before the first request for modern stream connections, and never for stateless modern HTTP (IH8).
* Bad, because the hook inherits go-sdk's synchronous timing: a careless hook stalls its own session (IH5, documented).
* Bad, because `NotifyToolsChanged` is asynchronous and reports no delivery (NT1, NT8), like `RemoveTools`.

## Confirmation

Every decided row's test exists, fails on its plant in a scratch clone (PLAN plants), and passes at the candidate;
0029 Phase 4 step 2's diff shows exactly the ~~six~~ seven expected hunks *(Phase 2, pass 1, 2026-12-31; owner, verbatim: "Accept 7, amend records (Recommended)": the seventh hunk is the doc comment of `DiagnosticHandlerPanic` in `./mcp`, fixed in Phase 1, pass 4; no declaration changed.)*; 0029 Phase 5's three-leg `make preflight` and Linux
repeat-race pass at the candidate that carries this record.

## Pros and Cons of the Options

### S-A: `StdioStreams(in, out *os.File, …)`

* Good, because it keeps `Stdio`'s close, ownership and flag-restore contract on both OS families.
* Good, because it is one constructor over existing code.
* Bad, because it takes `*os.File`, not any reader (by necessity: native acquisition needs a descriptor).

### S-B: over `io.Reader`/`io.Writer`

* Good, because it accepts any stream.
* Bad, because it cannot unblock a pending read; it is `transport.IO` again.

### S-C: document `transport.IO`

* Good, because it adds nothing.
* Bad, because it leaves a blocked read on `os.Stdin` at shutdown and closes the real stdout; ruled out by the owner.

### I-A: `ServerOptions.Initialized`

* Good, because it has go-sdk's exact semantics and timing, once per session.
* Bad, because its era semantics need IH8's ruling. *(Record pass 2, 2026-12-30: ruled, "Fire on the first request
  (Recommended)".)*

### I-B: middleware recipe

* Good, because it needs no new API.
* Bad, because each consumer must order `next` and the error check correctly, and the ruling asked for a hook.

### I-C: session-lifecycle callbacks

* Good, because it would cover start and close too.
* Bad, because no consumer asked for it; `ServerSession.Wait` already covers close.

### T-A: re-register one tool

* Good, because nothing visible changes and go-sdk's fan-out reaches both eras.
* Bad, because with no tool registered there is nothing to re-register (NT7).

### T-B: per-session go-sdk notify

* Good, because it is go-sdk's documented per-session API.
* Bad, because it reaches no legacy session.

### T-C: hidden reserved tool

* Good, because it works with an empty registry.
* Bad, because it needs a reserved name and a `tools/list` filter.

### T-D: upstream go-sdk

* Good, because the API would belong where the fan-out lives.
* Bad, because it cannot ship in `v0.3.0`.

## More Information

* Implementation plan:
  [0036-PLAN-add-stdio-streams-initialized-hook-and-notify-tools-changed.md](0036-PLAN-add-stdio-streams-initialized-hook-and-notify-tools-changed.md).
* Related records: [0029-MADR-fix-stream-large-frame-throughput-and-bounded-session-close.md](0029-MADR-fix-stream-large-frame-throughput-and-bounded-session-close.md)
  (the `v0.3.0` release work this joins), [0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md](0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md)
  (`StdioWithLimits`, and V35's skip-by-SHA scope check), [0025-MADR-add-a-pre-observation-request-hook.md](0025-MADR-add-a-pre-observation-request-hook.md)
  (the last additive hook asked for by magictools).
* Consumer record: mcp-server-magictools `0053-MADR-move-the-magictools-runtime-onto-go-mcp-lib.md` (S4).

**Record pass 2, 2026-12-30 (the owner's rulings on the open rows).** Verbatim:

* NT0: "Keep it, re-register a real tool (Recommended)". `RemoveTools` already reaches both eras; the API re-registers
  one existing tool unchanged so go-sdk notifies, with no phantom tool.
* IH8: "Fire on the first request (Recommended)". For a modern session the hook runs once, before the first request
  is dispatched (per modern stream connection; never for the stateless modern HTTP handler).
* NT7: "No-op, return nil (Recommended)". `NotifyToolsChanged` has no return value (NT1), so the call simply returns
  and reports nothing.
* X7: "Let Phase 4 finish, then rerun (Recommended)". 0029 Phase 4 completes; this record builds; 0029 Phase 4's API
  check, CHANGELOG and release preparation re-run, expecting the three additions; 0029 Phase 5 then tags `v0.3.0`.
* The placement, already in X2, quoted verbatim: "New record, inside v0.3.0 (Recommended)".

Changed: the frontmatter (`status: accepted`, `consulted`); the Decision Outcome's opening line; rows IH8, NT0, NT7, X2
and X7 (old options struck); the NT0 premise paragraph; Consequences; I-A's Bad line. No row is open. The consumer,
mcp-server-magictools 0053, records these rulings in its rows R7, R14, R21 and R27.

**Phase 1, pass 2 (2026-12-30), the owner's rulings on the build's findings.** Verbatim:

* ST10's plant: "Add the direct test (Recommended)".
* IH8's per-connection state: "Add the file to scope (Recommended)" (the PLAN's scope).
* Windows `Shutdown`: "Map to os.ErrClosed on Windows (Recommended)" (row ST14).
* A panicking hook on a modern session: "Log it, still serve the request (Recommended)" (row IH6).

Changed: row ST14 added; rows ST10 and IH6 and the "Additive only" driver amended. No row is open.
