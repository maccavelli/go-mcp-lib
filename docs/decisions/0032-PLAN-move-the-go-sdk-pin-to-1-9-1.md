---
status: in-progress
date: 2026-12-27
associated-madr: "0032-MADR-move-the-go-sdk-pin-to-1-9-1.md"
---

# Implement the move of the go-sdk pin to v1.9.1

Associated MADR: [0032-MADR-move-the-go-sdk-pin-to-1-9-1.md](0032-MADR-move-the-go-sdk-pin-to-1-9-1.md)

## Goal

go-mcp-lib's `main` requires go-sdk `v1.9.1`, every gate passes, and `v0.3.0` (U31) is on the module proxy, by the
fastest safe route: one build phase, one pre-push certification. (Amended 2026-12-27, owner: "include completing P 3-5,
then ship it v0.3.0": `v0.3.0` is tagged after 0029's first-PLAN Phases 3 to 5 complete and carries them; the bump's
push and its three-host run are unchanged.) Every decided row maps to a check, each plant is seen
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
   Met 2026-12-27: the owner's word, quoted, is "Approve, build Phases 0-2 (Recommended)" (the answer to the
   coordinator's prompt "go-mcp-lib 0032 (go-sdk v1.9.1 bump, your top priority) is ready … Approve and build it?").
   It approves this PLAN and orders Phases 0 to 2; each phase runs as its own agent.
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
9. U35: `TestCancelledCallGetsNoReply`, both legs, as the MADR row states. ~~The barrier is a `ping` (id 8).~~
   Amended 2026-12-27 (Phase 0 pass 1 deviation): on the `2026-07-28` leg the barrier is `server/discover` (id 8) with
   the `2026-07-28` `_meta` (`protocolVersion` and `clientCapabilities`), because go-sdk v1.9.1 answers a modern
   `ping` with `-32601`; the legacy leg keeps `ping`.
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
3. Prerequisite 2 holds (0029, 0030 and 0031 relabelled). (Amended 2026-12-27, U31 scope ruling: this step waits until
   0029's first-PLAN Phases 3 to 5 are on `main`.) The owner tags `v0.3.0` on a per-turn word and pushes it.
   Check the tag peels to ~~the bump commit~~ a commit holding the bump and 0029 Phases 3 to 5 on `origin` and `go list -m github.com/maccavelli/go-mcp-lib@v0.3.0`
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
* [x] This PLAN approved; the build ordered (2026-12-27, "Approve, build Phases 0-2 (Recommended)"; Prerequisite 1).
* [x] Phase 0 premises recorded (Phase 0, pass 1, 2026-12-27; one deviation, the U35 barrier).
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

### Phase 0, pass 1 (2026-12-27)

Owner's word, quoted: "Approve, build Phases 0-2 (Recommended)". Read-only against `main` `62ca038` (a fresh scratch
clone) and the go-sdk module sources, `v1.8.0` and `v1.9.1`; the only writes are this PLAN, one dated note in the MADR
and the two `docs/README.md` rows. Result: every premise holds except one, the U35 barrier (deviation below).

