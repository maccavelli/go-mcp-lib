---
status: accepted
date: 2026-12-20
decision-makers: repository owner
consulted: "this repository at 23c8bca (main equal to origin/main, clean); mcp-server-magictools at 36010d3: 0044-MADR-build-hfsc-into-fleet-as-the-large-content-engine.md (accepted 2026-12-15; rows F7, A1, A20, M12, section 10, Appendix A.4 and A.5) and 0046-MADR-build-cssa-into-fleet-as-the-telemetry-and-logging-engine.md row Y7; this repository's 0002, 0016, 0019, 0020 and 0022 records and 0002-REPORT-public-runtime-sdk-forwarding-audit.md (F06); owner rulings on O1 to O4 and on the push gates (2026-12-15); owner rulings on O5, O6, V53 and V54 (2026-12-15); record pass 2 probes and the record review's probes on scratch clones of 23c8bca; 0025-MADR-add-a-pre-observation-request-hook.md and the owner's ruling on its H26 and re-acceptance of this record (2026-12-15)"
informed: "mcp-server-magictools (0044 P5 waits on this record's tag; 0044 rows G4 and G5 depend on rows V08 and V22 here; 0046's cssamcp rebuilds when fleet/go.mod moves); mcp-server-duckduckgo (pinned to fleet/v0.1.0 at this repository's old fleet path)"
---

# Release core v0.2.0 with the image and resource-link helpers, a resource error and a frame-governed codec bound

## Context and Problem Statement

mcp-server-magictools' record
`0044-MADR-build-hfsc-into-fleet-as-the-large-content-engine.md` (accepted
2026-12-15) has a decided row, F7. The owner ruled, verbatim, "go-mcp-lib
v0.2.0 first". The row's text: a go-mcp-lib record "ships `ImageResult` and
`ResourceLinkResult` (on its `main` since `2773211`) and cuts core `v0.2.0`
before P5. That record lifts the hub's go-mcp-lib pause for this purpose only.
Its acceptance, its tag and the tag's push are a hard prerequisite of P5." F7
also says that HFSC's P0 checks against go-mcp-lib (0044 rows A1, A20, M12) run
at the `main` commit this record will tag, and that a fix they need goes into
this record before the tag.

This is that record. It does not invent the two helpers. Both were decided
under
[0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md](0016-MADR-adopt-go-mcp-lib-in-first-fleet-consumers.md)
rows FA29 (amended), FA39 and FA40 (owner, 2026-12-10), and built in 0016 Phase 8
as commit `2773211`, after the `v0.1.0` tag. No tag has been cut since.

The owner's rulings of 2026-12-15 on this record's first draft widened it
beyond "release the helpers" (the slug keeps the original name, because the
files are named by it):

* O1: both helpers check their MIME type, and `ImageResult` rejects empty
  data (rows V04, V05, V14).
* O2: the 4 MiB in-process codec bound is lifted, so that the transport's
  `FrameBytes` governs message size. This changes code that `cmd/mcpgen`
  generates (rows V08, V44 to V52).
* O3: a new exported constructor, `mcp.ResourceError(uri)`, gives a resource
  handler the `-32602` error with `data: {"uri": …}` that 0044 needs without
  go-sdk (rows V22, V42, V43).
* O4: 0019's built change ships in the tag (row V28).
* Push gates: preflight, vulnerability evidence and receipt verification
  ~~before the `main` push and again before the tag push (rows V39, V40)~~
  *(amended 2026-12-19: once, at the certified commit, for both the `main` push
  and the tag push; rows V39, V40, V58 to V61)*.

The owner's further rulings of 2026-12-15, on the record review of the second
draft:

* O5: the transport's frame is the one per-message bound and the in-process
  ceiling is a fixed 64 MiB (row V44).
* O6: the number of JSON values in one frame is capped (row V50).
* V53: a second new exported constructor, `transport.StdioWithLimits`, so that
  a stdio server can raise its frame (row V53).
* V54: at the default frame, over-frame tool arguments and an over-frame
  progress notification both return `ErrResourceLimit` (row V54).

What is decided here is the release contract of the two helpers, of
`ResourceError` and of `StdioWithLimits` (how each treats every input it can
meet), the design of the lifted bound, whether `v0.2.0` guarantees HFSC's A1,
A20 and M12 assumptions, and the release itself.

The pause. A hub ruling paused go-mcp-lib on 2026-12-06. The owner lifted it on
2026-12-13 for the fleet move only (0016 FR01), and widened it once for 0022.
0044 F7 lifts it for this record's purpose; the rulings on O2, O3 and V53 widen
that purpose to the codec bound, the resource error and the stdio constructor,
and nothing else.

### Grounding facts (at `23c8bca`)

| Fact | Evidence |
| :--- | :--- |
| `ImageResult(mimeType, data string) (*p.CallToolResult, error)` builds one block through `p.ContentBlockFromImageContent` and wraps a failure as `ErrProtocol` "image content rejected" | `mcp/results.go:39-51` |
| `ResourceLinkResult(link p.ResourceLink, summary string) (*p.CallToolResult, error)` sets `link.Type = "resource_link"`, builds the link through `p.ContentBlockFromResourceLink`, and appends a text block of `summary` | `mcp/results.go:53-64` |
| `textBlock` replaces invalid UTF-8 with U+FFFD ~~and cannot fail~~. *Amended 2026-12-15 (Phase 0 deviation D1):* it panics when the text block's encoding exceeds the in-process codec bound (4 MiB at `23c8bca`; the 64 MiB ceiling after V44), the panic its comment calls unreachable; row V56 | `mcp/results.go:66-74`; PLAN Phase 0 pass 1 probe |
| Neither helper exists at `v0.1.0`: that tag's `mcp/results.go` holds `TextResult`, `JSONResult`, `ErrorResult` and `textBlock` only | `git show v0.1.0:mcp/results.go` |
| Existing tests: `TestImageResultOneBlock`, `TestImageResultOversizePerRequest`, `TestResourceLinkResult`; all three are in `tools/test-inventory.json:956-964` | `mcp/result_helpers_phase8_test.go:15-154` |
| `TestOwnedPublicAPI` fails on an unreviewed or stale exported name in package `mcp` and on SDK reachability. It records each name's type from the current code, so it does not freeze a signature | `mcp/api_external_test.go:20-99`; `:55` registers both helpers |
| Every content-block constructor marshals through `marshalOwned`, which calls `codec.Marshal(value, codec.DefaultBounds())` and then validates against the pinned schema. `CallToolResult` and `ReadResourceResult` encode through `marshalOwned` and decode through `unmarshalOwned` | `protocol/owned.go:183-186,3524-3527,857-865,873-881,889-897`; `protocol/codecs.go:180-205` |
| `codec.Marshal` and `codec.Unmarshal` reject a body longer than `MaxFrameBytes`, which is 4 MiB (4,194,304 bytes) in `DefaultBounds`; the hard cap `validBounds` allows is 64 MiB; depth, numeric-token and exponent bounds are separate fields | `codec/v2.go:14-28,45-50`; `codec/codec.go:16-26,38-46,69-70` |
| The generated `protocol/codecs.go` uses `codec.DefaultBounds()` at seven sites: `Field` decode (`:63`), `NewNumber` (`:78`), the embedded schema (`:138`), the validated instance (`:166`), `marshalOwned` (`:181`), `unmarshalOwned` (`:200`), `decodeVariant` (`:257`) | `protocol/codecs.go`; the template is `cmd/mcpgen/internal/emit/support.go.txt` (same calls at `:63,78,137,165,180,199,256`), embedded at `cmd/mcpgen/internal/emit/emit.go:60` and emitted as `codecs.go` at `:91-100` |
| The bridge between owned values and go-sdk values also uses `DefaultBounds`, in both directions | `mcp/internal/sdkbridge/codec.go:23,34` |
| Other production `codec.DefaultBounds()` calls in package `mcp`: tool arguments (`client.go:497,502`, `tools.go:119,167,265`, `internal/sdkbridge/input.go:24,29,45`), typed output (`output.go:95,102`), `JSONResult` (`results.go:22`), request snapshots (`snapshot.go:7,9`), the request-state digest (`requeststate.go:355,360`), peer `tools/list` results (`peer_results.go:66,70,77,81,96,104`), progress and cancellation notifications (`notifications.go:28`, `subscriptions.go:326`), and library-owned data (capabilities `client.go:110`, `operations.go:22,26`; request meta `client.go:342`; request ids `subscriptions.go:146`; sealed state `requeststate.go:205,282`; schemas `schema.go:220,234`); `internal/validation/exact.go:10`. Outside `mcp` and `protocol`: the transport's raw check starts from `codec.DefaultBounds()` and sets the session's frame and depth (`internal/transporthandle/policy.go:63-65`, function `limits.raw`), and `codec.DuplicateNames` calls `DefaultBounds()` unqualified (`codec/codec.go:58`), with no caller in the module's production files. In all: 43 `codec.Marshal`, `codec.Unmarshal` and `codec.ValidateRaw` calls, plus the `scanRaw` call in `DuplicateNames` | `rg -n 'DefaultBounds\(\)'` over the root module's production files; the review's call list, re-keyed by enclosing function in record pass 3 |
| Every `codec.DefaultBounds()` argument is a call expression; no production file builds a `codec.Bounds` literal outside `codec` itself | the same scan |
| The transport is already the per-session frame authority: `resolveLimits` sets the frame (default 4 MiB; 16 MiB without permission; 64 MiB with `AllowLargeFrames`); inbound frames are read against it and raw-validated with the session's frame and depth before any decode; outbound frames are checked against it | `internal/transporthandle/policy.go:35-69`; `stream.go:105,315-332`; `http_server.go:103,137,158`; `http_client.go:210-222` |
| The raw check `limits.raw` runs in both directions: `limits.check` calls it first (`era.go:207-210`), and `check` runs on inbound frames (`stream.go:109,134`; `http_server.go:158,208`; `http_client.go:331,383`; `era_http.go:99`) and on outbound frames (`stream.go:345`; `http_server.go:519`; `http_client.go:225`) | `internal/transporthandle/era.go`, `stream.go`, `http_server.go`, `http_client.go`, `era_http.go`, `policy.go:62-69` |
| An outbound frame over the sender's frame takes the FA21 path: a response is replaced by a `-32603` error reply "result exceeds the transport frame limit" for the same request, and any other message is refused to its sender with `transport.ErrLimit`. *Amended 2026-12-18 (Phase 3 deviation D8):* not so on the notification emit path (`frameWriter.emit`, `responseGuard.emit`) at `23c8bca` and `ee7a367`: its strict check refused an over-frame notification as `ErrWire` before the write, and a refusal by the write was marked outcome-unknown and ended the session; D8 makes that path refuse it as `transport.ErrLimit` with the outcome known | `internal/transporthandle/stream.go:315-344`; `rawresult.go:178-187,223-230`; `emission.go:67-82` |
| A client request refused by the transport as over-frame is classified `ErrResourceLimit` "request exceeds the transport frame limit" | `mcp/fulfillment.go:140-152` |
| `ServerSession.NotifyProgressWithParams` wraps a send failure as `ErrTransport` "notify progress"; `ClientSession.NotifyProgress` as `ErrTransport` "progress notification failed"; a parameter encoding failure is `ErrProtocol` "progress parameters rejected" | `mcp/session.go:57-63`; `mcp/operations.go:288-293`; `mcp/notifications.go:28-30` |
| `transport.InMemory` takes no `Limits` and uses the defaults | `transport/transport.go:15-18`; `internal/transporthandle/io.go:63-74` |
| `transport.Stdio()` takes no `Limits`: its `Connect` resolves `resolveLimits(Limits{})`, so a stdio server always runs at the 4 MiB default frame. It acquires the native streams at `Connect`, closes stdin on termination and restores the output descriptor state | `transport/transport.go:20-27`; `internal/transporthandle/stdio.go:17-58` (`:29`) |
| `transport.IO` and `transport.Command` take `*Limits` (nil selects the defaults), resolve them at construction and return `(Handle, error)` | `transport/transport.go:57-65,95-101`; `internal/transporthandle/io.go:37-44`; `command.go:36-50` |
| Every fleet sub-server serves through `transport.Stdio` | magictools at `36010d3`, `fleet/stdio/stdio.go:7` |
| go-mcp-lib has no getter that reports a handle's resolved `FrameBytes` | `rg -n 'FrameBytes\(\)'` over the production files finds none |
| The `Limits` comments claim "an explicit 16 MiB frame … can hold it in one read". With the 4 MiB codec bound that claim is false for every result | `transport/transport.go:29-43`; `internal/transporthandle/policy.go:11-25`; record pass 2 probes (below) |
| This was found before: 0002 REPORT F06, "Raised transport limits do not raise owned codec budgets", asked for "immutable per-operation bounds reaching every owned conversion, including generated hooks, without changing default/hard-cap policy or using a mutable global". 0002 PLAN's `TestSA07EndToEndBounds` was never written | `docs/reports/0002-REPORT-public-runtime-sdk-forwarding-audit.md:191-204`; `0002-PLAN-build-schema-driven-mcp-framework.md:1396`; no `SA07` test in the module |
| Generator route: `mcpgen check` renders into scratch, compiles the candidate on three targets and reports drift; `mcpgen generate` does the same, then publishes. `protocol/generated-manifest.json` pins each generated file's SHA-256 (`codecs.go` at `:18`); `tools/r2-candidate-migration.json` retains the last reviewed migration (`codecs.go` at `:10,21`). `scripts/refresh_generation_pins.py` is the standing route for Go-pin-only changes and refuses every other input change. `make generate-check` runs `mcpgen check` and is a heavy leaf | `cmd/mcpgen/check.go:29-98`; `cmd/mcpgen/commands.go:121-158`; `scripts/refresh_generation_pins.py:2-8,138-181`; `scripts/make_tasks.py:24,33,121` |
| The runtime package set is fixed by the layout gate | `scripts/library_layout.py:10-13` |
| `protocol/codecs.go` and `codec/` are unchanged since `v0.1.0` | `git diff --stat v0.1.0 23c8bca -- protocol/codecs.go codec` empty |
| Schema: `ImageContent` requires `data` (`format: byte`), `mimeType` (any string) and `type` `image`; `ResourceLink` requires `name`, `type` `resource_link` and `uri` (`format: uri`), with optional `mimeType`, `size` (integer), `title`, `description`, `icons`, `annotations`, `_meta` | `schema/inputs/2026-07-28/schema.json`, `$defs` `ImageContent` and `ResourceLink` |
| `format: byte` is checked as canonical standard base64; `format: uri` as an absolute RFC 3986 URI | `internal/validation/protocol.go:46-60`; `internal/validation/locations.go:19-24,111-120` |
| `wireError`: an explicit go-sdk `jsonrpc.Error` in the chain keeps its code and data; `ErrProtocol` is `-32602`; anything else `-32603`; the wire message is the outer typed error's text | `mcp/capabilities.go:141-159` |
| A resource handler's error is wrapped as `typed(ErrToolCall, "resource handler failed", err)`, so `-32602` arrives only through an `ErrProtocol` cause and the handler's message never reaches the wire | `mcp/resources.go:215-232` (`:224-226`); probe P-f below |
| `TypedError.Error()` is `"<kind>: <message>"`; a public message is cut at 200 runes with control and format characters replaced by spaces | `mcp/errors.go:70-103` |
| `ServerSession.NotifyProgress` takes a string token; `NotifyProgressWithParams` takes string or integer tokens; `ClientOptions.Progress` receives them | `mcp/session.go:32,48-49`; `mcp/client.go:37-39,124-126` |
| `ClientSession.CallToolWithParams`; a tool handler's `Params` is an independently decoded snapshot | `mcp/operations.go:155`; `mcp/request.go:12-15,38-44` |
| Tags: `v0.1.0` and `fleet/v0.1.0`, both lightweight, both on `e63626a`; no other tag | `git tag -n1 --list`; `git cat-file -t v0.1.0` prints `commit`; 0016 MADR "Tags" row |
| The fleet module was removed in `23c8bca`; `CHANGELOG.md` says `fleet/v0.1.0` stays and no later version is published at the old path | `CHANGELOG.md:14-26` |
| `CHANGELOG.md` `[Unreleased]` lists the fleet removal, the Go 1.27.5 floor and the transport fixes, and does not list `ImageResult`, `ResourceLinkResult` or 0019's legacy ping tolerance | `CHANGELOG.md:17-84`; 0016 PLAN execution record, Phase 8 pass 1, last paragraph (the changelog criterion is not done) |
| `main` since `v0.1.0` carries: 0016 FA37 and FA38 transport fixes, FA39 to FA45, Phase 9 (fleet removal); 0019 Phases 1 to 3 (`53010eb`, legacy ping with absent or null params; 0019 is `proposed`, its S5 open); 0020's Go 1.27.5 floor and two dependencies moved from indirect to direct; 0022's profile; 0023's test and script changes | `git log --oneline v0.1.0..HEAD` (30 commits); `git diff v0.1.0 HEAD -- go.mod` |
| 0016 FR40: "Phase 9 cuts no root tag and no fleet tag, so 0019's fix stays unpublished" | 0016 MADR row FR40 |
| Push gates: the preflight receipt and the vulnerability evidence each expire after 3,600 s; evidence is single-use and a successful `verify-receipt` consumes it; `verify-receipt` reads git pre-push lines (`<local ref> <local sha> <remote ref> <remote sha>`) on stdin and checks each pushed commit; an annotated tag's line is accepted. The installed pre-push hook runs only the disclosure guard, so `make verify-receipt` is run by hand | `tools/cicd-profile.json:607,641-642`; `scripts/cicd_receipt.py:274-276,306-318,321-373`; `scripts/test_cicd_receipt.py:214-222`; the repository's hooks path is the global hooks directory, whose `pre-push` execs `github-disclosure.py` |
| mcp-server-magictools' root `go.mod` does not require go-mcp-lib; its `fleet/go.mod:3,5` says `go 1.27.5` and requires go-mcp-lib `v0.1.0` | magictools at `36010d3` |
| 0044 P5's first step moves magictools' `fleet/go.mod` to `v0.2.0`; the root require arrives with 0044's S4 and P6 change (owner ruling on review item M1, 2026-12-15) | 0044 rows F7, K1; section 15 |
| 0046 Y7: `cssamcp` needs only `v0.1.0` and rebuilds when `fleet/go.mod` moves | magictools 0046 row Y7 |
| Next record number at drafting | `python3 scripts/check_records.py --next` printed `0024` |

