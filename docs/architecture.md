# Architecture

`go-mcp-lib` supplies owned Go APIs for MCP servers and clients around the pinned
upstream SDK. Public library packages are organized by capability. The runtime
module and the independent maintainer generator module each require Go 1.27;
the prepared toolchain and dependency versions are pinned in
[`tools/versions.json`](../tools/versions.json).

## Packages and modules

```text
go.mod                         runtime module; no Go files at the repository root
mcp/                           owned server/client runtime, sessions and registrations
  internal/sdkbridge/          private SDK value conversions for the runtime
transport/                     opaque connection constructors for both protocol eras
internal/transporthandle/      private shared transport ownership and single-use claim
internal/contracttest/         independent SDK-free consumer modules and contract fixtures
codec/                         independent strict raw-JSON API
protocol/                      generated wire data, codecs, schema and contract inventories
internal/validation/           shared schema validation and its colocated fixtures/tests
schema/                        immutable schema input, mappings, semantics and generation profile
cmd/mcpgen/                    independent standard-library-only maintainer module
  internal/                    acquisition, model, emitter, audit and publication mechanisms
scripts/                       Python local validation and qualification owners
tools/                         pinned tool metadata, test inventories and retained reviews
docs/                          decisions, execution records, reports and task guides
```

Consumers import `github.com/maccavelli/go-mcp-lib/mcp`, `/transport`, `/codec` or `/protocol`
for the capability they need. The module root has no compatibility facade.
The generator under `cmd/mcpgen/` is executable maintainer tooling, separate
from the library's imports and dependency graph. The fleet helpers that servers
used from `mcplib` (recall client, diagnostics, orchestrator, stdio) live in
`mcp-server-magictools`, in the module
`github.com/maccavelli/mcp-server-magictools/fleet` from `fleet/v0.2.0`; see the
[mcplib migration guide](guides/migrate-from-mcplib.md).

## Dependency direction

The `mcp` package owns client/server handles, connection/session state, typed
tool/resource/prompt registration, middleware and transport handles. Package
private interfaces keep those runtime seams cohesive. It imports the generated
protocol, shared validation and its private SDK bridge. SDK runtime objects
remain behind owned APIs; generated data aliases have a separately audited
allowed SDK data-type closure.

`protocol` also imports shared validation, so validation lives at root
`internal/validation/`. Its corpus stays beside its tests. The independent
`codec` and `protocol` capabilities do not import the runtime or its private
bridge. The bridge does not import its owning runtime. Go's internal-package
rule prevents unrelated sibling packages from importing the bridge. Library
packages do not import command tooling.

The fleet module requires this repository's root module and is never imported
or required by it: the layout gate rejects a core import of the fleet module,
at its former path here or its path in `mcp-server-magictools`, in production
and test files alike, and a `require` of either in any `go.mod` here. Fleet
policy therefore stays out of the core's dependency closure. The layout gate
admits exactly two modules: root and `cmd/mcpgen`.

`transport` and `mcp` share an opaque handle through
`internal/transporthandle`; neither public package imports the other. A handle
retains the original SDK transport/connection and permits one connection claim,
including across value copies. Public constructors supply in-memory, stdio,
reader/writer, child-process and Streamable HTTP client handles; the server side
assembles an HTTP handler from the runtime. The public handle has no SDK
extraction method. An HTTP 5xx answer is classified `ErrTransport`.

`transport.Stdio` serves over the process's standard streams.
`transport.StdioStreams(in, out, limits)` is the same transport over two caller-supplied files, for a process
that has moved the `os.Stdout` variable: `in` is closed at termination, `out` is left open with its descriptor
state restored, and closing the session unblocks a read pending on `in`.

`transport.Command(cmd, limits)` runs an MCP server as a child process over its
standard streams; the transport owns `cmd.Stdin` and `cmd.Stdout`, which must be
unset. A child that cannot start fails `Connect` with `transport.ErrExec`.
`cmd.Stderr` is the caller's stderr hook and is drained before a failing call
returns. Closing runs the shutdown sequence: close stdin, wait the grace period,
send SIGTERM (`TerminateProcess` on Windows), wait again, then kill and always
reap. `cmd.WaitDelay` is the grace period; zero selects five seconds. A child
that exits without a local close interrupts in-flight calls with
`ErrInterrupted`, exit status in the cause chain. The transport never restarts
a child. `ConnectWithOptions` closes the transport when it fails.

