---
status: in-progress
date: 2026-12-28
approved: "2026-12-28, owner: \"Approve and build now (Recommended)\""
associated-madr: "0034-MADR-fix-windows-test-defects-before-v0-3-0.md"
---

# Implement the fix of the Windows test and script defects before v0.3.0

Associated MADR: [0034-MADR-fix-windows-test-defects-before-v0-3-0.md](0034-MADR-fix-windows-test-defects-before-v0-3-0.md)

## Goal

`test_cicd_contract.py`, `test_cicd_receipt.py` and `TestRepairA11BoundedRunner` pass on every supported host, no
wall-clock deadline decides the bounded-runner test, and `scripts/qualify_r2_product.py` selects the gate's linter and
revive. One independent commit lands on `main` before the `v0.3.0` Windows certification.

## Scope

In, each named by a MADR row:

* `scripts/test_cicd_contract.py` (`:63` and the ten direct writes), `scripts/test_cicd_receipt.py` (`:190, :194, :204`
  where they write a Makefile or a file the scaffold reads), and a shared `write_lf` helper (W1, W2).
* `cmd/mcpgen/internal/qualify/runner_test.go` (W3, W4). `runner.go` is not changed.
* `scripts/qualify_r2_product.py:18` and a new `scripts/test_qualify_r2_product.py` (W5), which is added to `SELFTESTS`
  in `scripts/make_tasks.py` so the gate runs it.
* A harness note (W6), carried in this PLAN's Verification section only.
* W7 (ruled in 2026-12-28): `scripts/cicd_scaffold.py` refuses a CRLF Makefile by name; `TestLC02CRLFRefusal`; the 0002
  MADR's dated LC02 amendment.
* W10 (pulled in 2026-12-28): `scripts/cicd_scaffold.py` `_write` writes `newline="\n"`; `TestLC02ApplyWritesLF`.
* PW3c's cancel is covered by a unit test of `commandLog.Write` (`TestRepairA11CommandLogCancelsAtLimit`) in
  `runner_test.go`.

Out: 0029 Phase 3's uncommitted files (`internal/transporthandle/`, `mcp/`), `docs/README.md` (the coordinator lands the
index rows), rows W8 and W9.

## Grounding Reference

At `ce833c0` (`main`), the diagnosis of 2026-12-28: `scripts/test_cicd_contract.py:63`; `scripts/cicd_scaffold.py:65-66`;
`scripts/qualify_r2_product.py:18`; `scripts/gate_common.py:334-335`;
`cmd/mcpgen/internal/qualify/runner_test.go:25, :48, :54, :81`; `runner.go:41, :84-106`. Phase 0 re-verifies them at
`HEAD` before the first edit; drift is a dated deviation.

## Prerequisites

* The MADR is `accepted` (W7 ruled), this PLAN is approved, and the owner has said `proceed`, `execute the plan` or `do
  phase 1`. W1 to W6 do not wait on W7; Phase 1 may begin once W7 is ruled or the owner splits it out.
* A fresh scratch clone of `main` with `make setup-network` run; the live tree's 0029 Phase 3 files stay untouched.

## Implementation Steps

### Phase 0: re-ground (no write)

1. Read each cited line at `HEAD` and record drift: `scripts/test_cicd_contract.py:63, :145, :241, :266, :282, :288,
   :303, :338, :352, :375, :416`; `scripts/cicd_scaffold.py:65-66, :86-88, :170`; `scripts/qualify_r2_product.py:18`;
   `scripts/gate_common.py:334-335, :395-396`; `cmd/mcpgen/internal/qualify/runner_test.go:25, :48, :54, :81`;
   `runner.go:41, :84-106`. Any drift is a deviation entry, not a silent change.
2. Confirm the `write_text` site list with the native search tool over both script files, not from the diagnosis.
3. Confirm `git status --porcelain` shows the 0029 Phase 3 files dirty; the build runs in a scratch clone of `main`, so
   they are not touched. Confirm no `0034-*` file exists other than this pair.