**go-mcp-lib at `62ca038`: every cited line re-read, no drift.** Checked, each at its cited lines: `go.mod:7`;
`middleware_bridge.go` `:171-174`, `:204-226`, `:236-269`; `dispatch.go` `:107`, `:168-169`, `:197`, `:288-292`;
`client.go` `:31-45`, `:60`, `:143-162` (the registrations; sending middleware at `:162`), `:235-237`, `:482-507`,
`:526-541`; `capabilities.go:153`, `:165`; `transporthandle/rawresult.go:227`, `:248`; `connect_close_test.go:44`,
`:65-114`; the four generator literals (`sdkmap.go:83`, `audit.go:130`, `generate.go:67`, `profile.go:306`) and the
eight test literals (`sdkmap_test.go:41,67,74,95`, `sdkmap/repair_test.go:110`, `emit_test.go:38`, `artifacts_test.go:40`,
`testenv/sdk_test.go:105`); `tools/versions.json:14`; `schema/sdk-map.json:476-479`; `mcp/doc.go:13`; `doc_test.go:8-12`;
`capture_r2_mapping.py:37,43`; `qualify_r2_inputs.py:28`; `refresh_generation_pins.py:100-104`;
`review_r5_generation.py:80-87`; the error-code tests (`consumer_api_test.go:334`, `diagnostics_sink_test.go:57`,
`conformance_fix_test.go:474-476`); `resources.go:81-84`, `:237-244`; `protocol/owned.go:178`; `tools.go:183`,
`:344-345`; `notifications.go:18-20`; `era.go:292-294`; `http_client.go:54-66`, `:73`; `io.go:18-28`, `:55`;
`stdio.go:38`; `command.go:76`; `sdkbridge/input.go:12-20`; `operations.go:134-138`, `:184`; `repair_test.go:138`;
`fulfillment_test.go:13`; both legacy-peer `go.mod.txt:5` (`v1.6.1`); `subscriptions.go:159-161`, `:295`;
`api_external_test.go:20`; `errors_test.go:37-38`; `fulfillment.go:107-119`, `:172-191`. The `v1.8.0` fact rows that cite
counts (21 URLs and the like) are Phase 1's U5 completeness scan's to count; not re-counted here.

**go-sdk `v1.9.1` (premises, each file and line read in the module source):**

| Premise | Where | Result |
| :--- | :--- | :--- |
| `annotateResultType`; called after receiving middleware | `mcp/protocol.go:43-58`; `mcp/server.go:2329-2338` | holds; `v1.8.0` labelled below middleware (`mcp/mrtr.go:53-61`) |
| background listen, error ignored | `mcp/client.go:351-358` (Connect), `:1417-1430` (Subscribe), `:1434-1450` (`awaitSubscriptionsListen`: `_ = cs.subscriptionsListen`) | holds |
| `Request.GetID` | `mcp/shared.go:709`, `:766-767` | holds |
| redirect default only when `CheckRedirect` is unset | `mcp/streamable.go:2163-2167` | holds |
| exact ID decoding | `internal/jsonrpc2/messages.go:22-46` (`json.Number`, `Int64()` first) | holds |
| response drop | `mcp/transport.go:265-283` (`canceller.Preempt` calls `CancelFromPeer`, `:281`); `:724-734` (`DropResponse`: only `protocolVersion >= 2026-07-28`); `:902-904` (`Write` discards); `internal/jsonrpc2/conn.go:478-493` (drop recorded before `req.cancel`) | holds |
| `call` order | `mcp/transport.go:305-315` (`case err == nil` first); `v1.8.0` `:294-301` (`ctx.Err()` case before any success return) | holds |
| `Await` | `internal/jsonrpc2/conn.go:434-447` (uniform `select` on `ctx.Done()` and `ready`) | holds |
| `handleSend`, sending middleware, `Close` cancel order | `mcp/shared.go:186-195`; `mcp/client.go:1520-1524`, `:591-595` (`listenCancel()` before `conn.Close()`) | holds |
| client notifications handled in order | `mcp/client.go:1107-1111` (only a call is made `Async`) | holds |
| calls handled asynchronously | `mcp/server.go:2294-2296` | holds |
| pre-initialize answer | `mcp/server.go:2277-2289` (`-32600`; `nopreinitinvalidrequest=1` reverts) | holds |
| legacy HTTP `tools/call` with no session reaches it (U10) | `mcp/streamable.go:668-719` (no session ID: a new session, `transport.ServeHTTP`); the transport's pre-check (`:1627-1655`) tests only that the method exists; `ss.handle` (`:2281`) then refuses | holds by reading; Phase 1's leg pins the code |
| U36: only `context.WithValue` wraps the caller's context | `mcp/client.go:1250-1255` (`WithValue` for the tool); go-mcp-lib `mcp/operations.go:184` (`WithValue`), `mcp/notifications.go:36-58` and `operations.go:139-153` (sending middleware pass `ctx` on, no `Err`), `mcp/fulfillment.go:107` (`rounds` checks `ctx.Err()` before each attempt, none after a successful one), `:172-191`; `beginOperation`'s `WithCancel` (`subscriptions.go:157`) is server-side only | holds |
| U36: nothing blocks between the write and `Await` | `Connection.Call` (`conn.go:308-347`): marshal, register, `write`; `write` (`:782-796`) calls `ioConn.Write`, whose only `ctx` uses are `Done` and `Err` before arming (`transport.go:884-894`); `call` runs `Await` at once (`:308`) | holds: the caller parks in `Await`, whose `select` calls `ctx.Done()` and never `Err` |
| U36: `Err` is not called between `Await` returning and the `switch` | `call` (`:305-315`): `err == nil` is the first case; the decode is `json.Unmarshal` into go-sdk's own type (`conn.go:446`) | holds |

