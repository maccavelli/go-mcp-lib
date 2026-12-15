---
status: in-progress
date: 2026-12-12
associated-madr: "0020-MADR-move-go-toolchain-pin-to-1-27-5.md"
---

# Implement the move of the Go toolchain pin and the floor to 1.27.5

Associated MADR: [0020-MADR-move-go-toolchain-pin-to-1-27-5.md](0020-MADR-move-go-toolchain-pin-to-1-27-5.md)

## Goal

Every Go pin of this repository reads 1.27.5: `go 1.27.5` with no `toolchain`
line in all three modules, `floor` and `toolchain` in `tools/versions.json`,
`floor` and `preferred` in the profile, and every CI cell. The contract
collapses equal pins to one compiler and still tests two. The generator
identity chain is refreshed, the gate and `govulncheck` are clean, and CI on
the owner's push runs every cell at go1.27.5.

## Scope

In: the files below, `go mod tidy` per module (with the root's two
requirement moves, MADR S23), the generator identity refresh (S24), the
changelog entry (S15) and the records index. Out: dependency versions,
golangci-lint and Revive versions, the three uncalled `govulncheck` findings,
any tag or push, any other repository.

Predecessors: none. This repository consumes no fleet library whose pin moves
in this program. Its `make preflight` occupies every fleet host at once, so the
coordinator runs it in its own wave (the review's wave 4).

### Files that change together, and the test that proves each

| File | Change | Proof |
| :--- | :--- | :--- |
| `go.mod:3,5`, `cmd/mcpgen/go.mod:3,5`, `fleet/go.mod:3,5` | `go 1.27.5`, `toolchain` line removed (`go mod edit -go=1.27.5 -toolchain=none`, root first) | S2's checks |
| `go.mod:7-22` (root only) | tidy moves `github.com/yosida95/uritemplate/v3 v3.0.2` and `golang.org/x/sys v0.41.0` to the direct block (S23) | `go mod tidy -diff` exit 0; `go mod edit -json` requirement set unchanged |
| `tools/versions.json:4`, `:5`, `:29` | `floor` `1.27.5`, `toolchain` `go1.27.5`, `built-with-go` `1.27.5` | `test_cicd_contract.py::test_profile_matches_the_executing_owners`; `setup.go` in `make preflight`; `scripts/test_gate.py`; `test_make_tasks.py::test_documentation_tool_identity_controls`; `make lint-selftest` |
| `tools/cicd-profile.json:15-16`, `:414`, `:416` | `floor` and `preferred` `1.27.5`; context "at Go 1.27.5"; evidence "receipt results: four environment cells times one compiler times three modules" | `cicd_profile.py:184` via `test_real_profile_covers_every_area` |
| `scripts/cicd_profile.py` | new `compiler_versions(floor: str, preferred: str) -> list[str]`, returning `list(dict.fromkeys((floor, preferred)))`; `required_cells` (`:241`) uses it | the new and changed tests in `test_cicd_contract.py` |
| `scripts/verify_workflow.py:370` | native: `check_matrix(name, job, cicd_profile.compiler_versions(floor, preferred))`; `:279` and `:313` sets unchanged | `test_verify_workflow.py` (below) |
| `scripts/cicd_cell.py:146` | `for go in cicd_profile.compiler_versions(floor, preferred):` | `make preflight` receipt certified (a duplicate row is refused, `cicd_profile.py:282-283`) |
| `scripts/probe_output_retention.py:75` | iterates `compiler_versions(pins["floor"], pins["toolchain"].removeprefix("go"))` | `python3 -B -m py_compile`; the helper's unit test |
| `.github/workflows/verify.yml` | delete the floor cells `:58-61`, `:66-69`, `:74-77`; `1.27.4` to `1.27.5` at `:65,73,81,99,126,130,134,184,189` and the job name `:164`; header `:7`: native runs "at the floor and preferred Go (one cell per target while they are equal)" | `test_verify_workflow.py::test_repository_workflow_satisfies_the_contract` |
| `scripts/ci_summary.py:11` | docstring example `--go 1.27.5` | read |
| `scripts/test_cicd_contract.py:438`, `:441` | `4 * 1 * 3`, message "FAIL four environment cells times one compiler times three modules"; race set at `"1.27.5"` | itself |
| `scripts/test_cicd_contract.py` (new tests) | `compiler_versions` unit cases (equal pins give one, unequal give floor then preferred); a synthetic profile (`real_profile()` deep-copied, `floor` `1.27.0`) gives `4 * 2 * 3` `test` cells and race at the preferred Go only | seen failing on a scratch copy with deduplication removed |
| `scripts/test_cicd_contract.py:637,760,846,875-876` | `1.27.5` | itself |
| `scripts/test_verify_workflow.py:53-57` | `drop-cell` re-anchored on the native Windows cell at `go: "1.27.5"` (its first occurrence is the native job) | the plant case |
| `scripts/test_verify_workflow.py:76` | `floor-runs-preferred` becomes `cell-go-unpinned`: literal `"1.26.0"`, expected text "not a pinned Go version" (`verify_workflow.py:279`). A literal `"1.27.5"` would equal every cell's Go and pass vacuously | the plant case |
| `scripts/test_verify_workflow.py` (new tests) | (1) synthetic two-compiler contract: pins with `floor` `1.27.0`, the real workflow with a `1.27.0` cell inserted before each native cell (three insertions, count asserted), `check_document` returns no error; the `floor-runs-preferred` plant (`go-version: "1.27.5"` in place of `${{ matrix.go }}`) on it is caught ("not the cell's Go"). (2) a real workflow with the native linux cell duplicated is refused ("native matrix") | seen failing on a scratch copy with deduplication removed |
| `scripts/test_ci_summary.py:97-98,125` | fixture `go1.27.5` | itself |
| `scripts/test_cicd_receipt.py:31,126,263`, `:337` | fixtures `go1.27.5`; the `:337` plant `go1.27.6` | itself; the plant seen failing at the pin |
| `scripts/test_make_tasks.py:168,171,172` | `go1.27.5` (keep `go1.26.0` as the wrong builder) | itself |
| `scripts/test_gate.py:269` | `go1.27.5` | itself |
| `scripts/test_r5_review.py:16-23` | candidate files read with `git show be8bbcf:<name>` instead of the working tree (S25) | itself, exit 0 |
| `scripts/refresh_generation_pins.py` (new) | the identity refresh of S24, specified below | `scripts/test_refresh_generation_pins.py`; `make generate-check` |
| `docs/decisions/0002-MADR-build-schema-driven-mcp-framework.md` | dated pointer note (build phase): `scripts/refresh_generation_pins.py` is the standing route for Go-pin-only generator input changes and refuses any other field (0020 S24, owner QB) | `make check-records` |
| `scripts/test_refresh_generation_pins.py` (new); `scripts/make_tasks.py:36-38` | its plants; added to `SELFTESTS` | `make gate-selftest` |
| `schema/generation-profile.json`, `schema/sdk-map.json:476`, `cmd/mcpgen/internal/profile/pins.go:9`, `protocol/api.json:9`, `protocol/generated-manifest.json`, `tools/r2-candidate-migration.json`, new `tools/r2-candidate-migration-pre-0020.json` | written by the refresh script and `mcpgen generate`; no hand edit | `go run . check` exit 0 in `cmd/mcpgen`; the `cmd/mcpgen` tests in `make preflight` |
| `CHANGELOG.md:15-17` | `### Changed` above `### Fixed` under `[Unreleased]`: "The minimum Go version of every module is now 1.27.5, for the Go security advisories of 2026-12-11; the development and CI toolchain is go1.27.5." | `make markdownlint`; read |
| `docs/README.md:49-50` | the two 0020 rows: title and status | `make check-records` |

### Stays (test data or history, not pins; each verified in Phase 0)

* The `go 1.27.0` scratch modules: `cmd/mcpgen/internal/sdkmap/repair_test.go:137`,
  `cmd/mcpgen/lint_runner_test.go:41`, `fleet/recall/testdata/legacyrecall/go.mod.txt:3`,
  `internal/contracttest/legacypeer/go.mod.txt:3`,
  `internal/contracttest/consumers/legacypeer/go.mod.txt:3`,
  `scripts/probe_output_retention.py:68`, `scripts/test_gate.py:43,83`,
  `scripts/test_library_layout.py:19-25,162,184`, `scripts/test_make_tasks.py:333`.
  The legacy peers require only go-sdk v1.6.1, and the layout consumer replaces
  a synthetic library at `go 1.27.0`, so none inherits the new floor.
* `scripts/test_ci_summary.py:115` (a wrong-version case);
  `scripts/test_cicd_contract.py:850`, `:874` (identity and deduplication data).
* `scripts/test_refresh_generation_pins.py:36`, `:44`, `:45` (added by this change;
  amendment 2026-12-11, pass 2): the `go1.27.4` and `1.27.4` strings are the
  `be8bbcf` fixture the refresher test edits from, correct in the test.
* `CHANGELOG.md:159` and every record in `docs/decisions/` and `docs/reports/`.
* `verify.yml`'s native "Set up the cell's Go" step (`:103-107`): with equal
  pins it reinstalls the same Go; `check_toolchains` walks it and the next Go
  minor needs it.
* `scripts/qualify_r5_floor.py` and the other one-off `qualify_*.py` scripts:
  they read the pins at run time (`qualify_r5_floor.py:35`, `:59`) and are not
  run by this plan.
* `tools/versions.json:21-24` (`require-status` prose for `uritemplate`).

### The refresh script (S24)

`scripts/refresh_generation_pins.py --base <commit> --label <NNNN>`, Python 3.12
standard library, `subprocess` with argument lists, modelled on
`scripts/review_r5_generation.py:29-164`. It reads base files with
`git show <base>:<path>` and runs Go with `GOWORK=off`,
`GOFLAGS=-mod=readonly`. In order, stopping on the first refusal with a
`report()` FAIL line (`gate_common.report`):

1. Refuse unless the inputs differ from the base only in Go pins:
   `go mod edit -json` of the base and current root `go.mod` are equal as whole
   documents once `Go` and `Toolchain` are removed and each `Require`'s
   `Indirect` flag is normalised (so `Module`, `Require`, `Replace`, `Exclude`,
   `Retract`, `Godebug`, `Tool` and `Ignore`, and any field added later, are all
   compared; owner, QB); `go.sum` is byte-equal;
   `tools/versions.json` is equal with `go.floor`, `go.toolchain` and
   `lint.golangci-lint.built-with-go` masked.
2. Refuse unless `schema/generation-profile.json`, `schema/sdk-map.json` and
   `cmd/mcpgen/internal/profile/pins.go` equal the base, or equal what step 3
   computes (a re-run is idempotent), and unless re-serialising each JSON file
   with `json.dumps(..., indent=2) + "\n"` reproduces its base bytes.
3. Compute and write: the SDK context digest, sha256 of `go.mod`, `go.sum`,
   then each `*.go` of the SDK `mcp` package in name order as name, NUL, body
   (`cmd/mcpgen/internal/sdkmap/audit.go:202-219`), with the SDK directory from
   `go list -m -json <module>`, whose `Version` and `Sum` must equal
   `sdk-map.json`'s; `sdk-map.json`'s `sdk-context-sha256`; the profile's
   `bytes` and `sha256` for `go.mod`, `go.sum`, `tools/versions.json` and
   `schema/sdk-map.json`; and `pins.go`'s `ProfileSHA256`, replacing exactly
   one occurrence of the base digest. Assert each write landed.
4. Run `go run . check --repo ../.. --format json` in `cmd/mcpgen`. Refuse
   unless it exits 1 with drift exactly `{api.json, generated-manifest.json}`,
   no unowned or interrupted entries, and compile qualification passed for
   `.` and `cmd/mcpgen` on `windows/amd64`, `linux/amd64` and `darwin/arm64`
   (as `review_r5_generation.py:131-148`); and unless `go run . inspect`'s
   `api.json` differs from the base only in `sdk-context-sha256` (as `:80-87`).
5. Archive the base `tools/r2-candidate-migration.json` as
   `tools/r2-candidate-migration-pre-<label>.json` (refuse an existing archive
   with other bytes), write the new migration record, run `go run . generate`,
   and refuse unless each published file's sha256 equals the migration's
   proposed digest. Then `go run . check` must exit 0.

`scripts/test_r5_review.py` is the model for its tests. They build a temporary
candidate from the working tree's files as the base, apply a pure pin edit, and
patch the base reader and the SDK directory. Each case prints a `CONTROL` line
and fails with `FAIL <case>`. The control: the pure pin edit is accepted, and
the computed identities equal the candidate files' sha256. The plants, each
refused: a requirement version change; a `go.sum` byte change; an extra key in
`tools/versions.json`; an unrelated edit to `generation-profile.json`; an
unrelated edit to `sdk-map.json`; a second edit in `pins.go`; an `api.json`
change beyond `sdk-context-sha256`; a `godebug` directive change in `go.mod`
(and likewise a `tool` or `ignore` change).

## Command conventions

* Listing and inspection run with `GOFLAGS=-mod=readonly` and `GOWORK=off`:
  `go list`, `go mod why`, `go mod tidy -diff`, `go mod edit -json`,
  `govulncheck`. Only `go mod edit -go=... -toolchain=none` and `go mod tidy`
  in Phase 1 step 3 may write `go.mod` or `go.sum`. A listing that fails for
  want of a `go.sum` entry is reported, never repaired by switching to
  `-mod=mod`.
* Heavy work goes through the queues, one heavy run per host. `make
  setup-network`, `make gate-selftest`, `make lint-selftest` and `make
  generate-check` queue themselves under `run-heavy` on this macOS machine
  (`scripts/make_tasks.py:183-195`); do not wrap them. The refresh script runs
  as `~/.agents/skills/available-dev-hosts/scripts/run-heavy -- python3 -B
  scripts/refresh_generation_pins.py ...`. `make preflight` runs alone and
  unwrapped (Phase 2).
* Python tests run as `python3 -B -m unittest <module>` from `scripts/`.

## Grounding Reference

The cited lines are in the MADR's "Where the Go version lives (grounding at
`53010eb`)", its "Facts verified for this record" and its state table. Phase 0
re-checks them at HEAD; a drift is a dated deviation entry below.

