---
status: implemented
date: 2026-12-21
associated-madr: "0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md"
---

# Implement the core v0.2.0 release with the image and resource-link helpers, a resource error and a frame-governed codec bound

Associated MADR: [0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md](0024-MADR-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md)

## Goal

Core `v0.2.0` is tagged, pushed and resolvable through the public proxy, with
`ImageResult` and `ResourceLinkResult` pinned for every input state of MADR rows
V02 to V18 and V56 as ruled, `mcp.ResourceError` built (V22, V42, V43, V55), in-process
encoding and decoding following `FrameBytes` (V44 to V52) with the value cap
(V50) and the error kinds of V54, `transport.StdioWithLimits` built (V53), and
magictools
0044's A1, A20 and M12 pinned by tests (V21), so that 0044 P5 can start (0044
row F7).

## Scope

In:

* `mcp/results.go`: the O1 checks (V04, V05, V14) and `ImageResult`'s comment
  (V51); its `JSONResult` codec call (V45); the error-returning form of
  `textBlock` that `ResourceLinkResult` uses, and the `TextResult` and
  `ErrorResult` comments (V56, added 2026-12-15 by D1).
* `mcp/resource_error.go` (new): `ResourceError` and its private marker (V22,
  V42, V43, V55). `mcp/resources.go`: the bridge at `:224-226` (V42).
  `mcp/api_external_test.go`: `ResourceError` registered (V01).
* `internal/validation/bounds.go` (new) with `MessageBounds` (V44), and
  `internal/validation/bounds_test.go` (new).
* `transport/transport.go`: `StdioWithLimits` beside `Stdio` (V53).
  `internal/transporthandle/stdio.go`: the internal constructor and the
  resolved limits held by `stdioTransport` in place of `:29`'s
  `resolveLimits(Limits{})`. New test file `transport/stdio_limits_test.go`;
  one case added to `internal/transporthandle/stdio_native_test.go`.
* V54's error mapping, and only it: `mcp/session.go` (`:61-63`, `:91-92`),
  `mcp/operations.go` (`:292-293`), `mcp/subscriptions.go` (`:347-351`).
* `cmd/mcpgen/internal/emit/support.go.txt` (five calls, V49); the regenerated
  `protocol/codecs.go` and `protocol/generated-manifest.json`;
  `tools/r2-candidate-migration.json` and the new archive
  `tools/r2-candidate-migration-pre-0024.json`.
* The message-path codec calls of V45, and only those, in
  `mcp/internal/sdkbridge/codec.go`, `mcp/internal/sdkbridge/input.go`,
  `mcp/client.go`, `mcp/tools.go`, `mcp/output.go`, `mcp/snapshot.go`,
  `mcp/requeststate.go`, `mcp/peer_results.go`, `mcp/notifications.go`,
  `mcp/subscriptions.go`.
* The `Limits` comments in `transport/transport.go` and
  `internal/transporthandle/policy.go` (V51). The value cap (V50): the count in
  `limits.raw` (`internal/transporthandle/policy.go`), and in the outbound
  writers only the branch that sends an over-cap frame down the over-frame
  path (`internal/transporthandle/stream.go`, `http_server.go`,
  `http_client.go`); its test file
  `internal/transporthandle/value_bound_test.go` (new).
* New test files `mcp/result_helpers_v020_test.go` (V02 to V18, V56),
  `mcp/call_meta_progress_test.go` (V21), `mcp/resource_error_test.go` (V42,
  V43, V55) and `mcp/message_bound_test.go` (V45 to V48, V50 outbound, V54).
* *Amended 2026-12-18 (deviation D3, owner ruling "Add 3 test files; CLAUDE.md
  apart (Recommended)"):* `mcp/message_bound_live_test.go` (the live tests of
  V45 to V48, V50 outbound and V54), `mcp/subscriptions_test.go`
  (`TestSubscriptionEndOverFrame`, named by D2) and
  `cmd/mcpgen/candidate_runtime_test.go` (its owned-decoder plant anchor, which
  follows the generated `validation.MessageBounds()` call).
