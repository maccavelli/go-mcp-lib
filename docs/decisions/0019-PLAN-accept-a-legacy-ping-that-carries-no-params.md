---
status: in-progress
date: 2026-12-19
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
`CHANGELOG.md` entry (R10), in that order (*pass 3, 2026-12-19*). Phase 4 (S5) left this plan for
[0026-PLAN-answer-malformed-params-without-ending-the-session.md](0026-PLAN-answer-malformed-params-without-ending-the-session.md)
(R19: "Move S5 to a new pair 0026 (Recommended)").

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
   R1, R24, R29).* The commits are exactly four, in this order, each by `git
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
   ./...` at go1.27.5 on `HEAD` exits 0.
4. **Red and green (R3).** On a scratch copy of `v0.1.0` plus only
   `mcp/ping_params_test.go`, and on the branch tip:
   `go test -count=1 -run 'TestLegacyPing|TestAuxiliaryMethodsKeepRejectingAbsentParams|TestMiddlewareRequestAbsentParams' -v ./mcp/`.
   Expected: three failures at `v0.1.0` with the lines in the MADR's facts
   table; six passes at the tip. Any other split stops.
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
   at execution, never against `origin`.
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
   the phase stops either way (R27).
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
    ls-remote --heads origin` lists `main` only (R6).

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

## Completion Criteria

* S1 to S4 and S6 are pinned by tests that pass; S1 and S2 are shown failing on
  the unmodified tree. ~~S5 has an owner ruling recorded and its matching test.~~
  *Amended 2026-12-19 (R19):* S5 is 0026's criterion, not this plan's.
* Both plants are caught.
* `go test ./...` passes; `make check-records` and `make markdownlint` are clean.
* The execution record below states the commit, the verification output and
  what was not done (tagging, the consumer bump, S5), each by name.
* *Added 2026-12-19:* Phase 5's exit criterion holds: `v0.1.1` is tagged on the
  gated tip, served by the proxy, with a checksum-database entry, and the
  execution record holds its output.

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