The library is dual-era. MCP 2026-07-28 (modern, stateless) and
2025-11-25-and-earlier (legacy, session-based) peers are supported on both
client and server, over stdio and Streamable HTTP. `ProtocolVersions` on
`ServerOptions` and `ClientOptions` narrows the served set and never widens
it; it must include the modern revision. A client probes with `server/discover`
and falls back to the legacy `initialize` handshake as the specification
defines. On stream transports the probe is bounded by `DiscoverTimeout`
(`ClientOptions`, overridable per connection through `ConnectOptions` and
`ConnectWithOptions`), and a silent peer is treated as legacy; HTTP probes are
bounded by the caller's context and HTTP client. The wire policy is era-aware:
each connection negotiates an era and frames are checked against it, with the
strict modern policy applied where no era is negotiated. On HTTP, a server-side
dispatcher routes each request by its `MCP-Protocol-Version` header or
`_meta` protocol version to the stateless modern handler or the legacy
session handler; `HTTPServerOptions.LegacySessionTimeout` bounds idle legacy
sessions (default 30 minutes). A server narrowed to modern revisions answers a
legacy `initialize` with an error naming its versions. `ClientSession.Probe`
checks liveness in the session's era: `server/discover` on a modern session,
ping on a legacy one. There is no public `Ping` on either session type.
`ServerOptions.DeclareTools`, `DeclarePrompts` and `DeclareResources` declare
a capability before registration so its list method answers an empty set.
`ServerOptions.Initialized` runs once per session when the handshake is done: at
`notifications/initialized` on a legacy session, and before the first request of a 2026-07-28 stream connection
(never on stateless modern HTTP). `Server.NotifyToolsChanged` sends the tool list-changed notification to
legacy sessions and modern listens that asked for tool changes, without changing the list; with no tool registered it does nothing. The
go-sdk v1.6.1 legacy peer is retained as `.txt` fixtures under
`internal/contracttest/legacypeer/` for cross-era tests.

One receiving bridge takes a fresh operation snapshot. Trusted observation
wraps mandatory validation/capability checks, authorization, admission, user
middleware and SDK dispatch. Final output validation also covers transformed
and short-circuit results. Configuration snapshots are detached; rejected
declarations leave registration/output state available for corrected retry.
Classified public errors have bounded sanitized messages and private causes.
Application response caching is disabled at both SDK-facing boundaries.
Keys registered with `Server.RedactMeta` are removed from a message's params
`_meta` before trusted observation and every other layer, and reach only the
handlers, through `mcp.RedactedMeta`.

A handler panic is always recovered: a tool call returns an `isError` result,
any other method returns -32603. Invalid tool input becomes an `isError` result
with a bounded message; a malformed request is -32602. An outbound result over
the size limit is -32603 for that request id and the connection survives.
`tools/list` is deterministic and `Server.RemoveTools` withdraws tools by name.
`TextResult`, `JSONResult` and `ErrorResult` build complete tool results.
`ServerOptions.Diagnostics` and `ClientOptions.Diagnostics` receive private
`Diagnostic` events (for example `DiagnosticToolPanic`) that never reach the
peer. The client delivers `structuredContent` as the exact bytes the peer sent,
and delivers a foreign tool's schema as sent with a diagnostic; over HTTP a tool
whose `x-mcp-header` annotations are invalid is excluded.

Owned input callbacks use `InputHandler` over generated request/response
envelopes for sampling, roots and elicitation. The private bridge validates
canonical inputs before using the SDK's public map codecs; SDK automatic
fulfillment is disabled. Bounded owned fulfillment preserves request state and
rejects mismatched response variants and blind retries after terminal errors.
The pinned roots decoder needs a detached empty-params projection for a valid
omitted params field; explicit null still rejects.

A server's state-only `RequireInput` reaches modern clients as input-required.
The library client retries immediately, echoing `requestState` byte-exact; a
round with new state counts as progress within the 10-call cap. On legacy
sessions it is a single typed error. `StateSealer` (`NewStateSealer`,
`SealState`, `OpenState`) seals handler state with AES-256-GCM under
HKDF-derived keys, bound to method, params digest and principal, with key
rotation; failures are `ErrStateInvalid`, `ErrStateMismatch`,
`ErrStateExpired` and `ErrStateOversized`. `CallToolWithParams` omits an absent
`arguments` field rather than sending null or `{}`.

Unit tests and external consumer tests live with their owning packages. The
generator module retains its own integration tests and fixtures. Root-module
test selection does not traverse the nested generator module; the local runner
selects both modules explicitly and reconciles results against the reviewed test
inventory, whose module keys `make inventory-check` holds to the gated modules.

## Generation and local validation

The generator renders into a complete scratch candidate and compiles source
and tests for Darwin/arm64, Linux/amd64 and Windows/amd64 across both modules.
Ownership manifests and retained reviews identify generated output by hash.
Publication verifies ownership under an exclusive lock, journals replacements
and installs the manifest last. Recovery verifies the journal and current bytes
before completing or restoring. Per-file replacement is not a multi-file atomic
transaction. See the [generation and recovery guide](guides/generate-protocol.md).

