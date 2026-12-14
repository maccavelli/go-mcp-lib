---
status: proposed
date: 2026-12-14
associated-madr: "0023-MADR-coverage-check-generator-failure.md"
---

# Repair the coverage-check failure in the native CI gate

Associated MADR: [0023-MADR-coverage-check-generator-failure.md](0023-MADR-coverage-check-generator-failure.md)

## Goal

Make `make coverage-check` green on all three native CI cells for a reason
that is reproduced, named and fixed — not by rerunning and hoping — and raise
`cmd/mcpgen` coverage to ≥ 85% per native OS so the 80% floor stops being a
cliff edge.

## Scope

In: the evidence-retention fix in `scripts/make_tasks.py` and its self-test
(ruling Q7, 2026-12-14); reproducing and diagnosing the
`gate pre-add: 6 FAIL case(s)` failure inside
`TestRepairA11ActualProduct` (`cmd/mcpgen/candidate_runtime_test.go`);
the minimal root-cause fix it requires; coverage-adding tests for
`cmd/mcpgen`; this PLAN's execution record.

Out: any change to `.github/workflows/verify.yml`; the 80% floor; the matrix,
the race or conformance cells; any skip, quarantine or assertion weakening
(G06); the WSL capability analysis; any merge to `main` without the owner
saying `proceed` for that phase.

Execution waits on: this PLAN approved, and the owner's `proceed` or
`do phase N`. The owner commits and pushes; heavy runs go through
`run-on-host` / `run-heavy`; WSL is not touched.

## Grounding Reference

Re-verify at HEAD before the first edit (Phase 0); record drift as a
deviation. All at `cd69f75`:

* `.github/workflows/verify.yml` — `native` matrix (linux amd64, darwin arm64,
  windows amd64), `Coverage check: make coverage-check` step.
* `scripts/make_tasks.py:30` — `COVERAGE_FLOOR = 80`; `:79-101` — `coverage`
  leaf; `:93` — the 2000-byte truncation of a failed module's combined output;
  `:93-99` — the `go test` invocation; `TEST_TIMEOUTS` lives in
  `scripts/gate_common.py:28` (generator 1800 s), `:31` `TIMEOUT_GRACE = 60`.
* `scripts/test_make_tasks.py` — existing coverage-leaf self-tests
  (`test_coverage_check_*`); the retention self-test added in Phase 1 lives
  beside them.
* `scripts/coverage_report.py` — `--min` floor semantics per package and
  TOTAL; only reached when `go test` exits 0.
* `scripts/gate.py:111` — `gate pre-add: N FAIL case(s)`.
* `scripts/gate_common.py:precheck` — the inner gate (gofmt batches, vet,
  accounted `go test`, golangci-lint, revive) the candidate runs.
* `cmd/mcpgen/candidate_runtime_test.go:75-90` — the inner
  `python3 -B scripts/go-precheck.py --module runtime` invocation; the
  `t.Errorf` at `:82` carries the full inner-gate output.
* `cmd/mcpgen/internal/qualify/runner.go` — `CommandRunner` 10-minute bound;
  `commandLog` tail retention.
* Failure evidence: run `49197502266` (windows, `cd69f75`); run `49005608655`
  (darwin, `b42289e`). Passing reference: run `49149810420` (windows,
  `16a5623`), `cmd/mcpgen` at `399/494 = 80.8%`.

## Prerequisites

* The MADR is `accepted` (done 2026-12-14, owner rulings recorded there).
* This PLAN is approved, and the owner has said `proceed` or `do phase N`.
* Phases 2 and 4 need the Windows fleet host reachable via
  `scripts/run-on-host --need windows` and no heavy run already queued on it
  (`pick-host --probe-only` before each attempt). Phase 1 is local.

## Phase 0: re-ground

1. At HEAD, re-read the grounding list; record drift in the execution log.
2. Confirm the two failing runs are still fetchable (`gh run view`) and that
   the branch CI status matches the record.