## Prerequisites

* The MADR is `accepted` (no open row) and the owner has approved this plan and
  said `proceed`.
* The coordinator has given Phase 2 its own wave: no other heavy run on any
  fleet host while `make preflight` runs.

## Phase 0: re-ground (read-only, no edit)

Exit: no blocker, every cited line matches HEAD, or the drift is a dated
deviation entry in this plan.

1. `git rev-parse HEAD` (this is `<base>` for the refresh script),
   `git status --porcelain` (clean apart from this pair, or apply S19).
2. `git grep -n -F 1.27.4` and `git grep -n -F 1.27.0` outside
   `docs/decisions` and `docs/reports`; the hits must equal the file table and
   "Stays", line for line.
3. `go version` on this macOS machine is go1.27.5; `go env GOTOOLCHAIN`.
4. Per module, with the listing flags above: `go list -m all`,
   `go mod why -m golang.org/x/net golang.org/x/crypto`, `go mod tidy -diff`
   (root exit 1 with exactly the two S23 moves; `cmd/mcpgen` and `fleet` exit
   0), and `govulncheck -show verbose ./...`, saved to the scratch directory;
   attribute GO-2026-6629, -5970 and -5024 to their modules and fixed versions
   as follow-ups.
5. Re-run the branch-protection and rulesets queries (S16) and the sibling
   `go.mod` search for `maccavelli/go-mcp-lib` (S11).
