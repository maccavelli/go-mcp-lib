---
status: accepted
date: 2026-12-20
associated-madr: "0027-MADR-move-the-npm-pin-to-12-2-3.md"
---

# Implement the move of the conformance build's npm pin to 12.2.3

Associated MADR: [0027-MADR-move-the-npm-pin-to-12-2-3.md](0027-MADR-move-the-npm-pin-to-12-2-3.md)

## Goal

`tools/versions.json` pins npm `12.2.3`; `make setup-network` passes
`setup.npm` and `setup.conformance` on this macOS machine, the Linux machine
and the Windows laptop, and in every CI job; the generator identity chain is
refreshed and `make generate-check` holds. The commit lands on `main` before
0024's joint Phase 5.

## Scope

In, each named by a MADR row:

* `tools/versions.json:56` (N1).
* The identity chain (N4): `schema/generation-profile.json`,
  `cmd/mcpgen/internal/profile/pins.go`, `protocol/api.json`,
  `protocol/generated-manifest.json`, `tools/r2-candidate-migration.json`, new
  `tools/r2-candidate-migration-pre-0027.json`.
* The refresh route's files, as N5 is ruled (under N5 (a):
  `scripts/refresh_generation_pins.py`, `scripts/test_refresh_generation_pins.py`,
  and a dated note in 0020's MADR at S24). *Amended 2026-12-20: N5 is ruled
  ("Hybrid: option 1 now, option 3 next (Recommended)"); these three files.*
