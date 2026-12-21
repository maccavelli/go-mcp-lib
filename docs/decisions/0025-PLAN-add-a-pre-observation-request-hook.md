---
status: implemented
date: 2026-12-21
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
* *Amended 2026-12-20 (owner ruling, verbatim: "Move the pin to npm 12.2.3"):*
  Phase 4 (0024's Phase 5) also starts only after the npm pin move of
  [0027-PLAN-move-the-npm-pin-to-12-2-3.md](0027-PLAN-move-the-npm-pin-to-12-2-3.md)
  is committed on `main` as its own commit, with its PLAN's exit criterion met,
  and after 0027's open row N13 (how the scope check of Phase 4 step 2 treats
  that commit's paths) is ruled. 0024's PLAN carries the same prerequisite.
  *Amended 2026-12-20: N13 is ruled, verbatim "Skip the pin commit by SHA
  (Recommended)" (Phase 4 step 2, H31).*
* *Added 2026-12-20 (owner ruling on 0019, verbatim: "Fix in v0.2.0 via a 0019
  phase (Recommended)"):* Phase 1 also waits for the Phase 6 commit of
  [0019-PLAN-accept-a-legacy-ping-that-carries-no-params.md](0019-PLAN-accept-a-legacy-ping-that-carries-no-params.md):
  H06's `params-absent` case sends a legacy `ping` without params through
  installed layers, which `93a5d1f` refuses (Phase 0's corrected N1). ~~Phase 4
  also waits for 0019's open row L13 to be ruled.~~ *(Amended 2026-12-20: L13
  is ruled, verbatim "Skip it by SHA, like the pin commit (Recommended)"; Phase
  4 step 2 skips 0019's Phase 6 commit by SHA.)* The full phase order for
  `v0.2.0` is in 0024's PLAN Prerequisites: 0024 Phase 4, 0019 Phase 6, this
  PLAN's Phases 1 to 3, the 0027 pin commit, then the joint Phase 4 (0024's
  Phase 5) and Phases 5 to 7.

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
   Record only after 0024's Phase 4 is committed. *(Note, 2026-12-20: overtaken
   by the owner's "Switch to v0.2.0 (Recommended)", which drives the records
   side by side; the entry was recorded on 2026-12-20, before that commit, in a
   records-only pass. See the dated note in the Execution Record.)*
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
   reason; production code is not broken to make a red. *Amended 2026-12-20
   (H06, H12, H13 as ruled):* H13's three cases are green characterizations
   (`meta-string-legacy` answered `-32602`; `meta-string-modern` ends the
   session with no reply; `name-number` answered `-32602` in both eras);
   H12's `reply-unchanged` is checked on the error chain; H06's
   `params-absent` and `params-absent-null` cases are green only because
   0019's Phase 6 is on `main` (a red there means that prerequisite is
   missing: stop); H06's in-package typed-nil case is red against the stub
   only if the stub reads `_meta`, and is otherwise green.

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
   * P18 (*added 2026-12-20, H06*): the `paramsAbsent` test removed from the
     strip, so it calls `GetMeta()` on a typed-nil params value:
     `TestRedactMetaEveryMethod`'s in-package typed-nil case fails (the panic
     is recovered and reported as a `FAIL` line naming the case).
4. Repeat race (H28): every new test that starts goroutines
   (`TestRedactMetaRegistration` included; `TestStripMetaFailsClosed`
   excluded), `-race -count=50` with `GOMAXPROCS=2`, on this macOS machine
   through `run-heavy` and on the Linux machine through `run-on-host`, one at
   a time. Exit 0 each.

*Deviation, 2026-12-20 (coordinator `fleet/rulings.md`, "Full host runs before pushes, not before every phase
commit"; owner: "not every single commit requires that, use that sparingly before pushes"):* step 4's Linux leg moves
to Phase 5's pre-push preflight, where it runs once with the other Linux runs; the macOS leg ran in Phase 2 (pass 1:
exit 0, no DATA RACE). Phase 2 exits on the macOS leg; Phase 5's exit adds the Linux leg.