6. Confirm the S24 chain at HEAD: the sha256 of `go.mod`, `go.sum` and
   `tools/versions.json` equal `schema/generation-profile.json`'s, and
   `pins.go:9` equals the profile's own sha256.

## Phase 1: edit, tidy, refresh, test (one change)

Exit: no blocker, every state-table row's check passes, every plant caught.

1. Red first, on a scratch copy (`git archive HEAD` extracted, or a scratch
   clone where `git show` is needed), never the working tree:
   1. Edit only `tools/versions.json:5` to `go1.27.5`; `test_cicd_contract` and
      `test_verify_workflow` must fail (profile and workflow disagree).
   2. Apply the whole file table except the refresh. Set the
      `test_cicd_receipt.py:337` plant to `go1.27.5`; that case must fail.
   3. Make `compiler_versions` return `[floor, preferred]`: the real-profile
      count test (24 cells, want 12), `test_repository_workflow_satisfies_the_contract`
      and the duplicate-cell test must fail.
   4. Revert `test_r5_review.py` to read the working tree; it must fail
      ("go.mod exceeds the reviewed unchanged-version promotion").
   5. Run `test_refresh_generation_pins.py` with each refusal disabled in turn;
      the matching plant must fail. This includes the `godebug` plant with step 1 comparing only the old field set.

   Record each failure, with its message, in the execution record.
2. Apply the file table's hand edits in the working tree.
3. `go mod edit -go=1.27.5 -toolchain=none` in the root, then `cmd/mcpgen`,
   then `fleet`; then `go mod tidy` in each, `GOWORK=off`. Check S2 and S23:
   `go mod tidy -diff` exit 0 and `go list -m -f '{{.GoVersion}}'` `1.27.5` per
   module, `git diff -- '*go.sum'` empty, `git grep -n '^toolchain' -- '*go.mod'`
   empty, the root diff is the `go` line, the removed `toolchain` line and the
   two moves only.
4. Run the refresh script under `run-heavy` with `--base <Phase 0 HEAD>
   --label 0020`; then `make generate-check`.
5. `make setup-network` on this macOS machine; then `golangci-lint --version`
   shows `built with go1.27.5`, and `go version -m` on the installed Revive
   shows go1.27.5. The other hosts rebuild in Phase 2's setup leaves.
6. Run every Python test named in the table, `test_r5_review` and
   `test_refresh_generation_pins`; then `make lint-selftest gate-selftest`.
7. `CHANGELOG.md`, `docs/README.md` and the dated pointer note in `0002-MADR-build-schema-driven-mcp-framework.md` as in the table.
8. `make check-records`, `make markdownlint`; `git grep -n -F 1.27.4` outside
   `docs/decisions` and `docs/reports` returns nothing.
9. Stage by path only (S19); the owner commits.

