---
status: accepted
date: 2026-12-26
decision-makers: repository owner
consulted: "this repository at e069dea4 (main, one docs-only commit past v0.2.1 / 54881b52), read only; GitHub issue #2; pinned upstream github.com/modelcontextprotocol/go-sdk v1.8.0 (module cache); Go 1.27.5 encoding/json/v2 sources; 0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md; a darwin CPU profile and two Linux reproductions of the single subtest (2026-12-26, recorded in the first PLAN's Execution Record); caller and callee views of the same profile (2026-12-26, evidence E4 of the second PLAN); the missing-case record review of R21–R46 (2026-12-26, at e069dea4, cites re-verified in record pass 3)"
informed: "downstream go-mcp-lib consumers (mcp-server-duckduckgo at v0.2.1, mcp-server-magictools fleet module at v0.2.0); Linux race qualification records"
---

# Fix stream large-frame throughput, bounded session close, test deadline margin, and redundant owned validation passes

## Context and Problem Statement

GitHub issue #2 reports that `TestLargeResultsFollowFrame/stream-wide-64` (`mcp/message_bound_live_test.go:70-185`)
fails under `go test -race` with `mcp: cancelled: operation cancelled` from `ClientSession.CallTool`, and that
`t.Cleanup` then does not return before the package timeout fires. The same failure signature was recorded on two
independent Linux `go1.27.5 linux/amd64` (`CGO_ENABLED=1`, GCC 15.2.0) environments: a WSL 2 Ubuntu 26.04 target and
a 4-CPU native Linux host. Neither failure emitted `WARNING: DATA RACE`, and disposable positive and negative race
controls on both hosts verified that the race detector itself works as expected. Issue #2 also correctly rules out
HFSC (`TestNoHFSCDependency` in `mcp/binary_delivery_test.go:279` enforces that `go-mcp-lib` has no HFSC dependency;
the test payload is `mcp.ImageResult`).

Read-only inspection at `e069dea4c575f2be53cbf086d571478aa2193631`, a CPU profile, and two reproductions resolve the
diagnostic questions in issue #2. The failure is a budget failure surfaced through a test-harness timer collision, and
the slow call is dominated by the owned validation and conversion passes, not by stream framing:

1. **The failing runs were under budget.** One isolated 20 MiB `stream-wide-64` call takes 77.17 s on the 4-CPU Linux
   host and 54.00 s on this macOS machine under `-race` with `GOMAXPROCS=2`. The 11-test large-payload set measured
   839.8 s on the Linux host (0024 Amendment D6), and the gate's declared race bound is `-timeout=1140s`. The recorded
   failures ran the 26-case parent under `-timeout 165s` and the `^(Test[J-L]|TestQ)` set under `-timeout 5m`, so
   `consumerDeadline(t)` expired (`context.DeadlineExceeded`) mid-transfer, which `ClientSession.CallTool` correctly
   reports as `mcp: cancelled: operation cancelled`. `make preflight` certified `54881b52` (the same Go sources as
   `e069dea4`) on the Linux role at the declared bound (0028 PLAN, Phase P6).
2. **Where the 20 MiB call spends its CPU (profile, 2026-12-26).** In a darwin `-race`, `GOMAXPROCS=2` CPU profile of
   the isolated subtest (49.47 s of samples), all of `internal/transporthandle` accounts for 2.05 s (4.1%):
   `frameReader.line`'s byte loop 0.05 s, both sides' `overValueCap` scans 0.17 s, and `bufio.Reader.ReadByte` 0.03 s
   of the 12.71 s of attributed race instrumentation, against 11.2 s for `encoding/json/jsontext` token decoding and
   re-encoding. The owned passes dominate: `protocol.validateBinding` 8.72 s (17.6%), `Server.outputValidation`
   5.92 s (12.0%), the client's `CallToolResult.UnmarshalJSONFrom` 4.62 s (9.3%), `convertClientResult` 3.59 s,
   `ownedToolResult` 3.40 s, `finalResultCheck` 2.94 s, and `ImageResult` 2.52 s. Rewriting the stream byte loops and
   removing the duplicate value-cap scan therefore cannot shorten this call by more than a few percent (R21, ruled).
   These figures are cumulative and overlap (item 5 gives the disjoint split).
   On the Linux host, run one after the other, `http-json-wide-64` took 85.46 s and `stream-wide-64` 82.75 s (PLAN
   evidence E3): the HTTP JSON path, which has no byte loop, is no faster.
3. **The cleanup "hang" is a 5 s-vs-5 s timer collision on a non-cancellable server pipeline.** `consumerDeadline(t)`
   (`mcp/consumer_server_test.go:23-35`) ends the call 5 s before `t.Deadline()`; `connectEnds`'s cleanup
   (`:91`) closes the client, then calls `ServerSession.Close()` -> `Shutdown`, whose caller-side bound is
   `shutdownLimit = 5 * time.Second` (`mcp/subscriptions.go:19`, `:399-414`). A Linux reproduction with
   `-timeout 45s` (PLAN Execution Record, E1) failed at `message_bound_live_test.go:180` with the same error, then
   panicked at 45 s with: no client goroutine left (`ClientSession.Close()` had returned), the cleanup in `Shutdown`'s
   `select` (`subscriptions.go:409`), the detached `c.shutdown` worker in `c.sdk.Close()` (`:476`) waiting in
   `jsonrpc2.Connection.wait`, and the server handler goroutine (started at go-sdk `internal/jsonrpc2/conn.go:684`)
   still running on CPU. The handler keeps `s.incoming == 1`, so `jsonrpc2.Connection.Close()` cannot close the
   carrier, and the cancelled call's owned result pipeline does not observe cancellation (R23, ruled). Issue #2's
   own record from the native Linux host says the same: "Cleanup was still in `ServerSession.Shutdown`".
4. **A separate, unobserved hazard in `ClientSession.Close()`.** `ClientSession.Close()` (`mcp/client.go:354-368`) has
   no bound. go-sdk's `call()` (`mcp/transport.go:314-322`) sends `notifications/cancelled` from a goroutine after a
   caller's context ends, raising `outgoingNotifications`; its 5 s `notifyCancellationTimeout` (`:30`) is checked by
   `ioConn.Write` only before the blocking `rwc.Write` (`:762-766`, `:807`). A peer that stops reading leaves that
   write blocked, the connection never idle (`internal/jsonrpc2/conn.go:144-146`), and `Close()` waiting forever. This
   was found by reading; neither issue #2's records nor the reproduction show it, because the server's read loop keeps
   draining its input while its handler runs.
5. **The owned passes validate the same 20 MiB value ten times (added 2026-12-26, record pass 2).** Split into
   disjoint callers (second PLAN, evidence E4), the library's owned passes of one round trip take 12.45 s of the
   49.47 s: `ImageResult` 2.52 s, `ownedToolResult` 3.40 s, `finalResultCheck` 2.94 s and `convertClientResult`
   3.59 s, plus 2.22 s in the test's `AsImageContent` accessor (14.67 s, 29.7%, with it). `Server.outputValidation`'s
   5.92 s is cumulative over the handler, `ImageResult` and `ownedToolResult`; its own work, a structured-content check
   (`mcp/middleware.go:82-104`), does not appear. `CallToolResult.UnmarshalJSONFrom`'s 4.62 s sits inside the two
   `FromSDK` calls. Inside these passes, `protocol.validateBinding` runs ten times on the full payload by the code
   paths traced in E4 (a count the second PLAN pins with a test hook before any change; 8.72 s in all), and
   97.9% of its time (8.53 s) is `codec.Unmarshal` of the body into `any`; the schema check itself is 0.10 s. Five of
   the ten calls are implied by another that already passed on the same bytes: a nested `ContentBlock` or
   `ImageContent` re-validated inside a parent whose schema reaches it by a static `$ref`, a union value re-validated
   when it is marshalled after being validated at construction, and `ContentBlockFromImageContent` re-validating the
   bytes it has just validated as `ImageContent`. Those five calls measured 4.46 s (30.4% of the 14.67 s).

`largeResultsParallel = 4` (`mcp/message_bound_live_test.go:68`) also oversubscribes `GOMAXPROCS=2` runs 2:1, and a
slot is released (`:149`) as soon as `Shutdown` returns, while the cancelled case's server pipeline is still running.

### Facts grounded at `e069dea4` (2026-12-26)

