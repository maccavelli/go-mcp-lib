package transporthandle

import (
	"context"
	"errors"
	"io"
	"net"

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

func (*guardedTransport) SupportsProtocolVersion(version string) bool { return version == "2026-07-28" }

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
	writerGuard := &frameWriter{source: writer, limits: bounds, failure: failure}
	failure.BindEmitter(writerGuard.emit)
	source := &sdk.IOTransport{
		Reader:        newFrameReader(context.Background(), reader, bounds, failure, false, false),
		Writer:        writerGuard,
		MaxLineLength: bounds.frame + 2,
	}
	handle := New(&guardedTransport{source: source, failure: failure})
	handle.state.failure = failure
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