4. Reproduce D1 on this macOS machine with a CRLF-writing stub, so the plant has a failing baseline: exit status and the
   "found 3" text recorded.

Exit criterion: every cited line matches or its drift is recorded; D1's baseline failure shown.

### Phase 1: the fixes with plants (one commit, scratch clone)

Build in a fresh scratch clone of `main`, branch `winfix-p1`, one commit; the live tree is not edited.

1. W1, W2: add `write_lf(path, text)` (`path.write_text(text, newline="\n")`) in a small shared module that both test
   files import; replace `commit_files`'s write and the ten direct Makefile sites; ~~read-modify-write sites read with
   `newline=""`~~ (corrected pass 4: they keep `read_text()`, which already normalises CRLF to LF; the write is
   `write_lf`). Add `FixtureMakefilesAreLF`.
2. W3, W4: in `runner_test.go` add a test-only context type whose `Done` closes when the pid file and the first
   heartbeat both exist (a bounded poll of those files, ended by the hang guard) and whose `Err()` returns
   `context.DeadlineExceeded`; call `runCommandContext` with it; keep the 124 and "qualification command timed out"
   assertions. Derive the two hang guards from `t.Deadline()`. Fail with "helper did not start its child within the
   hang guard" when the guard fires first.
3. W5: pass `GO_MCP_REVIVE: revive_executable(root)` in `scripts/qualify_r2_product.py`; add
   `scripts/test_qualify_r2_product.py` and list it in `SELFTESTS` in `scripts/make_tasks.py`.
3a. W7, W10: the CRLF refusal in `cicd_scaffold._desired` with `TestLC02CRLFRefusal`; `_write` with `newline="\n"` and
   `TestLC02ApplyWritesLF`; each seen red before green. PW3c: `TestRepairA11CommandLogCancelsAtLimit`.
4. Plants, each on a scratch copy of the Phase 1 tree and seen failing (record the failure text):

   | Plant | Break | Expected failure |
   | --- | --- | --- |
   | PW1 | `commit_files` writes `body.replace("\n", "\r\n")` | "found 3" in both script suites; `FixtureMakefilesAreLF` fails |
   | PW2 | one direct site reverted to a CRLF-writing write | its test fails "found 3" |
   | PW3a | fixed 2 s timeout as the decider, helper delayed 3 s before the pid write | "cancellation fixture did not start child" |
   | PW3b | `cancelProcessTree` returns nil without killing | "left a child running" |
   | ~~PW3c~~ | ~~`log.cancel()` removed from `runner.go:41`~~ | ~~the 125 output-limit assertion fails~~ (premise false, see the 2026-12-28 deviation) |
   | PW3c | `log.cancel()` removed from `runner.go:41` | `TestRepairA11CommandLogCancelsAtLimit` fails "cancel called 0 times past the limit, want 1" |
   | PW4 | the marker context never fires | the hang-guard message |
   | PW5 | `GO_MCP_REVIVE` removed from the script | `test_qualify_r2_product.py` names `GO_MCP_REVIVE` |
   | PW7 | the CRLF refusal removed from `cicd_scaffold._desired` | `TestLC02CRLFRefusal` sees "found 3" instead of the named reason |
   | PW8 | `_write` back to `write_text(body)` | `TestLC02ApplyWritesLF` fails "apply wrote a carriage return into Makefile" |

5. Pre-add: `gofmt -l` and golangci-lint over `cmd/mcpgen/internal/qualify`, the repository's pre-add wrapper, then
   `make check-records` and `make markdownlint`; commit only inside an `if` on the check's exit status.

Phase 1 gate (this macOS machine only, per the 2026-12-20 ruling): the two script suites; `go test -count=1
./internal/qualify/` in `cmd/mcpgen`; `env GOMAXPROCS=2 go test -race -count=50 -run '^TestRepairA11BoundedRunner$'`
through `run-heavy` here, and the same on the Linux machine through `run-on-host --need linux --no-wsl --race`. No
Windows run for the commit gate.