**U36's custom context (path `client.go:1253` → `operations.go:184` → `conn.go:434-447`).** The construction is
sound against `v1.9.1`: the first `Err` call after arming is the one in `call`'s `v1.8.0` `switch`, and on `v1.9.1`
no `Err` is reached before the success return. One detail for Phase 1: the context's `Done` channel must be created
inside the synctest bubble, or the parked caller is not durably blocked and `synctest.Wait()` cannot return.

**Cancel and ordering for U35.** `notifications/cancelled` is handled by `canceller.Preempt`, in the reader before any
later message; the modern revision reaches the connection when the call's own `_meta` selects it
(`shared.go:638-694` needs `protocolVersion` and `clientCapabilities`; `server.go:2266-2273` sets the state before
`Async`, `:2294`, and `updateState` pushes it to the connection, `:1820-1828` and `transport.go:687-698`), so the
`2026-07-28` leg needs no `server/discover` before the call, and the drop is armed before the cancel arrives.

**Deviation 1 (2026-12-27), U35's barrier.** Found: a `2026-07-28` `ping` is not answered with a result.
`ServerSession.handle` answers `initialize`, `ping`, `notifications/initialized`, `notifications/roots/list_changed`,
`logging/setLevel`, `resources/subscribe` and `resources/unsubscribe` carrying the modern `_meta` with `-32601` "not
supported in the new protocol" (`mcp/server.go:2246-2254`); and a modern-era `ping` without that `_meta` is refused by
go-mcp-lib's own era guard (`era.go:292-294`) once the connection is modern. A `-32601` is a reply, so ordering would
hold, but it is not the plan's premise ("is a 2026-07-28 ping answered"). `server/discover` with the modern `_meta`
is admitted by the guard (`era.go:292-300`) and answered (`server.go:2255-2264`). Decision, by the PLAN's own
instruction (Phase 0 brief, 0032 U35: "if it is not, `server/discover` is the barrier, recorded as a dated
deviation"): the `2026-07-28` leg's barrier is `server/discover` (id 8); the legacy leg keeps `ping` (a legacy
`ping` is exempt from the pre-initialize check, `server.go:2281-2282`). Phase 1 step 9 is annotated; the MADR gets a
dated note. No row, scope or file list changes.

