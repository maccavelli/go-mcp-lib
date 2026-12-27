---
status: proposed
date: 2026-12-27
associated-madr: "0032-MADR-move-the-go-sdk-pin-to-1-9-1.md"
---

# Implement the move of the go-sdk pin to v1.9.1

Associated MADR: [0032-MADR-move-the-go-sdk-pin-to-1-9-1.md](0032-MADR-move-the-go-sdk-pin-to-1-9-1.md)

## Goal

go-mcp-lib's `main` requires go-sdk `v1.9.1`, every gate passes, and `v0.3.0` (U31) is on the module proxy, by the
fastest safe route: one build phase, one pre-push certification. Every decided row maps to a check, each plant is seen
failing, and nothing outside the Scope list changes.

## Scope

In, written by Phase 1 (U4's chain, U2, U3, U5, U6 to U12, U20, U21, U22, U23, U27, U30, U35, U36; U13 writes nothing):

* `go.mod`, `go.sum`; `tools/versions.json`; `schema/sdk-map.json`, `schema/semantics.json`,
  `schema/generation-profile.json`; `cmd/mcpgen/internal/profile/pins.go`; `protocol/api.json`,
  `protocol/coverage.json`, `protocol/generated-manifest.json`; `tools/r2-candidate-migration.json` and a new
  `tools/r2-candidate-migration-pre-0032.json`.
* `cmd/mcpgen/internal/sdkmap/sdkmap.go`, `cmd/mcpgen/internal/sdkmap/audit.go`, `cmd/mcpgen/generate.go`,
  `cmd/mcpgen/internal/profile/profile.go` and the eight test literals (MADR Facts).
* `mcp/doc.go`, `mcp/doc_test.go`; `mcp/middleware_bridge.go` and its new test file; `mcp/connect_close_test.go`;
  `mcp/internal/sdkbridge/repair_test.go`, `mcp/internal/sdkbridge/fulfillment_test.go`,
  `mcp/internal/sdkbridge/input.go` (comment); `mcp/operations.go` (comment); `mcp/ping_params_test.go`;
  `mcp/http_failure_test.go`; one new test file for U8 and U9.
* U21: `mcp/client.go` (the `ListenFailed` field, the middleware registration at `:162`, the comment at `:235-237`;
  shared with 0029 Phase 3, landed as U28 orders); a new `mcp/listen_failure.go` (`ListenFailure` and the sending
  middleware); `mcp/connect_close_test.go` (rewrite); `mcp/api_external_test.go` (registry entry).
* U35: a new `mcp/cancel_reply_test.go`. U36: a new `mcp/late_reply_test.go`.
* U5: `scripts/refresh_generation_pins.py` and `scripts/test_refresh_generation_pins.py`.
* `CHANGELOG.md` (the `v0.3.0` entry); the dated note U25 puts into 0029's PLAN.

Out: every file 0029 Phase 3 holds uncommitted except `mcp/client.go` (U28: `internal/transporthandle/{command,failure,
http_client,http_server,io,stdio,stream,replies,replies_test}.go`, `mcp/{consumer_server_test,dispatch,
message_bound_live_test,middleware,subscriptions,tools,close_bound_test,close_bound_windows_test,
pipeline_cancel_test}.go`); any change to go-mcp-lib's redirect policy (U13); any exported API beyond U21's two
declarations; `cmd/mcpgen/go.mod`; the legacy peer fixtures (U26); any consumer's `go.mod` (each adopter's own record);
the release-label amendments of 0029 (its own record pass), 0030 and 0031 (Prerequisites).

## Grounding Reference

The MADR's Facts table, grounded at `e521376`, and the scratch probe of 2026-12-27 (its logs under the coordinator's
scratch directory `sdk191/`, not committed): pure-bump build and vet exit 0; `mcp` 31 failures and
`mcp/internal/sdkbridge` 2; the generator check exit 1; the SDK-audit diff (155 dispositions unchanged; `Annotations`
and `ResourceContents` surfaces changed); the U6 prototype leaving one failing test. Record pass 2 added read-only
source facts for U21, U35 and U36 (MADR Facts, the rows marked "record pass 2").

## Prerequisites

1. The MADR is accepted (2026-12-27, every row decided), this PLAN is approved, and the owner has said `do phase 1`.
2. Before Phase 2's tag, not before Phase 1: 0029's release labels moved to `v0.3.1` and `v0.3.2` (0029's own record
   pass), and 0030 and 0031 moved to `v0.4.0` by a records-only amendment the coordinator schedules; both committed.
