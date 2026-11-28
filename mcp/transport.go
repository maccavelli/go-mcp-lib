package mcp

import (
	"github.com/maccavelli/go-mcp-lib/internal/transporthandle"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Transport is an opaque connection handle created by the transport package.
// Its zero value is invalid; SDK extraction is available only inside the module.
type Transport = transporthandle.Handle

// InMemoryTransport creates a connected pair for testing: the returned
// transports are the two ends of one pipe.
func InMemoryTransport() (Transport, Transport) {
	client, server := sdk.NewInMemoryTransports()
	return transporthandle.New(client), transporthandle.New(server)
}
