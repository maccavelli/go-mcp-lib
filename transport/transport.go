// Package transport constructs opaque MCP connection handles. These adapters
// preserve SDK connections; the separate Stage 7 wire policy is not implemented.
package transport

import (
	"github.com/maccavelli/go-mcp-lib/internal/transporthandle"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Handle is an opaque transport; construct one here rather than using its zero value.
type Handle = transporthandle.Handle

// InMemory returns the two ends of one SDK-owned connection for embedded peers.
func InMemory() (Handle, Handle) {
	a, b := sdk.NewInMemoryTransports()
	return transporthandle.New(a), transporthandle.New(b)
}

// Stdio connects through the process's standard input and output.
func Stdio() Handle { return transporthandle.New(&sdk.StdioTransport{}) }
