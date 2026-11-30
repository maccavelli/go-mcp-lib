# Tasks extension spike

Date: 2026-11-30

Status: complete. Recommendation: implement server-side tasks in v0.2.0. No
decision is recorded here.

## Finding

go-mcp-lib v0.1.0 omits the MCP Tasks extension (`io.modelcontextprotocol/tasks`).
The 0016 decision record has no row for it; the conformance run marked its 10
scenarios not applicable because the library does not advertise tasks. That
omission happened by default, not by decision.

The main host now supports the extension. The installed Claude Code CLI
(2.1.332) contains the extension identifier and its methods. Its switch is an
opt-out (`CLAUDE_CODE_DISABLE_MCP_TASKS`), which indicates tasks are on by
default. go-sdk does not implement the extension in v1.8.0 or v1.9.0-pre.1, so
go-mcp-lib would have to own the implementation.

## Method and limits

- Read the official extension overview and the ext-tasks repository README.
- Read the community-maintained extension support matrix.
- Read go-sdk issue 626 and searched the cached go-sdk v1.8.0 and v1.9.0-pre.1
  sources.
- Searched the installed Claude Code binary (version 2.1.332) for the
  extension identifier, method names and environment switches.
- Grepped the first consumers' sources for long-running tools.
- Nothing was built or run against a host. Whether Claude Code actually sends
  the capability on each request was not observed on the wire; that is step 1
  of the recommendation.

## The extension

| Aspect | What the sources say |
| :--- | :--- |
| Identity | `io.modelcontextprotocol/tasks`, stable version `2026-07-28` (ext-tasks README), based on SEP-2663. It replaces the experimental core tasks of 2025-11-25 |
| Schema | `schema/2026-07-28/schema.ts` and `schema.json` in the ext-tasks repository: an input the generator can pin, like the core schema |
| Negotiation | The client declares the extension in the per-request `clientCapabilities.extensions`; the server advertises it in `server/discover`. A server must never return a task to a client that did not declare it, so synchronous behavior is the fallback |
| Creation | For a supported request (for example `tools/call`), the server may return `CreateTaskResult` (`resultType: "task"`), carrying `taskId`, initial status, `ttlMs` and `pollIntervalMs`. The task is durably created before the response is sent |
| Methods | `tasks/get` (poll; terminal states carry `result` or `error`), `tasks/update` (`inputResponses` for an `input_required` task), `tasks/cancel` (cooperative), and `notifications/tasks` (optional push through `subscriptions/listen`) |
| States | `working`, `input_required`, `completed`, `failed`, `cancelled`; the last three are terminal |
| Server is in charge | The server decides per request whether to create a task; clients opt in once |

## Who supports it

| Party | Evidence | Status |
| :--- | :--- | :--- |
| Claude Code CLI 2.1.332 (installed) | The binary contains `io.modelcontextprotocol/tasks`, `tasks/get`, `tasks/update`, `pollIntervalMs`, and the switches `CLAUDE_CODE_DISABLE_MCP_TASKS` and `CLAUDE_CODE_DISABLE_MCP_TASK_BACKGROUND` | Supported, apparently on by default (opt-out). Third-party reports date a public beta to 2.1.304 |
| Official extension matrix | Its Tasks column is empty for every client, including Claude Code | Community-maintained; it lags the installed CLI |
| go-sdk | Issue 626 is open, with no milestone. It targets the old experimental design; SEP-2663 appears only in community proposals. Neither v1.8.0 nor v1.9.0-pre.1 contains the methods | Not implemented. go-mcp-lib must own it |
| Other SDKs | The C# SDK documents a Tasks extension package that requires 2026-07-28 | A reference implementation exists |

## What v0.1.0 gives up

- **Calls that outlive their connection.** A long tool call holds its request
  open for its whole run. The 2026-07-28 core removed SSE resumability, so a
  dropped HTTP stream loses the in-flight result and the client must re-issue
  the call. That is risky for non-idempotent work.
- **Host timeouts.** A call that runs longer than the client's tool-call
  timeout fails.
- **Durable progress, cancellation and input.** v0.1.0 cannot report status
  after a reconnect, cancel by handle, or take input in the middle of a task.
  Multi-round-trip input exists, but it is scoped to a single request.

v0.1.0 keeps in-call progress, in-call cancellation and multi-round-trip input.
Over stdio, a lost connection usually means the process is gone too, so tasks
matter most on HTTP.

## Exposure in the first consumers

| Consumer | Long-running candidates | Transport | Exposure |
| :--- | :--- | :--- | :--- |
| duckduckgo | none (short searches) | stdio | None |
| recall | `ingest_files`, `export_records`, `import_records`, `reload_cache` (called by the CLI and fleet servers) | stdio and HTTP | Medium: bulk operations over HTTP are where a lost result matters |
| magictools | `execute_pipeline` orchestrations, server sync | stdio and HTTP service mode | High: multi-step pipelines that run long, with the host as the client |

None of them has tasks today on mcplib and go-sdk v1.6.1, so adopting v0.1.0
is not a regression.

## Recommendation (for a decision record)

1. **Wire check first.** Point a scratch Claude Code session at a scratch
   go-mcp-lib server that logs per-request `clientCapabilities`. Confirm that
   `io.modelcontextprotocol/tasks` arrives, and which states and fields the
   host actually renders.
2. **Server-side tasks in v0.2.0**, as new rows in the 0016 record or a new
   record:
   - generated types from the pinned ext-tasks `2026-07-28` schema;
   - an opt-in registration option per tool (for example "may run as task");
   - a bounded task store with `ttlMs` and expiry, unguessable task IDs bound
     to the requesting principal (as `StateSealer` binds `requestState`), and
     an exact `result` and `error` on terminal states;
   - `tasks/get`, `tasks/update` (reusing the existing input-request
     plumbing), cooperative `tasks/cancel`, and optional `notifications/tasks`;
   - the synchronous fallback whenever the client does not declare the
     extension.
3. **Client side later.** magictools would need it to proxy tasks from
   downstream servers, and only once downstreams adopt tasks. Polling with
   `pollIntervalMs`, `tasks/update` and persisted task IDs.
4. **Conformance.** Bring the 10 `tasks-*` scenarios into scope once tasks are
   advertised.

## Sources

- [MCP Tasks extension overview](https://modelcontextprotocol.io/extensions/tasks/overview)
- [ext-tasks repository](https://github.com/modelcontextprotocol/ext-tasks)
- [SEP-2663 Tasks extension](https://modelcontextprotocol.io/seps/2663-tasks-extension)
- [Extension support matrix](https://modelcontextprotocol.io/extensions/client-matrix)
- [go-sdk issue 626](https://github.com/modelcontextprotocol/go-sdk/issues/626)
- [Report: Claude Code MCP Tasks public beta](https://www.developersdigest.tech/blog/claude-code-mcp-tasks-elicitations-long-running-tools-2026)
- [C# SDK Tasks concepts](https://csharp.sdk.modelcontextprotocol.io/v2/concepts/tasks/tasks.html)