Exit criterion: `go test ./mcp` green; P1 to P15, P17 and (*added 2026-12-20*)
P18 caught (P16 in Phase 4); both repeat-race runs exit 0 (*2026-12-20: the Linux run in Phase 5, above*).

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
   PLAN's Scope and 0024's PLAN Scope (H31, 0024 V35) *(amended 2026-12-20,
   0027 N13, verbatim "Skip the pin commit by SHA (Recommended)": checked as
   0024's Phase 5 step 2 now reads, over the ranges on either side of the 0027
   pin commit, with that commit's own list equal to 0027's; plant 0024 P59;
   ~~0019's Phase 6 commit as 0019's row L13 rules~~ *amended 2026-12-20, 0019
   L13 ruled, verbatim "Skip it by SHA, like the pin commit (Recommended)":*
   with Q 0019's Phase 6 commit (*Q is `4effb5c`, committed 2026-12-20*) and P the 0027 pin commit (*P is `cd63491`, committed 2026-12-20*), the three ranges `23c8bca Q^`, `Q P^` and `P
   <candidate>` each within the union, `git diff --name-only Q^ Q` equal to
   0019 Phase 6's list, `Q` an ancestor of `P`; plant 0024 P60)*; *Amended 2026-12-21, recorded after the tag push (owner ruling, verbatim: "Skip F; record after tag push (Recommended)"):* the red-CI fix commit F (`bc047aa`, "fix(setup-ci-npm): install pinned npm into the resolved npm's prefix") is skipped by SHA like P and Q; the ranges become `23c8bca Q^`, `Q P^`, `P F^` and `F <candidate>` (empty when the candidate is F, as it was); `git diff --name-only F^ F` equals F's 7-file list (`scripts/gate_common.py`, `scripts/make_tasks.py`, `scripts/test_make_tasks.py`, and the 0027 and 0025 MADR and PLAN). It was recorded after the push so the certified candidate stayed F. Both modules' `go.mod`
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
| H06 | `TestRedactMetaEveryMethod` cases `key-absent`, `meta-absent`, `params-absent` (*added 2026-12-20:* `params-absent-null`, the in-package typed-nil case; P18; green only with 0019's Phase 6 on `main`) | 1, 2 |
| H07 | `TestRedactedKeyNeverInLayers` (raw-frame cases `duplicate-key`, `escaped-key`); P2; Phase 0 probe; repeat race | 0, 1, 2 |
| H08 | `TestRedactedMetaReachesHandler`; P3; repeat race | 1, 2 |
| H09 | `TestRedactedMetaMatchesUnredactedProjection` (the grant-object vector first); P4; Phase 0 probe | 0, 1, 2 |
| H10 | `TestRedactedMetaNotPrinted`; P5 | 1, 2 |
| H11 | `TestRedactMetaRejectionPaths` | 1, 2 |
| H12 | the owner's ruling (2026-12-15); `TestRedactMetaSDKPreDecode` cases `reply-quotes-params`, `reply-unchanged` (*amended 2026-12-20, D2:* asserted on the unwrapped chain); P12; Phase 0 modern-era probe | 0, 1, 2 |
| H13 | `TestRedactMetaSDKPreDecode` (*amended 2026-12-20, owner ruling "Split H13 into two eras (Recommended)":* cases `meta-string-legacy`, `meta-string-modern`, `name-number` in both eras); Phase 0 modern-era probe | 0, 1, 2 |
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
| H31 | `git diff --name-only 23c8bca` against both Scope lists (*amended 2026-12-20, 0027 N13:* the ranges either side of the pin commit, its own list equal to 0027's; 0024 P59; ~~0019's Phase 6 commit per 0019 L13~~ *amended 2026-12-20, 0019 L13 ruled:* the three ranges around Q and P, Q's own list equal to 0019 Phase 6's; 0024 P60) | 4 |
| H34 | if invoked: 0024 Phase 5 step 2 lists two names; `git diff --name-only` within 0024's Scope; Phase 0 step 3 and Phase 4 against `v0.2.0` | 0, 4 |
| H35 | one `verify-receipt` run over the `main` line and the tag line; 0024's P20, P21, P53, P54; 0024 rows V58 ~~(open)~~ (*ruled 2026-12-19: green `verify` of C before the tag push; P55*) to V61; 0024 V63 (~~open~~ *ruled 2026-12-19; P56, P57*) | 5, 6 |
| H36 | Phase 0 step 1 as amended; `git status --porcelain` after Phase 0 lists no path it wrote | 0 |

## Verification

* Phase 2: `go test -count=1 ./mcp` exit 0; P1 to P15, P17 and P18 each caught; the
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
* [x] Every decided row checked, or recorded out of scope with its reason.
* [x] ~~P1 to P17~~ P1 to P18 (*amended 2026-12-20: P18, H06*) seen failing on scratch copies.
* [x] The repeat-race runs passed on this macOS machine and the Linux machine.
* [x] `make preflight` certified the joint candidate on three hosts; `verify`
  green.
* [x] The annotated tag on origin, peeled to the certified commit, ~~after the
  second gate~~ *(amended 2026-12-19, H35: after the one certification, with
  0024 row V58 ruled)* *(V58 ruled 2026-12-19: and after a green `verify` run
  of C)*.
* [x] The proxy resolves the tag, `@latest` names it, and Phase 7's program
  builds.
* [x] The findings reported to the coordinator.
* [x] This PLAN's status `complete`.

## Execution Record

~~Not started. No phase has run.~~ Phase 0 pass 1 ran on 2026-12-20 (below);
its D1 and D2 are ruled.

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

*Recorded 2026-12-20, records only (dated note).* Phase 0 step 1 and H36 say
this entry goes in only after 0024's Phase 4 is committed. The owner's ruling
"Switch to v0.2.0 (Recommended)" drives 0024, 0025, 0019 and 0027 side by side,
so the entry is recorded now, in a records-only pass, before that commit. It
is pasted as the phase wrote it, except N1, which is struck and corrected in
place. Nothing else in Phase 0's rule changes: the phase wrote no tree file.

### Phase 0, pass 1 (2026-12-20), stopped on D1; Phase 1 waits for the owner's ruling

Read-only plus scratch clones (`<scratch>/gml0025-p0/head` at `93a5d1f`, `base` at
`v0.1.0` = `e63626a`, `old` at `9873368` and then `23c8bca`); nothing in the tree
was written and nothing was staged, committed or pushed. This phase ran beside
0024's Phase 4 (H36). Probes were throwaway in-package test files in the `head`
clone, `env GOWORK=off CGO_ENABLED=0 go test -count=1 -v -run 'TestProbe' ./mcp`
(single package, session host, this macOS machine), exit 0 on every run; no
heavy run was started. Logs and probe sources are in `<scratch>/gml0025-p0/`.

**Step 1: re-ground.** `git rev-parse HEAD` is `93a5d1f`, a descendant of
`5fe2224`. `git diff --name-only 9873368 93a5d1f` names 43 non-record files; every
one is in 0024's PLAN Scope (checked by script; `CLAUDE.md` through 0024's D3
amendment). 0024's Execution Record: Phase 3 complete and committed
(`ee7a367`, `f633045`, `5fe2224`), Phase 5 not started. The working tree's
`git status --porcelain` lists only record files (0019 pair, 0024 pair, 0025
PLAN), all allowed by step 1. Grounding Reference at `93a5d1f`: of 32 in-repository
file:line citations, 29 are byte-identical (their files are unchanged since
`9873368`) and 3 drifted by one line with the same meaning; of 3 go-sdk
`v1.8.0` citations, 0 drifted; the magictools `4544c76` citations (0044 MADR
`:1150`, `:1161-1162`, `:1168-1173`, `:2257`, `:2323`, `:2398-2399`, rows A1,
A20, F7; PLAN `:949-982`, `:1086-1093`) hold at that commit. Drift, same meaning
(an import line added by 0024 Phase 3):

| Citation | At `9873368` | At `93a5d1f` |
| :--- | :--- | :--- |
| `mcp/tools.go` tool bridge, `FromSDK` call, headers (H33) | `:103-128`, `:122-127`, `:126` | `:104-129`, `:123-128`, `:127` |
| `mcp/requeststate.go` digest, `delete(object, "_meta")` (H21) | `:347-369`, `:363` | `:348-372`, `:364` |
| `mcp/api_external_test.go` `TestOwnedPublicAPI`, reachability walk (H24) | `:19-99`, `:73-98` | `:19-100`, `:74-99` (`ResourceError` is at `:56`, 0024 V01 says `:55`) |

Everything else (`middleware.go`, `server.go`, `dispatch.go`,
`middleware_bridge.go`, `request.go`, `transport_lifecycle.go`, `codec.go`,
`owned.go`, `schema.json:2065`, `diagnostics.go`, `docs/architecture.md:104-110`,
CHANGELOG `[Unreleased]`) is unchanged. The H12 control (`git grep -E
'Logger|EventStore'` over production `mcp` and `internal/transporthandle` files)
finds none at both commits (exit 1); the `ServerOptions` control finds six
files at both `9873368` and `93a5d1f`, not five as the MADR says (record
note N3).

**Step 2: probes.** Controls first: without the prototype strip every layer and
the handler see the key (the detector works); with it none does.

| Probe | Result at `93a5d1f` | Against the MADR |
| :--- | :--- | :--- |
| PR-1 | Without: order pre-site, observe, authorize, admission, user1, user2, handler, all see `"grant-canary-probe"`. With: value is a Go `string` at the site; no layer and not the handler's `Params` see the key (`%+v` included); handler's other `_meta` member intact (`additionalKeys=[other/member]`); the context value is visible in every layer and the handler | as written |
| PR-2, legacy and modern raw sessions, no strip | `progressToken` an object, `arguments` a string: wire `-32602` "mcp: protocol error: rejected before user middleware", observation's view empty (`*protocol.JSONValue`), no canary in reply, error chain or diagnostics (0 events). Unknown tool: "Unknown tool: nosuchtool", canary absent. Legacy `notifications/initialized` without params: observation records a rejection (the aside) | as written, both eras |
| PR-3 | `string` prints `...WithValue(mcp.k, grant-canary-probe)`; unexported struct, `%v` and `%+v`, prints only `mcp.probeHeld` (a pointer to it prints `*mcp.probeHeld`) | as written |
| PR-4 (no strip, via the client) | `9007199254740993` arrives as `9007199254740992`; `1.5e300` as `1.5e+300`; `{"b":1,"a":"<x>"}` as `{"a":"\u003cx\u003e","b":1}`; `null`; `"café <tag>"` as `"café \u003ctag\u003e"`; an array `[1,"\u003c",2]`. Identical at `9873368` | values as written; the MADR cell prints `<x>` and `<tag>` unescaped, H09's text says escaped, the bytes are escaped (record note N2) |
| H05 | prompts/get, resources/read, completion/complete (handler `Params` and layers) and `notifications/progress` raw frames, both eras: the key is stripped from every layer, the handler (the `Progress` callback for the notification) and the sibling member kept; the value is on the context. Notifications run through every layer (their `Parameters()` is `*mcp.ProgressNotificationParams`, a go-sdk type) | as written |
| H07 over `transport.IO`, both eras | key twice in `_meta`: the transport ends the connection with no reply, before any layer; recorded failure `TypedError(connection terminated) <- transporthandle.Error(strict JSON rejected) <- codec.Error("duplicate or escaped-equivalent member name \"io.github.maccavelli/hfscGrant\"")`, names the key, never a value, no canary. Key spelled `io.github.maccavelli\/hfscGrant`: decoded to the registered key, seen by every layer without a strip, removed with one | as written (the refusal is a closed connection, not a reply) |
| PR-2 on a modern raw session, H12 | `"name":5`: reply `-32602` "handling 'tools/call': invalid params: unmarshaling \"{...canary...}\" into a *mcp.CallToolParamsRaw: ...", canary quoted, no layer ran, no diagnostic, session stays open. Legacy: same | as written |
| H13, `_meta` a string, **legacy** | `-32602`, message quotes the raw params, canary included; no layer ran | as written |
| H13, `_meta` a string, **modern** | no reply: the transport ends the connection (`transporthandle.Error("transport: missing or unsupported request revision")`), no canary anywhere, no layer ran | **differs: D1** |
| Client's error for the H12 frame (client, rewriting proxy, server over pipes) | `err.Error()` is the sanitized `mcp: tool call error: request failed`; the go-sdk message, canary included, is in the unwrapped chain (`*fmt.wrapError` and `*jsonrpc2.WireError`), unchanged. For `_meta` a string on the modern session the client's chain is `calling "tools/call": EOF`, no canary, and the server session ends | refines H12: **D2** |
| H16 (64 calls, an `Admission` barrier, per-message context holder, in-memory and `transport.IO` stream pairs) | all 64 reached the barrier together on both pairs; 0 failed calls; no layer view shows the key or canary; each handler read its own grant (64 of 64 matched its call's argument) | as written |
| H09 (raw frame, modern, no strip) | `{ "secret": "<43 x A>", "grantId": "0011...eeff", "expiresAt": "2026-12-15T10:00:00Z" }` arrives as `{"expiresAt":"2026-12-15T10:00:00Z","grantId":"00112233445566778899aabbccddeeff","secret":"AAAA...A"}`: members sorted, no whitespace, each value byte for byte; `progressToken` intact | as written |
| H16/H18 Go types | all 19 methods of go-sdk's server method table were driven (both eras; `subscriptions/listen` with subscriptions on). Each request is `*mcp.ServerRequest[*T]` with an exported, settable pointer field `Params` (the copy condition of `cloneMiddlewareRequest` holds for all 19). `T` is `CallToolParamsRaw` (tools/call), `GetPromptParams`, `ReadResourceParams`, `CompleteParams`, `ListToolsParams`, `ListPromptsParams`, `ListResourcesParams`, `ListResourceTemplatesParams`, `DiscoverParams`, `InitializeParams`, `InitializedParams`, `PingParams`, `SetLoggingLevelParams`, `SubscribeParams`, `UnsubscribeParams`, `SubscriptionsListenParams`, `CancelledParams`, `ProgressNotificationParams`, `RootsListChangedParams`. With params absent, `GetParams()` is a non-nil interface holding a typed-nil pointer for `ping`, `notifications/initialized` and `notifications/roots/list_changed`; `GetMeta()` on each panics (nil dereference, confirmed) | the strip needs the `paramsAbsent` guard (H06, H18); no row contradicted |

**Step 3: API baseline (H23).** `go doc -all` of `./mcp`, `./protocol`,
`./transport`, `./codec` at `v0.1.0` and at `93a5d1f`, one file each, `git diff
--no-index` per package, read in full; no declaration is removed or changed.
Added names against `v0.1.0`: `mcp`: `ImageResult`, `ResourceError`,
`ResourceLinkResult` (plus doc text on `ClientSession.Capabilities`);
`transport`: `StdioWithLimits` (plus doc text on `Limits`); `protocol` and
`codec`: empty diff. `ImageResult` and `ResourceLinkResult` were already on
`main` at `23c8bca` (commit `2773211`); against `23c8bca` the added names are
exactly `mcp.ResourceError` and `transport.StdioWithLimits`, the two 0024 adds
(V01, V24). Phase 4's comparison against `v0.1.0` must list those two helpers
as 0024's, not as an unexpected name.

**Step 4: queue.** `run-heavy --status`: one running job (another stream's
plant run in a different repository), none waiting, none stale; recorded only.

**Deviations.**

* **D1, H13, modern era.** The MADR says `_meta` a string is answered `-32602`
  by go-sdk before any layer, on both eras (PR-2 ran on legacy frames). On a
  modern session the transport refuses the frame first and ends the connection
  with no reply (above). No value leaks and no layer runs, so H11 and H12 hold;
  the row's wording and `TestRedactMetaSDKPreDecode`'s expectation do not.
  Resolution: amend H13 and the test to the two eras (legacy: `-32602`, params
  quoted; modern: connection ended, no reply, no layer, no canary); no code. Phase 1
  waits for it.
* **D2, H12's `reply-unchanged`.** The broker's client `Error()` text is
  sanitized (`mcp: tool call error: request failed`); go-sdk's message with the
  quoted params is in the private unwrapped chain only. The case must assert on
  the chain (`errors.As` to the wire error), not on `Error()`. Report to magictools
  0044: a value scrub of `err.Error()` alone sees nothing; one that formats the
  chain sees the canary.

**Record notes (no behaviour difference).** N1 (*corrected 2026-12-20, in the
records-only pass that recorded this entry*): ~~`ping` without params on a
legacy session is rejected `-32602` "middleware parameters" at `93a5d1f` (0019's
S1); H06's `params-absent` case needs 0019's code fix landed, or a different
absent-params method.~~ A legacy `ping` without params is refused at `93a5d1f`
only when a link is installed. With no link it is answered `{}` (0019's S1
holds); with one `UseMiddleware` link or one `Observation` installed, absent
and null params get `-32602` "mcp: protocol error: middleware parameters" and
`{}` is answered (the probe server of this phase had layers installed). This
is the outbound half of 0019's fix: `ownedNext` re-clones the synthesized zero
params (`mcp/middleware_bridge.go:367`, wrapped at `:369`). It is fixed under
[0019-PLAN-accept-a-legacy-ping-that-carries-no-params.md](0019-PLAN-accept-a-legacy-ping-that-carries-no-params.md)
Phase 6 (0019 MADR rows L1 to L17; *L1 to L20 since 2026-12-20*), which lands before this PLAN's Phase 1;
H06's `params-absent` case then runs as written. N2: PR-4's cell shows `<` unescaped; the bytes are escaped
(as H09 says). N3: the `ServerOptions` control count is six, not five.

Exit criterion: no blocker (D1 stops Phase 1 until ruled); drift, probe results
and the API baseline recorded; `git status --porcelain` in the working tree lists
no path this phase wrote.

### Deviations D1 and D2 (2026-12-20), ruled: H13 in two eras; Phase 0 exits

The owner ruled, verbatim: "Split H13 into two eras (Recommended)". The option
read: "A record edit only: H13 and TestRedactMetaSDKPreDecode get a legacy case
(-32602, params quoted) and a modern case (connection ends, no layer runs).
Also fold in the chain-assertion and nil-guard notes."

Done (records only): MADR H13 in two eras with three cases of
`TestRedactMetaSDKPreDecode` (`meta-string-legacy`, `meta-string-modern`,
`name-number` in both eras); H12's `reply-unchanged` asserts on the unwrapped
chain (`errors.As` to the wire error), never on `Error()` (D2); H06 gains the
`paramsAbsent` guard before `GetMeta()` (the H16/H18 types row), a
`params-absent-null` case, an in-package typed-nil case and plant P18; this
PLAN's Prerequisites, Phase 1 step 2, Phase 2 step 3 (P18), Phase 4 step 2,
the row-to-check map and the Completion Criteria. The owner's ruling on 0027
N13, verbatim "Skip the pin commit by SHA (Recommended)", amends H31 and Phase
4 step 2. No code changes.

Phase 0's exit criterion is met: D1 is ruled, so it no longer blocks; drift,
probes and the API baseline are recorded above; Phase 0 wrote no tree file.
Phase 1 waits for 0024's Phase 4 commit and 0019's Phase 6 commit (the phase
order in 0024's PLAN Prerequisites), and for the owner's `do phase 1`.
D2's report to magictools 0044 (a value scrub of `err.Error()` alone sees
nothing) is the coordinator's to relay.

*2026-12-20, second record pass of the day (records only).* The owner ruled
0019's L13, verbatim: "Skip it by SHA, like the pin commit (Recommended)".
H31 (MADR) and Phase 4 step 2 and the row-to-check map (this PLAN) carry the
amended check: 0019's Phase 6 commit is skipped by SHA, and 0024's plant P60
covers it. 0019's L10 was ruled too ("Cover both in Phase 6 (Recommended)"):
Phase 6 there also tolerates absent or null params for
`notifications/initialized` and `notifications/roots/list_changed`, with no
change to its file list; H06's `params-absent` case is unaffected. Phase 4's
start no longer waits on L13. No code is changed.

### Phase 1, pass 1 (2026-12-20), stopped on D3

Run on the coordinator's brief, in the owner's order of 2026-12-20 (0024 Phase 4
`02b405a`, 0019 Phase 6 `4effb5c` (commit Q), this PLAN's Phases 1 to 3, the
0027 pin commit, the joint Phase 4), gated on this macOS machine only (owner
ruling of 2026-12-20, coordinator `fleet/rulings.md`, verbatim: "not every
single commit requires that, use that sparingly before pushes"). Nothing in the
tree's code was written; nothing was staged, committed or pushed. Evidence is in
`<scratch>/gml0025-p1/`.

**Where.** As step 1 says: a scratch clone of `4effb5c` (`<scratch>/gml0025-p1/clone`)
with the stubs in `mcp/redact_meta.go` (`RedactMeta` returns nil and registers
nothing, `RedactedMeta` returns `(nil, false)`, the strip helper forwards the
request). Both test files are `package mcp` and wait in the clone; they land in
the tree with Phase 2's code. Choices the tests fix for Phase 2 (open, see
below): the strip helper is `stripMeta(request sdk.Request, keys []string, copier
paramsCopier) (sdk.Request, *redactedValues, error)`, with `type paramsCopier
func(sdk.Request) (sdk.Request, sdk.Params, error)` (a copy of the request whose
`Params` points to a fresh copy of the params, returned for `SetMeta`),
`copyRequestParams` the production copier and `redactedValues` the holder; H18's
live seam is `(*Server).liveReceivingWith(copier paramsCopier) sdk.Middleware`,
with `liveReceiving()` equal to `liveReceivingWith(copyRequestParams)`.

**Tests added (row: test, file).**

| Row | Test | File |
| :--- | :--- | :--- |
| H03 | `TestOwnedPublicAPI` (existing; `RedactedMeta` registered in Phase 2) | `mcp/api_external_test.go` |
| H04 | `TestRedactMetaRunsBeforeEveryLayer` (success, `authorize-rejects`, `canonical-rejection`) | `redact_meta_test.go` |
| H05, H06 | `TestRedactMetaEveryMethod` (four request methods, `notifications/progress`, `nested-arguments-meta`; `key-absent`, `meta-absent`, `params-absent`, `params-absent-null`, `typed-nil-params`) | `redact_meta_wire_test.go` |
| H07 | `TestRedactedKeyNeverInLayers` (six JSON values, two registered keys, siblings; raw `duplicate-key` and `escaped-key`, both eras) | `redact_meta_test.go` (raw cases in the wire file's helper) |
| H08 | `TestRedactedMetaReachesHandler` (tool, prompt, resource, completion; unregistered key; next request; no-request context) | `redact_meta_test.go` |
| H09 | `TestRedactedMetaMatchesUnredactedProjection` (grant object first, then five vectors) | `redact_meta_test.go` |
| H10 | `TestRedactedMetaNotPrinted` (handler context; sink context on a tool panic) | `redact_meta_test.go` |
| H11 | `TestRedactMetaRejectionPaths` (five rejections) | `redact_meta_test.go` |
| H12, H13 | `TestRedactMetaSDKPreDecode` (`meta-string-legacy`, `meta-string-modern`, `name-number` in both eras, `reply-unchanged` on the chain) | `redact_meta_wire_test.go` |
| H14, H15 | `TestRedactMetaRegistration` (16 rejected, 6 accepted, `refused-call-registers-nothing`, `after-connect`) | `redact_meta_test.go` |
| H16, H17 | `TestRedactMetaConcurrentRequests` (64 calls, `Admission` barrier, memory and stream), `TestRedactMetaReceivedRequestUnchanged` (direct and live) | `redact_meta_test.go` |
| H18 | `TestStripMetaFailsClosed` (direct and live) | `redact_meta_test.go` |
| H19 | `TestRedactMetaUnusedUnchanged` | `redact_meta_test.go` |
| H20 | `TestRedactMetaBothEras` (legacy raw, memory, HTTP JSON) | `redact_meta_test.go` |
| H21 | `TestRedactMetaRequestStateUnaffected` (direct and live) | `redact_meta_test.go` |

**Red run** (clone, session host, `./mcp` only): `env GOWORK=off CGO_ENABLED=0
go test -count=1 -v -run 'TestRedact|TestStripMeta|TestOwnedPublicAPI' ./mcp`,
exit 1 (`red3.log`, `red3.summary`). Every red is at an assertion, none a
compile error or a panic; one line each:

* H03: `FAIL unreviewed public declaration: RedactedMeta`.
* H04: `FAIL success: layer observe saw the registered key in tools/call's _meta`.
* H05: `FAIL prompts/get: layer observe saw the registered key in prompts/get's _meta`.
* H07: `FAIL escaped-key/modern: layer observe saw the registered key ...`
  (and every value case); `duplicate-key` green in both eras.
* H08: `FAIL tool: RedactedMeta in the handler = (null, false), want ("grant-canary-0025", true)`.
* H09: `FAIL grant-object: RedactedMeta reported no value`.
* H10: `FAIL handler-context: the handler's context holds no redacted value, so its printing proves nothing`.
* H14: `FAIL bad key: RedactMeta(["bad key"]) returned nil, want an error`
  (all 16 rejected cases); H15: `FAIL after-connect: layer observe saw the registered key ...`.
* H16, H17: `FAIL memory: 64 of 64 handlers did not read their own grant`;
  `FAIL direct: the forwarded request still holds the key`. The barrier was
  reached in both modes.
* H18: `FAIL direct: a refused copy returned no error`; `FAIL live: observation's
  request = *mcp.RequestContext[...CallToolRequestParams] ...`.
* H20: `FAIL http-json: RedactedMeta in the handler = (null, false) ...`.

Green, as step 2 expects: H06 (all five cases), H11, H12, H13, H19, H21; and the
green legs of red tests (`canonical-rejection`, `duplicate-key`, the accepted
keys, `next-request-without-key`, `no-request-context`) print no `FAIL` line.
Each green test was seen failing on a broken scratch copy (`greens.py`, all
eight caught, `greens.out`): H11 unknown-tool message quoting `_meta`; H12 plant
P12 (fixed `operationFailure` error: `FAIL reply-unchanged/name-number: the
client's error chain holds no wire error`); H13 the modern case sent on a legacy
session; H07 `duplicate-key` with the codec refusal quoting the frame; H19 plant
P17 on the stub; H06 plant P18 on the stub (`FAIL typed-nil-params: stripMeta
panicked`) and 0019 Phase 6 reverted (`FAIL params-absent: ... middleware
parameters`); H21 the digest keeping `_meta`.

**Gates** (this macOS machine): `gofmt -l` empty; `go vet ./mcp` exit 0;
`golangci-lint run ./mcp` exit 0 (0 issues), all in the clone. The existing
suite, `run-heavy -- env GOWORK=off CGO_ENABLED=0 go test -count=1 -skip
'^(TestRedact|TestStripMetaFailsClosed$|TestOwnedPublicAPI$)' ./...` in the
clone: **exit 1**, one failure, `TestNoHFSCDependency` (D3); every other package
`ok` (`existing.log`). `make check-records markdownlint inventory-check` in the
tree after this entry: see the hand-back.

**Notes (no row changed).** N4: H03 is red only while `TestOwnedPublicAPI`
does not name `RedactedMeta`; with the name registered against the stub it is
green (`h03-registered.log`, exit 0), because the test checks declarations and
reachability, not behaviour. Step 2's "once registered" reads as the Phase 2
registration. N5: the Scope puts H06 in the in-package file; its cases sit in
`TestRedactMetaEveryMethod` in the wire file, with H05's (one test, as the
row-to-check map names it); both files are `package mcp`. N6: two fixture faults
were fixed in this pass before the recorded run: H18's live request lacked the
modern `_meta` members, so the owned decode failed and the leg passed against
the stub; the legacy barrier ping carried no params, so a missing 0019 Phase 6
stopped every legacy test instead of failing H06's `params-absent` cases (it now
carries `{}`).

