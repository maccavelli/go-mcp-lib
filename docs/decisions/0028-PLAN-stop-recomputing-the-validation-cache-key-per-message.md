---
status: implemented
date: 2026-12-24
associated-madr: "0028-MADR-stop-recomputing-the-validation-cache-key-per-message.md"
---

# Implement: stop recomputing the validation cache key on every message

Associated MADR: [0028-MADR-stop-recomputing-the-validation-cache-key-per-message.md](0028-MADR-stop-recomputing-the-validation-cache-key-per-message.md)

## Goal

Build option A+B as the MADR rules it (K1): a registry digest and generation kept with the registry, a
compiled-schema cache keyed by binding that replaces a stale entry in place (K21), and a generation-checked
per-pointer memo in the generated `validateBinding` that reads the generation before `Compile` (K20). Hold the
targets with committed benchmarks and PLAN medians (K3), keep validation error text byte-identical to a golden
captured before any source change (K19), gate the regeneration with `mcpgen check` and a manifest test (K18), and
release the result as the `v0.2.1` patch with no exported change (K2).

Every decided row K1 to K15 and K18 to K22, and every target, maps to a named test and a plant (Row-to-test map).
K16 and K17 are out of scope. Added 2026-12-23: Phase 5 fixes a resource update lost under one CPU (K23), pins it with
a regression test (K24) and adds a one-CPU consumer leaf to `make preflight` (K25), before the release in Phase 6.

## Scope

In, by phase:

* Phase 1: `mcp/cachekey_bench_test.go` (new), `protocol/cachekey_bench_test.go` (new),
  `protocol/validation_errors_golden_test.go` (new), ~~`protocol/testdata/validation-errors.golden` (new)~~
  `internal/testdata/validation-errors.golden` (new; moved 2026-12-22, see the Phase P1, pass 2 entry),
  `protocol/generated_manifest_test.go` (new), `scripts/bench_medians.py` (new), `scripts/test_bench_medians.py`
  (new), the `SELFTESTS` tuple in `scripts/make_tasks.py` (one added name, nothing else), and
  `tools/test-inventory.json`.
* Phase 2: `internal/validation/validation.go` (the `Adapter` fields, `register`, `Compile`, `cacheKey`, the
  doc comments at `:22-23` and `:78-80`, and three accessors on the internal type: `Generation`, `CompileHits`,
  `Entries`), `internal/validation/cache_test.go` (new), `mcp/tool_schema_cache_test.go` (new),
  `tools/test-inventory.json`, and `docs/architecture.md:181-187` (the cache-key sentence).
* Phase 3: `cmd/mcpgen/internal/emit/support.go.txt`; `protocol/codecs.go` and `protocol/generated-manifest.json`,
  regenerated, never hand-edited; `tools/r2-candidate-migration.json` and its archive
  `tools/r2-candidate-migration-pre-0028.json`, if the check asks for a migration as it did for 0024; the
  generator test anchors Phase 0 step 5 lists (from `cmd/mcpgen/candidate_runtime_test.go`,
  `cmd/mcpgen/internal/emit/repair_test.go` and `cmd/mcpgen/internal/emit/testdata/`, and only those that pin the
  changed template lines); `cmd/mcpgen/internal/emit/compiler.go:32` (reserve `newProtocolAdapter`, `bindingMemo` and
  `memoAfterGenerationRead`; amended 2026-12-22, Q8) with one generator test that a definition named like one of them
  is refused; `protocol/binding_memo_test.go` (new); the fresh-adapter leg added to
  `protocol/validation_errors_golden_test.go`; `tools/test-inventory.json`; `docs/architecture.md:181-187`;
  `mcp/message_bound_test.go` (amended 2026-12-23, Q9; owner, verbatim: "Rename the three keys (Recommended)"): only
  the three `reviewedBounds` keys at `:287-288` and `:302` that name `validateBinding`, renamed to the functions that
  now hold those calls, each bounds value unchanged, and no other line of that file.
