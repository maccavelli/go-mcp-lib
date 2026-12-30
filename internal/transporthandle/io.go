package transporthandle

import (
	"context"
	"errors"
	"io"
	"net"
	"slices"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type guardedTransport struct {
	source  sdk.Transport
	failure *Failure
}

func (t *guardedTransport) Connect(ctx context.Context) (sdk.Connection, error) {
	connection, err := t.source.Connect(ctx)
	if err != nil {
		return nil, t.failure.Fail(err)
	}
	t.failure.Attach(connection)
	if err := t.failure.Err(); err != nil {
		return nil, err
	}
	return connection, nil // Preserve SDK-private session/cancellation hooks.
}

// SupportsProtocolVersion admits every SDK revision: the owned server's
// ProtocolVersions narrowing is the single place versions are restricted.
func (*guardedTransport) SupportsProtocolVersion(version string) bool {
	return slices.Contains(sdk.SupportedProtocolVersions(), version)
}

// IO constructs a guarded transport and transfers closure of the supplied pair.
func IO(reader io.ReadCloser, writer io.WriteCloser, options Limits) (Handle, error) {
	if reader == nil || writer == nil {
		return Handle{}, errors.New("transport: reader and writer are required")
	}
	bounds, err := resolveLimits(options)
	if err != nil {
		return Handle{}, err
	}
	failure := NewFailure()
	era := NewEra(nil)
	raw := NewRawResults()
	writerGuard := &frameWriter{source: writer, limits: bounds, failure: failure, era: era, raw: raw}
	failure.BindEmitter(writerGuard.emit)
	frames := newFrameReader(context.Background(), reader, bounds, failure, false, false)
	frames.era, frames.raw, frames.carrier = era, raw, true
	source := &sdk.IOTransport{
		Reader:        frames,
		Writer:        writerGuard,
		MaxLineLength: bounds.frame + 2,
	}
	handle := New(&guardedTransport{source: source, failure: failure})
	handle.state.failure, handle.state.era, handle.state.stream, handle.state.raw = failure, era, true, raw
	return handle, nil
}

// Memory constructs the same guarded IO seam over a connected pair.
func Memory() (Handle, Handle) {
	a, b := net.Pipe()
	x, err := IO(a, a, Limits{})
	if err != nil {
		panic(err)
	}
	y, err := IO(b, b, Limits{})
	if err != nil {
		panic(err)
	}
	return x, y
}