**Deviation D3: the grant key trips FA45.** `TestNoHFSCDependency`
(`mcp/binary_delivery_test.go:279-311`, FA45, pre-existing) fails any `.go`
file in the module whose text holds the lowercase package name; the MADR's
decided test inputs (H07's escaped key, H09, H14's accepted
`io.github.maccavelli/hfscGrant`) are such text, so both new files are hits:
`FAIL hfsc dependency: [.../mcp/redact_meta_test.go .../mcp/redact_meta_wire_test.go]`.
Probe on a scratch copy: spelling the key as `"io.github.maccavelli/h" +
"fscGrant"` (and the escaped form likewise), the way FA45 spells its own
needle, turns `TestNoHFSCDependency` green and leaves H07's red unchanged
(`fa45-split.log`). Phase 3's godoc must not name the key either. Phase 1 waits
for the owner's ruling.

### Deviation D3 (2026-12-20), ruled: split the grant-key literal in tests

**Found.** Phase 1 pass 1 (above): the MADR's decided test inputs spell the
grant key `io.github.maccavelli/hfscGrant` (H07's escaped key, H09, H14's
accepted case), and the pre-existing gate FA45, `TestNoHFSCDependency`
(`mcp/binary_delivery_test.go:279-311`), fails any `.go` file in the module
whose text holds the lowercase package name.

