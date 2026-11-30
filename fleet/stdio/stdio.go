// Package stdio classifies how a stdio MCP server's run ended.
//
// It replaces mcplib's IsExpectedShutdownErr. The core already covers most of
// what mcplib's stdio helpers did:
//
//   - NewStdioPipeline and its EOF detector, auto-flusher and final Flush are
//     replaced by transport.Stdio, which frames, flushes and closes stdin on
//     termination itself. NewEOFDetector, NewAutoFlusher and the Nop closers
//     have no counterpart.
//   - When the client closes stdin, mcp.Server.Run returns nil: a clean EOF
//     needs no classification.
//   - When the caller cancels Run's context, Run returns an mcp.TypedError of
//     kind mcp.ErrCancelled.
//   - When the client stops reading, Run returns an mcp.ErrTransport error
//     whose cause chain holds the write error (a closed pipe or EPIPE).
//
// The core keeps every cause in the error chain, so ExpectedShutdown decides
// with errors.Is alone. Unlike mcplib it never matches message text: a message
// that merely mentions "EOF" or "broken pipe" is not a shutdown.
package stdio

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"syscall"

	"github.com/maccavelli/go-mcp-lib/mcp"
)

// shutdownCauses are the causes that mean the peer or the caller ended the
// connection, rather than a fault in this process.
var shutdownCauses = [...]error{
	io.EOF, io.ErrUnexpectedEOF, io.ErrClosedPipe,
	net.ErrClosed, os.ErrClosed,
	syscall.EPIPE, syscall.ECONNRESET,
	context.Canceled, mcp.ErrCancelled,
}

// ExpectedShutdown reports whether err records an ordinary end of a stdio
// session: end of input, a closed or reset pipe or connection, or
// cancellation by the caller. A nil error, a deadline, and every other failure
// report false; log those as faults.
func ExpectedShutdown(err error) bool {
	if err == nil {
		return false
	}
	for _, cause := range shutdownCauses {
		if errors.Is(err, cause) {
			return true
		}
	}
	return false
}
