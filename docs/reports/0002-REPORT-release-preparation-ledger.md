# Release preparation ledger: conformance, benchmarks and gate dependencies

Date: 2026-11-29

Associated records:
[0002-MADR-build-schema-driven-mcp-framework.md](../decisions/0002-MADR-build-schema-driven-mcp-framework.md),
[0002-PLAN-build-schema-driven-mcp-framework.md](../decisions/0002-PLAN-build-schema-driven-mcp-framework.md),
[0002-REPORT-v010-critical-path.md](0002-REPORT-v010-critical-path.md).

The owner authorized L1 followed by L2/L3, with conformance, benchmark and gate
preparation alongside. This ledger records verified inputs and the remaining
execution dependencies. It adds no new feature decision, budget, suppression or
release-readiness claim. L1 pass 16 remains failed, so L2/L3 have not started.

## Verified preparation

The existing offline setup owner ran through the local physical-host queue with
CGO off. Raw exit 0; queue wait 157 seconds and execution four seconds:

```text
pass setup.go: go version go1.27.4 darwin/arm64
pass setup.node: v26.13.0
pass setup.npm: 11.20.0
pass setup.linter
pass setup.documentation-linter
pass setup.runtime.dependencies
pass setup.generator.dependencies
pass setup.schema
pass setup.conformance
gate setup: all cases pass
```

The conformance source is commit
`96a6f9478b7f2e125cf0360a213383cf57533893`, package 0.2.0-alpha.12, with the
2026-07-28 requirement set. Verified prepared runner digest:
`52212bd32f2222e7513b634f6b9e14d379c9886e67362cf1ae58696eccb6e1f3`.
The setup owner verified prepared dependency bytes, unchanged source requirement
and lockfile hashes, and the pinned actual tools. No downloads or root pin
changes were requested. Preparation is not execution of the product conformance
suite and is not an exact-commit release receipt.

The committed acceptance inventory contains 155 definitions, 21 methods, 89
conformance entries and 39 D/G/CI obligations. Its ownership status is explicitly
unqualified; that status must not be changed merely because setup passed.

The prepared runner's read-only `list --requirements 2026-07-28` returned 0.
All 69 scored scenario names matched the committed inventory; its separate
listing retained the sixteen extension, one added-after-release and three pending
entries. This lists available requirements, not passing product executions.
The listing reads the registry and runs no suite or build. An unnecessary queued
copy of that read-only command was withdrawn from this session's own queue;
no other session's work was canceled and no heavy gate bypassed its queue.

## Conformance execution inputs and required adapters

| Inventory class | Entries | Preparation and remaining owner |
| :--- | ---: | :--- |
| Scored server requirements | 37 | Prepared runner/requirements; Stage 9 server fixture must expose the named tools, resources, prompts, progress, concurrent SSE, input-required and policy cases over the final library |
| Scored client requirements | 32 | Prepared runner/requirements; Stage 9 client command adapter must drive owned APIs and the application-supplied authentication/TLS hooks required by the scenarios |
| Unscored server extensions | 10 | Task extension scenarios; explicitly reconcile applicability/advertisement and absence controls rather than inventing a passing base-protocol result |
| Unscored client extensions | 6 | Authentication extensions; applicability and any advertised local coverage remain explicit |
| Pending server checks | 3 | JSON Schema 2020-12, HTTP header validation and custom-header validation; retain runner observations and independently qualify the advertised behavior |
| Client check added after the pinned release requirements | 1 | JSON Schema 2020-12 preservation; record separately from the scored denominator and provide applicable local coverage |

The first two classes total 69 scored requirements. The other 20 entries are
tracked, not silently dropped or counted toward the scored pass rate. The
complete names and source references already live in
[acceptance-inventory.json](../../tools/acceptance-inventory.json) and the frozen
[requirements](../../tools/fixtures/conformance-requirements-2026-07-28.yaml);
this ledger does not duplicate that scenario registry.

The remaining fixture contracts are:

- Server fixture: deterministic tool/content/resource/prompt inventory, real
  modern HTTP metadata and JSON/SSE behavior, callback/input-required state,
  progress, cancellation and overlapping subscriptions. Use actual library
  registration/dispatch; canned protocol responses cannot certify the library.
- Client fixture: a fixed executable contract for the runner's client scenarios,
  with owned calls and actual error reporting. Keep application auth/TLS services
  in fixtures and preserve their ownership. A valid supplied http.Client is an
  integration seam, not evidence that all 32 client requirements already pass.
- Result reconciliation: map every scenario/check to its required or unscored
  class, selected capability and local supplement. Empty results, setup errors,
  missing groups, unexpected skips and baseline expected failures do not pass.
  Modern-only rejection controls stay separate from excluded legacy behavior.

Resolve fixture interfaces and scenario coverage before the final performance
and platform run; their implementation can expose a product integration gap.
The current source inventory's cancellation-direction description still says
server cancellation is stdio-only. Reconcile that historical description with
the accepted HTTP subscription extension during L4 inventory integration; an
old ownership annotation cannot override the accepted wire contract.

## Benchmark workload specification prepared for Stage 9

These are the existing PLAN's workloads and acceptance limits. Executable full-
product benchmarks, fixture digests and measured samples are still pending.

