# Subscription lifecycle ownership audit

Date: 2026-11-29. Associated decision:
[0002-MADR-build-schema-driven-mcp-framework.md](../decisions/0002-MADR-build-schema-driven-mcp-framework.md).
Execution and proposed repairs:
[0002-PLAN-build-schema-driven-mcp-framework.md](../decisions/0002-PLAN-build-schema-driven-mcp-framework.md).

The owner selected continuation C after pass 10: audit the full lifecycle owner
before further implementation. This report records source findings and existing
execution evidence. It approves no implementation, dependency adoption or
consumer changes.

## Scope and evidence limits

Reviewed the dirty working tree based on HEAD
`be8bbcf476a54a26c7affb1d7728a6808ec83740`, not just that commit. The existing
pass-10 source identity is
`aa176a592c7e1d3b9a412a06752f938ca4f3a7f76586059212801089e2d65ec5`.
Root go.mod still requires SDK v1.8.0. SDK-specific analysis below concerns the
isolated v1.9.0-pre.1 candidate at origin
`a6e937f87440453759a4f21604ee9640372d350d`; it is not a root-pin upgrade.

The audit reads server/client views, receiving/sending middleware, per-listen
state, transport failure/emission, stdio/native adapters, HTTP guards, SDK
request cancellation/result/close paths and the independent observer/fixture.
It distinguishes source-proven ordering gaps from unexecuted fault paths. No
Go build, test, race, fleet qualification or deliberate-defect experiment was
run during this audit. Prior passes' results remain historical evidence; new
repair tests listed in the PLAN do not yet exist or pass merely by being named.

Existing unmodified Windows pass 10 passed three Go groups and sixteen wire
scenarios, then failed both new shutdown cases:

```text
FAIL owned.shutdown.stdio: Remote end closed connection without response
FAIL owned.shutdown.http: control shutdown failed with status 500
Owned subscription qualification failures 2
```

The failed control body and subsequent fixture stderr were not retained by the
observer. The exact dynamic cause of those two failures therefore remains
unproven. The source does establish a shutdown race capable of preventing the
required completion, described below. A diagnostic rerun must distinguish that
race from any additional fixture or native failure.

## Current ownership and completion boundaries

| Object/event | Current owner | Boundary actually observed |
| :--- | :--- | :--- |
| SDK connection/session | Original SDK object, retained by the library | SDK Wait ends after SDK connection work; no replacement connection is installed |
| Server connection scope | Server.connections keyed by the SDK session pointer | Created on Connect or an owned request view; deleted when SDK Wait returns |
| Active operation/listen | serverConnection.operations and listens | Registered after canonical ingress; deleted when receiving middleware returns |
| Request cancellation | SDK request context plus an owned child | Client preemption/EOF can cancel the parent; End cancels the owned child |
| Acknowledgment readiness | Sending middleware | ready becomes true after the ordinary acknowledgment handler returns |
| Update/end ordering | Per-operation Gate | Updates and End take it; acknowledgment and finish do not |
| Carrier bytes | frameWriter Gate or responseGuard Gate | Serializes actual output; only the explicit emission path installs its cancellation abort |
| Failure notification | Failure.done | Closes before the synchronous closer returns and before late cleanup errors are stored |
| SDK completion | serverConnection.done | Separate from public Wait, which currently waits on Failure.done |
| Shutdown worker | closeOnce, closed, closeErr | First session-shutdown caller starts it; server shutdown starts observer goroutines for each connection |
| HTTP writer/abort lifetime | Borrowed ResponseWriter plus httpAbort | No explicit lease joins every possible abort before ServeHTTP returns |
| Native IO | Owned duplicates and borrowed stdout policy | Cooperative pipe tests passed previously; permanent abort faults remain unqualified |

Cancel requested, handler returned, final response written/flushed, SDK drained,
and carrier cleanup joined are different facts. The current implementation has
several of them, but does not use them as one consistent retirement condition.

## Findings

### LO01 — SDK Close can overtake the final response

**Source-proven ordering defect; new pass-10 integration.**
`mcp/subscriptions.go:389` ends ready listens, waits for End calls, then calls
SDK Close at :448. End intentionally promises only written cancellation plus
handler-stop signaling; it does not wait for the final response. The worker
does not wait for either handler return or the final carrier write/flush.

Candidate SDK `mcp/server.go:2451` cancels remaining listen contexts and calls
its JSON-RPC Close. Candidate `internal/jsonrpc2/conn.go:534` sets connClosing;
its write path at :782 then checks that state before writing responses.
The response is produced after the SDK handler returns, in processResult at
:723. Thus Close can set connClosing before the listen's final response writes.
The same ordering can affect an ordinary in-flight request.

