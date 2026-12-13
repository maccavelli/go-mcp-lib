---
status: complete
date: 2026-12-12
---

# Owned schema types and SDK bridge options

## Purpose, scope, and authority

The owner asked for a combined, grounded assessment of the upstream Go SDK
v1.8.0 schema and API surface, and whether future work should add more owned
types or pass through to the SDK. This report records those findings for review
and reference. It also expands the bridge design options: how to address current
gaps in a way that is extensible, compatible, idiomatic, and consistent with the
project's records and gates.

This report belongs in this repository. It was first drafted in the MagicTools
repository as `0047-REPORT-go-mcp-lib-owned-types-and-sdk-bridge.md`; that
placement was wrong. The owner identified the subject as go-mcp-lib work. The
file was moved here as `0021-REPORT-owned-schema-types-and-sdk-bridge.md`, its
number taken from this repository's `check_records.py --next`, and its
cross-repository references were corrected. The misplaced file and two index
rows were removed from the MagicTools repository, and this repository's
`docs/README.md` indexes the report.

This report decides nothing, authorizes no implementation, and changes no
product code, dependency, tag, service, or live process. Ranked assessments
below are evidence for a future owner ruling, not an approval. Reports need no
prior MADR and PLAN pair in either repository. Any source, dependency,
generated-artifact, CI, config, tag, or service change needs a MADR and PLAN
pair under the appropriate repository rules. This correction changes only the
report and the two `docs/README.md` index files.

The main question is not "owned types or raw SDK?" The evidence points to a
finer boundary:

- keep **generated owned types** where schema provenance, validation, presence,
  exact numbers, or policy enforcement matter;
- keep **audited aliases** for a small, stable SDK data-type closure;
- use **raw wire pass-through** for opaque proxy arguments and results;
- use a **narrow, manifest-driven SDK control bridge** for missing control
  operations, with no general public raw SDK accessor;
- do not grow the canonical MCP schema with application-specific MagicTools
  types or with deprecated/legacy SDK methods.

## Evidence scope and provenance

Evidence was collected on 2026-12-11 from read-only source and record
inspection and re-grounded on 2026-12-12 for the corrected location. No
`go test`, `go build`, generator run, release command, or built binary was run
for this report. Static counts came from a read-only Python scan of non-test Go
files and checked-in generated JSON manifests. No working tree outside this
report and its index rows was modified by this correction.

| Repository or source | State read | Use |
| :--- | :--- | :--- |
| MagicTools repository | Current working tree, with unrelated edits | Cross-repository records, module versions, proxy/gateway constraints |
| This repository, `go-mcp-lib` | HEAD at `b42289e`, 14 commits after tag `v0.1.0` at `e63626a`; unrelated unstaged edits were not touched | Generated `protocol`, owned runtime, records, API inventory tests |
| Go SDK v1.8.0 | Pinned module in the local module cache | Supported revisions, method tables, protocol types, option and handle methods |
| Live MagicTools service | Read through MCP tools only; no state-changing tool or built binary | Live-deploy context from the earlier ping investigation |
| `mcp-server-duckduckgo` installed binary | Read-only embedded Go module metadata; not executed | Deployed module versions and source revision |

The source counts were read at `9695072`. The later `b42289e` commit changes
only the `0020` decision pair and `docs/README.md`, so the Go and generated
source surfaces described here remain applicable to current HEAD. Local
records are cited by full filename. MagicTools records are cited by repository
and full filename, never with a relative link that cannot reach them. Both
repositories had unrelated pre-existing work in their trees; this correction did
not stage, commit, alter, or remove that work.

No dynamic conformance suite was run. Declaration counts measure source
surface, not runtime behaviour, security, or full compatibility.

## Grounded facts

### E1 — Go SDK v1.8.0 is broader than the modern schema

`mcp/shared.go` lists five supported protocol revisions: `2026-07-28`,
`2025-11-25`, `2025-06-18`, `2025-03-26` and `2024-11-05`. The SDK's
`clientMethodInfos` map has 14 client-receiving entries, and
`serverMethodInfos` has 19 server-receiving entries. After mapping constants
to wire names and excluding an HTTP header constant, the union is 29 distinct
RPC or notification method names.

This repository's `protocol/coverage.json` describes the modern
`2026-07-28` generated surface with 155 definitions, 840 nodes, 21 methods and
20 capabilities. `protocol/constants.go` `MethodNames()` returns those 21
method names. All 21 appear in the SDK method-table union. The eight SDK-only
wire names are:

```text
initialize
ping
logging/setLevel
resources/subscribe
resources/unsubscribe
notifications/initialized
notifications/roots/list_changed
notifications/elicitation/complete
```

The SDK module has no checked-in `schema.json`. Its `client.go` method-table
comment says the `allowMissingParams` values were extracted from the protocol
schema but are curated manually, with a TODO to load and validate the schema
directly. The SDK therefore offers a broad runtime API, but not the same
immutable generated provenance that this repository's `protocol` package records.