Exit criterion: no blocker, every decided row tested, plants PW1 to PW5 caught, race repeat clean.

### Phase 2: certification gates (once, before the `v0.3.0` push)

Run once with the `v0.3.0` host runs (0032 Phase 2), not per commit:

1. The native Windows gate on both laptops, one run per host through `run-on-host --host <laptop> --with-git`, the gate
   named in the MADR's Confirmation, after `make setup-network`; the log names the three files.
2. This macOS machine and the Linux machine: the repository's gate for the same targets.
3. The generator module is run through the gate or with `-timeout 1740s` and both linter variables (row W6); a bare
   `go test ./...` of `cmd/mcpgen` is not a gate.

Exit criterion: all four hosts green with no blocker; any failure is a deviation entry and a stop.

## Sequence in the v0.3.0 release

Recommendation: land Phase 1 as an independent commit on `main` **now, before 0029 Phases 3 to 5 complete and before
0032 Phase 2**. Reasons: it touches only `scripts/` and `cmd/mcpgen/internal/qualify/runner_test.go`, files disjoint from
0029 Phase 3's `internal/transporthandle/` and `mcp/` changes; it can be built in a scratch clone and landed index-first
without disturbing the dirty tree; and 0032 Phase 2's three-host certification and the `v0.3.0` tag need green Windows
gates, so the fix has to be in `main` first. Options: (a) before 0029 Phases 3 to 5, independent (recommended); (b)
after them, which blocks 0032 Phase 2 on the last 0029 phase for no technical reason; (c) folded into 0029 Phase 5,
which mixes unrelated test repairs into a stream-throughput commit. `v0.3.0` includes the commit under any choice.

## Verification

* Per row, the tests and plants in the MADR's state table; the execution record quotes the failure text of every plant.
* **Harness note (W6).** `TestRepairA11ActualProduct` needs `GO_MCP_LINTER` and `GO_MCP_REVIVE`; A13 and the CLI
  child-budget tests need a deadline above go's default 10 minutes. Run `cmd/mcpgen` through the gate, or with
  `-timeout 1740s` and both variables set. The variables' values are never printed in a log.
* The Windows gate's log shows `test_cicd_contract.py`, `test_cicd_receipt.py` and `TestRepairA11BoundedRunner` passing.
* `make check-records`, `make markdownlint`, `go mod tidy` leaving `go.mod` and `go.sum` unchanged.

## Rollback

Test and script change only; no public API, no CHANGELOG line, no consumer note. Rollback is `git revert` of the one
commit: the Windows failures return, nothing else changes.

## Completion Criteria

Every decided row (W1 to W6) tested and its plant caught; Phase 2 green on both Windows laptops, this macOS machine and
the Linux machine; W7 ruled and, if ruled in, built or recorded as declined.

## Execution Record

Approval, 2026-12-28 (owner): "Approve and build now (Recommended)". The MADR is `accepted` the same day with W7 decided.
Each pass of a phase is numbered here; each deviation gets a dated entry.

### Phase 0, pass 1 (2026-12-28)

Re-grounded at `ce833c0` with the native search tool: every cited line matches (`scripts/test_cicd_contract.py:63, :145,
:241, :266, :282, :288, :303, :338, :352, :375, :416`; `scripts/test_cicd_receipt.py:190, :194, :204`;
`scripts/qualify_r2_product.py:18`); no drift. D1 baseline reproduced on this macOS machine at `HEAD` with the scaffold
read from `git show HEAD:scripts/cicd_scaffold.py`: the real Makefile as LF gives `[]`, as CRLF gives "expected one
dispatcher recipe through scripts/make_tasks.py; found 3:". The build ran in a scratch clone of `main`; the live tree's
0029 Phase 3 files were not touched.

