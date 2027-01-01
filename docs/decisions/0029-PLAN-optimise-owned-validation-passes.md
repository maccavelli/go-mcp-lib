---
status: accepted
date: 2026-12-27
associated-madr: "0029-MADR-fix-stream-large-frame-throughput-and-bounded-session-close.md"
---

# Implement: elide implied owned validation passes (part 4)

Associated MADR: [0029-MADR-fix-stream-large-frame-throughput-and-bounded-session-close.md](0029-MADR-fix-stream-large-frame-throughput-and-bounded-session-close.md)

**Amended 2026-12-27 (record pass 5, owner ruling: the go-sdk `v1.9.1` bump, record
`0032-MADR-move-the-go-sdk-pin-to-1-9-1.md`, ships first and alone as `v0.3.0`; MADR R45).** This PLAN's release is
~~`v0.2.3`~~ ~~`v0.3.2`~~ `v0.3.1` and it begins after the first PLAN's ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0`; every release mention in the steps,
tables, Rollout, Rollback and Completion Criteria below is struck and followed by the new number, and the Execution
Record keeps its original words. "No exported declaration changes" is measured against ~~`v0.3.1`~~ `v0.3.0`. Nothing else in this
PLAN changes: the delta review's rulings (R50, R55) belong to the first PLAN.

**Ruling 2026-12-27 (owner, verbatim: "include completing P 3-5, then ship it v0.3.0"; MADR R45).** The first PLAN's
release is `v0.3.0`, which carries its Phases 3–5 with the go-sdk bump. This PLAN's release is `v0.3.1`, after
`v0.3.0`; 0030 and 0031 stay ~~`v0.4.0`~~ `v0.5.0`.