## Phase 2: the full gate and vulnerability evidence

Exit: no blocker, receipt certified, no advisory above reachable.

1. `make preflight`, once, from this macOS machine, unwrapped, in the
   coordinator's preflight wave. It refuses a queued worker
   (`scripts/make_tasks.py:181-182`) and dispatches its own legs: darwin
   through `run-heavy`, Linux and native Windows through `run-on-host` with
   `--race`, WSL with `--distro` and no race (`scripts/cicd_runtime.py:174-187`).
   Each leg waits in its host's queue, and WSL shares the Windows laptop's one
   native queue. The receipt must certify twelve `test` cells, race on three
   roles and every session and every-role leaf.
   *(Annotation, 2026-12-13, owner ruling: WSL is out of test rotation, and
   the WSL-capability analysis is a future record. The WSL leg leaves the
   required evidence. `make preflight` still dispatches it by design, so how
   S18 is evidenced on the three hosts is MADR row S33, open; no `make
   preflight` run is made until S33 is ruled. See the MADR's amendment of
   2026-12-13 and "State, 2026-12-13" below.)*
2. Per module, `govulncheck ./...` reports none of GO-2026-7037, -7038, -7039,
   -7049, -7051, -7052; `make vuln-evidence` passes.
3. `go build -o <scratch>/mcpgen .` in `cmd/mcpgen` and `go version -m` on it
   show go1.27.5 (the one buildable binary; it is not shipped).
4. Fix nothing outside the plan; a failure that is not this change is a
   follow-up, reported with evidence.

## Phase 3: CI on the owner's push (the final check)

Exit: every cell reports go1.27.5.

The owner pushes. Check the seven jobs, three native, three race and one
conformance, plus `summary`. Each `Check native identity` step must pass at
1.27.5. If `setup-go` cannot resolve `1.27.5` on a runner image, or any cell
reports another Go, stop and report; do not loosen `GOTOOLCHAIN: local` and do
not restore a floor cell. The fix is a plan deviation first.

## Phase 4: report A13 budget exhaustion as exhaustion (amendment 2026-12-12; approved)

Rows: S26 to S31 of the MADR's amendment of 2026-12-12. Steps 1 to 5 and 7's
record are done (execution record "Phase 4, pass 1"); step 6 is not run yet. The owner
accepted the amendment and ruled S31 "Fast tests x50, A13 x3 (Recommended)" on 2026-12-12; it starts
when the owner says `do phase 4`.

Exit: no blocker; S26 to S30 each pinned by its check; plants P1 to P4
caught; S31's check exit 0 on both hosts.

| File | Change | Proof |
| :--- | :--- | :--- |
| `cmd/mcpgen/cli_publication_test.go` | the child writes `CLI_BUDGET_EXHAUSTED budget=<d>` to stderr when its context expired by the time `runCLIPrinter` returns (`:105-107`); a new `fixtureCLIOutcome`, factored out of `runFixtureCLI` (`:240-266`), returns the failure text instead of calling `t.Fatalf` and checks the marker before the exit code; the checkpoint path (`:442-446`) checks the marker; `runFixtureCLI` logs mode, exit, elapsed time and budget with `t.Logf`; the comment at `:490-493` says a test-deadline overrun is reported as exhaustion; new `TestCLIChildBudgetExhaustionIsReported` with cases `marker`, `checkpoint`, `expected-failure` and `no-marker` | the four cases; plants P1 to P4 |
| `tools/test-inventory.json` | the new test, beside `TestCLIChildBudgetFollowsDeadline` | `make inventory-check` |
| `docs/README.md` | the 0020 rows | `make check-records` |

No product code and no `CHANGELOG.md` entry: the change is test-only.

Commands run from `cmd/mcpgen` with `.`. The form `go test ./cmd/mcpgen` from
the repository root exits 1 on this Mac ("main module
(github.com/maccavelli/go-mcp-lib) does not contain package
github.com/maccavelli/go-mcp-lib/cmd/mcpgen"), because `cmd/mcpgen` is its
own module.

1. Re-ground: the lines the amendment cites, at HEAD. A drift is a dated
   deviation entry.
2. Red first, in a scratch clone with full history (`cliScratch` borrows
   frozen Git objects from the repository, `:168-188`, so `git archive` is not
   enough). Add only case `marker` of the new test to the unmodified file. It
   needs no new helper: it calls `cliScratch` and `cliChild`, then appends
   `GO_MCP_CLI_BUDGET=1ns` to `cmd.Env` (os/exec keeps the last of duplicate
   keys). `go test -run '^TestCLIChildBudgetExhaustionIsReported$' -count=1 .`
   must fail with "FAIL budget exhaustion not marked" and the child's
   `unqualified` envelope. Record the failure.
3. Apply the file table in the working tree.
4. Plants, each in a scratch clone of the edited tree, each caught by its case
   with a `FAIL` line: P1, the child's marker removed (`marker` and
   `checkpoint` fail); P2, the marker checked only when the exit code differs
   from `want` (`expected-failure` fails); P3, the checkpoint path's marker
   check removed (`checkpoint` fails); P4, the marker written unconditionally
   (`no-marker` fails).
5. The package once, queued on this Mac:
   `~/.agents/skills/available-dev-hosts/scripts/run-heavy -- go test -count=1 .`
   in `cmd/mcpgen`. Then `make inventory-check` and `make pre-add-check`.
   *(Deviation, 2026-12-12: the bare `go test -count=1 .` cannot pass; the
   package run is `make pre-add-check`'s `unit.generator` lane. See the
   deviation entry "step 5 package run" below.)*