### Phase 1, pass 1 (2026-12-28)

Built W1 and W2 (`write_lf`, `TestFixtureMakefilesAreLF`), W3 and W4 (`startedContext` and `hangGuard` in
`runner_test.go`), W5 (`GO_MCP_REVIVE`, `test_qualify_r2_product.py`) and W7 (the CRLF refusal, `TestLC02CRLFRefusal`).
Plants PW1 to PW5 and PW7 were caught except PW3c: removing `log.cancel()` at `runner.go:41` was not caught. Stopped
under the stop rule and put to the owner; nothing committed.

### Phase 1, pass 2 (2026-12-28)

Built `TestRepairA11CommandLogCancelsAtLimit` (PW3c) and `_write` with `newline="\n"` with `TestLC02ApplyWritesLF` (W10),
each red before green: `TestLC02ApplyWritesLF` failed "apply wrote a carriage return into Makefile" on the unfixed
`_write`. Every plant was re-run on scratch copies of the clone, none edited in the tree:

| Plant | Failure seen |
| --- | --- |
| PW1 | `TestFixtureMakefilesAreLF`: "commit_files wrote a carriage return"; the receipt tests fail "scaffold invalid: Makefile has CRLF line endings" |
| PW2 | `TestLC04Idempotence.test_first_application_then_noop` errors on the CRLF Makefile |
| PW3a | "FAIL cancellation fixture did not start child: open .../heartbeat.pid: no such file or directory" |
| PW3b | "FAIL compiler timeout left a child running" |
| PW3c | `TestRepairA11CommandLogCancelsAtLimit`: "cancel called 0 times past the limit, want 1" |
| PW4 | "FAIL helper did not start its child within the hang guard (2s): 124" |
| PW5 | "'GO_MCP_REVIVE' not found in {'GO_MCP_LINTER': 'linter-sentinel'}" |
| PW7 | `TestLC02CRLFRefusal`: the named reason is absent, the "found 3" text appears instead |
| PW8 | `TestLC02ApplyWritesLF`: "apply wrote a carriage return into Makefile" |

(The first PW2 run in pass 2 passed because the new W10 test contained the same line the plant replaces first; the test
was reworded so the plant lands on the LC04 site, and PW2 and PW8 were re-run: both caught.)

### Gates, pass 2 (2026-12-28)

* This macOS machine, `make pre-add-check` through `run-heavy` after `make setup-network`: exit 0 (the first run, before
  setup, failed "pinned linter unavailable", an invocation fault).
* Linux machine (`run-on-host --host <linux-host> --race`): the three script suites, 77 tests OK; `GOMAXPROCS=2 go test -race
  -count=50` of `TestRepairA11BoundedRunner` and `TestRepairA11CommandLogCancelsAtLimit`: ok.
* Native Windows laptop: `test_cicd_contract.py` (56 tests plus the new ones) and `test_qualify_r2_product.py` pass, so
  D1 is repaired for the contract file. **`test_cicd_receipt.py` still fails, 4 failures and 1 error, identical to the
  baseline at `ce833c0`**: the failures were attributed to D1 but have other causes, so the exit criterion is not met
  and nothing is committed. See deviation (e).

### Phase 1, pass 3 (2026-12-28)

Cause (2) was confirmed on the Windows laptop with a scratch directory: a read-only file under a directory removed with
`shutil.rmtree(..., ignore_errors=True)` left the directory ("PROBE ignore_errors left: True"). Built W11
(`preflight.remove_tree`, an `onexc` handler that clears the read-only bit and retries, and prints what it could not
remove; `TestW11ScratchRemoval`) and W12 (`git` helper sends stdin as LF bytes; `TestW12GitStdinIsLF`). New plants, run
on scratch copies, both caught: PW11 fails "read-only directory left the snapshot behind" and "0 != 2" (nothing
reported); PW12 fails because stdin is no longer bytes. PW1 to PW5, PW3c, PW7 and PW8 re-run: all caught. One test
assertion was corrected before its first green run (the unremovable-file report also lists the directory that stays
non-empty, so two entries, not one); no assertion was loosened.