The Makefile is a thin interface to Python check owners. `make pre-add-check`
runs readonly formatting, standalone vet, fresh tests with complete result
accounting, and pinned lint across both modules; `MODULE=runtime` or
`generator` selects one, and `all` is the default. `make lint` runs the two
complementary analysis owners: golangci-lint and standalone Revive for
documentation/naming, including generated files. Combined goals share each
matching leaf once per invocation. Layout and dependency checks reuse the
runtime's package-inventory query rather than run a second Go source scan.

`make generate-check` (also `build-check`) invokes the actual CLI's readonly
candidate check. `make docs-check` combines record/link and Markdown checks.
`make gate-selftest` exercises the checkers against broken scratch inputs.
`make setup-network` explicitly prepares pinned tools/dependencies; ordinary
checks run offline. `make coverage-check` measures every module cross-package
(`-coverpkg=./...`) and fails when any package or module total is below 80%.
Heavy Make targets, including `coverage-check`, run on the session host through
the shared `run-heavy` queue rather than a fleet-host selection. Native Windows/amd64, Darwin/arm64 and physical Linux/amd64
qualification is the three-host set; WSL is deferred (0022-MADR-make-wsl-linux-preflight-role-non-required.md). Ordinary builds and tests force CGO off;
CGO is enabled only for separately queued race tests on an eligible host.

## Qualified validation profile

The canonical adapter accepts the complete Draft 2020-12 dialect and resolves
references exclusively through immutable registered snapshots. The compilation
cache holds one entry per caller identity. Each entry's key binds the profile
version, canonical URI, schema bytes and a registry digest kept with the
registry, recomputed with a registration generation on every registration; a
lookup reads no registered body. Changed schema bytes or a later registration
compile again and replace that identity's entry in place; a handle already held
keeps working. Registry and compilation retention are bounded, compilations
counted per identity; concurrent first compilations share one immutable result.
Missing compiled handles reject. Generated protocol bindings keep a memo of one
compilation per binding pointer, stored with the registry generation read
before it was compiled; a repeated message whose entry's generation equals the
adapter's validates with that compilation, so it neither hashes nor locks, and
a later registration makes the next message compile again. A failed
compilation is not kept.

Application `format` and content keywords remain annotations. Only the exact
reviewed protocol input activates mandatory URI, RFC 6570 template and canonical
base64 assertions at its schema locations. `Root.uri` requires an absolute file
URI starting with `file://`. Templates accept the pinned parser's complete
grammar, including relative
templates and all operators; runtime declarations additionally require presence.
No URI check grants access or fetches resources.

Pattern support is the scalar-Unicode common subset of ECMA and Go RE2: literals,
character classes, anchors, ordinary/noncapturing groups, alternation and bounded
or unbounded repetition. Dot excludes LF, CR, U+2028 and U+2029, matching ECMA's
default [line-terminator rule](https://tc39.es/ecma262/multipage/text-processing.html#sec-compileatom).
Engine flags, lookaround, backreferences, Unicode
and whitespace escapes, POSIX classes and Go-specific escapes are unqualified
and rejected with schema pointers. Custom dialects and unknown required
vocabularies reject; optional unknown vocabularies remain annotations. This is
not a claim of unrestricted ECMA regex support.

The fixture ledger reconciles all original 421 schema/instance/outcome identities
with the larger vendored corpus. Tests separately report the custom-dialect
cases outside this profile; compilation failures never count as successful
instance validation. The 36 original URI/template cases exercise the production
semantic checkers; other vendored formats exercise annotation behavior.

Owned codecs preserve exact raw numbers, field presence, unknown members and
native JSON v2 semantics, except that `Marshal` applies legacy `omitempty`
semantics so SDK-aliased structs omit zero optional fields (for example progress
`total`). Differential tests exercise actual SDK legacy hooks.
The pinned SDK's dynamic `any` decoding can round large numbers; a passing owned
codec differential does not establish lossless SDK transport behavior. R5 and
the guarded transport stages have separate live-boundary obligations; runtime
dispatch evidence does not qualify outer raw-frame handling.

## Completion status

The [framework PLAN](decisions/0002-PLAN-build-schema-driven-mcp-framework.md)
records qualification by phase. R1–R5 prerequisite repairs are qualified,
including runtime integration and the independent public consumer. Guarded
transports and dual-era interoperability are implemented; the
[adoption PLAN](decisions/0016-PLAN-adopt-go-mcp-lib-in-first-fleet-consumers.md)
records their qualification by phase.
Complete conformance, preflight receipts and security integration remain later
work; passing the local foundation does not establish those unfinished exits.
The first consumer is `mcp-server-magictools`. Its stdio, Streamable HTTP
JSON/SSE, downstream clients and application helpers require a compatibility
assessment and migration. This documentation does not establish that
application as ready for transport adoption or provide a tagged release.
Operator host configuration, skills and global Git hooks are maintained outside
the repository. Upstream-forge configuration is outside this local Make scope.
