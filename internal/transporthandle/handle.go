// Package transporthandle shares opaque transport ownership between public
// constructors and the runtime, including the per-connection era state (modern
// or legacy) that the wire policy and discovery probe share. SDK extraction is
// confined to internal imports.
package transporthandle

import (
	"context"
	"sync/atomic"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Handle is an opaque, single-connection transport. Its zero value is invalid.
type Handle struct{ state *connection }
type connection struct {
	source  sdk.Transport
	used    atomic.Bool
	failure *Failure
	era     *Era
	stream  bool
	origin  string
	// raw keeps exact result bytes of marked requests (FA25).
	raw *RawResults
	// discover sends the library's own server/discover probe (FA15).
	discover atomic.Pointer[func(context.Context, []byte) error]
}

// New retains an SDK transport without exporting it to consumers.
func New(source sdk.Transport) Handle {
	return Handle{state: &connection{source: source, failure: NewFailure()}}
}

// State returns private lifecycle state without adding an SDK accessor to Handle.
func State(handle Handle) *Failure {
	if handle.state == nil {
		return nil
	}
	return handle.state.failure
}

// EraOf returns the connection's protocol-era state, or nil for a transport
// constructed outside the guarded constructors.
func EraOf(handle Handle) *Era {
	if handle.state == nil {
		return nil
	}
	return handle.state.era
}

// Origin identifies an HTTP peer (scheme and host) for the era cache; it is
// empty for stream transports, whose era is cached per server process.
func Origin(handle Handle) string {
	if handle.state == nil {
		return ""
	}
	return handle.state.origin
}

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
