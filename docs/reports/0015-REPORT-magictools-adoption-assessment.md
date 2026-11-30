# MagicTools adoption assessment

Date: 2026-11-29

Status: complete — critical path identified; no adoption work authorized

## Finding

`mcp-server-magictools` cannot adopt this library yet, and the blocker is not
only schedule. Stage 7 transports are unqualified and there is no tagged
release. Beyond that, three design mismatches need owner decisions before a
migration can be planned: raw or dynamic tool registration, the modern-only
protocol policy against a legacy downstream fleet, and the removal of `Ping`.

This report records observations from a read-only inspection of both
repositories. It decides nothing, changes no source, and does not authorize
migration. It does not alter the first-consumer ordering recorded in
[0002-PLAN-build-schema-driven-mcp-framework.md](../decisions/0002-PLAN-build-schema-driven-mcp-framework.md).

## Method and limits

- Read this repository's architecture, the PLAN and the existing reports, and the
  runtime signatures under `mcp/` and `transport/`.
- Searched the consumer's Go sources for SDK and `mcplib` usage.
- No test suite, build, generator or consumer binary was run in either
  repository. Every statement about behavior is from source or documentation, not
  from execution.
- This repository's working tree was not clean when inspected: runtime files under
  `mcp/` and `transport/`, `internal/transporthandle/handle.go`, and the MADR and
  PLAN were modified. Observations describe the tree as found, not a commit.

## Consumer profile

- Module on go-sdk v1.6.1, Go 1.26.11 with toolchain 1.27.4. This library
  requires Go 1.27.0 and wraps go-sdk v1.8.0.
- 39 non-test files import the SDK `mcp` package. The most used types are
  `CallToolResult`, `Tool`, `TextContent` and `CallToolRequest`. Proxy-specific
  types are `CallToolParamsRaw` and `MethodHandler`.
- Server: three receiving middlewares (list-tools, call-tool, prompts) implement
  the proxy. Tools are registered dynamically from a static inventory as raw
  `*mcp.Tool` values with untyped handlers. Streamable HTTP runs with an in-memory
  event store for `Last-Event-ID` resumption.
- Client: a custom `DecoderTransport` wraps downstream child-process pipes to cope
  with large or non-newline-delimited streams. The health monitor, lifecycle code
  and the logging keepalive call `Ping`. A `ToolListChangedHandler` is in use.
- A separate dependency, `mcplib`, supplies the recall client, stdio pipeline,
  log buffer, diagnostic tool, `llmprovider`, `wizard` and `logging`. This
  library replaces the SDK-facing core only, not those packages.

## Library state

- Stages 0–6 repairs R1–R5 are qualified, per the PLAN's execution record.
- Stage 7 (guarded stdio, HTTP and SSE transports) is unqualified. The latest
  recorded pass shows server-initiated cancellation failing on both transports,
  and SA15 proposes the SDK repair strategy before another pass.
- Stages 8–10 (quotas and extensions, integrated qualification, release
  candidate) have not started. There are no git tags.
- The SDK pin is unsettled: v1.8.0 today, with a v1.9.0-pre.1 candidate under
  qualification. The generator's version guard binds v1.8.0.

## Gaps against the consumer

| # | Gap | Evidence | Consumer impact |
| :--- | :--- | :--- | :--- |
| G1 | No raw or dynamic tool registration | `AddTool[In, Out]` in `mcp/tools.go` is typed; schemas are inferred or validated before registration; no raw-handler or raw-arguments API was found | The proxy registers arbitrary downstream schemas and forwards raw arguments |
| G2 | Modern-only protocol | Legacy `initialize` rejected; legacy-server compatibility out of scope (MADR 0002) | Downstream servers built on `mcplib` and go-sdk v1.6.1 would not connect |
| G3 | No process-spawning transport | `transport` offers `Stdio`, `IO`, `HTTPClient`, `InMemory`; connection APIs do not launch or reap processes | Child supervision stays in the consumer over `IO`; the custom `DecoderTransport` must be re-homed |
| G4 | `Ping` and keepalive removal | Stage 7 amendment, option A, removes both `Ping` methods and ping-based keepalive in favor of `Discover`, `Wait` and `Err` | Health monitor, lifecycle and logging keepalive need a rewrite |
| G5 | Different middleware model | Owned `UseMiddleware`, `Authorize`, `Admission` in `mcp/middleware.go`; mandatory output validation | The three SDK-typed receiving middlewares need porting; validation of foreign tool results needs a decision |
| G6 | Resumption semantics | Stage 7 step 5: caller-owned reconnection, no event-ID replay | Current `Last-Event-ID` behavior changes |
| G7 | Owned types | Requests and results come from `protocol` | Mechanical churn across about 39 files; content types alias SDK types, so many carry over |
| G8 | SDK and Go version bump | v1.6.1 to v1.8.0 or later; Go 1.26.11 to 1.27.0 | Dependency change; consumer's AGENTS.md requires a MADR naming it |

## Unverified

- Whether a public Streamable HTTP server constructor exists. An
  `http_server.go` exists under `internal/transporthandle`; no public
  constructor was confirmed.
- Server-side logging notifications, `ToolListChanged` client handlers,
  capability and initialized-handler hooks, as used by the consumer.
- Whether `ClientSession.CallToolWithParams` can carry arbitrary argument shapes
  without loss under the owned codec.
- Behavior of any of the above at runtime.

## Critical path

1. Library: resolve SA15, qualify Stage 7, settle the SDK pin, cut a tagged
   pre-v1 release. Nothing in the consumer can depend on an untagged tree.
2. Owner decision on G1: add a raw-handler registration API, or have the
   consumer generate schema-backed registrations. This needs an amendment to
   [0002-MADR-build-schema-driven-mcp-framework.md](../decisions/0002-MADR-build-schema-driven-mcp-framework.md).
3. Owner decision on G2: migrate every downstream server to the modern protocol
   first or in lockstep, or provide a bridge. This is a fleet-wide decision.
4. Consumer preparation, startable now and independent of 1–3: isolate the SDK
   behind an internal adapter, replace `Ping` use, and separate the child-process
   transport from the protocol layer.
5. Consumer migration: a MADR and PLAN pair in the consumer, a dependency MADR
   naming this library, in-memory port first, then real transports, matching the
   sequencing in [architecture.md](../architecture.md#completion-status).

Step 1 is the long pole. Step 2 is the step most likely to change this
library's API.

## Related records

- [0011-REPORT-pre-stage-7-completion-audit.md](0011-REPORT-pre-stage-7-completion-audit.md)
- [0002-REPORT-public-runtime-sdk-forwarding-audit.md](0002-REPORT-public-runtime-sdk-forwarding-audit.md)
- [Runtime import migration guide](../guides/runtime-import-migration.md)
