---
status: accepted
date: 2026-12-28
decision-makers: the owner
consulted: "this repository at 0b3f473 (main), read only (mcp/client.go, mcp/operations.go, mcp/transport_lifecycle.go, transport/transport.go, internal/transporthandle/http_client.go, internal/contracttest/consumers/recall_test.go); mcplib at 940a332 (recall_client.go, socratic_client.go); the five sibling servers and mcp-server-magictools at the heads named in 0030; mcp-server-recall at 4f79a8c (0018); the MCP 2026-07-28 schema vendored here"
informed: "0030-MADR-define-a-canonical-server-identity-and-peer-endpoint-schema.md (the identity this record consumes); every server that calls recall or socratic-thinker today, through its own adoption record; mcplib (its RecallClient and SocraticClient retire with their last caller)"
---

# Call peer servers' tools directly through go-mcp-lib instead of bespoke client libraries

*Release note, 2026-12-27: the go-sdk v1.9.1 bump ships first as `v0.3.0` and record 0029's releases become `v0.3.1` and `v0.3.2`, so this record's release moves to ~~`v0.4.0`~~ `v0.5.0`; the `v0.3.0` and `v0.4.0` numbers below (PA26) are superseded.*

*Release note, 2026-12-31: `0037-MADR-add-a-json-rpc-error-code-accessor.md` adds an exported accessor, released as `v0.4.0` under the owner's ruling on its row WC30 ("v0.4.0 per precedent (Recommended)": a new export is a minor bump, per `0032-MADR-move-the-go-sdk-pin-to-1-9-1.md` U21 and U31), so this record's release moves from `v0.4.0` to `v0.5.0`, still joined with 0030's. `0029-PLAN-optimise-owned-validation-passes.md` keeps `v0.3.1`.*

## Amendment 2026-12-28: post-acceptance review cases

The post-acceptance missing-case review found five cases in this record. The owner ruled on them on 2026-12-28,
verbatim, each recorded as a decided row in the state table (rows PA33 to PA38) with its test, and with its plant in
the PLAN. The status stays `accepted`; the PLAN stays `proposed`.

* PA33 (the restart race, PA12 and PA29): "Shared reconnect (Recommended)".
* PA34 and PA35 (timeouts, PA4, PA5, PA6 and PA19): "Timeout is the caller's (Recommended)".
* PA36 (recovery, PA4): "Retry after a set time (Recommended)".
* PA37 (the error type, PA29 and PA24): "Export our own sentinel (Recommended)".
* PA38 (the close test, PA30): "Barrier test (Recommended)".

What changes in the design (additions, not rewrites; the rows carry the rules):

```go
type Options struct {
    // … the fields above, plus (2026-12-28):
    RetryAfter time.Duration    // PA36: after a failure, Available() reverts to true ("try") after this long; zero: never
    Now        func() time.Time // PA36: the clock RetryAfter reads; nil: time.Now (a test injects a fake)
}

var ErrOutcomeUnknown = errors.New("peer: outcome unknown") // PA35: errors.Is on an ErrUnavailable error
```

* **`mcp.ErrSessionMissing`** is a new public export of the `mcp` package (PA37), not of `transport`. Reason: the
  runtime client in `mcp` is what receives go-sdk's error and already owns the typed classes callers match
  (`ErrTransport` `mcp/errors.go:32`, `ErrCancelled` `mcp/errors.go:42`); `peer` already imports `mcp`, while
  `transport` is the wire layer below it and carries no error classification of this kind. It wraps go-sdk's
  `ErrSessionMissing`, so `peer` matches `errors.Is(err, mcp.ErrSessionMissing)` and never imports go-sdk. It is a
  public API addition and a `CHANGELOG.md` line (the PLAN, Phase 3).
* **Re-read in Phase 0 (PLAN):** go-sdk wraps the write error with `%w` (v1.9.1 `internal/jsonrpc2/conn.go:147-150`),
  so the 404's `ErrSessionMissing` survives to where `mcp` classifies it; the caller-side context mapping
  (`internal/transporthandle/http_client.go:302-308`, `:368-372`); the 5xx and cut-off-body classes
  (`http_client.go:309`, `:347`, `:378`).
* **File overlap:** `mcp/errors.go` and the place that maps go-sdk's error may be touched by record 0029's
  uncommitted Phase 3 tree; the PLAN's Phase 0 checks that and, if they overlap, waits for 0029's commit.
* **Migration note, brainstorm (PA36):** the "Configured plus PA4's check" row of "Consequences per consumer" now
  reads "Configured plus `Available()`, with `Options.RetryAfter` set so a false answer reverts to 'try' after the
  caller's chosen time"; without it brainstorm's fourteen gates would never see recall come back.

## Amendment, 2026-12-28 (final): PA4, PA29, PA30, PA31 and PA32 ruled; the record accepted

The owner ruled on the five open rows on 2026-12-28, verbatim:

* PA4: "Connect on first call (Recommended)". Lazy connect; `Peer.Available()` reports the last outcome.
* PA29: "Reconnect + resend once (Recommended)". Only on go-sdk's `ErrSessionMissing` (HTTP 404,
  `mcp/streamable.go:2839-2843`); safe because the peer never dispatched the request.
* PA30: "Off the call path, in parallel (Recommended)". Discarded sessions close in the background, bounded;
  `Set.Close` closes peers in parallel; repeat-race runs are required.
* PA31: "Caller chooses per call". Not the recommended option (the recommendation was tolerant for all). The API is
  designed in the PA31 row and in "The design" below.
* PA32: "Keep check exact; recall fixes its names (Recommended)". recall reports `mcp-server-recall` on every
  endpoint in its own adopter record, and adopts before its callers.

0030's S33 ("Optional self, recall adds /internal (Recommended)") and S34 ("Strip by pattern (Recommended)") were
ruled the same day; see
[0030-MADR-define-a-canonical-server-identity-and-peer-endpoint-schema.md](0030-MADR-define-a-canonical-server-identity-and-peer-endpoint-schema.md).
No row remains open in either record, so this record is `accepted` (2026-12-28, decision-makers: the owner). Its
PLAN stays `proposed` until the owner approves it. The "Still open" statements in the amendment below are history.

Dependencies outside this repository, recorded here and not edited here: **mcp-server-recall** makes its
`serverInfo.name` `mcp-server-recall` on `/api` and on `/api/internal` in its own adopter record (a door may differ in
`title`), and that record lands before any caller adopts `peer` (PA32; 0030 PLAN rollout order). **mcp-server-magictools**
carries 0030's S34 filter in its 0062 amendment.

## Amendment, 2026-12-28: re-grounded on consumer-declared identity

The owner ruled 0030's S2 ("Declaration file per server (Recommended)") and S7 ("Per-peer 'required' flag
(Recommended)") on 2026-12-28; see the dated amendment in
[0030-MADR-define-a-canonical-server-identity-and-peer-endpoint-schema.md](0030-MADR-define-a-canonical-server-identity-and-peer-endpoint-schema.md)
and [0033-REPORT-consumer-declared-server-identity-and-peer-discovery.md](../reports/0033-REPORT-consumer-declared-server-identity-and-peer-discovery.md).
go-mcp-lib now holds no server name, so this record changes with it:

