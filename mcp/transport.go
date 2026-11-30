package mcp

import (
	"github.com/maccavelli/go-mcp-lib/internal/transporthandle"
)

// Transport is an opaque connection handle created by the transport package.
// Its zero value is invalid; SDK extraction is available only inside the module.
type Transport = transporthandle.Handle

// InMemoryTransport creates a connected pair for testing: the returned
// transports are the two ends of one pipe.
func InMemoryTransport() (Transport, Transport) {
	return transporthandle.Memory()
}