### E2 — The existing owned layer is already substantial and hybrid

This repository's `protocol/api.json` contains 790 declarations,
pins the SDK module version and checksum, pins an SDK context hash, and stores
cross-GOOS identity information for exactly 14 aliased SDK data types. Its
`protocol/bindings.json` classifies the 155 generated definitions as:

| Disposition | Count | Meaning |
| :--- | ---: | :--- |
| `owned` | 122 | Generated owned struct/codec shape |
| `owned-codec` | 19 | Generated owned type with special codec handling |
| `alias` | 14 | Audited alias of an SDK data type |

The 14 aliases are `Annotations`, `ElicitResult`, `Icon`, `Implementation`,
`ProgressNotificationParams`, `Prompt`, `PromptArgument`, `Resource`,
`ResourceContents`, `ResourceTemplate`, `ResourceUpdatedNotificationParams`,
`Role`, `Tool` and `ToolAnnotations`. The 19 `owned-codec` definitions are
mostly modern input-required and sampling/roots/elicitation shapes.

`protocol/owned.go` is 5,186 generated lines. Representative definitions use
`Field[T]` for presence, `map[string]jsontext.Value` for unknown members, and
generated `MarshalJSONTo` / `UnmarshalJSONFrom` hooks that validate against a
schema pointer. `protocol/generated-manifest.json` names eight generated files
with SHA-256 hashes. Hand-editing `owned.go` would contradict that manifest.

This repository's `protocol/coverage.json` says its qualification
scope is "generated source bindings only" and records pending R4/R5
qualification notes. Those notes are historical, but they establish that
generated declaration coverage is not equivalent to complete runtime
qualification.

### E3 — The public owned runtime is intentionally narrow

In this repository, `mcp/api_external_test.go` pins 62 public
declarations in `TestOwnedPublicAPI`. It also walks the transitive public type
closure and permits only an audited SDK data-type alias subset.
`TestNoPublicPing` asserts that neither session type exposes `Ping` and that
`ClientSession` exposes `Probe`.

Static method counts differ:

| Handle | Go SDK v1.8.0 methods | go-mcp-lib HEAD methods |
| :--- | ---: | ---: |
| `Client` | 5 | 3 |
| `Server` | 14 | 11 |
| `ClientSession` | 21 | 21 |
| `ServerSession` | 12 | 9 |

Option fields also differ: the SDK has 15 exported `ClientOptions` and 19
exported `ServerOptions` fields; go-mcp-lib has 13 and 11. The comparison is
by declaration shape, not semantic equivalence: some SDK `Server` methods are
now owned top-level functions such as `AddTool`, `AddPrompt`, `AddResource` and
`AddResourceTemplate`, and some owned methods replace SDK-native ones.

This repository's `0010-REPORT-stage-6-runtime-api-feature-matrix.md`
states that no raw SDK accessor is exported. Its architecture says SDK runtime
objects remain behind owned APIs, and generated data aliases have a separately
audited allowed SDK closure.

### E4 — Project records establish the current architecture

In this repository,
`0002-MADR-build-schema-driven-mcp-framework.md` chose a generated,
schema-governed framework composed with the upstream SDK. It says:

- review the full method set before generating aliases, because aliasing a
  session or client can expose deprecated methods;
- prefer owned server/client/connection handles and narrow modern interfaces;
- alias suitable data types only after checking fields and inherited methods;
- the canonical API must cover advertised features;
- an explicitly named upstream accessor may support integration, but
  operations through it are outside framework enforcement unless separately
  intercepted and qualified.

In the same repository,
`0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md` records no remaining
open row. Its adopted rows include:

- FA02: `AddTool[jsontext.Value, …]` is sufficient for lossless raw tool
  arguments; no `AddRawTool` is needed;
- FA12: SSE resumption is out of scope;
- FA13 and FA14: server-emitted and client-received `notifications/message`
  are out of scope; HFSC moves to resource links;
- FA15: public `Ping` is removed; `Probe` is era-dispatched;
- FA19: sampling and elicitation are out of scope for v0.x as first-class
  SDK-style operations; modern result-based `InputHandler` remains;
- FA25: exact integers and long decimals in `structuredContent` are preserved
  from raw bytes because the SDK's `any` decoding can round them;
- FA20: root pin stays at Go SDK v1.8.0 stable, with v1.9.0 only after it is
  stable.

In this repository,
`0002-REPORT-public-runtime-sdk-forwarding-audit.md` records static findings
about legacy operation contracts, progress direction and correlation, session
identity and callback views, subscription ownership, subcapability
advertisement, codec budgets, header declaration paths and transport errors.
Its final unqualified list says the complete native matrix remained unrun.
The report is dated evidence, not a claim that every listed gap is still open
at HEAD.

