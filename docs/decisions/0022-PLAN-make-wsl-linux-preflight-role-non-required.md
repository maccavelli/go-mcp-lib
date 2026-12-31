---
status: implemented
date: 2026-12-13
associated-madr: "0022-MADR-make-wsl-linux-preflight-role-non-required.md"
---

# Implement making the wsl-linux preflight role non-required

Associated MADR: [0022-MADR-make-wsl-linux-preflight-role-non-required.md](0022-MADR-make-wsl-linux-preflight-role-non-required.md)

## Goal

One `make preflight` certifies a receipt for the three hosts (this macOS
machine, the Linux machine, the Windows laptop in native Windows) with no work
sent to WSL, so that
[0020-PLAN-move-go-toolchain-pin-to-1-27-5.md](0020-PLAN-move-go-toolchain-pin-to-1-27-5.md)
can close.

## Scope

In: `tools/cicd-profile.json` (W01, W02, and the description strings at
`:414`, `:416`, `:418`), `scripts/test_cicd_contract.py` (W09),
`tools/acceptance-inventory.json:3020` and `docs/architecture.md:176` (W12,
owner, 2026-12-13: "Correct all five places (Recommended)"), the 0020 MADR and
PLAN annotations, this pair, and its rows in `docs/README.md`.

Out: `scripts/cicd_runtime.py`, `scripts/cicd_profile.py`, `scripts/preflight.py`
(no role-selection option); the WSL-capability analysis; 0016 Phase 6, 0019
Phase 4, any tag; 0020's Phase 3 CI record. Any heavy run on WSL.

Execution waits on: the MADR `accepted`, W12 ruled, this PLAN approved, and the
owner's `proceed` or `do phase N`. The owner commits and pushes.

## Grounding Reference

Re-verify at HEAD before the first edit (Phase 0 step 1); record any drift as a
deviation. All at `16a5623`:

* `scripts/cicd_runtime.py:222-224`: `plan_jobs` plans every `required` role.
* `tools/cicd-profile.json:50-60`: `wsl-linux`, `required`, with a `reason`.
* `scripts/cicd_profile.py:243-249`: `required_cells` skips non-required roles;
  `:90-93` the role validation; `:276-309` `certify`.
* `scripts/preflight.py:224-231`: no option selects roles; `:143-150` the
  distro probe for a planned WSL role.
* `scripts/test_cicd_contract.py:436-438`, `:453`, `:644`, `:669-670`.
* 0020 MADR rows S18 and S33.

## Prerequisites

* The MADR is `accepted` (W12 is ruled).
* This PLAN is approved, and the owner has said `proceed`, `execute the plan`
  or `do phase N`.
* Phase 2 needs the Phase 1 commit by the owner, the three fleet hosts
  reachable through `run-heavy` and `run-on-host`, and no other heavy run queued.

## Implementation Steps

### Phase 0: re-ground

1. At HEAD, read the cited lines and record any drift as a deviation:
   `scripts/cicd_runtime.py:222-224`, `tools/cicd-profile.json:50-60`,
   `scripts/cicd_profile.py:243-249` and `:90-93`, `scripts/preflight.py:224-231`
   and `:143-150`, `scripts/test_cicd_contract.py:436-438`, `:453`, `:644`,
   `:669-670`, and 0020 MADR rows S18 and S33. The tree is clean:
   `git status --porcelain` empty.
2. Run the current `scripts/test_cicd_contract.py` and
   `scripts/test_cicd_receipt.py` unchanged and record exit 0: the baseline.
   (Light; session host.)
3. Read `make inventory-check`'s owner (`scripts/acceptance_inventory.py`) and
   record whether it compares `tools/acceptance-inventory.json:3020`'s
   `expected` text with anything. Read `scripts/cicd_cell.py:97` and
   `scripts/preflight.py:143,170` and record that none needs the role to be
   required (MADR W05).
4. `run-heavy --status` and the fleet queue are empty of other heavy runs.

Exit criterion: every cited line matches or its drift is recorded; baseline
tests exit 0; step 3's two findings are recorded; no blocker.

### Phase 1: the profile and the contract test, red first