**Evidence.** In the Phase 1 clone, the existing suite failed only on FA45:
`FAIL hfsc dependency: [.../mcp/redact_meta_test.go .../mcp/redact_meta_wire_test.go]`
(`<scratch>/gml0025-p1/existing.log`). A scratch copy that spelled the key as
two joined literals turned FA45 green and left H07's red unchanged
(`<scratch>/gml0025-p1/fa45-split.log`). The finding is pre-existing in the
sense that FA45 predates this record; the clash is new with these tests.

**Ruling.** The owner, 2026-12-20, verbatim: "Split the literal (Recommended)".
The tests write the key as `"io.github.maccavelli/h" + "fscGrant"`, and its
escaped form likewise, the way FA45 spells its own needle
(`strings.Join([]string{"h", "f", "s", "c"}, "")`). The value sent and
compared is unchanged; no MADR row changes and the MADR is not amended (it
asserts no fact this contradicts). FA45 is not touched.

**Phase 3 note.** The godoc of `RedactMeta` and `RedactedMeta` (Phase 3 step
1) must not name the key either; it uses a neutral example key. Phase 2
proceeds.

### Phase 2, pass 1 (2026-12-20)

Run on the coordinator's brief, gated on this macOS machine only (owner ruling
of 2026-12-20, coordinator `fleet/rulings.md`, verbatim: "not every single
commit requires that, use that sparingly before pushes"): the Linux repeat-race
run of step 4 joins the Phase 5 pre-push preflight. Nothing was staged,
committed or pushed. Evidence is in `<scratch>/gml0025-p2/`.