In the MagicTools repository,
`0033-MADR-standardize-the-sub-server-contract-on-declared-schemas-from-go-types.md`
decided that the gateway cannot import sub-server types and must store,
refresh, serve and trust declared schemas. It also says to build toward
go-mcp-lib adoption, not against it. The same record's pass-through rows keep
`structuredContent` unchanged and report output-schema violations as
diagnostics rather than rewriting results. In that repository,
`0040-MADR-stop-the-health-monitor-crash-looping-sub-servers-it-cannot-ping.md`
and its PLAN record the live ping failure, the external library diagnosis and
the still-open end-to-end teardown row S10. In the same repository,
`0043-REPORT-relocate-the-fleet-module-from-go-mcp-lib-into-magictools.md`
records the owner direction to replace `mcplib` with go-mcp-lib and adopt the
fleet surface. Its E3 shows that importing go-mcp-lib core into MagicTools
moves the SDK from v1.6.1 to v1.8.0, and E4 records deterministic test
failures from that move and from the fleet tree. Its D4 says a new go-mcp-lib
core tag is a prerequisite for the migration.

### E5 — Published and deployed versions still matter

This repository's HEAD is 14 commits beyond `v0.1.0`; no newer root-module
tag exists. In this repository,
`0019-MADR-accept-a-legacy-ping-that-carries-no-params.md` and
`0019-PLAN-accept-a-legacy-ping-that-carries-no-params.md` are still
`proposed` and `in-progress` respectively.
Commit `53010eb` adds the legacy ping compatibility case; `git tag --contains`
returns no tag for it.

The installed `mcp-server-duckduckgo` binary's read-only module metadata shows
`go-mcp-lib v0.1.0`, `go-mcp-lib/fleet v0.1.0`, Go SDK v1.8.0 and source
revision `4d5e189b45c852dc2977a2007608f73e6a8c15b6`. The live service's earlier
ring-buffer sample still logged `canonical request rejected` at 2-8 ms and
restart cadence consistent with a pass-1 build. The live gateway process
predates the MagicTools repository's commit `5280404`, which fixed reconnect
backoff. The MagicTools repository's
`0040-PLAN-stop-the-health-monitor-crash-looping-sub-servers-it-cannot-ping.md`
records that no post-fix live redeploy or cadence measurement is available.

This means that "currently" in source and "currently deployed" are different
states. A design that assumes HEAD code is live would be wrong.

### E6 — Runtime gaps that matter to a bridge

This repository's earlier static audit named these bridge risk classes:

| Finding | Grounded concern | Current implication |
| :--- | :--- | :--- |
| F02 | Progress needs direction and active-operation correlation | A progress notification should be tied to a live request and must stop at completion |
| F03 | Identity, callback views and bounded lifecycle | SDK session IDs do not establish a modern protocol connection identity; callbacks can observe different state |
| F04 | Modern subscription ownership | Overlapping listens on one channel can lose or overwrite ownership |
| F06 | Raised transport limits versus owned codec budgets | Large frames may pass transport bounds but fail conversion |
| F07 | Header declaration and encoded-name paths | Annotation placement, encoded names, duplicates and mirrored metadata need coverage |
| F08 | Error/transport classification | Some SDK outcomes become wire errors rather than typed limit errors |

These are bridge-policy concerns, not missing MCP `$defs`. They are high-value
candidates for owned runtime types and generated bridge manifests, but poor
candidates for blindly mirroring SDK DTOs.

## Evaluation axes

The candidate assessments use six axes. They are criteria for a future MADR,
not decisions in this report.

| Axis | Question |
| :--- | :--- |
| Schema fidelity | Does the type or bridge preserve the immutable `2026-07-28` schema, generated manifest, field presence and strict codec path? |
| Enforcement | Does mandatory validation, authorization, admission, output validation and diagnostic policy still cover the operation? |
| Compatibility | Does the design avoid leaking deprecated SDK methods, preserve dual-era behavior, pin SDK identity, and keep cross-GOOS alias closures intact? |
| Extensibility | Can a new method, schema revision or policy tag be added through a generator profile and manifest instead of hand-written wrappers? |
| Idiomatic Go | Does the API use context-first calls, small interfaces, sealed enums, typed errors, immutable options, and no global last-session routing? |
| Cost and proof | Can generated artifacts, public API inventories, plants, cross-GOOS checks, race runs and record gates prove the change without inventing broad claims? |

## Policy classes for every surface

A maintainable bridge needs one explicit policy class per method or data
shape. The following classification is a synthesis of the facts above and is
offered for review.