| Workload | Fixed contexts and baseline | Required output and gate |
| :--- | :--- | :--- |
| Strict raw-frame overhead | Valid frames of 1,069 / 65,581 / 262,189 / 1,048,493 bytes; same payloads and SDK decode baseline on the same CPU/compiler | At least five samples; median checked-minus-decode no greater than 5,000 ns + 12 ns per frame byte; extra median at most 8,192 B/op and 16 allocs/op |
| Canonical no-op RPC | Equivalent validated reference and library call; stdio, HTTP JSON and HTTP SSE; concurrency 1 and 3 | At least five samples; median at most 1.25 times reference + 50 microseconds; extra median at most 8,192 B/op and 16 allocs/op |
| Structured outputs, bounded resources and extensions | Real argument/result/content payloads, same correctness semantics and immutable budgets; both transport directions | Latency distribution, throughput, allocs, bytes and retained memory; preserve exact accepted payload and quota boundaries |
| Cold canonical compilation | All 155 definitions, immutable local registry and fresh compiler | Every controlled run within five seconds; record input/profile digests |
| Generator stages and total | Cold/warm load, resolve, model, map, emit, qualify and publish; prepared dependencies and fresh candidate tree for total | Every full generation within thirty seconds and 256 MiB generator peak RSS; report compiler child costs separately without subtracting child wall time from total |
| Cancellation and shutdown | Controlled stalled reader/writer, admission and terminal-SSE cases; explicit joins and incomplete-owner outcomes | Cancellation within 250 ms; bounded shutdown call within five seconds; surviving work never called completed |

The producer must retain all samples with workload/source/tool/OS/architecture/
compiler identities, baseline equivalence, cache state and queue/service times.
Use operating-system process measurements on each native target. Correctness
checks stay enabled. Slow samples and failed runs remain evidence; they cannot
be removed to make the median or budget pass. The real budget parser still needs
an over-budget copied-log control before it is an effective release gate.

## Canonical gate dependency ledger

| Existing or planned owner | Evidence it produces | Dependency or remaining gap |
| :--- | :--- | :--- |
| scripts/prepare.py through gate.py setup | Pinned tools, modules, schema and prepared conformance identity | Verified offline locally; each actual runner/toolchain needs its applicable preparation |
| scripts/gate_common.py module checks | Formatting, standalone vet, fresh Go test JSON and complementary lint results for both modules | Existing foundation; extend build-event diagnostic retention without turning a failed build into a pass |
| scripts/make_tasks.py | Shared Make goal selection and one matching leaf per invocation | Existing foundation; broader cross-request reuse and receipt graph remain Stage 9 |
| Actual mcpgen check and candidate/publication owners | Generated bytes, provenance, API inventory and candidate compilation | Existing qualified mechanisms; controlled SDK adoption and budget changes invalidate affected evidence |
| L1 probes and L2/L3 lifecycle/fault owners | Carrier facts, joins, cancellation/error ownership and independent observations | L1 is failed; no downstream product readiness can consume its incomplete result |
| Complete api / wire / qualification dispatch | Canonical selected acceptance results | gate.py still returns incomplete for these interfaces; connect existing owners before adding alternate scanners |
| Official runner and local supplements | Final server/client conformance and full advertised coverage | Prepared inputs; executable final-library adapters and result reconciliation remain |
| Benchmark/fuzz/lifecycle owners | Measured numerical results, retained seeds and explicit joins | Workload/limits inventoried here; executable full-product producers/validators remain |
| Exact-commit receipt and readiness owner | Complete results bound to source, policy, tool, target and history | Stage 9 implementation; below-one-hour rule and fresh owner-supplied local security evidence remain mandatory |

Retain the current split of standalone vet, go test with vet disabled,
golangci-lint with duplicate govet disabled, and standalone pinned Revive covering
generated documentation/naming. Record/link validation and Markdown lint prove
different invariants and both remain required.

Matching producers may serve multiple validators: one test JSON stream can
support execution accounting and another applicable validator; one package/API
inventory can serve multiple consumers. Compiler/GOOS/architecture, CGO, flags,
fixture, selection/count, input/policy/tool and relevant history changes create
distinct contexts. A mutation cannot consume a clean candidate's result as its
own successful execution. Failed shared evidence fails every dependent result.

The final matrix remains both modules in six native target/compiler cells plus
two WSL cells. Separate preferred-compiler native race lanes enable CGO only for
instrumented work. The runtime and generator are separate modules; a root-module
test command alone cannot certify both. No global hook or security scanner was
changed. Repository CI stays separate from the forge-independent local scaffold.

## Current handoff

L1 pass 15 qualified Windows HTTP interruption and all ten defect controls.
Pass 16 qualified all seven native feasibility groups and compiler diagnostic
controls on all three native platforms, but its public SDK carrier fixture
still failed the close-state witness. Six SDK plants remain unexecuted. The
paired PLAN records the notification-admission cause and three continuation
options; its two-revision extension is proposed. L2/L3 remain dependent on a
passing L1.
This ledger and the verified setup can support later work, but no conformance,
benchmark, release matrix, receipt or v0.1.0 readiness is claimed.