| Item | Observed | Evidence |
| :--- | :--- | :--- |
| Revision diff between `54881b52` (`v0.2.1`) and `e069dea4` (`main`) | Zero Go, module, or test changes: `e069dea4` edits only `docs/README.md` and `docs/decisions/0028-PLAN-stop-recomputing-the-validation-cache-key-per-message.md` (39 insertions, 3 deletions). Both revisions build `./mcp` from the same Go sources, so the passing isolated run at `54881b52` (77.17 s, `-timeout 120s`) and the failing parent run at `e069dea4` (`-timeout 165s`) differ in workload and timeout, not code | `git diff --stat 54881b52 e069dea4` |
| Origin of `mcp: cancelled: operation cancelled` | `TypedError.Error()` (`mcp/errors.go:76-78`) prints kind and message; `typed(ErrCancelled, "operation cancelled", ...)` comes from `operationError` (`:127-132`), which `requestFailure` (`mcp/fulfillment.go:147-150`, called at `:110-112`) reaches only when the caller's `ctx.Err() != nil`. The server's `dispatch.go:194-195` `ErrCancelled` leaves as a `*jsonrpc.Error`, which a live client classifies as `ErrToolCall` ("request failed"), never with this text. The Linux reproduction ended the caller's context at `t.Deadline() - 5s` and printed this text | `mcp/errors.go:42`, `:76-78`, `:127-132`; `mcp/fulfillment.go:110-112`, `:147-170`; `mcp/dispatch.go:183-199` |
| Runtime budget vs. ad-hoc failing runs | `TestLargeResultsFollowFrame` defines 26 parallel subtests: twelve at a 16 MiB frame, twelve at 64 MiB (5 MiB image, two 3 MiB images, 5 MiB audio, 5 MiB blob carried as 6.67 MiB of base64), and two 20 MiB `wide` cases (`stream-wide-64` 17th, `http-json-wide-64` 22nd), capped at `largeResultsParallel = 4`. 0024 Amendment D6 measured the 11-test large-payload set at 839.8 s on the 4-CPU Linux host under `-race`, `GOMAXPROCS=2`, build included; `scripts/gate_common.py:29-30` declares `RACE_TIMEOUTS["runtime"] = 1200` with `TIMEOUT_GRACE = 60` (`-timeout=1140s`). Both recorded failures ran with `165s` or `5m` | `mcp/message_bound_live_test.go:65-185`; `scripts/gate_common.py:29-30`; [0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md](0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md) Amendment D6 |
| CPU attribution of the isolated 20 MiB stream call | darwin, `-race`, `GOMAXPROCS=2`, PASS in 54.00 s; 49.47 s of samples, 43% of them `__tsan_read` without a Go caller. `internal/transporthandle` total 2.05 s (4.1%): `limits.check` 1.31 s, `frameReader.Read` 1.12 s (of which `frameReader.line` 0.05 s and `RawResults.record` 0.40 s), `frameWriter.write` 0.73 s, `overValueCap` 0.17 s. Owned passes: `protocol.validateBinding` 8.72 s, `Server.outputValidation` 5.92 s, `CallToolResult.UnmarshalJSONFrom` 4.62 s, `convertClientResult` 3.59 s, `ownedToolResult` 3.40 s, `finalResultCheck` 2.94 s, `ImageResult` 2.52 s, test `assertDelivered` 2.22 s | `go tool pprof -top -cum` on the profile (PLAN Execution Record, evidence E2) |
| Stream byte-by-byte write and read loops | `frameWriter.write` (`internal/transporthandle/stream.go:339-347`) copies outbound bytes one at a time; `frameReader.line` (`:69-101`) reads inbound bytes one at a time (`r.reader.ReadByte()` + `append`), together ~42 million iterations for a 20,971,520-byte payload. Measured share: under 1% of the call's CPU (row above), and on Linux `http-json-wide-64` (85.46 s) is no faster than `stream-wide-64` (82.75 s), so the stream cases are not stragglers because of framing (PLAN evidence E3). HTTP JSON uses bulk `append` (`http_server.go:378`) and `io.ReadAll` (`http_client.go:102`, `readBody` `:151`) | `internal/transporthandle/stream.go:69-101`, `:331-391`; `internal/transporthandle/http_server.go:378`; `internal/transporthandle/http_client.go:102`, `:146-159` |
| Small buffer over synchronous `io.Pipe()` | `streamEnds` (`mcp/oversize_test.go:51-64`) connects peers through two unbuffered `io.Pipe()` pairs; `newFrameReader` (`stream.go:60-62`) wraps every source in `bufio.NewReaderSize(source, 4096)`, so a 20 MiB frame crosses in ~5,120 goroutine handoffs (`runtime.pthread_cond_signal` 1.86 s flat in the profile) | `mcp/oversize_test.go:51-64`; `internal/transporthandle/stream.go:60-62` |
| `newFrameReader` call sites (every reader R4 would resize) | `io.go:50` (`transport.IO`), `stdio.go:33` (`transport.Stdio`), `command.go:74` (`transport.Command` child pipe), `http_client.go:393` (each HTTP SSE response stream), `legacy_get.go:121` (legacy GET stream), `http_server.go:389` (each outbound SSE event, in memory) | `internal/transporthandle/*.go` |
| Every stream transport reaches go-sdk through `sdk.IOTransport` | `transport.IO`, `transport.Stdio` and `transport.Command` pass the guarded `frameReader` / `frameWriter` as `sdk.IOTransport{Reader, Writer, MaxLineLength: frame + 2}`; go-sdk's `ioConn` read goroutine decodes them with `json.NewDecoder` and `Write` calls `rwc.Write` | `internal/transporthandle/io.go:48-56`, `stdio.go:33-40`, `command.go:74-76`; `go-sdk@v1.8.0` `mcp/transport.go:159-160`, `:500-560`, `:760-809` |
| Duplicate outbound `overValueCap` scan | Stream: `frameWriter.write` calls `overValueCap(frame)` (`stream.go:357`), then `w.limits.check(frame, w.era, true)` (`:371`) -> `limits.raw` (`policy.go:79-89`) runs it again (`:80`) before `codec.ValidateRaw` (`:85`). Outbound SSE has the same pair: `responseGuard.write` scans the `data:` payload (`http_server.go:386`) and its per-event `frameReader` (`:389-391`) reaches `limits.raw` again. `limits.check` (`era.go:207-231`) also decodes the whole frame into the envelope with `json.Unmarshal` (`:212`). Measured cost of both sides' `overValueCap`: 0.17 s of 49.47 s | `internal/transporthandle/stream.go:357-374`; `internal/transporthandle/policy.go:77-114`; `internal/transporthandle/era.go:207-231`; `internal/transporthandle/http_server.go:386-391` |
| `ServerSession.Shutdown` caller bound vs. detached worker | `Shutdown` (`mcp/subscriptions.go:392-415`) derives `context.WithTimeout(ctx, shutdownLimit)` (`:399`), starts `go c.shutdown(ctx)` once (`:402-408`), and selects on `<-c.closed` or `<-ctx.Done()` (`:409-414`); on expiry it returns `operationError(ctx, ErrTransport, "shutdown incomplete", ...)`, which is `ErrCancelled` wrapping `context.DeadlineExceeded` because the context has ended. `c.mu` is never held across I/O or callbacks (`:26-27`). `ServerSession.Close()` is `Shutdown(context.Background())` (`mcp/session.go:104-109`) | `mcp/subscriptions.go:19`, `:26-27`, `:392-415`; `mcp/errors.go:127-132`; `mcp/session.go:104-109` |
| 5 s-vs-5 s timer collision in `t.Cleanup` | `consumerDeadline(t)` sets `limit = time.Until(deadline) - 5*time.Second`, or `time.Until(deadline)` when that is not positive (`consumer_server_test.go:27-30`); `hangGuard` subtracts `10*time.Second` (`live_pair_test.go:75`). When `CallTool` fails at `t.Deadline() - 5s`, `connectEnds`'s cleanup (`:91`) runs `session.Close()` then `result.session.Close()`; whenever `c.sdk.Close()` does not finish at once, `go test -timeout` panics before `Shutdown`'s 5 s bound returns. Reproduced on Linux at `-timeout 45s` (PLAN evidence E1). Every parallel subtest derives its deadline from the same binary deadline, so all running cases fail together, and a case that acquires its slot inside the final 5 s gets the fallback branch and a context that ends at the binary deadline itself | `mcp/consumer_server_test.go:23-35`, `:91`; `mcp/live_pair_test.go:72-81`; `mcp/subscriptions.go:19`, `:399-414`; `mcp/message_bound_live_test.go:144-150` |
| Why `c.sdk.Close()` waits after an aborted 20 MiB call | go-sdk `jsonrpc2.Connection.Close()` (`internal/jsonrpc2/conn.go:504-509`) sets `connClosing` and waits; `updateInFlight` (`:98-137`) calls `s.closer.Close()` only when `idle()` (`:144-146`: no outgoing calls or notifications, `incoming == 0`, no handler running). The handler goroutine (`:684-688`) holds `s.incoming` at 1 until `processResult` writes the response (`:718`) and decrements it (`:743`). `serverConnection.shutdown`'s `context.AfterFunc` (`mcp/subscriptions.go:465-472`) cancels operations and calls `c.failure.Finish(...)` only after 5 s; `Finish` with an error closes the attached carrier (`internal/transporthandle/failure.go:57-76`, `:87-91`), but the CPU-bound owned result pipeline does not check its context, so the worker stays in `c.sdk.Close()` until that pipeline ends. LIFO cleanup releases the test's slot (`message_bound_live_test.go:149`) once `Shutdown` returns | `mcp/subscriptions.go:417-483`; `internal/transporthandle/failure.go:57-100`; `mcp/message_bound_live_test.go:148-149`; `go-sdk@v1.8.0` `internal/jsonrpc2/conn.go:98-146`, `:504-509`, `:684-744`; PLAN evidence E1 |
| Unbounded `ClientSession.Close()` hazard (not observed) | `ClientSession.Close()` (`mcp/client.go:354-368`) calls `BeginShutdown()` then `s.sdk.Close()` with no bound. After a caller's context ends, go-sdk `call()` retires the call and sends `notifications/cancelled` from a goroutine with a 5 s `notifyCtx` (`mcp/transport.go:30`, `:314-322`); `jsonrpc2.Notify` raises `outgoingNotifications` (`conn.go:266-301`); `ioConn.Write` checks `ctx.Done()` only before taking `writeMu` and calling `rwc.Write` (`transport.go:762-766`, `:807`), and an `io.PipeWriter.Write` blocks until the reader reads or the pipe closes. With a peer that has stopped reading, the connection never becomes idle and `Close()` never returns. In `TestLargeResultsFollowFrame` the server's read loop keeps reading, so the reproduction's client closed at once | `mcp/client.go:354-368`; `go-sdk@v1.8.0` `mcp/transport.go:30`, `:294-328`, `:760-809`; `internal/jsonrpc2/conn.go:144-146`, `:266-301`, `:504-509` |
| The ~4-minute wait labels in the 2026-12-25 dump | The dump was not retained, so the frame cannot be checked. At HEAD `Shutdown`'s own `select` cannot wait more than 5 s; the reproduction's dump shows it with no duration label. Subtests queued on `slots <- struct{}{}` (`message_bound_live_test.go:148`) and `serverConnection.observe` (`subscriptions.go:102`, `:120`) park from the start of the run or of their session and carry long labels | `mcp/subscriptions.go:98-121`, `:409-414`; `mcp/message_bound_live_test.go:148`; PLAN evidence E1 |
| Critique of issue #2's suggested A/B run | Running both `54881b52` and `e069dea4` is redundant because the Go code is identical. The parent under `-timeout 5m` with `GOMAXPROCS=2` cannot fit the measured budget at any revision. A bounded-cleanup check needs an explicitly cancelled call inside the declared bound, not a `consumerDeadline` collision | `git diff --stat 54881b52 e069dea4`; `mcp/consumer_server_test.go:23-35` |
| Where `validateBinding` spends its time (added 2026-12-26) | `bindingMemo.validate` decodes the body into `any` with `codec.Unmarshal` under `validation.MessageBounds()` (`protocol/codecs.go:227-230`), then calls `adapter.Validate` (`:235`). In the profile: 8.53 s of its 8.71 s is `codec.Unmarshal`, 0.10 s `Compiled.Validate`, 0.08 s the memo lookup. `codec.Unmarshal` into `any` is three passes over the bytes: `ValidateRaw`'s token scan (`codec/codec.go:50-115`), then `json.Unmarshal` with the `exactAny` hook, which reads the value again (`jsontext.ReadValue`, 1.87 s across all callers) and decodes it a third time with an `encoding/json` decoder in `UseNumber` mode (4.67 s) (`codec/v2.go:30-50`) | `protocol/codecs.go:223-246`; `codec/v2.go:30-50`; `codec/codec.go:50-115`; second PLAN evidence E4 |
| Nested re-validation in the generated codecs (added 2026-12-26) | `unmarshalOwned` validates the root body (`codecs.go:264`), then decodes it with `codec.Unmarshal` (`:268`), which repeats the raw scan on the same bytes and reaches each nested owned type's `UnmarshalJSONFrom`, which validates its own sub-body again (`CallToolResult.Content` is `[]ContentBlock`, `owned.go:175`; `ContentBlock.UnmarshalJSONFrom` is `unmarshalUnion`, `:836-838`). `decodeVariant` validates the branch pointer (`codecs.go:296`), then decodes into the branch type, whose `UnmarshalJSONFrom` validates again (`ImageContent`, `owned.go:1744-1747`). `marshalOwned` validates children first (each child's `MarshalJSONTo`), then the parent (`codecs.go:248-257`). The union constructors marshal the branch value (validated) and then `json.Unmarshal` it into the union, which validates it again (`owned.go:856-865`; emitter `cmd/mcpgen/internal/emit/compiler.go:340-345`) | `protocol/codecs.go:248-327`; `protocol/owned.go:172-192`, `:825-870`, `:1727-1747`; `cmd/mcpgen/internal/emit/compiler.go:280-288`, `:306-349` |
| Why the nested checks are implied (added 2026-12-26) | The embedded schema has no `$dynamicRef`, `$dynamicAnchor`, `unevaluatedProperties` or `unevaluatedItems` (zero occurrences in `protocol/schema.json`), so a subschema's result depends only on the instance. `CallToolResult.content.items` is `{"$ref": "#/$defs/ContentBlock"}` and `ContentBlock` is `anyOf` five plain `$ref`s, `anyOf/1` being exactly `{"$ref": "#/$defs/ImageContent"}`. Every binding validates under the same `validation.MessageBounds()`, and a sub-body that passed the parent's raw scan passes its own (depth is lower, every other bound is per token or per object). A union's `value` field is unexported and is assigned only by `unmarshalUnion` (`codecs.go:282-292`): no other assignment exists in `protocol/` and no accessor returns the bytes | `protocol/schema.json`; `protocol/codecs.go:282-292`; repository search for `.value =` in `protocol/` |
| `encoding/json/v2` hook precedence (added 2026-12-26) | Functions given in a `WithUnmarshalers` option take precedence over a type's `UnmarshalJSONFrom` method, and options given to `UnmarshalDecode` apply to the nested values decoded during that call (Go 1.27.5 `encoding/json/v2/arshal.go:262-279`, `:414-447`). An options-scoped hook set therefore reaches nested owned types without package state. `Field[T].UnmarshalJSONFrom` starts a fresh `codec.Unmarshal` (`codecs.go:53-68`), so options do not reach a `Field`'s inner value | Go 1.27.5 `encoding/json/v2/arshal.go`; `protocol/codecs.go:53-68` |
| Codec errors carry byte offsets (added 2026-12-26) | `codec.Error.Error()` prints `codec: offset %d: %s` (`codec/codec.go:34-36`), so any change to the bytes a codec check scans (for example re-ordered object members) can change an error's text even when the accept/reject outcome is the same | `codec/codec.go:28-36` |
| Reply written after `operation.finish()` (added 2026-12-26) | `guarded`'s `defer operation.finish()` (`mcp/dispatch.go:139`) signals `c.changed` (`subscriptions.go:186-197`) when the owned chain returns. go-sdk then builds the response (`NewResponse`, `internal/jsonrpc2/conn.go:709`, which marshals the result) and writes it (`:718`); `Connection.write` refuses it once `Close` has set `connClosing` (`:750-761`). A shutdown that waits only for tracked operations and then calls `c.sdk.Close()` can therefore still lose a reply, and the window grows with the result's size | `mcp/dispatch.go:135-139`; `mcp/subscriptions.go:186-197`, `:417-483`; `go-sdk@v1.8.0` `internal/jsonrpc2/conn.go:694-761` |
| `transport.Command` close on each platform (added 2026-12-26) | Closing the carrier runs `child.stop()`: close the child's stdin, wait `WaitDelay` (default 5 s), `terminate` (SIGTERM on unix, `errors.ErrUnsupported` on Windows), wait again, then `Kill` and reap (`internal/transporthandle/command.go:146-161`, `command_unix.go:12`, `command_windows.go:12`). On Windows a writer blocked on the child's stdin is therefore released by the kill, not by the SIGTERM step. The test tree already re-executes its own binary as a child (`mcp/connect_close_test.go:16-41`) and counts Windows file handles (`internal/transporthandle/command_windows_test.go:55-85`) | `internal/transporthandle/command.go:98-215`; `mcp/connect_close_test.go:16-41` |
| Idle close meets a 5 s carrier timer (added in record pass 3) | `transport.Command`'s `defaultGrace` is 5 s (`internal/transporthandle/command.go:20`), used when `cmd.WaitDelay` is zero (`:99-101`). Its stop sequence closes stdin, waits the grace, sends SIGTERM where the platform can and waits again, then kills and reaps (`:149-161`), so a child that ignores stdin EOF holds the carrier's close for one or two grace periods. go-sdk's streamable client `Close` sends a session DELETE bounded by `closeDeleteTimeout = 5 * time.Second` and returns that request's error (`mcp/streamable.go:2023`, `:2774-2802`); go-mcp-lib forwards the DELETE of a legacy session and answers a modern one locally (`internal/transporthandle/http_client.go:183-206`). jsonrpc2 calls the carrier's close once the connection is idle (`internal/jsonrpc2/conn.go:119-123`); for stream carriers that reaches `frameReader.Close` through `ioConn.Close` and `rwc.Close` (`mcp/transport.go:439-445`, `:811-816`; `stream.go:64-67`). One 5 s bound over the whole of `Close()` would therefore return `ErrCancelled` on an idle close, against R13. R24's record-pass-2 test set `cmd.WaitDelay` to 100 ms, which hid this | `internal/transporthandle/command.go:20`, `:99-101`, `:149-161`; `internal/transporthandle/http_client.go:183-206`; `internal/transporthandle/stream.go:64-67`; `go-sdk@v1.8.0` `mcp/streamable.go:2023`, `:2774-2802`, `mcp/transport.go:439-445`, `:811-816`, `internal/jsonrpc2/conn.go:119-123` |
| Pipe buffer against R24's stalled write (added in record pass 3) | `transport.Command` connects the child through two `os.Pipe` pairs (`command.go:102-110`). A `notifications/cancelled` frame is about 100 bytes and fits in an OS pipe buffer, so the record-pass-2 child, which read one byte of it and stopped, could not block the write | `internal/transporthandle/command.go:102-110` |
| Reply-ledger lifecycle (added in record pass 3) | `serverOperation.finish()` deletes the operation from `c.operations` and signals `c.changed` (`mcp/subscriptions.go:186-197`) before go-sdk builds and writes the reply (`internal/jsonrpc2/conn.go:709-718`), so a wait that scans `c.operations` sees nothing in exactly the window R31 covers. go-sdk removes the request ID from `incomingByID` before the write (`:714-716`), so a client may reuse the ID while the earlier reply is still being written. The record-pass-2 design's `Forget(key)` named no caller | `mcp/subscriptions.go:186-197`; `go-sdk@v1.8.0` `internal/jsonrpc2/conn.go:709-718` |
| Server-side HTTP reply path (added in record pass 3) | The server side has no `Handle`: `RawResultsOf` is reached only from `ClientSession` (`mcp/client.go:385`, `mcp/fulfillment.go:179`). Each POST gets its own `Failure` (`internal/transporthandle/http_server.go:227`), carried in the request context (`:266`). go-sdk connects a stateful session with the first POST's context (`mcp/streamable.go:703`) and reads later messages from its `incoming` channel on the session's context (`:1802-1814`), and `connectionForLocked` keeps the `Failure` it first saw (`mcp/subscriptions.go:63-73`). On a legacy session every operation therefore sees the first exchange's `Failure`, which `responseGuard.finish` finishes when that exchange ends (`http_server.go:519`). A JSON body is buffered in `responseGuard.write` (`:378`) and reaches the client only in `finish` (`:534-555`); an SSE event reaches it in `write` (`:396-401`) | `mcp/client.go:385`; `mcp/fulfillment.go:179`; `mcp/subscriptions.go:63-73`; `internal/transporthandle/http_server.go:223-274`, `:360-406`, `:513-556`; `go-sdk@v1.8.0` `mcp/streamable.go:703`, `:1802-1814` |
| Union keywords and their siblings (added in record pass 3) | The emitter builds a union from a type list, `anyOf` or `oneOf` (`cmd/mcpgen/internal/emit/compiler.go:149`), taking branches from `anyOf`, else from `oneOf` (`:311-313`). `protocol/schema.json` has 24 `anyOf` keywords and no `oneOf` keyword; two properties named `anyOf` and `oneOf` (under `TitledMultiSelectEnumSchema` and `TitledSingleSelectEnumSchema`) are property names, not keywords. Four union nodes carry a `description` sibling; none carries a sibling assertion keyword. A `oneOf` union rejects a value that matches two branches, and a sibling assertion keyword adds a check, so in either case a passed branch check does not imply the union's | `cmd/mcpgen/internal/emit/compiler.go:149`, `:311-313`; `protocol/schema.json` (keyword scan, record pass 3) |