* *Amended 2026-12-18 (deviation D4 item 7, owner ruling "Complete the six
  tests as written (Recommended)"):* `mcp/schema.go`, under D2: the two codec
  calls of `normalize` take `validation.MessageBounds()`, as the D2 ruling
  decided; nothing else in that file.
* *Amended 2026-12-18 (deviation D5, owner ruling "Add a case so P33's named
  test catches it"):* `mcp/oversize_test.go`, one case in
  `TestInboundOversizeClassified`: a payload between one and four frames.
  Nothing else in that file.
* *Amended 2026-12-18 (deviation D8, owner ruling "Fix stream and HTTP emit
  (Recommended)"):* the two notification emit paths, and only they:
  `internal/transporthandle/stream.go` (`frameWriter.emit` and the helper it
  calls, `frameWriter.overFrame`) and `internal/transporthandle/http_server.go`
  (`responseGuard.emit`), which refuse a notification over the carrier's limit
  before the strict check and the write as a known-outcome `ErrLimit`. These
  join the V50 branch already named for those files; nothing else in them.
  `mcp/subscriptions_test.go` (in Scope under D3) gains the HTTP leg of
  `TestSubscriptionEndOverFrame`.
* `tools/test-inventory.json`: the new tests (V37).
* `CHANGELOG.md` (V31).
* Annotations, not rewrites: 0016 MADR rows FA39 and FA40 (O1, O2), FA42 (its
  one-read sentence, O2) and FR40 (O4); 0019 MADR (O4).
* This pair, its rows in `docs/README.md`, and their status updates.
* *Amended 2026-12-15 (MADR V57, 0025 H26):* the joint candidate also carries
  the files of
  [0025-PLAN-add-a-pre-observation-request-hook.md](0025-PLAN-add-a-pre-observation-request-hook.md)'s
  Scope, written under that PLAN. Shared files, in landing order:
  `mcp/api_external_test.go` (this PLAN's Phase 2, then 0025's Phase 2);
  `tools/test-inventory.json` (this PLAN's Phases 2 and 3, then 0025's Phase
  2); `CHANGELOG.md` (this PLAN's Phase 4, then 0025's Phase 3). A later edit
  adds to the earlier one and never rewrites it.
* *Amended 2026-12-18 (deviation D3):* `CLAUDE.md`, changed by `573ac17` (the
  branch-gates wording), is a separate owner commit, recorded here and left
  outside the V35 scope check. It is not part of this build.
* *Amended 2026-12-20 (MADR V64; owner ruling, verbatim: "Into 0024 Phase
  4/5"):* `scripts/test_make_tasks.py`, for V64's test fix only (Phase 4 step
  6): one helper that keeps the platform's home variables in a cleared
  environment, its use at each cleared environment, and
  `test_cleared_environment_keeps_home`. Nothing else in that file;
  `scripts/make_tasks.py` stays out. The file is shared with the later 0027
  pin commit (its CI goal's tests, 0027 N9), which adds to this edit and never
  rewrites it.

Out: every other source, test, script, gate, profile or workflow file; any
emitter logic, profile, schema input, pin or exported declaration of the
generated package (V49); any new dependency (V26); an `AudioResult` (V19); a
`Limits` parameter on `transport.InMemory` (V52); a `FrameBytes` getter; making an over-frame inbound
message per-request (V47); the server `extensions` declaration (V20); 0016
Phase 6, 0019 Phase 4 (S5) (*now 0026's Phase 1, 2026-12-19; see V35*), 0020 Phase 3, 0023's open cases, the tasks
extension, the WSL analysis (V35); any `fleet/*` tag (V32); any change in
mcp-server-magictools (V33). Findings for other records are reported to the
coordinator, not edited there.

Execution waits on: the MADR `accepted` (every row is decided or out of scope;
O5, O6, V53 and V54 were ruled 2026-12-15), this PLAN approved, and the owner's
`proceed`, `execute the plan` or `do phase N`. The agent stages; the owner
commits, pushes and tags.

The owner accepted the MADR and this PLAN on 2026-12-15, verbatim: "Accept
both (Recommended)". Each phase waits for the owner's `do phase N`. The owner
commits, tags and pushes.

*Amended 2026-12-15 (MADR V57).* The owner ruled 0025 H26, verbatim: "Fold into
v0.2.0 (Recommended)", and re-accepted this pair with the amendment on
2026-12-15, verbatim: "Accept all, commit (Recommended)", given subject to a
final delta check after that record pass. 0025's Phases 1 to 3 land after this
PLAN's Phase 4 and before its Phase 5; this PLAN's Phases 5 to 8 are 0025's
Phases 4 to 7, run once for the joint candidate; the tag waits for 0025's
build. Under 0025 H34's fallback, this PLAN runs Phases 5 to 8 alone with its
two names.

## Grounding Reference

Re-verify at HEAD before the first edit (Phase 0 step 1); record any drift as a
deviation. All at `23c8bca`:

* `mcp/results.go:22` (`JSONResult`), `:39-51` (`ImageResult`), `:53-64`
  (`ResourceLinkResult`), `:66-74` (`textBlock`).
* `mcp/result_helpers_phase8_test.go:15-154`; `tools/test-inventory.json:956-964`.
* `mcp/api_external_test.go:20-99` (`TestOwnedPublicAPI`, `:55` the helpers,
  `:73-98` the SDK reachability walk).
* `protocol/owned.go:183-186`, `:3524-3527`, `:857-865`, `:873-881`, `:889-897`
  (constructors), `:3691` (`progressToken`); `protocol/codecs.go:63`, `:78`,
  `:138`, `:166`, `:180-205`, `:257`.
* `cmd/mcpgen/internal/emit/support.go.txt:63,78,137,165,180,199,256`;
  `cmd/mcpgen/internal/emit/emit.go:60,91-100`; `cmd/mcpgen/check.go:29-98`;
  `cmd/mcpgen/commands.go:121-158`; `protocol/generated-manifest.json:18`;
  `tools/r2-candidate-migration.json:10,21`;
  `scripts/refresh_generation_pins.py:2-8,138-181`;
  `scripts/make_tasks.py:24,33,121`; `scripts/library_layout.py:10-13`.
* `codec/v2.go:14-28`, `:45-50`; `codec/codec.go:16-26`, `:38-46`, `:69-70`.
* `mcp/internal/sdkbridge/codec.go:23,34`; the other `codec.DefaultBounds()`
  calls the MADR's Grounding lists.
* `internal/transporthandle/policy.go:11-25`, `:35-69` (`:63-65`, `limits.raw`);
  `era.go:207-210`; `stream.go:105`, `:109`, `:134`, `:315-345`;
  `http_server.go:103`, `:137`, `:158`, `:208`, `:519`;
  `http_client.go:210-225`, `:331`, `:383`; `era_http.go:99`;
  `rawresult.go:178-187`, `:223-230`; `io.go:37-44`, `:63-74`;
  `command.go:36-50`; `stdio.go:17-58` (`:29`);
  `transport/transport.go:15-27`, `:29-43`, `:57-65`, `:95-101`.
* `codec/codec.go:57-63` (`DuplicateNames`).
* `mcp/fulfillment.go:110-112`, `:140-152`; `mcp/session.go:57-63`, `:91-92`;
  `mcp/operations.go:288-293`; `mcp/notifications.go:28-30`;
  `mcp/subscriptions.go:347-351`.
* `internal/transporthandle/stdio_native_test.go` (`TestNativeStreamOwnership`,
  `TestStdioBlockedProcess`, the re-executed child pattern).
* `internal/validation/protocol.go:46-60`; `internal/validation/locations.go:19-24`,
  `:111-120`.
* `mcp/capabilities.go:141-159`; `mcp/resources.go:215-232`;
  `mcp/errors.go:70-103`; `mcp/session.go:32`, `:48-49`;
  `mcp/client.go:37-39`, `:124-126`; `mcp/operations.go:155`;
  `mcp/request.go:12-15`, `:38-44`, `:169`, `:181`; `mcp/resources.go:187`;
  `mcp/tools.go:68`; `mcp/server.go:204`; `mcp/oversize_test.go:51-81`.
* `tools/cicd-profile.json:607,641-642`; `scripts/cicd_receipt.py:274-276`,
  `:306-318`, `:321-373`; `scripts/test_cicd_receipt.py:214-222`.
* `CHANGELOG.md:1-86`; `go.mod`; tags `v0.1.0` and `fleet/v0.1.0` (lightweight,
  `e63626a`).
* magictools at `36010d3`: 0044 rows F7, A1, A20, M12, section 10, Appendix A.4
  and A.5; `fleet/go.mod:3,5`; `fleet/stdio/stdio.go:7`; 0046 row Y7.
* *Added 2026-12-15 (V57):* the 0025 pair, rows H03, H23, H26, H31 and H34,
  and its PLAN's Scope and Phases 1 to 7.

## Prerequisites

* The MADR is `accepted`. Every owner ruling is recorded as a decided row (O1
  to O6, the push gates, V53 and V54, all 2026-12-15); no row is open.
* This PLAN is approved, and the owner has said `proceed`, `execute the plan` or
  `do phase N`.
* Phase 6 needs the owner's commit of Phase 5, the three fleet hosts reachable
  through `run-heavy` and `run-on-host`, and no other heavy run queued on any of
  them. ~~Phase 7 needs the owner's annotated tag on the certified commit.~~
  *Amended 2026-12-19 (V40):* Phase 6 needs the owner's annotated tag on the
  certified commit (step 3), and Phase 7 starts after `main` is pushed.
* *Amended 2026-12-19 (V62):* 0025's Phase 0 may run beside Phase 4, once
  Phase 3 is committed (`5fe2224`); 0025's Phase 1 waits for Phase 4's commit.
* *Amended 2026-12-15 (V57):* Phase 5 starts only after 0025's Phases 1 to 3
  are complete, unless the owner has invoked 0025 H34's fallback.
* *Amended 2026-12-20 (owner ruling, verbatim: "Move the pin to npm 12.2.3"):*
  Phase 5 also starts only after the npm pin move of
  [0027-PLAN-move-the-npm-pin-to-12-2-3.md](0027-PLAN-move-the-npm-pin-to-12-2-3.md)
  is committed on `main` as its own commit, with its PLAN's exit criterion met.
  Until then `setup.npm` and `setup.conformance` fail on every host whose npm is
  12.2.3, and Phase 6's preflight runs setup on all three legs. ~~How the V35
  scope check of Phase 5 step 2 treats that commit's paths is 0027's open row
  N13; Phase 5 does not start while it is open.~~ *Amended 2026-12-20: 0027
  N13 is ruled, verbatim "Skip the pin commit by SHA (Recommended)"; Phase 5
  step 2 checks the ranges on either side of that commit (V35).*
* *Added 2026-12-20 (owner ruling, verbatim: "Fix in v0.2.0 via a 0019 phase
  (Recommended)"):* Phase 5 also starts only after the Phase 6 commit of
  [0019-PLAN-accept-a-legacy-ping-that-carries-no-params.md](0019-PLAN-accept-a-legacy-ping-that-carries-no-params.md)
  is on `main` (0019 rows L1 to L20; *amended 2026-12-20: L10 widened it from
  L17 to L20*), ~~and after 0019's open row L13 (how Phase
  5 step 2 treats that commit's paths) is ruled~~ *(amended 2026-12-20: L13 is
  ruled, verbatim "Skip it by SHA, like the pin commit (Recommended)"; Phase 5
  step 2 skips that commit by SHA, as it skips the 0027 pin commit)*.
* *Added 2026-12-20: the phase order for `v0.2.0`* (the owner's "Switch to
  v0.2.0 (Recommended)" drives 0024, 0025, 0019 and 0027 side by side; each
  step waits for the owner's word for its phase, and each commit is the
  owner's):
  1. this PLAN's Phase 4, with V64's Windows test fix (step 6), committed;
  2. 0019's Phase 6 (the outbound half of the ping fix), its own commit;
  3. 0025's Phases 1 to 3 (0025's Phase 0 has run, beside Phase 4);
  4. the 0027 npm pin commit;
  5. the joint Phase 5 (0025's Phase 4), then Phase 6 (the single three-host
     preflight that certifies the `main` push and the tag), Phase 7 (the tag
     push) and Phase 8 (the proxy check).

  Steps 2 and 3 are in this order because 0025 H06's `params-absent` case (a
  legacy `ping` without params through installed layers) is green only once
  0019's Phase 6 has landed; step 4 comes after them because the pin commit's
  refresher publishes in the live checkout and runs only while it is clean
  between two phases' commits (0027 N11); step 1 comes first so that the
  Windows legs of 0027's gates and of Phase 6's preflight meet V64's fix.

## Implementation Steps

Phase order differs from a gates-then-docs order on purpose: `make preflight`
qualifies the exact `HEAD` commit (`scripts/preflight.py:4-5`), so the three-host
gate runs after the owner's commit, and the docs are part of that commit.

Every command that decides something writes its output to a scratch log and its
exit status is captured before any filter. Plants run on a scratch clone, never in
the tree, and each is seen failing. Heavy runs follow MADR V36.

### Phase 0: re-ground and probes (read-only, plus a scratch clone)

1. `git status --porcelain` is empty. `main` equals `origin/main`, or is ahead
   of it only by commits that touch nothing but this pair and `docs/README.md`
   (`git log --name-only origin/main..main`). Read every line in the Grounding
   Reference at HEAD; record drift as a deviation.
2. `git tag -n1 --list` and `git ls-remote --tags origin` list only `v0.1.0` and
   `fleet/v0.1.0`, both on `e63626a`.
3. Baseline on the session host (one package):
   `go test -count=1 -run 'TestImageResult|TestResourceLinkResult|TestOwnedPublicAPI' ./mcp`,
   exit 0.
4. Probes P-a to P-g ran in record pass 2 at `23c8bca` (MADR). They are not
   repeated if HEAD's source equals `23c8bca`'s (step 1). Two remain, each a
   throwaway test in a scratch clone of HEAD, recorded with its output:
   * V09: a `ResourceLink` with an invalid UTF-8 `name`; record the result.
   * V42 and V55: P-f's three cases on a legacy-era pair; record `code`,
     `message` and `data`.
   * V54: at the default frame on both ends, the kind, code and message of a
     5 MiB tool result as the client sees it (expected `ErrToolCall` "request
     failed" once lifted; at HEAD the server fails first), a 5 MiB elicitation
     message and a 5 MiB subscription-end reason; record each.
   A probe whose result differs from the MADR's reading is a deviation: stop and
   put it to the owner before Phase 1.
5. V24 baseline: in two scratch clones, one at `v0.1.0` and one at HEAD, run
   `go doc -all` for `./mcp`, `./protocol`, `./transport` and `./codec`, each to a
   scratch file, then `git diff --no-index` per package. Read each diff in full
   and list every removed or changed declaration line. Expected: none; any found
   is a deviation (V24). Keep the HEAD output: Phase 5 compares the candidate
   with it, and the names added since HEAD must be exactly `ResourceError` in
   `mcp` and `StdioWithLimits` in `transport` (V01, V24) *(amended 2026-12-15,
   V57: and 0025's `RedactMeta` and `RedactedMeta` in `mcp`)*. Plant P18: in a
   scratch copy of HEAD, delete one exported function, rerun the comparison,
   and see that removed name listed.
6. `run-heavy --status` and the fleet queues hold no other heavy run.

Exit criterion: no blocker; drift, probe results and the API diff recorded;
P18 caught.

### Phase 1: red-first tests for the helpers, V21 and the resource error

1. Write `mcp/result_helpers_v020_test.go` with the tests of rows V02 to V18
   and V56 (map below; V56 added 2026-12-15 by D1), `mcp/call_meta_progress_test.go` with V21's three tests, and
   `mcp/resource_error_test.go` with V42, V43 and V55's tests. Every failure message
   starts `FAIL` and names its case. `ResourceError` does not exist yet, so the
   red of `mcp/resource_error_test.go` is observed in a scratch clone that adds a
   stub `ResourceError` returning a plain error; in the tree the file lands with
   Phase 2's code.
2. Run them on unmodified production code (session host, `./mcp` only). Record
   each test as red, with the reason, or green. A test for behaviour that already
   exists is green and is recorded as a characterization; production code is not
   broken to manufacture a red run. The O1 cases (V04, V05 rejections, V14
   rejections) and the V42 and V43 tests must be red here;
   `TestResourceHandlerErrorsUnchanged` (V55) must be green on both eras, a
   characterization of P-f. `TestResourceLinkResultSummaryOverBound` (V56) must
   be red, with the recovered panic reported as its FAIL line (the test
   recovers it, so the run goes on to the next test);
   `TestTextResultOverBoundPanics` (V56) must be green, a characterization of
   the Phase 0 probe.
3. A V21 test that is red stops the phase (MADR V21): record it, and amend this
   pair with the fix before any code.

Exit criterion: every decided row of this phase has a test; every red is the red
the row expects.

### Phase 2: implement the helpers' checks and `ResourceError`, then plants

1. In `mcp/results.go`, the O1 checks (V04, V05, V14), and `ResourceLinkResult`'s
   summary block built by an error-returning form of `textBlock`, returning nil
   and `ErrProtocol` over the bound (V56; `TextResult` and `ErrorResult` keep
   the panicking form, and their comments are Phase 4's). New
   `mcp/resource_error.go` with `ResourceError` and its private marker (V42,
   V43, V55); the bridge change at `mcp/resources.go:224-226`, which passes a
   returned error through only when the marker is in its chain and builds the
   message by V42's rule; `ResourceError` registered in `TestOwnedPublicAPI`.
   Nothing else.
2. `go test -count=1 ./mcp` on the session host, exit 0. Then the tests of V17,
   V21, V42, V43 and V55 with `-race -count=50` and `GOMAXPROCS=2`, on this macOS
   machine through `run-heavy` and on the Linux machine through `run-on-host`,
   exit 0 each.
3. Plants, each on a scratch clone, one at a time, each seen failing:

   | Plant | Expected failure |
   | :--- | :--- |
   | P1 `ResourceLinkResult` leaves the link's `_meta` absent | `TestResourceLinkResult` and `TestResourceLinkResultKeepsEveryField` |
   | P2 `ResourceLinkResult` drops the link's `annotations` | `TestResourceLinkResultKeepsEveryField` |
   | P3 the image-type check removed, so `text/plain` passes | `TestImageResultMIMEType` |
   | P4 the empty-data check removed | `TestImageResultEmptyData` |
   | P5 `ResourceLinkResult` returns a summary-only result when the constructor fails, so an empty URI passes | `TestResourceLinkResultRejectsBadURI` |
   | P6 `ImageResult` returns a text block when the constructor fails, so non-canonical base64 passes | `TestImageResultRejectsNonCanonicalBase64` |
   | P7 the `link.Type` assignment removed | `TestResourceLinkResultSetsType` |
   | P8 `strings.ToValidUTF8` removed from `textBlock` | `TestResourceLinkResultSummary` |
   | P9 `ImageResult` puts the parsed, lowercased media type on the block | `TestImageResultMIMEType` case `Image/PNG` |
   | P10 `CallToolWithParams` clears `parameters.Meta` before sending | `TestCallToolParamsMetaRoundTrip` |
   | P11 the test's wrapper skips the delete (proves the assertion can fail) | `TestToolWrapperHidesMetaKey` |
   | P12 `NotifyProgressWithParams` returns nil without sending | `TestToolProgressReachesClient` |
   | P13 an exported `AudioResult` added to `mcp` | `TestOwnedPublicAPI`: `FAIL unreviewed public declaration: AudioResult` |
   | P14 `TestResultHelpersCallerMetaSurvives`'s handler does not set the result `_meta` | `TestResultHelpersCallerMetaSurvives` |
   | P23 the link check uses `mime.ParseMediaType` alone, so a bare `png` passes | `TestResourceLinkResultMIMEType` case `png` |
   | P24 `ResourceError` carries the code without the `data` | `TestResourceErrorWire` |
   | P25 the bridge re-wraps a `ResourceError` as `ErrToolCall` "resource handler failed" | `TestResourceErrorKeepsHandlerMessage` |
   | P26 `ResourceError` removed from `TestOwnedPublicAPI`'s registry | `TestOwnedPublicAPI`: `FAIL unreviewed public declaration: ResourceError` |
   | P27 `ResourceError` builds `data` by string concatenation, without JSON escaping | `TestResourceErrorURIInputs` case `quote-and-backslash` |
   | P42 the bridge passes every `TypedError` through, not only a marked one | `TestResourceHandlerErrorsUnchanged` case `typed-protocol` (the message is no longer `mcp: tool call error: resource handler failed`) |
   | P43 the bridge detects `ResourceError` structurally (a `TypedError` of kind `ErrProtocol` with a `jsonrpc.Error` cause carrying `data`), not by the marker | `TestResourceHandlerErrorsUnchanged` case `jsonrpc-data` |
   | P44 the bridge uses the returned error's text unchanged, so a wrapped `ResourceError` doubles the prefix | `TestResourceErrorKeepsHandlerMessage` case `wrapped` |
   | P45 `ResourceLinkResult` ignores the summary block's error and builds it with the panicking `textBlock` (added by D1) | `TestResourceLinkResultSummaryOverBound`: the recovered panic as a FAIL line |
   | P46 `TextResult` returns a text block truncated to the bound instead of panicking (added by D1) | `TestTextResultOverBoundPanics` case `direct` |

4. Add the new tests to `tools/test-inventory.json`. Plant P15: a scratch copy
   naming a test that does not exist fails the inventory leaf.

Exit criterion: no blocker; every decided row of this phase tested and green; the
plants above and P15 caught; the diff names only Scope files.

### Phase 3: lift the codec bound, the value cap, the error kinds and the stdio constructor

Written for the rulings of 2026-12-15: O5 (a) (V44), O6 (a) in both directions
(V50), V53 and V54.

1. Inventory. Read every `codec.Marshal`, `codec.Unmarshal` and
   `codec.ValidateRaw` call and every `DefaultBounds()` call, qualified or not,
   in the root module's production files, and record each in the execution
   record keyed by file, enclosing function, callee and ordinal, with its class
   by V45's rule (message path, library-owned data, session bounds, codec
   default). Record pass 3 counted 43 codec calls plus the `scanRaw` call in
   `codec.DuplicateNames`; this table becomes `TestMessageBoundSites`'
   reviewed table. Expected from record pass 2's
   reading: message path at `protocol/codecs.go:63,166,181,200,257` (template
   `:63,165,180,199,256`), `mcp/internal/sdkbridge/codec.go:23,34`,
   `mcp/internal/sdkbridge/input.go:24,29,45`, `mcp/client.go:497,502`,
   `mcp/tools.go:119,167,265`, `mcp/output.go:95,102`, `mcp/results.go:22`,
   `mcp/snapshot.go:7,9`, `mcp/requeststate.go:355,360`,
   `mcp/peer_results.go:66,70,77,81,96,104`, `mcp/notifications.go:28`,
   `mcp/subscriptions.go:326`; library-owned at `protocol/codecs.go:78,138`,
   `mcp/client.go:110,342`, `mcp/operations.go:22,26`,
   `mcp/subscriptions.go:146`, `mcp/requeststate.go:205,282`,
   `mcp/schema.go:220,234`, `internal/validation/exact.go:10`; session bounds at
   `internal/transporthandle/policy.go:63-65` (`limits.raw`); codec default at
   `codec/codec.go:58` (`DuplicateNames`). A call whose class is unclear is a
   deviation.
2. Red-first tests: `mcp/message_bound_test.go` with `TestMessageBoundSites`,
   `TestLargeResultsFollowFrame`, `TestOverFrameResultFailsRequest`,
   `TestMessageCeiling`, `TestLargeArgumentsFollowFrame`,
   `TestLargeJSONResultFollowsFrame`, `TestReceiverOverFrameEndsSession`,
   `TestDefaultFrameErrorKinds` (V45 to V48, V54) and `TestOutboundValueBound`
   (V50); `internal/validation/bounds_test.go` with
   `TestMessageBoundsKeepDefaults`; `internal/transporthandle/value_bound_test.go`
   with `TestInboundValueBound`; `transport/stdio_limits_test.go` with
   `TestStdioWithLimits` (V53), and the new case in `TestNativeStreamOwnership`.
   Tests that name `validation.MessageBounds` or `StdioWithLimits` are observed
   red in a scratch clone with a stub (`MessageBounds` returning
   `codec.DefaultBounds()`; `StdioWithLimits` ignoring its argument), as Phase 1
   does for `ResourceError`. Run them on unmodified code (single packages,
   session host); record each red or green. Expected red: the large-payload
   tests, the ceiling test, the site scan, both value-bound tests,
   `TestDefaultFrameErrorKinds` (the argument and progress kinds are
   `ErrProtocol` at HEAD, P-k) and the frame-raised case of
   `TestStdioWithLimits`; expected green (characterization):
   `TestOverFrameResultFailsRequest`, and the default-unchanged and nil-limits
   cases of `TestStdioWithLimits`.
3. Add the message bound: `validation.MessageBounds()` in
   `internal/validation/bounds.go`, returning `codec.DefaultBounds()` with
   `MaxFrameBytes` `64 << 20` (V44).
4. Edit `cmd/mcpgen/internal/emit/support.go.txt`: the five message-path calls
   take the message bound; `:78` and `:137` unchanged.
5. Regenerate (V49), each command alone, each through `run-heavy`, from
   `cmd/mcpgen`:
   * `go run . check --repo ../.. --format json` to a scratch file: exit 1;
     drift exactly `codecs.go` and `generated-manifest.json`; the migration's
     six compile reports pass. Anything else is a deviation.
   * Copy `tools/r2-candidate-migration.json` to
     `tools/r2-candidate-migration-pre-0024.json`, then write the check's
     migration object to `tools/r2-candidate-migration.json` (two-space indent,
     trailing newline, as `scripts/refresh_generation_pins.py:168-169` writes
     it); read both back.
   * `go run . generate --repo ../.. --format json`: exit 0; its receipt's
     `data.changed` is exactly `codecs.go` and `generated-manifest.json`; the
     SHA-256 of each published file equals the migration's `proposed-sha256`.
   * `make generate-check`: exit 0.
6. Change the message-path calls in `mcp` and `mcp/internal/sdkbridge` (step 1's
   list) to the message bound. Nothing else.
7. The value cap (V50): the count in `limits.raw` before `codec.ValidateRaw`,
   stopping at the first value over 2,097,152; in each outbound writer, an
   over-cap frame takes the over-frame branch (`stream.go:334-344` and the HTTP
   writers' equivalents) instead of failing in `check`.
8. The error kinds (V54): at `mcp/session.go:61-63` and `:91-92`,
   `mcp/operations.go:292-293` and `mcp/subscriptions.go:347-351`, a transport
   `ErrLimit` in the chain gives `ErrResourceLimit`, as `requestFailure` does;
   every other failure keeps its kind.
9. `transport.StdioWithLimits` (V53): `stdioTransport` holds limits resolved at
   construction; `transporthandle.Stdio()` passes the defaults; the exported
   constructor copies the caller's `Limits` and returns the resolution error.
10. Runs, exit 0 each: single packages on the session host (`./mcp`,
    `./mcp/internal/sdkbridge`, `./protocol`, `./codec`,
    `./internal/validation`, `./internal/transporthandle`, `./transport`);
    through `run-heavy`, `make test MODULE=generator` and `make conformance`;
    then the V45 to V48, V50, V53 and V54 tests with `-race -count=50` and
    `GOMAXPROCS=2` on this macOS machine through `run-heavy` and on the Linux
    machine through `run-on-host` (`TestMessageCeiling` excluded, V36).
    *Amended 2026-12-18 (D6):* the large-payload tests repeat the count that
    amended V36 states, not fifty; the others keep fifty. V36 names the two
    sets, the count and the measurement behind it.
11. Plants, each on a scratch clone, one at a time, each seen failing:

    | Plant | Expected failure |
    | :--- | :--- |
    | P22 the `marshalOwned` call in `protocol/codecs.go` (`:181`) put back to `codec.DefaultBounds()` | `make generate-check` reports drift on `codecs.go`; `TestLargeResultsFollowFrame`; `TestMessageBoundSites` |
    | P28 `sdkbridge.ToSDK` put back to `codec.DefaultBounds()` | `TestLargeResultsFollowFrame`; `TestMessageBoundSites` |
    | P29 the client's argument encoding put back to `codec.DefaultBounds()` | `TestLargeArgumentsFollowFrame`; `TestMessageBoundSites` |
    | P30 `JSONResult` put back to `codec.DefaultBounds()` | `TestLargeJSONResultFollowsFrame`; `TestMessageBoundSites` |
    | P31 the message bound's `MaxFrameBytes` set to 16 MiB | `TestLargeResultsFollowFrame` (the 20 MiB case at the 64 MiB frame) |
    | P32 the message bound's depth raised to 256 | `TestMessageBoundsKeepDefaults` |
    | P33 the transport's inbound reader allows four frames' length | `TestReceiverOverFrameEndsSession`; `TestInboundOversizeClassified` |
    | P34 `resolveLimits`' default frame set to 16 MiB | `TestDefaultFrameErrorKinds` |
    | P35 the value-count check removed from `limits.raw` | `TestInboundValueBound`; ~~`TestOutboundValueBound`~~ (*amended 2026-12-18, D5 ruling for P35*: the outbound writers count values themselves, so that test cannot fail under P35; it is P40's) |
    | P36 `StdioWithLimits` ignores its `Limits` and resolves the defaults | `TestStdioWithLimits` case `frame-raised` |
    | P37 the `Field` decode call in `protocol/codecs.go` (`:63`) put back to `codec.DefaultBounds()` | `make generate-check` reports drift on `codecs.go`; `TestMessageBoundSites` |
    | P38 `limits.raw` passes `codec.DefaultBounds()` to `ValidateRaw`, dropping the session's frame and depth | `TestMessageBoundSites`; `TestLargeResultsFollowFrame` |
    | P39 `cloneValue` (`mcp/snapshot.go:7`) given the literal `codec.Bounds{MaxFrameBytes: 4 << 20, MaxDepth: 64, MaxTokenBytes: 256, MaxExponent: 1024}` | `TestMessageBoundSites`, naming `mcp/snapshot.go`, `cloneValue` and the literal |
    | P40 the outbound writers skip the count (inbound kept) | `TestOutboundValueBound` (the receiver ends its session instead) |
    | P41 `NotifyProgressWithParams` keeps `ErrTransport` for a transport `ErrLimit` | `TestDefaultFrameErrorKinds` case `server-progress` |
    | P48 (*added 2026-12-18, D8*) `frameWriter.emit`'s early refusal removed | `TestSubscriptionEndOverFrame/stream` |
    | P49 (*added 2026-12-18, D8*) `responseGuard.emit`'s early refusals removed, both measures | `TestSubscriptionEndOverFrame/http-frame` and `/http-event` |
    | P50 (*added 2026-12-19, D9*) `oversizeReply`'s message changed (`internal/transporthandle/rawresult.go`; the review's M1b) | `TestDefaultFrameErrorKinds/stream` and `/http-json` (the over-frame result leg); `TestOutboundValueBound/stream` and `/http-json` (the result leg) |
    | P51 (*added 2026-12-19, D9*) `oversizeReply`'s code set to `-32000` (the review's M1) | the same four subtests, the same legs |
    | P52 (*added 2026-12-19, D9*) the over-cap branch of the stream writer's `write` turned off (`internal/transporthandle/stream.go`; the review's M5) | `TestOutboundValueBound/stream` (the result leg) |

12. Add the new tests to `tools/test-inventory.json` (`make inventory-check`
    through `run-heavy`, exit 0).

Exit criterion: no blocker; V44 to V50, V53 and V54 tested and green; the
generator gates of step 5 and step 10 passed; P22 and P28 to P41 caught
(*amended 2026-12-18, D8:* and P48 and P49; *amended 2026-12-19, D9:* and P50
to P52); the diff names only Scope files.

### Phase 4: docs, comments and CHANGELOG

1. The `Limits` comments (V51) in both files, then `ImageResult`'s, then the
   `TextResult` and `ErrorResult` comments stating V56's panic over the bound
   and its FA07 recovery in a handler (added by D1). Read each back in full;
   compare the two `Limits` comments byte for byte.
2. `CHANGELOG.md` as row V31 says, dated the day the owner is expected to
   commit (V41 corrects it in a fix commit if the certified commit is dated
   otherwise). Read the result back in full.
3. Annotations: 0016 MADR FA39 and FA40 (O1, O2), FA42 (its one-read sentence,
   now true), FR40 (O4); 0019 MADR (O4) with the owner's ruling quoted. Each
   annotation is dated and points to this MADR by full filename.
4. Update this pair's statuses and their `docs/README.md` rows.
5. Report to the coordinator, without editing magictools: the MADR's facts for
   0044 (More Information), the A20 middleware observation (V21), and the 0046
   Y7 wording.
6. *Added 2026-12-20 (V64; owner ruling, verbatim: "Into 0024 Phase 4/5").*
   The Windows home-directory fix in `scripts/test_make_tasks.py`, test only:
   (i) Re-read `scripts/make_tasks.py:190` and every `patch.dict(os.environ,
   …, clear=True)` in the test file at HEAD (at `93a5d1f`: `:54`, `:62`,
   `:80`, `:88`, `:169`, `:245`, `:253`, `:292`, and the CI cases at
   `:406-432`). (ii) Red: at HEAD, `python -B scripts/test_make_tasks.py` on
   the Windows laptop through `~/.agents/skills/available-dev-hosts/scripts/run-on-host
   --need windows --with-git` (native, never WSL), output to a scratch log,
   exit status captured first: exit 1 with `RuntimeError: Could not determine
   home directory.` errors. (iii) Add one helper that returns the subset of
   `os.environ` holding `HOME`, `USERPROFILE`, `HOMEDRIVE` and `HOMEPATH`
   (each only when present), merge it into every cleared environment that
   reaches `make_tasks.main`, and add `test_cleared_environment_keeps_home`.
   (iv) Green: the same command on the Windows laptop, exit 0; `python3 -B
   scripts/test_make_tasks.py` on this macOS machine, exit 0. (v) Plant P58,
   on a scratch copy: the helper returns `{}`; `test_cleared_environment_keeps_home`
   fails on this macOS machine with a `FAIL` naming the missing variable, and
   on the Windows laptop the `Path.home()` errors return. (vi) `git diff --
   scripts/test_make_tasks.py` changes only the helper, its uses and the new
   test.

Exit criterion: the CHANGELOG entry names both helpers, `ResourceError`,
`StdioWithLimits`, the lift, the value cap, V54's error-kind changes and every
behaviour ruled; the comments and annotations read back. *Added 2026-12-20:*
and V64's red and green seen on the Windows laptop, P58 caught.

*Amended 2026-12-15 (V57).* After this phase, 0025's Phases 1 to 3 run under
0025's PLAN; 0025's Phase 3 adds its Added item (`RedactMeta`,
`RedactedMeta`) to the `[0.2.0]` entry step 2 wrote. Phase 5 waits for them.

*Amended 2026-12-19 (V62).* 0025's Phase 0 (read-only probes in a scratch clone
of the committed `HEAD`) may run while this phase is under way. This phase
writes no 0025 file; Phase 0 writes no file in the tree. No tree file is shared:
`docs/README.md` is written by this phase only, and 0025's record entry for
Phase 0 goes in after this phase is committed. *(Note, 2026-12-20: overtaken.
The owner's "Switch to v0.2.0 (Recommended)" drives the records side by side,
and 0025's Phase 0 entry is recorded now, in a records-only pass; it changes
no file this phase writes except the 0019, 0024, 0025 and 0027 records and
their `docs/README.md` rows, which are record edits.)* This phase's `docs-check` and
`markdownlint` runs go through `run-heavy` as before; Phase 0 starts no heavy
run. 0025's Phase 1 still waits for this phase's commit.

### Phase 5: local gates and staging for the owner's commit

1. On this macOS machine through `run-heavy`, one at a time: `make pre-add-check`,
   `make coverage-check` (every package at or above 80%), `make inventory-check`,
   `make generate-check`, `make docs-check`; then `make check-records` and
   `make markdownlint`. Exit 0 each.
2. `git diff --name-only 23c8bca` names only Scope files (V35) *(amended
   2026-12-15, V57: files in the union of this Scope and 0025's PLAN Scope;
   amended 2026-12-18, D3: `CLAUDE.md` is left out of the check as a separate
   owner commit)*; *amended 2026-12-20 (V35; 0027 N13, verbatim "Skip the pin
   commit by SHA (Recommended)"):* with P the 0027 pin commit (*P is
   `cd63491`, committed 2026-12-20*),
   `git diff --name-only 23c8bca P^` and `git diff --name-only P <candidate>`
   each name only files in that union (`CLAUDE.md` left out), and
   `git diff --name-only P^ P` equals 0027's commit list (its PLAN's step 9).
   *Amended 2026-12-21 (owner, verbatim: "Admit sibling records (Recommended)"):* the record pairs of 0019, 0026
   and 0027 (`docs/decisions/00{19,26,27}-{MADR,PLAN}-*.md`) count as in-scope records for this check in every
   range; no code, test, script or profile file is admitted by this line.
   ~~How 0019's Phase 6 commit is treated is 0019's row L13, written in here by
   amendment once ruled.~~ *Amended 2026-12-20 (0019 L13, verbatim: "Skip it by
   SHA, like the pin commit (Recommended)"):* with Q 0019's Phase 6 commit
   (*Q is `4effb5c`, committed 2026-12-20*) (it
   lands after Phase 4 and before P; `git merge-base --is-ancestor Q P` exits
   0), the check runs three ranges, `git diff --name-only 23c8bca Q^`,
   `git diff --name-only Q P^` and `git diff --name-only P <candidate>`, each
   naming only files in that union (`CLAUDE.md` left out); `git diff
   --name-only Q^ Q` equals 0019 Phase 6's staged list (`mcp/middleware_bridge.go`,
   `mcp/ping_params_test.go`, `tools/test-inventory.json`, the two 0019
   records and `docs/README.md`); and `git diff --name-only P^ P` equals
   0027's list. Plant P59, run before the check: a scratch name list
   for the range after P with `scripts/prepare.py` added is reported as outside
   Scope, and a scratch list for P with one extra path is reported as unequal
   to 0027's list; *plant P60 (added 2026-12-20), also run before the check:* a
   scratch check with Q left out of the skip (the two ranges `23c8bca P^` and
   `P <candidate>` only) reports `mcp/middleware_bridge.go` and
   `mcp/ping_params_test.go` as outside Scope; a scratch list for the range
   `Q P^` with `scripts/prepare.py` added is reported as outside Scope; a
   scratch list for Q with one extra path (`mcp/dispatch.go`) is reported as
   unequal to 0019's list;
   *Amended 2026-12-21, recorded after the tag push (owner ruling, verbatim: "Skip F; record after tag push (Recommended)"):* the red-CI fix commit F (`bc047aa`, "fix(setup-ci-npm): install pinned npm into the resolved npm's prefix") is skipped by SHA like P and Q; the ranges become `23c8bca Q^`, `Q P^`, `P F^` and `F <candidate>` (empty when the candidate is F, as it was); `git diff --name-only F^ F` equals F's 7-file list (`scripts/gate_common.py`, `scripts/make_tasks.py`, `scripts/test_make_tasks.py`, and the 0027 and 0025 MADR and PLAN). It was recorded after the push so the certified candidate stayed F.
   `git diff 23c8bca -- go.mod go.sum cmd/mcpgen/go.mod cmd/mcpgen/go.sum` is
   empty (V26); V24's comparison repeated at the candidate, whose added names
   against Phase 0's HEAD output are exactly `mcp.ResourceError` and
   `transport.StdioWithLimits` *(amended 2026-12-15, V57: and
   `Server.RedactMeta` and `RedactedMeta`, four names; two under 0025 H34's
   fallback)*. Plant P47, run before this comparison: a scratch copy of the
   comparison's expected set holding only `ResourceError` and
   `StdioWithLimits`, run over the joint candidate's output, reports
   `RedactMeta` and `RedactedMeta` as unexpected. 0025's plant P16 runs here
   too.
3. Stage by path. The owner commits (`git commit --no-edit`).

This phase is 0025's Phase 4 (V57); its gates include 0025's tests.

Exit criterion: all gates exit 0; staged set equals Scope (*amended
2026-12-15:* lies within both Scope lists); P47 caught (*added 2026-12-20:*
and P59 and P60).

### Phase 6: three-host gates and the `main` push (V39)

1. At the owner's commit C, from this macOS machine and unwrapped, run
   `make preflight` once (it queues its legs: this macOS machine through
   `run-heavy`, the Linux machine and the Windows laptop in native Windows
   through `run-on-host`). Nothing runs on WSL. Check: exit 0; exactly three
   legs; no log line naming `wsl` or `--distro` (V30). Plant P19: a scratch copy
   of the preflight log with one added `wsl` line, and one with a `--distro`
   line, are each flagged by the same check.
2. `make vuln-evidence` through `run-heavy`, exit 0.
3. ~~Write the line `refs/heads/main <C> refs/heads/main <origin/main SHA>` to a
   scratch file with the file tool, then `make verify-receipt` with that file on
   stdin, exit 0 and `accept refs/heads/main <C>`.~~ *Amended 2026-12-19 (V40,
   V41, V59, V60):* (i) `git rev-parse HEAD` equals C. (ii) The CHANGELOG's
   `## [0.2.0] - <date>` equals `git show -s --format=%cs <C>` (V41; a mismatch
   is V41's fix commit, and Phases 5 and 6 run again). Plant P21: the same
   comparison over a scratch CHANGELOG with another date reports the mismatch.
   (iii) The owner runs `git tag -a v0.2.0 <C>` with a message of their
   choosing, on an explicit ask; `HEAD` stays at C. (iv) Write one file, with
   the file tool, holding two lines: `refs/heads/main <C> refs/heads/main <origin/main SHA>`
   and `refs/tags/v0.2.0 <tag object SHA> refs/tags/v0.2.0 0000000000000000000000000000000000000000`;
   `make verify-receipt` with that file on stdin: exit 0 and the two lines
   `accept refs/heads/main <C>` and `accept refs/tags/v0.2.0 <C>` (one run: the
   evidence is single use, V40). Plant P20, run before this step: the same
   command fed the line of a commit with no receipt exits 1 naming the missing
   receipt. Plant P53: in a scratch clone with a fabricated receipt and
   evidence, `verify-receipt` for the `main` line and then, in a second run, for
   the tag line exits 1 on the second naming "already consumed".
4. Run the global pre-push disclosure guard over the outgoing commits (V38),
   fed its ref line from a file *(amended 2026-12-19: once for the `main` line
   and once for the tag line; the global pre-push hook runs it again at each
   push)*.
5. ~~The owner pushes `main` on an explicit ask, within the hour of steps 1 and 2
   (V39); past the hour, steps 1 to 3 repeat. The `verify` run of C is green; a
   red run, or a red preflight, is V41: a fix commit, then Phases 5 and 6 again.~~
   *Amended 2026-12-19 (V39, V59, V60, V61):* the owner pushes `main` on an
   explicit ask, inside the hour that starts when steps 1 and 2 finish (read the
   preflight and evidence `completed_at` in the log); past the hour, steps 1 to
   4 repeat. A rejected push, a fix commit or any change of C voids this run
   (V60): the owner deletes the unpushed local tag on an explicit ask, and
   Phases 5 and 6 run again at the new commit. A red preflight or a red
   `verify` run is V41: a fix commit, then Phases 5 and 6 again. The tag push
   and its relation to the `verify` run are Phase 7 and ~~the open row V58~~
   row V58 (*ruled 2026-12-19*: "Tag waits for green verify (Recommended)").
   Because the tag waits for a green `verify` run of C (usually 30 to 37
   minutes, once 62), the owner pushes `main` as soon as steps 3 and 4 pass.

Exit criterion: certified three-leg receipt; ~~`verify-receipt` accepted C;
green `verify` run on C~~ *(amended 2026-12-19)* `verify-receipt` accepted both
the `main` line and the tag line of C in one run, P20, P21 and P53 caught, and
`main` pushed inside the hour.

### Phase 7: the tag push and its check (V40)

*Amended 2026-12-19 (V40):* this phase no longer gates; Phase 6 certified the
tag. Its former steps 1 to 4 are struck and replaced below.

1. ~~Before the tag: the CHANGELOG's `## [0.2.0] - <date>` equals
   `git show -s --format=%cs <C>` (V41); a mismatch is V41's fix commit, and
   Phases 5 and 6 run again. Plant P21: the same comparison over a scratch
   CHANGELOG with another date reports the mismatch.~~ Moved to Phase 6 step 3
   (ii).
2. ~~The owner runs `git tag -a v0.2.0 <C>` with a message of their choosing, on
   an explicit ask; `HEAD` stays at C.~~ Moved to Phase 6 step 3 (iii).
3. ~~`make preflight` again at C, three legs, checked as Phase 6 step 1;
   `make vuln-evidence` again; `make verify-receipt` fed, from a file, the line
   `refs/tags/v0.2.0 <tag object SHA> refs/tags/v0.2.0 0000000000000000000000000000000000000000`,
   exit 0 and `accept refs/tags/v0.2.0 <C>`; the disclosure guard.~~ Dropped:
   the one Phase 6 run certifies the tag (V40).
4. ~~The owner runs `git push origin v0.2.0` on an explicit ask, within the
   hour.~~ *Amended 2026-12-19 (V58 to V61):* (i) `git ls-remote origin
   refs/heads/main` prints C (V59). Plant P54: the same read against a scratch
   remote whose `main` holds another commit reports that it is not C. (ii)
   ~~*Open row V58:* whether the push waits for a green `verify` run of C; this
   step is not executable until the owner rules.~~ *Ruled 2026-12-19 (V58,
   verbatim: "Tag waits for green verify (Recommended)"):* `gh run list
   --workflow verify.yml --branch main --commit <C> --json
   databaseId,status,conclusion` shows the run of C `completed` with
   `conclusion` `success`; until then the tag push waits. A red run is V41 (no
   red commit is tagged; the unpushed tag is deleted per V60); a run neither
   green nor red is V63 (~~open; until it is ruled, such a run stops for the
   owner~~ *ruled 2026-12-19, verbatim: "One rerun if outside tests
   (Recommended)"*: read `gh run view <run-id> --json
   attempt,status,conclusion,jobs`; if no step of any job named `Pre-add check`,
   `Coverage check`, `Race` or `Conformance` has `conclusion` `failure` (the
   `summary` job's `Fail unless every required job succeeded` is ignored; a job
   that failed with no steps, a cancelled run, or a test step `cancelled` with
   no test-step `failure` all qualify), run one `gh run rerun <run-id> --failed`
   and read the run again at `attempt` 2; a failed step named in neither list
   stops for the owner; a test-step failure, or an `attempt` 2 that is not
   green, is red (V41) and no second rerun is issued). Plant P55: the same read
   over a scratch fixture whose run is `failure`, and one whose run is
   `in_progress`, each reports not green and the push is not asked for. Plant
   P56 (V63): a fixture whose `Race` step has `conclusion` `failure` is
   classified red and no rerun is issued. Plant P57 (V63): a fixture whose
   `attempt` 2 is `failure` is classified red and a second rerun is refused.
   (iii) The clock reads inside the hour of Phase 6
   steps 1 and 2 (V61); past the hour, Phase 6 steps 1 and 2 run again
   (*amended 2026-12-19, V58: once*) and `verify-receipt` is fed the tag line
   alone; if the green run also misses that second hour, the phase stops for
   the owner. (iv) The owner runs `git push origin v0.2.0` on an explicit ask.
5. Check (V29): `git ls-remote --tags origin refs/tags/v0.2.0 'refs/tags/v0.2.0^{}'`
   prints two lines, and the `^{}` SHA equals C. Plant P16: the same read in a
   scratch repository with a lightweight tag prints one line. V32:
   `git tag -l 'fleet/*'` and `git ls-remote --tags origin 'refs/tags/fleet/*'`
   list only `fleet/v0.1.0`.

Exit criterion: the tag exists on origin, annotated, on the certified commit
*(amended 2026-12-19: with `main` at C on origin first (V59), P54 caught, and
row V58 ruled)* *(amended 2026-12-19, V58 ruled: and after a green `verify`
run of C; P55 caught)*.

### Phase 8: post-push proxy check

1. In an empty scratch module, with MADR V34's environment:
   `go list -m github.com/maccavelli/go-mcp-lib@v0.2.0` prints exactly
   `github.com/maccavelli/go-mcp-lib v0.2.0`; `go list -m -retracted -json` of it
   has no `Retracted` field; `go list -m -json github.com/maccavelli/go-mcp-lib@latest`
   names `v0.2.0` (one 300-second bounded wait and one more read if stale).
2. Plant P17: the same `go list -m` at `v0.9.9` fails at resolution and names
   `v0.9.9`.
3. Report to the coordinator that 0044 P5's prerequisite is met, with the tag
   and peeled SHAs.
4. *Added 2026-12-15 (V57; 0025 Phase 7 step 2):* in that module, a program
   calling `(*mcp.Server).RedactMeta` and `mcp.RedactedMeta` builds against
   `v0.2.0`.

Exit criterion: the three reads hold; P17 caught; step 4's program builds.

### Row-to-check map

| Row | Check | Phase |
| :--- | :--- | :--- |
| V01 | `TestOwnedPublicAPI`; P26; Phase 0 step 5 diff and Phase 5's comparison (exactly `ResourceError` and `StdioWithLimits` added; *amended 2026-12-15:* and 0025's `RedactMeta` and `RedactedMeta`) | 0, 2, 5 |
| V02, V06 | `TestImageResultOneBlock`, `TestImageResultShape` | 1 |
| V03 | `TestImageResultRejectsNonCanonicalBase64`; P6 | 1, 2 |
| V04 | `TestImageResultEmptyData`; P4 | 1, 2 |
| V05, V09 | `TestImageResultMIMEType`; P3, P9; Phase 0 probe (V09) | 0, 1, 2 |
| V07 | `TestImageResultOversizePerRequest`; `TestOverFrameResultFailsRequest` | 1, 3 |
| V08 | rows V44 to V52 | 3 |
| V10, V13, V18 | `TestResourceLinkResult`, `TestResourceLinkResultKeepsEveryField`; P1, P2 | 1, 2 |
| V11 | `TestResourceLinkResultSetsType`; P7 | 1, 2 |
| V12 | `TestResourceLinkResultRejectsBadURI`; P5 | 1, 2 |
| V14 | `TestResourceLinkResultMIMEType`; P23 | 1, 2 |
| V15 | `TestResourceLinkResultSize` | 1 |
| V16 | `TestResourceLinkResultSummary`; P8 | 1, 2 |
| V17 | `TestResultHelpersCallerMetaSurvives`; P14; repeat race | 1, 2 |
| V19 | P13 | 2 |
| V20 | existing FA29 and FA41 tests in `go test ./mcp` | 2 |
| V21 | the three V21 tests; P10 to P12; repeat race | 1, 2 |
| V22, V42 | `TestResourceErrorWire`, `TestResourceErrorKeepsHandlerMessage`; P24, P25, P44; Phase 0 legacy probe; repeat race | 0, 1, 2 |
| V23 | V24's comparison and V31's CHANGELOG read-back: the other records' additions ship unchanged | 0, 4, 5 |
| V43 | `TestResourceErrorURIInputs`; P27 | 1, 2 |
| V24 | Phase 0 step 5, repeated at the candidate; P18 | 0, 5 |
| V25, V26 | `git diff 23c8bca` of both modules' `go.mod` and `go.sum` empty; `go.mod` line 3 | 5, 7 |
| V27 | `TestOwnedPublicAPI`'s reachability walk; P13, P26 | 2, 3 |
| V33 | out of scope (0044's work); no check here | none |
| V28 | CHANGELOG Fixed entry; 0019 and FR40 annotations | 4 |
| V29, V32 | `ls-remote` reads; P16 | 7 |
| V30, V39 | preflight, `vuln-evidence`, `verify-receipt` for `main`; P19, P20; `verify` run | 6 |
| V40 | ~~the same for the tag~~ *(amended 2026-12-19)* one `verify-receipt` run over the `main` line and the tag line; P53; no second preflight | 6 |
| V58 | ~~open: the tag push and the `verify` run of C~~ *(ruled 2026-12-19)* the `gh run list` read of C's run (`completed`, `success`) before the tag push; the clock (V61, one repeat); P55 | 7 |
| V63 | ~~open~~ *(ruled 2026-12-19, "One rerun if outside tests (Recommended)")* a `verify` run neither green nor red: the `gh run view --json jobs` step-name read, at most one `gh run rerun --failed` when no test step failed; P56, P57 | 7 |
| V59 | `ls-remote` of `main` equals C before the tag push; P54 | 7 |
| V60 | `HEAD` equals C before the tag; a voided run starts Phases 5 and 6 again; the another-commit receipt test | 6 |
| V61 | the clock against Phase 6's log before the tag push; the age test | 7 |
| V62 | 0025 Phase 0 writes no tree file; `git status --porcelain` after it | 4 |
| V31, V41 | CHANGELOG read back; markdownlint; docs-check; the date check; P21 | 4, 5, ~~7~~ 6 (*amended 2026-12-19*) |
| V34 | proxy reads; P17 | 8 |
| V35 | `git diff --name-only 23c8bca` (*amended 2026-12-15:* against the union of both Scope lists; *amended 2026-12-18, D3:* `CLAUDE.md` excluded; *amended 2026-12-20, 0027 N13:* the ranges either side of the pin commit P, and P's own list equal to 0027's; P59; ~~0019's Phase 6 commit per 0019 L13 once ruled~~ *amended 2026-12-20, 0019 L13 ruled:* the three ranges around Q and P, Q's own list equal to 0019 Phase 6's, `Q` an ancestor of `P`; P60) | 5 |
| V64 | the Windows red and green of `scripts/test_make_tasks.py`; `test_cleared_environment_keeps_home`; P58 (added 2026-12-20) | 4 |
| V36 | run logs; `run-heavy --status` | 0, 2, 3, 6, 7 |
| V37 | `make coverage-check`, `make inventory-check`; P15 | 2, 3, 5 |
| V38 | disclosure guard | 6, 7 |
| V44 | `TestMessageBoundsKeepDefaults`, `TestMessageBoundSites`; P32 | 3 |
| V45 | `TestMessageBoundSites`, `TestLargeArgumentsFollowFrame`, `TestLargeJSONResultFollowsFrame`; P22, P28 to P30, P37 to P39; repeat race | 3 |
| V46 | `TestLargeResultsFollowFrame`, `TestOverFrameResultFailsRequest`, `TestMessageCeiling`; P31; repeat race | 3 |
| V47 | `TestReceiverOverFrameEndsSession`, `TestInboundOversizeClassified`; P33 | 3 |
| V48 | `TestDefaultFrameErrorKinds`, `TestOverFrameResultFailsRequest`; P34 (*amended 2026-12-19, D9:* `TestDefaultFrameErrorKinds`' over-frame result leg; P50, P51) | 3 |
| V49 | the regeneration commands and the `generate` receipt's `data.changed`; `make generate-check`; `make test MODULE=generator`; `make conformance`; P22, P37 | 3, 5 |
| V50 | `TestInboundValueBound`, `TestOutboundValueBound`; P35, P40; repeat race (*amended 2026-12-19, D9:* the result leg pins the code and the message; P50 to P52) | 3 |
| V51 | comments read back and compared | 4 |
| V52 | out of scope; V51's comment | 4 |
| V53 | `TestStdioWithLimits`, `TestNativeStreamOwnership`'s new case; P36; repeat race | 3 |
| V54 | `TestDefaultFrameErrorKinds`, `TestOutboundValueBound`; P41; Phase 0 kind probe; repeat race (*amended 2026-12-18, D8:* and `TestSubscriptionEndOverFrame` on stream and HTTP; P48, P49; *amended 2026-12-19, D9:* the result kind pinned with its code and message; P50 to P52) | 0, 3 |
| V55 | `TestResourceHandlerErrorsUnchanged`; P42, P43; Phase 0 legacy probe; repeat race | 0, 1, 2 |
| V56 | `TestResourceLinkResultSummaryOverBound`, `TestTextResultOverBoundPanics`; P45, P46; Phase 0 probe; the Phase 4 comments read back (added by D1) | 0, 1, 2, 4 |
| V57 | the landing order (Phase 5 waits for 0025's Phases 1 to 3); Phase 5 step 2's four-name comparison and the union scope check; P47; Phase 8 step 4 (added 2026-12-15) | 5, 8 |

## Verification

* Phase 2: `go test -count=1 ./mcp` exit 0 and the repeat-race runs exit 0 on two
  hosts.
* Phase 3: the generator commands with the expected drift, `data.changed` and
  exit codes; `make generate-check`, `make test MODULE=generator`,
  `make conformance` exit 0; the single-package runs (including `./transport`
  and `./internal/transporthandle`) and the repeat-race runs exit 0.
* Phase 5: `make pre-add-check`, `make coverage-check`, `make inventory-check`,
  `make generate-check`, `make docs-check`, `make check-records`,
  `make markdownlint` exit 0.
* Phase 6: `make preflight` exit 0 with three legs; `make vuln-evidence` and
  `make verify-receipt` exit 0; `verify` green on the candidate *(amended
  2026-12-19: `verify-receipt` exit 0 over the `main` line and the tag line in
  one run; `verify` per row V58)* *(amended 2026-12-19, V58 ruled: `verify`
  green on C before the tag push)*.
* Phases 7 and 8: ~~the second gate~~ *(amended 2026-12-19: the `main`-at-C read
  and the clock check)*, the `ls-remote` and proxy reads above.

## Rollback

* Before the push of `main`: the owner does not push; the build commit is
  reverted by the owner if it must leave `main`.
* After the push of `main`, before the tag: a revert commit on `main`; no tag.
  The generated files and the retained migration record revert with it.
* After the tag push: the tag is never moved or deleted (V29). A defect is fixed
  in `v0.2.1` under an amendment of this pair; if `v0.2.0` must not be used, that
  release's `go.mod` carries a `retract v0.2.0` directive with the reason.
* *Added 2026-12-15 (V57, 0025 H34):* if 0025's build stops and the owner
  invokes the fallback, any 0025 commit on `main` is reverted by the owner with
  a revert commit before Phase 5, and this PLAN's Phases 5 to 8 run with its
  two names.

## Completion Criteria

* [x] The MADR `accepted` (O5, O6, V53 and V54 ruled 2026-12-15).
* [x] Every decided row ~~V01 to V56~~ ~~V01 to V57~~ ~~V01 to V63~~ V01 to V64 (*amended 2026-12-20: V64*; *amended
  2026-12-15; amended 2026-12-19, text-only fix pass, owner ruling "Text-only fix,
  I re-check (Recommended)": V58 to V63 are decided rows of the MADR, and no
  row's decision changes*)
  checked or recorded out of scope with its reason.
* [x] ~~P1 to P46~~ ~~P1 to P47~~ ~~P1 to P49~~ ~~P1 to P52~~ ~~P1 to P54~~ ~~P1 to P55~~ ~~P1
  to P57~~ ~~P1 to P59~~ P1 to P60 (*amended 2026-12-20: P58 (V64), P59 (V35) and P60 (V35, 0019 L13)*; *amended 2026-12-15; amended 2026-12-18, D8; amended 2026-12-19, D9;
  amended 2026-12-19, D10: P53 and P54; amended 2026-12-19, V58 ruled: P55;
  amended 2026-12-19, V63 ruled: P56 and P57*)
  seen failing on scratch copies.
* [x] The generator gates passed with drift in `codecs.go` and
  `generated-manifest.json` only.
* [x] `make preflight` certified the candidate on three hosts; `verify` green.
* [x] `v0.2.0` annotated on origin, peeled to the certified commit, ~~after the
  second gate~~ *(amended 2026-12-19, D10: after the one certification, with
  row V58 ruled)*.
* [x] The proxy resolves `v0.2.0` and `@latest` names it.
* [x] The findings reported to the coordinator.
* [x] This PLAN's status `complete`.

## Execution Record

~~Not started. No phase has run.~~ Phase 0 pass 1 ran on 2026-12-15 (below).

Record pass 1, 2026-12-15, at `23c8bca` (`main` equal to `origin/main`,
clean), read-only: file reads, `git log`, `git show`, `git diff`, `git tag`,
`git ls-files`, and `python3 scripts/check_records.py --next` (`0024`).

Record pass 2, 2026-12-15, at `23c8bca`, records only, nothing staged. The
owner's rulings on O1 to O4 and on the push gates were written in as rows
(V04, V05, V08, V14, V22, V28, V30, V39, V40), with V41 to V52 added and V01,
V09, V24, V31, V35 and V36 updated; O5 and O6 were opened inside the O2 ruling.
The phases were renumbered: Phase 3 (generator and codec) is new, so the docs,
local-gates, three-host, tag and proxy phases are now 4 to 8. Probes P-a to P-g
ran as throwaway tests in a scratch clone of `23c8bca` (single packages, this
macOS machine), each `go test` exit 0, results in the MADR. The clone's
existing `./mcp`, `./mcp/internal/sdkbridge`, `./internal/contracttest`,
`./codec` and `./internal/validation` tests passed (exit 0) with P-c's changes.
`docs/README.md`'s 0023 MADR row was corrected from `proposed` to `accepted`,
matching that file. `python3 scripts/check_records.py --check-all` exited 0;
`npx --offline --yes markdownlint-cli2@0.23.2` over this pair and
`docs/README.md` exited 1 on the first run (MD038, a code span with a leading
space, three times in the MADR), and 0 after the fix.

Record pass 3, 2026-12-15, at `23c8bca`, records only, nothing staged. The
owner's rulings on O5 ("Frame + fixed 64 MiB (Recommended)"), O6 ("Cap JSON
values per frame (Recommended)"), the stdio constructor ("Stdio constructor
with Limits (Recommended)") and the error kinds ("Both ErrResourceLimit
(Recommended)") were written in as rows V44, V50, V53 and V54; V55 was added;
V01, V20, V24, V27, V31, V35, V36, V42, V45, V48, V49 and V51 were updated, and
O5's and O6's costs and premise were corrected from the record review's probes
(MADR P-h to P-l, run by the review in scratch clones of `23c8bca`; their logs
were read, nothing was re-run). Phase 3 now carries the value cap, the error
kinds and `StdioWithLimits`; plants P36 to P44 were added and P22 names its
call. No row is open. The call sites were re-keyed by enclosing function with a
scratch script: 43 codec calls plus `DuplicateNames`'s `scanRaw` call. A scratch
script compared the MADR's state-table rows with this map: every row is mapped;
a planted rename in a scratch copy of this PLAN was reported as a FAIL line.
`python3 scripts/check_records.py --check-all` and markdownlint over this pair
were run after the edit (results in the hand-back to the coordinator).

### Phase 0, pass 1 (2026-12-15)

At `257307e` on `main`, clean tree. Nothing in the tree was changed except this
entry; the probes and the plant ran in scratch clones of `257307e` and `v0.1.0`
on this macOS machine. Verdict: ~~**stopped before Phase 1** on deviation D1
below~~ *(2026-12-15: D1 ruled and resolved; exit criterion met, see the end of
this pass).* Every other Phase 0 check held.

Step 1. `git status --porcelain` was empty. `git log --name-only
origin/main..main` lists one commit, `257307e`, which touches only this pair
and `docs/README.md`. `git diff --stat 23c8bca HEAD` names only those three
files, so every cited source line at HEAD is the line at `23c8bca`. Each
Grounding Reference citation was read at HEAD against what the MADR says of
it: 125 citations, 125 HELD, 0 MOVED, 0 CHANGED. The MADR's further grounding
facts were re-checked, 20 in all, each HELD: `mcp/results.go:35,58`,
`internal/transporthandle/policy.go:36`, `codec/codec.go:17`,
`mcp/errors.go:89-103`, `mcp/fulfillment.go:151-152`,
`scripts/cicd_receipt.py:372`, 0002 REPORT `:191-204`, 0002 PLAN `:1396` (and
no `SA07` test in the module), the schema's `ImageContent` and `ResourceLink`
definitions, `v0.1.0`'s `mcp/results.go`, 30 commits in `v0.1.0..23c8bca`,
`protocol/codecs.go` and `codec/` unchanged since `v0.1.0`, the `go.mod` diff
since `v0.1.0`, the 43 codec calls plus `DuplicateNames`'s `scanRaw` call (a
line scan of the root module's production files finds 45 `DefaultBounds()`
occurrences: the definition, `DuplicateNames` and the 43 calls), no
`codec.Bounds` literal outside `codec`, no `FrameBytes()` getter, and
`CHANGELOG.md:14-26,17-84`. One asserted fact does not hold for every input;
that is D1. magictools: every citation holds at `36010d3`. Its `main` has since
moved to `8418c2a` (0044 record pass 4): rows A1, A20, M12, K1, M10, M15,
Appendix A.5 and 0046 Y7 are byte-identical; F7, section 10, A.4, A6 and M9
gained dated annotations and rows G4 and G5 were added, each stating this
MADR's rulings (O2, O3, V47, V52 to V54). None changes a row here.

Step 2. `git tag -n1 --list` lists `fleet/v0.1.0` and `v0.1.0`;
`git ls-remote --tags origin` lists the same two, both on `e63626a`;
`git cat-file -t v0.1.0` prints `commit`. Held.

Step 3. `go test -count=1 -run
'TestImageResult|TestResourceLinkResult|TestOwnedPublicAPI' -v ./mcp`, run in a
scratch clone of `257307e` (source identical to the tree's): exit 0.
`TestOwnedPublicAPI`, `TestImageResultOneBlock`,
`TestImageResultOversizePerRequest` (stream, http) and `TestResourceLinkResult`
pass.

Step 4. P-a to P-g were not repeated: HEAD's source equals `23c8bca`'s. The
remaining probes were throwaway tests in the scratch clone (`go test -count=1
-v -run TestP0 ./mcp`, exit 0):

* V09: `ResourceLinkResult` with invalid UTF-8 in `name` (and, beyond the
  step, in `title` and in `description`): nil result, `ErrProtocol`, message
  `mcp: protocol error: resource link rejected`. Matches V09.
* V42 and V55: P-f's three cases on a legacy-era session (raw stream,
  `2025-11-25` initialize), `resources/read` of a template resource. Plain
  error: `{"code":-32603,"message":"mcp: tool call error: resource handler failed"}`.
  `TypedError` of kind `ErrProtocol`: `-32602`, the same message, no `data`. The
  same with a go-sdk `jsonrpc.Error` cause carrying `{"uri":…}`: `-32602`, the
  same message, `"data":{"uri":"file:///t/jsonrpc-data"}`. A raw modern-era run
  of the same three gave byte-identical errors. Matches P-f and V55.
* V54, default frame on both ends:
  * A 5 MiB tool result. The server fails first: `ImageResult` of 5,242,880
    base64 characters returns `ErrProtocol` "image content rejected", and
    `JSONResult` of a 5 MiB string `ErrProtocol` "JSON result value rejected".
    The client gets `ErrToolCall` `mcp: tool call error: request failed` with
    a `-32602` cause (raw wire reply:
    `{"code":-32602,"message":"mcp: protocol error: image content rejected"}`),
    on stream and HTTP JSON; the next call succeeds. Matches step 4's
    expectation.
  * A 5 MiB elicitation message, on a legacy session whose client declares
    elicitation (a modern session refuses server requests): `Elicit` returns
    `ErrToolCall` `mcp: tool call error: elicit`, with `transport.ErrLimit` and
    a `-32005` cause in its chain; nothing reached the client, and the tool
    call completed. Matches V54's "today `ErrToolCall` 'elicit'".
  * A 5 MiB subscription-end `reason`: `EndSubscription` returns `ErrProtocol`
    `mcp: protocol error: cancellation parameters rejected`. The 4 MiB codec
    bound in `cloneValue` (`mcp/subscriptions.go:309-311`) fails before the
    emission at `:347-351` is reached. This is the shape P-k showed for
    progress (`ErrProtocol` at `23c8bca`, the emission branch's kind once
    lifted); V54's "today `ErrTransport`" names the kind of that emission
    branch, which the lift exposes. Consistent with V54; no row changes.

Step 5. `go doc -all` of `./mcp`, `./protocol`, `./transport` and `./codec` in
scratch clones of `v0.1.0` and `257307e`, each exit 0, then `git diff
--no-index -U0` per package; each diff was read in full. Removed or changed
declaration lines: none. Added: `mcp.ImageResult` and `mcp.ResourceLinkResult`
with their comments, two comment lines on `ClientSession.Capabilities`, and
the `transport.Limits` comment; `protocol` and `codec` are identical. The HEAD
output is kept in the session's scratch directory; Phase 5 regenerates it from
`257307e` if that is gone. Plant P18: in a scratch clone of `257307e` with
`mcp.ErrorResult` deleted, the same comparison listed
`-func ErrorResult(message string) *p.CallToolResult` and its two comment
lines as removed. Caught.

Step 6. `run-heavy --status`: queue depth 0, nothing running or waiting.
`pick-host --probe-only --no-wsl`: this macOS machine, the Linux machine and
the Windows laptop each probe ok, with queue depth 0 and no Go jobs. Phase 0
needed no heavy run.

**Deviation D1 (2026-12-15), open; stop rule.** An extra probe of the
grounding fact "`textBlock` replaces invalid UTF-8 with U+FFFD and cannot fail"
(`mcp/results.go:66-74`): `mcp.TextResult` of a 5,242,880-byte string, and
`ResourceLinkResult` with a summary of that size, both panic in `textBlock`
(`json: cannot marshal from Go protocol.TextContent: codec: offset 0: frame is
5242905 bytes; limit is 4194304`), the panic its comment calls unreachable. In
a live tool handler the panic is recovered as FA07's `isError` result ("tool
handler panicked; the failure was recorded by the server", diagnostic
`tool-panic`), and the session survives. So the fact holds only for a text
under the in-process bound (4 MiB at HEAD, 64 MiB once V44 lifts it). It
contradicts the grounding fact and V46's outcome that over the hard cap
"construction or encoding fails … (`ErrProtocol` from the helpers …)": for
`ResourceLinkResult`'s summary it is a panic, and `TextResult` and
`ErrorResult` return no error at all. No state-table row covers an oversized
summary or text (V16 covers empty, invalid UTF-8 and a digest). Pre-existing:
`textBlock` is the same at `v0.1.0`. ~~Decision: none yet; put to the owner
through the coordinator before Phase 1.~~ Nothing was changed for it.

**Deviation D1, ruling and resolution (2026-12-15).** The owner, through the
coordinator, verbatim: "Error where possible (Recommended)". Resolution,
records only (no code in Phase 0):

* MADR: an amendment "Phase 0 deviation D1, 2026-12-15" quotes the ruling;
  the grounding fact "cannot fail" is struck through and corrected; row V56 is
  added as decided (`ResourceLinkResult` returns nil and `ErrProtocol` when its
  summary block exceeds the bound; `TextResult` and `ErrorResult` keep the
  panic, documented with its FA07 recovery; the bound is 4 MiB until V44 and
  the 64 MiB ceiling after it); V46's outcome is corrected to agree; V16, V31
  and V36 point to V56. Status stays `accepted`.
* This PLAN: V56 in the Goal, the Scope (`mcp/results.go`, the helpers' test
  file), Phase 1 (its two tests, one red and one a characterization), Phase 2
  (the code, plants P45 and P46), Phase 4 (the `TextResult` and `ErrorResult`
  comments), the row-to-check map and the Completion Criteria (V01 to V56, P1
  to P46). V56's tests are not repeated under `-race -count=50` (V36).
* The scratch map check (state-table rows against the row-to-check map,
  plants defined and cited) was re-run over this pair after the edit; its
  result is in the hand-back to the coordinator.

Phase 0 exit criterion: ~~not met while D1 is open~~ met, 2026-12-15, with D1
resolved. Drift, the probe results and the API diff are recorded; P18 was
caught.

### Amendment: 0025 folds into `v0.2.0` (2026-12-15)

Records only, at `9873368`, nothing staged; no phase ran. The owner ruled
0025 H26, verbatim: "Fold into v0.2.0 (Recommended)", and re-accepted this
pair with the amendment, verbatim: "Accept all, commit (Recommended)", given
subject to a final delta check after this record pass. Phase 1 and Phase 2
ran on 2026-12-18 (below). Phase 3 has not started.

* MADR: row V57 added (landing order, shared files, fallback); V01, V24, V29,
  V31 and V35 and the Decision Drivers annotated, dated; a second amendment
  section records the ruling and the re-acceptance. Status stays `accepted`.
* This PLAN: the Scope (0025's files and the shared-file order), the
  Prerequisites, Phase 0 step 5, a note after Phase 4, Phase 5 step 2 (four
  names, the union scope check, plant P47), Phase 8 step 4, the row-to-check
  map (V01, V35, V57), the Rollback and the Completion Criteria (V01 to V57,
  P1 to P47).
* A scratch checker compared the MADR's state table with this map and the
  plants defined with the plants cited (results in the hand-back to the
  coordinator).

### Phase 1 (2026-12-18)

Red-first tests against unmodified production code, except
`mcp/resource_error_test.go`, whose red was observed in a scratch clone with a
stub `ResourceError` that returns a plain error. The file landed with Phase 2.
V21 did not stop the phase.

| Test | Result |
| :--- | :--- |
| `TestImageResultShape` | green, characterization |
| `TestImageResultRejectsNonCanonicalBase64` | green, characterization |
| `TestImageResultEmptyData` | red: empty data accepted |
| `TestImageResultMIMEType` | red: empty, `image/`, `png` and `text/plain` accepted; `invalid-utf8` is `ErrProtocol` but the message does not name `mimeType` |
| `TestResourceLinkResultKeepsEveryField` | green. The in-process `additional` case passes. On the live pair the known fields arrive; `Additional` does not |
| `TestResourceLinkResultSetsType` | green, characterization |
| `TestResourceLinkResultRejectsBadURI` | green, characterization |
| `TestResourceLinkResultMIMEType` | red: empty, `image/` and bare `png` accepted |
| `TestResourceLinkResultSize` | green, characterization |
| `TestResourceLinkResultSummary` | green, characterization |
| `TestResultHelpersCallerMetaSurvives` | green, characterization |
| `TestResourceLinkResultSummaryOverBound` | red: recovered panic, frame 67108865 against the 4194304 limit; not `ErrProtocol` |
| `TestTextResultOverBoundPanics` | green, characterization |
| `TestCallToolParamsMetaRoundTrip` | green |
| `TestToolWrapperHidesMetaKey` | green. Middleware `Parameters()` still held the grant on both calls |
| `TestToolProgressReachesClient` | green, string and integer tokens |
| `TestResourceErrorWire`, `TestResourceErrorKeepsHandlerMessage`, `TestResourceErrorURIInputs` | red in the scratch clone: `-32603`, `mcp: tool call error: resource handler failed`, no `data`. The tool case was an `isError` result, not a JSON-RPC error |
| `TestResourceHandlerErrorsUnchanged` | green on modern and legacy stream |

### Phase 2 (2026-12-18)

`go test -count=1 ./mcp` exit 0. Plants P1 to P14, P23 to P27 and P42 to P46
were each seen failing in a scratch copy. P15, a scratch inventory naming
`TestDoesNotExist`, failed the unit leaf's inventory accounting
(`missing required passing test`). Repeat race, `GOMAXPROCS=2`, `-race -count=50`,
on this macOS machine through `run-heavy` (exit 0, 85.762s) and on the Linux
machine through `run-on-host` (exit 0, 179.045s). The diff names only Scope files
plus `tools/test-inventory.json`.

### Phase 3 (2026-12-18), deviation D2 ruled

*Amended 2026-12-18.* The owner ruled D2 and the unfinished V54 pins, verbatim:
"option 1 for both". `schema.normalize`'s two codec calls are message-path and
take `validation.MessageBounds()`. `TestElicitOverFrame` and
`TestSubscriptionEndOverFrame` are the pins named in the MADR amendment of the
same date. Step 1's library-owned label for `mcp/schema.go:220,234` is corrected
by that amendment; the lines are not rewritten here.

### Phase 3 (2026-12-18), incomplete; deviation D2 open

Red-first tests against unmodified `478b2e5`, except tests that name
`MessageBounds` or `StdioWithLimits`, which were red in a scratch clone with
those stubs. Production code then landed for the message bound, the generator
publication, the value cap and `StdioWithLimits`. Phase 3 has not exited.

| Test | On unmodified `478b2e5` |
| :--- | :--- |
| `TestMessageBoundSites` | red: message-path calls still pass `codec.DefaultBounds()` |
| `TestMessageCeiling` | red: a 5 MiB value is rejected at construction |
| `TestLargeJSONResultFollowsFrame` | red: same rejection |
| `TestLargeResultsFollowFrame` | red: the 5 MiB and 20 MiB results are not delivered |
| `TestLargeArgumentsFollowFrame` | red: `ErrProtocol` `tool arguments rejected` |
| `TestReceiverOverFrameEndsSession` | red: the client session does not end |
| `TestDefaultFrameErrorKinds` | red: arguments and progress are `ErrProtocol` with the codec error in the chain |
| `TestOutboundValueBound` | red: `ErrProtocol` `tool arguments rejected` |
| `TestInboundValueBound` | red: `limits.raw` returns nil |
| `TestMessageBoundsKeepDefaults` | red: frame is 4,194,304 |
| `TestStdioWithLimits` `nil-limits`, `default-unchanged` | green |
| `TestStdioWithLimits` `invalid`, `frame-raised` | red: the stub ignores `Limits`; frame-raised returned 61 bytes |
| `TestOverFrameResultFailsRequest` | green, characterization |

Generator, each command alone through `run-heavy`: `mcpgen check` exit 1,
drift exactly `codecs.go` and `generated-manifest.json`, six compile reports
passed; the migration was archived as `tools/r2-candidate-migration-pre-0024.json`
and replaced; `mcpgen generate` exit 0, `data.changed` those two files, published
SHA-256 equal to `proposed-sha256`; `make generate-check` exit 0.

After that publication, the tests above except `TestLargeArgumentsFollowFrame`
are green on the working tree. `TestLargeArgumentsFollowFrame` stays red:
`schema.normalize` (`mcp/schema.go:220,234`) still unmarshals and marshals the
live tool arguments with `codec.DefaultBounds()`, so a 5 MiB argument is
rejected as an input-schema failure before the handler. Step 1 classifies those
two calls as library-owned. V45 says server tool arguments follow the frame.
Those two statements disagree. Deviation D2: no change to `schema.go` until the
pair is amended and the amendment is approved.

Not yet run: plants P22 and P28 to P41, the inventory leaf, `make conformance`,
and the repeat race. `TestDefaultFrameErrorKinds` pins arguments, prompt and
progress. It does not yet pin elicitation or subscription-end: a legacy-only
`ProtocolVersions` list is rejected, and a modern HTTP session has no
server-to-client stream for a progress notification (`stream not connected`).

D2 ruling applied the same day. `schema.normalize` takes `validation.MessageBounds()`.
`go test -count=1 -run 'TestLargeArgumentsFollowFrame|TestElicitOverFrame|TestSubscriptionEndOverFrame|TestMessageBoundSites' ./mcp`
exit 0. Elicitation is a raw legacy peer on a stream. Subscription-end is an
active listen. HTTP JSON still pins only the client-originated kinds.

### Phase 3 deviation D3 (2026-12-18): pushed before exit, CI red, scope

Found at `ee7a367` (`main` equal to `origin/main`), records first, before any
code in pass 2.

* The push. `ee7a367` was committed at 13:05:26 and `refs/remotes/origin/main`
  moved from `23c8bca` to `ee7a367` "by push" at 13:05:38 (`git reflog show
  refs/remotes/origin/main`): six commits, `257307e` to `ee7a367`, including
  `478b2e5` (Phases 1 and 2), `573ac17` (`CLAUDE.md`) and `ee7a367` (Phase 3
  steps 3 to 9). No V30 or V39 gate ran: the local receipt store holds receipts
  for `3f66ba2` and `c070de7` only. Phase 3 had not exited (pass 1 above: plants,
  inventory, `make conformance` and the repeat race not run). This PLAN assumed
  one candidate commit at Phase 5 and one gated push at Phase 6.
* CI. `verify` run 50367551196 on `ee7a367` is red. Native linux and
  conformance are green. **Failure A**, Windows native and race:
  `TestMessageBoundSites` keys carry backslash paths (`mcp\peer_results.go …`),
  so every reviewed key is reported missing and every scanned key unreviewed;
  the same failure is nested in `cmd/mcpgen` `TestRepairA11ActualProduct`,
  whose runtime pre-add runs the root module's tests in its candidate copy.
  **Failure B**, race on linux and darwin: `TestDefaultFrameErrorKinds/stream`
  and `/http-json` fail with `mcp: cancelled: operation cancelled … context
  deadline exceeded`; `pinDefaultKinds` (`mcp/message_bound_live_test.go:300`)
  shares one 20-second wall-clock deadline across seven sequential multi-MiB
  calls, and under `-race` the subtests took 21.88 s and 22.23 s. The native
  darwin job concluded no step: its annotation reads "The hosted runner lost
  communication with the server", raised during "Prepare pinned tools,
  dependencies and the conformance runner", before any repository test ran; a
  runner fault, not a code fault. CI was not re-run.
* The tree. One uncommitted line, `rel = filepath.ToSlash(rel)` at
  `mcp/message_bound_test.go:86`, left by a session the owner stopped. It aims
  at Failure A and had not been run on Windows.
* Scope. `git diff --name-only 23c8bca HEAD` names files no Scope line names:
  `CLAUDE.md`, `cmd/mcpgen/candidate_runtime_test.go`,
  `mcp/message_bound_live_test.go`, `mcp/subscriptions_test.go` (and
  `mcp/schema.go`, which is D4's item 7, below).

The owner's rulings, 2026-12-18, verbatim:

1. Red main: "Fix, commit, hold push to P6 (Recommended)": "Fix both failures
   in 0024 Phase 3, commit locally, and push only at 0024 Phase 6's three-host
   preflight, as 0024 V39 asks."
2. The deadline: "consumerDeadline(t) per call (Recommended)": "Use the
   existing helper (consumer_server_test.go:23), which derives its limit from
   the test binary's own deadline as a hang guard, never a speed assertion.
   ... Then the repeat race run (-race -count=50 GOMAXPROCS=2) on this Mac and
   the Linux machine."
3. Scope: "Add 3 test files; CLAUDE.md apart (Recommended)": "A dated 0024
   deviation adds the three test files to Phase 3's Scope. CLAUDE.md (the
   branch-gates wording, 573ac17) is recorded as a separate owner commit
   outside the scope check."
4. Push practice: "Commit per phase; push at P6 (Recommended)": "Each phase
   commits locally on your word; one push at 0024 Phase 6 after the three-host
   preflight, then the tag on your word that turn. Matches 0024 V39."
5. Then: "yes proceed" to start this phase's pass 2.

Resolution:

* Failure A: the `ToSlash` line is kept and recorded as Phase 3 work.
  `cmd/mcpgen` needs no change of its own: its failure is the same test run
  inside its candidate copy, which is assembled from the tree.
* Failure B: `pinDefaultKinds` takes a fresh `consumerDeadline(t)` for each
  call; no wall-clock deadline decides it. The V36 repeat race follows.
* Scope: the three test files are added (Scope, above). `CLAUDE.md` is
  recorded as a separate owner commit and left out of the V35 check (Scope,
  Phase 5 step 2, the row-to-check map; MADR amendment D3).
* Commits: each phase commits locally on the owner's word; `main` is pushed
  once, at Phase 6, behind V39; the tag follows at Phase 7 on the owner's word
  in that turn. `origin/main` stays red until then.

### Phase 3 deviation D4 (2026-12-18), ~~open~~ ruled: tests short of their rows

Found in pass 2 by reading each Phase 3 test against the check its MADR row
names, before plants or repeat runs. Phase 3's exit criterion ("V44 to V50,
V53 and V54 tested") cannot be met by the tests as built. ~~Nothing was changed
for these items; they wait for the owner's ruling.~~ *Ruled 2026-12-18; see
"D4 ruling" after the list.*

1. V50 inbound, `TestInboundValueBound`
   (`internal/transporthandle/value_bound_test.go:9-20`). The row asks for
   2,097,152 values accepted and 2,097,153 refused, by count and not by size,
   at a 16 MiB frame, on stream and HTTP, the refusal `transport.ErrLimit`, and
   a 12.5 MB string accepted. The test calls `limits.raw` directly with one
   over-cap array: no accepted case at the cap, no transport, no string case.
2. V50 outbound, `TestOutboundValueBound`
   (`mcp/message_bound_live_test.go:405-420`). The row asks for a tool result
   of 2,097,153 values failing that call with the next call succeeding, and
   over-cap tool arguments failing with `ErrResourceLimit`, on stream and HTTP
   JSON. The test covers the arguments case on stream only.
3. V53, `TestStdioWithLimits` (`transport/stdio_limits_test.go:55-109`). The
   row's `default-unchanged` case (children on `Stdio()` and on
   `StdioWithLimits(&Limits{})`, a 5 MiB result failing that call and the next
   call succeeding) and `nil-limits` case ("behaves as `Stdio()` in the same
   case") only check that construction succeeds. `read-once` builds a second
   handle after the change and never observes the first handle's frame.
4. V45, `TestLargeJSONResultFollowsFrame` (`mcp/message_bound_test.go:50-60`).
   The row names a 5 MiB `JSONResult` and a 5 MiB typed `Out`; the test builds
   the `JSONResult` in process only, with no typed `Out` and no transport.
5. V48, `TestDefaultFrameErrorKinds`. The row asks for "a 4 MiB − 1 KiB result
   is delivered"; `pinDefaultKinds` sends 4 MiB − 8 KiB of arguments and
   receives `ok`.
6. V46, `TestLargeResultsFollowFrame`. The two-3-MiB-image case checks the
   block count, not the bytes ("the received bytes equal the sent"), and the
   pair, audio and blob cases run on stream at 16 MiB only, not at 64 MiB, on
   HTTP JSON or on HTTP SSE.
7. Scope: `mcp/schema.go` is changed by D2's ruling (the two `normalize`
   calls) but no Scope line names it.
8. V45's check keys each call by "enclosing function (with its receiver
   type)"; `scanCodecCalls` keys by function name without the receiver
   (`mcp/message_bound_test.go:107`). A scratch scan of the root module's
   production files found no function name that repeats across receivers in
   one file with a codec call, so no key merges today.
9. Wall-clock windows that decide a FAIL: `waitEnded`
   (`mcp/message_bound_live_test.go:374-383`, 3 seconds, used by
   `TestReceiverOverFrameEndsSession`) reports a session that ends after 3 s
   as not ended. `TestSubscriptionEndOverFrame` uses an emitter stub that
   returns `ErrLimit` for every body, so the 5 MiB reason is not what triggers
   the refusal.

**D4 ruling (2026-12-18).** The owner, verbatim: "Complete the six tests as
written (Recommended)": "A fresh builder writes the missing cases so each test
checks what its row says; adds mcp/schema.go to Scope under D2; adds the
receiver type to the V45 key; replaces the 3 s window. Then plants P22 and
P28–P41, conformance, the generator tests, the repeat race on the Mac and
Linux, and native Windows."

Resolution: items 1 to 6 are completed in the tests named, each to its row's
check; item 7 adds `mcp/schema.go` to the Scope (above); item 8 keys each call
by its receiver type and function; item 9's `waitEnded` waits on
`consumerDeadline(t)`, a hang guard, so no wall-clock window decides a FAIL.
The `TestSubscriptionEndOverFrame` stub (the second half of item 9) is not
named by the ruling and is left as it is, reported as a follow-up. No MADR row
changes. This is Phase 3's third build pass ("Phase 3, pass 3", below).

### Phase 3, pass 2 (2026-12-18), stopped on D4; Phase 3 has not exited

At `ee7a367`, the tree holding only the `ToSlash` line at the start. Records
first: D3 and D4 above, the Scope and Phase 5 amendments, the MADR amendment D3
and the `docs/README.md` rows; `make check-records markdownlint` exit 0 (61
files, 0 issues) before any code.

Re-ground. HEAD `ee7a367` equal to `origin/main`; the one uncommitted line as
briefed. The V54 sites have moved since the Scope was written, meaning intact:
`mcp/session.go` `:61-63` is now `:61-66` (send at `:61`, the `ErrLimit` branch
at `:63-65`) and `:91-92` is `:94-98`; `mcp/operations.go` `:292-293` is
`:294-298`; `mcp/subscriptions.go` `:347-351` is `:349-355`.
`validation.MessageBounds()` is at `internal/validation/bounds.go:10`, the value
cap `maxJSONValues = 2_097_152` at `internal/transporthandle/policy.go:65` and
`limits.raw` at `:67`, and `StdioWithLimits` at `transport/transport.go:33` and
`internal/transporthandle/stdio.go:59`. A scratch scope check of `git diff
--name-only 23c8bca` against this Scope named five files outside it; with the
D3 amendment, `mcp/schema.go` (D4 item 7) and `CLAUDE.md` excluded, it names
none.

Fix A. The `ToSlash` line is kept (`mcp/message_bound_test.go:86`). No POSIX red
is possible: `filepath.ToSlash` leaves `\` alone where `/` is the separator, and
the walk yields `/` paths there. A scratch copy on this macOS machine without
the line passed (`ok`, 0.633 s), so the driver that expects a red reported
`FAIL fixa-without-toslash`. On the Windows laptop in native Windows, through
`run-on-host --need windows`, in its scratch copy:
`go test -count=1 -run '^TestMessageBoundSites$' ./mcp` exit 0 with the line;
without it, exit 1, every reviewed key reported `FAIL sites: missing …` and every
scanned key `FAIL sites: unreviewed mcp\…` with backslash paths, the CI failure.
`cmd/mcpgen` needs no fix of its own (D3). `TestRepairA11ActualProduct` was not
re-run on Windows in this pass.

Fix B. `pinDefaultKinds` takes a fresh `consumerDeadline(t)` for each call and
for each `expectSurvives`; the 20-second context is gone. On the Linux machine
through `run-on-host --need linux --no-wsl --race`, `GOMAXPROCS=2`, `go test
-race -count=3 -run '^TestDefaultFrameErrorKinds$' ./mcp`: with the fix, exit 0
(178.414 s, about 59 s an iteration); with the old shared deadline restored in
the same scratch copy, exit 1 in all three iterations, `/stream` and
`/http-json` each failing with `mcp: cancelled: operation cancelled … context
deadline exceeded` (subtests 25.32 s to 27.82 s), the CI failure. On this macOS
machine, unraced: `go test -count=1 -run
'^(TestMessageBoundSites|TestDefaultFrameErrorKinds)$' ./mcp` exit 0.

Inventory (step 12). Fourteen Phase 3 tests were added to
`tools/test-inventory.json` under `runtime`: eleven in `mcp`
(`TestMessageBoundSites`, `TestMessageCeiling`,
`TestLargeJSONResultFollowsFrame`, `TestLargeResultsFollowFrame`,
`TestOverFrameResultFailsRequest`, `TestLargeArgumentsFollowFrame`,
`TestReceiverOverFrameEndsSession`, `TestDefaultFrameErrorKinds`,
`TestElicitOverFrame`, `TestOutboundValueBound`,
`TestSubscriptionEndOverFrame`), `TestMessageBoundsKeepDefaults`,
`TestInboundValueBound` and `TestStdioWithLimits`; the new case of
`TestNativeStreamOwnership` is a subtest of an existing entry. 486 entries,
no duplicate. `make inventory-check` through `run-heavy`, exit 0 ("55
obligations, 155 definitions, 21 methods, 89 scenarios; 2 test-inventory
modules match the gated modules").

Pre-add, partial: `gofmt -l` on both changed test files printed nothing;
`go vet ./mcp` exit 0; `golangci-lint run --config .golangci.yml ./mcp/...`
(2.15.0, the pinned version) exit 0, 0 issues. `make pre-add-check` was not run.

Not done in this pass, and why: plants P22 and P28 to P41, `make test
MODULE=generator`, `make conformance`, the V36 repeat race on this macOS machine
and the Linux machine, `TestRepairA11ActualProduct` and the race package set on
the Windows laptop, and `make pre-add-check`. D4 leaves six rows' tests short of
their checks; completing them changes `TestLargeResultsFollowFrame`,
`TestLargeJSONResultFollowsFrame`, `TestDefaultFrameErrorKinds`,
`TestOutboundValueBound`, `TestInboundValueBound` and `TestStdioWithLimits`,
which those plants and runs exercise, so running them now would be repeated in
full after the ruling. Nothing was staged, committed or pushed.

### Phase 3, pass 3 (2026-12-18)

The third build pass of Phase 3, under the D4 ruling (above). At `ee7a367`,
the tree holding pass 2's uncommitted changes as briefed (`docs/README.md`,
this pair, `mcp/message_bound_live_test.go`, `mcp/message_bound_test.go`,
`tools/test-inventory.json`). Records first: D4 marked ruled with the ruling
quoted, `mcp/schema.go` added to the Scope under D2, and one More Information
line in the MADR; `make check-records markdownlint` exit 0 (61 files, 0
issues) before any test was edited. No production file was changed in this
pass.

**Tests completed (D4 items 1 to 6, 8 and 9).** Each now checks what its row's
Test cell says. Single packages on this macOS machine, each exit 0 after the
edit.

| Row | Test | What was added |
| :--- | :--- | :--- |
| V50 inbound | `TestInboundValueBound` | Frames sized by an independent counter (`encoding/json`'s tokenizer) to exactly 2,097,152 and 2,097,153 values; a 12.5 MB string frame. Each goes through the stream reader and through the HTTP client's checked round tripper (a JSON response), at a 16 MiB frame. At the cap and the string are accepted; one over is refused with `ErrLimit` naming the value cap, though its 4,194,361 bytes are smaller than the accepted string's |
| V50 outbound | `TestOutboundValueBound` | On stream and HTTP JSON at 16 MiB: a tool result whose `structuredContent` holds 2,097,153 values fails that call (`ErrToolCall`) and the next call succeeds; arguments of 2,097,153 values fail with `ErrResourceLimit` and `transport.ErrLimit`, and the session survives (on stream, the server session too) |
| V53 | `TestStdioWithLimits` | `default-unchanged` runs two children, on `Stdio()` and on `StdioWithLimits(&Limits{})`, and `nil-limits` one on `StdioWithLimits(nil)`: each 5 MiB result fails its call, the next call succeeds and the session survives. `read-once` serves from a child whose 16 MiB frame pointer is lowered to 4 MiB after construction, and the 5 MiB result is still delivered byte for byte. Calls take a hang guard from the test deadline |
| V45 | `TestLargeJSONResultFollowsFrame` | Besides the in-process build, a 5 MiB `JSONResult` and a 5 MiB typed `Out` (`AddTool` with a struct `Out`) delivered on stream at a 16 MiB frame, the frame `TestLargeArgumentsFollowFrame` uses (the row's cell names no transport); `structuredContent` and the text block carry the value |
| V48 | `TestDefaultFrameErrorKinds` | A 4 MiB − 1 KiB result (`TextResult`) delivered byte for byte with no `Limits`, on stream and HTTP JSON; the 4 MiB − 8 KiB arguments case stays |
| V46 | `TestLargeResultsFollowFrame` | The 5 MiB image, the pair, the 5 MiB audio and the 5 MiB blob at 16 MiB and 64 MiB on stream, HTTP JSON and HTTP SSE (`EventBytes` 16 MiB), plus the 20 MiB image at 64 MiB on stream and HTTP JSON: 26 cases. The pair's two 3 MiB images are compared byte for byte, in order |
| V45 key | `TestMessageBoundSites` | Each call is keyed by its receiver type and function, as a method expression (`(*ClientSession).CallTool`, `limits.raw`); 20 reviewed keys re-keyed by a scratch script that paired each old key with exactly one new key of the same bounds. A `receiver-key` subtest scans a fixture with `A.Encode`, `(*B[T]).Encode` and `Encode` in one file and expects three keys |
| V47 (D4 item 9) | `waitEnded` | Waits on `consumerDeadline(t)`: a late end passes, a session that never ends fails at the hang guard |

The second half of D4 item 9 (`TestSubscriptionEndOverFrame`'s stub) is not
named by the ruling; it is unchanged and is a follow-up.

**Each completed leg seen failing.** A scratch clone of `ee7a367` with this
pass's files, one break at a time, restored after each run (driver output in
the hand-back logs):

| Case | Break | Failure line |
| :--- | :--- | :--- |
| L01 | value cap 2,097,151 | `FAIL inbound-value-bound stream at-cap: 2,097,152 values refused` (and `http at-cap`) |
| L02 | a size rule beside the count (over 8 MiB refused) | `FAIL inbound-value-bound stream string: a 12.5 MB string refused` (and `http string`) |
| L03 | value cap 3,000,000 | `FAIL outbound-value-bound result: want the call to fail as ErrToolCall, got <nil>`; `… arguments: want ErrResourceLimit …, got <nil>`; on stream and HTTP JSON |
| L04 | `Stdio()` resolved at a 16 MiB frame | `FAIL default-unchanged stdio: the next call failed: mcp: resource limit error: connection terminated` |
| L05 | `StdioWithLimits` fills an absent frame with 16 MiB | `FAIL default-unchanged empty: the next call failed …`; `FAIL nil-limits: the next call failed …` |
| L06 | the stdio transport resolves the caller's `Limits` at `Connect` | `FAIL read-once: 5 MiB result not delivered: mcp: tool call error: request failed`; `frame-raised` passed |
| L07 | `deterministicJSON` validates at `codec.DefaultBounds()` | `FAIL large-json typed: not delivered`; the `json` leg passed |
| L08 | default frame 4 MiB − 2 KiB | `FAIL default-frame result: a 4 MiB - 1 KiB result was not delivered byte for byte` (stream and HTTP JSON) |
| L09 | the pair's second image sent as `A` | `FAIL large-results stream-pair-16: image 1 not delivered byte for byte`, all six pair cases |
| L10 | message bound 5 MiB | all 26 `TestLargeResultsFollowFrame` cases fail |
| L11 | `EventBytes` ignored by `resolveLimits` | the six HTTP SSE cases fail; the other twenty pass |
| L12 | the server at the default frame (the client never ends) | after 85 s, at the hang guard of a `-timeout=90s` run: `FAIL receiver-over-frame: client mcp: cancelled: operation cancelled` |
| L13 | the scan keyed by function name only | `FAIL sites: missing fixture.go A.Encode codec.Marshal #1` and the other two fixture keys |

L12's FAIL line names `ErrCancelled`, not the words "context deadline
exceeded" the driver first looked for: `Wait` reports the guard's deadline as a
cancellation. The case failed as intended; only the driver's expected text was
wrong.

**Plants (step 11).** Each on a scratch clone, one at a time, each seen failing.

| Plant | Seen failing | Failure line |
| :--- | :--- | :--- |
| P22 | `make generate-check` (exit 2, through `run-heavy`); `TestLargeResultsFollowFrame`; `TestMessageBoundSites` | `mcpgen check: check: ownership: prior output missing or changed: codecs.go`; `FAIL sites: protocol/codecs.go marshalOwned codec.Marshal #1 bounds "codec.DefaultBounds()"` |
| P28 | `TestLargeResultsFollowFrame`; `TestMessageBoundSites` | `FAIL large-results stream-image-16: mcp: tool call error: request failed` |
| P29 | `TestLargeArgumentsFollowFrame`; `TestMessageBoundSites` | `FAIL large-arguments: err=mcp: protocol error: tool arguments rejected`; `FAIL sites: mcp/client.go (*ClientSession).CallTool codec.Marshal #1 bounds "codec.DefaultBounds()"` |
| P30 | `TestLargeJSONResultFollowsFrame`; `TestMessageBoundSites` | `FAIL sites: mcp/results.go JSONResult codec.Marshal #1 bounds "codec.DefaultBounds()"` |
| P31 | `TestLargeResultsFollowFrame` (`stream-wide-64`, `http-json-wide-64`) | `FAIL large-results stream-wide-64: mcp: tool call error: request failed` |
| P32 | `TestMessageBoundsKeepDefaults` | `FAIL defaults: frame 67108864 depth 256 token 256 exponent 1024` |
| P33 | `TestReceiverOverFrameEndsSession` (`stream`) | `FAIL receiver-over-frame: client mcp: protocol error: connection terminated`; `TestInboundOversizeClassified` **passed** (D5) |
| P34 | `TestDefaultFrameErrorKinds` | `FAIL client-arguments: want ErrResourceLimit and transport.ErrLimit, got <nil>` |
| P35 | `TestInboundValueBound` | `FAIL inbound-value-bound stream over-cap: 2,097,153 values (4194361 bytes): want ErrLimit for the value cap, got <nil>`; `TestOutboundValueBound` **passed** (D5) |
| P36 | `TestStdioWithLimits` (`frame-raised`, `read-once`) | `FAIL read-once: 5 MiB result not delivered` |
| P37 | `make generate-check` (exit 2); `TestMessageBoundSites` | `… prior output missing or changed: codecs.go`; `FAIL sites: protocol/codecs.go (*Field).UnmarshalJSONFrom codec.Unmarshal #1 bounds "codec.DefaultBounds()"` |
| P38 | `TestMessageBoundSites`; `TestLargeResultsFollowFrame` | `FAIL large-results stream-image-16: mcp: tool call error: request failed` |
| P39 | `TestMessageBoundSites`, naming the file, `cloneValue` and the literal | `FAIL sites: mcp/snapshot.go cloneValue codec.Marshal #1 bounds "codec.Bounds{MaxFrameBytes: 4 << 20, MaxDepth: 64, MaxTokenBytes: 256, MaxExponent: 1024}"` |
| P40 | `TestOutboundValueBound` | `FAIL connection did not survive: <nil> mcp: tool call error: request failed` |
| P41 | `TestDefaultFrameErrorKinds` (`server-progress`) | `FAIL server-progress: want ErrResourceLimit and transport.ErrLimit, got mcp: transport error: notify progress` |

The control for P22 and P37, `make generate-check` on an unplanted scratch
clone through `run-heavy`, exited 0 (`pass generated`).

**Deviation (2026-12-18), resolved in pass: a test that panicked.** P29's first
run stopped the test binary: `TestLargeArgumentsFollowFrame` built its FAIL
message with `resultText(t, result)` on a nil result (nil pointer dereference),
so `TestMessageBoundSites` never ran. The test now reads the text only from a
non-nil result; no assertion changed. That is Phase 3's own test file (Scope,
D3) and V45's test. P29 was re-run on the clone and failed both tests, as
above.

**Deviation D5 (2026-12-18), ~~open~~ ruled for P33, ~~P35 open~~ ruled for
P35: two plant-table cells name a test the plant cannot fail.** Every plant is
caught, but two expected failures did not occur. *Ruled 2026-12-18 for P33;
see "D5 ruling" after the options. Ruled 2026-12-18 for P35; see "D5 ruling for
P35" after it.*

1. P33 (`stream.go:105`, the line read allows four frames). Named:
   `TestReceiverOverFrameEndsSession` and `TestInboundOversizeClassified`.
   The second sends `4*oversizeLimit` bytes of arguments plus the JSON
   wrapper at a 16 KiB frame, which is still over four frames, so it is
   refused as before. Pre-existing: that test is unchanged since 0016.
2. P35 (the count removed from `limits.raw`). Named: `TestInboundValueBound`
   and `TestOutboundValueBound`. The outbound writers count the frame
   themselves (`stream.go:334`, `http_server.go:386` and `:522`,
   `http_client.go:222`), so an outbound over-cap frame is still refused;
   that branch is P40's plant. As built in Phase 3, not changed in this pass.

Resolutions for the owner: (1, recommended) amend the two cells to the test
each plant reaches (P33: `TestReceiverOverFrameEndsSession`; P35:
`TestInboundValueBound`), records only; (2) add a case to
`TestInboundOversizeClassified` between one and four frames so P33 reaches it,
a test edit outside D4 and one more plant run, with P35's cell amended as in
(1); (3) leave the cells as they are, which leaves the table claiming checks
that do not exist.

**D5 ruling (2026-12-18).** The owner, verbatim: "Add a case so P33's named
test catches it": "Add a payload between one and four frames to
TestInboundOversizeClassified." Resolution: `TestInboundOversizeClassified`
gains that case (`mcp/oversize_test.go`, added to the Scope above), so P33's
cell stands as written; the four-frame case and its assertions stay. P35's
cell (`TestOutboundValueBound`, which cannot fail under P35 because the
outbound writers count values themselves) was put to the owner separately and
is not changed until that ruling. This is part of Phase 3's fourth build pass
("Phase 3, pass 4", below).

**D5 ruling for P35 (2026-12-18).** The owner, verbatim: "Point the cell at
TestInboundValueBound (Recommended)". Resolution, records only: step 11's P35
cell names `TestInboundValueBound` alone, with `TestOutboundValueBound` struck
through and annotated (the outbound writers count values themselves,
`stream.go:334`, `http_server.go:386` and `:522`, `http_client.go:222`, so an
outbound over-cap frame is still refused under P35; that branch is P40's). No
test or row changes. Pass 3's P35 result (`TestInboundValueBound` failed) is
the cell's evidence; the plant is not re-run. Recorded in "Phase 3, pass 5",
below.

**Runs.** One heavy run per host at a time, through `run-heavy` on this macOS
machine and `run-on-host` elsewhere.

| Host | Command | Exit | Result |
| :--- | :--- | :--- | :--- |
| this macOS machine (single packages) | `go test -count=1` of each completed test in `./mcp`, `./transport`, `./internal/transporthandle` | 0 | all pass; `TestLargeResultsFollowFrame` 16.9 s, 26 cases |
| this macOS machine, `run-heavy`, scratch clone | `make generate-check` unplanted (control) | 0 | `pass generated` |
| this macOS machine, `run-heavy` | `make conformance` | 0 | `pass conformance` (server required 37 pass, client required 7 pass) |
| this macOS machine, `run-heavy` | `make inventory-check` | 0 | "55 obligations, 155 definitions, 21 methods, 89 scenarios; 2 test-inventory modules match the gated modules" |
| this macOS machine, `run-heavy` | `make test MODULE=generator` | 2 | `TestRepairA11ActualProduct`: "qualify: source changed during qualification: docs/decisions/0024-PLAN-…md". This record was being edited while the run read the tree; a fault of the run, not of the code. Not repeated: `make pre-add-check` (below) runs the same `vet` and `test` leaves for the generator module |
| this macOS machine, `run-heavy` | `make pre-add-check` | 0 | gofmt, vet, lint and documentation lint pass for both modules; `unit.runtime: 3149 tests passed; 13 packages accounted`; `unit.generator: 616 tests passed; 12 packages accounted`, `TestRepairA11ActualProduct` among them |
| the Windows laptop, native, `run-on-host --need windows --race` | `go test -count=1 -run '^TestMessageBoundSites$' ./mcp` | 0 | pass |
| the Windows laptop | `go test -run '^TestRepairA11ActualProduct$' .` in `cmd/mcpgen`, run directly | 1 | "FAIL actual product requires the gate-selected pinned linter": the test needs `GO_MCP_LINTER`, which only the gate sets; an invocation fault. The gate's own runs below set it |
| the Windows laptop | `make race` (`CGO_ENABLED=1`, CI's Windows race job), after `make setup-network` (exit 0) | 1 | `pass race.generator: 616 tests passed under -race`, `TestRepairA11ActualProduct` among them; `race.runtime` **failed**: `./mcp` hit its 1,140 s binary timeout (D6). Every other runtime package passed |
| this macOS machine and the Linux machine | V36 repeat race, `-race -count=50`, `GOMAXPROCS=2`, the V45 to V48, V50, V53 and V54 tests | 130 / stopped | started, then stopped by this builder after the Windows result (D6): at the Windows rate, one iteration of the set is about 1,050 s, so fifty would pass the 10-hour bound on either host. No result |

**Deviation D6 (2026-12-18), ~~open~~ ruled: the completed V46 matrix exceeds
the race budget.** *Ruled 2026-12-18; see "D6 ruling" after the options.*
On the Windows laptop, `make race` runs `./mcp` with a 1,140 s binary
timeout (`scripts/gate_common.py:29`, `RACE_TIMEOUTS["runtime"] = 1200` less
the 60 s grace). With D4's matrix, `TestLargeResultsFollowFrame` took 806.27 s
(26 cases, about 31 s each under `-race`), `TestDefaultFrameErrorKinds` 97.78 s,
`TestOverFrameResultFailsRequest` 69.88 s; the package summed 1,101 s and the
binary was stopped (`panic: test timed out after 19m0s`) inside
`TestOutboundValueBound/stream`, whose result call had reached its
`consumerDeadline` guard (`FAIL outbound-value-bound result: … operation
cancelled`). `TestSubscriptionEndOverFrame`, run near the end of that binary,
~~had a guard of about 6 s and~~ failed `want ErrResourceLimit, got mcp: cancelled:
operation cancelled`. *Corrected 2026-12-18 in pass 4 (D7): the cause is not
the binary's deadline but `EndSubscription`'s own five-second bound
(`mcp/subscriptions.go:19,299`), which the test's 5 MiB encoding passes under
`-race` on this host.* No race was reported (`DATA RACE` 0). The same budget
holds on CI's Linux and macOS race jobs, which were not run here. The V36
repeat race at fifty iterations is impractical at this cost (about 14 hours a
host at the Windows rate).

Resolutions for the owner, each keeping every V46 case and assertion unless
stated: (1, recommended) run `TestLargeResultsFollowFrame`'s subtests in
parallel (`t.Parallel`, with a bound on how many run at once), a test-only
change, then re-measure `make race` on the Windows laptop and amend V36 for
how many times the large-payload tests repeat; cost: one test edit, a MADR
amendment of V36, one Windows run and the repeat race; (2) raise the runtime
race budget in `scripts/gate_common.py` (and the CI race job's timeout), a gate
file outside the Scope and a longer CI run, with the same V36 amendment; (3)
amend V46 to a smaller matrix, a weaker pin frozen by the tag. Doing nothing
leaves `make race` red on the Windows laptop, so CI's race job and the Phase 6
gate cannot pass.

**D6 ruling (2026-12-18).** The owner, verbatim: "Parallel subtests + amend
repeat count (Recommended)": "Run TestLargeResultsFollowFrame's subtests in
parallel with a cap (test-only; every case kept), re-measure `make race` on
Windows, and amend V36 so the large-payload tests repeat fewer than 50 times
under race. Cost: a test edit, a MADR amendment, a Windows run and the repeat
race, in a fourth Phase 3 pass." Resolution: `TestLargeResultsFollowFrame`'s 26
subtests call `t.Parallel()` and take a slot of a fixed-size semaphore before
any live work, every case and assertion kept; V36 is amended in the MADR
(Amendment D6) with the repeat counts and the measurement behind them; `make
race` is re-run on the Windows laptop and the repeat race on this macOS
machine and the Linux machine as amended V36 states. The owner ruled this
after being shown D6; it is Phase 3's fourth build pass, a record failure
("Phase 3, pass 4", below).

**Not done in this pass, and why.** The V36 repeat race on this macOS machine
and the Linux machine (stopped on D6). The plants, the generator gates,
conformance, inventory and pre-add are done and their results stand.

**Pre-add.** `gofmt -l` on the four changed test files printed nothing;
`golangci-lint run --config .golangci.yml` over `./mcp/...`, `./transport/...`
and `./internal/transporthandle/...` (2.15.0, the pin) exit 0; `make
pre-add-check` exit 0 (above). `make check-records markdownlint` exit 0 after
this entry.

**Phase 3 exit: not met.** Every decided row of V44 to V50, V53 and V54 now has
its test as written, every test passes on this macOS machine, and P22 and P28
to P41 are caught. The exit waits on D5 (two plant-table cells) and D6 (the
race budget and the repeat race). Nothing was staged, committed or pushed.

### Phase 3, pass 4 (2026-12-18), stopped on D7; Phase 3 has not exited

The fourth build pass of Phase 3, under the D5 ruling (P33) and the D6 ruling
(above), a record failure the owner ruled after being shown D6. At `ee7a367`,
the tree holding pass 3's uncommitted changes as briefed (`docs/README.md`,
this pair, `internal/transporthandle/value_bound_test.go`,
`mcp/message_bound_live_test.go`, `mcp/message_bound_test.go`,
`tools/test-inventory.json`, `transport/stdio_limits_test.go`).

**Records first.** Before any test edit: D5 marked ruled for P33 and D6 ruled,
each ruling quoted; `mcp/oversize_test.go` added to the Scope under D5; step
10 annotated; the MADR's V36 row and its Amendment D6 written with the rule
for the repeat count; `make check-records markdownlint` exit 0 (61 files, 0
issues). The rule's two numbers (the measured iteration and N) were written
into V36 after the measurement below and before any repeat run.

**D6, the change.** `TestLargeResultsFollowFrame`
(`mcp/message_bound_live_test.go`): each of the 26 subtests calls
`t.Parallel()`, then takes a slot of a channel semaphore of
`largeResultsParallel = 4` before any live work, and returns it in a
`t.Cleanup` registered first, so the slot is held until the case's sessions
and listeners have closed. The cap is the CPU count of the slowest host the
gate's race bound is measured on (`scripts/gate_common.py:19-21`). Every case
and assertion is kept. The cases share the test's one `server`, as before,
and each opens its own session and, on HTTP, its own listener; the race runs
below report no race. On this macOS machine, unraced, this test and
`TestInboundOversizeClassified` ran in 6.4 s as one package run, all 26 cases
passing (`TestLargeResultsFollowFrame` alone took 16.9 s in pass 3).

**D5, the case.** `TestInboundOversizeClassified` (`mcp/oversize_test.go`)
runs two subtests with the same assertions: `four-frames` (the existing
`4*oversizeLimit` payload) and `two-frames` (`2*oversizeLimit`, between one
and four frames of the 16 KiB server frame). No other test in the file changed;
`TestInboundOversizeClassified` was already in `tools/test-inventory.json`, so
the inventory is unchanged.

**Each seen failing when broken.** A scratch clone of `ee7a367` with this
pass's files, one break at a time, restored after each (clone status after:
the briefed paths plus `mcp/oversize_test.go`, nothing else):

| Case | Break | Result |
| :--- | :--- | :--- |
| L09 | the pair's second image sent as `A` | the six pair cases fail, `FAIL large-results stream-pair-64: image 1 not delivered byte for byte (3145728 bytes, <nil>)`; the other twenty pass |
| L10 | message bound 5 MiB | all 26 cases fail, `FAIL large-results stream-image-16: mcp: tool call error: request failed` |
| L11 | `EventBytes` ignored by `resolveLimits` | the eight HTTP SSE cases fail; the eighteen others pass |
| P31 | message bound 16 MiB | `stream-wide-64` and `http-json-wide-64` fail |
| R01 | an unsynchronised counter incremented by every parallel case | `go test -race` (through `run-heavy`): `WARNING: DATA RACE` at `message_bound_live_test.go:150` and `race detected during execution of test`; the race detector sees shared state across the parallel cases |
| P33 | the inbound reader allows four frames' length | `TestInboundOversizeClassified/two-frames` fails, `FAIL inbound oversize: want a terminal ErrResourceLimit, got mcp: protocol error: connection terminated`; `four-frames` passes; `TestReceiverOverFrameEndsSession/stream` fails as before |

P33's two-frame message passes the line read and the session ends as a
protocol error, not a resource limit, so the classification assertion fails;
the call itself also fails, so the "was served" line does not print. The
driver had also looked for that line; only its expected text was wrong, as
with pass 3's L12. P33's cell now holds as written. Correction (2026-12-18):
pass 3's table above counts L11 as six SSE cases; there are eight (four
payloads at two frames), and both passes saw all eight fail.

**V36 measurement.** One `go test -race -count=1 -json` of each set with
`GOMAXPROCS=2`, build included, through `run-heavy` on this macOS machine and
`run-on-host --need linux --no-wsl --race` on the Linux machine:

| Set | this macOS machine | the Linux machine |
| :--- | :--- | :--- |
| large-payload (11 tests) | 524.2 s, exit 0; `./mcp` 522.3 s | 839.8 s, exit 1 (`TestSubscriptionEndOverFrame`, D7); `./mcp` 825.0 s |
| fifty-count (3 tests) | 3.8 s, exit 0 | 3.8 s, exit 0 |

The slower large iteration, 839.8 s, gives N = floor(5,400 / 839.8) = 6
(MADR V36, Amendment D6). The failing test ended in 5.4 s of that run; a pass
would not change the figure materially. No `DATA RACE` in either.

**Deviation D7 (2026-12-18), ~~open~~ ruled: `TestSubscriptionEndOverFrame` is
decided by a five-second bound under `-race`.** *Ruled 2026-12-18; see "D7
ruling" after the options.* `EndSubscription` bounds the whole call,
the clone and encoding of its parameters included, by `shutdownLimit = 5 *
time.Second` (`mcp/subscriptions.go:19`, `:299`; its comment: "bounded by the
earlier of ctx's deadline and five seconds"). The test (added under D2) sends a
5 MiB reason, which must be cloned and encoded before the stub emitter refuses
it. Under `-race` that takes longer than five seconds on two of three hosts, so
the call returns `ErrCancelled`, not `ErrResourceLimit`:

| Host | Run | Result |
| :--- | :--- | :--- |
| the Linux machine | `go test -race -count=5 -run '^TestSubscriptionEndOverFrame$' ./mcp`, `GOMAXPROCS=2` | 5 of 5 fail, 5.05 s to 5.42 s, `FAIL subscription-end: want ErrResourceLimit, got mcp: cancelled: operation cancelled` |
| the Linux machine | the same without `-race` | 5 of 5 pass, 0.26 s to 0.34 s |
| the Windows laptop | `make race` (this pass and pass 3) | fails, 6.28 s and 6.27 s, the same line |
| this macOS machine | the large-set measurement | passes, 3.97 s |

A wall-clock bound decides the test's outcome by host speed. It is pre-existing
(the test and the bound are both at `ee7a367`); pass 3 attributed the Windows
failure to the binary's deadline, which is corrected in D6's text above. This
pass changed neither the test nor `mcp/subscriptions.go`. Resolutions for the
owner, each removing the speed dependency rather than loosening the check:

1. (recommended) Test-only: pin subscription-end at a small frame, through a
   real transport limit in place of the stub that refuses every body (D4 item
   9b), with a reason a little over that frame, so encoding takes
   milliseconds. V54's rule is "every over-frame outbound message ... at every
   frame", but its Test cell names the default frame (V48), so V54's Test cell
   is amended to say subscription-end is pinned at a small frame. Cost: one
   test rewritten in `mcp/subscriptions_test.go` (in Scope, D3), a MADR
   amendment of V54's Test cell, a fifth pass with the Windows `make race` and
   the repeat race.
2. Production: start `EndSubscription`'s five-second bound after the clone and
   encoding, so it bounds the gate wait and the write only, and say so in its
   comment. Cost: a production change in `mcp/subscriptions.go` beyond V54's
   "error mapping, and only it" Scope line, a MADR row amendment for the
   bound's meaning, a CHANGELOG line, a test that pins the new bound, and the
   same fifth pass.
3. Both: (1) for the test and (2) for the API. Cost: both of the above.

Doing nothing leaves `make race` red on the Windows laptop and the large set of
the repeat race red on the Linux machine, so neither Phase 3's exit nor the
Phase 6 gate can pass.

**D7 ruling (2026-12-18).** The owner, verbatim: "Test at a small frame
(Recommended)": "Test subscription-end at a small frame with a real transport
limit instead of a stub that refuses everything; encoding takes milliseconds.
Amends V54's Test cell. Cost: a test edit and the remaining runs, in a fifth
pass." Resolution: option 1. `TestSubscriptionEndOverFrame`
(`mcp/subscriptions_test.go`, in Scope under D3) is rewritten to serve a listen
over a real stream transport at a small frame and to end it with a cancellation
a little over that frame; the stub emitter that refused every body goes. No
production change: `shutdownLimit` (`mcp/subscriptions.go:19`) stays. V54's
Test cell is amended in the MADR (Amendment D7). The owner ruled this after
being shown D7; it is Phase 3's fifth build pass, a record failure ("Phase 3,
pass 5", below).

**Runs.**

| Host | Command | Exit | Result |
| :--- | :--- | :--- | :--- |
| this macOS machine (single package) | `go test -count=1 -run '^(TestLargeResultsFollowFrame\|TestInboundOversizeClassified)$' ./mcp` | 0 | 26 + 2 subtests pass, 6.4 s |
| the Windows laptop, native, `run-on-host --need windows --race` | `make setup-network` | 0 | pass |
| the Windows laptop | `make race` (`CGO_ENABLED=1`) | 2 | `race.generator: 616 tests passed under -race`; `race.runtime` failed on `TestSubscriptionEndOverFrame` alone (D7). `./mcp` finished in **846.22 s** of its 1,140 s bound (1,140.31 s and stopped in pass 3). `TestLargeResultsFollowFrame`: 26 of 26 pass, **260.15 s** from the first case's start to the last case's end (806.27 s in pass 3); per-case times include the wait for a slot. Every other runtime package passed; `DATA RACE` 0 |
| this macOS machine, `run-heavy` | V36 measurement, both sets once | 0 | above |
| the Linux machine, `run-on-host --need linux --no-wsl --race` | V36 measurement, both sets once | 1 | above (D7) |
| the Linux machine | D7 diagnosis, `-race` and plain, five each | 0 | above |
| the Linux machine | repeat race, fifty-count set, `-race -count=50`, `GOMAXPROCS=2` | 0 | 68.1 s; `TestMessageBoundSites`, `TestInboundOversizeClassified`, `TestNativeStreamOwnership` 50 of 50 each; `DATA RACE` 0 |
| this macOS machine, `run-heavy` | repeat race, fifty-count set | 130 | queued behind two other sessions' heavy runs, then cancelled by this builder before it started (`nothing run`) once D7 stopped the pass; it runs with the large set in the next pass |

The repeat race of the large set (`-count=6`) was not run on either host: on
the Linux machine `TestSubscriptionEndOverFrame` fails every iteration (D7).

**Not done in this pass, and why.** The large-set repeat race on both hosts,
the fifty-count set on this macOS machine (cancelled unstarted, above), the
Windows `make race` pass, `make test MODULE=generator` and `make
pre-add-check` on this macOS machine: D7 changes `mcp/subscriptions_test.go`
or `mcp/subscriptions.go`, which those runs exercise, so they would be repeated
in full after the ruling. P35's cell waits on the owner's separate ruling and
is unchanged. A standalone `go test -run '^TestRepairA11ActualProduct$'` on the
Windows laptop fails with "requires the gate-selected pinned linter" because it
runs outside the gate that supplies the linter (pass 3); inside `make race` it
passed in pass 3 and in this pass.

**Pre-add, partial.** `gofmt -l` on both changed test files printed nothing;
`go vet ./mcp` exit 0; `golangci-lint run --config .golangci.yml ./mcp/...`
(2.15.0, the pin) exit 0, 0 issues. `make check-records markdownlint` exit 0
after this entry.

**Phase 3 exit: not met.** D6's change holds the `./mcp` race binary inside its
bound on the Windows laptop and P33's cell now holds; the exit waits on D7 and
on P35's cell. Nothing was staged, committed or pushed.

### Phase 3, pass 5 (2026-12-18), stopped on D8; Phase 3 has not exited

The fifth build pass of Phase 3, under the D7 ruling and the D5 ruling for P35
(above), a record failure the owner ruled after being shown D7. At `ee7a367`,
the tree holding pass 4's uncommitted changes as briefed (`docs/README.md`,
this pair, `internal/transporthandle/value_bound_test.go`,
`mcp/message_bound_live_test.go`, `mcp/message_bound_test.go`,
`mcp/oversize_test.go`, `tools/test-inventory.json`,
`transport/stdio_limits_test.go`).

**Records first.** Before the test edit: D7 marked ruled with the ruling
quoted; the MADR's V54 Test cell annotated and its Amendment D7 written; D5
marked ruled for P35 with the ruling quoted and step 11's P35 cell amended;
`make check-records markdownlint` exit 0 (61 files, 0 issues).

**D7, the test.** `TestSubscriptionEndOverFrame` (`mcp/subscriptions_test.go`)
no longer uses the stub emitter. It serves a real server over
`transporthandle.IO` on a `net.Pipe` at a 16 KiB frame
(`subscriptionEndFrame`), opens a listen from a raw peer, waits for the
acknowledgement and the `SubscriptionReady` callback, then calls
`EndSubscription` with a 16,384-byte reason, which encodes to a
16,540-byte notification. It asserts what V54 says: the error is
`ErrResourceLimit` and `transport.ErrLimit` (`errors.Is`, both), with the
message "request exceeds the transport frame limit", and `session.Err()` is
nil. It then shows the session and the listen survive on the wire: a
cancellation that fits succeeds, the peer reads `notifications/cancelled` as
the next line (so the oversized frame never reached it), then the listen's
result. The peer's read deadline is a hang guard from the test binary's own
deadline, never a speed check. Each run took 0.01 s to 0.08 s on this macOS
machine without `-race`; its time under `-race` was not measured in this pass
(D8 stopped it before the race runs). `gofmt -l` prints nothing; `go vet ./mcp`
exit 0; `golangci-lint run --config .golangci.yml ./mcp/...` (2.15.0, the pin)
0 issues.

**Deviation D8 (2026-12-18), ~~open~~ ruled: over a real transport, an over-frame
subscription-end returns `ErrTransport`, not `ErrResourceLimit`.** *Ruled
2026-12-18; see "D8 ruling" after the options.* The rewritten
test fails against the production code at `ee7a367`, on this macOS machine,
three runs of three (`go test -count=3 -run '^TestSubscriptionEndOverFrame$'
./mcp`, exit 1):

```text
FAIL subscription-end: want ErrResourceLimit, got mcp: transport error: subscription cancellation emission failed
```

Only the kind assertion fails; the session-survival assertions pass. The stub
emitter added under D2 returned `ErrLimit` itself and so skipped both of the
following layers, which a scratch clone showed one at a time:

1. `frameWriter.emit` (`internal/transporthandle/stream.go:283-286`) first runs
   `w.limits.message(body)`, which calls `limits.raw` and so
   `codec.ValidateRaw` at the session's frame. An over-frame body fails there
   as `ErrWire` "strict JSON rejected" (cause `codec: offset 0: frame is 16540
   bytes; limit is 16384`), before the over-frame branch in `write`
   (`:337-344`) is reached. `EndSubscription` then maps it to `ErrTransport`
   (`mcp/subscriptions.go:355`). Probe: `errors.Is(err, ErrWire)` true,
   `errors.Is(err, ErrLimit)` false.
2. With that check moved out of the way on the scratch clone (the pre-check
   run at a 64 MiB frame), `write` refuses the frame with
   `oversizeLimitError()` (`ErrLimit`), but `commitEmission`
   (`internal/transporthandle/emission.go:78-80`) wraps every write error as
   `ErrInterrupted` with `OutcomeUnknown`, and `emit` then records it as the
   connection's failure (`stream.go:299-304`). The call would map to
   `ErrResourceLimit`, but the session ends: `FAIL subscription-end: session
   ended: mcp: resource limit error: connection terminated`.
3. A sketch on the scratch clone, one refusal before the strict check
   (`if len(body) > w.limits.frame { return oversizeLimitError() }` at the top
   of `emit`), made the test pass: an `ErrLimit` with outcome known, the
   session alive, the fitting cancellation delivered. The sketch ignores the
   FA25 marker allowance `write` applies (`stream.go:315`), so it is evidence
   that the test discriminates, not a fix.

The HTTP carrier's `responseGuard.emit` (`internal/transporthandle/
http_server.go:469-498`) has the same pre-check and the same `commitEmission`
handling; read, not run. A body over V50's value cap is refused by
`limits.raw`'s count as `ErrLimit` before any write, so it maps to
`ErrResourceLimit` today; only a body over the frame by size is affected. The
defect is pre-existing at `ee7a367` (the emit paths predate this record; the
V54 mapping at `mcp/subscriptions.go:352-353` was added in Phase 3 and was
pinned only through the stub). This pass changed no production code; the
test is left as ruled and is red.

Resolutions for the owner, each leaving V54's rule standing unless stated:

1. (recommended) Fix both carriers' emit paths in
   `internal/transporthandle/stream.go` and `http_server.go`: an outbound
   notification over the frame (by the same measure `write` uses, marker
   allowance included) is refused before the strict check and before the
   write, as `oversizeLimitError()` with the outcome known, so the session
   survives; add an HTTP leg to `TestSubscriptionEndOverFrame`; a plant that
   removes the early refusal and is seen failing. Cost: two production files
   added to the Scope beyond V54's "error mapping, and only it", a MADR
   amendment of V54's Grounding (the emission path) and Test cell (the HTTP
   leg), a sixth pass with every run of this one.
2. The same fix, the test on the stream carrier only, as V54's amended Test
   cell states. Cost: as (1) without the HTTP leg; the HTTP carrier's
   behaviour is then fixed but unpinned.
3. Record the behaviour instead: amend V54 so an over-frame subscription-end
   returns `ErrTransport` (session surviving), the CHANGELOG line names that
   exception, and the test pins it. Cost: a ruled row's outcome changes and
   "every outbound kind" no longer holds; consumers that test for
   `ErrResourceLimit` miss this kind.

Doing nothing leaves `TestSubscriptionEndOverFrame` red on every host, so
`make race`, `make test`, the large-set repeat race and `make pre-add-check`
cannot pass, and V54's claim for subscription-end is false over a real
transport.

**D8 ruling (2026-12-18).** The owner, verbatim: "Fix stream and HTTP emit
(Recommended)": "Refuse an over-frame notification before the check and write
as a known-outcome ErrLimit, measured as write measures (marker allowance
included), on both carriers; add an HTTP test leg and a plant. Cost: two
production files added to Scope, a V54 amendment, and a sixth pass with every
run." Resolution: option 1. `frameWriter.emit` and `responseGuard.emit`
refuse a notification over the carrier's limit before the strict check and
the write, as `oversizeLimitError()` with the outcome known, measured as each
carrier's write measures it; `TestSubscriptionEndOverFrame` gains the HTTP
leg; plants P48 and P49 join step 11. The two files are added to the Scope
under D8; the MADR records Amendment D8 (V54, V36, the FA21 grounding fact).
The owner ruled this after being told Phase 3 had failed five times; it is
Phase 3's sixth build pass, a record failure ("Phase 3, pass 6", below).

**Red against broken.** The briefed break (V54's mapping removed for that
site, on a scratch clone) was not run: the unbroken code already fails the
same assertion. The test was seen both ways on the scratch clone instead:
failing against the code at `ee7a367` and against layer 2 alone, passing
against the sketch of layer 3.

**Runs.**

| Host | Command | Exit | Result |
| :--- | :--- | :--- | :--- |
| this macOS machine (single package), scratch clone | `go test -count=1 -run '^TestSubscriptionEndOverFrame$' ./mcp`, three probes | 1, 1, 0 | as D8: the code at `ee7a367`; layer 2 alone; the layer 3 sketch |
| this macOS machine (single package), the tree | `go test -count=3 -run '^TestSubscriptionEndOverFrame$' ./mcp` | 1 | 3 of 3 fail at the kind assertion, 0.01 s to 0.08 s each |

**Not done in this pass, and why.** The `-race` runs of the test on the Linux
machine, `make race` on the Windows laptop, the repeat race (large set ×6,
small set ×50) on this macOS machine and the Linux machine, `make test
MODULE=generator` and `make pre-add-check`: the test fails on every host by
logic, not timing, and D8's fix would change production code those runs
exercise, so each would be repeated in full after the ruling. Pass 4's proven
results stand (the D6 change and its Windows timing, P33's case, the Linux
small set ×50).

**Pre-add, partial.** As above for the changed test file; `make check-records
markdownlint` exit 0 after this entry.

**Phase 3 exit: not met.** D7's test is written as ruled and P35's cell holds;
the exit waits on D8. Nothing was staged, committed or pushed.

### Phase 3, pass 6 (2026-12-18)

The sixth build pass of Phase 3, under the D8 ruling (above), a record failure
the owner ruled after being told Phase 3 had failed five times. At `ee7a367`,
the tree holding pass 5's uncommitted changes as briefed (`docs/README.md`,
this pair, `internal/transporthandle/value_bound_test.go`,
`mcp/message_bound_live_test.go`, `mcp/message_bound_test.go`,
`mcp/oversize_test.go`, `mcp/subscriptions_test.go`,
`tools/test-inventory.json`, `transport/stdio_limits_test.go`).

**Records first.** Before any code edit: D8 marked ruled with the ruling
quoted; the two files added to the Scope under D8; P48 and P49 added to step
11, the exit criterion, the row-to-check map (V54) and the Completion
Criteria; the MADR's V54 row (outcome and Test cell), V36 row
(`TestSubscriptionEndOverFrame` moves to the set that keeps fifty) and FA21
grounding fact annotated, More Information updated and Amendment D8 written;
`make check-records markdownlint` exit 0 (61 files, 0 issues). The fix was
first tried on a scratch clone of `ee7a367` with pass 5's files, and the tree's
two production files and the test are byte-identical to that clone's.

**D8, the fix.** Additions only; no existing line of either file changed.

* `internal/transporthandle/stream.go`: `frameWriter.emit` (`:283`) first
  calls the new `frameWriter.overFrame` (`:320-330`) and returns
  `oversizeLimitError()` when it reports true (`:288-290`), before
  `limits.message`, the gate and `commitEmission`. `overFrame` measures as
  `write` does: a body that is a response (`oversizeHead`) is left to the
  existing path; a body longer than the frame plus the FA25 marker allowance
  (`w.raw.allowance()`) is over; otherwise the body, trailing `\r` trimmed and
  the marker stripped (`w.raw.strip`), is over when longer than the frame. A
  strip error leaves the body to the checks that follow, as before.
* `internal/transporthandle/http_server.go`: `responseGuard.emit` (`:469`)
  refuses a non-response body longer than the frame before `limits.message`
  (`:476-479`), the measure the event's own check applies to its data in
  `write`, and, after the readiness check and the scope, refuses a
  non-response event (the `event: message` line, `data:` with a space and the
  body, then a blank line) longer than
  the event limit before `commitEmission` (`:495-497`), the measure `write`
  applies to the whole event. The HTTP server writer adds no FA25 marker, so
  no allowance applies.
* Both refusals are `oversizeLimitError()`, a `transport.ErrLimit` whose
  outcome is known: `commitEmission` never runs, nothing is recorded as the
  connection's failure, and `EndSubscription` maps the error to
  `ErrResourceLimit` (`mcp/subscriptions.go:352-353`, unchanged).

**D8, the test.** `TestSubscriptionEndOverFrame` (`mcp/subscriptions_test.go`)
runs three subtests with the same assertions: `stream` (a real stream
transport, `transporthandle.IO` on a `net.Pipe`, 16 KiB frame), `http-frame`
(the HTTP carrier, `Server.HTTPHandler` behind an `httptest` server, a raw
POST of the listen, 16 KiB frame, default event limit) and `http-event` (the
HTTP carrier, 16 KiB event limit, default frame). On each, after the
acknowledgement and `SubscriptionReady`: a cancellation one byte over the
carrier's limit (`limit+1`) and the earlier 16,384-byte reason (`over`) each
return an error for which `errors.Is(err, ErrResourceLimit)` and
`errors.Is(err, transport.ErrLimit)` hold, with the message "request exceeds
the transport frame limit", and `session.Err()` stays nil; then a
cancellation exactly at the limit succeeds, the peer's next message is
`notifications/cancelled` with exactly the limit's length (16,384 bytes on
`stream` and `http-frame`; 16,361 bytes of data, a 16,384-byte event, on
`http-event`), and the listen's result follows. The earlier "fits"
cancellation is now that at-limit one: the same three assertions, plus the
length. The reason lengths come from the encoding's overhead, built as
`EndSubscription` builds it, and the delivered length checks them. Hang guards
come from the test binary's deadline (the pipe's deadline, the POST's
context), never a speed check.

**Each seen failing when broken.** On the scratch clone, one break at a time,
restored after each (clone status after: the tree's twelve paths, nothing
else); case logs in the hand-back. P48 with P49 together is the code at
`ee7a367`.

| Case | Break | Result |
| :--- | :--- | :--- |
| P48 | `frameWriter.emit`'s early refusal removed | `stream` fails, `FAIL subscription-end stream limit+1: want ErrResourceLimit, got mcp: transport error: subscription cancellation emission failed` (and `over`); both HTTP subtests pass |
| P49 | `responseGuard.emit`'s two refusals removed | `http-frame` fails as P48's line; `http-event` fails, `FAIL subscription-end http-event limit+1: session ended: mcp: resource limit error: connection terminated`; `stream` passes |
| L14 | the HTTP frame measure removed alone | `http-frame` fails, `FAIL subscription-end http-frame limit+1: want ErrResourceLimit, got mcp: transport error: subscription cancellation emission failed`; the others pass |
| L15 | the HTTP event measure removed alone | `http-event` fails, `session ended: … connection terminated` (the write's refusal marked outcome-unknown); the others pass |
| L16 | stream boundary `>=` (a body exactly at the frame refused) | `stream` fails, `FAIL subscription-end stream: the cancellation at the limit failed after the refusals: mcp: resource limit error: request exceeds the transport frame limit` |
| L17 | HTTP frame boundary `>=` | `http-frame` fails, the same line |
| L18 | HTTP event boundary `>=` | `http-event` fails, the same line |

A break that drops the marker allowance from `overFrame` alone cannot be
seen through this test or any notification: no notification carries the
FA25 marker, so for every body `emit` receives the stripped and unstripped
lengths are equal. The allowance is kept so the measure stays `write`'s, as
ruled.

**Plants re-run (targets in the changed files).** P33 (`stream.go`'s inbound
reader) and P40 (the outbound count in `stream.go` and `http_server.go`) were
re-run on the clone with the fix in place, and both were caught: P33,
`TestReceiverOverFrameEndsSession` (`FAIL receiver-over-frame: client mcp:
protocol error: connection terminated`) and
`TestInboundOversizeClassified/two-frames` (`FAIL inbound oversize: want a
terminal ErrResourceLimit, got mcp: protocol error: connection terminated`),
`four-frames` passing; P40, `TestOutboundValueBound` (`FAIL connection did not
survive: <nil> mcp: tool call error: request failed`). The other plants'
targets (`policy.go`, the generated codecs, the `mcp` call sites,
`resolveLimits`, `StdioWithLimits`, `NotifyProgressWithParams`) are
unchanged, and pass 3's results stand.

**Runs.** One heavy run per host at a time.

| Host | Command | Exit | Result |
| :--- | :--- | :--- | :--- |
| this macOS machine (single packages) | `go test -count=1 ./internal/transporthandle ./transport`; `go test -count=1 ./mcp` | 0; 0 | pass; `./mcp` 23.5 s |
| this macOS machine, `run-heavy` | `make test MODULE=generator` (no tree edit during the run) | 0 | `unit.generator: 616 tests passed; 12 packages accounted` |
| this macOS machine, `run-heavy` | `make conformance` | 0 | `pass conformance` |
| this macOS machine, `run-heavy` | `make pre-add-check` | 0 | gofmt, vet, lint, documentation lint pass for both modules; `unit.runtime: 3154 tests passed; 13 packages accounted`; `unit.generator: 616 tests passed` |
| this macOS machine, `run-heavy` | repeat race, large set, `-race -count=6`, `GOMAXPROCS=2` (ten tests) | 0 | 3,097.4 s; each of the ten 6 of 6; `DATA RACE` 0 |
| this macOS machine, `run-heavy` | repeat race, fifty-count set, `-race -count=50`, `GOMAXPROCS=2` (four tests, `TestSubscriptionEndOverFrame` among them) | 0 | 55.4 s; each 50 of 50; `TestSubscriptionEndOverFrame` mean 0.65 s; `DATA RACE` 0 |
| this macOS machine, `run-heavy` | `make inventory-check` | 0 | "55 obligations, 155 definitions, 21 methods, 89 scenarios; 2 test-inventory modules match the gated modules" (`TestSubscriptionEndOverFrame` already listed; no test added or renamed) |
| the Linux machine, `run-on-host --need linux --race --no-wsl` | repeat race, large set, `-race -count=6`, `GOMAXPROCS=2` | 0 | 4,788.3 s, about 798 s an iteration, under Amendment D6's 900 s re-measure line; each of the ten 6 of 6; `DATA RACE` 0 |
| the Linux machine, `run-on-host --need linux --race --no-wsl` | repeat race, fifty-count set, `-race -count=50`, `GOMAXPROCS=2` | 0 | 111.7 s; each 50 of 50; `TestSubscriptionEndOverFrame` mean 1.27 s (the D7 form failed 5 of 5 here under `-race` in pass 4); `DATA RACE` 0 |
| the Windows laptop, native, `run-on-host --need windows --race` | `make setup-network`; `make race` (`CGO_ENABLED=1`) | 0; 0 | `pass race.runtime: 3154 tests passed under -race with CGO_ENABLED=1; 13 packages accounted`; `pass race.generator: 616 tests passed under -race`; `DATA RACE` 0 |

The Windows driver's timing step read the wrong retained gate log, as pass 4's
first attempt did: the figures it printed (`./mcp` 53.5 s,
`TestLargeResultsFollowFrame` a 10.7 s span) are a nested run without `-race`
inside `TestRepairA11ActualProduct`, not the race binary, and the scratch was
removed before the right log could be copied. No race timing is claimed for
this pass; `race.runtime` passed inside the gate's 1,140 s bound, and pass 4's
846.22 s stands as the measured figure.

**Pre-add.** `gofmt -l` on the three changed Go files printed nothing; `go vet
./mcp ./internal/transporthandle` exit 0; `golangci-lint run --config
.golangci.yml ./mcp/... ./internal/transporthandle/...` (2.15.0, the pin) 0
issues; `make pre-add-check` exit 0 (above); `make check-records markdownlint`
exit 0 after this entry.

**Not done in this pass, and why.** No Windows race timing (above). The
plants other than P33, P40, P48 and P49 were not re-run: their targets did not
change. Nothing else in the briefed runs was left out.

**Phase 3 exit: ~~met (2026-12-18)~~ withdrawn 2026-12-19 (D9, below: the
review found V48's and V50's result kind pinned by `ErrToolCall` alone).** No
blocker; V44 to V50, V53 and V54 are
tested and green on this macOS machine, the Linux machine and the Windows
laptop in native Windows (V54's subscription-end on both carriers now); the
generator gates passed (step 5 in pass 1; `make test MODULE=generator`, `make
conformance` and `make inventory-check` in this pass); P22 and P28 to P41
caught (pass 3, with P33 in pass 4 and P33 and P40 again in this pass), and
P48 and P49 caught; the diff against `ee7a367` names only Scope files
(`docs/README.md`, this pair, `internal/transporthandle/http_server.go`,
`internal/transporthandle/stream.go`,
`internal/transporthandle/value_bound_test.go`,
`mcp/message_bound_live_test.go`, `mcp/message_bound_test.go`,
`mcp/oversize_test.go`, `mcp/subscriptions_test.go`,
`tools/test-inventory.json`, `transport/stdio_limits_test.go`). Deviations D2
to D8 are ruled and recorded. Nothing was staged, committed or pushed by this
pass; the owner's Phase 3 commit follows, and the push waits for Phase 6 (V39,
D3).

**Observed at hand-back (2026-12-18), ~~open, put to the owner~~ ruled
2026-12-19 (an owner commit; see D9, below).** `HEAD` is no
longer `ee7a367`: a commit `f633045` ("test(mcp): key bound sites by receiver;
stream large results", committed at 20:06:49 local time, while this pass's
runs were in flight) holds `mcp/message_bound_test.go` alone, and
`origin/main` is `f633045`, so it was pushed. This pass made neither the
commit nor the push. Its content is the tree's earlier uncommitted
`mcp/message_bound_test.go` (164 insertions, 63 deletions; the file was not
modified during the pass), so every run above tested the same bytes. The push
of `main` came before Phase 3's commit and without V39's gate, as D3's did;
this pass took no action on it.

### Phase 3 deviation D9 (2026-12-19), ruled: the result kind pinned by `ErrToolCall` alone; `f633045` recorded

**`f633045`, an owner commit.** The owner, 2026-12-19, verbatim: "It was
you; just record it". `f633045` ("test(mcp): key bound sites by receiver;
stream large results", `mcp/message_bound_test.go` alone) is the owner's
commit, pushed to `main` outside V39's gate and before Phase 3's commit, as
D3's push was. Its content is the file pass 6 tested, byte for byte. CI
`verify` run 50430279927 on `f633045` is red (conclusion `failure`, read on
2026-12-19 with `gh run view`, read only): the commit carries none of Phase
3's other files, which are still uncommitted. No revert, history edit or CI
re-run was done.

**The finding.** A code review of Phase 3 (`git diff ee7a367`: `f633045` and
the working tree) found one decided case untested. V48's Test cell says
"every message kind of V54 is pinned with its kind, code and message", and
V54 names the over-frame result as a kind: the transport's `-32603` reply
"result exceeds the transport frame limit", which the client returns as
`ErrToolCall` "request failed". `pinDefaultKinds`
(`mcp/message_bound_live_test.go:346-374`) had no over-frame result leg, and
`TestOverFrameResultFailsRequest` (`:248`) asserts only that the call fails.
On a scratch copy, the review's mutant M1b (`oversizeReply`'s message
changed, `internal/transporthandle/rawresult.go:227`) passed
`go test ./mcp ./internal/transporthandle ./transport`, and M1 (the code set
to `-32000`) was caught only by the unit `TestOversizeHead`
(`internal/transporthandle/rawresult_test.go:108`). The finished review found
a second leg of the same class: V50's result leg (`outboundValueLegs`,
`mcp/message_bound_live_test.go:490`) checked only
`errors.Is(err, mcp.ErrToolCall)`, and mutant M5 (the over-cap branch of the
stream writer's `write` turned off, `internal/transporthandle/stream.go:357`)
passed it, because a dead connection also returns `ErrToolCall` "request
failed"; only the survival check and the arguments leg caught M5. Pass 6's
"Phase 3 exit: met" is withdrawn.

**Ruling.** The owner, 2026-12-19, verbatim: "Finish the review, then pass 7
(Recommended)": "A fresh reviewer first finishes the Scope check and the
remaining mutants, so pass 7 fixes everything at once. Pass 7 then adds the
over-frame result leg to pinDefaultKinds on stream and HTTP JSON
(ErrToolCall, -32603, the message, session survives), with a plant, and
re-runs the affected tests on the three machines." The V50 result leg is
fixed under the same ruling. The review's Scope check found no mismatch: the
change names only Scope files.

**Resolution.** Test-only, in `mcp/message_bound_live_test.go` (in Scope
under D3). No row changes, so the MADR records the ruling in More
Information only, as for D4 and D5.

* `pinDefaultKinds` gains a default-frame over-frame result leg on stream and
  HTTP JSON: `TestDefaultFrameErrorKinds` registers a 5 MiB image tool
  `over`; the call returns an error for which `errors.Is(err, ErrToolCall)`
  holds and whose chain holds a JSON-RPC error with code `-32603` and the
  message "result exceeds the transport frame limit"; then the session
  survives (`expectSurvives`).
* `outboundValueLegs`' result leg asserts the same, through the same helper.
* Plants P50 (M1b), P51 (M1) and P52 (M5) join step 11; the exit criterion,
  the row-to-check map (V48, V50, V54) and the Completion Criteria name them.
* Runs: `make race` on the Windows laptop in native Windows; the V36 large
  set (which holds both changed tests) six times under race on this macOS
  machine and the Linux machine; `make test MODULE=generator` and
  `make pre-add-check` on this macOS machine.

**Follow-ups, not built.** Each lies outside the rows' Test cells; the owner
may pull any of them in.

* M2: the over-cap branch for an HTTP server SSE event in `write`
  (`internal/transporthandle/http_server.go:386`) has no test; with it turned
  off, `go test ./mcp ./internal/transporthandle ./transport` passes. V50's
  Test cell names stream and HTTP JSON only, and P40 turns off every writer
  at once.
* M6: `TestMessageCeiling` (`mcp/message_bound_test.go:97-108`) cannot see
  the 64 MiB boundary: its under leg is a 5 MiB `JSONResult`, and its over leg
  is a raw image whose encoding is larger than 64 MiB + 1. With
  `MessageBounds`' `MaxFrameBytes` set to 32 MiB, only
  `TestMessageBoundsKeepDefaults` fails, so V46's boundary is held by that
  unit constant check alone.
* The "fresh" leg of `internal/validation/bounds_test.go:11-13` cannot fail:
  `MessageBounds` returns `codec.Bounds` by value, so a write to one result
  never reaches the next. Under M6 it fired, for the wrong reason.
* The marker-allowance leg of `frameWriter.overFrame`
  (`internal/transporthandle/stream.go:320-330`) cannot change an outcome
  today: `emit` then runs `limits.message(body)` on the unstripped body, and
  no notification carries the FA25 marker (the first review's minor 2).

This is Phase 3's seventh build pass, a record failure the owner ruled. It is
numbered "Phase 3, pass 7".

### Phase 3, pass 7 (2026-12-19)

The seventh build pass of Phase 3, under the D9 ruling (above). At `f633045`,
the tree holding pass 6's uncommitted changes (`docs/README.md`, this pair,
`internal/transporthandle/http_server.go`,
`internal/transporthandle/stream.go`,
`internal/transporthandle/value_bound_test.go`,
`mcp/message_bound_live_test.go`, `mcp/oversize_test.go`,
`mcp/subscriptions_test.go`, `tools/test-inventory.json`,
`transport/stdio_limits_test.go`), as briefed.

**Records first.** Before the test edit: D9 written with both rulings quoted,
the two legs, the follow-ups and the withdrawal of pass 6's exit; pass 6's
"Observed at hand-back" marked ruled; P50 to P52 added to step 11, the exit
criterion, the row-to-check map (V48, V50, V54) and the Completion Criteria;
the MADR's More Information records D9; the README rows updated;
`make check-records markdownlint` exit 0 (61 files, 0 issues). The test edit
was first made on a scratch clone of `f633045` with the tree's changed files,
and the tree's `mcp/message_bound_live_test.go` is byte-identical to that
clone's (`cmp`).

**The legs.** `mcp/message_bound_live_test.go` only; no production file
changed in this pass.

* A new helper `expectOversizeResult` asserts V54's result kind: the error is
  non-nil, `errors.Is(err, mcp.ErrToolCall)` holds, the chain holds a
  `*jsonrpc.Error` (the go-sdk's wire error, already a dependency) with
  `Code == -32603` and `Message == "result exceeds the transport frame
  limit"`. A failure prints the code and message it found, or "no JSON-RPC
  error in the chain".
* `TestDefaultFrameErrorKinds` registers a tool `over` returning a 5 MiB
  image (`imageTool(5 << 20)`), and `pinDefaultKinds` calls it after the
  near-frame and under-frame legs, on both subtests (`stream`, `http-json`,
  no `Limits`): `expectOversizeResult`, then `expectSurvives`.
* `outboundValueLegs`' result leg (V50, `TestOutboundValueBound/stream` and
  `/http-json`, a 16 MiB frame) now calls `expectOversizeResult` in place of
  the `ErrToolCall`-only check; the survival check and the arguments leg are
  unchanged.

**Each seen failing when broken.** On the scratch clone, one break at a time,
the clone's files restored after each (clone status after: the tree's eleven
paths, nothing else); `go test -count=1 -v -run
'^(TestDefaultFrameErrorKinds|TestOutboundValueBound)$' ./mcp` on this macOS
machine.

| Case | Break | Result |
| :--- | :--- | :--- |
| none | the clone as the tree | exit 0; the four subtests pass |
| P50 (M1b) | `oversizeReply`'s message set to "mutant reply" (`rawresult.go:227`) | exit 1; `TestDefaultFrameErrorKinds/stream` and `/http-json` fail at `FAIL default-frame over-frame result: … got mcp: tool call error: request failed (code -32603 message "mutant reply")`; `TestOutboundValueBound/stream` and `/http-json` fail at `FAIL outbound-value-bound result:` with the same reply |
| P51 (M1) | `oversizeReply`'s code set to `-32000` | exit 1; the same four subtests fail at the same two legs, `(code -32000 message "result exceeds the transport frame limit")` |
| P52 (M5) | the stream writer's over-cap branch in `write` turned off (`stream.go:357`, `overValueCap` replaced by a function returning false) | exit 1; `TestOutboundValueBound/stream` fails at the result leg itself, `FAIL outbound-value-bound result: … got mcp: tool call error: request failed (no JSON-RPC error in the chain)`, then at the arguments leg and the server-session check as before; `/http-json` passes |

Before this pass, P50 passed every test and P51 and P52 passed the result
legs (D9). Nothing else in the plant table was re-run: no production file and
no other test changed.

**Runs.** One heavy run per host at a time; the three hosts in parallel.

| Host | Command | Exit | Result |
| :--- | :--- | :--- | :--- |
| this macOS machine (single package) | `go vet ./mcp`; the two tests on the scratch clone (above) | 0; 0 | pass |
| this macOS machine, `run-heavy` | `make test MODULE=generator` (no tree edit during the run) | 0 | `unit.generator: 616 tests passed; 12 packages accounted` (345 s) |
| this macOS machine, `run-heavy` | `make pre-add-check` | 0 | gofmt, vet, lint (0 issues) and documentation lint pass for both modules; `unit.runtime: 3154 tests passed; 13 packages accounted`; `unit.generator: 616 tests passed` |
| this macOS machine, `run-heavy` | repeat race, the V36 large set (holding both changed tests), `-race -count=6`, `GOMAXPROCS=2` | 0 | 3,174.4 s; each of the ten 6 of 6 (`TestDefaultFrameErrorKinds` mean 73.43 s, `TestOutboundValueBound` mean 110.71 s); `DATA RACE` 0 |
| the Linux machine, `run-on-host --need linux --race --no-wsl` | the same | 0 | 4,839.9 s, about 807 s an iteration, under Amendment D6's 900 s re-measure line; each of the ten 6 of 6 (`TestDefaultFrameErrorKinds` mean 103.15 s, `TestOutboundValueBound` mean 162.99 s); `DATA RACE` 0 |
| the Windows laptop, native, `run-on-host --need windows --race` | `make setup-network`; `make race` (`CGO_ENABLED=1`) | 0; 0 | `pass race.runtime: 3154 tests passed under -race with CGO_ENABLED=1; 13 packages accounted`; `pass race.generator: 616 tests passed under -race with CGO_ENABLED=1; 12 packages accounted`; no `DATA RACE` line |

The fifty-count set was not re-run: neither changed test is in it, and none
of its tests changed. No race timing is claimed for the Windows laptop.

**Pre-add.** `gofmt -l mcp/message_bound_live_test.go` printed nothing;
`go vet ./mcp` exit 0; `make pre-add-check` exit 0 (above);
`make check-records markdownlint` exit 0 after this entry. A scan of the
lines this change adds for host names, account names and real-machine paths
found none (control: `expectOversizeResult` found 4).

**Not done in this pass, and why.** The follow-ups in D9 (M2, M6, the
bounds "fresh" leg, the marker-allowance leg) are outside the rows' Test
cells and were not built. `make conformance` and `make inventory-check` were
not briefed: no conformance input changed, and no test was added or renamed.

**Phase 3 exit: met (2026-12-19).** No blocker; V44 to V50, V53 and V54 are
tested and green on this macOS machine, the Linux machine and the Windows
laptop in native Windows, now with V54's result kind pinned by its code and
message at the default frame (V48) and over V50's cap; the generator gates
passed (step 5 in pass 1; `make test MODULE=generator` in this pass,
`make conformance` and `make inventory-check` in pass 6); P22 and P28 to P41
caught (pass 3, with P33 in pass 4 and P33 and P40 in pass 6), P48 and P49
caught (pass 6), and P50 to P52 caught (this pass); the diff against
`ee7a367` names only Scope files (the review's Scope check, D9; this pass
changed only `mcp/message_bound_live_test.go` and the records). Deviations D2
to D9 are ruled and recorded. Nothing was staged, committed or pushed by this
pass; the owner's Phase 3 commit follows, and the push waits for Phase 6
(V39, D3).

### Deviation D10 (2026-12-19), ruled: one certification for the `main` push and the tag

**Found.** Phase 7 step 3 ran a second three-host `make preflight` and a second
`make vuln-evidence` at the same commit C that Phase 6 certified, for one tag
push. The owner asked to drop it. Read-only evidence in a scratch clone of
`5fe2224` (fabricated receipt and evidence from `scripts/test_cicd_receipt.py`'s
fixtures; no tree file written): the receipt is keyed to the commit
(`scripts/cicd_receipt.py:139-140`) and the tag line peels to it (`:339`), so
one receipt qualifies both lines; the evidence is single use (`:372`), so the
two lines must be verified in one run (one run over both lines exited 0 with
two `accept` lines; `main` then the tag in separate runs exited 1, "already
consumed"; at 3,710 s both receipt and evidence were refused). `verify.yml`
has no tag trigger and no release job; the global pre-push hook is the
disclosure guard only.

**Ruling.** The owner, 2026-12-19, verbatim: "do this, yes", to "Should I amend
0024 and 0025 so one three-host preflight certifies both the main push and the
v0.2.0 tag (dropping P7's re-run), and let 0024 P4 and 0025 P0 run side by
side?"

**Done (records only).** MADR rows V39 and V40 amended (V40's old steps
struck); V41's check cell points to Phase 6 step 3; rows V58 (open), V59, V60,
V61 and V62 added; plants P53 and P54 added. This PLAN: Prerequisites, Phase 4
note, Phase 6 steps 3 to 5 and its exit criterion, Phase 7 (steps 1 to 4
struck or reworded; P16 and V32 unchanged at step 5), the row-to-check map,
Verification and the Completion Criteria, each marked "amended 2026-12-19".
0025's pair mirrors it (H26, H29 and the new H35, H36).

**Not done, and why.** Row V58 (the tag push relative to the `verify` run of C)
is open, so Phase 7 step 4 is not executable until the owner rules; the MADR's
`status` is left `accepted` for the coordinator to set. P53 and P54 are not yet
run: plants run at execution, on scratch clones.

**Ruled, 2026-12-19 (records only).** The owner ruled V58, verbatim: "Tag waits
for green verify (Recommended)": push `main`, wait for a green `verify` run of
C, then push the tag inside the hour; past the hour, Phase 6 steps 1 and 2 run
once more and the tag line is verified alone; no red commit is tagged. With it
D10's amendment is ruled in full. Done: MADR row V58 decided, its Decision
Outcome paragraph and its options section annotated; this PLAN's Phase 6 step
5, Phase 7 step 4 (ii) and (iii) and exit criterion, the row-to-check map,
Verification and the Completion Criteria annotated; plant P55 added. The
missing-case review of this pass added MADR row V63 (a `verify` run that ends
neither green nor red), open; until it is ruled such a run stops for the owner.
Mirror: 0025 H35. Not done: P55 is not run (plants run at execution).

**Ruled, 2026-12-19, V63 (records only).** The owner ruled V63, verbatim: "One
rerun if outside tests (Recommended)". Done: MADR row V63 decided (the rule,
how "outside the test steps" is decided from the failed jobs' step names, and
plants P56 and P57), its options section and the "does not cover" list
annotated; this PLAN's Phase 7 step 4 (ii), the row-to-check map and the
Completion Criteria (P1 to P57) amended; 0025 H35 mirrors it. No row of this
pair is open. Not done: P56 and P57 are not run (plants run at execution).

### Record pass, 2026-12-20 (records only): the `v0.2.0` path

Owner rulings of 2026-12-20, verbatim: "Into 0024 Phase 4/5" (the Windows
test defect); "Skip the pin commit by SHA (Recommended)" (0027 N13); "Fix in
v0.2.0 via a 0019 phase (Recommended)" (0019's outbound half); "Split H13 into
two eras (Recommended)" (0025 only). Done: MADR row V64 added and V35 amended,
a dated More Information note; this PLAN's Scope (`scripts/test_make_tasks.py`),
Prerequisites (the 0027 N13 bullet, the 0019 Phase 6 prerequisite, the phase
order), Phase 4 step 6 and its exit criterion, Phase 4's V62 note, Phase 5
step 2 and its exit criterion, the row-to-check map (V35, V64) and the
Completion Criteria (V01 to V64, P1 to P59; *P60 added by the second pass of the same day below*). The MADR and this PLAN stay
`accepted`: every row is decided, and Phase 5's start waits on 0019's open row
L13 through the Prerequisites, not on a row of this pair. Not done: nothing
built; P58 and P59 run at execution.

### Record pass, 2026-12-20, second (records only): 0019 L13 ruled

The owner ruled 0019's L13, verbatim: "Skip it by SHA, like the pin commit
(Recommended)". Done: MADR row V35 amended (its check text: three ranges around
Q, 0019's Phase 6 commit, and P, the 0027 pin commit, Q's own list equal to
0019 Phase 6's, Q an ancestor of P; plant P60); this PLAN's Prerequisites (the
0019 bullet: L13 ruled, the rows widened to L1 to L20 by L10's ruling "Cover
both in Phase 6 (Recommended)"), Phase 5 step 2 and its exit criterion, the
row-to-check map (V35) and the Completion Criteria (P1 to P60). Phase 5 no
longer waits on L13. The MADR and this PLAN stay `accepted`. Not done: nothing
built; P60 runs at execution with P59.

### Phase 4, pass 1 (2026-12-20)

Owner words, verbatim: "Switch to v0.2.0 (Recommended)" and "Accept 0019; build
v0.2.0 in order (Recommended)"; this phase is first in that order. Built on
`main` at `43af330`, nothing staged or committed.

* **Step 1, comments.** The `Limits` comments in `transport/transport.go` and
  `internal/transporthandle/policy.go` are rewritten (V51) and read back; the
  two bodies are byte for byte equal (a Python comparison of the text from
  `// Limits are` to `type Limits`, 1,758 characters each, `True`). Both now
  open with the same first sentence (the second differed). Added: the frame
  bounds both directions and in-process coding follows it to 64 MiB; the
  receiver rule; peers raise it together, and `EventBytes` on HTTP;
  `InMemory` and `Stdio()` at the defaults; `StdioWithLimits`; V50's value cap
  in both directions. The `ImageResult`, `TextResult`, `ErrorResult` and
  `ResourceLinkResult` comments (V04, V05, V12, V14 to V17, V56) and
  `textBlock`'s are rewritten and read back. `gofmt -l`, `go build ./...` and
  `go vet` over the three packages exit 0.
* **Step 2, CHANGELOG.** An empty `## [Unreleased]` above `## [0.2.0] -
  2026-12-20`. Added: `ImageResult`, `ResourceLinkResult`, `ResourceError`,
  `StdioWithLimits`. All four are new against the `v0.1.0` tag, which is what
  the entry is read against; 0025 Phase 0's finding (against `23c8bca` only
  `ResourceError` and `StdioWithLimits` are new, `ImageResult` and
  `ResourceLinkResult` having landed in `2773211`) is a different baseline, so
  V31 is followed as written and nothing conflicts. Changed: the two direct
  requirements, the lift, the value cap, V54's error kinds, the D8 emit
  change, the panic documentation. Fixed: 0019's tolerance, worded for
  `ping`, `notifications/initialized` and `notifications/roots/list_changed`
  with absent or null params, with or without layers. 0019 L11 says its
  Phase 6 makes no CHANGELOG edit and the read-back is at Phase 5, so this
  phase writes the bullet and no conflict arises. `RedactMeta` and
  `RedactedMeta` are left for 0025's Phase 3. The date is the day the owner is
  expected to commit (V41 corrects it if the certified commit is dated
  otherwise).
* **Step 3, annotations.** 0016 MADR rows FA39, FA40, FA42 and FR40, and 0019
  MADR (before its Consequences), each dated 2026-12-20 and each pointing to
  the 0024 MADR by full filename; the decided text above each stands.
* **Step 4, statuses.** The pair stays `accepted`; the `docs/README.md` row of
  this PLAN records the phase.
* **Step 5, report.** Given in the hand-back, not edited into magictools; the
  facts are those of the MADR's More Information.
* **Step 6, V64.** `scripts/test_make_tasks.py`: `home_environment()` (the
  four variables, each only when present) merged into all 13 cleared
  environments, and `test_cleared_environment_keeps_home`. Red at `HEAD` on
  the Windows laptop (native): exit 1, four errors (`Could not determine home
  directory.`) and one failure. Green: the Windows laptop exit 0, this macOS
  machine exit 0 (27 tests). Plant P58 (the helper returns `{}`), on a scratch
  clone: this macOS machine exit 1, `FAIL cleared environment lost HOME`; the
  Windows laptop exit 1, the `Path.home()` errors return with the same FAIL
  line. `git diff -- scripts/test_make_tasks.py` changes only the helper, its
  uses and the new test.
* **Gates.** `make inventory-check`, `make check-records`, `make markdownlint`
  and `make docs-check` exit 0 (65 files linted, 0 issues). No full preflight:
  that is Phase 6. The inventory does not name Python tests, so no entry is
  added.

Exit criterion met, awaiting the owner's commit.

### Phases 5 to 8 (2026-12-21)

This PLAN's Phases 5 to 8 ran jointly with 0025's Phases 4 to 7, whose Execution Record holds the detail of Phase 5 (local gates) and the first preflight and push; this entry records the tag push and the proxy check (this PLAN's Phases 7 and 8). The fix commit F, `bc047aa`, was certified by a new three-host preflight and `vuln-evidence`.

- Candidate C = `bc047aa` (the fix commit F). CI `verify` run 50893549222 on C succeeded, all 7 jobs green (both Windows jobs included), at 21:12:12Z. Preflight at C ended 20:09:46Z, `vuln-evidence` 20:10:12Z; `verify-receipt` accepted the `main` line and the tag line at about 20:36Z; `main` pushed 20:37Z (`5c71651..bc047aa`). The earlier push at C1 = `5c71651` (17:45Z) went red on Windows only, which led to F.
- Tag push: after the disclosure guard over the tag line (exit 0) and `git ls-remote origin refs/heads/main` printing `bc047aa`, the owner's word, `v0.2.0` pushed 2026-12-21T21:21:39Z. The tag is annotated; its object `b9aa0de` peels to `bc047aa`.
- Check (step 5 / V29): `git ls-remote --tags origin refs/tags/v0.2.0 'refs/tags/v0.2.0^{}'` printed two lines: `b9aa0de6c5dfeb7f9e3ec9b2941fd542f42f49e6 refs/tags/v0.2.0` and `bc047aad5ce7efa338e896bd5b908258537a378e refs/tags/v0.2.0^{}`; the peeled SHA equals C.
- Proxy check (scratch module, V34's environment: `GOPROXY=https://proxy.golang.org`, `GOSUMDB=sum.golang.org`, `GOPRIVATE`, `GONOPROXY`, `GONOSUMDB` empty, `GOFLAGS=-mod=mod`, `GOWORK=off`; first read, no wait needed). `go list -m github.com/maccavelli/go-mcp-lib@v0.2.0` printed exactly `github.com/maccavelli/go-mcp-lib v0.2.0`; `go list -m -retracted -json` of it printed Path, Version `v0.2.0`, Time `2026-12-21T19:13:22Z`, GoMod, GoVersion and Origin (Hash `bc047aad5ce7efa338e896bd5b908258537a378e`, Ref `refs/tags/v0.2.0`) and no `Retracted` field; `go list -m -json ...@latest` named `v0.2.0`. Plant P17: the same `go list -m` at `v0.9.9` exited 1, `404 Not Found ... invalid version: unknown revision v0.9.9`. A program referencing `(*mcp.Server).RedactMeta` and `mcp.RedactedMeta` built against `v0.2.0` (`go get` exit 0, `go build ./...` exit 0, `go mod verify` "all modules verified"). Script and output are in the session scratch evidence directory (`proxy.py`, `proxy.out`).
- Ruling, verbatim: "Skip F; record after tag push (Recommended)". The fix commit F is skipped by SHA like P and Q in 0024 V35 and 0025 H31; written into 0024 MADR V35, 0024 PLAN Phase 5 step 2, 0025 MADR H31 and 0025 PLAN Phase 4 step 2 (amended 2026-12-21, after the push, so the certified candidate stayed F).
- Deviation (2026-12-21), ruled, verbatim: "Push the tag now; record a deviation". The tag push came at 21:21Z, past the one-hour window from the preflight and `vuln-evidence` (closed about 21:10Z), because CI's `verify` run took longer. By 0024 V61 the preflight and `vuln-evidence` would run once more and `verify-receipt` be fed the tag line alone. The owner waived that re-run: C was unchanged, it was `main` on origin, CI was green, and the receipt had already accepted the tag line. No other step changed.
- Review follow-ups (code review of F, ready on code), not done here: (1) `scripts/make_tasks.py:115`, the `not entry.is_file()` leg, has no test; add a Windows-layout case with `npm.cmd` but no `node_modules/npm`; (2) open question: the in-place npm upgrade may drop Node's builtin `node_modules/npm/npmrc` (npm 12.2.3's `files` omits it), which could change the runner's later global prefix; no gate runs `-g` after `setup-ci-npm`, so likely harmless.
- Completion: every Completion Criteria box is met; the findings are reported to the coordinator in the hand-back. Status `implemented` (this repository's PLAN vocabulary; the plan's work is complete).
