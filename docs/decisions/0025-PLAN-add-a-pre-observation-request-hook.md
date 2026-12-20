---
status: accepted
date: 2026-12-15
associated-madr: "0025-MADR-add-a-pre-observation-request-hook.md"
---

# Implement the pre-observation request hook

Associated MADR: [0025-MADR-add-a-pre-observation-request-hook.md](0025-MADR-add-a-pre-observation-request-hook.md)

## Goal

A server can register `_meta` keys that the library removes before
`Observation` and every other layer, and whose values only the handler reads
(MADR rows H03 to H21), released in `v0.2.0` with 0024 and resolvable through
the public proxy, so that magictools 0044 P5's `hfscmcp` can take the per-call
grant without the adopter's `Observation` slot (0044 A20; owner ruling of
2026-12-15, MADR H01).

The PLAN is written for the owner's rulings of 2026-12-15: H02 option A
("Declarative RedactMeta (Recommended)"), H12 out of scope here with magictools
0044 owning a value-based scrub ("Broker scrubs by value (Recommended)"), and
H26 folded into `v0.2.0` ("Fold into v0.2.0 (Recommended)"), with H34's
fallback.

## Scope

In:

* `mcp/redact_meta.go` (new): `Server.RedactMeta`, `RedactedMeta`, the
  registration checks (H14: the `_meta` key grammar and the reserved-prefix
  rule), the unexported holder type, and the strip helper that takes its copy
  function as a parameter (H03, H07, H10, H14, H18, H19).
* `mcp/server.go`: one unexported field on `Server` for the registered keys
  (`:151-154` neighbourhood; H15).
* `mcp/dispatch.go`: the strip call in `liveReceiving` after `:105-108` and
  before `:109` (H04); the attach in `checkedDispatch` (`:128-147`; H08).
* `mcp/api_external_test.go`: `RedactedMeta` registered (H03, H24), after
  0024's Phase 2 registers `ResourceError` (H26).