| Class | Examples | Data behaviour | SDK involvement |
| :--- | :--- | :--- | :--- |
| C0 Canonical generated | 21 modern schema methods, 155 definitions, `Field[T]` values | Generated owned type or audited alias; validate with schema pointer | Private SDK conversion only |
| C1 Opaque wire | Arbitrary downstream tool arguments, foreign `structuredContent`, unknown tool schemas | Preserve exact bytes, field presence, unknown members and large numbers; no new DTO per payload | Pass raw value to the SDK at the last safe boundary |
| C2 Stable SDK data alias | The 14 audited aliases | Public alias with transitive-signature and cross-GOOS identity checks | Direct alias identity is intended; inherited methods are audited |
| C3 Capability control | Session enumeration, initialize snapshots, cache views, legacy notification hooks, host-owned HTTP settings | Owned minimal result types, no raw SDK handle | Scoped SDK capability token with explicit manifest and tests |
| C4 Legacy or deprecated | `ping`, `logging/setLevel`, `notifications/message`, old subscribe/unsubscribe, legacy initialize frames | Era-aware internal representation; no canonical modern DTO invented by hand | SDK-internal bridge or explicit omission |
| C5 Explicit omission | FA12 resumption, FA13/FA14 logging notifications, FA19 direct sampling/elicitation, FA10 non-standard stdio frames | No public type; documented in record state table | None, or private SDK behavior needed for dual-era fallback |

The project's generated `bindings.json` already has a one-axis version of this
idea: `owned`, `owned-codec` and `alias`. A bridge can extend that idea without
changing the canonical schema by adding policy metadata to a separate
generated manifest.

## High-value candidates for new owned types

The most valuable new owned types are **policy and bridge metadata types**,
not copies of SDK protocol DTOs. They should be generated into a separate
extension file or package with its own manifest entry, never hand-written
into `protocol/owned.go`, and never added to the canonical `schema.json`
unless the MCP specification itself changes.

### R1 — Schema and bridge identity types

**Grounded need.** `api.json`, `generated-manifest.json`, `bindings.json` and
`coverage.json` carry schema hash, revision, SDK version, module sum, SDK
context hash, file hashes, cross-GOOS alias identity and definition
disposition. Today these are JSON records and Python/Go checks, not a stable
public owned type. Future generator checks, compatibility gates and host
adapters each reconstruct the same facts.

**Candidate shape.** Generated extension types such as `SchemaIdentity`,
`BridgeMethodCapability` and `AliasIdentity` could project existing manifest
facts into typed values:

```text
SchemaIdentity: revision, schema digest, SDK version, SDK context digest,
generated file hashes

BridgeMethodCapability: method name, direction, era, capability, schema pointer,
owned disposition, SDK method identity, enforcement class, test identifiers

AliasIdentity: owned name, SDK identity, cross-GOOS underlying shape,
value-method and pointer-method inventory
```

**High-value benefit.** One generated, typed projection could drive generator
drift checks, public API inventory checks, SDK bump diffs, docs matrices and a
capability-token bridge. It makes the invitation in
`0002-MADR-build-schema-driven-mcp-framework.md` -- "canonical API must
cover advertised features" -- machine-checkable.

**Compatibility.** High. It adds no wire fields and does not change runtime
dispatch. It must be derived from existing immutable inputs, not become a
second source of truth. It fits the pure Go generator and checked-in manifest
standards.

**Assessment.** Highest-fit candidate. It expands ownership where ownership
already exists: provenance and policy, not duplicated data.

### R2 — Raw wire envelope and provenance sidecar

**Grounded need.** The MagicTools repository's
`0033-MADR-standardize-the-sub-server-contract-on-declared-schemas-from-go-types.md`
states that MagicTools proxies arbitrary sub-server schemas and cannot import
their types; it decided to store, check and serve declared schemas without
changing pass-through content. This repository's FA25 preserves exact raw
numbers because SDK `any` decoding can round them. The current generated
owned types already use `jsontext.Value` for unknown members and optional raw
values.

**Candidate shape.** An owned runtime wrapper, not a canonical `$def`, that
travels beside a decoded value:

```text
RawWireEnvelope: raw jsontext.Value, schema pointer, optional declared-schema
digest, source era, and the reason the value was preserved rather than decoded
```

The wrapper should not replace `jsontext.Value` or every tool argument. It
would be a narrow provenance sidecar for proxy boundaries that need both exact
bytes and a diagnostic result.

**High-value benefit.** It would make "pass through unchanged" a typed and
testable contract, while retaining output-schema diagnostics and exact numbers.
It could also reduce duplicated serialization in the gateway.

**Compatibility.** High for data preservation, medium for public API surface.
A new type must be added to `TestOwnedPublicAPI`, to generated manifests and
to a MADR/PLAN pair before implementation. It must not force every caller to
decode or re-encode.

**Assessment.** High-fit candidate for the MagicTools proxy boundary. The
payload itself belongs to C1 raw wire pass-through, not to a new per-tool DTO.

### R3 — Session and lifecycle identity types

**Grounded need.** This repository's
`0002-REPORT-public-runtime-sdk-forwarding-audit.md` F03 says SDK session IDs
do not establish modern protocol connection identity, callback views can see
different state, and lifecycle mapping needs consistency. The current owned
runtime has `ID`, `Close`, `Wait`, `Err` and `Shutdown`, but no single typed
snapshot that distinguishes local connection identity from protocol identity.

