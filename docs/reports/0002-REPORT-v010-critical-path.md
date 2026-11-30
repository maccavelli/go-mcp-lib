# Critical path to a fully implemented v0.1.0

Date: 2026-11-29

Associated decision:
[0002-MADR-build-schema-driven-mcp-framework.md](../decisions/0002-MADR-build-schema-driven-mcp-framework.md).
Implementation authority:
[0002-PLAN-build-schema-driven-mcp-framework.md](../decisions/0002-PLAN-build-schema-driven-mcp-framework.md).

## Finding

The dependency critical path is **L1 feasibility → L2 lifecycle owner → L3 carrier
and publication faults → L4 complete Stage 7 → Stage 8 runtime controls → Stage 9
integrated qualification → Stage 10 release candidate → owner-authorized tags**.
This is a dependency assessment, not a duration-based schedule. The existing
plan requires all of these exits for a fully implemented first release.
Completing the current subscription fix alone does not finish Stage 7 or make
v0.1.0 ready.

Stage 7 lifecycle ownership is the largest current uncertainty. Stage 8 and the
remaining Stage 9 infrastructure are substantial implementation, not just final
test runs. The shortest compliant route keeps the accepted contracts and closes
these dependencies; this report proposes no feature deferral or relaxed gate.

## Evidence and current position

Reviewed the MADR, original stage requirements, accepted amendments, L1–L4,
verification budgets, completion criteria, current Make/gate entry points,
module/tool pins, package layout, and the first-consumer assessment. The working
tree is based on `be8bbcf476a54a26c7affb1d7728a6808ec83740` with substantial
staged and unstaged work. Existing staged bytes were preserved. No tags exist
locally. No remote tag inventory was fetched for this assessment.

| Area | Current evidence | Release implication |
| :--- | :--- | :--- |
| Stages 0–6 / R1–R5 | Qualified prerequisite exit recorded on 2026-11-28 | Reuse applicable evidence; requalify dependencies changed by SDK/API/generator adoption |
| L1 / SA21 A | Pass 13 Linux HTTP qualification passed nine groups/sixteen tests and subtests plus five deliberate-defect controls | Positive evidence for that frozen source only; not a complete L1 or platform-matrix exit |
| Independent library wire lane | Pass 13 Windows passed sixteen existing scenarios and the previously failing opaque-writer End case | HTTP binding remedy works in that lane; both shutdown cases still fail |
| Lifecycle inventory | Eleven further shutdown/fault cases explicitly unexecuted | They cannot disappear behind an aggregate PASS |
| Pass 14 | Draft changes to the ordinary SDK-write control and focused HTTP qualification driver; not built or qualified when the owner requested this assessment | Resume from this draft; pass 13 results do not certify it |
| SDK adoption | Root go.mod and tools/versions.json still pin v1.8.0; v1.9.0-pre.1 is an isolated candidate | Controlled adoption, mapping/profile changes and regeneration remain required |
| Stage 8 | No completed Stage 8 exit recorded; current admission API is a middleware slot | Built-in FIFO quotas, buffer accounting, extension/observation contracts and test utilities still need implementation/qualification |
| Product gate interface | scripts/gate.py explicitly returns incomplete for generate-check, api, wire and qualification; Make generate-check has a separate working CLI path | Reconcile entry points with existing owners; do not implement duplicate scanners |
| Stage 9 / delivery | Current Make foundation exists; .github, mcptest and examples directories are absent in the inspected tree | Integrated release gates, repository CI and planned public test/example surfaces remain |
| Stage 10 | No qualified release candidate or release manifest recorded | Final API/docs/module packaging and reproducibility review remain |

Pass 13 identities, detailed failures and controls are recorded in the paired
PLAN. The Linux HTTP gate returned 0; the Windows full owned-subscription gate
returned 1 with twenty-three diagnostics, including failed shutdown observations
and missing execution cases. That count is not twenty-three distinct defects.
No additional product tests were run for this release-path assessment.

## Ordered implementation milestones

