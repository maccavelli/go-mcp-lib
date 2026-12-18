---
status: accepted
date: 2026-12-15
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

Out: every other source, test, script, gate, profile or workflow file; any
emitter logic, profile, schema input, pin or exported declaration of the
generated package (V49); any new dependency (V26); an `AudioResult` (V19); a
`Limits` parameter on `transport.InMemory` (V52); a `FrameBytes` getter; making an over-frame inbound
message per-request (V47); the server `extensions` declaration (V20); 0016
Phase 6, 0019 Phase 4 (S5), 0020 Phase 3, 0023's open cases, the tasks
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
  them. Phase 7 needs the owner's annotated tag on the certified commit.
* *Amended 2026-12-15 (V57):* Phase 5 starts only after 0025's Phases 1 to 3
  are complete, unless the owner has invoked 0025 H34's fallback.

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
    | P35 the value-count check removed from `limits.raw` | `TestInboundValueBound`; `TestOutboundValueBound` |
    | P36 `StdioWithLimits` ignores its `Limits` and resolves the defaults | `TestStdioWithLimits` case `frame-raised` |
    | P37 the `Field` decode call in `protocol/codecs.go` (`:63`) put back to `codec.DefaultBounds()` | `make generate-check` reports drift on `codecs.go`; `TestMessageBoundSites` |
    | P38 `limits.raw` passes `codec.DefaultBounds()` to `ValidateRaw`, dropping the session's frame and depth | `TestMessageBoundSites`; `TestLargeResultsFollowFrame` |
    | P39 `cloneValue` (`mcp/snapshot.go:7`) given the literal `codec.Bounds{MaxFrameBytes: 4 << 20, MaxDepth: 64, MaxTokenBytes: 256, MaxExponent: 1024}` | `TestMessageBoundSites`, naming `mcp/snapshot.go`, `cloneValue` and the literal |
    | P40 the outbound writers skip the count (inbound kept) | `TestOutboundValueBound` (the receiver ends its session instead) |
    | P41 `NotifyProgressWithParams` keeps `ErrTransport` for a transport `ErrLimit` | `TestDefaultFrameErrorKinds` case `server-progress` |

12. Add the new tests to `tools/test-inventory.json` (`make inventory-check`
    through `run-heavy`, exit 0).

Exit criterion: no blocker; V44 to V50, V53 and V54 tested and green; the
generator gates of step 5 and step 10 passed; P22 and P28 to P41 caught; the
diff names only Scope files.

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

Exit criterion: the CHANGELOG entry names both helpers, `ResourceError`,
`StdioWithLimits`, the lift, the value cap, V54's error-kind changes and every
behaviour ruled; the comments and annotations read back.

*Amended 2026-12-15 (V57).* After this phase, 0025's Phases 1 to 3 run under
0025's PLAN; 0025's Phase 3 adds its Added item (`RedactMeta`,
`RedactedMeta`) to the `[0.2.0]` entry step 2 wrote. Phase 5 waits for them.

### Phase 5: local gates and staging for the owner's commit

1. On this macOS machine through `run-heavy`, one at a time: `make pre-add-check`,
   `make coverage-check` (every package at or above 80%), `make inventory-check`,
   `make generate-check`, `make docs-check`; then `make check-records` and
   `make markdownlint`. Exit 0 each.
2. `git diff --name-only 23c8bca` names only Scope files (V35) *(amended
   2026-12-15, V57: files in the union of this Scope and 0025's PLAN Scope)*;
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
2026-12-15:* lies within both Scope lists); P47 caught.

### Phase 6: three-host gates and the `main` push (V39)

1. At the owner's commit C, from this macOS machine and unwrapped, run
   `make preflight` once (it queues its legs: this macOS machine through
   `run-heavy`, the Linux machine and the Windows laptop in native Windows
   through `run-on-host`). Nothing runs on WSL. Check: exit 0; exactly three
   legs; no log line naming `wsl` or `--distro` (V30). Plant P19: a scratch copy
   of the preflight log with one added `wsl` line, and one with a `--distro`
   line, are each flagged by the same check.
2. `make vuln-evidence` through `run-heavy`, exit 0.
3. Write the line `refs/heads/main <C> refs/heads/main <origin/main SHA>` to a
   scratch file with the file tool, then `make verify-receipt` with that file on
   stdin, exit 0 and `accept refs/heads/main <C>`. Plant P20, run before this
   step: the same command fed the line of a commit with no receipt exits 1
   naming the missing receipt.
4. Run the global pre-push disclosure guard over the outgoing commits (V38),
   fed its ref line from a file.
