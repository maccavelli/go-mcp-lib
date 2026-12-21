---
status: implemented
date: 2026-12-21
associated-madr: "0019-MADR-accept-a-legacy-ping-that-carries-no-params.md"
---

# Implement acceptance of a legacy ping with absent or null params

Associated MADR: [0019-MADR-accept-a-legacy-ping-that-carries-no-params.md](0019-MADR-accept-a-legacy-ping-that-carries-no-params.md)

## Goal

A legacy-negotiated session answers `ping` with `{}` when its `params` are
absent or null, as it already does when they are `{}`. Every other method keeps
its present validation.

## Scope

In: `mcp/middleware_bridge.go` (a `ping` case, an optional-params variant of
`ownedMiddlewareRequest`, a small `paramsAbsent` helper) and a new
`mcp/ping_params_test.go`. This record pair and its row in `docs/README.md`.

*Amended 2026-12-10:* state row S5 (a request whose params are a string
or an array terminates the connection) is now in scope, as Phase 4, pending the
owner's ruling on S5. It is a library-wide wire-policy behaviour, not a ping
fault.

*Amended 2026-12-19 (owner ruling "Cut go-mcp-lib v0.1.1 now (Recommended)"):*
Phase 5 is in scope: ~~a release branch from `v0.1.0` carrying `53010eb`,~~ built
in a scratch clone, and an annotated tag `v0.1.1` on it, pushed only on the
owner's word (MADR rows ~~R1 to R23~~ *R1 to R29*). ~~Its files are the five of
`53010eb` on that branch, plus `CHANGELOG.md` only if the owner answers R10 (a)
or (c).~~ Nothing on `main` changes in Phase 5 except this pair's execution
record. *Struck 2026-12-19, text-only fix pass (owner ruling "Text-only fix, I
re-check (Recommended)"; no decision changes): R6 ruled no branch, R10 settled
the `CHANGELOG.md` entry and R1 fixes the files; the next paragraph is the
current scope.*

*Amended 2026-12-19, record pass 2 (rulings quoted in the MADR at R6, R8 and
R19; R10 the coordinator's default):* no branch is pushed (R6: "Tag only
(Recommended)"); the commits are made on a detached `HEAD` in the scratch clone
and `origin` gains only the tag. The commit set is `53010eb`, 0020's pin move
in the form row R24 decided (one adapted commit of 21 paths), the files row R29
decided (`.gitignore` and `protocol/coverage.json`), and the `[0.1.1]`
`CHANGELOG.md` entry (R10), in that order (*pass 3, 2026-12-19*). *Amended
2026-12-20, record pass 4 (owner ruling, verbatim: "Backport all of
3252e76"; MADR rows R1 and R30):* ~~in that order~~ the set is five commits:
the three above, then the adapted backport of `3252e76` (R30's 18 paths), then
the `[0.1.1]` `CHANGELOG.md` entry, last. Phase 4 (S5) left this plan for
[0026-PLAN-answer-malformed-params-without-ending-the-session.md](0026-PLAN-answer-malformed-params-without-ending-the-session.md)
(R19: "Move S5 to a new pair 0026 (Recommended)").

*Amended 2026-12-20, record pass 5 (owner ruling, verbatim: "Switch to v0.2.0
(Recommended)"):* Phase 5 is withdrawn and out of scope. No `v0.1.1` tag is
made; the ping fix ships in `v0.2.0` under
[0024-PLAN-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md](0024-PLAN-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md)
(MADR row V28 there). This plan's scope is Phases 1 to 3, which are
implemented.

*Amended 2026-12-20, record pass 6 (owner ruling, verbatim: "Fix in v0.2.0 via
a 0019 phase (Recommended)"; MADR rows L1 to L17):* Phase 6 is in scope. Its
files are `mcp/middleware_bridge.go` (`ownedNext` in `receivingMiddleware`,
and a helper for the zero test if one is needed; nothing else in the file),
`mcp/ping_params_test.go` (two new tests), `tools/test-inventory.json` (the
two tests, L15), this pair and its rows in `docs/README.md`. If L10 is ruled
(a) or (c), the `middlewareRequest` case for the added notifications joins the
first file, by a dated amendment here. The plan's status is `proposed` again
until the owner approves Phase 6; Phases 1 to 3 stay implemented.

*Amended 2026-12-20, record pass 7 (owner rulings, verbatim: "Cover both in
Phase 6 (Recommended)" for L10; "Skip it by SHA, like the pin commit
(Recommended)" for L13; MADR rows L10, L13, L18 to L20):* L10 is ruled (a), so
the `middlewareRequest` cases for `notifications/initialized` and
`notifications/roots/list_changed` are in Phase 6 (steps 3, 5), with a third
test, `TestLegacyNotificationThroughLinks`, in `mcp/ping_params_test.go` and S6's
function test amended. No file is added to the Scope above: the cases join
`mcp/middleware_bridge.go`, the test joins `mcp/ping_params_test.go`, and
`tools/test-inventory.json` gains three entries instead of two. The test matrix
is 48 cells (16 for `ping`, 32 for the two notifications), 30 red at
`93a5d1f` and 18 characterization. L13 is ruled: 0024's and 0025's scope check
skips this phase's commit by SHA (step 9).

Out, each needing its own owner ask:

* ~~Tagging a release. The fix reaches consumers only through a tag.~~
  *Amended 2026-12-19:* tagging `v0.1.1` is Phase 5; any other tag (including
  `v0.2.0`, which is 0024's) stays out.
* Bumping `mcp-server-duckduckgo` to that tag, rebuilding it and installing it.
  That is a dependency and lockfile change in another repository, with its own
  record there.
* Any change to the `protocol` or `codec` packages.

## Grounding Reference

Re-verify at HEAD before the first edit; record any drift as a deviation.

* `mcp/dispatch.go:216-222` (`checkIngress`, the rejection site).
* `mcp/middleware_bridge.go:16-22` (`ownedMiddlewareRequest`), `:41-89`
  (`middlewareRequest`, the `default` branch at `:85-88`).
* `mcp/internal/sdkbridge/codec.go:14-27` (`FromSDK`, where a value-less
  request fails).
* `internal/transporthandle/era.go:207-213` (`check`) and
  `internal/transporthandle/policy.go:70-77` (`envelope.Params` is a map), the
  S5 rejection site. `internal/transporthandle/io.go:49-54` builds the stdio reader
  with `newFrameReader`, and `internal/transporthandle/stream.go:163-228`
  (`frameReader.Read`) turns a rejected frame into `Failure.Fail`, which ends the
  connection. *Amended 2026-12-10: an earlier edit of this plan said the
  `frameReader` is the HTTP/SSE reader and is not the stdio path; that was wrong.
  The same reader serves stdio, command and HTTP/SSE.*
* The scratch evidence in the MADR: the table of responses, reproduced by
  sending raw newline-framed frames to a server built on
  `transport.IO` after a legacy `initialize`.

## Prerequisites

* The owner approves this PLAN. The MADR stays `proposed` until its state table
  has no open row and the owner accepts it; at the time of writing it has none
  open, so acceptance is the owner's call. *Amended 2026-12-19:* S5's design has
  been open since the 2026-12-10 amendment, and Phase 5 adds the open rows R6, R8, R10
  and R19; how Phase 5 may run under this record is R19's question.
  *Amended 2026-12-19, record pass 2:* R6, R8 and R19 are ruled and R10 is
  settled; S5 moved to 0026; record pass 2 opened R24 and R29. ~~Phase 5 runs
  only after those two are ruled, the owner accepts the MADR, approves this
  phase and says `do phase 5`.~~ *Amended 2026-12-19, record pass 3:* R24
  ("One adapted backport commit (Recommended)") and R29 ("Backport 494cf94's fix
  (Recommended)") are ruled; the MADR has no open row. Phase 5 runs only after
  the owner accepts the MADR, approves this phase and says `do phase 5`.
  *Amended 2026-12-20, record pass 4:* the MADR is `proposed` again, with R34
  to R36 open. Phase 5 pass 3 runs only after the owner rules them, accepts
  the MADR again and approves the pass. Pass 3 is the phase's third build
  pass, which the global rules make a deviation needing the owner's word.
  *Amended 2026-12-20, record pass 5:* pass 3 never runs. The owner ruled
  "Switch to v0.2.0 (Recommended)"; the MADR is `accepted` with no open row,
  and Phase 5 is withdrawn.
  *Amended 2026-12-20, record pass 6:* the MADR is `proposed` again, with L10
  and L13 open. Phase 6 runs only after the owner rules them, accepts the MADR
  again, approves Phase 6 and says `do phase 6`; and only after 0024's Phase 4
  is committed (L12). The live clone is clean when it starts, and no phase of
  0024 or 0025 is under way in it. *Amended 2026-12-20, record pass 7:* L10 and
  L13 are ruled ("Cover both in Phase 6 (Recommended)"; "Skip it by SHA, like
  the pin commit (Recommended)"); the MADR has no open row and stays
  `proposed`, awaiting the owner's acceptance. The other conditions stand.
* Tests use pipes and an in-process server only. No process is started and no
  network is used.
* Branch rule: the owner authorises a commit and a push, by branch and in the
  same turn, before either happens.

## Phase 1 — red first

1. Re-ground the cited lines at HEAD.
2. Add `mcp/ping_params_test.go` with a helper that builds a `NewServer` with
   `DeclareTools`, connects it through `transport.IO` over two `io.Pipe`s,
   performs a legacy `initialize` (`2025-06-18`) and sends one raw frame.
3. Write the tests of S1, S2 (red), S3, S4 and S6 (green before and after).
4. Run them on the unmodified tree and record the output: S1 and S2 fail with
   `canonical request rejected`; the others pass.

## Phase 2 — the fix

1. In `mcp/middleware_bridge.go` add `case "ping":` to `middlewareRequest`,
   calling `ownedOptionalMiddlewareRequest[p.JSONValue]`.
2. Split `ownedMiddlewareRequest` so that the optional variant treats a nil
   `sdk.Params` or a typed-nil pointer as the zero value, through `paramsAbsent`.
   `ownedMiddlewareRequest` keeps its behaviour for every other caller.
3. Run the new tests green, then `go test ./...` for the module (the prototype
   passed the whole suite in a scratch copy, in about 100 seconds; the
   `internal/contracttest` package takes about a minute of it).

## Phase 3 — plants

On a scratch copy, one at a time, restored after each:

1. Remove the `ping` case. S1 and S2 must fail.
2. Apply the tolerance to the whole `default` branch. S6 must fail. If it does
   not, S6 does not pin what the record claims, and the test is strengthened
   before the phase closes.

Exit criterion: every decided row has a green test, both plants are caught, no
blocker.

## Phase 4 — S5: a malformed `params` must not end the session (blocked on the owner's ruling)

*Moved 2026-12-19 (MADR R19, owner ruling verbatim: "Move S5 to a new pair
0026 (Recommended)") to
[0026-PLAN-answer-malformed-params-without-ending-the-session.md](0026-PLAN-answer-malformed-params-without-ending-the-session.md),
where it is Phase 1 with these steps. Kept here for history; not a phase of
this plan.*

The owner ruled S5 (option b) on 2026-12-10. Step 1 is done; steps 2 onward
wait for the owner to approve the S5 design in the MADR, because it changes the
transport core.

1. Feasibility check, read-only: can the read side of the stdio transport emit a
   response frame for an inbound frame it rejects? ~~Locate the stdio read path.~~
   *Done 2026-12-10: the reader is `frameReader`, and `Failure.Emit` is reachable
   from it. Findings and the proposed design are in the MADR's S5 design table.* If it cannot, option (b) becomes a design change
   and needs its own MADR amendment before any code.
2. If the ruling is (a) keep terminating: document it in the MADR's
   consequences and add a characterization test that pins today's behaviour,
   so a future change is a decision and not an accident.
3. If the ruling is (b): red-first `TestMalformedParamsKeepTheConnection` for
   `ping`, `tools/list` and an unknown method, each with a string and an array;
   then the smallest change in the wire layer; then a plant that restores the
   termination.
4. Exit criterion: the ruling is recorded, and the matching test is green and
   caught by its plant.

## Phase 5 — patch release `v0.1.1` (added 2026-12-19; proposed)

*Withdrawn 2026-12-20 (record pass 5; owner ruling, verbatim: "Switch to v0.2.0
(Recommended)").* The phase stopped at pass 2 and runs no further pass. No
step below is executable; they are kept as history. The reason and the
evidence are in the MADR's section "Withdrawal of `v0.1.1`"; the execution
record's last entry says what was and was not done.

Owner ruling, 2026-12-19, verbatim: "Cut go-mcp-lib v0.1.1 now (Recommended)".
The MADR's amendment of the same date holds the facts, rows ~~R1 to R23 and four
open questions (R6, R8, R10, R19)~~ *R1 to R29 (corrected 2026-12-19, text-only
fix pass; every row is decided or out of scope, none open)*. No step below runs
until ~~those four are
ruled,~~ the record is accepted as R19's answer allows, this phase is approved,
and the owner says `proceed`, `execute the plan` or `do phase 5`. Phase 4 is
independent of this phase and stays paused.

*Amended 2026-12-19, record pass 2.* R6, R8 and R19 are ruled and R10 is the
coordinator's default (the MADR quotes each); ~~R24 and R29 are open, and no step
runs until they are ruled~~ *R24 and R29 were ruled in record pass 3 (below)*. Steps 0, 2, 3, 5, 6, 8 and 11 carry dated
amendments below; what they replace is struck, not deleted. The shape follows
0024's single certification where it applies (MADR R25): one gate run per host
on one tip certifies the tag, and a changed tip voids every log. Neither 0024's
receipt and hour nor its wait for a green CI `verify` run (0024 V58) applies:
`v0.1.0` has no `make preflight`, `make verify-receipt` or workflow, and the
tag push starts no CI run.

1. **Step 0, re-ground and probe (read-only).** At HEAD and at `v0.1.0`:
   `git log --oneline v0.1.0..53010eb` (12 lines);
   `git merge-tree --write-tree --merge-base 53010eb^ v0.1.0 53010eb` (one
   conflict, `docs/README.md`); `git ls-tree -r --name-only v0.1.0 .github`
   (empty); `git for-each-ref refs/tags` (only `v0.1.0` and `fleet/v0.1.0`
   unless R17 applies); `gh release list` (empty);
   `gh api repos/maccavelli/go-mcp-lib/rulesets` (`[]`); the proxy's
   `@v/list` (record it; R17); `git ls-remote --heads --tags origin` (R6's name
   and `v0.1.1` absent). The live clone's branch and `git status --porcelain`
   are recorded (R5). Per host (this macOS machine; the Linux machine and the
   Windows laptop through `run-on-host`, never WSL): `go version`,
   `go env GOTOOLCHAIN GOMODCACHE`, whether R8's Go is present, `python3`,
   `node --version`, `npm --version`, `npx`, `git`, and whether
   `~/.agents/skills/available-dev-hosts/scripts/run-heavy` exists (R23). Any
   difference from the MADR's facts is a dated deviation entry and stops the
   phase. *Amended 2026-12-19, record pass 2:* ~~R6's name and~~ `v0.1.1` absent
   from `git ls-remote --heads --tags origin`; each host's `go version` prints
   go1.27.5 (R8); in a scratch clone, `git cherry-pick --no-commit 9695072`
   after `53010eb` reproduces the record pass 2 conflict list (twelve paths) and
   the `probe_output_retention.py` import failure, or the difference is a
   deviation; `git rev-parse 5fe2224:protocol/coverage.json` is `ba81cd7` and
   its SHA-256 equals `v0.1.0`'s `protocol/generated-manifest.json:20` (R29).
2. **Build the branch (R1, R5, R6).** `git clone` the repository into an empty
   scratch directory; check `git rev-parse --path-format=absolute --git-path
   hooks` names the global hooks, or stop. *Amended 2026-12-19, record pass 2
   (R5, R6):* ~~`git switch -c <R6 name> v0.1.0`~~ `git switch --detach v0.1.0`
   (no branch is created);
   `git cherry-pick --no-commit 53010eb`; resolve `docs/README.md` with a
   Python script that asserts one conflict block, keeps the `v0.1.0` side and
   adds the two `| 0019 |` rows only (a one-off script run once, kept in the
   scratch directory, as this record pass's dry run did); `git add`; then
   `git commit --no-edit` (the global hook writes the message). ~~Under R10 (a) or
   (c), one more commit: the `## [0.1.1] - <committer date of that commit>`
   section with one Fixed item. Record both SHAs and the mapping to `53010eb`.~~
   *Struck 2026-12-19, text-only fix pass (owner ruling "Text-only fix, I
   re-check (Recommended)"; no decision changes): the set is four commits, not
   two; the amendments below (pass 2, then pass 3) are the current step, and
   every SHA is recorded with its source commit.*
   *Amended 2026-12-19, record pass 2 (R1, R8, R10, R24, R29):* between the
   `53010eb` commit and the `CHANGELOG.md` commit, in this order: the pin-move
   commit in R24's form (under R24 (a): `git cherry-pick --no-commit 9695072`,
   `git rm` of the ten CI paths, `v0.1.0`'s side of `scripts/make_tasks.py`
   with `test_refresh_generation_pins.py` added to the selftest tuple, and
   `v0.1.0`'s side of `scripts/probe_output_retention.py` and
   `CHANGELOG.md`, each by a one-off Python script in the scratch directory that
   asserts its anchors); then, under R29 (a), one commit with the two
   `.gitignore` lines and `protocol/coverage.json` written from blob `ba81cd7`
   and checked against the manifest's SHA-256. Each by `git commit --no-edit`.
   The `CHANGELOG.md` section carries a Fixed item (the ping tolerance) and a
   Changed item (the Go 1.27.5 floor of every module; two requirements made
   direct). Record every SHA and its source commit.
   *Amended 2026-12-19, record pass 3 (R24 ruled "One adapted backport commit
   (Recommended)"; R29 ruled "Backport 494cf94's fix (Recommended)"; MADR rows
   R1, R24, R29).* ~~The commits are exactly four, in this order,~~ *(struck
   2026-12-20, record pass 4: five commits; see the amendment after the
   checks below)* each by `git
   commit --no-edit`, each SHA recorded with its source: (1) `53010eb`, as
   above; (2) the adapted `9695072` of 21 paths: `git cherry-pick --no-commit
   9695072`; `git rm` the ten CI paths (`.github/workflows/verify.yml`,
   `scripts/ci_summary.py`, `scripts/cicd_cell.py`, `scripts/cicd_profile.py`,
   `scripts/test_ci_summary.py`, `scripts/test_cicd_contract.py`,
   `scripts/test_cicd_receipt.py`, `scripts/test_verify_workflow.py`,
   `scripts/verify_workflow.py`, `tools/cicd-profile.json`); take `v0.1.0`'s
   side of `scripts/make_tasks.py` and add `test_refresh_generation_pins.py` to
   its selftest tuple; take `v0.1.0`'s side of `scripts/probe_output_retention.py`
   and of `CHANGELOG.md`; resolve `docs/README.md` to `v0.1.0`'s side plus the
   two 0020 rows. The set read back from `git show --name-status` is: the 17
   byte-equal paths (`go.mod`, `cmd/mcpgen/go.mod`, `fleet/go.mod`,
   `tools/versions.json`, `schema/generation-profile.json`,
   `schema/sdk-map.json`, `protocol/api.json`, `protocol/generated-manifest.json`,
   `cmd/mcpgen/internal/profile/pins.go`, `tools/r2-candidate-migration.json`,
   `tools/r2-candidate-migration-pre-0020.json`,
   `scripts/refresh_generation_pins.py`, `scripts/test_refresh_generation_pins.py`,
   `scripts/test_r5_review.py`, the 0002 note and the 0020 MADR and PLAN); the
   two pin-hunk paths `scripts/test_gate.py` and `scripts/test_make_tasks.py`;
   `scripts/make_tasks.py`; `docs/README.md`; any other path stops the phase.
   (3) `494cf94`'s fix: `.gitignore` gains `!/protocol/coverage.json` and its
   comment line after `coverage.*`, and `protocol/coverage.json` is written from
   blob `ba81cd7` (`git show 5fe2224:protocol/coverage.json`) and its SHA-256
   checked against `protocol/generated-manifest.json:20`; no Go file changes.
   (4) the `[0.1.1]` `CHANGELOG.md` entry, last (R10; its date is the committer
   date of the tagged commit).
   *Checks added in pass 3, run on the tip at step 3.* **R24-A (pins byte for
   byte):** `git diff --exit-code --stat <commit 2> 9695072 -- <the 17
   byte-equal paths>` exits 0 and prints nothing; the two pin-hunk paths by a
   one-off Python script asserting every changed line of `git diff v0.1.0
   <commit 2> -- <path>` is a changed line of `git diff 9695072^ 9695072 --
   <path>`; `git diff v0.1.0 <commit 2> -- scripts/make_tasks.py` is the one
   selftest entry. **R24-B (no CI file from `9695072`):** `git cat-file -e
   <tip>:<path>` exits non-zero for each of the ten paths; `git ls-tree -r
   --name-only <tip> .github` prints nothing. **R29 (fresh clone passes the
   generator check):** `git clone` the tip into an empty directory; `git ls-files
   --error-unmatch protocol/coverage.json` exits 0; `git check-ignore -q
   protocol/coverage.json` exits 1; the file's SHA-256 equals the manifest's;
   `go run . check --repo ../.. --format json` in `cmd/mcpgen` exits 0.
   *Amended 2026-12-20, record pass 4 (owner ruling "Backport all of
   3252e76"; MADR rows R1, R10, R30, R31).* The commits are five. Commits (1)
   to (3) are as above; pass 3 starts from pass 2's `b131699` (commits (1) to
   (3), whose trees and hook-written messages pass 2 checked) in pass 2's
   scratch clone, or rebuilds them in a fresh clone and compares each tree with
   pass 2's (`2910408`, `9278340`, `0e37a3b`). Pass 2's commit `9ffb7bb` is not
   reused. (4) the adapted `3252e76`: `git cherry-pick --no-commit 3252e76` on
   commit (3) (six conflicts expected: the 0016 PLAN, `scripts/gate_common.py`,
   `scripts/test_make_tasks.py`, and modify/delete on `scripts/cicd_profile.py`,
   `scripts/test_cicd_contract.py`, `tools/cicd-profile.json`; another set
   stops the phase); `git rm` the three CI paths; take commit (3)'s side of
   `CHANGELOG.md` and of the 0016 PLAN; resolve `scripts/gate_common.py` to
   the merged bounds block plus `v0.1.0`'s `test_module` with `3252e76`'s
   three bound lines, dropping the `race_module` and `_outcome` hunk; resolve
   `scripts/test_make_tasks.py` to `TestSetupMarkdownProbe` only; each
   resolution by a one-off Python script in the scratch directory that asserts
   its anchors; `git cherry-pick --quit`; `git diff --cached --name-only`
   equals R30's 18 paths, or stop; `git commit --no-edit`; read the hook's
   message line by line against the diff, and stop if it names content the
   commit lacks. (5) the `[0.1.1]` `CHANGELOG.md` entry, last, as R10 now
   reads: the ping item and `3252e76`'s item under Fixed, the Changed items,
   dated by the tagged commit's own committer date. *Checks added in record
   pass 4, run at step 3:* **R31-A** `git diff --exit-code --stat <commit 4>
   3252e76 -- <R30's 14 paths>` exits 0 with no output; **R31-B** the
   hunks-only script over R30's 4 paths prints no `FAIL`; **R31-C** the name
   list of commit (4) is R30's 18 paths, and `git diff --exit-code v0.1.0
   <tip> -- docs/decisions/0016-PLAN-adopt-go-mcp-lib-in-first-fleet-consumers.md`
   exits 0; **R10** the bullet script finds `3252e76`'s five lines in order
   inside `[0.1.1]` and no `[Unreleased]` heading.
3. **Checks of the content (R1, R2, R7).** `git diff --name-only v0.1.0 HEAD`
   names only R1's files; `git diff v0.1.0 HEAD -- mcp/` equals
   `git diff 53010eb^ 53010eb -- mcp/`; `git diff v0.1.0 HEAD -- go.mod go.sum
   tools/versions.json` is empty (unless R8 (c)); `go doc -all` of `mcp`,
   `protocol`, `transport` and `codec` at `v0.1.0` and at `HEAD`, compared, is
   identical. *Amended 2026-12-19, record pass 2 (R8 ruled (c); R7
   re-decided):* ~~is empty~~ `git diff v0.1.0 HEAD -- go.mod go.sum
   cmd/mcpgen/go.mod fleet/go.mod tools/versions.json` equals
   `git diff 9695072^ 9695072 --` the same paths; the name list is R1's (the
   five of `53010eb`, R24's list, R29's files, `CHANGELOG.md`); `govulncheck
   ./...` at go1.27.5 on `HEAD` exits 0. *Amended 2026-12-20, record pass 4
   (MADR R1, R2, R30):* the name list is 43 paths (R30's 18 added); ~~`git diff
   v0.1.0 HEAD -- mcp/` equals `git diff 53010eb^ 53010eb -- mcp/`~~ `git diff
   v0.1.0 HEAD -- mcp/middleware_bridge.go mcp/ping_params_test.go` equals
   `git diff 53010eb^ 53010eb -- mcp/`, the other changed `mcp/` paths are
   R31-A's five, and no other `mcp/` path changes; the `go doc -all`
   comparison is identical for `protocol`, `transport` and `codec`, and for
   `mcp` differs by exactly the two `Capabilities` comment lines R2 quotes.
4. **Red and green (R3).** On a scratch copy of `v0.1.0` plus only
   `mcp/ping_params_test.go`, and on the branch tip:
   `go test -count=1 -run 'TestLegacyPing|TestAuxiliaryMethodsKeepRejectingAbsentParams|TestMiddlewareRequestAbsentParams' -v ./mcp/`.
   Expected: three failures at `v0.1.0` with the lines in the MADR's facts
   table; six passes at the tip. Any other split stops. *Added 2026-12-20,
   record pass 4 (MADR R32):* on a scratch copy of commit (3) plus only
   `3252e76`'s test changes (`mcp/completed_outcome_test.go`, the
   `TestSetupMarkdownProbe` class, the `test_gate.py` hunk,
   `cmd/mcpgen/lint_runner*_test.go`), and at commit (4):
   `TestCompletedOperationKeepsItsOutcome`, `TestSetupMarkdownProbe`,
   `test_fresh_command_exit_and_environment` and
   `TestRepairA11LintRunnersSerialize` each fail at commit (3) and pass at
   commit (4). Any other split stops.
5. **Plants (R1, R2, R3, R4, R7, R13).** A scratch-copy harness applies each,
   one at a time, prints `FAIL <row>` for any plant not caught, and goes on:
   remove the `ping` case (S1, S2 and the function test fail); widen the
   tolerance to `default` (`TestMiddlewareRequestAbsentParams` fails);
   cherry-pick `2773211` too (the R1 name check fails); add an exported
   function (the R2 comparison differs); a broken link (record check exit 1);
   raise `x/text` (the R7 diff check fails); `go list -m
   github.com/maccavelli/go-mcp-lib@v0.1.9` in the R13 module fails naming
   `v0.1.9`. *Added 2026-12-19, record pass 2:* a scratch `CHANGELOG.md` whose
   `[0.1.1]` date differs from `git show -s --format=%cs HEAD` (R10's date
   check reports it); one more commit on a scratch copy of the tip after the
   gates (R25's SHA comparison reports it); a scratch `tools/versions.json`
   with the floor back at `1.27.0` (R7's diff check fails); under R29 (a), a
   scratch `protocol/coverage.json` with one byte changed (`make
   generate-check` reports it). *Added 2026-12-19, record pass 3 (each seen
   failing on a scratch copy of the tip, never in a tree):* **R24-A:** one byte
   of `go.mod` changed in a scratch copy of the tip, and separately
   `scripts/test_gate.py` added to the 17-path list: `git diff --exit-code`
   exits 1 naming the path (the second form was seen on 2026-12-19 on record
   pass 2's scratch index: exit 1, 3 insertions, 99 deletions); **R24-B:**
   `scripts/cicd_profile.py` from `9695072` added to a scratch copy of the tip
   (`cat-file -e` exits 0 for it and the name-list comparison differs), and
   `.github/workflows/verify.yml` added (`git ls-tree` prints it); **R29:**
   `protocol/coverage.json` removed from a scratch fresh clone of the tip:
   `git ls-files --error-unmatch` exits 1 and `go run . check --repo ../..
   --format json` in `cmd/mcpgen` exits 1 with `prior output missing or
   changed: coverage.json` (the same failure was seen on a fresh clone of plain
   `v0.1.0`, record pass 2). *Added 2026-12-19, text-only fix pass (owner
   ruling "Text-only fix, I re-check (Recommended)"):* **R6 (pre-push
   `ls-remote` gate):** a scratch bare repository standing in for `origin`
   that already holds `refs/tags/v0.1.1`: `git ls-remote --tags <scratch>
   refs/tags/v0.1.1` prints one line, so the gate "prints nothing" fails and
   the phase stops; and a second scratch bare repository holding `main` and a
   branch `release/v0.1`: `git ls-remote --heads <scratch>` lists two heads, so
   the gate "lists `main` only" fails. Each is seen failing on a scratch copy
   at execution, never against `origin`. *Added 2026-12-20, record pass 4
   (MADR R10, R31, R32):* **R31-A** one byte of `mcp/operations.go` changed,
   and separately `scripts/make_tasks.py` added to the 14-path list; **R31-B**
   one extra line in `scripts/gate_common.py`; **R31-C** `tools/cicd-profile.json`
   from `3252e76` added; **R10** the `3252e76` item removed from `[0.1.1]`,
   and separately an `## [Unreleased]` heading added; **R32** the client
   `operationFailure` without its nil check, the `--help` probe restored,
   `timeout=bound` removed from `test_module`, and `.golangci.yml` without
   `allow-serial-runners`, each failing its named test. The R2 plant (an
   exported function added) still makes the comparison differ.
6. **Gates (R8, R9, R20 to R23).** Under R8's answer, on the tip, one heavy run
   per host at a time: `make pre-add-check`, `make check-records`, `make
   markdownlint` on this macOS machine (unwrapped: `make_tasks.py` queues its
   heavy goals through `run-heavy` itself); `run-on-host --need linux --no-wsl
   --with-git -- make pre-add-check check-records markdownlint`; `run-on-host
   --need windows --with-git -- make pre-add-check check-records markdownlint`.
   Then `GOMAXPROCS=2 go test -race -count=50 -run '<the six tests>' ./mcp/` on
   this macOS machine through `run-heavy` and on the Linux machine through
   `run-on-host --need linux --no-wsl --race`. Each exit status is captured
   before any filter; pass is exit 0 with no line beginning `FAIL`. A failure fixed
   later on `main` stops (R20); the crash signature stops with no re-run (R21).
   *Amended 2026-12-19, record pass 2 (R8, R9, R25, R27):* every host runs
   `make setup-network` in its clone first (go1.27.5-built linters inside the
   clone), and each host's goal list becomes `setup-network pre-add-check
   generate-check gate-selftest check-records markdownlint`: on this macOS
   machine unwrapped (`make_tasks.py` queues through `run-heavy`); on the Linux
   machine through `run-on-host --need linux --no-wsl --with-git`; on the
   Windows laptop through `run-on-host --need windows --with-git`. This macOS
   machine also runs `python3 -B scripts/test_r5_review.py` and, under R24
   (a), `python3 -B scripts/test_refresh_generation_pins.py`. All logs name the
   one tip SHA (R25). A failure not caused by the backport is re-run once at
   plain `v0.1.0` under its own pins on this macOS machine to classify it, and
   the phase stops either way (R27). *Amended 2026-12-20, record pass 4 (MADR
   R32 to R36):* `GOMAXPROCS=2 go test -race -count=50 -run
   'TestCommandExitMidCall|TestCompletedOperationKeepsItsOutcome'
   ./internal/contracttest/ ./mcp/` also runs on this macOS machine through
   `run-heavy` and on the Linux machine through `run-on-host --need linux
   --no-wsl --race`. Each failure R33 names must pass on its host. Step 6 does
   not start until R34, R35 and R36 are ruled and any commit or host action
   their rulings add is in place.
7. **Identifiers and disclosure (R12).** Scan the tip's changed files for a
   hostname, account name or real-machine path; run the global disclosure guard
   over the outgoing commits. Report both to the owner with the tip SHA.
8. **Owner step: the pushes (R11, R12).** ~~On the owner's word in that turn:
   `git tag -a v0.1.1` at the gated tip in the scratch clone; push the branch
   and the tag to the GitHub remote URL, each on the owner's word (both may be
   given in one turn). No force. A refusal stops.~~ *Struck 2026-12-19,
   text-only fix pass (owner ruling "Text-only fix, I re-check (Recommended)";
   no decision changes): R6 and R12 ruled tag only; the amendment that follows
   is the current step.* *Amended 2026-12-19, record
   pass 2 (R6, R12, R25, R26):* ~~push the branch and the tag~~ there is one
   push, the tag's. In the turn the owner is asked: `govulncheck ./...` at
   go1.27.5 on the tip exits 0 (R25); `git rev-parse HEAD` equals the SHA the
   gate logs name; `git tag -a v0.1.1 -F <file>` (the committed `[0.1.1]`
   section, R26); the disclosure guard over the tag's ref line, fed from a
   file. On the owner's word in that turn, the coordinator pushes
   `refs/tags/v0.1.1` alone to the GitHub remote URL. No branch is pushed.
9. **Publication checks (R11, R13 to R15).** `git ls-remote --tags origin
   refs/tags/v0.1.1 'refs/tags/v0.1.1^{}'` (two lines; peeled SHA is the tip);
   the R13 reads in an empty scratch module, with R13's one bounded wait;
   `go mod download -json` (R14); `@latest` read once (R15). `gh release list`
   is still empty. Then `git -C <live clone> fetch origin --tags` (no checkout).
10. **Records.** On `main`, this execution record gets the phase's output, pass
    numbered; the MADR's Phase 5 rows are marked tested. duckduckgo's 0019 Phase
    2 entry gate (its Q0) can then be checked by that repository's own stream.
11. **Exit criterion.** No blocker; R1 to R5, R7, R9, R11 to R17 and R20 to R23
    each tested or gated, and R6, R8, R10 and R19 ruled; every plant caught;
    the tag served by the proxy with a checksum-database entry. *Amended
    2026-12-19, record pass 2:* and R24 to R29 tested, gated or ruled; `git
    ls-remote --heads origin` lists `main` only (R6). *Amended 2026-12-20,
    record pass 4:* and R30 to R33 tested or gated, and R34 to R36 ruled and
    their outcomes tested.

## Phase 6 — the outbound half: a link forwards absent params (added 2026-12-20; proposed)

Owner ruling, 2026-12-20, verbatim: "Fix in v0.2.0 via a 0019 phase
(Recommended)". MADR rows L1 to L20. ~~No step runs until L10 and L13 are ruled,
the MADR is accepted again,~~ *(amended 2026-12-20, record pass 7: L10 and L13
are ruled.)* No step runs until the MADR is accepted again, this phase is
approved and the owner says `do phase 6`, and 0024's Phase 4 is committed
(Prerequisites). It lands as its own commit, before 0025's Phase 1 (L12).

0. **Re-ground (read-only).** `git rev-parse HEAD` is 0024's Phase 4 commit
   or a descendant whose log names only records and Scope files of 0024 and
   0025; `git status --porcelain` is empty. Re-read at HEAD:
   `mcp/middleware_bridge.go:17-57` (the optional binding and `paramsAbsent`),
   `:121-143` (`cloneMiddlewareRequest`), `:353-394` (`receivingMiddleware`,
   `ownedNext` at `:363-379`, the clone at `:367`, the wrap at `:369`),
   `:396-422` (`observationMiddleware`); `mcp/middleware.go:40-59` (`wrap`);
   `mcp/dispatch.go:160-162`; `mcp/ping_params_test.go` (the raw-frame
   helper); *(added 2026-12-20, L10)* `middlewareRequest`'s `case "ping"` and
   its `default` branch (`:66-119`). Drift with the same meaning is recorded with its new lines; any
   other drift is a deviation.
1. **Red (L3, L4, L5).** Add `TestLegacyPingThroughLinks` and
   `TestOwnedNextForwardsAbsentParams` to `mcp/ping_params_test.go`. Each
   failure line starts `FAIL`, names its cell (`<link kind>/<params shape>`, or
   the L5 case) and the test goes on. Link kinds: `none`, `use` (one
   `UseMiddleware` pass-through link), `observation` (one `Observation`
   pass-through link), `both`; params shapes `absent`, `null`, `empty`; and
   (L17) `authorize` and `admission` (one pass-through `Authorize` or
   `Admission` link) with `absent` and `null`: sixteen cells. Each installed
   link records the error `next` returned. Expected for each cell: the reply
   is `{"result":{}}` and every recorded error is nil. *(Amended 2026-12-20,
   L10, L19, owner ruling "Cover both in Phase 6 (Recommended)":)* add
   `TestLegacyNotificationThroughLinks`, the same sixteen link-kind and
   params-shape cells for each of `notifications/initialized` and
   `notifications/roots/list_changed` (cell names `<method>/<link kind>/<params
   shape>`; thirty-two cells). A notification has no reply, so each cell sends
   the frame after a legacy `initialize`, then a `ping` with an `id`, and expects
   that `ping` answered `{"result":{}}` and every installed link invoked exactly
   once for the notification with `next` returning nil; the records are read
   after the session is closed and waited for, through a guarded record (no
   sleep, no deadline). The matrix is 48 cells: method × link kind × params
   shape. Amend `TestMiddlewareRequestAbsentParams` (S6's function test): the
   three methods accept absent, null and `{}`; the refused methods it names are
   each first observed rejecting absent params at HEAD.
2. **Run red at HEAD** (`go test -count=1 -run
   'TestLegacyPingThroughLinks|TestLegacyNotificationThroughLinks|TestOwnedNextForwardsAbsentParams|TestMiddlewareRequestAbsentParams' -v ./mcp/`,
   session host, output to a scratch log, exit status captured first).
   Expected: exit 1; the ten cells `use|observation|both|authorize|admission`
   × `absent|null` fail with `-32602` `mcp: protocol error: middleware
   parameters` (for `authorize` and `admission` this confirms L17's
   inference); the six others pass; `zero-forwarded` fails and `value-forwarded` and
   `empty-object-forwarded` pass. *(Amended 2026-12-20, L10, L19:)* and, of the
   thirty-two notification cells, the twenty `use|observation|both|authorize|admission` ×
   `absent|null` cells fail (a `use`, `authorize` or `admission` link is never
   invoked; an `observation` link records `rejected before user middleware`) and
   the twelve others pass; S6's function test fails on the two notifications.
   In all, 30 of the 48 cells are red and 18 are characterization. Any other
   result (including a different result for a notification through `authorize`
   or `admission`, which is inferred) is recorded and stops the phase for the
   owner.
3. **The fix (L1, L2).** In `ownedNext`, when the forwarded
   `request.Parameters()` is the zero value of its type, pass `next` a copy of
   the received go-sdk request with its `Params` as received, and skip
   `cloneMiddlewareRequest`; every other value takes the existing clone. The
   method and parameter-type check at `:364-366` stays first. Nothing else in
   the file changes ~~(and nothing for L10 unless it is ruled (a) or (c), by a
   dated amendment of this step)~~ *(amended 2026-12-20, L10 ruled (a), L18:
   except `middlewareRequest` gains one `case` for `notifications/initialized`
   and one for `notifications/roots/list_changed`, each calling
   `ownedOptionalMiddlewareRequest` beside `case "ping"`; the `default` branch
   and every other case are untouched)*. *Note, 2026-12-20 (pass 2, code
   review): the zero test is limited to `p.JSONValue`, because a zero value of
   any other type encodes and forwarding the received request for it would
   restore what the link removed; and it applies only when the received params
   were also absent (`paramsAbsent(source.GetParams())`), so a link that zeroes
   populated params still fails closed with `middleware parameters` (MADR L1,
   amended).*
4. **Green.** The step 2 command: exit 0, sixteen `ping` cells, thirty-two
   notification cells and three cases pass *(amended 2026-12-20: and S6's
   function test)*. Then `go test -count=1 ./mcp`, exit 0, and S1 to S4 and S6's
   six tests pass.
5. **Plants (L8, L9, L18).** Each on its own scratch copy of the step 3 tree, each
   seen failing with a `FAIL` line, by a harness that prints `FAIL <plant>` for
   a plant not caught and goes on: L8, `ownedNext` re-cloning unconditionally
   (the ten `ping` cells, the twenty notification cells and `zero-forwarded`
   fail with `middleware parameters`); L9,
   `ownedNext` forwarding the received request whatever the link forwards
   (`value-forwarded` fails: the link's value is lost); *(added 2026-12-20, L18)*
   L18-A, both new `middlewareRequest` cases removed (the twenty notification
   cells fail, and S6's function test fails on the two notifications); L18-B,
   only the `notifications/roots/list_changed` case removed (its ten
   link × absent/null cells fail and the ten `notifications/initialized` cells
   pass); S6-wide, the tolerance applied to the whole `default` branch (S6's
   function test fails on the unlisted methods). The Phase 3 plants
   re-run on a scratch copy and are still caught.
6. **Inventory (L15).** ~~Both tests~~ *(amended 2026-12-20: all three tests,
   `TestLegacyPingThroughLinks`, `TestLegacyNotificationThroughLinks` and
   `TestOwnedNextForwardsAbsentParams`,)* under `runtime` in
   `tools/test-inventory.json`, after 0024's entries. Its plant: a scratch
   inventory naming `TestLegacyPingThroughLinksX` makes the test leaf fail
   naming it.
7. **Repeat race (L14).** `GOMAXPROCS=2 go test -race -count=50 -run
   'TestLegacyPingThroughLinks|TestLegacyNotificationThroughLinks|TestOwnedNextForwardsAbsentParams' ./mcp/` on
   this macOS machine through
   `~/.agents/skills/available-dev-hosts/scripts/run-heavy --` and on the Linux
   machine through `scripts/run-on-host --need linux --no-wsl --race`, one at a
   time. Exit 0, no `FAIL` line.
8. **Gates (L16).** On this macOS machine: `make pre-add-check`, `make
   inventory-check`, `make check-records`, `make markdownlint`, unwrapped
   (`make_tasks.py` queues heavy goals through `run-heavy` itself). Exit 0
   each, no `FAIL` line.
9. **Records and staging.** This plan's execution record gets the red, green,
   plant, race and gate output (pass numbered), the MADR's L rows are marked
   tested, and the `docs/README.md` rows are updated. Stage by path:
   `git diff --cached --name-only` equals the Scope of the amendment above plus
   this pair and `docs/README.md`. The owner commits (`git commit --no-edit`).
   The push rides with 0024's Phase 6 `main` push. *Added 2026-12-20 (owner
   ruling on L13, verbatim: "Skip it by SHA, like the pin commit
   (Recommended)"):* this commit is Q in 0024 V35's and 0025 H31's scope check,
   which skips Q by SHA as it skips the 0027 pin commit. `git diff --name-only
   Q^ Q` equals the staged list above (the Scope, this pair and `docs/README.md`:
   `mcp/middleware_bridge.go`, `mcp/ping_params_test.go`,
   `tools/test-inventory.json`, the two 0019 records and `docs/README.md`), and
   the execution record names Q's SHA once the owner has committed. The check's
   text and its plant P60 live in 0024's PLAN Phase 5 step 2.

Exit criterion: no blocker; L1 to L5, L11, L12 and L14 to L20 tested or
checked, L6 and L7 recorded out of scope, L10 and L13 ruled and their outcomes
tested (L10 by the 48-cell matrix and L18's plants; L13 by 0024's Phase 5 step 2
and P60); L8, L9, L15 and L18's plants caught; the owner's commit is an
ancestor of 0024's Phase 5 candidate and a descendant of 0024's Phase 4 commit.

## Rollback

Revert the commit. The change is one file plus a test file, with no migration
and no generated artefact. Reverting restores the rejection of a ping that
carries no params, and with it the gateway-side restart loop for any sub-server
built on this library.

*Amended 2026-12-19 (Phase 5):* before the tag push, Phase 5 is abandoned by
deleting the scratch clone; the live clone and `main` are untouched (R5). After
the tag push nothing is deleted or moved: a published `v0.1.1` is corrected only
by a later patch tag or a retraction (MADR row R16). ~~A pushed release branch is
deleted only by the owner.~~ *Amended 2026-12-19 (R6):* no branch is pushed, so
none is deleted; an unpushed local tag in the scratch clone goes with the clone.
*Amended 2026-12-20 (record pass 5):* Phase 5 was abandoned before any tag or
push, so there is nothing to roll back: the scratch clones are disposable, and
the live clone and `main` were not changed by it.
*Added 2026-12-20 (Phase 6):* before the owner's commit, the staged change is
discarded only on the owner's explicit word. After it, a revert commit
restores the refusal through links (the ten link cells red again); since the
commit precedes 0024's Phase 5, a revert after that phase's candidate exists
voids the candidate's certification (0024 V60).

## Completion Criteria

* S1 to S4 and S6 are pinned by tests that pass; S1 and S2 are shown failing on
  the unmodified tree. ~~S5 has an owner ruling recorded and its matching test.~~
  *Amended 2026-12-19 (R19):* S5 is 0026's criterion, not this plan's.
* Both plants are caught.
* `go test ./...` passes; `make check-records` and `make markdownlint` are clean.
* The execution record below states the commit, the verification output and
  what was not done (tagging, the consumer bump, S5), each by name.
* ~~*Added 2026-12-19:* Phase 5's exit criterion holds: `v0.1.1` is tagged on the
  gated tip, served by the proxy, with a checksum-database entry, and the
  execution record holds its output.~~ *Struck 2026-12-20 (record pass 5,
  "Switch to v0.2.0 (Recommended)"): Phase 5 is withdrawn; the execution record
  states why and what was done before it stopped.*
* *Added 2026-12-20 (record pass 6):* Phase 6's exit criterion holds, and its
  commit is on `main` before 0024's Phase 5 candidate.

## Execution Record

**2026-12-10, Phases 1 to 3, pass 1** (agent: gobble; the owner approved
execution and a commit and push to the default branch for the session).

* Phase 1, red first. `mcp/ping_params_test.go` was written and run on the
  unmodified tree: `TestLegacyPingWithoutParams` and
  `TestLegacyPingWithNullParams` failed with
  `ping rejected: code -32602: mcp: protocol error: canonical request rejected`;
  `TestMiddlewareRequestAbsentParams` failed with
  `ping with absent params: mcp: protocol error: middleware parameters`;
  `TestLegacyPingWithEmptyParams`, `TestLegacyPingWithMetaParams` and
  `TestAuxiliaryMethodsKeepRejectingAbsentParams` passed.
* Phase 2, the fix. `mcp/middleware_bridge.go`: a `ping` case calling
  `ownedOptionalMiddlewareRequest[p.JSONValue]`, `ownedMiddlewareRequestWith`
  (the old body, with an `optional` switch), and `paramsAbsent`.
  `ownedMiddlewareRequest` keeps its behaviour for every other caller. All six
  tests passed.
* Phase 3, plants (each restored and diff-verified). Plant 1, remove the `ping`
  case: `TestLegacyPingWithoutParams`, `TestLegacyPingWithNullParams` and
  `TestMiddlewareRequestAbsentParams` failed. Plant 2, apply the tolerance to
  the whole `default` branch: `TestMiddlewareRequestAbsentParams` failed with
  `resources/subscribe with absent params was accepted`; the wire test did not
  fail, as the deviation below predicts.
* Verification. `go test ./... -count=1` passed for every package on a remote
  windows/amd64 fleet host chosen by the load-aware picker (the contracttest
  package took 70 s); `golangci-lint run ./mcp/...` reported 0 issues;
  `make fmt-check vet`, `make check-records` and `make markdownlint` passed.

Deviations, 2026-12-10:

1. S6 gained a second test. The plan named one wire test. The methods that
   reach the `default` branch are rejected by an earlier layer when their
   params are absent, so a widened tolerance cannot be seen on the wire. The
   plan's own instruction (strengthen the test if the plant is not caught) was
   followed: `TestMiddlewareRequestAbsentParams` calls `middlewareRequest`
   directly. The MADR's S6 row names both.
2. This plan carried a wrong correction about `frameReader` (see Grounding
   Reference). It is fixed and annotated.
3. Phase 4 step 1 found that option (b) is a transport-core design change. The
   proposed design is in the MADR; steps 2 onward wait for the owner.

Not done, each by name: Phase 4 steps 2 to 4 (S5 implementation, awaiting design
approval; *moved to 0026 on 2026-12-19*); tagging a release; bumping `mcp-server-duckduckgo` to a release that
contains this fix; installing the rebuilt sub-server.

**2026-12-19, record pass for Phase 5** (records only; nothing built, nothing
committed, no branch or tag). The owner ruled `v0.1.1`. A read-only dry run on
`git archive` copies in a scratch directory: the simulated cherry-pick
(`git merge-tree`, tree `411b05c`) conflicts in `docs/README.md` only; with
that resolved, `v0.1.0`'s record check exits 0 (exit 1 on a planted broken
link) and Markdown lint reports 0 issues in 49 files; the six ping tests fail
three at `v0.1.0` plus the test file and pass six on the cherry-pick;
`govulncheck` exits 0 at go1.27.5 and 3 at go1.27.4. Found: `v0.1.0`'s gates
require go1.27.4-built linters and go1.27.4 for `make setup`, while the hosts
run go1.27.5 (MADR R8). Open: R6, R8, R10, R19. Phase 5 is not started.

**2026-12-19, record pass 2 for Phase 5** (records only; nothing built,
nothing committed, staged, branched or tagged). Recorded the owner's rulings on
R6 ("Tag only (Recommended)"), R8 ("Backport the 1.27.5 pin move
(Recommended)") and R19 ("Move S5 to a new pair 0026 (Recommended)"), and R10
as the coordinator's default. S5 and Phase 4 moved to the 0026 pair. A scratch
clone, detached at `v0.1.0`, took `git cherry-pick --no-commit 53010eb`
(`docs/README.md` resolved by a one-off script; tree `2910408`) and then
`git cherry-pick --no-commit 9695072`: exit 1, twelve conflicts (ten CI files
`v0.1.0` lacks, `CHANGELOG.md`, `scripts/make_tasks.py`), and
`scripts/probe_output_retention.py` merged but fails to import (`No module
named 'cicd_profile'`). With the ten dropped and `v0.1.0`'s side of the two,
`v0.1.0`'s record check exited 0. `go run . check` in `cmd/mcpgen` exited 1
(`prior output missing or changed: coverage.json`) there and on a fresh clone
of plain `v0.1.0`, which `494cf94` fixed on `main` by tracking the file. Added
rows R24 (open: the pin move's form), R25 (certification shape), R26 (tag
message), R27 (pre-existing gate failures), R28 (consumer `go` line) and R29
(open: fresh-clone generator output). Phase 5 is not started.

**2026-12-19, record pass 3 for Phase 5** (records only; nothing built,
nothing committed, staged, branched or tagged). Recorded the owner's rulings on
R24, verbatim "One adapted backport commit (Recommended)", and R29, verbatim
"Backport 494cf94's fix (Recommended)". MADR rows R24 and R29 are decided; R1
fixes the commit order (`53010eb`, the adapted `9695072`, `494cf94`'s fix, the
`[0.1.1]` entry). Step 2 lists the adapted commit's exact 21 paths from record
pass 2's scratch cherry-pick (17 byte-equal to `9695072`, two pin-hunk paths,
`scripts/make_tasks.py`, `docs/README.md`); checks R24-A (pins byte for byte),
R24-B (no CI file from `9695072`) and R29 (a fresh clone passes the generator
check), and a plant for each, are added to steps 2, 3 and 5. Seen on the
scratch index: the 17-path `git diff --exit-code` exits 0, and exits 1 with
`scripts/test_gate.py` added. No row of the MADR is open. Phase 5 is not
started.

*Phase 5 approved 2026-12-19 (owner: "Accept both; start v0.1.1 (Recommended)"). The v0.1.1 tag push waits for the owner's word in that turn.*

**2026-12-19, Phase 5 execution, pass 1** (builder agent; scratch clone only;
nothing pushed, no tag created, the live clone untouched: `main` at `93a5d1f`,
`git status --porcelain` empty before this entry). Stopped before step 6 on
two deviations, below.

* Step 0. Every probe held: `v0.1.0..53010eb` 12 lines; `merge-tree` one
  conflict (`docs/README.md`); no `.github` at `v0.1.0`; tags `v0.1.0` and
  `fleet/v0.1.0` only; `origin` has no `v0.1.1` and `main` is its only head;
  `gh release list` empty; rulesets `[]`; the proxy's `@v/list` is `v0.1.0`
  (R17); `5fe2224:protocol/coverage.json` is blob `ba81cd7`, SHA-256 equal to
  `v0.1.0`'s manifest line 20. In a probe clone `9695072` after `53010eb`
  gave the recorded twelve conflicts, and with the ten CI paths dropped
  `import probe_output_retention` failed on `cicd_profile`. go1.27.5, Python
  3.14, node 26.13.0, Git and Make on all three hosts; npm 11.20.0 on this
  macOS machine and the Linux machine. On the Windows laptop Git Bash's `npm`
  says 12.1.0, but the `npm-cli.js` beside `npm.CMD`, which `v0.1.0`'s
  `gate_common.run` invokes on Windows, says 11.20.0, so R23 holds. Neither
  remote host has `run-heavy` in its home; `run-on-host` admits the job with
  `DEV_HOST_QUEUE_TICKET` set, so `make_tasks.py` runs it in place (R23).
* Step 2. Four commits on a detached `HEAD` at `v0.1.0`, each by
  `git commit --no-edit`: (1) `3262018` from `53010eb` (tree `2910408`,
  record pass 2's); (2) `509655c` from `9695072`, the 21 paths exactly;
  (3) `e6c9c32` from `494cf94`, `.gitignore` and `protocol/coverage.json`;
  (4) `89d3b05`, the `[0.1.1]` entry dated 2026-12-19, equal to the tip's
  `%cs`. Each cherry-pick's conflict set matched the record.
* Step 3. The name list is R1's (28 paths); the `mcp/` diff equals
  `53010eb`'s; the module-pin diff equals `9695072`'s; `go doc -all` of `mcp`,
  `protocol`, `transport` and `codec` identical; `govulncheck ./...` exit 0.
  R24-A: the 17-path `git diff --exit-code` exit 0; the line-subset check
  holds for `scripts/test_gate.py` and `scripts/test_make_tasks.py`; the
  `make_tasks.py` diff is the one selftest entry. R24-B: `cat-file -e` exit 128
  for all ten paths; `.github` empty. R29: in a fresh clone of the tip the file
  is tracked, not ignored, its hash matches, and `go run . check` exits 0.
* Step 4. `v0.1.0` plus the test file: exit 1, the three recorded failures
  with the recorded lines; the tip: six pass, exit 0.
* Step 5. All 19 plants caught, each on a scratch copy: R3 (both), R1, R2, R4,
  R7 (both), R10, R25, R24-A (both), R24-B (both), R29 (file removed: `go run
  . check` exit 1, `prior output missing or changed: coverage.json`; one byte
  changed: `make generate-check` exit 2), R13 (`v0.1.9` not found), and R6
  against scratch bare repositories (a tag already there: one line; a second
  head: two heads; a control repository passed both gates).
* Step 7, on this tip: the identifier scan of the 28 files, the commit
  messages and the tag-message file found nothing (a control line matched);
  the disclosure guard over the four outgoing commits exited 0.

Deviations, 2026-12-19, awaiting a ruling (step 6 not started, so no gate log
names this tip):

1. Commit messages. After `git cherry-pick --no-commit`, `git commit
   --no-edit` kept git's prepared cherry-pick message: the global hook did not
   write one from the staged diff, which step 2 expects. Commit (2) carries
   `9695072`'s message unchanged, including bullets for changes it does not
   contain (CI matrices, `cicd-profile.json`, a `CHANGELOG.md` `[Unreleased]`
   entry) and a `# Conflicts:` list of the twelve paths; commit (1) carries
   `53010eb`'s message plus `# Conflicts: docs/README.md`. In a throwaway
   clone, `git cherry-pick --quit` before `git commit --no-edit` let the hook
   write an accurate message for the same tree (`9278340`).
2. Tag message. `git tag -a v0.1.1 -F <file>` strips the section's `##` and
   `###` heading lines (git's default `strip` cleanup), so R26's check that
   `git cat-file -p v0.1.1` shows the section text fails; with
   `--cleanup=verbatim` it holds (throwaway clone).

*Ruling on deviations 1 and 2, 2026-12-20 (owner, verbatim): "Rebuild with
accurate messages (Recommended)".* The option read: "Fresh scratch clone,
`cherry-pick --quit` before each commit, assert each tree equals the current
trees, re-run the checks and plants, then the three-host gates and the local
tag. About 15 min plus gates. Record both deviations in the PLAN." Deviation 1:
step 2 runs `git cherry-pick --quit` after each `git cherry-pick --no-commit`,
so the global hook writes every message. Deviation 2: step 8 and R26 tag with
`git tag -a --cleanup=verbatim v0.1.1 -F <file>`.

**2026-12-20, Phase 5 execution, pass 2** (builder agent; a new scratch clone;
nothing pushed, no tag created, the live clone untouched). Stopped in step 2
on two deviations, below; steps 3 to 7 were not run, so no check, plant or gate
log names a pass 2 tip.

* Step 2. Detached at `v0.1.0` (`e63626a`); the hooks path is the global hooks.
  Each cherry-pick's conflict set matched the record, and after `git
  cherry-pick --quit` neither `MERGE_MSG` nor `CHERRY_PICK_HEAD` was left. Each
  staged tree was compared with pass 1's before its commit: (1) `fc0dd84`, tree
  `2910408`, equal; (2) `8567ff9`, tree `9278340`, the 21 paths, equal;
  (3) `80393f6`, tree `0e37a3b`, equal. No message has a `# Conflicts` line, and
  each ends with the hook's `# AI-generated` trailer, as pass 1's hook-written
  commits (3) and (4) did. Commit (4) was staged and not committed.

Deviations, 2026-12-20, awaiting a ruling (the phase's deviations 3 and 4):

1. Commit (4)'s tree differs from pass 1's. R10 dates the `[0.1.1]` section by
   the committer date of the tagged commit, which is now 2026-12-20; pass 1's
   tree `840b2c4` carries 2026-12-19. The staged tree is `959f59a`, and the one
   difference is `CHANGELOG.md` line 15, `## [0.1.1] - 2026-12-19` against
   `## [0.1.1] - 2026-12-20`. The tag message file carries the same date line.
2. Commit (2)'s hook-written message names content the commit lacks. Of its
   eleven bullets, "Collapse equal floor and preferred pins to one compiler in
   CI contract tooling", "Update CI workflow matrices, literals and job names to
   go 1.27.5" and "Add test coverage for the refresher and the deduplicated cell
   matrix" describe the ten CI paths R24 drops; the 21 paths hold no workflow or
   CI contract file. The hook is a language model, so its output varies: pass
   1's probe got an accurate message for the same tree `9278340`.

*Rulings on deviations 3 and 4, 2026-12-20 (owner, verbatim):* deviation 3,
"Accept 2026-12-20 (Recommended)": commit (4) is dated 2026-12-20, and its tree
equals pass 1's except `CHANGELOG.md` line 15; the tag message file carries the
same date, and the tag is made on 2026-12-20. Deviation 4, "Retry the hook
once (Recommended)": reset to commit (1), rebuild commit (2), and run `git
commit --no-edit` once more; if the message again names content the 21 paths
lack, stop with no third try.

*Pass 2, after those rulings (2026-12-20).* The scratch clone was reset to
`fc0dd84` and commit (2) rebuilt: the same twelve conflicts, the same 21 paths,
tree `9278340`, equal to pass 1's. The hook's second message (commit `cb21afd`)
is again inaccurate, and more so: it describes `cicd-profile.json`,
`cicd_profile.py`, `verify_workflow.py`, `cicd_cell.py`,
`probe_output_retention.py`, a `verify.yml` matrix and job name, and a
`CHANGELOG.md` entry under `[Unreleased]`. None of these is in the commit.
Under the ruling the build stopped there with no third try. Commits (3) and
(4) were not rebuilt, the deviation 3 ruling is not yet executed, and steps 3
to 7 and the tag did not run.

Deviation 5, 2026-12-20: across three hook runs on tree `9278340` (pass 1's
probe and pass 2's two tries), one message was accurate and two described
`9695072`'s CI content, probably read from the 0020 record text in the diff.
The hook cannot be relied on to write an accurate message for this commit.
*Ruling, 2026-12-20 (owner, verbatim): "retry one more time i switched
models".* The owner changed the hook's model, and one more hook run for
commit (2) was allowed, with no further try.

*Pass 2, after the deviation 5 ruling (2026-12-20).* The scratch clone was
reset to `fc0dd84` and the commits rebuilt. The hook printed `generating via
together (thinkingmachines/Inkling-2-Small)` for commits (2) to (4).

* Step 2. (1) `fc0dd84`, tree `2910408`; (2) `88b700d`, tree `9278340`, the 21
  paths, its message read line by line against the diff: every bullet names a
  change in the commit, and none names a CI path, workflow or `CHANGELOG.md`;
  (3) `b131699`, tree `0e37a3b`; (4) `9ffb7bb`, tree `959f59a`, the `[0.1.1]`
  entry dated 2026-12-20, equal to the tip's `%cs`. Trees (1) to (3) equal pass
  1's. Tree (4) differs from pass 1's only at `CHANGELOG.md` line 15, the date
  (deviation 3's ruling). The tag message file was regenerated with the same
  date. No message has a `# Conflicts` line.
* Steps 3, 4, 5 and 7 on tip `9ffb7bb` gave the same results as pass 1. The
  name list is R1's 28 paths; the `mcp/` and module-pin diffs equal their
  sources; `go doc -all` is identical for the four packages; `govulncheck` exits
  0; R24-A, R24-B and R29 hold. Red: three failures at `v0.1.0`, with the
  recorded lines. Green: six passes at the tip. All 19 plants were caught. The
  identifier scan found nothing (the control matched), and the disclosure guard
  over the four commits exited 0.
* Step 6, run once on each host; every log names `9ffb7bb`. Each failed:
  * This macOS machine: exit 2. `setup.npm` wants 11.20.0 and got 12.2.3, then
    `setup.conformance` fails because tool identities are unavailable.
    `setup.markdown` exits 2. Every other goal passes, including all three
    modules' unit tests and lint, `generated`, `records`, `markdown`, the
    selftests and `lint-controls`.
  * The Linux machine: exit 2. `setup.markdown` exits 2. `unit.runtime`:
    `TestEraClientLegacyHTTP` fails with `mcp: cancelled: connection
    terminated`. `unit.generator`: `TestRepairA11ActualProduct` fails (its
    nested pre-add run fails `TestCommandExitMidCall/idle` with `connection
    terminated`), and `go test` exits 124.
  * The Windows laptop: exit 2. `setup.markdown` exits 2. `unit.generator`:
    `TestFailedWriteCleanupSparesAReplacedFile` fails with `Access is denied`.
    `test_make_tasks.py`: five errors (`Path.home()`: could not determine home
    directory) and one failure.
* R27 classification, once, at plain `v0.1.0` on this macOS machine (`make
  setup-network`): exit 2, with the same `setup.npm` (12.2.3), `setup.conformance`
  and `setup.markdown` failures, plus the expected go1.27.4 failures. On 2026-12-19,
  step 0 read npm 11.20.0 on this macOS machine. None of the failing files is in
  the backport's diff.
* R20: `3252e76` on `main`, dated 2026-11-30 and not an ancestor of `v0.1.0`,
  fixes three of these failures. It replaces `setup.markdown`'s `--help` probe,
  which exits 2 by design. It makes the contracttest `exit-later` child exit
  after its answer instead of on a timer, the `connection terminated` race. It
  reworks the failed-write cleanup test per platform. The phase stops under R20
  and R27. No race run, tag or push was made.

Deviation 6, 2026-12-20, ~~awaiting a ruling~~ *ruled (below)*: step 6 cannot pass on `v0.1.0` plus
the four commits. Three failures are fixed on `main` by `3252e76`, outside R1's
set. ~~Three are not classified on their own host: Linux `TestEraClientLegacyHTTP`
and the generator timeout, and the Windows `Path.home()` errors in
`test_make_tasks.py`.~~ *(Struck 2026-12-20, record pass 4: all three are now
classified. The generator timeout is `v0.1.0`'s 600 s default bound, which
`3252e76` raises to 1800 s for the generator (MADR R33). `TestEraClientLegacyHTTP`
is 0016's FA38, fixed on `main` by `5856e12` (R34). The `Path.home()` errors
are a test defect still on `main` (R35).)* One is a change on this macOS machine: npm 12.2.3 against
the 11.20.0 pin.

*Ruling on deviation 6, 2026-12-20 (owner, verbatim): "Backport all of
3252e76".* The rejected options were "Backport 3252e76's test/script hunks
only" and "Drop v0.1.1; wait for v0.2.0". MADR rows R30 to R33 record it;
R1's order is five commits, R10's entry gains `3252e76`'s item, and R2's
check allows the two `Capabilities` comment lines. The remaining failures and
the npm difference are the open rows R34 to R36.

**2026-12-20, record pass 4 for Phase 5** (records only; nothing built,
committed, staged, branched or tagged; the live clone untouched). In a scratch
clone of pass 2's build clone: `git merge-tree` and `git cherry-pick
--no-commit 3252e76` on `9ffb7bb` both exit 1 with seven conflicts (content:
`CHANGELOG.md`, the 0016 PLAN, `scripts/gate_common.py`,
`scripts/test_make_tasks.py`; modify/delete: `scripts/cicd_profile.py`,
`scripts/test_cicd_contract.py`, `tools/cicd-profile.json`); on `b131699` the
same six without `CHANGELOG.md`. 14 of `3252e76`'s paths have the same blob at
`3252e76^` and `b131699`, so they are taken whole (R30). Red and green:
`TestCompletedOperationKeepsItsOutcome` fails on `9ffb7bb` plus the test file
(`FAIL answered call lost its result to a later transport failure: <nil> mcp:
transport error: connection terminated`, exit 1) and passes with `3252e76`'s
four `mcp/` sources, with the six ping tests and
`TestTransportFailureIsObservable` (exit 0). `go doc -all ./mcp` then differs
only by two `Capabilities` comment lines (`261a262,263`), so R2's check is
amended. Classified from pass 2's logs and `main`'s records:
`setup.markdown`, the Linux nested `TestCommandExitMidCall/idle`, the Linux
generator exit 124 (`gate_common.run`'s 600 s default) and the Windows
failed-write cleanup test are `3252e76`'s (R33); Linux
`TestEraClientLegacyHTTP` is FA38, fixed by `5856e12` (R34); the Windows
`Path.home()` errors are a test defect still on `main` (R35); npm 12.2.3
replaced 11.20.0 on this macOS machine on the morning of 2026-12-20, and
`main` has the same pin (R36). Added MADR rows R30 to R33 (decided) and R34 to
R36 (open); the MADR is `proposed` again. Phase 5 pass 3 is not started; it is
the phase's third build pass and needs the owner's word.

**2026-12-20, record pass 5: Phase 5 withdrawn** (records only; nothing built,
committed, staged, branched or tagged; the live clone untouched). The owner
ruled, verbatim: "Switch to v0.2.0 (Recommended)". The option read: "Stop
v0.1.1 and record why. Drive go-mcp-lib 0024 P4 and 0025 P0–P3 now, then the
joint gates and tag. ddg 0019 is re-amended so Phase 2 takes v0.2.x (one small
record pass). ddg stays broken until v0.2.0, about a day, unless you turn off
ddg-search meanwhile."

* Why, in short (the MADR's "Withdrawal of `v0.1.1`" holds the evidence):
  `v0.1.0`'s own gates failed on all three hosts for reasons the backport did
  not cause (pass 2, deviation 6); passing them needed the five commits of
  record pass 4, the FA37 and FA38 chain (`7eb634a`, `0eacc8d`, `5856e12`,
  `6927f9b`) and a Windows test fix not yet written on `main`: about ten
  commits and 78 distinct paths before that fix, and a third build pass. All
  eight fix commits named are ancestors of `main`, which `v0.2.0` tags.
* Phase 5 stops at pass 2. Its deviations 1 to 6 stand as recorded; pass 3
  does not run. Not done, each by name: the rebuild of commits (3) to (5) under
  deviation 6's ruling, steps 3 to 9 on a five-commit tip, the race runs of
  R9 and R32, the tag, the push, the publication checks.
* Published: nothing. `git ls-remote --tags origin` lists `v0.1.0` and
  `fleet/v0.1.0` only, and the proxy's `@v/list` is `v0.1.0` only (both read
  2026-12-20). The scratch clones of passes 1 and 2 and of record pass 4 are
  disposable.
* MADR: R1 to R33 marked superseded; R34 and R35 closed by the withdrawal; R36
  closed by the owner's separate ruling, verbatim "Move the pin to npm 12.2.3",
  which [0027-PLAN-move-the-npm-pin-to-12-2-3.md](0027-PLAN-move-the-npm-pin-to-12-2-3.md)
  carries on `main`. The MADR is `accepted` again with no open row. R35's
  Windows test defect remains on `main`; it is reported to the coordinator.
* 0024's MADR gets a dated pointer note; its row V28 stands as written.
* This plan is `implemented`: Phases 1 to 3 met their criteria on 2026-12-10,
  Phase 4 moved to 0026, and Phase 5 is withdrawn.

**2026-12-20, record pass 6 (records only; nothing built, staged or
committed).** The owner ruled, verbatim: "Fix in v0.2.0 via a 0019 phase
(Recommended)". The MADR gains the section "Amendment, 2026-12-20: the
outbound half" (rows L1 to L17) and this plan gains Phase 6; the MADR is
`proposed` with L10 and L13 open, and this plan is `proposed` until Phase 6 is
approved. R35's Windows test defect is now owned by
[0024-PLAN-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md](0024-PLAN-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md)
(owner ruling "Into 0024 Phase 4/5"; 0024 V64).

* Evidence read: the coordinator's probe at `93a5d1f`
  (`<scratch>/gml0025-p0/coord-probe5.log`: with one `UseMiddleware` link or
  one `Observation`, a legacy `ping` with absent or null params is answered
  `-32602` `mcp: protocol error: middleware parameters`; `{}` and the no-link
  server answer `{}`).
* This pass's probes, in a scratch `git archive` copy of `93a5d1f`, two
  throwaway in-package test files, single package on the session host
  (`GOWORK=off GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local go test
  -count=1 -v -run … ./mcp/`), exit 0 each. The first run's pass-through link
  returned a nil result, which closed the session at `initialize`; the link was
  corrected to return `next`'s result and the run repeated, and only the second
  run's output is used. Results: the four link kinds × three shapes for
  `ping` as the MADR's facts say (with both links, only the observation
  link runs; it records `middleware parameters`);
  `notifications/initialized` and `notifications/roots/list_changed` with
  absent or null params are refused before any user link with or without
  links (`Observation` records `rejected before user middleware`), `{}`
  passes, and a later `ping` is answered; a dropped, absent or skipped
  `notifications/initialized` leaves `tools/list` and `resources/list`
  answering the same. Logs: `<scratch>/v020-rec2/probe-optional.log`,
  `<scratch>/v020-rec2/probe-initialized.log`.
* Not done: any edit to source or tests; L3's red is observed again at
  Phase 6 step 2 on the tree itself.

**2026-12-20, record pass 7 (records only; nothing built, staged or
committed).** The owner ruled, verbatim: "Cover both in Phase 6 (Recommended)"
(L10) and "Skip it by SHA, like the pin commit (Recommended)" (L13). Done: MADR
rows L10 and L13 decided; L18 (the two inbound cases and their plants), L19
(`TestLegacyNotificationThroughLinks`, 32 cells) and L20 added; L2, L3, L8, L11,
L14, L15, S6 and the Scope annotated; this plan's Scope, Prerequisites, Phase 6
steps 0 to 7 and 9 and exit criterion amended (matrix 16 to 48 cells, 30 red at
`93a5d1f` and 18 characterization; three tests in the inventory; no file added
to the Scope). 0024 V35 and its PLAN's Phase 5 step 2 and 0025 H31 and its
PLAN's Phase 4 step 2 carry the amended scope check and plant P60. The MADR has
no open row and stays `proposed`, awaiting the owner's acceptance; this plan
stays `proposed` until Phase 6 is approved. Evidence read: pass 6's probe logs
(`<scratch>/v020-rec2/probe-optional.log`, `probe-initialized.log`). Not done:
any edit to source or tests; the 30 red cells are expected from the probe and
are observed at Phase 6 step 2.

*Phase 6 approved 2026-12-20 (owner: "Accept 0019; build v0.2.0 in order (Recommended)").*

**Phase 6, pass 1 (2026-12-20)** (a builder agent; nothing committed; the
coordinator commits this phase as Q, which 0024's scope check skips by SHA, L13).

* Step 0, re-ground. `HEAD` is the v0.2.0 notes commit, a descendant of 0024's
  Phase 4; `git status --porcelain` was empty; the lines named at step 1 held
  (`ownedNext` at `:363`, the clone at `:367`).
* Steps 1 and 2, red at `HEAD` before any edit, in
  `go test -count=1 -run 'TestLegacyPingThroughLinks|TestLegacyNotificationThroughLinks|TestOwnedNextForwardsAbsentParams|TestMiddlewareRequestAbsentParams' -v ./mcp/`:
  exit 1; the ten `ping` cells `use|observation|both|authorize|admission` ×
  `absent|null` fail with `-32602` `mcp: protocol error: middleware parameters`
  (`authorize` and `admission` confirm L17's inference); the twenty
  notification cells of the same link kinds × shapes fail (a `use`, `authorize`
  or `admission` link invoked 0 times; an `observation` link records `rejected
  before user middleware`); `zero-forwarded` fails with `middleware
  parameters`; S6's function test fails on the two notifications. 30 of the 48
  cells red; the 18 others, `value-forwarded` and `empty-object-forwarded`
  green. Log: `<scratch>/gml0019-p6/red-head.log`.
* Step 3, the fix, `mcp/middleware_bridge.go` only: `ownedNext` forwards a copy
  of the received request when the forwarded parameters are a `*p.JSONValue`
  holding the zero value (`zeroJSONValue`, `copiedMiddlewareRequest`), and
  clones every other value as before; `middlewareRequest` gained one `case`
  each for `notifications/initialized` and `notifications/roots/list_changed`.
  The zero test is on `p.JSONValue` alone, not on every parameter type: a zero
  value of another type (for example an empty `PaginatedRequestParams` that a
  link builds to drop a cursor) encodes, so forwarding the received request for
  it would restore what the link removed.
* Step 4, green: the step 2 command exit 0 (sixteen `ping` cells, thirty-two
  notification cells, three cases, S6's function test); `go test -count=1 ./mcp`
  exit 0. Log: `<scratch>/gml0019-p6/green2.log`.
* Step 5, plants, each on a scratch copy by `<scratch>/gml0019-p6/plants.py`
  (prints `FAIL <plant>` for one not caught; none printed): L8 (`ownedNext`
  always clones: the ten `ping` cells, the twenty notification cells and
  `zero-forwarded` fail with `middleware parameters`); L9 (forwards the
  received request always: `value-forwarded` fails, `final handler's Params =
  <nil>`); L18-A (both new cases removed: the twenty notification cells and S6's
  function test on two notifications fail); L18-B (roots case only: its ten
  link × absent/null cells fail, the ten `initialized` cells pass, S6 fails on
  roots); S6-wide (tolerance on the whole `default` branch: S6 fails on
  `resources/subscribe` and `resources/unsubscribe`); Phase 3's plant 1 (the
  `ping` case removed: S1, S2, the `none` cells and the link cells fail).
  Phase 3's plant 2 is S6-wide.
* Step 6, inventory: the three tests appended under `runtime` in
  `tools/test-inventory.json`; `make inventory-check` exit 0. Plant: a scratch
  inventory naming `TestLegacyPingThroughLinksX` made `make_tasks.py --module
  runtime test` exit 1 with `unit.runtime: .../mcp/TestLegacyPingThroughLinksX:
  missing required passing test` (`<scratch>/gml0019-p6/inv-plant.log`).
* Step 7, repeat race, `GOMAXPROCS=2 go test -race -count=50` on the three new
  tests: this macOS machine through `run-heavy`, exit 0, 145.6 s; the Linux
  machine through `run-on-host --need linux --no-wsl --race`, exit 0, 313.5 s;
  no `FAIL` line in either log.
* Step 8, gates on this macOS machine: `make pre-add-check` exit 0 (second run;
  see the deviation note), `make inventory-check`, `make check-records` and
  `make markdownlint` exit 0 (recorded in the hand-back).
* Note, not a plan deviation: the first `make pre-add-check` failed `lint.runtime`
  (staticcheck SA1019) because S6's amended function test named the SDK's
  deprecated `RootsListChangedParams` and `SetLoggingLevelParams`; the
  generator module's `TestRepairA11ActualProduct`, which runs the same pre-add on
  the product, failed with it. The lint gate admits no exclusion (`.golangci.yml`),
  so the test was changed: the roots case uses ping's params type, which the
  function reads only for nil-ness and encoding, and the `logging/setLevel`
  refusal was dropped (`resources/subscribe`, `resources/unsubscribe`,
  `notifications/cancelled` and `notifications/progress` remain). The wire cells
  still use the SDK's own types. Plants and the green run were repeated after
  the change with the same results.
* Not done: staging, committing, the CHANGELOG (L11), and 0024's Phase 5.

**Phase 6, pass 2 (2026-12-20)** (a fresh builder agent; nothing staged or
committed). Fixes one blocker and three minors from the code review of pass 1.
Evidence is in `<scratch>/gml0019-p6b/`.

* Blocker, `ownedNext` (`mcp/middleware_bridge.go`): the zero shortcut tested
  only the forwarded value, so a link that zeroed populated params (a populated
  `ping`, `resources/subscribe` with a `uri`) reached the handler with the
  original params, sharing the source's pointer. The condition is now
  `zeroJSONValue(request.Parameters()) && paramsAbsent(source.GetParams())`.
  MADR L1 amended and step 3 annotated (above).
* Red on pass 1's tree: `TestOwnedNextForwardsAbsentParams` gained the cases
  `zero-on-populated ping` and `zero-on-populated resources/subscribe`
  (expecting `ErrProtocol` `middleware parameters` and no handler call); exit 1,
  both `FAIL ...: reached=true err=<nil>` (`red.log`). Green after the fix
  (`green-new.log`).
* Plant L1-absent-check-removed (`paramsAbsent` condition removed): caught, both
  `zero-on-populated` cases fail. `plants.py` re-run, all seven plants caught
  (L8, L9, L1-absent-check-removed, L18-A, L18-B, S6-wide, Phase 3 plant 1);
  none printed `FAIL <plant>` (`plants.out`). The review's probe on the fixed
  tree: both methods return `middleware parameters`, final handler not reached
  (`probe-fix2.log`).
* Minor: the refused loop of `TestMiddlewareRequestAbsentParams` pins
  `ErrProtocol` and the message. `notifications/progress` is pinned to
  `progress parameters rejected`, its own message from `validateProgress`; the
  others to `middleware parameters`.
* Follow-up: the `logging/setLevel` case is back, with `*sdk.PingParams` as the
  non-deprecated stand-in (the SDK's own type is deprecated; the lint gate admits
  no exclusion). The S6-wide plant now fails on three methods:
  `resources/subscribe`, `resources/unsubscribe` and `logging/setLevel`
  (`plant-S6-wide.log`).
* Gates: the Phase 6 tests and `go test -count=1 ./mcp` exit 0; repeat race
  `GOMAXPROCS=2 -race -count=50` on this macOS machine exit 0 (150 s) and on
  the Linux machine (`run-on-host --need linux --no-wsl --race`) exit 0;
  `make pre-add-check` exit 0 on its second run (the first failed
  `TestRepairA11ActualProduct` with `source changed during qualification`,
  because this record was edited while it ran; no code fault);
  `make inventory-check`, `make check-records` and `make markdownlint` exit 0.

*2026-12-20:* Phase 6 committed as `4effb5c` on 2026-12-20 (commit Q of 0024's
and 0025's scope check).

*2026-12-21, post-release:* Phase 6 shipped in `v0.2.0` (0024 and 0025's release): its commit Q `4effb5c` is on `main` at the certified candidate `bc047aa`; the annotated tag `v0.2.0` (object `b9aa0de`, peeled to `bc047aa`) was pushed at 2026-12-21T21:21:39Z, and the public proxy resolves it (`go list -m` names `github.com/maccavelli/go-mcp-lib v0.2.0`, no `Retracted` field, `@latest` names `v0.2.0`). Phases 1 to 3 and 6 are complete; Phase 4 (S5) moved to 0026 and Phase 5 (`v0.1.1`) was withdrawn, each by name above. Status `implemented` (this repository's PLAN vocabulary; the plan's work is complete).