Three premises in the request that commissioned this record were checked and do
not hold as stated: the helpers already exist (this record releases them, it
does not add them); `v0.1.0` is a lightweight tag, not annotated; and
magictools' root module has no go-mcp-lib require today, so P5 bumps
`fleet/go.mod` only, and the root require is 0044's S4/P6 work.

### Record pass 2 probes (scratch clone of `23c8bca`, session host, single packages)

Each probe was a throwaway test in the scratch clone; the tree was not touched.
Transports: `transport.IO` over pipes (stream) and the HTTP pair, with
`FrameBytes` 16 MiB, or 64 MiB with `AllowLargeFrames`, and `EventBytes` 16 MiB
with `AllowLargeEvents`, on both ends unless stated.

| Probe | Change in the scratch clone | Result |
| :--- | :--- | :--- |
| P-a | none | An `ImageResult` of 3,145,728 base64 characters is delivered. The same block twice in one result fails that request ("request failed"). At 5,242,880 characters: `ImageResult` returns `ErrProtocol` "image content rejected"; `ContentBlockFromAudioContent` fails "codec: offset 0: frame is 5242929 bytes; limit is 4194304"; a `BlobResourceContents` read fails "frame is 5242948 bytes; limit is 4194304"; 5 MiB tool arguments fail on the client, "tool arguments rejected". Identical at 16 and 64 MiB frames, stream and HTTP; the session survives every case |
| P-b | the seven `codecs.go` calls use a 64 MiB frame bound | construction succeeds; every result over 4 MiB still fails its request: the sdkbridge conversion is a second choke point |
| P-c | P-b plus `sdkbridge/codec.go` at 64 MiB | a 5 MiB image, two 3 MiB images in one result, 5 MiB audio and a 5 MiB blob read are delivered at 16 and 64 MiB frames, stream and HTTP; the 5 MiB image arrives with all 5,242,880 characters. With the default 4 MiB frame on both ends, the 5 MiB result fails that request and the session survives; at a 16 MiB frame a 20 MiB image fails that request and the session survives. 5 MiB tool arguments are still rejected on the client (`client.go:497`). The existing `./mcp`, `./mcp/internal/sdkbridge`, `./internal/contracttest`, `./codec` and `./internal/validation` tests pass |
| P-c2 | P-c; server 16 MiB, client at the default frame | the 5 MiB result ends the client's session: "mcp: resource limit error: connection terminated" (`ErrResourceLimit`, `transport.ErrLimit`), on stream and on HTTP |
| P-d | `codec.DefaultBounds` itself at 64 MiB | every case passes, 5 MiB arguments included: nothing inside go-sdk bounds a message below the frame |
| P-e | `codec.Unmarshal` into `any`, bound 64 MiB | a dense array `[0,0,…]` allocates 248,205,136 bytes in total at 4 MiB of input (59×), 1,128,874,168 at 16 MiB (67×), 4,365,426,888 at 64 MiB (65×); one string of the same size allocates 3.0× its size |
| P-f | none; a resource template handler's error, modern era, in-memory pair | a plain error: `-32603`, message "mcp: tool call error: resource handler failed", no `data`. A `TypedError` of kind `ErrProtocol`: `-32602`, same message. The same with a go-sdk `jsonrpc.Error` cause carrying `{"uri":…}`: `-32602`, that `data`, same message |
| P-g | none; `mime.ParseMediaType` | `""` fails; `png` parses as `png`; `image/` fails; `Image/PNG` parses as `image/png`; `" image/png"` (leading space) parses; `image/\xff` fails; `image/*`, `image/svg+xml`, `text/plain` and `application/vnd.maccavelli.hfsc.manifest+json` parse |

### Record review probes (scratch clones of `23c8bca`, session host, single packages)

The record review of the second draft ran these as throwaway tests; the tree was
not touched. "Lifted" means a clone with O5 (a) applied to the template, the
regenerated `codecs.go` and the `mcp` call sites.

| Probe | Change in the scratch clone | Result |
| :--- | :--- | :--- |
| P-h | none; go-sdk's own decode of a `tools/call` params object whose `_meta` holds a dense array | 49.2× the input at 4 MiB (206,257,944 bytes allocated), 57.3× at 16 MiB (961,104,880); a `structuredContent` of the same shape, 24.0× |
| P-i | none; one raw `tools/call` frame whose `_meta` holds a dense array `[0,0,…]`, sent over `transport.IO` pipes, allocation measured end to end | at the default frame, a 3 MiB frame (3,145,936 bytes) is accepted and allocates 1,146,665,264 bytes (364.5×). At a 16 MiB frame: the same 3 MiB frame allocates 1,146,061,144 (364.3×); a 15 MiB dense frame allocates 1,097,244,128 (69.8×) before the owned 4 MiB bound rejects it ("canonical request rejected", `-32602`); a 15 MiB string, 391,364,096 (24.9×) |
| P-j | none; `codec.ValidateRaw` at a 64 MiB bound against a value count (one per JSON token other than a closing `]` or `}`; member names count) that stops above 2,097,152 | a 63 MiB string: `ValidateRaw` 46 ms, count 57 ms (3 values). A 63 MiB dense array: `ValidateRaw` 554 ms, count 20 ms, stopping at 2,097,153. A 4 MiB dense array: 2,097,148 values, under the cap |
| P-k | none, then lifted; at the default frame on both ends, 5 MiB tool arguments and a 5 MiB server progress message | at `23c8bca`: arguments `ErrProtocol` "tool arguments rejected" (stream and HTTP); progress `ErrProtocol` "progress parameters rejected". Lifted: arguments `ErrResourceLimit` "request exceeds the transport frame limit" (stream and HTTP); progress `ErrTransport` "notify progress". The session survives every case, and the next call succeeds |
| P-l | lifted; `cmd/mcpgen` `check`, the migration record archived and replaced, `generate`, `make generate-check`, then the generator module's tests, through `run-heavy` | `check` exit 1, drift exactly `codecs.go` and `generated-manifest.json`; `generate` exit 0, its receipt's `data.changed` is exactly those two files; `make generate-check` exit 0. One `make test MODULE=generator` run exited 2 on `TestRepairA11ActualProduct`, which reads the retained migration record; a run on a fresh scratch clone that followed the same route exited 0 (616 tests). Phase 3 records which it reproduces; a red generator run there is a deviation |

## Decision Drivers

* F7's ruling: core `v0.2.0` exists, tagged and pushed, before 0044 P5.
* The release contract must be explicit for every input state, with a test
  per state and a plant per guard, before it is frozen in a tag that can never
  move.
* The owner's rulings of 2026-12-15 (O1 to O4, push gates), each recorded as a
  decided row.
* `FrameBytes` is the one setting a consumer raises to carry larger messages;
  after this record it must be true in both directions, and its comments must
  say what it does.
* No new exported name beyond `mcp.ResourceError` and
  `transport.StdioWithLimits`; no new dependency; no change to the default
  frame, the hard caps or the generated API (0002 REPORT F06: no mutable
  global, no change to "default/hard-cap policy"). *Amended 2026-12-15 (0025
  H26):* `v0.2.0` also carries 0025's two names, `(*Server).RedactMeta` and
  `RedactedMeta`, decided under that record (row V57).
* The lifted pause covers only these helpers, the resource error, the codec
  bound, the stdio constructor and their release. Anything else waits for its
  own record.
* go-mcp-lib keeps its go-sdk dependency; magictools never imports go-sdk, so
  every API HFSC needs must be reachable through `mcp`, `protocol` and
  `transport`.
* Local first: checks pass on this macOS machine, the Linux machine and the
  Windows laptop in native Windows before any push. WSL is deferred (0022), and
  `make preflight` runs three roles.

## Considered Options

* A. Release `main` as `v0.2.0` with the helpers as built under 0016 FA39 and
  FA40: pin every input state with tests, pin 0044's A1, A20 and M12 with
  tests, add what the rulings on O1 to O3 require, complete the CHANGELOG,
  then an annotated tag by the owner behind the ruled push gates.
* B. Reopen the helpers' API first: `ImageResult` takes a `p.ImageContent`
  (annotations and `_meta`), and an `AudioResult` is added.
* C. A release branch from `v0.1.0` that cherry-picks only `2773211`, tagged
  `v0.2.0`.