### Phase 1, pass 4 (2026-12-28)

Owner ruling on the code review of `ce27e09`: "Pass 4: fix all (Recommended)". New and amended MADR rows: W11a, W13 to
W16 (see its pass 4 amendment). Fixes, each test seen red before green or red under its plant:

1. `runCommandContext` timeout (review finding 1, W14): `TestRepairA11RunnerAppliesItsTimeout` runs a helper that never
   exits with a 1 ns timeout and a parent cancelled only by the hang guard; no clock decides it.
2. `remove_tree` (finding 2, W11a): open, scandir and lstat failures restore access and re-run the removal of that path
   once; the handler catches everything and records `<path>: <reason>`; a missing path is not a failure.
3. Symlink (finding 3, W11a): access is restored only inside the snapshot, never through a symlink or junction (`lstat`
   first, `follow_symlinks=False` where supported). On Windows `os.chmod` only toggles the read-only flag; the `lstat`
   check skips symlinks there too.
4. Lock (finding 2, W13): `try / except / finally: lock.unlink()` around the snapshot removal.
5. CRLF (finding 4, W16): `_refuse_crlf` names the W7 reason in `inspect` and `rollback`.
6. Cancel wiring (finding 5, W15): `TestRepairA11RunnerCancelsOnTheOutputLimit` with a helper that ignores its failed
   write and never exits.
7. Record text (finding 6): the W2 row and step 1 corrected (`read_text()`, not `newline=""`).

Plants on scratch copies of the clone (`plants34.py` in the session scratch), every one caught; the new ones:

| Plant | Failure seen |
| --- | --- |
| PW13 | `TestRepairA11RunnerAppliesItsTimeout`: "the timeout argument was not applied: the helper ran until the hang guard" |
| PW14a, PW14b | `test_directory_without_the_read_bit_is_removed`: removal reported instead of done |
| PW15 | `test_lock_is_released_when_snapshot_removal_raises` errors; the lock is left |
| PW16 | `test_a_symlink_is_never_chmodded_through`: "448 != 320 ... chmodded through the symlink" |
| PW17 | `test_rollback_names_crlf`: "Makefile changed during application; nothing published" |
| PW18 | `test_inspect_names_crlf_when_there_is_no_managed_section`: reported `missing` |
| PW19 | `TestRepairA11RunnerCancelsOnTheOutputLimit`: "the output limit did not cancel the command" (PW3c is now also caught here) |

PW1 to PW5, PW3c, PW7, PW8, PW11 and PW12 re-run: all caught (PW3a "did not start child"; PW3b "left a child running"; PW4 "did not
start its child within the hang guard"; PW5 names `GO_MCP_REVIVE`; PW7 "found" text instead of the reason; PW8 "apply
wrote a carriage return"; PW11 four `TestW11ScratchRemoval` failures; PW12 "stdin went through text mode").

Deviation found by the Windows gate, fixed in the same pass (a test fault, not production): two of the new tests
asserted POSIX behaviour. The "cannot be restored" test assumed mode `0o300` makes a directory unreadable (Windows has
no read bit), and the symlink test compared the mode to a literal `0o500` (Windows reports `0o555`). The first now skips
where `os.listdir` of the sealed directory succeeds; the second compares to the mode the host reports. No assertion was
loosened on a host where it applies.

Gates, pass 4:

* This macOS machine, `make pre-add-check` through `run-heavy`: exit 0; `make check-records` and `make markdownlint`: exit 0.
* Linux machine (`run-on-host --host <linux-host> --race --with-git`): the three script suites, 87 tests OK;
  `GOMAXPROCS=2 go test -race -count=50` of the four runner tests: ok.
* Native Windows laptop: the three script suites, 87 tests OK (1 skipped: the unreadable-directory report test, where the
  host has no directory read bit); the four runner tests at `-count=5`: ok. The first Windows run failed those two tests
  (the deviation above); the second passed.

### Phase 1, pass 5 (2026-12-28)

Owner's word: "Pass 5: add the test (Recommended)". Delta-review finding: the guard in `remove_tree.restore` that keeps
cleanup inside the snapshot (W11a) had no test; with it removed, a `0o300` snapshot root made cleanup chmod its parent.

* `TestW11ScratchRemoval.test_access_is_never_changed_outside_the_snapshot`: a `0o300` snapshot root under a `0o755`
  parent; after `remove_tree` the parent's mode is unchanged and the root is removed. It skips by host behaviour (the same
  `os.listdir` probe as the report test), so it is skipped on Windows and as root.