| Milestone | Work that unlocks the next milestone | Exit evidence | Dependency |
| :--- | :--- | :--- | :--- |
| M1 — Finish L1 | Qualify the pass-14 draft; prove public SDK carrier facts, held handler/final-write ordering, publication context/error attribution, and native permanent-abort/wake/device feasibility | HA01–HA05 and LO10 evidence controls pass; concrete remaining seams are proven; real failed shutdown evidence retained | Current work |
| M2 — Implement L2 | One operation/connection state owner for admission, ACK, updates, ending, handler return, final wire outcome, SDK drain and cleanup; shared views and initiator/observer shutdown semantics | Deterministic LO01–LO05/LO11 controls; premature Close/retirement, readiness race, wrong-generation, false-completion and lost-cause defects caught | M1 |
| M3 — Implement L3 | Track normal SDK and extension writes together; finish HTTP/native fault ownership, bounded repeated-error state, per-publication cancellation/error collection, and immutable runtime budgets | LO06–LO09 and runtime LO12; stalled/failing independent carriers, permanent faults, uncertainty, eventual joins and marker-leak controls | Proven M1 seams and M2 ownership |
| M4 — Complete L4 / Stage 7 | Apply accepted modern API/ConnectionID, shared progress and input capability decisions; finish raw guards, HTTP metadata/framing/TLS; adopt the qualified SDK through generator/mapping/profile owners | Full SA/SE/LO inventory, regenerated/provenance-correct candidate, native floor/preferred matrix plus WSL/race and isolated downstream-module fixture | M2/M3 |
| M5 — Complete Stage 8 | Implement 32-active/32-queued FIFO admission, cancellable wire-buffer accounting, control-path independence, bounded retention, shared shutdown, cache/isolation policy, explicit extensions, bounded observations and mcptest/examples | Quota, saturation, cancellation, isolation, negotiation and privacy controls; overload, cross-instance, capability and secret-leak plants | Stable operation/budget contract from M2–M4 |
| M6 — Complete Stage 9 | Connect canonical gates, official server/client conformance and local supplements; implement evidence reuse/receipts, platform accounting, fuzz, measured budgets and repository CI | Complete D/G/CI/LC obligations; no missing/skip/unscored advertised case, stale receipt or over-budget sample accepted | Final product from M4/M5 and prepared gate/conformance work |
| M7 — Complete Stage 10 | Finalize public API and guides, external examples, release/provenance/license manifests, migration notes and independently resolvable modules | Reproducible exact candidate; docs/packaging/API/dependency review and affected final checks pass | M6 |
| M8 — Release | Obtain the explicit tag/push instruction for the qualified commit and selected module versions | Tags point to the qualified commit; publication scope matches owner instruction | M7 and owner release authorization |

M2/M3 form the present engineering bottleneck: they establish the ownership that
progress, quotas, shutdown, transport cancellation and observations depend on.
The accepted L4 SDK/generator integration is the next compatibility bottleneck.
Building Stage 8 around the existing incomplete owner would create rework.

The L1 allowance is now passes 13–14; L2–L4 retain at most two revisions each,
through pass 20. That ceiling covers the Stage 7 continuation, not completion of
Stages 8–10. Additional source passes still follow the repository's deviation
rule. No release date follows from the numerical allowance.

## Work that can be prepared alongside the critical path

- Prepare the pinned conformance runner and scenario-to-local-case reconciliation,
  fixture contracts, performance workloads, sample parser and over-budget controls.
  Final execution must use the final product candidate.
- Design the canonical local gate graph, input identities and receipt validators.
  Connect existing producers before creating new ones. Make aliases, scripts and
  repository CI should select the same leaves; each distinct compiler, CGO mode,
  native runtime, mutation and fixture still requires its own valid execution.
- Inventory remaining D/G/SA/SE/LO/HA/CI/LC obligations in one forward-facing
  release ledger: implementation owner, prerequisites, runnable gate, source
  identity, positive evidence and deliberate defect. Reuse one result for
  overlapping obligations where it actually establishes both contracts.
- Draft release documentation, license inventory and external consumer examples
  against the intended API; compile/freeze them after the API and module graph
  settle.