3. `main` is protected: the agent stages by path; the owner commits (`git commit --no-edit`), tags and pushes.

## Implementation Steps

### Phase 0: re-ground (no write)

1. At HEAD, re-read every line the MADR's Facts cite; record any drift in the Execution Record. A premise that no
   longer holds stops the PLAN (0029 R54).
2. In the go-sdk `v1.9.1` module source (`go env GOMODCACHE`), confirm with file and line: `annotateResultType` and its
   call after receiving middleware (`mcp/protocol.go:43-58`, `mcp/server.go:2329-2338`); the background listen
   (`mcp/client.go:1434-1450`); `Request.GetID` (`mcp/shared.go:709`); the redirect default (`mcp/streamable.go:2163-2167`);
   exact ID decoding (`internal/jsonrpc2/messages.go:22-46`). Record pass 2 adds: the response drop
   (`mcp/transport.go:281`, `:724-734`, `:902-904`; `internal/jsonrpc2/conn.go:478-493`); `call`'s order
   (`mcp/transport.go:307-315`; v1.8.0 `:297-301`) and `Await` (`internal/jsonrpc2/conn.go:434-447`); that the `CallTool`
   path wraps the context only with `context.WithValue` and that nothing between the request write and `Await` blocks
   (U36); the listen path through sending middleware and `Close`'s cancel order (`mcp/shared.go:186-195`,
   `mcp/client.go:351-358`, `:591-595`, `:1520-1524`); client notifications handled in order (`mcp/client.go:1107-1111`,
   U9); calls handled asynchronously (`mcp/server.go:2294-2296`, U35); the pre-initialize answer
   (`mcp/server.go:2280-2289`) and that a legacy HTTP `tools/call` with no session reaches it (U10); whether a
   `2026-07-28` raw stream peer needs a `server/discover` first, and whether its `ping` is answered (U35).
3. `git status --porcelain` of the live tree: record the paths 0029 Phase 3 holds. Phase 1 writes none of them except
   `mcp/client.go`, and confirms its bump hunks still do not overlap Phase 3's (U28).

Exit criterion: every premise holds, recorded.

### Phase 1: the bump (one commit)

Built in a fresh scratch clone at `main` (U28), never in the live tree.

1. `go get github.com/modelcontextprotocol/go-sdk@v1.9.1`, `go mod tidy`; check U1 (`go list -m`, tidy unchanged, diff
   sizes).
2. U5 first: the SDK-pin mode (`--sdk v1.9.1`) and its four cases, red against the unchanged refresher, then green.
   ~~U3: the four generator literals and the eight test literals to `v1.9.1`.~~ (2026-12-27: U3's literals are
   rewritten by the mode, from `SDK_PIN_SITES`, not by hand.)
3. Run the mode with `--base <main> --label 0032 --sdk v1.9.1` under the heavy-run queue. It rewrites U3's literals,
   U2's two sites and the data sites, and refreshes the chain. Check U3 and U4: `make generate-check` exit 0, the
   printed `api.json` diff names only U4's fields, `protocol/*.go` unchanged, the changed-name list equals U4's plus
   U3's and U2's files, and the mode's completeness scan reported no old-version site.
4. U2: `TestPins` green on the rewritten `mcp/doc.go` and `mcp/doc_test.go`.
5. U6: the labelling in `middlewareResultFor`, the two comments, `TestMiddlewareResultLabelsMultiRoundTrip`. Run
   `go test ./mcp/`: only U21's test may still fail before step 6.
6. U21: `ClientOptions.ListenFailed`, `mcp/listen_failure.go` (`ListenFailure` and the sending middleware), the
   registration at `mcp/client.go:162`, the corrected comment at `:235-237`, the `TestOwnedPublicAPI` entry; rewrite
   `mcp/connect_close_test.go:65-114` into `TestListenFailureReported` (memory leg in a synctest bubble, command leg)
   and `TestConnectFailureClosesTransport` (a peer that refuses `server/discover` with `-32021`), as the MADR row
   states. Record the `go doc -all ./mcp` diff against `main`: exactly the two additions.