**0029 Phase 3's holdings (`git status --porcelain` of the live tree).** Modified: `internal/transporthandle/{command,
failure,http_client,http_server,io,stdio,stream}.go`, `mcp/{client,consumer_server_test,dispatch,
message_bound_live_test,middleware,subscriptions,tools}.go`. Untracked: `internal/transporthandle/{replies,
replies_test}.go`, `mcp/{close_bound_test,close_bound_windows_test,pipeline_cancel_test}.go`, and the 0030 and 0031
MADR and PLAN drafts. These match U28's Out list plus `mcp/client.go`. Phase 1 writes none of them except `mcp/client.go`. Overlap check
(`git diff -U0 -- mcp/client.go`, live tree): Phase 3's hunks start at old lines 8 (imports), 291, 353, 364 and 367
(`ClientSession` fields, `Probe`, `Close`); the bump's sites are `ClientOptions` near `:60`, the registration at `:162`
and the comment at `:235-237`. No overlap (U28 holds). Phase 1's step 17 re-checks it at landing.

**Checks.** `check_records` run in the scratch clone after copying the three edited records in, and markdownlint in
the live checkout: exit codes recorded in the hand-back. No code changed; nothing staged by this pass beyond the
staging list in the scratch directory.

Exit criterion met: every premise holds, recorded; one deviation, recorded.

### Phase 1, pass 1 (2026-12-27)

Owner's words, quoted: "Approve, build Phases 0-2 (Recommended)"; "fast track go-sdk 1.9.1"; and the release-scope
ruling "include completing P 3-5, then ship it v0.3.0" (U31 amended in the MADR and in this PLAN's Goal and Phase 2
step 3). Built in a fresh scratch clone at `main` `33a2053`, branch `sdk191-p1`, one commit; the live tree was not
touched (U28).

**Rows built.**

* U1: `go get github.com/modelcontextprotocol/go-sdk@v1.9.1` and `go mod tidy` (both exit 0): `go.mod` 1 line, `go.sum`
  2 lines; nothing else moved.
* U5: `--sdk <version>` in `scripts/refresh_generation_pins.py` (`plan_sdk`, `SDK_PIN_SITES` with 14 sites,
  `SDK_GENERATED_SITES`, the completeness scan, `check_sdk_api`, `check_sdk_published`); four cases in
  `scripts/test_refresh_generation_pins.py` (`SdkRefreshTests`), red against the unchanged refresher
  (`AttributeError: module 'refresh_generation_pins' has no attribute 'SDK_MODULE'`), then green with the existing
  cases (10 tests, `OK`). `sdk-move` also pins the SDK context the generator's audit computed (`708564be…`).
* U2, U3, U4, U23: the mode run `--base 33a2053 --label 0032 --sdk v1.9.1` under the heavy-run queue on this macOS
  machine, exit 0: "identities refreshed; six native-target compile reports passed; published and checked; SDK pin
  sites rewritten and no old-version site remains". The printed `api.json` diff names only `Annotations` (three
  targets: `underlying` gains `hasPriority bool`; four pointer methods and a value `MarshalJSON`) and
  `ResourceContents` (three targets: a pointer `MarshalJSON`); `check_sdk_api` refused anything else, identity fields
  included. Changed: U4's list exactly, plus U3's and U2's files; `git diff --name-only 33a2053 -- 'protocol/*.go'` is
  empty.
* U6: `modernResult` and `asksForInput` in `mcp/middleware_bridge.go`, the two comments; new
  `mcp/result_label_test.go` (`TestMiddlewareResultLabelsMultiRoundTrip`, modern and legacy). After U6 the only
  failing `mcp` test was U21's, as step 5 expects.
* U21: `ClientOptions.ListenFailed` (`mcp/client.go`), `mcp/listen_failure.go` (`ListenFailure`,
  `listenFailureReporter`), the registration after `withoutResponseCache`, the corrected Connect comment;
  `mcp/connect_close_test.go` rewritten (`TestListenFailureReported` memory leg in a synctest bubble and command leg;
  `TestConnectFailureClosesTransport` with `server/discover` refused `-32021`); `TestOwnedPublicAPI` registers
  `ListenFailure`. `go doc -all ./mcp` against `33a2053`: exactly the field and the type.
* U7, U20: the two tripwires rewritten to pin v1.9.1 (`json.Number("9007199254740993")`; absent params accepted).
* U8, U9: new `mcp/sdk_defaults_test.go` (`TestPromptMissingRequiredArgument`, modern and legacy;
  `TestClientRejectsParamlessResourceUpdated`, raw peer with the `test://barrier` barrier).