**Candidate shape.** Generated runtime types such as `SessionIdentity`,
`LifecycleSnapshot` and `OutcomeReason` could express:

```text
local connection identity; negotiated protocol era; whether a session ID is a
protocol ID or a local handle; terminal state; bounded shutdown outcome;
request identity for callback-created session views
```

**High-value benefit.** A stable lifecycle model would be reusable by probing,
transport classification, diagnostics, subscriptions and host restart policy.
It avoids copying SDK's private `InitializeResult` or `InitializeParams`
directly into the public API.

**Compatibility.** Medium-high. It affects behavior and needs a fresh
conformance matrix and tests across both eras and all transports. It should
be generated or placed in a narrow runtime package, not added to the canonical
MCP schema.

**Assessment.** High-value candidate if the owner wants a robust control
bridge. Lower value if MagicTools keeps lifecycle policy entirely in its own
host.

### R4 — Progress and subscription lease types

**Grounded need.** F02 says progress must use a live request token, increase
monotonically and stop at completion. F04 says a modern `subscriptions/listen`
needs observable ownership, initial acknowledgment and a per-listen
completion/error handle; a follow-up live SDK probe reproduced overlapping
listen interference. Current owned options include `SubscriptionReady`,
`ToolsChanged`, `PromptsChanged`, `ResourcesChanged` and
`ServerSession.EndSubscription`, but a single typed lease object could make
the complete lifecycle explicit.

**Candidate shape.** Small runtime handles with context-first methods:

```text
ProgressLease: request identity, token, monotonic sequence, terminal outcome

SubscriptionLease: server-assigned request ID, accepted filter subset,
acknowledgment state, completion/cancel outcome, Done, Err, Cancel
```

`Cancel` should accept a context and return a typed error. The type should not
expose an SDK session or request pointer.

**High-value benefit.** Turns two known static/runtime risk classes into a
single, idiomatic Go lifecycle abstraction. Enables plant tests for duplicate
terminals, wrong identity, cancel-one interference and false-graceful closure.
Could reuse this repository's existing independent lifecycle oracle rather than
inventing new fixtures.

**Compatibility.** Medium. The audit findings are dated and later phases may
have qualified some paths. Re-ground at HEAD before writing a MADR; do not
claim the gap is open without fresh red-first evidence.

**Assessment.** High-value runtime candidate, but its implementation belongs in
`mcp`, not in canonical `protocol` generated schema. It is an owned policy
type, not a new wire DTO.

### R5 — Header declaration and capability-assertion types

**Grounded need.** F07 says `x-mcp-header` annotation placement, encoded names,
duplicate metadata and mirrored metadata need end-to-end normalization and
validation. Current `protocol/api.json` records only 14 SDK alias identities;
header declarations are not a stable public owned type.

**Candidate shape.** A generated extension type for header declarations with
closed validation states:

```text
HeaderDeclaration: raw name, normalized name, encoded-name sentinel, value
bounds, parameter/header role, annotation placement, rejection reason

CapabilityAssertion: capability name, scope, expected presence, observed
presence, diagnostic sink reference
```

**High-value benefit.** Makes a security-sensitive surface explicit and
testable with Base64 sentinel, whitespace, non-ASCII, duplicate and
encoded-name fixtures. It fits the project's strict-JSON and generated manifest
habits.

**Compatibility.** Medium-high. It would not change the MCP wire but could
change which tool declarations are admitted. That requires a state table,
plants and an owner ruling about compatibility with foreign sub-servers.

**Assessment.** Strong candidate for a high-value generated extension. Lower
priority than R1 only because it affects admission policy and needs careful
red-first proof.

### R6 — Declared tool schema identity for the gateway

**Grounded need.** The MagicTools repository's
`0033-MADR-standardize-the-sub-server-contract-on-declared-schemas-from-go-types.md`
made the gateway's knowledge dynamic: it stores `inputSchema`, `outputSchema`,
schema hashes and server version, but cannot import sub-server Go types. A typed `DeclaredToolSchema` with revision, digest
and validation diagnostics is attractive for MagicTools.

**Assessment.** This is high value for MagicTools, but a poor fit for
go-mcp-lib's canonical protocol package. It is application state, not an MCP
protocol `$def`. The most compatible placement would be a future MagicTools
or fleet package, generated from a local contract profile, with no change to
go-mcp-lib's `schema.json`.

### R7 — Legacy and SDK-native DTO mirrors

**Grounded need.** Eight SDK-only method names are legacy/control methods, and
go-mcp-lib intentionally omits several deprecated features. A naive parity
effort would add owned `PingParams`, `InitializeParams`, logging DTOs, roots
handlers, sampling handlers and cache accessor types.

**Assessment.** Low benefit and high compatibility cost. The canonical
generated schema is `2026-07-28`; legacy-era schema inputs are not vendored.
Adding these as owned modern types would either misrepresent the schema or
create a fork of SDK internals. They belong in C4 private era handling, C3
scoped control pass-through, or C5 explicit omission.