7. U7 and U20: rewrite the two tripwires to pin v1.9.1.
8. U8 to U12: `TestPromptMissingRequiredArgument`; `TestClientRejectsParamlessResourceUpdated` with its barrier (U9);
   the two `ping_params_test.go` legs, stream (era guard) and legacy HTTP (`-32600`) (U10); the `http_failure_test.go`
   leg (U12).
9. U35: `TestCancelledCallGetsNoReply`, both legs, as the MADR row states.
10. U36: `TestReplyBeatsEndedContext` with the context that ends on its first `Err` after arming, as the MADR row
    states. No timer or deadline may decide it.
11. U13: nothing; confirm `internal/transporthandle/http_client.go` is unchanged.
12. U22 and U27: comments in `mcp/operations.go`, `mcp/internal/sdkbridge/input.go`, `mcp/connect_close_test.go`
    (and `mcp/client.go:235-237`, step 6) re-verified and updated; `rg -F 'go-sdk v1.8.0'` outside `docs/` and
    `CHANGELOG.md` prints nothing.
13. U30: the `CHANGELOG.md` entry under `v0.3.0` (lines in "CHANGELOG lines" below).
14. U25: the dated note in 0029's first PLAN: R50's key table exact at v1.9.1; U35 as an input to "cancel ends the
    entry"; U36 (#1370). (The note goes into the 0029 PLAN file after 0029's concurrent record pass has landed; it
    does not edit 0029's rows.)
15. Plants, each on a scratch copy of the clone, each seen failing, with its failure line recorded: U1, U2, U3, U4,
    U5-A to U5-D, U6, U7, U8, U9, U10 (both legs), U11, U12, U15, U20, U21 (no call, double call), U23, U34, U35,
    U36-A, U36-B. Flag plants run the row's test with `MCPGODEBUG=<flag>=1`; U9's plant also removes go-mcp-lib's
    check. U36-A needs a scratch go-sdk copy and a `replace` in a scratch clone, never in the build clone.
16. Gates (U32) on one host from `pick-host`:
    `~/.agents/skills/available-dev-hosts/scripts/run-on-host --need any --no-wsl --with-git -- make pre-add-check generate-check gate-selftest check-records markdownlint`;
    `go test ./...` of the root module and of `cmd/mcpgen` through the same `run-on-host`;
    `run-on-host --need linux --no-wsl --race --with-git -- go test -race ./mcp/ ./mcp/internal/sdkbridge/` and
    `cmd/mcpgen/...` under race the same way; the new tests of steps 5, 6, 8, 9 and 10 under
    `~/.agents/skills/available-dev-hosts/scripts/run-heavy -- env GOMAXPROCS=2 go test -race -count=50 -run '<names>' ./mcp/`
    on this macOS machine; `python3 scripts/test_refresh_generation_pins.py`. Pass: exit 0 and no line beginning
    `FAIL`. A failure stops the phase for the owner.
17. `go mod tidy` leaves `go.mod` and `go.sum` unchanged. Land in the live tree in U28's order, never touching Phase 3's
    uncommitted work: (a) save `git diff --binary` of the live tree and copies of Phase 3's untracked files to the
    scratch directory; (b) copy every Scope file except `mcp/client.go` into the live tree by path and stage by path;
    (c) `git apply --cached` the bump's `mcp/client.go` patch (index only); (d) check `git status --porcelain` shows only
    the bump's paths added to Phase 3's and `git diff --cached` equals the bump; (e) the owner commits; (f) `git apply`
    the same `client.go` patch to the working tree and check `git diff HEAD -- mcp/client.go` is Phase 3's hunks only.
    A patch that does not apply stops the step for the owner, with nothing changed. Nothing is staged between (e) and
    (f).

Exit criterion: no blocker, every decided row tested, every plant caught, the gates green; a third pass is a record
failure reported to the owner.

### Phase 2: pre-push certification and release

1. The three-host run once over everything outgoing (U32): `make preflight` on this macOS machine, the Linux machine
   and the native Windows laptop (`run-on-host --need linux --no-wsl --with-git`, `--need windows --with-git`; never
   WSL), and the Linux repeat-race of the new tests (`-count=50`, `GOMAXPROCS=2`, lower if the Linux host cannot finish
   in its cap, stated).
2. The pre-push disclosure guard over the outgoing commits. The owner pushes `main` on a per-turn word; `verify` must be
   green on the pushed commit, macOS jobs included, before a tag.
