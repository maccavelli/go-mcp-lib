---
status: accepted
date: 2026-12-23
decision-makers: repository owner
consulted: "this repository at df4858a (main, one commit past v0.2.0), read only; a scratch clone at the same commit for the benchmarks and prototypes below; mcp-server-duckduckgo's 0020 MADR row P3 and its baseline benchmark output; go-schemagen's 0001 MADR rows S33 and S43"
informed: "mcp-server-duckduckgo (its 0020 PLAN adopts the release that carries this fix, its row X5); the other go-mcp-lib consumers, recall and mcp-server-magictools"
---

# Stop recomputing the validation cache key on every message

## Context and Problem Statement

mcp-server-duckduckgo measured go-mcp-lib v0.2.0 with stub search engines over the in-memory transport: about 6 MB
and 5 to 6.5 ms per `tools/call`, whatever the tool does, and 8.5 ms and 8.9 MB per `tools/list`. 86% of the
allocated bytes were in `protocol.validateBinding`, reached through `validation.(*Adapter).cacheKey`. The owner ruled
on that server's record, mcp-server-duckduckgo `docs/decisions/0020-MADR-replace-google-news-with-bing-news-rss-and-generate-every-tool-schema.md`,
row P3, verbatim: "go-mcp-lib record to cache the key (Recommended)". The wider goal for that server, in the owner's
words, is "let's make that mcp server fly". This record is that go-mcp-lib record. It is a cache fix only.

### Facts grounded at `df4858a` (2026-12-22)

| Item | Observed | Evidence |
| :--- | :--- | :--- |
| The per-message path | Every owned protocol type's `MarshalJSONTo` / `UnmarshalJSONFrom` calls `marshalOwned`, `unmarshalOwned`, `marshalUnion` or `unmarshalUnion`, and each calls `validateBinding(pointer, body)` (`protocol/codecs.go:135-178`). After a `sync.Once` set-up, `validateBinding` decodes the body, derives `identity` as the SHA-256 of the pointer, and calls `schemaState.adapter.Compile(identity, "https://schema.invalid/binding/"+identity, {"$schema": …, "$ref": "https://schema.invalid/mcp.json"+pointer})` on every call, then `Validate` | `protocol/codecs.go:135-178`, `:180-205` |
| What `Compile` does on a hit | `snapshot(doc)` marshals the two-member `$ref` document, takes `a.mu`, and calls `cacheKey` under the lock; a hit returns the cached `*Compiled` (`internal/validation/validation.go:81-95`) | the file |
| What the key covers | `cacheKey` (`internal/validation/validation.go:126-137`) builds a tuple of the profile version `draft2020-exact-local-protocol-v1`, the caller identity, the canonical URI, the schema body, and, for **every registered resource** in URI order, its URI, its whole body as a string, and its protocol flag. It `json.Marshal`s the tuple and returns the hex SHA-256. The protocol adapter's registry holds one resource: the embedded MCP schema, 181,976 bytes (`protocol/schema.json`). So every message re-escapes and hashes about 182 KB to look up a compilation it already holds | the file; `ls -l protocol/schema.json` |
| Why the key covers the registry | 0002's R4 repair replaced a cache keyed by caller identity alone, which could return a stale compilation ("The adapter caches by caller identity, retains mutable resource inputs…", 0002 PLAN, R4 pass 1). The key now binds content and the registry snapshot: the doc comment at `validation.go:78-80` says "Changed content under a reused caller identity cannot reuse a stale schema". `TestRepairA16ValidationProfile` pins both halves: `content-bound-cache` and `immutable-schema-and-registry` ("FAIL registry identity absent from cache key") | `internal/validation/repair_test.go:17-52`; [0002-PLAN-build-schema-driven-mcp-framework.md](0002-PLAN-build-schema-driven-mcp-framework.md) |
| Can the protocol schema change at run time | No. `schema.json` is embedded (`//go:embed`, `codecs.go:106-107`); `RegisterProtocol` refuses any body whose SHA-256 is not `pinnedProtocolSHA` (`internal/validation/protocol.go:11-17`); it runs once inside `schemaState.once` (`codecs.go:136-160`). `schemaState` is package-private and no other code calls `Register` on that adapter. The registry is append-only in general: `register` refuses a duplicate URI (`validation.go:68-70`) and there is no removal | `git grep -n "schemaState\."` (only `codecs.go`) |
| Tool schemas are not on this path | `AddTool` compiles the input and output schemas once, at registration, each on its own `validation.New(256)` adapter (`mcp/schema.go:109-122`); calls validate with the stored `*Compiled`. `RemoveTools` and a later `AddTool` build a new registration; a call admitted to the old one finishes on it (FA24, `mcp/tools.go:202-211`, `:224-256`). No per-message code outside `protocol` calls `Compile` | `git grep -n "\.Compile(\|validation\.New"` outside tests: `mcp/schema.go:109`, `:111`, `:132` and `protocol/codecs.go:158`, `:170` |
| The cache's concurrency | One `sync.Mutex` per adapter guards the registry, the compiled map and the hit counts, and is held across `cacheKey` and, on a miss, across the whole compile (`validation.go:24-25`, `:89-90`). The protocol adapter is one per process, so every message on every session serialises on that lock for the length of the key computation | the file |
| Bounds | The compiled map refuses entries past `maxCache` (`validation.go:96-98`); the protocol adapter's bound is the node count of the schema document (`codecs.go:141-158`). Only generated pointers reach `validateBinding`: 155 bindings at HEAD (`protocol/bindings.json`) | the files |
| The generated file | `protocol/codecs.go` is generated ("Code generated by mcpgen … DO NOT EDIT") from `cmd/mcpgen/internal/emit/support.go.txt`, with its SHA-256 in `protocol/generated-manifest.json`. A change to `validateBinding` goes through the template and a regeneration, as `ee7a367` did for 0024 | `codecs.go:1`; `generated-manifest.json:8`, `:18`; `git show --stat ee7a367` |