* U10: `TestRequestBeforeInitialize` in `mcp/ping_params_test.go` (stream leg: no frame, the session ends with the era
  guard's `missing or unsupported request revision`; legacy-HTTP leg: `-32600`).
* U12: `TestHTTPModernCallFailureKeepsSession` in `mcp/http_failure_test.go` (deviation 2).
* U35: new `mcp/cancel_reply_test.go` (`TestCancelledCallGetsNoReply`, both legs; `server/discover` barrier on the
  2026-07-28 leg, `ping` on the legacy leg, per Phase 0 deviation 1).
* U36: new `mcp/late_reply_test.go` (`TestReplyBeatsEndedContext`, `armedContext` with its `Done` channel made in the
  bubble).
* U13: `internal/transporthandle/http_client.go` unchanged. U22, U27: comments in `mcp/operations.go` and
  `mcp/internal/sdkbridge/input.go` re-verified against v1.9.1 (`client.go:1240-1245`; `mrtr.go:43-45`) and rewritten
  before the mode ran, so its completeness scan saw them. U30: the `CHANGELOG.md` entry (deviation 6).
* Searches: `git grep -F 'go-sdk v1.8.0'` outside `docs/` and `CHANGELOG.md` prints only
  `scripts/capture_r2_mapping.py:43` (deviation 5); `rg --hidden 'MCPGODEBUG|GODEBUG'` outside `docs/` prints nothing
  (exit 1); `rg GetID mcp internal` prints only `mcp/subscriptions.go:161-162` (U24, U34).

**Plants, each on a scratch copy, each seen failing (failure line).**

* U5-A `FAIL sdk-other-require accepted`; U5-B `FAIL sdk-disposition accepted`; U5-C `FAIL sdk-missed-site accepted`;
  U5-D `FAIL sdk-move refused: old SDK version outside SDK_PIN_SITES: mcp/doc.go:13`.
* U6 `FAIL modern tools/call unlabelled: … jsonschema validation failed` (and `TestRoundTripToolCall`: `FAIL CallTool:
  mcp: tool call error: request failed`).
* U7 (`structuredcontentfloat64=1`) `FAIL pinned SDK dynamic-number behavior changed; reassess boundary`.
* U8 `FAIL modern prompts/get without its required argument: mcp: tool call error: request failed` and the legacy leg.
* U9 (own check removed and `allowmissingclientparams=1`) `FAIL ResourceUpdated calls = ["<nil params>"
  "test://barrier"]`; with the own check removed and no flag the test passes, which shows go-sdk's check hides it (U9).
* U10 stream `FAIL a request before any handshake was answered: … -32600 …`; U10 HTTP (`nopreinitinvalidrequest=1`)
  `FAIL a legacy HTTP tools/call before initialize: … "code":0 …`.
* U11 `FAIL prompt-plain reached the wire as &{Code:0 …}, want code -32603` (deviation 4).
* U12 (`fatalnewprotocolerrors=1`) `FAIL plain-4xx: the call after a failed modern call: … connection terminated`.
* U15 `FAIL flag named at mcp/zz_flag_plant.go:3`; U20 `FAIL pinned SDK absent-params premise changed`.
* U21 `FAIL ListenFailed called 0 times, want 1`; `FAIL ListenFailed called 2 times, want 1`.
* U34 `FAIL subscription never acknowledged`; `duplicate or mismatched acknowledgment`.
* U35 `FAIL a frame carries cancelled id 7`.
* U36-A (a scratch go-sdk copy by `replace`, v1.8.0's order in `call`) and U36-B: `FAIL CallTool failed on a reply that
  was ready before its context ended: mcp: cancelled: operation cancelled` (go-mcp-lib classifies the context error, so
  the line ends with its own wording, not `context canceled`).
* U1, U2, U3, U4, U23: the gate run's plant section (Gates).

**Deviations (2026-12-27).** None changes a decision; the MADR carries a dated note ("Phase 1 notes").

1. U6's rule: go-sdk labels by `asksForInput` (non-nil `inputRequests` or a `requestState`), not by `NeedsInput()`;
   implemented as go-sdk's rule, with an existing `resultType` kept, so the row's tests hold as written.
2. U12's check: a JSON-RPC error answered with 200 never failed a go-sdk session, so a plant on it cannot fail. The leg
   checks it and a plain-text 4xx, the independent failure go-sdk's flag governs; the flag plant fails the 4xx case.
3. U1's plant: `TestPins` reads literals and passes on a `v1.9.0` clone; `mcpgen check` refuses it.
4. U11's plant: the check that fails is `TestTypedErrorWireCodes`, not the panic test at `consumer_api_test.go:334`.
5. U27's search also excludes U5's allowlist (`scripts/capture_r2_mapping.py`, a historical capture).
6. U30: the entry sits under `## [Unreleased]`, stated to ship as `v0.3.0`, because `v0.3.0` now also carries 0029
   Phases 3 to 5 and has no date; `MCPGODEBUG` is not named in it, so U15's search stays empty.
7. U5's table: `protocol/coverage.json` and `protocol/api.json` are generator output, so the mode does not rewrite them;
   `SDK_GENERATED_SITES` checks their counts (21 and 1) after publication.
8. U25 not done: the 0029 records are being amended, uncommitted, in the live tree by another stream, and step 14 waits
   for that record pass to land. The note for 0029's first PLAN, for the coordinator to add once it lands: "2026-12-27
   (0032 U25): the go-sdk v1.9.1 move lands first. (1) R50's key table is exact at v1.9.1 (an integer above 2^53 keeps
   its value); (2) on a 2026-07-28 stream session a call the client cancels gets no reply (0032 U35), an input to
   'cancel ends the entry'; (3) a reply that arrived is returned even after the caller's context ended (0032 U36,
   go-sdk #1370)."
9. The race runs carry `-timeout` at the repository's own race bounds (`RACE_TIMEOUTS`, `scripts/gate_common.py:29`,
   less the 60 s grace: 1,140 s for the runtime module, 2,340 s for the generator). The first Linux run of
   `go test -race ./mcp/ ./mcp/internal/sdkbridge/` without it stopped at go test's default 10 minutes, with
   `TestOutboundValueBound/http-json` running (2m7s in the parent test), while `mcp/internal/sdkbridge` passed.