**Built (step 1).** `mcp/redact_meta.go` (new): `(*Server).RedactMeta` (H14
checks: nil server, no keys, empty, invalid UTF-8, the `MetaObject` grammar,
the reserved second label compared ASCII case-insensitively, `progressToken`;
a refused call registers nothing; a repeat is accepted once), `RedactedMeta`
(reads the per-message holder; `(nil, false)` with none), the unexported
holder `redactedValues` and its context key, `stripMeta(sdk.Request,
[]string, paramsCopier) (sdk.Request, *redactedValues, error)` (returns the
very request when nothing is registered, params are absent by `paramsAbsent`,
or no registered key is present; otherwise a copy with a new `_meta` map),
`paramsCopier` and the production copier `copyRequestParams` (shallow copies of
the request and its params; the received map is never written),
`projectMetaValue` (the value through `sdkbridge.FromSDK`, the conversion the
handler's params take, for H09), and `rejectedBeforeLayers` (H18's fail-closed
path: observation gets `&RequestContext[p.JSONValue]{}` and `ErrProtocol`
"rejected before user middleware"). `mcp/server.go`: the field `redactKeys
[]string`, read per message under `s.mu`. `mcp/dispatch.go`: `liveReceiving()`
is `liveReceivingWith(copyRequestParams)`; the strip runs after
`legacyRequestView` and before `chainSnapshot` (H04); `checkedDispatch`
attaches the holder to the handler's child context (H08); a strip error routes
to `rejectedBeforeLayers` instead of the observation wrap.
`mcp/api_external_test.go`: `RedactedMeta` registered after `ResourceError`.
The two Phase 1 test files landed from the Phase 1 clone with only D3's change
(the key and its escaped form split, as ruled). `tools/test-inventory.json`:
the 15 new tests appended to the `runtime` list after 0024's rows.