### The probe

A scratch clone at `df4858a` (`<scratch>/base`) gained two benchmark files, nothing else. `mcp/cachekey_bench_test.go`
(package `mcp_test`) connects a `NewServer` / `NewClient` pair over `transport.InMemory()`, registers typed tools
(`In{Query string; Limit int}`, `Out{Count int}`), makes one warm-up request, then times `BenchmarkToolsCall` (one
tool, a valid call), `BenchmarkToolsCallRejected` (an unknown member, an `isError` result),
`BenchmarkToolsList` (ten tools) and `BenchmarkToolsCallParallel` (`b.RunParallel` on one session).
`protocol/cachekey_bench_test.go` times one warm `validateBinding("#/$defs/TextContent", …)`. Every set ran
`go test -run '^$' -bench . -count 10 ./protocol ./mcp` on one Apple M1 Pro macOS host (GOMAXPROCS 10), one set at
a time. Results are the median of 10 runs; every set's spread, (maximum minus minimum) over the median, was at most
4.0%. A first set without the warm-up showed a 44% allocs/op spread in `BenchmarkToolsCall`, from the cold compiles in
its first run; the warm-up removed it.

A counting probe on a further copy found 19 `validateBinding` calls per valid `tools/call` round trip (both ends run
in one process over the in-memory transport), 17 per rejected call and 30 per `tools/list` of ten tools. A memory
profile of `BenchmarkToolsCall` put 84.5% of allocated bytes under `cacheKey` and 91.7% under `validateBinding`,
matching duckduckgo's 86%.

### Baseline at `df4858a`

| Benchmark | ns/op | B/op | allocs/op |
| :--- | ---: | ---: | ---: |
| `BenchmarkValidateBinding` (warm, one call) | 235,283 | 267,820 | 113 |
| `BenchmarkToolsCall` | 4,575,808 | 6,196,930 | 4,280 |
| `BenchmarkToolsCallRejected` | 4,100,118 | 5,745,498 | 3,722 |
| `BenchmarkToolsList` (10 tools) | 8,091,391 | 9,779,259 | 14,322 |
| `BenchmarkToolsCallParallel` | 4,181,273 | 5,419,019 | 4,469 |

The parallel figure is wall time per call with ten goroutines: 4.18 ms against 4.58 ms serial, a 1.09x gain on ten
cores. The adapter lock serialises the calls.

## Decision Drivers

* The owner's ruling: compute the key once rather than per message, in go-mcp-lib.
* R4's guarantee stays: a changed schema, or a changed registry, never reuses a stale compilation. The existing
  `TestRepairA16ValidationProfile` keeps passing unchanged.
* The per-message cost must not scale with the size of the registered schemas.
* The hot path should stop serialising every session on one lock.
* The fix is independent of go-schemagen's adoption and changes no public API, no dependency and no wire behaviour.
* go-mcp-lib keeps modelcontextprotocol/go-sdk (standing fleet ruling) and santhosh-tekuri/jsonschema v6 (go-schemagen
  0001, row S33).

