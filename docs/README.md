# Documentation

This tree holds three kinds of document:

- reports that measured something;
- the decisions behind the work;
- guides you follow to do a thing.

- **[architecture.md](architecture.md)** — how the pieces fit together, as they are now.
- **[guides/](guides/)** — task-shaped walkthroughs, including protocol generation and recovery.
- **[decisions/](decisions/)** — numbered MADR/PLAN pairs.
- **[reports/](reports/)** — measured findings and qualification evidence.

## Records

| Number | Kind | Record | Status |
| :--- | :--- | :--- | :--- |
| 0001 | MADR | [Adopt the fleet workspace scaffold](decisions/0001-MADR-workspace-scaffold.md) | accepted |
| 0001 | PLAN | [Implement the fleet workspace scaffold](decisions/0001-PLAN-workspace-scaffold.md) | in-progress |
| 0002 | MADR | [Build a schema-driven MCP framework](decisions/0002-MADR-build-schema-driven-mcp-framework.md) | accepted — A public SDK close witness; spec-defined era ruling and v0.x re-baseline accepted 2026-11-29 |
| 0002 | PLAN | [Implement the schema-driven MCP framework](decisions/0002-PLAN-build-schema-driven-mcp-framework.md) | in-progress — L1 pass 17, public request closing witness |
| 0002 | REPORT | [Qualify MCP framework boundaries](reports/0002-REPORT-qualify-mcp-framework-boundaries.md) | complete |
| 0002 | REPORT | [Stage 0 grounding and framework inventory](reports/0002-REPORT-stage-0-framework-inventory.md) | historical; prerequisite repairs qualified in paired PLAN |
| 0002 | REPORT | [Public runtime SDK-forwarding audit](reports/0002-REPORT-public-runtime-sdk-forwarding-audit.md) | complete — contract decisions and Stage 7 repairs proposed |
| 0002 | REPORT | [Subscription lifecycle ownership audit](reports/0002-REPORT-subscription-lifecycle-ownership-audit.md) | complete — SA20 A and SA21 A accepted; L1 in progress |
| 0002 | REPORT | [Critical path to v0.1.0](reports/0002-REPORT-v010-critical-path.md) | complete — remaining implementation and release gates assessed |
| 0002 | REPORT | [Release preparation ledger](reports/0002-REPORT-release-preparation-ledger.md) | prepared inputs verified; conformance/benchmark/gate execution remains |
| 0003 | MADR | [Name the Bash and heredocs deny hook](decisions/0003-MADR-name-bash-heredoc-hook.md) | accepted |
| 0003 | PLAN | [Name the Bash and heredocs deny hook](decisions/0003-PLAN-name-bash-heredoc-hook.md) | implemented |
| 0004 | REPORT | [Stage 1 execution: modules, tool pins, and honest gates](reports/0004-REPORT-stage-1-modules-tool-pins-gates.md) | historical; prerequisite repairs qualified in paired PLAN |
| 0005 | REPORT | [Stage 2 execution: lossless loading, resolution, and mappings](reports/0005-REPORT-stage-2-loading-resolution-mappings.md) | historical; prerequisite repairs qualified in paired PLAN |
| 0006 | REPORT | [Stage 3 execution: emission and API contract qualification](reports/0006-REPORT-stage-3-emission-api-contract.md) | historical; prerequisite repairs qualified in paired PLAN |
| 0007 | REPORT | [Stage 4 execution: CLI, deterministic publication, and recovery](reports/0007-REPORT-stage-4-cli-publication-recovery.md) | historical; prerequisite repairs qualified in paired PLAN |
| 0008 | REPORT | [Stage 5 execution: strict JSON codec and canonical validator](reports/0008-REPORT-stage-5-strict-json-validation.md) | historical; prerequisite repairs qualified in paired PLAN |
| 0009 | REPORT | [CI/CD standardization assessment](reports/0009-REPORT-cicd-standardization-assessment.md) | complete — owner decisions recorded |
| 0010 | REPORT | [Stage 6 execution: owned runtime APIs and feature matrix](reports/0010-REPORT-stage-6-runtime-api-feature-matrix.md) | historical; prerequisite repairs qualified in paired PLAN |
| 0011 | REPORT | [Pre-Stage 7 completion audit](reports/0011-REPORT-pre-stage-7-completion-audit.md) | complete — prerequisite repairs recommended |
| 0012 | REPORT | [Local gate duplication and execution costs](reports/0012-REPORT-local-gate-duplication-assessment.md) | Make foundation A implemented and qualified; broader graph work remains |
| 0013 | REPORT | [Library package layout assessment](reports/0013-REPORT-library-package-layout-assessment.md) | complete — revised functional layout accepted |
| 0014 | MADR | [Organize MCP packages by capability and dependency ownership](decisions/0014-MADR-organize-mcp-runtime-package.md) | accepted |
| 0014 | PLAN | [Implement functional MCP packages and scoped internals](decisions/0014-PLAN-organize-mcp-runtime-package.md) | complete — qualified migration committed as c28f603 |
| 0015 | REPORT | [MagicTools adoption assessment](reports/0015-REPORT-magictools-adoption-assessment.md) | complete — critical path identified; no adoption work authorized |
| 0016 | MADR | [Adopt go-mcp-lib in the first fleet consumers](decisions/0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md) | accepted; amendment 2026-12-13 (fleet moves to mcp-server-magictools, FA16 superseded) accepted 2026-12-13; record pass 3 (2026-12-15) adds FR62; Phase 9 pass 2 (2026-12-15) adds FR63 (`make inventory-check` reads the test inventory's module keys), no row open |
| 0016 | PLAN | [Implement go-mcp-lib adoption in the first fleet consumers](decisions/0016-PLAN-adopt-go-mcp-lib-in-first-fleet-consumers.md) | in-progress — Phases 0–5 complete, v0.1.0 released; Phase 8 pass 1 complete; Phase 6 (consumer migrations) remains; Phase 9 (fleet removal) pass 2 (2026-12-15): `fleet/` removed and staged for the owner's commit, gate green before and after, plants caught; step 9 (duckduckgo's pinned build) waits on the owner's push |
| 0017 | REPORT | [OpenAPI adoption assessment](reports/0017-REPORT-openapi-adoption-assessment.md) | complete — owner ruled: not adopted (0002 OA01) |
| 0018 | REPORT | [Tasks extension spike](reports/0018-REPORT-tasks-extension-spike.md) | complete — recommend server-side tasks in v0.2.0 |
| 0019 | MADR | [Accept a legacy ping whose params are absent or null](decisions/0019-MADR-accept-a-legacy-ping-that-carries-no-params.md) | accepted — amended 2026-12-19 for the `v0.1.1` patch release (R1–R29); R6, R8, R19, R24 and R29 ruled 2026-12-19, R10 the coordinator's default; S5 moved to 0026; no row open |
| 0019 | PLAN | [Implement acceptance of a legacy ping with absent or null params](decisions/0019-PLAN-accept-a-legacy-ping-that-carries-no-params.md) | in-progress — Phases 1–3 complete; ~~Phase 4 (S5) awaits design approval~~ Phase 4 moved to 0026 (2026-12-19); Phase 5 (`v0.1.1`, tag only) proposed, not started |
| 0020 | MADR | [Move the Go toolchain pin and the floor to 1.27.5](decisions/0020-MADR-move-go-toolchain-pin-to-1-27-5.md) | accepted; amendment 2026-12-12 (A13 budget exhaustion, WSL leg) accepted |
| 0020 | PLAN | [Implement the move of the Go toolchain pin and the floor to 1.27.5](decisions/0020-PLAN-move-go-toolchain-pin-to-1-27-5.md) | in-progress — Phase 1 committed (`9695072`); Phase 2 preflight: three legs pass, WSL blocked by the laptop platform; Phase 4 (A13 fix) complete, repeat-run check passed on both hosts; S18 and S33 closed 2026-12-15 by the three-host preflight receipt at `c070de7`; open only for Phase 3's CI run record |
| 0021 | REPORT | [Owned schema types and SDK bridge options](reports/0021-REPORT-owned-schema-types-and-sdk-bridge.md) | complete |
| 0022 | MADR | [Make the wsl-linux preflight role non-required so one preflight certifies three hosts](decisions/0022-MADR-make-wsl-linux-preflight-role-non-required.md) | accepted 2026-12-15 (built before 0016 Phase 9); closes 0020 S33 |
| 0022 | PLAN | [Implement making the wsl-linux preflight role non-required](decisions/0022-PLAN-make-wsl-linux-preflight-role-non-required.md) | implemented — built at `c070de7`; three-host `make preflight` receipt 2026-12-15 closes 0020 S18 and S33 |
| 0023 | MADR | [Repair the coverage-check failure in the native CI gate](decisions/0023-MADR-coverage-check-generator-failure.md) | accepted 2026-12-14 |
| 0023 | PLAN | [Repair the coverage-check failure in the native CI gate](decisions/0023-PLAN-coverage-check-generator-failure.md) | complete — two consecutive green `verify` runs on `main` (49396783830, 49422208617); `cmd/mcpgen` 86.4% on all three native OSes |
| 0024 | MADR | [Release core v0.2.0 with the image and resource-link helpers, a resource error and a frame-governed codec bound](decisions/0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md) | accepted 2026-12-15 — magictools 0044 F7 ("go-mcp-lib v0.2.0 first"); O1 to O6, V53, V54 and the push gates ruled 2026-12-15; D1 ruled 2026-12-15 (V56); amended 2026-12-15 for 0025 H26 (V57: four names, the tag waits for 0025's build) and re-accepted 2026-12-15; D2 and D3 ruled 2026-12-18 (V35: `CLAUDE.md` outside the scope check); D6 ruled 2026-12-18 (V36: the large-payload tests repeat six times under race, measured); D7 ruled 2026-12-18 (V54's Test cell: subscription-end pinned at a small frame over a real transport); D8 ruled 2026-12-18 (both carriers' notification emit paths refuse an over-limit notification as a known-outcome `ErrLimit`, so subscription-end returns `ErrResourceLimit`; V54, V36 and the FA21 grounding fact annotated); D9 ruled 2026-12-19 (tests only: the over-frame result kind pinned with its `-32603` code and message; no row changes); ~~no row open~~ amended 2026-12-19 for one certification of the `main` push and the tag (V39, V40, V58–V62; V58 ruled 2026-12-19: the tag waits for a green `verify` run of C); V63 ruled 2026-12-19 (a `verify` run neither green nor red: one rerun if the failure is outside the test steps); no row open |
| 0024 | PLAN | [Implement the core v0.2.0 release with the image and resource-link helpers, a resource error and a frame-governed codec bound](decisions/0024-PLAN-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md) | accepted 2026-12-15 — Phase 0 complete; Phases 1 and 2 complete 2026-12-18; ~~Phase 3 exit met 2026-12-18 in pass 6~~ withdrawn 2026-12-19 (D9); Phase 3 exit met 2026-12-19 in pass 7 (awaiting the owner's commit; push held to Phase 6), D2 ruled 2026-12-18 (normalize follows the frame; V54 pins named), D3 ruled 2026-12-18 (CI red on the early push of `ee7a367`: both fixes in Phase 3, push held to Phase 6, three test files added to Scope), D4 ruled 2026-12-18 (the six tests completed in pass 3; plants P22, P28–P41 caught); D5 ruled for P33 2026-12-18 (a two-frame case in `TestInboundOversizeClassified`) and for P35 2026-12-18 (the cell names `TestInboundValueBound`), D6 ruled 2026-12-18 (pass 4: V46's cases in parallel, four at once; `./mcp` 846 s of 1,140 s under race on Windows; V36 amended); D7 ruled 2026-12-18 (pass 5: `TestSubscriptionEndOverFrame` rewritten at a 16 KiB frame over a real stream transport); D8 ruled 2026-12-18 (pass 6: `frameWriter.emit` and `responseGuard.emit` refuse an over-limit notification before the strict check and the write; the test gains HTTP legs; plants P48, P49 caught; Windows `make race`, the Mac and Linux repeat race, generator, conformance and pre-add pass); D9 ruled 2026-12-19 (the owner's commit `f633045` recorded; the over-frame result leg added to `pinDefaultKinds` and V50's result leg pinned with code and message; pass 7: plants P50–P52 caught; Windows `make race`, the Mac and Linux large-set repeat race, generator and pre-add pass); D10 ruled 2026-12-19 (one certification of the `main` push and the tag; P53–P55 added); 0025's Phases 1–3 land after Phase 4; Phases 5–8 run jointly |
| 0025 | MADR | [Add a pre-observation request hook so a per-call grant in `_meta` reaches the handler and no layer](decisions/0025-MADR-add-a-pre-observation-request-hook.md) | accepted 2026-12-15 — owner ruling on magictools 0044 P0 ("Ask go-mcp-lib for a hook"); H02 (declarative `RedactMeta`), H12 (broker scrubs by value; out of scope here) and H26 (fold into v0.2.0) ruled 2026-12-15; amended 2026-12-19 (H35, H36: one certification, mirroring 0024 V58 as ruled); no row open |
| 0025 | PLAN | [Implement the pre-observation request hook](decisions/0025-PLAN-add-a-pre-observation-request-hook.md) | accepted 2026-12-15 — not started; Phases 1–3 after 0024's Phase 4, Phases 4–7 as 0024's Phases 5–8; each phase waits for the owner's `do phase N` |
| 0026 | MADR | [Answer a request with malformed params without ending the session](decisions/0026-MADR-answer-malformed-params-without-ending-the-session.md) | proposed — 0019's S5 moved here 2026-12-19 (0019 R19); ruled (b) 2026-12-10; design rows S5a–S5g open; paused by 0024 V35 |
| 0026 | PLAN | [Implement answering malformed params without ending the session](decisions/0026-PLAN-answer-malformed-params-without-ending-the-session.md) | proposed — Phase 1 (0019's Phase 4) step 1 done 2026-12-10; the rest waits for design approval |

## I want to…

| I want to… | Start here |
| :--- | :--- |
| understand how this fits together | [architecture.md](architecture.md) |
| know the rules agents follow in this repository | [CLAUDE.md](../CLAUDE.md) |
| know why the repository has the files and gates it has | [0001-MADR-workspace-scaffold.md](decisions/0001-MADR-workspace-scaffold.md) |
| review the selected CI/CD policy | [CI/CD standardization assessment](reports/0009-REPORT-cicd-standardization-assessment.md) |
| understand the audit that required repairs before Stage 7 | [Pre-Stage 7 completion audit](reports/0011-REPORT-pre-stage-7-completion-audit.md) |
| review the Stage 7 API decisions and forwarding gaps | [Public runtime SDK-forwarding audit](reports/0002-REPORT-public-runtime-sdk-forwarding-audit.md) |
| review which owned types, pass-through paths and SDK bridge extensions fit the generated schema | [Owned schema types and SDK bridge options](reports/0021-REPORT-owned-schema-types-and-sdk-bridge.md) |
| review shutdown, cancellation, writer and cleanup ownership | [Subscription lifecycle ownership audit](reports/0002-REPORT-subscription-lifecycle-ownership-audit.md) |
| review the qualified prerequisite repairs and next stage | [R1–R5 execution record](decisions/0002-PLAN-build-schema-driven-mcp-framework.md#execution-record) |
| compare repair implementation options | [R1–R5 research, recommendations and required work](decisions/0002-PLAN-build-schema-driven-mcp-framework.md#research-refinement--2026-11-25) |
| streamline local checks without losing coverage | [Local gate duplication assessment](reports/0012-REPORT-local-gate-duplication-assessment.md) |
| organize library source below the repository root | [Library package layout assessment](reports/0013-REPORT-library-package-layout-assessment.md) |
| see what blocks MagicTools adopting this library | [MagicTools adoption assessment](reports/0015-REPORT-magictools-adoption-assessment.md) |
| decide whether the API should use OpenAPI | [OpenAPI adoption assessment](reports/0017-REPORT-openapi-adoption-assessment.md) |
| follow the adoption path for duckduckgo, recall and magictools | [0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md](decisions/0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md) |
| review the path to a fully implemented v0.1.0 | [Release critical path](reports/0002-REPORT-v010-critical-path.md) |
| resume conformance, benchmark and gate preparation | [Release preparation ledger](reports/0002-REPORT-release-preparation-ledger.md) |
| migrate an application's runtime import | [Runtime import migration guide](guides/runtime-import-migration.md) |
| replace an mcplib helper with its go-mcp-lib or fleet equivalent | [mcplib migration guide](guides/migrate-from-mcplib.md) |
| generate, check or recover the protocol contract | [Generation and recovery guide](guides/generate-protocol.md) |
| review the Make targets this repository needs | [Makefile reassessment](reports/0012-REPORT-local-gate-duplication-assessment.md#makefile-reassessment--2026-11-27) |