**Release note 2026-12-31 (owner ruling recorded as row WC30 of
[0037-MADR-add-a-json-rpc-error-code-accessor.md](0037-MADR-add-a-json-rpc-error-code-accessor.md): "v0.4.0 per
precedent (Recommended)").** `v0.4.0` is the release of the JSON-RPC error code accessor;
`0030-MADR-define-a-canonical-server-identity-and-peer-endpoint-schema.md` and
`0031-MADR-call-peer-server-tools-directly-through-go-mcp-lib.md` move from `v0.4.0` to `v0.5.0`. This PLAN keeps
`v0.3.1`.

## Goal

Implement part 4 of Option F, chosen by the owner's R21 ruling (2026-12-26, verbatim: "options 2 and 3, in this madr,
with a new plan"), as decided in MADR rows R32–R46:

1. Make `codec.Unmarshal` into a nil `*any` build its value in the raw scan's single token pass (R37).
2. Have the emitter (`cmd/mcpgen/internal/emit`) generate an options-scoped no-validation decode for nested owned
   types and unions under a validated ancestor (R33, R34, R39), union constructors that keep the branch's validated
   bytes (R35), and a `marshalUnion` that validates only a zero value (R36); regenerate `protocol/`.
3. Meet R32's target: payload validations per 20 MiB image round trip 10 -> 5, and `BenchmarkOwnedResultPipeline/20MiB`
   at least 30% faster under `-race` on this macOS machine, with identical results and errors (R40).
4. Release ~~`v0.2.3`~~ ~~`v0.3.2`~~ `v0.3.1` as a patch with no exported API change (R44, R45).

Every decided row maps to a named test or check and a plant in the Row-to-test map. R41 and R42 are out of scope.

## PLAN ordering

This PLAN runs after
[0029-PLAN-fix-stream-large-frame-throughput-and-bounded-session-close.md](0029-PLAN-fix-stream-large-frame-throughput-and-bounded-session-close.md)
has published ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0` (its Phase 5), and ships separately as ~~`v0.2.3`~~ ~~`v0.3.2`~~ `v0.3.1` (MADR R45). That PLAN changes issue #2's
outcome and owns its closing; this one changes only the owned passes' cost. Its R23 pass boundaries must stay (R43),
so this PLAN's equivalence, cancellation and benchmark baselines are taken with them in place. Two releases keep the
regenerated codecs a rollback unit of their own.

## Scope

In, by phase:

* Phase 1 (baseline, golden corpus, benchmarks): `codec/exactany_bench_test.go`, `protocol/owned_bench_test.go`,
  `mcp/owned_pipeline_bench_test.go` (package `mcp`, so it can call `ownedToolResult`, `finalResultCheck` and
  `convertClientResult`), `protocol/owned_equivalence_test.go` and its golden corpus under
  `protocol/testdata/owned-equivalence/` (captured at the pre-change code), all new.
* Phase 2 (R37): `codec/v2.go`, `codec/codec.go`, a new internal package holding the exact-`any` hook and the one-pass
  builder (for example `internal/exactjson/`), `codec/exactany_test.go` with `FuzzExactAnyFused` and its seed corpus
  under `codec/testdata/fuzz/`, `tools/test-inventory.json`.
* Phase 3 (R33–R36, R39): `cmd/mcpgen/internal/emit/compiler.go`, `cmd/mcpgen/internal/emit/support.go.txt`,
  `cmd/mcpgen/internal/emit/emit.go` if the support template's imports change, the emitter's tests (new
  `TestEmitElisionGuard` fixtures), the regenerated `protocol/codecs.go` and `protocol/owned.go` (never edited by
  hand), new tests in `protocol/` (`owned_elision_test.go` with `FuzzOwnedDecodeElision`), the two reviewed keys in
  `mcp/message_bound_test.go:290-291` (MADR R33), `tools/test-inventory.json`.
* Phase 4: `CHANGELOG.md` (~~`[0.2.3]`~~ `[0.3.2]`).
* Phase 5: records only.
* Every phase: this PLAN's status and Execution Record, and its row in `docs/README.md`.

Out: any exported declaration (R44); `go.mod` and `go.sum` of both modules; `Field[T]`'s nested decode (R41);
`legacyResult` byte reuse (R42); restructuring `sdkbridge` (R20, P4-d); a content-keyed validation cache (P4-c);
go-sdk; transports; `outputValidation`, `checkCompiled`, `finalResultCheck` and R23's boundaries (R38, R43);
downstream `go.mod` bumps.

## Grounding Reference

Re-verify every line at HEAD in Phase 0. The cites below are at `e069dea4c575f2be53cbf086d571478aa2193631`, before the
first PLAN's changes; that PLAN touches `mcp/tools.go`, `mcp/middleware.go`, `mcp/dispatch.go` and
`mcp/subscriptions.go`, so their lines will have moved. Drift that keeps the meaning is recorded with new line
numbers; drift that contradicts a cited fact is a deviation and stops.

* `protocol/codecs.go:53-68` (`Field[T].UnmarshalJSONFrom`, fresh `codec.Unmarshal`), `:127-137` (`schemaState`, "never
  application response data"), `:170-172` (`memoAfterGenerationRead`, the nil-outside-tests hook precedent),
  `:223-236` (`bindingMemo.validate`: `codec.Unmarshal` into `any` `:227-230`, `adapter.Validate` `:235`), `:238-246`
  (`validateBinding`), `:248-257` (`marshalOwned`), `:259-273` (`unmarshalOwned`: validate `:264`, second
  `codec.Unmarshal` `:268`), `:275-280` (`marshalUnion`), `:282-292` (`unmarshalUnion`, the only assignment of a
  union's `value`), `:294-327` (`decodeVariant`: validate `:296`, kind check `:299-324`, `codec.Unmarshal` `:325`).
* `protocol/owned.go:172-192` (`CallToolResult`, `Content []ContentBlock` `:175`), `:825-838` (`ContentBlock`),
  `:856-870` (`ContentBlockFromImageContent`, `AsImageContent`), `:1727-1747` (`ImageContent`).
* `protocol/schema.json`: `ContentBlock` is `anyOf` five plain `$ref`s; no `$dynamicRef`, `$dynamicAnchor`,
  `unevaluatedProperties` or `unevaluatedItems`.
* `cmd/mcpgen/internal/emit/compiler.go:32` (support names list), `:149` (a union from a type list, `anyOf` or
  `oneOf`), `:262-289` (owned struct codecs), `:306-349` (`declareUnion`: union codecs `:309-310`, branches from
  `anyOf`, else `oneOf`, `:311-313`, constructors `:340-345`, accessors `:346`); `emit.go:60` (embedded
  `support.go.txt`).
* `codec/v2.go:14-28` (`Marshal`), `:30-41` (`exactAny`), `:45-50` (`Unmarshal`); `codec/codec.go:28-36` (`Error`, text
  with offset), `:50-53` (`ValidateRaw`), `:65-115` (`scanRaw`).
* `mcp/internal/sdkbridge/codec.go:15-28` (`FromSDK`), `:31-44` (`ToSDK`); `mcp/results.go:62-75` (`ImageResult`);
  `mcp/tools.go:341-349` (`ownedToolResult`); `mcp/dispatch.go:73-76` (`finalResultCheck`); `mcp/client.go:509-519`
  (`convertClientResult`), `:526-554` (`legacyResult`); `mcp/operations.go:157-191` (`CallToolWithParams`).
* `mcp/message_bound_test.go:245-303` (`reviewedBounds`; protocol keys `:285-291`).
* Go 1.27.5 `encoding/json/v2/arshal.go:262-279` (`WithUnmarshalers` functions take precedence over methods),
  `:414-447` (`UnmarshalDecode` options last for the call).
* `scripts/bench_medians.py` (medians, `--target NAME:METRIC<=VALUE`; 0028 K3 noise rule).

## Prerequisites

* The MADR is `accepted` after its missing-case record review (met 2026-12-26, record pass 3), and this PLAN is
  approved; the owner says `proceed`, `execute the plan`, or `do phase N` for this PLAN.
* The first PLAN's Phase 5 is complete: ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0` is published and HEAD contains it.
* `main` is protected: the agent stages by path; the owner commits (`git commit --no-edit`), tags (~~`v0.2.3`~~ ~~`v0.3.2`~~ `v0.3.1`) and
  pushes on an explicit per-turn word (a quoted session grant covers commit and push, never a tag or a release push).
* Heavy runs (any `-race`, benchmark sets, fuzz, `make race`, `make preflight`) run one per host through
  `~/.agents/skills/available-dev-hosts/scripts/run-on-host` or `run-heavy`. Nothing runs on WSL (MADR R27, R46).

## Implementation Steps

Every checking command writes full output to `<scratch>` and captures `$?` before any filter. Every plant runs on a
scratch clone or scratch copy, never in the working tree, and must be observed failing with a `FAIL` line, a race
report or a non-zero exit; the Execution Record quotes the failure. Every new test prints one `FAIL` line per failing
case and goes on to the next. Every new top-level test is added to `tools/test-inventory.json` in its phase. No test
asserts elapsed time; benchmarks measure, tests count.

### Gates (every code phase)

Each exits 0, one heavy job at a time per host:

* H1 `make pre-add-check`; H2 `make coverage-check`; H3 `make race`; H4 `make conformance`; H5 `make generate-check`;
  H6 `make inventory-check`; H7 `make gate-selftest` and `make cicd-inspect`; H8 `make check-records` and
  `make markdownlint`; H9 `go mod tidy -diff` in `.` and `cmd/mcpgen` (`GOWORK=off`, `GOPROXY=off`) and
  ~~`git diff --exit-code v0.2.2 -- go.mod go.sum cmd/mcpgen/go.mod cmd/mcpgen/go.sum`~~ ~~`git diff --exit-code v0.3.1 -- go.mod go.sum cmd/mcpgen/go.mod cmd/mcpgen/go.sum`~~ `git diff --exit-code v0.3.0 -- go.mod go.sum cmd/mcpgen/go.mod cmd/mcpgen/go.sum`.
* H10 (Phase 3) repeat-race for `TestOwnedDecodeElisionConcurrent`:
  `GOMAXPROCS=2 go test -race -count=50 -run '^TestOwnedDecodeElisionConcurrent$' ./protocol`.
* H11 fuzz seeds: plain `go test` runs each fuzz target's committed seeds (in H1); the timed fuzz runs are Phase 5.

| Check | Phase commit (this macOS machine) | Before push (once, at candidate C) |
| :--- | :--- | :--- |
| H1–H9 | `run-heavy`, each phase | inside the three `make preflight` legs (macOS, native Linux, native Windows) |
| H10 | `run-heavy`, Phase 3 | the native Linux host, `run-on-host --host <linux-alias> --race` |
| Fuzz | seeds only (H1) | `-fuzztime=10m` per target on the native Linux host, one at a time |
| Benchmarks | Phase 1 and Phase 4, `run-heavy`, non-race and `-race` | the native Linux host, `-race` before/after, recorded |

### Phase 0: re-ground (read-only plus scratch clones)

1. Confirm HEAD contains ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0` and that ~~`git diff --name-only v0.2.2 HEAD`~~ ~~`git diff --name-only v0.3.1 HEAD`~~ `git diff --name-only v0.3.0 HEAD` names only files under `docs/`.
2. Re-verify every cite in Grounding Reference; record drift.
3. Probe, in a scratch module, the two `encoding/json/v2` facts part 4 rests on: a `WithUnmarshalers` function for `T`
   replaces `T`'s `UnmarshalJSONFrom`, and it is applied to a `T` nested two levels inside the value passed to
   `json.Unmarshal`. If either fails, stop: R33's mechanism needs a new decision.
4. List from the emitter's model every generated owned struct, union (by source: `anyOf`, `oneOf`, type list),
   union branch (plain `$ref`, inline, primitive, union-typed) and constructor, with each union node's sibling
   keywords; confirm the schema has none of R34's excluded shapes and that every union R35 and R36 touch is a plain
   `anyOf` with annotation-only siblings (record pass 3 counted 24 `anyOf` keywords, four with a `description`
   sibling, and no `oneOf` keyword in `protocol/schema.json`); record the counts and the exact `mcpgen generate`
   command that reproduces `protocol/` byte for byte at HEAD.
5. Confirm by search that a union's `value` is assigned only in `unmarshalUnion` (`codecs.go:282-292`) and that no
   generated or hand-written accessor returns it.
6. In a scratch clone at HEAD, count the payload validations of one 20 MiB image round trip with a temporary counter
   in `validateBinding` (body size >= 20 MiB): expect ten, by operation: `ContentBlockFromImageContent` 2, `ToSDK` of
   the result 2, each `FromSDK` of the result 2 (server's `finalResultCheck`, client's `convertClientResult`),
   `AsImageContent` 2. Any other count is a deviation: R32's target is stated against ten.
7. Carry evidence E4 forward; re-profile only if the owned passes changed since `e069dea4` other than by R23's checks.

Exit criterion: no blocker; cites re-grounded; the probe and the count match the MADR; working tree clean.

### Phase 1: golden corpus, validation count, and baseline benchmarks (MADR R32, R40)

1. `protocol/owned_equivalence_test.go`: `TestOwnedCodecEquivalence` replays a corpus through each owned operation
   (decode of `CallToolResult` and of each `ContentBlock` branch type, encode of the same, every `<Union>From<X>`
   constructor, every `As<X>` accessor, `marshalUnion` of a zero value) and compares, per case, the re-encoded value
   or the exact error text, plus `errors.Is` / `errors.As` against `*codec.Error` and the validation error type,
   with `protocol/testdata/owned-equivalence/golden.json`. The corpus covers: each content branch valid; invalid at
   the root (missing `resultType`, `content` not an array); invalid inside a block (image without `mimeType`, wrong
   `type` const, `data` not a string); invalid in a nested union (an embedded resource's contents); a `null` block; raw
   policy rejects at each depth (duplicate and escaped-equivalent names, depth at and past the limit, a 257-byte
   number, exponent 1025, invalid UTF-8, a trailing value); an accessor on a matching and a mismatching branch; every
   fixture `make conformance` decodes. A `-update` flag writes the golden file; it is generated once, here, at the
   pre-change code, and committed in this phase.
2. Benchmarks, each with `b.ReportAllocs()`, `b.SetBytes`, a warm-up outside the timer, and `b.Fatal` on any error:
   * `codec`: `BenchmarkUnmarshalExactAny/{1MiB,20MiB}` (an object holding one base64 string of that size).
   * `protocol`: `BenchmarkOwnedImageCodec/{1MiB,20MiB}/{from-image,encode,decode,as-image}`.
   * `mcp` (package `mcp`): `BenchmarkOwnedResultPipeline/{1MiB,20MiB}`: `ImageResult` -> `ownedToolResult` ->
     `finalResultCheck` (nil request) -> `convertClientResult[p.CallToolResult]` on the SDK value that
     `encoding/json` round-trips from the server's result (prepared outside the timer) -> `AsImageContent`.
3. Run 10-sample baselines on this macOS machine through `run-heavy`, `GOMAXPROCS=2`, both
   `env GOWORK=off go test -run '^$' -bench 'Benchmark(UnmarshalExactAny|OwnedImageCodec|OwnedResultPipeline)'
   -benchmem -count 10 ./codec ./protocol ./mcp` and the same with `-race`, to `<scratch>/bench-0029b-phase1{,-race}.log`;
   summarise with `python3 -B scripts/bench_medians.py`. Run the `-race` `BenchmarkOwnedResultPipeline` set once on
   the native Linux host through `run-on-host --race`. Record medians, B/op, allocs/op and spread. Also record the
   first PLAN's `BenchmarkStreamLargeImageCall` median at HEAD.
4. Record the Phase 0 validation count (ten) as the baseline of `TestOwnedValidationBudget`, which lands in Phase 3.
5. Plant PO14 (R32): on a scratch copy, make the pipeline benchmark's `ImageResult` input empty; the benchmark must
   exit non-zero through `b.Fatal`.
6. Gates H1, H6, H8, H9. Update the Execution Record and `docs/README.md`; stage by path.

Exit criterion: the golden corpus committed and green at the pre-change code; baseline medians recorded with spread
<= 10% on both modes (a noisier run is repeated, never accepted); PO14 caught; H1, H6, H8, H9 exit 0.

### Phase 2: one-pass exact `any` decode (MADR R37, R40)

1. Move `exactAny` (`codec/v2.go:30-41`) to the new internal package unchanged, and have `codec` import it; `codec`'s
   exported declarations stay byte-identical (`go doc -all ./codec` diff empty).
2. In the internal package, add a builder fed by `scanRaw`'s token loop (`codec/codec.go:65-115`): `scanRaw` gains an
   unexported variant that, given a builder, appends each token to it as it validates; rejections leave through the
   existing error paths, so their offsets and text are unchanged.
3. `codec.Unmarshal(data, value, bounds)`: when `value` is a `*any` holding nil, run the building scan and store the
   result; otherwise keep today's path.
4. `codec/exactany_test.go`: `TestExactAnyFusedEquivalence` compares the fused path with today's path (kept in the
   test file as `referenceUnmarshalAny`: `ValidateRaw`, then `json.Unmarshal` with the original hook) on the R37
   corpus, by `reflect.DeepEqual` on values (including `[]any{}` against `nil`) and exact error text;
   `FuzzExactAnyFused` asserts the same on arbitrary input, seeded from the corpus.
5. Plants (scratch copies, each must fail): PO7 numbers through `strconv.ParseFloat`; PO8 an empty array as a nil
   slice; PO9 the depth check skipped in the building scan; PO13 an error offset off by one.
6. Gates H1–H9. Stage by path.

Exit criterion: no blocker; R37 tested; PO7–PO9 and PO13 caught; `go doc -all ./codec` diff empty; H1–H9 exit 0.

### Phase 3: elision through the emitter, and the validation budget (MADR R32–R36, R38–R40, R43, R44)

1. `support.go.txt`: `unmarshalOwned(decoder, pointer, value)` keeps `validateBinding(pointer, body)` and then calls
   `json.Unmarshal(body, value, json.WithUnmarshalers(json.JoinUnmarshalers(exactAnyHook, ownedTrusted)))` instead of
   `codec.Unmarshal`. `decodeVariant` does the same after its branch validation and kind check when the emitter marked
   the branch as exactly `{"$ref": X}` with target X. `marshalUnion` validates only when `body == nil`. Add the
   nil-outside-tests hook `validateBindingObserved func(pointer string, size int)`, called at the top of
   `validateBinding`, and add its name to the support names list (`compiler.go:32`).
2. `compiler.go`: for each owned struct and union that R34 admits, emit an unexported decode function that reads the
   value (union: `decoder.ReadValue()` and `Clone()`; struct: `json.UnmarshalDecode` into its `plain` type, inheriting
   the call's options) without `validateBinding`, and collect them in the package-level `ownedTrusted` set. For each
   constructor whose branch is exactly `{"$ref": X}` with `marshalOwned` as X's `MarshalJSONTo`, emit
   `body, err := json.Marshal(input)` followed by storing `jsontext.Value(body).Clone()` (R35). Every other shape keeps
   today's emitted code. *Amended in record pass 3 (MADR R34, owner ruling "All recommended (Recommended)", case 5):*
   R35's constructor and step 1's `marshalUnion` that validates only a zero value are emitted only for a union built
   from `anyOf` (`compiler.go:311`, not the `oneOf` fallback at `:313` and not a type list, `:149`) whose node has no
   sibling keyword other than the annotations `description`, `title`, `$comment`, `examples`, `default`, `deprecated`,
   `readOnly` and `writeOnly`; every other union keeps today's constructor and a `marshalUnion` that always validates.
3. Regenerate with the emitter's `generate` subcommand (`cmd/mcpgen/main.go:26`), run from `cmd/mcpgen` with the
   same `--repo ../..` that `make generate-check` passes to `check` (`scripts/make_tasks.py:154-155`); Phase 0 records
   the exact command from the emitter's help. `make generate-check` must pass.
4. `mcp/message_bound_test.go`: remove the keys `protocol/codecs.go unmarshalOwned codec.Unmarshal #1` and
   `protocol/codecs.go decodeVariant codec.Unmarshal #1` (`:290-291`), with a comment naming MADR R33.
5. Tests:
   * `TestOwnedValidationBudget` (R32 T1): through `validateBindingObserved`, the round trip's payload validations are
     five: one each for `ContentBlockFromImageContent`, the result's `ToSDK`, each result `FromSDK`, and
     `AsImageContent`; a leg per operation.
   * `TestOwnedCodecEquivalence` (Phase 1) stays green against the unchanged golden file (R33, R35, R36, R40).
   * `FuzzOwnedDecodeElision` (R33, R40), seeded from the corpus: for any input, (1) if the root binding accepts it,
     each nested binding accepts its sub-body (the implication part 4 relies on); (2) if the root rejects it, the
     decode returns exactly the root's error; (3) an accepted value equals the value `json.Unmarshal` builds with no
     hook set (nested methods validating).
   * `TestEmitElisionGuard` (R34): emitter fixtures with `$dynamicRef`, `$dynamicAnchor`, `unevaluatedProperties`,
     `unevaluatedItems`, an inline branch and a union-typed branch; each affected type is absent from `ownedTrusted`
     and keeps the validating code, read from the emitted AST. Added in record pass 3 (case 5): a `oneOf` of plain
     `$ref`s, an `anyOf` with a sibling `required`, and an `anyOf` with a sibling `not`, each of whose constructors
     keep today's `json.Unmarshal` path and whose `marshalUnion` validates a non-zero value; and an `anyOf` of plain
     `$ref`s with only a `description` sibling, which gets R35's constructor and R36's `marshalUnion`. Each fixture is a
     separate case reporting its own `FAIL` line.
   * `TestUnionConstructorEquivalence` (R35): every generated constructor on a valid and an invalid input; stored
     bytes and errors equal the golden file's.
   * `TestMarshalUnionValidatedOnce` (R36): a non-zero union marshals with no `validateBinding` call; a zero union
     fails with the golden error. `TestUnionValueAssignedOnlyByValidatedPaths` (R36): an AST scan of `protocol/*.go`
     finds assignments to a union's `value` only in `unmarshalUnion`, the trusted union decoders and R35's
     constructors.
   * `TestOwnedRootValidationStillRuns` (R38): an invalid input at each entry point (`FromSDK` of a result, root
     `unmarshalOwned`, root `marshalOwned`, `decodeVariant`, zero `marshalUnion`, `finalResultCheck`) is rejected with
     its golden error.
   * `TestOwnedDecodeElisionConcurrent` (R39): 16 goroutines decode, at random, valid results, results invalid at the
     root and bare invalid `ContentBlock`s; every outcome equals its golden outcome; repeated under H10.
   * R43: the first PLAN's `TestServerPipelineStopsAfterCancel` runs unchanged in H1 and must stay green.
6. Plants (scratch copies, each must fail): PO1 drop the root `validateBinding` in `unmarshalOwned` ->
   `TestOwnedRootValidationStillRuns` and the equivalence corpus; PO2 carry the hook set in a package variable set
   around each decode -> `TestOwnedDecodeElisionConcurrent` under `-race`; PO3 drop R34's guard in the emitter ->
   `TestEmitElisionGuard`; PO4 store the constructor input's bytes without `json.Marshal`'s validation (marshal the
   `plain` type) -> `TestUnionConstructorEquivalence`; PO5 skip validation for a zero union ->
   `TestMarshalUnionValidatedOnce`; PO6 add a generated function that assigns a union's `value` from caller bytes ->
   `TestUnionValueAssignedOnlyByValidatedPaths`; PO10 make `finalResultCheck` return `nil` without `FromSDK` ->
   `TestOwnedRootValidationStillRuns`; PO11 restore validation in `marshalUnion` for non-zero values ->
   `TestOwnedValidationBudget` (six, not five); PO12 hand-edit `protocol/codecs.go` -> `make generate-check`; PO15
   (record pass 3) let the guard admit a `oneOf` union for R35 and R36 -> the `oneOf` fixture of
   `TestEmitElisionGuard` fails; PO16 (record pass 3) ignore sibling assertion keywords in the guard -> the
   `required` and `not` fixtures fail.
7. Gates H1–H10. Stage by path.

Exit criterion: no blocker; R32 (T1), R33–R36, R38–R40 and R43 tested; PO1–PO6, PO10–PO12, PO15 and PO16 caught;
H1–H10 exit 0.

### Phase 4: target, API check, and `CHANGELOG.md` (MADR R32, R44, R45)

1. Re-run Phase 1 step 3's two benchmark sets on this macOS machine (`run-heavy`) to
   `<scratch>/bench-0029b-phase4{,-race}.log` and the Linux `-race` set; compare with
   `python3 -B scripts/bench_medians.py <phase1 log> <phase4 log>` and, for T2, `--target
   'BenchmarkOwnedResultPipeline/20MiB:ns/op<=<0.70 x the Phase 1 -race median>'`. T3: the non-race median is not above
   the Phase 1 median beyond the noise rule. Record every median, B/op and allocs/op, and the end-to-end
   `BenchmarkStreamLargeImageCall` before/after. A missed target stops the PLAN as a deviation.
2. API: `go doc -all` of every exported package outside `internal/` and `cmd/`, in scratch clones of ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0` and HEAD;
   `git diff --no-index` empty. Plant PO12b: one exported helper added in a scratch copy makes the diff report it.
3. `CHANGELOG.md`: ~~`## [0.2.3] - <date>`~~ `## [0.3.2] - <date>` (the expected commit date, subject to 0024 V41), linking the MADR and this
   PLAN, stating that no exported declaration of ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0` changes and no result or error changes, and listing under
   `### Performance`: payload validations per owned round trip halved (ten to five for an image result), the one-pass
   exact `any` decode, and the measured T2/T3 medians.
4. Draft release notes to ~~`<scratch>/v0.2.3-notes.txt`~~ ~~`<scratch>/v0.3.2-notes.txt`~~ `<scratch>/v0.3.1-notes.txt` (uncommitted) for the owner.
5. Gates H1–H9; ~~`git diff --name-only v0.2.2`~~ ~~`git diff --name-only v0.3.1`~~ `git diff --name-only v0.3.0` names only Scope files and records. Stage by path (candidate C).

Exit criterion: T2 and T3 met and recorded; PO12b caught; `go doc -all` diff empty; `CHANGELOG.md` read back in full;
H1–H9 exit 0.

### Phase 5: preflight, Linux repeat-race and fuzz, ~~`v0.2.3`~~ ~~`v0.3.2`~~ `v0.3.1` (MADR R45, R46)

1. At C, `make preflight` unwrapped from this macOS machine (macOS, native Linux, native Windows, with the
   `single-cpu` leaf), exit 0.
2. H10 on the native Linux host (`run-on-host --race`); then `go test -run '^$' -fuzz '^FuzzExactAnyFused$'
   -fuzztime=10m ./codec` and `go test -run '^$' -fuzz '^FuzzOwnedDecodeElision$' -fuzztime=10m ./protocol` on the
   native Linux host through `run-on-host`, one after the other; a crasher is a blocker, added to the seeds with its
   fix under an amended PLAN.
3. `make vuln-evidence`, exit 0.
4. Confirm HEAD equals C and the ~~`[0.2.3]`~~ `[0.3.2]` date equals `git show -s --format=%cs C`. On the owner's per-turn word, tag
   ~~`git tag -a v0.2.3 C`~~ ~~`git tag -a v0.3.2 C`~~ `git tag -a v0.3.1 C`; feed the `main` and ~~`v0.2.3`~~ ~~`v0.3.2`~~ `v0.3.1` ref lines in one file to `make verify-receipt` (exit 0, two
   `accept` lines); run the global pre-push disclosure guard over the outgoing commits.
5. On the owner's per-turn word push `main`; wait for a green `verify` run on C with its macOS jobs run and passed; on
   the owner's per-turn word push ~~`v0.2.3`~~ ~~`v0.3.2`~~ `v0.3.1`.
6. Verify the tag peels to C on origin and that ~~`go list -m github.com/maccavelli/go-mcp-lib@v0.2.3`~~ ~~`go list -m github.com/maccavelli/go-mcp-lib@v0.3.2`~~ `go list -m github.com/maccavelli/go-mcp-lib@v0.3.1` resolves on
   `proxy.golang.org` with no `Retracted` field and `@latest` naming ~~`v0.2.3`~~ ~~`v0.3.2`~~ `v0.3.1`.
7. Issue #2 was closed by the first PLAN. On the owner's word, add one comment to it with the T1/T2/T3 results and
   ~~`v0.2.3`~~ ~~`v0.3.2`~~ `v0.3.1`.
8. Record downstream notes in the Execution Record: `mcp-server-duckduckgo` and the `mcp-server-magictools` fleet module
   may adopt ~~`v0.2.3`~~ ~~`v0.3.2`~~ `v0.3.1` in their own changes after ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0`; it changes no behaviour, result or error, so it needs no
   code change there.
9. Mark this PLAN `implemented`, update `docs/README.md`, stage for the owner's commit.

Exit criterion: three-leg preflight certified; H10 Linux and both fuzz runs clean; `verify` green on C; ~~`v0.2.3`~~ ~~`v0.3.2`~~ `v0.3.1`
resolved on the proxy.

### Row-to-test map

| Row | Named test or check | Plant | Phase |
| :--- | :--- | :--- | :--- |
| R21 (c) | Every Phase 1–4 test and check of this PLAN | every plant of this PLAN | 1–4 |
| R32 | `TestOwnedValidationBudget` (T1); `bench_medians.py --target` on `BenchmarkOwnedResultPipeline/20MiB` `-race` (T2); non-race medians (T3) | PO11; PO14 | 0, 1, 3, 4 |
| R33 | `TestOwnedCodecEquivalence`; `FuzzOwnedDecodeElision`; `TestMessageBoundSites` with the two keys removed | PO1 | 1, 3, 5 |
| R34 | `TestEmitElisionGuard` (with the `oneOf`, sibling-assertion and `description`-only fixtures); `make generate-check` | PO3; PO12; PO15; PO16 | 0, 3 |
| R35 | `TestUnionConstructorEquivalence`; `TestEmitElisionGuard` (plain `anyOf` only) | PO4; PO15; PO16 | 3 |
| R36 | `TestMarshalUnionValidatedOnce`; `TestUnionValueAssignedOnlyByValidatedPaths`; `TestEmitElisionGuard` (plain `anyOf` only) | PO5; PO6; PO15; PO16 | 3 |
| R37 | `TestExactAnyFusedEquivalence`; `FuzzExactAnyFused` | PO7; PO8; PO9 | 2, 5 |
| R38 | `TestOwnedRootValidationStillRuns`; existing `TestMessageBoundSites`, `TestMessageBoundsKeepDefaults`, `protocol/validation_errors_golden_test.go`, `make conformance` | PO1; PO10 | 3 |
| R39 | `TestOwnedDecodeElisionConcurrent` + H10 | PO2 | 3, 5 |
| R40 | Error legs of `TestOwnedCodecEquivalence`, `TestUnionConstructorEquivalence`, `TestExactAnyFusedEquivalence`; both fuzz targets | PO13 | 1–3, 5 |
| R41 | Out of scope | none | none |
| R42 | Out of scope | none | none |
| R43 | First PLAN's `TestServerPipelineStopsAfterCancel`, unchanged, in H1 | that PLAN's PL19 | 3 |
| R44 | `go doc -all` diff against ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0`; `make generate-check`; `TestOwnedPublicAPI` | PO12; PO12b | 2–4 |
| R45 | Phase 5 release checks | — (release vehicle) | 5 |
| R46 | Gate table: `make preflight` legs, H10 and fuzz on the Linux host, benchmark hosts | — (platform coverage) | 1, 4, 5 |

## Verification

* Phase 0: cites re-grounded; the `encoding/json/v2` probe and the ten-validation count match the MADR.
* Phase 1: golden corpus committed and green before any change; baseline medians recorded; PO14 caught.
* Phase 2: fused decode equivalent on the corpus and its fuzz seeds; PO7–PO9, PO13 caught; H1–H9 green.
* Phase 3: five validations per round trip; equivalence, guard (including `oneOf` and sibling-assertion fixtures),
  constructor, union, root-validation and concurrency tests green; PO1–PO6, PO10–PO12, PO15, PO16 caught; H1–H10
  green. No test asserts elapsed time; benchmarks measure, tests count.
* Phase 4: T2 and T3 met; `go doc -all` diff empty; `CHANGELOG.md` verified.
* Phase 5: preflight certified; Linux H10 and fuzz clean; ~~`v0.2.3`~~ ~~`v0.3.2`~~ `v0.3.1` on the proxy.

## Rollout

~~`v0.2.3`~~ ~~`v0.3.2`~~ `v0.3.1` is a patch with no exported API change and no change to any result or error. Consumers adopt it with
~~`go get github.com/maccavelli/go-mcp-lib@v0.2.3`~~ ~~`go get github.com/maccavelli/go-mcp-lib@v0.3.2`~~ `go get github.com/maccavelli/go-mcp-lib@v0.3.1` after ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0`; no configuration or code change is needed. Known
consumers: `mcp-server-duckduckgo` (`v0.2.1`) and the `mcp-server-magictools` fleet module (`v0.2.0`).

## Rollback

* Before pushing `main`: revert phase commits in reverse order; Phase 2 (codec) and Phase 3 (emitter and regenerated
  code) revert independently. Reverting Phase 3 means reverting the emitter and regenerating, never hand-editing
  `protocol/`.
* After pushing `main`, before tagging: a revert commit on `main`; no tag.
* After pushing ~~`v0.2.3`~~ ~~`v0.3.2`~~ `v0.3.1`: never move or delete the tag; ship ~~`v0.2.4`~~ `v0.3.3` with the fix or the revert (or retract ~~`v0.2.3`~~ ~~`v0.3.2`~~ `v0.3.1` in
  the next release's `go.mod` if defective), and tell the two known consumers. ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0` stays a safe pin.

## Completion Criteria

* [x] The MADR `accepted` after its missing-case review (2026-12-26, record pass 3).
* [ ] This PLAN approved (done 2026-12-27, see the Execution Record's "Owner approval" entry); ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0` published
  (not yet).
* [ ] Every decided row R32–R40 and R43–R46 has its named test or check green; R41 and R42 recorded out of scope.
* [ ] Every plant observed failing on a scratch copy without dirtying the working tree.
* [ ] 10-sample before and after medians recorded under the noise rule; T1, T2 and T3 met.
* [ ] H10 passed on this macOS machine and the native Linux host; both fuzz targets ran 10 minutes clean on Linux.
* [ ] `go doc -all` diff against ~~`v0.2.2`~~ ~~`v0.3.1`~~ `v0.3.0` empty; `make generate-check` green.
* [ ] `make preflight` certifies C on three OS roles; `verify` green on C; ~~`v0.2.3`~~ ~~`v0.3.2`~~ `v0.3.1` pushed, peeled to C, on the proxy.
* [ ] This PLAN marked `implemented` and `docs/README.md` updated.

## Execution Record

### Owner approval (2026-12-27)

On 2026-12-27 the owner chose, in answer to which work to start, "go-mcp-lib 0029 build (closes #2) (Recommended)",
the option described as "You approve its two PLANs; Phase 0 and the v0.2.2 fix build start". This records the owner's
approval of this PLAN. Its status is `accepted` (approved, not started): no phase of this PLAN has started or may
start until the first PLAN,
[0029-PLAN-fix-stream-large-frame-throughput-and-bounded-session-close.md](0029-PLAN-fix-stream-large-frame-throughput-and-bounded-session-close.md),
has published `v0.2.2` (PLAN ordering). The owner's word to start Phase 0 covers the first PLAN only.

No phase has run. Pre-execution evidence, recorded in record pass 2 (2026-12-26) from the first PLAN's evidence E2
profile; nothing was written to the working tree.

Record pass 3 (2026-12-26, records only): the missing-case review found that the emitter builds unions from `oneOf`
as well as `anyOf` (`cmd/mcpgen/internal/emit/compiler.go:149`, `:311-313`), where R35's constructor and R36's
`marshalUnion` would accept values today's code rejects. The owner's ruling, verbatim, "All recommended
(Recommended)", amends MADR R34: R35 and R36 need a plain `anyOf` with no sibling assertion keyword. Applied here:
Phase 0 step 4 (union sources and siblings), Phase 3 step 2 (the guard), `TestEmitElisionGuard`'s new fixtures,
plants PO15 and PO16, the Row-to-test map and Verification. A keyword scan of `protocol/schema.json` found 24 `anyOf`
keywords (four with a `description` sibling, none with an assertion sibling) and no `oneOf` keyword, so R32's count of
ten falling to five is unchanged. The MADR is `accepted`. No command was run against the tree.

### E4: caller and callee split of the owned passes (2026-12-26)

* Source: the darwin `-race`, `GOMAXPROCS=2` CPU profile of the isolated `stream-wide-64` subtest (first PLAN, E2:
  49.47 s of samples, PASS in 54.00 s), read again with `go tool pprof -peek` on its test binary; no test was re-run.
* Disjoint callers: `ImageResult` 2.52 s (all in `ContentBlockFromImageContent`); `ownedToolResult` 3.40 s (`ToSDK`:
  `codec.Marshal` 2.64 s, `encoding/json` decode into the SDK type 0.76 s); `finalResultCheck` 2.94 s (`FromSDK`:
  `codec.Unmarshal` 2.51 s, marshal 0.42 s); `convertClientResult` 3.59 s (`FromSDK` 2.76 s, `legacyResult` 0.83 s);
  test `assertDelivered` 2.22 s (all in `decodeVariant`, the `AsImageContent` path). Library passes 12.45 s; with the
  accessor 14.67 s (29.7%). `Server.outputValidation`'s 5.92 s cumulative is its inner handler, `ImageResult` and
  `ownedToolResult`. `CallToolResult.UnmarshalJSONFrom`'s 4.62 s is inside the two `FromSDK` calls.
* `validateBinding` 8.72 s by caller: `unmarshalUnion` 2.67 s, `unmarshalOwned[CallToolResult]` 1.65 s,
  `marshalUnion` 1.03 s, `marshalOwned[ImageContent]` 0.97 s, `marshalOwned[CallToolResult]` 0.83 s,
  `decodeVariant[ImageContent]` 0.77 s, `unmarshalOwned[ImageContent]` 0.76 s; inside it, `codec.Unmarshal` 8.53 s,
  `Compiled.Validate` 0.10 s, the memo 0.08 s. The calls part 4 removes (the three `ContentBlock` `unmarshalUnion`
  calls, the one `marshalUnion`, the nested `unmarshalOwned[ImageContent]`) total 4.46 s, 30.4% of 14.67 s.
* `codec.Unmarshal` 10.94 s over all callers: `json.Unmarshal` 9.32 s (the exact-`any` hook 6.54 s of it:
  `encoding/json` `Decoder.Decode` 4.67 s, `jsontext` `ReadValue` 1.87 s) and `scanRaw` 3.19 s.