**Phase 2 build fix (one pass).** The first `go test -count=1 ./mcp` failed one
pre-existing gate, `TestMessageBoundSites/reviewed` (0024 V45):
`FAIL sites: unreviewed mcp/redact_meta.go projectMetaValue codec.Unmarshal #1
bounds "validation.MessageBounds()"` (`mcp-pkg.log`). The projection was
rewritten to call `sdkbridge.FromSDK`, the reviewed site the handler path
already uses, so no new codec call site exists and the reviewed table is not
edited; the rerun was green (`mcp-pkg2.log`). No test was changed.

**Rows now green (step 2).** `env GOWORK=off CGO_ENABLED=0 go test -count=1 ./mcp`
on this macOS machine: exit 0 (`mcp-pkg2.log`). The Phase 1 tests and the gates
beside them, `-v` (`green1.log`), all `PASS`: H03 and H24
(`TestOwnedPublicAPI`), H04, H05 and H06, H07, H08, H09, H10, H11, H12 and H13,
H14 and H15, H16 and H17 (both tests), H18, H19, H20, H21, and FA45
(`TestNoHFSCDependency`). Rows checked in this phase: 19 of 19 (H03 to H21;
H02's plant P11 and H24's walk included).

**Plants (step 3).** `plants.py` builds a `git clone` of the tree with the
Phase 2 files copied over it, checks the unplanted base green, applies each
plant (anchor unique), runs the one test, requires a non-zero exit and the
named `FAIL` line, and restores the files byte for byte (`plants.out`,
`plants/P*.log`). 17 of 17 caught; P16 runs in Phase 4.

| Plant | Caught by | First `FAIL` line (cut) |
| :--- | :--- | :--- |
| P1 strip inside `guarded` | `TestRedactMetaRunsBeforeEveryLayer` | `FAIL success: layer observe saw the registered key in tools/call's _meta` |
| P2 observation stripped, `guarded` original | `TestRedactedKeyNeverInLayers` | `FAIL value-string: layer authorize saw the registered key in tools/call's _meta` |
| P3 attach removed | `TestRedactedMetaReachesHandler` | `FAIL tool: RedactedMeta in the handler = (null, false), want ("grant-canary-0025", true)` |
| P4 `fmt.Sprint` holder | `TestRedactedMetaMatchesUnredactedProjection` | `FAIL grant-object: RedactedMeta = map[expiresAt:… grantId:… secret:…], the unredacted handler's bytes = {"expiresAt":…`; also `string-escapes`, `big-integer`, `array`, `null` |
| P5 string holder | `TestRedactedMetaNotPrinted` | `FAIL handler-context: fmt of the handler's context prints the canary` |
| P6 reserved prefix removed | `TestRedactMetaRegistration` | `FAIL io.modelcontextprotocol/x: RedactMeta(["io.modelcontextprotocol/x"]) returned nil, want an error`; also `dev.mcp/x`, `org.modelcontextprotocol.api/x`, `com.mcp.tools/x`, `dev.MCP/x` |
| P7 holder on `Server` | `TestRedactMetaConcurrentRequests` | `FAIL memory: 63 of 64 handlers did not read their own grant`; also `stream` |
| P8 in-place delete | `TestRedactMetaReceivedRequestUnchanged` | `FAIL direct: the received request was changed: map[…]` |
| P9 copy failure forwards | `TestStripMetaFailsClosed` | `FAIL direct: a refused copy returned no error` |
| P10 source view to observation | `TestStripMetaFailsClosed` | `FAIL live: observation's request = *mcp.RequestContext[…CallToolRequestParams] …` |
| P11 exported `MetaHook` | `TestOwnedPublicAPI` | `FAIL unreviewed public declaration: MetaHook` |
| P12 fixed `operationFailure` error | `TestRedactMetaSDKPreDecode` | `FAIL reply-unchanged/name-number: the client's error chain holds no wire error: *errors.errorString(plant: fixed error)` |
| P13 literal `io.modelcontextprotocol/` only | `TestRedactMetaRegistration` | `FAIL dev.mcp/x: RedactMeta(["dev.mcp/x"]) returned nil, want an error`; also `com.mcp.tools/x`, `org.modelcontextprotocol.api/x`, `dev.MCP/x` |
| P14 grammar removed | `TestRedactMetaRegistration` | `FAIL bad key: RedactMeta(["bad key"]) returned nil, want an error`; also `-x`, `x-`, `com./x`, `1com/x`, `/x`, `refused-call-registers-nothing` |
| P15 `tools/call` only | `TestRedactMetaEveryMethod` | `FAIL prompts/get: layer observe saw the registered key in prompts/get's _meta` |
| P17 copy with nothing registered | `TestRedactMetaUnusedUnchanged` | `FAIL nil-set: stripMeta returned a different request value` |
| P18 `paramsAbsent` removed | `TestRedactMetaEveryMethod` | `FAIL typed-nil-params: stripMeta panicked: runtime error: invalid memory address or nil pointer dereference`; also `params-absent`, `params-absent-null` |

P4's `big-exponent` vector is not among its failures: `fmt.Sprint(1.5e300)` is
`1.5e+300`, the projection's bytes, so that vector cannot tell the two apart;
the step names grant-object, object and number cases, which fail
(`grant-object`, `big-integer`).

**Repeat race (step 4).** The 14 new tests that start goroutines (every new
test but `TestStripMetaFailsClosed`), on this macOS machine through
`run-heavy`: `env GOWORK=off GOMAXPROCS=2 go test -race -count=50
-timeout=100m -run '^(TestRedactMetaRunsBeforeEveryLayer|…|TestRedactMetaSDKPreDecode)$' ./mcp`,
exit 0, `ok … 3366.784s`, no `DATA RACE` line (`repeat-race.log`). The Linux
run joins the Phase 5 pre-push preflight (the owner's ruling above); it has
not run.

**Gates.** On this macOS machine: `run-heavy -- make pre-add-check` exit 0
(`pre-add-check.log`: gofmt, vet, golangci-lint 0 issues and the documentation
lint for both modules, and the unit leg, which is the full-module `go test
-vet=off -count=1 ./...`: runtime 3172 tests passed in 13 packages, generator
616 in 12); that unit leg stands as the brief's `go test -count=1 ./...` gate,
so it was not run a second time. `make inventory-check` exit 0
(`inventory.log`). `make check-records markdownlint` exit 0 after this entry
(see the hand-back). `go test -race -count=1 ./mcp/...`: moved off this macOS
machine on the owner's word of 2026-12-20 to move waiting heavy runs to the
Linux machine or the Windows laptop (host names left out, as the Identifiers
rule requires); its waiting `run-heavy` ticket was cancelled
before it ran (`race-mcp.log`: "nothing run") and the run went to the Windows
laptop in native Windows through `run-on-host --need windows`:
exit 0, `ok …/mcp 997.432s`, `ok …/mcp/internal/sdkbridge 2.307s`, no `DATA
RACE` line (`race-mcp-windows.log`).

**Open choices.** None that block. Noted for the reviewer: `rejectedBeforeLayers`
in `mcp/redact_meta.go` repeats the six-line rejection branch of
`observationMiddleware` (`mcp/middleware_bridge.go`) instead of sharing it,
because `middleware_bridge.go` is outside this PLAN's Scope; folding the two
is a follow-up for a later record. Phase 3 (godoc, the architecture sentence,
the CHANGELOG item) has not started; the godoc in this pass is short and names
no grant key (D3).

Exit criterion: `go test ./mcp` green; P1 to P15, P17 and P18 caught (17 of
17); the macOS repeat-race run exit 0. The Linux repeat-race run is moved to
Phase 5 by the owner's ruling, so that leg of step 4 is open until then.

### Phase 3, pass 1 (2026-12-20)

Run on the coordinator's brief, gated on this macOS machine only. Nothing was
staged, committed or pushed; magictools and the 0027 files were not touched.
Evidence is in `<scratch>/gml0025-p3/`. The key is not named anywhere in the
three texts (D3); `grep -ci` for the package name in `mcp/redact_meta.go`,
`docs/architecture.md` and `CHANGELOG.md` is 0 in each.

**Step 1, godoc (`mcp/redact_meta.go`), read back in full.** `RedactMeta`:
"registers params _meta keys, such as "com.example/grant", that the server
removes from every request and notification it receives. The removal runs once
per received message, before Observation, the mandatory checks, Authorize,
Admission, every UseMiddleware link and the SDK dispatch, so none of them, and
no error, rejection view or Diagnostics event built after it, sees the key or
its value. The handler's Params no longer hold the key either. Every other
_meta member is kept: progressToken, the io.modelcontextprotocol/ members and
other keys." (H04, H07, H11); then the H14 refusals (nil server, no keys, empty
key, invalid UTF-8, outside the `MetaObject` grammar, reserved prefix compared
ASCII case-insensitively, `progressToken`; nothing from a refused call is
registered; a repeated key is accepted once). `RedactedMeta`: "reports true
only in a tool, prompt, resource or completion handler's context ... (nil,
false) in every middleware layer's context, for an unregistered key, when the
request carried no such key, and for the context of another request. The
server attaches the values only at the innermost dispatch point, after every
layer has run" (H08); "The bytes are the projection the handler's params would
have held had the key not been registered ... numbers pass through float64
(9007199254740993 arrives as 9007199254740992), the characters <, > and & are
escaped, object members are sorted and insignificant whitespace is dropped. A
value made of strings without those characters ... keeps each member's value
byte for byte" (H09's projection); "The context holds the values in an
unexported struct, never a string or a fmt.Stringer, so printing the handler's
context with fmt shows the type and not the values" (H10).

