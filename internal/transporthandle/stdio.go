package transporthandle

import (
	"context"
	"errors"
	"os"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type stdioTransport struct {
	failure *Failure
	era     *Era
	raw     *RawResults
	limits  limits
}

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
	bounds := t.limits
	writerGuard := &frameWriter{source: writer, limits: bounds, failure: t.failure, era: t.era, raw: t.raw}
	t.failure.BindEmitter(writerGuard.emit)
	frames := newFrameReader(ctx, reader, bounds, t.failure, false, false)
	frames.era, frames.raw, frames.carrier = t.era, t.raw, true
	source := &sdk.IOTransport{
		Reader:        frames,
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
	handle, err := StdioWithLimits(Limits{})
	if err != nil {
		panic(err) // defaults resolve
	}
	return handle
}

// StdioWithLimits is Stdio with limits resolved once at construction.
// A later change to the caller's pointed-to integers has no effect.
func StdioWithLimits(options Limits) (Handle, error) {
	bounds, err := resolveLimits(options)
	if err != nil {
		return Handle{}, err
	}
	failure := NewFailure()
	era := NewEra(nil)
	raw := NewRawResults()
	handle := New(&guardedTransport{source: &stdioTransport{failure: failure, era: era, raw: raw, limits: bounds}, failure: failure})
	handle.state.failure, handle.state.era, handle.state.stream, handle.state.raw = failure, era, true, raw
	return handle, nil
}