3. Prerequisite 2 holds (0029, 0030 and 0031 relabelled). The owner tags `v0.3.0` on a per-turn word and pushes it.
   Check the tag peels to the bump commit on `origin` and `go list -m github.com/maccavelli/go-mcp-lib@v0.3.0`
   resolves on `proxy.golang.org`.
4. Tell the coordinator: adopters (mcp-server-duckduckgo `v0.2.1`, the magictools fleet module `v0.2.0`) move in their
   own records (U29), with the consumer notes below; 0029 Phase 3 resumes on the bumped `main` (U25) and releases as
   `v0.3.1`.

Exit criterion: preflight certified on three hosts, `verify` green, the tag on the proxy.

### CHANGELOG lines (U30)

Under `## v0.3.0`, one line each (wording settled in Phase 1, content fixed here):

* go-sdk moves to `v1.9.1`; go-mcp-lib sets no `MCPGODEBUG` value (U1, U15).
* Pairing: go-sdk `>= v1.9.0` needs go-mcp-lib `>= v0.3.0`; `v0.2.1` and older fail every 2026-07-28 `tools/call`,
  `prompts/get` and `resources/read` with go-sdk `v1.9` (U29).
* Code that decodes into go-sdk's `CallToolResult` sees structured-content numbers as `json.Number`; go-mcp-lib's own
  results carry raw JSON and are unchanged (U7).
* Error codes: a request before `initialize` on legacy HTTP is answered `-32600`; handler failures stay `-32603`;
  a stream request without the 2026-07-28 revision before any handshake still ends the connection (U10, U11).
* `Client.Connect` no longer fails when its list-changed `subscriptions/listen` fails; the new
  `ClientOptions.ListenFailed` reports a failed background listen with a `ListenFailure` (U21).
* On a 2026-07-28 stdio or IO session, a call the client cancels with `notifications/cancelled` gets no reply; legacy
  sessions and HTTP still reply (U35).
* A client operation returns a reply that arrived even if its context ended before go-sdk checked it (U36).
* `protocol.Annotations` gains go-sdk's priority methods; `protocol.ResourceContents` keeps empty text on the wire
  (U23).

### Consumer notes (Phase 2, step 4)

* `mcp-server-duckduckgo` (stdio server, go-mcp-lib `v0.2.1`, no direct go-sdk import): taking `v0.3.0` lifts go-sdk to
  `v1.9.1` (U29). A 2026-07-28 client that cancels a call now gets no reply from it (U35); nothing in the server needs
  to change, but a test that expected that reply must change. Handler errors stay `-32603` (U11). `json.Number`
  reaches it only if it decodes into go-sdk types, which it does not import.
* `mcp-server-magictools/fleet` and other go-mcp-lib clients (go-mcp-lib `v0.2.0`): skip `v0.2.1` and take `v0.3.0`.
  A call can now succeed although its context ended after the reply arrived (U36): treat a returned result as done.
  A cancelled 2026-07-28 stream call is not answered by a v1.9 server, so do not wait for a reply after cancelling
  (U35). A failed list-changed listen no longer fails `Connect`; set `ListenFailed` to learn of it (U21). Error codes:
  `-32603` for handler failures, `-32600` for a pre-initialize request on legacy HTTP (U10, U11). `json.Number` only for
  code that decodes go-sdk's `CallToolResult` directly (U7); the magictools root module's direct go-sdk `v1.6.1` use is
  its own migration (F5).

## Verification