**Step 2, `docs/architecture.md`, read back.** After "Application response
caching is disabled at both SDK-facing boundaries.": "Keys registered with
`Server.RedactMeta` are removed from a message's params `_meta` before trusted
observation and every other layer, and reach only the handlers, through
`mcp.RedactedMeta`."

**Step 3, `CHANGELOG.md`, read back.** One Added item in `[0.2.0]`, after the
`transport.StdioWithLimits` item (0024's last Added item), naming
`(*mcp.Server).RedactMeta(keys...)` and `mcp.RedactedMeta(ctx, key)`: removal
before Observation, the mandatory checks, Authorize, Admission, user middleware
and the SDK dispatch and from the handler's params; the value returned only in
a handler, as the params would have held it (numbers through `float64`, `<`,
`>` and `&` escaped, members sorted, whitespace dropped); the refused keys;
the unexported holder; a link to the MADR. 0027 adds no CHANGELOG line here.

**Step 4.** The two records stay `accepted`; the `docs/README.md` 0025 PLAN row
now notes Phases 1 to 3. The MADR row is unchanged (no row or fact changed).

**Step 5, facts for magictools 0044** (reported to the coordinator, not edited
there): the MADR's More Information facts as written (the grant object arrives
as today's projection, members sorted and whitespace dropped, each value byte
for byte, H09; go-sdk's pre-middleware refusal quotes the grant in its message,
so 0044 owns a value-based scrub of the whole error chain, not `err.Error()`
alone, with a canary test, H12 as amended; a grant sent as an HTTP header is
not redacted, H33, and 0044 C11 keeps grants on stdio), and the PR-2 aside: on
a legacy raw session, observation records a rejection for
`notifications/initialized` sent without params, observed and not judged.

**Gates (this macOS machine).** `env GOWORK=off go vet ./mcp/`: exit 0.
`go test -count=1 -run 'Redact|StripMeta|TestOwnedPublicAPI|TestNoHFSCDependency|TestMessageBoundSites' ./mcp/`:
exit 0 (`ok ... 4.861s`; FA45 green). `make docs-check check-records
markdownlint`: exit 0 before this entry and after it (`gates1.log`,
`gates2.log`).

Exit criterion: met. The comments, the architecture sentence and the CHANGELOG
item read back and state H04, H07, H08, H09's projection, H10 and H14.

### Phase 4, pass 1 (2026-12-20)

Run on this macOS machine only (owner fast track, 2026-12-20: each gate once,
one host). Evidence: the pass's scratch directory (`exits.txt`, one log per
gate, `plants.log`, `godoc-*`, `staging-list.txt`). P is `cd63491`, Q is
`4effb5c`; the candidate is the working tree.

**Gates (each through `run-heavy`, one at a time).** `make pre-add-check`:
exit 0. `make coverage-check`: exit 0 (total 89.7%). `make inventory-check`:
exit 0. `make generate-check`: exit 0. `make docs-check`: exit 0. `make
check-records`: exit 0 (`pass records`, a real run). `make markdownlint`: exit
0 (`pass markdown`). `python3 scripts/check_records.py --check-all`: exit 0.

**Scope check, step 2.** `git merge-base --is-ancestor Q P`: exit 0. Range
`23c8bca Q^`: 57 files. Range `Q P^`: 0 files. Range `P <candidate>`: 13 files
(tracked diff against P plus the three untracked files). `git diff --name-only
Q^ Q` is `docs/README.md`, the 0019 MADR and PLAN, `mcp/middleware_bridge.go`,
`mcp/ping_params_test.go`, `tools/test-inventory.json`: equal to 0019 Phase 6's
list. `git diff --name-only P^ P` is 18 files, equal to 0027's list (its
Phase 1 pass 3 table of commit P's files, the two 0027 records and
`docs/README.md`; compared as sets, no difference).
`git diff 23c8bca -- go.mod go.sum cmd/mcpgen/go.mod cmd/mcpgen/go.sum`: empty.
Against the union of the two Scope lists spelled path by path (`CLAUDE.md`
left out, D3), the files outside are five records: the 0019 PLAN (in range
`23c8bca Q^` and in the candidate), the 0026 MADR and PLAN and the 0027 MADR
and PLAN (range `23c8bca Q^`, committed by `43af330`). No source, test,
script, gate or profile file is outside. Neither Scope list names those
records; the check reads clean only when they are admitted as the records of
the paused and adjacent pairs. Open for the owner (see the hand-back).

**`go doc -all` comparison (H23).** Base: `257307e` (0024's Phase 0 HEAD,
regenerated in a scratch clone; the Phase 0 output was gone). Candidate: P's
scratch clone with the working-tree files overlaid. `./mcp`, `./protocol`,
`./transport`, `./codec`, each exit 0. Removed or changed declaration lines:
none in all four. Doc-comment lines removed in `./mcp` are the rewrapped
`ErrorResult`, `ImageResult` and `TextResult` comments (0024 V51). Added
declarations: `func ResourceError(uri string) error`, `func RedactedMeta(ctx
context.Context, key string) (jsontext.Value, bool)` and `func (s *Server)
RedactMeta(keys ...string) error` in `mcp`; `func StdioWithLimits(limits
*Limits) (Handle, error)` in `transport`; `protocol` and `codec` identical.
The four names are exactly `mcp.ResourceError`, `transport.StdioWithLimits`,
`Server.RedactMeta` and `RedactedMeta`.