## Where to pass through to the SDK

Pass-through should mean **explicit capability**, not a raw escape hatch. The
project's accepted policy allows an explicitly named upstream accessor, but
requires the boundary to be documented and tested because enforcement does not
follow arbitrary upstream calls.

| Surface | Current fact | Pass-through assessment | Enforcement boundary |
| :--- | :--- | :--- | :--- |
| 14 audited SDK data aliases | `api.json` records cross-GOOS identity and transitive methods | Keep direct aliases; do not duplicate | `TestOwnedPublicAPI` plus generated hash closure |
| Opaque tool arguments | FA02 confirms `AddTool[jsontext.Value, …]` is lossless | Pass raw values through; no new DTO per downstream tool | Declared input schema, bounded result, exact bytes |
| Foreign `structuredContent` | FA25 restores exact bytes because SDK `any` can round large numbers | Pass raw bytes through with optional output-schema diagnostic | Do not rewrite pass-through data; report violations |
| Stable native operations already wrapped | List/get/read/tool/complete/subscribe/discover have owned methods | Keep owned wrappers; no direct SDK call | Middleware, admission, canonical validation and diagnostics |
| Session caches and native option hooks | SDK-only `Tools`, `Prompts`, `Resources`, `ResourceTemplates`, `Sessions`, `GetSessionID`, `SetCacheable`, `SchemaCache` | Consider a scoped C3 control handle only if a named host use case appears | Manifest of exact permitted calls; no general `SDK()`; tests and MADR |
| Initialize snapshots | SDK has `InitializeResult` and `InitializeParams`; F03 warns identity and callback views differ | Keep private; expose owned `SessionIdentity` snapshot if needed | No raw SDK object in public signatures |
| Legacy ping and keepalive | `Probe` uses `sdk.Ping` internally on legacy sessions; public `Ping` removed | Pass through internally only; no new public owned type | Era dispatch, timeout and no public deprecated method |
| Legacy logging notifications | FA13/FA14 omit emitter and handler; HFSC moves to resource links | Keep omitted; consider an era-isolated private bridge only if a real external producer appears | Explicit omission row; no public DTO |
| Sampling, roots and elicitation | Generated `owned-codec` definitions and `InputHandler` cover modern input-required rounds; direct server-initiated requests are out of scope for v0.x | Use owned result-based input path, not raw SDK handlers | Capability assertions, input schema, bounded fulfillment |
| SSE resumption and non-standard stdio frames | FA12 and FA10 are out of scope | Do not pass through from public owned API | Omission recorded; no compatibility promise |

A direct pass-through of the whole SDK API would score highest on "breadth"
and lowest on E4's accepted architecture, enforcement and compatibility. A
whole new owned DTO for every SDK method would score highest on "uniform
appearance" and lowest on cost, provenance and avoiding schema drift. The
hybrid above is the highest-fit pattern in this assessment.

## Bridge expansion

### Design intent

A good bridge should make the SDK a **private execution engine** and make the
owned API a **policy boundary**. It should not become a third protocol
implementation. It should derive its inventory from existing checked-in facts,
keep a single source of truth, and fail closed when upstream identity changes.

### B1 — Bridge Capability Ledger

A generated `bridge.json` or `bridge.go` projection could combine:

- `coverage.json`'s 21 modern methods, 155 definitions and 20 capabilities;
- `bindings.json`'s `owned`, `owned-codec` and `alias` dispositions;
- `api.json`'s SDK version, module sum, context hash and alias identities;
- the SDK's 14 client-receiving and 19 server-receiving method-table entries;
- the policy class C0-C5 and a named test for every row.

This is not a second source of truth. It is a deterministic projection of facts
the repository already checks. A generator can publish it into a scratch
candidate and compare bytes, as the project's generator already does for
`protocol`.

**Innovation value.** It turns future SDK bumps from a source-code search into
an API diff: new/removed methods, changed option fields, changed alias
identity, changed schema method coverage and missing policy rows all appear in
one reviewable artifact.

**Idiomatic fit.** Generated Go types can use closed string-like enum types,
`Field[T]` for optional facts, context-first accessors and no mutable global
state. Generated JSON remains useful to Python gate scripts.

**Compatibility.** High. It adds no protocol fields. It can be adopted by
gates before any runtime behavior changes.

**Risk.** A manifest that is not derived from the immutable inputs could drift
into a competing authority. Its generator must fail on missing, unreviewed or
ambiguous profile inputs, as the project's generator rules already require.

### B2 — Capability-token SDK bridge

Instead of `func (s *Session) SDK() *sdk.ClientSession`, the bridge can expose
a sealed, method-scoped capability handle:

```text
type ControlPlane interface {
    Snapshot(ctx) (LifecycleSnapshot, error)
    Sessions(ctx) ([]SessionIdentity, error)
    Cache(ctx, kind) (CacheSnapshot, error)
}
```