This is a concrete causal candidate for the observed shutdown failures, not a
claim that their missing stderr/body has been recovered. SDK Cancel here is
**not** CancelFromPeer and does not itself request response dropping; the
closing-state/write ordering is the defect. Adding a sleep or treating the
close error as harmless would not establish the required completion.

### LO02 — Handler retirement is earlier than wire retirement

**Source-proven gap; new pass-10 owner.**
`mcp/dispatch.go:28` defers operation.finish inside receiving middleware;
`mcp/subscriptions.go:185` removes the operation/listen when that middleware
returns. SDK result annotation, processResult and the final write occur later.
That removes the only owned identity before wire completion and leaves no
completion receipt for shutdown to await. The scope's actual done signal is
not used by public Wait. Registration also begins after canonical ingress, so
SDK-queued and rejected-before-registration calls are outside this accounting.

finish does not take the operation gate. It can retire an operation after End
or an update has checked active state but before that write commits. A reused
JSON-RPC ID needs an internal operation generation so a previously captured
operation cannot address a later invocation with the same wire ID. The selected
session-plus-ID API naturally selects the current active invocation; it cannot
distinguish a caller intentionally passing an old ID after a new invocation has
reused it. That limitation must be documented rather than claiming stale-handle
protection that the signature cannot provide.

SDK client cancellation is consumed by its preempter, before the owned receiving
chain. The owner must observe the actual request context/cause and response
suppression rather than expecting its own cancelled-notification handler to run.
The candidate SDK's readIncoming at `internal/jsonrpc2/conn.go:571` already
cancels incoming calls on EOF; this audit does not assert a missing SDK EOF
cancel. The framework's len(operations) EOF snapshot at subscriptions.go:109 can
still miss admitted-but-not-yet-registered work and lose the interruption's
owned classification. The current stdio interrupt scenario kills the fixture;
it does not prove the library's Wait/Err result after peer input EOF.

### LO03 — Acknowledgment and ready-state publication have a race

**Source-proven gap; new pass-10 owner.**
`mcp/subscriptions.go:260` reserves an ID, calls the ordinary SDK acknowledgment
sender, then publishes ready at :284. Neither this transition nor finish shares
the update/end gate. The SDK registers filters before sending the acknowledgment.
An update can therefore race with a successfully flushed acknowledgment while
ready is still false, be rejected by subscriptionSending at :250, and be logged
and discarded by the SDK broadcaster. The peer may already have observed ACK.
Existing sequential success does not pin that interleaving.

Readiness callbacks correctly run outside registry/writer locks, and synchronous
End was observed working in pass 10. Preserve that property. Serialize the
acknowledgment commit and ready publication, then release ownership locks before
calling application code. A pre-ack End must still return not-ready rather than
wait on a dispatch path that it can deadlock.

### LO04 — Failure, outcome uncertainty and joined cleanup are conflated

**Source-proven gaps; earlier transport state plus pass-10 integration.**
`internal/transporthandle/failure.go:57` closes done before calling the closer;
recordClose stores its result afterward. Public Wait in
`mcp/transport_lifecycle.go:76` can consequently return before SDK/cleanup
completion or before the final cleanup error is available.

commitEmission installs an abort that records plain ctx.Err at
`internal/transporthandle/emission.go:72`. Its later OutcomeUnknown wrapper can
be ignored by first-error-only record. HTTP reject similarly records a raw
write/flush error before emission adds uncertainty. End's returned error can
carry OutcomeUnknown while a later session Err/Wait loses that property.
The transportFailure helper at `mcp/transport_lifecycle.go:27` also replaces a
fallback error when a transport cause exists, losing distinct SDK/shutdown
causes rather than joining them.

An early failure signal is useful, but is not a cleanup-completion witness.
Keep immutable primary cause, retained secondary/cleanup causes and uncertainty
as distinct facts; publish final completion only after the required joins.

### LO05 — Shutdown lacks a complete bounded ownership contract

**Source-proven gaps and unqualified interleavings; new pass-10 owner.**
Session/server Shutdown mutate closing state before checking ctx.Err
(`mcp/subscriptions.go:364`, :459). An already-cancelled first caller can still
start teardown. Server.Connect holds lifecycleMu across transport acquisition
and SDK Connect (`mcp/server.go:190`), while Server.Shutdown must acquire that
non-context-aware lock before reaching a bounded wait. There is no demonstrated
bound for every operation inside that critical section.