5. The owner pushes `main` on an explicit ask, within the hour of steps 1 and 2
   (V39); past the hour, steps 1 to 3 repeat. The `verify` run of C is green; a
   red run, or a red preflight, is V41: a fix commit, then Phases 5 and 6 again.

Exit criterion: certified three-leg receipt; `verify-receipt` accepted C; green
`verify` run on C.

### Phase 7: tag gates and the tag push (V40)

1. Before the tag: the CHANGELOG's `## [0.2.0] - <date>` equals
   `git show -s --format=%cs <C>` (V41); a mismatch is V41's fix commit, and
   Phases 5 and 6 run again. Plant P21: the same comparison over a scratch
   CHANGELOG with another date reports the mismatch.
2. The owner runs `git tag -a v0.2.0 <C>` with a message of their choosing, on
   an explicit ask; `HEAD` stays at C.
3. `make preflight` again at C, three legs, checked as Phase 6 step 1;
   `make vuln-evidence` again; `make verify-receipt` fed, from a file, the line
   `refs/tags/v0.2.0 <tag object SHA> refs/tags/v0.2.0 0000000000000000000000000000000000000000`,
   exit 0 and `accept refs/tags/v0.2.0 <C>`; the disclosure guard.
4. The owner runs `git push origin v0.2.0` on an explicit ask, within the hour.
5. Check (V29): `git ls-remote --tags origin refs/tags/v0.2.0 'refs/tags/v0.2.0^{}'`
   prints two lines, and the `^{}` SHA equals C. Plant P16: the same read in a
   scratch repository with a lightweight tag prints one line. V32:
   `git tag -l 'fleet/*'` and `git ls-remote --tags origin 'refs/tags/fleet/*'`
   list only `fleet/v0.1.0`.

Exit criterion: the tag exists on origin, annotated, on the certified commit.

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
| V40 | the same for the tag | 7 |
| V31, V41 | CHANGELOG read back; markdownlint; docs-check; the date check; P21 | 4, 5, 7 |
| V34 | proxy reads; P17 | 8 |
| V35 | `git diff --name-only 23c8bca` (*amended 2026-12-15:* against the union of both Scope lists) | 5 |
| V36 | run logs; `run-heavy --status` | 0, 2, 3, 6, 7 |
| V37 | `make coverage-check`, `make inventory-check`; P15 | 2, 3, 5 |
| V38 | disclosure guard | 6, 7 |
| V44 | `TestMessageBoundsKeepDefaults`, `TestMessageBoundSites`; P32 | 3 |
| V45 | `TestMessageBoundSites`, `TestLargeArgumentsFollowFrame`, `TestLargeJSONResultFollowsFrame`; P22, P28 to P30, P37 to P39; repeat race | 3 |
| V46 | `TestLargeResultsFollowFrame`, `TestOverFrameResultFailsRequest`, `TestMessageCeiling`; P31; repeat race | 3 |
| V47 | `TestReceiverOverFrameEndsSession`, `TestInboundOversizeClassified`; P33 | 3 |
| V48 | `TestDefaultFrameErrorKinds`, `TestOverFrameResultFailsRequest`; P34 | 3 |
| V49 | the regeneration commands and the `generate` receipt's `data.changed`; `make generate-check`; `make test MODULE=generator`; `make conformance`; P22, P37 | 3, 5 |
| V50 | `TestInboundValueBound`, `TestOutboundValueBound`; P35, P40; repeat race | 3 |
| V51 | comments read back and compared | 4 |
| V52 | out of scope; V51's comment | 4 |
| V53 | `TestStdioWithLimits`, `TestNativeStreamOwnership`'s new case; P36; repeat race | 3 |
| V54 | `TestDefaultFrameErrorKinds`, `TestOutboundValueBound`; P41; Phase 0 kind probe; repeat race | 0, 3 |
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
  `make verify-receipt` exit 0; `verify` green on the candidate.
* Phases 7 and 8: the second gate, the `ls-remote` and proxy reads above.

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

* [ ] The MADR `accepted` (O5, O6, V53 and V54 ruled 2026-12-15).
* [ ] Every decided row ~~V01 to V56~~ V01 to V57 (*amended 2026-12-15*)
  checked or recorded out of scope with its reason.
* [ ] ~~P1 to P46~~ P1 to P47 (*amended 2026-12-15*) seen failing on scratch
  copies.
* [ ] The generator gates passed with drift in `codecs.go` and
  `generated-manifest.json` only.
* [ ] `make preflight` certified the candidate on three hosts; `verify` green.
* [ ] `v0.2.0` annotated on origin, peeled to the certified commit, after the
  second gate.
* [ ] The proxy resolves `v0.2.0` and `@latest` names it.
* [ ] The findings reported to the coordinator.
* [ ] This PLAN's status `complete`.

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