**Gates.** The pass's gate host was the native Windows laptop `pick-host` chose (`run-on-host --need any --no-wsl
--with-git`), twice. Run 1 found the host unprepared (go-sdk `v1.9.1` not in its module cache, the pinned revive
absent); run 2 added the repository's own `make setup-network` first. Run 2, exit status per gate:

| Gate | Exit | Note |
| :--- | :--- | :--- |
| `make setup-network` | 0 | |
| `make pre-add-check generate-check gate-selftest check-records markdownlint` | 2 | `test_cicd_contract.py` and `test_cicd_receipt.py` fail: "scaffold invalid: expected one dispatcher recipe through scripts/make_tasks.py; found 3"; no file they read is changed by this pass |
| `go test ./...` (root) | 0 | |
| `go test ./...` (`cmd/mcpgen`) | 1 | `TestRepairA11ActualProduct` "actual product requires the gate-selected pinned linter"; `TestCLIChildBudgetExhaustionIsReported` budget timings; neither file is changed by this pass |
| `python3 scripts/test_refresh_generation_pins.py` | 0 | 10 tests |
| `golangci-lint run ./...`, `GOOS` darwin, linux, windows, both modules | 0 (six runs) | |
| `go mod tidy`; `go.mod` and `go.sum` hashes unchanged | 0 | |
| plants (every row's, U1 to U36-B) | 0 | all caught; U9's own-check-only run passes as U9 predicts |

This macOS machine: `env GOMAXPROCS=2 go test -race -count=50` of the nine new tests through `run-heavy`, `ok` in
131 s, exit 0. The Linux machine: the first race run stopped at the default timeout (deviation 9;
`mcp/internal/sdkbridge` `ok`); the reruns at the repository's bounds, and the `cmd/mcpgen` race run, were cancelled in
the queue when the pass stopped, so no Linux race result for `./mcp` or `cmd/mcpgen` exists yet.

Exit criterion not met: two gates fail on the Windows host, each in files this pass does not change, and whether
they fail at `33a2053` on that host is not shown. Stopped under the two-failures rule; nothing committed.

*Note 2026-12-28 (closes pass 1's open question "fails at `33a2053`?"):* yes, on Windows they fail at `33a2053` too, so
none is caused by this bump. `test_cicd_contract.py` and `test_cicd_receipt.py` fail identically at `33a2053` and
`ce833c0` (CRLF fixtures); `TestRepairA11ActualProduct` and `TestCLIChildBudgetExhaustionIsReported` are invocation
faults of a bare `go test ./...` in `cmd/mcpgen` (no `GO_MCP_LINTER`, go's default 10 minute timeout), not open Windows
failures. The repairs and the harness note are recorded in
[0034-MADR-fix-windows-test-defects-before-v0-3-0.md](0034-MADR-fix-windows-test-defects-before-v0-3-0.md) and
[0034-PLAN-fix-windows-test-defects-before-v0-3-0.md](0034-PLAN-fix-windows-test-defects-before-v0-3-0.md). The
table above is left as written.

### Phase 1, pass 2 (2026-12-28)

The code review of pass 1 (FIX REQUIRED) found the code correct and three test gaps. No production line changed except
U6's labelling (item 3, the coordinator's decision).

* U21 (`mcp/listen_failure.go:34`, `|| ctx.Err() != nil`): new `mcp/listen_failure_test.go`,
  `TestListenFailureNotReportedWhenCancelled`, three synctest legs: a live list-changed listen closed by `Close` makes 0
  `ListenFailed` calls; a live `Subscribe` ended by `Unsubscribe` (and then `Close`) makes 0; a server that refuses the
  `Subscribe` listen makes one call with `Resources == [uri]`, still one after `Close`.
* U6 (`mcp/middleware_bridge.go`, `asksForInput`): a modern `tools/call` case with a non-nil `InputRequests` (an
  `ElicitParams` in url mode, since `ListRootsParams` is deprecated and staticcheck refuses it) and no requestState reads
  `input_required`.
* U6 (`modernResult`): the label is now set unconditionally, as go-sdk's `annotateResultType` does. Dated amendment
  in the MADR ("Phase 1 notes", U6). Two fixtures where keep and relabel differ:
  `{"resultType":"complete","requestState":"s"}` reads `input_required`; `{"resultType":"input_required"}` with no
  state reads `complete`. The case named "labelled complete keeps it" is renamed "labelled complete asks nothing".

**Plants (scratch copies, each seen failing).** `U21-ctx` (`|| ctx.Err() != nil` removed): `FAIL ListenFailed called 1
times for a listen ended by Close, want 0`, and the same for Unsubscribe. `U6-inputrequests` (`ok && false &&`): `FAIL
modern tools/call asks by inputRequests only: ... jsonschema validation failed`. `U6-keep` (the old keep-label rule):
`FAIL modern tools/call labelled complete asks for state relabels: CallToolResult/complete, want
InputRequiredResult/input_required`, and the input_required case. Added to the pass's `plants.py`; the full set ran
(24 CAUGHT; the one MISSED is `U9-own-check-only`, which U9 predicts), and the two U6 plants were rerun after the
fixture's type changed (`SUMMARY missed=none`).

**Gates (2026-12-28).** `go test -race -timeout 1140s ./mcp` on this macOS machine through `run-heavy`: `ok`, 426 s.
`env GOMAXPROCS=2 go test -race -count=50` of `TestListenFailureNotReportedWhenCancelled`,
`TestMiddlewareResultLabelsMultiRoundTrip` and `TestListenFailureReported`: `ok` (76 s on this machine; the two new
tests again after the fixture change, `ok`, 8 s, on a Windows laptop). `make pre-add-check`: the first Windows run
failed `lint.runtime` SA1019 on the deprecated `ListRootsParams` (fixed above); the rerun with `make setup-network`
first passed, exit 0. This machine's queue was held by another long run, so the lint gate ran on the Windows laptops.
