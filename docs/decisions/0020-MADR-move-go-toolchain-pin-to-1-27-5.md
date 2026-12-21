---
status: accepted
date: 2026-12-11
decision-makers: repository owner
consulted: "this repository at 53010eb; the Go 1.27.5 SDK sources on this macOS machine; the coordinator's measurements of 2026-12-11; a read-only GitHub API query for branch protection and rulesets; the coordinator's missing-case review of 2026-12-11"
informed: "fleet repositories that share the CI/CD contract tooling (none reads this repository's Go pin; see S11)"
---

# Move the Go toolchain pin and the floor to 1.27.5

## Context and Problem Statement

A Go security release landed on 2026-12-11. The owner ordered the fleet
environment assessed, documentation updated and the pins stable before real
coding resumes. The coordinator measured (re-check before relying on it) that
`govulncheck -mode=binary` on fleet binaries built with go1.27.4 reached the
standard-library advisories GO-2026-7037, -7038, -7039, -7049, -7051 and -7052
(`net/http`, `net/http/httputil`, `net/http/internal/http2`, `mime/multipart`,
`encoding/json`, `encoding/json/v2`), each fixed in go1.27.5. Every dev host now
runs go1.27.5 with `GOTOOLCHAIN=go1.27.5` persisted, so a local build ignores a
`toolchain go1.27.4` line. CI does not: `.github/workflows/verify.yml:40` sets
`GOTOOLCHAIN: local`, so CI builds with whatever `actions/setup-go` installs
from the literals in the workflow. Until those move, CI and the local gate
qualify different compilers.

This repository is a library plus the fleet's CI/CD contract tooling. It ships
no application binary. Its `go 1.27.0` floor was measured to carry 14 to 15
called standard-library advisories (S21), and the owner ruled the floor up to
`go 1.27.5`. With the floor equal to the preferred Go, the contract's
two-compiler matrix collapses to one compiler, which the contract tooling must
accept without duplicate cells (S22).

### Amendment, 2026-12-11 (record pass 2)

The first draft kept the `go 1.27.0` floor and left S15 and S21 open. The
owner's rulings of 2026-12-11 decide S14, S15 and S21 and add S22 and S23. The
missing-case review found the root `go.mod` untidy at HEAD (S23), the planned
gate double-dispatched (S18), and two plants that the floor raise makes
vacuous or anchorless (S22). Record pass 2 also found that `go.mod` and
`tools/versions.json` are byte-pinned generator inputs (S24) and that the R5
review test reads the working tree (S25). The chosen option, the drivers and
the state table below are rewritten for the ruled floor; the S21 measurement
is kept as the evidence for the ruling.

### Amendment, 2026-12-11 (build pass 2)