The worker installs its timeout abort only at subscriptions.go:437, after its
End goroutines and group.Wait. An unbounded carrier abort there can prevent the
worker from reaching that safeguard. The public caller may time out while the
worker remains unfinished. Keeping that work owned is correct; silently
declaring it completed or letting error/retry storage grow indefinitely is not.
Concurrent shutdown callers, an expired first caller, readiness reentrancy and
an uncooperative handler have no required passing controls in the new lane.

The first initiating session caller currently controls the one worker's context;
subsequent callers have separate observation contexts. That policy must be
explicit, including what a deadline does to graceful drain versus forced abort.
Run intentionally detaches the live carrier from its cancelled parent to permit
graceful emission; it therefore needs an independently owned bounded shutdown
operation, not accidental reliance on a cancelled handler context.

### LO06 — HTTP emission changes application policy and lacks an abort lease

**Source-proven policy change and lifetime risk; new pass-10 seam.**
`internal/transporthandle/http_server.go:290` calls
SetWriteDeadline(time.Time{}), which clears an application/server write deadline.
There is no public ResponseController getter to restore the prior deadline.
The library cannot claim to preserve caller HTTP policy while doing this.
Non-deadline-capable wrappers return an error before emission, leaving the
accepted subscription running; that does not qualify the promised bound on all
supported HTTP assembly. It is a feasibility case, not permission to disable the
capability for such writers without review.

