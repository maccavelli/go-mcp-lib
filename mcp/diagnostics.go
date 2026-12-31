package mcp

import "context"

// Diagnostic is a private, local event the library reports to the
// application through ServerOptions.Diagnostics or ClientOptions.Diagnostics.
// It never reaches the peer. Cause may carry peer data or a panic value and is
// for operators only; Detail is a bounded summary.
type Diagnostic struct {
	// Event names what happened; see the Diagnostic* constants.
	Event string
	// Tool names the tool concerned, when there is one.
	Tool string
	// Detail is a bounded, sanitized description.
	Detail string
	// Cause is the private underlying error or recovered panic value.
	Cause error
}

// Diagnostic events.
const (
	// DiagnosticToolPanic: a tool handler panicked. The client received a
	// sanitized isError result.
	DiagnosticToolPanic = "tool-panic"
	// DiagnosticHandlerPanic: a prompt, resource or completion handler, or
	// middleware, panicked, and the client received a sanitized -32603 error;
	// or ServerOptions.Initialized panicked, and the client received nothing
	// for it: the session stays initialized, and a request that triggered the
	// hook is still served.
	DiagnosticHandlerPanic = "handler-panic"
	// DiagnosticForeignSchema: a peer's tool declares an inputSchema or
	// outputSchema that does not conform to the protocol schema. The tool is
	// delivered with its schemas exactly as sent; callers normalize.
	DiagnosticForeignSchema = "foreign-tool-schema"
	// DiagnosticToolExcluded: a peer's tool was excluded from tools/list
	// because its x-mcp-header annotations violate the specification.
	DiagnosticToolExcluded = "tool-excluded"
)

// diagnose delivers one event to a configured sink; a nil sink drops it. The
// sink runs inside the library's panic-recovery paths, so a panic in the sink
// itself is recovered here and the event is dropped: a faulty sink never ends
// the process, the session or the operation being answered.
func diagnose(ctx context.Context, sink func(context.Context, Diagnostic), event Diagnostic) {
	if sink == nil {
		return
	}
	defer func() { _ = recover() }()
	event.Detail = publicMessage(event.Detail)
	sink(ctx, event)
}