6. The repeat-run check (S31, ruled "Fast tests x50, A13 x3 (Recommended)"), output redirected to scratch
   files and each `$?` captured, from `cmd/mcpgen`, two commands per host:
   * the Linux machine, through
     `~/.agents/skills/available-dev-hosts/scripts/run-on-host --need linux --race --timeout 0 -- <command>`
     (`--race` is placement only, keeping the run off WSL; the commands have no `-race`);
   * this Mac, through
     `~/.agents/skills/available-dev-hosts/scripts/run-heavy --timeout 0 -- <command>`.
   The commands: `env GOMAXPROCS=2 go test -run '^(TestCLIChildBudgetFollowsDeadline|TestCLIChildBudgetExhaustionIsReported|TestCheckpointFailureKeepsQualificationDetail)$' -count=50 -timeout 0 -v .`,
   then `env GOMAXPROCS=2 go test -run '^TestRepairA13Recovery$' -count=3 -timeout 0 -v .`.
   The two hosts may run at once; each host runs one heavy job at a time.
   Pass: exit 0 for each command on both, no `FAIL` line, and the largest logged
   child time recorded (S30). Never on the Windows laptop or WSL.
   *(Originally the full form, all four tests at `-count=50`; replaced by the owner's ruling.)*
7. The execution record, `make check-records`, `make markdownlint`; stage by
   path; the owner commits. `make preflight` on that commit runs in its own
   wave; its WSL leg stays blocked until the laptop platform is repaired
   (S32). *(Annotation, 2026-12-13: no repair is awaited; WSL is out of test
   rotation, and whether and how `make preflight` runs is S33's.)*

## Verification

* The commands of Phases 1 and 2 with their exit codes and log paths, and the
  red-first failures of Phase 1 step 1.
* `git grep --cached -n -F 1.27.4 -- ':!docs/decisions' ':!docs/reports'` returns
  only the three "Stays" lines of `scripts/test_refresh_generation_pins.py`
  (`:36`, `:44`, `:45`; amended 2026-12-11, pass 2: the original check said
  "returns nothing", and `git grep` skips untracked files);
  `git grep -n '^toolchain' -- '*go.mod'` returns nothing.
* `go run . check` exit 0 in `cmd/mcpgen`.
* The `make preflight` receipt for all four legs. *(Annotation, 2026-12-13:
  three legs, darwin, Linux and native Windows, in the form MADR row S33
  decides; WSL is out of test rotation.)*
* `govulncheck` per module, clean of the six advisories.
* CI on the owner's push, Phase 3.

## Rollback

Rollout is one commit by the owner, then the owner's push. No tag (S14): the
raised floor reaches consumers with the next root or `fleet` release.

Rollback is a revert of the commit (S20), which also restores the generator
identity chain and the migration record. Then re-run `make setup-network` so
the tools match the reverted pin. Nothing migrates.

## Completion Criteria

* Every state-table row of the MADR is checked, none open.
* The plants of Phase 1 step 1 are caught; the Phase 2 gate and `govulncheck`
  exit 0 per module; Phase 3 shows go1.27.5 in every cell.
* The execution record names the commit, each command with its exit code and
  log path, and what was not done (tags, pushes, the three uncalled findings).

## Execution Record

Pass 1, 2026-12-11. MADR set to `accepted`, this plan to `in-progress`. Logs are
scratch files prefixed `w4-gml-`; each exit status was captured before any
filter.

### Phase 0 (read-only)

* HEAD `53010eb8a814dd2dfcbaa835836d60accb81db7c`; tree clean apart from this
  pair and its index row; `go version` go1.27.5, `GOTOOLCHAIN` go1.27.5.
* `git grep -F 1.27.4` and `-F 1.27.0` outside `docs/decisions` and
  `docs/reports` equal the file table and "Stays" line for line.
* `go mod tidy -diff`: root exit 1 with exactly the two S23 moves,
  `cmd/mcpgen` exit 0, `fleet` exit 0. `go mod why -m` for `golang.org/x/net`
  and `golang.org/x/crypto`: "main module does not need module" in all three.
* `govulncheck -show verbose ./...`: exit 0 in all three; root and `fleet` report
  GO-2026-6629 and GO-2026-5970 (`golang.org/x/text` v0.14.0, fixed v0.41.0 and
  v0.39.0) and GO-2026-5024 (`golang.org/x/sys` v0.41.0, fixed v0.44.0), none
  called; `cmd/mcpgen` reports none. Follow-ups, not in this plan.
* `main` has no branch protection and there are no rulesets (GitHub API); the
  only sibling `go.mod` requiring this library is `mcp-server-duckduckgo`.
* S24 chain at HEAD: sha256 and sizes of `go.mod`, `go.sum` and
  `tools/versions.json` equal `schema/generation-profile.json`; `pins.go:9`
  equals the profile's own sha256 (`d92cecaf...`).

### Phase 1

* Red first, on scratch copies: (1) only `tools/versions.json` `toolchain` moved:
  `test_cicd_contract` fails ("profile Go pins differ from tools/versions.json")
  and `test_verify_workflow` fails ("native matrix: cells ... != required ...").
  (2) with the file table applied and the `test_cicd_receipt.py:337` plant at the
  pin, `AssertionError: 0 != 1 : FAIL changed local tool accepted`; at `go1.27.6`
  the module passes. (3) `compiler_versions` returning `[floor, preferred]`:
  `test_compiler_versions_collapse_equal_pins` (`['1.27.5', '1.27.5'] !=
  ['1.27.5']`), `test_complete_results_certify` ("duplicate result"),
  `test_repository_workflow_satisfies_the_contract` and the new
  duplicated-cells test ("FAIL duplicated cells not caught: []") fail. (4) the
  old `test_r5_review.py` against the edited `go.mod`: `ValueError: go.mod
  exceeds the reviewed unchanged-version promotion`. (5) the old
  `test_verify_workflow.py` against the new workflow: `plant anchor missing:
  drop-cell`. (6) `go run . check` in `cmd/mcpgen` on the scratch copy before
  the refresh: exit 1, "profile: go.mod: unreviewed-input: input differs from its
  reviewed identity".
* Refresher plants (each refusal replaced by `pass` in a scratch clone, the
  matching case fails): go.mod comparison off fails `requirement-version`,
  `godebug`, `tool`, `ignore`; the old field set (`IGNORED` extended with
  `GoDebug`, `Tool`, `Ignore`) fails `godebug`, `tool`, `ignore`; `go.sum` check
  off fails `go-sum`; versions check off fails `versions-extra-key`; derived-edit
  check off fails `profile-edit`, `sdk-map-edit`, `pins-second-edit`; `check_api`
  off fails the API test. The control (a pure pin edit on the R5 base) is accepted
  with identities equal to the candidate files' sha256.
* Note: the `go mod edit -json` key for the `godebug` directive is `GoDebug`
  (not `Godebug`); the refresher compares every key except `Go` and `Toolchain`,
  so the spelling matters only to the plant that extends the ignored set.
* Edits as in the file table. `go mod edit -go=1.27.5 -toolchain=none` then
  `go mod tidy`, root, `cmd/mcpgen`, `fleet`: `go mod tidy -diff` exit 0 and
  `go list -m -f '{{.GoVersion}}'` `1.27.5` in each, `git diff -- '*go.sum'`
  empty, `git grep '^toolchain' -- '*go.mod'` empty, `go build ./...` exit 0, root
  diff is the `go` line, the removed `toolchain` line and the two moves.
* `scripts/refresh_generation_pins.py --base 53010eb... --label 0020` under
  `run-heavy`: exit 0, "identities refreshed; six native-target compile reports
  passed; published and checked"; a second run exits 0, "generation already
  installed". The only `protocol/api.json` change is `sdk-context-sha256`.
  `make generate-check` exit 0. `make setup-network` exit 0:
  `golangci-lint --version` "built with go1.27.5"; `go version -m` of the Revive
  at `.cache/tools/Darwin-arm64/revive` "go1.27.5".
* Python tests (`test_ci_summary`, `test_cicd_contract`, `test_cicd_receipt`,
  `test_make_tasks`, `test_gate`, `test_verify_workflow`, `test_r5_review`,
  `test_refresh_generation_pins`): 144 tests, OK. `make lint-selftest` exit 0,
  `make gate-selftest` exit 0 (includes the refresher plants),
  `make check-records` exit 0, `make markdownlint` exit 0, `make
  inventory-check` exit 0, `make pre-add-check` exit 0 (390 s). `git grep -F
  1.27.4` outside `docs/decisions` and `docs/reports` and `git grep '^toolchain'
  -- '*go.mod'` return nothing. Correction, 2026-12-11 (pass 2): that grep ran
  while `scripts/test_refresh_generation_pins.py` was untracked, and `git grep`
  skips untracked files. With the file staged,
  `git grep --cached -F 1.27.4 -- ':!docs/decisions' ':!docs/reports'` returns
  its lines `:36`, `:44`, `:45` (the `be8bbcf` fixture strings, now listed under
  "Stays"); the `^toolchain` grep still returns nothing.
* Staged by path; the owner commits.

### Phase 2

* Steps 2 and 3 done: `govulncheck -show verbose ./...` exit 0 in all three
  modules and none of GO-2026-7037, -7038, -7039, -7049, -7051, -7052 appears
  (the three uncalled findings of Phase 0 remain, root and `fleet`); `make
  vuln-evidence` exit 0 ("0 called of 3 known vulnerabilities"; its log line
  "vuln-evidence 53010eb8...: pass" names HEAD but the leaf scanned the edited
  working tree, so it is evidence for the edited tree, not for a commit;
  `make preflight` on the owner's commit reruns the leaf and replaces it); `go build` of
  `cmd/mcpgen` reports go1.27.5.
* Step 1 (`make preflight`) is not run to completion. One unwrapped run exited 2
  in the planning stage, before any host job was dispatched: "gate tooling
  scripts/cicd_cell.py, scripts/cicd_profile.py, scripts/make_tasks.py,
  tools/cicd-profile.json, tools/versions.json differs from candidate 53010eb8a814;
  commit it before preflight" (`scripts/preflight.py:36`: the exact-commit
  qualification runs the committed gates).

### Pass 2, 2026-12-11 (code-review findings)

Logs are scratch files prefixed `w4b-gml-`.

* Finding 1: the three `go1.27.4` lines of `scripts/test_refresh_generation_pins.py`
  are listed under "Stays"; the Phase 1 grep claim is corrected above and the
  Verification check is narrowed (dated amendments in this plan and in the MADR's S10).
* Finding 2: see the deviation entry "two test departures" below.
* Finding 3: `scripts/test_cicd_contract.py:438`, the `4 * 1 * 3` count, seen
  failing alone on a scratch copy (log `w4b-gml-plant.log`). Plant:
  `required_cells` in `scripts/cicd_profile.py` limited to the first two modules
  for `cell` leaves. Certify at `:433` passed (results are derived from the
  required cells) and the count failed: `AssertionError: 8 != 12 : FAIL four
  environment cells times one compiler times three modules`.
* Finding 4: `windows_floor` renamed `windows_native_cell` in
  `scripts/test_verify_workflow.py`.
* Finding 5: the vuln-evidence wording corrected in Phase 2 above.
* Finding 6: the `go mod edit -json` key is `GoDebug`; see the dated note below
  and in the MADR (S24).

### Deviation, 2026-12-11: two test departures

Evidence: (a) `scripts/test_verify_workflow.py:127-134` duplicates all three
native cells; this plan (file table, `test_verify_workflow.py` new tests, item 2)
said only the native linux cell, which is refused even without deduplication.
(b) `scripts/test_refresh_generation_pins.py:19` uses the fixed base `be8bbcf`
and the live module cache, not a temporary candidate built from the working tree
(Phase 1 "tests build a temporary candidate"). Owner ruling, 2026-12-11, on both:
"Accept both, record them (Recommended)". Resolution: both stand as built. (a) is
stronger than planned, since only all three duplicated cells fail without
deduplication; (b) makes the tests independent of later working-tree edits.
Consequence of doing nothing: the tests would differ from the plan unrecorded.

### Note, 2026-12-11: `GoDebug`

The `go mod edit -json` key for the `godebug` directive is `GoDebug`; the records
above and in the MADR (S24) and the plan's step 1 spell it `Godebug`. Read every
`Godebug` there as `GoDebug`; the refresher compares every key, so behaviour is
unchanged.

### Deviation, 2026-12-11: preflight needs the commit first

Evidence: `make preflight` refuses while the gate tooling differs from `HEAD`
(`scripts/preflight.py:36`, log `w4-gml-preflight.log`); this plan's Phase 1 ends
at staging and Phase 2 starts with preflight, which no ordering of unstaged work
can satisfy. Pre-existing: the rule is the repository's, and 0016 Phase 7 relies
on it. Resolution: the owner commits the staged change, then `make preflight`
runs once, unwrapped, on that commit, then Phase 3. Consequence of doing
nothing: the receipt for the new pins does not exist and the push is unqualified.
No plan text changes; Phase 2 step 1 waits for the commit.

### Phase 2 step 1, 2026-12-12: `make preflight` on `9695072`

* Log `w4c-gml-preflight.log`: "FAIL preflight: preflight failed", make
  `Error 1`, "4 jobs", wall 2133 s.
  darwin-session pass (execution 1342 s), linux-standalone pass (1910 s),
  windows-native pass (1751 s), wsl-linux fail (237 s): "FAIL preflight:
  ('wsl-linux', '1.27.5', 'generator', 'test'): fail". Evidence kept under
  `.git/go-mcp-cicd/runs/2026-12-12T020736Z-16639`; its `logs/wsl-linux.log`
  shows `TestRepairA13Recovery` failing at 42.58 s on a linker panic
  (`cmd/link/internal/ld/dwarf.go:2135`) inside a qualification build. No
  receipt.
* Recorded as blocked by the Windows laptop's platform fault (MADR S32): a
  separate assessment found its WSL VM kernel-panicking six times in 26 hours,
  with Go crashing on byte-identical binaries. Not evidence about this change.
* CI on the owner's push: the coordinator reports the Linux jobs passed. The
  full Phase 3 check is not recorded here.

### Deviation, 2026-12-12: A13 fails under `-count=3` on the Linux machine

Evidence: `go test -run TestRepairA13Recovery -count=3 -timeout 30m` of
`cmd/mcpgen` failed at `cli_publication_test.go:456` ("FAIL actual CLI check:
got=1 want=0", status `unqualified`, qualification "timed out"), the package at
1770.130 s; an earlier `-count=5` run under the default timeout failed at
570.33 s. Pre-existing: the deadline-derived child bounds date from 0016 Phase 7
pass 3, and 0020 did not touch them. Cause (MADR amendment of 2026-12-12,
proven and inferred parts kept apart there): every CLI child's budget ends at
the test binary's single deadline minus 30 s, `-count` iterations share that
deadline, and an expired budget reads as a qualification refusal. Owner ruling,
2026-12-12: "Diagnose it as a 0020 amendment (Recommended)". Resolution:
proposed Phase 4, pending the owner. The bounded diagnostic run allowed for this
diagnosis was not run: the code and the two logs settle the cause. Consequence
of doing nothing: a test-deadline overrun keeps reading as a qualification
refusal, and a child expected to fail can pass on an expired budget.

### Deviation, 2026-12-12: step 5 package run

Evidence: Phase 4 step 5's bare `go test -count=1 .` in `cmd/mcpgen`, under
`run-heavy`, exited 1 after 230.9 s (log `gml-p4-package.log`). The only failure
is `TestRepairA11ActualProduct`, `candidate_runtime_test.go:75-77`: "FAIL actual
product requires the gate-selected pinned linter", because the test requires
`GO_MCP_LINTER`. The gate sets it (`scripts/gate_common.py:297`); a bare run does
not. Pre-existing: the test and the gate predate this change, and the test fails
on the missing variable before any code of Phase 4 runs. Owner ruling,
2026-12-12: "Accept the gate's run (Recommended)". Resolution: the package run
of step 5 is `make pre-add-check`'s `unit.generator` lane, which runs with the
linter set: 603 tests passed, 12 packages accounted (log `gml-p4-preadd.log`).
Consequence of doing nothing: step 5 would stay unmet as written. No other plan
text changes.

### Phase 4, pass 1 (2026-12-12)

Logs are scratch files prefixed `gml-p4-`; each exit status was captured before
any filter.

* Step 1, re-ground at HEAD `b42289e`, tree clean: the cited lines
  (`cli_publication_test.go` `:100-107`, `:209-266`, `:442-446`, `:490-493`)
  match the amendment. No drift.
* Step 2, red first, in a scratch clone with full history, unmodified file plus
  case `marker` only (log `gml-p4-red.log`, exit 1): `cli_publication_test.go:612:
  FAIL budget exhaustion not marked: stdout={ ... "status": "unqualified" ...
  "context deadline exceeded\nqualification command timed out"`.
* Step 3, applied: `cmd/mcpgen/cli_publication_test.go` (marker written by the
  child; `fixtureCLIOutcome` and `checkpointOutcome` check it before the exit
  code; `runFixtureCLI` logs mode, exit, elapsed time and budget; comment
  updated; new `TestCLIChildBudgetExhaustionIsReported` with cases `marker`,
  `checkpoint`, `expected-failure`, `no-marker`, and a check that the fixture is
  unchanged) and `tools/test-inventory.json`. `gofmt -l` empty, `go vet` exit 0;
  the new test and its two neighbours pass (`gml-p4-new.log`). No product code.
* Step 4, plants, each in its own scratch clone of the edited tree
  (`gml-p4-plant-p1.log` to `-p4.log`), each exit 1, each CAUGHT:
  * P1, marker never written: `FAIL budget exhaustion not marked` and `FAIL
    checkpoint path did not report exhaustion` (`expected-failure` fails too).
  * P2, marker checked only when the exit code differs from `want`: `FAIL
    expected failure accepted on exhaustion: exit=1 failure=""`.
  * P3, checkpoint path's marker check removed: `FAIL checkpoint path did not
    report exhaustion: "FAIL killed CLI checkpoint: ..."`.
  * P4, marker written unconditionally: `FAIL child with a normal budget
    reported exhaustion: failure="FAIL CLI child budget exhausted: inspect
    budget 9m24.784933875s elapsed 894ms ..."`.
* Step 5, the bare package run: exit 1, only `TestRepairA11ActualProduct`; see the
  deviation above. `make inventory-check` exit 0 (`gml-p4-inventory.log`; 55
  obligations, 155 definitions, 21 methods, 89 scenarios). `make pre-add-check`
  exit 0 (`gml-p4-preadd.log`, 407 s): `unit.generator` 603 tests passed, 12
  packages accounted; `unit.fleet` 42 tests passed, 5 packages accounted.
* Step 6, the repeat-run check (S31): not run yet; the coordinator dispatches it.
* Step 7: `make check-records` and `make markdownlint` below; staged by path; the
  owner commits.

### Phase 4 step 6, the repeat-run check (S31), 2026-12-12

Ruled form (S31, "Fast tests x50, A13 x3 (Recommended)"), from `cmd/mcpgen`, each with `-timeout 0` in
`go test` and the queue, exit status captured before any filter:

| Host | Command | Result | Log |
| :--- | :--- | :--- | :--- |
| this Mac (`run-heavy --timeout 0`) | the three fast tests, `GOMAXPROCS=2`, `-count=50` | exit 0; 400 `--- PASS`, 0 `--- FAIL`; `ok` in 321.940 s | `<scratch>/gml-s31-mac-fast.log` |
| this Mac | `TestRepairA13Recovery`, `GOMAXPROCS=2`, `-count=3` | exit 0; 15 `--- PASS`, 0 `--- FAIL`; `ok` in 1014.424 s | `<scratch>/gml-s31-mac-a13.log` |
| the Linux machine (`run-on-host --need linux --race --with-git --timeout 0`, `target=` the Linux machine) | the three fast tests, `-count=50` | exit 0; 150 top-level `--- PASS`, 0 `--- FAIL`; `ok` in 397.013 s | `<scratch>/gml-s31-linux-fast2.log` |
| the Linux machine | `TestRepairA13Recovery`, `-count=3` | exit 0; 15 `--- PASS`, 0 `--- FAIL`; `ok` in 2261.193 s | `<scratch>/gml-s31-linux-a13.log` |

S30's largest logged CLI child time: this Mac `bootstrap` 40.223 s; the Linux machine `check` 1m29.826 s, against a
9m40s budget. Three iterations of A13 in one binary, the case that failed before, pass on both hosts with no deadline.

### Deviation, 2026-12-12: the Linux-machine leg of step 6 needed three attempts

1. **Refused for memory (nothing ran).** `--race` is used for placement only (it keeps the run off WSL), but it also
   raises the RAM floor to 4 GiB; the Linux machine had 3.7 GiB available for 1,800 s and `run-heavy` removed the
   ticket, exit 75 (`run-heavy: memory below the floor for 1800.59s`). The owner ruled: "ssh to [host], run
   mcp-server-magictools service stop, then kill the kilo process. then re-run". The coordinator ran
   `mcp-server-magictools service stop` ("Service stopped") and sent SIGTERM to the `kilo serve` process; available
   memory was then 5.5 GiB. The owner restarts MagicTools; both stay stopped until then.
2. **Invocation error (the coordinator's).** Run from `cmd/mcpgen`, `run-on-host` shipped only that directory
   (`selection=git files=96 git=none`), so `TestCLIChildBudgetExhaustionIsReported` failed 50 times on
   `schema/generation-profile.json: missing-input` while the other two passed. Not a code defect: the same tests pass
   in place on this Mac. The rerun ran from the repository top with `--with-git` and `env -C cmd/mcpgen`
   (`files=2205 git=dir`), and passed as above. Step 6's command text should read that way for a remote host.

### State, 2026-12-12

Phase 4 is complete: no blocker, S26 to S31 pinned, plants P1 to P4 caught, S31's check exit 0 on both hosts. The PLAN
stays `in-progress` only for S32: the WSL leg of `make preflight` waits for a repaired laptop platform (the owner has
ruled the laptop a hardware fault; no WSL work is planned), so S18's certified receipt and the Confirmation's four
green legs are not yet shown.

### State, 2026-12-13 (addendum: S33 ruled)

Owner ruling: "Small record: WSL role non-required (Recommended)". S33 is decided as
option (a), carried by
[0022-MADR-make-wsl-linux-preflight-role-non-required.md](0022-MADR-make-wsl-linux-preflight-role-non-required.md)
and
[0022-PLAN-make-wsl-linux-preflight-role-non-required.md](0022-PLAN-make-wsl-linux-preflight-role-non-required.md)
(proposed). This PLAN closes after that record's build and one `make preflight`
receipt on the three hosts (S18), plus Phase 3's CI record. No `make preflight` run
is made here before then.

### State, 2026-12-15 (S18 and S33 closed by the three-host receipt)

[0022-PLAN-make-wsl-linux-preflight-role-non-required.md](0022-PLAN-make-wsl-linux-preflight-role-non-required.md)
Phase 1 is committed (`c070de7`), and Phase 2 step 1 ran `make preflight` once at that commit from this macOS machine,
unwrapped: exit 0, final line `pass preflight`, three legs (this macOS machine, the Linux machine, the Windows laptop in
native Windows), no line containing `wsl` or `--distro`. The receipt `.git/go-mcp-cicd/receipts/c070de7b0330769fd279097cd16c024cbc831441.json`
(candidate tree `faf0e52c52a64931107b796a88ed42e3955c1646`, Go 1.27.5, completed 2026-12-15T16:01:46Z) holds 47
results, all `pass`: nine `test` cells, nine `race` cells, three `setup` rows, no `wsl-linux` row. S18 closes on that
receipt in the form S33 decided (a); S33 closes with the 0022 build. The Phase 2 step 1 criterion above (twelve `test`
cells, four roles) is superseded by the three-host form, as annotated there. Still open: Phase 3's CI run record
(seven jobs plus `summary` at go1.27.5), and with it the Completion Criteria's "every state-table row checked". The
PLAN stays `in-progress`.

### State, 2026-12-13

Records only, no run. The owner ruled WSL out of test rotation (MADR, "Amendment, 2026-12-13", quoted there): tests run
on this macOS machine, the Linux machine and the Windows laptop in native Windows, and the WSL-capability analysis is a
future record. The WSL leg leaves S18's and the Confirmation's evidence; S32's repair wait ends. Fact recorded as row
S33, open: `make preflight` plans every `required` role (`scripts/cicd_runtime.py:222-224`) and the profile marks
`wsl-linux` required (`tools/cicd-profile.json:50-60`), so a run sends work to WSL or certifies no receipt. No tooling
changes here. The PLAN stays `in-progress`. To close: S18 evidenced on the three hosts in the form S33 decides; Phase
3's CI run recorded (seven jobs plus `summary` at go1.27.5); then every row checked, none open. go-mcp-lib 0016's Phase
9 does not wait for this record (0016 FR61).