## Considered Options

* A. Registry digest: keep the registry's digest with the registry, recomputed when a resource is registered, and
  store it with each compilation, keyed by caller identity, with (profile, canonical, body, digest) as the entry's
  content key (K21; as first drafted, the map was keyed by that whole tuple)
* B. Protocol memo: in the generated `validateBinding`, keep each pointer's `*Compiled` after its first compile and
  skip `Compile` on later calls
* A+B. Both, with the memo entry carrying the registry generation it was compiled under
* C. Registry generation counter in the key instead of a digest
* D. Precompile every binding when the protocol adapter is first built

## Decision Outcome

Chosen option (owner ruling 2026-12-22, row K1): "A+B, generation-checked memo (Recommended)", because
it removes the per-message key for the protocol path, which carries the measured cost, and repairs the key itself
for every adapter, so registration-time compiles and any future per-message caller stop paying for the registry's
size. The prototypes measured B/op per `tools/call` falling from 6,196,930 to 549,514 under B and to 638,122 under A,
and the parallel wall time falling from 4.18 ms to 118 µs under B. Rows K1 to K3 and K18 to K21 are ruled and
no row is open. The compiled-schema cache is keyed by binding, not by the content tuple (K21); no target changes (see
the note under the targets table).

### State table

| ID | Condition | Outcome | Check | Plant |
| :--- | :--- | :--- | :--- | :--- |
| K1 | Which option is built | decided (owner ruling 2026-12-22: "A+B, generation-checked memo (Recommended)"): a registry digest kept with the registry (A), plus the per-pointer memo in generated code (`cmd/mcpgen/internal/emit/support.go.txt`, regenerated into `protocol/codecs.go`) that checks the registry generation on each call (B). The A+B targets below apply | the targets table below; K4, K6, K9 | the K4, K6 and K9 plants |
| K2 | The release that carries the fix | decided (owner ruling 2026-12-22: "v0.2.1 patch (Recommended)"): a `v0.2.1` patch release. There is no API change. Downstream waiting on it: mcp-server-duckduckgo `docs/decisions/0020-MADR-replace-google-news-with-bing-news-rss-and-generate-every-tool-schema.md` (row P3) and go-schemagen `docs/decisions/0001-PLAN-shared-go-stdlib-schema-generator.md` (adoption 2) | the PLAN's release phase runs the 0024 gates and records that the exported symbols are unchanged between `v0.2.0` and `v0.2.1` | a scratch exported-symbol addition fails the same check |
| K3 | How the targets are held after the fix | decided (owner ruling 2026-12-22: "Committed benchmarks + PLAN medians (Recommended)"): go-mcp-lib's first benchmarks are committed (`tools/call`, rejected call, `tools/list`, parallel, and the `validateBinding` case). The PLAN records the 10-run medians, baseline and after-fix; each release re-checks them under go-schemagen `docs/decisions/0001-MADR-shared-go-stdlib-schema-generator.md` row S43's noise rule (spread over 10% reruns once; a second noisy set fails as unmeasurable). No baseline file, no `make` goal, no CI job | the committed benchmark files compile and run under `go test -run '^$' -bench . ./protocol ./mcp`; the PLAN's execution record holds the medians | a scratch run with the cache key restored fails the B/op target |
| K4 | Unchanged schema, repeated messages | decided: a memo hit validates with the stored `*Compiled` and takes no adapter lock (B); a `Compile` hit looks the identity up (K21) and compares the stored content key, which hashes only the profile, canonical URI, body and the stored registry digest (A). No per-message work reads a registered resource's body | `BenchmarkToolsCall` and `BenchmarkValidateBinding` meet the targets below; a unit test counts `cacheKey` reads of registry bodies on a hit as zero | ~~a scratch build whose `cacheKey` rebuilds the digest per call fails the B/op target~~ amended 2026-12-22: that build fails `TestCompileHitReadsNoRegistryBody` (see Amendments) |
| K5 | A changed schema under a reused identity | decided: unchanged behaviour. The body stays in the entry's stored content key, so a different body under the same identity mismatches and recompiles, replacing the entry in place (K21) | the existing `TestRepairA16ValidationProfile/content-bound-cache` | a scratch key without the body fails that subtest |
| K6 | A resource registered after a compile (the adapter's only runtime schema change) | decided: `register` recomputes the digest and bumps the generation under `a.mu`, so the next `Compile` finds the stored generation and digest of the identity's entry mismatched and recompiles, replacing that entry in place (K21). A memo entry whose generation differs from the adapter's is ignored and replaced | the existing `TestRepairA16ValidationProfile/immutable-schema-and-registry`; a new protocol test registers a resource on a test-only adapter and sees the memo miss | **caught in the probe**: a scratch copy of prototype A with the digest dropped from the key failed `repair_test.go:50: FAIL registry identity absent from cache key` (exit 1) |
| K7 | Protocol schema replaced at run time | decided: impossible by construction. The schema is embedded, pinned by SHA-256 and registered once inside `sync.Once`; a different schema means a regenerated, rebuilt binary. The K6 generation check still guards the memo if that ever changes | `git grep` shows no `Register` on the protocol adapter; the K6 test | — |
| K8 | A tool schema replaced at run time (`RemoveTools` then `AddTool`, a reload) | decided: not on this path. Each registration compiles on its own adapter at `AddTool`; no per-message key exists for tool schemas; FA24 already fixes which registration a call runs on | the existing `TestRemoveToolsInFlight`, `TestAdmittedToolDispatchedExactly`, `TestRemoveAllToolsListsEmpty` | — |
| K9 | Concurrent calls, including during a registration or a reload | decided: the digest and generation change only under `a.mu`, together with the registry map, so a `Compile` sees one consistent snapshot. Two goroutines that miss the memo together both call `Compile`; the second gets the adapter's cached `*Compiled`, and both store the same pointer. `*Compiled` is immutable and already shared across goroutines today. Replacement (K21) happens under `a.mu`, and a goroutine holding the replaced `*Compiled` keeps using it | the existing `concurrent-compile` subtest; a new test compiles from N goroutines while another registers, under `-race -count=50` with `GOMAXPROCS=2` on this macOS host and on Linux before commit | a scratch build that updates the digest outside `a.mu` reports a race |
| K10 | The same schema bytes in two tools, or two pointers that resolve to one definition | decided: unchanged. Tool adapters are per registration and compile independently; protocol identities are per pointer, so two pointers keep two entries. No cross-key de-duplication | a new test registers two tools with identical schemas, removes one, and the other still accepts and rejects as before | — |
| K11 | Very large schemas | decided: per-message cost no longer depends on registry size. The digest costs one marshal and hash of the registry per `register` call, where `register`'s `snapshot` already marshals the document | `BenchmarkValidateBinding` against the 181,976-byte protocol schema meets the targets below | — |
| K12 | Cache growth bounds | decided: both caches are keyed by binding (K21). The memo holds one entry per generated pointer, 155 at HEAD, because only generated pointers reach `validateBinding`; the compiled map holds one entry per caller identity, which is one per binding on the protocol adapter, and keeps its `maxCache` refusal, now counted in identities (`validation.go:96-98` counts map entries; the protocol adapter's bound is the schema document's node count, `codecs.go:141-158`, far above 155). Generations add no entries | a new test drives every binding pointer and asserts memo size equals the distinct pointer count and does not exceed `len(SchemaBindings())`; K21's test asserts the same after late registrations | a scratch memo keyed by pointer plus body grows past the bound and fails it |
| K13 | A validation failure (the instance breaks the binding's schema) | decided: unchanged error, on the first call and on memo hits | a new test sends the same invalid instance twice and compares the two errors; the generator's `TestIndependentWire` cases `invalid-input` and `allof-errors` still fail on the plant that bypasses validation | the existing plant in `cmd/mcpgen/internal/emit/repair_test.go:217-229` |
| K14 | A compile failure for a pointer | decided: not memoised; each call retries `Compile` and returns its error, as today | a new test calls `validateBinding` twice with an unknown pointer: both fail, the memo stays empty | a scratch memo that stores on error fails it |
| K15 | Precompile at first use (option D) | decided: rejected. Compiling all 155 bindings took 838 ms and allocated 820 MB on the probe host; a process pays that before its first reply, where lazy compiles spend it only on pointers actually used | the probe's `TestEagerCompileCost` figures, recorded here | — |
| K16 | go-schemagen | out of scope: go-schemagen 0001 gives `AddTool` a run-time reflector and generated schema bytes; that changes how tool schemas are produced, not how the protocol binding cache is keyed. The validator stays (its row S33). This record lands on its own | — | — |
| K18 | Regeneration of `protocol/codecs.go` from the changed template | decided (owner ruling 2026-12-22, Q4: "mcpgen check as a gate + plant (Recommended)"): the PLAN runs `mcpgen check` (`cmd/mcpgen/cli.go:135`: render and qualify in scratch, compare bytes and inventory without publishing) and the comparison of `protocol/codecs.go` against `protocol/generated-manifest.json` as a gate, after the regeneration and again at the end; both must exit 0 | the PLAN gate `mcpgen check` exit 0, and the manifest comparison; `TestGeneratedCodecsMatchManifest` runs the comparison in the test suite | a scratch copy with one byte of `protocol/codecs.go` hand-edited must make `mcpgen check` exit non-zero and that test FAIL |
| K19 | Validation error text, byte for byte against the pre-fix build | decided (owner ruling 2026-12-22, Q5: "Golden file from today (Recommended)"): the validation error output for a fixed set of invalid instances is captured at `df4858a`, before any source change, into ~~`protocol/testdata/validation-errors.golden`~~ `internal/testdata/validation-errors.golden` (path moved 2026-12-22, owner ruling "internal/testdata/ (Recommended)": the generator's tests read every entry of `protocol/` as a file) and compared byte for byte after the fix, on the first call and on a memo hit | `TestValidationErrorsGolden` (the capture is its own first commit, taken at `df4858a`) | a scratch edit that changes one character of an error string fails the golden comparison |
| K20 | Order of the generation read and `Compile` in the memo | decided (owner ruling 2026-12-22, Q6: "Before compile, stored with it (Recommended)"): the memo reads the adapter's registry generation before calling `Compile` and stores that value with the result. A registration during `Compile` leaves an entry whose stored generation is older than the adapter's, so the next call recompiles; an entry never looks fresher than the registry it was compiled against. Two goroutines that miss together each store their own read generation with the same `*Compiled` (K9) | `TestMemoGenerationReadBeforeCompile` (a test-only hook registers a resource between the read and the store; the next call must recompile), run under `-race -count=50` with `GOMAXPROCS=2` on this macOS host and on Linux before commit | a scratch build that reads the generation after `Compile` leaves the entry fresh after the hooked registration and fails the test |
| K21 | Compiled entries under a superseded registry digest | decided (owner ruling 2026-12-22, Q7: "Option 3, replace-in-place by binding (Recommended)", after a comparison with option 1). The compiled-schema cache is keyed by binding: the protocol adapter's identity is the SHA-256 of the binding's JSON pointer, one-to-one with the 155 pointer constants, and the memo is keyed by the pointer string itself. Each value stores the registry generation and digest it was compiled under, with the rest of the content key (profile, canonical URI, body). On lookup, a mismatched generation, digest or content recompiles and replaces that entry in place; the old `*Compiled` is dropped from the cache and never freed by hand, because a call that still holds it keeps it alive until Go's garbage collector finds it unreachable. Memory is bounded at one entry per binding by design, and `maxCache` counts identities, not generations. Literal "evict on lookup" does not work with a digest-in-key cache: a lookup under the new digest builds a different key and never finds the old entry, so it cannot tell that one exists to evict, and finding it would take a scan of every entry on the hot path or a second index by identity, which is the binding-keyed map itself | `TestCompiledCacheReplaceInPlace`: after N (8) late registrations on a test adapter, each followed by a compile of every identity, the compiled map holds exactly one entry per identity and the memo one per pointer; `TestReplacedEntryStaysUsable` holds an old `*Compiled` across a replacement and validates with it | a scratch cache that keeps old entries (keyed by the content key, as at `df4858a`) holds N+1 entries per identity and fails the count |
| K22 | The memo key is a Go pointer reused or garbage-collected | decided: not applicable. The memo key is the binding's JSON pointer string, one of the 155 generated constants (K12), and the compiled map's key is the caller identity, the SHA-256 of that string (K21); no Go pointer is a key, and the `*Compiled` values are held by the entries | K12's and K21's tests over `SchemaBindings()` | — |
| K23 | A resource update sent once the client holds the subscription acknowledgement, while the server has not yet marked the listen ready (added 2026-12-23, see Amendments) | decided (owner ruling 2026-12-23: "Fix it as 0028 P5, plus a 1-CPU leg (Recommended)"): fixed at its cause, in this library. At `79902c5`, `acknowledge` (`mcp/subscriptions.go:261-292`) registers the listen (`:276-279`), sends the acknowledgement (`:280`), and only then marks it ready (`:284-287`). The sending middleware (`:240-255`) finds the registered listen, takes its gate, sees it not ready and returns `errInactiveSubscription`; go-sdk logs that and drops the update (`notifySubscribedSessions`, go-sdk v1.8.0 `mcp/server.go:810-824`). With one CPU the client reads the acknowledgement and the caller sends the update before the server goroutine runs again, so the update is lost almost every time (four of five runs of `TestSubscribeReadUpdate`, four of four of `TestPublicConsumer`). The fix: `acknowledge` holds the listen's gate while it registers the listen and sends the acknowledgement, and releases it exactly once on every path through a deferred release: on a refusal, a send error or a send that panics (which `liveReceiving` recovers), and otherwise after the listen is marked ready and before the `SubscriptionReady` callback. What the tests pin: an update sent in the gap waits for the acknowledgement and is then delivered, and a panicking send leaves the gate free. That the gate is still held at the moment ready is set is not pinned (owner ruling 2026-12-23, "Fix all three in this commit (Recommended)"; see the PLAN's Phase 5 deviations). No retry, no added wait, no go-sdk change | K24's test; `mcp.TestAcknowledgePanicReleasesGate`; the existing `TestSubscribeReadUpdate` and `TestPublicConsumer` (`TestR5RuntimeEdges/notifications`) under `GOMAXPROCS=1` | PL29: the fixed `acknowledge` with the listen's gate replaced by a private one, which restores the bug, fails K24's test; PL32: the deferred release removed fails `TestAcknowledgePanicReleasesGate` |
| K24 | The regression test for K23 (added 2026-12-23) | decided (same ruling): `mcp.TestResourceUpdateDuringAcknowledgement` (package `mcp_test`, in a `testing/synctest` bubble). A server-side writer holds the acknowledgement's write after the client has read it. The test sends the update, and after `synctest.Wait` the update must not have finished; after the write is released and `synctest.Wait` runs again, the client must hold the update. No clock decides either check. It fails at `79902c5` under any `GOMAXPROCS` | the test itself, seen failing at `79902c5` and passing with the fix | PL29 |
| K25 | The pre-push gate misses failures that occur only with one CPU (added 2026-12-23) | decided (same ruling): `make preflight` gains a `single-cpu` leaf, run in every required role's cell (darwin session, Linux, native Windows). It runs `go test -vet=off -count=1 -json -run '^TestPublicConsumer$' ./internal/contracttest` in the runtime module with `GOMAXPROCS=1` in the environment; the nested consumer `go test` inherits it. The run is accounted as the test leaf is: the package and `TestPublicConsumer` must pass. Certify requires one passing `single-cpu` result per required role. It is not added to CI, `pre-add-check` or `make test` | `scripts/test_cicd_contract.py::TestSingleCPUConsumerLeg`; the leaf's function fails on the unfixed tree and passes on the fix | PL30: the leaf dropped from `preflight`'s `requires` fails the selftest (the selftest also removes each role's row in turn, and certify reports it missing); PL31: the leaf run without `GOMAXPROCS=1` fails the selftest |
| K17 | The residual cost after the fix | out of scope: under prototype B the largest remaining allocator is go-sdk's JSON-RPC decode (`segmentio/encoding/json.(*Decoder).readValue`, 63.6% of bytes in `BenchmarkToolsCall`). It is a follow-up, measured, not part of this cache fix | — | — |

### Targets (rows K4 and K11; option A+B)

Medians of 10 runs on one host, one run set at a time, with go-schemagen 0001 row S43's noise rule: a set whose
spread exceeds 10% is rerun once, and a second noisy set fails as unmeasurable. B/op and allocs/op are gated; ns/op
and the parallel figure are recorded, not gated.

| Benchmark | Baseline B/op | Target B/op | Baseline allocs/op | Target allocs/op | Prototype B (B/op, allocs/op) |
| :--- | ---: | ---: | ---: | ---: | :--- |
| `BenchmarkToolsCall` | 6,196,930 | ≤ 620,000 | 4,280 | ≤ 3,000 | 549,514, 2,858 |
| `BenchmarkToolsCallRejected` | 5,745,498 | ≤ 620,000 | 3,722 | ≤ 2,600 | 560,470, 2,436 |
| `BenchmarkToolsList` | 9,779,259 | ≤ 1,700,000 | 14,322 | ≤ 12,700 | 1,507,206, 12,049 |
| `BenchmarkValidateBinding` | 267,820 | ≤ 3,000 | 113 | ≤ 45 | 2,519, 39 |

Re-keying by binding (K21) changes no target. The targets rest on prototype B, whose hot path is the memo and never
reaches `Compile`; the re-key touches only the miss path and the registration-time compiles, each of which still
hashes the same tuple once, plus one map lookup by identity. The generation check on each hit was never in a
prototype and is measured by the PLAN against these targets (see the A+B note under the options).

Q1 was ruled A+B, so the A-only fallback figures (prototype A measured 638,122 / 4,130; 640,696 / 3,577;
1,650,187 / 14,048; 6,834 / 105) do not apply.

### Rulings from the missing-case review

No row is open. Q1 to Q3 (rows K1 to K3) and Q4 to Q7 (rows K18 to K21) were ruled on 2026-12-22 and are
recorded, verbatim, in the state table. Q7 was ruled after the owner compared option 1 (leave old entries,
document the count) with option 3 (lazy eviction); option 3 is implemented as replace-in-place by binding,
because eviction on lookup cannot work while the digest is part of the map key (K21).

## Consequences

* Good, because a `tools/call` round trip allocates about a tenth of what it does today, and stops serialising
  every session on one lock.
* Good, because R4's content and registry guarantees keep their existing tests and gain a generation check on the memo.
* Neutral, because the first use of each pointer still compiles, at about 5.4 ms and 5.3 MB per pointer on the probe
  host (838 ms and 820 MB over 155 pointers).
* Good, because the compiled-schema cache is bounded at one entry per binding whatever the number of late
  registrations (K21), where a cache keyed by content would keep one per generation.
* Bad, because option B edits the mcpgen support template, so the fix includes a regeneration of `protocol/codecs.go`
  and a refresh of `protocol/generated-manifest.json`.
* Bad, because about 550 KB per call remains, mostly in go-sdk's JSON-RPC decode (K17), so the server will not reach
  the per-call cost its handlers alone would suggest.

## Confirmation

The PLAN re-grounds the cited lines at HEAD first, commits the two benchmark files before any source change and
records the baseline medians on the build host, then maps one test to each decided row K1 to K15 and K18 to K22 and runs each plant
on a scratch copy. Rows K23 to K25 (added 2026-12-23) get the same treatment in the PLAN's Phase 5. The build passes when no blocker remains, every decided row is tested, every plant is caught, the
targets above are met under the noise rule, and `make check-records` and markdownlint exit 0.

## Pros and Cons of the Options

### A. Registry digest

* Good, because it fixes the key where it is built, for every adapter, in one internal file.
* Good, because the existing R4 tests pass unchanged, and dropping the digest from the key is caught by
  `TestRepairA16ValidationProfile` (shown in the probe).
* Good, because prototype A measured `BenchmarkToolsCall` at 638,122 B/op and 4,130 allocs/op (from 6,196,930 and
  4,280), `BenchmarkValidateBinding` at 6,834 B/op, and parallel wall time at 205,962 ns/op.
* Bad, because every message still snapshots its `$ref` document, hashes a tuple and takes the adapter lock.
* Bad, because the prototype recomputes the digest over the whole registry on each `register`, quadratic in the
  number of resources; tool adapters hold one resource and the protocol adapter one, so this is not measurable today.

### B. Protocol memo

* Good, because a hit skips `Compile`, the snapshot, the lock and the key: prototype B measured `BenchmarkToolsCall`
  at 549,514 B/op and 2,858 allocs/op, `BenchmarkValidateBinding` at 2,519 B/op and 39 allocs/op, and parallel wall
  time at 118,034 ns/op.
* Good, because the memo is bounded by the generated pointers.
* Bad, because alone it rests on the protocol registry never changing, which holds by construction today but is not
  checked.
* Bad, because the code is generated: the change goes into `support.go.txt`, with a regeneration and a manifest update.

### A+B. Both, generation-checked

* Good, because it has B's hot path and A's key, and the memo checks the adapter's generation on each hit, so a
  future registration cannot leave a stale entry.
* Neutral, because the generation check adds one atomic load per hit; it was not prototyped separately, and the
  PLAN measures it against the targets.
* Bad, because it is the largest change of the options: the adapter, the template, the regeneration and new tests.

### C. Registry generation counter

* Good, because it is cheaper to maintain than a digest: one increment per `register`.
* Neutral, because on the hot path it hashes the same tuple as A with a counter in place of the digest; it was not
  prototyped separately.
* Bad, because a counter is correct only while the registry stays append-only with no replacement; a later API that
  replaces a resource under its URI without bumping the counter would reuse stale compilations, which a content
  digest cannot do.

### D. Precompile every binding

* Good, because no message ever compiles.
* Bad, because the probe measured 838 ms and 820 MB to compile all 155 bindings, paid by every process before its
  first reply, including short-lived stdio servers that use a handful of pointers.
* Bad, because the per-message lookup through `Compile` would remain unless B is also built.

## More Information

* Prototypes (scratch only, never in this tree): A added a `registry [32]byte` field set in `register` and replaced
  the registry loop in `cacheKey` with that digest; B added a package-level `sync.Map` from pointer to `*Compiled`,
  loaded before `Compile` and stored after it. Both passed `go test ./internal/validation ./protocol` on their copies.
* Prototype medians, 10 runs, spread at most 4.0%:

| Benchmark | Prototype A ns/op | A B/op | A allocs/op | Prototype B ns/op | B B/op | B allocs/op |
| :--- | ---: | ---: | ---: | ---: | ---: | ---: |
| `BenchmarkValidateBinding` | 9,565 | 6,834 | 105 | 2,390 | 2,519 | 39 |
| `BenchmarkToolsCall` | 470,699 | 638,122 | 4,130 | 319,666 | 549,514 | 2,858 |
| `BenchmarkToolsCallRejected` | 428,054 | 640,696 | 3,577 | 295,409 | 560,470 | 2,436 |
| `BenchmarkToolsList` | 1,598,112 | 1,650,187 | 14,048 | 1,372,700 | 1,507,206 | 12,049 |
| `BenchmarkToolsCallParallel` | 205,962 | 634,361 | 4,142 | 118,034 | 549,952 | 2,863 |

* duckduckgo's own numbers were taken with its handler package and stub engines, so they include its tools'
  registration and handlers; this record's baseline uses go-mcp-lib's own minimal tools. Both put the cost in the
  same function at the same share.
* The built form of option A differs from prototype A in one respect, by ruling K21: the compiled map is keyed by
  caller identity (one per binding on the protocol adapter), and each entry carries the content key (profile,
  canonical URI, body, registry digest) and generation it was compiled under; prototype A kept the content tuple
  as the map key. Cost on a hit is the same hash plus one map lookup.
* The PLAN, `0028-PLAN-stop-recomputing-the-validation-cache-key-per-message.md`, is written next: Q1 to Q7 are
  all ruled (2026-12-22).

## Amendments

* 2026-12-22, row K4, Plant column. Owner ruling on the PLAN's Q1, quoted: "Catch it with K4's counting test
  (Recommended)". Under A+B the memo keeps `Compile` off every benchmarked path, so a `cacheKey` that rebuilds the
  digest per call cannot move any of the five benchmarks. K4's plant is therefore caught by
  `TestCompileHitReadsNoRegistryBody`, which counts registry-body reads on a hit, and not by B/op. The B/op targets
  stay on K4 through the memo path. The original wording is struck through in the row; no other row changes.
* 2026-12-23, rows K23 to K25 added. CI on `79902c5` (the Phase 4 commit, pushed) failed five of its jobs on one
  test: the consumer subtest `TestR5RuntimeEdges/notifications` reported "resource update not delivered" after its
  12-second context. The failure reproduces on this macOS machine with `GOMAXPROCS=1`, four runs of four, at `79902c5`
  and at `9b1ba22`, which is before any 0028 source change. It passes with `GOMAXPROCS=2`. 0028 did not cause it, but
  the release this record ships cannot go out on a red `main`. The owner ruled, verbatim: "Fix it as 0028 P5, plus a
  1-CPU leg (Recommended)". The option read: "Amend 0028 with a debug-and-fix phase: trace the lost update with the
  GOMAXPROCS=1 reproduction, fix the cause, pin it with a test (red first), and add a GOMAXPROCS=1 consumer leg
  (about 15 s) to the local preflight. Main stays red until it lands." The trace put the loss in this library's
  `mcp/subscriptions.go`, not in go-sdk: row K23 holds the cause and the fix, K24 the regression test and K25 the
  preflight leg. The flake in `TestSubscribeReadUpdate` that the PLAN's 2026-12-23 deviation entry left open (item 7)
  is the same loss. The release phase becomes the PLAN's Phase 6. Rows K1 to K22 do not change.