Each method would be backed by a manifest row naming the SDK method, allowed
eras, required capability, policy exemption, typed result and test. Unknown
methods fail with `ErrUnsupported`. No public signature exposes an SDK type.

**Innovation value.** It implements "least authority" for SDK interop. A host
gets only the control function it needs, not the ability to bypass every
middleware chain.

**Compatibility.** High if the handle is optional and internal to MagicTools.
Medium if added to this repository's public API, because
`TestOwnedPublicAPI`, FA20 and
`0002-MADR-build-schema-driven-mcp-framework.md` would require new accepted rows.

**Risk.** Too many one-off methods turn the handle into a slow-motion raw
accessor. A future MADR should cap the surface, require a named consumer use
case per method and keep the ledger authoritative.

### B3 — Opaque-bytes-first shadow path

For C1 raw wire data, the bridge can carry the raw `jsontext.Value` beside any
SDK-decoded presentation value. Generated codec hooks and SDK conversions
then use the shadow bytes for validation, forwarding and exact-number checks,
without making the SDK's `any` result authoritative.

**Innovation value.** It converts FA25's surgical fix into a reusable boundary
rule: exact bytes are the source of truth; SDK-decoded values are views. That
also helps foreign tool schemas, unknown members and output-schema
diagnostics.

**Compatibility.** High for proxy data, low if applied to all canonical owned
DTOs without evidence. Applying it everywhere would double memory and
serialization, which the MagicTools proxy records already try to avoid.

**Risk.** Shadow bytes can become stale if a field is intentionally
transformed. The type must record whether it is a pure pass-through or a
transformed value; otherwise a diagnostic could report the wrong source.

### B4 — Schema overlay, not canonical schema mutation

High-value extension types R1-R5 should be generated into a separate overlay
package or file. The canonical `schema.json`, `coverage.json` and generated
manifest remain tied to the immutable `2026-07-28` schema. The overlay profile
would have its own revision, digest, output file hash and test inventory.

**Innovation value.** It separates "what the MCP specification says" from "what
this fleet's bridge knows". New policy types can ship without pretending the
MCP schema changed.

**Compatibility.** Highest among extension strategies. It avoids breaking
byte-for-byte generator checks and avoids a false claim that a new type is a
protocol `$def`.

**Risk.** A sloppy overlay could become a private wire dialect. The report's
boundary is that overlay types describe provenance, capability and lifecycle,
not new JSON-RPC fields.

### B5 — Era-aware conformance oracle

A generated method matrix can use `MethodNames()` and the SDK method tables to
drive an independent oracle. Every row must classify as canonical owned,
audited alias, raw pass-through, scoped SDK control, private legacy bridge or
explicit omission. Plants remove rows, widen a control handle, expose `Ping`,
alter an alias identity or skip a cross-GOOS check; each plant must fail a named
gate.

This repository already has an independent lifecycle oracle and a full host
qualification profile. Reusing that pattern is more idiomatic than
inventing a new ad hoc test suite in MagicTools.

**Innovation value.** The matrix becomes executable documentation for the
bridge. It also answers "is all native functionality covered?" without
claiming unsupported parity: every SDK method is either intentionally owned,
passed through, isolated or omitted.

**Compatibility.** High as a gate; it can start before any product behavior
changes. Future suite-level or race runs need the host-selection skill and
queue workflow; this report ran none.

**Risk.** A large matrix can rot. Generation, reviewed inventories, hashes and
no-skip checks are mandatory.

### B6 — Public API and dependency drift sentinel

`TestOwnedPublicAPI` already fails on unreviewed or stale public declarations.
A generated normalized API digest could extend that check across aliases,
option fields and control-handle methods. An SDK version bump would compare:

- SDK version, module sum and context hash;
- the 14 alias underlying types on Darwin, Linux and Windows;
- SDK method-table additions and removals;
- option fields that reach public signatures;
- the generated manifest hashes.

**Innovation value.** The cost of upstream churn drops from a manual audit
to a deterministic diff. It aligns with the accepted generator and gate
profile without exposing a raw accessor.

**Compatibility.** High. The sentinel can be a gate only. It should never
auto-upgrade the SDK or fetch floating schema inputs.

## Relative assessment of approaches

The table ranks options for future review. It is not a decision and does not
authorize a phase.

| Approach | Schema fidelity | Enforcement | Compatibility | Extensibility | Idiomatic Go | Cost | Assessment |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| Full public SDK pass-through | Low | Low | Low | Medium | Medium | Low initially, high later | Maximizes breadth but discards accepted architecture and policy |
| New owned DTO for every native SDK method | Low to medium | High if fully implemented | Low | Low | Medium | Very high | Duplicates 29 methods and 179 SDK types; high drift |
| Keep current owned surface unchanged | High | High | Medium | Low | High | Low | Safe, but leaves named bridge gaps and migration friction |
| Generated bridge ledger plus C0-C5 policy classes | High | High | High | High | High | Medium | Highest-fit foundation for later work |
| R1/R3/R4/R5 generated extension types plus B2 and B3 | High | High | Medium-high | High | High | High | Strong long-term design; needs owner MADR/PLAN and qualification |
| Application-specific types placed in go-mcp-lib canonical protocol | Low | Medium | Low | Low | Medium | Medium | Rejected by scope evidence; belongs in MagicTools or a fleet overlay |