* **A peer is named by the name its consumer declared** (`"mcp-server-recall"`), a string from the caller's own
  `mcp-identity.json`, not a go-mcp-lib constant. `Set.Peer(id identity.ServerID)` becomes `Set.Peer(name string)`;
  `peer` exports no server name either (PA15). "Peer id" in the text below (errors, diagnostics) reads as that
  declared peer name.
* **Re-grounded rows:** the design's migration example and signatures, PA1, PA3, PA4 (still open), PA11, PA16 and
  PA28. PA5, PA9 and PA13 point at the new rows below for the parts the record review found unstated.
* **New rows from the 2026-12-27 record review, re-grounded:** PA29 (a legacy session made stale by a peer
  restart), PA30 (where closing runs), PA31 (unknown members in a decoded result), PA32 (recall's per-door
  `serverInfo` names). All four are open: the owner has not ruled on them.
* **Still open** (listed once in "Open rows across 0030 and 0031" at the end): PA4, PA29, PA30, PA31, PA32 here, and
  0030's S33 and S34. This record stays `proposed` until they are ruled.

## Context and Problem Statement

Six fleet servers call mcp-server-recall, and one calls mcp-server-socratic-thinker, through mcplib's
`RecallClient` and `SocraticClient`: go-sdk clients wrapped in a background reconnect loop, a circuit-breaker flag,
async write queues with retries, and about twenty typed wrappers that re-describe recall's tools in Go
([0030-MADR-define-a-canonical-server-identity-and-peer-endpoint-schema.md](0030-MADR-define-a-canonical-server-identity-and-peer-endpoint-schema.md),
"Facts"). A replacement of the same shape, go-mcp-lib's `fleet/recall`, was built, moved to magictools and deleted
there with no importers (magictools 0056 row D18).

The owner, 2026-12-27, verbatim: "MCP_REC_URL is going to continue to exist, and point other mcp servers directly
to mcp-server-recall so they can use it as a backend for various use cases, but the current design and
implementation (depending on a recall client, rather than just calling the available tooling directly) is going to
be completely and totally refactored." And, for where: "A fleet record in go-mcp-lib (Recommended)". The owner also
ruled that the identity object comes first ("New go-mcp-lib record first (Recommended)"); that is 0030, which this
record builds on.

### Facts grounded at `0b3f473` (2026-12-27)

| Item | Observed | Evidence |
| :--- | :--- | :--- |
| go-mcp-lib already has the client | `mcp.NewClient(&ClientOptions{Implementation, Diagnostics, …})`, `Client.Connect` / `ConnectWithOptions`, and on the session `CallTool(ctx, name, args)`, `CallToolWithParams`, `ListTools`, `Probe`, `Wait`, `Err`, `Close`. Both eras: the client probes `server/discover` and falls back to `initialize` | `mcp/client.go:29-61`, `:99`, `:187-192`, `:327`, `:354`, `:371`, `:482`; `mcp/operations.go:157`; `mcp/transport_lifecycle.go:80-93` |
| HTTP transport | `transport.HTTPClient(endpoint, &HTTPClientOptions{Client *http.Client, Limits})` refuses a non-absolute URL, a scheme other than `http`/`https`, userinfo and a fragment; modern peers get stateless POSTs, legacy peers a session | `transport/transport.go:127-135`; `internal/transporthandle/http_client.go:21-32` |
| Failure classification | A transport failure, redirect, 401/403/407/408/429 or 5xx is a typed error and never cached as an era; an HTTP 5xx is `ErrTransport` | `mcp/client.go:174-186`; `docs/architecture.md` |
| Results | The client delivers `structuredContent` as the exact bytes the peer sent; `isError` results come back as results | `docs/architecture.md`; `mcp/client.go:482` |
| A recall peer is already tested | `TestConsumerRecall`, `TestConsumerRecallTwoEndpoints` and `TestConsumerRecallLegacyClient` run a recall-shaped fixture (read-only and admin endpoints, structured-only results, a reload) against this library's client, both eras | `internal/contracttest/consumers/recall_test.go:300`, `:395`, `:457` |
| What callers actually use | Writes: `SaveToRecall` / `SaveToRecallWithNamespace` (recall tool `save_to_recall`). Reads: `search`, `get`, `list` through `SearchScoped`, `SearchAndFetch`, `FetchKeys`, `BatchGet`, `ListSessionsByFilter`, `AggregateSessionFromRecall`. A readiness flag, `RecallEnabled`, gates most calls (brainstorm 14, magictools 7, go-modernizer 6). socratic: `socratic_thinker`, `fetch_hfsc_logs` | the tally in 0030's facts; mcplib `recall_client.go:280-305`, `:333-437`, `:454-1073`; `socratic_client.go:259`, `:329` |
| The async write path | `SaveToRecall` enqueues to one of eight shards; a worker calls `save_to_recall` with up to 15 attempts and a 30 s per-attempt timeout; on queue full the write is dropped | mcplib `recall_client.go:286-303`, `:364-435` |
| recall's contract | Tools on `/api` are those in `safeTools` (default `save_to_recall`, `search`, `get`, `list`); memories refused unless `apiallowmemories`; `prune_records` never on `/api`; `get_internal_logs` always served | mcp-server-recall 0018 rows A10–A14, A16–A25, A39 |
| The spec on peer identity | `serverInfo` is self-reported; "Clients SHOULD NOT use it to change their behavior, and SHOULD NOT rely on it for security decisions" | `schema/inputs/2026-07-28/schema.json` (`ResultMetaObject`) |

## Decision Drivers

* The owner's words: call "the available tooling directly", not a per-peer client library.
* Canonical across servers: one way to reach any peer, built on 0030's identity.
* Works standalone and under magictools; orchestrator status changes nothing.
* MCP-spec alignment: plain `tools/call` and `tools/list`, either era; `serverInfo` advisory only.
* go-mcp-lib keeps go-sdk; servers reach it only through go-mcp-lib.
* Stdlib only beyond what go-mcp-lib already requires; no new dependency.
* No background machinery a caller cannot see or bound; every call bounded by its context.
* No backward-compatibility engineering.
* Token and request cost: the smallest surface that replaces both mcplib clients.

## Considered Options

* A generic peer package: name a peer by `ServerID`, call its tools by name, decode structured results
  *(re-grounded 2026-12-28: a peer is named by its consumer-declared name, 0030 S2)*
* Typed per-peer clients in go-mcp-lib (a `recall` package with `Search`, `Save`, …)
* No library support: each server builds an `mcp.Client` and transport itself from 0030's endpoint
* Generated per-peer stubs from each peer's published tool schemas

## Decision Outcome