- Resolve scaffold provenance through its owning repository. No
  local-cicd-scaffolding SKILL.md was present at the three inspected canonical
  local skill paths; that limited check is not proof the skill exists nowhere.
  Stage 9 adoption needs a known scaffold version and LC01–LC16 evidence. Work
  in its separate owner is not authorized by this report.

These are dependency opportunities, not a dispatch of agents or permission to
change other repositories. Hardware qualification can use separate physical
hosts, with each heavy run admitted through its host queue. Native Windows and
WSL share one physical queue.

## Release qualification that cannot be replaced by unit-test success

The agreed baseline is both modules on Windows/amd64, Linux/amd64 and
macOS/arm64 with Go 1.27.0 and 1.27.4: six native cells. WSL adds two cells for
eight baseline environment/compiler cells. Ordinary operations and child builds
use CGO=0; preferred-compiler race lanes on the three native hosts use CGO=1
only for instrumented race work. Cross-compilation is complementary evidence.

The final product must pass official modern client/server conformance and local
coverage for applicable requirements the upstream harness does not score. It
also needs bounded fuzz campaigns, joined lifecycle/leak controls, API and
generated drift, strict schema/wire contracts, and retained broken-input proof.

Performance work is release-critical under the accepted plan. It includes the
frame/RPC overhead and allocation comparisons, all 155 schema compilations
within five seconds, full generation within thirty seconds and 256 MiB generator
peak RSS, controlled cancellation within 250 ms, and bounded shutdown within
five seconds with truthful incomplete outcomes. Comparisons retain at least five
samples for equivalent workloads. Runtime wire capacity and retention limits
also require measured boundary/saturation evidence. An over-budget copied log
must fail the real budget gate.

The Stage 9 amendments require exact-commit evidence below one hour old, fresh
owner-supplied local vulnerability evidence and disclosure enforcement through
their existing owners. They also retain repository GitHub CI execution. GitHub
rulesets/protection, security scans, visibility and billing configuration remain
excluded. The reusable local scaffold itself remains forge-independent.

## MagicTools and module release boundaries

An isolated downstream fixture belongs to Stage 7/10 release qualification.
Actual mcp-server-magictools migration is separate work and does not have to be
completed to tag this library. A tag alone does not establish consumer
compatibility, either.

[0015-REPORT-magictools-adoption-assessment.md](0015-REPORT-magictools-adoption-assessment.md)
identifies proxy registration, modern-only downstream compatibility, liveness,
middleware and process/transport ownership concerns. Its SA15 and public-HTTP
status statements predate the latest work. Its dynamic-registration concern
needs a consumer-shaped fixture: AddTool already accepts explicit schemas and
generic input/output types, so absence of a dedicated raw registration function
alone does not prove a new public API is necessary. Test the existing API's
lossless proxy behavior and mandatory validation before choosing an enhancement.
No consumer source was re-audited or changed for this report.

The repository contains independent runtime and cmd/mcpgen modules. Prepare
release versions for each module being distributed. A nested module's semantic
version tag uses its directory prefix; for example, a generator released at the
same version would use cmd/mcpgen/v0.1.0 in addition to the runtime's v0.1.0.
This follows the [Go module tag mapping rules](https://go.dev/ref/mod#vcs-version).
The release review must verify external resolution/install and module contents,
not just builds from a checkout. No tag is created by this assessment.

## Recommended next execution checkpoint

Finish M1 first and record its exact outcome. Once feasibility passes, execute
M2/M3 as coherent ownership and carrier repairs, then M4 with controlled SDK
adoption and generator regeneration. Prepare the Stage 9 gate/conformance and
benchmark work while those APIs settle. Bring the Stage 8 controls to the same
owner, freeze the complete candidate and run the final integrated matrix once
its prerequisites are ready; re-run only evidence invalidated by later changes.

The PLAN's introductory status still contains historical stopped/unapproved
wording superseded by later SA20/SA21 acceptance. A concise current release
ledger would make execution status clearer without rewriting those historical
failures. This report does not amend scope, mark any stage complete or supply a
calendar estimate. A reliable schedule needs the L1 feasibility result and a
work breakdown for M5/M6, which remain larger than a final packaging pass.
