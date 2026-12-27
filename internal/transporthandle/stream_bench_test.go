package transporthandle

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"testing"
)

// streamBenchFrameLimit is the frame both ends of the stream benchmarks use:
// the 64 MiB hard cap, which needs AllowLargeFrames (0029 R5).
const streamBenchFrameLimit = 64 << 20

// streamBenchFrame is a modern tools/call response of exactly size bytes that
// carries one image content block, the shape of TestLargeResultsFollowFrame's
// wide case. It holds no raw newline, so its only newline is the delimiter.
func streamBenchFrame(size int) []byte {
	head := `{"jsonrpc":"2.0","id":2,"result":{"resultType":"complete","content":[{"type":"image","mimeType":"image/png","data":"`
	tail := `"}]}}`
	body := make([]byte, size-len(head)-len(tail))
	for i := range body {
		// A deterministic, varied pattern of JSON-safe characters, so a full
		// byte comparison tells a shifted or truncated frame from the frame.
		body[i] = streamBenchAlphabet[(i*7+i/61)%len(streamBenchAlphabet)]
	}
	return []byte(head + string(body) + tail)
}

const streamBenchAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"

// streamBenchPair is one guarded stream direction, wired as transport.IO wires
// its writer and reader, over a synchronous io.Pipe.
type streamBenchPair struct {
	writer   *frameWriter
	reader   *frameReader
	pipe     *io.PipeReader
	sink     *io.PipeWriter
	received []byte
}

func newStreamBenchPair(b *testing.B, frame, size int) *streamBenchPair {
	b.Helper()
	bounds, err := resolveLimits(Limits{FrameBytes: &frame, AllowLargeFrames: frame > 16<<20})
	if err != nil {
		b.Fatalf("FAIL stream bench limits: %v", err)
	}
	source, sink := io.Pipe()
	writer := &frameWriter{source: sink, limits: bounds, failure: NewFailure(), era: NewEra(nil), raw: NewRawResults()}
	reader := newFrameReader(context.Background(), source, bounds, NewFailure(), false, false)
	reader.era, reader.raw = NewEra(nil), NewRawResults()
	pair := &streamBenchPair{writer: writer, reader: reader, pipe: source, sink: sink, received: make([]byte, size+1)}
	b.Cleanup(func() {
		_ = writer.Close()
		_ = reader.Close()
	})
	return pair
}

// roundTrip writes payload (one frame and its newline) through the guarded
// writer and reads one frame back through the guarded reader. It returns an
// error when either side fails or when the frame delivered is not the frame
// sent (for example the FA21 oversize reply that replaces a response over the
// frame).
func (p *streamBenchPair) roundTrip(payload []byte) error {
	written := make(chan error, 1)
	go func() {
		_, err := p.writer.Write(payload)
		if err != nil {
			// A writer that refuses before writing would leave the reader
			// blocked; end the stream with the refusal so it fails by name.
			_ = p.sink.CloseWithError(err)
		}
		written <- err
	}()
	total := 0
	var readErr error
	for total < len(p.received) {
		n, err := p.reader.Read(p.received[total:])
		total += n
		if err != nil {
			readErr = err
			break
		}
		if total > 0 && p.received[total-1] == '\n' {
			break
		}
	}
	if readErr != nil {
		// Release a writer still blocked on the pipe before reporting.
		_ = p.pipe.CloseWithError(readErr)
	}
	writeErr := <-written
	switch {
	case writeErr != nil:
		return fmt.Errorf("write: %w", writeErr)
	case readErr != nil:
		return fmt.Errorf("read: %w", readErr)
	case total != len(payload):
		return fmt.Errorf("delivered %d bytes, sent %d: %.80q", total, len(payload), p.received[:total])
	case !bytes.Equal(p.received[:total], payload):
		return errors.New("delivered frame differs from the frame sent")
	}
	return nil
}

func benchmarkStreamFrameRoundTrip(b *testing.B, size int) {
	frame := streamBenchFrame(size)
	payload := append(bytes.Clone(frame), '\n')
	pair := newStreamBenchPair(b, streamBenchFrameLimit, len(frame))
	b.ReportAllocs()
	b.SetBytes(int64(len(frame)))
	for b.Loop() {
		if err := pair.roundTrip(payload); err != nil {
			b.Fatalf("FAIL stream round trip %d bytes: %v", len(frame), err)
		}
	}
}

// BenchmarkStreamFrameRoundTrip1MiB is one frameWriter.Write -> frameReader.Read
// round trip of a 1 MiB response at a 64 MiB frame: the stream framing and
// validation path alone (0029 R5).
func BenchmarkStreamFrameRoundTrip1MiB(b *testing.B) { benchmarkStreamFrameRoundTrip(b, 1<<20) }

// BenchmarkStreamFrameRoundTrip20MiB is the same round trip at 20 MiB, the
// size of TestLargeResultsFollowFrame's wide case (0029 R5).
func BenchmarkStreamFrameRoundTrip20MiB(b *testing.B) { benchmarkStreamFrameRoundTrip(b, 20<<20) }