* New test files `mcp/redact_meta_test.go` (in-package: H04, H06 to H11, H14
  to H19, H21) and `mcp/redact_meta_wire_test.go` (raw frames and both eras:
  H05, H07's raw-frame cases, H12, H13, H20).
* `tools/test-inventory.json`: the new tests (H28), after 0024's Phases 2 and
  3 add theirs (H26).
* `docs/architecture.md:104-110` and `CHANGELOG.md` (H27); the CHANGELOG item
  goes in the `[0.2.0]` entry 0024's Phase 4 writes (H26).
* This pair, its rows in `docs/README.md`, and their status updates; the
  amendment of the 0024 pair (records only) and its index rows (H26).

Shared files, in landing order (MADR H26): `mcp/api_external_test.go` (0024
Phase 2, then this PLAN's Phase 2); `tools/test-inventory.json` (0024 Phases 2
and 3, then this PLAN's Phase 2); `CHANGELOG.md` (0024 Phase 4, then this
PLAN's Phase 3). Each later edit adds to the earlier one and never rewrites
it.

Out: every other source, test, script, gate, profile or workflow file; the
client side (H22); go-sdk's pre-middleware error text and any change to it
(H12; magictools 0044 owns the value-based scrub); header-borne values (H33);
the PR-4 projection of `_meta` values (H09); any change in mcp-server-magictools
(H32); any other paused go-mcp-lib work (H31); any dependency (H25).

Execution waits on: the MADR `accepted` (H02, H12 and H26 ruled 2026-12-15),
this PLAN approved, the 0024 amendment re-accepted, and the owner's `proceed`,
`execute the plan` or `do phase N`. This PLAN's Phases 1 to 3 start only after
0024's Phase 4 is complete (H26). The agent stages; the owner commits, pushes
and tags.

The owner accepted the MADR and this PLAN on 2026-12-15, verbatim: "Accept all,
commit (Recommended)", given subject to a final delta check after this record
pass. Each phase waits for the owner's `do phase N`.

## Grounding Reference

Re-verify at HEAD before the first edit (Phase 0 step 1); record any drift as
a deviation. All at `9873368`, whose source equals `23c8bca`'s:

* `mcp/middleware.go:16-26` (`serverChain` and its comment, `:19` the trusted
  observation sentence), `:39-59` (`wrap`), `:124-197` (`UseMiddleware`,
  `Observation` `:145-159` with the second-install check `:154-155`,
  `Authorize`, `Admission`), `:199-211` (`chainSnapshot`).
* `mcp/server.go:151-154` (chain fields), `:246-249` (receiving middleware
  installation).
* `mcp/dispatch.go:92-182` (`liveReceiving`: recovery `:97-103`,
  `legacyRequestView` call `:105-108`, snapshot `:109-111`, `guarded`
  `:112-158`, `checkedDispatch` `:128-147`, observation wrap `:159-162`),
  `:21-63` (`legacyRequestView`).
* `mcp/middleware_bridge.go:121-143` (`cloneMiddlewareRequest`), `:353-394`
  (`receivingMiddleware`, `:356`, `:367`), `:396-422`
  (`observationMiddleware`, rejection path `:400-418`), `:50-57`
  (`paramsAbsent`), `:59-63` (`copiedRequestHeaders`).
* `mcp/tools.go:103-128` (tool bridge, `:122-127`, headers `:126`);
  `mcp/request.go:14`, `:28-31`, `:169`.
* `mcp/transport_lifecycle.go:28-31` (`transportFailure`), `:64-68`
  (`ClientSession.operationFailure`).
* `codec/codec.go:72-88` (`ValidateRaw`'s duplicate-name refusal).
* `protocol/owned.go:3686-3693` (`RequestMetaObject`).
* `schema/inputs/2026-07-28/schema.json:2065` (`$defs.MetaObject`: the `_meta`
  key grammar and the reserved-prefix rule).
* `mcp/requeststate.go:347-369` (`:363`); `mcp/diagnostics.go:9-18`,
  `:24-27`, `:41-48`.
* `mcp/api_external_test.go:19-99` (`TestOwnedPublicAPI`, reachability walk
  `:73-98`).
* `docs/architecture.md:104-110`; `CHANGELOG.md` `[Unreleased]`.
* go-sdk `v1.8.0` `mcp/shared.go:765-771` (`Params.GetMeta`, `SetMeta`),
  `:349` (the `%q` of the raw params), `:211-213` (`handleReceive`'s
  `unmarshalParams` call).
* 0024 MADR rows V01, V21, V24, V29 to V31, V34 to V36, V39 to V41, V57; 0024
  PLAN Phases 4 to 8 and its Execution Record.
* magictools at `4544c76`: 0044 MADR section 9 (`:1150`, `:1161-1162` crypto
  review C11, `:1168-1173`), Appendix A.3 (`:2323`), ID format (`:2257`),
  grant lifecycle (`:2398-2399`), rows A1 (`:1979`), A20 (`:1998`), F7
  (`:2063`); 0044 PLAN Phase P0 pass 1 step 3 (`:949-982`) and finding 1
  (`:1086-1093`).

## Prerequisites

* The MADR is `accepted`, with H02, H12 and H26 ruled and recorded as decided
  rows (2026-12-15).
* This PLAN is approved, and the owner has said `proceed`, `execute the plan`
  or `do phase N`.
* The 0024 amendment is re-accepted (2026-12-15), and 0024's Phase 4 is
  complete before this PLAN's Phase 1 starts; this PLAN's Phases 0 to 3
  complete before 0024's Phase 5 starts (H26). *Amended 2026-12-19 (H36):*
  this PLAN's Phase 0 may start once 0024's Phase 3 is committed (`5fe2224`),
  beside 0024's Phase 4; Phase 1 still waits for 0024's Phase 4 to be
  committed.
* Phase 4 here is 0024's Phase 5, and needs both PLANs' Phases 1 to 3 (0024's
  1 to 4) complete. Phase 5 needs the owner's commit of Phase 4, the three
  hosts reachable through `run-heavy` and `run-on-host`, and no other heavy
  run queued on any of them. ~~Phase 6 needs the owner's annotated tag on the
  certified commit.~~ *Amended 2026-12-19 (H35):* Phase 5 needs the owner's
  annotated tag on the certified commit (its step 3), and Phase 6 starts after
  `main` is pushed.

## Implementation Steps

`make preflight` qualifies the exact `HEAD` commit, so the three-host gate
runs after the owner's commit, and the docs are part of that commit (as in
0024).

Every command that decides something writes its output to a scratch log and
its exit status is captured before any filter. Plants run on a scratch clone,
never in the tree, and each is seen failing. Heavy runs follow MADR H28.
`<version>` is `v0.2.0` (H26); under H34's fallback it is `v0.3.0`.

### Phase 0: re-ground and probes (read-only, plus a scratch clone)

1. ~~`git status --porcelain` is empty;~~ `git log --name-only` from `9873368` to
   HEAD lists only records and the files of 0024's PLAN Scope. Read every
   Grounding Reference line at HEAD; record drift as a deviation (drift that
   0024's Phases 1 to 4 caused, where the cited code keeps its meaning, is
   recorded with its new line numbers, and is not a stop). ~~Confirm in 0024's
   PLAN Execution Record that its Phase 4 is complete and its Phase 5 has not
   started; otherwise this PLAN's Phase 1 waits.~~ *Amended 2026-12-19 (H36):*
   this phase runs beside 0024's Phase 4 and writes no file in the tree. It
   reads the committed `HEAD` through a scratch clone (`git clone` of the
   working repository, so uncommitted Phase 4 edits are not in it), and
   `git rev-parse HEAD` is `5fe2224` or a descendant whose log names only
   records and Scope files. The working tree's `git status --porcelain` may
   list only paths 0024's Phase 4 writes (`CHANGELOG.md`, `docs/README.md`,
   doc comments in the files its steps 1 and 3 name, the 0016 and 0019 records
   and 0024's own pair; *added 2026-12-19, text-only fix pass, owner ruling
   "Text-only fix, I re-check (Recommended)": also the 0025 and 0026 pairs and
   the `docs/README.md` rows for them, which are record edits; if they are
   committed before Phase 0 runs, they do not appear at all*); any other path is
   a stop. Confirm in 0024's PLAN
   Execution Record that Phase 3 is complete and committed and that its Phase 5
   has not started. This PLAN's Phase 1 waits for 0024's Phase 4 commit; at its
   start it re-reads the Grounding Reference lines for `CHANGELOG.md` and
   `docs/architecture.md`, which Phase 4 changes and a clone of `5fe2224` does
   not show. The record entry for this phase goes into this PLAN's Execution
   Record only after 0024's Phase 4 is committed.
2. In a scratch clone of HEAD, repeat PR-1 to PR-4 (MADR) and add: PR-2's
   frames on a modern-era raw session (H12, H13), recording the reply as the
   client's error returns it; PR-1's prototype on `prompts/get`,
   `resources/read` and a `notifications/progress` raw frame (H05); over
   `transport.IO`, a frame with the key twice in `_meta` and one with the key
   spelled with an escape (H07); 64 concurrent calls reaching an `Admission`
   barrier together (H16); the grant object of H09 sent with members out of
   order and with whitespace (H09); the Go type of each go-sdk params value
   whose `Params` field is copied by the strip (H16, H18). A result that
   differs from the MADR is a deviation: stop and put it to the owner before
   Phase 1.
3. API baseline (H23): `go doc -all` of `./mcp`, `./protocol`, `./transport`
   and `./codec` in scratch clones of the base tag and of HEAD (the base is
   `v0.1.0` under H26; `v0.2.0` under H34's fallback), each to a scratch file;
   `git diff --no-index` per package, each read in full.
4. `run-heavy --status` and the fleet queues hold no other heavy run
   *(amended 2026-12-19, H36: this phase starts no heavy run: step 2's tests
   are single-package `go test ./mcp` on the session host (H28), and step 3
   reads `go doc`; the status is read and recorded only, because 0024's
   Phase 4 may hold a `run-heavy` slot)*.

Exit criterion: no blocker; drift, probe results and the API baseline
recorded *(amended 2026-12-19: and `git status --porcelain` lists no path this
phase wrote)*.

### Phase 1: red-first tests

1. Write `mcp/redact_meta_test.go` and `mcp/redact_meta_wire_test.go` with
   every test of the row-to-check map. Every failure line starts `FAIL` and
   names its case; a test goes on to its next case after a failure. The
   names do not exist yet, so the red run is observed in a scratch clone that
   adds stubs: `RedactMeta` returns nil and registers nothing, `RedactedMeta`
   returns `(nil, false)`, and the strip helper forwards the request. In the
   tree the files land with Phase 2's code.
2. Run them in that clone (`./mcp` only, session host). Expected red:
   H03 (`TestOwnedPublicAPI` once registered), H04, H05, H07 (the escaped-key
   case included; the duplicate-key case is green, refused by the transport
   today), H08 to H10, H14 (every rejected case) to H18, H20. Expected green,
   recorded as characterizations: H06, H11 (no value is quoted today, PR-2),
   H12 and H13 (go-sdk's refusal and the unchanged reply), H19 (the stub
   forwards the same value), H21. Any other result is recorded with its
   reason; production code is not broken to make a red.

Exit criterion: every decided row has a test; every red is the red the row
expects.

### Phase 2: implement, plants, repeat race

1. `mcp/redact_meta.go`, the `Server` field, and the two `mcp/dispatch.go`
   changes, as the Scope names. `RedactedMeta` registered in
   `TestOwnedPublicAPI`, beside 0024's `ResourceError`.
2. `go test -count=1 ./mcp` on the session host, exit 0; the Phase 1 tests
   all green.
3. Plants, each in its own scratch clone of the Phase 2 tree, each run with
   the test that must catch it, each seen failing with a `FAIL` line:
   * P1: the strip call moved inside `guarded`, after the observation wrap:
     `TestRedactMetaRunsBeforeEveryLayer` fails on observation.
   * P2: observation receives the stripped request while `guarded` receives
     the original: `TestRedactedKeyNeverInLayers` fails on `Authorize`.
   * P3: the attach in `checkedDispatch` removed: `TestRedactedMetaReachesHandler`
     fails, the handler has no grant.
   * P4: the holder stores `fmt.Sprint` of the go-sdk value instead of the
     projection: `TestRedactedMetaMatchesUnredactedProjection` fails on the
     grant-object, object and number cases.
   * P5: the holder is a `string`: `TestRedactedMetaNotPrinted` fails.
   * P6: the reserved-prefix check removed: `TestRedactMetaRegistration` fails
     on `io.modelcontextprotocol/x` and `dev.mcp/x`.
   * P7: the holder kept on the `Server` instead of per message:
     `TestRedactMetaConcurrentRequests` fails on every run, because the
     `Admission` barrier holds all 64 requests until every one has been
     stripped, so the handlers read the last grant stored.
   * P8: the strip deletes from the received request's map in place:
     `TestRedactMetaReceivedRequestUnchanged` fails.
   * P9: on a copy failure the request is forwarded unchanged:
     `TestStripMetaFailsClosed` fails.
   * P10: on a copy failure, `Observation` is handed the source request's
     view instead of `RequestContext[p.JSONValue]{}`:
     `TestStripMetaFailsClosed` fails on observation's request.
   * P11: an exported type `MetaHook` (option B's) added to `mcp`:
     `TestOwnedPublicAPI` fails with `FAIL unreviewed public declaration:
     MetaHook` (H02).
   * P12: `ClientSession.operationFailure` (`mcp/transport_lifecycle.go:64-68`)
     returns a fixed error in place of a non-nil one:
     `TestRedactMetaSDKPreDecode` fails on case `reply-unchanged` (H12).
   * P13: the reserved-prefix check matches only the literal
     `io.modelcontextprotocol/`: `TestRedactMetaRegistration` fails on
     `dev.mcp/x` and `com.mcp.tools/x` (H14).
   * P14: the key-grammar check removed: `TestRedactMetaRegistration` fails on
     `bad key`, `-x` and `com./x` (H14).
   * P15: the strip runs on `tools/call` only: `TestRedactMetaEveryMethod`
     fails on `prompts/get` (H05).
   * P16: in a scratch copy of the candidate's `go doc -all` output for `mcp`,
     `RedactedMeta` deleted: the Phase 4 step 2 comparison, which expects four
     added names, reports `RedactedMeta` missing (H23, H26). Run with Phase 4.
   * P17: with nothing registered, the strip helper returns a copy of the
     request: `TestRedactMetaUnusedUnchanged` fails on identity (H19).
4. Repeat race (H28): every new test that starts goroutines
   (`TestRedactMetaRegistration` included; `TestStripMetaFailsClosed`
   excluded), `-race -count=50` with `GOMAXPROCS=2`, on this macOS machine
   through `run-heavy` and on the Linux machine through `run-on-host`, one at
   a time. Exit 0 each.

Exit criterion: `go test ./mcp` green; P1 to P15 and P17 caught (P16 in Phase
4); both repeat-race runs exit 0.

### Phase 3: docs, comments and CHANGELOG

1. Godoc of `RedactMeta` and `RedactedMeta` stating H04, H07, H08, H09's
   projection, H10 and H14. Read back in full.
2. `docs/architecture.md:104-110`: one sentence that registered `_meta` keys
   are removed before trusted observation and reach only handlers. Read back.
3. `CHANGELOG.md`: an Added item naming both, in the `[0.2.0]` entry that
   0024's Phase 4 wrote (H26), beside its other Added items. Read back.
4. Update this pair's statuses and their `docs/README.md` rows.
5. Report to the coordinator, without editing magictools: the MADR's facts
   for 0044 (More Information: the projection of the grant object, H12's
   value-based scrub, H33) and the PR-2 aside.

Exit criterion: the comments, the architecture sentence and the CHANGELOG
item read back and state the rows above.

### Phase 4: local gates and staging for the owner's commit

This phase is 0024's Phase 5 for the joint candidate (H26), run once.

1. On this macOS machine through `run-heavy`, one at a time: `make
   pre-add-check`, `make coverage-check`, `make inventory-check`, `make
   generate-check`, `make docs-check`; then `make check-records` and `make
   markdownlint`. Exit 0 each.
2. `git diff --name-only 23c8bca` names only files in the union of this
   PLAN's Scope and 0024's PLAN Scope (H31, 0024 V35); both modules' `go.mod`
   and `go.sum` unchanged (H25); the `go doc` comparison repeated at the
   candidate against 0024's Phase 0 HEAD output: no removed or changed
   declaration, and the added names are exactly `mcp.ResourceError`,
   `transport.StdioWithLimits`, `Server.RedactMeta` and `RedactedMeta` (H23).
   Plant P16 runs here.
3. Stage by path. The owner commits (`git commit --no-edit`).

Exit criterion: all gates exit 0; the staged set lies within both Scope lists;
P16 caught.

### Phase 5: three-host preflight, vuln-evidence and verify-receipt; the `main` push

This phase is 0024's Phase 6 (H26).

1. At the owner's commit C, from this macOS machine and unwrapped, `make
   preflight` once (it queues its legs: this macOS machine through
   `run-heavy`, the Linux machine and the Windows laptop in native Windows
   through `run-on-host`). Nothing runs on WSL. Exit 0, exactly three legs, no
   log line naming `wsl` or `--distro`.
2. `make vuln-evidence` through `run-heavy`, exit 0.
3. ~~Write the line `refs/heads/main <C> refs/heads/main <origin/main SHA>` to a
   scratch file with the file tool; `make verify-receipt` with that file on
   stdin, exit 0 and `accept refs/heads/main <C>`.~~ *Amended 2026-12-19 (H35;
   0024 V40, V41, V59, V60):* as 0024's Phase 6 step 3: `HEAD` equals C; the
   CHANGELOG date check (0024 V41, plant P21); the owner's annotated tag on C
   on an explicit ask; then one file with both the `main` line and the tag
   line, `make verify-receipt` with it on stdin, exit 0 and an `accept` line
   for each (one run, because the evidence is single use). Plants are 0024's
   P20, P21 and P53.
4. The global pre-push disclosure guard over the outgoing commits (H30), fed
   its ref line from a file *(amended 2026-12-19: once per line)*.
5. ~~The owner pushes `main` on an explicit ask, within the hour of steps 1 and
   2; past the hour, steps 1 to 3 repeat. The `verify` run of C is green; a
   red run or a red preflight is a fix commit, then Phases 4 and 5 again.~~
   *Amended 2026-12-19 (H35):* as 0024's Phase 6 step 5: the owner pushes `main`
   on an explicit ask inside the hour of steps 1 and 2; past the hour, steps 1
   to 4 repeat; a rejected push or any change of C voids the run (the owner
   deletes the unpushed local tag on an explicit ask, then Phases 4 and 5 run
   again); a red preflight or red `verify` is a fix commit, then Phases 4 and 5
   again.

Exit criterion: certified three-leg receipt; ~~`verify-receipt` accepted C;
green `verify` run on C~~ *(amended 2026-12-19)* `verify-receipt` accepted the
`main` line and the tag line of C in one run, and `main` pushed inside the
hour.

### Phase 6: the tag push and its check

This phase is 0024's Phase 7 (H26). *Amended 2026-12-19 (H35):* it no longer
gates; Phase 5 certified the tag. Steps 1 to 4 are struck and replaced.

1. ~~The CHANGELOG's version heading date equals `git show -s --format=%cs <C>`.~~
   Moved to Phase 5 step 3.
2. ~~The owner runs `git tag -a <version> <C>` on an explicit ask; `HEAD` stays
   at C.~~ Moved to Phase 5 step 3.
3. ~~`make preflight` again at C, checked as Phase 5 step 1; `make
   vuln-evidence` again; `make verify-receipt` fed, from a file, the line
   `refs/tags/<version> <tag object SHA> refs/tags/<version> 0000000000000000000000000000000000000000`,
   exit 0 and `accept refs/tags/<version> <C>`; the disclosure guard.~~ Dropped:
   Phase 5's one run certifies the tag.
4. ~~The owner runs `git push origin <version>` on an explicit ask, within the
   hour.~~ *Amended:* as 0024's Phase 7 step 4: `git ls-remote origin
   refs/heads/main` prints C (0024 V59, plant P54); the tag push waits as
   0024's ~~open~~ row V58 ~~will rule~~ *rules (2026-12-19, verbatim: "Tag
   waits for green verify (Recommended)"): for a green `verify` run of C, read
   as 0024's Phase 7 step 4 (ii), plant P55; a red run is 0024 V41; a run
   neither green nor red is 0024 V63 (~~open; until ruled it stops for the
   owner~~ *ruled 2026-12-19, verbatim: "One rerun if outside tests
   (Recommended)": one `gh run rerun --failed` only when no `Pre-add check`,
   `Coverage check`, `Race` or `Conformance` step failed, read as 0024's Phase 7
   step 4 (ii); plants P56 and P57; a test-step failure or a second non-green run
   is red*)*; the clock reads inside the hour of Phase 5 steps 1 and 2, or those
   steps run again (*once; a second lapse stops for the owner*) and
   `verify-receipt` is fed the tag line alone (0024 V61); then the owner runs
   `git push origin <version>` on an explicit ask. ~~Not executable until V58
   is ruled.~~
5. `git ls-remote --tags origin refs/tags/<version> 'refs/tags/<version>^{}'`
   prints two lines, and the `^{}` SHA equals C.

Exit criterion: the annotated tag is on origin, peeled to the certified
commit.

### Phase 7: proxy check

Steps 1 and 3 are 0024's Phase 8; step 2 is added to it (H26).

1. In an empty scratch module, with 0024 V34's environment: `go list -m
   github.com/maccavelli/go-mcp-lib@<version>` prints exactly that module and
   version; `go list -m -retracted -json` of it has no `Retracted` field;
   `@latest` names `<version>` (one 300-second bounded wait and one more read
   if stale).
2. In that module, a program calling `(*mcp.Server).RedactMeta` and
   `mcp.RedactedMeta` builds against `<version>`.
3. Report to the coordinator that 0044 P5's prerequisite for this record is
   met, with the tag and peeled SHAs.

Exit criterion: the reads hold and the program builds.

### Row-to-check map

| Row | Check | Phase |
| :--- | :--- | :--- |
| H01 | the MADR's acceptance; H26's release | 6, 7 |
| H02 | the owner's ruling (2026-12-15); `TestOwnedPublicAPI`; the `go doc` comparison; P11 | 0, 2, 4 |
| H03 | `TestOwnedPublicAPI`; the `go doc` comparison; Phase 7 step 2 | 0, 2, 4, 7 |
| H04 | `TestRedactMetaRunsBeforeEveryLayer`; P1; repeat race | 1, 2 |
| H05 | `TestRedactMetaEveryMethod`; P15; Phase 0 probe | 0, 1, 2 |
| H06 | `TestRedactMetaEveryMethod` cases `key-absent`, `meta-absent`, `params-absent` | 1, 2 |
| H07 | `TestRedactedKeyNeverInLayers` (raw-frame cases `duplicate-key`, `escaped-key`); P2; Phase 0 probe; repeat race | 0, 1, 2 |
| H08 | `TestRedactedMetaReachesHandler`; P3; repeat race | 1, 2 |
| H09 | `TestRedactedMetaMatchesUnredactedProjection` (the grant-object vector first); P4; Phase 0 probe | 0, 1, 2 |
| H10 | `TestRedactedMetaNotPrinted`; P5 | 1, 2 |
| H11 | `TestRedactMetaRejectionPaths` | 1, 2 |
| H12 | the owner's ruling (2026-12-15); `TestRedactMetaSDKPreDecode` cases `reply-quotes-params`, `reply-unchanged`; P12; Phase 0 modern-era probe | 0, 1, 2 |
| H13 | `TestRedactMetaSDKPreDecode`; Phase 0 modern-era probe | 0, 1, 2 |
| H14, H15 | `TestRedactMetaRegistration` (every input case; `after-connect`); P6, P13, P14; repeat race | 1, 2 |
| H16, H17 | `TestRedactMetaConcurrentRequests` (the `Admission` barrier), `TestRedactMetaReceivedRequestUnchanged`; P7, P8; Phase 0 barrier probe; repeat race | 0, 1, 2 |
| H18 | `TestStripMetaFailsClosed` (observation gets `RequestContext[p.JSONValue]{}`; no canary in `%+v`); P9, P10 | 1, 2 |
| H19 | `TestRedactMetaUnusedUnchanged` (identity); `go test ./mcp`; P17 | 1, 2 |
| H20 | `TestRedactMetaBothEras`; repeat race | 1, 2 |
| H21 | `TestRedactMetaRequestStateUnaffected` | 1, 2 |
| H22, H32, H33 | out of scope; no check | none |
| H23 | Phase 0 step 3 and Phase 4 step 2 (four added names); P16 | 0, 4 |
| H24 | `TestOwnedPublicAPI`'s reachability walk | 2 |
| H25 | `go.mod` and `go.sum` diff empty | 4 |
| H26 | the owner's ruling (2026-12-15); the landing order checked in Phase 0 step 1; Phase 4 step 2's four-name comparison; P16 | 0, 4 |
| H27 | read back; `make docs-check`, `make markdownlint` | 3, 4 |
| H28 | run logs; `make inventory-check`, `make coverage-check` | 2, 4 |
| H29 | Phases 5 to 7 | 5, 6, 7 |
| H30 | disclosure guard | 5, 6 |
| H31 | `git diff --name-only 23c8bca` against both Scope lists | 4 |
| H34 | if invoked: 0024 Phase 5 step 2 lists two names; `git diff --name-only` within 0024's Scope; Phase 0 step 3 and Phase 4 against `v0.2.0` | 0, 4 |
| H35 | one `verify-receipt` run over the `main` line and the tag line; 0024's P20, P21, P53, P54; 0024 rows V58 ~~(open)~~ (*ruled 2026-12-19: green `verify` of C before the tag push; P55*) to V61; 0024 V63 (~~open~~ *ruled 2026-12-19; P56, P57*) | 5, 6 |
| H36 | Phase 0 step 1 as amended; `git status --porcelain` after Phase 0 lists no path it wrote | 0 |

## Verification

* Phase 2: `go test -count=1 ./mcp` exit 0; P1 to P15 and P17 each caught; the
  two repeat-race runs exit 0.
* Phase 4: `make pre-add-check`, `make coverage-check`, `make
  inventory-check`, `make generate-check`, `make docs-check`, `make
  check-records`, `make markdownlint` exit 0; the four-name comparison; P16
  caught.
* Phase 5: `make preflight` exit 0 with three legs; `make vuln-evidence` and
  `make verify-receipt` exit 0; `verify` green on C *(amended 2026-12-19:
  `verify-receipt` exit 0 over the `main` line and the tag line in one run;
  `verify` per 0024 row V58)* *(amended 2026-12-19, V58 ruled: `verify` green
  on C before the tag push)*.
* Phases 6 and 7: ~~the second gate~~ *(amended 2026-12-19: the `main`-at-C read
  and the clock check)*, the `ls-remote` read and the proxy reads.

## Rollback

* Before the `main` push: the owner does not push; the commit is reverted by
  the owner if it must leave `main`.
* After the `main` push, before the tag: a revert commit on `main`; no tag.
  This also holds 0024's tag until the joint candidate is certified again, or
  until the owner invokes H34's fallback.
* After the tag push: the tag is never moved or deleted. A defect is fixed in
  a patch release under an amendment of this pair; if the release must not
  be used, the next release's `go.mod` retracts it with the reason.
* H34's fallback: if this record's build stops and the owner invokes it, any
  0025 commit on `main` is reverted by the owner with a revert commit before
  0024's Phase 5; 0024 tags `v0.2.0` with its two names; this PLAN resumes for
  `v0.3.0`.

## Completion Criteria

* [x] The MADR `accepted`, with H02, H12 and H26 ruled (2026-12-15).
* [ ] Every decided row checked, or recorded out of scope with its reason.
* [ ] P1 to P17 seen failing on scratch copies.
* [ ] The repeat-race runs passed on this macOS machine and the Linux machine.
* [ ] `make preflight` certified the joint candidate on three hosts; `verify`
  green.
* [ ] The annotated tag on origin, peeled to the certified commit, ~~after the
  second gate~~ *(amended 2026-12-19, H35: after the one certification, with
  0024 row V58 ruled)* *(V58 ruled 2026-12-19: and after a green `verify` run
  of C)*.
* [ ] The proxy resolves the tag, `@latest` names it, and Phase 7's program
  builds.
* [ ] The findings reported to the coordinator.
* [ ] This PLAN's status `complete`.

## Execution Record

Not started. No phase has run.

Record pass 1, 2026-12-15, at `9873368` (`main`, clean), records only, nothing
staged. Read-only: file reads, `git log`, `git grep`, and `python3
scripts/check_records.py --next` (`0025`). magictools read at `4544c76` (its
working tree had uncommitted record edits from another stream; the citations
are to the commit). Probes PR-1 to PR-4 ran as one throwaway in-package test
file in a scratch clone of `9873368` (`<scratch>/gml-hook/clone`, session
host, `./mcp` only): `env GOWORK=off CGO_ENABLED=0 go test -count=1 -v -run
'TestProbe' ./mcp`, exit 0 on each of three runs; results in the MADR. The
tree's code was not touched.

Record pass 2, 2026-12-15, at `9873368`, records only, nothing staged. The
owner's rulings of 2026-12-15 were written in as decided rows: H02
("Declarative RedactMeta (Recommended)"), H12 ("Broker scrubs by value
(Recommended)") and H26 ("Fold into v0.2.0 (Recommended)", with the fallback
row H34). The record review's fixes were written into H05, H07, H09, H14, H16,
H18, H19 and H28, and H33 was added; the H12 claims that 0044's key-based
redaction covers go-sdk's reply, and (b)'s "context reaches every layer" cost
under H02, were struck through and corrected, dated. Plants P10 to P17 were
added. The 0024 pair was amended under H26 (its row V57). The owner's
acceptance, verbatim: "Accept all, commit (Recommended)", 2026-12-15, given
subject to a final delta check after this pass; the MADR and this PLAN are
`accepted`, and each phase waits for the owner's `do phase N`. Source reads
for the new facts were at `9873368` and in go-sdk `v1.8.0`'s module cache;
magictools facts were read from a scratch copy of 0044 at `4544c76`. A scratch
checker compared both pairs' state tables with their maps (results and checks
in the hand-back to the coordinator).

### Deviation (2026-12-19), ruled: one certification, and Phase 0 beside 0024's Phase 4

Mirror of 0024 PLAN's deviation D10 (see that file's Execution Record); the
evidence is there. The owner, 2026-12-19, verbatim: "do this, yes", to "Should I
amend 0024 and 0025 so one three-host preflight certifies both the main push
and the v0.2.0 tag (dropping P7's re-run), and let 0024 P4 and 0025 P0 run side
by side?"

Done (records only): Prerequisites; Phase 0 steps 1 and 4 and its exit
criterion (Phase 0 may start once 0024's Phase 3 is committed, writes no tree
file, and its record entry waits for 0024's Phase 4 commit; Phase 1 still
waits for it); Phase 5 steps 3 to 5 and its exit criterion; Phase 6 steps 1 to
4 struck (step 4 reworded); the row-to-check map (H35, H36); Verification and
the Completion Criteria. Shared files between 0024's Phase 4 and this Phase 0:
none (Phase 0 writes nothing; Phase 4 writes `CHANGELOG.md`, `docs/README.md`,
source doc comments, the 0016 and 0019 records and 0024's pair). Not done: 0024
row V58 (the tag push and the `verify` run of C) is open, so Phase 6 step 4 is
not executable until the owner rules.

Ruled, 2026-12-19 (records only): the owner ruled 0024's V58, verbatim: "Tag
waits for green verify (Recommended)". Phase 6 step 4, the row-to-check map
(H35), Verification and the Completion Criteria are annotated to mirror 0024;
the MADR's H35 and its amendment note likewise. 0024's new open row V63 (a
`verify` run neither green nor red) is followed here, not restated.

Ruled, 2026-12-19, V63 (records only): the owner ruled 0024's V63, verbatim:
"One rerun if outside tests (Recommended)". Phase 6 step 4 and the row-to-check
map (H35) are annotated to mirror 0024; the MADR's H35 and its notes likewise.
No row of this pair is open.