| Row | Check | Plant | Phase |
| :--- | :--- | :--- | :--- |
| U1 | `go list -m`; tidy unchanged; diff sizes | `v1.9.0` clone | 1 |
| U2 | `TestPins` | `doc.go` at `v1.8.0` | 1 |
| U3 | `cmd/mcpgen` tests; `mcpgen check` | one literal left | 1 |
| U4 | `make generate-check`; `api.json` diff; name list | chain unrefreshed | 1 |
| U5 | `scripts/test_refresh_generation_pins.py`: `sdk-move`, `sdk-other-require`, `sdk-disposition`, `sdk-missed-site` | U5-A, U5-B, U5-C (missed site), U5-D | 1 |
| U6 | the 30 tests; `TestMiddlewareResultLabelsMultiRoundTrip` | labelling removed | 1 |
| U7 | the rewritten tripwire 1 | flag plant | 1 |
| U8 | `TestPromptMissingRequiredArgument` | own check removed | 1 |
| U9 | `TestClientRejectsParamlessResourceUpdated` (barrier update) | own check removed and flag set | 1 |
| U10 | `ping_params_test.go`: stream leg, legacy-HTTP leg | era check removed (stream); flag plant (HTTP) | 1 |
| U11 | existing `-32603` tests | `ErrInternal` to `0` | 1 |
| U12 | `http_failure_test.go` leg | flag plant | 1 |
| U13 | redirect tests green; `http_client.go` unchanged | — | 1 |
| U21 | `TestListenFailureReported` (memory, command); `TestConnectFailureClosesTransport` (`-32021`); `TestOwnedPublicAPI`; `go doc` diff | no callback call; double call | 1 |
| U31 | the `v0.3.0` tag and proxy check; `go doc` diff against `v0.2.1` | — | 2 |
| U35 | `TestCancelledCallGetsNoReply` (`2026-07-28`, legacy) | wrapper without `DropResponse` | 1 |
| U36 | `TestReplyBeatsEndedContext` | U36-A v1.8.0 order in a scratch go-sdk; U36-B a context check in `rounds` | 1 |
| U15 | `rg --hidden` search empty | scratch `MCPGODEBUG` file | 1 |
| U16, U19, U22, U26 | named tests green | — | 1 |
| U20 | the rewritten tripwire 2 | assertion reverted | 1 |
| U23 | `api.json` diff; `make generate-check` | surface reverted | 1 |
| U24 | `rg GetID` | — | 1 |
| U25 | 0029 PLAN note read back (three inputs) | — | 1 |
| U28 | `git status --porcelain`, `git diff --cached`, `git diff HEAD -- mcp/client.go` at step 17 | — | 1 |
| U27 | `rg -F 'go-sdk v1.8.0'` prints nothing | — | 1 |
| U29, U30 | CHANGELOG entry: every line under "CHANGELOG lines" | — | 1 |
| U32 | gate logs; preflight receipts | all plants | 1, 2 |
| U33 | the 0002 amendment (record pass 1) | — | — |
| U34 | subscription and listen tests | wrong `op.expected` | 1 |

## Rollback

* Before the commit: unstage the bump's paths by name (`git restore --staged <path>`, index only; the working copy is
  kept); Phase 3's work is untouched, and its saved diff (step 17 (a)) is the backstop (U28).
* After the commit, before the push: a revert commit on `main`; then `git diff HEAD -- mcp/client.go` must again show
  Phase 3's hunks only.
* After the push, before the tag: a revert commit on `main` restores `v1.8.0` and its chain.
* After the tag: never move or delete it; ship the next patch with the fix or the revert, and retract the bad version in
  that release's `go.mod` if it is defective. `v0.2.1` stays a safe pin only with go-sdk `v1.8.0` (U29).

## Completion Criteria

* [x] MADR accepted with U5, U13, U21, U31, U35, U36 and the U9/U10 restatement ruled (2026-12-27).
* [ ] This PLAN approved; `do phase 1` given.
* [ ] Phase 0 premises recorded.
* [ ] Phase 1: every decided row tested, every plant caught, gates green, staged; the owner's commit recorded.
* [ ] Phase 2: preflight certified on three hosts; `verify` green; the tag on the proxy; adopters and 0029 told.

## Execution Record

### Record pass 1 (2026-12-27)

Drafted from the owner's ruling of 2026-12-27 and a read-only scratch probe (MADR Facts). No code changed in the
repository. The probe's diagnostic prints and the U6 prototype lived only in the scratch clone. Four rows open (U5,
U13, U21, U31).

### Record pass 2 (2026-12-27)

Applied the owner's rulings of 2026-12-27 (MADR "Owner rulings"): U5 (SDK-pin mode, widened to every SDK version
site), U13 (keep go-mcp-lib's redirect policy; F4), U21 (accept the non-failing `Connect`; add `ListenFailed`), U31
(`v0.3.0`, superseding `v0.2.2`), and the review's three cases: U35 (new row), U36 (new row) and the restatement of
U9 and U10. U3, U25, U27, U28, U29, U30 and U32 amended to follow; F2 struck (taken in by U21). U36: a deterministic
construction was found (a context that ends on its first `Err` after arming, inside a synctest bubble), with the proof
that a standard context cannot do it; no open row. The MADR is `accepted`; this PLAN stays `proposed` until approved.
Read-only source checks only (the v1.8.0 and v1.9.1 module sources and the repository at `e521376`); no code changed.
The 0002 pointer amendment gained a dated note.
