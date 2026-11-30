// Package transport constructs opaque, bounded MCP connection handles for
// both the 2026-07-28 and the 2025-11-25-and-earlier protocol eras.
package transport

import (
	"github.com/maccavelli/go-mcp-lib/internal/transporthandle"
	"io"
	"net/http"
)

// Handle is an opaque transport; construct one here rather than using its zero value.
type Handle = transporthandle.Handle

// InMemory returns the two ends of one SDK-owned connection for embedded peers.
func InMemory() (Handle, Handle) {
	return transporthandle.Memory()
}

// Stdio connects through the process's standard input and output.
// It closes stdin on termination, while stdout stays application-owned.
// The protocol has exclusive use of these streams while connected; output
// descriptor state is restored before closure returns ownership to the caller.
// Native stream acquisition errors are returned by the connection operation.
func Stdio() Handle {
	return transporthandle.Stdio()
}

// Limits are explicit positive limits; nil fields select bounded defaults.
type Limits = transporthandle.Limits

// Error retains a private cause and flags interrupted calls with unknown outcome.
type Error = transporthandle.Error

// ErrInterrupted requires caller-owned recovery; never blindly replay a tool call.
var ErrInterrupted = transporthandle.ErrInterrupted

// ErrInvalidMessage classifies predecode wire-policy rejection.
var ErrInvalidMessage = transporthandle.ErrWire

// ErrLimit classifies rejected body/frame/event capacity.
var ErrLimit = transporthandle.ErrLimit

// IO transfers closure of reader/writer to a newline-framed SDK connection.
// Their Close methods must unblock pending IO; processes remain caller-owned.
func IO(reader io.ReadCloser, writer io.WriteCloser, options *Limits) (Handle, error) {
	var limits Limits
	if options != nil {
		limits = *options
	}
	return transporthandle.IO(reader, writer, limits)
}

// HTTPClientOptions preserve caller-owned TLS, authentication and HTTP policy.
type HTTPClientOptions = transporthandle.HTTPClientOptions

// HTTPClient constructs a Streamable HTTP transport with explicit caller
// recovery: stateless POSTs to a modern server, or a legacy session after the
// discovery probe selects the legacy era.
func HTTPClient(endpoint string, options *HTTPClientOptions) (Handle, error) {
	return transporthandle.HTTPClient(endpoint, options)
}

// HTTPAbortBoundary wraps the application's HTTP handler outside middleware
// that hides optional ResponseWriter methods. It preserves response-local abort
// authority for MCP subscriptions without changing caller write deadlines.
// Middleware must preserve the request context and its response-writer pairing.
// The application still owns the listener, TLS, HTTP policy and server shutdown.
// Nested boundaries share one request scope. Nil next is rejected.
func HTTPAbortBoundary(next http.Handler) (http.Handler, error) {
	return transporthandle.HTTPAbortBoundary(next)
}