The highest-value combination in this assessment is B1 plus B4 plus C1 raw
wire pass-through, followed by a narrow B2 control handle and the generated
extension types R1, R3 and R4. R5 is high value but policy-sensitive. R6 is
useful in MagicTools but not in go-mcp-lib's canonical schema. R7 should not
be pursued as a parity project.

## Compatibility and project-standard notes

Any future MADR and PLAN pair for this subject should include all of the
following as explicit work, not hidden implementation detail:

- Immutable inputs: no floating schema or SDK version, no automatic upgrade,
  no untagged pseudo-version as a default dependency.
- Generator ownership: pure Go generator profile, scratch-candidate render,
  byte/hash comparison, generated manifest and reviewed output list.
- Generated boundaries: do not edit `protocol/owned.go` by hand; publish a
  new reviewed overlay file or package with its own manifest entry.
- Public API inventory: update `TestOwnedPublicAPI`, the 14-alias closure and
  the generated API digest; keep the no-raw-accessor boundary unless the owner
  explicitly reverses it.
- State table: one row per C0-C5 class, both protocol eras, foreign clients,
  foreign servers, malformed schema, absent/null params, large integers,
  unknown members, header annotations, overlapping listens, cancelled calls,
  callback lifecycle, SDK bump and generated-file drift.
- Red-first tests and plants: every new row names a test and a plant. Plants
  must be caught, restored and diff-verified.
- Cross-GOOS proof: native Darwin, Linux and Windows checks for aliases,
  generated declarations, headers, process transport and lifecycle. Heavy
  suite and race runs use the available-dev-hosts skill's host pick and queue.
- Records: `make check-records` and `make markdownlint` before any commit.
  Every dependency change names the dependency in a MADR; lockfile changes
  follow the first import and are cleaned when the last import goes.
- Deployment: the MagicTools repository forbids running a built MagicTools
  binary beside its live service; live checks are the owner's act. A post-fix
  redeploy and cadence measurement would be needed before the MagicTools
  repository's
  `0040-MADR-stop-the-health-monitor-crash-looping-sub-servers-it-cannot-ping.md`
  can be accepted.
- Identifier hygiene: no hostname, account name, org-internal path or
  real-machine absolute path in committed text. Describe identifier scans by
  category; do not quote scanned values.

## Open questions for a future decision

1. Should high-value extension types live in this repository's `protocol` as a
   generated overlay, in `mcp` as runtime types, or in a MagicTools or fleet
   package?
2. Which C3 control operations does MagicTools genuinely need: session
   enumeration, initialize snapshot, cache views, or host-owned HTTP settings?
3. Should a capability-token SDK bridge be private to MagicTools, or public in
   this repository? The two choices have different public API and record costs.
4. Should the 21 modern methods and eight SDK-only legacy methods become a
   checked-in matrix first, before any new type is generated?
5. Which legacy-era schema inputs, if any, should be vendored? Without them,
   C4 types remain internal policy, not generated protocol definitions.
6. What new core tag must be published before MagicTools or DuckDuckGo can
   depend on further owned types or bridge changes?
7. Does the owner want full SDK parity, deliberate policy enforcement, or a
   supported compatibility subset? That is an architectural choice and cannot
   be inferred from a report.

## Verification of this report

The corrected placement was validated after the move. The exact dual-repository
gate results are recorded here; no source or service changes were associated
with the run.

```text
go-mcp-lib:
python3 scripts/check_records.py --check-all
=> exit 0; no findings
python3 scripts/check_records.py --next
=> 0022 after this report claimed 0021
markdownlint-cli2 v0.23.2
=> Linting: 53 files; Summary: 0 issues in 0 files; exit 0
git diff --check -- docs/README.md docs/reports/0021-REPORT-owned-schema-types-and-sdk-bridge.md
=> exit 0

MagicTools repository:
python3 scripts/check_records.py --check-all
=> exit 0; no findings
python3 scripts/check_records.py --next
=> 0047; no record gap remains
markdownlint-cli2 v0.23.2
=> Linting: 115 files; Summary: 0 issues in 0 files; exit 0
git diff --check -- docs/README.md
=> exit 0
```

An identifier-pattern scan of the moved report looked for absolute home paths,
Windows drive paths, hostname domains, the local account name, a short hostname,
email-shaped text and org-internal path patterns; all seven categories found
no matches. The values were not recorded. No staged-diff identifier scan was
run because this report's edits were not staged or committed; unrelated
pre-existing work remains in both trees. The installed Markdown CLI was used
rather than a package-management command. Before a future commit, each
repository's own pre-add and commit gates still apply.
