---
status: implemented
date: 2026-12-21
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
  `scripts/test_cicd_contract.py`.* *Amended 2026-12-21 (red CI fix commit F,
  MADR N16; owner ruling, verbatim: "Install into resolved npm's prefix
  (Recommended)"):* F changes `scripts/make_tasks.py` and
  `scripts/test_make_tasks.py` (both above) and adds `scripts/gate_common.py`,
  whose native-Windows npm resolution (`:70-75`) becomes the shared resolver
  `setup-ci-npm` derives the prefix from, so the two cannot drift. No other
  file is added.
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
* *Added 2026-12-21 (post-release):* the red-CI fix F (`bc047aa`) passed CI's `verify` run 50893549222, all 7 jobs, both Windows jobs included, so `setup-ci-npm`'s install into the resolved npm's prefix is seen on GitHub's runners.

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

### Phase 1, pass 2 (2026-12-20)

*Pass 1 stop (2026-12-20).* Pass 1 stopped at step 0's N8 read-back before
building anything: on both Windows laptops `where npm` found `C:\Program
Files\nodejs\npm` first, and the gate's own path (the `npm-cli.js` beside it)
read 11.20.0, while the owner's `npm install -g npm@12.2.3` had gone to the
per-user `npm` directory (12.2.3, behind it on `PATH`). The owner ruled,
verbatim: "I update Program Files npm (Recommended)". The coordinator ran
`npm install -g npm@12.2.3 --prefix "C:\Program Files\nodejs"` over the elevated
session on both laptops. N8's wording assumed a direct `npm --version` call;
`run-on-host … -- npm --version` cannot start the Windows `.CMD` shim (exit
127), so the Windows read-back runs `node <dir of the first npm.cmd on
where>/node_modules/npm/bin/npm-cli.js --version`, which is the gate's own
resolution (`scripts/gate_common.py:70-75`).

*N8 read-back, pass 2 (this macOS machine, the Linux machine, both Windows
laptops; no install):* `npm --version` 12.2.3 on this macOS machine and on the
Linux machine; on each Windows laptop `where npm.cmd` lists Program Files
first, and the gate's own path reads 12.2.3 (exit 0). Logs: `n8-*.txt` in the
pass's evidence directory.

*Deviation, dated 2026-12-20 (owner ruling, verbatim: "Build in a scratch
clone (Recommended)").* The live checkout holds 0025's uncommitted work
(`mcp/`, docs, `CHANGELOG.md`, `README.md`), which would leak into
`protocol/api.json`, the generated artifacts and the gates if the refresher
ran there. The refresher, the tests and the gates run in a scratch clone of
HEAD (`4effb5c`) instead of the live checkout (step 4's "in the live
checkout"); only 0027's own files are copied back, and the files 0025 also
touches (`docs/README.md` and, were it needed, `CHANGELOG.md`) are held as
hunks for the coordinator to stage.

*Done in the scratch clone.* Step 2 red: `make setup-network` on a clone of
HEAD fails `setup.npm: want 11.20.0; got '12.2.3'` and `setup.conformance`
(this macOS machine). N6 probe: the same clone with only `versions.json:56`
changed passes `setup.npm: 12.2.3` and `setup.conformance` (runner commit
`96a6f94…`, lockfile hash verified). N4 plant: that clone's `make
generate-check` fails (`tools/versions.json: unreviewed-input`). Step 3 pin
applied (line 56 only). N5: the npm case of `test_refresh_generation_pins.py`
red against the unchanged refresher (`tools/versions.json changes more than
the Go pins`), green after `("conformance", "npm")` joined `MASKED_PINS`; the
`node` case refused before and after. N9: the `TestSetupCiNpm` cases and
`test_setup_step_installs_the_pinned_npm_first` red at HEAD, green after
`setup-ci-npm` (leaf `ci-npm`) was added to `Makefile`, `make_tasks.py`,
`tools/cicd-profile.json`, `verify.yml` and `verify_workflow.py`.

*Stop, state found at step 4.* `python3 -B scripts/refresh_generation_pins.py
--base 4effb5c --label 0027` exits 0 with `generation already installed`: it
refreshed `schema/generation-profile.json` and `pins.go` only. `protocol/api.json`
and `protocol/generated-manifest.json` do not change (no generated file's hash
moves, because `go.mod`, `go.sum` and the SDK context are unchanged), so the
refresher writes no `tools/r2-candidate-migration-pre-0027.json` and leaves
`tools/r2-candidate-migration.json` with the old `profile-sha256`
(`42aa9617…`) while `mcpgen check` now reports the new one (`32af0ad1…`).
`make generate-check` exits 0 in the clone. This differs from MADR N4's list
(which assumes api.json, the manifest, the migration record and a new archive
change); the commit's list and the migration record's `profile-sha256` need an
owner decision before the gates, plants and copy-back continue. Not done: the
plants N1, N3, N5-A, N5-B, N9-A to N9-C, the gates (step 8), the copy-back,
step 6's records and step 9's file list.

### Phase 1, pass 3 (2026-12-20)

*Deviation, dated 2026-12-20 (third build pass on Phase 1; owner ruling,
verbatim: "Amend N4; refresh the digest (Recommended)").* Found at step 4 of
pass 2 (above). Decision: MADR N4 is amended (its list is now
`tools/versions.json`, `schema/generation-profile.json`, `cmd/mcpgen/internal/profile/pins.go`
and `tools/r2-candidate-migration.json`; no api.json, manifest or pre-0027
archive), and the refresher's "generation already installed" path also
refreshes the migration record's `profile-sha256` to the profile's new
SHA-256. Scope growth: a change to `scripts/refresh_generation_pins.py` and a
new case in `scripts/test_refresh_generation_pins.py`, both already in the
Scope list under N5; no file outside the Scope list is added, and the
commit's list shrinks by three files (`protocol/api.json`,
`protocol/generated-manifest.json`, `tools/r2-candidate-migration-pre-0027.json`).
Step 4's "the commit's name list is N4's plus…" reads against the amended N4.
New plant N4-B (below).

*Built in the pass-2 scratch clone of `4effb5c` (this macOS machine).*

* **Red then green, N4.** New case
  `test_already_installed_refresh_updates_the_migration_profile_digest`
  (`scripts/test_refresh_generation_pins.py`; `publish` with `run` mocked to
  report no generated-file change): red against the unchanged refresher
  (`FAIL migration profile digest not refreshed`: record still
  `4444…`), green after `refresh_profile_digest` was added to
  `scripts/refresh_generation_pins.py` (6 tests OK).
* **Refresher re-run** (`run-heavy`, exit 0): `generation already installed`;
  `tools/r2-candidate-migration.json` changed one line, `profile-sha256`
  `42aa9617…` to `32af0ad1…`, equal to `shasum -a 256
  schema/generation-profile.json` and to `mcpgen check`'s. `make
  generate-check` exit 0.
* **Defect found and fixed in pass 2's N9 work.** `test_cicd_contract.py`
  failed twice (`unexplained leaf ci-npm: no obligation selects it`): the
  profile's graph rule wants an obligation per leaf. Fixed in
  `tools/cicd-profile.json` (already in Scope) with obligation
  `preparation.ci-npm`; the test passes (52 tests). Two test literals
  `11.20.0` (in `test_make_tasks.py`, `test_refresh_generation_pins.py`) broke
  N3's `git grep` and were replaced by a value read from the fixture and
  `0.0.0`; `git grep -n -F 11.20.0 -- ':!docs'` prints nothing (exit 1).
* **0002 and 0020 notes.** The 0002 PLAN's line 197 carries the dated
  annotation (N3); 0020's MADR S24 carries the dated note (N5, N4).
* **Held hunks.** `docs/README.md` (rows 62 and 63) and, were it needed,
  `CHANGELOG.md` (N10: no line) were not copied: 0025 also edits both. The
  README hunk is in `held-docs-README.hunk.md` in the pass's evidence
  directory.

Commit P's files (sha256 of the real-tree file after copy-back; the two 0027
records are edited in the real tree and hold their digest at hand-back):

| File | sha256 |
| :--- | :--- |
| `tools/versions.json` | `a10debcd22b0e2b4bcb9070443c4e232630a6623dd142f74e30618379691bcb0` |
| `schema/generation-profile.json` | `32af0ad15827bc863fae8e8d9d0fb4ab3ec6c1187ad6b128a6d0b84918cde451` |
| `cmd/mcpgen/internal/profile/pins.go` | `cd9f50307087dfd4b0997931fb0d6947d3040a65355c63f625cec79ea531e786` |
| `tools/r2-candidate-migration.json` | `cf7c7b6788d855189c456a013ae753bc981db0a6c64eef2089dd0b0a0953ffc0` |
| `scripts/refresh_generation_pins.py` | `ab2457aa70f27bbd26cd6d418ebb19bdb15b00c9fedba15ebabcb7f626a2f45b` |
| `scripts/test_refresh_generation_pins.py` | `c0e9696c7d2280aa886d62b4c82b3a7086bb397edcb0e87b87d98bd988418c75` |
| `Makefile` | `46d7f65a814d3185900d422e89dc223b273bb83f524334632faa87134a8a2c63` |
| `scripts/make_tasks.py` | `77ebe9323ce0664374ef39f561ab73676c411265cfa160dd6256ca89cc43e359` |
| `tools/cicd-profile.json` | `08b64b202e045e7b3aab5baf71f1e2ebd3e134f91419b0bfb779fc6292a42e9e` |
| `.github/workflows/verify.yml` | `2c3ca340a7347ff4b4112ed65f61809814635c4217f4f668d60ef10591d1fbd4` |
| `scripts/verify_workflow.py` | `5528c7e7eb0a1e36159f9537f18d531068ac3f0cfe829a60693ef5901929b3f0` |
| `scripts/test_make_tasks.py` | `236a04f63bf91a95e48e1207d82a63bdeab35374b2156d691e91e42e7fe8f596` |
| `scripts/test_verify_workflow.py` | `66fb48c33b03d36bb0a577efb544e642befa83a84e1af1debd56fc86f8f2427c` |
| `docs/decisions/0002-PLAN-build-schema-driven-mcp-framework.md` | `66f67701ad493c45b7cfbedd88e6c98c91de333e0b4b98779793f6170286e4af` |
| `docs/decisions/0020-MADR-move-go-toolchain-pin-to-1-27-5.md` | `cd2fa7a7015a63e20aacf75a581f8c9f001639834bbbd9d2cf6bf4391891e715` |
| the 0027 MADR and PLAN | edited in the real tree |
| `docs/README.md` | held (hunk file) |

`scripts/test_cicd_contract.py` is unchanged. Plants (scratch copies of the
clone; harness `plants.py`; each caught):

| Plant | Result |
| :--- | :--- |
| N1 (`versions.json` 12.2.2) | `FAIL setup.npm: want 12.2.2; got '12.2.3'` |
| N3 (`11.20.0` in `prepare.py`) | `git grep` prints `scripts/prepare.py:4` |
| N4 (pin moved, chain at HEAD) | `make generate-check` exit 2, `unreviewed-input` |
| N4-B (digest update dropped) | new case fails `FAIL migration profile digest not refreshed` |
| N5-A (`conformance.npm` unmasked) | `test_npm_pin_edit_alone_is_accepted` errors, `changes more than the Go pins` |
| N5-B (whole `conformance` masked) | `FAIL node-pin accepted` |
| N9-A (CI refusal removed) | `test_goal_refuses_outside_ci_and_never_calls_npm` errors |
| N9-B (`race` sequence without the goal) | `test_verify_workflow.py` names the gate sequence |
| N9-C (alias dropped) | `test_cicd_contract.py`: `Make goals and profile aliases differ: ['setup-ci-npm']` |

9 of 9 caught. Gates (owner fast-track, 2026-12-20: each gate once, on one
host; the three-host preflight waits for the push), all on this macOS machine,
in the clone:

| Gate | Exit |
| :--- | :--- |
| `make setup-network pre-add-check generate-check gate-selftest check-records markdownlint` (`pass setup.npm: 12.2.3`, `pass setup.conformance`) | 0 |
| `run-heavy -- make conformance` | 0 |
| `make inventory-check` | 0 |
| the four test files, `verify_workflow.py` | 0 |

The gate's two `FAIL vuln.*` lines are the selftest's planted-control output;
the gate's exit is 0. The clone's `check-records` and `markdownlint` read the
clone's HEAD docs; the real tree's records are checked at hand-back.

### Deviation, red CI after the pin commit (2026-12-21)

*Found.* The pin commit reached `origin` with 0024's Phase 6 `main` push
(`5c71651`). Its `verify` run, 50861478776, was red on the two Windows jobs
only: `npm: 11.20.0`, `pass setup-ci-npm.install`, then `FAIL setup-ci-npm:
want 12.2.3; got '11.20.0'`, `FAIL setup.npm: want 12.2.3; got '11.20.0'` and
`FAIL setup.conformance: required tool identities unavailable`. Linux and
darwin passed. `npm install -g` wrote to npm's per-user global prefix while
`PATH` resolves Node's own `npm` first (MADR N9's amendment). The local
preflight had passed because the laptops' Program Files npm was fixed by hand
in Phase 1 pass 2.

*Decision (owner ruling 2026-12-21, verbatim: "Install into resolved npm's
prefix (Recommended)").* MADR row N16: `setup-ci-npm` installs into the
resolved npm's own prefix with `--prefix` and re-checks the same entry point.
Under 0024 V41, 0025's PLAN Phase 5 step 5 and 0024's Phase 6: a red `verify`
run is a fix commit F (this record's, built and staged under this pair,
committed by the coordinator), then 0025's Phases 4 and 5 again. The local
annotated tag `v0.2.0` on `5c71651` was deleted on the owner's word (it was
never pushed). Scope gains `scripts/gate_common.py` (Scope, dated
2026-12-21). Step 5's "The goal is never run on a fleet host" stands.

### Red CI fix (2026-12-21)

*Built in the live checkout at `5c71651` (clean before the build; no other
stream's work in it), on this macOS machine. Nothing staged or committed.*

* **Change.** `scripts/gate_common.py`: the native-Windows npm resolution in
  `run()` (`:70-75` at `5c71651`) becomes `npm_entry` (the entry point the
  gates run), `npm_prefix` (that entry point's prefix by npm's layout; any
  other layout refused) and `native_npm_args` (the Windows translation
  `run()` now calls, unchanged in behaviour), with a `WINDOWS` flag tests
  patch. `scripts/make_tasks.py`: `install_ci_npm` resolves the entry point,
  prints `setup-ci-npm: npm entry point <entry>; --prefix <prefix>`, runs
  `npm install -g --prefix <prefix> npm@<pin>`, fails if `PATH` resolves
  another entry point after the install, then reads `npm --version` as
  before.
* **Red, stage 1** (new cases, both modules unchanged): `python3 -B -m
  unittest test_make_tasks.TestSetupCiNpm`, 8 tests, `FAILED (errors=15)`,
  each `AttributeError: … does not have the attribute 'WINDOWS'`.
* **Red, stage 2** (resolver added to `gate_common.py`, `make_tasks.py`
  unchanged): `FAILED (failures=3, errors=2)`: both layout cases `Lists
  differ: [['npm', 'install', '-g', 'npm@12.2.3'], …] != [[…, '--prefix',
  '<tmp>/…'], …]`; the moved-npm case `0 not greater than 0 : FAIL a moved
  npm passed`; the two refusal cases called `npm` (`StopIteration` from the
  empty result list).
* **Green:** the same 8 tests `OK`; `python3 -B scripts/test_make_tasks.py`
  35 tests `OK` (exit 0); `python3 -B scripts/test_cicd_contract.py` 52 tests
  `OK` (exit 0; it drives `gate_common.run`).
* **Plants** (scratch copies of `scripts/` and `tools/`, harness `plants.py`,
  each caught): N16-A (`--prefix` dropped) fails both layout cases with the
  `Lists differ` message above; N16-B (the re-resolution check removed) fails
  `FAIL a moved npm passed`. 2 of 2 caught.
* **Gates on this macOS machine** (each once, through `run-heavy`, exit
  captured before any filter; no `FAIL` line in any):

  | Gate | Exit |
  | :--- | :--- |
  | `make pre-add-check` (runtime 3172 tests, generator 616 tests, 0 lint issues) | 0 |
  | `make inventory-check` | 0 |
  | `make generate-check` | 0 |
  | `make docs-check` (`pass records`, `pass markdown`) | 0 |
  | `make check-records` | 0 |
  | `make markdownlint` | 0 |

  The three record gates ran before this table's last edit, which changed
  only the three cells above; they are re-run at hand-back.

* **Resolver on real hosts (read-only probe, no install).** This macOS
  machine: entry `<package-manager prefix>/lib/node_modules/npm/bin/npm-cli.js`,
  `--prefix <package-manager prefix>`, equal to `npm prefix -g`: the install lands
  where it did before. The Windows laptop (native, through `run-on-host`):
  entry `C:\Program Files\nodejs\node_modules\npm\bin\npm-cli.js`, `--prefix
  C:\Program Files\nodejs`, while `npm prefix -g` reads the per-user
  `C:\Users\<user>\AppData\Roaming\npm`: the split exists on the laptop
  today, and the derived prefix is the one the coordinator's hand fix used.
* **Windows `make setup-ci-npm setup-network`** (native, `run-on-host --need
  windows --with-git`, exit 2): every `setup.*` line passes, among them `pass
  setup.npm: 12.2.3` (the read now goes through `native_npm_args`) and `pass
  setup.conformance`; `setup-ci-npm` logs `FAIL setup-ci-npm: refused: it runs
  only on a CI runner (CI and GITHUB_ACTIONS must both be true)`, as N9
  requires on a fleet host. The goal was not forced with `CI=true`: that
  would reinstall npm in the laptop's Node directory, which N8, N9 and step 5
  forbid. Its `--prefix` line on a real Windows layout is the probe's above;
  the install itself is seen only in the `verify` run of F.
* **Not done:** 0025's Phases 4 and 5 again (the coordinator's, after F is
  committed); F's `verify` run.

**2026-12-21, post-release (records only).** F (`bc047aa`) is on `main`; CI's `verify` run 50893549222 on it succeeded, all 7 jobs, at 21:12:12Z. `v0.2.0` was pushed at 21:21:39Z (tag object `b9aa0de`, peeled to `bc047aa`). Status `implemented` (this repository's PLAN vocabulary; the plan's work is complete). Follow-ups, not done here: the `not entry.is_file()` leg at `scripts/make_tasks.py:115` has no test (add a Windows-layout case with `npm.cmd` but no `node_modules/npm`); and an open question: the in-place npm upgrade may drop Node's builtin `node_modules/npm/npmrc` (npm 12.2.3's `files` omits it), which could change the runner's later global prefix; no gate runs `-g` after `setup-ci-npm`, so likely harmless.