* Phase 4: `CHANGELOG.md` (`[0.2.1]`).
* Phase 5 (added 2026-12-23, MADR K23 to K25; see the deviation entry of that date): `mcp/subscriptions.go` (only
  `acknowledge`), `mcp/subscription_ack_window_test.go` (new), `mcp/subscription_ack_panic_test.go` (new; added
  2026-12-23, owner ruling "Fix all three in this commit (Recommended)"), `tools/test-inventory.json`; the
  `single-cpu` leaf in `tools/cicd-profile.json` (the leaf, the `preflight` leaf's `requires`, one obligation row),
  `scripts/gate_common.py` (the leaf's function, and `GOMAXPROCS` added to the overrides `run` accepts),
  `scripts/cicd_cell.py` (the leaf run in every role's cell), and `scripts/test_cicd_contract.py`
  (`TestSingleCPUConsumerLeg`); a `### Fixed` item in `CHANGELOG.md`'s `[0.2.1]`.
* Every phase: this pair's statuses and Execution Record, and their rows in `docs/README.md`.

Out: any exported declaration (K2); `go.mod` and `go.sum` of both modules (no dependency change;
modelcontextprotocol/go-sdk stays, by the standing fleet ruling, and santhosh-tekuri/jsonschema v6 stays, go-schemagen
row S33); tool-schema compilation in `mcp/schema.go` (K8); go-sdk's JSON-RPC decode (K17); go-schemagen (K16); any
`make` goal, CI job or committed baseline file (K3); `.github/workflows/verify.yml` and `tools/cicd-profile.json`
(amended 2026-12-23: Phase 5 edits `tools/cicd-profile.json` for the K25 leaf only; `verify.yml` stays out); the
golden file after its Phase 1 capture; every other source, test, script or profile file.

Downstream records waiting on `v0.2.1`, not touched by this PLAN: mcp-server-duckduckgo
`docs/decisions/0020-MADR-replace-google-news-with-bing-news-rss-and-generate-every-tool-schema.md` (row P3), and
go-schemagen `docs/decisions/0001-PLAN-shared-go-stdlib-schema-generator.md` (adoption 2).

## Grounding Reference

Re-verify at HEAD in Phase 0 step 2, before the first edit. Drift whose code keeps its meaning is recorded with the
new line numbers; drift that changes a cited fact is a deviation and stops. All at `9b1ba22`, whose source equals
`df4858a`'s (the only commit between them adds the MADR and its index row):

* `protocol/codecs.go:1` (generated header), `:106-107` (`//go:embed schema.json`), `:135-178`
  (`validateBinding`: the `sync.Once` set-up `:136-160`, the node-count bound `:141-158`, the identity and the
  `Compile` call, `:158` and `:170` the two `Compile`/`New` sites the MADR counts), `:180-205` (`marshalOwned`,
  `unmarshalOwned`, `marshalUnion`).
* `cmd/mcpgen/internal/emit/support.go.txt`: the template text that renders `validateBinding` and `schemaState`.
* `internal/validation/validation.go:22-30` (`Adapter`, its lock), `:62-76` (`register`; duplicate refusal
  `:68-70`), `:78-124` (`Compile`; lock `:89-90`, hit `:91-95`, bound `:96-98`), `:126-137` (`cacheKey`),
  `:163-165` (`Validate` takes no lock); `hits` has no reader outside `Compile`.
* `internal/validation/protocol.go:11-17` (`RegisterProtocol`, the pinned SHA-256).
* `internal/validation/repair_test.go:16-52` (`TestRepairA16ValidationProfile`: `content-bound-cache` `:17-24`,
  `immutable-schema-and-registry` `:25-52`, the line `:50`), `:119` (`concurrent-compile`).
* `mcp/schema.go:109-122`, `:132` (per-registration adapters); `mcp/tools.go:202-211`, `:224-256` (FA24).
* `mcp/consumer_api_test.go:163` (`TestRemoveAllToolsListsEmpty`), `:185` (`TestRemoveToolsInFlight`);
  `mcp/admission_dispatch_test.go:19` (`TestAdmittedToolDispatchedExactly`); `mcp/api_external_test.go:19`
  (`TestOwnedPublicAPI`).
* `protocol/schema.json` (181,976 bytes); `protocol/bindings.json` (155 entries, 155 distinct pointers);
  `protocol/generated-manifest.json:8`, `:18` (`codecs.go` listed and its SHA-256).
* `cmd/mcpgen/cli.go:135` (`check`: render and qualify in scratch, compare bytes and inventory, publish nothing);
  `scripts/make_tasks.py:155` (`make generate-check` runs it), `:216-217` (`preflight` runs alone, outside a
  queued worker), `:221-230` (heavy goals queue themselves through `run-heavy` on the session host, because they
  need its pinned tools).
* `cmd/mcpgen/internal/emit/repair_test.go:217-229` (the plant that bypasses validation);
  `cmd/mcpgen/internal/emit/wire_test.go.txt:17` (`TestIndependentWire`, cases `invalid-input` and `allof-errors`).
* `scripts/refresh_generation_pins.py`, `tools/r2-candidate-migration.json` and `ee7a367` (the 0024 regeneration
  precedent); [0024-PLAN-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md](0024-PLAN-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md)
  Phase 3 step 5 (the regeneration procedure) and Phases 5 to 8 (the release gates and plants P16, P19 to P21,
  P53 to P57).
* `.gitattributes` (`* text=auto eol=lf`: the golden file stays LF on Windows); `tools/test-inventory.json`;
  `docs/architecture.md:181-187`; `CHANGELOG.md` `[Unreleased]`.
* go-schemagen `docs/decisions/0001-MADR-shared-go-stdlib-schema-generator.md` row S43 and its Efficiency section
  (`:463-469`): 10 runs, the median, a set whose spread exceeds 10% reruns once, a second noisy set fails as
  unmeasurable.

## Prerequisites

* The MADR is `accepted` (2026-12-22) and every row K1 to K22 is decided or out of scope.
* This PLAN is approved, and the owner says `proceed`, `execute the plan` or `do phase N`. Each phase waits for its
  own word.
* Q1 (below) is ruled before Phase 2's plants run (ruled 2026-12-22).
* Approval, 2026-12-22, owner, quoted: "Approve; run P0-P4 (Recommended)". This PLAN is `in-progress`; the owner's
  word covers Phases 0 to 4. ~~Phase 5 waits for its own word.~~ Amended 2026-12-23: Phase 5 is the lost-update fix,
  ruled by the owner on 2026-12-23, verbatim: "Fix it as 0028 P5, plus a 1-CPU leg (Recommended)". That ruling is
  Phase 5's word. The release phase is now Phase 6 and still waits for its own word.
* `main` is protected: the agent stages by path; the owner commits (`git commit --no-edit`), tags and pushes, each
  on an explicit ask in that turn. Phase 1's commit is the first commit after this PLAN's records commit and holds no
  source change (K19).
* Hosts: the session macOS host `<macos-host>` (the host that took the MADR's baseline, Apple M1 Pro, so every
  benchmark set runs there), `<linux-host>`, and `<windows-host>` in native Windows. Nothing runs on WSL.
* One heavy run per host at a time. `make` goals queue themselves through `run-heavy` on the session host
  (`scripts/make_tasks.py:221-230`); `make preflight` queues its own three legs and runs unwrapped; every direct
  heavy `go test` (benchmark sets, repeat-race runs) goes through
  `~/.agents/skills/available-dev-hosts/scripts/run-on-host --no-wsl`, with `--race` when it uses `-race`.

## Open question

**Q1, K4's plant observable (ruled 2026-12-22: option 1; owner, quoted: "Catch it with K4's counting test (Recommended)"; the MADR's K4 Plant column is amended the same day).** The MADR's K4 plant reads "a scratch build whose
`cacheKey` rebuilds the digest per call fails the B/op target". Under A+B the memo keeps `Compile` off every
benchmarked hot path, so that plant cannot move any of the five benchmarks; with the memo bypassed as well, the
target fails whatever `cacheKey` does (prototype A, no memo: 4,130 allocs/op against the 3,000 target).

1. (Recommended) Hold PL04 with `TestCompileHitReadsNoRegistryBody`, K4's unit test, which counts registry-body
   reads on a hit and fails on the plant; amend MADR row K4's Plant column to name that test, records only. The B/op
   target stays on K4 through the memo path (PL05, PL03). Cost: one dated MADR amendment line.
2. Add a sixth benchmark, `BenchmarkCompileHit` (a warm `Compile` hit on the protocol adapter), with a gated B/op
   target set from Phase 2's medians. Cost: a new target for the owner to set, and one more benchmark in every
   release check.
3. Run the plant with the memo bypassed in the same scratch build. Cost: the plant discriminates nothing, because
   the memo bypass alone fails the allocs target, so it proves nothing about the digest.

Ruled: option 1. PL04 is now held by `TestCompileHitReadsNoRegistryBody`, not by B/op. Options 2 and 3 are not taken.

## Implementation Steps

Every command that decides something writes its output to a scratch log under `<scratch>` and its exit status is
captured before any filter. Every plant runs on a scratch clone of the phase's tree, never in the tree, one at a time,
and is seen failing with a `FAIL` line, a race report or a non-zero exit as the map says. A plant on generated code
edits `protocol/codecs.go` directly in its scratch clone and runs only the named test with `-run`; PL20 is the one
plant aimed at the manifest. Every new test reports each failure as a `FAIL` line naming its case and goes on to the
next case. Each phase ends with every new top-level test in `tools/test-inventory.json`.

### Gates (every phase)

Run on the session macOS host, one at a time, each exit 0, after the phase's own steps:

* G1 `make pre-add-check` (fmt, vet, test and lint, both modules).
* G2 `make coverage-check` (every package at or above 80%).
* G3 `make race` (`-race`, both modules).
* G4 `make conformance`.
* G5 `make generate-check` (`mcpgen check`; K18's gate).
* G6 `make inventory-check`.
* G7 `make gate-selftest` and `make cicd-inspect`.
* G8 `make check-records` and `make markdownlint`.
* G9 `go mod tidy -diff` in `.` and in `cmd/mcpgen`, each with `GOWORK=off` and `GOPROXY=off`, exit 0; and
  `git diff 9b1ba22 -- go.mod go.sum cmd/mcpgen/go.mod cmd/mcpgen/go.sum` empty.
* G10 (Phases 2 and 3) the repeat-race set of K9 and K20: `GOMAXPROCS=2 go test -race -count=50` over the phase's
  named tests, through `run-on-host --no-wsl --race --need darwin` and then `--need linux`, before the phase's
  commit (the MADR's K9 and K20 rule "on this macOS host and on Linux before commit").

These are the CI workflow's goals (`pre-add-check`, `coverage-check`, `race`, `conformance`) and every other local
goal that is not an orchestrator. `make setup-ci-npm` refuses off a CI runner by design (`scripts/make_tasks.py:109`)
and is not run. The three-OS run is `make preflight` (~~Phase 5~~ Phase 6, renumbered 2026-12-23), before any push.

### Phase 0: re-ground and probes (read-only, plus scratch clones)

1. `git rev-parse HEAD` is `9b1ba22` or a descendant; `git diff --name-only df4858a HEAD` names only files under
   `docs/` (so the tree's source is `df4858a`'s, for K19); `git status --porcelain` lists no tracked change.
2. Read every Grounding Reference line at HEAD and record drift.
3. Count, with Python reading the files: `protocol/bindings.json` holds 155 entries with 155 distinct pointers;
   `protocol/schema.json` is 181,976 bytes; the SHA-256 of `protocol/codecs.go` equals the manifest's. Confirm the
   golden pointers of Phase 1 step 4 are in `bindings.json`.
4. `git grep -n "schemaState\."` names only `protocol/codecs.go` (K7); `git grep -n "\.Compile(\|validation\.New"`
   outside tests names `mcp/schema.go:109`, `:111`, `:132` and `protocol/codecs.go` only (K8);
   `git grep -n "func Benchmark"` names no Go file (so `-bench .` runs only this PLAN's benchmarks).
5. Read the generator's pins of the template: `cmd/mcpgen/candidate_runtime_test.go`,
   `cmd/mcpgen/internal/emit/repair_test.go:217-229`, `cmd/mcpgen/internal/emit/emit_test.go`, `artifacts_test.go`,
   `testdata/`, `scripts/refresh_generation_pins.py` and `tools/r2-candidate-migration.json`. List each file whose
   anchor or digest covers the `validateBinding` / `schemaState` text; that list is Phase 3's generator test scope.
   A pin outside the Scope's three places stops for the owner. (Deviation 2026-12-23, see the Phase P3, pass 2 entry:
   this step searched only the generator; the runtime test `mcp/message_bound_test.go` also pins `validateBinding` by
   name.)
6. Read the inventory gate (`scripts/gate.py`, its inventory leaf) and `scripts/test_cicd_contract.py`: does the
   inventory list benchmarks, and must every `scripts/test_*.py` appear in `SELFTESTS`? Record the answers; Phase 1
   follows them.
7. G9's probe and plant PL27, in a scratch clone of HEAD: `go mod tidy -diff` in both modules, exit 0 (a failure at
   HEAD is pre-existing: stop); then with an unused `require` added to the clone's root `go.mod`, the same command
   exits non-zero and prints the line.
8. `make setup` (offline), exit 0: the pinned tools are present.
9. `run-on-host --no-wsl --host <macos-host> -- go version`, exit 0: the baseline host is reachable through the
   queue. If the alias cannot be pinned, the session host's `run-heavy` is the same queue; record which one runs the
   benchmarks, and use it for every set.

Exit criterion: no blocker; drift, counts, the generator pin list and the inventory answers recorded; PL27 caught;
`git status --porcelain` lists no path this phase wrote.

### Phase 1: benchmarks, comparator and golden at today's behaviour (MADR K3, K18, K19)

1. `mcp/cachekey_bench_test.go` (package `mcp_test`): a `NewServer` / `NewClient` pair over `transport.InMemory()`,
   typed tools (`In{Query string; Limit int}`, `Out{Count int}`), one warm-up request, then `BenchmarkToolsCall`,
   `BenchmarkToolsCallRejected` (an unknown member, an `isError` result), `BenchmarkToolsList` (ten tools) and
   `BenchmarkToolsCallParallel` (`b.RunParallel`, one session). `protocol/cachekey_bench_test.go` (package
   `protocol`): `BenchmarkValidateBinding`, one warm call on `#/$defs/TextContent`. Each calls `b.ReportAllocs()`.
   These are the MADR probe's files.
2. `scripts/bench_medians.py`: reads one or more `go test -bench` logs; groups samples by benchmark name (the
   `-N` GOMAXPROCS suffix dropped); requires exactly 10 samples per benchmark; prints, per benchmark and metric
   (ns/op, B/op, allocs/op), `MEDIAN <name> <metric> <value> spread=<pct>`; applies the S43 noise rule to the gated
   metrics (B/op and allocs/op; ns/op spread is printed, not judged) and prints `NOISY <name> <metric>` over 10%;
   with `--target NAME:METRIC<=VALUE` arguments, prints `PASS` or `FAIL` per target; exits 0 only when every target
   passes, no gated metric is noisy and every count is 10. Standard library, Python 3.12, no network.
   `scripts/test_bench_medians.py` covers each branch with fixtures. Add its name to `SELFTESTS`, so
   `make gate-selftest` and `make preflight` run it.
3. Plant PL28: `python3 -B scripts/test_bench_medians.py` exit 0; then, on scratch fixtures, a set with 12% B/op
   spread prints `NOISY` and exits non-zero; a median over a target prints `FAIL`; a benchmark with nine samples
   prints `FAIL` on the count.
4. `protocol/validation_errors_golden_test.go` (package `protocol`): `TestValidationErrorsGolden` drives
   `validateBinding` twice per case and writes, per call, `<case> <pointer> <call> <%q of err.Error()>` lines; the
   whole output is compared byte for byte with ~~`protocol/testdata/validation-errors.golden`~~ `internal/testdata/validation-errors.golden`
   (path amended 2026-12-22), read through the relative path `../internal/testdata/validation-errors.golden`. Cases, at least one
   per class: wrong type, missing required member, unknown member where refused, enum or const mismatch, `allOf` /
   `oneOf` errors, a pattern or format failure, and a nested failure that names a deep location; over
   `#/$defs/TextContent`, `ImageContent`, `ResourceLink`, `EmbeddedResource`, `CallToolRequestParams`,
   `CallToolResult`, `ListToolsResult` and `JSONRPCErrorResponse`. A flag `-update-golden` writes the file.
5. Capture, once, at this phase's tree (source equal to `df4858a`'s): `go test -count=1 -run
   '^TestValidationErrorsGolden$' ./protocol -update-golden`, exit 0. Read the file back in full: every case has a
   non-nil error on both calls (a case that validates is replaced before the capture, and the replacement
   recorded). Then the same run without the flag, twice, exit 0. The file is never rewritten after this step.
6. `protocol/generated_manifest_test.go`: `TestGeneratedCodecsMatchManifest` compares the SHA-256 of every file
   `generated-manifest.json` lists, `codecs.go` included, with the manifest; green at HEAD.
7. Plants: PL20 (one byte of `protocol/codecs.go` changed in a scratch clone: `go run . check --repo ../..
   --format json` from `cmd/mcpgen` exits non-zero naming drift in `codecs.go`, and `TestGeneratedCodecsMatchManifest`
   fails naming `codecs.go`); PL21 (one character of a validation error string in `internal/validation` changed:
   `TestValidationErrorsGolden` fails naming the case).
8. Baseline: one benchmark set on `<macos-host>`: `run-on-host --no-wsl --host <macos-host> -- env GOWORK=off
   go test -run '^$' -bench . -benchmem -count 10 ./protocol ./mcp`, to `<scratch>/bench-phase1.log`; then
   `python3 -B scripts/bench_medians.py <scratch>/bench-phase1.log`. Noise rule as step 2 (one rerun; a second noisy
   set stops as unmeasurable). Each gated median lies within 10% of the MADR's baseline at `df4858a`; otherwise the
   targets rest on other numbers than this tree's, and the phase stops for the owner.
9. Inventory: `TestValidationErrorsGolden`, `TestGeneratedCodecsMatchManifest` (and the benchmarks, if Phase 0
   step 6 found them inventoried). Gates G1 to G9.
10. Docs: the Execution Record holds the baseline medians (ns/op, B/op, allocs/op, spread) for all five benchmarks;
    this pair's rows in `docs/README.md`. Stage by path; the owner commits.

Exit criterion: no blocker; K3 (the benchmarks compile and run; the comparator self-test passes), K18's test and
K19's golden in place and green; PL20, PL21 and PL28 caught; the baseline recorded under the noise rule; G1 to G9
exit 0.

### Phase 2: option A, the registry digest and the binding-keyed cache (K4 to K6, K8 to K10, K12, K21, K22)

1. Red first, `internal/validation/cache_test.go` (package `validation`) and `mcp/tool_schema_cache_test.go`, the
   tests of the map's Phase 2 rows. Names that do not exist yet are compiled against stubs in a scratch clone
   (`Generation` returns 0, `CompileHits` and `Entries` read the old maps). Run on the unmodified code, single
   packages on the session host. Expected red: `TestCompileHitReadsNoRegistryBody`,
   `TestCompiledCacheReplaceInPlace` (case `late-registrations` holds N+1 entries per identity). Expected green,
   recorded as characterizations: `TestReplacedEntryStaysUsable`, `TestConcurrentCompileDuringRegistration`,
   `TestIdenticalBodiesKeepTwoIdentities`, `TestReAddedToolUsesNewSchema`, `TestIdenticalToolSchemasIndependent`.
   Any other result is recorded with its reason.
2. `internal/validation/validation.go`: `Adapter` gains `generation` (an `atomic.Uint64`) and `digest` (SHA-256 over
   every registered resource's URI, body and protocol flag in URI order), both recomputed in `register` under
   `a.mu` together with the registry map (K6, K9, K11). The compiled map becomes `map[string]compiledEntry`, keyed by
   caller identity; an entry holds the content key (SHA-256 over the profile version, canonical URI, body and the
   digest), the generation and digest it was compiled under, and the `*Compiled` (K21). `Compile` looks the identity
   up: a matching content key and generation is a hit; any mismatch compiles and replaces the entry in place, never
   writing through the old `*Compiled` (K21). `maxCache` refuses only a new identity when the map is full (K12).
   `cacheKey` reads no registry body (K4). Accessors on the internal type: `Generation() uint64` (an atomic load, no
   lock; the memo reads it), `CompileHits(identity string) int` and `Entries() int` (under `a.mu`; tests read them).
   Doc comments at `:22-23` and `:78-80` state the content key, the generation and replace-in-place.
3. `go test -count=1 ./internal/validation ./mcp` on the session host, exit 0; every step 1 test green;
   `TestRepairA16ValidationProfile` green and `git diff -- internal/validation/repair_test.go` empty (K5, K6).
4. Plants PL04 (per Q1's ruling), PL06, PL07, PL10, PL11, PL13, PL14, PL16, PL23, PL24, PL26, as the map says.
5. G10 for `TestConcurrentCompileDuringRegistration` and `TestRepairA16ValidationProfile/concurrent-compile` in
   `./internal/validation`, `--need darwin` then `--need linux`, exit 0 each, no `DATA RACE`. PL11 under the same
   command (count 1 is enough to show the report) on a scratch clone.
6. PL01 (K1): one benchmark set of this phase's tree (option A alone) on `<macos-host>`, as Phase 1 step 8, then
   `bench_medians.py` with the eight targets: `FAIL` on `BenchmarkToolsCall` allocs/op at least (prototype A:
   4,130 against 3,000). The medians are recorded; this set gates nothing else.
7. Docs: `docs/architecture.md:181-187`, the cache-key sentence: the key binds the profile, identity, canonical URI,
   schema bytes and a registry digest kept with the registry; one entry per identity, replaced in place. Read back.
8. Inventory; gates G1 to G9; records. Stage by path; the owner commits.

Exit criterion: no blocker; every Phase 2 row tested and green; PL01, PL04, PL06, PL07, PL10, PL11, PL13, PL14,
PL16, PL23, PL24 and PL26 caught; G10 exit 0 on both hosts; G1 to G9 exit 0.

### Phase 3: option B, the generated memo, and the regeneration (K4, K6, K7, K9, K12 to K15, K18 to K21)

1. Red first, `protocol/binding_memo_test.go` (package `protocol`), the tests of the map's Phase 3 rows, against a
   stub memo in a scratch clone (the type exists and always calls `Compile`). Expected red:
   `TestMemoHitSkipsCompile`, `TestMemoMissAfterRegistration`, `TestMemoBoundedByBindings`,
   `TestMemoGenerationReadBeforeCompile`, protocol's `TestCompiledCacheReplaceInPlace`. Expected green,
   characterizations: `TestProtocolAdapterRegistryFixed`, `TestValidationErrorStableOnMemoHit`,
   `TestCompileFailureNotMemoised`, `TestNoEagerCompile`, `TestMemoConcurrentDuringRegistration`.
2. `cmd/mcpgen/internal/emit/support.go.txt`: the `sync.Once` body moves into `newProtocolAdapter()`, so tests build
   fresh adapters; a `bindingMemo` type (a `sync.Map` from the pointer string to an entry holding a generation and a
   `*Compiled`, K22) with `compiled(adapter, pointer)`: a loaded entry whose generation equals
   `adapter.Generation()` is a hit, validated with no adapter call but `Validate` (K4); otherwise read the
   generation, call the unexported hook `memoAfterGenerationRead` if set (tests only), call `Compile`, return its
   error without storing (K14), and store the entry with the generation read before `Compile`, replacing any old
   entry for that pointer (K20, K21). `schemaState` gains the memo; `validateBinding` asks it. The `schemaState`
   comment states the memo and its generation check.
3. Regenerate, each command alone, from `cmd/mcpgen`, as 0024's PLAN Phase 3 step 5: `go run . check --repo ../..
   --format json` to a scratch file, exit 1 with drift exactly `codecs.go` and `generated-manifest.json`; the
   migration archive and write if the check asks for one (`tools/r2-candidate-migration.json` copied to
   `tools/r2-candidate-migration-pre-0028.json`, then the check's migration object written, two-space indent,
   trailing newline; both read back); `go run . generate --repo ../.. --format json`, exit 0, `data.changed` exactly
   those two files, each published SHA-256 equal to the migration's `proposed-sha256`; then `make generate-check`,
   exit 0 (K18, first leg). Any other drift is a deviation.
4. Update the generator test anchors Phase 0 step 5 listed, and nothing else in `cmd/mcpgen`; then `make test
   MODULE=generator`, exit 0.
5. Add the fresh-adapter leg to `TestValidationErrorsGolden`: the same cases against `newProtocolAdapter()` and a
   new memo, so call 1 is a true miss and call 2 a memo hit; both legs compare against the unchanged golden.
   `git diff -- internal/testdata/validation-errors.golden` is empty (K19; path amended 2026-12-22).
6. `go test -count=1 ./protocol ./internal/validation ./mcp` on the session host, exit 0. Record the wall time of
   `TestMemoBoundedByBindings` (it compiles all 155 bindings; the MADR measured 838 ms and 820 MB allocated) under
   `go test -race` once; if it threatens the race leaf's bound (`gate_common.RACE_TIMEOUTS`, runtime 1,200 s), stop
   for the owner.
7. Plants PL05, PL08, PL09, PL12, PL15, PL17 (with the existing emitter plant), PL18, PL19, PL20 (again, on the
   regenerated tree), PL21 (again), PL22, PL25, as the map says.
8. G10 for `TestMemoConcurrentDuringRegistration` and `TestMemoGenerationReadBeforeCompile` in `./protocol`,
   `--need darwin` then `--need linux`, exit 0 each, no `DATA RACE`; PL12 under the same command on a scratch clone.
9. Docs: `docs/architecture.md:181-187` gains that protocol bindings keep a generation-checked memo, so a repeated
   message neither hashes nor locks. Read back.
10. Inventory; gates G1 to G9 (G5 is K18's second leg); records. Stage by path; the owner commits.

Exit criterion: no blocker; every Phase 3 row tested and green; the golden unchanged; PL05, PL08, PL09, PL12, PL15,
PL17 to PL22 and PL25 caught; `mcpgen check` and `TestGeneratedCodecsMatchManifest` green; G10 exit 0 on both
hosts; G1 to G9 exit 0.

### Phase 4: medians against the targets, the API check, CHANGELOG and release notes (K1 to K3, K11, targets)

1. At the Phase 3 commit, one benchmark set on `<macos-host>` as Phase 1 step 8, then:

   ```text
   python3 -B scripts/bench_medians.py \
     --target 'BenchmarkToolsCall:B/op<=620000' --target 'BenchmarkToolsCall:allocs/op<=3000' \
     --target 'BenchmarkToolsCallRejected:B/op<=620000' --target 'BenchmarkToolsCallRejected:allocs/op<=2600' \
     --target 'BenchmarkToolsList:B/op<=1700000' --target 'BenchmarkToolsList:allocs/op<=12700' \
     --target 'BenchmarkValidateBinding:B/op<=3000' --target 'BenchmarkValidateBinding:allocs/op<=45' \
     <scratch>/bench-phase4.log
   ```

   Exit 0, every target `PASS`, under the noise rule (one rerun; a second noisy set fails as unmeasurable). Record
   all five benchmarks' medians beside Phase 1's baseline, with ns/op and the parallel figure (recorded, not gated;
   the parallel-to-serial ratio is written down against the baseline's 1.09x). A missed target is a deviation:
   stop and prompt, never loosen.
2. PL03 (K3, K11): a scratch clone of the Phase 3 commit with the memo bypassed and `cacheKey`'s registry loop
   restored as at `df4858a`; one set; the same command exits non-zero with `FAIL` on `BenchmarkToolsCall` and
   `BenchmarkValidateBinding` B/op.
3. K2: in scratch clones of `v0.2.0` and of HEAD, `go doc -all` for every package `go list ./...` prints outside
   `internal/` and `cmd/`, each to a scratch file; `git diff --no-index` per package is empty. PL02: a scratch
   copy of HEAD with one exported function added to `protocol` makes the diff report it. `TestOwnedPublicAPI` is
   green in G1.
4. `CHANGELOG.md`: `## [0.2.1] - <date>`, dated the day the owner is expected to commit (corrected by 0024's V41
   rule if the certified commit is dated otherwise), under it a link to the MADR by full filename, the sentence that
   no exported declaration changes, and a `### Changed` item: the protocol validation cache is keyed per binding with
   a registry digest, and repeated messages reuse a generation-checked memo; the measured B/op and allocs/op per
   `tools/call` before and after. Read back in full.
5. Release notes: the text of the annotated tag message, drafted from the `[0.2.1]` entry to
   `<scratch>/v0.2.1-notes.txt` and shown to the owner, who may use it or their own. Not committed.
6. `git diff --name-only 9b1ba22` names only Scope files and records. Gates G1 to G9.
7. Docs: this pair's statuses (PLAN `in-progress`) and rows; the Execution Record holds both median tables. Stage by
   path; the owner commits. That commit is the candidate C.

Exit criterion: every target met under the noise rule; PL02 and PL03 caught; the API diff empty; the CHANGELOG
entry reads back; G1 to G9 exit 0.

### Phase 5: the lost resource update and the 1-CPU preflight leg (K23 to K25; added 2026-12-23)

Owner ruling, 2026-12-23, verbatim: "Fix it as 0028 P5, plus a 1-CPU leg (Recommended)". The work starts at
`79902c5`, the pushed Phase 4 commit, whose CI run failed. No step adds a retry or a longer wait, and no step loosens a
test.

1. Re-ground at HEAD: `mcp/subscriptions.go` `acknowledge` (`:261-292`) and the sending middleware (`:217-259`);
   go-sdk v1.8.0 `mcp/server.go:1260-1320` (`subscriptionsListen`) and `:810-824` (`notifySubscribedSessions`);
   `scripts/cicd_cell.py` `run_cells`; `scripts/gate_common.py` `run` and `test_module`; `tools/cicd-profile.json`
   leaves, `preflight.requires` and obligations. Reproduce the loss first: `GOMAXPROCS=1 go test -count=5 -run
   '^TestSubscribeReadUpdate$' ./mcp` fails.
2. Trace (scratch clone only): log the sending middleware's drop branches and run step 1's command. The cause is
   where the update is dropped. If it is in go-sdk, or the fix needs a decision the ruling does not make, stop and
   prompt with three options.
3. K24 red: add `mcp/subscription_ack_window_test.go` with `TestResourceUpdateDuringAcknowledgement` to a scratch
   clone of `79902c5`. It must fail with both `FAIL` lines, under `GOMAXPROCS=1` and the default.
4. K23 fix: in `acknowledge`, take the listen's gate before the listen is registered, and keep it held while the
   acknowledgement is sent and the listen is marked ready. Release it on every error path, and before the
   `SubscriptionReady` callback. The new test, `TestSubscribeReadUpdate` and `TestPublicConsumer` pass with
   `GOMAXPROCS=1`. Add the test to `tools/test-inventory.json`. (Amended 2026-12-23, owner ruling "Fix all three in
   this commit (Recommended)": the release is deferred, exactly once on every path, a panicking send included, and
   still before the callback; `mcp.TestAcknowledgePanicReleasesGate` pins the panic path, red before the defer.)
5. PL29 (scratch copy of the fixed tree): `acknowledge` locks a private gate in place of the listen's, which restores
   the bug; K24's test must fail. PL32 (added 2026-12-23): the deferred release removed;
   `TestAcknowledgePanicReleasesGate` must fail.
6. K25 leg: `gate_common.single_cpu_consumer`, the `single-cpu` leaf (context `every-role`, scope `repository`) in the
   profile with its obligation, `preflight.requires` gaining it, and `cicd_cell.run_cells` running it once in every
   role. Add `TestSingleCPUConsumerLeg` to `scripts/test_cicd_contract.py`: certify needs one passing row per
   required role, and the leaf's command carries `GOMAXPROCS=1`, the `-run` pattern and the package. Show the leaf's
   function failing on a scratch clone of `79902c5` and passing on the fixed tree. Plants: PL30 (the leaf dropped
   from `preflight`'s `requires` fails the selftest; the selftest's own controls remove each role's row in turn) and
   PL31 (the leaf without `GOMAXPROCS=1` fails the selftest).
7. `CHANGELOG.md` `[0.2.1]` gains a `### Fixed` item for K23.
8. Gates, one heavy run per host at a time, through `run-heavy` or `run-on-host`:
   * `GOMAXPROCS=1 go test -count=20 ./internal/contracttest` (amended 2026-12-23: with `-timeout=3600s`; see the
     deviation of that date), on this macOS machine and on the Linux machine;
   * `GOMAXPROCS=2 go test -race -count=50 -run '^TestResourceUpdateDuringAcknowledgement$' ./mcp`, on the Linux
     machine and on this macOS machine;
   * `make pre-add-check`;
   * the steps of `.github/workflows/verify.yml` on each OS (`make setup-network`, the `ci_summary.py native`
     identity check with the workflow's environment, `make pre-add-check`, `make coverage-check`, `make race`, and
     `make conformance` on Linux): Linux and Windows-native through `run-on-host`, darwin through `run-heavy` here;
   * `make gate-selftest`, `make cicd-inspect` and `make inventory-check`, because the gate tooling changes;
   * `go mod tidy -diff` in both modules, with `go.mod` and `go.sum` unchanged against `9b1ba22`;
   * `make check-records` and `make markdownlint`.
9. Records: this phase's execution record, the MADR rows' state, and the `docs/README.md` rows. Nothing is staged or
   committed; the staging list comes from `git status --porcelain`.

Exit criterion: no blocker; K23 to K25 each tested; PL29 to PL32 caught; K24's test seen red at `79902c5`; the leaf
seen red on the unfixed tree and green on the fix; every gate of step 8 exits 0. Stop rule: an unexpected state, or
one step failing twice, stops the phase with its evidence.

### Phase 6: three-OS run, the owner's tag and push, and the proxy check (K2; ~~Phase 5~~, renumbered 2026-12-23)

The release gates of 0024's PLAN Phases 6 to 8, with `v0.2.1` for `v0.2.0` and C for its candidate. Amended
2026-12-23: C is now the Phase 5 commit, not the Phase 4 commit, and the three-leg `make preflight` of step 1 runs the
K25 `single-cpu` leaf in each leg.

1. At C, from the session host and unwrapped, `make preflight` once: exit 0, exactly three legs (`<macos-host>`,
   `<linux-host>`, `<windows-host>` native), no log line naming `wsl` or `--distro`. This is the pre-push Linux and
   Windows run of every gate, `-race` included.
2. `make vuln-evidence`, exit 0.
3. `git rev-parse HEAD` equals C; the CHANGELOG's `## [0.2.1] - <date>` equals `git show -s --format=%cs C` (a
   mismatch is 0024's V41: a fix commit, then Phases 4 and 5 again); the owner runs `git tag -a v0.2.1 C` on an
   explicit ask; one file holding the `main` line and the tag line, fed to `make verify-receipt` on stdin, exit 0
   with an `accept` line for each.
4. The global pre-push disclosure guard over the outgoing commits, fed each ref line from a file.
5. The owner pushes `main` on an explicit ask, inside the hour of steps 1 and 2. The tag push waits for a green
   `verify` run of C, read and retried as 0024's Phase 7 step 4; then the owner pushes `v0.2.1` on an explicit ask.
6. `git ls-remote --tags origin refs/tags/v0.2.1 'refs/tags/v0.2.1^{}'` prints two lines, the peeled SHA equal to C.
7. In an empty scratch module: `go list -m <module>@v0.2.1` prints that version; `go list -m -retracted -json` of it
   has no `Retracted` field; `@latest` names `v0.2.1` (one bounded 300-second wait and one more read if stale).
   `<module>` is the root `go.mod`'s `module` line.
8. Report to the coordinator, editing no other repository: `v0.2.1` is on the proxy, with the tag and peeled SHAs,
   for mcp-server-duckduckgo `docs/decisions/0020-MADR-replace-google-news-with-bing-news-rss-and-generate-every-tool-schema.md`
   (P3) and go-schemagen `docs/decisions/0001-PLAN-shared-go-stdlib-schema-generator.md` (adoption 2).
9. Records: PLAN `complete`; the MADR's index row notes the release. Stage by path; the owner commits and pushes.

Exit criterion: certified three-leg receipt; the annotated tag on origin, peeled to C, after a green `verify` run;
the proxy reads hold; the coordinator told.

### Row-to-test map

Phase is where the test lands and its plant is caught. Tests named in `internal/validation` are package
`validation`; in `protocol`, package `protocol`.

| Row | Named test or check | Plant | Phase |
| :--- | :--- | :--- | :--- |
| K1 | the Phase 4 targets below; the K4, K6 and K9 tests | PL01: option A alone (the Phase 2 tree) fails `BenchmarkToolsCall` allocs/op | 2, 4 |
| K2 | the `go doc -all` diff against `v0.2.0`; `TestOwnedPublicAPI` | PL02: one exported function added to `protocol` appears in the diff | 4 |
| K3 | the committed benchmarks under `go test -run '^$' -bench . ./protocol ./mcp`; `scripts/bench_medians.py` and `test_bench_medians.py` | PL03: memo bypassed and the per-message key restored fails B/op; PL28: noisy, over-target and short fixtures each fail | 1, 4 |
| K4 | `validation.TestCompileHitReadsNoRegistryBody`; `protocol.TestMemoHitSkipsCompile`; the targets | PL04: `cacheKey` rebuilds the digest per call; caught by `TestCompileHitReadsNoRegistryBody` (Q1 ruled), not by B/op; PL05: memo lookup bypassed, `CompileHits` rises | 2, 3 |
| K5 | `TestRepairA16ValidationProfile/content-bound-cache` | PL06: the body left out of the content key | 2 |
| K6 | `TestRepairA16ValidationProfile/immutable-schema-and-registry`; `protocol.TestMemoMissAfterRegistration` | PL07: neither digest nor generation compared on lookup (`repair_test.go:50`); PL08: the memo ignores the generation | 2, 3 |
| K7 | `protocol.TestProtocolAdapterRegistryFixed` (after driving bindings, `Generation()` equals its value after set-up) | PL09: `validateBinding` registers an extra resource on first use | 3 |
| K8 | `TestRemoveToolsInFlight`, `TestAdmittedToolDispatchedExactly`, `TestRemoveAllToolsListsEmpty`; `mcp.TestReAddedToolUsesNewSchema` | PL10: `AddTool` reuses a compiled input schema cached by tool name | 2 |
| K9 | `validation.TestConcurrentCompileDuringRegistration`; `concurrent-compile`; `protocol.TestMemoConcurrentDuringRegistration`; G10 | PL11: `register` updates the digest outside `a.mu` (race report); PL12: memo entries in an unsynchronised map (race report) | 2, 3 |
| K10 | `validation.TestIdenticalBodiesKeepTwoIdentities`; `mcp.TestIdenticalToolSchemasIndependent` | PL13: the compiled map keyed by body hash; PL14: tool registrations share one compiled schema per body and `RemoveTools` drops it | 2 |
| K11 | `BenchmarkValidateBinding` against its target | PL03 (its `BenchmarkValidateBinding` leg) | 4 |
| K12 | `protocol.TestMemoBoundedByBindings`; `validation.TestCompiledCacheReplaceInPlace` case `full-cache-replacement` | PL15: the memo keyed by pointer plus body; PL16: a replacement refused when the map is full | 2, 3 |
| K13 | `protocol.TestValidationErrorStableOnMemoHit`; `TestIndependentWire` cases `invalid-input`, `allof-errors` | PL17: a memo hit returns nil without `Validate`, and the existing plant `cmd/mcpgen/internal/emit/repair_test.go:217-229` | 3 |
| K14 | `protocol.TestCompileFailureNotMemoised` | PL18: the memo stores on a compile error | 3 |
| K15 | `protocol.TestNoEagerCompile` (one use, one entry) | PL19: `newProtocolAdapter` precompiles every binding | 3 |
| K16, K17 | out of scope | none | none |
| K18 | `make generate-check` after the regeneration and in every gate run; `protocol.TestGeneratedCodecsMatchManifest` | PL20: one byte of `protocol/codecs.go` changed fails both | 1, 3 |
| K19 | `protocol.TestValidationErrorsGolden` (Phase 1 capture; Phase 3 fresh-adapter leg) | PL21: one character of an error string changed | 1, 3 |
| K20 | `protocol.TestMemoGenerationReadBeforeCompile` (the hook registers between the read and `Compile`); G10 | PL22: the generation read after `Compile` leaves the entry fresh | 3 |
| K21 | `validation.TestCompiledCacheReplaceInPlace` case `late-registrations` (N = 8); `validation.TestReplacedEntryStaysUsable`; `protocol.TestCompiledCacheReplaceInPlace` | PL23: old entries kept under the content key, N+1 per identity; PL24: the replacement writes through the old `*Compiled`; PL25: the memo keyed by pointer plus generation | 2, 3 |
| K22 | the K12 and K21 tests | PL26: the compiled map keyed by the schema document's Go pointer | 2 |
| Target `BenchmarkToolsCall` | ≤ 620,000 B/op, ≤ 3,000 allocs/op, Phase 4 step 1 | PL01, PL03 | 4 |
| Target `BenchmarkToolsCallRejected` | ≤ 620,000 B/op, ≤ 2,600 allocs/op | PL03 | 4 |
| Target `BenchmarkToolsList` | ≤ 1,700,000 B/op, ≤ 12,700 allocs/op | PL03 | 4 |
| Target `BenchmarkValidateBinding` | ≤ 3,000 B/op, ≤ 45 allocs/op | PL03 | 4 |
| Gate G9 | `go mod tidy -diff`, both modules | PL27: an unused `require` | 0 |
| K23 | `mcp.TestResourceUpdateDuringAcknowledgement`; `mcp.TestAcknowledgePanicReleasesGate`; `TestSubscribeReadUpdate` and `TestPublicConsumer` under `GOMAXPROCS=1` | PL29: `acknowledge` holds a private gate, not the listen's (the bug restored); PL32: the deferred release removed | 5 |
| K24 | `mcp.TestResourceUpdateDuringAcknowledgement`, red at `79902c5` | PL29 | 5 |
| K25 | `scripts/test_cicd_contract.py::TestSingleCPUConsumerLeg`; the leaf red on the unfixed tree and green on the fix | PL30: the leaf dropped from `preflight`'s `requires` (and, as controls, each role's row removed) fails; PL31: the leaf without `GOMAXPROCS=1` fails the selftest | 5 |

## Verification

* Phase 0: the drift record, the counts and PL27.
* Phase 1: the golden captured once and green twice; `TestGeneratedCodecsMatchManifest` green; PL20, PL21 and PL28
  caught; baseline medians within 10% of the MADR's; G1 to G9.
* Phase 2: every Phase 2 test green, `repair_test.go` unchanged; its plants caught; G10 on both hosts; G1 to G9.
* Phase 3: `mcpgen check` exit 1 before and `make generate-check` exit 0 after the regeneration; the golden
  unchanged on both legs; its plants caught; G10 on both hosts; G1 to G9.
* Phase 4: every target `PASS` under the noise rule; PL02 and PL03 caught; the API diff empty; G1 to G9.
* Phase 5 (added 2026-12-23): K24's test red at `79902c5` and green on the fix; PL29 to PL32 caught; the leaf red on
  the unfixed tree and green on the fix; the step 8 gates.
* Phase 6 (~~Phase 5~~): `make preflight` three legs; `verify-receipt` accepts both lines; green `verify`; the tag
  peeled to C; the proxy reads.

## Rollout

`v0.2.1` is a patch with no exported change: consumers take it with `go get <module>@v0.2.1`. The downstream
adoptions are their own records' work (Scope). The first use of each pointer still compiles (MADR Consequences).

## Rollback

* Before the `main` push: the owner does not push; a phase commit is reverted by the owner, newest first (Phase 3
  depends on Phase 2's `Generation`). Reverting Phase 3's commit restores the template, `codecs.go`, the manifest
  and the migration record together; `make generate-check` confirms.
* After the `main` push, before the tag: a revert commit on `main`; no tag.
* After the tag push: the tag is never moved or deleted. A defect is fixed in a later patch under an amendment of
  this pair; a release that must not be used is retracted in the next release's `go.mod`, with its reason.

## Completion Criteria

* [ ] Q1 ruled and recorded.
* [ ] Every decided row K1 to K15 and K18 to K22 has its named test green; K16 and K17 recorded out of scope.
* [ ] PL01 to PL28 each seen failing on a scratch copy, as the map says.
* [ ] The golden file unchanged since its Phase 1 capture, green on a first call and a memo hit.
* [ ] Every target met in Phase 4 under the noise rule; baseline and after-fix medians in the Execution Record.
* [ ] G10 passed on the macOS host and the Linux host in Phases 2 and 3.
* [ ] K23 to K25 tested in Phase 5; PL29 to PL32 caught; the `single-cpu` leaf red before the fix and green after.
* [ ] `make preflight` certified C on three hosts; `verify` green on C.
* [ ] `v0.2.1` annotated on origin, peeled to C; the proxy resolves it and `@latest` names it.
* [ ] The coordinator told; this PLAN `complete`.

## Execution Record

### Phase P0, pass 1 (2026-12-22)

Approval: the owner, 2026-12-22, quoted: "Approve; run P0-P4 (Recommended)". Q1 ruled the same day: "Catch it with
K4's counting test (Recommended)"; the MADR's K4 Plant column is amended (Amendments section) and PL04 is remapped to
`TestCompileHitReadsNoRegistryBody`. The phase is read-only plus scratch clones; the only tracked files written are
this pair and their `docs/README.md` rows.

Stop rule of the phase, quoted: "Exit criterion: no blocker; drift, counts, the generator pin list and the inventory
answers recorded; PL27 caught; `git status --porcelain` lists no path this phase wrote." Step 5 adds: "A pin outside
the Scope's three places stops for the owner."

1. HEAD: `git rev-parse HEAD` prints `9b1ba224a622dcf0dfc8cf947e84af2e6fa6614f` (`9b1ba22`). `git diff --name-only
   df4858a HEAD` prints `docs/README.md` and the 0028 MADR only (docs; source equals `df4858a`'s, K19 holds).
   `git status --porcelain` before any write listed `docs/README.md` (modified) and the PLAN (untracked) only: no
   tracked source change.
2. Re-ground at `9b1ba22`: every Grounding Reference line read; no drift, no cited fact changed.
   `protocol/codecs.go:1` generated header; `:106-107` embed; `:135-178` `validateBinding` (`sync.Once` `:136-160`,
   node count `:141-158`, `validation.New` `:158`, `RegisterProtocol` `:159`, `Compile` `:170`, `Validate` `:177`);
   `:180-205` `marshalOwned`, `unmarshalOwned`, `:207` `marshalUnion`. `internal/validation/validation.go`: `Adapter`
   `:24-30`, `register` `:62-76` (duplicate refusal `:68-70`), `Compile` `:81-124` (lock `:89-90`, hit `:92-95`, bound
   `:96-98`), `cacheKey` `:126-138`, `Validate` `:163-165` takes no lock; the comments to change are `:22-23` and
   `:78-80`. `protocol.go:11-17` pinned SHA and `RegisterProtocol`. `repair_test.go:17-24`, `:25-52` (line `:50`
   present), `:119`. `mcp/schema.go:109`, `:111`, `:115`, `:132`; `mcp/tools.go:202-211`, `:224`;
   `consumer_api_test.go:163`, `:185`; `admission_dispatch_test.go:19`; `api_external_test.go:19`;
   `generated-manifest.json:8`, `:18`; `cmd/mcpgen/cli.go:135`; `make_tasks.py:155`, `:216-217`, `:221-230`;
   `emit/repair_test.go:217-229` (the plant anchors on `func validateBinding(pointer string, body []byte) error {`);
   `wire_test.go.txt:17`; `.gitattributes` `eol=lf` rule present; `docs/architecture.md:181-187`.
   Read for text only, not the cited `:224-256` extent of `mcp/tools.go` (only its start `:224`).
3. Counts (Python, `<scratch>/gml-0028-p0/p0_probe.py`): `protocol/bindings.json` holds 155 entries with 155 distinct
   pointers; `protocol/schema.json` is 181,976 bytes; the SHA-256 of `protocol/codecs.go` is
   `6ca49baa9f7efa189b371ff2fc9d940d37dfbac5cfcf150b534f2e635dc54c61` and equals the manifest's (`:18`). All eight
   Phase 1 golden pointers (`TextContent`, `ImageContent`, `ResourceLink`, `EmbeddedResource`,
   `CallToolRequestParams`, `CallToolResult`, `ListToolsResult`, `JSONRPCErrorResponse`) are in `bindings.json`.
4. Greps: `git grep -n "schemaState\."` names `protocol/codecs.go` (`:136-177`), its template
   `cmd/mcpgen/internal/emit/support.go.txt` (`:135-176`) and the MADR text; no other code (K7). The adapter
   `Compile` / `validation.New` sites outside tests are `mcp/schema.go:109`, `:111`, `:132` and `protocol/codecs.go:158`,
   `:170` (K8). The pattern also matches three other `Compile` calls that are not this adapter
   (`cmd/mcpgen/check.go:70`, `internal/validation/profile.go:124`, `internal/validation/validation.go:110`, the
   regexp and jsonschema compilers); not a drift. `git grep -n "func Benchmark"` names no file (exit 1): `-bench .`
   will run only this PLAN's benchmarks.
5. Generator pins of the template text. Files whose anchor or digest covers `validateBinding` / `schemaState`:
   * `cmd/mcpgen/internal/emit/repair_test.go:217-229`: anchor on the `validateBinding` signature line (kept unchanged
     by the template change, so the plant keeps working; the line `func validateBinding(pointer string, body []byte)
     error {` must stay verbatim).
   * `tools/r2-candidate-migration.json` (`codecs.go` previous `be0d16df...` and proposed `6ca49baa...`): the
     regeneration record, archived to `tools/r2-candidate-migration-pre-0028.json` in Phase 3 step 3.
   * `protocol/generated-manifest.json` (`codecs.go` SHA-256): regenerated.
   * `scripts/qualify_r4.py:55` and `scripts/test_r4_review.py:12-18` mention `codecs.go` generically (imports
     inventory, fixtures); neither pins the template text. No `testdata/` file, `candidate_runtime_test.go`,
     `emit_test.go`, `artifacts_test.go` or `scripts/refresh_generation_pins.py` references `validateBinding`,
     `schemaState` or `support.go.txt`. `protocol/api.json` and `coverage.json` do not name `validateBinding` or
     `schemaState`.
   * **Finding, outside the Scope's three places:** `cmd/mcpgen/internal/emit/compiler.go:32` reserves the static
     support namespace (`validateBinding`, `marshalOwned`, `protocolSchema`, `schemaState`, ...; each lowercased into
     `c.claimed`, so a schema definition with a colliding Go name is rejected). Phase 3 adds new unexported names to
     the template (`newProtocolAdapter`, `bindingMemo`, `memoAfterGenerationRead`). It is not a text anchor, so no
     test fails if they are left out, but a protocol definition that later claims one of those names would then
     collide in the generated package. The PLAN's Scope allows only `support.go.txt`, generated outputs and test
     anchors in `cmd/mcpgen`. Decision needed from the owner before Phase 3; see Q8 below.
6. Inventory and self-test answers: `tools/test-inventory.json` holds `modules.runtime` and `modules.generator`, each
   a list of `{package, test}` for top-level tests; it holds no `Benchmark` entry and none exists at HEAD, so
   whether `go test -list` style generation would add benchmarks is not shown by HEAD. Phase 1 adds the benchmarks
   only if the inventory gate (`make inventory-check`) reports them missing; the two new top-level tests are
   inventoried either way. `scripts/make_tasks.py:37` holds `SELFTESTS`, run by `gate-selftest` (`:164`);
   `tools/cicd-profile.json:164` names it as the owner of the self-test goal and `:575` lists `scripts/test_*.py` as
   that goal's input glob, so Phase 1 adds `test_bench_medians.py` to the tuple as the PLAN says.
7. G9 and PL27, in a scratch clone of `9b1ba22` (`<scratch>/gml-0028-p0/clone`, `GOWORK=off GOPROXY=off`):
   `go mod tidy -diff` exit 0, empty output, in `.` and in `cmd/mcpgen`. PL27, first form (a `require` of an
   unresolvable module, `example.invalid/unused`): exit 1, a module-lookup-disabled error. That form fails for
   a reason other than the diff, so it is not the plant. PL27, second form (an unused `require` of
   `github.com/dlclark/regexp2 v1.11.0`, present in `go.sum`): exit 1 and a unified diff of `go.mod` (the block is
   reordered and the unused line dropped; the diff prints it). Caught.
8. `make setup` exit 0 (`gate setup: all cases pass`; it queued through `run-heavy`, 20 s; the repository's pinned
   conformance runner and tools verified).
9. Baseline host: this macOS machine (Apple M1 Pro, arm64, 10 CPUs, `go1.27.5 darwin/arm64`) is the fleet host
   `<macos-host>`. `run-on-host --no-wsl --host <macos-host> -- go version` exit 0 after 175 s in the queue
   (other heavy runs ahead of it): the alias can be pinned, so every benchmark set of Phases 1, 2 and 4 runs through
   that command. The alias is the host table's own name for the session host, not a free-text label (a made-up
   alias is refused by `pick-host` with exit 2).

Result: no cited fact changed; no blocker to the phase's own exit criterion. One scope gap found (step 5), carried as
Q8. `git status --porcelain` lists only this pair, its README rows and no other path.

**Q8, generator namespace reservation (ruled 2026-12-22: option 1; owner, quoted: "Allow P3 to reserve them (Recommended)"; the Scope's Phase 3 list is amended the same day; the MADR names no file scope in any row, so it is not amended).** Options: 1. (Recommended) Amend the Scope
and MADR: Phase 3 also edits `cmd/mcpgen/internal/emit/compiler.go:32` to reserve `newProtocolAdapter`, `bindingMemo`
and `memoAfterGenerationRead`, with one generator test that a definition named like one of them is refused; cost: one
more file and one test in Phase 3, still `mcpgen check` gated. 2. Keep the Scope as written and add no reservation;
cost: a known latent collision (`claimed` compares lowercased names, so a future definition `BindingMemo` collides
with `bindingMemo`), so not recommended. 3. Fold the helpers into the existing reserved name `schemaState` (a field of the state struct and a
method set on its type): no new top-level names, no generator source edit; cost: the template becomes less direct and
the unit tests reach the memo through `schemaState`, a variable, so `newProtocolAdapter()` for fresh adapters in the
golden's second leg (Phase 3 step 5) needs another seam.

Ruled 2026-12-22: option 1 (see the Q8 heading). Scope amended the same day.

### Phase P1, pass 1 (2026-12-22)

Stop rule of the phase, quoted: "The P1 baseline must land within 10% of the MADR's baseline ... otherwise the targets
rest on other numbers than this tree's, and the phase stops for the owner." Exit criterion: "no blocker; K3 ..., K18's
test and K19's golden in place and green; PL20, PL21 and PL28 caught; the baseline recorded under the noise rule; G1
to G9 exit 0."

Status: stopped at G1 on an unexpected state (deviation below). Not complete; nothing staged.

1. Q8 ruled and the Scope amended (above). The MADR names no file scope in any row: not amended.
2. Written: `mcp/cachekey_bench_test.go` and `protocol/cachekey_bench_test.go` (the probe's files, unchanged),
   `scripts/bench_medians.py`, `scripts/test_bench_medians.py` (8 cases; added to `SELFTESTS`),
   `protocol/validation_errors_golden_test.go`, `protocol/testdata/validation-errors.golden` (32 lines, 16 cases, 2
   calls each), `protocol/generated_manifest_test.go`, two `tools/test-inventory.json` entries (runtime, package
   `protocol`). Benchmarks are not inventoried: `go test -json` never runs them.
3. Golden capture, at the unchanged source (equal to `df4858a`'s): the validator lists sibling failures in map order, so
   the first capture's case `nested-error` (a bad code and a bad message) differed between two runs of the unchanged
   tree. Replaced by single-failure bodies; the same fix for `missing-required-params` and `allof-data` (renamed
   `missing-required-name`, `allof-data`). No protocol binding refuses an unknown member (no top-level
   `additionalProperties: false`), so the case `unknown-member` became `missing-required-members`. Final capture
   exit 0; then `-count=300` exit 0 and two single runs exit 0.
4. Baseline, ten runs on the macOS host through `run-on-host --no-wsl --host <macos-host>`, noise rule met on the first set
   (every B/op and allocs/op spread at most 0.6%; ns/op spread at most 6.0%):

   | Benchmark | ns/op | B/op | allocs/op | MADR B/op | MADR allocs/op |
   | :--- | ---: | ---: | ---: | ---: | ---: |
   | `BenchmarkValidateBinding` | 239,793 | 267,745 | 113 | 267,820 | 113 |
   | `BenchmarkToolsCall` | 4,593,853.5 | 6,201,300 | 4,282 | 6,196,930 | 4,280 |
   | `BenchmarkToolsCallRejected` | 4,292,227.5 | 5,749,463.5 | 3,724.5 | 5,745,498 | 3,722 |
   | `BenchmarkToolsList` | 8,128,756.5 | 9,777,000 | 14,328 | 9,779,259 | 14,322 |
   | `BenchmarkToolsCallParallel` | 4,194,786 | 5,441,315.5 | 4,468.5 | 5,419,019 | 4,469 |

   Every gated median is within 0.5% of the MADR's. Parallel against serial: 4,593,853.5 / 4,194,786 = 1.095x
   (MADR 1.09x).
5. Plants, each on a scratch copy of the tree, one at a time: PL20 (one byte inside a comment of
   `protocol/codecs.go`): `mcpgen check` exit 1, "terminal output changed: codecs.go"; `TestGeneratedCodecsMatchManifest`
   exit 1, "FAIL codecs.go: SHA-256 ... differs from the manifest's 6ca49baa...". (A first form that changed an
   identifier failed the test by a build error, so it discriminated nothing and was replaced.) PL21 (`RFC 3986` to
   `RFC 3987` in `internal/validation/locations.go`): `TestValidationErrorsGolden` exit 1, "FAIL format-uri: golden
   line 21 differs". PL28: the self-test exit 0 on the real script; with the noise limit raised, the count check
   removed or the target verdict forced to PASS, the self-test exits 1 in each; the CLI on scratch fixtures prints
   `NOISY BenchmarkX B/op` (12.0% spread, exit 1), `FAIL BenchmarkX B/op median 1000 <= 999` (exit 1) and `FAIL
   BenchmarkX count=[9] want 10` (exit 1).
6. Deviation, found at G1 (`make pre-add-check`, exit 2): `TestRepairA13Recovery` and
   `TestCLIChildBudgetExhaustionIsReported` in `cmd/mcpgen` fail with `read .../protocol/testdata: is a directory`
   (`cmd/mcpgen/cli_publication_test.go:424` and `:626` call `protocolSnapshot`, `:402-419`, which reads every
   non-dot entry of the scratch repository's `protocol/` as a file). The Scope places the golden at
   `protocol/testdata/validation-errors.golden`; a directory under `protocol/` breaks the generator's tests. Gates G2 to
   G9 were not run on this tree (a driver started them; it was stopped). Decision needed, with options in the
   hand-back.

### Phase P1, pass 2 (2026-12-22)

Owner ruling on pass 1's deviation (item 6), 2026-12-22, verbatim: "internal/testdata/ (Recommended)".

1. Scope amended (Phase 1 list, step 4 of Phase 1, step 5 of Phase 3) and the MADR's K19 row annotated: the golden is
   `internal/testdata/validation-errors.golden`, read by `TestValidationErrorsGolden` through the relative path
   `../internal/testdata/validation-errors.golden` (a `go test` of `./protocol` runs in `protocol/`). `protocol/testdata/`
   removed. Nothing under `protocol/` but Go files and the manifest remains for `protocolSnapshot` to read.
2. Recaptured at the unchanged source (HEAD `c39819d`; no source file changed) with `go test -count=1 -run
   '^TestValidationErrorsGolden$' ./protocol -update-golden`, exit 0. Byte identity with pass 1's file (kept as a copy
   before the move): `cmp` exit 0; SHA-256 `aa638517...3860b1` for both. Then `-count=2` exit 0.
3. Pass 1's replaced cases are kept (item 3 of pass 1: `nested-error`, `missing-required-name`, `allof-data` and
   `missing-required-members`, each reduced to one failing place): the validator lists sibling failures in map
   order, so a case with two failing siblings differs between runs of the same tree and a golden containing one could
   not be deterministic. They are not a loosened assertion; each case still fails exactly one place and the whole
   text is compared byte for byte.
4. Gates, each on the final tree, one at a time on this macOS machine (the goals run through `run-heavy`), exit status:
   G1 `make pre-add-check` 0 (pass 1: 2); G2 `make coverage-check` 0 (87.0%); G3 `make race` 0 (3174 tests under
   `-race`); G4 `make conformance` 0; G5 `make generate-check` 0; G7 `make gate-selftest` 0 and `make cicd-inspect` 0;
   also `make build-check` 0 and `make lint-selftest` 0; G9 `go mod tidy -diff` with `GOWORK=off GOPROXY=off` in `.` 0
   and in `cmd/mcpgen` 0, and `git diff 9b1ba22 -- go.mod go.sum cmd/mcpgen/go.mod cmd/mcpgen/go.sum` empty. G6
   `make inventory-check` 0; G8 `make check-records` 0, `make markdownlint` 0 and `make docs-check` 0 (run on the
   tree with this entry in place).
5. Plants, each on a scratch copy of the final tree: PL20 `mcpgen check` exit 1 ("terminal output changed: codecs.go")
   and `TestGeneratedCodecsMatchManifest` exit 1 ("FAIL codecs.go: SHA-256 ... differs from the manifest's 6ca49baa...");
   PL21 `TestValidationErrorsGolden` exit 1 ("FAIL format-uri: golden line 21 differs", and line 22), so the moved
   file is the one read; PL28 self-test green exit 0, three plants each exit 1, CLI steady 0, noisy 1, over 1, short 1.
6. Benchmarks not rerun: no benchmark file changed since pass 1; the medians in pass 1 item 4 stand.
7. Not done: nothing staged, nothing committed; staging list at `staging-list.txt` in the phase's scratch directory.
8. 2026-12-22, review finding (Minor, binding under K19): the golden comparison split on newline and padded the shorter
   side, so a golden that lost its final newline or gained trailing blank lines still passed. `goldenDiff` now returns
   early on `got == want`, keeps the line loop to name the differing case, and always ends with a byte-length
   difference, so any remaining mismatch fails. New `TestGoldenDiffIsByteExact` (inventoried) pins the comparison.
   Red first, on a scratch copy: the golden without its final newline, and with two blank lines appended, each fail
   `TestValidationErrorsGolden` (exit 1, "FAIL golden bytes differ: got 9098 bytes, want 9100 bytes" and "want 9097").
   PL21b, the closing byte comparison removed (the padding loop alone): `TestGoldenDiffIsByteExact` exit 1 on the
   lost-newline and blank-line cases; the same plant leaves `TestValidationErrorsGolden` green on the stripped golden
   (exit 0), which is the old bug.

### Phase P2, pass 1 (2026-12-22)

Approval: the owner's word of 2026-12-22 covers Phases 0 to 4 ("Approve; run P0-P4 (Recommended)"). HEAD `36b7005`
(Phase 1). Stop rule of the phase, quoted: "Exit criterion: no blocker; every Phase 2 row tested and green; PL01, PL04,
PL06, PL07, PL10, PL11, PL13, PL14, PL16, PL23, PL24 and PL26 caught; G10 exit 0 on both hosts; G1 to G9 exit 0."

Status: built, every exit criterion met; nothing staged.

1. Red first. New `internal/validation/cache_test.go` (`TestCompileHitReadsNoRegistryBody`,
   `TestCompiledCacheReplaceInPlace` with cases `late-registrations` (N = 8), `changed-content` and
   `full-cache-replacement`, `TestReplacedEntryStaysUsable`, `TestConcurrentCompileDuringRegistration`,
   `TestIdenticalBodiesKeepTwoIdentities`) and `mcp/tool_schema_cache_test.go` (`TestReAddedToolUsesNewSchema`,
   `TestIdenticalToolSchemasIndependent`), run on a scratch clone of `36b7005` with stub accessors (`Generation`
   returns 0; `CompileHits` and `Entries` read the old maps), exit 1:
   * `TestCompileHitReadsNoRegistryBody`: "FAIL compile hit read a registry body: 20 of 20 hits recomputed the key from
     registry bodies".
   * `TestCompiledCacheReplaceInPlace/late-registrations`: "the compiled map holds 6 entries, want 3" after the first
     late registration, rising to 27 after the eighth (N+1 per identity), and the stub's generation 0 against 1 to 9.
   * Also red, not listed in step 1, both for the reason K21 states: `changed-content` ("holds 3 entries, want 1": the
     old map keeps one entry per body) and `full-cache-replacement` ("replacement refused in a full cache": the old
     bound counts content keys, not identities).
   * Green, as characterizations: `TestReplacedEntryStaysUsable`, `TestConcurrentCompileDuringRegistration`,
     `TestIdenticalBodiesKeepTwoIdentities`, `TestReAddedToolUsesNewSchema`, `TestIdenticalToolSchemasIndependent`.

   How K4's test counts: before each of 20 calls it replaces every registered body with different bytes, under
   `a.mu`. A hit that reads any registry body then computes another key and misses, so the number of misses is the
   number of registry-body reads on a hit. No counter was added to production code.
2. `internal/validation/validation.go`: `Adapter` gains `digest` (SHA-256 of the JSON tuple of every resource's URI,
   body and protocol flag in URI order, `registryDigest`) and `generation` (`atomic.Uint64`), both set in `register`
   under `a.mu` with the registry map. The compiled map is `map[string]compiledEntry` keyed by caller identity. An
   entry holds the content key (SHA-256 of the profile version, canonical URI, body and digest), the generation and
   digest it was compiled under, and the `*Compiled`. A hit needs an equal key, generation and digest. Any mismatch
   compiles and replaces the entry in place, never writing through the old `*Compiled`. `maxCache` refuses only a new
   identity. `cacheKey(canonical, body)` reads only the stored digest. The caller identity left the hashed tuple
   because it is now the map key; the K21 content key names the remaining four parts. Accessors: `Generation()` (an
   atomic load), `CompileHits(identity)` and `Entries()` (under `a.mu`). The doc comments on `Adapter` and `Compile`
   state the content key, the generation and replace-in-place.
3. `go test -count=1 ./internal/validation ./mcp` exit 0; `./protocol` exit 0. Every step 1 test is green, and so is
   `TestRepairA16ValidationProfile` (all seven subtests). `git diff -- internal/validation/repair_test.go` and
   `git diff -- internal/testdata/validation-errors.golden` are both empty (K5, K6, K19).
4. Plants, each on a scratch copy of the built tree and each seen failing. PL04, PL06 and PL10 ran on this macOS
   machine. The rest ran on the Windows laptop through `run-on-host`, moved there by the coordinator to spread runs
   across hosts.
   * PL04 (`cacheKey` rebuilds the digest per call): `TestCompileHitReadsNoRegistryBody` exit 1, "20 of 20 hits
     recomputed the key from registry bodies".
   * PL06 (the body left out of the content key): `content-bound-cache` exit 1, "FAIL changed schema reused stale
     compilation".
   * PL07 (no digest in the key, and no generation or digest compared): `immutable-schema-and-registry` exit 1,
     "repair_test.go:50: FAIL registry identity absent from cache key". The first form left `encoding/hex` unused and
     failed to build, which discriminated nothing, so it was replaced by a form that builds.
   * PL10 (`prepareSchema` reuses a schema cached by tool name): `TestReAddedToolUsesNewSchema` exit 1, "FAIL second
     registration, integer: accepted=false".
   * PL11 (`register` writes the digest from a goroutine, outside `a.mu`): `TestConcurrentCompileDuringRegistration`
     under `-race`, `GOMAXPROCS=2`, count 1, exit 1, "WARNING: DATA RACE": the read in `cacheKey` (called from
     `Compile`) against the planted goroutine's write in `register`.
   * PL13 (the compiled map keyed by the content key alone): `TestIdenticalBodiesKeepTwoIdentities` exit 1, "FAIL two
     identities with one body share a compiled entry".
   * PL14 (tool registrations share one schema per body, and `RemoveTools` drops it): `TestIdenticalToolSchemasIndependent`
     exit 1, "FAIL right after removal, valid: accepted=false".
   * PL16 (a replacement refused when the map is full): `full-cache-replacement` exit 1, "FAIL replacement refused in
     a full cache".
   * PL23 (old entries kept under identity plus content key): `late-registrations` exit 1, "holds 27 entries, want 3".
   * PL24 (the replacement written through the old `*Compiled`): `TestReplacedEntryStaysUsable` exit 1, "FAIL changed
     content returned the held handle".
   * PL26 (the compiled map keyed by the document's Go pointer): `late-registrations` exit 1, "holds 6 entries, want
     3".
5. G10: `GOMAXPROCS=2 go test -race -count=50 -run
   '^(TestConcurrentCompileDuringRegistration|TestRepairA16ValidationProfile)$/^concurrent-compile$' ./internal/validation`
   through `run-on-host --no-wsl --race`. On this macOS machine: exit 0, 50 of 50 passes of each, no `DATA RACE`. On
   the Linux machine: exit 0, 50 of 50 passes of each, no `DATA RACE`.
6. PL01 (K1), one benchmark set of this tree (option A alone) on this macOS machine through `run-on-host --host`, as
   in Phase 1 step 8, then `bench_medians.py` with the eight targets: exit 1. The noise rule held on the first set:
   every B/op and allocs/op spread is at most 0.5%, and ns/op spread is at most 4.8% (printed, not judged). As
   expected, the A-only tree fails the A+B targets: `FAIL` on `BenchmarkToolsCall` allocs/op (4,016 against 3,000) and
   B/op, on `BenchmarkToolsCallRejected` (both metrics), on `BenchmarkToolsList` allocs/op and on
   `BenchmarkValidateBinding` (both metrics). Only `BenchmarkToolsList` B/op passes. The medians, against the MADR's
   prototype A (the A-only figures):

   | Benchmark | ns/op | B/op | allocs/op | Prototype A B/op | Prototype A allocs/op |
   | :--- | ---: | ---: | ---: | ---: | ---: |
   | `BenchmarkValidateBinding` | 8,711.5 | 6,583.5 | 99 | 6,834 | 105 |
   | `BenchmarkToolsCall` | 446,024.5 | 633,252.5 | 4,016 | 638,122 | 4,130 |
   | `BenchmarkToolsCallRejected` | 405,945.5 | 636,558.5 | 3,475 | 640,696 | 3,577 |
   | `BenchmarkToolsList` | 1,555,972 | 1,641,892 | 13,867 | 1,650,187 | 14,048 |
   | `BenchmarkToolsCallParallel` | 180,508.5 | 628,631 | 4,022 | 634,361 | 4,142 |

   Every gated A-only median is at or below prototype A's. Parallel against serial is 446,024.5 / 180,508.5 = 2.47x,
   against the baseline's 1.09x. This set gates nothing else; Phase 4 measures A+B.
7. Docs: `docs/architecture.md`, "Qualified validation profile": the cache-key sentence now says one entry per caller
   identity, keyed by the profile version, canonical URI, schema bytes and a registry digest kept with the registry
   (recomputed, with a registration generation, on each registration), with no registered body read on a lookup and
   replacement in place. Read back.
8. Inventory: the seven new top-level tests are in `tools/test-inventory.json` (runtime). Gates, one at a time, on
   this macOS machine. The goals queue themselves through `run-heavy`.
   * G1 `make pre-add-check` 0 (lint 0 issues in both modules).
   * G2 `make coverage-check` 0 (87.0%).
   * G3 `make race` 0 (runtime 3185 and generator 616 tests under `-race`).
   * G4 `make conformance` 0.
   * G5 `make generate-check` 0.
   * G6 `make inventory-check` 0.
   * G7 `make gate-selftest` 0 and `make cicd-inspect` 0.
   * G8 `make check-records` 0 and `make markdownlint` 0, run with this entry in place.
   * G9 `go mod tidy -diff` with `GOWORK=off GOPROXY=off` exits 0 in `.` and in `cmd/mcpgen`, with empty output.
     `git diff 9b1ba22 -- go.mod go.sum cmd/mcpgen/go.mod cmd/mcpgen/go.sum` is empty.
9. Not done: nothing staged, nothing committed. The staging list is `staging-list.txt` in the phase's scratch
   directory. Phase 3 (the generated memo) waits for this phase's commit.

### Phase P3, pass 1 (2026-12-22)

Approval: the owner's word of 2026-12-22 covers Phases 0 to 4 ("Approve; run P0-P4 (Recommended)"). HEAD `9c4cea3`
(Phase 2). Stop rule of the phase, quoted: "Exit criterion: no blocker; every Phase 3 row tested and green; the golden
unchanged; PL05, PL08, PL09, PL12, PL15, PL17 to PL22 and PL25 caught; `mcpgen check` and
`TestGeneratedCodecsMatchManifest` green; G10 exit 0 on both hosts; G1 to G9 exit 0." The Scope's Out list holds
"every other source, test, script or profile file".

Status: stopped at step 6 on a test pin outside the Scope (item 5). Not complete; nothing staged; no plant, benchmark,
G10 or gate run.

1. Re-ground at `9c4cea3`. `git diff --stat 9b1ba22 9c4cea3 -- protocol cmd/mcpgen` names only Phase 1's three
   `protocol` test files: `protocol/codecs.go` (`schemaState` `:127-133`, `validateBinding` `:135-178`),
   `cmd/mcpgen/internal/emit/support.go.txt` (`:126-177`), `compiler.go:32` and `emit/repair_test.go:217` are as
   Phase 0 recorded them. Phase 2 moved `internal/validation/validation.go`: `Adapter` `:30-38`, `register` `:81-97`,
   `Generation` `:101-103`, `CompileHits` `:106-110`, `Entries` `:113-117`, `Compile` `:126-172`, `cacheKey`
   `:176-179`; the cache-key sentence of `docs/architecture.md` is now at `:185`. No cited fact changed.
2. Red first. New `protocol/binding_memo_test.go` (ten tests) and the fresh-adapter leg of `TestValidationErrorsGolden`,
   run on a scratch clone of `9c4cea3` whose `codecs.go` carries a stub memo (`newProtocolAdapter` as built; a
   `bindingMemo` whose `compiled` always calls `Compile`, never stores and never calls the hook), exit 1:
   * Red, as step 1 expects: `TestMemoHitSkipsCompile` ("5 Compile hits after 5 repeated messages, want 0"),
     `TestMemoMissAfterRegistration` ("no memo entry after the first call"), `TestMemoBoundedByBindings` ("memo holds
     0 entries, want 155"), `TestMemoGenerationReadBeforeCompile` ("the hook did not register between the read and
     Compile"), protocol's `TestCompiledCacheReplaceInPlace` ("round 0: memo holds 0 entries, want 3").
   * Green, as characterizations: `TestProtocolAdapterRegistryFixed`, `TestValidationErrorStableOnMemoHit`,
     `TestCompileFailureNotMemoised`, `TestNoEagerCompile`, and the golden's fresh-adapter leg.
   * Red, where step 1 expected green: `TestMemoConcurrentDuringRegistration`, on its closing check that each
     pointer's entry carries the adapter's generation once registration stops ("memo entry present=false"). The stub
     stores nothing, so the check K9 states for memo entries cannot pass on it; every concurrent validation result
     was correct on the stub.
3. `cmd/mcpgen/internal/emit/support.go.txt`: the `sync.Once` body moved into `newProtocolAdapter()`; `bindingMemo`
   (a `sync.Map` from the pointer string to a generation and a `*Compiled`, with `load`, `compiled` and `validate`
   methods); `memoAfterGenerationRead`; `validateBinding` keeps its signature line verbatim (the emitter plant's
   anchor) and asks `schemaState.memo`. Q8's reservation: `compiler.go:32` gains the three names. New
   `cmd/mcpgen/internal/emit/support_names_test.go`, `TestSupportNamesReserved`: every package-level name of the
   template must be refused as a definition's Go name. Red before the reservation (exit 1, "FAIL definition
   BindingMemo (support name bindingMemo) was not refused", and the same for the other two), green after (exit 0).
4. Regeneration, first attempt. `go run . check --repo ../.. --format json` exit 1, drift exactly `codecs.go` and
   `generated-manifest.json`, with a migration; archive and migration written; `go run . generate` exit 0,
   `data.changed` exactly those two files, `codecs.go` SHA-256 `8416136a...` equal to the migration's proposed value.
   Then `go test ./internal/emit` (generator) exit 1: `TestEveryDeclarationCarriesSourcePointer`, "declaration `type
   bindingMemo struct {` lacks source pointer". In scope: the template's `bindingMemo` comment now ends "mapping
   revision: see ProtocolRevision.", and the test is green (exit 0). The first regeneration was then undone so that the
   next one starts from `9c4cea3`'s outputs: the generator's journal held the published bytes, so its outputs were put
   back as published and `go run . recover --action restore` (exit 0, "restored: codecs.go generated-manifest.json")
   returned them to `9c4cea3`'s; the archive was removed and `tools/r2-candidate-migration.json` equals `9c4cea3`'s.
   `go run . check` now exits 1 with drift exactly `codecs.go` and `generated-manifest.json` and previous SHA-256
   `6ca49baa...`, which is the state step 3 starts from.
5. Deviation, found at step 6 on the first regeneration (`go test -count=1 ./protocol ./internal/validation ./mcp`,
   exit 1). `./protocol` and `./internal/validation` passed, every new test included, and
   `git diff -- internal/testdata/validation-errors.golden internal/validation/repair_test.go` was empty. `./mcp`
   failed one test, `TestMessageBoundSites/reviewed` (`mcp/message_bound_test.go:45`), V45's reviewed table of codec
   call sites, keyed by file, function and call:
   * "missing protocol/codecs.go validateBinding codec.Unmarshal #1", "... #2" and "... codec.DefaultBounds #1"
     (`message_bound_test.go:287-288`, `:302`);
   * "unreviewed protocol/codecs.go newProtocolAdapter codec.Unmarshal #1 bounds "codec.DefaultBounds()"", "...
     newProtocolAdapter codec.DefaultBounds #1", and "... (*bindingMemo).validate codec.Unmarshal #1 bounds
     "validation.MessageBounds()"".

   The same three calls moved function with their bounds unchanged: the schema decode keeps `codec.DefaultBounds()`
   and the message decode keeps `validation.MessageBounds()`. The table is in `mcp/`, outside the Scope's Phase 3
   list, and Phase 0 step 5 searched only the generator's pins. Not pre-existing: the test passed at `9c4cea3` (G1 of
   Phase 2). Decision needed, as Q9 below.
6. Not done: plants, G10, the benchmark set, the architecture sentence, the inventory and gates G1 to G9. Nothing
   staged, nothing committed.

**Q9, the V45 reviewed table names the moved decode calls (ruled 2026-12-23: option 1; owner, verbatim: "Rename the
three keys (Recommended)"; the Scope's Phase 3 list is amended the same day; the MADR names no file scope in any row
and no decision or asserted fact changes, so it is not amended).** Options:

1. (Recommended) Amend the Scope: Phase 3 also edits the three keys of `reviewedBounds` in `mcp/message_bound_test.go`
   (`validateBinding` becomes `newProtocolAdapter` for the schema decode and its `codec.DefaultBounds` call, and
   `(*bindingMemo).validate` for the message decode), every bounds value unchanged. Cost: one dated Scope amendment
   and a three-key test edit; V45's review keeps its meaning, because the table still names each call and its bounds.
2. Restructure the template so both decode calls stay inside `validateBinding`: `newProtocolAdapter` takes the
   decoded schema and `bindingMemo.validate` a decoded instance. Cost: the tests decode the schema and each body
   themselves, so the golden's fresh-adapter leg no longer runs production's message decode, and step 2's "the
   `sync.Once` body moves into `newProtocolAdapter()`" is amended.
3. Stop Phase 3 and amend the pair in a records pass that searches every runtime test for pins of `codecs.go` before
   another build pass. Cost: a records pass and a second build pass, with the same three keys still to change.

Ruled 2026-12-23: option 1 (see the Q9 heading). Options 2 and 3 are not taken.

### Phase P3, pass 2 (2026-12-23)

Owner ruling on Q9, 2026-12-23, verbatim: "Rename the three keys (Recommended)". That option read: "A dated Scope
amendment adds mcp/message_bound_test.go; the three keys get the new function names, bounds unchanged. P3 pass 2
continues from step 3." HEAD `9c4cea3` (Phase 2); pass 1's work is kept, not reverted. Stop rule of the phase,
quoted: "Exit criterion: no blocker; every Phase 3 row tested and green; the golden unchanged; PL05, PL08, PL09, PL12,
PL15, PL17 to PL22 and PL25 caught; `mcpgen check` and `TestGeneratedCodecsMatchManifest` green; G10 exit 0 on both
hosts; G1 to G9 exit 0." Step 3's own stop rule, quoted: "Any other drift is a deviation."

1. Records first. The Scope's Phase 3 list gains `mcp/message_bound_test.go` (dated 2026-12-23, the ruling quoted),
   limited to the three `reviewedBounds` keys; Q9 is marked ruled. The MADR names no file scope in any row and no
   decision or asserted fact changes, so it is not amended.
2. Deviation, 2026-12-23: Phase 0 step 5 searched only the generator (`cmd/mcpgen`, its `testdata/`, the generation
   pins and the migration record) for anchors on the `validateBinding` / `schemaState` text. It did not search the
   runtime module's tests, so it missed `mcp/message_bound_test.go`, V45's reviewed table of codec call sites, whose
   keys name the function that holds each call. Found at pass 1's step 6; resolved by the Q9 ruling (Scope amended
   above). Phase 0 step 5 is annotated, not rewritten. A search this pass, `git grep -n -e validateBinding -e
   schemaState` outside `docs/`, `protocol/codecs.go` and the template, names only `compiler.go:32` (Q8's
   reservation), the emitter plant's anchor `emit/repair_test.go:217` (kept verbatim), the three table keys, and
   this PLAN's own `protocol` tests.
3. Step 3, regeneration from `cmd/mcpgen`, each command alone, starting at `codecs.go` SHA-256 `6ca49baa...`:
   `go run . check --repo ../.. --format json` exit 1, drift exactly `codecs.go` and `generated-manifest.json`, previous
   `codecs.go` `6ca49baa...`; `tools/r2-candidate-migration.json` copied to `tools/r2-candidate-migration-pre-0028.json`
   and the check's migration written (two-space indent, trailing newline, read back equal); `go run . generate --repo
   ../.. --format json` exit 0, `data.changed` exactly `codecs.go` and `generated-manifest.json`, published SHA-256
   `ecadcba8...` and `b7763015...`, each equal to the migration's `proposed-sha256`; `make generate-check` exit 0
   ("pass generated"). No other drift. (`ecadcba8...` differs from pass 1's `8416136a...` by the `bindingMemo` source
   pointer comment pass 1 added after its first regeneration.)
4. `mcp/message_bound_test.go`, per Q9: the keys `validateBinding codec.Unmarshal #1` and its `codec.DefaultBounds #1`
   became `newProtocolAdapter codec.Unmarshal #1` and `newProtocolAdapter codec.DefaultBounds #1`, and
   `validateBinding codec.Unmarshal #2` became `(*bindingMemo).validate codec.Unmarshal #1`; the values
   `"codec.DefaultBounds()"`, `"validation.MessageBounds()"` and `""` are unchanged. `gofmt` realigned the values of the
   two other keys of the closing three-key block (`:300-301`), whitespace only, because the new key is longer;
   `git diff -w` shows only the three keys. Red at pass 1 (item 5: "missing ... validateBinding ..." and "unreviewed ...
   newProtocolAdapter ..." / "(*bindingMemo).validate ..."), green at step 6 below.
5. Step 4: no generator anchor needed changing beyond pass 1's (the `bindingMemo` source pointer comment and
   `compiler.go:32`). `make test MODULE=generator`: first run exit 2, because it started before the table edit of item 4
   and its `TestRepairA11ActualProduct` runs the runtime pre-add over the actual product (the same three
   "missing ... validateBinding ..." lines); rerun after the edit exit 0, "636 tests passed; 12 packages accounted",
   `TestSupportNamesReserved` and `TestEveryDeclarationCarriesSourcePointer` included.
6. Step 5: the golden's fresh-adapter leg is pass 1's, unchanged; `git diff -- internal/testdata/validation-errors.golden
   internal/validation/repair_test.go` is empty.
7. Step 6: `go test -count=1 ./protocol ./internal/validation ./mcp` on this macOS machine exit 0 (`TestMessageBoundSites`
   green). `TestMemoBoundedByBindings` under `go test -race -count=1 -v`, once, on the second Windows laptop through
   `run-on-host --host`: exit 0, 6.51 s, far inside the race leaf's 1,200 s.
8. Rows red to green. Pass 1's red runs stand (pass 1 item 2): `TestMemoHitSkipsCompile`,
   `TestMemoMissAfterRegistration`, `TestMemoBoundedByBindings`, `TestMemoGenerationReadBeforeCompile`, protocol's
   `TestCompiledCacheReplaceInPlace` and `TestMemoConcurrentDuringRegistration` red on the stub memo;
   `TestSupportNamesReserved` red before the reservation (pass 1 item 3); `TestMessageBoundSites/reviewed` red at
   pass 1 item 5. All green at item 7. Characterizations green throughout: `TestProtocolAdapterRegistryFixed` (K7),
   `TestValidationErrorStableOnMemoHit` (K13), `TestCompileFailureNotMemoised` (K14), `TestNoEagerCompile` (K15) and
   the golden's fresh-adapter leg (K19); each is shown able to fail by its plant below.
9. Step 7, plants, each on a fresh scratch copy of the built tree (`git ls-files -co --exclude-standard`), one at a
   time; a control copy with no edit passes `TestValidationErrorsGolden`, the memo tests and `mcpgen check` (exit 0).
   PL12 ran on the first Windows laptop through `run-on-host --host --race`; the rest on this macOS machine.
   * PL05 (memo lookup bypassed): `TestMemoHitSkipsCompile` exit 1, "FAIL memo hit called Compile: 5 Compile hits
     after 5 repeated messages, want 0".
   * PL08 (the memo ignores the generation): `TestMemoMissAfterRegistration` exit 1, "FAIL memo reused the
     compilation from before the registration".
   * PL09 (`validateBinding`'s set-up registers an extra resource): `TestProtocolAdapterRegistryFixed` exit 1, "FAIL
     shared adapter: generation 2 after driving bindings, want the set-up value 1".
   * PL12 (memo entries in a plain map): `TestMemoConcurrentDuringRegistration` under `-race`, `GOMAXPROCS=2`, count
     1, exit 1, "WARNING: DATA RACE" (write against write in `mapassign_faststr` from `(*bindingMemo).compiled`).
   * PL15 (memo keyed by pointer plus body): `TestMemoBoundedByBindings` exit 1, "FAIL memo holds 310 entries, want
     155".
   * PL17 (a memo hit returns nil without `Validate`): `TestValidationErrorStableOnMemoHit` exit 1, "FAIL
     missing-required: first error <nil>, second error <nil>; both must be non-nil" (the shared state had already
     compiled). The existing emitter plant (`emit/repair_test.go:217-229`) ran inside `TestRepairA10GeneratedWire`
     in item 5's generator run and logged "generated wire validation bypass caught: FAIL invalid wire accepted;
     FAIL allOf branch assertion bypassed" on the regenerated template.
   * PL18 (the memo stores on a compile error): `TestCompileFailureNotMemoised` exit 1, "FAIL memo holds 1 entries
     after two compile failures, want 0".
   * PL19 (`newProtocolAdapter` precompiles bindings): `TestNoEagerCompile` exit 1, "FAIL a new adapter holds 2
     compiled entries, want 0".
   * PL20, on the regenerated tree (one byte of a `codecs.go` comment): `TestGeneratedCodecsMatchManifest` exit 1,
     "FAIL codecs.go: SHA-256 c96c0f96... differs from the manifest's ecadcba8..."; `go run . check` exit 1, "check:
     ownership: prior output missing or changed: codecs.go". The wording differs from Phase 1's ("terminal output
     changed") because the migration record now names the regenerated `codecs.go`; it still names the file.
   * PL21 (`is not an absolute URI (RFC 3986)` to `RFC 3987` in `internal/validation/locations.go`):
     `TestValidationErrorsGolden` exit 1, "FAIL format-uri: golden line 21 differs". A first form replaced every
     `RFC 3986` and was refused by the harness before running (three anchors); the single-anchor form ran.
   * PL22 (the generation read after `Compile`): `TestMemoGenerationReadBeforeCompile` exit 1, "FAIL stored
     generation 2, want 1 (read before Compile); the entry looks fresher than its registry".
   * PL25 (memo keyed by pointer plus generation): protocol's `TestCompiledCacheReplaceInPlace` exit 1, "FAIL round
     1: memo holds 6 entries, want 3".

   Caught: 12 of 12 (PL05, PL08, PL09, PL12, PL15, PL17 to PL22, PL25).
10. Step 8, G10: `GOMAXPROCS=2 go test -race -count=50 -run
    '^(TestMemoConcurrentDuringRegistration|TestMemoGenerationReadBeforeCompile)$' -v ./protocol` through
    `run-on-host --no-wsl --race`. This macOS machine (`--need darwin`): exit 0, 50 of 50 passes of each, no
    `DATA RACE`. The Linux machine: the first attempt (`--need linux`) was refused with exit 75 and nothing run (its Go
    cache volume was under the free-space floor); after the coordinator freed space, `--host` on the Linux machine:
    exit 0, 50 of 50 passes of each, no `DATA RACE`. PL12 under the same test is item 9.
11. Step 9, docs: `docs/architecture.md`, "Qualified validation profile", gains that generated protocol bindings keep
    a memo of one compilation per binding pointer, stored with the generation read before it was compiled, so a
    repeated message neither hashes nor locks, a later registration makes the next message compile again, and a
    failed compilation is not kept. Read back.
12. Step 10, inventory: the ten new top-level tests of `protocol/binding_memo_test.go` (runtime, package `protocol`)
    and `TestSupportNamesReserved` (generator, package `cmd/mcpgen/internal/emit`) added to `tools/test-inventory.json`.
13. A+B medians (the brief of this pass asks for them here; Phase 4 step 1 repeats the set at the Phase 3 commit). One
    set of ten runs on this macOS machine (the baseline host) through `run-on-host --no-wsl --host`, `env GOWORK=off
    go test -run '^$' -bench . -benchmem -count 10 ./protocol ./mcp`, exit 0; `scripts/bench_medians.py` with the
    eight targets of Phase 4 step 1, exit 0, every target `PASS`. Noise rule met on the first set: B/op and allocs/op
    spread at most 0.1%; ns/op spread at most 1.8% (printed, not judged).

    | Benchmark | ns/op | B/op | allocs/op | Target B/op | Target allocs/op | Baseline B/op | Baseline allocs/op |
    | :--- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
    | `BenchmarkValidateBinding` | 2,447.5 | 2,519 | 39 | ≤ 3,000 | ≤ 45 | 267,745 | 113 |
    | `BenchmarkToolsCall` | 321,816.5 | 549,494 | 2,858 | ≤ 620,000 | ≤ 3,000 | 6,201,300 | 4,282 |
    | `BenchmarkToolsCallRejected` | 291,654 | 560,441.5 | 2,436 | ≤ 620,000 | ≤ 2,600 | 5,749,463.5 | 3,724.5 |
    | `BenchmarkToolsList` | 1,350,472 | 1,507,046.5 | 12,048.5 | ≤ 1,700,000 | ≤ 12,700 | 9,777,000 | 14,328 |
    | `BenchmarkToolsCallParallel` | 117,938.5 | 550,010.5 | 2,864 | not gated | not gated | 5,441,315.5 | 4,468.5 |

    Parallel against serial: 321,816.5 / 117,938.5 = 2.73x (baseline 1.095x). The medians match the MADR's prototype B
    (549,514 / 2,858; 560,470 / 2,436; 1,507,206 / 12,049; 2,519 / 39) within 0.1%, so the generation check adds no
    measurable allocation.
14. Gates, one at a time, on this macOS machine (the `make` goals queue themselves through `run-heavy`), on the final
    tree, exit status:
    * G1 `make pre-add-check` 0 (runtime 3195 and generator 636 tests; lint 0 issues in both modules, generated files
      included).
    * G2 `make coverage-check` 0 (runtime 89.7%, generator 87.0%; every package at or above 80%).
    * G3 `make race` 0 (runtime 3195 and generator 636 tests under `-race`, `CGO_ENABLED=1`).
    * G4 `make conformance` 0 (server required 37 pass).
    * G5 `make generate-check` 0 (also exit 0 at step 3).
    * G6 `make inventory-check` 0 ("2 test-inventory modules match the gated modules").
    * G7 `make gate-selftest` 0 and `make cicd-inspect` 0.
    * G8 `make check-records` and `make markdownlint`, run with this entry in place: see item 15.
    * G9 `go mod tidy -diff` with `GOWORK=off GOPROXY=off` exits 0 in `.` and in `cmd/mcpgen`, with empty output; `git
      diff --exit-code 9b1ba22 -- go.mod go.sum cmd/mcpgen/go.mod cmd/mcpgen/go.sum` exits 0.
    * The steps of `.github/workflows/verify.yml` run locally: `make setup-network` 0; `python3 scripts/ci_summary.py
      native --goos darwin --goarch arm64 --go 1.27.5 --cgo 0` 0; `pre-add-check`, `coverage-check`, `race` and
      `conformance` are G1 to G4. Not run: `make setup-ci-npm`, which refuses off a CI runner by design
      (`scripts/make_tasks.py:109`); `ci_summary.py summary`, which reads the CI jobs' results from `CI_NEEDS` and
      has no local input; and the three-OS legs, which are Phase 5's `make preflight`.
15. G8, run with this entry in its final form: `make check-records` 0 and `make markdownlint` 0. Identifier scan over
    every path in `git status --porcelain` (13 paths), for the local account name, the host aliases, the Windows and
    Linux user directories and absolute scratch paths: 0 hits. The scan was seen to fail first on a control term
    present in this entry (1 hit, exit 1).
16. Not done: nothing staged, nothing committed. The staging list is `staging-list-p2.txt` in the phase's scratch
    directory. Phase 4 waits for this phase's commit.

### Deviation 2026-12-23: `TestToolProgressReachesClient` ordering race (found at the P3 commit's pre-add run)

1. Found: `make pre-add-check` for the P3 commit failed once under load in `mcp/call_meta_progress_test.go`
   (`TestToolProgressReachesClient`, "client received no progress before the call returned"). Evidence from the
   diagnosis: the test checked once, with `select ... default`, right after `CallToolWithParams` returned. go-sdk
   v1.8.0 delivers a call's response on the read loop and the notification on a separate goroutine
   (`internal/jsonrpc2/conn.go:526-530` against `:631-646`), so the order is not guaranteed; one subtest's late
   "step" token was read by the next subtest.
2. Cause: a pre-existing ordering race in the test (row V21 of
   `0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md`, case M12). It is not a P3
   regression: 880 of 880 runs were clean at both P2 and P3, and with a 20 ms delay in the client's `Progress`
   callback the test fails 5 of 5 at P2. The memo shares no request state.
3. Decision, owner ruling 2026-12-23, verbatim: "Fix the test (Recommended)". That option read: "Wait for each
   subtest's own notification instead of checking once, give each subtest its own channel, and show a planted
   removal of the server's notify call still fails. One test file; recorded as a dated 0028 deviation pointing to
   0024 V21." Scope gains `mcp/call_meta_progress_test.go` (test only; no library change). The 0024 MADR gets a dated
   note on row V21; no decision changes, so no amendment.
4. Done: each subtest registers its own channel under its token in a `sync.Map`; the client callback routes by token
   and ignores tokens nobody registered; each subtest waits for its own notification, with the test context
   (bounded by the test timeout) as a hang guard only, so no wall-clock deadline decides the result. The assertions
   are the same (token value) plus the progress value (1 for the string token, 2 for the integer token), which the
   old test did not check.
5. Red to green with the probe (a 20 ms `time.Sleep` first in the `Progress` callback, applied to a scratch clone at
   HEAD `4e82016`): the unfixed test, `-count=5`, exit 1, five times "FAIL progress-string: client received no
   progress before the call returned" and the same for integer. The fixed test with the probe: `-count=200` exit 0;
   `-race -count=200` exit 0; `go test -shuffle=on -count=20 ./mcp` exit 1 only on `TestSubscribeReadUpdate` (item 7),
   with no failure of `TestToolProgressReachesClient`.
6. Plant, scratch copy of the fixed test, no probe: both server `NotifyProgressWithParams` calls removed. Exit 1,
   `-timeout 40s`: "FAIL progress-string: client received no progress notification (hang guard): context
   deadline exceeded" and "FAIL progress-integer: call: mcp: cancelled: operation cancelled". The guard is the test
   timeout (here shortened only so the plant ends quickly), not a deadline that decides a pass.
7. Follow-up, not fixed here: `TestSubscribeReadUpdate` (`mcp/subscribe_test.go:107`, "FAIL resource update never
   delivered") failed once in 20 shuffled runs at both P2 and P3 (and once in the run of item 5); it is a separate
   pre-existing flake. (Note 2026-12-23: this flake is the update loss of MADR row K23; Phase 5 fixes it.)
8. Not done: nothing staged, nothing committed.

### Phase P4, pass 1 (2026-12-23)

Approval: the owner's word of 2026-12-22 covers Phases 0 to 4 ("Approve; run P0-P4 (Recommended)"); on 2026-12-23
the owner said to resume all work. HEAD `0f4eb9e`: the Phase 3 commit `4e82016` plus the test fix of the deviation
above (`mcp/call_meta_progress_test.go` only), so the benchmarked source is the Phase 3 commit's. Stop rule of the
phase, quoted: "Exit criterion: every target met under the noise rule; PL02 and PL03 caught; the API diff empty; the
CHANGELOG entry reads back; G1 to G9 exit 0." Step 1's own rule, quoted: "A missed target is a deviation: stop and
prompt, never loosen."

Status: built, every exit criterion met; nothing staged, nothing committed.

1. Re-ground at `0f4eb9e`. `git diff --name-only 9b1ba22 HEAD` names only Scope files and records (Phases 1 to 3,
   `mcp/call_meta_progress_test.go` and the 0024 MADR's V21 note from the deviation above). `scripts/bench_medians.py`
   takes the `--target` form of step 1; `CHANGELOG.md` holds an empty `## [Unreleased]` above `## [0.2.0] -
   2026-12-21`; `v0.2.0` is an annotated tag peeled to `bc047aa`; `TestOwnedPublicAPI` is at
   `mcp/api_external_test.go:19`; 0024's V41 rule (MADR row V41) is as cited. No cited fact changed.
2. Step 1, the targets, red to green. Red: the eight targets over Phase 1's baseline log exit 1, every target `FAIL`
   (for example "FAIL BenchmarkToolsCall B/op median 6201300 <= 620000", "FAIL BenchmarkValidateBinding allocs/op
   median 113 <= 45"). Green: one set of ten runs on this macOS machine (the baseline host) through `run-on-host
   --no-wsl --host`, `env GOWORK=off go test -run '^$' -bench . -benchmem -count 10 ./protocol ./mcp`, exit 0; the
   command of step 1 exit 0, every target `PASS`. Noise rule met on the first set: B/op and allocs/op spread at most
   0.1%; ns/op spread at most 5.3% (printed, not judged).

   | Benchmark | ns/op | B/op | allocs/op | Target B/op | Target allocs/op | Baseline ns/op | Baseline B/op | Baseline allocs/op |
   | :--- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
   | `BenchmarkValidateBinding` | 2,400.5 | 2,519 | 39 | ≤ 3,000 | ≤ 45 | 239,793 | 267,745 | 113 |
   | `BenchmarkToolsCall` | 324,418.5 | 549,551 | 2,859 | ≤ 620,000 | ≤ 3,000 | 4,593,853.5 | 6,201,300 | 4,282 |
   | `BenchmarkToolsCallRejected` | 294,237.5 | 560,515.5 | 2,436 | ≤ 620,000 | ≤ 2,600 | 4,292,227.5 | 5,749,463.5 | 3,724.5 |
   | `BenchmarkToolsList` | 1,371,189 | 1,507,307.5 | 12,050 | ≤ 1,700,000 | ≤ 12,700 | 8,128,756.5 | 9,777,000 | 14,328 |
   | `BenchmarkToolsCallParallel` | 119,240.5 | 549,967.5 | 2,863.5 | not gated | not gated | 4,194,786 | 5,441,315.5 | 4,468.5 |

   Parallel against serial: 324,418.5 / 119,240.5 = 2.72x, against the baseline's 1.095x. The gated medians are
   within 0.1% of Phase 3 pass 2's set (item 13) and of the MADR's prototype B.
3. Step 2, PL03 (K3, K11): a scratch clone of `0f4eb9e` with the memo bypassed (a planted package variable makes
   every lookup miss) and `cacheKey`'s registry loop restored as at `df4858a` (each registered resource's URI, body and
   flag appended to the hashed tuple); `go vet` of both packages exit 0; one set through the same command, exit 0;
   the command of step 1 exit 1, all eight targets `FAIL`, among them "FAIL BenchmarkToolsCall B/op median 6196906.5
   <= 620000" and "FAIL BenchmarkValidateBinding B/op median 267594.5 <= 3000". Caught. Its medians are back at the
   baseline (6,196,906.5 B and 4,317 allocations per `tools/call`).
4. Step 3, K2: scratch clones of `v0.2.0` and `0f4eb9e`; `go doc -all` (with `GOWORK=off GOPROXY=off`) for every
   package `go list ./...` prints outside `internal/` and `cmd/` (`codec`, `mcp`, `protocol`, `transport`), each to a
   scratch file, compared with `git diff --no-index`: all four identical, exit 0. PL02: a scratch copy of the HEAD
   clone with one exported function (`func PL02Plant() int`) added in `protocol`: exit 1, "FAIL
   github.com/maccavelli/go-mcp-lib/protocol: go doc -all differs", the diff showing the planted function and its
   comment. Caught. `TestOwnedPublicAPI` is green in G1.
5. Step 4: `CHANGELOG.md` gains `## [0.2.1] - 2026-12-23` under the empty `## [Unreleased]`: the MADR linked by full
   filename, the sentence that no exported declaration of `v0.2.0` is added, removed or changed, and one `### Changed`
   item (the cache keyed per binding with a registry digest, the generation-checked memo, unchanged error text, and
   `tools/call` at 6,201,300 B and 4,282 allocations before, 549,551 B and 2,859 after). Dated 2026-12-23, the day the
   owner is expected to commit; Phase 5 step 3 compares it with C's committer date (0024's V41). Read back in full.
6. Step 5: the release notes are drafted from the `[0.2.1]` entry to `v0.2.1-notes.txt` in the phase's scratch
   directory, for the owner; not committed.
7. Step 6: `git diff --name-only 9b1ba22` names only Scope files and records (item 1's list, plus `CHANGELOG.md`,
   `docs/README.md` and this PLAN). Gates, one at a time, on this macOS machine (the `make` goals queue themselves
   through `run-heavy`), on the final tree, exit status:
   * G1 `make pre-add-check` 0.
   * G2 `make coverage-check` 0.
   * G3 `make race` 0.
   * G4 `make conformance` 0.
   * G5 `make generate-check` 0.
   * G6 `make inventory-check` 0.
   * G7 `make gate-selftest` 0 and `make cicd-inspect` 0.
   * G8 `make check-records`, `make markdownlint` and `make docs-check`, run with this entry in place: see item 8.
   * G9 `go mod tidy -diff` with `GOWORK=off GOPROXY=off` exits 0 in `.` and in `cmd/mcpgen`, with empty output; `git
     diff --exit-code 9b1ba22 -- go.mod go.sum cmd/mcpgen/go.mod cmd/mcpgen/go.sum` exits 0.
   * The steps of `.github/workflows/verify.yml` run locally: `make setup-network` 0; `pre-add-check`,
     `coverage-check`, `race` and `conformance` are G1 to G4. `python3 scripts/ci_summary.py native --goos darwin
     --goarch arm64 --go 1.27.5 --cgo 0` exited 1 ("FAIL native: CGO_ENABLED is '1', want '0'") when run without the
     workflow's environment; the workflow sets `CGO_ENABLED: "0"` and `GOTOOLCHAIN: local` for every job, and with
     those two set the same command exits 0 ("pass native: darwin/arm64 go1.27.5 CGO_ENABLED=0"). The `make` goals set
     both for their children themselves (`scripts/gate_common.py:79`). Not run: `make setup-ci-npm`, which refuses off a
     CI runner by design (`scripts/make_tasks.py:109`); `ci_summary.py summary`, which reads the CI jobs' results from
     `CI_NEEDS`; and the Linux and Windows legs, which are Phase 5's `make preflight` (owner ruling of 2026-12-20: full
     host runs before pushes only). `TestSubscribeReadUpdate` did not fail in any gate of this pass.
8. G8, run with this entry in its final form: `make check-records` 0, `make markdownlint` 0 and `make docs-check` 0.
   Identifier scan over every path in `git status --porcelain` (3 paths), for the local account name, the host
   aliases, the Windows and Linux user directories and absolute scratch paths: 0 hits. The scan was seen to fail first
   on a control term present in this entry (1 hit, exit 1).
9. Not done: nothing staged, nothing committed; the `v0.2.1` tag and Phase 5 wait for the owner. The staging list is
   `staging-list.txt` in the phase's scratch directory. The commit of this phase is the candidate C. (Amended
   2026-12-23: the release phase is now Phase 6, and C is the Phase 5 commit; see the deviation below.)

### Deviation 2026-12-23: CI red at `79902c5`; a resource update is lost with one CPU (Phase 5 added, release renumbered to Phase 6)

1. Found: the `verify` run of `79902c5` (the Phase 4 commit, pushed) failed five jobs: native darwin, Linux and
   Windows, and race Windows and darwin. Each failure was the consumer subtest `TestR5RuntimeEdges/notifications`,
   "FAIL resource update not delivered" (`runtime_test.go:211`) after `pair()`'s 12-second context, reached through
   `TestPublicConsumer` and again through `TestRepairA11ActualProduct`'s nested `unit.runtime`.
2. Reproduced on this macOS machine: `go test -run '^TestPublicConsumer$' ./internal/contracttest` with
   `GOMAXPROCS=1` failed four runs of four at `79902c5` and at `9b1ba22` (before any 0028 source change), and passed six
   of six with `GOMAXPROCS=2` at both. The bug predates 0028; the CI runners' scheduling exposed it. The local
   pre-push gate missed it because no leg runs with one CPU.
3. Decision, owner ruling 2026-12-23, verbatim: "Fix it as 0028 P5, plus a 1-CPU leg (Recommended)". The option
   read: "Amend 0028 with a debug-and-fix phase: trace the lost update with the GOMAXPROCS=1 reproduction, fix the
   cause, pin it with a test (red first), and add a GOMAXPROCS=1 consumer leg (about 15 s) to the local preflight.
   Main stays red until it lands." MADR rows K23 to K25 record it (MADR Amendments, 2026-12-23).
4. Plan changes: Phase 5 is added (the fix, its test and the leaf); ~~Phase 5~~ the release phase becomes Phase 6,
   and its candidate C becomes the Phase 5 commit. Scope gains the Phase 5 files listed under Scope.
   `tools/cicd-profile.json` moves from Out to Phase 5 for the K25 leaf only. The Prerequisites, Gates, Row-to-test
   map, Verification and Completion Criteria sections carry the renumbering and the rows.
5. The deviation entry of 2026-12-23 above left `TestSubscribeReadUpdate`'s flake open (its item 7). It is the same
   loss, and Phase 5 closes it.

### Phase P5, pass 1 (2026-12-23)

Approval: the owner's ruling of 2026-12-23, quoted in the deviation above, is Phase 5's word. Start: `79902c5`, clean
tree. Stop rule of the phase, quoted: "an unexpected state, or one step failing twice, stops the phase with its
evidence."

Status: built; every exit criterion met; nothing staged, nothing committed.

1. Step 1, re-ground and reproduce. The cited lines hold at `79902c5`: `acknowledge` is `mcp/subscriptions.go:261-292`
   (registration `:276-279`, the send `:280`, ready `:284-287`) and the sending middleware is `:217-259`; go-sdk
   v1.8.0's `subscriptionsListen` registers the subscription and then sends the acknowledgement through the sending
   middleware (`mcp/server.go:1286-1312`), its client `Subscribe` sends `subscriptions/listen` and returns without
   waiting (`mcp/transport.go:283-290`), and `notifySubscribedSessions` (`mcp/server.go:810-824`) logs a send error
   and goes on. `GOMAXPROCS=1 go test -count=5 -run '^TestSubscribeReadUpdate$' ./mcp`: exit 1, four of five runs
   "FAIL resource update never delivered" (`subscribe_test.go:107`).
2. Step 2, the trace, on a scratch clone. A log line on each drop branch of the sending middleware printed, with
   `GOMAXPROCS=1`, "drop notifications/resources/updated ready false ending false finished false" in each failing
   run, and none with `GOMAXPROCS=4`. The update is dropped by this library's own middleware, at `:250-255`, because
   the listen is registered and its acknowledgement already delivered but not yet marked ready. go-sdk is not the
   cause; no stop.
3. Step 3, K24 red. `mcp/subscription_ack_window_test.go` added to a scratch clone of `79902c5`; with
   `GOMAXPROCS=1` and with the default, `-count=1`, exit 1 each time, both lines: "FAIL update finished while the
   acknowledgement was still being sent, so it was dropped: <nil>" (`:105`) and "FAIL update sent after the client
   held the acknowledgement was never delivered" (`:117`).
4. Step 4, the fix in `acknowledge`: the listen's gate is locked (with the caller's cancellation removed, since no one
   else can hold a gate of an unregistered listen) before the duplicate check and the registration, and is unlocked
   on the duplicate and send-error paths and after `op.ready = true`, before the `SubscriptionReady` callback. The new
   test and `TestSubscribeReadUpdate`, `-count=20`, exit 0 with the default `GOMAXPROCS` and with `GOMAXPROCS=1`;
   `GOMAXPROCS=1 go test -count=4 -run '^TestPublicConsumer$' ./internal/contracttest` exit 0 on the prototype.
   `tools/test-inventory.json` lists the new test.
5. Step 5, PL29, on a scratch copy of the fixed tree: `acknowledge` locks a private `transporthandle.Gate` in place of
   the listen's. K24's test exit 1 with both `FAIL` lines of item 3. Caught. A first plant, the listen's gate released
   before `op.ready = true`, was not caught (exit 0): the bubble's goroutine that sends the acknowledgement sets ready
   before the waiting update runs, so that narrower window is scheduling-dependent and K24 does not claim it. The
   records name the plant that restores the bug.
6. Step 6, K25. `gate_common.single_cpu_consumer` and the `single-cpu` leaf (context `every-role`, scope
   `repository`, owner the function), `preflight`'s `requires`, the `native.single-cpu` obligation, and
   `cicd_cell.run_cells` running the leaf once per role after the race lane. `run` accepts `GOMAXPROCS` as an
   override. `TestSingleCPUConsumerLeg` (four tests: one passing row per required role, with each role's row removed
   in turn and a failed row as controls; the command's `GOMAXPROCS=1`, `-run`, package and bounds; failed, not-run
   and non-zero-exit consumer streams as controls; the CPU count reaching a child and any other override refused):
   OK, with `TestLC03`, `TestLC08` and `TestLC10` (19 tests, exit 0).
   * The leaf red and green: its function on a scratch clone of `79902c5` with only `scripts/gate_common.py` copied
     in, exit 1, "FAIL single-cpu: …/TestPublicConsumer: unexpected fail", "missing required passing test", and the
     retained detail "runtime_test.go:211: FAIL resource update not delivered"; on a scratch copy of the fixed tree,
     exit 0, "pass single-cpu: TestPublicConsumer passed with GOMAXPROCS=1".
   * PL30, scratch copy: `single-cpu` removed from `preflight`'s `requires`; the selftest exit 1 ("Items in the second
     set but not the first: ('darwin-session', '1.27.5', '*', '0', False)"). Caught.
   * PL31, scratch copy: the leaf's `env_updates={"GOMAXPROCS": "1"}` removed; the selftest exit 1 ("None !=
     {'GOMAXPROCS': '1'} : FAIL the leaf must run with GOMAXPROCS=1"). Caught.
   * Not run: `make preflight` itself, which qualifies a committed HEAD; it runs the leaf in each of its three legs in
     Phase 6.
7. Step 7: `CHANGELOG.md` `[0.2.1]` gains `### Fixed` with one item for K23. Read back in full.
8. Step 8, gates, one heavy job per host at a time, each step's exit status captured by a script that runs the
   steps in order and reports every failure (`ci_steps.py` in the phase's scratch directory):
   * This macOS machine, through `run-heavy`: `make setup-network` 0; `ci_summary.py native` with `CGO_ENABLED=0
     GOTOOLCHAIN=local` 0 ("pass native: darwin/arm64 go1.27.5 CGO_ENABLED=0"); `make pre-add-check` 0; `make
     coverage-check` 0; `make race` 0; `GOMAXPROCS=2 go test -race -count=50 -run
     '^TestResourceUpdateDuringAcknowledgement$' ./mcp` 0; `make gate-selftest` 0; `make cicd-inspect` 0; `make
     inventory-check` 0; `go mod tidy -diff` 0 in `.` and in `cmd/mcpgen` (`GOWORK=off GOPROXY=off`); `git diff
     --exit-code 9b1ba22 -- go.mod go.sum cmd/mcpgen/go.mod cmd/mcpgen/go.sum` 0.
   * The Linux machine, through `run-on-host --host`: `make setup-network` 0; `ci_summary.py native` 0
     ("linux/amd64"); `make pre-add-check` 0; `make coverage-check` 0; `make race` 0; `make conformance` 0; the
     `-race -count=50` run of the new test 0.
   * The Windows laptop, native, through `run-on-host --host`: `make setup-network` 0; `ci_summary.py native` 0
     ("windows/amd64"); `make pre-add-check` 0; `make coverage-check` 0; `make race` 0.
   * `GOMAXPROCS=1 go test -count=20 ./internal/contracttest`: see the deviation below. With `-timeout=3600s`, the
     Linux machine exit 0 (`ok … 1233.305s`; its first attempt ran nothing, exit 75, ssh dropped after the copy);
     this macOS machine exit 0 (`ok … 1192.901s`). No `--- FAIL` line in either log.
9. `make check-records` 0 and `make markdownlint` 0 (67 files), run with this entry in its final form. The diff of
   every changed path was scanned for host aliases, the local account name and absolute local paths: 0 hits.
10. Not done: nothing staged, nothing committed. The staging list is `staging-list.txt` in the phase's scratch
    directory. Phase 6 (the release) waits for the owner's word; its `make preflight` is the first run of the
    `single-cpu` leaf inside a real preflight.

### Deviation 2026-12-23: the one-CPU `-count=20` gate needs a binary timeout above go test's default

1. Found: `GOMAXPROCS=1 go test -count=20 ./internal/contracttest`, as step 8 writes it, exited 1 on this macOS
   machine and on the Linux machine with "panic: test timed out after 10m0s" (`FAIL … 600.4s`, `600.0s`), the test
   binary's default ten-minute limit. The package holds 65 top-level tests, and with one CPU twenty passes of it take
   about 20 minutes. No test failed before the limit: neither log holds a `--- FAIL` line.
2. Decision: the gate's command gains `-timeout=3600s`, as `go test`'s own bound for one binary run; nothing in a test
   changes and no wait is added inside a test. Re-run once per host. The builder made this change before asking; the
   owner then ruled on it, 2026-12-23, verbatim: "Accept -timeout=3600s (Recommended)".

### Deviation 2026-12-23: three code-review findings on Phase 5 pass 1, fixed before the commit

1. Found by the code review of pass 1 (verdict COMMIT):
   * (a) `acknowledge` released the listen's gate by hand (`mcp/subscriptions.go:279-303` in pass 1). If go-sdk's send
     panics inside `acknowledge` (`next`, `:292`), `liveReceiving` recovers it (`mcp/dispatch.go:105`) but the gate
     stays held, and an update waiting on it is stuck until go-sdk's ten-second send limit.
   * (b) `TestResourceUpdateDuringAcknowledgement` pins that an update sent in the gap waits for the acknowledgement
     and is then delivered. It does not pin that the gate is held until `op.ready` is set; the narrower plant of item 5
     of pass 1 showed that ordering is unpinned, yet K23 claimed it.
   * (c) The CHANGELOG and K23 said the update was dropped "every time" with one CPU; the record shows four of five
     runs of `TestSubscribeReadUpdate`.
2. Decision, owner ruling 2026-12-23, verbatim: "Fix all three in this commit (Recommended)". (a) The release is
   deferred and runs exactly once on every path, still before `SubscriptionReady`, with a panic-path test, red first,
   and a plant (PL32) that removes the defer. (b) K23 claims only what the tests pin. (c) "almost every time".
   Scope gains `mcp/subscription_ack_panic_test.go`. MADR K23 is reworded in place (the row is part of this
   uncommitted amendment), and its Check and Plant columns gain the new test and PL32.
3. Done: see Phase P5, pass 2.

### Phase P5, pass 2 (2026-12-23)

A short follow-up on pass 1 for the three review findings above; nothing else changed. Status: built; nothing staged,
nothing committed.

1. (a) `mcp.TestAcknowledgePanicReleasesGate` (package `mcp`, in a synctest bubble) calls `acknowledge` with a send
   that starts an update waiting on the listen's gate and then panics; it recovers the panic as `liveReceiving` does.
   Red on pass 1's code, `-count=1`, exit 1: "FAIL the listen's gate stayed held after a panicking send; the waiting
   update is stuck" (`:59`). The fix: one `release` closure, guarded so it unlocks once, deferred right after the
   lock and called directly after `op.ready = true`, before `SubscriptionReady`. Green: the new test,
   `TestResourceUpdateDuringAcknowledgement` and `TestSubscribeReadUpdate`, `-count=20`, exit 0. PL32 (scratch
   copy, the `defer release()` line removed): exit 1 with the same `FAIL` line. Caught. The test is in
   `tools/test-inventory.json`.
2. (b) MADR K23 now claims only what the tests pin: an update in the gap waits for the acknowledgement and is then
   delivered, and a panicking send leaves the gate free. It says that the gate still being held when `op.ready` is set
   is not pinned (pass 1, item 5's narrower plant).
3. (c) K23 and the `CHANGELOG.md` `### Fixed` item say "almost every time"; K23 gives the counts.
4. Re-runs, one heavy job per host at a time (`pass2_steps.py` in the phase's scratch directory). Each `-count=20`
   run carries `-timeout=3600s`, as ruled above. With one CPU the `mcp` package's twenty passes took 696 s here and
   1,478 s on Linux, past go test's ten-minute default.
   * This macOS machine, through `run-heavy`: `GOMAXPROCS=1 go test -count=20 ./mcp/...` 0 (`ok …/mcp 696.359s`);
     the same with the default `GOMAXPROCS` 0 (`419.038s`); `GOMAXPROCS=2 go test -race -count=50 -run
     '^(TestResourceUpdateDuringAcknowledgement|TestAcknowledgePanicReleasesGate)$' ./mcp` 0; `make pre-add-check` 0.
   * The Linux machine, through `run-on-host --host`: the two `-count=20` runs 0 (`1478.466s`, `933.445s`); the
     `-race -count=50` run 0.
   * `make check-records` 0 and `make markdownlint` 0, with this entry in its final form.

### Phase P6, preparation (2026-12-24)

Preparation only: no tag, no push, no `make preflight`, no `make vuln-evidence` was run by this entry. The tag is on
C, the Phase 5 commit `54881b5`, which is already on `origin/main`; no release commit is needed.

1. Version. `v0.2.1` is a patch (K2): `go doc -all` of the three public packages and the root, taken from clean
   archives of `v0.2.0` and `54881b5` with `GOWORK=off GOPROXY=off`, is byte-identical (4 packages, every exit 0).
   The repository has no `make api-check` or apidiff goal; this is the Phase 4 step 3 method. It is free: `git tag -l
   'v0.2*'` lists only `v0.2.0`, and `git ls-remote --tags origin` lists `v0.1.0`, `fleet/v0.1.0` and `v0.2.0`
   (tag object `b9aa0de`, peeled `bc047aa`).
2. Date rule. `v0.2.0` was released with `## [0.2.0] - 2026-12-21`, equal to `git log -1 --format=%cs` of its
   peeled commit (the committer's local date, 2026-12-21 13:13 in UTC-6). `CHANGELOG.md` at C already reads
   `## [0.2.1] - 2026-12-23` and C's committer date is 2026-12-23 23:24 in UTC-6, so Phase 6 step 3's equality holds
   with no CHANGELOG edit. The tag-triggered job: the `verify` workflow runs on `main` pushes and pull requests only
   (`on.push.branches: [main]`), so a tag push starts no job; the only gate on the tag is step 5's green `verify` run of
   C (run 51613750446, every job green, including race on darwin/arm64) and the owner-side `make verify-receipt`.
   There is no release-notes extraction command in the repository.
3. Still to run, in this order, by the owner and the coordinator: steps 1 and 2 (`make preflight`, three legs;
   `make vuln-evidence`), step 3's tag and receipt, steps 4 to 8. The PLAN becomes `complete` when step 6 shows the
   peeled tag at C; this entry is amended with those outputs then.
4. Gates with this entry in its final form: `make check-records`, `make markdownlint` and `make docs-check`, see the
   handoff for the exits.

### Phase P6, the tag (2026-12-24)

* `make preflight` on a clean clone at `54881b5`: exit 0, all three roles (darwin-session, linux-standalone,
  windows-native), the `single-cpu` leaf passing in each; `make vuln-evidence` exit 0.
* Tag `v0.2.1` (annotated, "go-mcp-lib v0.2.1") on `54881b5`; `verify-receipt` with the `main` and tag lines:
  `accept refs/heads/main 54881b5…`, `accept refs/tags/v0.2.1 54881b5…`, "all outgoing tips qualified", exit 0.
* CI `verify` run on `54881b5`: success on every job, macOS included (the owner's rule: no tag on a push whose
  macOS jobs did not run and pass). The pre-push disclosure guard exited 0; the tag was pushed.
* Post-tag: `git ls-remote` shows the tag peeled to `54881b5`; through the module proxy, `go list -m @v0.2.1` and
  `@latest` both name v0.2.1, and `-retracted` shows no Retracted field.

This PLAN is implemented.