* D. No go-mcp-lib release; HFSC builds blocks with the `protocol` constructors
  on `v0.1.0` (0044 F7's option (b), which the owner rejected).

## Decision Outcome

Chosen option: "A", because it is the ruling F7 describes, it freezes an API
the owner already decided (FA39, FA40) plus the two constructors the owner added
(O3, V53), it keeps one line of history (C would publish a `v0.2.0` without the Go
1.27.5 security floor and the transport fixes on `main`), and it turns HFSC's
unverified assumptions about go-mcp-lib into tests the tag guarantees.

No row is open: O5 and O6, the two design choices inside the owner's ruling on
O2, were ruled on 2026-12-15 (rows V44, V50), with V53 and V54. The owner
accepted this record on 2026-12-15, verbatim: "Accept both (Recommended)".

*Amended 2026-12-15 (0025 H26), re-accepted the same day.* The owner ruled
that
[0025-MADR-add-a-pre-observation-request-hook.md](0025-MADR-add-a-pre-observation-request-hook.md)
ships in `v0.2.0` with this record, verbatim: "Fold into v0.2.0
(Recommended)". The release adds four exported names, and its tag waits for
0025's build (row V57; the amendment below). The owner re-accepted this record
with the amendment on 2026-12-15, verbatim: "Accept all, commit
(Recommended)". ~~No row is open.~~

*Amended 2026-12-19 (single certification, V40; owner ruling quoted there).*
~~Row V58 (does the tag push wait for `verify` on C) is **open**: until the owner
rules on it, the release gate of Phases 6 and 7 is not decided, and by the
record format this record is `proposed` for that row. No other row is open;
V59 to V62 are decided. The `status` field is left to the coordinator, who
commits the amendment.~~

*Ruled 2026-12-19.* The owner ruled V58, verbatim: "Tag waits for green verify
(Recommended)" (row V58). With it the single-certification amendment is ruled
in full: V39, V40 and V58 to V62 are decided, and the front matter stays
`accepted`. The missing-case review of the same pass added V63 (a `verify` run
that ends neither green nor red), ~~which is **open**; by the record format this
record is `proposed` for that row until the owner rules it, and the `status`
field is left to the coordinator, who commits the amendment~~ *ruled the same
day, verbatim: "One rerun if outside tests (Recommended)" (row V63). No row of
this record is open, and the front matter stays `accepted`.*

### State table

Each row is decided (outcome, the test that pins it), out of scope (reason), or
open. Plants are listed in the PLAN; each is seen failing on a scratch copy,
never in the tree.

| ID | Condition | Status and outcome | Check that pins it |
| :--- | :--- | :--- | :--- |
| V01 | The API added, its names, placement and signatures | decided (owner, 0016 FA39 and FA40, 2026-12-10; owner rulings on O3 and V53, 2026-12-15): `ImageResult(mimeType, data string) (*p.CallToolResult, error)` and `ResourceLinkResult(link p.ResourceLink, summary string) (*p.CallToolResult, error)` stay in `mcp/results.go`, beside `TextResult`, `JSONResult` and `ErrorResult`, with these signatures. This record adds exactly two exported names: `ResourceError(uri string) error` in package `mcp` (V22), and `StdioWithLimits(limits *Limits) (Handle, error)` in package `transport` (V53). The codec lift (V44) and the value cap (V50) add no exported name. All are frozen by the tag. *Amended 2026-12-15 (0025 H26; re-accepted):* `v0.2.0` adds four exported names: these two and 0025's `(*Server).RedactMeta` and `RedactedMeta` in package `mcp` (0025 H03), which 0025 decides and tests (V57) | `TestOwnedPublicAPI` (names in `mcp`; `ResourceError` registered beside the helpers at `api_external_test.go:55`, then 0025's `RedactedMeta`); V24's API comparison (signatures, both packages; it lists exactly ~~these two added names from this record~~ the four added names of the joint candidate, *amended 2026-12-15*) |
| V02 | `ImageResult` with canonical base64 `data` and an accepted `mimeType` | decided (FA39): `resultType` `complete`; exactly one block, `type` `image`, `data` and `mimeType` byte for byte; no `isError`, no `structuredContent`, no result `_meta`; `data` is never truncated | `TestImageResultOneBlock` (exists); `TestImageResultShape` (new) |
| V03 | `ImageResult` with `data` that is not canonical standard base64: missing padding, line-wrapped, a `data:` URL prefix, the URL-safe alphabet | decided: rejected by the schema's `format: byte` check. The result is nil and the error satisfies `errors.Is(err, mcp.ErrProtocol)`, not `ErrResourceLimit` | `TestImageResultRejectsNonCanonicalBase64` (new, one case per form) |
| V04 | `ImageResult` with empty `data` (`""`) | decided (owner ruling on O1, 2026-12-15, verbatim: "Reject bad input (Recommended)"): rejected before the block is built. The result is nil; the error is `ErrProtocol` with a message naming `data`. 0016 FA39 is annotated to point here | `TestImageResultEmptyData` (new; red before the change) |
| V05 | `ImageResult` `mimeType`: empty, unparseable (`image/`, `image/\xff`), parseable but not an image type (`png`, `text/plain`), an image type in another spelling (`Image/PNG`, `" image/png"` (leading space), `image/png; q=1`) | decided (owner ruling on O1, 2026-12-15, verbatim: "Reject bad input (Recommended)"): `mime.ParseMediaType(mimeType)` must succeed and its media type must begin `image/`; otherwise nil and `ErrProtocol` naming `mimeType`. So `""`, `image/`, `image/\xff`, `png` (it parses, as P-g shows, but its type is not `image`) and `text/plain` are rejected; `image/png`, `image/svg+xml`, `image/*`, `Image/PNG`, `" image/png"` (leading space) and `image/png; q=1` are accepted. The caller's spelling is kept byte for byte on the block: the parsed, lowercased value is used only for the check (ruling: "`ParseMediaType` lowercases") | `TestImageResultMIMEType` (new; one case per value above, with the exact wire spelling for each accepted one; red before the change for the rejected ones) |
| V06 | Annotations and `_meta` on the image block | decided (FA39's signature, owner): the helper sets neither; it takes neither. A caller who needs them builds the block with `protocol.ContentBlockFromImageContent` (present at `v0.1.0`) and appends it. 0044 section 10 needs neither on the image: `hfsc_export`'s descriptor is a separate block | `TestImageResultShape`: the block has no `annotations` and no `_meta` member |
| V07 | `ImageResult` whose result is under the in-process ceiling (V46) but over the call's `FrameBytes` | decided (FA39, FA21): the helper builds it untruncated; sending it fails that request only, and the sender's session survives. P-c shows this at the default frame with a 5 MiB image, and at 16 MiB with a 20 MiB image | `TestImageResultOversizePerRequest` (exists); `TestOverFrameResultFailsRequest` (V46) |
| V08 | `ImageResult` (and every content block) whose encoding exceeds 4 MiB, when `FrameBytes` is raised above 4 MiB | decided (owner ruling on O2, 2026-12-15, verbatim: "Lift the bound"; the owner was told it is "truer to the frame setting; touches generated code and delays the tag"). Today (P-a): construction fails with `ErrProtocol` at 4 MiB whatever the transport allows, and two 3 MiB blocks in one result fail. After this record: the frame governs, as rows V44 to V52 decide | rows V44 to V52 |
| V09 | `ImageResult` `mimeType` or `ResourceLinkResult` link string fields with invalid UTF-8 | decided: rejected with `ErrProtocol`. For `mimeType` the V05 and V14 parse check rejects it first (`image/\xff` fails to parse, P-g); for the other link fields `encoding/json/v2` refuses invalid UTF-8 when encoding by default (by reading; Phase 0 confirms, and a different result is a deviation). The summary is the exception (V16) | `TestImageResultMIMEType` case `invalid-utf8`; `TestResourceLinkResultKeepsEveryField` case `invalid-utf8-name` |
| V10 | `ResourceLinkResult` with a valid link | decided (FA40): exactly two blocks, the link first and the text second. The link's `uri`, `name`, `title`, `description`, `mimeType`, `size`, `icons`, `annotations` and `_meta` arrive as given, including a nested `_meta` object shaped like 0044 section 10's `io.github.maccavelli/hfsc` member | `TestResourceLinkResult` (exists: uri, name, mimeType, size, `_meta`); `TestResourceLinkResultKeepsEveryField` (new: the rest, on the wire through a live pair) |
| V11 | `link.Type` set by the caller to `""` or another value | decided (as built, `results.go:58`): overwritten with `resource_link` | `TestResourceLinkResultSetsType` (new) |
| V12 | `link.URI` empty (the "nil" state of a string), relative (`photo.jpg`), containing a space, or with an invalid character | decided: rejected by the schema's `format: uri` check; nil result, `ErrProtocol`. An absolute custom scheme such as `mcp://magictools/hfsc/<id>` (0044 section 10) is accepted | `TestResourceLinkResultRejectsBadURI` (new; includes the accepted `mcp://` case) |
| V13 | `link.Name` empty | decided: accepted. The schema requires the member, not a non-empty value, and the O1 ruling adds no rule for it | `TestResourceLinkResultKeepsEveryField` case `empty-name` |
| V14 | `link.MIMEType` absent, present and empty, present and unparseable (`image/`), a bare token (`png`), any parseable type (`application/vnd.maccavelli.hfsc.manifest+json`, `application/octet-stream`, `Text/Plain`) | decided (owner ruling on O1, 2026-12-15, verbatim: "Reject bad input (Recommended)"; "The link's MIME type must parse"): absent is omitted on the wire. A present value must parse with `mime.ParseMediaType` and its media type must have the `type/subtype` form; otherwise nil and `ErrProtocol` naming `mimeType`. Any type is allowed. The `type/subtype` requirement is this record's reading of "must parse": `ParseMediaType` alone accepts a bare `png` (P-g), which is not a media type. Present values keep the caller's spelling byte for byte | `TestResourceLinkResultMIMEType` (new; one case per value; red before the change for the rejected ones) |
| V15 | `link.Size` absent, a non-negative integer, a non-integer, negative | decided: absent is omitted; an integer arrives with its exact spelling; a non-integer (`8.5`) is rejected (`ErrProtocol`, schema `type: integer`); a negative integer is accepted, because the schema sets no minimum and the caller owns the value | `TestResourceLinkResultSize` (new) |
| V16 | `summary` empty, with invalid UTF-8, or containing the link's digest | decided (FA40, `results.go:66-74`): always two blocks, even for `""`; invalid UTF-8 becomes U+FFFD and never fails; the helper does not inspect or rewrite the summary, so keeping the digest only in `_meta` is the caller's (FA40's "never pastes that digest into the text" holds for the helper). *Amended 2026-12-15 (D1):* a summary whose block exceeds the in-process bound is row V56 | `TestResourceLinkResultSummary` (new) |
| V17 | Result-level `_meta` (for example the orchestrator signal) | decided: both helpers leave `CallToolResult.Meta` absent. A `Meta` the caller sets on the returned result reaches the client intact | `TestResultHelpersCallerMetaSurvives` (new, live pair) |
| V18 | Unknown members in `link.Additional` | decided: kept verbatim; the schema allows additional members on `ResourceLink` | `TestResourceLinkResultKeepsEveryField` case `additional` |
| V19 | An audio helper | decided: none. 0044 section 10 builds audio with `protocol.ContentBlockFromAudioContent` (`protocol/owned.go:873`, present at `v0.1.0`) under every F7 option, and F7 names only the two helpers; an `AudioResult` would widen the lifted pause. The lift (V44) applies to that constructor too | `TestOwnedPublicAPI` fails on an unreviewed `AudioResult` (plant) |
| V20 | Everything else 0044 section 10 and Appendix A.5 use at P5 | decided: present at `v0.1.0` and unchanged here: `AddResourceTemplate` (`mcp/resources.go:187`) with `BlobResourceContents` (FA41), `ErrorResult` (`mcp/results.go:35`), `NotifyProgress` and `NotifyProgressWithParams` (`mcp/session.go:32,49`), the request `_meta` `progressToken` (`protocol/owned.go:3691`), `CallToolWithParams` (`mcp/operations.go:155`), typed `AddTool[In, Out]` with input and output schemas (`mcp/tools.go:68`), `cacheScope` `private` and `ttlMs` 0 on resource reads (`mcp/server.go:204`, 0044 M15), and the content-block constructors (`protocol/owned.go:857,873,889`). Exceptions: V22 (resource error `data`), V44 (sizes above 4 MiB) and V53 (a stdio frame above 4 MiB); the server `extensions` declaration (0044 M10) is out of scope, because 0044 declares HFSC in its host registry for v1 and adds `extensions` only when go-mcp-lib exposes them | the existing tests of FA29, FA41 and the consumer suite; V21's three tests |
| V21 | 0044's A1, A20 and M12, pinned so that `v0.2.0` guarantees them | decided: yes, three tests here, written red-first against unmodified source. **A1:** an in-memory pair; `CallToolWithParams` with `Meta.Additional["io.github.maccavelli/hfscGrant"]`; the tool handler reads the same raw JSON value. **A20:** a wrapper around a tool handler deletes that key from the `ToolRequest`'s `Params.Meta.Additional` and calls the inner handler with the same request; the inner handler does not see the key, and the next call's wrapper sees it again (each request has its own snapshot). What a middleware's `Parameters()` view shows is recorded as observed and reported to 0044, which owns where the grant is removed. **M12:** the handler reads the request's `progressToken` and sends progress with `NotifyProgressWithParams`, once with a string and once with an integer token; `ClientOptions.Progress` receives each with the same token before the call returns. A test that is green on unmodified source is recorded as such. A red one stops the phase: the fix is amended into this record (F7: "a fix they need goes into that record before the tag") and re-approved before code | `TestCallToolParamsMetaRoundTrip`, `TestToolWrapperHidesMetaKey`, `TestToolProgressReachesClient` (new). Note 2026-12-23: M12's "before the call returns" was an ordering the test assumed and the SDK does not give (go-sdk v1.8.0 delivers the response and the notification on separate goroutines); the test now waits for its own subtest's notification. The decision is unchanged; see the 0028 plan's P3 test-race deviation entry |
| V22 | 0044 section 10's resource read error: unknown, expired, foreign or out-of-range part answered "JSON-RPC -32602 with `data: {"uri": <requested uri>}`" | decided (owner ruling on O3, 2026-12-15, verbatim: "Add mcp.ResourceError(uri) (Recommended)"): go-mcp-lib adds `func ResourceError(uri string) error` in package `mcp`. A resource handler that returns it, or an error wrapping it, answers JSON-RPC `-32602` with `data` exactly `{"uri": <uri>}` and keeps the handler's message (V42). magictools uses it and never touches go-sdk; the returned type is `error`, so no go-sdk type is reachable (V27). Today's wrapping (`mcp/resources.go:224-226`, `ErrToolCall` "resource handler failed"; `-32602` only through an `ErrProtocol` cause; `data` only on go-sdk's own `jsonrpc.Error`; P-f) stays for every other handler error | `TestResourceErrorWire` (new, V42); `TestOwnedPublicAPI` |
| V23 | Additions from other records since `v0.1.0` (V28) | decided: the record ships them as they are; it changes none of them | V24, V31 |
| V24 | Compatibility with `v0.1.0` | decided: additive only. No exported declaration of the root module's packages (`mcp`, `protocol`, `transport`, `codec`) is removed or changes signature between `v0.1.0` and the tagged commit. The diff lists every added declaration; of those, this record contributes exactly two: `mcp.ResourceError` and `transport.StdioWithLimits`. `transport.Stdio()` keeps its signature and behaviour. `codec.DefaultBounds()` keeps its value (4 MiB). A removal or change found is a deviation that stops the release for an owner ruling. The constructors' accepted sizes change (V46) and two error kinds change (V54); those are behaviour changes named in the CHANGELOG, not signature changes. *Amended 2026-12-15 (0025 H26):* the joint candidate's added names are this record's two and 0025's two | `go doc -all` of each package at `v0.1.0` and at the candidate, compared; every removed or changed declaration line is listed (none expected); the added lines ~~that this record contributes are compared with the expected set {`ResourceError`, `StdioWithLimits`}~~ are compared with the expected set {`ResourceError`, `StdioWithLimits`, `RedactMeta`, `RedactedMeta`} (*amended 2026-12-15*; two names again under 0025's fallback, V57), at `23c8bca` against the candidate, and any other name is a deviation; `TestOwnedPublicAPI` green |
| V25 | The `go` line consumers inherit | decided (0020, accepted; 0016 FR41: "the root floor still rides the next root tag"): `v0.2.0`'s `go.mod` says `go 1.27.5`, with no `toolchain` line. magictools' `fleet/go.mod` already says `go 1.27.5`. The CHANGELOG states the raise | `git show v0.2.0:go.mod` line 3 after the tag; the CHANGELOG entry |
| V26 | Dependencies | decided: no dependency added, removed or re-versioned by this record; go-sdk stays (owner ruling). `mime` is standard library. `go.mod` and `go.sum` of both modules are byte-identical to `23c8bca` | `git diff 23c8bca -- go.mod go.sum cmd/mcpgen/go.mod cmd/mcpgen/go.sum` empty at the candidate |
| V27 | go-sdk reachability for magictools | decided (owner ruling: magictools never imports go-sdk directly): this record adds no exported API that exposes a go-sdk type; `ResourceError` returns `error`; `StdioWithLimits` takes and returns only `transport` types. `p.Annotations` and the other aliases stay the qualified alias set | `TestOwnedPublicAPI`'s reachability walk (`api_external_test.go:73-98`) |
| V28 | What `v0.2.0` carries besides this record's changes, in particular 0019's fix from a `proposed` record | decided (owner ruling on O4, 2026-12-15, verbatim: "Let 0019's built rows ship (Recommended)"): `v0.2.0` tags `main` as it stands. 0019's built change (`53010eb`; rows S1 to S4 and S6) ships while S5 stays open. The release records it: the CHANGELOG's Fixed section lists the tolerance; 0019's MADR and 0016 FR40 ("0019's fix stays unpublished") are annotated, dated, pointing here | the CHANGELOG entry read back (V31); the two annotations read back |
| V29 | The tag | decided: `v0.2.0`, an annotated tag on the commit that holds this record's build, which is the commit `make preflight` certified and whose `main` `verify` run is green. The owner cuts it and pushes it, only on an explicit ask in that turn, after V40's gate. It is never moved or deleted after the push (the checksum database pins its first content). *Amended 2026-12-15 (0025 H26):* the tagged commit also holds 0025's build, and the tag waits for it (V57) | `git ls-remote --tags origin refs/tags/v0.2.0 'refs/tags/v0.2.0^{}'` prints exactly two lines; the peeled SHA equals the certified commit |
| V30 | Gates before any push | decided (local first; 0022; owner ruling, 2026-12-15, verbatim: "Gate both pushes (Recommended)"): `make preflight` runs three legs (this macOS machine through `run-heavy`, the Linux machine and the Windows laptop in native Windows through `run-on-host`), nothing on WSL; the sequences before each push are V39 and V40 | preflight exit 0, exactly three legs, and no log line naming `wsl` or `--distro`, checked by reading the preflight log; plant P19 |
| V31 | The CHANGELOG entry | decided: `[Unreleased]` becomes `## [0.2.0] - <date>`, where the date is the committer date of the certified commit the tag goes on (V41), and a new empty `## [Unreleased]` goes above it. The entry keeps its Removed, Changed and Fixed items and gains: Added, `ImageResult` and `ResourceLinkResult` with the behaviour of V02 to V18 as ruled (and, *amended 2026-12-15, D1*, V56: an over-bound summary is `ErrProtocol`), `ResourceError` (V22, V42, V43) and `transport.StdioWithLimits` (V53), and (*amended 2026-12-15, 0025 H26 and H27*) `(*Server).RedactMeta` and `RedactedMeta`, the item 0025's Phase 3 adds to this entry after this record's Phase 4 writes it; Changed, the 1.27.5 floor, that two requirements became direct, that in-process encoding and decoding follow `FrameBytes` (V44 to V48), including that a content block over 4 MiB is no longer rejected at construction, the error kinds of V54 (over-frame tool arguments and progress notifications were `ErrProtocol` and are `ErrResourceLimit`; an over-frame result now fails at send with the transport's reply), and the value cap of V50 (a frame of more than 2,097,152 JSON values is refused in either direction); Fixed, 0019's tolerance (V28). The header's module list is unchanged | read back after the edit; `make markdownlint` and `make docs-check` exit 0; the V41 date check before the tag |
| V32 | `fleet/` tags | decided: none. `fleet/v0.1.0` is historical, stays on `e63626a` and is never moved (0016 FR22, FR60). This repository has had no fleet module since `23c8bca`, and cuts no `fleet/*` tag | `git tag -l 'fleet/*'` and `git ls-remote --tags origin 'refs/tags/fleet/*'` list only `fleet/v0.1.0`, before and after |
| V33 | How magictools picks up `v0.2.0` | out of scope here, 0044's work: P5's first step moves `fleet/go.mod` to `v0.2.0` (F7), and the root require arrives with 0044's S4 and P6 change (K1). duckduckgo, pinned to `fleet/v0.1.0` at the old path, resolves root `v0.1.0` and is unaffected until its own record raises it | none here; 0044 F7's entry check |
| V34 | `v0.2.0` resolvable through the public proxy | decided: after the tag push, in an empty scratch module with `GOPROXY=https://proxy.golang.org`, `GOSUMDB=sum.golang.org`, `GOPRIVATE`, `GONOPROXY` and `GONOSUMDB` empty, `GOFLAGS=-mod=mod` and `GOWORK=off` (0016 FR50's environment): `go list -m github.com/maccavelli/go-mcp-lib@v0.2.0` prints exactly `github.com/maccavelli/go-mcp-lib v0.2.0`; `go list -m -retracted -json` of it has no `Retracted` field; `@latest` names `v0.2.0` (read once; if stale, one bounded 300-second wait and one more read; stale twice is a deviation) | the three reads; plant: the same command at `v0.9.9` fails at resolution naming `v0.9.9` |
| V35 | Scope of the lifted pause | decided (0044 F7: "it lifts the hub's go-mcp-lib pause for this purpose only"; widened by the rulings on O2, O3, O6, V53 and V54): the build touches only the files the PLAN's Scope names. 0016 Phase 6, 0019 Phase 4 (S5), 0020 Phase 3, 0023's open cases, the tasks extension, the WSL analysis and any other API stay paused. *Amended 2026-12-15 (0025 H26, H31):* the joint candidate also carries the files of 0025's PLAN Scope, and nothing else. *Note, 2026-12-19 (no outcome changes):* "0019 Phase 4 (S5)" is now [0026-MADR-answer-malformed-params-without-ending-the-session.md](0026-MADR-answer-malformed-params-without-ending-the-session.md) and its PLAN's Phase 1, moved by the owner's ruling on 0019's R19, verbatim: "Move S5 to a new pair 0026 (Recommended)"; it stays paused under this row, and 0026's files are outside both Scope lists. *Amended 2026-12-20 (owner ruling on 0027 N13, verbatim: "Skip the pin commit by SHA (Recommended)"):* the npm pin commit of [0027-MADR-move-the-npm-pin-to-12-2-3.md](0027-MADR-move-the-npm-pin-to-12-2-3.md) (call it P) lands on `main` before Phase 5 as its own commit and is not part of this build; the check skips it by SHA and checks the ranges on either side of it. *Note, 2026-12-20:* 0019's Phase 6 commit also lands on `main` before Phase 5 ([0019-MADR-accept-a-legacy-ping-that-carries-no-params.md](0019-MADR-accept-a-legacy-ping-that-carries-no-params.md) row L12); ~~how this check treats it is 0019's open row L13, and Phase 5 does not start while L13 is open.~~ *Amended 2026-12-20 (owner ruling on 0019 L13, verbatim: "Skip it by SHA, like the pin commit (Recommended)"):* that commit (call it Q) is skipped by SHA too; the check text is amended below, and Phase 5 no longer waits on L13. *Amended 2026-12-20 (V64, owner ruling "Into 0024 Phase 4/5"):* `scripts/test_make_tasks.py` joins this PLAN's Scope, for V64's test fix only | `git diff --name-only 23c8bca` at the candidate names only ~~the Scope's files~~ files in the union of this PLAN's Scope and 0025's PLAN Scope (*amended 2026-12-15*; this Scope alone under 0025's fallback, V57); *amended 2026-12-18 (D3):* `CLAUDE.md` (`573ac17`, a separate owner commit) is left out of the check. *Amended 2026-12-20 (0027 N13):* ~~`git diff --name-only 23c8bca` at the candidate~~ `git diff --name-only 23c8bca P^` and `git diff --name-only P <candidate>` each name only files in that union (`CLAUDE.md` left out), and `git diff --name-only P^ P` equals 0027's commit list (its PLAN's step 9 list); plant P59. *Amended 2026-12-20 (0019 L13, verbatim: "Skip it by SHA, like the pin commit (Recommended)"):* with Q 0019's Phase 6 commit (landing order: this PLAN's Phase 4, Q, 0025's Phases 1 to 3, P, the candidate), ~~the two ranges above~~ the three ranges `git diff --name-only 23c8bca Q^`, `git diff --name-only Q P^` and `git diff --name-only P <candidate>` each name only files in that union (`CLAUDE.md` left out); `git diff --name-only Q^ Q` equals 0019 Phase 6's staged list (`mcp/middleware_bridge.go`, `mcp/ping_params_test.go`, `tools/test-inventory.json`, the two 0019 records and `docs/README.md`); `git diff --name-only P^ P` equals 0027's list; and `git merge-base --is-ancestor Q P` exits 0; plant P60. *Amended 2026-12-21, recorded after the tag push (owner ruling, verbatim: "Skip F; record after tag push (Recommended)"):* the red-CI fix commit F (`bc047aa`, "fix(setup-ci-npm): install pinned npm into the resolved npm's prefix") is skipped by SHA like P and Q; the ranges become `23c8bca Q^`, `Q P^`, `P F^` and `F <candidate>` (empty when the candidate is F, as it was); `git diff --name-only F^ F` equals F's 7-file list (`scripts/gate_common.py`, `scripts/make_tasks.py`, `scripts/test_make_tasks.py`, and the 0027 and 0025 MADR and PLAN). It was recorded after the push so the certified candidate stayed F. |
| V36 | Heavy runs and hosts | decided: a single-package `go test` may run on the session host; every suite, gate, generator (`mcpgen check`, `mcpgen generate`, `make generate-check`), `make vuln-evidence` or `-race` run goes through `run-heavy` or `run-on-host`, one heavy run per host; `make preflight` runs from this macOS machine unwrapped, because it refuses a queued worker and queues its own legs (0022 W15); nothing runs on WSL. The new tests that start goroutines (V17, V21, V42, V43, V45 to V48, V50, V53 to V55) also run `-race -count=50` with `GOMAXPROCS=2` on this macOS machine and the Linux machine before the commit; `TestMessageCeiling` (one 64 MiB value, no goroutines) is not repeated. *Amended 2026-12-15 (D1):* nor are V56's two tests, which each build one text over the 64 MiB ceiling; the recovery path they observe is FA07's, whose own tests are unchanged. *Amended 2026-12-18 (D6):* the large-payload tests, those that carry a payload of 4 MiB or more over a live transport (`TestLargeArgumentsFollowFrame`, `TestLargeJSONResultFollowsFrame`, `TestLargeResultsFollowFrame`, `TestOverFrameResultFailsRequest`, `TestReceiverOverFrameEndsSession`, `TestDefaultFrameErrorKinds`, `TestElicitOverFrame`, `TestSubscriptionEndOverFrame`, `TestOutboundValueBound`, `TestInboundValueBound`, `TestStdioWithLimits`), repeat `-race -count=6` with `GOMAXPROCS=2`; every other test this row names keeps fifty (of Phase 3's, `TestMessageBoundSites`, `TestInboundOversizeClassified` and `TestNativeStreamOwnership`). The count comes from a measured iteration; see Amendment D6. *Amended 2026-12-18 (D8):* `TestSubscriptionEndOverFrame` moves to the set that keeps fifty: since D7 it carries at most 16 KiB, on stream and on HTTP, so by the rule above it is not a large-payload test | the run logs; `run-heavy --status` before each heavy run |
| V37 | Coverage and inventory | decided: every package stays at or above 80% (`make coverage-check`); each new test is added to `tools/test-inventory.json` under its module, and `make inventory-check` exits 0 | both exit 0; plant: a scratch inventory naming a test that does not exist fails the test leaf |
| V38 | Identifiers | decided: committed text names no host, account or real-machine path; hosts are described ("this macOS machine", "the Linux machine", "the Windows laptop in native Windows") | the global pre-push disclosure guard over the outgoing commits, run before each push |
| V39 | Gate before the `main` push | decided (owner ruling, 2026-12-15, verbatim: "Gate both pushes (Recommended)"): at the owner's commit C, in this order: `make preflight` on three hosts (V30); then `make vuln-evidence` (through `run-heavy`); then `make verify-receipt` fed, on stdin from a file, the one pre-push line `refs/heads/main <C> refs/heads/main <origin/main SHA>`; then the disclosure guard (V38). The owner pushes `main` within the hour: the receipt and the evidence each expire after 3,600 s (`tools/cicd-profile.json:607,641`), and a successful `verify-receipt` consumes the evidence (`scripts/cicd_receipt.py:274-276,372`). Past the hour, the three steps run again. *Amended 2026-12-19 (owner ruling, V40):* this one run also certifies the tag. The `verify-receipt` step is fed both ref lines in one file (V40), and the owner pushes `main` and then the tag, both inside the hour that starts when steps 1 and 2 finish (V58 to V61) | preflight exit 0 with three legs; `make vuln-evidence` exit 0; `make verify-receipt` exit 0 printing `accept refs/heads/main <C>` (*amended 2026-12-19:* and `accept refs/tags/v0.2.0 <C>`); plant P20: `make verify-receipt` fed the line of a commit with no receipt exits 1 naming the missing receipt |
| V40 | Gate before the tag push | ~~decided (the same ruling): after `main`'s `verify` run of C is green and the owner has created the annotated tag `v0.2.0` on C (V29), with `HEAD` still at C: `make preflight` on three hosts again; `make vuln-evidence` again (the first evidence was consumed); `make verify-receipt` fed the tag's line `refs/tags/v0.2.0 <tag object SHA> refs/tags/v0.2.0 0000000000000000000000000000000000000000`; the disclosure guard. An annotated tag's line is accepted (`scripts/test_cicd_receipt.py:214-222`). The owner pushes the tag within the hour~~ *Amended 2026-12-19 (owner ruling, verbatim: "do this, yes", to "Should I amend 0024 and 0025 so one three-host preflight certifies both the main push and the v0.2.0 tag (dropping P7's re-run), and let 0024 P4 and 0025 P0 run side by side?"):* decided: no second preflight and no second `vuln-evidence`. At C, after V39's steps 1 and 2 and the V41 date check, the owner creates the annotated tag `v0.2.0` on C on an explicit ask (V29), `HEAD` still at C. Then one `make verify-receipt` reads one file holding both lines: `refs/heads/main <C> refs/heads/main <origin/main SHA>` and `refs/tags/v0.2.0 <tag object SHA> refs/tags/v0.2.0 0000000000000000000000000000000000000000`; exit 0 and one `accept` line each. Both lines go in one run because a successful run consumes the evidence (`scripts/cicd_receipt.py:274-276`, `:372`): a second run for the tag, after `main`'s, fails with "already consumed". The receipt is keyed to the commit, not the ref: `receipt_path` is `receipts/<commit>.json` (`:139-140`) and `verify_push` peels the tag with `<sha>^{commit}` (`:339`), so C's receipt qualifies the tag line. Then the disclosure guard over both. The owner pushes `main`, then the tag, each on an explicit ask, inside the hour (V39, V59, V61). A tag push starts no workflow: `.github/workflows/verify.yml` runs on `pull_request` and `push` to branch `main` only, and the repository has no release job. The tag's first use is the Go module proxy request of V34 | as V39, with `accept refs/tags/v0.2.0 <C>` in the same run; the V31 date check (V41) before the tag is created; plant P53: in a scratch clone, `verify-receipt` run for `main`'s line and then, separately, for the tag's line exits 1 on the second run naming "already consumed" |
| V41 | Preflight goes red, or the `verify` run is red, after the owner's commit | decided: the fix is a new commit on top (amending is barred: the owner commits with `--no-edit` and the global rules allow `--amend` only for an identifier fix); the PLAN's local-gates phase and three-host phase run again at the new commit, which becomes the certified commit. The CHANGELOG date follows the certified, tagged commit's committer date, not the date of the first commit: a fix commit on a later day carries the date correction in the same commit. Before the tag is created, the date is compared with `git show -s --format=%cs <C>` | the date comparison before the tag (PLAN ~~Phase 7 step 1~~ *amended 2026-12-19:* Phase 6 step 3); plant P21: the same comparison over a scratch CHANGELOG with another date reports the mismatch |
| V42 | `ResourceError`'s wire form and message | decided (O3 ruling: "emits -32602 with `data: {"uri": …}` and keeps the handler's message"): `ResourceError(uri)` returns a `*TypedError` of kind `ErrProtocol` with the message `resource not found`, so its text is `mcp: protocol error: resource not found`; its cause carries the `-32602` code, the `data` and a private marker (V55). When a resource handler's returned error has that marker in its chain, the bridge at `mcp/resources.go:224-226` does not re-wrap it as `ErrToolCall` "resource handler failed": the wire error is `code` `-32602`, `data` exactly `{"uri":<uri>}` and nothing else, and `message` `mcp: protocol error: <M>`. `M`, the handler message, is the returned error's text with its last occurrence of `mcp: protocol error: resource not found` replaced by `resource not found`; a returned error whose text does not contain it is used as it is. So the prefix never appears twice: unwrapped gives `mcp: protocol error: resource not found`; `fmt.Errorf("part 3 expired: %w", mcp.ResourceError(uri))` gives `mcp: protocol error: part 3 expired: resource not found`, not `mcp: protocol error: part 3 expired: mcp: protocol error: resource not found`. `M` is bounded by the library's public-message rule (the first 200 runes; control and format characters become spaces; `mcp/errors.go:89-103`), so a 300-rune wrapper keeps its first 200 runes and a newline becomes a space. The same on both protocol eras, on stream and HTTP, for `AddResource` and `AddResourceTemplate` handlers. Every other resource handler error keeps today's wire form (P-f; V55). `errors.Is(err, mcp.ErrProtocol)` holds for the returned value | `TestResourceErrorWire` (new; modern and legacy eras, stream and HTTP JSON; reads `code`, `message` and the raw `data` bytes); `TestResourceErrorKeepsHandlerMessage` (new: unwrapped, wrapped with `part 3 expired: %w`, a 300-rune wrapper, a wrapper with a newline, each `message` compared byte for byte with the strings above) |
| V43 | `ResourceError` inputs and other callers | decided: the `uri` is not validated (it is the requested URI the handler echoes); `""` gives `{"uri":""}`; invalid UTF-8 becomes U+FFFD in `data`, and construction never fails; a URI with `"` or `\` is escaped as JSON. Returned from a tool or prompt handler, it gives the same `-32602` with `data` (no special case; the godoc names resource handlers as its use) | `TestResourceErrorURIInputs` (new: empty, invalid UTF-8, quote and backslash, a 0044-style `mcp://` URI; one tool-handler case) |
| V44 | Where the effective message bound comes from | decided (owner ruling on O5, 2026-12-15, verbatim: "Frame + fixed 64 MiB (Recommended)"; option (a) with the review's two cost corrections in O5): the session's `FrameBytes`, enforced in the transport as today, is the one per-message size bound. Every message-path codec call (V45) takes `validation.MessageBounds()`, one function of the internal package `internal/validation` (new file `bounds.go`, which the generated code's existing import reaches) that returns `codec.DefaultBounds()` with `MaxFrameBytes` `64 << 20` and the depth, numeric-token and exponent bounds unchanged. No exported name, no new package, no global, no change to the generated API, the default frame or the hard caps. A value over the session's frame is built and schema-validated in process, then fails at send (V46); measured end to end, that work allocates up to 364× the value for a dense value (P-i) | `TestMessageBoundsKeepDefaults` (new, `internal/validation/bounds_test.go`: frame 64 MiB, depth 64, token 256, exponent 1,024, and a fresh value on every call); `TestMessageBoundSites` (V45); plant P32 |
| V45 | Which paths the lift covers | decided (O2 ruling: "truer to the frame setting"; 0002 REPORT F06 names "argument/default/output conversions" and generated hooks): every in-process codec call that encodes or decodes all or part of a JSON-RPC message's params or result follows the frame: the generated owned hooks (`Field` decode, the validated instance, `marshalOwned`, `unmarshalOwned`, `decodeVariant`), the sdkbridge conversions, tool arguments (client and server), typed `In` and `Out`, `JSONResult`, request snapshots, the request-state digest, peer `tools/list` results, and progress and cancellation notifications. Calls on library-owned data keep `codec.DefaultBounds()`: `NewNumber` (token only), the embedded schema, capability objects, request meta, request ids, sealed request state (bounded by `MaxStateBytes`), registration schemas, `internal/validation/exact.go`. Two further classes: **session bounds**, the transport's raw check (`internal/transporthandle/policy.go:63-65`, `limits.raw`), which keeps `codec.DefaultBounds()` with the session's frame and depth set on it, unchanged; and **codec default**, `codec.DuplicateNames` (`codec/codec.go:58`), an exported codec function with no caller in the module, which keeps `DefaultBounds()` and its 4 MiB limit, because that limit is part of its published behaviour (V24). The PLAN's generator-and-codec phase re-reads every call and records its class; a call whose class is unclear is a deviation. A results-only lift was not chosen: it would leave arguments and notifications capped at 4 MiB under a raised frame, the mismatch the ruling removes | `TestMessageBoundSites` (new; parses, with `go/parser`, every non-test Go file of the root module's packages; keys every call of `codec.Marshal`, `codec.Unmarshal`, `codec.ValidateRaw` and every `DefaultBounds()` call, qualified or not, by file, enclosing function (with its receiver type), callee and ordinal within that function; reads each call's bounds argument as source text; and fails, one FAIL line per case naming the key, on a call missing from the reviewed table, a listed call that has gone, or a bounds argument other than the table's (`validation.MessageBounds()`, `codec.DefaultBounds()`, or `bounds` in `limits.raw`), so a literal `codec.Bounds{MaxFrameBytes: 4 << 20, …}` or a variable is caught); `TestLargeArgumentsFollowFrame` (new: 5 MiB tool arguments delivered at a 16 MiB frame); `TestLargeJSONResultFollowsFrame` (new: a 5 MiB `JSONResult` and a 5 MiB typed `Out`); plants P22, P28 to P30, P37 to P39 |
| V46 | Encode: a message under the sender's frame; over it; over 64 MiB | decided: under the sender's frame (and, on HTTP server-sent events, its `EventBytes`), a result is built, encoded and delivered byte for byte, whatever its size up to the frame. Over the sender's frame: built, then that one request fails when sent and the sender's session survives (FA21, unchanged; P-c). Over 64 MiB, the hard cap that no frame can exceed: construction or encoding fails with the codec's frame error in the chain (~~`ErrProtocol` from the helpers and the `protocol` constructors~~ *amended 2026-12-15, D1:* `ErrProtocol` from `ImageResult`, `ResourceLinkResult` (V56), `JSONResult` and the `protocol` constructors; `TextResult` and `ErrorResult`, which return no error, panic instead, as V56 rules), so nothing above the hard cap is built (0002's "nothing above 64 MiB is constructible") | `TestLargeResultsFollowFrame` (new: 5 MiB image, two 3 MiB images in one result, 5 MiB audio, a 5 MiB blob read; frames 16 MiB and 64 MiB with `AllowLargeFrames`, plus a 20 MiB image at the 64 MiB frame on stream and HTTP JSON only (an SSE event is capped at 16 MiB); stream, HTTP JSON and HTTP SSE with `EventBytes` raised; the received bytes equal the sent); `TestOverFrameResultFailsRequest` (new: default frame with 5 MiB, 16 MiB with 20 MiB, HTTP SSE at the default `EventBytes` with a 16 MiB frame; the next call succeeds); `TestMessageCeiling` (new: a block whose encoding is 64 MiB + 1 is rejected at construction; one under 64 MiB is built) |
| V47 | Decode: the receiver's frame, and a message over it | decided: a receiver decodes any message within its own frame; in-process decoding follows that frame, so a 5 MiB result is received at a 16 MiB frame (P-c). A message over the receiver's frame is rejected by its transport before any decode and stays connection-fatal, classified `ErrResourceLimit` and `transport.ErrLimit` (0016 FA21, unchanged). Since the lift, a raised-frame server can send a result that a default-frame client cannot receive: P-c2 shows the client's session ending, on stream and on HTTP. Both peers raise `FrameBytes` together; the comments say so (V51). Making that case per-request is a transport change outside this record (FA21 rules it fatal because the request id cannot be read safely) | `TestReceiverOverFrameEndsSession` (new: server 16 MiB, client default, a 5 MiB result; stream and HTTP; the client's error is `ErrResourceLimit`); `TestInboundOversizeClassified` (exists) |
| V48 | No frame set | decided (corrected in record pass 3: the second draft called this case "unchanged", which P-k disproves): the limits are unchanged and some failures are not. `resolveLimits` keeps the 4 MiB default (`policy.go:36`) and `codec.DefaultBounds()` keeps 4 MiB, so a session that sets nothing carries the same sizes as before. What changes at the default frame: a block over 4 MiB is built and then fails its request at send (V07, V46), instead of failing at construction; and the error kind of each over-frame message is V54's. The value cap (V50) is never reached at the default frame: a 4 MiB frame holds at most 2,097,148 values (P-j). `transport.InMemory` and `transport.Stdio()` stay at the default frame (V52, V53) | `TestDefaultFrameErrorKinds` (new; the second draft's `TestDefaultFrameUnchanged`, renamed because "unchanged" is false: no `Limits`; a 4 MiB − 1 KiB result is delivered; every message kind of V54 is pinned with its kind, code and message; the session survives each and the next call succeeds); `TestOverFrameResultFailsRequest` |
| V49 | What changes in `mcpgen` and the generated code, and how it is regenerated and checked | decided: the generator change is the template only (`cmd/mcpgen/internal/emit/support.go.txt`): its five message-path calls (`:63,165,180,199,256`) take the message bound O5 selects; `:78` and `:137` keep `codec.DefaultBounds()`. No emitter logic, profile, schema input, pin or exported declaration changes. Regeneration follows the route 0020 used for its pins, by hand, because `scripts/refresh_generation_pins.py` refuses non-pin changes: `mcpgen check --format json` through `run-heavy` exits 1 with drift exactly `codecs.go` and `generated-manifest.json` and six passing compile reports (root and `cmd/mcpgen` on three targets); the current `tools/r2-candidate-migration.json` is archived as `tools/r2-candidate-migration-pre-0024.json` and replaced by that migration; `mcpgen generate --format json` publishes, and its receipt's `data.changed` is exactly `codecs.go` and `generated-manifest.json` (P-l); the published SHA-256 values equal the migration's `proposed-sha256`; `make generate-check` then exits 0. The migration record itself carries no `changed` key: it holds `previous-sha256` and `proposed-sha256`. Drift in any other file (`api.json`, `owned.go`) is a deviation. The generator module's tests (`make test MODULE=generator`) and `make conformance` pass | `make generate-check` exit 0; the `generate` receipt's `data.changed`; `make test MODULE=generator` and `make conformance` exit 0; plant P22: a scratch `protocol/codecs.go` with the `marshalOwned` call (`:181`) put back to `codec.DefaultBounds()` makes `make generate-check` report drift on `codecs.go` and fails `TestLargeResultsFollowFrame` and `TestMessageBoundSites`; plant P37: the same with the `Field` decode call (`:63`) |
| V50 | Decode amplification once the 4 MiB in-process bound is gone | decided (owner ruling on O6, 2026-12-15, verbatim: "Cap JSON values per frame (Recommended)"; option (a), with the premise corrected in O6): the transport refuses a frame that holds more than 2,097,152 JSON values. A value is one JSON token other than a closing `]` or `}`; member names count (P-j's counter). The count runs in `limits.raw` before `codec.ValidateRaw` and stops at the first value over the cap, so it costs at most about 57 ms on a 63 MiB frame and about 20 ms when it stops at the cap, against `ValidateRaw`'s 554 ms on a 63 MiB dense frame (P-j). No exported name. **Both directions**, because `limits.raw` runs on inbound and outbound frames (Grounding): inbound, an over-cap frame is rejected like an over-frame one, before any decode, classified `transport.ErrLimit` and `ErrResourceLimit`, and connection-fatal (FA21); outbound, an over-cap frame takes the sender's over-frame path, so a response becomes the transport's `-32603` reply for the same request, any other message is refused to its caller as `ErrResourceLimit` (V54), and the sender's session survives. Outbound is chosen so that a peer that would refuse the frame never receives it and loses its session. The cap holds at every frame size; at the default frame it is never reached (V48). A large string, the shape of base64 content, is one value: HFSC's 12.5 MB blob passes. What this fixes: at `23c8bca`, a 16 MiB-frame session receiving a 15 MiB dense frame allocates 1.10 GB before the owned bound rejects it (P-i); the cap rejects that frame before any decode, and without it the lift would let such a frame decode fully. What it does not change: a frame under the cap, which every default-frame frame is, still allocates up to about 364× its size (1.15 GB for a 3 MiB dense frame at `23c8bca`, P-i), so a raised-frame session's worst case per inbound frame stays near today's default-frame worst case. **Owner ruling, 2026-12-15, verbatim: "Keep the cap, record it (Recommended)".** The 2,097,152-value cap ships as reviewed. At the default 4 MiB frame the cap is never reached (P-j), so today's default-frame worst case (about 1.15 GB from a hostile 3 MiB dense frame) is unchanged: that is no regression. Follow-up, not built here: tune the cap, or scale it to the frame, with real data | `TestInboundValueBound` (new, `internal/transporthandle/value_bound_test.go`: 2,097,152 values accepted and 2,097,153 refused, by count and not by size, at a 16 MiB frame, on stream and HTTP; the refusal is `transport.ErrLimit`; a 12.5 MB string is accepted); `TestOutboundValueBound` (new, `mcp/message_bound_test.go`: at a 16 MiB frame, a tool result of 2,097,153 values fails that call and the next call succeeds; tool arguments of 2,097,153 values fail on the client with `ErrResourceLimit` and the session survives; stream and HTTP JSON); plants P35, P40 |
| V51 | The comments that describe the frame | decided: the `Limits` comments at `transport/transport.go:29-43` and `internal/transporthandle/policy.go:11-25` are rewritten so that every sentence is true after the lift, and stay identical to each other. They keep the default (4 MiB), the 16 MiB and 64 MiB tiers, the `EventBytes` tiers, the 4/3 base64 arithmetic, the 10 MiB example (now true: an explicit 16 MiB frame holds it in one read), and that part reads remain the supported path. They add: `FrameBytes` bounds each message in both directions and in-process encoding and decoding follow it up to the 64 MiB hard cap; a message over the receiver's frame ends the receiver's session (V47), so peers raise it together, and on HTTP server-sent events `EventBytes` with it; `transport.InMemory` and `transport.Stdio()` stay at the defaults, and a stdio server raises its frame through `StdioWithLimits` (V53); and V50's value cap, in both directions. `ImageResult`'s comment states V04, V05 and that a block over 64 MiB fails construction. `codec.Bounds`' comment ("default 4 MiB; hard cap 64 MiB", `codec/codec.go:17`) stays true and unchanged | read back in full after the edit; the two `Limits` comments compared byte for byte; `make docs-check` exit 0 |
| V52 | `transport.InMemory` and frame size | out of scope: it takes no `Limits` and uses the defaults (`io.go:63-74`); adding a parameter is an API change no ruling covers. A test or consumer that needs a raised frame in process uses `transport.IO` over pipes (as this repository's tests do, `mcp/oversize_test.go:51-64`). Reported to 0044 (More Information) | none; V51's comment |
| V53 | A stdio server that needs a frame above 4 MiB | decided (owner ruling, 2026-12-15, verbatim: "Stdio constructor with Limits (Recommended)"): package `transport` adds `func StdioWithLimits(limits *Limits) (Handle, error)` beside `Stdio`, in the style of `IO` and `Command`. A nil `limits` selects the defaults. The limits are resolved at construction by `resolveLimits`; an invalid value (a zero or negative field, `AllowLargeFrames` without `FrameBytes`, a frame over 16 MiB without `AllowLargeFrames`) returns that function's error and no handle. The values are read once, so a caller's later change to the pointed-to integers has no effect. Everything else is `Stdio`'s: the native streams are acquired at `Connect`, stdin is closed on termination and the output descriptor state is restored before closure returns ownership; the private `stdioTransport` holds the resolved limits in place of `resolveLimits(Limits{})` at `stdio.go:29`. `Stdio()` keeps its signature and behaves as `StdioWithLimits(nil)`. Peers raise their frames together (V47) | `TestStdioWithLimits` (new, `transport/stdio_limits_test.go`; the test binary re-executed as a child that serves through the constructor, driven by `transport.Command` with the same limits; cases **frame-raised**: both ends at 16 MiB, a 5 MiB result is delivered byte for byte; **default-unchanged**: a child on `Stdio()` and one on `StdioWithLimits(&Limits{})`, where the 5 MiB result fails that call and the next call succeeds; **nil-limits**: `StdioWithLimits(nil)` behaves as `Stdio()` in the same case; **invalid**: each invalid value above returns an error and no handle; **read-once**: a frame pointer changed after construction does not change the frame); `TestNativeStreamOwnership` gains a case for a handle from the constructor (close and restore unchanged); plant P36 |
| V54 | The error an API call returns when the transport refuses its outbound message as over the sender's frame, or over V50's cap | decided (owner ruling, 2026-12-15, verbatim: "Both ErrResourceLimit (Recommended)"): at the default frame, over-frame tool arguments and an over-frame progress notification both return `ErrResourceLimit`. P-k showed the lift changing them from `ErrProtocol` to `ErrResourceLimit` and `ErrTransport` respectively; the session survives either way. The owner confirmed the reading on 2026-12-15, verbatim: "Every outbound kind (Recommended)": every over-frame outbound message returns `ErrResourceLimit`, one rule for every message the library sends, at every frame: the call returns an error for which `errors.Is(err, ErrResourceLimit)` and `errors.Is(err, transport.ErrLimit)` both hold, and the session survives. Per message kind: client requests with caller content (tool arguments through `CallTool` and `CallToolWithParams`, prompt arguments through `GetPromptWithParams`) already go through `requestFailure` (`fulfillment.go:151-152`); server progress (`session.go:61-63`, today `ErrTransport` "notify progress"), client progress (`operations.go:292-293`), the server's elicitation request (`session.go:91-92`, today `ErrToolCall` "elicit") and the subscription-end notification (`subscriptions.go:347-351`, today `ErrTransport`) map a transport `ErrLimit` to `ErrResourceLimit`. A result is the one kind that is not refused to its caller: an over-frame tool or resource-read result reaches the client as the transport's `-32603` reply "result exceeds the transport frame limit" (FA21, unchanged), which the client returns as `ErrToolCall` "request failed" (`fulfillment.go:110-112`), and the server's session survives. Every change of kind is named in the CHANGELOG (V31). *Amended 2026-12-18 (D8, owner ruling "Fix stream and HTTP emit (Recommended)"):* for the subscription-end notification the rule held only through a stub; over a real transport both carriers' notification emit paths (`frameWriter.emit` in `internal/transporthandle/stream.go`, `responseGuard.emit` in `internal/transporthandle/http_server.go`) refused an over-frame notification at the strict check as `ErrWire`, so `EndSubscription` returned `ErrTransport`, and once past that check the write's refusal was marked outcome-unknown and ended the session. Both emit paths now refuse a notification over the carrier's limit before the strict check and before the write, measured as that carrier's write measures it (on stream, the frame, read with the FA25 marker allowance and compared after the marker is stripped; on HTTP, the frame for the event's data and the event limit for the whole event, the server writer adding no marker), as a `transport.ErrLimit` whose outcome is known, which `EndSubscription` maps to `ErrResourceLimit`; the session survives. See Amendment D8 | `TestDefaultFrameErrorKinds` (V48: each kind above at the default frame, with its kind, code and message; stream and HTTP JSON); `TestOutboundValueBound` (V50: the over-cap case); plant P41. *Amended 2026-12-18 (D7):* the subscription-end notification is pinned at a small frame, not the default one, by `TestSubscriptionEndOverFrame`: a listen served over a real stream transport at a 16 KiB frame, ended with a cancellation a little over that frame; the transport's own limit refuses it, the call returns an error for which `errors.Is(err, ErrResourceLimit)` and `errors.Is(err, transport.ErrLimit)` both hold, and the session survives (no stub emitter). *Amended 2026-12-18 (D8):* `TestSubscriptionEndOverFrame` runs on both carriers, as subtests `stream` (a 16 KiB frame), `http-frame` (a 16 KiB frame on the HTTP carrier) and `http-event` (a 16 KiB event limit on the HTTP carrier, the frame at its default); on each, a cancellation one byte over the carrier's limit and one well over it are refused as above, and a cancellation exactly at the limit is then delivered, its length checked on the wire; plants P48 (stream) and P49 (HTTP) |
| V55 | Resource handler errors other than `ResourceError` | decided: P-f's wire forms hold on both eras. A plain error answers `-32603`, message `mcp: tool call error: resource handler failed`, no `data`; a `TypedError` of kind `ErrProtocol` answers `-32602` with the same message; the same with a go-sdk `jsonrpc.Error` cause carrying `{"uri":…}` answers `-32602`, that `data` and the same message. `ResourceError` is detected by a private marker, an unexported type in its cause chain found with `errors.As`, and never by matching a `TypedError` of kind `ErrProtocol` with a `jsonrpc.Error` cause: P-f's third case has exactly that shape and keeps today's form | `TestResourceHandlerErrorsUnchanged` (new, `mcp/resource_error_test.go`: P-f's three cases on the modern and legacy eras, reading `code`, `message` and the raw `data` bytes); plants P42, P43 |
| V56 | A text block whose encoding exceeds the in-process codec bound: `ResourceLinkResult`'s `summary`, `TextResult`'s `text`, `ErrorResult`'s `message` (added 2026-12-15, Phase 0 deviation D1) | decided (owner ruling on D1, 2026-12-15, verbatim: "Error where possible (Recommended)"): the bound is 4 MiB (4,194,304 bytes) of encoded block until V44 lands, and the 64 MiB in-process ceiling (`validation.MessageBounds()`) after it. `ResourceLinkResult` returns a nil result and an error for which `errors.Is(err, mcp.ErrProtocol)` holds, with the codec's frame error in the chain, and never panics: its summary block is built by an error-returning form of `textBlock`. `TextResult` and `ErrorResult` return no error and cannot without changing a `v0.1.0` signature (V24), so they keep the panic, and their comments say so: called directly, the call panics; inside a tool handler the panic is recovered as FA07 provides, so the client receives an `isError` result "tool handler panicked; the failure was recorded by the server", the server's `Diagnostics` receives a `tool-panic` event, and the session survives (PLAN Phase 0 pass 1 probe, at 5 MiB). Invalid UTF-8 stays V16; a summary within the bound is unchanged | `TestResourceLinkResultSummaryOverBound` (new, `mcp/result_helpers_v020_test.go`: a summary whose block encodes to 64 MiB + 1 returns nil and `ErrProtocol`, with a recovered panic reported as a FAIL line; a 1 MiB summary is built; red before the change); `TestTextResultOverBoundPanics` (new, same file: `TextResult` and `ErrorResult` over 64 MiB + 1 panic when called directly; a tool handler returning `TextResult` over the bound gives the client that `isError` result and a `tool-panic` diagnostic, and the next call succeeds; green before the change, a characterization); plants P45, P46 |
| V57 | 0025's API ships in this release (added 2026-12-15, 0025 H26) | decided (owner ruling on 0025 H26, 2026-12-15, verbatim: "Fold into v0.2.0 (Recommended)"; this record re-accepted 2026-12-15, verbatim: "Accept all, commit (Recommended)"): `v0.2.0` carries 0025's `(*Server).RedactMeta` and `RedactedMeta`, decided and tested under 0025; this record changes none of 0025's rows. Landing order: this PLAN's Phases 1 to 4, then 0025's Phases 1 to 3, then this PLAN's Phases 5 to 8, which are 0025's Phases 4 to 7, run once for the joint candidate. The tag waits for 0025's build. Shared files, in order: `mcp/api_external_test.go` (this PLAN's Phase 2, then 0025's Phase 2), `tools/test-inventory.json` (this PLAN's Phases 2 and 3, then 0025's Phase 2), `CHANGELOG.md` (this PLAN's Phase 4 writes the `[0.2.0]` entry, then 0025's Phase 3 adds its Added item); a later edit adds to the earlier one and never rewrites it. Fallback (0025 H34): if 0025's build stops and the owner invokes the fallback, this record tags `v0.2.0` alone with its two names (V01 and V24's expected set is two names; V35's check uses this PLAN's Scope alone), any 0025 commit on `main` is reverted by the owner with a revert commit before this PLAN's Phase 5, and 0025 moves to `v0.3.0` | PLAN Phase 5 step 2: the comparison lists exactly the four added names (two under the fallback), and `git diff --name-only 23c8bca` names only files in the union of both Scope lists; plant P47 |
| V58 | The tag push and the `verify` run of C (added 2026-12-19) | ~~**open.** V40's old order pushed the tag after `main`'s `verify` run of C was green. The owner's ruling puts both pushes inside the hour of the one certification, and CI's job timeouts are 120 minutes (`.github/workflows/verify.yml`), so the run may not be green, or even finished, when the tag push is due. Options in "Open rows" below~~ **decided (owner ruling, 2026-12-19, verbatim: "Tag waits for green verify (Recommended)"; option (a) below).** The owner pushes `main` (V59), the `verify` run of C must finish green, and only then is the tag pushed, inside the hour of V39 and V61. The owner was told that the last 7 green `verify` runs took 30 to 37 minutes and one took 62 minutes, so `main` is pushed promptly after the certification. If the green run comes after the hour, V61 applies once: Phase 6 steps 1 and 2 (the three-host preflight and `make vuln-evidence`) run again at C, and `verify-receipt` is fed the tag line alone. No red commit is tagged: a red run is V41 (a fix commit, a new C, and the unpushed local tag deleted per V60). A run neither green nor red (cancelled, or failed outside the tests) is V63. If the green run also misses the repeated hour, the phase stops for the owner (the ruling says "repeat … once") | before the tag push, `gh run list --workflow verify.yml --branch main --commit <C> --json conclusion,status` shows one run with `status` `completed` and `conclusion` `success`; the clock against Phase 6's log (V61); plant P55: the same read against a scratch fixture whose run is `failure`, or `in_progress`, is reported as not green and the tag push is refused |
| V59 | Order of the two pushes (added 2026-12-19) | decided (settled by V29, which puts the tag on a commit that is on `main`, and by V41): `main` is pushed first. Before the tag push, `git ls-remote origin refs/heads/main` prints C. A rejected `main` push (origin moved) or a tag pushed alone is never followed by the tag push. The tag, once pushed, is never moved or deleted (V29) | PLAN Phase 7 step 1; plant P54: the same read against a scratch remote whose `main` holds another commit reports that it is not C |
| V60 | `main` push rejected, or C changes before either push (added 2026-12-19) | decided (settled by V41): the certification belongs to C alone (the receipt is keyed to the commit: `scripts/cicd_receipt.py:139-140`, and a receipt of another commit is refused, `scripts/test_cicd_receipt.py` `test_receipt_for_another_commit_and_every_outgoing_tip`). A rejected `main` push, a fix commit, or any change of C voids the run. The unpushed local tag is deleted by the owner on an explicit ask (it was never published, so V29's never-move rule does not bind it); the PLAN's Phases 5 and 6 run again at the new commit, which gets a new tag | that test; PLAN Phase 6 step 1 reads `HEAD` equal to C before the tag is created |
| V61 | The hour lapses between the two pushes (added 2026-12-19) | decided (extends V39): the hour counts from the end of Phase 6 steps 1 and 2 (the receipt's and the evidence's `completed_at`), and both pushes fall inside it. If `main` is pushed inside the hour and the tag push is due past it, Phase 6 steps 1 and 2 run again at C and `verify-receipt` is fed the tag line alone (a fresh evidence, so it is not "already consumed"). Nothing in git enforces the hour at push time: the global pre-push hook is the disclosure guard only (V38), so the owner's push timing and `verify-receipt`'s age check (3,599 s accepted, 3,600 s refused: `scripts/test_cicd_receipt.py:162`) are the controls | that test; PLAN Phase 7 step 3 reads the clock against Phase 6's log |
| V62 | 0025's Phase 0 beside this PLAN's Phase 4 (added 2026-12-19) | decided (owner ruling, 2026-12-19, verbatim: "do this, yes", quoted at V40): 0025's Phase 0 may start once this PLAN's Phase 3 is committed (`5fe2224`), while Phase 4 is under way. Phase 0 writes no file in the tree: it reads a scratch clone of the committed `HEAD`, and its record entry goes into 0025's PLAN after this PLAN's Phase 4 is committed. This PLAN's Phase 4 writes `CHANGELOG.md`, doc comments in source files, annotations in the 0016 and 0019 records, this pair's statuses and `docs/README.md`; no 0025 file, and nothing Phase 0 reads at the clone. 0025's Phase 1 still waits for this PLAN's Phase 4 to be committed (both write `CHANGELOG.md` and docs). Refines V57's landing order; nothing else in V57 moves | 0025 PLAN Phase 0 steps 1 and 4 (amended); `git status --porcelain` after Phase 0 shows no path written by Phase 0 |
| V63 | The `verify` run of C ends neither green nor red: cancelled, timed out at the job bound, or failed in a step outside the tests (runner lost, setup or checkout failure) (added 2026-12-19, missing-case review of V58) | ~~**open.** V58 says "no red commit is tagged" and the tag waits for green; it does not say whether such a run may be re-run on C, which is unchanged, or counts as red. Options in "Open rows" below~~ **decided (owner ruling, 2026-12-19, verbatim: "One rerun if outside tests (Recommended)"; option (a) below).** When the `verify` run of C ends neither green nor red, the owner (or the coordinator on the owner's ask) runs one `gh run rerun <run-id> --failed`, and only when the failure is outside the test steps; a failure in a test step is red (V41). "Outside the test steps" is decided from the failed jobs' step names, read from `gh run view <run-id> --json attempt,status,conclusion,jobs`. The test steps are the four of `.github/workflows/verify.yml` at C that run the suites: `Pre-add check` and `Coverage check` (job `native`), `Race` (job `race`) and `Conformance` (job `conformance`). The failure is outside the tests when no step of any job has `conclusion` `failure` under one of those four names: a failed step named `Check out`, `Set up Python`, `Set up Node`, `Set up the preferred Go for tool preparation`, `Prepare pinned tools, dependencies and the conformance runner`, `Set up the cell's Go`, `Set up Go` or `Check native identity`, a job with `conclusion` `failure` and no steps (runner lost before the job began), or a run `cancelled`, or a test step `cancelled` at the job bound with no test step `failure`. The `summary` job's `Fail unless every required job succeeded` step fails whenever another job does, so it is ignored. A failed step whose name is in neither list stops for the owner. The rerun's green counts as V58's green, inside the same hour or V61's one repeat. A second non-green run (`attempt` 2 not green) is red: V41 applies, and no second rerun is issued | before the rerun, `gh run view <run-id> --json attempt,status,conclusion,jobs` is read and every failed step name is matched against the two lists (PLAN Phase 7 step 4 (ii)); after it, `attempt` is 2 and the run is `completed` and `success`; plant P56: the same read over a scratch fixture whose `Race` step has `conclusion` `failure` is classified red and no rerun is issued; plant P57: a fixture whose attempt 2 is `failure` is classified red and a second rerun is refused |
| V64 | On the Windows laptop, `scripts/test_make_tasks.py` clears `os.environ` and `make_tasks.main` then calls `Path.home()`, which Windows cannot answer without its home variables (added 2026-12-20) | **decided (owner ruling, 2026-12-20, verbatim: "Into 0024 Phase 4/5")**: a test-only fix in the PLAN's Phase 4 (step 6), in Phase 4's commit. The tests that clear the environment keep the platform's home variables in it (`HOME`, `USERPROFILE`, `HOMEDRIVE`, `HOMEPATH`, each only when present), through one helper in the test file; `scripts/make_tasks.py` is unchanged, so the tests still exercise its real `Path.home()` call (`:190`). Patching `Path.home` is not chosen: it would hide a real home lookup failure. Evidence: 0019 R35, closed with `v0.1.1` (five `RuntimeError: Could not determine home directory.` errors and one follow-on failure on the Windows laptop in 0019's Phase 5 pass 2 gate log; on Windows `pathlib` finds home only through `USERPROFILE` or `HOMEDRIVE` and `HOMEPATH`, while macOS and Linux fall back to the password database). `main` has the same call and cleared environments (`scripts/test_make_tasks.py:54`, `:62`, `:80`, `:88`, `:169`, `:245`, `:253`, `:292` at `93a5d1f`). Landing in Phase 4 puts the fix before the 0027 pin commit and Phase 6's preflight, whose Windows legs run this file | red on the Windows laptop before the fix and green after: `python -B scripts/test_make_tasks.py` through `run-on-host --need windows` (native, never WSL), exit 1 with the `Path.home()` errors, then exit 0; `test_cleared_environment_keeps_home` (new, every host: each home variable present in `os.environ` is in the helper's environment); plant P58 |

### Open rows: options as put to the owner

Each list is recommended first, with its cost. O1 to O4 are kept as they were
put, with the ruling under each.

**O1 (rows V04, V05, V14): does a helper check anything the schema does not?**

*Ruled 2026-12-15, verbatim: "Reject bad input (Recommended)": option (a),
with the caller's spelling kept byte for byte. Rows V04, V05 and V14.*

* (a) *Recommended:* `ImageResult` rejects empty `data`, and a `mimeType`
  that `mime.ParseMediaType` cannot parse or whose type is not `image`;
  `ResourceLinkResult` rejects a present `mimeType` that does not parse (any
  type allowed, so HFSC's `application/vnd.maccavelli.hfsc.manifest+json` and
  `application/octet-stream` pass). Errors are `ErrProtocol` with a message
  naming the field; the result is nil. Cost: two checks with the standard
  library's `mime`, no new dependency; the helper becomes stricter than the
  schema and than the `protocol` constructors, so a caller who wants a
  non-image type in an image block must use the constructor; FA39's row is
  annotated to point here. The plants "a wrong MIME type that passes" and "empty
  data that passes" become catchable defects.
* (b) Parse only: both helpers reject an empty or unparseable `mimeType`; any
  type is allowed, and empty `data` is accepted. Cost: `text/plain` in an image
  block passes; a zero-byte image passes; one plant ("wrong MIME type") is
  caught only for unparseable values.
* (c) Schema only, as built: any `mimeType` string and empty `data` are
  accepted, and tests pin that acceptance as the contract. Cost: a client may
  receive an image block it cannot render, with no error anywhere; "a wrong
  MIME type that passes" is then the defined behaviour, not a defect, and its
  plant inverts (a check that rejects a valid value is the defect).

**O2 (row V08): blocks whose encoding exceeds the 4 MiB codec bound.**

*Ruled 2026-12-15, verbatim: "Lift the bound": option (b), the owner told it is
"truer to the frame setting; touches generated code and delays the tag". Rows
V08 and V44 to V52; O5 and O6 below are the design choices inside it.*

* (a) Document and pin the ceiling. `ImageResult`'s comment says a block whose
  encoding exceeds 4,194,304 bytes is rejected at construction with
  `ErrProtocol`, whatever `FrameBytes` the transport allows, and that the same
  holds for `protocol.ContentBlockFromAudioContent`; a test builds one block
  under and one over the bound. Cost: a server that raises `FrameBytes` above
  4 MiB cannot inline an image or audio larger than about 3 MiB decoded, and
  0016 FA42's one-read claim stays false.
* (b) Lift the bound to the transport's hard cap (64 MiB) in
  `protocol/codecs.go`, through the `cmd/mcpgen` emitter, and regenerate.
  Cost: a generated-code change, `make generate-check` and codec
  qualification; it widens the lift, and it delays `v0.2.0`.
* (c) Ship as is, undocumented, and open a later record. Cost: `v0.2.0` freezes
  an unannounced failure mode in a tag that cannot change.

**O3 (row V22): a resource read error with `data: {"uri": …}`.**

*Ruled 2026-12-15, verbatim: "Add mcp.ResourceError(uri) (Recommended)": the
constructor of (b) below, recommended when the ruling was asked. Rows V01, V22,
V24, V42 and V43.*

* (a) No go-mcp-lib change in `v0.2.0`; the finding goes to magictools 0044.
  Cost: 0044 amends a row before P5, or P5 waits for a later tag.
* (b) Add one exported constructor, `mcp.ResourceError(uri string) error`, that
  answers `-32602` with `data` `{"uri": uri}` on both eras. Cost: a new exported
  name with wire tests on both eras, and a later tag.
* (c) Add an exported `Data` member to `TypedError` that `wireError` forwards.
  Cost: any handler could then put arbitrary data on the wire, which needs
  bounds and redaction rules.

**O4 (row V28): `v0.2.0` publishes everything on `main`, including 0019's fix.**

*Ruled 2026-12-15, verbatim: "Let 0019's built rows ship (Recommended)":
option (a). Row V28.*

* (a) *Recommended:* tag `main` as it stands; 0019's built rows (S1 to S4, S6;
  `53010eb`) ship while S5 stays open; 0019's MADR and 0016 FR40 are annotated;
  the CHANGELOG's Fixed section lists the tolerance. Cost: `v0.2.0` carries
  behaviour from a record that is not accepted as a whole.
* (b) Revert `53010eb` before the tag. Cost: two extra commits, and `v0.2.0`
  keeps failing the legacy ping that magictools' gateway health check sends.
* (c) Hold `v0.2.0` until 0019 is accepted and S5 is built. Cost: 0044 P5 waits
  on a transport-core design whose rows are all open, with no bound.

**O5 (row V44): where the effective message bound comes from.**

*Ruled 2026-12-15, verbatim: "Frame + fixed 64 MiB (Recommended)": option (a),
with the record review's two cost corrections written into (a) and (b) below
(marked "corrected"). Row V44.*

The transport already checks every inbound frame against the session's
`FrameBytes` before any decode, and every outbound frame after encoding
(Grounding). The question is what the in-process codec calls use.

* (a) *Recommended:* the session's `FrameBytes`, enforced where it is today, in
  the transport, is the one per-message size bound. Every message-path codec
  call (V45) uses one fixed in-process ceiling: `codec.DefaultBounds()` with
  `MaxFrameBytes` at the 64 MiB hard cap and depth, numeric-token and exponent
  bounds unchanged, returned by one function in `internal/validation`, which
  the generated code already imports. No exported name, no new package, no
  global, no change to the generated API, the default frame or the hard caps.
  Cost: a value over the session's frame is fully built and schema-validated in
  process before the transport rejects it at send. The second draft put that
  work at "up to the value's size"; corrected: measured end to end, it
  allocates up to 364× the value for a dense value (P-i), for a value of at
  most 64 MiB. The failure for such a value moves from
  construction to send; 0002 REPORT F06 asked for "per-operation bounds
  reaching every owned conversion", which this meets through the transport
  rather than in every conversion.
* (b) Per-operation bounds, as F06 described: the session's resolved frame is
  carried to every `mcp` conversion, and the generated hooks receive bounds
  through a new emitted path (per-call marshal options carrying the bounds,
  because a `MarshalJSONTo` method has no session and `encoding/json/v2` has no
  caller-defined options); values built outside a session (`ImageResult`, the
  `protocol` constructors) use the hard cap. Cost: a change to the generated
  code of every owned type, which F06 says returns for review if it changes the
  generated API; a private path from `transport.Handle` to the resolved limits;
  a much larger build and test surface and a later tag. Both fail that one
  request; the second draft said they differ "only in where an over-frame value
  fails". Corrected: they also differ in error kinds. Under (b) the conversion
  fails first, with `ErrProtocol` ("tool arguments rejected", "progress
  parameters rejected", as at `23c8bca`, P-k); under (a) the transport refuses
  the message and the call returns `ErrResourceLimit` (V54).
* (c) A settable ceiling: an exported variable or option that sets the
  in-process bound for the process. Cost: a mutable global, which F06 rules
  out; two servers with different frames in one process share one value; a new
  exported name.

**O6 (row V50): what replaces the decode protection the 4 MiB bound gave.**

*Ruled 2026-12-15, verbatim: "Cap JSON values per frame (Recommended)": option
(a), the count run before `ValidateRaw`, applied in both directions (V50). The
premise below is corrected.*

Today a peer can send a frame up to the receiver's `FrameBytes`, but the owned
decoding stops at 4 MiB, so decoding a hostile frame allocates at most what
4 MiB of input allows. Decoding into `any` for schema validation allocates
about 60 to 67 times the input for a dense array and 3 times for one string
(P-e). After the lift the receiver's frame is the limit.

*Premise corrected in record pass 3.* P-e measured one codec call. Measured end
to end, today's exposure is larger (P-h, P-i): at `23c8bca`, a 3 MiB dense
`_meta` frame at the default frame allocates 1.15 GB (364×), and go-sdk's own
decode of `_meta` alone is 49× to 57×. At a raised frame, go-sdk decodes before
the owned 4 MiB bound rejects, so a 15 MiB dense frame allocates 1.10 GB at a
16 MiB frame. The cap fixes that raised-frame exposure, which exists today, as
well as the one the lift would create: such a frame is refused before any
decode. It does not reduce the default-frame figure: a 4 MiB frame holds at
most 2,097,148 values (P-j), under the cap, so a 3 MiB dense frame is still
accepted and still allocates about 1.15 GB.

* (a) *Recommended:* bound the number of JSON values in one inbound frame at
  2,097,152 (the most a 4 MiB frame can hold, two bytes per value), checked by
  the transport's inbound raw check (`internal/transporthandle`), with no
  exported name. A frame over it is rejected like a frame over the size limit
  (`ErrLimit`, `ErrResourceLimit`; connection-fatal, FA21). Large strings, the
  shape of base64 content, are one value each and pass. Cost: a second token
  scan of each inbound frame in the transport (the codec's scan is not exported
  with a count); a legitimate message with more than about two million values
  is refused even when it fits the frame; one new test and plant; worst-case
  allocation per inbound frame stays near today's default-frame worst case
  (about 1.15 GB for a dense frame, not lowered). Measured (P-j): the count
  costs at most 57 ms on a 63 MiB frame and about 20 ms when it stops at the
  cap, against `ValidateRaw`'s 554 ms on a 63 MiB dense frame.
* (b) No new bound: the receiver's frame is the limit, and the `Limits`
  comments state the measured factor. Cost: a peer on a session with an
  explicit 16 MiB frame (no permission needed) can force about 1.1 GB of
  allocation per dense frame, and about 4.4 GB at 64 MiB with
  `AllowLargeFrames` (P-e); the default 4 MiB frame keeps today's exposure.
  (Corrected: these are P-e's one-call figures; end to end, at 364× (P-i), a
  dense frame would allocate several times more.)
* (c) An exported `MaxValues` field on `codec.Bounds` (zero meaning a default
  of 2,097,152), enforced in the codec's own scan on every codec call and used
  by the transport. Cost: an exported field frozen by the tag (V01, V24 grow),
  every `Bounds` literal reviewed, and in-process values the application builds
  are limited too.

**V58, the tag push and the `verify` run of C (~~open,~~ added 2026-12-19).**

*Ruled 2026-12-19, verbatim: "Tag waits for green verify (Recommended)":
option (a), put with the measured durations (the last 7 green `verify` runs
took 30 to 37 minutes, one 62 minutes), which answer (c)'s read. Row V58.*

The
owner's single-certification ruling (V40) fixes one preflight and both pushes
inside one hour. It does not say whether the tag push waits for `verify` on C.
Local evidence: `verify.yml` has no tag trigger and no release job, so a tag
push cannot fail or start anything in CI; the risk is only a published tag on a
commit whose CI turns red. Per V29 a pushed tag is never moved, so the repair
would be `v0.2.1` with a `retract v0.2.0` line (PLAN Rollback). I did not read
a recent `verify` run's duration.

* (a) **The tag push waits for a green `verify` run of C; recommended.** If the
  run is green inside the hour, push the tag; if not, V61 applies: Phase 6
  steps 1 and 2 run again at C and the tag line is verified alone. Cost: when CI
  takes most of the hour, the three-host preflight repeats (the dominant cost of
  this gate), but no red commit is ever tagged. This keeps V40's original
  guarantee.
* (b) **The tag push follows the `main` push inside the hour, whether or not
  `verify` has finished.** Cost: a red run after the push leaves a public
  `v0.2.0` on a red commit; the fix is `v0.2.1` and the retraction. This is the
  literal reading of "within the same hour" and the cheapest in compute.
* (c) **Measure first, then choose.** Read the duration of the last green
  `verify` run on `main` (`gh run list`, read-only); if it is under about 40
  minutes, take (a), otherwise (b). Cost: one read before the ruling; the
  threshold is a judgement, so the owner would still confirm it.

**V63, a `verify` run of C that ends neither green nor red (~~open,~~ added
2026-12-19, missing-case review of V58).**

*Ruled 2026-12-19, verbatim: "One rerun if outside tests (Recommended)":
option (a). Row V63, which also says how "outside the test steps" is decided.*

A run can be cancelled, stop at a
job's 120-minute bound, or fail in a step that runs no test (runner lost,
checkout or setup-go failure). C is unchanged, so V41's fix commit has nothing
to fix.

* (a) *Recommended:* one re-run of the failed jobs on C (`gh run rerun
  <run-id> --failed`), and only when every failed job's log shows the failure
  outside the test steps; its green counts as V58's green, inside the same
  hour or V61's one repeat. A failing test step, or a second non-green run, is
  red (V41). Cost: a judgement on the log per failure; one more CI run's wait.
* (b) Any non-green run counts as red: the owner makes a new commit (V41) and
  the certification runs again. Cost: a full three-host preflight for an
  infrastructure fault, with no code change to make, so the "fix" commit would
  be empty or cosmetic.
* (c) Stop for the owner on each such run and decide then. Cost: the release
  waits on the owner's next turn, and the hour may lapse (V61).

## Consequences

* Good, because 0044 P5 gets a released, proxy-resolvable core with the two
  helpers and the resource error it names, and the tag guarantees A1, A20 and
  M12 by test.
* Good, because every input state of both helpers and of `ResourceError` has a
  defined, tested outcome before the API is frozen.
* Good, because `FrameBytes` becomes true: a raised frame carries a result,
  argument or notification of that size in both directions, and the comments
  that said so are made correct.
* Good, because the record adds no dependency and two exported names,
  `mcp.ResourceError` and `transport.StdioWithLimits`. *(Amended 2026-12-15:
  the release adds four with 0025's two, V57.)*
* Bad, because the tag waits for 0025's build (V57, amended 2026-12-15).
* Good, because a stdio server, which every fleet sub-server is, can raise its
  frame (V53).
* Good, because the value cap removes a raised-frame decode exposure that
  exists at `23c8bca` (V50).
* Bad, because the lift changes generated code and the generator's retained
  review record, and so needs the generator gates and a three-target compile
  qualification before the tag.
* Bad, because a raised-frame server can now send a result that a default-frame
  client cannot receive, which ends that client's session (V47); peers must
  raise `FrameBytes` together.
* Bad, because the default-frame worst case is not lowered: a dense frame under
  4 MiB still allocates about 364× its size (P-i, V50).
* Bad, because a message of more than 2,097,152 JSON values is refused even
  when it fits the frame (V50).
* Bad, because error kinds visible to callers change for over-frame messages
  (V54), and an
  over-frame value is built in full before it fails at send (V44).
* Bad, because `v0.2.0` also publishes everything else on `main` since
  `v0.1.0` (V23, V28), including the Go 1.27.5 floor; a consumer taking it needs
  Go 1.27.5.
* Bad, because a tag cannot be changed after the push; a defect found later
  needs `v0.2.1`.
* Neutral, because 0046's `cssamcp` gains nothing from `v0.2.0`, and 0046 Y7
  already rebuilds it when `fleet/go.mod` moves.

### Confirmation

The build is confirmed when every decided row's test is green, every plant in
the PLAN was seen failing on a scratch copy, the generator gates passed (V49),
`make preflight` certified the candidate on three hosts, and the `verify` run
of that commit is green. The release is confirmed when V29's two `ls-remote`
lines match the certified commit and V34's three reads hold.

## Pros and Cons of the Options

### A. Release `main` with the helpers as built, pinned by tests

* Good, because it follows F7 and FA39 and FA40 as ruled, with the owner's
  2026-12-15 rulings added as rows.
* Good, because the tests close the gaps the 0016 Phase 8 tests left (MIME,
  URI, size, annotations, summary, sizes above 4 MiB).
* Bad, because it also releases other records' work (V28).

### B. Reopen the helpers' API first

* Good, because `ImageResult` could carry annotations and `_meta`.
* Bad, because it reverses an owner ruling (FA39's signature) and widens the
  lift with an `AudioResult` that 0044 does not need.

### C. Release branch from `v0.1.0`

* Good, because `v0.2.0` would carry only the helpers.
* Bad, because it ships without the Go 1.27.5 security floor and the transport
  fixes, makes `main` and the release diverge, and needs a backport process
  this repository does not have.

### D. No release; constructors on `v0.1.0`

* Good, because nothing in go-mcp-lib changes.
* Bad, because the owner rejected it (F7), and HFSC would carry its own copies
  of the two helpers.

## More Information

* Plan: [0024-PLAN-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md](0024-PLAN-release-core-v0-2-0-with-the-image-and-resource-link-helpers.md).
* This is a new number rather than an amendment to 0016, because the release is
  its own decision (0016's release phase was `v0.1.0`), and F7 asks for "a
  go-mcp-lib record". The helper rows FA39 and FA40 stay 0016's; where O1 or O2
  changes or extends their behaviour, those rows are annotated to point here,
  not rewritten. 0016 FA42's one-read sentence becomes true under O2 and is
  annotated, not rewritten. 0002 REPORT F06 is the earlier finding the lift
  closes.
* Owner rulings of 2026-12-15 recorded as rows: O1 (V04, V05, V14), O2 (V08),
  O3 (V22), O4 (V28), the push gates (V39, V40), O5 (V44), O6 (V50), the stdio
  constructor (V53) and the error kinds (V54). The record review's fixes are
  rows V42, V45, V48, V49 and V55. Phase 0 deviation D1 (V56), ruled
  2026-12-15; see the amendment below. 0025's H26 ruling (V57), 2026-12-15;
  see the second amendment below. Phase 3 deviations D2 and D3, ruled
  2026-12-18; see their amendments below. Phase 3 deviation D4 (tests short
  of rows V45, V46, V48, V50 and V53), ruled 2026-12-18, verbatim: "Complete
  the six tests as written (Recommended)"; it brings the tests up to the rows
  and changes no row, so it is recorded in the PLAN only. Phase 3 deviation D5
  (two plant-table cells), ruled for P33 on 2026-12-18, verbatim: "Add a case
  so P33's named test catches it"; it adds a test case and changes no row, so
  it is recorded in the PLAN only. D5 for P35, ruled 2026-12-18, verbatim:
  "Point the cell at TestInboundValueBound (Recommended)"; records only, it
  changes a PLAN cell and no row. Phase 3 deviation D6 (the race budget),
  ruled 2026-12-18; see its amendment below (V36). Phase 3 deviation D7
  (`TestSubscriptionEndOverFrame`, V54's subscription-end pin, decided under
  `-race` by `EndSubscription`'s five-second bound), ~~open 2026-12-18; its
  options are in the PLAN, and a ruling that changes V54 or the bound is
  recorded here as an amendment~~ ruled 2026-12-18; see its amendment below
  (V54's Test cell). Phase 3 deviation D8 (over a real transport, an
  over-frame subscription-end returns `ErrTransport`, not V54's
  `ErrResourceLimit`; found by D7's rewritten test), ~~open 2026-12-18; its
  evidence and options are in the PLAN, and a ruling that changes V54 is
  recorded here as an amendment~~ ruled 2026-12-18; see its amendment below
  (V54, V36 and the FA21 grounding fact). Phase 3 deviation D9 (V48's and
  V50's over-frame result kind pinned by `ErrToolCall` alone, without the
  `-32603` code and the message), ruled 2026-12-19, verbatim: "Finish the
  review, then pass 7 (Recommended)"; it brings the tests up to rows V48, V50
  and V54 and changes no row, so it is recorded in the PLAN only, with the
  owner's commit `f633045`.
* Facts for magictools'
  `0044-MADR-build-hfsc-into-fleet-as-the-large-content-engine.md` (accepted;
  a separate stream is amending it now; not edited here):
  * 0044 depends on V08 and V22 here (its rows G4 and G5).
  * With the bound lifted, 0044's `readMax` formula (section 10) and its rows
    M2, M3, M5, M7, M8, F7 and P3 can use the frame bound, on two conditions:
    MagicTools raises the reader's `FrameBytes` on both peers (V47: otherwise
    the reading client's session ends), and on HTTP raises `EventBytes` on both
    peers too (V46).
  * HFSC's sub-servers serve through stdio, so they raise their frame with
    `transport.StdioWithLimits` (V53); `transport.Stdio()` stays at 4 MiB.
  * go-mcp-lib has no getter that reports a handle's resolved `FrameBytes`.
    If 0044 needs the frame at run time (for `readMax`), it keeps the value it
    passed to the constructor; a getter would need its own record here.
  * 0044 G4's test runs "through an in-memory go-mcp-lib `v0.2.0` client and
    server" at a 16 MiB frame; `transport.InMemory` takes no `Limits` and stays
    at 4 MiB (V52), so that test needs `transport.IO` over pipes or the HTTP
    pair.
  * With `ResourceError`, 0044's rows A6 and M9 and its resource-error contract
    rows (section 10, A.4) hold as written. Returned unwrapped, every case
    carries the same message (`mcp: protocol error: resource not found`), which
    keeps 0044's "identical in every case" uniform; a wrapped error puts the
    handler's text on the wire (V42).
  * Under V50, a frame of more than 2,097,152 JSON values is refused in either
    direction; 0044's manifests and descriptors are far below that, and a
    12.5 MB blob is one value.
  * Over-frame tool arguments and progress notifications return
    `ErrResourceLimit` (V54); an over-frame result reaches the client as
    `ErrToolCall` "request failed" with the transport's `-32603` reply.
* Other findings, reported and not acted on here: 0044 A20's reference to "a
  middleware's `Parameters()` view" (V21); 0046 Y7's "whose additions are
  `ImageResult` and `ResourceLinkResult`" understates `v0.2.0`, which also
  carries the transport fixes, 0019's fix, the lift, `ResourceError` and the
  1.27.5 floor, and now `StdioWithLimits`, the error-kind change and the value
  cap (0046's rebuild at the move covers it).
* Grounding is at `23c8bca` and is re-checked in the PLAN's Phase 0.
* *Note, 2026-12-19 (no row of this record changes).* The owner ruled, verbatim:
  "Cut go-mcp-lib v0.1.1 now (Recommended)": ~~a release branch from `v0.1.0`
  carrying `53010eb`~~ *(struck 2026-12-19, text-only fix pass: 0019's R6 ruled
  no branch and R1 fixes four commits; see the follow-up below)*, tagged `v0.1.1` on the owner's word, recorded in
  [0019-MADR-accept-a-legacy-ping-that-carries-no-params.md](0019-MADR-accept-a-legacy-ping-that-carries-no-params.md)
  (amendment of 2026-12-19, rows R1 to R23) and its PLAN's Phase 5. If that tag
  is pushed before `v0.2.0`, three statements here read differently, and are
  for this record's own next pass to reconcile: V28 and the O4 discussion
  present `v0.2.0` as the release that publishes 0019's fix, which `v0.1.1`
  would publish first; V31's Fixed item for the tolerance would repeat a fix
  already released in `v0.1.1`, and `main`'s CHANGELOG has no `[0.1.1]` section
  (~~0019's open question R10~~ *0019's R10, settled 2026-12-19 as the
  coordinator's default: `v0.1.1` carries its own `[0.1.1]` entry*); and 0016 FR40's "0019's fix stays unpublished",
  which V28 plans to annotate, would point at `v0.1.1` as well. V24's
  comparison against `v0.1.0` is unaffected (`v0.1.1` adds no exported
  declaration, 0019 R2), as are V29 (an annotated `v0.2.0`), V32 (no fleet tag)
  and V34 (`@latest` names `v0.2.0` once it exists, since Go orders `v0.1.1`
  below it). V35's pause of "0019 Phase 4 (S5)" is unchanged; 0019's open
  question R19 may move S5 to a new number, which V35 would then point to.
  *Follow-up, 2026-12-19:* R19 was ruled ("Move S5 to a new pair 0026
  (Recommended)"); V35 carries the dated pointer to
  [0026-MADR-answer-malformed-params-without-ending-the-session.md](0026-MADR-answer-malformed-params-without-ending-the-session.md).
  0019's R6 was ruled "Tag only (Recommended)", so `v0.1.1` is a tag with no
  release branch, and R8 "Backport the 1.27.5 pin move (Recommended)", so
  `v0.1.1` also says `go 1.27.5`; V25's statement about `v0.2.0`'s `go` line is
  unaffected.
* *Note, 2026-12-20 (no row of this record changes): `v0.1.1` is withdrawn.* The
  owner ruled, verbatim: "Switch to v0.2.0 (Recommended)". No `v0.1.1` tag was
  pushed or will be; 0019's Phase 5 stops at its pass 2, recorded in
  [0019-MADR-accept-a-legacy-ping-that-carries-no-params.md](0019-MADR-accept-a-legacy-ping-that-carries-no-params.md)
  (record pass 5, section "Withdrawal of `v0.1.1`"). The note of 2026-12-19
  above therefore no longer applies: V28 and the O4 discussion are true as
  written (`v0.2.0` is the first release that carries 0019's fix), V31's Fixed
  item repeats nothing, `main`'s CHANGELOG needs no `[0.1.1]` section, and
  0016 FR40's annotation points here alone. The owner's separate ruling on npm,
  verbatim "Move the pin to npm 12.2.3", is carried by
  [0027-MADR-move-the-npm-pin-to-12-2-3.md](0027-MADR-move-the-npm-pin-to-12-2-3.md),
  which lands before this record's Phase 5 (the PLAN's Prerequisites).
* *Note, 2026-12-20, record pass of the same day (rows V35 and V64 amended or
  added; no other row changes; the record stays `accepted`).* Four rulings
  reach this record. (1) 0019's outbound half, verbatim "Fix in v0.2.0 via a
  0019 phase (Recommended)": with a link installed, a legacy `ping` with absent
  or null params is still refused at `93a5d1f`, so V28's "0019's built change
  ships" needs 0019's new Phase 6 on `main` before Phase 5
  ([0019-MADR-accept-a-legacy-ping-that-carries-no-params.md](0019-MADR-accept-a-legacy-ping-that-carries-no-params.md)
  rows L1 to L17; *L1 to L20 since the second pass of the day below*); V28 and V31's Fixed item stand, true of the tagged commit
  once that phase lands. (2) 0027 N13, verbatim "Skip the pin commit by SHA
  (Recommended)": V35's check text, amended. (3) The Windows test defect,
  verbatim "Into 0024 Phase 4/5": V64, Phase 4 step 6, and the Scope widened
  by `scripts/test_make_tasks.py`. (4) 0025 H13, verbatim "Split H13 into two
  eras (Recommended)": a record edit in 0025 only. The phase order for
  `v0.2.0` is fixed in the PLAN's Prerequisites: this PLAN's Phase 4 (with
  V64's fix), 0019's Phase 6, 0025's Phases 1 to 3, the 0027 pin commit, then
  the joint Phase 5 and Phases 6 (the single preflight), 7 and 8. V62's "its
  record entry goes into 0025's PLAN after this PLAN's Phase 4 is committed" is
  overtaken: the owner's "Switch to v0.2.0 (Recommended)" drives the two
  records side by side, and 0025's Phase 0 entry is recorded now (0025 PLAN,
  dated note).
* *Note, 2026-12-20, second record pass of the day (row V35's check text
  amended; no other row changes; the record stays `accepted`).* The owner ruled
  0019's L13, verbatim "Skip it by SHA, like the pin commit (Recommended)": the
  scope check skips 0019's Phase 6 commit by SHA as it skips the 0027 pin
  commit, and checks the ranges on either side of both (V35; plant P60 in the
  PLAN). The owner also ruled 0019's L10, verbatim "Cover both in Phase 6
  (Recommended)": 0019's Phase 6 now also fixes `notifications/initialized` and
  `notifications/roots/list_changed` with absent or null params, with no change
  to its file list. Phase 5 no longer waits on L13.

### Amendment: Phase 0 deviation D1, 2026-12-15

This amendment records the owner's ruling on a deviation found in the PLAN's
Phase 0 (pass 1). The record's status stays `accepted`.

Finding. The grounding fact "`textBlock` … cannot fail" (`mcp/results.go:66-74`)
does not hold. `textBlock` panics when the text block's encoding exceeds the
in-process codec bound: at `23c8bca` a 5,242,880-byte `TextResult`, or a
`ResourceLinkResult` summary of that size, panics with `json: cannot marshal
from Go protocol.TextContent: codec: offset 0: frame is 5242905 bytes; limit is
4194304`. Inside a tool handler FA07 recovers it as an `isError` result with a
`tool-panic` diagnostic, and the session survives. The behaviour predates this
record (`textBlock` is the same at `v0.1.0`). No row covered an over-bound
summary or text, and V46's "`ErrProtocol` from the helpers" did not hold for
`ResourceLinkResult`'s summary, `TextResult` or `ErrorResult`.

Ruling, the owner, 2026-12-15, verbatim: "Error where possible (Recommended)".

Resolution, recorded in this record: the grounding fact is corrected (struck
through, not deleted); row V56 is added as decided; V46's outcome is corrected
to agree with V56; V16, V31 and V36 are annotated to point to V56. The PLAN
gains V56's tests (Phase 1), its code (Phase 2), the comments (Phase 4) and
plants P45 and P46.

### Amendment: Phase 3 deviation D2, 2026-12-18

This amendment records the owner's ruling on a deviation found while executing
the PLAN's Phase 3. The record's status stays `accepted`. Historical rationale
is not rewritten; the correction is this section.

Finding. `declaredSchema.normalize` (`mcp/schema.go:220,234`) is the live tool
argument path (`mcp/tools.go:366`), not a registration-schema load. It still
passed `codec.DefaultBounds()`, so a 5 MiB argument was rejected before the
handler. The PLAN's step 1 had classed those two calls as library-owned
("registration schemas"). V45 says server tool arguments follow the frame, and
V44 says an over-frame value is schema-validated in process and then fails at
send. The embedded schema document stays on `codec.DefaultBounds()` at its own
call (`protocol/codecs.go` `validateBinding`).

Ruling, the owner, 2026-12-18, verbatim: "option 1 for both". Option 1 for this
deviation, as put: reclassify those two calls as message-path and switch them
to `validation.MessageBounds()`. Registration schema documents stay at 4 MiB.

Resolution. `schema.normalize` takes the message bound. `TestLargeArgumentsFollowFrame`
pins delivery of a 5 MiB argument at a 16 MiB frame. `TestMessageBoundSites`
expects `validation.MessageBounds()` at those two calls.

The same ruling's second option 1 covers the unfinished V54 pins, not a change
to the error-kind rule. Elicitation is pinned by `TestElicitOverFrame`: a raw
legacy peer (`2025-11-25`, elicitation declared) on a stream, because a
`ProtocolVersions` list that drops `2026-07-28` is rejected. Subscription-end
is pinned by `TestSubscriptionEndOverFrame`: an active listen whose oversized
cancellation is refused as `ErrResourceLimit`. HTTP JSON pins the
client-originated kinds (arguments, prompt arguments, client progress).
Server progress stays on stream: a modern HTTP session has no server-to-client
stream, so a notification there is `stream not connected`, not an over-frame
refusal. V54's kind, code and message are unchanged.

### Amendment: Phase 3 deviation D3, 2026-12-18

This amendment records the owner's rulings on a deviation found at the start of
the PLAN's Phase 3 pass 2. The record's status stays `accepted`; no row's
outcome changes.

Finding. Phase 3's code (`ee7a367`) was committed and pushed with five earlier
commits at 13:05:38 on 2026-12-18, before Phase 3 exited and without the gate of
V30 and V39. CI `verify` on `ee7a367` went red: `TestMessageBoundSites` failed on
Windows (backslash path keys), and `TestDefaultFrameErrorKinds` failed under
`-race` on linux and darwin (one 20-second wall-clock deadline shared by seven
multi-MiB calls). V35's check also names four files no Scope line named:
`CLAUDE.md` and three test files.

Rulings, the owner, 2026-12-18, verbatim: "Fix, commit, hold push to P6
(Recommended)"; "consumerDeadline(t) per call (Recommended)"; "Add 3 test
files; CLAUDE.md apart (Recommended)"; "Commit per phase; push at P6
(Recommended)". The PLAN's deviation entry D3 quotes each with its text.

Resolution, recorded in this record: V35 is annotated. `CLAUDE.md`, changed by
`573ac17` (the branch-gates wording), is a separate owner commit outside the
scope check. The PLAN's Scope gains `mcp/message_bound_live_test.go`,
`mcp/subscriptions_test.go` and `cmd/mcpgen/candidate_runtime_test.go`. V39
stands as written: the next push of `main` is the Phase 6 push of the certified
commit.

### Amendment: Phase 3 deviation D6, 2026-12-18

This amendment records the owner's ruling on a deviation found in the PLAN's
Phase 3 pass 3. The record's status stays `accepted`. V36's outcome changes
for the repeat count of the large-payload tests; every other row stands.

Finding. With V46's matrix completed (26 cases, D4), `make race` on the Windows
laptop in native Windows stopped the `./mcp` race binary at its 1,140 s bound
(`scripts/gate_common.py:29`, `RACE_TIMEOUTS["runtime"] = 1200` less the 60 s
grace): `TestLargeResultsFollowFrame` took 806.27 s run case after case, and
the package summed 1,101 s. At that rate one race iteration of V36's Phase 3
tests is about 1,050 s, so fifty iterations would take about 14 hours a host.

Ruling, the owner, 2026-12-18, verbatim: "Parallel subtests + amend repeat
count (Recommended)": "Run TestLargeResultsFollowFrame's subtests in parallel
with a cap (test-only; every case kept), re-measure `make race` on Windows, and
amend V36 so the large-payload tests repeat fewer than 50 times under race.
Cost: a test edit, a MADR amendment, a Windows run and the repeat race, in a
fourth Phase 3 pass."

Resolution, recorded in this record:

* `TestLargeResultsFollowFrame` runs its cases in parallel, at most four at
  once, the CPU count of the slowest host the gate's race bound is measured
  on (the 4-CPU Linux role, `scripts/gate_common.py:19-21`). Every case and
  assertion of V46 is kept. The race detector's report on the parallel cases
  (no `DATA RACE`) is part of the Windows run and the repeat race.
* V36's repeat count (row V36, amended). The large-payload tests are the
  Phase 3 tests that carry a payload of 4 MiB or more over a live transport;
  the row lists them. The rule: each host's repeat race runs as two
  `run-heavy` jobs, one per set, each inside `run-heavy`'s standing 7,200 s
  job timeout less a quarter for the load other sessions put on this macOS
  machine, so 5,400 s. The large set repeats N = min(50, floor(5,400 / t))
  times, where t is the wall time of one `go test -race -count=1` of the set
  with `GOMAXPROCS=2`, build included, on the slower of this macOS machine and
  the Linux machine, measured in Phase 3 pass 4 after the parallel change.
  Measured 2026-12-18: 839.8 s on the Linux machine (4 CPUs), 524.2 s on this
  macOS machine; the slower gives N = floor(5,400 / 839.8) = 6. The set that
  keeps fifty measured 3.8 s an iteration on both hosts, so its fifty
  iterations take about 190 s. A change that makes an iteration slower than
  900 s on either host (N would fall to 5) is re-measured and this count
  amended.
* The set that keeps fifty: `TestMessageBoundSites`,
  `TestInboundOversizeClassified` and `TestNativeStreamOwnership` (none sends
  more than 1 MiB), with every earlier phase's V36 test.

### Amendment: Phase 3 deviation D7, 2026-12-18

This amendment records the owner's ruling on a deviation found in the PLAN's
Phase 3 pass 4. The record's status stays `accepted`. V54's outcome is
unchanged; its Test cell changes.

Finding. `TestSubscriptionEndOverFrame`, V54's subscription-end pin (added
under D2), sent a 5 MiB reason through a stub emitter that refused every body.
`EndSubscription` bounds the whole call, the clone and encoding included, by
`shutdownLimit = 5 * time.Second` (`mcp/subscriptions.go:19`, `:299`). Under
`-race` the encoding passed five seconds on the Linux machine (5 of 5 runs)
and the Windows laptop, so the call returned `ErrCancelled`: a wall-clock bound
decided the test by host speed.

Ruling, the owner, 2026-12-18, verbatim: "Test at a small frame
(Recommended)": "Test subscription-end at a small frame with a real transport
limit instead of a stub that refuses everything; encoding takes milliseconds.
Amends V54's Test cell. Cost: a test edit and the remaining runs, in a fifth
pass."

Resolution, recorded in this record: V54's Test cell gains a dated
annotation; nothing in it is struck. Subscription-end is pinned at a small frame
through a real stream transport, not at the default frame: V54's rule is
"every over-frame outbound message ... at every frame", so the small frame
pins the same rule. `shutdownLimit` and its meaning are unchanged.

### Amendment: Phase 3 deviation D8, 2026-12-18

This amendment records the owner's ruling on a deviation found in the PLAN's
Phase 3 pass 5. The record's status stays `accepted`. V54's outcome is
unchanged; the code that delivers it on the notification emit path changes,
and V54's cells, V36's sets and the FA21 grounding fact are annotated.

Finding. D7's rewritten `TestSubscriptionEndOverFrame` failed against the code
at `ee7a367` on every run: over a real stream transport, an over-frame
subscription-end returned `ErrTransport`, not `ErrResourceLimit`.
`frameWriter.emit` (`internal/transporthandle/stream.go:283-306`) ran the
strict check (`limits.message`, so `codec.ValidateRaw` at the frame) before
the write, and refused the notification there as `ErrWire`; with that check
out of the way, the write's own refusal (`oversizeLimitError()`) was wrapped
by `commitEmission` (`internal/transporthandle/emission.go:78-80`) as
outcome-unknown and ended the session. `responseGuard.emit`
(`internal/transporthandle/http_server.go:469-498`) had the same shape. The
stub that D2's test used had returned `ErrLimit` itself, so neither layer was
reached before D7.

Ruling, the owner, 2026-12-18, verbatim: "Fix stream and HTTP emit
(Recommended)": "Refuse an over-frame notification before the check and write
as a known-outcome ErrLimit, measured as write measures (marker allowance
included), on both carriers; add an HTTP test leg and a plant. Cost: two
production files added to Scope, a V54 amendment, and a sixth pass with every
run."

Resolution, recorded in this record:

* Both emit paths refuse a notification over the carrier's limit before the
  strict check and before the write, with `oversizeLimitError()`: a
  `transport.ErrLimit` whose outcome is known, so nothing is recorded as the
  connection's failure and the session survives. `EndSubscription` already
  maps it to `ErrResourceLimit` (`mcp/subscriptions.go:352-353`).
* The measure is the one each carrier's write applies. On stream, a message
  longer than the frame plus the FA25 marker allowance is over, and otherwise
  the frame left once the marker is stripped is compared with the frame
  (`write`). On HTTP, an event's data is held to the frame (the event's
  check) and the whole event, `event: message`, the data line and the blank
  line, to the event limit (`write`); the HTTP server writer adds no marker, so
  no allowance applies there. A response is left to the existing path (the
  write replaces it with the `-32603` reply); `EndSubscription` is the emit
  paths' one caller and sends notifications only.
* Every other path keeps its behaviour: a body over V50's value cap still
  fails in `limits.raw` as `ErrLimit`; a body the strict check refuses for
  another reason still returns `ErrWire`; the readiness check, the gate, the
  response scope and the write are unchanged.
* V54's Test cell gains the HTTP leg and plants P48 and P49; V36 moves
  `TestSubscriptionEndOverFrame` to the set that keeps fifty, since it now
  carries at most 16 KiB; the FA21 grounding fact is annotated.
* The PLAN's Scope gains `internal/transporthandle/stream.go` and
  `internal/transporthandle/http_server.go` for the two emit paths under D8,
  beyond V54's "error mapping, and only it"; its plant table gains P48 and
  P49.

### Amendment: 0025 folds into `v0.2.0`, 2026-12-15

Status: ~~awaiting the owner's re-acceptance~~ re-accepted by the owner on
2026-12-15, verbatim: "Accept all, commit (Recommended)", given subject to a
final delta check after the record pass that wrote this amendment. The
record's status stays `accepted`.

Ruling. On
[0025-MADR-add-a-pre-observation-request-hook.md](0025-MADR-add-a-pre-observation-request-hook.md)
row H26, the owner, 2026-12-15, verbatim: "Fold into v0.2.0 (Recommended)".
0025 adds `(*Server).RedactMeta` and `RedactedMeta` (its H02, ruled the same
day, verbatim: "Declarative RedactMeta (Recommended)"), and ships in `v0.2.0`
with this record.

Resolution, recorded in this record:

* The release's API list is four names: `mcp.ResourceError`,
  `transport.StdioWithLimits`, `(*Server).RedactMeta` and `RedactedMeta`. V01,
  V24 and the Decision Drivers' exported-name sentence are annotated (struck
  through where the expected set changes, not deleted).
* V31: the CHANGELOG's `[0.2.0]` Added section names 0025's two, added by
  0025's Phase 3 after this PLAN's Phase 4 writes the entry.
* V35: the scope check covers the union of both PLANs' Scope lists (0025
  H31).
* V29: the tag waits for 0025's build.
* Row V57 is added as decided: the landing order (0025's Phases 1 to 3 after
  this PLAN's Phase 4; 0025's Phases 4 to 7 run as this PLAN's Phases 5 to 8),
  the shared files and their order (`mcp/api_external_test.go`,
  `tools/test-inventory.json`, `CHANGELOG.md`), and the fallback: if 0025's
  build stops, this record tags alone with its two names and 0025 moves to
  `v0.3.0` (0025 H34).
* The PLAN: its Scope, Phase 0 step 5, Phase 5 step 2 (four names), Phase 8
  (0025's build check), the row-to-check map (V57), plant P47, the Rollback
  and the Completion Criteria.

No other row changes. 0025's rows are decided and tested under 0025.

### Amendment: one certification for the `main` push and the tag, 2026-12-19

The owner answered "do this, yes" to: "Should I amend 0024 and 0025 so one
three-host preflight certifies both the main push and the v0.2.0 tag (dropping
P7's re-run), and let 0024 P4 and 0025 P0 run side by side?"

Evidence, read-only, in a scratch clone of `5fe2224` with a fabricated receipt
and evidence (the fixtures of `scripts/test_cicd_receipt.py`), on this macOS
machine:

* The receipt is keyed to the commit (`receipts/<commit>.json`,
  `scripts/cicd_receipt.py:139-140`), not to the ref. `verify_push` resolves a
  tag line with `<sha>^{commit}` (`:339`). One run fed the `main` line and the
  annotated-tag line printed `accept` for both and exited 0.
* The evidence is single use (`:372`, `:276`). `main` verified alone and then
  the tag line in a second run exited 1: "vulnerability evidence already
  consumed by an earlier push". A tag line with fresh evidence and the same
  receipt exited 0. At 3,710 s both receipt and evidence were refused as
  expired. So the two lines must share one run (row V40), which means the tag
  exists before `verify-receipt` runs.
* `.github/workflows/verify.yml` triggers on `pull_request` and `push` to
  `main`; a tag push starts no workflow, and no release job exists. The global
  pre-push hook is the disclosure guard only, so it checks both pushes for
  identifiers and enforces no hour.

Rows changed: V39 and V40 (V40's old steps struck), V41's check cell (the date
check moves to Phase 6 step 3). Rows added: V58 (~~open~~ *ruled 2026-12-19, "Tag waits for green verify
(Recommended)"*: whether the tag push waits for `verify` on C), V59 (main first), V60 (main rejected or C changes),
V61 (the hour lapses between the pushes), V62 (0025's Phase 0 beside this
PLAN's Phase 4). V29 and V30 stand as written: V29's "after V40's gate" now
reads as the single certification, and V30's "the sequences before each push
are V39 and V40" still names the right rows. Plants P16, P19, P20 and P21 stand;
P16 stays at the tag check, P21 moves to Phase 6 step 3; P53 and P54 are added *(P53 and P54 were added
by D10; the PLAN's Completion Criteria carry them, and V58's ruling added P55,
2026-12-19)*.
Mirror: 0025 H29, H26 and the new H35, H36.

What the single certification does not cover, and where it lands:

* The tag pushed before `main`, or `main` rejected: V59, V60.
* CI red on C after the tag exists: V58 (~~open~~ *ruled, below*). If the tag was only local, V60.
  *Amended 2026-12-19:* V58 is ruled ("Tag waits for green verify
  (Recommended)"): the tag is pushed only after a green run of C, so a red run
  meets only a local tag (V60, V41). A run neither green nor red is V63
  (*ruled 2026-12-19:* one `gh run rerun --failed` when the failure is outside
  the test steps; a test-step failure is red).
* The hour lapsing between the pushes: V61.
* C changed by a fix commit after the tag was created locally: V60 (delete the
  unpushed tag, recut).
* The tag created before `verify-receipt` runs, for an unpushed commit: harmless
  locally; the date check (V41) and `HEAD` equal to C come first.