S10's check is narrowed: after the build, `git grep --cached -F 1.27.4 --
':!docs/decisions' ':!docs/reports'` returns exactly the three `go1.27.4` and
`1.27.4` fixture lines of `scripts/test_refresh_generation_pins.py` (`:36`,
`:44`, `:45`, the `be8bbcf` strings the refresher test edits from), not nothing.
Correction to S24 and the Facts: the `go mod edit -json` key is `GoDebug`, not
`Godebug`; read it so wherever this record spells the other. Two test
departures are recorded in the plan's deviation entries (owner, 2026-12-11).

### Amendment, 2026-12-12 (A13 budget exhaustion and the WSL leg; accepted)

Status: accepted by the owner on 2026-12-12, who ruled S31 "Fast tests x50, A13 x3 (Recommended)". Rows S26
to S32 of the state table are decided. (Originally: proposed, pending the owner's
approval, with S31 open.) Nothing here is built until the owner
accepts this amendment, rules S31 and approves the PLAN's Phase 4. The pin
decision of this record is unchanged. Owner ruling of 2026-12-12 that opened
it: "Diagnose it as a 0020 amendment (Recommended)".

Trigger. On the Linux machine (4 CPUs), `go test -run TestRepairA13Recovery
-count=3 -timeout 30m` of `cmd/mcpgen`, no race, failed:
`TestRepairA13Recovery (584.17s)`, `cleanup-restore (129.01s)`,
`cli_publication_test.go:456: FAIL actual CLI check: got=1 want=0`, status
`unqualified`, with `cmd/mcpgen` linux/amd64 "signal: killed / qualification
command timed out" and windows/amd64 "context deadline exceeded /
qualification command timed out"; the package line reads `1770.130s`. CI's
Linux jobs and the Linux leg of `make preflight` on `9695072` passed.

Proven (code, Go source and the coordinator's scratch logs of 2026-12-12):

* One deadline per test binary. `testing.T.Deadline` "reports the time at
  which the test binary will have exceeded the timeout specified by the
  -timeout flag" (Go 1.27.5 `src/testing/testing.go:2318-2331`); every test
  and every `-count` iteration reads the same `tstate.deadline`, and
  `-timeout 0` returns `ok == false`.
* Every CLI child's budget is cut from what is left of that deadline.
  `cliChild` (`cmd/mcpgen/cli_publication_test.go:221-238`) takes
  `time.Until(deadline)` (`:224-226`); `childBounds` (`:209-216`) returns the
  kill at `remaining - step`, the child's `-test.timeout` at
  `remaining - 2*step` and the operation budget at `remaining - 3*step`, with
  `step = min(10s, remaining/4)`. The child runs the CLI under
  `context.WithTimeout(budget)` (`:100-107`). While at least 40 s remain,
  every child's budget therefore ends at the same instant: the binary's
  deadline minus 30 s.
* Qualification runs under that context. `OSRunnerContext`
  (`cmd/mcpgen/internal/qualify/qualify.go:62-66`) bounds each `go build` and
  `go test -c` by the CLI context and by 10 minutes, and `CompileTree`
  (`:78-94`) runs the targets one after another. When the CLI context
  expires, `runCommandContext` (`internal/qualify/runner.go:83-106`) kills the
  running command ("signal: killed") or never starts the next ("context
  deadline exceeded"), and reports both as "qualification command timed out"
  (`:104-105`). That is the logged detail: darwin/arm64 passed, linux/amd64
  was killed, windows/amd64 never started.
* The arithmetic matches both logged failures. Under `-timeout 30m` the
  shared budget ends at 1800 − 30 = 1770 s; the package failed at 1770.130 s,
  584.17 s into its third iteration. A `-count=5` run under the default
  10-minute timeout (reported by the coordinator as `-race -count=5`) has its
  budget end at 570 s; its first iteration failed at 570.33 s with the same
  qualification detail, every later iteration failed within seconds ("only
  1.664613114s left before the test deadline; a CLI child needs at least
  4s", `:211-212`), and the package ended at 599.756 s.
* Separate processes pass. Three `go test -count=1 -run
  TestRepairA13Recovery -v` runs on the Linux machine, each with its own
  default 10-minute deadline, passed 3 of 3 (coordinator's diagnosis of
  2026-12-12).
* The gate runs each test binary once: `go test -vet=off -count=1 -json
  -timeout=<bound − 60>s` (`scripts/gate_common.py:28-30`, `:296`), generator
  bound 1800 s, so one A13 iteration has a 1740 s deadline. CI and the
  preflight legs run that gate.
* The parent cannot tell a cut-short qualification from a refused one.
  `runFixtureCLI` compares only the exit code (`:253-254`). A CLI whose budget
  expired exits 1 with `unqualified` or "complete candidate qualification
  required", as a genuine refusal does, so a child expected to fail (`want`
  1, at `:375`, `:400` and `:457`) that runs out of budget passes the parent's
  check. The comment at `:490-493` ("running out of time must not look like a
  qualification failure") is not met when the time that runs out is the test
  binary's own deadline.

Inferred (not measured):

* One iteration takes about 570 to 593 s on the Linux machine: under 570 s
  in each of the three passing runs (each had a 570 s budget ceiling), and
  about 593 s on average for the first two iterations of the failing run
  (1770 − 584 = 1186 s for two). 0016 measured 650 to 677 s on a 4-CPU host
  ([0016-PLAN-adopt-go-mcp-lib-in-first-fleet-consumers.md](0016-PLAN-adopt-go-mcp-lib-in-first-fleet-consumers.md),
  Phase 7 pass 2). Three iterations need about 1770 s against a 1770 s
  ceiling, so the run passes or fails on host load. The failing run's host
  had a one-minute load average of 3.1 when it was claimed, 25 s after the
  previous A13 run there ended; the passing runs' host had 0.4.
* 129 s is not the subtest's own length. `cleanup-restore` began about 1641 s
  into the run, finished its checkpoint child, and was inside its second
  child (`check`, `:456`) when the shared budget ended. No log records its
  unconstrained duration.
* CI passes and the 4-CPU host fails because of the iteration count, not the
  CPU count: one iteration fits the gate's 1740 s or the default's 570 s at
  low load; three need about 1770 s.

So the failure is not a race in the product or in the test's logic. It is a
test that needs about ten minutes of qualification per iteration, run three
times under a deadline that barely holds three, plus a defect in the test:
deadline exhaustion is reported as a qualification refusal, and can pass as
an expected one.

Decision (accepted 2026-12-12). The CLI child marks an expired budget and the parent
reports it as exhaustion, whatever the exit code (S26, S27); a genuine
refusal is reported as before (S28). Repeated A13 runs use `-timeout 0`, so
no shared wall-clock deadline decides them (S29 to S31). The change is
test-only, in `cmd/mcpgen/cli_publication_test.go`. Alternatives weighed:

* Raise `-timeout` with `-count` (N iterations times the iteration time plus
  30 s): kept as guidance for a run with a deadline, rejected as the check,
  because the wall clock still decides on a loaded host.
* A fixed child budget again: rejected; 0016 Phase 7 pass 3 replaced the
  fixed 150 s budget after it failed on a loaded host.
* Faster qualification so iterations fit (for example, build-cache reuse
  across candidate directories): not proposed; a generator design change
  outside this record, and unmeasured.
* Fix only the command: rejected, because an exhausted child expected to fail
  still passes silently.

Consequences. Good, because a deadline overrun names itself and an
expected-failure check can no longer pass on exhaustion. Bad, because the
repeat-run check at `-count=50` costs hours of two hosts' heavy queues
(S31). Neutral, because the gate's single-iteration bounds do not change.

The WSL leg of `make preflight` on `9695072` failed on the Windows laptop's
platform fault, not on this change (S32); S18 and the Confirmation are
annotated.

### Amendment, 2026-12-13 (WSL out of test rotation; proposed while S33 is open)

Trigger: record pass 2 of the fleet relocation amendment in
[0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md](0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md)
asked how its Phase 9 meets S18 (row FR61). Owner ruling, 2026-12-13, quoted
verbatim except that two host names are replaced by `[host]`, because this
repository commits no host name: "we need to figure out what we can test on the
wsl, since race obviously is not going to work. i am not going to keep fixing
that laptop's hardware in scope of anything, it is what it is, so we will need
to figure out what we can use the wsl to test vs what to avoid running on it.
this is a different scope of work, requires its own analysis and research, and
until that happens just run tests on the windows laptop [host] in native
windows, the linux [host] host, and this macos laptop."

Decided by the ruling:

* The WSL leg leaves this record's required evidence. It is not awaited, and
  it is not part of S18's or the Confirmation's evidence. S32's wait for a
  repaired platform ends: no repair is awaited.
* What WSL may run is a future record, the WSL-capability analysis the ruling
  names. This record decides nothing about it.
* Tests run on this macOS machine, the Linux machine and the Windows laptop in
  native Windows.
* 0016's Phase 9 does not wait for this record (0016 FR61).

A fact the ruling meets: `make preflight` dispatches a WSL leg by its own
design. `scripts/cicd_runtime.py:222-224` plans one job per role whose
`applicability` is `required`; `tools/cicd-profile.json:50-60` marks
`wsl-linux` `required`; `scripts/cicd_profile.py:243-249` makes a receipt
require every required role's cells, and `scripts/test_cicd_contract.py:436-438`
pins four roles and `4 * 1 * 3` `test` cells; `scripts/preflight.py:224-231`
takes no option that selects roles. As built, a `make preflight` run therefore
either sends work to WSL or certifies no receipt. This amendment changes no
tooling; the choice is row S33, open, for the owner.

What this record needs to close now, on the three hosts:

1. **S18**, in the form S33 decides. Held already: in run
   `2026-12-12T020736Z-16639` on `9695072` the darwin, Linux and native-Windows
   legs passed (PLAN, "Phase 2 step 1"); Phase 4's test-only commit `69a9b9c`
   passed `make pre-add-check` on this Mac and S31's repeat-run check on this
   Mac and the Linux machine (PLAN, "Phase 4, pass 1" and "Phase 4 step 6").
   Not held: any native-Windows run at `69a9b9c` or later, and a certified
   receipt.
2. **Phase 3's record**: the CI run of the owner's push, seven jobs plus
   `summary`, each at go1.27.5. The PLAN says "The full Phase 3 check is not
   recorded here"; a read-only `gh run view` of that run closes it.
3. **S33 ruled**, then the Completion Criteria: every row checked, none open.

Annotation, 2026-12-13 (owner ruling on S33): "Small record: WSL role
non-required (Recommended)". S33 is decided as option (a); the separate record
is
[0022-MADR-make-wsl-linux-preflight-role-non-required.md](0022-MADR-make-wsl-linux-preflight-role-non-required.md)
with its plan
[0022-PLAN-make-wsl-linux-preflight-role-non-required.md](0022-PLAN-make-wsl-linux-preflight-role-non-required.md).
This record's closure waits for that record's build and one `make preflight` on
the three hosts, whose receipt closes S18. Nothing else here changes.

### Where the Go version lives (grounding at `53010eb`)

Source of truth: `tools/versions.json:3-7` (`go.floor` `1.27.0` at `:4`,
`go.toolchain` `go1.27.4` at `:5`). Everything else is checked against it, not
read from it:

* `scripts/cicd_profile.py:184-185` fails when `tools/cicd-profile.json:15-16`
  (`go.floor`, `go.preferred`) differs from the pins.
* `scripts/verify_workflow.py:214-233` (`check_matrix`) requires the native
  matrix cells to be exactly `expected_cells([floor, preferred])` (`:370`) and
  the race cells `expected_cells([preferred])` (`:372`); `expected_cells`
  (`:210-211`) builds one cell per runner per listed version, so an equal floor
  and preferred list two identical cells per runner. `check_job_steps` refuses
  a `setup-go` version that is neither pin (`:279`); `check_toolchains`
  (`:304-337`) refuses a cell Go that is neither pin (`:313`), a
  `make setup-network` at a Go other than the preferred, and a gate at a Go
  other than its cell's. `check_document` also requires `GOTOOLCHAIN: local`
  (`:348-350`).
* `scripts/cicd_profile.py:238-264` (`required_cells`) iterates
  `versions = (floor, preferred)` (`:241`) for every `cell` leaf, and `certify`
  (`:271-304`) refuses a duplicate result row (`:282-283`).
* Runtime consumers of the pin: `scripts/prepare.py:289-291` (setup identity
  `go version` equals `go.toolchain`), `scripts/gate_common.py:323` (race
  lane), `:461` (Revive must be built with the toolchain pin),
  `scripts/cicd_cell.py:61-67` (a compiler other than the preferred is selected
  with `GOTOOLCHAIN=go<version>`) and `:146` (`for go in (floor, preferred)`;
  `record()` at `:123-126` appends one row per pass, `:164-166`).
  `scripts/probe_output_retention.py:75` iterates the same pair.
* `go.mod:3,5`, `cmd/mcpgen/go.mod:3,5`, `fleet/go.mod:3,5`: `go 1.27.0`,
  `toolchain go1.27.4`. There is no `go.work`. `fleet/go.mod` replaces the root
  module with `../`. Published libraries: the root module (tag `v0.1.0`) and
  `fleet` (tag `fleet/v0.1.0`); `cmd/mcpgen` is untagged and has no `go.sum`
  (`CHANGELOG.md:8-13`).
* `tools/versions.json:29`: `lint.golangci-lint.built-with-go` is `1.27.4`.
  `scripts/gate_common.py:426-427` and `scripts/prepare.py:310` reject a
  linter whose `--version` says it was built with any other Go, and
  `scripts/gate_common.py:461` does the same for Revive, which has no pin of its
  own and follows `go.toolchain`. `scripts/prepare.py:299-337` reinstalls both
  when the identity differs.
* `.github/workflows/verify.yml`: the three floor cells `go: "1.27.0"` at
  `:58-61`, `:66-69`, `:74-77`; literal `go: "1.27.4"` at `:65`, `:73`, `:81`
  (native), `:126`, `:130`, `:134` (race); literal `go-version: "1.27.4"` at
  `:99` (tool preparation) and `:184` (conformance); the job name
  `conformance linux/amd64 go1.27.4` at `:164`; `--go 1.27.4` at `:189`; the
  header comment "at the floor and preferred Go" at `:7`.
  `go-version: ${{ matrix.go }}` at `:106` and `:152` follows the matrix. No
  job uses `go-version-file`, so which directive that action reads does not
  matter here.
* Prose and data: `tools/cicd-profile.json:414` (the `native.matrix` context
  names "Go 1.27.0 and 1.27.4") and `:416` (evidence "eight
  environment/compiler cells times three modules"); `scripts/ci_summary.py:11`
  (a docstring example).
* Test data that mirrors the pins: `scripts/test_ci_summary.py:97-98,125`;
  `scripts/test_cicd_receipt.py:31,126,263`; `scripts/test_cicd_contract.py:438`
  (`4 * 2 * 3`, "eight environment/compiler cells") and `:441`, `:637`, `:760`,
  `:846`, `:875-876`; `scripts/test_make_tasks.py:168,171,172`;
  `scripts/test_gate.py:269`; `scripts/test_verify_workflow.py:53-57` (the
  `drop-cell` plant's anchor is the Windows floor cell) and `:76` (the
  `floor-runs-preferred` plant's literal). `scripts/test_cicd_receipt.py:337`
  uses `go version go1.27.5` as the "a changed local tool is refused" plant
  against `TOOLS` at go1.27.4 (`:31`); after the move it must name a version
  that is not the pin.
* Byte-pinned generator inputs (S24): `schema/generation-profile.json:3-6` and
  `:33-36` record the size and sha256 of `go.mod` and `tools/versions.json`;
  `cmd/mcpgen/internal/profile/profile.go:33-36` requires them and `:212-213`
  refuses "input differs from its reviewed identity". The SDK context digest
  hashes the root `go.mod` and `go.sum` bytes
  (`cmd/mcpgen/internal/sdkmap/audit.go:202-219`) and is recorded at
  `schema/sdk-map.json:476` and `protocol/api.json:9`; `profile.go:359-361`
  refuses a drifted one. The profile's own digest is pinned at
  `cmd/mcpgen/internal/profile/pins.go:9`, and the retained migration record
  `tools/r2-candidate-migration.json:5,19` carries that digest and the
  `api.json` digest, which `cmd/mcpgen/candidate_runtime_test.go:70` and
  `:219-247` compare with the qualified candidate.
* History that stays: every `1.27.4` and `1.27.0` in `docs/decisions/` and
  `docs/reports/`, and `CHANGELOG.md:159` (the 0.1.0 entry's "the Go 1.27.0
  floor"). `docs/architecture.md:6` ("require Go 1.27") stays true. No other
  `docs/` file names a Go patch version.

### Facts verified for this record

* Consumers inherit a library's `go` line, never its `toolchain` line: the Go
  documentation is quoted in go-tui-lib
  `docs/decisions/0033-MADR-raise-go-line-to-1-27-5.md` E2, and go-llmprovider-sdk
  `docs/decisions/0101-MADR-go-1-27-5-for-the-december-2026-standard-library-advisories.md`
  F7 proves it by experiment. In the installed SDK,
  `cmd/go/internal/toolchain/select.go:175-176` and `:524-527` read the `go` and
  `toolchain` lines of the main module only. This repository shows the same
  through its own `replace`: with the root at `go 1.27.5`,
  `GOWORK=off GOPROXY=off go mod tidy -diff` in an unedited `fleet` exits 1 and
  would raise fleet's `go` line to 1.27.5 (scratch trial, `edit_trial.log`).
* Offline trial on a `git archive` copy of `53010eb`, go1.27.5,
  `GOWORK=off GOPROXY=off` (scratch `tidy_trial.log`, `edit_trial.log`):
  * at HEAD, `go mod tidy -diff` exits 1 in the root (it moves
    `github.com/yosida95/uritemplate/v3 v3.0.2` and `golang.org/x/sys v0.41.0`
    from `// indirect` to the direct block) and 0 in `cmd/mcpgen` and `fleet`;
  * `go mod edit -go=1.27.5 -toolchain=none`, root first, then `go mod tidy`,
    in each module: `go.sum` unchanged in the root and `fleet`; each `go.mod`
    holds `go 1.27.5` and no `toolchain` line; `go mod tidy -diff` exits 0 and
    `go list -mod=readonly -m -f '{{.GoVersion}}'` prints `1.27.5` in all three;
  * raising only the `go` line and tidying leaves `toolchain go1.27.4` in
    `cmd/mcpgen/go.mod`, which has no requirements, so the toolchain line is
    removed explicitly (`-toolchain=none`), not left to tidy.