1. Red first, on `scripts/test_cicd_contract.py` only: edit `:436` to the three
   roles, `:438` to `3 * 1 * 3`, `:453` to `3 * 2 * 3`, `:644` to assert
   `wsl-linux` is not in `plan_jobs` and `windows-native` is, and rewrite
   `:669-670` on a deep copy with `wsl-linux` set to `required`. Add the
   plants of W09 (P2 stray row refused, P3 reason removed refused, P4 restored
   role with omitted results refused). Run the module: it fails at the
   three-role assertions (P1's state), exit 1, and the failing lines are
   recorded.
2. Edit `tools/cicd-profile.json`: `:58` `deferred`, `:59` the new reason (W01,
   W02), and the description strings of `:414,416,418` to say three hosts with
   WSL deferred (W12). No other byte.
3. Re-run the module: exit 0. Then on a scratch copy, show each plant failing:
   P1 the profile restored to `required`; P2 to P4 with the corresponding
   assertion removed or the profile mutated. Record each failure line. Never on
   the working tree.
4. `python3 -B scripts/cicd_profile.py` validation (the profile validates), then
   `make gate-selftest` and `make inventory-check` through the queue
   (`run-heavy` on the session host; never `run-on-host` to WSL), exit 0 each.
5. Edit `tools/acceptance-inventory.json:3020` and `docs/architecture.md:176`
   to say three hosts with WSL deferred (W12), then run `make inventory-check`
   (exit 0 required; if it compares that text, record a deviation first).
6. `git diff 16a5623 -- tools/cicd-profile.json` shows only the W01, W02 and
   W12 description lines; a case-insensitive `git grep -n "four environment"`
   over the five places returns nothing; `git diff --name-only` names only Scope files (W11, W14).
7. `make check-records` and `make markdownlint`; stage by path; the owner commits.

Exit criterion: no blocker; W01 to W11 each tested; P1 to P4 each seen failing
on a scratch copy and caught; `make gate-selftest` and `make inventory-check`
exit 0; the diff is the Scope files only; commit by the owner.

### Phase 2: one preflight, the three-host receipt, then 0020's close-out

1. At the Phase 1 commit, from this macOS machine and unwrapped (it refuses a
   queued worker), run `make preflight` once, with output to a scratch log and
   `$?` captured before any filter. No other heavy run is scheduled on any
   fleet host meanwhile (W15). Its legs queue themselves: macOS through
   `run-heavy`, the Linux machine and the Windows laptop through `run-on-host`.
   Nothing runs on WSL.
2. Check: exit 0; the log shows exactly three legs and no `wsl` or `--distro`
   line; the receipt certifies 9 `test` cells and 9 `race` cells with the three
   `setup` rows and no `wsl-linux` row (W03, W04). The receipt is younger than
   3600 s when used.
3. 0020 close-out, in 0020's records: S18's check reads the receipt for that
   commit; its Completion Criteria row for S18 and S33 are checked; the PLAN's
   state entry dated that day records the run. 0020's remaining item, Phase 3's CI
   run record, is checked separately by 0020's own step; this PLAN does not
   close it. Then `make check-records` and `make markdownlint`; stage by path;
   the owner commits.
4. This PLAN's status moves to `complete` only when the receipt exists and
   0020's annotation is read back.

Exit criterion: no blocker; `make preflight` exit 0 with a three-leg receipt at
the Phase 1 commit; every state row W01 to W15 checked or marked out of scope
with its reason; 0020's S18 and S33 closed by that receipt; nothing ran on WSL.

## Verification

* The red-first failure of Phase 1 step 1 and each plant's failure line.
* The baseline and final runs of `scripts/test_cicd_contract.py` and
  `scripts/test_cicd_receipt.py`, with exit codes and log paths.
* `make gate-selftest`, `make inventory-check`, `make check-records`,
  `make markdownlint`: exit codes.
* Phase 2's `make preflight` exit code, leg list and receipt cell counts.

## Rollback

Rollout is the owner's commit of Phase 1, then Phase 2's run at that commit, then
the owner's commit of the 0020 close-out. No tag. Rollback is `git revert` of the
Phase 1 commit, which restores `required`; a receipt certified under the reverted
profile is void (MADR W06). The WSL-capability record, not this one, decides when
the role returns (W10).

## Completion Criteria

* [x] Phase 0 exit criterion met.
* [x] Phase 1 exit criterion met: W01 to W11 tested, P1 to P4 caught (commit `c070de7`).
* [x] Phase 2 exit criterion met: three-leg receipt, exit 0, nothing on WSL.
* [x] W12 applied as ruled: four places, not five (deviation 4 and the owner's "architecture.md only (Recommended)"; the MADR's annotation of deviation 4 records it); no row open.
* [x] 0020 S18 and S33 closed by that receipt; annotation read back (0020 MADR rows S18 and S33, 0020 PLAN "State, 2026-12-15").

## Execution record

No phase has run.

### Approval (2026-12-15)

The owner approved this PLAN and said to proceed, verbatim: "do this: One clean option is 0022 first: it's small and a single preflight closes 0020. Phase 9 then edits the profile once, already at three roles.". Phases 0 and 1 start now. Phase 2 follows the owner's commit of Phase 1. 0016 Phase 9 waits for this PLAN's Phase 1 commit.

### Phase 0, pass 1 (2026-12-15)

HEAD `ce43c67`; `git status --porcelain` shows only the staged 0022 records and `docs/README.md`.

Cited lines re-read at HEAD:

* No drift: `scripts/cicd_runtime.py:222-224`; `tools/cicd-profile.json:50-60` (`:58` `required`, `:59` `reason`) and `:414`, `:416`, `:418`; `scripts/cicd_profile.py:90-93`, `:243-249` (the skip is `:248-250`), `:276-309`; `scripts/preflight.py:143`, `:170`, `:224-231`; `scripts/test_cicd_contract.py:436-438`, `:453`, `:644`, `:669-670`; `scripts/cicd_cell.py:97`; `tools/acceptance-inventory.json:3020`; `docs/architecture.md:176`; 0020 MADR S18 and S33 (rows at `:430` and `:445`, S33 already annotated).
* Deviation 1 (moved, same meaning): `scripts/preflight.py` `resolve_distro` is called at `:151` (MADR W04 says `:150`); the guard `if role["environment"] == "wsl" and distro is None` is `:150`. The planned-WSL-role-only meaning holds.
* Deviation 2 (moved, same meaning): `scripts/make_tasks.py` queued-worker refusal is `:182-183` (MADR W15 says `:181-182`), shifted by 0023's one-line change at `:93`. `scripts/test_make_tasks.py` gained 14 lines; no cited line there.
* Deviation 3 (changed meaning, stop for step 5): `tools/acceptance-inventory.json` is generated. `scripts/acceptance_inventory.py:118-123` builds each LC row's `expected` text from the 0002 PLAN verification table (the LC11 row, `docs/decisions/0002-PLAN-build-schema-driven-mcp-framework.md:1654`), and `check_inventory` (`:176-179`) fails when the JSON differs from that build. Editing `:3020` alone makes `make inventory-check` fail, and the true source is a 0002 record, outside this PLAN's Scope. The text also holds no "four environment" string ("Eight baseline environment/compiler cells ... omitted WSL result"). MADR W12's premise that the check "compares owners and counts, not this prose" is false. Phase 1 step 5 is not executed; the owner rules it.

Baseline: `cd scripts && python3 -B -m unittest test_cicd_contract test_cicd_receipt` exits 0, 64 tests OK (log in the session scratchpad). Running with `python3 -m unittest scripts/test_...` from the root exits 1 on import path only; the modules need `scripts/` as cwd.

Step 3: `cicd_cell.py:97` (`profile["roles"][args.role]`) and `preflight.py:143,170` index roles by name and read no applicability; MADR W05 holds. Step 4: `run-heavy --status` shows depth 0, running none, waiting 0.

### Phase 1, pass 1 (2026-12-15), steps 1-4 and 6 done; step 5 held; step 7 not done

Run from `scripts/` (`python3 -B -m unittest ...`); logs are in the session scratchpad.

* Step 1, red first: `scripts/test_cicd_contract.py` edited at `:436`, `:438`, `:453`, `:644`, `:669-670` and a new class `TestWSLRoleDeferred` added (stray row, reason removed, restored role with three-host results, deferred role valid and not planned). Run before any profile edit: exit 1, 52 tests, 7 failures: `test_complete_results_certify` (role set), `test_floor_below_preferred_keeps_two_compilers` (`24 != 18`), `test_shared_laptop_queue_serializes_and_physical_hosts_overlap` (`'wsl-linux' unexpectedly found`), and the four `TestWSLRoleDeferred` tests (`'required' != 'deferred'`, `deferred without a reason` not found, restored-role and stray-row `False is not true`). The rewritten omitted-WSL plant (`:669-670`) passed in red, as it builds its own restored profile.
* Step 2: `tools/cicd-profile.json` `:58` `deferred`, `:59` the new reason, and the `context`, `evidence` and `control` strings of `native.matrix` (`:414`, `:416`, `:418`). No other byte.
* Step 3: `test_cicd_contract` and `test_cicd_receipt`: exit 0. Plants on a scratch copy of the tracked tree (`plants.py` in the scratchpad; never the working tree), control copy exit 0:
  * P1 profile left at `required`: exit 1, 7 failures, among them `AssertionError: 24 != 18 : FAIL three environment cells times two compilers times three modules` and `'wsl-linux' unexpectedly found in {...} : FAIL a WSL job is planned while the role is deferred (0022)`.
  * P2 `unexpected result` refusal removed from `certify`: exit 1, `test_stray_wsl_result_is_refused`: `FAIL a stray WSL result certified`.
  * P3 reason requirement removed from `validate_profile`: exit 1, `test_deferred_role_without_a_reason_is_refused`: `FAIL a reasonless deferred role validated`.
  * P4 `required_cells` made to skip `wsl-linux` even when restored: exit 1, `FAIL omitted WSL result certified` and `FAIL a restored WSL role certified without WSL cells`.
* Step 4: `python3 -B scripts/cicd_profile.py` exit 0, no output. `run-heavy -- make gate-selftest` exit 0 (`pass lint-controls`, 38 s). `run-heavy -- make inventory-check` exit 0 (`55 obligations, 155 definitions, 21 methods, 89 scenarios`), run with `tools/acceptance-inventory.json` unchanged.
* Step 6, in part: `git diff 16a5623 -- tools/cicd-profile.json` shows five changed lines, `:58`, `:59`, `:414`, `:416`, `:418` only. `git diff --name-only` names `scripts/test_cicd_contract.py`, `tools/cicd-profile.json` and this PLAN only. A case-insensitive `git grep -n "four environment"` over the profile, the inventory, `docs/architecture.md` and the contract test returns nothing; the inventory and `architecture.md` never held that string.

Deviation 4 (2026-12-15), stop at step 5: see Phase 0 deviation 3. `tools/acceptance-inventory.json:3020` is the generated copy of the 0002 PLAN LC11 row (`docs/decisions/0002-PLAN-build-schema-driven-mcp-framework.md:1654`); `make inventory-check` fails if only the JSON changes, and the 0002 PLAN is outside this PLAN's Scope. `docs/architecture.md:176` is independent of that check and also not yet edited, so the five places stay as one owner ruling. Resolutions for the owner: (1) recommended, widen W12 and Scope by the 0002 PLAN row `:1654` (a historical record; an annotation or an edit of that row), then regenerate the inventory with `python3 scripts/acceptance_inventory.py --write` and edit `architecture.md:176`; (2) edit `architecture.md:176` only and leave the LC11 text, which describes the 0002 original obligation and not the current profile, with the inventory-check coupling recorded in the MADR; (3) neither, leaving both claims. Doing nothing leaves `architecture.md` stating that WSL qualifies, and the commit of steps 1-4 can still proceed.

Resolution (2026-12-15, owner, verbatim): "architecture.md only (Recommended)". Option 2 applied: `docs/architecture.md:176` now says qualification is the three-host set with WSL deferred; LC11 in the 0002 PLAN and `tools/acceptance-inventory.json` stay unchanged (0002's historical obligation, which holds when the role is restored, plant P4). Four places corrected; Scope's `tools/acceptance-inventory.json:3020` is not edited.

### Phase 1 commit

Committed by the owner as `c070de7` (`chore(cicd): defer wsl-linux preflight role per 0022`).

### Phase 2, pass 1 (2026-12-15)

Step 1: `make preflight` at `c070de7`, from this macOS machine, unwrapped, output to a scratch log. Exit 0, final line `pass preflight`. 3 jobs, 38 leaf launches, 3 reused, wall 2055 s. Legs: this macOS machine (queue 0.0 s, setup 0.541 s, execution 1414 s), the Linux machine (setup 9.431 s, execution 2042 s), the Windows laptop in native Windows (setup 28.178 s, execution 1571 s). Zero log lines containing `wsl` or `--distro`. Evidence directory `.git/go-mcp-cicd/runs/2026-12-15T152731Z-65330`.

Step 2, receipt re-read independently (`.git/go-mcp-cicd/receipts/c070de7b0330769fd279097cd16c024cbc831441.json`):

* `candidate`: commit `c070de7b0330769fd279097cd16c024cbc831441`, tree `faf0e52c52a64931107b796a88ed42e3955c1646`. Started 2026-12-15T15:27:31Z, completed 2026-12-15T16:01:46Z. Every result `go` is `1.27.5`.
* 47 results, all `pass`. Roles: `darwin-session` 27, `linux-standalone` 10, `windows-native` 10. By leaf: `test` 9 (3 per role), `race` 9 (3 per role, `race` true), `setup` 3 (one per role); `vet` 9; `fmt`, `lint`, `coverage` 3 each (darwin-session); `generated`, `inventory`, `records`, `markdown`, `selftest`, `lint-controls`, `conformance`, `scaffold` 1 each (darwin-session). No `wsl-linux` row.
* Top-level `deferred` holds 7 obligation entries (`static.modernize`, `generated.api-baseline`, `generated.wire`, `fuzz.campaigns`, `performance.budgets`, `security.disclosure`, `readiness.qualification-matrix`), each `inapplicable` or `deferred` with a reason; none concerns WSL.
* Age: 211 s at the read (2026-12-15T16:05:17Z against completion 16:01:46Z), under the 3600 s limit. 0020's S18 states no age; S33's ruled check (a) is "that record's receipt for `HEAD`", and the receipt is for `c070de7`, the commit then at HEAD. `d60a8ec`, the later commit, changes records only.

Step 3: 0020 closed out in its own records (MADR rows S18 and S33 annotated "Closed 2026-12-15"; PLAN "State, 2026-12-15"). 0020 stays `in-progress`: Phase 3's CI run record is open and is not closed here.

Step 4: every exit criterion holds and 0020's annotations were read back; W12 is applied to four places by the owner's resolution. Status `implemented` (the records checker's word for complete; `complete` is not an accepted PLAN status). The owner commits.

## Amendment, 2026-12-31: --no-wsl on the native Linux role

Executes MADR row W16 under the owner's ruling of 2026-12-31, "Fix route() to
pass --no-wsl (Recommended)". Scope: `scripts/cicd_runtime.py` (`route()`),
`scripts/test_cicd_contract.py`, this pair and its `docs/README.md` rows.

* Red first: with the new assertions and the old `route()`,
  `TestLC11FleetRunners` exit 1, `FAIL linux-standalone can land on WSL`
  (4 tests, 1 failure).
* Build: `route()` appends `--no-wsl` for a non-WSL role with `need` linux; the
  comment that credited `--race` with avoiding WSL is replaced. Same tests exit 0.
* Run-once plant, on a scratch clone (the repository has no plants file for
  scripts): control exit 0; the `--no-wsl` append removed, exit 1.
* Route proof: `pick-host --need linux --race --no-wsl --dry-run` exit 0, the
  only target and choice is the native Linux host.
* The full `make preflight` is the next host run, after review; not part of this
  pass.