3. Confirm host availability: `pick-host --probe-only --need windows`. If the
   host is down or the queue is held by another session, record it and wait or
   escalate; do not substitute darwin for the reproduction (darwin failed
   once too, but Windows is the ruled target).

Exit: grounding confirmed or deviations logged.

## Phase 1: evidence retention (ruling Q7)

1. In `scripts/make_tasks.py` `coverage()`, drop the fixed 2000-byte slice: on
   a module failure, report the complete combined output of that module's
   `go test` (bounded only by `gate_common.run`'s existing 32 MiB limit, which
   already fails the command with `command log limit exceeded` if exceeded;
   nothing else truncates). No other behaviour of the leaf changes: success
   output, floor handling, ordering and exit codes stay as they are.
2. Self-test in `scripts/test_make_tasks.py`, alongside the existing
   `test_coverage_check_*` tests: a failing module whose combined output
   exceeds 2000 bytes (a marker near the start plus realistic trailing
   content) must appear in the reported error in full — i.e. the marker is
   present in the failure text. Confirm the new test fails against the
   pre-fix behaviour before landing the fix (by stash or by a scratch copy);
   record how it was seen failing.
3. `make coverage-check` behaviour on the success path is unchanged (the
   coverage leaf is exercised on linux by the normal gate run); confirm via
   the existing self-tests and one local `python3 -B scripts/test_make_tasks.py`.

Exit: the self-test is in place and has been seen to fail without the fix;
`scripts/test_make_tasks.py` passes; the diff touches only
`scripts/make_tasks.py`, `scripts/test_make_tasks.py`, this PLAN and the
README row.

## Phase 2: reproduction (≤ 10 attempts, stop-and-report)

Each attempt, on the Windows host:

1. `make setup-network` (first attempt only; CI parity for the pinned tools).
2. Run the exact CI invocation, single test:
   `go test -vet=off -count=1 -timeout=1740s -coverpkg=./... \
      -coverprofile=<tmp>.out -run '^TestRepairA11ActualProduct$' -v \
      ./cmd/mcpgen`
   with `GO_MCP_LINTER` / `GO_MCP_REVIVE` pointed at the prepared
   `.cache/tools` binaries, teeing all output to a local log file (the full
   inner-gate output appears in the `t.Errorf` text — it is **not** truncated
   outside `make_tasks.py`).
3. Attempts 1–3: only the single test above. If still green, widen to the
   full generator coverage step (`python -B scripts/make_tasks.py --module
   generator coverage-check`) for attempts 4–10, matching CI exactly.
4. Log every attempt: number, wall time, result, host load. After attempt 10
   without a reproduction, **stop and report** with everything learned; the
   owner decides whether to continue, widen, or suspend the record. A fix is
   not started from a non-reproduction.
5. On a reproduction: extract the six case names from the inner gate's
   output (the `FAIL <case>: <reason>` lines preceding
   `gate pre-add: 6 FAIL case(s)`); classify each: test accounting failure,
   gofmt, vet, lint, or another gate case. Report to the owner with the log
   path and the classification **before touching product code**.

Exit (reproduction): six named cases and the full inner-gate log, in the
execution record. Exit (budget exhausted): the report, and no code changed
beyond Phase 1.

## Phase 3: root-cause fix

Entry requires the Phase 2 report and the owner's go-ahead (test-infrastructure
fixes excepted, per the MADR).

Branch the work by Phase 2's classification, in order of likelihood, keeping
G06 absolute:

* **Budget/timeout exhaustion (0020 S26–S32 shape):** derive child/test
  budgets from the remaining binary budget instead of fixed margins; surface
  exhaustion explicitly. Never delete a check.
* **Test-accounting mismatch** (e.g. a required test reported missing): fix
  the accounting or correct `tools/test-inventory.json` only with evidence the
  inventory itself was stale; never by weakening `required_inventory`.
* **Candidate-assembly difference** (gofmt/vet failing only inside the
  candidate): fix the assembly or the invocation; reproducible diff of a
  failing batch required as evidence.