* With those edits and the three `tools/versions.json` values moved, `go run .
  check --repo ../.. --format json` in `cmd/mcpgen` exits 1, "profile: go.mod:
  unreviewed-input: input differs from its reviewed identity"
  (`pins_trial.log`); on an unedited copy it exits 0 (`control_check.log`).
* `scripts/test_r5_review.py` passes at HEAD (exit 0) and fails after the same
  edits in a scratch clone (exit 1, "go.mod exceeds the reviewed
  unchanged-version promotion", `review_r5_generation.py:57-58`;
  `r5_trial.log`). It is not in `SELFTESTS` (`scripts/make_tasks.py:36-38`);
  only `scripts/qualify_r5.py:23` runs it.
* `make preflight` dispatches its own legs: `scripts/cicd_runtime.py:174-187`
  routes the session leg through `run-heavy` and every other leg through
  `run-on-host --need <os>`, adding `--race` to race roles and `--distro` to
  WSL. `scripts/make_tasks.py:181-182` refuses preflight inside a queued worker
  ("preflight queues its own host jobs; run it alone, outside a queued
  worker"), and `:183-195` queues every other heavy goal under `run-heavy`
  itself. Each leg's setup leaf prepares the pinned tools with network
  (`scripts/cicd_cell.py:139-140`; the cell's `--offline` flag, `:90`, is not
  passed by `scripts/preflight.py:152`), so the legs rebuild golangci-lint and Revive on
  their hosts. The WSL leg waits in the Windows laptop's one native queue
  (`run-on-host` usage text, "A WSL winner ... waits in the laptop's one
  native queue").
* `golang.org/x/net` and `golang.org/x/crypto` are in none of the three
  modules (`go list -m all` and `go mod why -m` in each: "main module does not
  need module"; neither string appears in any `go.sum`), so GO-2026-7051 and
  -7052 via `x/net` and GO-2026-5932 via `x/crypto` do not apply here.
* `govulncheck ./...` on this macOS machine at go1.27.5 against each module at
  `53010eb`: all three exit 0. The root and `fleet` report 3 vulnerabilities in
  required modules their code does not call (GO-2026-6629, GO-2026-5970,
  GO-2026-5024); none is in the advisory list above.
* Branch `main` has no branch protection and the repository has no rulesets
  (GitHub API, read-only, 2026-12-11), so no required-check name embeds
  `go1.27.4`.
* The one fleet module that requires this library is
  `mcp-server-duckduckgo` (`go.mod:3` `go 1.27.0`, `:11-12` `v0.1.0` of the
  root and `fleet`). The MCP servers are outside this program (owner: "leave
  out the mcp servers"). No other fleet repository reads this repository's
  `tools/versions.json`, `tools/cicd-profile.json` or `scripts/cicd_runtime.py`.
* go1.27.4 is in the module cache on this macOS machine and runs as
  `GOTOOLCHAIN=local $GOMODCACHE/golang.org/toolchain@v0.0.1-go1.27.4.darwin-arm64/bin/go`
  (`GOMODCACHE` from `go env GOMODCACHE`); `GOTOOLCHAIN=go1.27.4` fails only
  because an empty `golang.org/dl` wrapper shadows it. No check in this pair
  needs go1.27.4: every red-first check is a plant on a scratch copy.

## Decision Drivers

* CI must qualify the compiler the fleet now runs, and the fixed advisories must
  not be reachable in anything CI builds.
* The owner's floor ruling: "raise go-mcp-lib's floor to 1.27.5 too".
* One source of truth: the pins move in `tools/versions.json` and every checked
  copy moves with it, or the contract tests fail.
* No compatibility engineering (owner ruling: "There is no need for backwards
  compatibility engineering").
* The contract must still test two compilers at the next Go minor, when floor
  and preferred diverge again.
* Owner approval and owner-held tags and pushes.

## Considered Options

* Move every preferred-Go pin to go1.27.5 and keep the `1.27.0` floor.
* Move only the `toolchain` lines and the workflow, leaving `built-with-go` and
  the profile at 1.27.4 until the gate objects.
* Raise the floor to `go 1.27.5` as well, move every pin, and let the contract
  collapse equal floor and preferred pins to one compiler.

## Decision Outcome

Chosen option: "Raise the floor to `go 1.27.5` as well, move every pin, and
let the contract collapse equal floor and preferred pins to one compiler",
because the owner ruled the floor up ("raise go-mcp-lib's floor to 1.27.5
too"), because the measured floor carried 14 to 15 called advisories (S21),
and because the contract tests make the pins one set
(`scripts/cicd_profile.py:184`, `scripts/verify_workflow.py:370`), so half a
move leaves a gate that refuses its own tools.

### State table

| ID | Condition | Status and outcome | Check that pins it |
| :--- | :--- | :--- | :--- |
| S1 | `go.toolchain` and `go.floor` pins | decided: `tools/versions.json:4` `floor` `1.27.5`, `:5` `toolchain` `go1.27.5` | `scripts/test_cicd_contract.py::test_profile_matches_the_executing_owners`; `setup.go` in `make preflight` (`scripts/prepare.py:289-291`) |
| S2 | root, `cmd/mcpgen` and `fleet` `go.mod` | decided: `go 1.27.5` and no `toolchain` line in all three, by `go mod edit -go=1.27.5 -toolchain=none` (root first, since `fleet` replaces it) then `go mod tidy`. The diff of each `go.mod` is the `go` line, the removed `toolchain` line and, in the root only, the two moves of S23; `go.sum` does not change | per module: `go list -mod=readonly -m -f '{{.GoVersion}}'` prints `1.27.5`; `go mod tidy -diff` exits 0; `git diff -- '*go.sum'` empty; `git grep -n '^toolchain' -- '*go.mod'` empty; `go build ./...` |
| S3 | profile `go.floor`, `go.preferred` and the `native.matrix` text | decided: `tools/cicd-profile.json:15-16` both `1.27.5`; `:414` names "Go 1.27.5" (one compiler); `:416` evidence "four environment cells times one compiler times three modules" | `scripts/cicd_profile.py:184` through `scripts/test_cicd_contract.py::test_real_profile_covers_every_area` |
| S4 | CI native matrix (linux, macOS, windows) | decided: one cell per runner, `go: "1.27.5"`; the three floor cells (`verify.yml:58-61`, `:66-69`, `:74-77`) are deleted; the header comment `:7` says floor and preferred coincide | `scripts/test_verify_workflow.py::test_repository_workflow_satisfies_the_contract` |
| S5 | CI race matrix (linux, macOS, windows) | decided: the three cells are `go: "1.27.5"`. WSL race stays excluded (`tools/cicd-profile.json:50-59`) | same, plus `scripts/test_cicd_contract.py:440-441` (race cells at the preferred Go) |
| S6 | CI tool-preparation and conformance literals, job name, `ci_summary` argument, `scripts/ci_summary.py:11` example | decided: `1.27.5` / `go1.27.5` at `verify.yml:99,164,184,189` and the docstring | `test_verify_workflow.py` (setup-network at the preferred Go) and `scripts/test_ci_summary.py` |
| S7 | `GOTOOLCHAIN: local` in CI | decided: unchanged; the literals are the only way CI gets 1.27.5. Whether `setup-go` resolves `1.27.5` on the hosted runner images is checked by the first CI run on the owner's push | CI on the owner's push (PLAN Phase 3) |
| S8 | golangci-lint and Revive builds | decided: `tools/versions.json:29` `built-with-go` `1.27.5`; this macOS machine rebuilds both with `make setup-network` (which queues itself under `run-heavy`, `scripts/make_tasks.py:183-195`); the Linux machine, the Windows laptop and WSL rebuild them in `make preflight`'s own setup leaf (`scripts/cicd_cell.py:139-140`). golangci-lint stays `2.15.0` and Revive at its pin | `scripts/test_gate.py`, `scripts/test_make_tasks.py::test_documentation_tool_identity_controls`, `make lint-selftest`; `golangci-lint --version` and `go version -m` on the rebuilt Revive show go1.27.5; each preflight leg's `setup` result passes |
| S9 | test data that mirrors the pins | decided: moves to go1.27.5 where it is the pinned value (`test_ci_summary.py:97-98,125`, `test_cicd_receipt.py:31,126,263`, `test_cicd_contract.py:441,637,760,846,875-876`, `test_make_tasks.py:168,171,172`, `test_gate.py:269`). The `test_cicd_receipt.py:337` plant moves to `go1.27.6`. `test_make_tasks.py` keeps `go1.26.0` as its wrong builder. The `go 1.27.0` scratch modules and identity data listed in the PLAN's "Stays" stay | each named test; the `:337` plant shown failing on a scratch copy when set to the pin |
| S10 | History in `docs/decisions/`, `docs/reports/` and `CHANGELOG.md:159` | decided: unchanged | `git grep -n -F 1.27.4` outside `docs/decisions` and `docs/reports` returns nothing after the change |
| S11 | Consumers of the library | decided: consumers inherit `go 1.27.5` when a future root or `fleet` tag carries it (go-tui-lib `0033-MADR-raise-go-line-to-1-27-5.md` E2; go-llmprovider-sdk `0101-MADR-go-1-27-5-for-the-december-2026-standard-library-advisories.md` F7); until then nothing changes for them. The one fleet consumer, `mcp-server-duckduckgo`, is outside this program; its next bump of this library raises its `go` line through `go mod tidy`. No sibling reads this repository's pin, profile or `cicd_runtime.py` | the sibling `go.mod` search at Phase 0; `git grep -n 1.27 -- scripts/cicd_runtime.py` empty |
| S12 | `golang.org/x/net`, `golang.org/x/crypto` | out of scope: in none of the three modules' graphs | `GOFLAGS=-mod=readonly go mod why -m` in each module at Phase 0 |
| S13 | `govulncheck` | decided: per module, `govulncheck ./...` at go1.27.5 reports none of GO-2026-7037, -7038, -7039, -7049, -7051, -7052. The floor is the preferred Go, so no separate floor scan exists. The 3 uncalled findings are follow-ups | `govulncheck ./...` exit 0 per module; `make vuln-evidence` |
| S14 | Release | decided (owner, 2026-12-11, ruling 5.2): "no library tags now: go-llmprovider-sdk, go-tui-lib, acp-go-sdk2 and go-mcp-lib floors ride their next releases". No tag; the raised floor reaches consumers with the next root or `fleet` tag. Tags are the owner's | no tag in the PLAN |
| S15 | Changelog | decided (owner, 2026-12-11, ruling 5.4): "go-mcp-lib gets a `Changed` changelog entry (floor raised to Go 1.27.5 for the 2026-12-11 advisories; the development pin is go1.27.5)". A `### Changed` section under `[Unreleased]`, above `### Fixed`, holds that one entry | `make markdownlint`; read the `[Unreleased]` section |
| S16 | Required status checks that name `go1.27.4` | decided: none; `main` is unprotected and has no rulesets, so renamed or deleted jobs break no required check | the `gh api` branch-protection and rulesets queries re-run at Phase 0 |
| S17 | CI on Linux, macOS and Windows | decided: the owner's push runs three native, three race and one conformance job, all at go1.27.5, plus `summary`. A job at another Go fails its `Check native identity` step (`scripts/ci_summary.py native --go`) | CI on the owner's push |
| S18 | Local gate | decided: `make preflight` runs once, from this macOS machine, unwrapped: it refuses to run inside a queued worker (`scripts/make_tasks.py:181-182`) and dispatches its own legs (`scripts/cicd_runtime.py:174-187`). One heavy run per host holds because each leg waits in its host's queue (WSL in the Windows laptop's one native queue) and the coordinator schedules no other heavy run on any fleet host while it runs. `-race` runs on darwin, Linux and native Windows, never WSL. Amended 2026-12-12 (accepted): the WSL leg is blocked by the Windows laptop's platform fault (S32). Amended 2026-12-13 (owner ruling, amendment of that date): WSL is out of test rotation; the WSL leg leaves the required evidence, and the WSL-capability analysis is a future record. The evidence on this macOS machine, the Linux machine and the Windows laptop in native Windows takes the form S33 decides | ~~`make preflight` exit 0; its receipt certifies twelve `test` cells (four environments times one compiler times three modules) plus the race, session and every-role leaves~~ (pass 1 check, kept until S33 is ruled; it cannot pass with WSL out of rotation) S33's ruled check. **Closed 2026-12-15:** the receipt for `c070de7`, the commit that built [0022-MADR-make-wsl-linux-preflight-role-non-required.md](0022-MADR-make-wsl-linux-preflight-role-non-required.md), certifies `make preflight` exit 0 on the three hosts: nine `test` cells, nine `race` cells, three `setup` rows, no `wsl-linux` row, nothing run on WSL (the PLAN's "State, 2026-12-15") |
| S19 | Dirty tree at staging | decided: the tree was clean at `53010eb` apart from this pair and its index row; the build stages by path only the files it changed and shows `git diff --cached --stat` before the owner commits | `git status --porcelain` before and after |
| S20 | Rollback | decided: revert the single change, then re-run `make setup-network` so the tools match the reverted pin; nothing migrates | `git revert` of the commit |
| S21 | The `go 1.27.0` floor | decided (owner, 2026-12-11, ruling 1): "raise go-mcp-lib's floor to 1.27.5 too": `go 1.27.5` in all three modules and `tools/versions.json:4` | S1, S2 and S22's checks |
| S22 | The contract when floor equals preferred | decided (owner, 2026-12-11, ruling 5.5): "when the floor equals the preferred version, deduplicate the cells and keep both pins". One helper, `compiler_versions(floor, preferred)` in `scripts/cicd_profile.py`, returns the floor then the preferred with duplicates removed; `required_cells` (`:241`), `check_matrix`'s native call (`verify_workflow.py:370`), `run_cells` (`cicd_cell.py:146`) and `probe_output_retention.py:75` use it. The `drop-cell` plant is re-anchored on a remaining Windows cell; the `floor-runs-preferred` plant becomes `cell-go-unpinned` with a literal that is neither pin; a synthetic floor-below-preferred profile and workflow keep the two-compiler path tested, with the `floor-runs-preferred` plant moved onto it | `test_cicd_contract.py:438` asserts `4 * 1 * 3` on the real profile and `4 * 2 * 3` on the synthetic one; `test_verify_workflow.py` accepts the real workflow, accepts the synthetic six-cell workflow, refuses a duplicated cell, and catches every plant; each new check seen failing with the helper's deduplication removed, on a scratch copy |
| S23 | The root `go.mod` is untidy at HEAD (pre-existing) | decided (owner, 2026-12-11, ruling 5.6): "go-mcp-lib's already-untidy root `go.mod` is tidied in this change, recorded as a row (the two requirements that move from `// indirect` to direct)": `github.com/yosida95/uritemplate/v3 v3.0.2` and `golang.org/x/sys v0.41.0` move to the direct block, versions unchanged. No gate checked tidiness before; the PLAN adds `go mod tidy -diff` per module | `go mod tidy -diff` exit 1 in the root at HEAD (seen, scratch) and exit 0 in all three modules after; `go mod edit -json` shows the same requirement paths and versions before and after |
| S24 | `go.mod` and `tools/versions.json` are byte-pinned generator inputs | decided (owner, 2026-12-11, QB): "Accept, tightened (Recommended)": the refresher is the standing route for Go-pin-only changes, and its refusal covers every `go mod edit -json` field other than the `go` and `toolchain` lines and S23's tidy moves, `Godebug`, `Tool` and `Ignore` included (the delta review found step 1 omitted those three, so a `godebug`, `tool` or `ignore` change would have passed as a pin change); derived from rulings 1 and 5.6 and the repository's precedent (`be8bbcf` changed `go.mod` and `tools/versions.json` together with `schema/generation-profile.json`, `schema/sdk-map.json`, `cmd/mcpgen/internal/profile/pins.go`, `protocol/api.json`, `protocol/generated-manifest.json` and `tools/r2-candidate-migration.json`): this change refreshes the same identity chain. A committed script, `scripts/refresh_generation_pins.py`, modelled on `scripts/review_r5_generation.py`, refuses any input change other than the `go` and `toolchain` lines, the tidy moves (S23) and the derived identities, and its step 1 compares every field of `go mod edit -json` other than those, `Godebug`, `Tool` and `Ignore` included, refreshes the chain, archives the previous migration record as `tools/r2-candidate-migration-pre-0020.json`, and publishes through `mcpgen generate`. Its plants are `scripts/test_refresh_generation_pins.py`, added to `SELFTESTS`. Alternatives weighed: a one-off by hand (rejected: every later Go patch repeats it, and "a script worth running twice is a script in the repository"); removing `go.mod` and `tools/versions.json` from the reviewed generator inputs (rejected: a generator design change to 0002's review boundary, outside this record) | `go run . check --repo ../.. --format json` in `cmd/mcpgen` exit 1 before the refresh (seen, scratch) and exit 0 after; `make generate-check`; the `cmd/mcpgen` tests in `make preflight` (`profile_test.go`, `candidate_runtime_test.go:70`); the new test's plants, including a `godebug` change refused; in the build phase a dated pointer note in `0002-MADR-build-schema-driven-mcp-framework.md` records that the refresher is the standing route for Go-pin-only changes. *Note, 2026-12-20 (0027 N5 and N4):* the standing route also covers the `conformance.npm` pin (`("conformance", "npm")` joined `MASKED_PINS`), and when no generated file changes, its "generation already installed" path refreshes the migration record's `profile-sha256`; see [0027-MADR-move-the-npm-pin-to-12-2-3.md](0027-MADR-move-the-npm-pin-to-12-2-3.md) |
| S25 | `scripts/test_r5_review.py` reads its candidate files from the working tree | decided: it reads them from `be8bbcf`, the R5 installation commit (the last commit to write `go.mod`, `tools/versions.json`, `schema/generation-profile.json` and `schema/sdk-map.json`; `go.sum` is unchanged since `d0da741`), so the R5 review stays a fixed record of R5. The delta review found this does not loosen the test: the positive control and all four plants still run against the same reviewer; what stops being asserted ("the working tree still equals R5's candidate") was incidental and is false by design after any later input change, which `mcpgen check` (`profile.go:212-213`) and S24's refresh now hold. The commit is named as a full-SHA constant beside `BASE`, and the positive-control assertion stays first | `python3 -B -m unittest test_r5_review` exit 0 after the change; seen failing (exit 1) after the edits without this fix, scratch clone |
| S26 | A CLI child's budget expires before the CLI returns (`-count` iterations share one deadline, or earlier tests used it up) | decided (amendment 2026-12-12, accepted): after `runCLIPrinter` returns (`cli_publication_test.go:105-107`), the child writes `CLI_BUDGET_EXHAUSTED budget=<d>` to stderr when its context's error is `context.DeadlineExceeded`; `runFixtureCLI` and the checkpoint path (`:442-446`) fail with "FAIL CLI child budget exhausted: <mode> budget <d> elapsed <d>" plus the envelope's failing targets (`checkpointFailure`), never "got=1 want=0" | new `TestCLIChildBudgetExhaustionIsReported`: case `marker` (a `check` child with `GO_MCP_CLI_BUDGET=1ns` writes the marker; seen failing at HEAD) and case `checkpoint` (a `staged` child with a 1 ns budget is reported as exhausted through the checkpoint path); plants P1 and P3 |
| S27 | A child expected to fail (`want` 1) exhausts its budget | decided (amendment 2026-12-12, accepted): the marker fails the parent even when the exit code equals `want` | `TestCLIChildBudgetExhaustionIsReported` case `expected-failure` (a `generate` child, `want` 1, 1 ns budget, reported as exhausted and not accepted); plant P2 |
| S28 | Qualification really fails inside the budget (a compile error; one command past qualify's 10-minute bound, `qualify.go:64`) | decided (amendment 2026-12-12, accepted): unchanged, reported as a qualification failure with its detail; no marker, because the CLI context has not expired | `TestRepairA13Recovery/failed-compilation-diagnostics` and A13's `want` 1 children pass; `TestCLIChildBudgetExhaustionIsReported` case `no-marker` (an `inspect` child with normal bounds writes no marker); plant P4 |
| S29 | `-count=N` under a finite `-timeout` | decided (amendment 2026-12-12, accepted): outside the test's control, one deadline per binary (`testing.go:2318-2331`); a run whose deadline is too short fails with S26's message. A13 repeated with a deadline needs at least N iterations' time plus 30 s; the repeat check uses `-timeout 0` | S26's checks; S31 runs with `-timeout 0` |
| S30 | No test deadline (`-timeout 0`) | decided (amendment 2026-12-12, accepted): bounds unchanged: each child gets the 10m10s window of `cli_publication_test.go:223` (kill 10m, child timeout 9m50s, budget 9m40s), a hang guard; `runFixtureCLI` logs each child's mode, exit, elapsed time and budget with `t.Logf`, so the repeat run measures the margin | `TestCLIChildBudgetFollowsDeadline`'s no-deadline branch (`:504-507`) in S31's run; the largest logged child time is recorded in the execution record |
| S31 | The repeat-run check | decided (owner, 2026-12-12): "Fast tests x50, A13 x3 (Recommended)". On the Linux machine through `run-on-host --need linux --race --timeout 0` (`--race` places the run off WSL; the command has no `-race`) and on this Mac through `run-heavy --timeout 0`, from `cmd/mcpgen`: the fast tests `env GOMAXPROCS=2 go test -run '^(TestCLIChildBudgetFollowsDeadline\|TestCLIChildBudgetExhaustionIsReported\|TestCheckpointFailureKeepsQualificationDetail)$' -count=50 -timeout 0 -v .`, then `env GOMAXPROCS=2 go test -run '^TestRepairA13Recovery$' -count=3 -timeout 0 -v .`; with `-timeout 0` in both `go test` and the queue, no wall-clock deadline decides. About 1.5 to 2 hours of queue per host. A13 failures rarer than one in three iterations are not measured (the cause is proven by the deadline arithmetic). (Originally open, with the full A13 x50 form at about 8 hours per host as the alternative.) | exit 0 for each command on both hosts, no `FAIL` line, the largest logged child time |
| S32 | The WSL leg of `make preflight` on `9695072` | decided (amendment 2026-12-12, accepted): blocked by the Windows laptop's platform fault, not by this change. In run `2026-12-12T020736Z-16639` the leg failed in `TestRepairA13Recovery` at 42.58 s because the linker panicked inside a qualification build (`cmd/link/internal/ld/dwarf.go:2135`); a separate assessment found the laptop's WSL VM kernel-panicking six times in 26 hours and Go crashing on byte-identical binaries. The darwin, Linux and native Windows legs passed. No receipt is certified; S18's exit 0 and the Confirmation's four green legs wait for a WSL leg on a repaired platform. No change in this repository. Amended 2026-12-13 (owner ruling): no repair is awaited; WSL is out of test rotation, and no WSL leg is part of this record's evidence (S18, S33) | the preflight log; ~~a WSL leg after the platform repair~~ none further (amended 2026-12-13) |
| S33 | `make preflight` dispatches the WSL leg by its own design, while WSL is out of test rotation (amendment 2026-12-13) | **decided** (owner, 2026-12-13, "Small record: WSL role non-required (Recommended)"): option (a), carried by [0022-MADR-make-wsl-linux-preflight-role-non-required.md](0022-MADR-make-wsl-linux-preflight-role-non-required.md) (proposed). This row closes when that record is built; S18 closes on one `make preflight` receipt for the three hosts after it. The options as put to the owner follow, unchanged. ~~**open**, the owner's:~~ (a) *Recommended:* a separate go-mcp-lib record, scoped in by the owner, sets the `wsl-linux` role to a non-required `applicability` with the ruling as its `reason` (`scripts/cicd_profile.py:90-91` accepts that), so `make preflight` plans three legs and a receipt needs three environments' cells (nine `test` cells with three modules, six after 0016 Phase 9); one run at `HEAD` then closes S18 with a certified receipt. Cost: a tooling change and its own record pair in a repository paused except for the fleet move (0016 FR01); `scripts/test_cicd_contract.py:436-438` changes with it; the WSL-capability record may later restore the role. (b) Close on evidence already held, without a receipt: S18's check becomes "the darwin, Linux and native-Windows legs of a `make preflight` run at a commit carrying the pin change passed" (held for `9695072`), with Phase 4's commit covered by S31 on this Mac and the Linux machine and by the hosted Windows jobs of Phase 3's CI run; no new `make preflight` run while WSL stays required. Cost: no receipt certifies this record; Phase 4's test-only change gets no run on the Windows laptop (heavy gate leaves need session-host state, `scripts/make_tasks.py:186-188`, so a remote `make` lane is not a substitute); and `make preflight` cannot exit 0 for any record here until the profile changes. (c) Keep S18's receipt check and leave this record `in-progress` until the WSL-capability record decides the profile. Cost: the record stays open with no date, and no `make preflight` run is possible meanwhile without sending work to WSL | after the ruling: (a) that record's receipt for `HEAD`; (b) the run log of `9695072`, S31's logs and Phase 3's CI run; (c) none until then. **Closed 2026-12-15:** option (a) was built at `c070de7` and its receipt exists (row S18) |

#### S21 the floor (decided; measured 2026-12-11)

The measurement that led to the ruling:

* No `verify.yml` job runs `govulncheck`. The floor jobs were the three native
  cells at `go: "1.27.0"`; they compile and test but scan nothing.
  `make vuln-evidence` is a local `preflight`/`verify-receipt` leaf at the
  preferred Go (`scripts/cicd_cell.py:190`).
* `govulncheck` v1.9.0 `./...` per module, `GOFLAGS=-mod=readonly`: under
  `GOTOOLCHAIN=go1.27.0` exit 3 in all three modules, reporting 15 (root), 15
  (`cmd/mcpgen`) and 14 (`fleet`) called standard-library vulnerabilities,
  including GO-2026-7049, -7051, -7052 and -7038. Under `GOTOOLCHAIN=go1.27.5`,
  exit 0 in all three. Outputs: scratch files `gmcplib-vuln1270-*.txt` and
  `gmcplib-vuln1275-*.txt`.

The owner chose option 2 of the first draft, "Raise the floor to `1.27.5`".
Its stated costs are answered here: the matrix design by S22, the consumer
effect by S11 and the release question by S14.

## Consequences

* Good, because CI, the local gate and every dev host agree on go1.27.5, and
  the declared floor carries none of the measured advisories.
* Good, because the contract keeps both pins and its two-compiler path stays
  tested for the next Go minor.
* Bad, because a consumer of the next tag needs Go 1.27.5 or later.
* Bad, because a Go pin move now also refreshes the generator identity chain
  (S24); the committed script makes that repeatable.
* Bad, because every host rebuilds golangci-lint and Revive once; until then the
  gate refuses them by design.

### Confirmation

Phase 0 re-grounds the cited lines. The build is confirmed when every row's
check passes, `make preflight` is green on all four legs, `govulncheck ./...`
is clean per module, and the CI run on the owner's push shows go1.27.5 in
every cell.

Amended 2026-12-12 (accepted): the WSL leg is blocked by the Windows laptop's
platform fault (S32), so the four green legs wait for its repair; Phase 4 is
confirmed by S26 to S31's checks.

Amended 2026-12-13 (owner ruling; amendment of that date): WSL is out of test
rotation, so "four legs" reads "the darwin, Linux and native-Windows legs", in
the form S33 decides. No repair is awaited.

## Pros and Cons of the Options

### Move every preferred-Go pin, keep the 1.27.0 floor

* Good, because the matrix and contract code need no change.
* Bad, because the declared floor carries 14 to 15 called advisories that
  nothing scans (S21).

### Move only the `toolchain` lines and the workflow

* Bad, because `scripts/cicd_profile.py:184` and the `built-with-go` check fail,
  so the gate refuses its own tools.

### Raise the floor to 1.27.5 and collapse equal pins

* Good, because the floor carries no known advisory and CI tests exactly the
  floor.
* Good, because keeping both pins means the next Go minor needs no contract
  rewrite.
* Bad, because three contract call sites, two plants and two new tests change,
  and the generator identity chain is refreshed.

## More Information

* Plan: [0020-PLAN-move-go-toolchain-pin-to-1-27-5.md](0020-PLAN-move-go-toolchain-pin-to-1-27-5.md).
* The pin was set when the stage 1 modules and tool pins landed (commit
  `c1b90c6`; [0004-REPORT-stage-1-modules-tool-pins-gates.md](../reports/0004-REPORT-stage-1-modules-tool-pins-gates.md)).
  No earlier MADR records a pin move, so this record is modelled on
  [0019-MADR-accept-a-legacy-ping-that-carries-no-params.md](0019-MADR-accept-a-legacy-ping-that-carries-no-params.md)
  for shape and on the qualification gates of
  [0016-PLAN-adopt-go-mcp-lib-in-first-fleet-consumers.md](0016-PLAN-adopt-go-mcp-lib-in-first-fleet-consumers.md),
  whose 2026-11-29 deviation records that `tools/versions.json` is a
  byte-pinned generator input.
* Owner rulings of 2026-12-11 recorded here: 1 (S21), 5.2 (S14), 5.4 (S15),
  5.5 (S22) and 5.6 (S23), under "Accept all eight (Recommended)".
