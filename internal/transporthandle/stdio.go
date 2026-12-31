package transporthandle

import (
	"context"
	"errors"
	"os"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// stdioTransport acquires its two files as native streams at Connect: in is
// owned (closed at termination), out is borrowed (its descriptor state is
// restored and it stays open). Nil files are the process's os.Stdin and
// os.Stdout, read when Connect runs.
type stdioTransport struct {
	failure *Failure
	era     *Era
	raw     *RawResults
	limits  limits
	in, out *os.File
}

func (t *stdioTransport) Connect(ctx context.Context) (sdk.Connection, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	in, out := t.in, t.out
	if in == nil {
		in = os.Stdin
	}
	if out == nil {
		out = os.Stdout
	}
	reader, err := newNativeStream(in, true)
	if err != nil {
		return nil, err
	}
	writer, err := newNativeStream(out, false)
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
	return stdioHandle(nil, nil, options)
}

// StdioStreams is StdioWithLimits over caller files: in is owned, out is
// borrowed. Both are required and distinct; acquisition is deferred to
// Connect, as Stdio's is (0036 MADR ST1 to ST13).
func StdioStreams(in, out *os.File, options Limits) (Handle, error) {
	if in == nil || out == nil {
		return Handle{}, errors.New("transport: input and output files are required")
	}
	if in == out {
		return Handle{}, errors.New("transport: input and output must be distinct files")
	}
	return stdioHandle(in, out, options)
}

func stdioHandle(in, out *os.File, options Limits) (Handle, error) {
	bounds, err := resolveLimits(options)
	if err != nil {
		return Handle{}, err
	}
	failure := NewFailure()
	era := NewEra(nil)
	raw := NewRawResults()
	source := &stdioTransport{failure: failure, era: era, raw: raw, limits: bounds, in: in, out: out}
	handle := New(&guardedTransport{source: source, failure: failure})
	handle.state.failure, handle.state.era, handle.state.stream, handle.state.raw = failure, era, true, raw
	return handle, nil
}