* **A real defect** in generated or runtime code: fix it; the failure was
  correct and the qualification gate did its job.

Whatever the branch: no change to `.github/workflows/verify.yml`, the 80
floor, or any assertion. If the fix cannot be made within those bounds, stop
and request a ruling; do not improvise.

Verification for this phase (all three, on the PR branch):

1. The named cases from Phase 2, run individually, pass.
2. `go test -run '^TestRepairA11ActualProduct$' ./cmd/mcpgen` passes on the
   Windows host three consecutive times.
3. Full `make coverage-check` green on the Windows host (and linux/darwin via
   the fleet or CI) for the fix commit.

## Phase 4: coverage headroom to ≥ 85%

1. Measure per-package `cmd/mcpgen` coverage on each native OS with
   `coverage_report.py`; record the table.
2. Add tests for uncovered paths in `cmd/mcpgen` (prior art: the existing
   `candidate_runtime_test.go` / `internal/qualify` tests). Targeted at real
   behaviour, not line-count games; tests must pass on all three OSes.
3. Verify with the unmodified gate that all three OSes show ≥ 85% for
   `cmd/mcpgen`. Floor remains `--min 80`.
4. If 85% proves disproportionate on any OS, stop and take the owner's ruling
   on the final number; do not lower the recorded target silently.

## Phase 5: close-out

1. Push the branch (owner's explicit ask required), open the PR, wait for CI.
2. Record two consecutive green `verify` runs on `main` in the execution
   record; merge only through the owner's explicit approval per PR.
3. Update this PLAN's status to `complete`; add the final numbers (attempts
   used, six case names, root cause, per-OS coverage) to the execution record.
4. The MADR needs no change unless a ruling changed mid-flight; then it gains
   a dated amendment instead of an edit.

## Verification (whole plan)

* G02: the retention fix is landed with its self-test; a synthetic failing
  module's full output appears in the coverage failure text.
* G01/G04: six cases named and explained; budget hypothesis confirmed or
  refuted on evidence.
* G03: fix verified green on Windows ×3 plus full CI ×2.
* G05: per-OS `coverage_report.py` table showing ≥ 85% for `cmd/mcpgen`.
* G06: `git diff` shows no deletion or weakening of gate assertions.
* G07: `scripts/verify_workflow.py` unchanged and passing.

## Rollback

Rollout is the owner's commits per phase, each landed only after its phase
exit criterion passes; the final phases land before the two consecutive green
`verify` runs are recorded. Rollback is `git revert` of the PLAN's commits;
the gate contract is unchanged throughout, so a revert returns exactly the
prior state. If the root-cause fix destabilizes CI, revert it and report; do
not compensate with floor or matrix edits. The new coverage tests are additive
and revert cleanly with the same commit.

## Completion Criteria

* [ ] Phase 0 exit criterion met: grounding confirmed or deviations logged.
* [ ] Phase 1 exit criterion met: the retention fix is merged with its
      self-test seen failing before it landed.
* [ ] Phase 2 exit criterion met: the six failing cases named (or ten
      attempts logged with the report to the owner); report delivered before
      any product-code change.
* [ ] Phase 3 exit criterion met: the six cases pass, `cmd/mcpgen` passes
      three consecutive runs on Windows, and `make coverage-check` is green on
      the fix commit on Windows (linux and darwin via their native cells).
* [ ] Phase 4 exit criterion met: `coverage_report.py` shows `cmd/mcpgen` at
      or above 85% on each of linux, darwin and windows (or an owner ruling
      on the final number is recorded here).
* [ ] Phase 5 exit criterion met: two consecutive green `verify` runs on
      `main`, recorded in the execution record; PLAN status set to complete.
* [ ] G06 held: no assertion, floor or gate was weakened at any point.

## Execution record

(empty — filled in as phases run; each phase logs what it actually did,
including failed attempts 1–10 in Phase 2)