## Decision Drivers

* Eliminate the O(N) byte-by-byte stream framing overhead and duplicate outbound `overValueCap` scan so large frames
  (up to the 64 MiB hard cap) transfer quickly under `-race`, including with `GOMAXPROCS=2`. *Annotated 2026-12-26:*
  the profile puts that overhead at about 4% of the 20 MiB call (R21).
* Preserve every existing framing, wire-policy, and resource-limit guarantee byte for byte: newline/CRLF/SSE event
  delimiters, `RawResultMeta` marker allowance and stripping (FA25), per-request oversize replacement vs. refusal
  (FA21, [0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md](0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md)
  V46/V50/V54/D8), and the 2,097,152 JSON value cap.
* Guarantee bounded teardown for both `ClientSession.Close()` and `ServerSession.Close()` / `Shutdown`, even when a
  peer stops draining an unbuffered pipe or a large call aborts mid-transfer.
* Eliminate the 5 s-vs-5 s timer collision in `consumerDeadline(t)` and avoid oversubscribing `GOMAXPROCS` in
  `TestLargeResultsFollowFrame` without weakening any test assertion or dropping any matrix case.
* Keep `modelcontextprotocol/go-sdk` unmodified and preserve backwards compatibility with `v0.2.1` (no added,
  removed, or changed exported declaration; patch-level release).
* *Added 2026-12-26:* spend effort where the measured cost is: the owned validation and conversion passes carry most
  of the 20 MiB call's CPU. *Corrected in record pass 2:* they carry 29.7% of the samples, seven times the stream
  framing's 4.1%; race instrumentation without a Go caller is the largest share (Context item 5).
* *Added 2026-12-26:* no wall-clock deadline decides a test: bounds are pinned through typed errors and their causes,
  with hang guards derived from `t.Deadline()`.

### Decision drivers for part 4 (owned validation passes, added 2026-12-26)

* Remove work, not checks: a validation is dropped only where another validation that already passed on the same
  bytes, under the same bounds and against a schema that reaches the same subschema by static `$ref`, implies it.
* Identical results and identical errors: every accepted value encodes to the same bytes, and every rejection keeps
  its error text (codec offsets included), its `errors.Is` / `errors.As` chain and its point of failure.
* Every value from the wire, from a handler or from user middleware is still validated at its root against its
  binding, and the final result check after user middleware stays.
* No state shared across calls: no content-keyed validation cache (`protocol/codecs.go:127-128` keeps the schema state
  to "a finite generated input, never application response data"), and no package-level switch that concurrent
  decodes could observe.
* Measured by benchmarks and by a deterministic count of validations, not by test wall time.
* No exported declaration changes; the generated files stay the output of `cmd/mcpgen` (`make generate-check`).

## Considered Options

* **Option A — Test-harness adjustments only:** widen `consumerDeadline(t)`'s margin, cap `largeResultsParallel` by
  `runtime.GOMAXPROCS(0)`, and raise ad-hoc test timeouts.
* **Option B — Stream framing throughput fix plus test-harness margin:** replace byte-by-byte stream loops with bulk
  slice operations, enlarge `frameReader`'s `bufio.Reader`, remove the duplicate outbound `overValueCap` scan, and fix
  `consumerDeadline(t)` and `largeResultsParallel`; leave `ClientSession.Close()` and `ServerSession.Shutdown` unchanged.
