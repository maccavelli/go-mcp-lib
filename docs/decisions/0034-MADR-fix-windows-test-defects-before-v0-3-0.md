---
status: accepted
date: 2026-12-28
decision-makers: repository owner (accepted 2026-12-28; rulings quoted under "Owner rulings")
consulted: "the 2026-12-28 Windows diagnosis (scratch clones of this repository at `ce833c0` and `33a2053`, run on the native Windows laptop with the heavy-run queue); `scripts/test_cicd_contract.py`, `scripts/test_cicd_receipt.py`, `scripts/cicd_scaffold.py`, `scripts/qualify_r2_product.py`, `scripts/gate_common.py`, `cmd/mcpgen/internal/qualify/runner_test.go` and `runner.go`; the 0032 PLAN's Phase 1 pass 1 gates table; the 0020 and 0024 PLANs' notes on the gate-selected linter"
informed: "the 0029 stream (Phases 3 to 5 still to land) and the 0032 stream (Phase 2 certification and the v0.3.0 tag)"
---

# Fix the Windows-only test and script defects before v0.3.0

## Context and Problem Statement

The 0032 PLAN's Phase 1 pass 1 stopped on the native Windows laptop with gates it could not attribute: it recorded that
whether they fail at `33a2053` "is not shown". The 2026-12-28 diagnosis ran them at `33a2053` and at `ce833c0`: the
failures are pre-existing and are not caused by the go-sdk bump. Three are real defects in tests or scripts; the rest are
invocation faults. `v0.3.0` cannot be certified on Windows while the defects stand, because the release gate runs these
files.

### Owner rulings

* 2026-12-28, asked what should happen to the Windows generator test failures, which fail on Windows even before the
  go-sdk bump: "Fix before v0.3.0".
* 2026-12-28, W7 (should the scaffold refuse a Makefile with CRLF line endings by name instead of "found 3"): "Refuse by
  name (Recommended)".
* 2026-12-28, accepting the record and building: "Approve and build now (Recommended)".
* 2026-12-28, PW3c (the cancel on output limit cannot be observed through the helper process): "Unit test of the log
  writer (Recommended)".
* 2026-12-28, the scaffold's real apply writes the Makefile with `Path.write_text`, which writes CRLF on Windows, the
  very input W7 refuses: "Pull into 0034 (Recommended)" (row W10).

### Defects, with evidence

| # | Defect | Where | Pre-existing evidence |
| --- | --- | --- | --- |
| D1 | Fixture Makefiles are written with `Path.write_text`, which translates `\n` to `\r\n` on Windows. `cicd_scaffold._logical_lines` joins a continuation only on backslash-LF, so the two tab-led continuation lines of the `.PHONY` list count as recipes: "expected one dispatcher recipe through scripts/make_tasks.py; found 3". | `scripts/test_cicd_contract.py:63` (`commit_files`, also used by `test_cicd_receipt.py` through `fixture_repo`) and direct Makefile writes at `:145, :241, :266, :282, :288, :303, :338, :352, :375, :416`; `scripts/cicd_scaffold.py:65-66` | `test_cicd_contract.py`: 3 failures and 5 errors of 56; `test_cicd_receipt.py`: 4 failures and 1 error of 16. The same 8 and 5 at `33a2053` and at `ce833c0`. On this macOS machine a probe gives `[]` for the real Makefile as LF and the exact "found 3" error as CRLF. `.gitattributes` (`* text=auto eol=lf`) keeps the real checkout LF, so only Python-written fixtures are CRLF. |
| D2 | `TestRepairA11BoundedRunner` decides by the wall clock: a 2 s timeout races the helper's start and its pid-file write. If the timeout fires first, `runCommandContext` kills the tree and returns 124 and the test fails reading the absent pid file. The 5 s bound at `:81` has the same shape for the output-limit leg (124 instead of 125). | `cmd/mcpgen/internal/qualify/runner_test.go:48` (timeout), `:25` (pid write), `:54` (failure), `:81` | Failed on the 8-CPU Windows laptop at `33a2053` ("cancellation fixture did not start child", 3.29 s) during the generator module's parallel run. 10 of 10 pass on the idle 32-CPU laptop; a planted 5 ms timeout still passes there (the Windows kill lands about 1.5 s after the timeout fires), so the failure needs a helper that takes about 3 s or more to reach `:25`. That start time is inferred, not measured. |
| D3 | `scripts/qualify_r2_product.py` passes `GO_MCP_LINTER` but not `GO_MCP_REVIVE`. The candidate copy excludes `.cache`, so the product's pre-add falls back to a `revive` on PATH and fails on any host without one: "required Revive v1.17.1 built with go1.27.5". | `scripts/qualify_r2_product.py:18`; the gate passes both at `scripts/gate_common.py:334-335` and `:395-396` | Not Windows-specific: this macOS machine has no `revive` on PATH either. The script is unchanged since the commit that added revive to the gate. |