* The CI files, as N9 is ruled (under N9 (a): `Makefile`, `scripts/make_tasks.py`,
  `.github/workflows/verify.yml`, `scripts/verify_workflow.py`,
  `tools/cicd-profile.json` and their tests; the exact list is fixed when N9 is
  ruled, by amendment). *Amended 2026-12-20: N9 is ruled ("Make goal installs
  pinned npm (Recommended)"); the list is exactly `Makefile`,
  `scripts/make_tasks.py`, `tools/cicd-profile.json`,
  `.github/workflows/verify.yml` (the three "Prepare pinned tools,
  dependencies and the conformance runner" `run:` lines only),
  `scripts/verify_workflow.py`, and the tests `scripts/test_make_tasks.py`
  (added to after 0024 V64's edit), `scripts/test_verify_workflow.py` and
  `scripts/test_cicd_contract.py`.*
* A dated annotation at `docs/decisions/0002-PLAN-build-schema-driven-mcp-framework.md:197`
  (N3).
* This pair and its rows in `docs/README.md`.

Out: the node pin (N2), the conformance commit, lockfile and package pins (N6),
`CHANGELOG.md` (N10), any host installation (N8: done by the owner), every
other source, test, script or workflow file, and any change to 0024's or
0025's files beyond what N13's ruling names. *Amended 2026-12-20:* N13's
ruling changes 0024's and 0025's check text only, and that record edit was made
on 2026-12-20 in their own pairs; this commit touches no 0024 or 0025 file.
The follow-up record that takes tool pins out of the generator's input (N5,
option (c)) is not part of this commit.

## Grounding Reference

Re-verify at HEAD before the first edit (step 0); drift is a dated deviation.
At `93a5d1f`:

* `tools/versions.json:55-56`; `schema/generation-profile.json:33-37`;
  `cmd/mcpgen/internal/profile/pins.go:9`.
* `scripts/prepare.py:49-60` (`verify_prepared`), `:69-80` (offline refusal),
  `:111`, `:113` (`npm ci`, `npm run build`), `:117-118` (the receipt),
  `:251-252` (`setup.npm`).
* `scripts/gate_common.py:70-75` (the Windows `npm-cli.js` resolution).
* `scripts/refresh_generation_pins.py:2-8`, `:38` (`MASKED_PINS`), `:62-71`
  (`masked_pins`), `:95-131` (`plan`).
* `.github/workflows/verify.yml:81-91`, `:134-144`, `:166-176`;
  `scripts/verify_workflow.py:238-300` (`run_goals`, `check_job_steps`,
  `:279-280` the node check). *Added 2026-12-20 (N9):*
  `scripts/verify_workflow.py:30-32` (`SEQUENCES`), `:327-329` (the literal
  `make setup-network` match); `scripts/make_tasks.py:21-29` (`LEAF_GOALS`);
  `tools/cicd-profile.json:229-254` (aliases); `Makefile:6-10`;
  `scripts/refresh_generation_pins.py:2-8`, `:38` (N5).
* GitHub Actions run 49642014806 (seven `pass setup.npm: 11.20.0` lines).
* 0024 PLAN Phase 5 step 2 and 0025 PLAN Phase 4 step 2 (the scope check, N13).

## Prerequisites

* The MADR is `accepted` (N5, N9 and N13 ruled), this PLAN is approved, and the
  owner has said `proceed`, `execute the plan` or `do phase 1`. *Amended
  2026-12-20: N5, N9 and N13 are ruled; the MADR awaits the owner's
  acceptance.* *Amended 2026-12-20, record pass 3: the MADR is `accepted` on
  the owner's ruling, verbatim "Accept, goal name setup-ci-npm (Recommended)";
  this PLAN is `accepted` with it, and execution still waits for the owner's
  `proceed`, `execute the plan` or `do phase 1`.*
* *Added 2026-12-20:* in the phase order for `v0.2.0` (0024's PLAN
  Prerequisites) this commit follows 0024's Phase 4 (which carries 0024 V64's
  Windows test fix and edits `scripts/test_make_tasks.py` first), 0019's
  Phase 6 and 0025's Phases 1 to 3, and precedes the joint Phase 5.
* The live clone is clean (`git status --porcelain` empty) and no phase of 0024
  or 0025 is under way in it: the refresher publishes in the live checkout under
  its heavy-run queue (N11). The coordinator schedules the build between two of
  those phases' commits, and never puts a heavy run of this build on a host
  that another stream's heavy run holds.
* The agent stages; the owner commits (`git commit --no-edit`) and pushes.

## Implementation Steps

### Phase 1: the pin move (one commit)

1. **Step 0, re-ground and read back (read-only, plus a scratch clone).**
   * Re-read every Grounding Reference line at HEAD.
   * **N8 read-back** (no install, no reinstall), each output recorded:
     `npm --version` on this macOS machine; on the Linux machine through
     `~/.agents/skills/available-dev-hosts/scripts/run-on-host --need linux
     --no-wsl -- npm --version` (or `ssh -o BatchMode=yes -o ConnectTimeout=5
     <alias> npm --version`); on the Windows laptop through `run-on-host --need
     windows` (native, never WSL): `npm --version`, and the gate's own path,
     `node "<dir of the first npm.CMD that native where npm finds>/node_modules/npm/bin/npm-cli.js" --version`.
     Every read must be `12.2.3`; any other value stops the build for the owner.
   * **N6 probe.** A fresh scratch clone of HEAD with only `tools/versions.json:56`
     changed to `12.2.3` (by a Python script asserting the anchor once):
     `make setup-network` on this macOS machine through `run-heavy`. Expected:
     `pass setup.npm: 12.2.3`, `pass setup.conformance`, and the lockfile hash
     unchanged after `npm ci` (`verify_source`). A failure stops the build for
     the owner. The same clone's `make generate-check` is expected to fail on
     the unrefreshed chain; that failure is N4's plant, recorded.
2. **Red.** On a scratch clone of HEAD, `make setup-network` on this macOS
   machine fails `setup.npm` with `want 11.20.0; got '12.2.3'` (seen at `v0.1.0`
   in 0019's Phase 5 pass 2; seen again here at HEAD).
3. **The pin.** `tools/versions.json:56` becomes `"npm": "12.2.3"` by a Python
   script that asserts the anchor `"npm": "11.20.0",` occurs once and that the
   file's only changed line is 56 (N1, N2).
4. **The chain (N4, N5).** By the route N5's ruling names. Under N5 (a): the
   refresher change and its test case first (red: the unchanged refresher
   refuses the npm edit with `tools/versions.json changes more than the Go
   pins`; green after), then `python3 -B scripts/refresh_generation_pins.py
   --base <HEAD before the build> --label 0027` in the live checkout under its
   heavy-run queue. Then: the commit's name list is N4's plus the route's,
   N9's and N3's files and `docs/README.md`; the profile's `tools/versions.json`
   `sha256` equals the file's SHA-256; `pins.go:9` equals the profile's SHA-256;
   `schema/sdk-map.json` unchanged; `make generate-check` exits 0.
   *Amended 2026-12-20 (N5 ruled, option (a) now):* the route is N5 (a) as
   written above, with the two test cases N5 names (npm alone accepted; `node`
   still refused) and plants N5-A and N5-B in step 7; 0020's MADR gets its
   dated note at S24.
5. **CI (N9).** As N9's ruling names; the file list is fixed by that ruling.
   *Amended 2026-12-20 (N9 ruled, "Make goal installs pinned npm
   (Recommended)"):* (i) Red first: the new cases of `test_make_tasks.py`
   (the goal refuses outside CI; in CI it installs and checks the pin, with
   `subprocess` mocked) and of `test_verify_workflow.py` (a step running
   `make setup-network` alone is refused) fail against HEAD, which has no
   goal. (ii) Add `setup-ci-npm` to `Makefile`, `scripts/make_tasks.py` (goal,
   leaf, CI refusal; the install from an argument list, never a shell string)
   and `tools/cicd-profile.json`; change the three `run:` lines in
   `.github/workflows/verify.yml` to `make setup-ci-npm setup-network`;
   update `SEQUENCES` and the literal match at `scripts/verify_workflow.py:327-329`.
   (iii) Green: `python3 -B` of the three test files, exit 0 each, and
   `python3 -B scripts/verify_workflow.py` over the committed workflow, exit
   0. The goal is never run on a fleet host.
6. **Records (N3).** The 0002 PLAN's line 197 gets a dated annotation pointing
   to this pair; this pair's statuses and `docs/README.md` rows updated.
7. **Plants.** On scratch copies, a harness prints `FAIL <row>` for any plant
   not caught and goes on: N1 (`versions.json` naming `12.2.2`: `setup.npm`
   fails `want 12.2.2; got '12.2.3'`); N3 (`11.20.0` written into a scratch
   `scripts/prepare.py`: the grep prints it); N4 (the pin moved without the
   refresh: `make generate-check` fails); the plants N5's and N9's rulings add.
   *Amended 2026-12-20:* N5-A (`("conformance", "npm")` removed from
   `MASKED_PINS`: the npm case fails with `tools/versions.json changes more
   than the Go pins`); N5-B (the whole `conformance` object masked: the `node`
   case fails); N9-A (the CI refusal removed: the outside-CI case fails); N9-B
   (`SEQUENCES` without the goal: `test_verify_workflow.py` fails naming the
   sequence); N9-C (the alias dropped from a scratch `tools/cicd-profile.json`:
   `test_cicd_contract.py` fails). N13's plant is 0024's P59, run at 0024's
   Phase 5.
8. **Gates (N12, N14).** One heavy run per host at a time, never WSL:
   `make setup-network pre-add-check generate-check gate-selftest check-records
   markdownlint` on this macOS machine (unwrapped), through `run-on-host --need
   linux --no-wsl --with-git` on the Linux machine and `run-on-host --need
   windows --with-git` on the Windows laptop; `run-heavy -- make conformance` on
   this macOS machine. Exit statuses captured before any filter. Pass is exit 0
   with no `FAIL` line; any failure stops for the owner with its log (0019's
   R35 Windows `test_make_tasks.py` defect is known on `main` and stops the
   Windows leg unless a record has fixed it first). *Amended 2026-12-20:* 0024
   V64 fixes it in 0024's Phase 4, which precedes this commit, so the Windows
   leg is expected to pass; a failure there stops for the owner.
9. **Stage.** Stage by path; `git diff --cached --name-only` equals step 4's
   list. The owner commits. The push rides with 0024's Phase 6 `main` push
   (N11), whose preflight and `verify` run certify this commit too.

Exit criterion: no blocker; N1 to N4, N6 to N8, N10 to N12 and N14 each tested
or gated, and N5, N9 and N13 ruled and their outcomes tested; every plant
caught; the owner's commit is an ancestor of 0024's Phase 5 candidate.
*Amended 2026-12-20:* N5, N9 and N13 are ruled; N5-A, N5-B and N9-A to N9-C
are among "every plant"; N13's outcome is tested by 0024's Phase 5 step 2 and
P59.

## Verification

* The read-back, the probe, the red, every plant and every gate log are pasted
  into the execution record with exit statuses, not summarised.
* `git grep -n -F 11.20.0 -- ':!docs'` prints nothing at the commit (N3).

## Rollback

Before the owner's commit: discard the staged change on the owner's explicit
word. After it and before the push: a revert commit restores 11.20.0 and the
old chain, and every host's `setup.npm` fails again (their npm is 12.2.3).
After the push: a revert commit through the same gates; nothing is deleted.

## Completion Criteria

* Phase 1's exit criterion holds and the execution record holds its output.
* 0024's and 0025's Phase 5 (Phase 4) prerequisite that points here is met.

## Execution Record

*2026-12-20, record pass 1 (records only; nothing built, staged or committed).*
The owner ruled, verbatim: "Move the pin to npm 12.2.3", and later reported,
verbatim: "npm install -g npm@12.2.3 has been run on all hosts." Drafted this
pair with N1 to N15; N5, N9 and N13 are open. Read-only evidence: the pin's
only code line is `tools/versions.json:56`; the profile and `pins.go` hashes
match their inputs at `93a5d1f`; the refresher refuses a non-Go pin change; run
49642014806 logged `pass setup.npm: 11.20.0` in all seven CI jobs. Not done:
the N8 read-back and the N6 probe (step 0 at execution).

*2026-12-20, record pass 2 (records only; nothing built, staged or
committed).* The owner ruled, verbatim: N5 "Hybrid: option 1 now, option 3
next (Recommended)"; N9 "Make goal installs pinned npm (Recommended)"; N13
"Skip the pin commit by SHA (Recommended)". Written in as decided rows, with
the follow-up record line under N5 (not drafted), the five CI-contract files
and three tests under N9, and N13's two-range check; 0024 V35 and 0025 H31
carry the amended check. N12 notes 0024 V64's Windows fix. The MADR has no
open row and stays `proposed` for the owner's acceptance. Read-only evidence
for N9: `verify.yml`'s three "Prepare pinned tools, dependencies and the
conformance runner" steps run `make setup-network` alone (`:90-91`,
`:143-144`, `:175-176`); `SEQUENCES` at `scripts/verify_workflow.py:30-32`;
the literal `make setup-network` match at `:327-329`; `LEAF_GOALS` in
`scripts/make_tasks.py:21-29` and the profile's aliases
(`tools/cicd-profile.json:229-254`), held equal by `test_cicd_contract.py`.

*2026-12-20, record pass 3 (records only; nothing built, staged or
committed).* The owner ruled, verbatim: "Accept, goal name setup-ci-npm
(Recommended)". The MADR and this PLAN are `accepted`; the goal name
`setup-ci-npm` is confirmed in N9 and step 5, and N10 and N11 are accepted as
written. N13's row notes that 0019's Phase 6 commit is skipped by SHA too (0019
L13, "Skip it by SHA, like the pin commit (Recommended)"; 0024 P60); this
commit's list is unchanged. No row is open. Not done: any build; step 0 waits
for the owner's word and the phase order in 0024's PLAN Prerequisites.
