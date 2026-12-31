---
status: accepted
date: 2026-12-13
decision-makers: repository owner
consulted: "this repository at 16a5623; the owner's rulings of 2026-12-13 quoted below; 0020-MADR-move-go-toolchain-pin-to-1-27-5.md rows S18 and S33"
informed: "go-mcp-lib 0016 (FR01 scope pause, FR61); the future WSL-capability record"
---

# Make the wsl-linux preflight role non-required so one preflight certifies three hosts

## Context and Problem Statement

[0020-MADR-move-go-toolchain-pin-to-1-27-5.md](0020-MADR-move-go-toolchain-pin-to-1-27-5.md)
cannot close: its row S18 needs a certified `make preflight` receipt, and its
row S33 (open) records that no receipt can be certified while WSL is out of
test rotation. The cause is the profile, not the host. At `16a5623`:

* `tools/cicd-profile.json:50-60` marks the `wsl-linux` role
  `"applicability": "required"`.
* `scripts/cicd_runtime.py:222-224` (`plan_jobs`) plans one job for every role
  whose `applicability` is `required`, so `make preflight` sends a leg to WSL.
* `scripts/cicd_profile.py:243-249` (`required_cells`) skips a role only when
  its `applicability` is not `required`, so a receipt must hold that role's
  cells or `certify` (`:276-309`) reports them missing.
* `scripts/preflight.py:224-231` takes no option that selects roles; the only
  switch is the profile.
* `scripts/test_cicd_contract.py:436-438` pins four roles and `4 * 1 * 3`
  `test` cells, and `:669-670` pins "omitted WSL result certified" as a
  failure.

Owner rulings of 2026-12-13. Host names are replaced by descriptions in
brackets, because this repository commits no host name.

1. On closing 0020: "Small record: WSL role non-required (Recommended)". The
   option text read: "A separate go-mcp-lib record marks wsl-linux
   non-required (with the reason: WSL out of rotation pending its analysis), so
   one preflight certifies a three-host receipt ([this macOS machine, the Linux
   machine, the Windows laptop in native Windows]); then 0020 closes on it."
2. The standing ruling on WSL: "we need to figure out what we can test on the
   wsl, since race obviously is not going to work. i am not going to keep fixing
   that laptop's hardware in scope of anything, it is what it is, so we will
   need to figure out what we can use the wsl to test vs what to avoid running
   on it. this is a different scope of work, requires its own analysis and
   research, and until that happens just run tests on the windows laptop [host]
   in native windows, the linux [host] host, and this macos laptop."