**Plants (scratch lists and a scratch copy of the output; the tree untouched).**
P59a: the range after P with `scripts/prepare.py` added: caught, outside
Scope `scripts/prepare.py`. P59b: P's list with one extra path: caught,
unequal to 0027's list. P60a: Q left out of the skip (`23c8bca P^` and `P
<candidate>` only): caught, `mcp/middleware_bridge.go` and
`mcp/ping_params_test.go` outside Scope. P60b: `Q P^` with
`scripts/prepare.py` added: caught. P60c: Q's list with `mcp/dispatch.go`
added: caught, unequal to 0019's list. P16: the candidate's `mcp` output with
`RedactedMeta` deleted: caught, `RedactedMeta` reported missing from the four
expected names.

**Staging list.** `staging-list.txt` holds the 13 paths of `git status
--porcelain` (0025's work; no 0027 file). Nothing is staged: the coordinator
stages and the owner commits. The four-name comparison, the ranges and P's
SHA line above are the record for 0024's Phase 5 step 2.

*Owner ruling 2026-12-21 on the five out-of-union record files (verbatim: "Admit sibling records
(Recommended)"):* the record pairs of 0019, 0026 and 0027 count as in-scope records for the V35/H31 check in every
range (amended the same day in 0024's Phase 5 step 2). With that, every range lies within the union and Phase 4's
exit criterion is met.

### Phase 5, first preflight and push (2026-12-21)

- Candidate C `5c71651` (CHANGELOG `[0.2.0]` dated 2026-12-21 to equal its commit date, V41). First `make preflight`: darwin-session failed `conformance` with "prepared pin/tool identity mismatch" (a prepared runner on this macOS machine from before the npm pin move; environmental, no defect in C); `make setup-network` re-prepared it (old runner renamed, not deleted). Second `make preflight`: pass, three legs (darwin, Linux, native Windows), no WSL; receipt for C written.
- Linux repeat race (moved here from Phase 2): `-count=50` timed out at 100 minutes on the 4-CPU Linux machine (no DATA RACE, no hung test); owner "Fewer repeats on Linux": `-count=20` passed, `ok` in 3021 s, no DATA RACE (MADR H28 amended).
- `make vuln-evidence` pass; disclosure guard over `origin/main..5c71651` exit 0; owner "Tag locally and push main (Recommended)"; local annotated tag `v0.2.0` on C; `make verify-receipt` accepted the `main` line and the tag line; `main` pushed 17:45 UTC (`f633045..5c71651`).
- CI `verify` run 50861478776 on C: red on both Windows jobs only (`setup-ci-npm` installed npm 12.2.3 into the global prefix while ~~PATH resolved Program Files' 11.20.0~~ *(amended 2026-12-21)* the npm the gates resolved, from the setup-node toolcache, read 11.20.0). Per Phase 5 step 5, a fix commit, then Phases 4 and 5 again: 0027's "Red CI fix (2026-12-21)" (owner "Install into resolved npm's prefix (Recommended)"; `scripts/gate_common.py` admitted to 0027's Scope, owner "Accept scope; commit, review, preflight (Recommended)"). The local tag was deleted on the owner's word ("Delete local v0.2.0 (Recommended)"); it was never pushed.

### Phases 6 and 7 (2026-12-21)

Phase 6 (the tag push and its check) and Phase 7 (the proxy check; 0024's Phases 7 and 8). Phase 5's completion: the fix commit F, `bc047aa`, was certified by a new three-host preflight (darwin, Linux, native Windows, no WSL; receipt written) and `vuln-evidence`.

- Candidate C = `bc047aa` (the fix commit F). CI `verify` run 50893549222 on C succeeded, all 7 jobs green (both Windows jobs included), at 21:12:12Z. Preflight at C ended 20:09:46Z, `vuln-evidence` 20:10:12Z; `verify-receipt` accepted the `main` line and the tag line at about 20:36Z; `main` pushed 20:37Z (`5c71651..bc047aa`). The earlier push at C1 = `5c71651` (17:45Z) went red on Windows only, which led to F.
- Tag push: after the disclosure guard over the tag line (exit 0) and `git ls-remote origin refs/heads/main` printing `bc047aa`, the owner's word, `v0.2.0` pushed 2026-12-21T21:21:39Z. The tag is annotated; its object `b9aa0de` peels to `bc047aa`.
- Check (step 5 / V29): `git ls-remote --tags origin refs/tags/v0.2.0 'refs/tags/v0.2.0^{}'` printed two lines: `b9aa0de6c5dfeb7f9e3ec9b2941fd542f42f49e6 refs/tags/v0.2.0` and `bc047aad5ce7efa338e896bd5b908258537a378e refs/tags/v0.2.0^{}`; the peeled SHA equals C.
- Proxy check (scratch module, V34's environment: `GOPROXY=https://proxy.golang.org`, `GOSUMDB=sum.golang.org`, `GOPRIVATE`, `GONOPROXY`, `GONOSUMDB` empty, `GOFLAGS=-mod=mod`, `GOWORK=off`; first read, no wait needed). `go list -m github.com/maccavelli/go-mcp-lib@v0.2.0` printed exactly `github.com/maccavelli/go-mcp-lib v0.2.0`; `go list -m -retracted -json` of it printed Path, Version `v0.2.0`, Time `2026-12-21T19:13:22Z`, GoMod, GoVersion and Origin (Hash `bc047aad5ce7efa338e896bd5b908258537a378e`, Ref `refs/tags/v0.2.0`) and no `Retracted` field; `go list -m -json ...@latest` named `v0.2.0`. Plant P17: the same `go list -m` at `v0.9.9` exited 1, `404 Not Found ... invalid version: unknown revision v0.9.9`. A program referencing `(*mcp.Server).RedactMeta` and `mcp.RedactedMeta` built against `v0.2.0` (`go get` exit 0, `go build ./...` exit 0, `go mod verify` "all modules verified"). Script and output are in the session scratch evidence directory (`proxy.py`, `proxy.out`).
- Ruling, verbatim: "Skip F; record after tag push (Recommended)". The fix commit F is skipped by SHA like P and Q in 0024 V35 and 0025 H31; written into 0024 MADR V35, 0024 PLAN Phase 5 step 2, 0025 MADR H31 and 0025 PLAN Phase 4 step 2 (amended 2026-12-21, after the push, so the certified candidate stayed F).
- Deviation (2026-12-21), ruled, verbatim: "Push the tag now; record a deviation". The tag push came at 21:21Z, past the one-hour window from the preflight and `vuln-evidence` (closed about 21:10Z), because CI's `verify` run took longer. By 0024 V61 the preflight and `vuln-evidence` would run once more and `verify-receipt` be fed the tag line alone. The owner waived that re-run: C was unchanged, it was `main` on origin, CI was green, and the receipt had already accepted the tag line. No other step changed.
- Review follow-ups (code review of F, ready on code), not done here: (1) `scripts/make_tasks.py:115`, the `not entry.is_file()` leg, has no test; add a Windows-layout case with `npm.cmd` but no `node_modules/npm`; (2) open question: the in-place npm upgrade may drop Node's builtin `node_modules/npm/npmrc` (npm 12.2.3's `files` omits it), which could change the runner's later global prefix; no gate runs `-g` after `setup-ci-npm`, so likely harmless.
- Completion: every Completion Criteria box is met; the findings are reported to the coordinator in the hand-back (0044 P5's prerequisite is met, tag object `b9aa0de`, peeled `bc047aa`). Status `implemented` (this repository's PLAN vocabulary; the plan's work is complete).
