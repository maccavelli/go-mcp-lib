// Package transport constructs opaque, bounded MCP connection handles for
// both the 2026-07-28 and the 2025-11-25-and-earlier protocol eras.
package transport

import (
	"github.com/maccavelli/go-mcp-lib/internal/transporthandle"
	"io"
	"net/http"
	"os"
	"os/exec"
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

// StdioWithLimits is Stdio with explicit limits. A nil limits selects the
// defaults. The limits are copied and resolved at construction; a later change
// to the caller's integers has no effect. An invalid value returns the
// resolution error and no handle.
func StdioWithLimits(limits *Limits) (Handle, error) {
	var options Limits
	if limits != nil {
		options = *limits
	}
	return transporthandle.StdioWithLimits(options)
}

// StdioStreams is StdioWithLimits over caller-supplied files, for a process
// that has moved the os.Stdout variable (so stray prints cannot corrupt the
// protocol stream) and keeps the real streams: frames go to out only, whatever
// os.Stdout holds when the handle connects.
//
// Both files are required and must be distinct; a nil file, or one file for
// both directions, is a construction error and no handle. Limits are
// resolved as StdioWithLimits resolves them: nil selects the defaults, the
// value is copied at construction, and an invalid value returns its error.
//
// Ownership is Stdio's. The files are acquired when the handle connects, and
// a file that cannot be acquired then (one already closed) fails that
// connection; when out fails, in has already been taken and is closed. While
// connected the protocol has exclusive use of both. At termination in is
// closed and out is not: its descriptor state is restored (on darwin and
// linux, its O_NONBLOCK bit) and the caller may write to it again.
//
// Closing the session unblocks a read pending on in, even when in is a
// blocking descriptor such as a process's inherited stdin, and no goroutine
// stays blocked on it. A write to out whose reader has gone fails with a
// broken-pipe error and ends the session, never a SIGPIPE exit: the transport
// writes through a duplicate descriptor. Frames are written whole, one at a
// time, from every goroutine.
//
// An io.Reader or io.Writer pair belongs to IO, whose Close methods must
// unblock pending IO themselves.
func StdioStreams(in, out *os.File, limits *Limits) (Handle, error) {
	var options Limits
	if limits != nil {
		options = *limits
	}
	return transporthandle.StdioStreams(in, out, options)
}

// Limits are explicit positive limits; nil fields select bounded defaults.
//
// The default frame is 4 MiB (4 << 20 in codec.DefaultBounds and resolveLimits).
// Base64 expansion is 4/3. An explicit FrameBytes may be set up to 16 MiB
// without permission, and AllowLargeFrames permits up to the 64 MiB hard cap
// (resolveLimits). On HTTP server-sent events EventBytes also bounds the
// payload (4 MiB default, 8 MiB without permission, 16 MiB hard cap with
// AllowLargeEvents). A 10 MiB image is 10,485,760 bytes and 13,981,016 base64
// characters. That does not fit in 4 MiB (4,194,304). It is 2,796,200 bytes
// under 16 MiB before the JSON wrapper, so an explicit 16 MiB frame (and, on
// HTTP SSE, an AllowLargeEvents event limit) can hold it in one read; a
// payload above roughly 12 MiB does not fit even there. Part reads stay the
// supported path: they work at the default limits and at every size. Raising
// limits is a documented configuration, not a substitute.
//
// FrameBytes bounds each message in both directions, and in-process encoding
// and decoding follow it up to the 64 MiB hard cap. A message over the
// receiver's frame ends the receiver's session, so peers raise FrameBytes
// together, and on HTTP server-sent events EventBytes with it.
// transport.InMemory and transport.Stdio stay at the defaults; a stdio server
// raises its frame through transport.StdioWithLimits. Independent of the
// frame, a frame that holds more than 2,097,152 JSON values (every JSON token
// other than a closing bracket or brace, member names included) is refused in
// both directions: an inbound one like an over-frame message, an outbound one
// on the sender's over-frame path. A large string, such as base64 content, is
// one value.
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

// ErrExec classifies a child process that Command could not start: an absent
// binary, a file that is not executable, or a pipe failure. The cause chain
// keeps the operating-system error (exec.ErrNotFound, fs.ErrNotExist,
// fs.ErrPermission).
var ErrExec = transporthandle.ErrExec

// Command runs an MCP server as a child process over its standard streams,
// framed as newline-delimited JSON-RPC per the stdio binding. The child is
// started by Connect, which returns an ErrExec error, before any probe, when
// the process cannot start. The transport owns cmd.Stdin and cmd.Stdout,
// which must be unset; the remaining fields stay the caller's.
//
// cmd.Stderr is the caller's stderr hook. Before a call fails because the
// child ended, the child has been reaped and its stderr drained into the
// hook, so its last output is there when the error is returned.
//
// Closing the connection runs the stdio shutdown sequence: close the child's
// stdin, wait one grace period, send SIGTERM (unix only) and wait another,
// then kill, and always reap. cmd.WaitDelay is the grace period when
// positive; zero selects five seconds and is stored back, so exec's own wait
// for stderr is bounded too. Only the direct child is signalled; a child that
// starts descendants stops them itself or is configured through
// cmd.SysProcAttr.
//
// A child that exits or closes its stdout without a local close interrupts
// every in-flight call (ErrInterrupted, outcome unknown) with its exit status
// in the cause chain (*exec.ExitError). The transport never restarts a child;
// restarts are the caller's, with a new cmd and a new Handle.
func Command(cmd *exec.Cmd, limits *Limits) (Handle, error) {
	var bounds Limits
	if limits != nil {
		bounds = *limits
	}
	return transporthandle.Command(cmd, bounds)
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
