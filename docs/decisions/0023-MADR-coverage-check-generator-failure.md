---
status: accepted
date: 2026-12-14
decision-makers: repository owner
consulted: "the two observed CI failure logs (run IDs below); the repository at cd69f75; scripts/make_tasks.py, scripts/gate.py, scripts/gate_common.py at cd69f75"
informed: "go-mcp-lib CI (native matrix); 0020-MADR-move-go-toolchain-pin-to-1-27-5.md (the A13 precedent for budget-related flakes)"
---

# Repair the coverage-check failure in the native CI gate

## Context and Problem Statement

The repository's CI (`.github/workflows/verify.yml`) runs a `Coverage check`
step (`make coverage-check`) in each native cell. On 2026-12-14 early UTC the
`native windows/amd64 go1.27.5` cell of run [49197502266](https://github.com/maccavelli/go-mcp-lib/actions/runs/49197502266)
(job `151346899952`, commit `cd69f759dd8e8cfcaac568b3e30eaad5044169e2`, docs-only
diff since the previous green run) failed that step. The same failure
signature had already occurred once before, on 2026-12-12, on
`native darwin/arm64` in run [49005608655](https://github.com/maccavelli/go-mcp-lib/actions/runs/49005608655)
(job `150732353590`, commit `b42289e80af0331ce578c39bff0942757a60ecc9`,
also docs-only). No run with an intervening green result shows this failure,
and no code change between the green and red commits can account for it.

The failure is **not** a coverage-floor breach. The mechanics, at `cd69f75`:

1. `scripts/make_tasks.py:79-101` (`coverage`) runs, per module,
   `go test -vet=off -count=1 -timeout=<bound-60>s -coverpkg=./...
   -coverprofile=<tmp> ./...`, then, only if `go test` exits 0, feeds the
   profile to `scripts/coverage_report.py --min 80` (`COVERAGE_FLOOR`, line 30).
   For the generator module the `go test` exited non-zero, so the floor was
   never evaluated for that module.
2. The failing package is `github.com/maccavelli/go-mcp-lib/cmd/mcpgen`
   (`FAIL ... 792.308s` on Windows; `745.443s` on darwin). The package's tests
   include `TestRepairA11ActualProduct`
   (`cmd/mcpgen/candidate_runtime_test.go:32`), a qualification test that
   assembles the generated candidate tree, compiles it, and then runs the
   repository's own pre-add gate **inside** the candidate tree:
   `python3 -B scripts/go-precheck.py --module runtime`
   (`cmd/mcpgen/candidate_runtime_test.go:81`). The inner gate walks the
   candidate, runs `gofmt` in batches of 50 files, `go vet`, the full runtime
   test suite with accounting against `tools/test-inventory.json`, and the
   pinned lint and documentation checks (`scripts/gate_common.py:precheck`).
3. The inner gate exited 1. Its last printed line was
   `gate pre-add: 6 FAIL case(s)` (`scripts/gate.py:111`). Everything before
   that line except the final `documentation: 0 issues` pass is absent from
   the CI log, because `make_tasks.py:93` retains only the last **2000
   bytes** of the failed command's combined output. The six case names are
   **not recoverable** from the CI log; the job uploaded no artifacts.
4. The trace tail (`candidate_runtime_test.go:81` → `t.Errorf`) ends with
   `gate pre-add: 6 FAIL case(s)` then `exit status 1`, i.e. the exit code of a
   normal non-zero exit from the inner gate (`exit status 1` is appended by
   `qualify.CommandRunner` at `cmd/mcpgen/internal/qualify/runner.go`). It is
   **not** a timeout: the inner runner bound is 10 minutes, the inner gate
   completed and printed its summary, and the outer `go test` bound for the
   generator module is 1800 s (`TEST_TIMEOUTS`, `scripts/gate_common.py:28`).
   It is **not** the outer timeout either (792 s < 1800 s).
5. Every other step of both failing jobs passed: `pre-add-check` (including
   `unit.runtime`: 2998 tests passed; 4 `gofmt` batches for the runtime
   module), `lint`, `vet`. On the same Windows run the runtime module's own
   coverage check **passed** (`TOTAL 5899/6602 = 89.4%`), as did the fleet
   module (`387/401 = 96.5%`). Only the generator module's coverage check
   failed. On the linux cell of the same commit, all three modules passed;
   `cmd/mcpgen` measured `399/494 = 80.8%`.

Observed across runs (native cells, Go 1.27.5):

| Run | Job | Commit | `cmd/mcpgen` coverage | Outcome |
| :-- | :-- | :-- | :-- | :-- |
| 49005608655 | darwin/arm64 | `b42289e` (docs-only) | floor not evaluated | FAIL — `gate pre-add: 6 FAIL case(s)` |
| 49014481165 | darwin/arm64 | `69a9b9c` (test/inventory change) | pass | PASS |
| 49149810420 | windows/amd64 | `16a5623` (docs-only) | `399/494 = 80.8%` | PASS |
| 49197502266 | windows/amd64 | `cd69f75` (docs-only) | floor not evaluated | FAIL — `gate pre-add: 6 FAIL case(s)` |
| 49197502266 | darwin/arm64, linux/amd64 | `cd69f75` | `80.8%` (linux) | PASS |

Facts that constrain any explanation:

* The identical signature appears on two operating systems, on docs-only
  commits, bracketed by green runs on both. The failure is intermittent and
  is **not** correlated with a source change.
* The repository's own runtime suite passes on the same machines in the same
  jobs immediately before the failure (`unit.runtime: 2998 tests passed`), so
  the six failing cases are specific to the candidate qualification setup, or
  to load/timing inside the very long generator test binary, not to the
  runtime code.
* The generator package sits at `80.8%` coverage against an 80% floor —
  0.8 percentage points (4 statements) of headroom — so even a fully green
  run leaves this gate one statement away from failing for ordinary reasons.
* Both failures occurred in the two slowest recorded `cmd/mcpgen` runs
  (792 s Windows, 745 s darwin), consistent with a timing- or load-sensitive
  inner failure. This is correlation, not proof.
* The inner pre-add output is printed only on failure and is then truncated
  to the last 2000 bytes by `make_tasks.py:93`; the six case names have never
  been observed. Re-runs of the same job are expected to pass most of the
  time, destroying evidence again.
* The A13 qualification defect fixed in `69a9b9c` (0020 Phase 4) had the same
  shape — budget exhaustion read as a qualification failure under load — and
  the same truncation destroyed the diagnosing detail there as well.

A related A13-style mechanism is plausible but unproven here; nothing in this
record asserts it. The honest state is: **six inner-gate cases fail
intermittently inside the candidate qualification on the CI runners, the
failing case names are systematically hidden from us, and the coverage floor
for the generator module is effectively unmeasurable while this stands.**

The user-facing report of this failure as "test coverage lacking" is not
accurate — no coverage floor was evaluated in either failing run — but the
user-facing symptom lands in the `Coverage check` step and blocks merges, so
the fix belongs to this record.

## Decision Drivers

* CI must go green for a reason that is reproducible and explainable, not by
  luck of re-runs.
* The gates must not be weakened: no floor reduction, no skipped checks, no
  quarantine of the failing test without an evidenced root cause and owner
  sign-off.
* Diagnosis must come before repair; current logging makes diagnosis almost
  impossible, which is itself a defect to fix.
* The `cmd/mcpgen` coverage margin (0.8 pt) is below a reasonable working
  threshold for a gate that runs on three operating systems; the generator
  module is the least-covered package in the repository relative to its floor.
* The fix must hold on Windows specifically, which is where the failure
  recurred most recently.

## Considered Options

* **A. Re-run CI and hope.** Free, and sometimes green. Rejected: it fixes
  nothing, hides the only observed instance each time it happens, and the
  failure has now recurred on a second OS.
* **B. Add evidence retention first (make the failure diagnosable), then
  reproduce, identify the six cases, fix the root cause.** The failing output
  is already produced; capture it completely (untruncated) on failure. Then
  reproduce on a Windows host and repair the cause.
* **C. Skip or weaken the candidate pre-add inside the coverage step** (e.g.
  `-short`, an env kill-switch, or dropping the step from `coverage-check`).
  Rejected: it removes the only end-to-end qualification the generator has in
  CI, and it converts a flaky gate into a silent one.
* **D. Lower the 80% floor, or drop Windows from the native matrix.**
  Rejected outright; the floor is a repo-wide contract
  (`scripts/make_tasks.py:30`) and the Windows cell is where the regression
  appeared.
* **E. Raise generator-module coverage above the floor with new tests, in
  addition to the root-cause fix.** Complements B; alone it does not fix the
  six failing cases, and it is the explicit reading of "improve test
  coverage".

## Decision Outcome

Chosen option: **B, with E as a scoped second phase**, because the failing
case names are currently unobservable, so no other option can even name the
defect; because B then C then E is the only order that ends with a gate that
is both green and trusted; and because E addresses the thin 0.8-point margin
without touching the floor.

Owner rulings of 2026-12-14 (see "Owner rulings" below) set the order and the
numbers. The record decides:

1. **Reproduce by direct capture.** The test itself embeds the complete
   inner-gate output in its failure message; the truncation defect lives in
   `scripts/make_tasks.py:93`, outside the test. So reproduction is a run on
   the Windows host (`scripts/run-on-host --need windows`) with full output
   captured — and it needs no repository change to succeed. The retention fix
   in (2) lands first (it is small, self-tested, and makes every later
   reproduction self-describing); it is not a precondition for the
   reproduction working, only for it to be maximally informative.
   Reproduction is bounded to **ten attempts** (ruling Q5). After a
   reproduction — or after ten attempts without one — the agent stops and
   reports to the owner before touching any code. Test-infrastructure-only
   fixes do not need that stop; fixes to product, gate, or test assertion
   behaviour do.
2. **Evidence retention is in scope.** The 2000-byte truncation in
   `scripts/make_tasks.py:93` is a defect of this record, not an optional
   extra (owner ruling Q7, 2026-12-14). The coverage leaf retains the
   complete combined output of a failing module's `go test` — no fixed
   2000-byte slice — and a `scripts/test_make_tasks.py` self-test proves a
   failing module's output reaches the report in full. This lands before the
   reproduction attempts, so the first CI reproduction after the change names
   every failing case even if local reproduction yields nothing. The
   reproduction itself needs no repository change; it stands as the
   diagnosis path.
3. **Root-cause fix, gate intact.** Whatever the six cases turn out to be
   (timing budget, test accounting, candidate-assembly difference, lint
   nondeterminism, or a real defect), the fix keeps every assertion in
   `TestRepairA11ActualProduct` and in the inner gate intact. A change that
   deletes, skips, or relaxes a check is a deviation requiring a new owner
   ruling, recorded here first. If the named cases are load/timing budget
   exhaustion, the fix follows the 0020 S26–S32 pattern (budgets derived from
   the binary's remaining budget; exhaustion reported as exhaustion), not a
   skip (ruling Q3).
4. **Coverage headroom, ruled.** After the root-cause fix, the generator
   module reaches **≥ 82% on each of linux/amd64, darwin/arm64 and
   windows/amd64** (currently 80.8% on linux and windows), by adding tests;
   the floor itself stays 80 (ruling Q4 as amended by Q8, 2026-12-14). If 82%
   proves disproportionate on an OS, the PLAN records why and the owner rules
   on the final number.
5. **Close-out evidence.** The gate is green on all three native cells on
   `main`, twice consecutively, with the generator coverage table printed.
6. **Merge policy unchanged.** No merge freeze is imposed; the required
   `summary` job continues to block red merges, with per-PR owner exceptions
   possible exactly as before (ruling Q6).

Explicitly not decided here (deferred to the PLAN): the exact mechanism of
the retention fix in (2) (bounded buffer versus a printed full-log file);
which tests are added for (4); PLAN phasing. This record authorises no commit
until the owner approves the PLAN.

### State table

| ID | Condition | Status and outcome | Check that pins it |
| :-- | :-- | :-- | :-- |
| G01 | `cd69f75` CI failure, windows, `coverage-check` | decided: treated as a defect to fix, not as noise; not reproducible by docs-only rationale; must be reproduced or fully explained before close | Phase 1 reproduction log naming the six cases |
| G02 | Evidence available on failure | decided (rulings Q2 and Q7, 2026-12-14): the retention fix ships as part of this record's scope, lands before the reproduction attempts, and is self-tested; reproduction still needs no repo change | `scripts/test_make_tasks.py` proves a failing module's full output reaches the report; reproduction log names all six cases |
| G03 | The six failing pre-add cases | open — to be identified by direct reproduction (max 10 attempts, ruling Q5); reproduction or ten failed attempts both stop for an owner checkpoint before code changes | Phase 1 (reproduction) report naming the six cases |
| G04 | Timing-budget hypothesis (A13-class) | open — plausible (two slowest runs failed; 0020 S26-S32 precedent); not asserted | Phase 1 confirms or refutes by naming the six cases |
| G05 | `cmd/mcpgen` coverage vs 80% floor | decided (rulings Q4 then Q8, 2026-12-14): floor unchanged at 80; add tests to reach ≥ 82% on each native OS (was 85%, amended by the owner), or record why not and take an owner ruling | `coverage_report.py` table on linux, darwin, windows |
| G06 | The inner candidate pre-add and all assertions in `TestRepairA11ActualProduct` | decided: unchanged; no skips, no env kill-switches, no assertion weakening without a new owner ruling | diff review; PLAN verification list |
| G07 | `.github/workflows/verify.yml` | decided: unchanged in this record (no job removal, no floor or matrix edits, no retries-on-failure) | `scripts/verify_workflow.py` passes unchanged |
| G08 | Truncation-only fix without a root-cause fix | rejected: logs alone do not make CI green; listed so the option is not revived silently | this record |
| G09 | Ownership of flaky-test policy | decided (ruling Q3, 2026-12-14): if a named failing test is a legitimate budget flake, the fix is a budget/timeout repair with the 0020 S26 pattern, never a skip; a skip requires a new owner ruling | Phase 2 outcome, recorded in the PLAN |
| G10 | Merge policy while red | decided (ruling Q6, 2026-12-14): status quo retained; no added freeze; the required `summary` job blocks red merges and the owner may grant per-PR exceptions as before | `summary` job result on the fix commits |

## Consequences

* Good, because the reproduction needs no repository change, and the
  retention fix lands first, so every subsequent failure of this class names
  its cases in the CI log itself; the 2000-byte guessing game ends when this
  record lands.
* Good, because the fix, whatever it is, is forced through a reproduction, so
  it cannot be a rerun-and-forget.
* Good, because the generator package gains real coverage headroom (target
  ≥ 82% per OS) instead of one green run at 80.8% and a prayer.
* Bad, because reproduction may need up to ten Windows runs (the failure rate
  is unknown, observed twice in a week) and may block the fix for days; the
  owner accepted that cost with the attempt cap.
* Bad, because raising `cmd/mcpgen` coverage to ≥ 82% may require reaching
  into the publication and qualification paths whose tests are the most
  expensive in the repository (one full run is ~13 minutes on two native OSes).
* Neutral, because nothing here changes the gate's contract; the gate starts
  passing for a reason this record can name, or it does not merge.

## Confirmation

Accepted as of 2026-12-14 (owner rulings below). Execution is confirmed when
the retention fix is merged with its self-test, the reproduction is done (at
most ten attempts) and reported, the six cases are named and repaired with
G06 intact, `cmd/mcpgen` measures ≥ 82% on each native OS, and two
consecutive green `verify` runs on all three native cells are recorded in the
PLAN's execution section.

## Pros and Cons of the Options

### B, with E as a scoped second phase (chosen)

* Good, because it makes the failure observable, then fixable, then durable.
* Good, because it leaves every gate intact.
* Bad, because it spends a week of Windows runs and possibly new tests.

### A — rerun and move on

* Good, because it costs nothing today.
* Bad, because the failure has already survived one "docs can't break CI"
  dismissal by recurring on a second OS; nothing would change.

### C — skip the candidate pre-add in coverage

* Good, because it would make the step fast and green.
* Bad, because it silently retires the only end-to-end qualification of the
  generated product in CI; rejected.

### D — lower the floor / drop Windows

* Good, because green at any cost.
* Bad, because it is gate erosion, and G07 forbids it.

### E alone — more tests, no diagnosis

* Good, because it addresses the 0.8-point margin.
* Bad, because it cannot fix six intermittent inner-gate failures none of
  which have been named; rejected as a standalone option.

## More Information

* Failing CI run: `49197502266` (windows/amd64, `cd69f75`), job `151346899952`,
  step "Coverage check"; the darwin failure of the same shape:
  run `49005608655` (darwin/arm64, `b42289e`).
* `scripts/make_tasks.py:79-101` — coverage leaf, floor application, and the
  2000-byte truncation at line 93.
* `scripts/coverage_report.py` — floor semantics (`--min 80`, per package and
  TOTAL; a module whose `go test` fails never reaches this).
* `scripts/gate.py:111` — `gate <mode>: N FAIL case(s)` summary line.
* `scripts/gate_common.py:28` — `TEST_TIMEOUTS = {"runtime": 600, "generator": 1800, "fleet": 300}`; `:31` `TIMEOUT_GRACE = 60`.
* `cmd/mcpgen/candidate_runtime_test.go:75-90` — the inner `go-precheck.py`
  invocation inside `TestRepairA11ActualProduct`.
* `cmd/mcpgen/internal/qualify/runner.go` — `CommandRunner` 10-minute bound;
  `commandLog` retains 64 KiB of tail and `make_tasks.py` cuts that to 2 KB.
* Measured `cmd/mcpgen` coverage at `80.8%` (`399/494`) on linux/amd64 and
  windows/amd64, floor 80 (`scripts/make_tasks.py:30`).
* 0020's A13 amendment (`69a9b9c`) is the closest sibling: a load-dependent
  qualification failure diagnosed and fixed by making budgets explicit; the
  2026-12-13 amendment records the pattern. It is evidence for the *kind* of
  defect, not for this defect.
* The sibling PLAN is `0023-PLAN-coverage-check-generator-failure.md`,
  written after this record was accepted.

## Amendment (2026-12-14, owner ruling Q8 — coverage target)

The owner amended the Phase 4 coverage target from ≥ 85% to **≥ 82%** per
native OS ("amend phase 4. hit 82%"). Rationale recorded as given; no other
decision changes. The floor stays 80; the verification remains the per-OS
`coverage_report.py` table; the close-out still requires two consecutive
green `verify` runs. G05, the Decision Outcome, the Consequences, and this
section were updated in place to the 82% figure; the PLAN mirrors this.

## Amendment (2026-12-14, Phase 2 outcome)

Rows G03 and G04 are resolved. The failing case is a single test,
`mcp/TestAdmittedToolDispatchedExactly`; the six accounted "cases" are the
test's failure reported through the accounting (unexpected fail, package
fail, missing terminal result, missing required passing test, retained
detail, `go test exit 1`). The mechanism is an interleaving race, not a
budget: the SDK (`go-sdk v1.8.0`, `mcp/server.go` `notifySessions`) delivers
`notifications/tools/list_changed` ~10 ms after `RemoveTools` to sessions
whose `InitializeParams` are nil (the test's raw stdio session never
initializes), and the raw reader in the test (`rawStdio.exchange`) assumed
the first frame after a request is the response. On 4-vCPU runners the
notification can precede the `-32602` error response; the test then reads
`reply` with neither `error` nor `result`, which prints as "got null null".
Reproduced on the Windows host under `GOMAXPROCS=4` (two of six runs) and on
GitHub's 4-vCPU runners (two red `verify` runs, both with the identical
signature). The fix adopted is test-only: the raw reader skips frames
without an `id` (bounded) until the response arrives; assertions on the
response are unchanged. The A13 budget hypothesis (G04) is refuted; the
budget-repair line of the decision text is therefore moot for this defect.
Phase 2 rulings stand otherwise unchanged.

## Owner rulings (2026-12-14)

The owner reviewed the open questions and ruled, per question:

* **Q1 (acceptance)** — accept in substance, with the amendments in Q2 and
  Q4 folded in; status moved from `proposed` to `accepted`.
* **Q2 (order of operations)** — reproduce first. The reproduction needs no
  repository change because `scripts/make_tasks.py:93` is the only truncating
  consumer; the test itself carries the complete inner-gate output. Evidence
  retention was initially demoted to optional hardening — superseded by Q7.
* **Q7 (evidence retention, 2026-12-14)** — "scope in evidence retention.
  2000 byte limit is way too small for meaningful diagnostics." The retention
  fix is in scope, lands before the reproduction attempts, and is pinned by a
  self-test: the full combined output of a failing module's `go test` reaches
  the report, with no fixed 2000-byte slice. The rest of Q2 stands
  (reproduction first, unmodified).
* **Q3 (if the named cases are load/timing)** — budget/timeout repair with
  the 0020 S26–S32 pattern; a skip or quarantine requires a new owner ruling.
* **Q4 (coverage headroom)** — target ≥ 85% for `cmd/mcpgen` on each native
  OS, after the root-cause fix; floor unchanged at 80.
* **Q8 (coverage headroom, 2026-12-14)** — the owner reduced the target:
  "amend phase 4. hit 82%". The headroom goal is now ≥ 82% per native OS.
  Q4's 85% is superseded; floor, ruling mechanism and verification are
  unchanged.
* **Q5 (reproduction budget)** — up to ten attempts on the Windows host;
  after attempt ten without a reproduction, stop and report before any code
  change. (The question offered three; the owner set ten.)
* **Q6 (merge policy while red)** — status quo; no merge freeze is imposed;
  the required `summary` job continues to block red merges and per-PR owner
  exceptions remain as they were.
* **Uncontested recommendations that stand**: reproduce on the Windows host,
  not on darwin (darwin failed too, but Windows recurred most recently);
  option A over C in Q5's spirit — report before fixing product code.
