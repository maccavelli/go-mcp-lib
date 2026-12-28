---
status: accepted
date: 2026-12-27
decision-makers: repository owner (rulings of 2026-12-27, quoted under "Owner rulings")
consulted: "this repository at e521376 (main), read only, and a scratch clone of it bumped to go-sdk v1.9.1 (build, vet, every package's tests, the generator check and an SDK-audit probe); the go-sdk v1.9.0 and v1.9.1 release notes; the go-sdk v1.8.0 and v1.9.1 module sources; the 0002 MADR's dependency policy; the 0020 and 0027 pin-move pairs; record 0029 (record pass 4: R49 to R54); the fleet registry's go.mod files"
informed: "the 0029 stream (its Phase 3 is stopped, uncommitted, in the live tree); the adopters mcp-server-duckduckgo and the mcp-server-magictools fleet module"
---

# Move the go-sdk pin to v1.9.1

## Context and Problem Statement

go-mcp-lib wraps `github.com/modelcontextprotocol/go-sdk` at the exact pin `v1.8.0` (`go.mod:7`). The pin was set by
[0002-MADR-build-schema-driven-mcp-framework.md](0002-MADR-build-schema-driven-mcp-framework.md) ("Dependency and
release policy", lines 242-268: an exact module version; "latest" is checked at a release decision), and its
2026-11-29 amendment (lines 2324-2334) kept it: "The root pin stays go-sdk v1.8.0 stable for v0.x."

No record governs go-sdk version updates as a process. Pin moves in this repository are each their own pair, with a
pointer note in 0002: the Go toolchain
([0020-MADR-move-go-toolchain-pin-to-1-27-5.md](0020-MADR-move-go-toolchain-pin-to-1-27-5.md)) and the conformance npm
([0027-MADR-move-the-npm-pin-to-12-2-3.md](0027-MADR-move-the-npm-pin-to-12-2-3.md)). This pair follows that precedent;
0002 gets a dated amendment pointing here.

On 2026-12-27, record 0029's Phase 3 stopped because go-sdk v1.8.0 exposes no request ID to an operation. Asked how to
proceed, the owner ruled, verbatim: "options 1 and 2 both. for the go-sdk bump, amend the appropriate madr/plan related
to version updates, determine the immediate blast radius, and let's get that in place absolutely as fast as possible.
put all focus on getting us on go-sdk 1.9.1 now." Option 1 (a transport-side reply ledger) is 0029's record pass 4
(rows R49 to R54). Option 2, the bump, is this record.

go-sdk `v1.9.0` shipped 2026-11-30 (equivalent to `v1.9.0-pre.1`); `v1.9.1` shipped 2026-12-07 and fixes a `v1.9.0`
regression where integer tool arguments written as `3.0` or `1e2` failed to unmarshal. `v1.9.0` adds no protocol
revision (`2026-07-28` stays the newest), adds eight `MCPGODEBUG` flags (seven revert a new default, one is opt-in; all
removed in `v1.11.0`), and removes seven flags scheduled since `v1.7.0`.

### Facts grounded at `e521376` and in the scratch probe (2026-12-27)

The probe is a scratch clone of `e521376` with `go get github.com/modelcontextprotocol/go-sdk@v1.9.1` and
`go mod tidy`. Exit statuses were captured before any filter. "Pure bump" means no other edit.

| Item | Observed | Evidence |
| :--- | :--- | :--- |
| Module graph | `go get` upgraded only go-sdk (`v1.8.0 => v1.9.1`); `go mod tidy` changed `go.mod` by one line and `go.sum` by two; no transitive requirement moved. `cmd/mcpgen/go.mod` requires nothing | the probe's `get.log`; `git diff --stat` (go.mod 1 line, go.sum 2 lines) |
| Build and vet | `go build ./...` exit 0; `go vet ./...` exit 0 (pure bump) | the probe |
| Tests, pure bump | 13 packages. Pass: `codec`, `internal/transporthandle`, `internal/validation`, `protocol`, `transport`. Fail: `mcp` (31 tests), `mcp/internal/sdkbridge` (2 tests) | the probe's per-package runs |
| Root cause A: `resultType` labelling moved | go-sdk v1.8.0 labelled a `tools/call`, `prompts/get` or `resources/read` result inside the SDK's own handler, below receiving middleware (`mcp/mrtr.go:53-61` at v1.8.0). v1.9.1 labels every result after receiving middleware returns (`mcp/server.go:2329-2338`, `annotateResultType`, `mcp/protocol.go:43-58`). go-mcp-lib's final result check decodes the SDK result into the owned type, whose schema requires `resultType`; `projectSDKCompleteResult` (`mcp/middleware_bridge.go:236-269`) labels the complete-only result types but not these three, whose field is unexported in go-sdk. Every modern call of the three methods fails `final result rejected` (`mcp/dispatch.go:168-169`) or `operation rejected` (`:197`) with "missing property 'resultType'" | 30 of the 31 `mcp` failures; the probe's diagnostic run |
| Root cause A, prototype | A scratch-only change in `middlewareResultFor` (`mcp/middleware_bridge.go:209-212`) that labels the three result types `complete`, or `input_required` when `NeedsInput()`, on a JSON copy (as `legacyResult` already does for legacy sessions, `mcp/client.go:526-541`) turned all 30 green; the whole `mcp` package then failed only root cause B. With it, `internal/conformance/{client,fixture,server}`, `internal/contracttest`, `internal/contracttest/consumers` and `internal/contracttest/protocoltest` pass | the probe's `test-mcp-proto.log` and package runs |
| Root cause B: Connect no longer waits for the list-changed listen | v1.8.0 failed `Client.Connect` when the `subscriptions/listen` it opened failed (`mcp/client.go:358` at v1.8.0, "opening subscriptions/listen"). v1.9.1 runs that listen on its own goroutine and ignores its error (`mcp/client.go:1434-1450`). `TestConnectFailureClosesTransport` (`mcp/connect_close_test.go:65-114`, memory and command legs) fails "connect succeeded although subscriptions/listen failed". The comment at `mcp/client.go:235-237` names the v1.8.0 behaviour | the probe |
| Tripwire 1 | `TestRepairA16SDKDifferentials/document-sdk-dynamic-number-boundary` (`mcp/internal/sdkbridge/repair_test.go:138-158`) asserts go-sdk rounds structured-content numbers to `float64`; v1.9.1 decodes `json.Number` (#1239, flag `structuredcontentfloat64`): "FAIL pinned SDK dynamic-number behavior changed; reassess boundary". The test exists to fire on this change | the probe |
| Tripwire 2 | `TestInputRequestParamsBoundary` (`mcp/internal/sdkbridge/fulfillment_test.go:13-31`) asserts go-sdk rejects a `roots/list` input request with absent params; v1.9.1 accepts it (#1517): "FAIL pinned SDK absent-params premise changed" | the probe |
| The generator refuses the bump | `go run . check` in `cmd/mcpgen` exits 1: "profile: go.mod: unreviewed-input: input differs from its reviewed identity". `go.mod`, `go.sum`, `tools/versions.json`, `schema/sdk-map.json` and `schema/semantics.json` are byte-pinned in `schema/generation-profile.json` (lines 3-36), whose hash `cmd/mcpgen/internal/profile/pins.go` holds | the probe's `gencheck.log` |
| SDK pin literals in the generator | `"v1.8.0"` is hard-coded at `cmd/mcpgen/internal/sdkmap/sdkmap.go:83`, `cmd/mcpgen/internal/sdkmap/audit.go:130`, `cmd/mcpgen/generate.go:67`, and as the `blob/v1.8.0/mcp/protocol.go` URL at `cmd/mcpgen/internal/profile/profile.go:306`; tests at `sdkmap/sdkmap_test.go:41,67,74,95`, `sdkmap/repair_test.go:110`, `emit/emit_test.go:38`, `emit/artifacts_test.go:40`, `testenv/sdk_test.go:105` | `rg -F v1.8.0` |
| SDK pin in data | `tools/versions.json:14`; `schema/sdk-map.json:477` (`sdk-module-sum`), `:476` (`sdk-context-sha256`), `:479` (`version-pinned`); `schema/semantics.json` (21 `sdk-reference` URLs, lines 63-506); `protocol/coverage.json` (21 URLs, lines 6825-7265); `protocol/api.json` (`sdk-version`, `sdk-module-sum`, `sdk-context`, per-alias type surfaces); `mcp/doc.go:13` (`Pins()`), pinned by `TestPins` (`mcp/doc_test.go:8-12`); `scripts/capture_r2_mapping.py:37,43` (a historical capture, run only by `scripts/qualify_r2_inputs.py:28` with a mapping report) | `rg -F v1.8.0` outside `docs/` |
| The SDK audit at v1.9.1 | With the four literals moved to `v1.9.1` in the scratch clone, the generator's own audit (`sdkmap.BuildInModule`) passes on all three targets. Against the same audit at v1.8.0: dispositions of all 155 schema definitions unchanged; every `sdk-symbol` in `schema/semantics.json` still exported; one export added (`StreamableHTTPRequestSummary`, not a schema definition); two aliased types change surface: `Annotations` gains `HasPriority`, `SetPriority(float64)`, `MarshalJSON` and `UnmarshalJSON` and an unexported `hasPriority` field (#1320), and `ResourceContents` gains a pointer `MarshalJSON` (#1149). New `sdk-module-sum` `h1:rNIV7/c0NLIZpknHmxmdQsl8APoJOUpH/L+vf0NChvI=`; new SDK context `708564be7c02029d858da04baf03cb2cea4df61a0456aa31d52b721ae64580f7` | the probe's `audit-180.json`, `audit-191.json` and `audit-diff.txt` |
| The refresher refuses the bump | `scripts/refresh_generation_pins.py` (0020 S24, widened by 0027 N5) accepts only the Go pins and `conformance.npm`; `plan()` raises "go.mod changes more than the Go pins and the tidy moves" (`:100-101`) and "go.sum differs from the base" (`:103-104`), and `publish()` accepts only a `sdk-context-sha256` change in `api.json` (`scripts/review_r5_generation.py:80-87`) | the file |
| `MCPGODEBUG` use | none: no file outside `docs/`, hidden files and `.github/` included, names `MCPGODEBUG` or `GODEBUG` | `rg --hidden` |
| Error codes | go-mcp-lib already answers a handler failure with `-32603` itself (`mcp/dispatch.go:107`, `mcp/capabilities.go:153`, `:165`, `internal/transporthandle/rawresult.go:227`, `:248`); tests pin it (`mcp/consumer_api_test.go:334`, `mcp/diagnostics_sink_test.go:57`, `mcp/conformance_fix_test.go:474-501`) | the files |
| Prompt arguments | go-mcp-lib checks required prompt arguments in its receiving middleware (`mcp/dispatch.go:288-292`) and in the handler wrapper (`mcp/resources.go:81-84`, `:237-244`), both before go-sdk's own v1.9 check would run | the files |
| Redirects | go-mcp-lib always sets the HTTP client's `CheckRedirect` (`internal/transporthandle/http_client.go:54-66`): it refuses any change of scheme or host, chains an application's own `CheckRedirect`, and otherwise follows up to 10 redirects, method changes included. go-sdk applies its new same-origin, same-method default only when `CheckRedirect` is nil (`mcp/streamable.go:2163-2167` at v1.9.1), so go-sdk's default never applies to go-mcp-lib's client | the files |
| Frame and event caps | go-mcp-lib sets `IOTransport.MaxLineLength` to its frame limit plus 2 on every stream carrier (`internal/transporthandle/io.go:55`, `stdio.go:38`, `command.go:76`, which uses `IOTransport`, not `sdk.CommandTransport`) and `StreamableClientTransport.MaxEventSize` explicitly (`http_client.go:73`) | the files |
| Client caches | go-mcp-lib disables go-sdk's response cache (`mcp/client.go:162`, `withoutResponseCache`); `TestForeignResponseCacheDisabled` passes on v1.9.1 | the file; the probe |
| Request IDs | v1.9.1 adds `GetID() jsonrpc.ID` to the `Request` interface (`mcp/shared.go:709`, `:766-767`; #1464). Nothing in go-mcp-lib implements `sdk.Request`, so the interface change compiles | the module source; the probe build |
| Request-ID decoding | v1.9.1 decodes a numeric JSON-RPC ID with `json.Number` and keeps an integer above 2^53 exact (`internal/jsonrpc2/messages.go:22-46`, `:199-201`; #1401); v1.8.0 rounded it through `float64` | the module sources |
| 0029's open work against v1.9.1 | the live tree's uncommitted 0029 Phase 3 code (14 modified and 5 untracked files under `internal/` and `mcp/`), applied to a second scratch clone and bumped, passes `go vet ./...` (exit 0), which compiles every test | the probe's `p3-vet.log` |
| Fixture peers | `internal/contracttest/legacypeer/go.mod.txt:5` and `internal/contracttest/consumers/legacypeer/go.mod.txt:5` pin go-sdk `v1.6.1` on purpose: they emulate older peers | the files |
| Fleet | `mcp-server-duckduckgo`: go-mcp-lib `v0.2.1`, go-sdk `v1.8.0` indirect, no direct go-sdk import. `mcp-server-magictools/fleet`: go-mcp-lib `v0.2.0`, go-sdk `v1.8.0` indirect. `mcp-server-magictools` root module: go-sdk `v1.6.1` direct with mcplib `v1.4.1`, about 85 importing files (its own pending migration, no go-mcp-lib require). `gobble-cli`: go-sdk `v1.8.0` direct in `mcpclient/` (12 files), no go-mcp-lib. The other five registered repositories require neither | the fleet's `go.mod` files and imports |
| Cancelled calls get no reply (record pass 2) | On a session at `2026-07-28` or later, go-sdk v1.9.1 drops the response to an incoming call the peer cancelled with `notifications/cancelled`: the canceller calls `CancelFromPeer` (`mcp/transport.go:281`), which tells a writer that implements `jsonrpc2.ResponseDropper` under the connection lock (`internal/jsonrpc2/conn.go:478-493`); `ioConn.DropResponse` records the ID only at `2026-07-28`+ (`mcp/transport.go:724-734`) and `Write` discards that response (`:902-904`). Legacy sessions keep answering. No flag reverts it. HTTP is unaffected. go-mcp-lib's stream server returns go-sdk's connection unwrapped ("Preserve SDK-private session/cancellation hooks", `internal/transporthandle/io.go:18-28`), so the drop reaches go-mcp-lib's stdio and IO servers | the v1.9.1 module source; the file at `e521376` |
| A ready reply beats an ended context (record pass 2, #1370) | v1.9.1 `call` returns a reply that arrived and decoded even if the caller's context ended meanwhile (`mcp/transport.go:307-315`, `case err == nil` first); v1.8.0 checked `ctx.Err()` first and returned the context error (`mcp/transport.go:297-301` at v1.8.0). go-mcp-lib passes the success through (`mcp/fulfillment.go:107-119`, `rounds`; no context check after a successful round) | the two module sources; the file at `e521376` |
| The race behind it | `AsyncCall.Await` is `select { case <-ctx.Done(): …; case <-ac.ready: }` (`internal/jsonrpc2/conn.go:434-447`). When both channels are ready as the select starts, Go chooses uniformly at random (language specification, "Select statements"). Between `Await` returning and the `switch` in `call` there is no user code: the decode is go-sdk's `json.Unmarshal` into its own result type. On the `CallTool` path go-sdk and go-mcp-lib wrap the caller's context only with `context.WithValue` (`mcp/client.go:1253` at v1.9.1; `mcp/operations.go:184`), which delegates `Done` and `Err` to the caller's context | the v1.9.1 module source; the files at `e521376` |
| Background listen and sending middleware (record pass 2) | go-sdk v1.9.1 runs every background `subscriptions/listen` (Connect's list-changed listen, `mcp/client.go:351-358`; each 2026-07-28 `Subscribe`, `:1417-1430`) through `handleSend`, so through the client's sending middleware (`mcp/shared.go:186-195`; `subscriptionsListen`, `mcp/client.go:1520-1524`). `ClientSession.Close` cancels the listen context before closing the connection (`mcp/client.go:591-595`), so a listen that ends with its context still live was not ended by a local `Close` or `Unsubscribe` | the v1.9.1 module source |

## Decision Drivers

* The owner ruled the target and the urgency: go-sdk `v1.9.1`, "absolutely as fast as possible".
* go-mcp-lib keeps go-sdk permanently (fleet ruling 2026-12-13); adopters reach go-sdk only through go-mcp-lib.
* Forward-looking defaults, no backward-compatibility engineering (fleet ruling 2026-11-12): adopt go-sdk's new
  defaults unless the probe shows real breakage.
* The generator identity chain stays consistent: a byte change to a pinned input is refreshed through a reviewed
  route, never edited by hand blind.
* 0029's Phase 3 is uncommitted in the live tree; the bump must not touch its files or reorder its records without a
  ruling.
* Each row has a test and a plant; the release is certified once, before the push.

## Considered Options

* Move the pin to `v1.9.1` with every new default adopted, fixing the two breakages the probe found
* Move the pin to `v1.9.1` and set `MCPGODEBUG` reverts to keep v1.8.0 behaviour
* Keep `v1.8.0` until 0029 ships, then move

## Decision Outcome

Chosen option: "Move the pin to `v1.9.1` with every new default adopted, fixing the two breakages the probe found",
because it is the owner's ruling, the probe shows only two root causes and two intended tripwires, and neither root
cause is one an `MCPGODEBUG` flag reverts: the `resultType` move and the asynchronous listen have no flag. Reverts would
also be a library setting a process-wide variable for its consumers, and every flag disappears in `v1.11.0`. Waiting
for 0029 contradicts "now".

~~Four rows are open (U5, U21, U13, U31), so this record is `proposed`.~~ Superseded 2026-12-27 (record pass 2): the
owner ruled U5, U13, U21 and U31, and the review's three cases (U35, U36, and U9 with U10). No row is open, so this
record is `accepted`. The bump ships first as `v0.3.0`, with one new exported callback (U21).

### Owner rulings (2026-12-27)

Recorded verbatim; each is a decided row below.

* U31: "Bump alone as v0.2.2 (Recommended)", then, once U21 added exported API: "Bump alone as v0.3.0 (Recommended)".
* U21: "Accept + add a callback now".
* U13: "Keep go-mcp-lib's policy (Recommended)".
* U5: "Add an SDK-pin mode (Recommended)".
* U35 (review case 1, cancelled calls on stream sessions): "Adopt, test + CHANGELOG (Recommended)".
* U36 (review case 2, a reply returned on an ended context): "Write a test anyway".
* U9 and U10 (review case 3, flag plants go-mcp-lib's own checks hide): "Pin go-mcp-lib's own layer (Recommended)".
* U31, release scope (2026-12-27, after the fast-track order "fast track go-sdk 1.9.1"): "include completing P 3-5,
  then ship it v0.3.0".

Rulings note (2026-12-27): U31's first answer (`v0.2.2`) is superseded by its second, because U21's callback is a new
exported declaration and semver makes that a minor release. The renumbering this causes in records 0029 (`v0.3.1`,
`v0.3.2`), 0030 and 0031 (`v0.4.0`) is recorded in those records, not here: 0029 by its own record pass, 0030 and 0031
by a records-only label amendment the coordinator schedules before this record's tag (PLAN Prerequisites). U36's
ruling asks for a test with no wall clock; record pass 2 found a deterministic construction (U36, with the proof under
"The race behind it"), so U36 is decided rather than open.

### State table

Each row is decided (outcome and the check that pins it), out of scope (reason), or open. A plant is applied on a
scratch copy or a scratch clone, never in the tree. For a flag row, "flag plant" means: run the row's test with
`MCPGODEBUG=<flag>=1` in a scratch run; the test must fail, which shows it pins the new default.

| ID | Condition | Outcome | Check | Plant |
| :--- | :--- | :--- | :--- | :--- |
| U1 | The go-sdk pin | **decided (owner ruling 2026-12-27, verbatim above)**: `go.mod:7` requires `github.com/modelcontextprotocol/go-sdk v1.9.1`; `go.sum` carries its two lines; no other requirement moves | `go list -m github.com/modelcontextprotocol/go-sdk` prints `v1.9.1`; `go mod tidy` leaves `go.mod` and `go.sum` unchanged; `git diff --stat <base> -- go.mod go.sum` is 1 and 2 lines | a scratch clone at `v1.9.0`: `TestPins` and `mcpgen check` fail |
| U2 | `mcp.Pins()` | decided: `mcp/doc.go:13` and `mcp/doc_test.go:12` read `v1.9.1` | `TestPins` | `doc.go` left at `v1.8.0`: `TestPins` fails naming go-sdk |
| U3 | The generator's SDK pin literals | decided (writer's default; route amended 2026-12-27 by U5): the four literals (Facts) move to `v1.9.1`, and the eight test literals with them, rewritten by U5's SDK-pin mode, not by hand. Reading the pin from `tools/versions.json` instead is follow-up F1, not this release | `go test ./...` in `cmd/mcpgen`; `mcpgen check` | one literal left at `v1.8.0`: the audit fails "sdkmap: missing, replaced or mismatched SDK pin" or "unsupported or missing mapping identity" |
| U4 | The generator identity chain | decided: refreshed in the bump commit through U5's route. Changed: `go.mod`, `go.sum`, `tools/versions.json` (go-sdk `version` only), `schema/sdk-map.json` (`version-pinned`, `sdk-module-sum`, `sdk-context-sha256`), `schema/semantics.json` (the 21 URLs), `schema/generation-profile.json` (the five entries' `bytes` and `sha256`), `cmd/mcpgen/internal/profile/pins.go` (`ProfileSHA256`), `protocol/api.json`, `protocol/coverage.json`, `protocol/generated-manifest.json`, `tools/r2-candidate-migration.json` and a new `tools/r2-candidate-migration-pre-0032.json`. `api.json` changes only in `sdk-version`, `sdk-module-sum`, `sdk-context` and the three targets' surfaces of `Annotations` and `ResourceContents` (Facts). Dispositions are unchanged, so no generated Go file under `protocol/` changes | `make generate-check` exits 0; `mcpgen check` status `ok`; a JSON diff of `api.json` against the base names only the fields above; `git diff --name-only <base> -- protocol/*.go` is empty | the chain left unrefreshed: `mcpgen check` exits 1 with "profile: go.mod: unreviewed-input" (seen in the probe) |
| U5 | The route that refreshes the identity chain for an SDK pin | **decided (owner ruling 2026-12-27: "Add an SDK-pin mode (Recommended)")**: `scripts/refresh_generation_pins.py` gains `--sdk <version>`. It accepts exactly: the go-sdk require line in `go.mod` (plus the tidy moves it already accepts); the go-sdk lines of `go.sum` (two removed, two added, nothing else); the go-sdk `version` in `tools/versions.json`. It rewrites every hard-coded SDK version site from one declared table, `SDK_PIN_SITES` (path and the exact count of old-version occurrences expected there): U3's four source and eight test literals, `mcp/doc.go:13`, `mcp/doc_test.go:12`, the 21 `sdk-reference` URLs in `schema/semantics.json`, the 21 URLs in `protocol/coverage.json`, `version-pinned` in `schema/sdk-map.json`. A site whose count differs is refused. It recomputes `sdk-module-sum` from `go.sum` and `sdk-context-sha256` with the existing `sdk_context()`; publishes through `mcpgen generate`; accepts an `api.json` change only in `sdk-version`, `sdk-module-sum`, `sdk-context` and the per-target surfaces of aliased types, and prints that diff; archives `tools/r2-candidate-migration-pre-0032.json`; refreshes the five profile entries and `ProfileSHA256`. Completeness: after the rewrite it scans `git ls-files` outside `docs/` for the old version and refuses on any hit outside an explicit allowlist (`CHANGELOG.md`, `scripts/capture_r2_mapping.py`, a historical capture), naming `path:line`. The Go-pin and npm modes are unchanged | `scripts/test_refresh_generation_pins.py` (unittest, CONTROL lines, a failure prints `FAIL <case>` and the run goes on): `sdk-move` (accepted; every site rewritten; profile hashes match the bytes), `sdk-other-require` (another require moved: refused), `sdk-disposition` (an `api.json` disposition change: refused), `sdk-missed-site` (an old-version literal left in a file outside the table: refused, naming it); the existing Go-pin and npm cases stay green | U5-A the other-require refusal removed: `sdk-other-require` prints `FAIL sdk-other-require accepted`; U5-B the disposition refusal removed: `FAIL sdk-disposition accepted`; U5-C (a missed site) the completeness scan removed: `FAIL sdk-missed-site accepted`; U5-D one entry dropped from `SDK_PIN_SITES`: `sdk-move` fails naming that path |
| U6 | `resultType` of `tools/call`, `prompts/get` and `resources/read` results in go-mcp-lib's own checks (root cause A) | decided: `middlewareResultFor` (`mcp/middleware_bridge.go:209-226`) labels these three result types on a JSON copy before the owned decode, on modern sessions, by go-sdk's own rule (`annotateResultType`, v1.9.1 `mcp/protocol.go:43-58`): `input_required` when `NeedsInput()`, else `complete`; a result that already carries `resultType` is left as it is; the legacy branch (`:213-225`) is unchanged; the wire result is go-sdk's, unchanged. The comments at `:171-174` and `:204-208` name v1.9.1. No `MCPGODEBUG` flag reverts this go-sdk change | the 30 `mcp` tests the probe saw fail go green; new `TestMiddlewareResultLabelsMultiRoundTrip`: each of the three types reads `complete`, a `NeedsInput()` result reads `input_required`, a result with `resultType` set keeps it, a legacy session is unchanged | the labelling removed: `TestRoundTripToolCall` fails "final result rejected" (seen in the probe) and the new test fails |
| U7 | `structuredcontentfloat64`: `CallToolResult.StructuredContent` decodes as `json.Number` | decided: adopt. go-mcp-lib carries structured content as raw JSON (`protocol/owned.go:178`, `mcp/tools.go:183`, `:344-345`), so its results are unchanged; only code that decodes into `sdk.CallToolResult` sees `json.Number`. Tripwire 1 is rewritten to pin v1.9.1: `json.Number("9007199254740993")`, exact | `TestRepairA16SDKDifferentials/document-sdk-dynamic-number-boundary` | flag plant: under `structuredcontentfloat64=1` the rewritten leg fails |
| U8 | `disablepromptargsvalidation`: go-sdk answers a missing required prompt argument with `-32602` before the handler | decided: adopt. go-mcp-lib's own check runs first (Facts), so the wire answer is go-mcp-lib's; go-sdk's check is unreached for go-mcp-lib prompts | new `TestPromptMissingRequiredArgument` (modern and legacy): the error code and message are go-mcp-lib's | go-mcp-lib's check removed from `dispatch.go:288-292` and `resources.go:81-84` in a scratch copy: the test fails on go-sdk's message |
| U9 | `allowmissingclientparams`: the client rejects `elicitation/create`, `notifications/elicitation/complete` and `notifications/resources/updated` with absent or `null` params | decided: adopt; restated 2026-12-27 (owner ruling "Pin go-mcp-lib's own layer (Recommended)"). go-mcp-lib's own check refuses a paramless notification too (`validateClientNotification`, `mcp/notifications.go:18-20`, in the client's receiving middleware), so the flag alone changes nothing a consumer sees: go-sdk's check is unobservable through go-mcp-lib. go-mcp-lib's server never sends these without params (owned types). The test pins go-mcp-lib's layer | new `TestClientRejectsParamlessResourceUpdated`: a raw peer sends `notifications/resources/updated` with no params, then a valid one for `test://barrier` as the barrier (client notifications are handled in order, synchronously: `mcp/client.go:1107-1111` at v1.9.1); the `ResourceUpdated` callback is called exactly once, with `test://barrier`, and the session then serves a call | go-mcp-lib's check removed from `notifications.go:18-20` in a scratch copy and the test run with `MCPGODEBUG=allowmissingclientparams=1`: the callback is called for the paramless notification first and the test fails |
| U10 | `nopreinitinvalidrequest`: a request before `initialize` on a legacy session gets `-32600`, not code `0` | decided: adopt; restated 2026-12-27 (same ruling). On a stream, go-mcp-lib's era guard refuses a request with no `2026-07-28` revision before any handshake (`internal/transporthandle/era.go:292-294`, "missing or unsupported request revision"), so the connection fails and go-sdk's answer is never sent. On legacy HTTP no session exists to guard, and go-sdk's answer reaches the wire | two legs in `mcp/ping_params_test.go`. Stream leg: a raw peer's `tools/call` with no `_meta` revision before `initialize` gets no reply and the server session ends with the era rejection. Legacy-HTTP leg: a POSTed `tools/call` with no session header and a legacy revision, before `initialize`, is answered `-32600`. Phase 0 confirms the HTTP request reaches go-sdk's pre-initialize check (`mcp/server.go:2280-2289` at v1.9.1) | stream leg: the revision check at `era.go:292-294` removed in a scratch copy: a reply arrives and the leg fails; HTTP leg: flag plant, under `nopreinitinvalidrequest=1` the code is not `-32600` and the leg fails |
| U11 | `nointernalerrorcode`: a handler error with no code goes out as `-32603` | decided: adopt. go-mcp-lib already writes `-32603` itself (Facts); the two layers agree | the existing `-32603` tests (Facts) | `wireError` mapping `ErrInternal` to code `0` in a scratch copy: `consumer_api_test.go:334` fails |
| U12 | `fatalnewprotocolerrors`: the streamable client survives an independent `2026-07-28` request that fails | decided: adopt. Session death stays go-mcp-lib's own classification (`transportFailure`, the handle's `Failure`) | new leg in `mcp/http_failure_test.go`: after a modern call answered with a JSON-RPC error, the next call succeeds | flag plant: the second call fails |
| U13 | Redirect policy: go-sdk's new same-origin, same-method default (and `followallredirects`) against go-mcp-lib's own `CheckRedirect` | **decided (owner ruling 2026-12-27: "Keep go-mcp-lib's policy (Recommended)")**: no change in this release. go-mcp-lib's `CheckRedirect` (`internal/transporthandle/http_client.go:54-66`) stays in force and go-sdk's default never applies (Facts, Redirects): cross-origin and scheme changes refused, same-origin method changes followed. Whether to align (refuse method-changing redirects; the `http` to `https` upgrade) is follow-up F4, its own record | the existing redirect tests in `internal/transporthandle` stay green on v1.9.1; `git diff <base> -- internal/transporthandle/http_client.go` is empty in the bump commit | — (no code change) |
| U14 | `demotesessionlifecyclelog` (opt-in) | decided: not set; go-mcp-lib reports through its own diagnostics sink | U15's check | — (nothing set) |
| U15 | Flags removed in v1.9.0 (`customresnotfounderrcode`, `hintomitempty`, `allowsessionsinstateless`, `nomethodnotfoundcodeinerror`, `noprotocolerrorbody`, `nowrapinvalidparams`, `disablecompleteparamsvalidation`) and `MCPGODEBUG` in general | decided: go-mcp-lib sets no `MCPGODEBUG` value anywhere, now or after the bump; a consumer may set one in its own process. `plaintextstatefulrejection` and `blockingcancelnotify` remain until `v1.10.0` and are not used either | `rg --hidden -n 'MCPGODEBUG\|GODEBUG'` outside `docs/` prints nothing | a scratch file setting `MCPGODEBUG`: the search prints it |
| U16 | The stdio frame cap now holds across read boundaries (#1510) | decided: no change; both layers cap at the same value (Facts) and agree | `TestLargeJSONResultFollowsFrame` and the 0024 large-frame tests, green on v1.9.1 with U6 | — (no code change) |
| U17 | `CommandTransport.MaxLineLength` | out of scope: go-mcp-lib's `transport.Command` uses `IOTransport` (`command.go:76`) | — | — |
| U18 | `StreamableClientTransport` `DefaultMaxEventSize` | out of scope: go-mcp-lib sets `MaxEventSize` (`http_client.go:73`) | — | — |
| U19 | Client list caches capped at 512, no retention for `ttlMs <= 0` | out of scope: the response cache is disabled (Facts) | `TestForeignResponseCacheDisabled` stays green | — |
| U20 | Tripwire 2: absent `roots/list` params accepted by go-sdk (#1517) | decided: the tripwire is rewritten to pin v1.9.1 (absent params accepted). The normalisation in `mcp/internal/sdkbridge/input.go:12-14` stays (harmless); removing it is follow-up F3 | `TestInputRequestParamsBoundary` | the assertion reverted: the test fails on v1.9.1 |
| U21 | `Client.Connect` no longer fails when its list-changed listen fails (root cause B) | **decided (owner ruling 2026-12-27: "Accept + add a callback now")**: go-sdk's non-failing `Connect` is adopted, and a new exported callback reports a failed background listen. Design, in the style of the existing event options (`Diagnostics func(context.Context, Diagnostic)`, `mcp/client.go:60`, an event struct passed by value; the past-tense, nil-means-off `ResourceUpdated`, `ToolsChanged`, `SubscriptionsAcknowledged`, `:31-45`): a field `ListenFailed func(context.Context, ListenFailure)` in `ClientOptions`, and `type ListenFailure struct { Err error; Resources []string }` in a new file `mcp/listen_failure.go`. `Err` is classified by the existing `requestFailure` (a JSON-RPC error reply stays reachable through `errors.As`); `Resources` holds the stream's resource URIs, empty for the list-changed listen `Connect` opens. Mechanism: when `ListenFailed` is set, `NewClient` registers one more sending middleware (`mcp/client.go:162`) that, for `subscriptions/listen` only, calls the callback once when the listen returns an error while its context is still live; a listen ended by `Close` or `Unsubscribe` (context cancelled first, Facts) or by a graceful listen result is not reported. The doc comment states that `Connect` no longer fails for it (go-sdk v1.9), that the stream's notifications stop, and that the callback must return promptly. The comment at `mcp/client.go:235-237` is corrected to v1.9.1 in the same change (U27). API diff: `go doc -all ./mcp` gains `ClientOptions.ListenFailed` and `type ListenFailure`; `TestOwnedPublicAPI` (`mcp/api_external_test.go:20`) registers `ListenFailure`. A new exported declaration, so the release is minor (U31) | `mcp/connect_close_test.go:65-114` rewritten. `TestListenFailureReported`: the peer server refuses `subscriptions/listen` with a JSON-RPC error (a receiving middleware on the in-package server; the command child under its env value); the client sets `ToolsChanged` and `ListenFailed`. Memory leg, in a `testing/synctest` bubble: `Connect` succeeds; `synctest.Wait()`; the callback was called exactly once, `errors.As` finds the peer's JSON-RPC error and `Resources` is empty; `CallTool("noop")` succeeds; after `Close` and `synctest.Wait()` the count is still 1. Command leg: `Connect` succeeds, the callback reports the error (received under the test's context), `CallTool("noop")` succeeds, `Close` reaps the child. `TestConnectFailureClosesTransport` keeps the claimed-transport property with a `Connect` that still fails after the claim: the peer refuses `server/discover` with `-32021`; the memory peer sees the connection end and the command child is reaped | on the memory leg, in a scratch copy: the middleware's callback call removed: `FAIL ListenFailed called 0 times, want 1`; the callback called twice: `FAIL ListenFailed called 2 times, want 1` |
| U22 | The state-only MRTR result (#1365) and nil tool arguments (#1473) | decided: go-mcp-lib's workarounds stay (`mcp/internal/sdkbridge/input.go:16-20`, `mcp/operations.go:134-138`); their tests pass on v1.9.1 with U6; their comments name v1.9.1 after re-verification; removal is follow-up F3 | `TestStateOnlyContinuationLive`, `TestRetryWithoutStateSendsNone`, `TestWithParamsOmitAbsentFields` | — (no behaviour change) |
| U23 | Aliased type surfaces: `protocol.Annotations` and `protocol.ResourceContents` (aliases of go-sdk types) | decided: adopt. They gain go-sdk's methods (Facts); an explicit `0` priority can be sent; empty `ResourceContents` text is kept on the wire (#1149). `go doc -all ./protocol` is unchanged (alias lines); `api.json` records the surfaces | U4's `api.json` diff; `make generate-check` | the `Annotations` surface in `api.json` reverted: `make generate-check` fails |
| U24 | `Request.GetID` (#1464) and record 0029's reply ledger | decided: available after the bump; this record routes nothing through it. 0029 R53 (record pass 4) keeps the transport as the only source of ledger entries and forbids this record from routing them through `GetID`; a later switch to `GetID` would be a 0029 amendment (its option (b), rejected there) | `rg -n 'GetID' mcp internal` shows only the existing `op.expected` use (`mcp/subscriptions.go:161`) | — |
| U25 | 0029 R50's ID key under v1.9.1 | decided: R50's mechanism holds (one go-sdk decode keys both begin and mark), but its key table's "9007199254740993 as 9007199254740992" becomes exact on v1.9.1 (Facts, Request-ID decoding). Whichever of the bump and 0029 Phase 3 lands second re-grounds R50's table at v1.9.1 (0029 R53, R54 already require it); a dated note goes into 0029's PLAN with this record's Phase 1. Amended 2026-12-27: the bump lands first (U31), and the note hands 0029 three v1.9.1 inputs: (1) R50's key table becomes exact; (2) U35, a cancelled call gets no reply on a `2026-07-28` stream session, an input to 0029's "cancel ends the entry" ruling; (3) U36 (#1370), a reply that arrived is returned even after the caller's context ended | 0029's `TestReplyKeyMatchesWireID` on v1.9.1; the note read back | — (0029's own plant PL45) |
| U26 | The legacy peer fixtures pinned at go-sdk `v1.6.1` | decided: unchanged; they model older peers | `internal/contracttest` and `internal/contracttest/consumers` pass (seen in the probe) | — |
| U27 | Comments and records naming v1.8.0 behaviour | decided: comments re-verified against v1.9.1 and updated in the bump (`mcp/operations.go:135-136`, `mcp/internal/sdkbridge/input.go:17-18`, `mcp/connect_close_test.go:44`); ~~`mcp/client.go:235-237` is in a file 0029 Phase 3 holds uncommitted, so it follows U28~~ amended 2026-12-27: `mcp/client.go:235-237` is corrected in the bump too, because U21 already changes `mcp/client.go` (U28 states the order); history in records and `CHANGELOG.md` stays | `rg -F 'go-sdk v1.8.0'` outside `docs/` and `CHANGELOG.md` prints nothing | — |
| U28 | The live tree holds 0029 Phase 3 uncommitted | decided, amended 2026-12-27 (U21 and U31 rulings: "Phase 1 builds on a clean main in a scratch clone; 0029 Phase 3's uncommitted work rebases onto it afterwards"). The bump is built and gated in a fresh scratch clone at `main`. It shares one file with Phase 3, `mcp/client.go`: its hunks (the `ListenFailed` field, the middleware registration at `:162`, the comment at `:235-237`) do not overlap Phase 3's (imports, `ClientSession`, `Probe`, `Close`; the probe's `phase3-live.patch`). Order: (1) `git diff --binary` of the live tree and copies of Phase 3's untracked files are saved to the scratch directory, so nothing uncommitted can be lost; (2) every bump file Phase 3 does not hold is copied into the live tree by path and staged by path; (3) `mcp/client.go`'s bump hunks are staged into the index only, `git apply --cached`, leaving Phase 3's working copy untouched; (4) the owner commits; (5) the same `client.go` patch is applied to the working tree (`git apply`, atomic), which rebases Phase 3's `client.go` onto the bump; a hunk that does not apply stops the step for the owner, with nothing changed; (6) 0029 Phase 3's next pass re-grounds on the bumped `main` (U25). Between (4) and (5) the working copy of `client.go` lacks the bump's hunks, so nothing is staged or committed in that window. The `docs/README.md` index rows are staged by the coordinator with the records | `git status --porcelain` before and after (2) and (3): only the bump's paths are added; `git diff --cached` equals the bump; after (5), `git diff HEAD -- mcp/client.go` equals Phase 3's own hunks, and no other Phase 3 path changed | — |
| U29 | A consumer that pairs go-sdk `>= v1.9.0` with go-mcp-lib `<= v0.2.1` | decided: unsupported. Every modern `tools/call`, `prompts/get` and `resources/read` fails (root cause A). After the release, go-mcp-lib's `go.mod` requires v1.9.1, so taking the release lifts the consumer's go-sdk with it; `CHANGELOG.md` states the pairing rule: go-sdk `>= v1.9.0` needs go-mcp-lib `>= v0.3.0` (amended 2026-12-27 for U31). Neither adopter requires go-sdk directly | the CHANGELOG entry | — |
| U30 | `CHANGELOG.md` and user docs | decided, widened 2026-12-27: one entry under `v0.3.0`, with one line each for: go-sdk v1.9.1; the adopted defaults (U7 to U12) as consumers see them; U21, `Connect` no longer fails on a failed list-changed listen and `ClientOptions.ListenFailed` reports it; U23's surfaces; U29's pairing rule; U35, a `2026-07-28` stream server sends no reply to a call the client cancelled, while legacy sessions and HTTP keep replying; U36, `CallTool` and the other client operations return a reply that arrived even when the context ended before go-sdk checked it. No other user doc names the go-sdk version (Facts) | the entry read back: every listed line present | — |
| U31 | Release vehicle and order against 0029's `v0.2.2` and `v0.2.3` | **decided (owner rulings 2026-12-27: "Bump alone as v0.2.2 (Recommended)", superseded by "Bump alone as v0.3.0 (Recommended)"; scope amended 2026-12-27 by "include completing P 3-5, then ship it v0.3.0")**: ~~the bump and U21's callback ship alone and first, as `v0.3.0`~~ amended 2026-12-27: `v0.3.0` is tagged after 0029's first-PLAN Phases 3 to 5 complete, and carries 0029 Phase 2 (already on `main`), the bump with U21's callback, and 0029 Phases 3 to 5; the bump still lands on `main` first, and Phase 2's three-host run still happens before the bump's push. Minor, because `ListenFailed` and `ListenFailure` are new exported declarations. ~~0029's releases become `v0.3.1` and `v0.3.2`,~~ (amended 2026-12-27: 0029's labels follow from the scope ruling in 0029's own record pass) 0030 and 0031 `v0.4.0` (recorded in those records, rulings note). Order: Phase 1 builds on a clean `main` in a scratch clone; it lands as U28 states; 0029 Phase 3's uncommitted work rebases onto it afterwards; ~~Phase 2 certifies and tags `v0.3.0`~~ amended 2026-12-27: Phase 2 certifies the bump's push on three hosts; the `v0.3.0` tag waits for 0029's first-PLAN Phases 3 to 5 | ~~the tag `v0.3.0` peels to the bump commit on `origin`~~ amended 2026-12-27: the tag `v0.3.0` peels to a commit on `origin` that holds the bump and 0029's first-PLAN Phases 3 to 5; `go list -m github.com/maccavelli/go-mcp-lib@v0.3.0` resolves on the proxy; the `go doc -all ./mcp` diff against `v0.2.1` names U21's two additions and any exported change 0029 Phases 3 to 5 record | — |
| U32 | Gates and hosts | decided: the phase gate runs on one host chosen by `pick-host` (`run-on-host --need any --no-wsl`; race runs `--need linux --no-wsl --race`): `make pre-add-check generate-check gate-selftest check-records markdownlint`, `go test ./...` of both modules, and `-race` of `./mcp`, `./mcp/internal/sdkbridge` and `cmd/mcpgen/...`; the new tests in U8 to U12, U21, U35 and U36 repeat under `env GOMAXPROCS=2 go test -race -count=50` on this macOS machine. The three-host `make preflight` (this macOS machine, the Linux machine, the native Windows laptop; never WSL) and the Linux repeat-race run once, before the push (fleet ruling 2026-12-20) | the logs, exit statuses captured before any filter | every plant above |
| U34 | go-mcp-lib's dormant `GetID` branch in `beginOperation` (`mcp/subscriptions.go:159-174`, written for v1.9: "v1.9 exposes the exact request ID") | decided: it activates on v1.9.1 and is kept: each operation records its exact request ID (`op.id`, `op.expected`), and a `subscriptions/listen` acknowledgement whose key differs from it is refused (`:295`). The `mcp` package passes on v1.9.1 with U6, subscription tests included | the `mcp` package's subscription and listen tests | `op.expected` set to a wrong key in a scratch copy: the listen acknowledgement is refused and the subscription tests fail |
| U33 | The 0002 policy sentence "The root pin stays go-sdk v1.8.0 stable for v0.x" | decided: superseded by the owner's ruling; 0002 carries a dated amendment pointing here | the 0002 amendment read back | — |
| U35 | A call the client cancels with `notifications/cancelled`, on a go-mcp-lib stream server (record pass 2) | **decided (owner ruling 2026-12-27: "Adopt, test + CHANGELOG (Recommended)")**: adopt go-sdk's drop (Facts, Cancelled calls get no reply). On a `2026-07-28` stdio or IO session the cancelled call gets no reply at all; a legacy session still gets its reply; HTTP is unaffected. `mcp-server-duckduckgo`, a stdio server, changes behaviour on taking `v0.3.0` (PLAN consumer notes). A U30 CHANGELOG line. It is an input to 0029's "cancel ends the entry" ruling, handed over by U25's note | new `TestCancelledCallGetsNoReply` over `transport.IO`, a raw peer on a `net.Pipe`, inside a `testing/synctest` bubble (precedent: `mcp/subscription_ack_window_test.go`), with a tool whose handler signals start, waits for its context to end, then waits for a release. `2026-07-28` leg: `tools/call` (id 7, the `2026-07-28` `_meta`); start; `notifications/cancelled` for 7; the handler's context ends (go-sdk records the drop before it cancels the handler, `conn.go:480-491`); release; `synctest.Wait()`, because go-sdk runs calls asynchronously (`mcp/server.go:2294-2296`) and only the bubble proves the handler's response path finished; then a `ping` (id 8) is answered, and no frame the peer collected carries id 7. Legacy leg: `initialize` at a legacy revision and `notifications/initialized`, the same steps, and a frame with id 7 arrives. Phase 0 records whether the `2026-07-28` leg needs a `server/discover` first to set the session's revision, and that the ping is answered on that era (if it is not, `server/discover` is the barrier, recorded as a dated deviation) | `guardedTransport.Connect` (`internal/transporthandle/io.go:18-28`) made to return a struct that embeds `sdk.Connection` (a wrapper without `DropResponse`) in a scratch copy: the `2026-07-28` leg fails `FAIL a frame carries cancelled id 7` |
| U36 | A reply that arrives while the caller's context ends (record pass 2, #1370) | **decided (owner ruling 2026-12-27: "Write a test anyway")**: adopt; `CallTool` (and every client operation through go-sdk's `call`) returns the reply once it is ready, even if the caller's context ends before go-sdk would have checked it; go-mcp-lib passes it through (Facts). A U30 CHANGELOG line; #1370 joins U25's list for 0029. Deterministic construction (proof, Facts "The race behind it"): a standard context cannot place the end of the context between `Await` returning and the `switch`, because when both channels are ready at the select it is a uniform random pick, and when the caller is parked and woken by the reply, cancelling before it reaches the `switch` is a race between two runnable goroutines that a synctest bubble does not order. A custom `context.Context` closes that gap without breaking the `Context` contract: it ends at the first `Err` call after it is armed (`Err` closes its `Done` channel, then returns `context.Canceled`; before arming `Err` is nil and `Done` is open; `Done` always returns the same channel). It reaches `call` intact (only `WithValue` wraps it, Facts). Under v1.8.0's order the `switch`'s own `ctx.Err()` ends it and the call fails; under v1.9.1 the ready reply is returned before anything consults it | new `TestReplyBeatsEndedContext` in a `testing/synctest` bubble (precedent: `mcp/errors_test.go:37-38`): tool `late` signals start, waits for a release, returns `TextResult("late reply")`; a goroutine calls `CallTool(ctx, "late", nil)` with the custom context; after the start signal, `synctest.Wait()` (the caller is parked in `Await`, its only blocking point once the request is written; Phase 0 confirms from the v1.9.1 path); arm the context; release. Assertions: `CallTool` returns no error and the text `late reply`; afterwards `ctx.Err()` is `context.Canceled` and `ctx.Done()` is closed. No timer or deadline decides the outcome | U36-A: a scratch go-sdk copy, wired by a `replace` in a scratch clone, with v1.9.1's `call` reordered to v1.8.0's (`case ctx.Err() != nil` before `case err == nil`): `FAIL CallTool failed on a reply that was ready before its context ended: context canceled`; U36-B: `rounds` (`mcp/fulfillment.go:107-119`) given a `ctx.Err()` check after a successful round, in a scratch copy: the same FAIL line |

### Phase 0 grounding note (2026-12-27)

Phase 0, pass 1 (the PLAN's Execution Record) re-read every cited line at `62ca038` and in the go-sdk `v1.8.0` and
`v1.9.1` sources: no drift, and every Facts premise holds. One amendment to row U35: the barrier on the `2026-07-28`
leg is not a `ping`, which go-sdk `v1.9.1` answers with `-32601` "not supported in the new protocol"
(`mcp/server.go:2246-2254`; go-mcp-lib's era guard also refuses a modern-era request without the revision, `era.go:292-294`).
The barrier there is `server/discover` with the `2026-07-28` `_meta` (answered, `server.go:2255-2264`); the legacy leg
keeps `ping`. Outcome, check and plant of U35 are otherwise unchanged. The row's text above is kept as written.

### Phase 1 notes (2026-12-27)

Phase 1, pass 1 (the PLAN's Execution Record) built every decided row. No decision changed; these facts correct the
record's wording, each recorded as a dated deviation in the PLAN:

* U6: go-sdk's own rule (`annotateResultType`) labels a multi-round-trip result `input_required` when the handler asked
  for input, a non-nil `inputRequests` or a non-empty `requestState` (`mcp/mrtr.go:43-45`, `asksForInput`), not by
  `NeedsInput()`, which reads a label that is still unset on the server. go-mcp-lib applies that rule on the JSON copy;
  ~~a result that already carries `resultType` keeps it, so a `NeedsInput()` result still reads `input_required`~~.
  Amended 2026-12-28 (Phase 1, pass 2; coordinator's decision, matching go-sdk): the label is set unconditionally, as
  `annotateResultType` does, so a `resultType` the result carries is replaced by the rule's answer. A `NeedsInput()`
  result still reads `input_required`, because the label it carries came from a requestState or inputRequests;
  `{"resultType":"complete","requestState":"s"}` now reads `input_required`. The row's "a result with `resultType` set
  keeps it" is superseded.
* U12: go-sdk's independent-failure rule covers an HTTP answer its `checkResponse` refuses (for example a plain-text
  4xx), not a JSON-RPC error answered with 200, which never failed the session. The leg checks both; the flag plant fails
  the 4xx case.
* U1: `TestPins` compares `Pins()` with literals, not with the module graph, so a scratch clone at `v1.9.0` still passes
  it; `mcpgen check` is what refuses that clone.
* U11: the panic test at `consumer_api_test.go:334` answers through an explicit `-32603`, so a `wireError` default of
  code `0` does not reach it; `TestTypedErrorWireCodes` (`conformance_fix_test.go`) is the check that fails.
* U27: `scripts/capture_r2_mapping.py:43` names `go-sdk v1.8.0` as data in a historical capture that U5's allowlist
  keeps; U27's search excludes U5's allowlist as well as `docs/` and `CHANGELOG.md`.
* A peer's JSON-RPC error code `-32004` is go-sdk's `ErrConnClosing` code (`internal/jsonrpc2/wire.go:37`), so a
  client cannot tell such a refusal from a closing connection; U21's tests use `-32050`. Not a decision here.

### Questions put to the owner (all ruled 2026-12-27)

Kept as asked in record pass 1. The ruling on each follows its options; the decided rows above govern.

**U5, the route that refreshes the identity chain.** The refresher refuses an SDK change (Facts).

* (a) *Recommended:* an SDK-pin mode for `scripts/refresh_generation_pins.py`: it accepts exactly the go-sdk require
  line, its two `go.sum` lines, the go-sdk `version` in `tools/versions.json` and the `semantics.json` URL rewrite;
  recomputes `sdk-map.json`'s three identity fields from the module; accepts an `api.json` change only in the SDK
  identity fields and the per-target surfaces of aliased types, printing that diff for review; archives
  `pre-0032`; publishes through `mcpgen generate`. Cases in `scripts/test_refresh_generation_pins.py` (an SDK move
  accepted; another require moved refused; a disposition change refused), each with a plant. Cost: about 150 lines of
  script and tests in the bump commit, roughly an hour; reused for v1.10 and v1.11.
* (b) A one-off script in the scratch directory that performs the same refresh once. Cost: committed hashes produced by
  unreviewed code; the next bump repeats the work.
* (c) Hand-edit the inputs, hashes and pin, then run `mcpgen generate` and review `api.json` by eye. Cost: the fastest
  today if nothing goes wrong, but hand-computed digests and no gate on the `api.json` diff.

Ruled: (a), "Add an SDK-pin mode (Recommended)"; widened to every hard-coded SDK version site (row U5).

**U21, Connect and a failing list-changed listen.** go-sdk v1.9.1 starts the listen in the background and ignores its
error (Facts).

* (a) *Recommended:* adopt. `TestConnectFailureClosesTransport` is rewritten: a failing listen leaves `Connect`
  successful and the session serving calls, and a `Connect` that fails in `initialize` still closes the claimed
  transport (memory and command legs). Cost: one test rewrite; a client whose listen fails gets no list-changed
  notifications, silently, as go-sdk now behaves; surfacing that is follow-up F2.
* (b) Restore fail-on-listen in go-mcp-lib: `Connect` waits for the listen's outcome through sending middleware and
  fails if it fails. Cost: new synchronous code in `mcp/client.go`, a file 0029 Phase 3 holds, so the bump waits for
  Phase 3; it works against go-sdk's direction.
* (c) Adopt and surface it now: a `ClientOptions` callback (or a diagnostic event) when the list-changed listen ends
  with an error. Cost: new exported API, so a minor release; more scope and a `client.go` change (U28).

Ruled: (c), "Accept + add a callback now" (row U21; U28 and U31 amended for it).

**U13, redirect policy.** go-mcp-lib's `CheckRedirect` overrides go-sdk's new default (Facts). go-sdk refuses a
same-origin redirect that changes the method and allows `http` to `https` on the same host; go-mcp-lib does the
reverse on both.

* (a) *Recommended:* keep go-mcp-lib's policy unchanged in the bump; a follow-up record (F4) decides whether to refuse
  method-changing redirects. Cost: nothing now; same-origin method-changing redirects stay followed.
* (b) Align now: add "the method must not change" to go-mcp-lib's `CheckRedirect`, with a test and a plant. Cost: about
  ten lines and a test in `internal/transporthandle/http_client.go`, which 0029 Phase 3 holds, so the bump waits for
  Phase 3.
* (c) Drop go-mcp-lib's `CheckRedirect` and let go-sdk's default govern. Cost: loses the classified
  "cross-origin redirect rejected" failure and the chaining of an application's own `CheckRedirect`; changes behaviour
  on the same Phase 3 file.

Ruled: (a), "Keep go-mcp-lib's policy (Recommended)" (row U13; follow-up F4).

**U31, release vehicle.** 0029's records name `v0.2.2` (issue #2, Phase 3 stopped) and `v0.2.3` (part 4, after it);
0030 and 0031 name `v0.3.0`.

* (a) *Recommended:* the bump ships alone, first, as `v0.2.2`; 0029's issue-#2 release becomes `v0.2.3` and its part 4
  `v0.2.4`, by a dated amendment to 0029's rows R2, R5, R44, R45 and both PLANs' release steps (records only). Patch,
  because no exported declaration of go-mcp-lib changes (`go doc -all` diff empty; `Pins()` returns a new value) and
  0029 R2 already ships a behaviour change as a patch; minor would take 0030's `v0.3.0`. Cost: one records amendment;
  0029 Phase 3 resumes on the bumped `main` and re-grounds once (U25). Fastest: the release needs only Phases 1 and 2.
* (b) The bump lands on `main` now and ships inside 0029's `v0.2.2`. Cost: no renumbering, but the release waits for
  0029's Phases 3 to 5.
* (c) The bump ships alone as `v0.3.0`; 0029 becomes `v0.3.1` and `v0.3.2`, 0030 and 0031 `v0.4.0`. Cost: amendments to
  three records; a minor release for a dependency move.

Ruled: first (a), "Bump alone as v0.2.2 (Recommended)"; then, because U21 (c) adds exported API, "Bump alone as v0.3.0
(Recommended)", which is (c) (row U31).

**Review cases of 2026-12-27.** The missing-case review of record pass 1 raised three cases, ruled the same day: U35
(a cancelled call gets no reply on stream sessions): "Adopt, test + CHANGELOG (Recommended)"; U36 (a reply returned on
an ended context): "Write a test anyway"; U9 and U10 (flag plants that go-mcp-lib's own checks hide): "Pin
go-mcp-lib's own layer (Recommended)".

## Consequences

* Good, because go-mcp-lib and its adopters run on go-sdk's current stable release, with `Request.GetID`, exact JSON
  numbers and request IDs, and the v1.9 hardening.
* Good, because the probe bounds the work: two root causes (U6, U21), two tripwires (U7, U20) and the identity chain
  (U4), with no disposition change.
* ~~Bad, because the identity chain needs a route the refresher does not have (U5).~~ Amended 2026-12-27: Neutral,
  because U5's SDK-pin mode adds that route in the bump commit (script and tests), and v1.10 and v1.11 reuse it.
* Bad, because go-sdk `>= v1.9.0` with go-mcp-lib `<= v0.2.1` is broken for every modern call (U29); the rule is
  documented, not enforceable in published versions.
* ~~Bad, because U21 (a) leaves a failing list-changed listen silent.~~ Amended 2026-12-27: Good, because
  `ClientOptions.ListenFailed` reports a failed background listen (U21); Bad, because that new exported API makes the
  release minor and renumbers 0029, 0030 and 0031 (U31).
* Bad, because a `2026-07-28` stream client that cancels a call no longer gets a reply for it (U35); anything that
  waited for that reply, such as 0029's shutdown ledger, must end the entry on the cancellation instead.
* Neutral, because a client operation can now succeed although its context ended after the reply arrived (U36): the
  work was done, and the spec allows a cancellation only for a request still in progress.
* Neutral, because the bump interleaves with 0029's stopped Phase 3; U28 orders the one shared file (`mcp/client.go`)
  without touching Phase 3's uncommitted work, and U31 decides the version labels.

## Confirmation

The PLAN's Phase 0 re-grounds every cited line at HEAD and in the v1.9.1 module source (0029 R54). Every decided row
maps to a check in the PLAN, each plant is seen failing on a scratch copy, and U32's gates pass before the owner's
commit; the three-host run certifies the push.

## More Information

* Pair: [0032-PLAN-move-the-go-sdk-pin-to-1-9-1.md](0032-PLAN-move-the-go-sdk-pin-to-1-9-1.md).
* Related: [0002-MADR-build-schema-driven-mcp-framework.md](0002-MADR-build-schema-driven-mcp-framework.md) (dependency
  policy, amended 2026-12-27);
  [0029-MADR-fix-stream-large-frame-throughput-and-bounded-session-close.md](0029-MADR-fix-stream-large-frame-throughput-and-bounded-session-close.md)
  (R49 to R54); [0020-MADR-move-go-toolchain-pin-to-1-27-5.md](0020-MADR-move-go-toolchain-pin-to-1-27-5.md) and
  [0027-MADR-move-the-npm-pin-to-12-2-3.md](0027-MADR-move-the-npm-pin-to-12-2-3.md) (pin-move precedent);
  `0030-MADR-define-a-canonical-server-identity-and-peer-endpoint-schema.md` (a proposed draft, not yet committed)
  (`v0.3.0` there before 2026-12-27; `v0.4.0` after U31).
* Upstream: go-sdk release notes for `v1.9.0` and `v1.9.1` (`gh release view v1.9.0 -R modelcontextprotocol/go-sdk`),
  `docs/mcpgodebug.md` in that repository.
* Follow-ups (not in this release): F1 read the SDK pin in the generator from `tools/versions.json`; ~~F2 surface the
  end of a client's list-changed listen~~ (taken into this release by the U21 ruling, 2026-12-27); F3 remove go-mcp-lib
  workarounds go-sdk v1.9 made redundant (`input.go` normalisation and state-only map, `omitAbsentToolArguments` if
  re-verified); F4 align the redirect rules with go-sdk's default (refuse method-changing redirects; the `http` to
  `https` upgrade), its own record (U13 ruled (a));
  F5 the fleet: `gobble-cli` imports go-sdk directly (the 2026-12-13 ruling names magictools and the MCP servers, not
  gobble), and the magictools root module's direct go-sdk `v1.6.1` import is its own migration.