httpAbort at :157 uses a borrowed writer outside responseGuard's lifetime gate.
Failure.record can take the closer, unlock, and execute it after a concurrent
finish has cleared the stored closer. No lease/fence proves the already-taken
abort finishes before ServeHTTP returns. All abort users, not just the explicit
emission callback, must be joined before the borrowed writer expires.
Go documents both the deadline semantics and the response lifetime restriction:
[ResponseController](https://pkg.go.dev/net/http@go1.27.4#ResponseController),
[SetWriteDeadline](https://pkg.go.dev/net/http@go1.27.4#ResponseController.SetWriteDeadline).

### LO07 — Native permanent-abort failure remains unbounded

**Source-proven unbounded paths; pass-8 prerequisite not fully qualified.**
`internal/transporthandle/stdio_windows.go:100` retries CancelSynchronousIo until
the active call ends. A permanent cancellation failure or driver that never
returns has no terminal bound. It appends the repeated error into s.err every
millisecond, allowing retained error memory to grow while blocked.
Unix Close at `stdio_unix.go:126` waits on the transfer mutex after one wake
write; a failed wake can leave Poll waiting forever. Poll plus O_NONBLOCK also
does not itself prove interruption of every device or regular-file operation.

These findings do not invalidate the previously observed cooperative pipe,
borrowed-output and state-restoration tests. They prevent extending those tests'
claims to permanent faults, all standard-stream kinds or a universal abort
bound. Merely moving a blocked Close to a detached goroutine cannot qualify
joined cleanup. Native interruption feasibility must be proven without closing
borrowed stdout, leaking active workers, or accumulating unbounded retries.

### LO08 — SDK resource broadcasts do not honor the facade's operation context/errors

**Source-proven inherited SDK behavior, exposed by the existing facade.**
`mcp/server.go:230` passes ctx to SDK ResourceUpdated. Candidate SDK
`mcp/server.go:1247` does not use that context; notifySubscribedSessions at :834
creates independent background timeouts and logs send errors at :852. The
public ResourceUpdated returns nil at :1275. The owned facade consequently
cannot promise cancellation or delivery-error propagation just by forwarding
that call. Concurrent publications also need per-call error attribution; a
global last-error accumulator is insufficient.

Retain SDK recipient/filter dispatch. A repair must first prove a public-API-only
way to transfer a private publication operation through normal SDK parameter
copies/sending middleware, remove that marker before wire encoding, apply the
caller deadline, and return that publication's actual outcomes. No captured
handler invocation, SDK-private context-key access, global writer lookup or
parallel replacement subscription registry is justified by this report. If
that seam cannot meet the decided contract, return with the concrete failure.

### LO09 — Ordinary SDK writes have no corresponding carrier abort path

**Source-proven gap; existing IO guard and new emission integration.**
`internal/transporthandle/stream.go:169` takes its writer gate using Background;
the source Write is synchronous. Only frameWriter.emit installs commitEmission's
abort. Candidate ioConn.Write checks context before calling its raw writer, but
cannot interrupt that raw Write after entry. A stalled ordinary notification,
acknowledgment or final response can therefore hold the carrier, whereas End
times out waiting for its operation/carrier gate without owning that write.

SE08 correctly forbids a queued expired End from executing later. It does not
prove that the earlier SDK write has a bounded owner. The lifecycle repair needs
one carrier-operation/abort accounting path for ordinary SDK traffic as well as
extension writes. Do not add a context parameter that the SDK io.Writer boundary
cannot actually supply, or confuse an unrelated queued End with the active write.

### LO10 — The qualifier loses the evidence needed to classify shutdown

**Source-proven observer gap; existing peers plus pass-10 qualifier.**
`scripts/subscription_peers.py:247` reads the failed control body but reports only
status. The startup worker at :95 reads one stderr line; there is no subsequent
bounded stderr drain. SDK diagnostics can be lost or fill that pipe. Process
termination status is not included in the scenario failure. If shutdown control
raises, `scripts/qualify_owned_subscriptions.py:33` exits the observation before
recording already queued cancellation/completion/closure events.

The sixteen-case inventory omits the two shutdown cases; a failed fixture build
reports sixteen unexecuted cases but not the two shutdown cases. There are no
independently required session-close/Run/timeout/cleanup-fault inventories.
The two terminal-order labels correctly remain documented as the library's one
cancel-before-stop implementation, not proof of two library scheduling orders.
The old standalone oracle's completion-first controls remain separate evidence.

Diagnostics should be bounded and retained without relaxing the original
failure, inventing frames, retrying a side effect, or skipping independent
observations. The observer itself needs dropped-body/stderr/event and omitted-
case plants, then real unmodified-library causal reproduction.

### LO11 — Shared public lifecycle/progress integration is unfinished

**Source-proven existing accepted Stage 7 work, not a new design discovery.**
Server callback views now use ownedServerSession. The client acknowledgment
view at `mcp/client.go:117` still constructs a ClientSession without failure
state, so its Wait cannot observe the same lifecycle as the Connect handle.
ServerSession progress methods at `mcp/session.go:44` and :61 do not consult
the active operation owner. The accepted D1 removals/local ConnectionID and D2
shared progress-owner rules remain unfinished. Do not advertise the new server
owner as already satisfying those accepted integration cases.

### LO12 — Per-operation budgets and check ownership remain unfinished

**Source-proven existing SA07 work plus the new End path.**
End snapshots/encodes through cloneValue and codec.DefaultBounds
(`mcp/subscriptions.go:309`, :326); SDK bridge conversions also use defaults.
Those values are not the immutable budget selected by the carrier. Valid larger
or differently scoped policies can therefore be rejected or inconsistently
bounded across the same operation. This is already an accepted Stage 7 repair.
Do not hand-edit generated codecs or introduce a mutable global budget.

frameWriter.emit validates the message and its write helper validates it again.
HTTP emission validates JSON, constructs SSE, then re-parses it through the frame
reader. Canonical schema validation and carrier framing are distinct checks;
identical raw validation on one unchanged value is duplication. A repair should
assign each check to one owner and reuse its immutable result, with plants
proving the mandatory check remains. This audit makes no optimization claim.

## Lock and wait review

Current update/end order is operation gate, short connection mutex, carrier
gate, IO. Acknowledgment and finish bypass the operation gate. The failure mutex
is released before invoking a closer, which is a useful reentrancy property.
Native close waits for active transfer, and SDK Close waits for SDK in-flight
retirement. The principal problem is missing completion/abort ownership, not a
proven simple mutex inversion across all these paths.

The dispatch cancellation bridge calls context.AfterFunc, then stop and cancel
without joining an already-started callback (`mcp/dispatch.go:40`). That callback
currently only calls CancelFunc, so this is not proof of an application leak;
it is also not a cleanup join. Go explicitly states that stopping AfterFunc
does not wait for a started callback, and cancellation itself does not wait for
work to stop: [context.AfterFunc](https://pkg.go.dev/context@go1.27.4#AfterFunc).
Any future lease/cleanup work placed there must have an explicit join.

Registry/state locks must not surround SDK Connect/Close, IO, waits or application
callbacks. Carrier observers must publish bounded internal facts without
waiting on the operation gate or invoking application code, otherwise a new
operation-gate/write-observer cycle can be introduced while fixing this one.

## Assessment

A local sleep or one extra finished boolean is insufficient evidence for the
accepted shutdown contract. The draft needs explicit admission, acknowledgment,
handler return, wire outcome, abort ownership and cleanup completion facts.
The MADR proposes three implementation strategies and the PLAN maps each
finding to concrete controls and reviewable repair phases. The accepted public
API and MCP outcomes need not change to implement that ownership correctly.

Native fault bounds, non-deadline-capable HTTP abort, and per-publication context
transfer are feasibility exits, not assumptions. Existing API/budget/generator
adoption work remains required after the lifecycle foundation qualifies.
The library is not cleared for mcp-server-magictools adoption by this audit.
