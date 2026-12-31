# Migrate from mcplib

Symbol map for the `mcplib` helpers that duckduckgo, recall and magictools use.
Core names are in `github.com/maccavelli/go-mcp-lib/mcp` and `/transport`. Fleet
names (rows marked "fleet") are in the module
`github.com/maccavelli/mcp-server-magictools/fleet`, at `fleet/v0.2.0` or later,
which needs its own `require`; that module left this repository, whose last
fleet tag is `fleet/v0.1.0`. Check any signature with `go doc` before relying on
it.

| mcplib | Replacement | Note |
| :--- | :--- | :--- |
| `NewMCPServer`, `MCPServer.Serve` | `mcp.NewServer`, `Server.Run(ctx, transport.Stdio())` | `Run` returns nil when the client closes stdin. |
| `HardenedAddTool`, `HardenedAddSimpleTool` | `mcp.AddTool` | Panic recovery is always on: an `isError` result, plus a `Diagnostic` event. |
| `WithSchemaDerival` | `ToolRegistration.InputSchema` / `OutputSchema` | Nil schemas are inferred; set a schema only to override inference. |
| `WithStackTrace` | `ServerOptions.Diagnostics` | `Diagnostic.Cause` holds the recovered panic value; log it there. |
| `WithSerializedCalls` | none | Guard the handler with your own mutex. |
| `NewStdioPipeline`, `NewEOFDetector`, `NewAutoFlusher`, `NopReadCloser`, `NopWriteCloser` | `transport.Stdio()` | Frames, flushes and closes stdin itself. |
| `NewStdioPipeline` over a saved stdout (the `os.Stdout` variable moved to `os.Stderr`) | `transport.StdioStreams(os.Stdin, realStdout, nil)` | Frames go to the given file only; stdout stays open after the session. |
| go-sdk `ServerOptions.InitializedHandler` | `mcp.ServerOptions.Initialized` | Also runs before the first request of a 2026-07-28 stream connection. Start long work in a goroutine. |
| adding and removing a dummy tool to signal a tool list change | `Server.NotifyToolsChanged()` | Lists and admits no phantom tool; does nothing while no tool is registered. |
| `IsExpectedShutdownErr` | `stdio.ExpectedShutdown` (fleet) | Decides with `errors.Is`; never matches message text. |
| `IsOrchestratorOwned` | `orchestrator.Owned` (fleet) | True only when `MCP_ORCHESTRATOR_OWNED` is exactly `"true"`. |
| `ClassifySuccess`, `InjectSignal`, `OrchestratorSignal` | `orchestrator.Classify`, `Inject`, `Signal` (fleet) | The signal goes in result `_meta` under `orchestrator.MetaKey`, not as an extra text block. |
| signal injection by wrapped handlers | `Server.UseMiddleware(orchestrator.Middleware())` | Install only when `orchestrator.Owned()`. |
| `LogBuffer`, `NewLogBuffer`, `WithBufferSize` | `diagnostics.Buffer`, `diagnostics.NewBuffer(BufferOptions)` (fleet) | Bounded and redacting; use as an `io.Writer` for the log handler. |
| `RegisterDiagnosticTool`, `DiagnosticInput` | `diagnostics.RegisterTool`, `ToolInput`, `ToolOptions` (fleet) | An empty or over-long domain is an error, not a placeholder. |
| `UniversalBaseInput` | `diagnostics.BaseInput` (fleet) | Embed in the input struct; `Session()` reads `session_id`. |
| `NewRecallClient`, `RecallClient` | `recall.New(recall.Options{...})`, `recall.Client` (fleet) | Start `Run(ctx)`; the client holds no global state. |
| `WaitForRecallServer` | `recall.Client.WaitReady(ctx)` | Bound it with the context; `Run` must be active. |
| recall `Save` queue | `recall.Client.Save(ctx, recall.Record{...})` | Synchronous within `ctx`; run it in your own worker to avoid waiting. |
| recall tool calls | `Get`, `List`, `Search`, `Metrics`, `Call` | Return the exact bytes recall sent; `isError` is a `*recall.ToolError`. |
| text and error results | `mcp.TextResult`, `mcp.JSONResult`, `mcp.ErrorResult` | Complete `CallToolResult` values. |
| `StringValue`, `SetupStandardLogging`, `IsOptionalTelemetryField`, `schema.Derive` | no counterpart in core or fleet | Keep a local helper or take the decision in the adoption record. |

Spawning a stdio MCP server as a child is `transport.Command(cmd, limits)`; a
start failure is `transport.ErrExec`, and an unrequested exit is
`transport.ErrInterrupted`. See [architecture.md](../architecture.md).