3. Scope: go-mcp-lib was "resumed for this move only" (the fleet move;
   [0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md](0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md)
   row FR01, which keeps 0020's WSL leg paused). The owner approved widening
   that scope for this record alone.

This record decides the profile change and its contract test. It decides
nothing about what WSL may run; that is the future WSL-capability record.

## Decision Drivers

* 0020 needs a certified receipt on the three hosts the owner named, and no
  fourth.
* No work may be sent to WSL while it is out of rotation (ruling 2).
* A role that returns later must come back by one reviewed edit, not by
  rebuilding what was removed.
* The change is one profile value and its test; the tooling that reads the
  profile stays as it is.

## Considered Options

* Set `wsl-linux` to a non-required `applicability` with a reason, and change
  the contract test with a plant (owner's ruling 1).
* Add a role-selection option to `scripts/preflight.py` and run it with the
  three roles.
* Delete the `wsl-linux` role from the profile.
* Close 0020 without a receipt, on the legs already held (0020 S33 option b).

## Decision Outcome

Chosen option: "Set `wsl-linux` to a non-required `applicability` with a
reason, and change the contract test with a plant", because the owner ruled it
("Small record: WSL role non-required (Recommended)"), because the profile
already supports it (`scripts/cicd_profile.py:90-91` accepts any non-`required`
role that carries a `reason`; `required_cells` and `plan_jobs` already skip it),
and because it keeps the role's definition, so restoring it is one value.

### State table

| ID | Condition | Status and outcome | Check that pins it |
| :--- | :--- | :--- | :--- |
| W01 | The `wsl-linux` role's `applicability` | decided (owner, ruling 1): `tools/cicd-profile.json:58` changes from `required` to `deferred`. The role's other fields stay (platform, environment, physical, route, need, `race: false`, `session: false`). `deferred` is the profile's existing word for work a later record owns (obligations, `:450-499`); the validator accepts any non-`required` value with a reason | `scripts/test_cicd_contract.py::TestLC08HonestReadiness::test_complete_results_certify` (W09) |
| W02 | The reason | decided (owner, ruling 1: "with the reason: WSL out of rotation pending its analysis"): `reason` (`:59`) is replaced by a text that names the ruling and the future WSL-capability record, and keeps the existing statement that WSL is not a race environment. The schema allows it (`cicd_profile.py:30` lists `reason` as an optional role field; `:90-91` requires it when not required), so no schema change | `validate_profile` returns no error on the real profile; a copy with the reason removed is refused, `roles.wsl-linux: deferred without a reason` (`:90-91`) |
| W03 | What the receipt certifies | decided: `required_cells` (`cicd_profile.py:248-250`) skips the role, so a receipt holds the three remaining roles: `test` 3 roles by 1 compiler by 3 modules = 9 cells (6 after 0016 Phase 9 removes the `fleet` module), `race` on the same 3 roles by 3 modules = 9, `setup` once per role, and the session leaves on the macOS role only. No `wsl-linux` row | W09's assertions on `required_cells` and `certify` |
| W04 | What `make preflight` then dispatches | decided: `plan_jobs` (`cicd_runtime.py:222-224`) returns three jobs: the macOS role through `run-heavy`, the Linux role through `run-on-host --need linux --race` (amended 2026-12-31, W16: plus `--no-wsl`), the Windows role through `run-on-host --need windows --race` (`cicd_runtime.py:174-187`). No job carries `--distro`, and `resolve_distro` is never called (`preflight.py:150` calls it only for a planned WSL role), so WSL is not even probed. The Windows laptop's one native queue holds one job | `test_shared_laptop_queue_serializes_and_physical_hosts_overlap` (W09): `wsl-linux` is absent from `plan_jobs`, `windows-native` is present |
| W05 | A role marked non-required but still listed | decided: the role stays in `roles`, so routing and environment checks can still be exercised for the day it returns. A result row for it in a receipt is refused as `unexpected result` (`cicd_profile.py:307-308`), so a stray WSL result cannot ride in a certified receipt. `preflight.py:143,170` and `cicd_cell.py:97` index `profile["roles"]` by name and need no applicability | W09's plant (a `wsl-linux` row added to passing results is refused); `test_routes_pin_roles_without_private_identifiers` still passes unchanged |
| W06 | A receipt from the older profile | decided: refused. `cicd_receipt.py:176-177` compares the receipt's profile hash with the candidate's committed profile and reports "policy changed"; the profile is also a policy input (`tools/cicd-profile.json` in `receipt.policy-inputs`). A receipt certified under four required roles is therefore void under this change, and one certified after it holds no WSL cell. No migration; none is needed, because no receipt exists for 0020 (0020 S18: "Not held: ... a certified receipt") | `scripts/test_cicd_receipt.py::test_changed_policy_inputs_tools_and_tampering_fail` (case `changed-policy`, `:312-323`); Phase 2's receipt is produced after the profile commit |
| W07 | Native Windows on the Windows laptop | decided: unchanged. `windows-native` stays `required`, `physical` the laptop, `route` fleet, `need` windows, `race` true. Native Windows is the only role that runs on the laptop in this record's evidence. The change removes the WSL job that shared that queue, so the laptop runs one job, not two in turn | `test_complete_results_certify` (roles set contains `windows-native`); Phase 2's `windows-native` leg result |
| W08 | The race leaves | decided: unchanged. The three native roles keep `race: true` and their 9 race cells at the preferred Go; WSL never held a race cell (`cicd_profile.py:92-93` still refuses `race` on a WSL role, and `test_cicd_contract.py:440-441` already asserts the race roles exclude it). ~~`--race` on the Linux and Windows legs still keeps them off WSL~~ (struck 2026-12-31, W16) | `test_complete_results_certify` race assertion; `test_routes_pin_roles_without_private_identifiers` (`--race` on both fleet roles) |
| W09 | The contract test | decided (owner, ruling 1: "`scripts/test_cicd_contract.py:436-438` changes with it"): red first. `:436` asserts the roles `{darwin-session, linux-standalone, windows-native}` and `:438` asserts `3 * 1 * 3` (message "three environment cells times one compiler times three modules"); `test_floor_below_preferred_keeps_two_compilers` (`:453`) asserts `3 * 2 * 3`. `:669-670` (omitted WSL result certifies) is rewritten on a deep copy with `wsl-linux` set back to `required`, so the omitted-result plant survives for the day the role returns. `:644` (`physical["wsl-linux"]`) becomes an assertion that the plan holds no WSL job. Plants, each seen failing on a scratch copy: P1 the profile left at `required` (the three-role assertion fails); P2 a `wsl-linux` row appended to passing results (refused, `unexpected result`); P3 the reason removed (refused, W02); P4 `wsl-linux` restored to `required` in a copy, with the three-host results (refused, `missing result`) | `make gate-selftest`; P1 to P4 shown failing |
| W10 | How the role becomes required again | decided (owner, ruling 2): the future WSL-capability record decides it, and its build flips `applicability` back to `required` and rewrites `reason`, with W09's restored-role plant as its contract test. Nothing here restores it: no flag, environment variable or expiry. This record decides nothing about what WSL may run | W09 P4 keeps the required-again path tested |
| W11 | No other profile change | decided (owner's row): `roles`, `leaves`, `aliases`, `go`, `receipt`, `fleet` and the other obligations are byte-identical to `16a5623` apart from W01, W02 and the three description strings of W12 (`:414`, `:416`, `:418`: description text only, no field, key or value that code reads). No change to `scripts/cicd_runtime.py`, `scripts/cicd_profile.py` or `scripts/preflight.py`: no role-selection option is added | `git diff 16a5623 -- tools/cicd-profile.json` shows only those lines; `git diff --name-only` names no other script |
| W12 | Prose that names four environments | decided (owner, 2026-12-13): "Correct all five places (Recommended)". `tools/cicd-profile.json:414` ("native windows/amd64 and WSL linux/amd64"), `:416` ("four environment cells times one compiler times three modules") and `:418` ("omitted WSL plants") describe the `native.matrix` obligation; `tools/acceptance-inventory.json:3020` and `docs/architecture.md:176` ("supplemented by WSL") say WSL qualifies. All five are rewritten to say three hosts (this macOS machine, the Linux machine, the Windows laptop in native Windows) with WSL deferred (0022). W11 permits these description strings only. The five are in scope and in Phase 1 | `make inventory-check` exit 0; `git diff 16a5623` on the profile shows only `:58`, `:59` and these three description lines; a `git grep -n -i "four environment"` over the five places returns nothing |
| W13 | 0020's S33 and S18 | decided: S33 closes in 0020 by annotation that points at this record (done in the same change as this record: 0020 MADR row S33 and the S18 check, the amendment note, and the PLAN's state). 0020's own closure waits for this record's build and one `make preflight` on the three hosts (Phase 2). 0020's other open item, Phase 3's CI run record, is 0020's own and is not closed here | `make check-records`; the annotations name this record by full filename |
| W14 | Scope | decided (owner, ruling 3): this record is an owner-approved widening of the 0016 FR01 pause, for this record alone. Phase 6, 0019 Phase 4, a new root tag and the WSL-capability analysis stay paused | the PLAN's scope; `git diff --name-only` for the build names only the files in the PLAN's Scope |
| W15 | Heavy runs | decided: Phase 2's single `make preflight` runs from the macOS machine, unwrapped (it refuses a queued worker, `scripts/make_tasks.py:181-182`), and its legs queue themselves through `run-heavy` and `run-on-host`; the coordinator schedules no other heavy run on any fleet host meanwhile. Phase 1's suite checks that are heavy go through `run-heavy` on the session host or `run-on-host`. Nothing runs on WSL, and no `--distro` is passed | the preflight log shows three legs and no `wsl` line; `run-heavy --status` before the run |
| W16 | Keeping the native Linux role off WSL | decided (owner, 2026-12-31: "Fix route() to pass --no-wsl (Recommended)"): `route()` adds `--no-wsl` to the `run-on-host` call of a non-WSL role whose `need` is `linux`, and keeps `--race` for race admission and its memory floor. The Windows and macOS roles' calls and a WSL role's `--distro` call are unchanged. The assumption that `--race` keeps a run off WSL (W08) is struck | `test_routes_pin_roles_without_private_identifiers`: `--no-wsl` on `linux-standalone` and on no other role |

### Row W12: options as put to the owner

Decided 2026-12-13, option (a): "Correct all five places (Recommended)". The
options follow as history.

* (a) *Recommended:* correct all three in the build: the three strings of
  `tools/cicd-profile.json:414,416,418` (three environments, "WSL out of
  rotation (0022)"), the `acceptance-inventory.json:3020` expected text and
  `docs/architecture.md:176`. Cost: two files beyond the profile and the test,
  and `make inventory-check` must still pass, which Phase 0 checks (the
  inventory compares owners and counts, not this prose, if the check at Phase 0
  shows so; otherwise a deviation is recorded first). The statements are true
  afterwards.
* (b) Correct only the three profile strings, which the gate itself carries as
  its evidence claim, and leave the inventory text and `architecture.md` as a
  follow-up. Cost: two stated claims about WSL stay false until another change.
* (c) Leave all prose and rely on `reason`. Cost: the profile's evidence line
  keeps saying "four environment cells" while a receipt holds three; a reader
  cannot tell from that line which is true.

Annotation, 2026-12-15, deviation 4: four places are corrected, not five. The
three strings of `tools/cicd-profile.json` and `docs/architecture.md` are
rewritten. `tools/acceptance-inventory.json:3020` is generated from the LC11 row
of `0002-PLAN-build-schema-driven-mcp-framework.md` (`scripts/acceptance_inventory.py:118-123`,
checked at `:176-179`), so it cannot change alone, and LC11 is 0002's historical
obligation, which holds again when the role is restored (plant P4). Both are kept
unchanged. Owner, verbatim: "architecture.md only (Recommended)". The premise
above that the inventory check ignores this prose was false.

## Consequences

* Good, because one `make preflight` can certify a receipt, so 0020 can close.
* Good, because nothing is sent to WSL, and its distro is not probed.
* Good, because the role keeps its definition and a reviewed one-value edit
  restores it, with a plant that keeps that path tested.
* Bad, because while the role is deferred no gate qualifies the WSL
  environment; the owner has ruled that acceptable until the analysis exists.
* Bad, because a receipt certified before the profile commit is void (W06);
  none exists for 0020.
* Neutral, because the change touches one profile value, one reason, five
  description strings and one test.

### Confirmation

Phase 1 is confirmed when W01 to W09 and W12 pass (`make inventory-check` exit 0) and P1 to P4 are seen failing. The
record is confirmed when one `make preflight` at the profile commit exits 0 with
a certified receipt of three legs, and 0020's annotation is read back.

## Pros and Cons of the Options

### Non-required with a reason, and a contract-test change

* Good, because it is the owner's ruling and needs no tooling change.
* Good, because the role and its routing tests remain.
* Bad, because the contract test, and perhaps prose (W12), change with it.

### A role-selection option in `preflight.py`

* Good, because the profile would not change.
* Bad, because a receipt is certified against the profile (`certify`), so a
  receipt from fewer roles than the profile requires still fails; the option
  would also need a profile change or a weaker certify, a tooling change the
  owner did not choose.

### Delete the role

* Bad, because routing and substitution tests for the role would be deleted,
  and returning it means rebuilding them.

### Close 0020 without a receipt

* Bad, because no receipt certifies it, and `make preflight` stays unable to
  exit 0 for any record here (0020 S33 option b).

## More Information

* Plan: [0022-PLAN-make-wsl-linux-preflight-role-non-required.md](0022-PLAN-make-wsl-linux-preflight-role-non-required.md).
* 0020's rows S18 and S33 and its amendment of 2026-12-13 hold the evidence
  chain; this record annotates, and does not rewrite, them.
* The grounding lines above are at `16a5623` and are re-checked in Phase 0.

## Acceptance (2026-12-15)

On 2026-12-15 the owner accepted this record, approved its PLAN and set its order against go-mcp-lib 0016 Phase 9, verbatim: "do this: One clean option is 0022 first: it's small and a single preflight closes 0020. Phase 9 then edits the profile once, already at three roles.". This record is built before 0016 Phase 9. Phase 9 then edits the profile once, with `wsl-linux` already deferred and three required roles, and its test cells go from 9 to 6 when `fleet/` leaves (W03).

## Amendment, 2026-12-31: the native Linux role passes --no-wsl

W04 and W08 rested on `--race` keeping a run off WSL. That is no longer true: a
WSL distro has held race admission since 2026-12-26, and `pick-host --dry-run`
with `--need linux --race` chose a WSL distro over the native Linux host twice.
`environment_errors` would then fail the leg as an environment substitution,
after the run.

Owner ruling, 2026-12-31, verbatim: "Fix route() to pass --no-wsl
(Recommended)". Row W16 decides it. This widens W11 for that one change to
`scripts/cicd_runtime.py`. The same assumption appears in the dated execution
entries of 0016
([0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md](0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md),
row FR07); those record what was run then and are not rewritten.
