---
status: accepted
date: 2026-11-29
---

# Build a schema-driven MCP framework around the upstream Go SDK

## Context and Problem Statement

The owner requests a new, scoped shared Go library in `go-mcp-lib` that will
ultimately replace the MCP SDK integration currently assembled in `mcplib`.
It must provide an idiomatic, extensible Go API, use the latest stable MCP Go
SDK and MCP schema, support JSON v2, and make schema-driven generation a
primary architectural concern. The owner explicitly selected a **pure Go
generator**, as in `acp-go-sdk2`, on 2026-11-22. Python remains appropriate for
repository maintenance scripts, not the product generator.

This record establishes the accepted architecture and qualification requirements. It does
not authorize implementation, migrate consumers, or claim that the new
framework already passes runtime qualification. The original assessment
covered a scaffold without a Go module. Product source now exists; the
2026-11-24 completion audit below supersedes scaffold-only status statements,
while preserving the historical evidence and accepted requirements. The paired
[0002-PLAN-build-schema-driven-mcp-framework.md](0002-PLAN-build-schema-driven-mcp-framework.md)
was approved in its original form. The owner subsequently authorized R1 with
“resume r1”; R2–R5 await execution approval. Recheck evidence at execution.

### Evidence baseline and terminology

The following are observations as of 2026-11-22, not floating upgrade rules.