### Facts that need no code change

* `TestRepairA11ActualProduct` run bare (`go test` with no `GO_MCP_LINTER`) fails "requires the gate-selected pinned
  linter": an invocation fault, already recorded in the 0024 and 0020 PLANs.
* `TestRepairA13Recovery` ("cleanup budget exhausted") and `TestCLIChildBudgetExhaustionIsReported` ("only 3.03s left
  ... needs at least 4s") fail when `cmd/mcpgen` runs as a bare `go test ./...` under go's default 10 minute
  `-timeout`. A13 alone needs 635 s on the Windows laptop at `-timeout 1740s`. The tests then report exhaustion exactly
  as 0020 S26 to S29 decide. The gate runs the generator at `-timeout=1740s` (`scripts/gate_common.py:28-30, :333`).
  Run them through the gate, or with `-timeout 1740s` and both linter variables set.

## Decision Drivers

* Windows parity: the same test files must pass on every supported host, and the `v0.3.0` Windows certification is
  blocked on them.
* No wall-clock deadline decides a test (program rule). A timeout may only be a hang guard.
* Before `v0.3.0`, per the owner's ruling, and without changing a decided row of 0002, 0020, 0029 or 0032.
* Test-only and script-only change: production `runner.go` and `cicd_scaffold.py` stay as they are unless the owner
  rules on W7 (and W10, which W7 exposed). `runner.go` is not changed.
* Keep the change independent of the 0029 Phase 3 files in the live tree.

## Considered Options

* Option A: fix the three defects in tests and scripts, record the two invocation facts as a harness note, and put the
  scaffold's CRLF refusal to the owner as an open row (W7).
* Option B: Option A, and also make `cicd_scaffold` normalise CRLF to LF when it reads a Makefile.
* Option C: skip the Windows-only files on Windows, or raise the bounded runner's timeouts.

## Decision Outcome

Chosen option: "Option A", because it repairs each defect at its cause, keeps every decided behaviour, and leaves the one
behaviour question (a new LC02 row) to the owner.

Option B is not recommended: the managed section is compared by sha256 and written back LF, so silent normalisation
rewrites the user's bytes. Option C is a workaround (a skipped test, a longer clock), not a repair.

### State table

| Row | Condition | Outcome | Test | Plant | Status |
| --- | --- | --- | --- | --- | --- |
| W1 | A fixture Makefile is written by `commit_files` on any host | Written byte-exact LF: `write_text(body, newline="\n")` | `test_cicd_contract.py` and `test_cicd_receipt.py` pass on Windows; new `FixtureMakefilesAreLF` asserts no `\r` in the fixture Makefile bytes on every host | PW1: `commit_files` writes `body.replace("\n", "\r\n")`; fails on any host with "found 3" and the LF test | decided |
| W2 | A test writes a Makefile directly (the ten sites at `:145, :241, :266, :282, :288, :303, :338, :352, :375, :416`) | Each goes through one helper `write_lf(path, text)` shared by both files; ~~a read-modify-write also reads with `newline=""` so an LF checkout round-trips unchanged~~ corrected 2026-12-28 (pass 4): read-modify-write sites keep `read_text()`, which already normalises CRLF to LF on read; the write goes through `write_lf`, so the result is LF | The contract tests those sites belong to pass on Windows; `FixtureMakefilesAreLF` covers the helper | PW2: revert one site to plain `write_text` on a CRLF-writing stub: its test fails "found 3" | decided |
| W3 | The bounded-runner cancellation leg runs | The timeout fires on the event the test needs: the pid file and the first heartbeat both exist. A parent context (test type embedding `context.Background()` with its own `Done`, `Err()` returning `context.DeadlineExceeded`) is passed to `runCommandContext`, so `runner.go:84-104` still returns 124 "qualification command timed out". `runner.go` is unchanged | `TestRepairA11BoundedRunner` | PW3a: restore the fixed 2 s timeout as the decider with a helper delayed 3 s before `:25`: fails "did not start child". PW3b: `cancelProcessTree` returns nil without killing: "left a child running". ~~PW3c: remove `log.cancel()` from `runner.go:41`: the 125 assertion fails~~ amended 2026-12-28: that premise was false, because the helper exits by itself when its output pipe breaks, so the cancel is not observable through it. The cancel is covered by `TestRepairA11CommandLogCancelsAtLimit`, a unit test of `commandLog.Write` with a limit of 4 that asserts `cancel` is called exactly once on the write that passes the limit and not at the limit, with no helper process. PW3c: remove `log.cancel()` from `runner.go:41`: "cancel called 0 times past the limit, want 1" | decided |
| W4 | The helper never starts its child, or the marker never appears | The old 2 s (`:48`) and 5 s (`:81`) become hang guards derived from `t.Deadline()` (remaining time less a margin; a fixed ceiling when no deadline is set). If the guard fires first the test fails with its own message, "helper did not start its child within the hang guard", not the pid-file error. The output-limit leg (`:81`) stays decided by the limit event (125) | `TestRepairA11BoundedRunner` | PW4: the marker context never fires: the hang-guard message appears | decided |
| W5 | `scripts/qualify_r2_product.py` runs the product test | Passes `GO_MCP_REVIVE: revive_executable(root)` with `GO_MCP_LINTER`, the gate's pair | New `test_qualify_r2_product.py`: with `run` stubbed, the environment updates contain both keys, `GO_MCP_REVIVE` from `revive_executable` | PW5: remove the key: the test fails naming `GO_MCP_REVIVE` | decided |
| W6 | `cmd/mcpgen` is run for A13 and the CLI child-budget tests | No code change. Harness note: run through the gate (`make pre-add-check`, `make test MODULE=generator`), or with `-timeout 1740s` and both `GO_MCP_LINTER` and `GO_MCP_REVIVE` set; never a bare `go test ./...` | The Windows gate run (Confirmation); no new test | none (record only) | decided |
| W7 | `cicd_scaffold` meets a Makefile with CRLF line endings | Refused before `ownership_errors` with "Makefile has CRLF line endings; the managed section is byte-exact LF", non-zero exit (`inspect` reports `invalid`), nothing written, no state created. Decided 2026-12-28 (Option 1, owner: "Refuse by name (Recommended)"); recorded as a dated amendment to the 0002 MADR's LC02 | `TestLC02CRLFRefusal` | PW7: remove the refusal: the test sees the "found 3" text instead of the named reason | decided |
| W10 | A real `cicd_scaffold` apply writes a managed file (`_write`, `scripts/cicd_scaffold.py:232-242`) on a host whose text mode translates `\n` to `\r\n` (Windows) | Written byte-exact LF: `temporary.write_text(body, newline="\n")`, so an apply never creates the CRLF Makefile that W7 refuses. Pulled in 2026-12-28 (owner: "Pull into 0034 (Recommended)"); recorded in the same 0002 LC02 amendment | `TestLC02ApplyWritesLF`: with `Path.write_text` patched to translate `\n` when no newline is given (the Windows behaviour, reproduced on any host), a real apply writes no `\r` into the Makefile or the record, and `inspect` then reports `clean`; the Windows laptop runs it unpatched in the same suite | PW8: `_write` back to `write_text(body)`: the test fails "apply wrote a carriage return into Makefile" | decided |
| W11 | `scripts/preflight.py` removes its `mcp-preflight-*` snapshot after a run (was `shutil.rmtree(scratch, ignore_errors=True)`, `:203`) and the snapshot holds a read-only file (Windows refuses to delete it) or a directory without the write bit (POSIX) | Removed through `remove_tree`, an `onexc` handler that ~~clears the read-only bit on the entry and its parent inside the snapshot and retries once~~ (superseded by W11a, pass 4); whatever still cannot be removed is printed as `WARN preflight: could not remove <path>: <reason>`, never ignored. Production change, pass 3, 2026-12-28 (owner: "Pass 3: fix both in 0034 (Recommended)"); cause confirmed on the Windows laptop with a read-only file: `ignore_errors=True` left the directory | `TestW11ScratchRemoval`: a read-only file (meaningful on Windows only, passes trivially on POSIX), a read-only directory (meaningful on POSIX only), and a removal that cannot succeed is reported with its reason | PW11: back to `shutil.rmtree(root, ignore_errors=True)`: the read-only-directory and the reporting tests fail | decided |
| W12 | The test helper `git(..., stdin=...)` in `test_cicd_contract.py` feeds `git mktag` (`test_prepush_input_forms`, `test_cicd_receipt.py:219`) | stdin is encoded to LF bytes and sent with no text mode, so Windows cannot write `\r\n` (`git mktag` exits 128 on it); stdout is decoded. Test helper only. Pass 3, same ruling as W11 | `TestW12GitStdinIsLF`: with `subprocess.run` captured, `input` is `bytes`, contains no `\r`, and `text` is not requested (this macOS machine cannot show the translation, so the bytes git receives are asserted); the Windows laptop runs `test_prepush_input_forms` itself | PW12: `input=stdin, text=True` restored: the test fails (stdin is not bytes) | decided |
| W11a | (pass 4, amends W11) The snapshot holds an entry `rmtree` cannot open, list or stat (a POSIX directory without the read bit), or a symlink whose unlink fails | The handler never raises and never calls a failed `os.open`/`os.scandir`/`os.lstat` again (that was a `TypeError`). For those three it restores owner access on the entry and its parent, then re-runs the removal of that path (once per path and function, to end a loop); a path already gone is not a failure; any other exception is recorded as `<path>: <reason>` and printed as a `WARN`. Access is restored only inside the snapshot and never through a symlink or junction: `lstat` first, a link is skipped, and `os.chmod(..., follow_symlinks=False)` where the platform supports it. On Windows `os.chmod` only toggles the read-only flag; the `lstat` check skips symlinks there too | `TestW11ScratchRemoval`: a mode-`0o300` subdirectory with a nested directory is removed and nothing is reported; a chmod that always fails is reported, not raised; a scratch symlink to an outside directory of mode `0o500` whose unlink fails once leaves that directory's mode and file untouched (skipped only where the host cannot create a symlink). Pass 5, 2026-12-28 (owner: "Pass 5: add the test (Recommended)"): `test_access_is_never_changed_outside_the_snapshot`: an unreadable (`0o300`) snapshot root under a `0o755` parent is removed and the parent's mode is unchanged. Dated note: the report test and this one skip by host behaviour (`os.listdir` of the sealed directory succeeds, as on Windows or as root), not by OS name; on Windows the read-only-file case of W11 stays covered | PW20 (pass 5): the `root not in target.parents` guard removed: the new test fails "cleanup changed access outside the snapshot". PW14a: the open/scandir/lstat branch disabled (the old retry): the `0o300` test fails. PW14b: an `onexc` that just calls the function again: the same test fails. PW16: `os.chmod` through the link again: the symlink test fails "chmodded through the symlink" | decided (pass 4) |
| W13 | (pass 4) The snapshot removal raises, whatever the cause | The cleanup is `try / except Exception (print WARN) / finally: lock.unlink()`, so the lock is always released; a stale `preflight.lock` blocks every later preflight | `TestCI07FleetLifecycle.test_lock_is_released_when_snapshot_removal_raises`: `remove_tree` patched to raise `TypeError`; the lock is gone and the `WARN` names the reason | PW15: the cleanup back to a bare `remove_tree` then `lock.unlink()`: the test errors and the lock is left | decided (pass 4) |
| W14 | (pass 4) `runCommandContext` is called with a `timeout` that has already expired and a helper that never exits | Returns 124 "qualification command timed out": the `timeout` argument itself is applied (`context.WithTimeout(parent, timeout)`), not only a parent's deadline | `TestRepairA11RunnerAppliesItsTimeout`: timeout 1 ns, parent cancelled only by the hang guard; asserts the guard did not fire, then 124 and the text | PW13: `context.WithTimeout(parent, timeout)` changed to `context.WithCancel(parent)`: the helper runs until the guard and the test fails "the timeout argument was not applied" | decided (pass 4) |
| W15 | (pass 4) The output limit is exceeded by a helper that ignores its failed write and never exits | The log's `cancel` is the command's own: the context is cancelled and the helper is killed, result 125 | `TestRepairA11RunnerCancelsOnTheOutputLimit` (helper mode `spamhold`): asserts the hang guard did not fire, then 125 and the limit text | PW19: `commandLog` wired with a no-op cancel: the helper runs until the guard and the test fails "the output limit did not cancel the command" | decided (pass 4) |
| W16 | (pass 4) `cicd_scaffold.inspect` or `rollback` meets a CRLF Makefile (inspect with no managed section reported "missing"; rollback reported "Makefile changed during application") | Both name the W7 reason, `CRLF_REASON`, through one `_refuse_crlf(root)` that reads the raw bytes before any text read: `inspect` reports `invalid`, `rollback` raises `ScaffoldError`; nothing written | `TestLC02CRLFNamedEverywhere`: `inspect` of a section-less CRLF Makefile is `invalid` with the reason; `rollback` after a migration, then CRLF, raises exactly the reason with the tree unchanged | PW18: the `inspect` call removed: reported "missing". PW17: the `rollback` call removed: "changed during application" | decided (pass 4) |
| W8 | `runner_test.go:68-80` decides "child stopped" by two reads 100 ms apart (a starved live child could pass) | Out of scope: not failing today; an event-decided form (wait on the grandchild's process handle) is a follow-up | none | none | out of scope |
| W9 | `candidate_runtime_test.go:77` message could name the supported entry points | Out of scope: wording only, no defect | none | none | out of scope |

### Amendment 2026-12-28 (pass 3)

Status stays `accepted`. Rows W11 and W12 are added after the Windows run of pass 2 showed `test_cicd_receipt.py`
failing for two causes the diagnosis missed: a test helper that wrote CRLF into `git mktag`'s stdin (W12), and a
production defect, `preflight.py` silently leaving read-only snapshot files on Windows (W11). Owner ruling: "Pass 3: fix
both in 0034 (Recommended)". W11 is a third small production change beside W7 and W10.

### Amendment 2026-12-28 (pass 4)

Status stays `accepted`. The code review of `ce27e09` found two Important defects and four smaller ones. Owner ruling:
"Pass 4: fix all (Recommended)". Rows W11a, W13, W14, W15 and W16 are added; W11's "clears the read-only bit ... and
retries once" is superseded by W11a (the retry called `function(name)` for every failure, so a failed `os.open` raised
`TypeError`, escaped the `finally` and left `preflight.lock`; and `os.chmod` followed a symlink into the real
repository). The W2 text is corrected: read-modify-write sites keep `read_text()`.

### Row W7: should `cicd_scaffold` refuse a CRLF Makefile by name?

Ruled 2026-12-28: Option 1 ("Refuse by name (Recommended)"). The options as put to the owner:

* Option 1 (recommended): refuse before `ownership_errors` with "Makefile has CRLF line endings; the managed section is
  byte-exact LF", exit non-zero, no write. Cost: a small production change and one new LC02 row and test; a CRLF
  adopter is told why instead of "found 3". Fits the sha256 byte-exact rule.
* Option 2: do nothing; W1 fixes the tests only. Cost: none now; a CRLF Makefile in a consumer keeps the misleading
  "found 3" error.
* Option 3: normalise CRLF to LF on read. Cost: silently rewrites the user's bytes, contradicts the byte-exact section
  rule; not recommended.

Option 1 gave this MADR the decided row W7 with its test and plant, and the PLAN a step in Phase 1. Building it found
that the scaffold's own apply wrote the Makefile in text mode, so on Windows a real apply produced the CRLF input W7
refuses; row W10 closes that.

## Consequences

* Good, because the generator and script gates pass on the Windows laptops, which unblocks the `v0.3.0` Windows
  certification.
* Good, because the bounded-runner test no longer depends on how fast a loaded host starts a helper.
* Good, because the product qualification script and the gate select the same linter and revive.
* Neutral, because `v0.3.0` includes this commit: it changes tests and scripts only, so the public API, the CHANGELOG
  and the consumers are untouched.
* Bad, because the cancellation leg's parent-context type is more test code than a fixed timeout.
* Bad, because W7 and W10 are a small production change to `scripts/cicd_scaffold.py` (a refusal and an `newline="\n"`
  argument), which the original scope excluded; both are ruled and tested.

### Confirmation

The Windows gate (`make pre-add-check generate-check gate-selftest check-records markdownlint` and the generator test
run at the gate's own `-timeout`) passes on both Windows laptops, with `test_cicd_contract.py`,
`test_cicd_receipt.py` and `TestRepairA11BoundedRunner` named in the log. Every plant in the state table is seen failing
on a scratch copy. The same files pass on this macOS machine and the Linux machine. `go test -race -count=50` with
`GOMAXPROCS=2` of `TestRepairA11BoundedRunner` passes on this macOS machine and the Linux machine before the commit.

## More Information

* Diagnosis, 2026-12-28 (scratch, not committed): items 1 to 4 of its summary table map to D1, D2, D3 and W6.
* [0032-PLAN-move-the-go-sdk-pin-to-1-9-1.md](0032-PLAN-move-the-go-sdk-pin-to-1-9-1.md): Phase 1 pass 1 gates table
  (the unattributed failures this record resolves); a dated note there points here.
* [0020-MADR-move-go-toolchain-pin-to-1-27-5.md](0020-MADR-move-go-toolchain-pin-to-1-27-5.md): S26 to S29, the
  one-deadline-per-test-binary rule that W6 leaves as decided.
* Plan: [0034-PLAN-fix-windows-test-defects-before-v0-3-0.md](0034-PLAN-fix-windows-test-defects-before-v0-3-0.md).
