// Package transporthandle shares opaque transport ownership between public
// constructors and the runtime. SDK extraction is confined to internal imports.
package transporthandle

import (
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"sync/atomic"
)

// Handle is an opaque, single-connection transport. Its zero value is invalid.
type Handle struct{ state *connection }
type connection struct {
	source sdk.Transport
	used   atomic.Bool
}

// New retains an SDK transport without exporting it to consumers.
func New(source sdk.Transport) Handle { return Handle{state: &connection{source: source}} }

// Unwrap is accessible only within the owning module's internal boundary.
func Unwrap(handle Handle) sdk.Transport {
	if handle.state == nil {
		return nil
	}
	return handle.state.source
}

// Claim transfers this handle's one connection, including across value copies.
func Claim(handle Handle) sdk.Transport {
	if handle.state == nil || handle.state.source == nil || handle.state.used.Swap(true) {
		return nil
	}
	return handle.state.source
}
