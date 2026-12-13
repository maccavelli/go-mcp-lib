---
status: proposed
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

* [ ] Phase 0 exit criterion met.
* [ ] Phase 1 exit criterion met: W01 to W11 tested, P1 to P4 caught.
* [ ] Phase 2 exit criterion met: three-leg receipt, exit 0, nothing on WSL.
* [ ] W12 applied to all five places as ruled; no row open.
* [ ] 0020 S18 and S33 closed by that receipt; annotation read back.

## Execution record

No phase has run.