* PW20 (guard removed) added to `plants34.py`: caught, `test_access_is_never_changed_outside_the_snapshot` fails
  "cleanup changed access outside the snapshot".
* W11a row: dated note on the host-behaviour skip.

Gates, pass 5:

* This macOS machine, `make pre-add-check` through `run-heavy`: exit 0.
* Linux machine (`run-on-host --host <linux-host> --with-git`): the three script suites, 88 tests OK.
* Native Windows laptop (`run-on-host --host <windows-laptop> --no-wsl --with-git`): the three script suites, 88 tests OK
  (2 skipped: the two host-behaviour skips, no directory read bit).
* Plants PW1 to PW20: all caught.

### Deviations (open)

* 2026-12-28 (e), CLOSED in pass 3. Ruling (owner): "Pass 3: fix both in 0034 (Recommended)". W11 and W12. Original
  entry: `test_cicd_receipt.py` on Windows fails for causes other than CRLF fixtures. (1)
  `test_prepush_input_forms` (`:219`) passes `git mktag` its stdin through `subprocess.run(..., text=True)`, which writes
  `\r\n` on Windows, and `git mktag` exits 128. (2) Four tests assert that `mcp-preflight-*` snapshots are removed;
  `scripts/preflight.py:203` calls `shutil.rmtree(scratch, ignore_errors=True)`, which on Windows leaves the tree when it
  holds read-only files, so the snapshot stays. (2) is a production defect; (1) is a test helper. Awaiting the owner.

### Deviations

* 2026-12-28 (a): PW3c's premise was false. The row said removing `log.cancel()` at `runner.go:41` makes the 125
  assertion fail. It does not: the helper process exits by itself when its output pipe breaks, so the cancel cannot be
  observed through it. Ruling (owner): "Unit test of the log writer (Recommended)". `TestRepairA11CommandLogCancelsAtLimit`
  asserts `cancel` is called on the write past a limit of 4 and not at the limit, with no helper. W3 and PW3c are amended
  in the MADR.
* 2026-12-28 (b): the scaffold's real apply (`cicd_scaffold._write`) wrote the Makefile with `Path.write_text`, so a real
  apply on Windows wrote CRLF, which W7 now refuses. Not in 0034's rows. Ruling (owner): "Pull into 0034 (Recommended)".
  New row W10, step 3a, plant PW8, in the same phase; the 0002 LC02 amendment records it.
* 2026-12-28 (c): `write_lf` lives in `scripts/test_cicd_contract.py`, which `test_cicd_receipt.py` already imports for
  `commit_files`/`fixture_repo`, not in a new shared module as Phase 1 step 1 said: one fewer file, same single helper.
  `test_cicd_receipt.py:190, :194, :204` write receipt and journal JSON the scaffold does not parse as a Makefile, so
  they are unchanged; `commit_files` carries the fixture Makefiles that file uses.
* 2026-12-28 (d): `test_qualify_r2_product.py` is added to `SELFTESTS` in `scripts/make_tasks.py`, which Phase 1's scope
  did not list. Without it the gate never runs the new W5 test.
