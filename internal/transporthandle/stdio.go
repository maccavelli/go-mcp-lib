package transporthandle

import (
	"context"
	"errors"
	"os"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type stdioTransport struct{ failure *Failure }

func (t *stdioTransport) Connect(ctx context.Context) (sdk.Connection, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	reader, err := newNativeStream(os.Stdin, true)
	if err != nil {
		return nil, err
	}
	writer, err := newNativeStream(os.Stdout, false)
	if err != nil {
		return nil, errors.Join(err, reader.Close())
	}
	bounds, err := resolveLimits(Limits{})
	if err != nil {
		return nil, errors.Join(err, reader.Close(), writer.Close())
	}
	writerGuard := &frameWriter{source: writer, limits: bounds, failure: t.failure}
	t.failure.BindEmitter(writerGuard.emit)
	source := &sdk.IOTransport{
		Reader:        newFrameReader(ctx, reader, bounds, t.failure, false, false),
		Writer:        writerGuard,
		MaxLineLength: bounds.frame + 2,
	}
	connection, err := source.Connect(ctx)
	if err != nil {
		return nil, errors.Join(err, reader.Close(), writer.Close())
	}
	return connection, nil
}

// Stdio defers native stream acquisition until the handle is connected.
// The original SDK connection is returned unchanged by guardedTransport.
func Stdio() Handle {
	failure := NewFailure()
	handle := New(&guardedTransport{source: &stdioTransport{failure: failure}, failure: failure})
	handle.state.failure = failure
	return handle
}