Chosen option: "A generic peer package: name a peer by `ServerID`, call its tools by name, decode structured
results", because it is the owner's "calling the available tooling directly": the peer's tools are its contract, and
the library supplies only reaching them. Typed clients are the design being retired; per-server assembly would
reintroduce five copies of connection handling; generated stubs bind every caller to a peer's build-time schema,
while recall's tool set and enums change at run time (`safeTools`, the dynamic namespace cache). *(Re-grounded
2026-12-28: the option stands with a peer named by the caller's declared peer name instead of a `ServerID`, 0030
S2.)*

### The design

A new public package `github.com/maccavelli/go-mcp-lib/peer` in the root module, importing `identity`, `mcp`,
`transport`, `codec` and `protocol`. Nothing imports `peer` except callers (PA24).

```go
func New(id *identity.Identity, opts Options) (*Set, error)

type Options struct {
    HTTPClient  *http.Client                          // nil: a private client with no redirects
    Limits      transport.Limits                      // zero: transport defaults
    CallTimeout time.Duration                         // applied when ctx has no deadline; zero: 30 s
    Diagnostics func(context.Context, mcp.Diagnostic) // connect, reconnect, identity mismatch; nil drops
}

// Superseded 2026-12-28 (0030 S2): no identity.ServerID exists.
// func (s *Set) Peer(id identity.ServerID) (*Peer, error) // ErrNotConfigured when 0030 found no endpoint
// func (s *Set) Configured(id identity.ServerID) bool

// In force, 2026-12-28: name is the peer's name in the caller's own declaration.
func (s *Set) Peer(name string) (*Peer, error) // ErrUndeclared, or ErrNotConfigured (declared, optional, unset)
func (s *Set) Configured(name string) bool     // declared and set
func (s *Set) Close() error

func (p *Peer) CallTool(ctx context.Context, tool string, args map[string]any) (*protocol.CallToolResult, error)
func CallToolAs[Out any](ctx context.Context, p *Peer, tool string, args any, mode ...DecodeMode) (Out, error) // PA31
func (p *Peer) ListTools(ctx context.Context) (*protocol.ListToolsResult, error)
func (p *Peer) Probe(ctx context.Context) error
func (p *Peer) Available() bool // PA4: the last call's outcome; false before any call
func (p *Peer) Known() bool     // PA4: whether any call has run yet; false means "try"

// PA31: how CallToolAs treats a member of structuredContent that Out has no field for. The zero value is tolerant.
type DecodeMode uint8

const (
    DecodeTolerant DecodeMode = iota // skip unknown members (today's codec.Unmarshal); the default
    DecodeStrict                     // refuse an unknown member with a typed codec error
)
```

**PA31, the design.** `CallToolAs` takes an optional trailing `DecodeMode`: `peer.CallToolAs[T](ctx, p, "search", args)`
is tolerant; `peer.CallToolAs[T](ctx, p, "search", args, peer.DecodeStrict)` is strict. The names follow this
repository's style (`Options` structs and typed constants, for example `transport.Limits` and `Diagnostics`; no
functional-option closures exist in the exported API), the variadic parameter keeps every existing call source
compatible, and the zero value is the default, so a caller that never names a mode gets today's `codec.Unmarshal`
behaviour (`codec/v2.go:45-50`, which skips unknown members). More than one mode in one call is a caller defect and
returns `ErrDecodeMode` before any request is sent. Strict mode needs one new function in `codec`:
`codec.UnmarshalStrict(data, value, bounds)`, the same raw guard (`ValidateRaw`: syntax, duplicates, bounds) and the
same `exactAny` hook, plus JSON v2's `json.RejectUnknownMembers(true)`, which applies to nested objects too; Phase 0
confirms the option exists in the pinned JSON v2. A duplicate member is refused in both modes (the raw guard); a type
mismatch is refused in both. No Set-wide or Peer-wide default exists: the owner chose the per-call form, so a
default knob would be a second source of truth. This design raises no sub-choice for the owner.