* **Option C — Full three-part remediation (the draft's recommendation):** Option B plus bounded
  `ClientSession.Close()` (matching `ServerSession`'s 5 s `shutdownLimit` with carrier abort on expiry) and
  bounded-cleanup / aborted-transfer regression tests.
* **Option D — Replace `io.Pipe` in tests or refactor the `sdkbridge` multi-pass conversions:** mask pipe blocking in
  tests or redesign the owned validation bridge across `mcp/` and `protocol/`.
* **Option E — Lifecycle and harness fixes without the stream rewrite** (added 2026-12-26, after the profile): Option C
  minus the stream framing rewrite and reader-buffer scaling: bounded `ClientSession.Close()`, the `consumerDeadline`
  margin, the `GOMAXPROCS` cap, and the regression tests, with the profile's owned-pass costs recorded for a separate
  record.
* **Option F — Option C plus the owned validation-pass optimisation** (added 2026-12-26, record pass 2): R21's
  options (b) and (c) together. Parts 1–3 of Option C as ruled, and a part 4 that removes the validations other
  validations imply, in this record, executed by a second PLAN.

### Options for part 4 (added 2026-12-26)

* **P4-a — Leave the passes as they are.**
* **P4-b — Elide implied validations and fuse the exact `any` decode:** decode-side elision of nested checks under a
  validated ancestor, union constructors that reuse the branch's validated bytes, no re-validation when marshalling a
  union value validated at construction, and a one-pass raw-scan-and-build for `codec.Unmarshal` into `any`.
* **P4-c — Content-addressed validation cache:** remember a digest of each validated body and skip a repeat.
* **P4-d — Restructure the bridge:** convert between owned and SDK values once per direction and validate once
  (Option D's `sdkbridge` refactor).
* **P4-e — Reuse the bytes `legacyResult` already marshalled** in `convertClientResult` for modern results, instead
  of re-marshalling its field map.

## Decision Outcome

Chosen option: **Option F — Option C plus the owned validation-pass optimisation**. The owner's first rulings
(2026-12-26, verbatim: "for the open rows, follow recommendations" followed by "actually i changed my mind, follow
recommendations except for R4, R4 option b") chose Option C, because it addressed every root cause the 2026-12-26
draft attributed to GitHub issue #2 at its layer. The owner's ruling on R21 (2026-12-26, verbatim: "options 2 and 3,
in this madr, with a new plan") keeps part 1 and adds part 4, because part 4 is the only part that removes a material
share of the call's measured CPU, and it does so without dropping a check that any other check does not imply.
Parts 1–3 are Option C as ruled:

1. **Stream transport (`internal/transporthandle/stream.go`, `internal/transporthandle/policy.go`,
   `internal/transporthandle/era.go`, `internal/transporthandle/http_server.go`):** replace byte-by-byte loops in
   `frameReader.line` and `frameWriter.write` with bulk slice scans (`bufio.Reader.ReadSlice` with bounded
   accumulation for both NDJSON and SSE `\r`/`\n`/`\r\n`, and `bytes.IndexByte(body, '\n')` with bounded slice
   `append` in `frameWriter.write`), scale `frameReader`'s `bufio.Reader` buffer size with the active limit (`R4`
   option b: `clamp(limit / 16, 4 KiB, 4 MiB)` over `bounds.frame` for stream and `bounds.event` for SSE, capped by
   `len(frame)` when `responseGuard.write` wraps an in-memory SSE slice), and avoid running `overValueCap` twice on
   outbound frames (`stream.go:357` + `policy.go:80`). *Amended 2026-12-27 (first PLAN, Phase 2 pass 2, code review;
   mechanism only, no decision changes):* `bufio.Reader.ReadSlice` keeps reading until a `\n` or a full buffer, so a
   peer that passed the limit and then stalled held the read open; both the NDJSON and the SSE line scan the bytes
   already buffered (`Peek` and `bytes.IndexByte`) and return `ErrLimit` before reading the source again (R6).
2. **Bounded session teardown (`mcp/client.go`, `mcp/subscriptions.go`):** bound `ClientSession.Close()` internally at
   `shutdownLimit` (5 s, `R2` option a — no new exported symbol) and abort `s.failure` / underlying carrier on expiry
   so a blocked `io.Pipe` write (such as `go-sdk`'s async `notifications/cancelled` notification) cannot deadlock
   `jsonrpc2.Connection.Close()`, while preserving `ServerSession.Shutdown`'s 5 s grace window for active non-listen
   RPCs (`R3` option a). *Amended 2026-12-26 by the missing-case review (R2, R13):* the 5 s bound covers draining
   in-flight work only; once the carrier's own close has started, `Close()` waits for it and returns its result.
3. **Test harness (`mcp/consumer_server_test.go`, `mcp/message_bound_live_test.go`):** widen `consumerDeadline(t)`'s
   headroom before `t.Deadline()` from 5 s to at least 15 s (exceeding `2 * shutdownLimit` and matching/exceeding
   `hangGuard`), cap `largeResultsParallel` at `min(4, max(1, runtime.GOMAXPROCS(0)))`, and add deterministic
   regression tests for aborted large transfers and non-draining `ClientSession.Close()`.

Release vehicle is a `v0.2.2` patch with a committed stream large-frame benchmark (`R5` option a).

The owner's rulings on R22–R25 and R30 (2026-12-26) add to parts 2 and 3: the owned server passes stop at the first
pass boundary after their request is cancelled (R23), `ServerSession.Shutdown` waits, inside the same 5 s, for
tracked calls before `c.sdk.Close()` (R30, with R31 for when a call counts as done), the bounded close is tested on a
child process on three operating systems (R24), a test with 15 s or less left fails at once (R25), and the
qualification runs at the gate's bound on native Linux, macOS and native Windows (R22).

### Part 4: elide implied owned validations (chosen option P4-b, added 2026-12-26)

Executed by
[0029-PLAN-optimise-owned-validation-passes.md](0029-PLAN-optimise-owned-validation-passes.md). Four changes, each
removing only a check another passed check implies; everything else stays as it is.

1. **Decode-side elision under a validated ancestor (R33, R34, R39).** The emitter (`cmd/mcpgen/internal/emit`)
   generates, beside each owned type's validating `UnmarshalJSONFrom`, an unexported decode function that skips
   `validateBinding`, and a package-level `json.WithUnmarshalers` set of them. `unmarshalOwned` keeps its root
   `validateBinding` and then decodes the plain value through `json.Unmarshal` with that set joined to the exact-`any`
   hook `codec.Unmarshal` uses today, so nested owned types and unions whose schema the root reaches by static `$ref`
   decode without re-validation; it also stops repeating the raw scan `validateBinding` has just run on the same bytes
   under the same bounds (`codecs.go:264-268`). The exact-`any` hook (`codec/v2.go:30-41`, unexported) moves to an
   internal package that `codec` and the generated code both import, so `codec`'s exported surface does not change.
   `decodeVariant` does the same when the branch is exactly `{"$ref": X}` and the target is X. The hook set is passed
   per call, so a
   concurrent decode without a validated ancestor is unaffected (R39). The emitter includes a type in the set only
   when the schema has no `$dynamicRef`, `$dynamicAnchor`, `unevaluatedProperties` or `unevaluatedItems` and the type
   is reached by `$ref` alone; otherwise it emits today's validating path (R34; R35 and R36 also need a plain `anyOf` union with no sibling
   assertion keyword, missing-case review). Removes three of the ten payload
   validations of a round trip (`finalResultCheck` and `convertClientResult`'s `ContentBlock`, `AsImageContent`'s
   `ImageContent`).
2. **Union constructors reuse the validated branch bytes (R35).** For a branch that is exactly `{"$ref": X}` where X's
   `MarshalJSONTo` is `marshalOwned`, `<Union>From<X>` keeps today's `json.Marshal(input)`, which validates X, and
   stores a clone of those bytes, instead of `json.Unmarshal`-ing them back through `unmarshalUnion`
   (`compiler.go:340-345`). The stored bytes are the ones stored today. Inline, primitive and union-typed branches keep
   today's constructor. Removes one validation (`ImageResult`'s `ContentBlock`).
3. **Marshalling a validated union value (R36).** `marshalUnion` validates only a zero value (`value == nil`, which
   fails exactly as today); a non-zero value was validated against the same pointer and bounds when it was constructed
   (`unmarshalUnion`, a constructor, or a validated ancestor under change 1), and nothing can change it afterwards. A
   test over the generated sources pins "assigned only by validating paths". Removes one validation
   (`ownedToolResult`'s `ContentBlock`).
4. **One-pass exact `any` decode (R37).** `codec.Unmarshal` into a `*any` holding nil builds the value inside the raw
   scan's token loop (`codec/codec.go:65-115`): objects as `map[string]any`, arrays as `[]any` (empty, not nil),
   strings unescaped, numbers as `json.Number` with the exact lexeme, `true`, `false` and `nil`. Rejections come from
   the same loop, so their text is unchanged; the value equals what `encoding/json` with `UseNumber` builds today.
   Every other target keeps today's path. This shortens each of the five remaining validations and every other `any`
   decode (for example `mcp/tools.go:168`).

**What stays, unchanged (R38):** the root validation of every decode (`FromSDK` on both sides, `unmarshalOwned` at the
root, `decodeVariant`'s branch check), the root validation of every `marshalOwned`, `finalResultCheck` after user
middleware (`mcp/dispatch.go:167-170`), `outputValidation` and `checkCompiled`, every transport guard, every raw bound,
the error text of every rejection, and the pass boundaries R23 adds. Rejected: P4-c, because hashing a body costs a
pass of its own and keeping digests of response data breaks `protocol/codecs.go:127-128`; P4-d, because it crosses the
owned bridge of [0002-MADR-build-schema-driven-mcp-framework.md](0002-MADR-build-schema-driven-mcp-framework.md); P4-e,
because a re-ordered body moves the byte offsets in codec error text (R42).

**Target (R32).** On one 20 MiB image round trip, validations of the payload fall from ten to five, counted by a test
hook. On this macOS machine, under `-race` with `GOMAXPROCS=2`, the median `ns/op` of `BenchmarkOwnedResultPipeline/20MiB`
(`ImageResult` → `ownedToolResult` → `finalResultCheck` → `convertClientResult` → `AsImageContent`, in process) falls
by at least 30% from its pre-change median, 10 samples each, spread at most 10% (the 0028 K3 noise rule). The 30% is
the measured share of the five removed calls in those passes (4.46 s of 14.67 s); change 4 is margin. The non-race
median must not rise beyond the noise rule. In the 20 MiB stream call as a whole these passes were 29.7% of the
samples, so the call shortens by about a tenth; race instrumentation and go-sdk's own decode stay. A shortfall is a
deviation, not a reason to lower the target. Part 4 ships as `v0.2.3`, after `v0.2.2` (R45).

**Status note, 2026-12-26 (assessment against HEAD and issue #2).** The record returns from `accepted` to `proposed`.
No ruled outcome is changed here; six rows were open because the evidence contradicts a fact three rulings rest on,
or a case had no ruling (all six were ruled later that day; see the next note):

* The draft's cause 1 attributed the 77 s call to the stream byte loops and the duplicate scan. The CPU profile puts
  all of `internal/transporthandle` at 4.1% of the call, so part 1 of the chosen option cannot deliver R12 (R21, R22).
* The draft named the unbounded `ClientSession.Close()` as a cause of the cleanup hang. Issue #2's record and the
  reproduction both show the client closed and the cleanup in `ServerSession.Shutdown`, held there by a server
  pipeline that ignores cancellation (R23). The `ClientSession.Close()` hazard is real by reading and R2 stands.
* R12 named the WSL target, which the standing owner rule keeps out of test rotation and `run-on-host --race`
  refuses (R22); the bounded close was specified for `io.Pipe` only (R24); R17's fallback re-creates the collision for
  a case that starts inside the final 15 s (R25).
* R3 preserves a 5 s grace window "so short in-flight RPCs finish cleanly", but go-sdk refuses every response once
  `c.sdk.Close()` has set `connClosing`, and `serverConnection.shutdown` calls it without waiting for non-listen
  operations; the handler finishes, its reply does not (R30).

Corrections that follow from the existing rulings were made in place: cites (`era.go:207-231`, `http_client.go:102`,
`:151`), the incomplete-close error kind (`ErrCancelled` wrapping `context.DeadlineExceeded`, as
`subscriptions.go:413` returns), R16's outcome (the caller returns at the bound; the detached worker exits when the
handler pipeline ends), the second duplicate-scan site (`http_server.go:386`), and test designs that no longer let a
wall clock decide a result.

**Owner rulings, 2026-12-26 (recorded in record pass 2).** Verbatim, each recorded as a decided row below:

* (R31 and R45 were ruled later on 2026-12-26, after record pass 2 put them to the owner; they are listed last.)
* R21: "options 2 and 3, in this madr, with a new plan" — keep part 1 as ruled (b), and add the owned-pass work (c)
  to this record with its own PLAN (part 4, rows R32–R46).
* R22: "Gate's 1,140 s on 3 OSes" — option (a).
* R23: "Check ctx between passes" — option (a).
* R24: "Child-process leg on 3 OSes" — option (a), with one helper child and a Windows leg.
* R25: "Fail at once with a FAIL line" — option (a).
* R30: "Wait for tracked calls first" — option (a).

* R31 (found in record pass 2: a tracked call counts as done when its reply has been written, not when the owned
  chain returns): "Add the reply ledger (Recommended)" — shutdown waits, within the same 5 s, until in-flight replies
  are written, through a reply ledger in `internal/transporthandle`'s stream and HTTP writers plus
  `mcp/subscriptions.go`.
* R45: "Two releases: v0.2.2 then v0.2.3 (Recommended)".

Record pass 2 also decided P4-e out of scope as R42. Every row is decided
or out of scope; none is open. ~~**The record stays `proposed`: it awaits a missing-case record review of the rows added
on 2026-12-26 (R21–R46) before it is accepted.**~~ *Done 2026-12-26; see the next note.*

**Owner rulings, 2026-12-26 (missing-case review, recorded in record pass 3).** A missing-case record review of
R21–R46 at `e069dea4` raised five cases and two small gaps; record pass 3 re-verified every cite at the same revision
(no drift, except that the schema holds 24 `anyOf` keywords, not 25: the 25th match is a property name). The owner
ruled each case; verbatim, each recorded as a decided row or an amendment below:

* Case 1, an idle close meets a 5 s carrier timer (`transport.Command`'s grace, go-sdk's DELETE bound), so R2's 5 s
  bound would return `ErrCancelled` where R13 says `nil`: "Bound the drain only (Recommended)" — amends R2, R13 and
  R17 (margin rechecked; worst case recorded) and the `CHANGELOG.md` note.
* Case 2, R24's child cannot block a write because `notifications/cancelled` fits in the pipe buffer: "All recommended
  (Recommended)" — amends R24 (the child stops reading inside a `tools/call` of about 1 MiB; no production hook).
* Case 3, the reply ledger's lifecycle was unspecified: "Begin-to-mark entries (Recommended)" — new R47, amends R31.
* Case 4, R31's HTTP design did not match the code: "Ledger per exchange (Recommended)" — new R48, amends R31.
* Case 5, the elision guard missed `oneOf` unions: "All recommended (Recommended)" — amends R34 (R35 and R36 need a
  plain `anyOf` with no sibling assertion keyword).
* Small gaps (no `consumerBudget` leg for a test with no deadline; no plant for R4's in-memory hint cap): "All
  recommended (Recommended)" — amends R25 and R4.

Every row is decided or out of scope, and the review's cases are all ruled, so the record is **accepted**
(2026-12-26). Both PLANs are amended to the rulings and await the owner's approval.

### State table

| ID | Condition or decision | Status and outcome | Check that pins it |
| :--- | :--- | :--- | :--- |
| R1 | Scope of remediation | decided (owner ruling 2026-12-26: "for the open rows, follow recommendations"): Option C — stream framing bulk I/O + single outbound `overValueCap` + bounded `ClientSession.Close()` + test-harness margin and `GOMAXPROCS` cap. R21 (ruled 2026-12-26) keeps part 1 and adds part 4 (Option F) | The first PLAN's scope and phase checks for parts 1–3; the second PLAN's for part 4 |
| R2 | `ClientSession` close API and bound | decided (owner ruling 2026-12-26: "for the open rows, follow recommendations"): option (a) — bound `ClientSession.Close()` internally at `shutdownLimit` (5 s) with carrier abort on expiry and no new exported symbol, preserving `v0.2.2` patch compatibility. *Amended by the missing-case review (owner ruling 2026-12-26: "Bound the drain only (Recommended)"):* the 5 s bound covers draining in-flight work only. The guarded carrier sets a close-started mark on the handle's `Failure` when its own close begins (`frameReader.Close` on stream carriers, `stream.go:64-67`; the forwarded legacy DELETE or the local modern answer in `checkedRoundTripper`, `http_client.go:183-206`). When the bound fires, it aborts the carrier and `Close()` returns `ErrCancelled` only if that mark is not yet set; the choice is made under the `Failure`'s lock, never by comparing clocks. Once the mark is set, `Close()` waits for the carrier's close and returns its result. Worst case of one `Close()`: just under 5 s of drain plus the carrier's sequence, which is up to two `WaitDelay` grace periods plus kill and reap for `transport.Command` (about 15 s at the 5 s default) and up to 5 s of DELETE for a legacy HTTP session (about 10 s). `CHANGELOG.md` records this under `### Changed` | `TestClientCloseBoundedOnBlockedPipe`; `TestClientCloseIdleWaitsForCarrier` (R13); `TestOwnedPublicAPI` and `go doc -all` diff against `v0.2.1`; plants PL07, PL11, PL29, PL30 |
| R3 | `ServerSession.Shutdown` handling of active non-listen RPCs | decided (owner ruling 2026-12-26: "for the open rows, follow recommendations"): option (a) — preserve the 5 s grace window before `c.cancelOperations()` and `c.failure.Finish(...)` so short in-flight RPCs finish cleanly. R30 and R31 (ruled and decided 2026-12-26) make the window deliver their replies | `TestServerShutdownAfterAbortedCall` (grace leg: a handler released inside the window is not cancelled, and its reply reaches the client, R30); existing `TestServerRunLifecycle`. `TestServerShutdownLive` (`mcp/lifecycle_live_test.go:198-227`) has no in-flight call, so it does not pin this row |
| R4 | `frameReader` `bufio.Reader` buffer size | decided (owner ruling 2026-12-26: "actually i changed my mind, follow recommendations except for R4, R4 option b"): option (b) — scale `newFrameReader`'s `bufio.Reader` buffer with the active limit (`bounds.frame` on stream, `bounds.event` on SSE) as `clamp(limit / 16, 4 KiB, 4 MiB)` (4 KiB at limits <= 64 KiB, 256 KiB at the 4 MiB default, 1 MiB at 16 MiB, 4 MiB at 64 MiB), and cap in-memory outbound SSE checks (`http_server.go:389`) by `len(frame)` so small SSE events do not allocate multi-MiB buffers. Kept with part 1 by R21 (b). *Amended by the missing-case review (small gaps; owner ruling 2026-12-26: "All recommended (Recommended)"):* the in-memory `len(frame)` cap has its own leg and plant | `TestFrameReaderBufferScaling` (with its in-memory hint leg: a 100-byte SSE event under a 16 MiB event limit gets a buffer no larger than the event, not the limit's 1 MiB) and `TestStreamFramingBulkBoundaries`; stream large-frame benchmark; plants PL01 and PL37 (the hint ignored) |
| R5 | Release vehicle and performance regression guard | decided (owner ruling 2026-12-26: "for the open rows, follow recommendations"): option (a) — ship as `v0.2.2` patch (no exported API change) with a committed stream large-frame benchmark whose before/after medians are recorded in the PLAN | Committed benchmark under `go test -run '^$' -bench . ./internal/transporthandle ./mcp`; PLAN medians and `v0.2.2` release-gate checklist |
| R6 | Stream frame under limit, exact limit (`frame`), and over limit (`frame + 1`), including `\r\n`, `\n`, and chunked writes split across calls | decided: bulk `frameReader.line` and `frameWriter.write` preserve exact byte-level limit accounting (the trailing `\r` and the `\n` count toward `frame + 1`), `\r` trimming, and chunked-write reassembly; a frame at `frame` passes and `frame + 1` is rejected with `transport.ErrLimit`. *Amended 2026-12-27 (first PLAN, Phase 2 pass 2, code review):* a line over the limit is `ErrLimit` as soon as the byte past the limit is buffered, with no further read, so a peer that passes the limit and then stalls cannot hold the read open | `TestStreamFramingBulkBoundaries` (exact limit, limit+1, CRLF, multi-chunk split writes) plus existing `TestG08PredecodeGuards` and `TestTransportLimits`; `TestFrameReaderLimitBeforeNextRead` (a source that reports a read past the over-limit bytes; plant PL39 restores `ReadSlice`) |
| R7 | Outbound stream frame carrying `RawResultMeta` within `frame + rawMarkerAllowance`, and over `frame` after marker stripping | decided: `frameWriter.write` keeps the `frame + raw.allowance()` read cap, strips the marker before comparing with `limits.frame`, and enforces `limits.frame` on the stripped frame (FA25, FA21) | Existing `TestDefaultFrameErrorKinds`, `TestOutboundOversizePerRequest`, plus `TestStreamBulkMarkerAllowance` |
| R8 | Inbound and outbound JSON value cap (`2,097,152` accepted, `2,097,153` refused) | decided: `frameWriter.write` checks the value cap once per outbound frame (avoiding the duplicate `overValueCap` call in `stream.go:357` + `policy.go:80`) while preserving identical classification: inbound over-cap is connection-fatal `transport.ErrLimit`, outbound over-cap response becomes the `-32603` oversize reply, outbound over-cap request/notification returns `oversizeLimitError()` and keeps the session alive. The outbound SSE pair (`http_server.go:386` + `:389` -> `policy.go:80`) is not covered by this ruling and stays as it is: R21 (b) keeps part 1 as ruled, which is stream frames only | Existing `TestInboundValueBound` and `TestOutboundValueBound`, plus a white-box unit test counting `overValueCap` invocations per outbound stream frame as 1 |
| R9 | Oversized outbound stream frame (response vs. request/notification) and discarding trailing bytes | decided: once `len(w.pending) >= capacity`, `frameWriter.write` marks `w.oversized = true` and skips remaining bytes up to the next `\n` in bulk via `bytes.IndexByte` without growing `w.pending`; responses emit `oversizeReply(id)`, requests/notifications return `oversizeLimitError()`, and subsequent frames on the same stream succeed | Existing `TestOutboundOversizePerRequest`, `TestOverFrameResultFailsRequest`, `TestSubscriptionEndOverFrame`. *Amended 2026-12-27 (first PLAN, Phase 2 pass 2, code review):* "without growing `w.pending`" had no test; `TestStreamFramingBulkBoundaries`'s `oversize-pending-*` legs assert `len(w.pending)` stays at most the capacity, equal to the frame's first capacity bytes, across writes (plants PL40, PL41) |
| R10 | SSE framing in `frameReader` (`\n`, `\r\n`, `\r` line endings, `EventBytes` cap, invalid UTF-8, `requireFinal`, `reopened`, `request`-scoped HTTP streams) | decided: SSE parsing keeps exact byte accounting for `\r`, `\n`, and `\r\n` separators (including a `\r` followed by `\n` split across buffer refills) and identical rejection errors | Existing `TestG08PredecodeGuards` (`\n`, `\r\n`, `\r`), `TestHTTPAbort*`, `TestLegacyGet*`, plus `TestStreamSSEBulkCRSplitAcrossBuffer` |
| R11 | Incomplete stream frame ending at EOF without `\n` vs. clean EOF on a frame boundary | decided: non-empty partial line at EOF still maps to `io.ErrUnexpectedEOF`, which `frameReader.Read` reports as `ErrInterrupted` (`stream.go:214-216`); clean EOF at 0 bytes still triggers `PeerEOF()` and returns `io.EOF` | Existing `TestG08PredecodeGuards` (incomplete stdio frame), `TestServerRunLifecycle/peer-close`, and the partial-EOF leg of `TestStreamFramingBulkBoundaries` |
| R12 | `stream-wide-64` (20 MiB image at 64 MiB frame) and full 26-case `TestLargeResultsFollowFrame` under `-race` with `GOMAXPROCS=2` on Linux | decided as drafted: both the isolated subtest and the full 26-case parent pass under `go test -race -count=1` with `GOMAXPROCS=2` on the 4-CPU Linux host and the Ubuntu 26.04 WSL target within an explicit measured bound, with zero `WARNING: DATA RACE`. *Amended by R22 (owner ruling 2026-12-26):* the bound is the gate's `-timeout=1140s` and the hosts are the native Linux host, this macOS machine and the native Windows host; the WSL target is dropped | The R22 qualification runs, recorded in the first PLAN's Execution Record |
| R13 | `ClientSession.Close()` normal path (idle session) | decided: `BeginShutdown()` marks local closing (FA32), `s.sdk.Close()` closes cleanly well under `shutdownLimit`, `Close()` returns `nil`, `Err()` stays nil, and no spurious peer interruption is recorded. *Amended by the missing-case review (owner ruling 2026-12-26: "Bound the drain only (Recommended)"):* an idle close returns the carrier's own close result however long that close takes, never `ErrCancelled` from the drain bound: `nil` for a `transport.Command` child that ignores stdin EOF and is ended by the stop sequence (SIGTERM on unix, `Kill` on Windows), and, for a legacy HTTP session whose DELETE stalls, the error `Close()` returns for it at HEAD today (~~`typed(ErrTransport, "close failed", …)` over go-sdk's DELETE error, `client.go:364-365`, recorded by the first PLAN's Phase 0~~). *Amended 2026-12-27 by the first PLAN's Phase 0 finding (owner ruling: "Restate the leg to today's error (Recommended)"):* the `stalled-delete` outcome is `ErrCancelled` with the message "connection terminated", wrapping `context.DeadlineExceeded`, after go-sdk's 5 s DELETE bound (`delete.log`; `client.go:355` defers `transportFailure`, which maps a deadline cause to `ErrCancelled` over the `client.go:364-365` result). The rule is unchanged: the carrier's own result, as `v0.2.1` returns. PL30 is detected through `clientCloseBoundFired` and the message, not the error kind | Existing `TestServerRunLifecycle/peer-close` and `TestConnectFailureClosesTransport`; `TestClientCloseIdleWaitsForCarrier` legs `child-ignores-stdin-eof` (default `WaitDelay`, three OSes), `child-outlives-bound` (ordered by a test hook, not a clock) and `stalled-delete`; plants PL15, PL29, PL30 |
| R14 | `ClientSession.Close()` when an outgoing write (for example `go-sdk`'s async `notifications/cancelled`) is blocked on a non-draining `io.Pipe` | decided (under Option C): `ClientSession.Close()` returns once its internal `shutdownLimit` timer ends, with `ErrCancelled` wrapping `context.DeadlineExceeded` (the error `ServerSession.Shutdown` returns at `subscriptions.go:413`), and aborts `s.failure` (closing the carrier), so the blocked `io.PipeWriter.Write` returns `io.ErrClosedPipe` and the writer goroutine exits. The test asserts the error kind, the cause, and the released writer under a hang guard from `t.Deadline()`; it never measures elapsed time | New `TestClientCloseBoundedOnBlockedPipe`, repeated `-race -count=50` with `GOMAXPROCS=2` |
| R15 | `ClientSession.Close()` called twice or concurrently from multiple goroutines | decided (under Option C): idempotent and race-free (`sync.Once` close lifecycle matching `serverConnection`): every caller observes the same result, and a nil or zero-value `*ClientSession` returns `nil` (`client.go:356-358`) | New `TestClientCloseConcurrentIdempotent` under `-race -count=50` with `GOMAXPROCS=2` |
| R16 | `ServerSession.Close()` / `Shutdown` after an aborted call whose handler is still running | decided (corrected 2026-12-26 to what the code does): `Shutdown` returns `ErrCancelled` wrapping `context.DeadlineExceeded` once its 5 s timer ends; the `context.AfterFunc` then cancels operations and closes the carrier through `c.failure.Finish(...)`; the detached `c.shutdown` worker stays in `c.sdk.Close()` until the handler and `processResult` finish, then closes `c.closed`. R23 (ruled 2026-12-26) makes the owned pipeline stop at its next pass boundary, which shortens that wait | New `TestServerShutdownAfterAbortedCall` expiry leg (handler held on a channel and ignoring its context while the client stays connected; asserts the error kind and cause, the handler's context cancelled, the client session ended by the closed carrier, and the server session's exit after release, each under a hang guard) |
| R17 | `consumerDeadline(t)` headroom relative to `shutdownLimit` | decided: `consumerDeadline(t)` reserves at least `15 * time.Second` before `t.Deadline()` (greater than `2 * shutdownLimit` so both `ClientSession.Close()` and `ServerSession.Close()` can reach their bounds and return cleanly before `go test -timeout` fires), falling back to `time.Until(deadline)` only when the remaining test budget is already `<= 15s`. *Amended by R25 (owner ruling 2026-12-26):* there is no fallback; that case fails at once. *Rechecked in the missing-case review (2026-12-26, case 1):* the cleanups `consumerDeadline(t)` protects are a stream pair's client and server closes (`consumer_server_test.go:91`) and an HTTP pair's client close (`consumer_client_test.go:64`). Under R2 as amended, such a client close takes at most just under 5 s of drain plus an in-process carrier close (an `io.Pipe` close, or a DELETE of at most 5 s), and `ServerSession.Close()` at most 5 s, so the worst case is about 10 s and the 15 s margin stands. `httptest.Server.Close` in `httpPair`'s cleanup (`consumer_client_test.go:46`) waits for outstanding handlers and is outside this margin, as before | `TestConsumerDeadlineMargin` and `TestServerShutdownAfterAbortedCall`; plant PL09 |
| R18 | `largeResultsParallel` under low `GOMAXPROCS` | decided: `TestLargeResultsFollowFrame` caps concurrency at `min(largeResultsParallel, max(1, runtime.GOMAXPROCS(0)))` so `GOMAXPROCS=2` does not oversubscribe 4 concurrent multi-MiB race pipelines onto 2 CPUs while 4+ CPU hosts keep concurrency 4 | A slot-cap helper unit check, plus `TestLargeResultsFollowFrame` under `GOMAXPROCS=2` and default `GOMAXPROCS` |
| R19 | `TestMessageBoundSites` and `codec.DefaultBounds()` invariants | decided: no unreviewed codec call sites are added; the keys `internal/transporthandle/policy.go limits.raw codec.DefaultBounds #1` and `... codec.ValidateRaw #1` (`mcp/message_bound_test.go:247-248`) stay exact; `codec.DefaultBounds()` stays 4 MiB and `validation.MessageBounds()` stays 64 MiB | Existing `TestMessageBoundSites` and `TestMessageBoundsKeepDefaults` |
| R20 | Residual multi-pass conversions in `sdkbridge` and `protocol` (`validateBinding`, `outputValidation`, `ownedToolResult`, `finalResultCheck`, `convertClientResult`, `UnmarshalJSONFrom`) and go-sdk's own decode | out of scope: removing those passes restructures the owned validation bridge of [0002-MADR-build-schema-driven-mcp-framework.md](0002-MADR-build-schema-driven-mcp-framework.md) and [0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md](0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md). The 2026-12-26 profile shows they carry most of the 20 MiB call's CPU. *Amended by R21 (owner ruling 2026-12-26):* the implied validations inside these passes are in scope as part 4 (R32–R46); restructuring the bridge itself (P4-d) and go-sdk's decode stay out of scope | — |
| R21 | Part 1 (stream bulk I/O, R4 buffer scaling, single outbound value-cap scan) given a measured share of about 4% | decided (owner ruling 2026-12-26: "options 2 and 3, in this madr, with a new plan"): (b) part 1, R4 and R6–R11 stay as ruled, claiming only the gain the committed benchmarks measure; and (c) the owned passes' implied validations join this record as part 4 (R32–R46), executed by [0029-PLAN-optimise-owned-validation-passes.md](0029-PLAN-optimise-owned-validation-passes.md). Option E is not taken | First PLAN Phase 2 tests and Phase 4 medians (part 1); second PLAN (part 4) |
| R22 | R12's pass bound and hosts | decided (owner ruling 2026-12-26: "Gate's 1,140 s on 3 OSes"): option (a). `GOMAXPROCS=2 go test -race -count=1 -timeout 1140s` of the full 26-case `TestLargeResultsFollowFrame` and of the isolated `stream-wide-64`, on the native Linux host, this macOS machine and the native Windows host, zero `WARNING: DATA RACE`. The result is the test's own `PASS`/`FAIL`; the `-timeout` is the gate's declared resource cap (`scripts/gate_common.py:29-30`), not an assertion. A run that exceeds the cap on any host is a deviation, never a reason to raise it. Nothing runs on WSL (R27) | R22 qualification runs, first PLAN Phase 3 step 11 and Phase 5 step 2 |
| R23 | Server-side owned result pipeline after its request is cancelled (the pipeline that holds `incoming == 1` and keeps the worker in `c.sdk.Close()`) | decided (owner ruling 2026-12-26: "Check ctx between passes"): option (a). The request context is checked at three pass boundaries: in the tool bridge after the handler returns and before `ownedToolResult` (`mcp/tools.go:129-148`; today only a handler error checks it, `:131`), in `outputValidation` after `next` returns and before the structured-content check (`mcp/middleware.go:69-72`), and in `guarded` after the chain returns and before `finalResultCheck` (`mcp/dispatch.go:163-168`). At the first boundary after cancellation the pass returns `typed(ErrCancelled, "operation cancelled", ctx.Err())`, which leaves as the existing `ErrCancelled` wire error (`dispatch.go:191-192`). No pass is cut in the middle; a call that is not cancelled runs every pass as today | New `TestServerPipelineStopsAfterCancel` (legs: cancelled before `ownedToolResult`, before the structured-content check, before `finalResultCheck`; each observed through an `Observation` middleware as `ErrCancelled`, not as the pass's own rejection); `TestServerShutdownAfterAbortedCall` expiry leg |
| R24 | Bounded `ClientSession.Close()` on OS-pipe transports (`transport.Command` child pipes, `transport.Stdio`) on darwin, Linux and native Windows | decided (owner ruling 2026-12-26: "Child-process leg on 3 OSes"): option (a). One helper child, the test binary re-executed under an environment variable as `connect_close_test.go:16-41` does, answers `initialize`, reads the `tools/call`, reads one byte of the following `notifications/cancelled` and then stops reading. The client cancels its call; `Close()` returns `ErrCancelled` wrapping `context.DeadlineExceeded` (R14); the carrier's close stops and reaps the child (`command.go:146-161`), which releases the blocked writer. The test sets `cmd.WaitDelay` small so the stop sequence ends well inside the hang guard; it asserts outcomes, never elapsed time. Runs on Linux, macOS and native Windows. The Windows leg (a build-tagged test with the same helper child) also asserts that the child ended by `Kill` (Windows has no SIGTERM step, `command_windows.go:12`) and that the parent's open file-object handles return to their pre-connect count (the counting of `command_windows_test.go:55-85`). `transport.Stdio` over `os.Pipe` (option c) is not added. *Amended by the missing-case review (owner ruling 2026-12-26: "All recommended (Recommended)", case 2):* the ~100-byte `notifications/cancelled` fits in the pipe buffer, so the child instead answers `initialize`, reads `notifications/initialized` and the first byte of a `tools/call` frame of about 1 MiB (larger than the default OS pipe buffer on all three OSes, under the 4 MiB default frame), writes one marker line to its stderr (the test's `cmd.Stderr`) and stops reading. The client's write stays blocked in `rwc.Write` (go-sdk `mcp/transport.go:807`); the test waits for the marker under `hangGuard(t)`, cancels the call and calls `Close()`, which returns `ErrCancelled` wrapping `context.DeadlineExceeded` from the drain bound (R2 as amended). `cmd.WaitDelay` stays at its default, so the stop sequence the review found hidden is exercised. No production hook is added | New `TestClientCloseBoundedOnCommandPipe` (three OSes, in G10) and `TestClientCloseBoundedOnCommandPipeWindows` (build-tagged, run by the native Windows `make race` leg); plants PL20, PL21, PL36 (a `tools/call` smaller than the pipe buffer: the write completes, the close is idle and returns `nil`, and the leg fails) |
| R25 | A test that calls `consumerDeadline(t)` with `<= 15s` left (a `TestLargeResultsFollowFrame` case that acquires its slot late in an over-budget run) | decided (owner ruling 2026-12-26: "Fail at once with a FAIL line"): option (a), test-only. `consumerDeadline(t)` computes its budget through a pure helper over two absolute times; when 15 s or less remain it calls `t.Fatalf` with one line, `FAIL consumer budget: <remaining> left before the test deadline; at least 15s required`, before any live work, so that subtest ends and the others continue. *Amended by the missing-case review (small gaps; owner ruling 2026-12-26: "All recommended (Recommended)"):* with no test deadline (`t.Deadline()` not ok) the helper returns today's 10-minute limit (`consumer_server_test.go:25`) and no error | `TestConsumerDeadlineMargin` short-budget leg (the helper, with absolute times) and no-deadline leg; plants PL22, PL38 (the no-deadline case returns an error) |
| R30 | A short non-listen RPC in flight when `ServerSession.Shutdown` starts | decided (owner ruling 2026-12-26: "Wait for tracked calls first"): option (a). After the listen loop (`subscriptions.go:423-461`) and before `context.AfterFunc` and `c.sdk.Close()` (`:464-476`), `serverConnection.shutdown` waits, on the same 5 s context, until every tracked non-listen operation is done in R31's sense, waking on `c.changed`. New operations are already refused once `c.closing` is set (`:177-180`). On expiry the existing `AfterFunc` path runs as today (R16). A reply finished inside the window reaches the client. *Refined by R47 (missing-case review):* the wait is on the pending set of reply-ledger entries, which `finish()` does not end, not on `c.operations` | `TestServerShutdownAfterAbortedCall` grace leg: the released handler's result is the client's `CallTool` result and `Shutdown` returns `nil` |
| R31 | When a tracked call counts as done for R30 (found in record pass 2, 2026-12-26) | decided (owner ruling 2026-12-26: "Add the reply ledger (Recommended)"): when its reply has been written, not when the owned chain returns. `operation.finish()` (`dispatch.go:139`) runs before go-sdk builds and writes the reply (`conn.go:709`, `:718`), and the write is refused once `Close` sets `connClosing` (`:750-761`), so waiting for `finish()` alone loses large replies. Each tracked operation with a request ID registers its ID key (`subscriptions.go:169`) with the session's guarded transport, which marks it written when the guarded writer emits a response frame with that ID (stream: `frameWriter.write` after the envelope decode, `internal/transporthandle/era.go:212`; HTTP: `responseGuard.write`) or when the carrier closes. R30's wait ends on that mark. This adds an internal reply ledger to `internal/transporthandle`; no exported symbol changes. *Amended by the missing-case review (owner rulings 2026-12-26, cases 3 and 4):* the ledger lives on `*transporthandle.Failure`, which the server operation already holds, not on a `Handle` (the server side has none); its entries live as R47 decides; HTTP replies are marked per exchange, JSON bodies in `responseGuard.finish` and SSE events in `responseGuard.write`, as R48 decides. The record-pass-2 `Forget(key)` is removed, and a registration made after a mark is no longer closed at once: a mark with no entry is dropped (R47) | `TestServerShutdownAfterAbortedCall` reply-window leg over a stream transport, over modern streamable HTTP and across exchanges of a legacy session (deterministic: an `Observation` middleware, which runs after `finish()` and before go-sdk's write, holds the reply until a nil-outside-tests hook in `shutdown` reports either "waiting for replies" or "about to call `c.sdk.Close()`"; the client must receive the result; no clock decides); white-box `TestReplyLedgerMarksWrittenOrClosed` (stream-writer, HTTP-writer and carrier-close legs, and R47's legs); all in `make race` on Linux, macOS and native Windows (R27); plants PL24–PL28 |
| R26 | Every `newFrameReader` call site under R4 (`io.go:50`, `stdio.go:33`, `command.go:74`, `http_client.go:393`, `legacy_get.go:121`, `http_server.go:389`) | decided (follows R4, which R21 keeps): each site gets `clamp(limit / 16, 4 KiB, 4 MiB)` of its own limit (frame for the three stream sites, event for the three SSE sites); only `http_server.go:389` passes the in-memory `len(frame)` cap | `TestFrameReaderBufferScaling`, one leg per constructor path |
| R27 | Platforms | decided (standing owner rule and 0024 V36): every new test runs in `make race` on this macOS machine, the native Linux host and native Windows (the three `make preflight` legs); nothing runs on WSL | `make preflight` legs; G10 logs |
| R28 | Non-race runs | decided: the non-race module run (`TEST_TIMEOUTS["runtime"] = 600`, `-timeout=540s`) keeps every new and changed test, with the same margin rules | G1 `make pre-add-check`, G2 `make coverage-check` |
| R29 | Wall-clock deadlines in tests | decided (program rule): no new or changed test is decided by elapsed time; product bounds (`shutdownLimit`) are pinned by the typed error and its `context.DeadlineExceeded` cause; every wait is bounded by `consumerDeadline(t)` or `hangGuard(t)` | Review of every new test in the PLAN; G10 |
| R32 | Part 4 target | decided (follows R21 (c); the target derives from the profile): (T1) one 20 MiB image round trip validates the payload five times instead of ten, counted by a nil-outside-tests hook in the generated `validateBinding` (precedent `memoAfterGenerationRead`, `codecs.go:170-172`) that records each call's pointer and body size; (T2) `BenchmarkOwnedResultPipeline/20MiB` median `ns/op` under `-race`, `GOMAXPROCS=2`, on this macOS machine at least 30% below its pre-change median, 10 samples each, spread <= 10%; (T3) its non-race median not above the pre-change median beyond the noise rule; B/op, allocs/op and the end-to-end `BenchmarkStreamLargeImageCall` before/after recorded with no target. A shortfall stops the PLAN as a deviation | `TestOwnedValidationBudget`; `scripts/bench_medians.py --target` on the Phase 1 and Phase 4 logs |
| R33 | A nested owned type or union decoded inside an ancestor whose body has just passed `validateBinding` | decided: decoded through the options-scoped no-validation hook set; the root's `validateBinding` stays; the plain decode does not repeat the raw scan of the same bytes. `TestMessageBoundSites`'s reviewed keys `protocol/codecs.go unmarshalOwned codec.Unmarshal #1` and `... decodeVariant codec.Unmarshal #1` (`mcp/message_bound_test.go:290-291`) are removed in the same change, as a reviewed edit: the message bound still applies to those bytes through `(*bindingMemo).validate codec.Unmarshal #1` (`:288`). Values and errors are identical to today's for every input: the root check runs first in both versions, and a nested check cannot fail where the root passed (R34's conditions) | `TestOwnedCodecEquivalence` (golden corpus captured before any code change); `FuzzOwnedDecodeElision` (differential against a test-only reference that disables the hook set) |
| R34 | Schema shapes where an ancestor's pass does not imply the nested check (`$dynamicRef`, `$dynamicAnchor`, `unevaluatedProperties`, `unevaluatedItems`, a type reached other than by plain `$ref`, a union branch that is not exactly `{"$ref": X}`) | decided: the emitter leaves such a type out of the hook set and keeps today's validating path for it; today's schema has none of these, so every owned type and union qualifies. *Amended by the missing-case review (owner ruling 2026-12-26: "All recommended (Recommended)", case 5):* R35 and R36 apply only to a union built from a plain `anyOf` whose node carries no sibling assertion keyword (annotations allowed: `description`, `title`, `$comment`, `examples`, `default`, `deprecated`, `readOnly`, `writeOnly`). A `oneOf` union, a type-list union, or a union node with any other sibling keyword keeps today's constructor and today's `marshalUnion` validation, because a passed branch check does not imply the union's (`compiler.go:149`, `:311-313`). Today's schema has 24 `anyOf` unions, four of them with a `description` sibling, and no `oneOf`, so every union still qualifies and R32's count is unchanged | `TestEmitElisionGuard` (`cmd/mcpgen/internal/emit`, schema fixtures with each shape, plus a `oneOf` of plain `$ref`s, an `anyOf` with a sibling `required`, an `anyOf` with a sibling `not`, and an `anyOf` with only a `description` sibling, which is admitted); `make generate-check`; plants PO3, PO15 (`oneOf` admitted), PO16 (sibling assertion keywords ignored) |
| R35 | `<Union>From<X>` for a branch exactly `{"$ref": X}` whose `MarshalJSONTo` is `marshalOwned` | decided: keeps `json.Marshal(input)` (X validated) and stores a clone of those bytes without the second validation; an invalid X fails with today's error; inline, primitive and union-typed branches keep today's constructor. Only for a union R34 admits (plain `anyOf`, no sibling assertion keyword; missing-case review) | `TestUnionConstructorEquivalence` (every generated constructor, valid and invalid input); `TestEmitElisionGuard` |
| R36 | `marshalUnion` of a non-zero union value, and of a zero value | decided: a non-zero value is written without re-validation (validated at construction against the same pointer and bounds, and immutable); a zero value (`value == nil`) is validated and fails with today's error. The union `value` field is assigned only in `unmarshalUnion`, the R33 no-validation union decode under a validated ancestor, and R35's constructors. Only for a union R34 admits (plain `anyOf`, no sibling assertion keyword; missing-case review); any other union's `marshalUnion` validates as today | `TestMarshalUnionValidatedOnce`; `TestUnionValueAssignedOnlyByValidatedPaths` (AST scan of `protocol/*.go`); `TestEmitElisionGuard` |
| R37 | `codec.Unmarshal` into a `*any` holding nil | decided: one token pass builds the value and applies every raw bound; accepted values equal today's (`map[string]any`, `[]any` with empty not nil, unescaped strings, `json.Number` lexemes, `bool`, `nil`), and every rejection has today's `*codec.Error` with the same offset and text. Every other target type, and a non-nil `*any`, keeps today's path. The exact-`any` hook moves to an internal package; `codec`'s exported surface is unchanged | `TestExactAnyFusedEquivalence` (escapes, surrogate pairs, `-0`, long and exponent numbers at and past the bounds, depth at and past the limit, duplicate and escaped-equivalent names, invalid UTF-8, trailing values, empty input); `FuzzExactAnyFused` (differential against today's path kept in the test file) |
| R38 | Checks part 4 must keep | decided: root validation of every decode (`FromSDK` both sides, root `unmarshalOwned`, `decodeVariant`'s branch) and of every `marshalOwned`; `finalResultCheck` after user middleware; `outputValidation` and `checkCompiled`; every transport guard and raw bound; R23's pass boundaries; no content-keyed validation cache (P4-c rejected) | `TestOwnedRootValidationStillRuns` (an invalid input at each entry point is rejected with its golden error); existing `TestMessageBoundSites`, `TestMessageBoundsKeepDefaults`, the validation-error golden tests in `protocol/validation_errors_golden_test.go`, `make conformance` |
| R39 | Concurrent decodes, some under a validated ancestor and some at the root | decided: the hook set travels in each call's options, never in package state, so a root decode always validates | `TestOwnedDecodeElisionConcurrent` under `-race -count=50`, `GOMAXPROCS=2` |
| R40 | Error identity across part 4 | decided: for every corpus and fuzz input, the error text (codec offsets included), `errors.Is` / `errors.As` targets and the operation that fails are today's | Part of `TestOwnedCodecEquivalence`, `TestUnionConstructorEquivalence`, `TestExactAnyFusedEquivalence` and both fuzz targets |
| R41 | `Field[T]`'s inner value | out of scope: `Field[T].UnmarshalJSONFrom` starts a fresh `codec.Unmarshal` (`codecs.go:53-68`), so options do not reach it and an owned `T` inside a `Field` keeps validating (redundant, equal). The payload-sized values of the profile are not inside a `Field` | — |
| R42 | P4-e: reuse `legacyResult`'s marshalled bytes in `convertClientResult` | out of scope: the field map re-marshals with sorted keys, so reusing the struct-ordered bytes moves codec error offsets (`codec/codec.go:34-36`) and breaks R40; 0.83 s in the profile | — |
| R43 | R23's cancellation boundaries under part 4 | decided: part 4 changes no pass boundary; `TestServerPipelineStopsAfterCancel` stays green unchanged | `TestServerPipelineStopsAfterCancel` in the second PLAN's gates |
| R44 | API and generated code | decided: no exported declaration added, removed or changed (`go doc -all` diff against `v0.2.2` empty); `protocol/codecs.go` and `protocol/owned.go` are regenerated by `cmd/mcpgen`, never edited by hand | `go doc -all` diff; `make generate-check`; `TestOwnedPublicAPI` |
| R45 | Release vehicle for part 4 | decided (owner ruling 2026-12-26: "Two releases: v0.2.2 then v0.2.3 (Recommended)"): a separate `v0.2.3` patch after `v0.2.2`, so issue #2's fixes ship without waiting for regenerated codecs and each release can be rolled back alone | Second PLAN Phase 5 |
| R46 | Platforms and heavy runs for part 4 | decided (standing owner rules, R27): commit gates on this macOS machine; the three-leg `make preflight` before the push; `TestOwnedDecodeElisionConcurrent` repeated on the native Linux host before the push; both fuzz targets on the native Linux host; benchmark medians on this macOS machine, with a Linux `-race` before/after recorded; nothing on WSL | Second PLAN gate table |
| R47 | Lifecycle of a reply-ledger entry: a reply still being written after `finish()`, many completed calls, a request ID reused while its earlier reply is written, a mark for an ID with no entry (missing-case review case 3) | decided (owner ruling 2026-12-26: "Begin-to-mark entries (Recommended)"): `beginOperation` begins one entry for each non-listen operation that has a request ID, after its `c.closing` check passes (`subscriptions.go:175-181`). The entry ends when the guarded writer marks a reply with that ID as written, or when the carrier closes; never at `finish()`. `serverConnection` keeps its begun entries apart from `c.operations`, and `serverConnection.shutdown` waits on that pending set (R30), on the same 5 s context. Entries are counted per ID key: a reused ID (go-sdk frees it before the write, `conn.go:714-716`) begins a second entry, and each mark ends one, so shutdown keeps waiting for the later call. A mark for an ID with no pending entry is dropped. An ended entry leaves the set, so the set is empty once every reply is written. There is no `Forget`: every entry ends at a mark or at carrier close. A reply go-sdk never writes (a result `NewResponse` cannot marshal, `conn.go:709`, `:722-723`) cannot follow a result that passed `finalResultCheck`, which marshals it; were it to happen, the entry ends at carrier close and `Shutdown` returns at its bound (R16) | `TestServerShutdownAfterAbortedCall` leg `finish-then-shutdown` (the R31 reply-window leg: the reply is held after `finish()` and still reaches the client); `TestReplyLedgerMarksWrittenOrClosed` legs `empty-after-many` (1,000 calls through the stream writer leave no pending entry), `reused-id` (two entries for one key: one mark leaves one pending, the second empties the set) and `unregistered-mark` (a mark before any entry, then an entry for that key: the entry stays pending); plants PL24, PL31 (one mark ends every entry of its key), PL32 (an ended entry stays in the set), PL33 (a mark with no entry is kept and ends a later entry) |
| R48 | HTTP replies in the reply ledger: JSON bodies, SSE events, an exchange that ends, and a legacy session whose operations see the first exchange's `Failure` (missing-case review case 4) | decided (owner ruling 2026-12-26: "Ledger per exchange (Recommended)"): each HTTP exchange's `Failure` (`http_server.go:227`) holds that exchange's ledger. `responseGuard.finish` marks a JSON reply after its body has been written to the client (`:548-555`), an `oversizeReply` replacement for the POSTed ID included; `responseGuard.write` marks an SSE reply after its event has been written (`:396-401`), by the ID of the response the event carries. The exchange's `Failure` finishing (`:519`, or an abort) ends its open entries as a carrier close. On a modern exchange the operation's context carries the exchange's own `Failure`. On a legacy session the operation's context carries the first exchange's `Failure` (Facts, record pass 3), so the entry is begun in the ledger of the live exchange that POSTed that request ID on the same session, found by session ID and request-ID key through an index the handler's exchanges share; it is never begun in a context `Failure` that belongs to another exchange | `TestReplyLedgerMarksWrittenOrClosed` http legs (a JSON body is not marked when `write` buffers it and is marked after `finish` writes it; an SSE event is marked after `write` sends it); `TestServerShutdownAfterAbortedCall` reply-window legs over modern streamable HTTP and `legacy-across-exchanges` (initialize and one call on earlier exchanges, the held call on a later exchange of the same legacy session; the client must receive its result); plants PL27, PL34 (JSON marked in `write`), PL35 (legacy entry begun in the context's `Failure`) |

## Consequences

* Good, because the 15 s `consumerDeadline(t)` margin and the `GOMAXPROCS` cap stop `go test -timeout` from racing
  with `shutdownLimit` (5 s) and misreporting a bounded shutdown as a cleanup hang.
* Good, because bounding `ClientSession.Close()` removes an unbounded wait on a peer that stops reading while go-sdk's
  async `notifications/cancelled` write is pending.
* Neutral, because the stream bulk I/O and single value-cap scan remove per-byte loops and one token scan whose
  measured share of the 20 MiB call is under 1% and about 0.2% respectively; the call stays dominated by the owned
  passes of R20.
* Bad, because `ClientSession.Close()` changes behaviour without a signature change: a close that meets an in-flight
  call slower than 5 s (a large result under `-race`, or a slow `transport.Command` child) now returns `ErrCancelled`
  and aborts the carrier instead of waiting. Downstream consumers that close child sessions (the mcp-server-magictools
  fleet module on `transport.Command`) see that on upgrade, and `CHANGELOG.md` records it under `### Changed`.
  *Amended 2026-12-26 (missing-case review, R2):* the bound covers the drain only, so an idle close still waits for
  the carrier's own close, as in `v0.2.1`: up to about 15 s for a `transport.Command` child that ignores stdin EOF at
  the default `WaitDelay`, and up to 5 s more for a stalled legacy DELETE.
* Bad, because R47 and R48 add internal state that has to stay correct: a counted ledger on each `Failure` and a
  handler-scoped index of live HTTP exchanges, through which a legacy session's reply is matched to its call by
  request ID across exchanges.
* ~~Bad, because a cancelled large call keeps its server pipeline on CPU after `Shutdown` returns, until the owned
  passes finish, unless R23 rules otherwise.~~ *Superseded 2026-12-26 by R23 (a):* Neutral, because a cancelled call
  now stops at its next pass boundary, but a pass already running (one `validateBinding` of a 20 MiB value, about
  0.9 s under `-race`) still finishes.
* Good, because with R30 and R31 a reply finished inside the 5 s grace window reaches the client instead of being
  refused; Bad, because R31 adds an internal reply ledger to `internal/transporthandle` and one more wait to
  `serverConnection.shutdown`.
* Good, because part 4 halves the payload validations of a round trip and shortens each remaining one, for every
  owned value, not only large ones.
* Bad, because part 4 makes the emitter and the generated support code more complex, and R36 rests on an invariant
  (a union's `value` is set only by validating paths) that a test over the generated sources has to keep true.
* Neutral, because part 4 shortens the 20 MiB stream call under `-race` by about a tenth; race instrumentation and
  go-sdk's own decode remain most of it.
* Bad, because bulk `bufio.Reader.ReadSlice` in `frameReader.line` must handle SSE's bare `\r` and `\r\n` rules
  across buffer refills, adding edge-case complexity that must be pinned by boundary tests and plants.
* Bad, because R4 raises idle buffer memory per reader from 4 KiB to 256 KiB at the 4 MiB defaults and up to 4 MiB at a
  64 MiB frame, on every stream and on every HTTP SSE response stream a client holds open (R26).

## Confirmation

Parts 1–3 are paired with
[0029-PLAN-fix-stream-large-frame-throughput-and-bounded-session-close.md](0029-PLAN-fix-stream-large-frame-throughput-and-bounded-session-close.md),
which:

1. Re-grounds every cited file and line at `HEAD`, and keeps the profile and reproductions of 2026-12-26 as its
   pre-execution evidence.
2. Measures a before-fix baseline on `e069dea4` for the committed benchmarks and `TestLargeResultsFollowFrame` under
   `-race` with `GOMAXPROCS=2` at the declared bound, and writes `TestClientCloseBoundedOnBlockedPipe` red first on a
   scratch clone.
3. Implements each ruled phase with one test per decided row and a plant per row, each observed failing on a scratch
   copy.
4. Verifies the Linux race repeats (`-race -count=50`, `GOMAXPROCS=2`) of the new goroutine and timer tests,
   `make pre-add-check`, `make check-records`, `make markdownlint`, the three-leg `make preflight`, the R22
   qualification on three operating systems, and the `v0.2.2` release gates.

Part 4 is paired with
[0029-PLAN-optimise-owned-validation-passes.md](0029-PLAN-optimise-owned-validation-passes.md), which lands after the
first PLAN's `v0.2.2` and:

1. Re-grounds part 4's cites at `HEAD`, confirms the `encoding/json/v2` hook precedence with a scratch probe, and
   lists every generated union, constructor and branch shape.
2. Captures a golden equivalence corpus (values and errors) and the validation count at the pre-change code, and
   records 10-sample pre-change benchmark medians, non-race and `-race`.
3. Implements R37, then R33–R36 and R39 through the emitter, each with its equivalence test, fuzz target where named,
   and a plant observed failing on a scratch copy.
4. Meets R32's target on the after-change medians, shows the `go doc -all` diff against `v0.2.2` empty, and releases
   `v0.2.3` after the three-leg `make preflight`.

## Pros and Cons of the Options

### Option A — Test-harness adjustments only

* Good, because it touches only test files and carries zero production risk.
* Good, because the margin and the `GOMAXPROCS` cap are what turn issue #2's misleading timeout panic into a clean
  `FAIL` line.
* Bad, because it leaves `ClientSession.Close()` unbounded against a blocked `io.Pipe` cancellation write.
* Neutral, because the 20 MiB call stays at ~77 s under `-race` on the Linux host; no option short of Option D's
  bridge work changes that by more than a few percent. *Annotated 2026-12-26:* part 4 (Option F) is expected to take
  about a tenth off without the bridge work.

### Option B — Stream framing throughput fix plus test-harness margin

* Good, because it removes the 5 s-vs-5 s `consumerDeadline` collision.
* Good, because it requires no changes to `mcp/client.go` or `mcp/subscriptions.go`.
* Bad, because its stream rewrite targets about 4% of the measured CPU while adding SSE edge cases and R4's buffer
  memory.
* Bad, because `ClientSession.Close()` remains vulnerable to an unbounded hang when an async cancellation notification
  blocks on an unbuffered pipe or stalled peer.

### Option C — Full three-part remediation

* Good, because it closes the `ClientSession.Close()` hazard and removes the test-harness timer collision and the
  `GOMAXPROCS` oversubscription together.
* Good, because with R2a (internal 5 s bound on `ClientSession.Close()`) it adds no exported API and remains eligible
  for a `v0.2.2` patch release.
* Neutral, because it touches both `internal/transporthandle/` and `mcp/`, requiring `-race -count=50` verification on
  the new lifecycle tests.
* Bad, because its stream part carries Option B's cost for a gain the profile puts under 5%.

### Option D — Replace `io.Pipe` in tests or refactor `sdkbridge`

* Good, because the owned validation and conversion passes carry most of the measured CPU of a 20 MiB call, so this is
  the only option that can shorten it materially. *Annotated 2026-12-26:* the owned passes are 29.7% of the samples,
  not most of them (Context item 5), and part 4 removes their implied validations without the refactor.
* Bad, because replacing `io.Pipe` in `streamEnds` would hide real synchronous-stream blocking bugs that also apply to
  `transport.Stdio` and `transport.Command` OS pipes when pipe buffers fill.
* Bad, because refactoring `sdkbridge` crosses the owned validation boundary established in
  [0002-MADR-build-schema-driven-mcp-framework.md](0002-MADR-build-schema-driven-mcp-framework.md) and is far broader
  than issue #2 requires.

### Option E — Lifecycle and harness fixes without the stream rewrite

* Good, because it keeps every fix that changes issue #2's outcome (margin, cap, bounded close, regression tests) and
  drops the part the profile shows has no material effect.
* Good, because it avoids the SSE `\r` / `\r\n` refill edge cases and R4's per-stream buffer memory.
* Neutral, because the committed benchmark (R5) still records the stream framing cost for a later decision.
* Bad, because it departs from the owner's R1 and R4 rulings, so it needs a new ruling (R21).

### Option F — Option C plus the owned validation-pass optimisation

* Good, because it keeps every Option C fix and adds the one part that removes a material share of the call's CPU.
* Good, because part 4 lives in its own PLAN and release, so it cannot delay issue #2's fixes.
* Neutral, because part 1 is kept for a gain the profile puts at about 4%, claimed only as the benchmarks measure it.
* Bad, because it is the widest option: `internal/transporthandle`, `mcp/`, `codec`, the emitter and the generated
  `protocol` files all change across two PLANs.

### P4-a — Leave the passes as they are

* Good, because nothing changes in the generated codecs.
* Bad, because the five implied validations (4.46 s of the round trip under `-race`) stay.

### P4-b — Elide implied validations and fuse the exact `any` decode

* Good, because each removed check is implied by another check that passed on the same bytes, so results and errors
  stay identical and every root validation stays.
* Good, because the hook set is passed per call: no package state, no cross-call cache.
* Bad, because the emitter must recognise the schema shapes where implication fails (R34), and R36 rests on an
  invariant a test has to keep.

### P4-c — Content-addressed validation cache

* Good, because it would also skip repeats across calls.
* Bad, because a digest of a 20 MiB body is itself a full pass, and retaining digests of response data breaks the rule
  at `protocol/codecs.go:127-128`.

### P4-d — Restructure the bridge

* Good, because one conversion per direction would remove the SDK round trips as well.
* Bad, because it redesigns the owned bridge of
  [0002-MADR-build-schema-driven-mcp-framework.md](0002-MADR-build-schema-driven-mcp-framework.md), far beyond
  issue #2.

### P4-e — Reuse `legacyResult`'s bytes

* Good, because it would save one marshal of the field map (0.83 s for `legacyResult` in the profile).
* Bad, because the re-ordered bytes move codec error offsets, so errors would not stay identical (R42).

## More Information

* Triggering issue: `go-mcp-lib` GitHub issue #2 (*"TestLargeResultsFollowFrame stream-wide-64 returns cancelled under
  -race and cleanup does not return"*), opened 2026-12-26.
* Prior decisions referenced:
  * [0002-MADR-build-schema-driven-mcp-framework.md](0002-MADR-build-schema-driven-mcp-framework.md) (owned runtime
    bridge, transport guards, and subscription lifecycle ownership).
  * [0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md](0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md)
    (frame-governed 64 MiB codec bound V44–V54, `TestLargeResultsFollowFrame` parallel matrix and repeat counts in
    Amendment D6, the `shutdownLimit` wall-clock precedent in Amendment D7, and outbound emit guards in Amendment D8).
  * [0028-MADR-stop-recomputing-the-validation-cache-key-per-message.md](0028-MADR-stop-recomputing-the-validation-cache-key-per-message.md)
    (`v0.2.1` validation cache-key fix and `single-cpu` preflight leg).
* Downstream: `mcp-server-duckduckgo` requires `v0.2.1` and the `mcp-server-magictools` fleet module requires
  `v0.2.0`; each upgrade to `v0.2.2` (behaviour change in `ClientSession.Close()`) and then `v0.2.3` (no behaviour
  change) is that repository's own change.
* Plans: [0029-PLAN-fix-stream-large-frame-throughput-and-bounded-session-close.md](0029-PLAN-fix-stream-large-frame-throughput-and-bounded-session-close.md)
  (parts 1–3, `v0.2.2`, closes issue #2) lands first;
  [0029-PLAN-optimise-owned-validation-passes.md](0029-PLAN-optimise-owned-validation-passes.md) (part 4, `v0.2.3`)
  follows.
* Cross-repository context: the Linux test-host qualification records in the private administration repository recorded
  the two Linux `-race` failure runs and the isolated 77.17 s run that prompted GitHub issue #2.