| Subject | Observed baseline | Evidence |
| :--- | :--- | :--- |
| New repository | Scaffold at `f0af2c50ce21b471b335cc9d2767f00b05a58fc5` | Local Git revision and file inventory |
| Existing integration | `mcplib` at `b4eac5280d785e2be47e057f3ac3ddca04535335` | `go.mod`, `server.go`, `hardened.go`, `schema/schema.go`, `hfsc/dispatch.go` |
| Reference framework | `acp-go-sdk2` at `a6495a56ddf2c2503b4613a2f91fb9ca400ef61a`, schema `1.31.0` | `schema/version`, generator source, JSON contract tests |
| Latest stable MCP Go SDK | `github.com/modelcontextprotocol/go-sdk v1.8.0` | [Official release](https://github.com/modelcontextprotocol/go-sdk/releases/tag/v1.8.0), marked Latest |
| Latest stable MCP protocol/schema revision | `2026-07-28` | [Stable specification](https://modelcontextprotocol.io/specification/2026-07-28), the destination of `/specification/latest` |
| JSON Schema dialect of selected MCP schema | Draft 2020-12 | `$schema` in the [immutable schema input](https://raw.githubusercontent.com/modelcontextprotocol/modelcontextprotocol/ac00313ff7f5e9f47b0e0d1ebdf9c0ad6411380b/schema/2026-07-28/schema.json) |
| Stable standard-library JSON v2 | Go 1.27 | [Go release notes](https://go.dev/doc/go1.27) and [migration guide](https://go.dev/doc/jsonv2-migration) |

There is no single independent “MCP Go schema version.” SDK module version,
MCP dated protocol revision, JSON Schema dialect, generator version, and this
library's own version are different identifiers. They must all appear in the
release manifest. ACP's schema version does not identify an MCP schema. The SDK v1.8.0 release
notes identify `2026-07-28` as its newest negotiated protocol revision, so the
proposed SDK and schema baselines agree at the version level. Behavioral
coverage still needs the qualification described below.

The selected immutable MCP schema is from upstream commit
`ac00313ff7f5e9f47b0e0d1ebdf9c0ad6411380b`, at
`schema/2026-07-28/schema.json`. A fresh download during this assessment was
181,976 bytes and contained 155 `$defs`. Its SHA-256 is:

```text
907dcebce6aaeb16c21421ffef8c207093d88b9442fee340658a99cacb06b551
```

These values identify the assessed bytes. They do not establish that every
constraint or method is implemented by the SDK. The specification's normative
requirements are based on its TypeScript schema and accompanying prose. Both
must be reviewed alongside the JSON Schema when creating behavioral mappings.

### Findings from mcplib

References in this subsection are repository-relative paths at the mcplib
revision above. They describe inspected code, not a complete security audit.

| Finding | Code evidence | Design consequence |
| :--- | :--- | :--- |
| The existing SDK dependency is `v1.6.1` | `go.mod` | Moving to `v1.8.0` requires a real integration qualification, not just a module edit |
| `MCPServer` holds a single mutable session and exposes the raw SDK server | `server.go`, `MCPServer`, `Serve`, `Session` | Use explicit connection handles and scoped request/session context; do not make a global last session the routing authority |
| Hardening mixes generic MCP concerns with application policy | `hardened.go`, `InternalWrapHandler`, orchestrator signal injection | Separate reusable middleware from orchestration-specific metadata and policy |
| Tool serialization is keyed by name in a package-global map | `hardened.go`, `toolMutexes`, `getToolMutex` | Scope admission to a server/registration; unrelated servers with the same tool name must not share a lock |
| Panic text and simple-handler errors can be returned to the client | `hardened.go`, panic recovery and `HardenedAddSimpleTool` | Use bounded, sanitized public errors and private diagnostic events |
| Schema derivation can silently substitute an open object | `schema/schema.go`, `Derive` recovery and serialization error branches | Registration must report schema errors; an invalid declaration must not widen accepted input |
| HFSC's exported logging contract names the old SDK logging type | `hfsc/dispatch.go:44`, `LogSession`, and chunk/finalizer calls | Do not export or regenerate deprecated logging symbols in the new framework |
| The simple tool helper marshals output into text as well as returning typed output | `hardened.go`, `HardenedAddSimpleTool` | Make text presentation explicit; measure duplicate serialization before choosing a convenience default |

The existing library also serves application concerns outside a generic MCP
framework. LLM providers, configuration wizards, application-specific signals,
and MagicTools backplane routing are not dependencies of the new core.

The earlier mcplib proposals remain separate review artifacts:
`mcplib/docs/decisions/0018-MADR-make-mcplib-the-canonical-mcp-sdk-surface.md`
and
`mcplib/docs/decisions/0019-MADR-modernize-hfsc-backplane-transfers.md`.
The new owner direction places the future shared MCP provider in `go-mcp-lib`.
This draft does not silently accept or rewrite those proposals.

### What ACP demonstrates and what must change

The reference is `acp-go-sdk2`, the repository identified above. Its generator
is a separate Go module under `cmd/generate`. The following comparison is
based on implementation, with documentation used for orientation.

| ACP mechanism and evidence | Assessment for go-mcp-lib |
| :--- | :--- |
| `cmd/generate/main.go:72` loads committed inputs, builds a model, renders, checks, then writes | Adopt the phase separation and refusal to publish invalid output |
| `internal/load/load.go`, `Definition`, parses a bounded schema vocabulary and rejects unmodeled object fields | Adopt explicit support accounting; build an MCP-specific vocabulary inventory instead of assuming this parser accepts MCP |
| `internal/model/protocol.go`, `Protocol`, holds behavior the schema does not express | Adopt a reviewed MCP semantics table with normative source references and tests |
| `internal/emit/file.go`, `goFile`, constructs Go ASTs and formats output | Adopt Go AST emission and `go/format`; keep language generation separate from protocol modeling |
| `internal/output/check.go`, `Check`, checks generated code with handwritten code and tests, including selected cross-platform compilation | Adopt integrated compile checks; the exact supported platform matrix must be stated by this project |
| `internal/output/write.go:23`, staging followed by sequential rename | Preserve prepublication validation, but do not call this a multi-file atomic transaction; design interruption detection and recovery |
| `main_test.go`, `TestGeneratedFilesUpToDate`, compares rendered bytes and generated file inventory | Adopt deterministic regeneration and stale-output detection |
| `json_v1_pin_test.go` pins HTML escaping and sorted map keys using `encoding/json` | ACP is a v1 JSON compatibility reference, not proof of JSON v2 parity |
| `json_parity_test.go` exercises encodings and round trips | Adopt fixtures, supplemented by raw-byte validation that detects duplicate members and omitted/null differences |
| Handwritten `connection.go`, `middleware.go`, `observer.go`, and `acptest/` complement generated bindings | Adopt separation of runtime policy, observations, and test utilities; continue delegating MCP execution to its upstream SDK |

The ACP loader has ACP-specific fields such as `x-side`, `x-method`, and
`x-deserialize-*`. Its inspected `Definition` does not model `maxItems`, which
appears in the MCP schema. Reusing its loader unchanged would therefore fail
or require semantic changes. ACP's schema version and extension fallback
rules must not be transferred into MCP as if they were protocol requirements.

A targeted existing test was executed in ACP's generator module:

```text
go test . -run '^TestGeneratedFilesUpToDate$' -count=1
ok  github.com/maccavelli/acp-go-sdk2/cmd/generate  0.705s
```

This proves current regeneration matches ACP's committed output for that
case. It does not prove MCP schema compatibility, full ACP conformance, or
JSON v2 behavior. No full ACP suite was run for this draft.

ACP's repository license is Apache-2.0. Architectural reuse is the initial
approach. Any later source reuse must retain applicable notices and record
provenance; the PLAN must inspect the exact files being transferred.

## Decision Drivers

* Make the generator a maintainable product subsystem with explicit inputs,
  semantics, outputs, diagnostics, compatibility, and failure behavior.
* Offer a canonical public Go API without creating a competing MCP protocol
  runtime that must independently track every upstream transport fix.
* Enforce schema contracts at actual public and wire boundaries, with evidence
  that cannot pass merely because generator and tests share the same mistake.
* Support stable standard-library JSON v2 with explicit wire semantics.
* Keep application-specific transport extensions, storage, identity policy,
  and process supervision out of the minimal dependency closure.
* Preserve cancellation, bounded resource use, concurrency isolation, and
  observable failures without logging sensitive payloads by default.
* Permit future extensions through documented interfaces and schema inputs,
  without Staticcheck exceptions or deprecated public SDK symbols.
* Optimize using reproducible measurements and workload limits, not assumed
  benefits from code generation or a different codec.

## Considered Options

* A generated, schema-governed framework composed with the upstream MCP Go SDK.
* A thin package of SDK aliases and handwritten convenience wrappers.
* A fully generated independent MCP SDK and transport implementation.
* A maintained fork of the upstream SDK with generator and JSON v2 changes.

## Decision Outcome

Chosen option: “A generated, schema-governed framework composed with the
upstream MCP Go SDK”, because it gives the generator responsibility for
contracts and API completeness while retaining upstream ownership of protocol
execution. The owner selected all six recommended design decisions on
2026-11-22, following the earlier pure Go generator decision. Those selections
are recorded below. The later qualification amendment resolves G08, G20, and
G21 with executable probe results and a concrete acceptance contract. The
owner accepted the completed design on 2026-11-23. The original PLAN was
approved and Stage 0 investigation authorized on 2026-11-24. Implementation
subsequently landed, but the completion audit found unmet Stage 0–6 exits.
The owner selected repair option A; the detailed repair PLAN amendment is
presented for review before execution. This does not reopen accepted D/G/CI
policies or certify the existing implementation.

| Date | Owner ruling | Scope |
| :--- | :--- | :--- |
| 2026-11-23 | Accepted — “mark the madr as accepted” | Architecture, selected dependencies, qualification resolutions, and numerical acceptance contract; no PLAN execution authorization |
| 2026-11-23 | Acceptance reaffirmed; PLAN approved; wait for instructions | No implementation execution authorized |
| 2026-11-24 | Acceptance reaffirmed; PLAN approved; proceed to Stage 0 | Stage 0 investigation and execution evidence authorized; stages 1–10 not authorized |
| 2026-11-24 | B01 Option A — qualify the existing SDK integration | Approved source investigation and scratch proof under existing pins; preserve feature coverage, no deprecated API exposure or lint suppression, and SDK-owned dispatch |
| 2026-11-24 | Post-audit option A — “do A repairs” | Prepare the existing pair's repair amendment and acceptance ledger for review before execution; preserve the accepted contract and keep Stage 7 behind prerequisite requalification |

### Owner decisions recorded on 2026-11-22

The owner instructed “for decisions, follow recommendations” in response to
the six decision prompts. Each prompt presented three alternatives; the selected
recommendations and their acceptance evidence are recorded here.

| ID | Decision | Owner ruling and acceptance evidence |
| :--- | :--- | :--- |
| D01 | Public API | decided — owned server/client/connection handles with reviewed upstream data-type aliases; API inventory checks inherited methods and transitive signatures, with compile and serialization contract tests |
| D02 | JSON v2 release guarantee | decided — native v2 for owned types plus strict raw-JSON checks across every supported transport before lossy decoding; captured-frame adversarial tests must pass before the first stable release; G08 is resolved by the qualification amendment and companion report |
| D03 | Generator exposure | decided — supported CLI with a modular internal pure Go engine; CLI contract and import-boundary tests; public embedding is deferred |
| D04 | Runtime validation | decided — qualify the SDK-aligned validator behind an internal adapter, implement required semantic checks explicitly, and replace the validator if qualification establishes unsupported requirements; vocabulary and independent validation fixtures; G21 qualification selects the replacement documented below |
| D05 | Performance acceptance | decided — measure representative workloads before proposing numerical latency, allocation, memory, and cancellation budgets for approval; reproducible equivalent-workload benchmarks; G20 now has measured baselines and numerical implementation budgets below |
| D06 | Transport stability | decided — qualify both stdio and Streamable HTTP before declaring the framework stable; transport contract, lifecycle, limit, and strict-JSON tests on both paths; HTTPS remains unnecessary for subprocess artifact retrieval |

These decisions authorize recording the selected architecture. They do not
constitute implementation PLAN approval or an instruction to execute it.

### Scope and ownership

Start with one runtime Go module and a separate pure Go generator module,
following ACP's dependency separation. The generator operates on checked-in
inputs and produces committed Go artifacts. Consumers building the runtime
library require neither the generator nor Python. Use the configured canonical
remote to establish the module import path when implementation is authorized.

| Proposed surface | Responsibility | Boundary |
| :--- | :--- | :--- |
| Root package | Server/client construction, typed registration, lifecycle, options, common errors | Delegates execution to upstream SDK; no application globals |
| `protocol` | Reviewed aliases for modern upstream types, method/version identifiers, generated contract inventory | No handwritten duplicate of the entire SDK type system |
| `schema` | Embedded pinned schemas, compiled validation, declaration diagnostics | Never silently weaken a schema |
| `codec` | JSON v2 handling for library-owned values, raw JSON checks, documented boundary options | Does not claim to replace upstream private codecs |
| `extension` | Typed namespaced method registration, negotiation requirements, owned DTOs | Requires explicit support and cannot shadow standard methods |
| `transport` | Bounded upstream stdio/HTTP assembly and lifecycle configuration | TLS and authentication configuration remain explicit application inputs |
| `mcptest` | In-memory connections, raw recording, replay, schema assertions, failure injection | Test-only imports do not enter normal runtime packages |
| `cmd/mcpgen` | Pure Go generator CLI and internal engine packages | Separate module; not imported by runtime |

Names are proposed API boundaries, not promises to create every package before
there is a cohesive implementation. Keep generator IR and SDK adapter details
internal until a real external use case requires a public contract.

Expose standard SDK types through generated, reviewed aliases where identity
matters. Go aliases retain upstream type identity and inherit its methods;
they cannot gain local methods. Do not copy an upstream struct solely to add
codec hooks. Use separately owned types for extensions and framework policy,
and explicit conversions where required. This accepts some upstream API
coupling. An SDK upgrade must pass API comparison and compile tests before it
is promoted into a library release.

Review the full method set before generating an alias. Aliasing a session or
client can expose deprecated methods even when the alias declaration itself
uses a modern symbol. Prefer owned server/client/connection handles and narrow
modern interfaces for these runtime objects. Alias suitable data types only
after checking their fields and inherited methods. API inventory checks must
inspect transitive signatures as well as direct imports.

The canonical API must cover advertised features. An explicitly named upstream
accessor may support integration needs, but operations performed through that
accessor are outside framework enforcement unless separately intercepted and
qualified. Document this boundary and test it. A façade cannot guarantee its
policies for arbitrary direct upstream calls.

### Dependency and release policy

Proposed initial baseline:

* MCP SDK `v1.8.0`, exact module version with normal `go.sum` verification.
* MCP `2026-07-28`, immutable schema commit and digest above.
* Go `1.27.0` minimum for stable `encoding/json/v2` and `encoding/json/jsontext`.
  The qualification matrix includes the minimum supported release and the
  selected patched 1.27 toolchain. Older Go compatibility is out of scope.
* Standard-library Go for the generator engine initially. Use the Go command
  for module-aware compilation rather than building a replacement importer
  for every module-resolution case.
* D04 qualification found that `github.com/google/jsonschema-go v0.4.3`
  cannot enforce the selected lossless-number contract. Use
  `github.com/santhosh-tekuri/jsonschema/v6 v6.0.3` behind the internal
  canonical-validation adapter, with local reference resolution and explicit
  semantic format checks. The SDK retains its own transitive validator;
  validate raw inputs before delegation and do not reuse rounded projections.
  `github.com/yosida95/uritemplate/v3 v3.0.2` supplies the qualified template
  parser. The evidence report retains the exact diagnostic dependency graph.

“Latest” means checked at a release decision. Normal generation and application
startup never resolve floating tags, fetch schema URLs, or auto-upgrade SDKs.
Keep a manifest containing source URLs, revisions, SHA-256 digests, schema
dialect, SDK version, generator format version, toolchain, semantic mapping
revision, and generated file hashes. Extension schemas have independent
identifiers and digests. Include licenses with vendored inputs.

The rejected SDK-aligned candidate documents differences from ECMA-262 regular
expressions and does not validate `format` or content keywords. These are material limits,
not proof that every such annotation requires assertion. Required semantic
checks belong in the protocol mapping or a qualified validator implementation.
Do not silently turn a documented limitation into a standards-compliance claim.
See the [versioned validator documentation](https://pkg.go.dev/github.com/google/jsonschema-go@v0.4.3/jsonschema).

### Generator engine architecture

The pure Go engine uses independent, testable packages for acquisition,
loading, reference resolution, modeling, SDK mapping, emission, qualification,
and publication. The CLI wires them together. Expected errors carry source
URI, JSON Pointer, phase, and actionable reason. Stable diagnostic codes allow
tests and editor integration without matching prose.

#### Inputs and acquisition

An explicit update command fetches candidate schemas and records immutable
provenance. Loading consumes only a manifest and local files. Resolve references
against a bounded, allowlisted local registry. Refuse missing references,
network resolution, path traversal, duplicate JSON members, invalid UTF-8,
and malformed schema syntax before modeling.

Represent recursive references as graph edges. Do not recursively expand them
into an infinite tree. Bound source size, graph nodes, resolution depth, and
diagnostics, with configurable development limits and clear failure messages.
An acquisition result is a candidate until schema diffs, semantic mappings,
SDK capability checks, generated API diffs, and contract tests pass review.

#### Lossless schema model and protocol semantics

Preserve required/optional membership separately from nullability and Go zero
values. Retain constants, enum membership, unions, compositions, references,
object openness, numeric bounds, collection bounds, documentation, annotations,
and provenance. Do not flatten `oneOf` into `anyOf` or intersect `allOf` by
simply overwriting duplicate field names.

Generate a keyword inventory from inputs. Every encountered keyword is marked
as enforced, delegated to a qualified validator, annotation-only under the
selected dialect, or unsupported. Unsupported assertion behavior blocks output.
The engine need not claim to implement every possible JSON Schema vocabulary,
but it must cover all assertions in its pinned inputs and explicitly supported
extension schemas. Distinguish a closed enum from an explicitly extensible
value space; preserve unknown data only where the contract permits it.

A versioned semantic mapping supplies facts that JSON Schema does not fully
encode: direction, method name, capability requirements, request metadata,
result completion, subscription lifecycle, retry safety, cancellation, and
error mapping. Each rule names a normative specification section, relevant
schema pointer, SDK symbol, and an independent contract fixture. A missing or
unmatched rule is a generator error, not a warning that silently drops behavior.

#### SDK mapping and generated output

Map every stable schema definition to one of these explicit dispositions:

* An upstream public type with generated compile-time and serialization checks.
* A library-owned extension or convenience type with explicit conversion rules.
* A validation-only schema definition with no useful exported Go type.
* An unsupported capability that blocks release if it is advertised or required.

Generate reviewed aliases, method/capability registries, declaration checks,
validation adapters, owned DTOs and JSON hooks, documentation tables, fixture
scaffolding, and an API/coverage manifest. Do not generate a second standard
JSON-RPC dispatcher or duplicate the SDK's transport state machine.

A successful Go compile is insufficient evidence of a correct mapping. A Go
field can exist while omitting a required discriminator or encoding null where
the schema requires an array. Validate serialized representative values against
pinned schemas and inspect actual request/result frames.

#### Go emission and compile validation

Use `go/ast`, `go/token`, and `go/format`, following ACP's separation between
model and emitter. Stable name resolution detects collisions with keywords,
handwritten exports, methods, file names, and platform-specific sources.
Generated comments retain source pointers and deprecation annotations, but
deprecated SDK APIs are excluded from the modern public surface.

Render all outputs before modifying destinations. Compile the candidate tree
with its handwritten implementation, internal and external tests, and selected
build configurations using module-aware Go commands and a scratch tree or
overlay. Qualify Darwin/arm64, Linux/amd64, and Windows/amd64 initially; compilation
is distinct from execution on those hosts. Add other targets only with evidence.

#### Deterministic publication and recovery

Normal generation has no network access. Preflight requires the selected Go
toolchain and verified module dependencies to be available locally. Compilation
must not trigger automatic toolchain or module downloads; missing prerequisites
produce a diagnostic and belong to an explicit setup/update operation.
Output ordering, formatting, source identifiers, and file names are deterministic. Exclude timestamps and local
absolute paths. A second generation must produce identical bytes and inventory.

Acquire an exclusive generation lock. Stage and validate the complete candidate
set, compare existing owned files against their manifest hashes, and refuse to
overwrite unexpected manual edits. Rename changed files, remove only manifest-
owned stale outputs, and publish the new manifest last. Record a journal before
replacement so an interrupted run is detectable and can restore or complete
from verified staged data. Never describe sequential per-file renames as an
atomic multi-file commit. `check` and release gates must reject a mixed tree.

Unchanged files retain their bytes and modification times. Permission failures,
disk exhaustion, cancellation, stale locks, symlink escapes, and failed renames
must produce explicit diagnostics and preserve recoverable state. Recovery must
not erase handwritten files or unrelated uncommitted changes.

#### Proposed command surface and extension model

| Command under the pure Go `mcpgen` CLI | Contract |
| :--- | :--- |
| `inspect` | Print provenance, vocabulary coverage, SDK mappings, and unsupported features |
| `check` | Render/qualify in scratch and compare bytes and inventory without changing tracked output |
| `generate` | Publish verified output from pinned local inputs |
| `diff` | Compare schema semantics and public API impact between two manifests |
| `update` | Fetch an explicitly identified candidate and produce a reviewable change |
| `recover` | Diagnose and complete or restore an interrupted publication using its journal |

Owner clarification, 2026-11-26: `--manifest` on `inspect`, `check` and
`generate` selects the complete independently pinned generation profile,
defaulting to `schema/generation-profile.json`. It does not select the output
ownership manifest. Other commands retain their command-specific inputs.

| Profile selection state | Outcome and acceptance owner |
| :--- | :--- |
| Default or explicitly selected reviewed generation profile | decided — verify the profile and every member before emission; `TestRepairA14CLI` |
| Missing, malformed, unreviewed, escaping or aliased selected profile | decided — fail without output mutation; `TestRepairA14CLI` |

The engine has internal typed interfaces for source loading, reference lookup,
semantic rules, SDK mapping, and emission. Add extension packs as versioned
schema-plus-mapping inputs. Do not use dynamically loaded Go plugins or execute
code supplied by schema documents. A public embeddable generator API is deferred
until internal contracts are stable; pure Go implementation does not require
prematurely exporting every engine interface.

### JSON v2 contract and limits

Go 1.27 provides stable `encoding/json/v2`. Its documented defaults differ from
v1, including rejection of duplicate names and invalid UTF-8 and different
nil collection encoding. The new framework should use native v2 APIs for its
owned serialization paths and generated types, with explicit field semantics.
See the [standard package documentation](https://pkg.go.dev/encoding/json/v2).

Use streaming marshal/unmarshal interfaces where useful, but qualify all calls
that actually dispatch to those interfaces. Required arrays must be emitted
as arrays, and absence, null, empty, and zero must remain distinct where the
schema distinguishes them. Use a presence representation only for types that
need those distinctions. Preserve numbers without a blanket float64 conversion.
Unknown member handling follows object openness and explicit extension rules.

The upstream SDK v1.8.0 source `internal/json/json.go` imports
`github.com/segmentio/encoding/json` and configures case-sensitive matching.
Changing this library's imports cannot replace that private decoder. Standard
Go v1/v2 interoperability also does not prove interoperability with a third-party
codec. Aliases of upstream types cannot add new local JSON methods.

Consequently, JSON v2 support has three separately measured contracts:

| Boundary | Proposed ownership | Required evidence |
| :--- | :--- | :--- |
| Owned extension DTOs and library data | Native v2 serialization, generated hooks where needed | Direct v2 encode/decode, presence and discriminator tests |
| Upstream SDK values passed through framework API | Preserve upstream type identity and custom serialization | Cross-codec fixtures for content unions, raw values, nils, numbers, and custom methods |
| Actual stdio and HTTP MCP messages | SDK execution plus framework validation at accessible boundaries | Captured wire bytes and adversarial transport tests; do not infer coverage from standalone codec tests |

Under D02, strict raw JSON checks must run before lossy decoding across every
supported transport before the first stable release, including duplicate-name
and invalid-UTF-8 rejection. Application-owned tool
arguments and extension payloads can be validated where raw bytes are available.
For complete transport frames, implementation must demonstrate a supported
upstream interception point or a bounded framing wrapper that preserves the
transport contract. If such interception cannot be qualified, the stable
release is blocked. Record the failure and return to architectural review;
do not silently weaken D02 or omit a D06 transport. Replacing the upstream
runtime solely to claim v2 everywhere is not authorized by this decision.

Defaults deserve their own contract. JSON Schema's `default` annotation is not
an instruction to mutate every input. Preserve upstream tool defaulting behavior
only where the framework explicitly adopts and tests it; do not have generator,
validator, and codec each apply potentially different defaults.

### Runtime API, safety, and extensibility

Offer typed tool registration with schema diagnostics before serving, explicit
structured output and text presentation, resources and resource templates,
resource links, prompts, discovery, pagination helpers, and supported progress,
cancellation, subscriptions, and elicitation surfaces. Generate the exact
availability matrix for the selected revision. Optional protocol extensions
require explicit configuration and capability negotiation; their mere presence
in generated code must not advertise support.

Use `context.Context` as the first parameter for operations that can block.
Return errors for invalid user configuration and registration. Separate
protocol errors, tool execution failures, transport failures, cancellation,
and internal faults, with `errors.Is`/`errors.As` support where meaningful.
Do not convert arbitrary programmer panics into successful registration. A
narrow adapter around an upstream panic-based registration API requires tests
and must only convert expected declaration failures.

Keep configuration immutable after construction unless a documented concurrent
registration API is used. Scope middleware, quotas, mutexes, caches, and lifecycle
state to the owning server/client/connection. Cancellation must reach admission
waits, handlers, stream operations, and shutdown. A bounded shutdown cannot
forcibly stop an arbitrary handler that ignores its context; report that failure
and test it. Own and document who closes readers, writers, and child processes.

Provide composable receiving/sending middleware and an observation interface
with operation, duration, byte counts, outcome, and correlation information.
Default observations exclude payload bodies, credentials, raw URLs with secrets,
and panic values. Avoid a mandatory telemetry vendor dependency. Do not impose
an implicit global environment switch for semantic behavior.

Protocol policy is modern-only for this project. Server version restriction
and client connection setup must be tested against unwanted negotiation and
fallback. SDK `ServerOptions.SupportedProtocolVersions` narrows support, but
its source explicitly retains behavior for legacy `initialize` requests.
Setting that option alone does not prove that legacy traffic is rejected.
Generate and qualify the policy at actual sending/receiving boundaries.

Bound frames, nesting, in-flight work, queues, and cache memory. Expose
configuration with validated ranges. Admission overflow must have a documented
error or backpressure behavior. Do not automatically retry non-idempotent tool
calls. Caches must isolate identity, authorization changes, and expiry and have
bounded retention. Disable optional caching until that behavior is qualified.

### Artifacts and large transfers

The core provides standard MCP resource links and resource operations. The
preferred artifact integration remains a resource link followed by bounded
parts over an existing subprocess stdio connection. It must not introduce an
HTTPS listener or certificate distribution as a prerequisite for local artifact
retrieval. Resource identity, authorization, expiration, cache behavior, byte
ranges, and part sizing need integration tests before deployment.

The library's extension surface should support later modernized HFSC use cases,
including server-to-server backplane transfers that avoid chat context. The
previous owner requirements of at most 50 MB per file and concurrency 3 remain
workload requirements for that future integration. The exact byte definition of
50 MB and concurrency scope must be resolved in its transfer design. A new HFSC wire protocol, storage subsystem, and MagicTools routing service
require a separate workload decision and remain outside this core proposal.

No deprecated logging adapter and no Staticcheck exception is proposed. The
new extension system uses modern SDK symbols and explicit capability contracts.
Compatibility with legacy MCP servers is out of scope, as already directed by
the owner. Existing consumers are not changed in this work.

### Performance and dependency discipline

Measure generation load/resolve/model/emit/check time separately, including
cold and warm runs. Measure runtime allocations, throughput, latency, retained
memory, cancellation latency, and slow-peer behavior for small tool calls,
large structured output, resource parts, and concurrent extensions.

Compare equivalent validated workloads using upstream SDK directly and the
framework. Compare codecs using equivalent semantics; a faster path that skips
required validation is not an improvement. Register and compile schemas once
where possible, cache by immutable identity with bounded lifetime, and avoid
repeated generic JSON round trips. Buffer pools require maximum retained sizes
and ownership tests. Start without unsafe conversions or unbounded pooling.

The qualification amendment below supplies measured boundary costs and numeric
acceptance budgets. The extra checks cost time; no speedup is claimed. The
implementation must meet the frozen budgets without dropping correctness
checks. JSON v2 and generation are capabilities, not evidence of an automatic
performance improvement.

### Migration and release sequence

The first usable release must include the generator, pinned inputs, standard
API coverage, JSON v2 boundary tests, and runtime contract harness. Begin with
a pre-v1 library release until the API and workload contracts are qualified.
Under D06, both stdio and Streamable HTTP must pass qualification before the
framework is declared stable; qualifying stdio alone is insufficient. D02's
strict raw-JSON guarantee applies to both. Freeze generator manifest/IR format
versions separately from library semver.

A later approved migration can move mcplib's generic MCP assembly to imports
of this library, then integrate MagicTools as a real workload. Remove duplicated
wrappers only after replacement behavior is tested. This draft does not require
moving unrelated mcplib packages, retaining its deprecated public signatures,
or updating all consumers together. Rollback is a dependency-level return to
the prior integration; no persistent data migration is proposed here.

Before Go source is staged, require `gofmt`, `go vet`, appropriate package tests,
and pinned `golangci-lint` with Staticcheck enabled for every new module. No
SA1019 suppression is accepted. CI must run generator drift, API compatibility,
raw-wire contracts, schema qualification, race/leak checks, and the documented
platform matrix. Heavy runs use the repository's fleet host and queue policy.
Exact lint/tool versions and executable gate commands belong in the PLAN.

### CI/CD owner ruling — 2026-11-24

The owner reviewed
[0009-REPORT-cicd-standardization-assessment.md](../reports/0009-REPORT-cicd-standardization-assessment.md)
and selected D1 A and D3 C. Extend the existing Python 3.12+ standard-library
gates behind a thin Makefile, sharing the functional gate contract across queued
native fleet hosts and GitHub. Retain both modules, both pinned Go versions and
Linux/amd64, Windows/amd64 and Darwin/arm64, with CGO-free baseline builds/tests
and separate qualified race instrumentation.

Local test receipts are reusable for less than one hour, only for the exact
outgoing commit and unchanged policy/tool/input identities. Each push needs fresh
successful local vulnerability evidence. Disclosure guards and security scans
remain owner-managed locally; test-receipt integration preserves them without
installing or reconfiguring scanners or guards.

For D2, the owner reports changing the repository to public and excludes GitHub
enforcement. Branch protection, rulesets, required-check configuration, visibility
changes and plan upgrades are out of scope. GitHub functional CI remains required;
its summary reports failures without administering merge/push restrictions. This
supersedes the report's original enforcement proposal and 24-hour recommendation.

These are decided policy states, not claims of implemented tests. Named cases map
to Stage 9 in the paired PLAN.

| ID | Input or state | Ruling and acceptance case |
| :--- | :--- | :--- |
| CI01 | Local Make or GitHub invocation | decided — shared Python gate contract; `TestCI01SharedGateContract` verifies selection and failure propagation |
| CI02 | Native tuple, compiler or CGO mode differs from policy | decided — reject wrong/missing coverage; `TestCI02NativeMatrix` verifies six baseline combinations, both modules and separate preferred-version race results |
| CI03 | Complete unchanged exact-commit receipt below 3,600 seconds old | decided — permit reuse only with fresh local vulnerability evidence for this push; `TestCI03FreshReceipt` verifies positive reuse |
| CI04 | Missing, malformed, altered, future, expired or mismatched receipt | decided — reject; age at least 3,600 seconds requires new preflight; `TestCI04ReceiptRejection` covers boundary times, identity changes and every outgoing ref tip |
| CI05 | Fresh owner-managed local vulnerability evidence absent or unsuccessful | decided — reject local push qualification; no scanner/guard installation or GitHub scan jobs; `TestCI05LocalSecurityBoundary` verifies evidence consumption and preservation of disclosure behavior |
| CI06 | GitHub matrix failure, cancellation, missing result or unexpected skip | decided — final CI summary fails; `TestCI06CISummary` proves incomplete results cannot pass |
| CI07 | Concurrent fleet runs, queue/transfer failure or cancellation | decided — serialize heavy work per host, bound waits, retain failures and clean up owned resources; `TestCI07FleetLifecycle` verifies contention and interruption |
| CI08 | GitHub protection, required checks, visibility or billing administration | out of scope — explicit owner ruling; not an acceptance blocker |

### Local scaffolding ownership and scope — 2026-11-24

The owner names the dedicated skill `local-cicd-scaffolding`. This replaces the
previous conversational working name; no existing skill installation has been
renamed. The skill owns reusable local acceptance, validation, tests and gates
through pre-push readiness. It is forge-neutral: its instructions, references,
templates, configuration, defaults and tests contain no forge-specific policy or
integration. It neither configures nor participates in upstream CI/CD, pushes,
publishes, deploys, creates tags, or administers remote services.

`workspace-scaffolding` retains the agent instruction files, harness pointers,
documentation layout, records tooling, Markdown configuration and line-ending
baseline. `local-cicd-scaffolding` composes those existing checks into the local
gate graph without taking over their templates. The fleet host-selection skill
retains host inventory and exclusive heavy-run scheduling. Existing global hooks
and owner-managed disclosure/security tooling retain their ownership; the new
skill provides local verification entry points and evidence adapters, not a
replacement hook installation or scanner policy.

Maintain the dedicated skill in the canonical fleet skill library. Repositories
receive versioned, reviewable local tooling and an explicit repository profile;
running their gates must not depend on an installed agent skill. Extend a sound
existing runner rather than introducing a second implementation. Use a thin
Makefile over Python 3.12+ standard-library orchestration, with subprocess argument
lists, explicit environments and native Windows support. Store pins and policy in
local machine-readable files; never derive them from upstream configuration or
require an upstream forge account, service, credential or API for local
verification. SSH access to development hosts is a separate local fleet concern.

#### Local runner environments and CGO isolation

Use the existing fleet host-selection and execution interfaces for remote runners
over SSH. Resolve host aliases and the selected WSL distribution from the private
fleet inventory, not committed hostnames or addresses. Use non-interactive key
authentication with bounded connection timeouts. Run session-local work directly
through the local heavy-run queue, without an SSH connection back to this Mac.

| Runner role | Platform | Execution and required coverage |
| :--- | :--- | :--- |
| Native Windows laptop | Windows 11, `windows/amd64` | SSH to the laptop; native Windows Go processes for baseline builds/tests and qualified race tests. |
| WSL on that laptop | Linux, `linux/amd64` | Enter the configured distribution through the same laptop SSH connection; additional Linux baseline builds/tests, recorded separately from native Windows and the standalone Linux host. |
| Session Mac | macOS, `darwin/arm64` | Local execution through the queue; baseline builds/tests and qualified race tests. |
| Standalone Linux host | Owner-specified Ubuntu 26, `linux/amd64` | SSH to the host; baseline builds/tests and qualified race tests. |

These platform descriptions are the owner's requested profile, not fresh host
probe results. Verify actual OS/distribution, architecture, toolchain and required
tools before qualification. Require both modules and both pinned compiler versions
on all four environments: six native baseline cells plus two additional WSL
baseline cells. WSL never substitutes for Windows or the standalone Linux host.
Use preferred-version race runs on the three native targets. The current fleet
policy excludes WSL from race execution pending separate requalification; it
remains a required CGO-free baseline environment here.

Use `pick-host` and `run-on-host` with platform/environment selection for remote
work, and `run-heavy` for session-local heavy work. Pin required environment roles
rather than accepting whichever Linux runner happens to be least loaded. Windows
and all its WSL distributions share one physical-machine queue; their heavy runs
must not overlap. Independent physical hosts may run concurrently. If routing
cannot express a required role, report incomplete qualification rather than
substitute an environment or bypass the queue. Record snapshot identity and
per-environment results; an unreachable or failed required runner is not a pass.

Set `CGO_ENABLED=0` explicitly for every non-race Go operation: preparation that
builds Go tools, generation, module checks, vet/lint, ordinary tests, fuzzing,
benchmarks, conformance, example/consumer builds and all deliverable builds.
Propagate that environment to child Go processes instead of inheriting host
defaults. Only a separately identified `go test -race` invocation and its
race-instrumented compilation may set `CGO_ENABLED=1`, after checking the native
C toolchain. Ordinary Go builds launched by a race test's fixtures must explicitly
restore CGO off. Do not toggle a global environment or persist `go env -w` state.
Keep race artifacts distinct from CGO-free output and prevent their promotion as
ordinary build evidence. Validate effective CGO mode per command, retain build
settings as artifact evidence, and reject a non-race command with CGO enabled.

#### Complete local standards inventory

Inventory every existing gate and accepted repository requirement before applying
the scaffold. Preserve a coverage ledger mapping each requirement to its command,
module, target, required inputs, acceptance case and failure control. A capability
may be inapplicable only with a recorded reason; a missing implementation remains
incomplete. Repository-specific thresholds, fixtures and product contracts stay
in the repository profile rather than becoming universal fleet defaults.

| Area | Required local scaffold capability |
| :--- | :--- |
| Acceptance and traceability | Reconcile accepted MADR/PLAN cases, required test IDs, module/target inventory and gate dependencies; reject missing obligations and false completion claims. |
| Preparation and reproducibility | Explicit preparation of pinned tools, dependencies and fixtures with integrity verification; offline checks afterward; readonly module resolution; independent root/nested-module checks and separately declared workspace checks. |
| Pre-add and static checks | Non-mutating formatting checks, vet, pinned lint including generated and platform-specific code, deprecation checks and supported modernization checks; cover added, changed, renamed and deleted files and changed generator inputs. Keep formatting/fix commands explicit. |
| Module and dependency contracts | Validate module inventory, tidy diffs, approved dependency closure, compiler floors, build tags, experiments, tool versions and product CGO policy. |
| Functional and integration tests | Fresh unit, integration, lifecycle, filesystem, subprocess, transport, cancellation, concurrency and error-contract tests where applicable; reconcile terminal results and intentional exclusions. |
| Native platform qualification | Queue native Linux/amd64, Windows/amd64 and Darwin/arm64 runs for this Go profile, across minimum/preferred compiler pins and every module; CGO-free baselines, independent external consumers and separate qualified race instrumentation. |
| Generated and public contracts | Check deterministic regeneration, byte/hash/ownership drift, schema and fixture provenance, API signatures/aliases and external-consumer compatibility against an explicit applicable baseline. |
| Conformance and examples | Invoke repository-owned protocol/behavior qualification, executable examples, documentation/code parity and fixture validation where present. |
| Fuzz, leaks and performance | Inventory fuzz targets, run bounded campaigns with retained seeds, exercise leak/lifecycle checks and collect complete benchmark samples; enforce repository-approved coverage and performance budgets without inventing fleet-wide thresholds. |
| Documentation and local disclosure | Invoke records/index/link checks, Markdown lint and existing local disclosure/security checks or evidence consumers; preserve owner-managed tools and private configuration. |
| Gate verification | Test orchestration and parsers; observe every new gate fail on deliberately broken scratch inputs; reject missing tools, empty selections, malformed results, timeouts and unexpected skips. |
| Fleet lifecycle and efficiency | Use immutable snapshots and verified transfers, exclusive per-host heavy-run queues, bounded waits, cancellation, owned-resource cleanup and retained logs. Reuse verified build/download caches; never substitute cached test results for required execution. |
| Pre-push readiness | Bind complete evidence to candidate commits, every applicable outgoing ref tip, policy/tools/inputs, native results and timestamps; reject stale, changed, incomplete or unsuccessful evidence. Expose verification without performing a push. |

These capabilities consolidate the local practices assessed in
[0009-REPORT-cicd-standardization-assessment.md](../reports/0009-REPORT-cicd-standardization-assessment.md):
ACP's module/toolchain coverage, TUI's module inventory and local tooling, LLM
provider's isolated checks and semantic gates, and selfupdate's deliberate-failure
controls. Their current implementations are evidence to assess, not templates to
copy unchanged. The completion-audit findings in
[0011-REPORT-pre-stage-7-completion-audit.md](../reports/0011-REPORT-pre-stage-7-completion-audit.md)
remain failures to repair, not accepted scaffold behavior.

#### Streamlined checks with complete coverage — 2026-11-24

The owner requires necessary local checks without duplicate tooling runs or
redundant scans. The source assessment is
[0012-REPORT-local-gate-duplication-assessment.md](../reports/0012-REPORT-local-gate-duplication-assessment.md).
Use one explicit execution graph per repository. Make targets, pre-add adapters
and preflight select shared obligations; an aggregate must not recursively run
another aggregate's already-requested checks. Assign each obligation a canonical
producer and allow several validators to consume its identified result.

Maintain both an obligation-to-check ledger and an analyzer ownership ledger.
Reconcile package/module coverage, generated/test-file inclusion, compiler,
GOOS/GOARCH, tags, experiments, CGO/workspace mode, fixtures, dependency inputs,
baseline/history, repeat counts, coverage scope and relevant host environment
before treating executions as equivalent. Similar tool names or overlapping
diagnostics are insufficient. Keep distinct predicates and required execution
variants; the four environments, both compiler versions and separate race runs
remain required. Do not remove a stronger check in favor of a weaker duplicate.

Execute equivalent leaves once per qualification run, including concurrent or
aliased requests, and propagate their result to every dependent obligation.
Separate expensive producers from consumers: test events and coverage artifacts
feed summaries and budgets without hidden reruns; a shared file/module inventory
feeds independent validators. Share matching clean self-test baselines and
prepared inputs, but give every deliberately broken fixture its own identity and
required execution. Preserve explicit non-mutating formatter, standalone build,
external-consumer and product-specific contracts where no equivalent exists.

Result reuse requires complete semantic identity and the approved freshness
policy. Reuse across separate invocations must not silently rely on successful
timestamps or the Go test result cache. Keep exact-commit receipt and fresh local
security requirements; pre-commit results cannot automatically certify a later
commit. Changes invalidate dependent results; an unknown dependency selects the
full applicable graph. Source-only checks may have a single execution owner,
while platform-sensitive tooling tests retain their native requirements.

Record each requested obligation, its producer/context, execution or reuse reason,
wall time, queue wait, preparation/transfer cost and overall critical path. Require
zero unexplained duplicate leaves and an unchanged acceptance inventory. Claim a
speedup only from before/after measurements on comparable inputs, hosts and cache
conditions. The skill must assess each repository's real call graph rather than
install every known checker and compound the existing duplication. Any analyzer
relocation or selective execution needs equivalence and invalidation proof before
adoption; existing checks remain effective until then.

#### Idempotence and acceptance states

An unchanged second application must leave content, permissions, symlinks and
modification times unchanged, with no duplicate Make targets, pointers or ignore
entries. A read-only inspection reports the proposed delta before application.
Track template version, managed paths/sections and base digests. Preserve product
targets, repository overrides and unrelated work; conflicting managed edits need
an explicit reconciliation, not an overwrite. Validate the complete candidate
before publication, recheck bases before writing, and make interrupted changes
detectable and recoverable. An upgrade is a reviewed migration with a rollback,
not an implicit template replacement.

| ID | Input or state | Ruling and acceptance case |
| :--- | :--- | :--- |
| LC01 | Fresh repository, absent remote or unrelated upstream configuration | decided — scaffold only the local contract with no upstream-specific dependencies or changes; `TestLC01LocalBoundary` |
| LC02 | Existing workspace tooling, runner, hooks, security tools and product targets | decided — preserve ownership and compose existing entry points; reject duplicate/conflicting implementations; `TestLC02Ownership` |
| LC03 | Existing or accepted local requirement omitted from the profile | decided — coverage ledger reports an incomplete obligation; explicit inapplicability needs a reason; `TestLC03StandardsCoverage` |
| LC04 | Repeated inspection/application with unchanged inputs | decided — inspection makes no writes and repeated application is a complete filesystem no-op; `TestLC04Idempotence` |
| LC05 | Repository overrides, dirty managed content or changed bases during application | decided — preserve overrides/unrelated work and stop conflicting publication with a concrete diff; `TestLC05Drift` |
| LC06 | Invalid/unsupported profile, unsafe path/symlink, denied write, interruption or concurrent application | decided — fail with named evidence; no unreported partial success, destructive cleanup or readiness receipt; retain recoverable owned state; `TestLC06FailureRecovery` |
| LC07 | Template version upgrade or requested rollback | decided — explicit versioned migration restores the recorded prior managed state while preserving unrelated changes; `TestLC07Migration` |
| LC08 | Missing module/target/tool/test result, failed command, malformed evidence or unexpected skip | decided — readiness fails; partial/diagnostic runs cannot certify acceptance; `TestLC08HonestReadiness` |
| LC09 | Candidate identity, policy, inputs, tools, evidence age or local security evidence changes | decided — apply the repository's declared validity rules and reject invalid reuse; this repository retains CI03–CI05; `TestLC09EvidenceValidity` |
| LC10 | Local product-specific requirement or established budget | decided — use a repository extension with explicit applicability and independent failure control, without embedding product semantics in the shared core; `TestLC10RepositoryProfile` |
| LC11 | Four runner roles, shared Windows/WSL hardware, wrong environment or unreachable host | decided — require distinct environment evidence, SSH routing and shared physical-host serialization; no substitution, unqueued fallback or silent omission; `TestLC11FleetRunners` |
| LC12 | Inherited CGO setting, race invocation, child build or artifact reuse | decided — force CGO off for every non-race Go operation and permit CGO on only for qualified isolated race execution; reject mode leakage and race artifacts used as baseline evidence; `TestLC12CGOIsolation` |
| LC13 | Several aliases, aggregates or concurrent requests require the same leaf/context | decided — execute once and share the identified result; reject graph cycles, missing owners and unexplained duplicates; `TestLC13SharedExecution` |
| LC14 | Related tools or scopes appear redundant but have different coverage or failure semantics | decided — preserve every required predicate and variant; consolidate only after demonstrated equivalence, including failure controls; `TestLC14CoverageEquivalence` |
| LC15 | Changed input/context, partial selection, mutated fixture or stale/failed shared result | decided — invalidate affected evidence, never promote partial or failed results, and keep changed fixtures/variants distinct; `TestLC15ReuseInvalidation` |
| LC16 | Gate-cost report, shared preparation or claimed performance improvement | decided — report actual invocations/reuse, queue/service costs and comparison conditions; no speedup or completeness claim without evidence; `TestLC16CostAccounting` |

The name, local-only scope and idempotence requirement are owner decisions.
Implementation and deployment of the fleet skill require the owning library's
MADR/PLAN; this amendment records the consumer contract and Stage 9 integration
criteria, not completed skill creation or authorization to modify another tree.
Existing upstream work in this repository's Stage 9 remains separate from the
skill's payload and responsibilities. R1–R5 repair approval is unchanged.

## Consequences

* Good, because one maintained schema and semantics pipeline can produce the
  API inventory, validation bindings, and traceable contract fixtures.
* Good, because the upstream SDK continues to supply protocol and transport
  execution while the library owns consistent registration and policy.
* Good, because pure Go generation keeps AST construction and output type
  checking aligned with the language being generated.
* Good, because JSON v2 is adopted on stable Go APIs with explicit boundaries
  and observable wire tests.
* Bad, because schema completeness, semantic mappings, and SDK behavior remain
  separate obligations that require continuing maintenance.
* Bad, because preserving upstream type identity exposes some upstream API
  changes and limits where local codec methods can be added.
* Bad, because a separate generator module adds release and test orchestration,
  and Go 1.27 excludes older toolchains.
* Bad, because crash recovery, independent validation, and adversarial transport
  qualification require more engineering than a basic struct generator.

## Confirmation

### Qualification resolution on 2026-11-22

The owner requested zero remaining gaps after selecting D01–D06. The resulting
[0002-REPORT-qualify-mcp-framework-boundaries.md](../reports/0002-REPORT-qualify-mcp-framework-boundaries.md)
retains the complete diagnostic Go source, module checksums, fixture provenance,
positive and negative controls, and all benchmark samples. This amendment
replaces the earlier unspecified outcomes; it does not change the selected
API, pure Go generator, or two-transport scope.

#### G08 resolved with public transport hooks

Use `IOTransport.Reader` for complete stdio frames; an outer HTTP handler for
server POST bodies; and the supplied `http.Client.Transport` for JSON response
bodies and bounded SSE events. Validate before releasing bytes to SDK decoding.
`mcp.Connection.Read` middleware alone is too late because it sees parsed data.

The SSE guard assembles a complete event, checks the JSON payload, and releases
only validated data. Its classification must cover the SDK's event-name
normalization as well as ordinary `message` events, so trailing whitespace
cannot bypass validation. Preserve a sticky first error and close the source
on corruption. A connector-installed failure callback closes the original SDK
connection and blocks resumption; return that original connection to the SDK
so private session/version update hooks remain intact. Canonical operation
errors use the stored validation cause rather than relying on EOF wording.

The probes verified successful stdio/JSON/SSE controls, duplicate and invalid
UTF-8 rejection, zero-byte exposure on invalid frames, event framing variants,
and corrupt SSE data following a resumable event. The latter made exactly one
HTTP request with retries otherwise enabled. The HTTP server control returned
200 without the guard and 400 with zero SDK handler invocations with the guard.
Deliberately disabling the guard made the original assertions fail.

This resolves the interception feasibility question without a fork or deprecated
API. Full transport lifecycle/conformance tests remain specified implementation
acceptance tests, as for every feature in this unimplemented library.

#### G21 resolved by qualifying and replacing the validator

The pinned protocol schema uses 17 distinct keywords. Its 14 assertion,
applicator, reference, and definition categories were exercised with 421
independent fixtures; dialect and annotations are accounted for separately.
All 155 definitions compile under the selected replacement. The report lists
every keyword and its count, so this claim is bounded to the actual inputs.

The SDK-aligned candidate classifies `json.Number` as string during type checks
and rounds a large schema constant through float64. It produced 57 mismatches
with the lossless fixture projection and accepted the adjacent wrong integer
for a large constant. Those failures trigger the replacement branch already
approved in D04. Keep the adapter boundary and use the qualified
`santhosh-tekuri/jsonschema/v6 v6.0.3` implementation. All original fixture
expectations and precision assertions pass with it.

Compile schemas with Draft 2020-12 explicitly selected and external loading
restricted to the manifest's local registry. Retain exact numeric values in
schema and instance projections. Add the qualified URI, URI-template, and base64
semantic handlers at the pinned protocol locations. Do not turn format-annotation
into an assertion vocabulary for arbitrary application schemas without an
explicit policy. Apply property-specific normative rules, such as the `file://`
restriction on `Root.uri`, separately from generic URI syntax.

The generator must reject new unsupported assertion behavior before publication.
This covers the pinned schema and explicitly supported extension inputs; it
makes no claim that a finite test suite proves every possible JSON Schema.
The replacement uses Go regular expressions by default. New schemas containing
patterns require an explicit compatible expression profile or a qualified
ECMA-262 engine; silently accepting divergent regular-expression semantics is
forbidden. No pattern assertion occurs in the qualified protocol input.

#### G20 resolved with measured costs and numerical gates

The report measures the same upstream JSON-RPC decoder with and without strict
raw checks at 1,069, 65,581, 262,189, and 1,048,493 bytes. Five samples per case
were collected on Darwin/arm64 and Windows/amd64. A second Windows run used
GOMAXPROCS=1 after substantial timing variation. All samples are retained.
The checks add cost; the larger payloads are not proof of a codec speedup.

The baseline figures qualify the boundary mechanism. The following values are
the concrete design's implementation acceptance contract, authored in response
to the owner's gap-closure request. They are distinct from an assertion that
the complete library or generator already meets them.

| Gate | Numeric acceptance rule | Measurement |
| :--- | :--- | :--- |
| Strict raw check plus SDK decode | Added median time at most `5,000 ns + 12 ns × frame bytes`; added median allocation at most 8 KiB and 16 allocations per operation | Same host/toolchain/fixture/settings; all twelve measured run/size combinations pass |
| Canonical no-op RPC assembly | Median time at most `1.25 × reference + 50 µs`, added allocation at most 8 KiB and 16 allocations per operation | Reference uses the same schema checks, raw checks, SDK, and transport; run stdio and HTTP at concurrency 1 and 3 |
| Pinned-schema cold compilation | All 155 definitions in at most 5 seconds, without network access | Fresh compiler; the complete functional probe containing this work took 0.588 seconds on the assessed Darwin host |
| Full pinned-input generation | At most 30 seconds and 256 MiB peak resident memory for the generator process; Go compiler child costs reported separately | Current 155-definition input, fixed toolchain and output inventory; future input expansion requires a reviewed budget change |
| Cancellation response | At most 250 ms from cancellation or terminal validation failure until the canonical operation returns in controlled no-op fixtures | Stalled-reader, admission-wait, and resumable-SSE cases; handlers that ignore cancellation are reported separately |
| Shutdown | At most 5 seconds for the framework's bounded shutdown call | Return an explicit incomplete-shutdown error if user code or an external resource does not cooperate |

Budgets are evaluated per supported platform using at least five retained
samples and the same settings for both paths. The gate records CPU, Go version,
concurrency, payload hash, and every sample; it does not silently discard slow
samples or waive failed correctness. The reference for the RPC budget includes
all required enforcement so cost differences cannot be hidden by skipping it.
The budget calculation accepted twelve observed run/size combinations and
rejected a deliberately excessive benchmark result.

The initial limits are explicit application policies, not values required by MCP:

| Limit | Default | Configuration and scope |
| :--- | :--- | :--- |
| One JSON frame or JSON HTTP body | 4 MiB (SDK default) when undeclared; 16 MiB declared ceiling; above-ceiling declarations configurable to a 64 MiB hard cap | Declarations are explicit and positive; both receive and send boundaries; oversize HTTP input maps to 413; nothing above 64 MiB is constructible |
| One SSE event | 4 MiB including framing fields; 8 MiB declared ceiling; configurable to a 16 MiB hard limit | Declarations are explicit and positive; independently bounded from stream lifetime; nothing above 16 MiB is constructible |
| JSON nesting depth | 64 | Positive values up to 256; checked before recursive validation |
| Numeric token length and exponent magnitude | 256 bytes and 1,024 respectively | Explicit parser resource limits before arbitrary-precision validation; report a resource-limit error, not schema success |
| Active application handlers | 32 per server instance | Configurable; independent of future HFSC's concurrency-3 workload |
| Queued application calls | 32 per server instance | FIFO admission; at most 1 second waiting or the earlier caller deadline; overflow returns an explicit overload error |
| Framework-owned live wire buffers | 64 MiB per runtime instance | Account allocated capacity across directions; acquisition is cancellable; this does not claim to cap user-handler or SDK-internal memory |
| Retained buffer pool | 8 MiB total, 256 KiB per buffer | Larger buffers are released; bounded lifetime and ownership tests |
| Schema input | 2 MiB per document, 4,096 definitions, 65,536 reference edges | Explicit acquisition/model limits; reject overflow before emission |

> **Amendment 2026-11-25 (body-size policy).** The original policy set a
> 1 MiB default with a 16 MiB configurable ceiling for HTTP JSON bodies. The
> owner ruled the 1 MiB default too small for real payloads: the undeclared
> default now follows the pinned SDK's own 4 MiB, and an explicit declaration
> by the server transport or the consumer may raise the limit to at most
> 8 MiB. The 16 MiB ceiling is superseded for HTTP JSON bodies; declarations
> above 8 MiB are rejected at construction. SSE events remain independently
> bounded per the row above.
>
> **Amendment 2026-11-25 (second ruling, body-size policy).** Supersedes the
> first ruling above in the same sitting: undeclared default stays 4 MiB (SDK
> parity); a declared limit may go to 16 MiB; declarations above 16 MiB are
> configurable up to a hard cap of 64 MiB. Nothing above 64 MiB is
> constructible. The 8 MiB intermediate ceiling is withdrawn.
>
> **Amendment 2026-11-25 (SSE event bounds).** The original SSE policy set a
> 1 MiB per-event default with a 16 MiB configurable ceiling. The owner ruled:
> default 4 MiB, declared ceiling 8 MiB, configurable above-ceiling to a
> 16 MiB hard limit, nothing above 16 MiB constructible. Supersedes the SSE
> row of the original limits table.

Control messages and cancellation do not wait behind the application handler
queue. Long-lived subscription streams are bounded per event, not buffered in
full. Caller contexts govern legitimate idle streams. Future HFSC transfers
remain bounded by their separate file and concurrency contract, using parts
that fit these wire limits. None of these limits changes the MCP schema itself.

There are now zero unspecified outcomes for G08, G20, or G21. Their remaining
work is implementation and testing against stated rules, not further design
choices hidden behind “qualification pending”.

### Qualification diagnostic deviation on 2026-11-22

The scratch qualification harness needed a third build attempt. Attempt 1
failed on a benchmark syntax error; attempt 2 failed because its copied module
still declared Go 1.26 while the probe imports stable Go 1.27 JSON APIs.
Both were diagnostic setup errors. The owner instructed “resume” after the
third-build gate prompt. The selected correction updates only the scratch
module's Go floor to 1.27 and retains every assertion. This diagnostic work
is not product implementation or an implementation PLAN execution.

### Evidence already obtained

The original source inspection established the version/dependency baseline, mcplib's current
integration behavior, ACP's generator phases, its sequential publication model,
and its v1 JSON tests. Fresh upstream schema bytes matched the recorded digest.
ACP's existing generator drift test passed. At that assessment the framework
was unimplemented. The completion audit below records the later implementation
and its evidence limits; prototype results remain distinct from product results.

### Required qualification

Use independent schema validation and normative fixtures alongside generated
tests. A generator must not be its own sole oracle. Validate actual JSON frames
before normalization, including required fields, discriminators, absent/null
handling, case, duplicate names, unknown members, number boundaries, and result
shape. Exercise both stdio and HTTP for every advertised transport guarantee.

Pin a version of the official MCP conformance suite and inventory which cases
apply to the selected protocol and transports. Passing that suite supplements
local policy and integration tests; it does not prove application authorization
or bound every resource. Keep excluded cases explicit with reasons. Record
versions, commands, exits, fixture hashes, and failing raw frames with redaction.

Every new gate must be shown to fail on deliberately broken input in a scratch
copy. Required plants include a dropped required field, incorrect discriminator,
accepted duplicate JSON member, unsupported schema assertion, missing capability
rule, manually altered generated output, and cross-platform compile failure.
Publication fault injection must demonstrate mixed-output detection and recovery.
Do not mutate the working tree to plant these failures.

### B01 pass-2 outcome and Option D ruling on 2026-11-24

Pass 2 executed the approved Option A qualification in throwaway scratch
modules against the pinned SDK v1.8.0; evidence is recorded in
[0002-REPORT-stage-0-framework-inventory.md](../reports/0002-REPORT-stage-0-framework-inventory.md).
The server role passed both required scenarios with zero deprecated symbols
and zero lint findings, and elicitation passed on both axes. The client role
failed the modern-only composition: sampling fulfillment errors without a
deprecated handler, roots return the built-in default empty list without
`AddRoots`, receiving middleware is bypassed by the SDK fulfillment
dispatcher, and the sealed `InputRequest`/`InputResponse` interfaces admit no
application-owned implementations. A deprecated control copy passed
functionally for all scenarios and was flagged by the pinned golangci-lint
with three unsuppressed SA1019 findings. Inspection of v1.9.0-pre.1 in the
module cache shows identical SEP-2577 markers; a re-pin cannot change the
outcome, and a from-scratch SDK would share it because the conformance pin,
not the SDK, mandates the scenarios.

The owner selected **Option D: codec-mediated fulfillment wrapper**. The
framework owns the client fulfillment loop
(`MultiRoundTripOptions.Disabled`), exposes its own public
`InputRequest`/`InputResponse` DTOs emitted by the schema generator, and
converts at the SDK seam exclusively through the non-deprecated public codecs
`InputRequestMap`/`InputResponseMap`. No deprecated symbol is named in
source, public API, or lint scope; the SDK's deprecated concrete types are
constructed only inside the SDK package by its own codecs, during the
SEP-2577 deprecation window. The owner explicitly accepts that runtime
traversal. Dropping the two scenarios (Option C) is recorded as the fallback
only; executing it requires a fresh ruling because it amends the frozen
conformance requirements.

Consumer scope recorded with this ruling: go-mcp-lib deprecates the SDK
functionality of the mcplib project. The first consumer is gobble, which
will consume MCP servers as extensions (client role) and expose itself as an
MCP server to IDE, CLI, and other agent harnesses (server role). This scope
makes Option C a functional regression for the client role during the
deprecation window, and it makes the wrapper's public DTOs product API
rather than test scaffolding.

Pass 1 failed environmentally and pass 2 failed substantively, so the pass-3
proof is the third qualification attempt. The owner's 2026-11-24 instruction
to scope and spec Option D is the recorded authorization required by the
deviation process. Pass 3 remains scratch diagnostic work; it authorizes no
product source, dependency change, or implementation stage.

### State table

The D01–D06 table above records the owner's selected policies. The G rows
below record detailed behavior and evidence requirements. `decided` does not
mean implemented or tested, and does not authorize execution. The qualification amendment resolves the former open evidence rows with
measured results and concrete design limits. Production tests remain
implementation acceptance obligations, not unnamed architectural decisions.

| ID | Input or state | Ruling and acceptance evidence |
| :--- | :--- | :--- |
| G01 | Generator implementation language | decided — owner requires pure Go; test generator module builds and generation needs no Python |
| G02 | Valid pinned inputs, unchanged output | decided — identical bytes and file inventory; deterministic regeneration test |
| G03 | Missing, tampered, or wrong-dialect source | decided — fail before publication; manifest/hash/dialect negative fixtures |
| G04 | Recursive schema reference | decided — resolve as graph with bounds; recursive and over-limit fixtures |
| G05 | Unsupported assertion, missing mapping, or unknown vocabulary | decided — fail with source pointer; vocabulary and method coverage plants |
| G06 | Required, optional, null, zero, empty, union, or open-object values | decided — preserve schema distinctions; independent raw serialization fixture matrix |
| G07 | Duplicate JSON names, invalid UTF-8, or oversized owned payload | decided — reject before owned-value decoding; boundary and limit fixtures |
| G08 | Full SDK wire-frame interception for strict JSON policy | decided — reader/body interception precedes SDK decoding on stdio and both HTTP response modes; fatal SSE latch preserves the original connection; valid, malformed, resumable-event, and disabled-guard controls passed as documented in the qualification report |
| G09 | Standard SDK type or owned DTO uses a custom marshaler | decided — preserve intended wire contract; v1/v2/SDK differential and captured-frame fixtures |
| G10 | Invalid tool schema or registration | decided — fail registration without permissive substitution; declaration and no-handler-invocation tests |
| G11 | Optional feature or extension not enabled | decided — do not advertise or invoke it; capability-negative fixtures |
| G12 | Legacy initialize or downgrade attempt | decided — reject under modern-only policy; raw client/server fallback tests |
| G13 | Concurrent servers register identical tool names | decided — admission remains instance-scoped; race and independence tests |
| G14 | Cancellation, slow peer, queue exhaustion, handler ignoring cancellation | decided — bounded waits and explicit outcomes; leak/admission/shutdown tests |
| G15 | Different principals, revoked permissions, or expired cache entry | decided — no cross-scope reuse; isolation/expiry/retention tests before enabling cache |
| G16 | Generator compile failure, name collision, or platform mismatch | decided — no publication; internal/external test and platform compile plants |
| G17 | Mid-publication failure, stale lock, or manual output edit | decided — reject mixed tree and recover without unrelated loss; fault-injection and ownership tests |
| G18 | Deprecated SDK symbol requested by old HFSC signature | decided — no compatibility adapter or Staticcheck suppression; API inventory and lint tests |
| G19 | Artifact parts and HFSC routing implementation | out of scope — separate workload design and migration; framework exposes resource/extension primitives |
| G20 | Quantitative performance budgets and default quota values | decided — use the measured baselines, numerical gates, and explicit defaults in the qualification amendment; twelve run/size budget cases pass and an over-budget plant fails; full-framework results must be measured during implementation |
| G21 | Runtime validator's complete required vocabulary | decided — replace the failing SDK-aligned candidate under D04; the qualified v6.0.3 adapter compiles all 155 definitions and passes 421 assertion fixtures, 36 format fixtures, and precision cases; vocabulary changes require renewed qualification |
| G22 | Public stable API and embedding of generator internals | decided — pre-v1 framework initially, engine internal; API manifest and import-boundary tests |
| G23 | Client-role input fulfillment for sampling and roots | decided — owned fulfillment loop behind `MultiRoundTripOptions.Disabled`, converting only through the public `InputRequestMap`/`InputResponseMap` codecs; deprecated SDK symbols never named in source or API; runtime traversal inside the SDK package accepted for the SEP-2577 window; the pass-3 scratch proof is the acceptance evidence |
| G24 | SDK internal structural discriminator (the response codec probing `roots`/`role`/`action` keys) | decided — accept the coupling without suppression and pin it with the conformance-scenario tests required by the qualification amendment, so a probe change fails loudly rather than silently |
| G25 | SDK removes, or the conformance suite drops, the deprecated input features | decided — delete the codec bridge and the generator's sampling/roots DTOs; the wrapper's public API is shaped so this removal breaks no consumer signature |

### Completion-audit repair amendment — 2026-11-24

The owner selected option A after reviewing
[0011-REPORT-pre-stage-7-completion-audit.md](../reports/0011-REPORT-pre-stage-7-completion-audit.md).
At revision `5bfdd9f5e4a6e9286cf593fdc1f3ccec60890532`, the audit identifies
20 findings across Stages 0–6, including executed policy bypasses, malformed-JSON
acceptance and out-of-destination deletion in scratch publication/recovery.
Existing Linux tests passing does not override those failures. Historical
completion reports remain evidence of what ran, not proof of unmet exits.

Chosen resolution: repair and requalify the existing design before Stage 7.
This restores D01–D06 and G01–G25; it does not select a fork, second dispatcher,
reduced feature set, relaxed lint policy or new protocol baseline. Architecture
status remains accepted. Following review of the repair sequence, the owner
authorized R1 only with “resume r1”; R2–R5 remain pending execution approval.
No repaired behavior or stage completion is claimed by this record.

* Good, because each demonstrated failure becomes an explicit production-path
  acceptance case, with independent controls and retained failure evidence.
* Good, because the existing pins, Option D fulfillment, modern-only lifecycle
  and platform requirements remain consistent for consumers.
* Bad, because completing the earlier exits requires substantial generator and
  runtime work before transport implementation can resume.
* Neutral, because the unpublished pre-v1 API may change to remove forbidden
  SDK exposure; consumer migrations and compatibility bypasses remain excluded.

The following state rows refine existing requirements; they are not new
permissions or claims of passing tests. Each maps to exactly one repair
acceptance group in the PLAN. A group may contain multiple named subcases.

| State | Inputs or failure states | Required outcome and acceptance group |
| :--- | :--- | :--- |
| RA01 | Historical completion claim, missing obligation or missing scenario owner | decided — retain history, mark unmet exits incomplete, reconcile every applicable requirement; `TestRepairA01Evidence` |
| RA02 | Complete result stream; absent, malformed, duplicate, cached-only, skipped, failed or unterminated required result | decided — accept only attributable fresh complete execution; unexpected skip/incomplete evidence fails; `TestRepairA02GateAccounting` |
| RA03 | Generated or handwritten policy violation; unformatted staged source | decided — actual lint detects both, pre-add reports without rewriting, no suppression; `TestRepairA03LintAndPreAdd` |
| RA04 | Prepared/unprepared or tampered tools/runner; network permission absent/present; setup interrupted | decided — verified explicit setup, bounded acquisition, ordinary offline checks fail missing preparation without downloading; `TestRepairA04Preparation` |
| RA05 | Valid JSON, malformed number/escape, duplicate, trailing document, oversized input or diagnostic overflow | decided — strict lossless load with bounded diagnostics, no panic/normalization of invalid input; `TestRepairA05StrictLoader` |
| RA06 | Recursive graph, cross-document base, invalid pointer, missing target, traversal, symlink escape or exceeded budget | decided — valid cycles retained as edges; invalid/unregistered/escaping references fail before emission; `TestRepairA06References` |
| RA07 | Supported assertion, annotation, unqualified assertion or required vocabulary | decided — preserve/delegate qualified assertions, retain annotations, reject unsupported required semantics; `TestRepairA07Vocabulary` |
| RA08 | Valid/missing/changed source pin, semantics rule or SDK disposition | decided — require independent verified input identities and total reviewed mapping; changed source cannot bless changed output; `TestRepairA08ProvenanceAndMapping` |
| RA09 | Exported alias or owned signature reaches deprecated member, raw SDK runtime object or sealed SDK implementation | decided — audit transitive fields/methods/signatures; reject forbidden exposure and use owned conversions; `TestRepairA09AliasClosure` |
| RA10 | Object/non-object definition, open object, presence distinction, union or naming collision | decided — every definition has an explicit verified disposition; preserve wire semantics and reject collisions; `TestRepairA10GeneratedContract` |
| RA11 | Valid candidate, broken handwritten/internal/external/platform source, stale owned output or missing local dependency | decided — compile complete candidate offline with CGO off and readonly modules before publication, failure changes no destination; `TestRepairA11CandidateQualification` |
| RA12 | Owned/new/stale path, traversal, symlink, unowned collision or intervening edit | decided — verify containment, identity and ownership before mutation, preserve unrelated bytes, reject conflict; `TestRepairA12PathContainment` |
| RA13 | Publication interruption, disk/permission/sync failure, cancellation, live/stale lock or corrupt journal | decided — preserve verified original/candidate bytes, detect mixed generations, serialize recovery, refuse unverifiable ownership; `TestRepairA13Recovery` |
| RA14 | Valid/invalid CLI arguments, semantic change, mutable provenance or candidate/live-input collision | decided — exact exit/format contracts, full semantic/API diff, immutable bounded candidate-only update; `TestRepairA14CLI` |
| RA15 | Valid raw value, empty/truncated/multiple values, invalid Unicode or limit boundary | decided — require one complete valid value; depth 64 default/256 maximum, frozen frame/numeric bounds; `TestRepairA15RawCodec` |
| RA16 | Owned/SDK codec variation, annotation-only format, mandated location, unqualified regex or validator bypass | decided — native v2 owned behavior, actual SDK differentials, one production validator policy, no arbitrary format assertion, reject unqualified patterns; `TestRepairA16ValidationProfile` |
| RA17 | Valid/malformed URI, non-file root, supported template or noncanonical base64 at a mandated location | decided — enforce the qualified location-specific rules through production validation, using the pinned template parser; `TestRepairA17Locations` |
| RA18 | Allowed/denied call, repeated middleware installation, short-circuit, transformed or absent required output | decided — authorization/admission before user side effects, observation surrounds operation, validate final results, install each link once; `TestRepairA18LiveEnforcement` |
| RA19 | Standard method, disabled capability, input-required result, bad discriminator or external consumer connection | decided — canonical owned API reaches every required/advertised method, Option D handles real callbacks, no raw SDK escape; `TestRepairA19CanonicalRuntime` |
| RA20 | Invalid declaration, expected SDK declaration panic, programmer fault, mutable option input or sensitive error cause | decided — return classified declaration errors, propagate programmer faults, deep-copy owned configuration, bound/sanitize public messages; `TestRepairA20RuntimeContracts` |

Review of missing cases also identified migration and integration obligations:
old hashless manifests must never be trusted as authority to overwrite output;
recovery must preserve manual edits even for originally new files; format
annotations must not become universal assertions; a transport package boundary
must not expose an SDK handle; and corrected middleware must validate results
after user transformations. The PLAN includes each explicitly. A new behavioral
choice discovered during repair still invokes the deviation process.

CI01–CI08 and all numeric budgets remain unchanged. Repairing local gates does
not advance Stage 9 or authorize push/tag/release, GitHub enforcement, scanner
installation, guard changes or consumer migration.

### Repair research clarification — 2026-11-25

Execution update: the owner subsequently approved execution of R1–R5 and
commits to main between coherent phases. This supersedes the earlier pending
execution statements; it does not establish that any repair exit has passed.

Subsequent deviation rulings:

| Ruling | State and required outcome | Acceptance owner |
| :--- | :--- | :--- |
| D1 A — shared Windows transfer | decided — repair native archive extraction in the canonical shared runner; preserve actual relative symlinks and reject unsafe archives, retain queue/copy verification | RA04 preparation; maintained `TestWindowsArchive` and existing shared dispatch regressions |
| D2 B — broader R1 review | decided — review the whole R1 gate/preparation/inventory path first, then include formatter-only correction and pinned tool preparation; authorize R1 qualification passes 3 and 4 | RA01–RA04; PLAN execution evidence |
| Package documentation A | decided — add handwritten `protocol/doc.go` within R1 to satisfy package documentation lint while preserving generated ownership and behavior | RA03 actual lint and pre-add |
| Corpus binding A | decided — bind fixture expectations to named definitions; reject ambiguous bindings and check explicit zero bounds without reducing existing assertions; authorize R1 passes 5 and 6 | RA01 evidence and RA02 trustworthy execution; corpus and scratch controls |

The owner requested reassessment of R1–R5, implementation options and an updated
PLAN. Read-only review of the current product source, unfinished R1 changes,
pinned SDK and primary Go documentation supports retaining the existing repair
outcomes. This clarification records evidence and recommendations, not a new
owner ruling or successful repair execution. The accepted architecture and
RA01–RA20 state outcomes remain unchanged. R1 is authorized but unqualified;
R2–R5 execution is still pending approval.

The paired PLAN's
[research refinement](0002-PLAN-build-schema-driven-mcp-framework.md#research-refinement--2026-11-25)
contains three evaluated options per repair, recommended steps, affected
components, integration order and additional cases under the existing groups.
The recommended direction is:

* R1: finish the shared Python orchestration with Go-native check producers,
  independently expected acceptance cases and one owner per equivalent analyzer.
  Good, because result consumers can share one identified execution without
  reducing coverage. The current draft still needs accounting, environment,
  process-cleanup and preparation fixes; successful setup is not qualification.
* R2: use standard JSON syntax parsing and Go AST/type information with explicit
  module/export metadata. Good, because it preserves the accepted standalone,
  standard-library-only generator. Bad, because Go recommends `go/packages`
  for general module-aware loading, and the constrained export-data approach
  needs additional qualification. A new developer-tools module or generator
  dependency remains an alternative requiring approval, not an implicit change.
* R3: use rooted filesystem operations with verified original/candidate bytes
  and a recovery journal. Good, because containment and recoverability become
  explicit. Neutral, because rooted access does not establish file ownership,
  and portable file replacement does not guarantee multi-file atomicity or
  power-loss durability.
* R4: use standard `jsontext` parsing, owned stable JSON v2 codecs and the single
  canonical validator profile. Good, because it avoids a second handwritten
  JSON grammar while retaining exact-number and protocol-specific assertions.
  Arbitrary application formats remain annotations under the accepted policy.
* R5: compose owned typed adapters with the SDK's public low-level registration
  and existing dispatch/session machinery. Good, because strict owned decoding
  and final validation have explicit integration points. Bad, because the
  wrapper must qualify inference, defaults, content/error construction and
  multi-round-trip behavior previously supplied by generic SDK helpers.

The evidence refines four implementation assumptions:

1. JSON v2 is enabled by default in Go 1.27. The existing floor/preferred pins
   therefore support standard-library `encoding/json/v2` and
   `encoding/json/jsontext`; no experimental-enable flag or third-party JSON
   package is needed. Stable API differences from earlier experimental examples
   must be respected. See the [Go 1.27 notes](https://go.dev/doc/go1.27) and
   [migration guide](https://go.dev/doc/jsonv2-migration).
2. Go's `os.Root` closes classes of traversal races when operations remain
   rooted, but ownership, symlink policy and journal validation are separate
   obligations. `os.Rename` does not guarantee atomic replacement on non-Unix
   platforms. RA12/RA13 require tested containment, mixed-generation detection
   and verified recovery; an unqualified universal atomicity/durability claim
   cannot satisfy them. See [rooted operations](https://go.dev/blog/osroot) and
   the [`os` reference](https://pkg.go.dev/os).
3. In SDK v1.8.0, `(*Server).AddTool` is a public composition point that leaves
   raw argument conversion, validation and result construction to the caller.
   Generic `AddTool` additionally handles inference/defaults, but reports some
   declaration failures through untyped panics. No exported typed panic category
   was found in the inspected path. RA20's expected declaration errors should
   be returned by owned prevalidation; it does not authorize panic-text matching
   or swallowing arbitrary programmer faults. Any unavoidable conversion needs
   a demonstrated narrow boundary and review. See the
   [pinned registration implementation](https://github.com/modelcontextprotocol/go-sdk/blob/v1.8.0/mcp/server.go).
4. SDK receiving middleware runs after SDK request parsing. It can enforce
   owned dispatch policy and raw tool-argument validation, but cannot prove
   strict handling of information already lost in outer wire decoding. R5's
   live-path cases and Stage 7's transport/raw-frame cases remain separate.
   Option D continues to use SDK public codecs with automatic fulfillment
   disabled; no fork or replacement dispatcher is recommended. See the
   [pinned fulfillment implementation](https://github.com/modelcontextprotocol/go-sdk/blob/v1.8.0/mcp/mrtr.go).

No source, dependency, hook, skill or other-repository mutation is part of this
research amendment. Performance improvements remain hypotheses until equivalent
before/after executions demonstrate them. The PLAN retains all native targets,
the additional WSL runner, CGO-free ordinary operation and race-only CGO.

## Pros and Cons of the Options

### Generated framework composed with upstream SDK

* Good, because it combines reproducible schema governance with upstream
  protocol maintenance and gives extensions an explicit contract.
* Bad, because the SDK/validator/codec boundaries must be tested rather than
  assumed to match.

### Thin aliases and handwritten wrappers

* Good, because initial implementation and dependency maintenance are small.
* Bad, because it leaves schema/API drift and inconsistent policy enforcement
  largely manual and does not meet the generator priority.

### Independent generated SDK

* Good, because it would give complete control of serializers and runtime APIs.
* Bad, because generation cannot supply protocol semantics by itself, and a
  second transport/runtime implementation would materially expand maintenance
  and conformance scope beyond the requested upstream SDK provider.

### Maintained upstream fork

* Good, because internal codec changes could be made directly.
* Bad, because the project would own merge conflicts, security update intake,
  and divergence of an entire SDK merely to supply enhancements.

## More Information

### Accepted amendment 2026-11-28 — Public runtime contract alignment

The owner selected audit B after Stage 7 pass 1, then said “proceed”. Following
the complete audit and proposed amendment, the owner selected D1 A, D2 C and
D3 “A and B both”, approving the amendment and resumption of Stage 7. These
rulings close SA01–SA03. The accepted architecture, qualified R1–R5 repairs,
pins and explicit-recovery A ruling remain in force.

The later SDK prerequisite deviation below was resolved by owner option A;
the API rulings and conditional candidate qualification are accepted.

Evidence:
[0002-REPORT-public-runtime-sdk-forwarding-audit.md](../reports/0002-REPORT-public-runtime-sdk-forwarding-audit.md).
The audit covers every exported runtime operation/option, including the
unqualified Stage 7 draft. It separates pre-existing contract assumptions,
draft defects and absent qualification. Resume with the public-SDK feasibility
prerequisite before promising the subscription/lifecycle APIs.

The decision drivers are modern-protocol conformance, accurate public API
meaning, public SDK composition, bounded lifecycle, and a small owned API for
the first consumer. Allowing removed RPCs, inventing successful health checks,
discarding failures or weakening the guards cannot satisfy these drivers.

#### D1 — Public API transition

| Option | Proposed contract and cost |
| :--- | :--- |
| A — Align the existing pre-v1 API (recommended) | Remove both legacy `Ping` methods, ping-based `KeepAlive`/threshold, direct `ServerSession.Elicit`, reverse-core `ClientSession.NotifyProgress`/`ServerOptions.Progress`, and protocol-session `ID` promises. Use existing `Discover(ctx)` for an actual client-to-server request, `Wait`/`Err` for local lifecycle, `RequireInput`/Option D for input, and explicit local `ConnectionID`. Add bounded `Shutdown(ctx)` and a per-listen lifecycle handle after public-SDK feasibility is proven. Document a separately named SSE-comment heartbeat if required; it makes no peer-health claim. Moderate breaking API/test migration now, before the first consumer. |
| B — Keep documented compatibility adapters where meaningful | Make client `Ping(ctx)` a deprecated, explicitly documented discovery request; retain deprecated `ID` as an alias for the new local connection identity, with its changed meaning documented. Remove incompatible server Ping/keepalive/direct input/reverse progress contracts as in A; add the same lifecycle APIs. Moderate implementation cost plus additional adapter and deprecation tests; consumers retain two migration names, with no legacy wire traffic. |
| C — Introduce a new connection/request/subscription facade | Put the complete modern contract behind new owned connection, request and subscription types, migrate existing methods and remove the incompatible facade in one pre-v1 change. Same protocol guarantees, higher design/migration cost and a wider reviewed API delta; a new detailed facade amendment is required before implementation. |

Chosen option: A. Good, because the existing Discover and Option D paths
already express real modern operations and avoid redundant probe APIs. Bad,
because callers of incompatible pre-v1 methods must migrate. No option changes
the pinned protocol, permits removed wire traffic or claims server-side remote
health from local state.

For A/B, `ConnectionID` identifies the local owned connection scope, shared by
all views of that scope. HTTP server request scopes remain distinct; the ID is
not a protocol session, principal, network-socket identifier or cross-peer
identity. `Shutdown(ctx)` honors an earlier caller deadline and the accepted
five-second maximum; `Close` uses that maximum. Return an explicit incomplete
shutdown outcome when handlers/resources do not cooperate, retain accounting
of unfinished work, and preserve the original SDK connection/private hooks.
This covers transport termination needed by Stage 7; Stage 8 quotas remain
outside the amendment.

The proposed additive listen API returns an owned subscription object exposing
its original request identity, acknowledgment, `Wait(ctx)`, `Err` and `Close`.
Subscribe/Unsubscribe convenience operations may remain only as adapters to
the same ownership implementation. A successful start is distinct from server
acknowledgment. Before finalizing signatures, prove the public SDK can expose
these events and isolate concurrent listens; an SDK fork or replacement of its
private-hook-bearing connection requires a separate owner decision.

#### D2 — Where server progress belongs

| Option | Proposed contract and cost |
| :--- | :--- |
| A — Request-context progress (recommended) | Add `RequestContext.NotifyProgress` using the token offered by its active request; keep `ClientOptions.Progress` for incoming updates. Remove the session-level send convenience methods. Moderate API migration; narrowest ownership model. |
| B — Session API with mandatory active request context | Retain server session progress methods but require a context bound to that exact active request; reject background, foreign, expired or token-mismatched contexts. Moderate runtime bookkeeping; fewer existing signature changes but stricter documented prerequisites. |
| C — Both APIs through one implementation | Provide request-context progress and session convenience adapters enforcing B's context rules. Higher API/test cost, one shared registry and identical token/completion semantics. |

Chosen option: C. Good, because request-context progress makes ownership explicit
while session convenience methods can use the same validated implementation.
Bad, because both entry points require acceptance coverage. All options
enforce server-to-client direction, live offered string/integer token identity,
strictly increasing updates and no updates after terminal completion; none
introduces a reverse core progress extension.

#### D3 — Input subcapability configuration

| Option | Proposed contract and cost |
| :--- | :--- |
| A — Small owned input policy (recommended) | Add an owned configuration for sampling tools/context and form/URL elicitation; validate every advertised feature against its callback. Nil policy derives base sampling/roots and form-only elicitation from callbacks; optional tools/context/URL require explicit opt-in. An explicit empty policy advertises no optional subfeatures/modes. Moderate implementation cost, stable callback envelopes and a small API. |
| B — Generated owned capability DTO | Accept `protocol.ClientCapabilities` with exact callback-consistency checks and canonical snapshots. Broader expressiveness with less handwritten mapping; larger public surface and coupling to generated schema changes. Omitted configuration needs the same safe defaults as A. |
| C — Per-feature registrations | Register each input mode/callback with an owned descriptor that derives capabilities. Most explicit and extensible; highest API/migration cost and additional registration validation. Retain an envelope adapter for existing InputHandler callbacks. |

Chosen option: A+B, as requested by the owner. An owned `InputPolicy` builder
produces `protocol.ClientCapabilities`; `ClientOptions.Capabilities` accepts
that generated DTO directly. Both entry points normalize to the same canonical
DTO and use one callback-consistency validator and immutable snapshot. There
are not two independently stored capability configurations to merge or order.

The builder explicitly controls base sampling, sampling tools/context, roots
and form/URL elicitation. Tools/context require base sampling. A nil client
capability configuration derives base sampling/roots and form-only elicitation
from available callbacks. A supplied empty DTO, including an empty policy's
output, explicitly advertises no capabilities. Declared features require their
callbacks; installed but undeclared callbacks remain unused. Generated extension
fields retain their schema meaning and do not imply a new Stage 8 implementation.
Snapshot/Options/WithParams behavior must preserve this one authoritative value.

Good, because common callers get a small policy while advanced callers can
use the full generated contract, without duplicated dispatch or precedence
rules. Bad, because the builder and DTO paths both need equivalence and
consistency tests. Required behavior: no claim without a callback, no tools/toolChoice
without declared sampling tools, no invocation of an undeclared elicitation
mode, detached immutable configuration, and no WithParams escalation of
authoritative capabilities. Roots omission and Option D discriminator behavior
remain unchanged.

#### Amendment state table

Test names below are acceptance requirements, not claims that tests exist or
have passed. The owner rulings below select the public shape; the remaining
decided rows retain modern-only, codec, lifecycle and owner-recovery invariants.

| Case | Status and outcome | Required acceptance test |
| :--- | :--- | :--- |
| SA01 — Legacy API/identity/lifecycle transition | decided — D1 A; remove incompatible pre-v1 contracts, use modern discovery/input/lifecycle, add explicit local identity and bounded shutdown | `TestSA01ModernAPIContract` |
| SA02 — Public progress entry point | decided — D2 C; request-context and server-session entry points share one registry and require the exact active request context/token | `TestSA02ProgressOwnership` |
| SA03 — Public input capability policy/defaults | decided — D3 A+B; policy builder and direct generated DTO share one canonical configuration/validator; nil derives safe defaults, explicit empty disables claims | `TestSA03InputCapabilities` |
| SA04 — Modern metadata, method role, envelope, compatibility switches | decided — preserve correct Discover/standard-operation injection; reject legacy fallback, malformed envelopes, wrong-direction standalone methods and unsupported revisions before SDK parse | `TestSA04ModernBoundary` |
| SA05 — Callback views, cancellation, close races, uncooperative handlers | decided — one local lifecycle owner/cause per scope, correct cancellation classification and bounded termination with incomplete outcome; retain original SDK object | `TestSA05SharedLifecycle` |
| SA06 — Absent/duplicate/wrong acknowledgment, subset filters, wrong subscription ID, overlapping listens, cancel/close/interruption | decided — correlate each active listen, isolate unrelated subscriptions, expose completion/interruption, never retry side effects or replay missed events | `TestSA06SubscriptionLifecycle` |
| SA07 — Default/declared/above-ceiling/hard-cap bytes and depth, real payloads, concurrent policies | decided — immutable budgets throughout raw and owned/generated codecs; accepted limits remain unchanged; no global mutable override | `TestSA07EndToEndBounds` |
| SA08 — Header annotations, encoded names/params, duplicate/mismatched headers, first tool call, changed declaration/auth scope | decided — validate legal declarations and authoritative mirrored metadata end to end; no stale unauthorized declaration or blind side-effect retry | `TestSA08HTTPMetadata` |
| SA09 — Error statuses/MIME, middleware-mutated bodies, flush/short-write failures and error display | decided — bounded validated RPC input at the final receiving boundary, correct protocol/HTTP errors, first-cause preservation and bounded sanitized public text | `TestSA09HTTPBoundaries` |
| SA10 — SSE separators/fragmentation/multiple events, open CR stream, wrong final ID, incomplete frame | decided — per-event budgets, immediate valid event availability, exact operation completion, zero invalid bytes released and no partial-frame success | `TestSA10Framing` |
| SA11 — TLS/private CA/wrong host/expiry/cancel, HTTP/2, subprocess stdio, native targets | decided — preserve caller trust/ownership, qualify real transports and ordinary CGO-off/race-only CGO-on execution | `TestSA11NativeTransports` |
| SA12 — Upstream forge, consumer migration, quota/cache implementation, pin upgrades or SDK fork | out of scope — this audit/amendment does not authorize these changes | Boundary review |

If public SDK subscription/lifecycle hooks or generated codec bounds cannot
satisfy a decided row, record the concrete failure and return for an owner
decision. Do not replace the contract with an unobservable handle or padding-only
test. Stage 7 resumes from failed pass 1 with its draft preserved; these API
rulings are not passing evidence. Modern production transports and the first
consumer checkpoint remain unqualified until the amended PLAN's exit passes.

### Accepted deviation 2026-11-28 — SDK subscription prerequisite

Stage 7 pass 2 reproduced the source-indicated F04 defect through SDK v1.8.0's
public IO/server API. The single-listen control passed. Two acknowledged listens
for the same resource on one channel produced an update only for the second;
canceling the first then removed delivery for the second. See the exact failures
and fixture identity in the paired PLAN. This is pre-existing pinned SDK
behavior, independent of the Stage 7 draft, not a wrapper regression or a reason
to serialize/disable concurrent subscriptions.

The current SDK has one ID per session in its notification maps
(`mcp/server.go:1268–1284`) and one ID per URI/session in resource subscriptions
(`mcp/server.go:1228`). Cleanup deletes the session entry rather than the
completed listen alone (`mcp/server.go:1246–1251`). The accepted public-SDK
composition contract does not authorize patching those internals, a maintained
fork or a new protocol dispatcher without owner review. The next build would
also be a third Stage 7 pass and requires an allowance.

Read-only upstream research found a concrete candidate:
[v1.9.0-pre.1 release](https://github.com/modelcontextprotocol/go-sdk/releases/tag/v1.9.0-pre.1).
Its [server implementation](https://raw.githubusercontent.com/modelcontextprotocol/go-sdk/v1.9.0-pre.1/mcp/server.go)
stores multiple request IDs per session and removes the specific completed
listen. Release notes describe public request-ID middleware access and other
transport/header/cache changes relevant to the audit. This is evidence for
evaluation, not a passing candidate run or permission to change the pin.

| Option | Resolution and cost |
| :--- | :--- |
| A — Qualify upstream v1.9.0-pre.1 (recommended) | Approve Stage 7 passes 3–6 to evaluate the immutable upstream candidate in isolation, run the unchanged reproduction, audit SDK/API/semantic drift and affected generated mappings, and qualify the owned integration before adopting its pin. Retain protocol/compiler pins, all selected API contracts, native targets, CGO policy and failure controls. Moderate-to-high requalification cost and prerelease dependency risk; no maintained fork. Adopt only if required checks pass; an unresolved contract still returns for review. |
| B — Prepare a minimal maintained backport | Approve a narrow SDK-source repair based on v1.8.0, with exact patch/provenance/license and distribution strategy presented before adoption. Preserves the older baseline but changes the no-fork policy and adds ongoing patch ownership plus full qualification. A source/build allowance must be recorded before executing that repair. |
| C — Wait for a qualifying stable upstream release | Retain v1.8.0 and all failed evidence; resume qualification only when a stable release containing the required behavior is available and approved. No patch maintenance or prerelease adoption, but an unknown external delay; Stage 7 and consumer readiness remain blocked. |

Chosen option: A, selected by the owner after the pass-2 review. Approve Stage 7
passes 3–6 for isolated v1.9.0-pre.1 evaluation and conditional adoption under
the paired PLAN. This does not authorize a fork or relaxing a failed contract.
Good, because upstream source already addresses the
reproduced ownership defect and exposes useful public middleware hooks. Bad,
because a prerelease and its broader changes need deliberate requalification.
The separate upstream [server cancellation issue](https://github.com/modelcontextprotocol/go-sdk/issues/1263)
documents a related missing teardown API; it does not establish that this
candidate satisfies all SA06 lifecycle requirements. Keep the full matrix.

| Case | Status and required outcome | Acceptance |
| :--- | :--- | :--- |
| SA13 — Pinned SDK fails concurrent-listen delivery and cancel-one independence | decided — A; qualify upstream v1.9.0-pre.1 in isolation under passes 3–6, adopt only after required checks; preserve semantics with no serialization workaround or fork | Unchanged SA06 probe plus SDK/mapping/native qualification under the selected strategy |

The deviation is resolved for execution; candidate success remains unproven.
Stage 7 and the first-consumer gate stay unqualified until their exits pass.
Pass 7, a different dependency strategy or a new public API decision requires
another owner ruling.

### Accepted qualification correction 2026-11-28 — Cancellation observation

The owner approved SA13 A and Stage 7 passes 3–6. Pass 3 acquired and verified
the immutable upstream candidate and ran the original fixture unchanged. The
overlapping-delivery assertion did not fail; execution then timed out at the
fixture's cancellation helper before testing remaining-listener delivery.
That is not a passing candidate qualification.

`scripts/testdata/sdk_subscriptions_test.go.txt:161–168` sends client
cancellation, then requires a response with the canceled request's ID. This
extra observation was present in the pass-2 fixture; its appearance on v1.8.0
was observed SDK behavior, not a requirement of the accepted protocol contract.
The [pinned cancellation specification](https://modelcontextprotocol.io/specification/2026-07-28/basic/patterns/cancellation)
says receivers should stop work, release resources and avoid responding, and
clients should ignore late responses for canceled requests. Candidate
`mcp/transport.go:263–281` calls `CancelFromPeer`, and its original IO connection
implements response dropping. Waiting for that response is therefore an
incorrect synchronization condition, not evidence of lost cancellation.

The approved PLAN explicitly required the unchanged fixture. Correcting that
condition needs this qualification amendment; do not silently turn the timeout
green, extend its deadline or remove the delivery/isolation checks. D1 A,
D2 C, D3 A+B and SA13 A remain accepted; the owner's B ruling below resolves
this qualification amendment. SA15's later library-extension ruling and the
remaining SA17 public API review are recorded below.

| Option | Resolution and cost |
| :--- | :--- |
| A — Correct the cancellation observation (recommended) | Within the existing passes 4–6, observe the exact listen handler's completion/cleanup through public receiving/sending middleware, then run the unchanged remaining-listener delivery assertion. Keep the original overlapping-delivery oracle, positive control and all plants. Separate graceful server completion and client cancellation/raced late-response cases so their different wire expectations are tested explicitly. Add deliberate wrong/missing cleanup identity and lost-unrelated-delivery controls. Moderate fixture work; no protocol, timeout, SDK-source or runtime-API change. |
| B — Complete the subscription lifecycle oracle before further candidate qualification | First review and implement a complete standalone oracle for client cancellation, server termination, graceful completion, late-response races and concurrent listeners on both transports, preserving the same delivery requirements. More initial test design/work; postpones adoption until this broader oracle is qualified. |
| C — Hold for owner review of current evidence | Preserve the failed candidate run, unchanged fixture and current source; no further build or pin change. Lowest immediate work; candidate adoption and Stage 7 remain pending. |

Chosen option: B, selected by the owner after the pass-3 review. Build and
qualify the complete independent lifecycle oracle before further candidate
qualification. Good, because transport and lifecycle cases share a reviewed
state model rather than relying on one SDK's incidental replies. Bad, because
this requires more fixture/observer qualification before adoption. All options preserve both original
delivery assertions; none treats cancellation silence as successful cleanup.

| Case | Status and required outcome | Acceptance |
| :--- | :--- | :--- |
| SA14 — Client cancel, exact handler cleanup, optional raced response and independent active listen | decided — B; qualify the full lifecycle oracle on stdio and HTTP/SSE first, with exact cleanup observations, correlated late responses, independent delivery, server termination, graceful closure and unexpected disconnect | Standalone lifecycle model, real controlled stdio/HTTP peers, deliberate broken-trace plants and then isolated public-SDK observations |

The owner approved this amendment and execution of B. Use the existing passes
4–6; this does not grant another allowance. The SDK pin stays v1.8.0 during
oracle qualification. Stage 7/consumer readiness remain unqualified until their
full exits pass.

The oracle distinguishes intentional client cancellation from server termination
and network loss. Client cancellation requires an exact handler-cleanup witness
and isolation of other listeners, not a reply. For server-initiated termination,
apply both the cancellation page's required notification and the graceful
completion contract retained by this PLAN; test these separately from client
cancel. HTTP client cancellation closes that POST's response; stdio sends the
request-ID notification. Only correlated late replies to locally canceled
requests are ignored. A disconnect without completion is interruption, never
successful graceful closure or proof of remote cleanup.

| SA14 subcase | Outcome | Oracle acceptance |
| :--- | :--- | :--- |
| L01 — Open/listen identity, acknowledgment, subset filter | decided — unique live request ID, first acknowledgment per ID, accepted filters contained in request | Positive interleaving/subset controls; missing/duplicate/foreign ack and unrequested-filter plants |
| L02 — Concurrent notification delivery | decided — exact requested recipient/URI and subscription ID; independent listeners remain active | Both original delivery-count cases; dropped/duplicate/foreign/wrong-URI plants |
| L03 — Client cancellation/cleanup | decided — transport-specific signal, exact target cleanup witness, no reply required, unrelated listener continues | Silence and raced-reply positives; wrong/missing cleanup and lost-unrelated-delivery plants |
| L04 — Server termination/graceful result | decided — required server cancellation references that listen; final complete result/metadata agree and precede stream closure | Both terminal message orders where valid; missing cancellation/result and mismatched final-ID plants |
| L05 — Completion/cancel race | decided — no new cancel after observed completion; ignore only a correlated late reply after local cancel | Both race orderings; unrelated response/error and post-completion notification plants |
| L06 — Unexpected disconnect/recovery | decided — classify interruption, never infer cleanup or auto-replay/retry; reconnect requires fresh listen/ack | Actual pipe/socket cuts; false-graceful and reused-identity/old-event plants |
| L07 — Observer and oracle provenance | decided — qualify real controlled byte streams and fail deliberately broken traces before SDK evidence; preserve every failure | Nonempty expected case inventory, malformed trace/frame and missing-case controls; root pin/source preservation |

### Owner ruling 2026-11-28 — Go API and complete MCP generator standards

The owner explicitly requires Go API standards and best practices wherever this
library adds functionality above the official Go SDK, with close adherence to
MCP semantics/schema, and a hardened, measured, robust generator covering the
MCP schema completely. This reinforces the accepted generator/runtime design;
it is a standing acceptance constraint, not a claim that remaining work passed.
It does not authorize an unrelated rewrite. The later SA15 owner ruling adds
one explicit library-owned protocol extension; SA17 reviews its public API.

Use the Go project's [API/code review guidance](https://go.dev/wiki/CodeReviewComments),
[Effective Go](https://go.dev/doc/effective_go),
[documentation conventions](https://go.dev/doc/comment) and
[compatibility guidance](https://go.dev/blog/module-compatibility) as the review
baseline. Go practices are applied to concrete use cases, not treated as a
single mechanical certification or an excuse for new abstractions.

Public enhancements must have clear package ownership, idiomatic naming and
initialisms, documented zero/nil/default behavior, typed inputs/results and
errors, and an explicit compatibility/migration assessment. Pass context first
for blocking operations; do not store caller contexts in public configuration.
Prefer concrete implementations and small interfaces justified by consumers;
avoid speculative interfaces, redundant facades or fluent builders. Use
generics where they preserve type safety, not to conceal protocol differences.
Document cancellation, concurrent use and ownership of mutable data/resources.
Keep errors inspectable with the established Is/As/cause contracts; do not hide
unsupported behavior, panics or failed work behind successful return values.

The D3 policy builder means a small configuration value/conversion helper that
produces the generated capabilities DTO, not a stateful builder hierarchy.
Both progress APIs retain D2 C's one implementation and active-request rules.
SDK composition stays on documented public extension points; a missing SDK
primitive is an explicit design/review case, not permission to emulate a core
wire method or invoke undocumented dispatch paths.

The pinned MCP schema and normative semantics remain authoritative. Complete
support means every definition, schema location, used assertion and standard
method/capability is represented and qualified; serialization alone or a total
Go symbol count is insufficient. Preserve optional/absent/null/zero distinctions,
exact numbers, constants/enums, unions/intersections, recursive references,
object openness and valid extension/annotation data. No silent type erasure,
unsupported-operation stub or missing semantic branch is accepted. Unknown
annotations permitted by the dialect remain annotations; unsupported assertion
semantics or required vocabularies fail with source diagnostics before output.
This does not silently upgrade the protocol revision or claim every unrelated
JSON Schema vocabulary is implemented.

The generator must retain bounded local input/ref graphs, deterministic AST
emission, total schema/semantic/API coverage, actual v2/SDK codec validation,
and recoverable publication with ownership checks. Hardening includes malformed,
hostile, concurrent, canceled and interrupted inputs, not only happy-path output.
Optimization is measurement-led: preserve the accepted numeric budgets, measure
phase time/allocations/retained memory and cold/warm behavior, and prove any
improvement under equivalent validated workloads. No skipped validation,
unsafe conversion, unbounded cache/pool or relaxed gate is a speed optimization.

| Case | Owner ruling | Acceptance owner |
| :--- | :--- | :--- |
| SA16 — New/enhanced public Go API | decided — review idiom, type/ownership/lifecycle/error/default contracts and compatibility before implementation; documented SDK extension points only | Existing public API/compiler/consumer fixtures, selected SA01–SA05 cases, lint/documentation owner and API diff review |
| GA01 — Entire pinned MCP schema and semantic contract | decided — all definitions/locations/used assertions/methods covered; valid openness retained; unsupported required semantics reject before publication | R2 schema/vocabulary/mapping/API/candidate controls and R4 canonical validation; independent inventories and removal/bypass plants |
| GA02 — Generator input, resource and publication failures | decided — bounded, diagnostic, deterministic and recoverable; no silent partial success or loss of handwritten data | R1 loading/reference controls and R3 publication/recovery/native controls |
| GA03 — Generated APIs, codec hooks and selected budgets | decided — idiomatic reviewed Go surface, exact schema semantics at actual codecs and immutable operation budgets; no default-bound gap under declared larger limits | Public API snapshots/compile consumers, R4/R5 codec/runtime controls and SA07 end-to-end bounds |
| GA04 — Generator optimization claim | decided — measure and retain correctness/coverage before and after; no unmeasured speedup claim or weaker acceptance | Existing numeric budget owners plus phase/alloc/memory benchmarks and native compiler/regeneration evidence |

These rows consolidate existing acceptance owners rather than adding redundant
scans or claiming a new gate is qualified. The PLAN records remaining review
and generator work; earlier R1–R5 evidence is reused only where inputs/checks
remain equivalent. No new generator optimization was implemented or benchmarked
by the lifecycle-oracle work.

### Historical proposal 2026-11-28 — SDK server termination primitive

The SA14 B oracle passed all 24 required groups on native Windows/amd64,
physical Linux/amd64, native macOS/arm64 and additional WSL, at identical source
identity. It exercises both transports, chunked and unchunked HTTP, cleanup
witnesses, races, fault causes, exact identities and deliberately broken peers.
This qualifies the oracle's written cases, not the library's Stage 7 exit.

The isolated v1.9.0-pre.1 assessment passes 12 of 16 SDK scenarios. Four checks
(server-end and completion-first on each transport) fail with
`FAIL L04.server-cancel-missing: 'one'` at
`scripts/subscription_oracle.py:284`. Actual traces contain the acknowledgment,
exact handler cleanup and a correlated complete result; HTTP also closes the
stream. No cancellation notification appears. The same omission is present in
v1.8.0. This is a reproduced SDK prerequisite failure, not a weakened fixture
expectation or a regression introduced by framework guards.

Candidate `mcp/server.go:1376–1450` implements the listen lifetime, but has no
typed server cancellation method. The generic sending table contains the
notification (`mcp/server.go:2165`); calling a captured middleware handler with
constructed requests can reach that dispatch. This is not evidence of a
documented, validated termination API. The related
[upstream issue](https://github.com/modelcontextprotocol/go-sdk/issues/1263)
describes this entry-point gap and routing risks. A production repair must
validate the active listen and route to its exact stream, retaining SDK
ownership/private hooks; do not silently ship an out-of-band handler capture.

The original no-fork/pin policy and SA13's conditional adoption do not authorize
such an SDK change. Passes 3–6 are exhausted; no pass 7 runs unasked. All earlier
API rulings, SA13 A and SA14 B remain accepted; proposed status applies only to
this new strategy choice.

| Option | Resolution and cost |
| :--- | :--- |
| A — Prepare an upstream SDK repair (recommended) | Approve passes 7–10 to design, implement and qualify the smallest typed server-termination repair in an isolated SDK copy, retaining a reviewable patch/provenance artifact here. Validate active-listen IDs, precise stream routing, client/server cancel races, errors and shutdown with the unchanged oracle, then prepare adoption of an official fixed revision when available. Moderate repair/qualification work and external merge/release uncertainty; preserves upstream ownership and no maintained fork. Posting a contribution, publishing or changing another repository still requires explicit authorization. |
| B — Adopt a maintained fork dependency | Review and qualify a narrowly patched SDK under a real transitive module path/version, with license/provenance, import/mapping changes and update ownership. Higher migration and continuing maintenance cost; explicitly changes the no-fork policy. Prepare an exact distribution/implementation amendment before source execution. |
| C — Wait for a qualifying upstream revision | Retain both failures and the existing v1.8.0 pin until an approved upstream revision provides the needed behavior. No patch ownership, but an unknown delay; the library/first-consumer readiness gate remains pending. |

Recommended outcome: A. Good, because the protocol and both transports can use
one SDK-owned validated primitive instead of duplicating protocol dispatch.
Bad, because preparing a working patch does not make an official fixed
dependency available. Keep consumer readiness separate from scratch proof.

An upstream-style repair candidate is a typed server method for cancellation
of an active `subscriptions/listen`, with request ID inferred from a live listen
context or provided explicitly and checked against that session. It must set
the matching subscription metadata and internal routing context, propagate
send failures, and integrate with explicit server termination/shutdown without
sending server cancellation for ordinary client cancel or a non-listen request.
Absent/invalid/finished/foreign IDs, valid zero/string/large-integer IDs, caller
deadlines, wrong context, two concurrent streams and close races all require
positive/negative tests before adoption. The final SDK API remains subject to
the selected repair review; no library public API changes are inferred here.

A library-local replace directive or its vendor directory is not a transitive
dependency fix for downstream applications. Option B must use a genuinely
consumable module strategy; see the
[Go module replacement rules](https://go.dev/ref/mod#go-mod-file-replace).
Do not require the first consumer to repair this library's dependency graph.

| Case | Status and required outcome | Acceptance |
| :--- | :--- | :--- |
| SA15 — Both SDK revisions omit server cancellation during teardown | decided — owner subsequently selected a go-mcp-lib extension, as recorded below; the earlier upstream/fork/wait alternatives were not selected | Unchanged L04 and full oracle applied separately to unmodified SDK controls and the real library; extension state/routing/error/native qualification and eventual consumer graph proof |

At this historical proposal the next pass was paused. The owner's later
extension ruling replaces the proposed SDK repair direction; the public API
and exact implementation plan below still require review. Stage 7 remains
unqualified and the first consumer waits.

### Owner ruling 2026-11-28 — Implement SA15 as a go-mcp-lib extension

The owner instructed: fix the missing cancellation in this library as an
extension. Chosen option: "library-owned subscription termination". No upstream
repair, SDK fork or dependency replacement is selected. This explicitly amends
the earlier prohibition on library-owned core-method emission for the narrow
`notifications/cancelled` operation required by subscription teardown. It does
not authorize an undocumented SDK dispatch path or a parallel MCP runtime.

Good, because this library can supply the missing standard behavior through its
own validated transport boundary and downstream consumers receive the fix as
ordinary library code. Bad, because go-mcp-lib must now own the extension's
active-listen state, concurrency, transport-write/error semantics and upstream
compatibility tests. This is a Go API extension implementing a standard MCP
operation, not a custom wire method or new protocol/schema vocabulary.

Read-only grounding finds serialized outbound stdio frames in
`internal/transporthandle/stream.go:161–198` and the exact POST response writer
in `internal/transporthandle/http_server.go:125,177–219`. These are candidate
owned emission seams, not a completed feasibility qualification. The current
HTTP guard needs serialization before concurrent extension writes are safe.
Keep the original SDK connection and its private hooks; do not wrap a connection
in a way that loses those hooks, mutate the module cache, capture an SDK sending
handler for later invocation, forge private context keys, or write to an
unrelated/first-available HTTP stream. Preserve origin/header/raw/schema guards.

Use generated `protocol.RequestID` and `protocol.CancelledNotificationParams`
contracts, including exact string/integer identity and standard subscription
metadata. The extension sends and flushes the cancellation on the specific
live carrier before ending that SDK handler's owned child context. The SDK
continues to own resource dispatch, subscription registration/filtering and the
final completion result. Do not manufacture a successful SDK completion or
turn a transport cut into graceful termination. Capture wire-write failures
through existing classified errors and lifecycle state.

The root v1.8.0 pin still fails overlap and exact-ID controls, which a narrow
termination extension does not repair. Continue SA13's isolated candidate path
and controlled mapping/API/generator re-audit. Its condition is amended to
require full library-plus-extension conformance before adoption, while retaining
the unmodified candidate's four known L04 failures as separate evidence. Never
change the standalone SDK fixture to emit the missing notification or label the
SDK itself repaired. No root pin change occurs solely to accept this direction.

#### Public API review — SA17

One API style must be selected before source implementation. The signatures
below are proposals, not existing exports; all use context-first operations,
private SDK ownership and a single internal lifecycle implementation.

| Option | Proposed public contract and cost |
| :--- | :--- |
| A — Session method with canonical parameters (recommended) | Add `ServerSession.EndSubscription(ctx context.Context, params *protocol.CancelledNotificationParams) error` and an optional `ServerOptions.SubscriptionReady func(context.Context, *ServerSession, protocol.RequestID)` callback after acknowledgment is successfully written. Canonical DTOs preserve optional reason/extension data; the registry verifies that the ID belongs to an active listen on this exact connection. Extends the current session API with canonical protocol types; callers retain the session/ID delivered by the owned callback. |
| B — Opaque subscription handle | Expose a concrete `Subscription` through the owned listen request and an acknowledgment-ready callback; provide `End(ctx context.Context, reason string) error`. Identity/carrier remain private and each handle names one accepted listen. Stronger lifetime ergonomics, but adds a public type, readiness callback and callback reentrancy/ownership contracts. |
| C — Request-scoped termination | Add `EndSubscription(ctx context.Context, reason string) error` on the concrete owned request context and the sealed request interface. It uses privately retained listen identity and supports a worker retaining the owned request. Fewer new types; the method appears on non-listen request contexts too and must reject them, making discoverability less precise. |

For A, the owned readiness callback gives the consumer a session and exact ID
after acknowledgment; its control worker creates canonical cancellation
parameters and calls the method with its own bounded operation context. The
callback runs without registry/transport locks, may synchronously end its own
listen, and receives immutable identity data; nil installs no callback. Success
from EndSubscription means cancellation was written/flushed and the handler
was signaled to stop; it does not claim the later completion was delivered.
Completion failures remain observable through the owned lifecycle/carrier.
The implementation retains only internal active-handler context/cancel state
for routing/cleanup; caller operation contexts never become public configuration
or global state. ID metadata stays immutable across middleware snapshots.
Consumers do not need private SDK middleware or a polling loop to learn readiness.

| Case | Outcome | Required proof |
| :--- | :--- | :--- |
| SA17 — Public termination and readiness API | decided — owner selected A and approved the amended plan and passes 7–8: canonical-parameter session termination and an optional owned readiness callback | Consumer usage/API diff review; public external-package compile fixtures and snapshots |
| SE01 — Accepted active listen, stdio | decided — one validated cancellation with matching request ID and subscription metadata; stop handler; retain SDK completion | Real library wire oracle, exact cleanup and terminal response |
| SE02 — Accepted active listen, HTTP | decided — same messages on that listen's exact POST/SSE response; serialize writes and flush; no fallback carrier | Concurrent distinct response writers and filters; wrong-stream plant |
| SE03 — Missing/nil/malformed/foreign/non-listen/legacy identity | decided — classified validation error and no emission or unrelated cancellation | Canonical codec and registry positive/negative controls; invalid zero-value DTO versus valid integer zero |
| SE04 — Not yet acknowledged or rejected listen | decided — no pre-ack cancellation; report not-active/not-ready rather than waiting from inside dispatch | Held-ack/rejection controls and usable public readiness observation |
| SE05 — Empty reason and extension data | decided — preserve generated optional/absent semantics and valid extension fields; derive reserved subscription metadata from owned identity, reject conflicts | Actual generated codec round trips; conflicting metadata and malformed payload plants |
| SE06 — Client cancel/EOF/interruption | decided — distinguish causes; no new server-cancel intent for a client stop, no graceful success invented after a broken carrier | Both client cancellation forms, real cuts, preserved causes and fresh reconnect |
| SE07 — Concurrent/repeated end and completed handle | decided — serialize terminal ownership; one emitted cancellation at most; a loser returns a classified no-longer-active outcome, never cancels another listen | End/end, client/end and completion/end races, reused ID on a fresh connection |
| SE08 — Caller context canceled before commit | decided — return original cancellation/deadline classification without mutation or emission | Held writer/ownership and expired caller controls |
| SE09 — Cancellation/deadline/short-write/flush failure during emission | decided — retain cause and outcome uncertainty; terminate affected carrier safely; no success or blind retry; do not cancel an independent carrier | Blocked/short/failing writer and flush plants; bounded call/process cleanup |
| SE10 — Graceful session/server/Run shutdown | decided — quiesce ingress, end all owned active listens on live carriers, then drain/close; aggregate failures while still attempting required cleanup | Multiple listens, shutdown/end/client races, per-carrier faults, no deadlock/leaked registry/processes |
| SE11 — Compiler/target/concurrency/resource bounds | decided — ordinary CGO off, supported race lane CGO on only; bounded active state and no retention after cleanup | Native three-target matrix, additional WSL, race and resource/budget controls through existing gate owners |
| SE12 — Candidate adoption and transitive consumer | decided — unmodified SDK comparisons stay failing; complete real library behavior must pass, controlled pin/mapping audit and ordinary consumer dependency graph must qualify | Same unchanged L01–L07 oracle plus extension cases, generator/API checks and isolated downstream build without consumer replace directives |

Owner resolution: A, with the amended PLAN and passes 7–8 approved. A third
source revision requires another deviation review. This acceptance authorizes
implementation, not a qualification claim. The extension still must meet every
decided case before Stage 7 completion or a coherent phase commit.

### Accepted deviation 2026-11-28 — Abort contract and built-in stdio ownership

SA17 A remains accepted. Pass 7 exercised the existing owned IO seam in an
isolated, checksum-verified candidate copy on native Windows/amd64. The
cooperative writer control passed: cancellation plus connection close released
the blocked write with its original closed-pipe cause. The deliberately
non-cooperative writer remained blocked until the fixture explicitly released
and joined it. The qualifier retained exit 1 and all failure diagnostics.

The probe's original expectation was too broad: public `transport.IO` already
requires Close to unblock pending IO (`transport/transport.go:46–47`). The bad
writer does not meet that public contract; its failure is not evidence that
supported custom IO is infeasible. Preserve this as a broken-contract diagnostic
rather than claim a new SDK/runtime regression. Go's
[io.WriteCloser](https://pkg.go.dev/io#WriteCloser) only groups Write and Close;
the library's additional interruption contract is necessary. The
[net.Conn contract](https://pkg.go.dev/net#Conn) explicitly provides that guarantee.

There is a separate inconsistency in the pre-existing unqualified Stage 7 draft:
`transport/transport.go:22–31` feeds `stdoutWriter` into IO, but its Close is a
no-op and it erases any concrete file deadline capability. That adapter does
not implement the promised close-unblocks-write mechanism. The normal stdio
path therefore needs its own blocked-output qualification and a real native
abort mechanism while preserving the selected stdout ownership contract.
This wrapper was already present before pass 7; it is not the committed HEAD's
SDK StdioTransport adapter and no new production change introduced it here.
This is source evidence; pass 7 did not execute a blocked real stdout pipe on
all targets or prove that a particular native adapter solves it.

Do not reinterpret a caller timeout as cancellation of the underlying write,
detach a blocked writer goroutine, close borrowed stdout without authority,
drop stdio support, or change the negative test into a false successful runtime
case. Correct the case classification explicitly and qualify the actual native
adapter before claiming SE09. The new fixture's exact failed assertion remains
at `scripts/testdata/subscription_abort_test.go.txt:92`.

| Resolution | Work and cost |
| :--- | :--- |
| A — Preserve the API and borrowed stdout; qualify native abort adapters (recommended) | Keep SA17 A and the existing IO interruption obligation. Retain the non-conforming-writer failure as a separate diagnostic, add independently accounted contract-valid IO and actual blocked-stdio cases, and implement native cancellable stdio output without closing borrowed stdout or losing SDK hooks. Moderate-to-high platform work; assess owned descriptor/handle and deadline/abort behavior on all three native targets before adopting any mechanism. If no safe ownership-preserving adapter qualifies, stop rather than weaken SE09. |
| B — Transfer stdio stream ownership explicitly | Amend the public Stdio contract to transfer both streams, then implement/qualify native output configured for interruptible IO and connection-owned closure. Ownership alone does not make an arbitrary OS write interruptible: native cancellation/deadline proof remains required. Moderate platform work plus a deliberate breaking ownership migration; preserve SA17 A. |
| C — Expose explicit transport cancellation capabilities | Amend the custom IO/stdio assembly API to accept a typed context-aware output/abort capability, with qualified native adapters supplied by the library. Keep the same deadline/no-stranded-work guarantee and rejection diagnostics; arbitrary plain writers still need a genuine interruption implementation. Larger public API/consumer migration and adapter qualification; preserves SA17 A's session termination method. |

| Case | Status and required outcome | Acceptance |
| :--- | :--- | :--- |
| SA18 — Supported writer obligations and built-in stdio abort ownership | decided — owner selected A: preserve API/borrowed stdout, retain the broken-contract diagnostic, qualify native interruption and contract-valid IO; resume pass 8 without relaxing guarantees | Contract-valid IO, retained broken-contract diagnostic, actual blocked stdio and borrowed/owned descriptor behavior on all native targets, plus unchanged SE08–SE11 |

The owner selected A and authorized resuming pass 8. The approved SA17 API and
earlier owner rulings stay settled. No additional source revision beyond pass 8
is inferred; completion still requires the full extension exits.

### Accepted deviation 2026-11-28 — Portable closure witness and next source passes

SA18 A is implemented as a native adapter draft: Unix duplicates use nonblocking
IO and a private poll wake pipe; original nonblocking state is restored on close.
Windows duplicates pin each synchronous IO operation to its OS thread and use
CancelSynchronousIo for that thread, joining the operation before releasing its
handle. Stdio acquires streams at Connect, preserves the original SDK connection,
closes owned input and leaves application output open. The protocol exclusively
uses these streams while connected. This describes implementation, not a full
qualification or a bounded-driver-failure claim.

Pass 8's four native tests passed on macOS/arm64, physical Linux/amd64 and WSL.
On Windows/amd64, blocked output, borrowed-output state and real child-process
stdio passed. `TestNativeInputAbort` failed at
`internal/transporthandle/stdio_native_test.go:151–152`:
`FAIL SE09.owned-input-open: GetFileType |0: The handle is invalid.`
The assertion requires Stat on a closed file to wrap os.ErrClosed; Windows
instead reports a native invalid-handle error. This is a new fixture defect
from pass 8, not a justified relaxation of the owned-input-close requirement.
The Windows qualifier still exits 1. Native Linux's separate race lane passed.

Use an observable, portable closure witness. The Go
[File.Close contract](https://pkg.go.dev/os#File.Close) says a second Close
returns an error; pinned Windows source maps an already-closed Go file to
os.ErrClosed. Stat only promises a PathError on failure. A strong closure test
must distinguish proper owned-file closure from an open or merely invalid raw
handle. Retain the underlying IO error/cause checks and deliberately plant a
missing owned-input close before accepting a replacement witness.

Pinned scoped lint also fails: seven errcheck findings in the new native tests,
nine in the earlier Stage 7 transport draft, and an existing missing Error.Is
comment under pinned Revive. All must be corrected with explicit error handling
or retained observable causes, without exclusions, discarded errors or suppressions.
A first host had the wrong linter version; the qualified local tool reproduced
the findings, so the wrong-version run is not acceptance evidence.

| Option | Resolution and cost |
| :--- | :--- |
| A — Portable already-closed witness (recommended) | Replace the Stat sentinel assertion with a second File.Close that must report the already-closed Go-file condition; if the file remained open, that close succeeds and the assertion fails. Add a missing-owned-close plant, fix the lint/error-handling findings, and authorize passes 9–10 to continue the accepted extension plan and qualification. Smallest portable witness; no new public API or ownership change. |
| B — Closed-read behavioral witness | Prove the original owned file rejects Read with the closed-file condition; bound and join the deliberately broken open-reader control, then perform the same lint fixes and accepted extension work under passes 9–10. Slightly more test lifecycle code; directly checks unusable IO. |
| C — RawConn lifecycle witness | Prove the original file's RawConn.Control rejects access after owned closure and never invokes its callback; verify a still-open control and a missing-close plant, then perform the same lint fixes and accepted extension work under passes 9–10. More syscall-boundary test machinery, with no new public API. |

| Case | Status and required outcome | Acceptance |
| :--- | :--- | :--- |
| SA19 — Portable owned-input closure witness and continued source work | decided — owner selected A and approved passes 9–10: use an already-closed File.Close witness, add the missing-close plant, fix error handling/lint and continue the accepted extension plan without relaxing outcomes | Native four-test matrix, missing-close and existing abort/ownership/state plants, supported native race, pinned lint/documentation checks and remaining SE01–SE12 exits |

The owner selected A and authorized passes 9–10. SA17 A and SA18 A remain
accepted. Qualification, a coherent phase commit and any SDK adoption still
require all applicable exits; no consumer migration, push or tag is authorized.

### Qualification evidence 2026-11-28 — Extension passes 9–10; shutdown remains unqualified

SA19 A's portable closure/error-retention correction passed its named native
controls on Windows, macOS and WSL Linux. Deliberately missing owned-input
closure and dropped cleanup/body-close causes were rejected. This is evidence
for the named prerequisites, not complete native fault/deadline qualification.

Pass 10 implements SA17 A in the owned API without changing the root SDK pin.
Its isolated candidate-backed Windows run passed all sixteen existing stdio and
HTTP wire scenarios and three required Go groups. Deliberately bypassed active
state, wrong cancellation IDs and omitted cancellation were rejected in scratch;
all three new Go groups were observed failing under those controls. Scoped pinned
golangci-lint and Revive checks passed against the unchanged root dependency.

The aggregate qualifier failed both additional multi-listen shutdown cases:
stdio reported `Remote end closed connection without response`, and HTTP
reported `control shutdown failed with status 500`. The current observer does
not retain those failed response bodies or the fixture's stderr in its report,
so a production-versus-fixture root cause is not established. These are new
pass-10 execution paths. SE10, the complete platform/fault/budget/adoption exits
and Stage 7 remain unqualified; mcp-server-magictools is not yet cleared for
adoption. No qualified phase commit or dependency adoption occurred.

The accepted behavior and signatures above remain unchanged. The approved
source passes are exhausted; the paired PLAN preserves the exact evidence and
three continuation options for owner review before pass 11. This qualification
note grants no further source allowance and does not relax any decided case.

### Accepted amendment 2026-11-29 — Lifecycle ownership after the full audit

The owner selected pass-10 continuation C: complete the lifecycle ownership
audit and present the necessary restructuring and source allowance before
implementation. That audit is complete in
[0002-REPORT-subscription-lifecycle-ownership-audit.md](../reports/0002-REPORT-subscription-lifecycle-ownership-audit.md).
Earlier accepted choices remain historical owner rulings. After reviewing the
audit, the owner selected SA20 A and approved L1–L4 and up to eight additional
source/build passes beginning at 11, at most two revisions per subphase. The
case refinements below are accepted; feasibility failures still stop execution.

The audit establishes a source-level ordering race: the owned shutdown worker
can call SDK Close after stop signaling but before the final response. In the
candidate SDK, Close sets connClosing and the final response writer checks that
state. It also finds readiness/retirement transitions outside the operation
gate, failure notification before cleanup completion, lost outcome uncertainty,
HTTP deadline/lifetime problems, unqualified native abort faults, and a resource
broadcast API that discards the supplied context and delivery errors. This is
broader than a single shutdown assertion. The exact dynamic cause of the two
pass-10 shutdown failures still needs retained control/stderr/wire evidence.

#### SA20 — Choose the lifecycle repair structure

| Owner review item | Status and authority |
| :--- | :--- |
| Pass-10 continuation scope | decided — owner selected C on 2026-11-29: full lifecycle audit and documentation, no further implementation |
| SA20 repair strategy and L1–L4 source allowance | decided — owner selected A and approved the paired L1–L4 plan and source allowance on 2026-11-29 |

| Option | Structure, consequence and cost |
| :--- | :--- |
| A — Explicit lifecycle states with short locks and operation gates (recommended) | One private connection/operation owner records admission, acknowledgment commit, terminal reservation, handler return, wire outcome, SDK drain and joined cleanup separately. Context-aware operation/carrier gates order writes; typed carrier observations supply completion facts without replacing SDK connections. Moderate-to-high coordinated repair and test work; reuses the existing architecture with explicit invariants and fewer distributed boolean implications. |
| B — Per-connection actor | A bounded event/command queue owns those same states; separate tracked IO workers perform writes/aborts and report results so the actor never waits for IO or callbacks. Highest queue, backpressure, reentrancy and worker-lifetime machinery; preserves the same API and SDK ownership, with a single event-order authority. |
| C — Repair the current distributed fields with explicit completion barriers | Retain the existing operation/Failure structures and add every missing readiness, wire-completion, abort and cleanup barrier, with documented cross-object predicates. Lowest initial structural churn but higher ongoing proof/maintenance cost; all audit findings and identical gates still have to pass. This is not permission to patch only the two failing shutdown cases. |

Chosen option: "A — Explicit lifecycle states with short locks and operation gates". Good, because the state transitions become reviewable while
remaining idiomatic Go using private concrete types, short mutex sections,
channels for observable completion and contexts for cancellation. Bad, because
the runtime and carrier guards must change together and require deterministic
interleaving tests. B is viable but introduces an additional queued subsystem;
C is viable only with the same complete proof across more distributed state.
No option permits a fork, private SDK-key access, captured handler invocation,
lost errors, skipped cases or weaker native ownership.

#### Accepted lifecycle rules

* Keep the selected SubscriptionReady and EndSubscription signatures. End
  success remains written/flushed cancellation plus stop signaling. A handler
  return is never a final-response or cleanup receipt.
* Observe wire admission and the actual final response write/flush, including
  rejected and short-circuited calls. Bind admitted work to its SDK request
  context when available. Keep internal generation identity until retirement;
  a captured operation must not emit for a later reuse of its wire ID.
* Session-plus-ID End selects the current active invocation on that connection.
  An old saved ID has no public generation token; document that limitation.
  Reuse of completed JSON-RPC IDs remains supported. No lifetime tombstone set,
  ID-reuse ban or silent serialization of independent listens is introduced.
* Serialize acknowledgment commit/readiness and terminal reservation with
  update admission. Invoke readiness outside all ownership locks. A pre-ack End
  returns not-ready. Pin both client-cancel/server-end orders and the write
  commit boundary; SDK client-response suppression remains authoritative.
* Quiesce ingress, end active listens on live carriers, observe all required
  handler and wire outcomes, then call the original SDK Close. Await the actual
  SDK/carrier/abort cleanup joins before reporting completed shutdown. An
  uncooperative operation returns an explicit incomplete outcome within the
  accepted bound while its unfinished work remains accounted.
* Accepted canceled-first-call policy: a Shutdown context already canceled
  before shutdown initiation returns its cancellation without starting teardown.
  The first valid initiator owns the shared shutdown attempt, bounded by its
  earlier deadline and five seconds. A later caller's cancellation ends only
  that caller's wait. Later observers can await retained cleanup and its actual
  failure; they do not restart teardown or erase uncertainty.
* Err may report a cause before cleanup finishes. Wait observes actual lifecycle
  completion, or its caller deadline with retained diagnostic causes. Failure
  notification, cleanup completion and outcome uncertainty are separate facts.
  Preserve primary, distinct SDK/secondary, and cleanup causes without replacing
  one with another or growing a repeated native-error chain indefinitely.
* Preserve application HTTP deadlines and the ResponseWriter lifetime. Ordinary
  SDK writes and extension writes share bounded carrier ownership. Unsupported
  deadline/abort capabilities and native permanent faults are feasibility
  gates, not permission to disable supported behavior or leave detached IO.
* Preserve SDK recipient/filter dispatch for ResourceUpdated. Prove an isolated,
  per-publication transfer of context/outcomes through public SDK parameter and
  sending-middleware seams; remove any private marker before wire encoding and
  retain normal next invocation. No global last-error state or duplicated filter
  registry. An infeasible seam returns for review before implementation proceeds.
* Reuse the same owner for callback views and accepted progress APIs. Propagate
  immutable per-operation codec/carrier budgets through their existing owners.
  Do not implement Stage 8 quotas as an unreviewed fix or hand-edit generated
  codecs. API removals, input capabilities and controlled SDK/generator adoption
  remain the existing Stage 7 integration work.

#### State and verification table

The LO rows refine the existing SA/SE outcomes; their test names are required
acceptance groups, not claims of installed or passing gates. The owner accepted
these outcomes with SA20 A; each still requires implementation and proof.

| Case | Status and accepted outcome | Required acceptance group |
| :--- | :--- | :--- |
| LO01 — Server/session/Run shutdown with pending final responses | decided — quiesce, terminate listens, observe final wire outcomes, then SDK Close and joined cleanup; no lost ordinary-request response | TestLO01ShutdownDrain |
| LO02 — Handler return, rejection, queued request, client cancel, EOF and ID reuse | decided — separate admission/handler/wire/cleanup facts, exact generation, SDK response suppression and original cause; no early retirement or foreign emission | TestLO02OperationRetirement |
| LO03 — Ack/update/end and empty accepted filters | decided — ordered readiness commit, no post-ack lost delivery, pre-ack rejection, unlocked synchronous callback; preserve immediate completion for an empty accepted filter | TestLO03ReadinessOrdering |
| LO04 — Failure before cleanup, close errors and uncertain writes | decided — Err retains causes/uncertainty; Wait awaits actual completion or deadline; no fallback/cleanup cause loss | TestLO04FailureAndCompletion |
| LO05 — Expired first caller, simultaneous observers and uncooperative handlers | decided — accepted initiator/observer policy above, bounded waits, one shutdown attempt and retained unfinished work | TestLO05ShutdownOwnership |
| LO06 — HTTP deadlines, wrapper capabilities, flush failure and handler return | decided — preserve caller policy and exact POST ownership; no writer/abort access after ServeHTTP; capability feasibility proven before adoption | TestLO06HTTPWriterLifetime |
| LO07 — Native permanent cancellation/wake/device faults | decided — bounded truthful operation/cleanup outcomes, bounded retained errors, borrowed stdout preserved; no detached or falsely joined native IO | TestLO07NativeAbortFaults |
| LO08 — Concurrent resource publications and partial delivery faults | decided — per-call context and outcome attribution through normal SDK dispatch, no hidden marker on wire, no cross-call error loss | TestLO08PublicationOwnership |
| LO09 — Ordinary SDK ack/update/final writes blocked before or during End | decided — active carrier write has an abort owner; expired queued End cannot commit later or abort an unrelated carrier | TestLO09CarrierWriteOwnership |
| LO10 — Failed controls, fixture exit, stderr pressure and missing cases | decided — retain bounded diagnostics plus terminal wire observations; independently account every shutdown/fault case and preserve all failure statuses | TestLO10QualificationEvidence |
| LO11 — Public connection views, lifecycle and progress entry points | decided — shared owner/cause across Connect and callbacks; apply already accepted D1/D2 contracts without parallel state | TestLO11SharedViews plus TestSA01ModernAPIContract and TestSA02ProgressOwnership |
| LO12 — Per-operation bytes/depth, publication inputs and duplicated validation | decided — existing immutable policy reaches every required codec/guard, one owner per identical check, no generated hand edit or mutable global | TestLO12BudgetAndCheckOwnership plus TestSA07EndToEndBounds |

The owner approved up to eight further source/build passes, beginning at 11,
divided among four repair subphases with at most two revisions each. Each subphase must have
its decided cases tested and deliberate defects caught before advancing; a
third revision still requires a deviation review. No phase commit or consumer
readiness claim follows from audit completion.

### Accepted deviation 2026-11-29 — Bind HTTP abort capability before opaque middleware

SA20 A and its LO outcomes remain accepted. L1's real public-library feasibility
case now establishes a missing capability: an ordinary flushing HTTP middleware
wrapper can permit acknowledgment, yet hide both SetWriteDeadline and Unwrap.
EndSubscription then returns `feature not supported` at
internal/transporthandle/http_server.go:289 without emitting cancellation. The
test uses a real net/http listener and the same protocol assertions as the
passing server-end case. It is not the earlier deliberately non-conforming IO
writer. No production source or root dependency changed for this reproduction.

Go's [ResponseController contract](https://pkg.go.dev/net/http@go1.27.4#ResponseController)
provides optional operations through the writer or its unwrapping chain and
returns ErrNotSupported when an operation is unavailable. Its ordinary
ResponseWriter interface does not supply an abort operation. Cancellation of a
context does not by itself add one to an opaque writer. Clearing an unknown
application deadline or returning from ServeHTTP while a borrowed writer worker
remains active cannot supply the missing safe capability.

The accepted plan requires this feasibility failure to return for review before
dependent production implementation. The remedy needs an explicit way to bind
the real response's abort authority while it is available. This adds assembly
API/contract beyond the previously selected SubscriptionReady/EndSubscription
signatures, so it is not silently implemented under SA20 A.

#### SA21 — Choose the HTTP abort binding surface

All options preserve the existing public subscription signatures, original SDK
connections, SDK dispatch/filter ownership, caller-owned HTTP listener, existing
HTTP deadlines and the exact POST response. No option permits removing the
opaque wrapper case, closing a shared HTTP/2 connection to abort one response,
using global writer lookup, or declaring detached IO completed.

| Option | Concrete surface, assembly and cost |
| :--- | :--- |
| A — Outer abort boundary handler (recommended) | Add transport.HTTPAbortBoundary(next http.Handler) (http.Handler, error). It wraps the application chain at the serving boundary, retains that request's original response controller in a private lifetime-managed binding, and passes the binding through the request context across opaque middleware. Existing HTTPHandler uses that binding or directly available standard capabilities. Moderate implementation and application assembly work; keeps ordinary net/http composition and avoids per-request user callbacks. |
| B — Explicit per-request abort factory | Add HTTPServerOptions.ResponseAbort func(context.Context, http.ResponseWriter, *http.Request) (func(error) error, error). The application returns the exact response's abort operation from its serving stack; the library owns invocation/join lifetime and propagates its errors. Moderate-to-high contract and callback testing cost; useful for custom serving stacks, but the application must correctly provide bounded, idempotent response-local interruption. |
| C — Response-writer adapter | Add transport.WithHTTPResponseAbort(writer http.ResponseWriter, abort func(error) error) (http.ResponseWriter, error). The application supplies its already-wrapped writer and the original response's abort action where both are available. The returned adapter forwards response/flush capabilities and exposes a library-recognized abort capability; the runtime owns the active-use lease and join. Moderate adapter testing and per-wrapper integration work; no request-context assembly helper, but more application wiring than A. |

Chosen option: A, accepted by the owner on 2026-11-29. Good, because a standard outer http.Handler can capture the
original response capability without modifying the opaque middleware or taking
listener ownership. Bad, because applications with such middleware need an
explicit outer boundary in their assembly. B/C can provide the same safety for
custom stacks, with additional caller-supplied interruption obligations. These
were the reviewed alternatives; acceptance is not a passing capability proof.

For A the intended assembly is:

```go
protocolHandler, err := server.HTTPHandler(nil)
// Handle err before assembling application middleware.
handler, err := transport.HTTPAbortBoundary(applicationMiddleware(protocolHandler))
// Handle err before setting the application's http.Server.Handler.
```

Binding acquires no new socket and clears no application deadline. Its private
capability is scoped to one actual response, independent of local connection ID
or JSON-RPC ID. The owner must stop new abort leases and join already-acquired
ones before returning the borrowed writer. Nested boundaries are idempotent for
that request. If the real serving stack supplies no interruptible response
capability at all, that remains a concrete configuration/feasibility error;
neither an opaque wrapper nor a callback can manufacture an absent capability.

| Case | Status and required outcome | Acceptance |
| :--- | :--- | :--- |
| SA21 — Public HTTP abort binding and added L1 allowance | decided — A; owner approved the paired continuation and two added L1 revisions, passes 13–14, with the total ceiling extended to 20 | HA01–HA05 and the L1 feasibility exit |
| HA01 — Opaque middleware over a standard response | decided — retain the unchanged opaque wrapper and protocol assertions; bind real response abort authority before it is hidden; successful End emits/flushed cancellation and preserves SDK completion | Real HTTP/1 and HTTP/2, independently active responses and wrong-binding plant |
| HA02 — Missing/unusable binding | decided — report explicit configuration failure before acknowledging a listen that requires an unavailable capability; no late feature-disable success | Unbound opaque and non-interruptible underlying writer controls |
| HA03 — Expired/foreign/reused response binding | decided — no emission or abort on another response, and no access after handler return | Exact response identity, nested boundary, handler-finish/abort races |
| HA04 — Caller write deadline, blocked write, flush/error and cleanup | decided — preserve deadline policy, bound the operation, retain original/secondary causes and uncertainty; join actual owned abort work before returning writer ownership | Real WriteTimeout, short/blocked/flush faults, retained-error and late-abort plants |
| HA05 — Nil/duplicate/nested assembly and normal default | decided — construction rejects missing required inputs; nesting is idempotent; plain net/http behavior needs no opaque-wrapper callback | Construction, nested-use and default/direct-controller controls |

The owner approved two additional L1 revisions for this binding proof and the
evidence-driver correction, then the original L2–L4 work with its existing
two-revision limits. The total allowance extends through pass 20. Feasibility
failures still stop dependent implementation; acceptance does not waive the
remaining L1 exits. Earlier accepted decisions remain recorded above.

### Evidence correction 2026-11-29 — SA21 pass-14 qualification is incomplete

SA20 A, SA21 A and HA01–HA05 remain accepted. Pass 14's public/native fixture
failed normal dependency compilation because its injected native calls referred
to declarations present only in internal test files. Seven native groups passed;
the three public-SDK groups and mutation controls remained unexecuted. This is
a new fixture integration defect, not evidence against the unexecuted public
SDK seams. The PLAN records the exact compiler errors and a proposed continuation.

The HTTP/2 isolation fixture also failed: its second response survived on the
same connection, but its first empty response ended without the asserted
interruption. Returning immediately after requesting a deadline is not an actual
abort/join witness. Go 1.27.4's HTTP/2 implementation distinguishes a strictly
past deadline from its queued deadline path; the current time.Now() argument and
handler-return ordering need controlled verification. This observation does not
establish that every HTTP/2 abort is broken or qualify the exact failure's cause.
The selected response-local abort and lifetime contract is unchanged. The failed
assertion remains mandatory, and the earlier pass-13 Linux result cannot certify
the newer source or this Windows outcome. No new source allowance is granted by
this evidence correction.

### Owner ruling 2026-11-29 — Separate SDK and native qualification contexts

| Case | Owner ruling and verification |
| :--- | :--- |
| L1 pass-14 fixture/HTTP/diagnostic continuation | decided — B, separate SDK/native scratch modules; approve L1 passes 15–16 and overall ceiling 22; retain SA20/SA21 and all assertions, repair actual HTTP abort observation and Go build diagnostic retention, then qualify both contexts before L2/L3 |

Chosen option: B. Good, because the SDK probe uses native dependency sources
without fault-injection rewrites, while the native prototype keeps its private
test-only hooks in its own test binary. Bad, because two distinct build contexts
need explicit inventory and evidence accounting. This does not adopt the SDK,
alter native production behavior or qualify any unexecuted case.

### Accepted continuation 2026-11-29 — Observe actual SDK closing admission

The owner selected A and approved this continuation after both B-approved L1
revisions failed. Earlier architecture and owner rulings remain accepted. Separate scratch
contexts work: native feasibility, the compiler diagnostic controls and Windows
HTTP qualification passed. The remaining public SDK carrier fixture fails its
close-state witness on all three native platforms. The initial text correction
in pass 16 did not address the deeper mistake: the pinned SDK deliberately
allows outbound notifications while an incoming request remains in flight.
NotifyProgress therefore cannot establish that Close has entered its closing
state while the fixture holds that request. Its successful notification is
consistent with the SDK contract, not evidence that Close was not entered.

The SDK candidate's internal/jsonrpc2/conn.go:266–299 and 785–798 establish the
notification exception; Call at 307–344 checks closing admission unconditionally.
The public Ping method uses Call and maps its closing result to the exported
ErrConnectionClosed sentinel. An alternative witness is a valid inbound modern
request whose rejected response is observed through the public structured
logger, correlated by request ID. Neither requires replacing the SDK connection,
private context keys or changes to the upstream dependency.

| Case | State, outcome and verification |
| :--- | :--- |
| Existing held-listen close witness | decided — A, a public SDK request and responding raw peer. Retain actual final-write, original-connection and cleanup assertions and reject a deliberately absent Close in the carrier fixture. |
| Additional source allowance | decided — approve L1 passes 17–18 and overall ceiling 24; L2/L3/L4 retain at most two revisions each, after the complete L1 exit. |

Chosen option: A. Good, because the exported request result and
errors.Is provide a direct public contract witness; the raw peer must answer
any probe admitted before Close so the observer itself creates no blocked work.
Bad, because the fixture gains a request responder and must prove its cleanup.
B has moderate additional structured-log correlation work and depends on the
pinned logger event shape. C adds investigation time and leaves the source
repair pending. Doing nothing preserves a failed L1 exit and blocks L2/L3.

### Owner ruling 2026-11-28 — Explicit modern transport recovery

The owner selected A after reviewing Stage 7's recovery ambiguity. This
clarifies the existing modern-only policy; it does not enable legacy replay.

| Case | Ruling and acceptance owner |
| :--- | :--- |
| Valid modern stream interrupted after acknowledgment | decided — expose the interruption through an owned lifecycle/error API; caller reconnects, opens a fresh subscription, observes its acknowledgment and refreshes state; `TestD06TransportQualification`. |
| Interrupted tool operation with no final response | decided — report interruption with execution outcome unknown, never automatically reissue its side effect; `TestD06TransportQualification`. |
| Corruption, invalid revision or downgrade/fallback | decided — retain the first rejection, close the original SDK connection and expose no invalid bytes or recovery requests; `TestG08PredecodeGuards` / `TestG12ModernOnly`. |
| Cancellation or explicit close during recovery | decided — honor the caller context and explicit ownership; no background subscription retry or hidden process supervision; lifecycle tests. |

The client does not automatically recover subscriptions. Reopening a modern
subscription does not replay missed events or establish exactly-once delivery.
The caller supplies recovery policy and state reconciliation. Preserve the
malicious event-ID/retry fixtures as fail-stop controls even though modern
positive recovery uses fresh POST requests. The PLAN retains the original
wording and records this approved clarification rather than treating legacy
GET replay as modern behavior.

### Qualification evidence 2026-11-28 — R1–R5 prerequisite repairs qualified

The paired PLAN's dated R5 exit supersedes the earlier unqualified execution
notes below. R1–R5 prerequisite repairs are qualified, including the actual
SDK-free consumer, live Option D callbacks, stable callback-signature deletion
proof, mandatory dispatch/final-output guards, minimum/preferred compiler
matrices on all three native targets, additional WSL, separate physical-Linux
race checks, actual bypass plants and the canonical Make pre-add/lint exit.
The original Stage 0–6 reports retain historical observations with links to
that current evidence; they are not standalone release certificates.

The Windows floor event loss was reproduced in the common runner with a
preferred-compiler producer. Inspecting file metadata instead of its shared
output cursor fixes capture while preserving limits, timeouts, retained output
and strict event accounting. Real native producer comparisons and deliberately
missing/altered records verify the repair. Only verified synthetic payload logs
are released by the stress probe; ordinary and unexpected gate logs remain.
Linux's full temporary-volume failures are preserved as failures; same-source
verification on a volume with sufficient capacity passed without changing
assertions or pins. The PLAN records the identities and exact results.

No architectural scope is being reduced: Stage 7 transport/raw-frame/lifecycle
policy is unimplemented, and later resource/readiness/conformance/security and
release obligations remain. R5 qualifies the owned runtime boundary, not an
application's production transport use. Stage 7 execution and the first
consumer's migration still require the owner's separate authorization.

### Owner update 2026-11-28 — First consumer

| Case | Owner ruling |
| :--- | :--- |
| First consumer ordering | decided — `mcp-server-magictools` is the first consumer; its actual compatibility and transport checks precede a readiness claim. |

The owner named `mcp-server-magictools` as the first consumer. This supersedes
the earlier first-consumer ordering for gobble; the client/server capability
requirements and Option D ruling remain. R5's canonical runtime/API exit is
the integration checkpoint. Stage 7's guarded transport and lifecycle exit is
required before that runtime evidence can qualify actual stdio/HTTP use. A
consumer-specific compatibility assessment is read-only until its implementation
is separately authorized; this update does not authorize another repository's
mutation or claim consumer readiness.

### Qualification evidence 2026-11-28 — Stable input callback envelopes

Option D's runtime callback slots now use the owned `InputHandler` signature
over generated `InputRequest`/`InputResponse` envelopes, independent of
feature-specific parameter/result names. The private adapter selects the
capability-specific callback and rejects a response variant of the wrong
method. Real callback/state/response cases through tools, prompts and resources
and the response-variant bypass plant passed the preferred native matrix.

G25's scratch design proof now deletes eleven generated sampling/roots message
DTOs and their dependent declaration helpers, removes private method
projections and replaces private fulfillment with unsupported-operation stubs.
A stable-signature consumer still compiles. Introducing a dependency on a
deleted roots DTO fails compilation; separately changing the input-handler
signature fails consumer compilation. Those controls passed on all three
preferred native targets and WSL. This establishes the retained callback
signature boundary; application logic using a removed feature's deleted helper
would still need migration. No hypothetical future SDK has been qualified,
no stub is installed in the live runtime, and the separate Windows minimum-
compiler event rejection in the PLAN leaves R5 as a whole unqualified.

### Qualification evidence 2026-11-27 — Optional roots params in Option D

R5's pass-3 probe found a concrete limit in the existing public-codec assumption:
the pinned SDK map decoder rejects a canonical `roots/list` input request whose
optional `params` is absent with `unexpected end of JSON input`; the same SDK
decoder accepts an empty params object. Owned canonical decoding accepts both
valid forms and rejects explicit null. Preserve that owned contract. The
private bridge may project the already validated absent form to an empty SDK
params object in a detached copy before invoking the public SDK codec. This
refines G23/G24's existing conversion boundary; it grants no relaxation of
canonical validation, deprecated-symbol policy or immutable caller inputs.

`TestInputRequiredRootsAdapter` exercises absent and empty valid controls,
explicit-null rejection, the actual SDK decoder difference and unchanged owned
bytes. The live SDK-free consumer exercises the omitted form through tools,
prompts and resources. A scratch plant removing the adaptation failed with
`FAIL valid omitted roots params rejected`. These observations establish the
specific codec boundary; R5 as a whole remains unqualified pending the PLAN's
race, plant, matrix and pre-add exits.

### Amendment 2026-11-27 — Functional runtime placement accepted

The accepted [0014-MADR-organize-mcp-runtime-package.md](0014-MADR-organize-mcp-runtime-package.md)
and approved PLAN supersede this record's original root-runtime placement.
The canonical runtime is `mcp/`, with its runtime-only private bridge at
`mcp/internal/sdkbridge/`; codec, generated protocol and shared root validation
retain their responsibilities. Consumer runtime imports add `/mcp`. The module
identities, runtime semantics and generation pins remain unchanged. Original
path references retain their historical context; current implementation
locators and the R4/R5 continuation use the functional paths.

### Amendment 2026-11-27 — Hook-discovery repair allowance accepted

The owner selected A after the pass-6 hook-discovery defect. The canonical
pre-add entry already required by ML01 must include a literal target declaration
recognized by the installed hook. Keep the shared dispatcher and prove that
standalone and combined Make goals still execute it once. The earlier pass-6
limit below records the historical approval; this later ruling extends it once.

| Case | Input or state | Owner ruling and verification |
| :--- | :--- | :--- |
| ML01 hook integration | Shared-only target is invisible to the installed hook | decided — authorize R3 pass 7 for the literal target, a broken scratch discovery control, actual standalone/combined dispatch and native qualification; no hook bypass or change, no pass 8. |

### Amendment 2026-11-27 — Canonical Make foundation and lint repair accepted

The owner selected A from the Makefile/prerequisite repair prompt after requiring
`make lint` to pass. A thin Makefile now belongs to the R3 prerequisite scope:
it dispatches to the existing Python check owners, including a real
`pre-add-check` target discoverable by the installed agent hook. This does not
advance the full Stage 9 receipts, security integration or readiness graph.
No shell orchestration, global-hook change or upstream-forge configuration is
included. The existing accepted architecture and historical rulings remain.

Preserve the legacy lint findings through explicit modern documentation/naming
rules in the pinned lint stack and fix their producers. Generated code remains
analyzed, with no exclusions or suppressed assertions. Correct generated marker
placement and method documentation in the emitter, never by editing owned
output. Review and qualify the resulting new output hashes before publication;
preserve the prior reviewed inventory as evidence. Input/profile/SDK/schema pins,
public signatures and runtime semantics remain fixed. This precedes the accepted
[0014-MADR-organize-mcp-runtime-package.md](0014-MADR-organize-mcp-runtime-package.md)
relocation; its unchanged-generated-bytes requirement uses this qualified
post-repair baseline.

The prescribed broken-input probes found that golangci-lint 2.15.0's Revive
adapter sets `ignore-generated-header` false internally, which makes Revive
1.17.1 omit generated files even with golangci exclusions disabled. Use
standalone Revive at that same version as the sole owner of these four rules,
with `ignore-generated-header = true`. Keep the other analyzers in the pinned
golangci runner. This is a correction to the execution mechanism inside ML02,
not permission to drop a finding class or add an exclusion. Tool versions and
the builder are verified during explicit preparation and normal lint.

| Case | Input or state | Owner ruling and verification |
| :--- | :--- | :--- |
| ML01 | Make entry points, independent modules, or combined targets | decided — one Python implementation and one matching leaf per invocation; both modules accounted; Make selector/dispatch tests and a deliberately failing scratch target. |
| ML02 | Missing handwritten/generated export docs, package docs, naming or blank-import explanation | decided — modern lint fails without changing public signatures; fix source/emitter and prove each rule catches a broken scratch input, including generated files. |
| ML03 | Marker after package clause, or undocumented generated methods | decided — emitter produces a standard leading marker and method docs; parser-based header/doc checks reject the previous malformed placement and an omitted method comment in scratch. |
| ML04 | Changed generated byte identity after the documentation repair | decided — retain the previous review, capture and qualify the new inventory, then use verified publication; no handwritten output patch, pin substitution or hash-only blessing of current files. |
| ML05 | Heavy Make target, missing fleet wrapper/tool or unsupported mode | decided — use the existing host selection/queue contract, preserve diagnostics and nonzero failures, keep normal CGO off, and leave unimplemented product readiness nonzero. Make/runner failure controls and native qualification. |

The owner approved the focused A scope, not the larger validation-graph option.
The existing R3 allowance ends at pass 6; this ruling does not grant pass 7.

### Owner ruling 2026-11-29 — Spec-defined era interoperability

The owner ruled: "follow the spec. if it maintains a fallback we need to."
The 2026-07-28 specification defines dual-era clients and servers. A client
probes and falls back to `initialize` per transport binding; a server **MAY**
serve legacy and modern clients on one endpoint
([versioning and compatibility](https://modelcontextprotocol.io/specification/2026-07-28/basic/lifecycle)).
This ruling supersedes two earlier statements. One is "Protocol policy is
modern-only for this project" (Scope and ownership). The other is
"Compatibility with legacy MCP servers is out of scope" (Artifacts and large
transfers). Both are kept above as historical text. Modern-only remains
available as an explicit narrowing option, not the default.

| Case | Input or state | Owner ruling and verification |
| :--- | :--- | :--- |
| ER01 | Library client or server meets a legacy (`2025-11-25` and earlier) peer | decided — dual-era behavior as specified; rows EI01–EI10 of [0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md](0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md) hold the outcomes and tests. |
| ER02 | Existing tests asserting legacy rejection (G12) | decided — re-expressed as modern-only narrowing tests under EI07; no assertion is dropped. |
| ER03 | Deprecated HTTP+SSE legacy transport | out of scope — Deprecated in the specification; no fleet server uses it. |

### Owner ruling 2026-11-29 — No OpenAPI or OpenRPC API description

The owner ruled: "we will not adopt openapi standards." This followed
[0017-REPORT-openapi-adoption-assessment.md](../reports/0017-REPORT-openapi-adoption-assessment.md).
The MCP schema input (JSON Schema 2020-12) remains the single protocol contract
source. The Go API inventory remains the library contract.

| Case | Input or state | Owner ruling and verification |
| :--- | :--- | :--- |
| OA01 | API description standard for go-mcp-lib | decided — no OpenAPI and no OpenRPC document is produced or maintained. Contract checks stay on the generated protocol and the Go API inventory. |
| OA02 | Bridge between OpenAPI and MCP tools | out of scope — no consumer needs one. A future need requires its own MADR, placed outside the core `mcp` closure. |

### Amendment 2026-11-29 — Consumer-gated v0.x release track accepted

Status: accepted. The owner selected FA20 A and accepted
[0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md](0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md)
on 2026-11-29. A v0.x adoption release is now gated on
consumer-traceable rows instead of the full Stage 8–10 contract. That contract
becomes the v1.0 track and is retained in substance. Stage 7's L1 stops at the
state recorded for pass 16. L2–L4 move to the v1.0 track and are re-justified
there against consumer evidence. The root pin stays go-sdk v1.8.0 stable for
v0.x. This amendment does not certify Stage 7 and does not relax any v1.0
criterion; it reorders release gates.

### Pointer note 2026-12-11 — Go-pin-only changes to the generator inputs

`go.mod` and `tools/versions.json` stay reviewed generator inputs, so a change
to them moves the identity chain. For a change that touches only the Go pins,
`scripts/refresh_generation_pins.py` is the standing route: it refuses every
`go mod edit -json` field of `go.mod` other than the `go` and `toolchain` lines
and the tidy moves between the direct and indirect blocks (`GoDebug`, `Tool`
and `Ignore` included), refreshes the derived identities and publishes through
`mcpgen generate`. Any other input change keeps the review boundary this record
sets. Recorded by
[0020-MADR-move-go-toolchain-pin-to-1-27-5.md](0020-MADR-move-go-toolchain-pin-to-1-27-5.md)
S24.

### Amendment 2026-12-27 — go-sdk pin moves to v1.9.1 (pointer)

The owner ruled on 2026-12-27, verbatim: "options 1 and 2 both. for the go-sdk bump, amend the appropriate madr/plan
related to version updates, determine the immediate blast radius, and let's get that in place absolutely as fast as
possible. put all focus on getting us on go-sdk 1.9.1 now." The sentence "The root pin stays go-sdk v1.8.0 stable for
v0.x" (amendment of 2026-11-29 above) and the `v1.8.0` baseline under "Dependency and release policy" are superseded
for the move to `v1.9.1`, which
[0032-MADR-move-the-go-sdk-pin-to-1-9-1.md](0032-MADR-move-the-go-sdk-pin-to-1-9-1.md) decides (its rows U1 to U34,
`status: proposed` while its open rows stand). The rest of the dependency policy stands: an exact module version,
"latest" checked at a release decision, no floating resolution, and a reviewed route for every generator-input change.
A later go-sdk move is its own pair, as 0020, 0027 and 0032 are.

Note 2026-12-27 (0032 record pass 2): the owner ruled 0032's open rows the same day; 0032 is `accepted` with rows U1 to
U36 and ships as `v0.3.0`. Its row U5 adds an SDK-pin mode to `scripts/refresh_generation_pins.py`, so the standing
route above (0020 S24) also refreshes the identity chain for a go-sdk pin move: the go-sdk require line, its `go.sum`
lines, the SDK version in `tools/versions.json` and every declared SDK version site, with an `api.json` change accepted
only in the SDK identity fields and the aliased types' surfaces.

### Amendment 2026-12-28 — LC02: a CRLF Makefile is refused by name, and the apply path writes LF

Row LC02 above is unchanged and stands. Two behaviours are added to it by
[0034-MADR-fix-windows-test-defects-before-v0-3-0.md](0034-MADR-fix-windows-test-defects-before-v0-3-0.md) (rows W7 and
W10; the owner ruled "Refuse by name (Recommended)" and "Pull into 0034 (Recommended)" on 2026-12-28):

* When the existing `Makefile` holds CRLF line endings, `cicd_scaffold` refuses before it parses ownership with "Makefile
  has CRLF line endings; the managed section is byte-exact LF", exits non-zero and writes nothing, instead of the
  misleading "expected one dispatcher recipe ...; found 3". It never normalises the user's bytes. Test:
  `TestLC02CRLFRefusal`.
* A real apply writes the managed files byte-exact LF on every host (`newline="\n"` in `cicd_scaffold._write`), so an
  apply on Windows never produces the CRLF Makefile that the first rule refuses. Test: `TestLC02ApplyWritesLF`.

### Source map for review

Local code references are reproducible using repository, revision, path, and
symbol. They avoid machine-specific paths and links outside this documentation
tree. Line references are anchors for this snapshot and must be re-grounded.

| Evidence | Locator |
| :--- | :--- |
| mcplib dependency and registration behavior | Revision above, `go.mod`, `hardened.go`, `schema/schema.go` |
| mcplib lifecycle and deprecated HFSC surface | Revision above, `server.go`, `hfsc/dispatch.go`, `LogSession` |
| ACP schema loader and semantics | Revision above, `cmd/generate/internal/load/load.go`, `cmd/generate/internal/model/protocol.go` |
| ACP AST generation and publication | Revision above, `cmd/generate/internal/emit/file.go`, `cmd/generate/internal/output/check.go`, `cmd/generate/internal/output/write.go` |
| ACP reproducibility and JSON behavior | Revision above, `cmd/generate/main_test.go`, `json_v1_pin_test.go`, `json_parity_test.go` |
| SDK private decoder | [v1.8.0 internal JSON source](https://github.com/modelcontextprotocol/go-sdk/blob/v1.8.0/internal/json/json.go) |
| SDK registration and version policy | [v1.8.0 server source](https://github.com/modelcontextprotocol/go-sdk/blob/v1.8.0/mcp/server.go), `AddTool`, `Server.AddTool`, `ServerOptions.SupportedProtocolVersions` |
| Protocol source authority | [MCP stable specification](https://modelcontextprotocol.io/specification/2026-07-28) and immutable schema input linked above |
| Stable v2 API and migration semantics | [Go 1.27 release notes](https://go.dev/doc/go1.27), [JSON migration guide](https://go.dev/doc/jsonv2-migration), and [versioned JSON v2 documentation](https://pkg.go.dev/encoding/json/v2@go1.27.4) |

All six owner decisions, qualification resolutions, Option D and CI/CD rulings
remain recorded. G23–G25 have scratch feasibility evidence; production acceptance
is still required. The owner selected the audit's repair option A on 2026-11-24.
The paired PLAN now contains R1–R5 and one acceptance group per RA row for review
before repair execution. Stages 0–6 are not recertified by this documentation
amendment, and Stage 7 remains behind their prerequisite exits. The original
companion report proves prototype results; the completion audit records actual
implementation gaps. Neither is a release qualification.