Errors: `ErrUndeclared` *(added 2026-12-28: a name the caller's declaration does not list, a programming error)*,
`ErrNotConfigured`, `ErrUnavailable` (wraps the runtime's typed transport error), `ErrClosed`,
`ErrNoStructuredContent`, and `*ToolError` (peer id, tool, the first text content, bounded) for an `isError`
result, matched by `errors.Is(err, ErrToolError)`. A protocol error from the peer (unknown tool, invalid
arguments) is returned as the runtime's typed error wrapped with the peer id.

How a caller migrates, for example go-modernizer *(superseded 2026-12-28, kept as history)*:

```go
id, err := identity.Load(identity.GoModernizer, identity.LoadOptions{
    Version: version, Peers: []identity.ServerID{identity.Recall, identity.SocraticThinker}})
peers, err := peer.New(id, peer.Options{})
if recall, err := peers.Peer(identity.Recall); err == nil {
    hits, err := peer.CallToolAs[searchResult](ctx, recall, "search", searchArgs)
}
```

*Re-grounded 2026-12-28 (0030 S2, S7), in force.* go-modernizer's `mcp-identity.json` declares
`mcp-server-recall` / `MCP_REC_URL` and `mcp-server-socratic-thinker` / `MCP_SOC_URL`, both optional (0030's
"Declaration" example). The peer names live in go-modernizer's own code, never in go-mcp-lib:

```go
//go:embed mcp-identity.json
var declaration []byte

const recallPeer = "mcp-server-recall" // the name in this server's own declaration

decl, err := identity.Parse(declaration)
id, err := identity.Load(decl, identity.LoadOptions{Version: version})
for _, v := range id.Unset() {
    logger.Info("peer variable unset; feature off", "variable", v) // one line per unset optional peer (0030 S7)
}
peers, err := peer.New(id, peer.Options{})
if recall, err := peers.Peer(recallPeer); err == nil {
    hits, err := peer.CallToolAs[searchResult](ctx, recall, "search", searchArgs)
}
```

### State table

| ID | Input or state | Resolution | Verification |
| :--- | :--- | :--- | :--- |
| PA1 | Building the set | decided: `New` takes a loaded `*identity.Identity`; one `Peer` per configured peer endpoint *(re-grounded 2026-12-28: per peer that the caller's declaration lists and whose variable is set; an unset optional peer gets none, and a required one cannot be unset, 0030 S7)*; `New` makes no network call | `TestNewMakesNoCall` (a counting listener sees zero requests; a declaration with one set and one unset optional peer yields one `Peer`) |
| PA2 | Transport | decided: Streamable HTTP through `transport.HTTPClient(url, …)`, the only `Endpoint.transport` 0030 defines; stdio peers are out of scope (a peer is a separately running server) | `TestPeerUsesHTTP` |
| PA3 | The caller's `clientInfo` | decided: `identity.Implementation()`, so a peer sees the canonical caller name on every modern request and in the legacy `initialize` *(re-grounded 2026-12-28: that name is the `name` of the caller's own declaration, its repository name, 0030 S2 and S4)* | `TestClientInfoFromIdentity` (both eras; the fixture records the declared name it received) |
| PA4 | Connection lifecycle and readiness | ~~**open**~~ decided (owner, 2026-12-28: "Connect on first call (Recommended)"): lazy connect, no goroutine; the first call connects and every call records its outcome. `Peer.Available()` returns the last outcome and never blocks; before any call it reports false and `Peer.Known()` reports false (callers read that as "try"); a peer that is not configured has no `Peer` (0030 S7). Callers wanting certainty call `Probe`. *(2026-12-28: a false answer reverts to "try" after `Options.RetryAfter`, PA36; a context end does not change it, PA34)* | `TestAvailableTracksLastOutcome` (unknown, true after success, false after `ErrUnavailable`, true after recovery; no goroutine left after `Close`); `TestAvailableUnknownBeforeFirstCall` (false, `Known()` false, no request made); plant PP13 |
| PA5 | The peer is down or unreachable at call time | decided: the call returns `ErrUnavailable` wrapping the runtime error; the session is discarded; the next call connects again. No automatic retry of a tool call: a write (`save_to_recall`) may not be idempotent. *(2026-12-28: the one exception under review, a legacy session missing after a peer restart, is PA29; where the discarded session closes is PA30)* | `TestCallPeerDown` (listener closed: `ErrUnavailable`; restarted: the next call succeeds; the fixture counts one call per attempt) |
| PA6 | Call deadline | decided: the caller's context; when it has no deadline, `CallTimeout` (default 30 s, matching mcplib's per-attempt bound). *(2026-12-28: the call then returns the context error and the session and `Available()` are untouched, PA34)* | `TestCallTimeoutDefault` (a stalled fixture and a fake budget: the call ends with `context.DeadlineExceeded` inside the error chain); `TestCallerDeadlineWins` |
| PA7 | An `isError` result | decided: `*ToolError` with peer id, tool name and bounded text; `errors.Is(err, ErrToolError)`. recall's memories refusals arrive this way (0018 A17–A24) | `TestCallToolError` |
| PA8 | Unknown tool or invalid arguments (JSON-RPC error) | decided: the runtime's typed error, wrapped with the peer id; not `ErrUnavailable`. A tool missing from recall's `safeTools` arrives this way | `TestCallUnknownTool`, `TestCallInvalidArguments` |
| PA9 | Decoding a structured result | decided: `CallToolAs[Out]` decodes `structuredContent`'s exact bytes with ~~`codec`'s strict decoder~~ `codec.Unmarshal` *(2026-12-28: "strict" was unstated; unknown members are PA31: tolerant by default, strict per call)*; absent `structuredContent` is `ErrNoStructuredContent`; a decode failure is a typed codec error. Text-only results use `CallTool` | `TestCallToolAsDecodes`, `TestCallToolAsNoStructured`; ~~`TestCallToolAsUnknownField`~~ moved to PA31 |
| PA10 | Peer era | decided: modern and legacy peers both work; the runtime negotiates | `TestPeerBothEras` (this library's server modern; the retained go-sdk v1.6.1 legacy fixture) |
| PA11 | The peer's `serverInfo.name` differs from ~~the registry's `implementationName`~~ the peer `name` in the caller's declaration *(re-grounded 2026-12-28, 0030 S2)* | decided (spec: "SHOULD NOT use it to change their behavior"): one `Diagnostics` event per session naming both names; the call proceeds. Exact comparison; recall's per-door names, which differ from `mcp-server-recall` today, are PA32 | `TestServerInfoMismatchDiagnostic` (one event over two calls; result unchanged) |
| PA12 | Concurrent calls | decided: `Set` and `Peer` are safe for concurrent use; concurrent first calls share one connection attempt | `TestConcurrentFirstCalls` (100 goroutines, one connect counted) under `-race -count=50`, `GOMAXPROCS=2` |
| PA13 | `Close` | decided: closes every session; in-flight calls end with an error; later calls return `ErrClosed`; `Close` is idempotent. *(2026-12-28: whether peers close in parallel and discarded sessions close off the call path is PA30)* | `TestSetClose` |
| PA14 | Async, queued writes (mcplib's shards and retries) | decided: not provided; a caller that must not wait runs the call in its own worker with its own policy (as `docs/guides/migrate-from-mcplib.md` already advised for `Save`) | API review; the migration guide |
| PA15 | Typed per-peer wrappers | decided (owner ruling): none in go-mcp-lib; tools are called by name with the peer's own argument shapes | API review: `peer` exports no recall- or socratic-specific name (`TestPeerAPIIsGeneric`, an exported-name scan) |
| PA16 | "Is recall there?" before a call | decided: ~~`Configured(id)` answers whether an endpoint is set (static)~~ *(re-grounded 2026-12-28)* `Configured(name)` is true only when the caller's declaration lists that peer and its variable was set (static); an undeclared name gives false, and `Peer(name)` then returns `ErrUndeclared`, while a declared, optional, unset peer returns `ErrNotConfigured` (0030 S7); `Probe` answers reachability now (`server/discover` or ping). How a cheap, non-blocking availability check works is PA4 | `TestConfigured` (declared and set; declared, optional and unset; undeclared), `TestPeerUndeclared`, `TestProbe` |
| PA17 | Listing a peer's tools | decided: `ListTools` passes through, paginated as the runtime does | `TestListTools` |
| PA18 | Large results | decided: the transport's `Limits` (defaults, or `Options.Limits`); an oversize frame is the runtime's typed limit error | `TestCallOversizeResult` |
| PA19 | HTTP redirect, 401, 403, 407, 408, 429, 5xx, and recall's `410 Gone` on a stale `/mcp` URL | decided: `ErrUnavailable` wrapping the runtime's classification; the default HTTP client follows no redirects | `TestCallHTTPStatuses` (one subtest per status, `410` included) |
| PA20 | A call cycle across servers | out of scope: no cycle exists (go-modernizer → socratic-thinker → recall; recall calls nobody); a hop limit would need a wire field. Follow-up if a cycle is proposed | none |
| PA21 | recall's `/api` policy | decided (fact): enforced by recall; the caller sees PA7 or PA8 | covered by PA7, PA8 |
| PA22 | Observability and privacy | decided: diagnostics name the peer id, the tool and the error class; never arguments, results or the endpoint URL | `TestDiagnosticsCarryNoPayload` (a sentinel argument never appears in an event) |
| PA23 | Orchestrator status | decided (owner ruling 3 of 0030): no effect | `TestPeerIgnoresOrchestratorSignals` |
| PA24 | Package boundaries | decided: `peer` joins `PACKAGES`; `mcp`, `transport`, `identity`, `codec` and `protocol` must not import it | layout gate case `runtime-peer` (a planted `mcp` → `peer` import fails) |
| PA25 | Migration map | decided: `docs/guides/migrate-from-mcplib.md` maps each `RecallClient` / `SocraticClient` method to a `peer` call or to "the caller's own worker" (PA14) | G-docs |
| PA26 | Release | decided: ships in `v0.3.0` with 0030 when both are accepted together; if 0030 is ready first, 0030 ships `v0.3.0` alone and this record `v0.4.0` | the PLAN's release phase |
| PA27 | Caller attribution in recall's records (`server_id`) | decided: stays an explicit tool argument where a tool takes one; `clientInfo` is not used for attribution (spec: self-reported) | `TestClientInfoFromIdentity` (no argument is injected) |
| PA28 | The peer endpoint is the caller itself | decided: impossible by 0030 S12 (a server's own variable is `Self`, never a peer) *(re-grounded 2026-12-28: 0030 S12 now refuses a declared peer whose `name` equals the declaration's `name` or whose `env` equals its `selfEnv`. A different variable whose value happens to point at the caller's own listener is not detected: a server without `selfEnv` does not know its own URL; the call then reaches the caller's own tools and no cycle forms, PA20)* | 0030 `TestLoadRefusesSelfPeer` (name and env subtests) |
| PA29 | *(added 2026-12-28, record review re-grounded)* A legacy session made stale by a peer restart (go-sdk returns `ErrSessionMissing` on a 404 to a request carrying a session id) | ~~**open**~~ decided (owner, 2026-12-28: "Reconnect + resend once (Recommended)"): on `ErrSessionMissing` and only on it (`mcp/streamable.go:2839-2843`: the 404 means the peer dispatched nothing), the session is discarded (PA30), one new connection is made and the same request is sent once more. A second `ErrSessionMissing`, or any other failure, follows PA5 (`ErrUnavailable`, no retry). Safe for writes because the first request reached no handler. *(2026-12-28: the error is matched as `mcp.ErrSessionMissing`, PA37; N calls failing together share one reconnect by generation number, PA33)* | `TestLegacySessionMissingResendsOnce` (a restarted legacy fixture: the fixture counts one dispatched call; a second 404 returns `ErrUnavailable` and a total of two attempts); `TestLegacyOtherFailureNoResend` (a post-dispatch transport failure is not resent: one dispatched call); plants PP16 to PP18 |
| PA30 | *(added 2026-12-28, record review re-grounded)* Where closing runs: a session discarded by PA5, and `Set.Close` over several peers, each close bounded at 5 s | ~~**open**~~ decided (owner, 2026-12-28: "Off the call path, in parallel (Recommended)"): a session discarded by PA5 or PA29 closes in a background goroutine under the runtime's `shutdownLimit` bound (5 s), so the failing call returns without waiting; `Set.Close` closes every peer in parallel, waits for those and for every off-path close, and returns the joined errors; nothing outlives `Set.Close`. These goroutines come under the repeat-race rule | `TestDiscardClosesOffPath` (the failing call returns before a stalled close ends); `TestSetCloseParallel` (~~two stalled peers finish within one bound~~ *(2026-12-28: barrier form, PA38)*; the goroutine count returns to its baseline); both under `-race -count=50` with `GOMAXPROCS=2` on the Mac before the commit and on the Linux machine in the pre-push run; plants PP19 to PP21 |
| PA31 | *(added 2026-12-28, record review re-grounded)* Unknown members in a decoded `structuredContent` | ~~**open**~~ decided (owner, 2026-12-28: "Caller chooses per call"; not the recommended option, designed under "PA31, the design"): `CallToolAs[Out](ctx, p, tool, args, mode ...DecodeMode)`; `DecodeTolerant` (the zero value and the default, today's `codec.Unmarshal`, `codec/v2.go:45-50`) skips unknown members; `DecodeStrict` refuses one with a typed codec error, through the new `codec.UnmarshalStrict`. Both modes refuse a duplicate member and a type mismatch. More than one mode in a call returns `ErrDecodeMode` with no request sent. No Set-wide default | `TestCallToolAsUnknownField` (subtests `default-tolerant`, `tolerant-explicit`, `strict`: skipped and decoded, skipped and decoded, refused with a typed codec error and the zero `Out`); `TestCallToolAsDuplicateMember` (refused in both modes); `TestCallToolAsModeConflict` (two modes: `ErrDecodeMode`, the fixture sees no request); `codec` `TestUnmarshalStrictRejectsUnknown` (nested member included) and `TestUnmarshalStillTolerant`; plants PP22 to PP25 |
| PA32 | *(added 2026-12-28, record review re-grounded)* recall's `serverInfo.name` on `/api` (`mcp-server-recall-readonly`) and `/api/internal` (`mcp-server-recall-internal`) against the declared `mcp-server-recall` under PA11 | ~~**open**~~ decided (owner, 2026-12-28: "Keep check exact; recall fixes its names (Recommended)"): PA11 stays an exact comparison; no suffix rule or prefix match exists in go-mcp-lib. recall's own adopter record makes `serverInfo.name` `mcp-server-recall` on every endpoint (a door may differ in `title`), and recall adopts before its callers; a caller that adopts first sees one diagnostic per session until then. Dependency recorded in the dated amendment, not edited here | `TestServerInfoMismatchDiagnostic` unchanged, with a `-readonly`-suffixed fixture subtest (one event; the call proceeds); plant PP26 |
| PA33 | *(added 2026-12-28, post-acceptance review)* A peer restarts while N calls are in flight on one legacy session: all N meet `ErrSessionMissing` at once, and a late failure could otherwise discard the new, good session (PA12, PA29) | decided (owner, 2026-12-28: "Shared reconnect (Recommended)"): each session carries a generation number, taken from a per-`Peer` counter at connect. A call records the generation it ran on. On `errors.Is(err, mcp.ErrSessionMissing)` (PA37) it asks to replace generation g: if the current generation is still g, exactly one reconnect is made (the first asker runs it, the rest wait on its result), the generation becomes g+1 and the old session closes off the call path (PA30); if the current generation is already newer, nothing is discarded. Every such call then resends once on the current session (PA29's single resend). A failure on a stale generation never discards a newer session. If the shared reconnect fails, every waiting call returns `ErrUnavailable` wrapping the connect error and sends nothing. A second `ErrSessionMissing` on g+1 follows PA29 (`ErrUnavailable`, no further resend) and discards g+1 only by this same rule. go-sdk wraps the write error with `%w` (v1.9.1 `internal/jsonrpc2/conn.go:147-150`), which Phase 0 re-reads | `TestConcurrentSessionMissingOneReconnect` (a restarted legacy fixture that holds 32 stale-session requests until all have arrived, then answers each 404, with no clock: one new session counted, 32 calls dispatched once each, all succeed, `Available()` true), under `-race -count=50` with `GOMAXPROCS=2`; plant PP27 |
| PA34 | *(added 2026-12-28, post-acceptance review)* A call ends because the caller's context is cancelled or its deadline passes, or because `CallTimeout` elapses (PA4, PA5, PA6) | decided (owner, 2026-12-28: "Timeout is the caller's (Recommended)"): the call returns the context error (`errors.Is(err, context.DeadlineExceeded)` or `context.Canceled`; the runtime already maps both, `internal/transporthandle/http_client.go:302-308`, `:368-372`, `mcp.ErrCancelled` `mcp/errors.go:42`). It is not `ErrUnavailable`, the session is kept (no discard, no PA30 close), and `Available()` and `Known()` are unchanged by it; a context that ends during the first connect leaves the peer unknown. PA6's deadline rules stand | `TestCallerTimeoutKeepsPeerUp` (subtests `call-timeout`, `caller-cancel`, `caller-deadline`: each against a stalled fixture, with a fake budget for the first; afterwards the next call reuses the session, the fixture counts one connect, and `Available()` equals its value before the call, checked from both true and false); plant PP28 |
| PA35 | *(added 2026-12-28, post-acceptance review)* An `ErrUnavailable` error where the request may have been dispatched: HTTP 5xx and a response body cut off | decided (owner, 2026-12-28: "Timeout is the caller's (Recommended)"): `peer` exports `ErrOutcomeUnknown`, an `errors.Is` sentinel. An `ErrUnavailable` error for an HTTP 5xx (`http_client.go:309`) or a cut-off body (`:347`, `:378`) also matches `errors.Is(err, ErrOutcomeUnknown)`: the write may have happened, and the caller decides whether to retry (PA5 stands: no automatic retry). A failure before dispatch (refused connection, redirect, 401, 403, 407, 429, a missing session after PA29's resend) does not match. A context end is PA34's and does not match | `TestUnavailableOutcomeUnknown` (matches: 500, 502, 503, a truncated body; does not match: a refused connection, a redirect, 401, 429; every case still matches `ErrUnavailable`); plant PP29 |
| PA36 | *(added 2026-12-28, post-acceptance review)* After one failure `Available()` is false, so a caller that gates on it (brainstorm's 14 checks) never calls again and never sees the peer return (PA4) | decided (owner, 2026-12-28: "Retry after a set time (Recommended)"): `Options.RetryAfter` (caller-set) and `Options.Now` (an injected clock; nil is `time.Now`). With `RetryAfter` greater than zero, when the last outcome is a failure and `Now()` minus the failure time is at least `RetryAfter`, `Available()` returns true and `Known()` false (read as "try") with no request made; the next call's outcome sets the state again, and a new failure restarts the window. Zero disables the revert (false stays false until a call succeeds), and a negative value makes `New` fail naming the field. PA34's context ends change nothing here. The clock is read only here; no goroutine and no timer exist | `TestAvailableRetryAfter` (a fake clock, no wall clock: failure then false; advance below the window, false; advance to the window, true and `Known()` false; failure again, false, window restarted; zero never reverts; negative refused); plant PP30 |
| PA37 | *(added 2026-12-28, post-acceptance review)* `peer` must recognise go-sdk's `ErrSessionMissing` without importing go-sdk, and `mcp` exports no such error (PA29, PA24) | decided (owner, 2026-12-28: "Export our own sentinel (Recommended)"): package `mcp` (not `transport`; the reason is in the amendment) exports `ErrSessionMissing`, in the style of `ErrTransport` and `ErrCancelled`; the runtime returns it wrapping go-sdk's error, so `errors.Is(err, mcp.ErrSessionMissing)` and `errors.Is(err, <go-sdk's>)` both hold. `peer` matches only the `mcp` value and imports no go-sdk package. A public API addition: a `CHANGELOG.md` line (the PLAN, Phase 3) | `TestErrSessionMissingWrapsSDK` in `mcp` (a restarted legacy fixture, a 404 to a request carrying a session id: both `errors.Is` checks hold; a 404 without a session id does not match); plant PP31 |
| PA38 | *(added 2026-12-28, post-acceptance review)* PA30's `TestSetCloseParallel` as written asserted "two stalled peers finish within one bound", a wall-clock assertion, flaky under `-race` and against the standing rule that no wall clock decides a test | decided (owner, 2026-12-28: "Barrier test (Recommended)"): ~~"two stalled peers finish within one bound"~~ replaced by a stalling in-memory transport whose close records its start, counts concurrent closes and blocks on a release channel. The test starts `Set.Close` on two peers, waits on a channel until both closes have started (neither is released before then), then releases both and checks that `Set.Close` returns the joined errors and the goroutine count returns to its baseline. No clock. PA30's rule is unchanged; PP20 now fails on the barrier | `TestSetCloseParallel` (barrier form), under `-race -count=50` with `GOMAXPROCS=2`; plant PP20 (the barrier is never reached) |

#### Open row

*2026-12-28 (final): PA4 is ruled ("Connect on first call (Recommended)"); no row is open.* *2026-12-28: PA4's options are restated, re-grounded on 0030 S7, in "Open rows across 0030 and 0031" at the end of
this record, with the other open rows; the text below is history.*

* **PA4, connection lifecycle and readiness.** mcplib keeps a background loop so `RecallEnabled()` is a free,
  instant check that fourteen brainstorm handlers make before deciding to include recall context.
  1. *Recommended: lazy connect, cached last outcome.* No goroutine: the first call connects; every call records
     its outcome; `Peer.Available()` returns the last outcome (unknown before the first call, reported as
     "try"), never blocking. Cost: the first call after a peer restarts pays one failed attempt; callers that want
     certainty call `Probe`. Test: `TestAvailableTracksLastOutcome` (unknown, then true after success, false after
     `ErrUnavailable`, true again after recovery), and no goroutine left behind (`runtime.NumGoroutine` before
     `New` and after `Close`; no new dependency).
  2. *A background monitor per peer* (probe every N seconds, `Available()` from it). Cost: a goroutine and a timer
     per peer per process, idle traffic to recall, and a test surface the race rule must cover. Test:
     `TestMonitorUpdatesAvailability` under `-race -count=50`.
  3. *Lazy connect only; no `Available()`.* Cost: callers either call `Probe` (one round trip per handler) or just
     call and handle `ErrUnavailable`; brainstorm's pattern changes shape. Test: none beyond PA5.

### Consequences per consumer

| Consumer | From | To |
| :--- | :--- | :--- |
| brainstorm | `SaveToRecall` ×13, `AggregateSessionFromRecall` ×12, `RecallEnabled` ×14, `WaitForRecallServer` | `save_to_recall` / `get` / `list` calls by name; `Configured` plus PA4's check *(2026-12-28: `Available()` with `Options.RetryAfter` set, so a false answer reverts to "try" after the caller's chosen time, PA36)*; the `IsOrchestratorOwned` gate goes; the `run_pipeline` call (a tool recall does not have) is fixed or removed in brainstorm's record |
| go-modernizer | `SearchScoped`, `SearchAndFetch`, `BatchGet`, `SaveToRecallWithNamespace`; `SocraticClient.Analyze` | `search`, `get`, `save_to_recall` on recall; `socratic_thinker` on socratic-thinker |
| socratic-thinker | `SaveToRecall`, `CallDatabaseTool("search")` | `save_to_recall`, `search` |
| magicdev | `CallDatabaseToolE("list", "save_to_recall")`, `FetchKeys`, `SearchAndFetch`, `SearchMetadata` | `list`, `save_to_recall`, `get`, `search` |
| evolve-plan | `CallDatabaseToolE("search")`, `SaveToRecallWithNamespace` | `search`, `save_to_recall` |
| magictools | none after its 0062 | none; it may adopt `peer` later in its own record if a use returns |
| mcp-server-recall | provider only | unchanged; its contract is its tools |
| mcplib | `RecallClient`, `SocraticClient` | unchanged; retire with their last caller, in a record of their own if the owner wants one |

Each consumer migrates in its own small record; the on-hold servers wait for the owner's word. *(2026-12-28: in
that record each caller first declares its peers in its `mcp-identity.json`, 0030 S2 and S29, and names them in its
own code when it calls `Set.Peer`.)*

## Consequences

* Good, because a peer's tools are called as published, so a new recall tool needs no library release.
* Good, because one tested connection path replaces two bespoke clients and five call styles, in both eras.
* Good, because every call is bounded by the caller's context and no hidden queue drops writes.
* Neutral, because callers decode results into their own types, as their tool's schema says.
* Bad, because callers lose mcplib's convenience wrappers and write a few more lines per call.
* Bad, because a caller that relied on fire-and-forget writes must write its own worker (PA14).
* Bad, because tool names become strings at the call site; a typo is a runtime `PA8` error, not a compile error.
* Bad (added 2026-12-28), because peer names are strings too: a name the caller's declaration does not list is a
  runtime `ErrUndeclared`, not a compile error (PA16).
* Good (added 2026-12-28), because go-mcp-lib's `peer` holds no peer name, so a new peer or a renamed server needs no
  go-mcp-lib release (0030 S31).

## Confirmation

Confirmed when every decided row's test exists and passes, each seen to fail on its plant in the paired PLAN, the
concurrency tests pass `-race -count=50` with `GOMAXPROCS=2`, the layout gate refuses a planted `mcp` → `peer`
import, and PA4 is ruled and recorded as a row. *(2026-12-28: and PA29, PA30, PA31 and PA32 too, each ruled and
recorded as a decided row with its test and plant, and 0030's S33 and S34 ruled; done 2026-12-28 (final). And, from the post-acceptance review, PA33 to PA38 each with its test passing and its plant (PP27 to PP31, and PP20 in its barrier form) caught; `TestConcurrentSessionMissingOneReconnect` and `TestSetCloseParallel` under `-race -count=50`.)* The paired plan is
[0031-PLAN-call-peer-server-tools-directly-through-go-mcp-lib.md](0031-PLAN-call-peer-server-tools-directly-through-go-mcp-lib.md).

## Pros and Cons of the Options

### A generic peer package: name a peer by `ServerID`, call its tools by name, decode structured results

*Re-grounded 2026-12-28: a peer is named by its consumer-declared name (0030 S2).*

* Good, because it is what the owner described, and it follows recall's run-time tool set.
* Good, because it reuses the tested runtime client and transport.
* Bad, because tool names and arguments are not compile-checked.

### Typed per-peer clients in go-mcp-lib (a `recall` package with `Search`, `Save`, …)

* Good, because call sites are typed.
* Bad, because it is the design the owner is retiring, and `fleet/recall` already failed as one.
* Bad, because every recall tool change becomes a go-mcp-lib release.

### No library support: each server builds an `mcp.Client` and transport itself from 0030's endpoint

* Good, because go-mcp-lib adds nothing.
* Bad, because connection, failure and decoding logic is written five times and drifts, as the URL readers did.

### Generated per-peer stubs from each peer's published tool schemas

* Good, because call sites are typed and generated, not hand-written.
* Bad, because recall's tools and enums change at run time; stubs fixed at build time disagree with the live peer.
* Bad, because it needs a schema export step in every provider before any caller can build.

## More Information

* Read-only grounding on 2026-12-27; no binary, service or configuration file was run.
* Depends on [0030-MADR-define-a-canonical-server-identity-and-peer-endpoint-schema.md](0030-MADR-define-a-canonical-server-identity-and-peer-endpoint-schema.md).
* Related elsewhere: mcp-server-recall `0018-MADR-serve-http-endpoints-on-api.md`; mcp-server-magictools
  `0062-MADR-remove-recall-from-magictools.md` and `0056-MADR-remove-the-execute-pipeline-and-dag-orchestration.md`
  (D18).

## Open rows across 0030 and 0031

*2026-12-28 (final): all seven rows below are ruled by the owner; the ruling is the first line of each row, and the options are kept as history. No row is open.*

*Added 2026-12-28 (later). The same list closes both records, so the owner gets one prompt. Seven rows: S33 and S34
in [0030-MADR-define-a-canonical-server-identity-and-peer-endpoint-schema.md](0030-MADR-define-a-canonical-server-identity-and-peer-endpoint-schema.md);
PA4, PA29, PA30, PA31 and PA32 in
[0031-MADR-call-peer-server-tools-directly-through-go-mcp-lib.md](0031-MADR-call-peer-server-tools-directly-through-go-mcp-lib.md).
Options are recommended first, each with its cost and its test. S33, S34 and PA29 to PA32 come from the 2026-12-27
record review, re-grounded on the S2 and S7 rulings; the owner has not ruled on any of them.*

**0030 S33: `selfEnv` declared but unset, and a provider with two doors.** *Ruled 2026-12-28: option 1, "Optional self, recall adds /internal (Recommended)".* recall's CLI reads `MCP_REC_URL` and
appends `/internal` (mcp-server-recall `cmd/mcp-server-recall/export.go:83`, 0018 A8); recall's server listens on
its own port setting, not on that variable (`internal/config/config.go:316`); socratic-thinker reads its own
`MCP_SOC_URL`.

1. *Recommended: optional, one self endpoint.* Unset: `Load` succeeds, `Self()` reports not set, `Unset()` lists the
   variable. recall's CLI derives `/internal` from `Self()` in recall's own code, as today, and refuses in its own
   words when unset. Cost: no schema change, one test; a recall command run without the variable fails in recall,
   not in `Load`. Test: `TestLoadUnsetSelfAbsent`.
2. *`self` as `{ "env", "required" }`, mirroring a peer.* Required and unset fails `Load`. Cost: one more object and
   two tests; recall's server serves without the variable, so it could not set `required`, and the flag helps only a
   CLI-only binary. Test: `TestLoadUnsetRequiredSelfRefused`.
3. *`self` as a list of doors, each `{ "path", "env", "required" }`.* recall declares `/api` and `/api/internal`
   under two variables. Cost: a new operator variable for recall beside the two the owner kept, a schema array and a
   recall CLI change, for the one server with two doors. Test: `TestLoadSelfDoors`.

**0030 S34: peer variables inherited through magictools.** *Ruled 2026-12-28: option 1, "Strip by pattern (Recommended)".* magictools' children inherit its environment before
their `servers[].env` (0030 facts, "magictools pushes the values"); 0030 S18 leaves generic inheritance to
magictools (0062 RC13); go-mcp-lib has no list of names to strip (0030 S2).

1. *Recommended: strip by the pattern.* go-mcp-lib exports `identity.IsPeerVariable` (the pattern
   `^MCP_[A-Z0-9_]+_URL$`, no names); magictools removes every inherited variable it matches before applying each
   child's `servers[].env`, in its 0062 amendment. Cost: one function and one test here, one filter and its test in
   magictools; an operator who set a peer variable once on magictools sets it per child, which ruling 3 already asks;
   a non-fleet child that expects an inherited `MCP_…_URL` loses it. Test: `TestIsPeerVariable` here; magictools'
   own.
2. *magictools strips `MCP_REC_URL` and `MCP_SOC_URL` by name.* go-mcp-lib unchanged. Cost: a name list in magictools
   that misses any variable a consumer declares later, the list the owner ruled out, moved. Test: magictools' own.
3. *No stripping (0030 S18 and 0062 RC13 as written).* Cost: a peer variable in magictools' own environment (an IDE entry,
   an old service definition) reaches every child and turns optional peers on without their own configuration, the
   push the owner ruled out, by inheritance. Test: none.

**0031 PA4: connection lifecycle and readiness** *(ruled 2026-12-28: option 1, "Connect on first call (Recommended)")* (re-grounded on 0030 S7: an unset optional peer is never available; a
required peer cannot be unset, because `Load` fails). mcplib's background loop makes `RecallEnabled()` a free check
that fourteen brainstorm handlers make.

1. *Recommended: lazy connect, cached last outcome.* No goroutine; the first call connects; every call records its
   outcome; `Peer.Available()` returns the last one (unknown before the first call, reported as "try") and never
   blocks. Cost: the first call after a peer restart pays one failed attempt; callers wanting certainty call `Probe`.
   Test: `TestAvailableTracksLastOutcome` (unknown, true, false after `ErrUnavailable`, true after recovery; no
   goroutine left after `Close`).
2. *A background monitor per peer.* Cost: a goroutine and a timer per peer per process, idle traffic to recall, and a
   race-test surface. Test: `TestMonitorUpdatesAvailability` under `-race -count=50`.
3. *Lazy connect only, no `Available()`.* Cost: callers call `Probe` (one round trip per handler) or call and handle
   `ErrUnavailable`; brainstorm's pattern changes shape. Test: none beyond PA5.

**0031 PA29: a legacy session made stale by a peer restart.** *Ruled 2026-12-28: option 1, "Reconnect + resend once (Recommended)".* go-sdk v1.9.1 returns `ErrSessionMissing` when a
request carrying a session id is answered HTTP 404 (go-sdk `mcp/streamable.go:2839-2843`); the 404 means the peer
never dispatched that request.

1. *Recommended: one reconnect and one resend on `ErrSessionMissing` only.* The session is discarded, one new
   connection is made and the same request is sent once more; every other failure follows PA5 (no retry). Cost: one
   code path and a test with a restarted legacy fixture; safe for writes because the first request reached no
   handler. Test: `TestLegacySessionMissingResendsOnce` (the fixture counts one dispatched call; a second 404 returns
   `ErrUnavailable`).
2. *No resend.* `ErrUnavailable`, the session discarded, the caller retries. Cost: after each recall restart every
   legacy caller's next call fails, and a write is lost unless the caller retries. Test:
   `TestLegacySessionMissingUnavailable`.
3. *One resend on any transport failure.* Cost: can double a non-idempotent `save_to_recall` when the failure came
   after dispatch, which PA5 forbids. Test: `TestResendOnceOnFailure`.

**0031 PA30: where closing a session runs.** *Ruled 2026-12-28: option 1, "Off the call path, in parallel (Recommended)".* A session's close is bounded by `shutdownLimit`, 5 s, in record 0029's
uncommitted Phase 3 tree (`mcp/client.go:407-419`, `mcp/subscriptions.go:20`); a legacy close sends `DELETE`.

1. *Recommended: off the call path, `Set.Close` in parallel.* A session discarded by PA5 or PA29 closes in a
   goroutine under the runtime's bound; `Set.Close` closes every peer at once, waits for those and for any off-path
   closes, and returns the joined errors; nothing outlives `Set.Close`. Cost: goroutines under the repeat-race rule,
   two tests. Tests: `TestDiscardClosesOffPath` (the failing call returns before a stalled close ends);
   `TestSetCloseParallel` (two stalled peers finish within one bound; the goroutine count returns to its baseline).
2. *On the call path; `Set.Close` in sequence.* Cost: a failed call can return up to 5 s after its error, and
   `Set.Close` takes up to 5 s per peer. Test: `TestSetCloseSequential`.
3. *Discarded sessions are not closed; `Set.Close` in parallel.* Cost: a legacy peer keeps an orphan session until
   its own expiry, with no `DELETE`. Test: `TestDiscardDoesNotClose`.

**0031 PA31: unknown members in a decoded result.** *Ruled 2026-12-28: option 3, "Caller chooses per call" (not the recommended option); the API is designed in "PA31, the design" above.* PA9 says "strict decoder", but `codec.Unmarshal` calls JSON v2
`json.Unmarshal` without `RejectUnknownMembers` (`codec/v2.go:45-50`): an unknown member is skipped, a duplicate
member is refused (`ValidateRaw`), and names match by exact case.

1. *Recommended: tolerant, stated.* `CallToolAs` skips unknown members and refuses duplicates and type mismatches,
   as `codec.Unmarshal` does today, so a peer adds a result field without breaking callers, which suits recall's
   run-time tool set. Cost: a caller's misspelt field decodes as zero; its own tests catch that. Tests:
   `TestCallToolAsUnknownField` (skipped, decode succeeds); `TestCallToolAsDuplicateMember` (refused).
2. *Strict.* An unknown member is refused. Cost: every field a peer adds breaks every caller until each updates its
   type, a lockstep release across the fleet. Test: `TestCallToolAsUnknownField` (refused).
3. *The caller's choice.* Tolerant by default, a `peer.Strict()` call option. Cost: a wider API and both tests.
   Test: both subtests.

**0031 PA32: recall's per-door `serverInfo` names under PA11.** *Ruled 2026-12-28: option 1, "Keep check exact; recall fixes its names (Recommended)".* recall reports `mcp-server-recall-readonly` on
`/api` and `mcp-server-recall-internal` on `/api/internal` (`cmd/mcp-server-recall/serve.go:272-284`); its
consumers declare the peer `mcp-server-recall` (0030 S2: a server's name is its repository name).

1. *Recommended: PA11 stays exact; recall reports its declared name on every door.* recall's own adoption record
   makes `serverInfo.name` `mcp-server-recall` on each door (a door may differ in `title`), and the rollout adopts
   recall before its callers (0030 PLAN rollout order 3, callers 4 and 5). Cost: a change in recall's on-hold record;
   a caller that adopts first sees one diagnostic per session until then. Test: `TestServerInfoMismatchDiagnostic`
   unchanged.
2. *PA11 accepts the declared name or the declared name plus `-` and a suffix.* Cost: a naming rule in go-mcp-lib
   that guesses fleet suffixes; a real mismatch such as `mcp-server-recall-old` passes. Test:
   `TestServerInfoSuffixAccepted`.
3. *Drop PA11.* Cost: a variable pointing at the wrong server (`MCP_REC_URL` at socratic-thinker's port) shows only
   as PA8 unknown-tool errors. Test: none.
