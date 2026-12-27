package transporthandle

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
)

// bufferChildEnv re-executes this test binary as a stdio server that reports
// its reader's buffer (0029 R26, the stdio constructor path).
const bufferChildEnv = "GO_MCP_LIB_TRANSPORTHANDLE_BUFFER_CHILD"

// bufferChildFrame is the stdio child's frame limit: 2 MiB, so 128 KiB.
const bufferChildFrame = 2 << 20

func init() {
	if os.Getenv(bufferChildEnv) == "stdio" {
		os.Exit(runBufferStdioChild())
	}
}

// runBufferStdioChild connects the guarded stdio seam at bufferChildFrame and
// writes one "buffer sse=<bool> size=<n>" line to stderr per reader built.
func runBufferStdioChild() int {
	observe := func(sse bool, size int) { _, _ = fmt.Fprintf(os.Stderr, "buffer sse=%t size=%d\n", sse, size) }
	frameReaderBuilt.Store(&observe)
	frame := bufferChildFrame
	handle, err := StdioWithLimits(Limits{FrameBytes: &frame})
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "FAIL buffer-child limits:", err)
		return 1
	}
	connection, err := Unwrap(handle).Connect(context.Background())
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "FAIL buffer-child connect:", err)
		return 1
	}
	if err := connection.Close(); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "FAIL buffer-child close:", err)
		return 1
	}
	return 0
}

type builtReader struct {
	sse  bool
	size int
}

// builtReaders records the readers built while it is installed.
type builtReaders struct {
	mu   sync.Mutex
	seen []builtReader
}

// observeReaders installs a recorder of built readers until the test ends.
// The tests that use it are not parallel.
func observeReaders(t *testing.T) *builtReaders {
	t.Helper()
	seen := &builtReaders{}
	observe := func(sse bool, size int) {
		seen.mu.Lock()
		seen.seen = append(seen.seen, builtReader{sse, size})
		seen.mu.Unlock()
	}
	frameReaderBuilt.Store(&observe)
	t.Cleanup(func() { frameReaderBuilt.Store(nil) })
	return seen
}

// has reports whether a reader of mode sse was built with a buffer that match
// accepts.
func (b *builtReaders) has(sse bool, match func(int) bool) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, reader := range b.seen {
		if reader.sse == sse && match(reader.size) {
			return true
		}
	}
	return false
}

func (b *builtReaders) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return fmt.Sprint(b.seen)
}

func limitsOf(t *testing.T, options Limits) limits {
	t.Helper()
	bounds, err := resolveLimits(options)
	if err != nil {
		t.Fatalf("FAIL fixture limits: %v", err)
	}
	return bounds
}

// 0029 R4, R26: the reader buffer is clamp(limit / 16, 4 KiB, 4 MiB) of the
// frame limit, or of the event limit on SSE; an in-memory hint caps it at
// max(16, hint); and every newFrameReader call site builds its reader so.
func TestFrameReaderBufferScaling(t *testing.T) {
	cases := []struct {
		name         string
		frame, event int
		sse          bool
		hint, want   int
	}{
		{"frame-1KiB-floor", 1 << 10, 4 << 20, false, 0, 4 << 10},
		{"frame-16KiB", 16 << 10, 4 << 20, false, 0, 4 << 10},
		{"frame-4MiB", 4 << 20, 16 << 10, false, 0, 256 << 10},
		{"frame-16MiB", 16 << 20, 4 << 20, false, 0, 1 << 20},
		{"frame-64MiB", 64 << 20, 4 << 20, false, 0, 4 << 20},
		{"event-16KiB", 64 << 20, 16 << 10, true, 0, 4 << 10},
		{"event-4MiB", 64 << 20, 4 << 20, true, 0, 256 << 10},
		{"event-16MiB", 4 << 20, 16 << 20, true, 0, 1 << 20},
		{"hint-100", 4 << 20, 16 << 20, true, 100, 100},
		{"hint-below-16", 4 << 20, 16 << 20, true, 4, 16},
		{"hint-above-buffer", 4 << 20, 64 << 10, true, 1 << 20, 4 << 10},
	}
	for _, tc := range cases {
		bounds := limits{frame: tc.frame, event: tc.event, depth: 64}
		if got := frameReaderBufferSize(bounds, tc.sse, tc.hint); got != tc.want {
			t.Errorf("FAIL buffer-size %s: frameReaderBufferSize = %d, want %d", tc.name, got, tc.want)
		}
		reader := newSizedFrameReader(context.Background(), io.NopCloser(strings.NewReader("")), bounds, NewFailure(), tc.sse, false, tc.hint)
		if got := reader.reader.Size(); got != tc.want {
			t.Errorf("FAIL buffer-size %s: built reader buffer %d, want %d", tc.name, got, tc.want)
		}
		if tc.hint == 0 {
			reader := newFrameReader(context.Background(), io.NopCloser(strings.NewReader("")), bounds, NewFailure(), tc.sse, false)
			if got := reader.reader.Size(); got != tc.want {
				t.Errorf("FAIL buffer-size %s: newFrameReader buffer %d, want %d", tc.name, got, tc.want)
			}
		}
	}

	t.Run("io", func(t *testing.T) {
		seen := observeReaders(t)
		frame := 16 << 20
		reader, writer := io.Pipe()
		t.Cleanup(func() { _ = reader.Close(); _ = writer.Close() })
		if _, err := IO(reader, writer, Limits{FrameBytes: &frame}); err != nil {
			t.Fatalf("FAIL buffer-path io: %v", err)
		}
		if !seen.has(false, func(size int) bool { return size == 1<<20 }) {
			t.Errorf("FAIL buffer-path io: readers %s, want a stream reader of 1 MiB at a 16 MiB frame", seen)
		}
	})

	t.Run("stdio", func(t *testing.T) {
		ctx, cancel := commandGuard(t)
		defer cancel()
		executable, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		child := exec.CommandContext(ctx, executable)
		child.Env = append(os.Environ(), bufferChildEnv+"=stdio")
		var stderr bytes.Buffer
		child.Stderr = &stderr
		if err := child.Run(); err != nil {
			t.Fatalf("FAIL buffer-path stdio: child %v, stderr %q", err, stderr.String())
		}
		want := fmt.Sprintf("buffer sse=false size=%d\n", frameReaderBufferSize(limits{frame: bufferChildFrame}, false, 0))
		if !strings.Contains(stderr.String(), want) || want != "buffer sse=false size=131072\n" {
			t.Errorf("FAIL buffer-path stdio: child reported %q, want %q (128 KiB at a 2 MiB frame)", stderr.String(), want)
		}
	})

	t.Run("command", func(t *testing.T) {
		ctx, cancel := commandGuard(t)
		defer cancel()
		frame := 8 << 20
		handle, err := Command(childCmd(t, "cat"), Limits{FrameBytes: &frame})
		if err != nil {
			t.Fatal(err)
		}
		seen := observeReaders(t)
		connection, err := Unwrap(handle).Connect(ctx)
		if err != nil {
			t.Fatalf("FAIL buffer-path command: connect %v", err)
		}
		if err := connection.Close(); err != nil {
			t.Errorf("FAIL buffer-path command: close %v", err)
		}
		if !seen.has(false, func(size int) bool { return size == 512<<10 }) {
			t.Errorf("FAIL buffer-path command: readers %s, want a stream reader of 512 KiB at an 8 MiB frame", seen)
		}
	})

	t.Run("http-client", func(t *testing.T) {
		event := 8 << 20
		bounds := limitsOf(t, Limits{EventBytes: &event})
		next := roundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}},
				Body: io.NopCloser(strings.NewReader(""))}, nil
		})
		checked := &checkedRoundTripper{next: next, limits: bounds, failure: NewFailure(), era: NewEra(nil), raw: NewRawResults()}
		seen := observeReaders(t)
		response, err := checked.RoundTrip(modernPost(t))
		if err != nil {
			t.Fatalf("FAIL buffer-path http-client: %v", err)
		}
		_ = response.Body.Close()
		// The frame limit's buffer would be 256 KiB: the event limit decides.
		if !seen.has(true, func(size int) bool { return size == 512<<10 }) {
			t.Errorf("FAIL buffer-path http-client: readers %s, want an SSE reader of 512 KiB at an 8 MiB event limit", seen)
		}
	})

	t.Run("legacy-get", func(t *testing.T) {
		event := 2 << 20
		checked := &checkedRoundTripper{next: http.DefaultTransport, limits: limitsOf(t, Limits{EventBytes: &event}), failure: NewFailure(), era: NewEra(nil)}
		template, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://127.0.0.1:1/mcp", nil)
		if err != nil {
			t.Fatal(err)
		}
		seen := observeReaders(t)
		stream := checked.openLegacyGet(template, io.NopCloser(strings.NewReader("")))
		if err := stream.Close(); err != nil {
			t.Errorf("FAIL buffer-path legacy-get: close %v", err)
		}
		if !seen.has(true, func(size int) bool { return size == 128<<10 }) {
			t.Errorf("FAIL buffer-path legacy-get: readers %s, want an SSE reader of 128 KiB at a 2 MiB event limit", seen)
		}
	})

	// The http_server.go outbound SSE check: a 100-byte event under a 16 MiB
	// event limit gets a buffer no larger than the event, not the limit's
	// 1 MiB (missing-case review small gap, PL37).
	t.Run("in-memory-hint", func(t *testing.T) {
		event := 16 << 20
		bounds := limitsOf(t, Limits{EventBytes: &event, AllowLargeEvents: true})
		response := paddedResponse(t, "1", 93)
		body := joined([]byte("data:"), response, []byte("\n\n"))
		if len(body) != 100 {
			t.Fatalf("FAIL fixture: event is %d bytes, want 100", len(body))
		}
		recorder := httptest.NewRecorder()
		guard := &responseGuard{target: recorder, header: make(http.Header), limits: bounds, failure: NewFailure()}
		guard.header.Set("Content-Type", "text/event-stream")
		seen := observeReaders(t)
		if n, err := guard.write(body); n != len(body) || err != nil {
			t.Fatalf("FAIL buffer-path in-memory-hint: write %d, %v", n, err)
		}
		if !bytes.Contains(recorder.Body.Bytes(), response) {
			t.Errorf("FAIL buffer-path in-memory-hint: event not sent: %q", recorder.Body.String())
		}
		if !seen.has(true, func(size int) bool { return size <= max(16, len(body)) }) {
			t.Errorf("FAIL buffer-path in-memory-hint: readers %s, want an SSE reader of at most %d bytes", seen, max(16, len(body)))
		}
	})
}

// paddedResponse is a modern response with the given ID of exactly size
// bytes.
func paddedResponse(t *testing.T, id string, size int) []byte {
	t.Helper()
	head := `{"jsonrpc":"2.0","id":` + id + `,"result":{"resultType":"complete","pad":"`
	tail := `"}}`
	pad := size - len(head) - len(tail)
	if pad < 0 {
		t.Fatalf("FAIL fixture: %d bytes is too small for a response", size)
	}
	return []byte(head + strings.Repeat("p", pad) + tail)
}

// paddedRequest is a tools/call request with the given ID of exactly size
// bytes.
func paddedRequest(t *testing.T, id string, size int) []byte {
	t.Helper()
	head := `{"jsonrpc":"2.0","id":` + id + `,"method":"tools/call","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"},"name":"x","arguments":{"pad":"`
	tail := `"}}}`
	pad := size - len(head) - len(tail)
	if pad < 0 {
		t.Fatalf("FAIL fixture: %d bytes is too small for a request", size)
	}
	return []byte(head + strings.Repeat("q", pad) + tail)
}

func joined(parts ...[]byte) []byte { return bytes.Join(parts, nil) }

var newline = []byte{'\n'}

// readFrames reads source to its end through a stream frame reader.
func readFrames(bounds limits, source io.Reader) ([]byte, error) {
	reader := newFrameReader(context.Background(), io.NopCloser(source), bounds, NewFailure(), false, false)
	return io.ReadAll(reader)
}

type sinkCloser struct{ bytes.Buffer }

func (*sinkCloser) Close() error { return nil }

func newTestWriter(bounds limits, raw *RawResults) (*frameWriter, *sinkCloser) {
	sink := &sinkCloser{}
	return &frameWriter{source: sink, limits: bounds, failure: NewFailure(), raw: raw}, sink
}

// writeParts writes each part through w and reports the first error with the
// part it came from; every part must be accepted whole.
func writeParts(w *frameWriter, parts ...[]byte) error {
	for i, part := range parts {
		n, err := w.Write(part)
		if err != nil {
			return fmt.Errorf("part %d: %w", i, err)
		}
		if n != len(part) {
			return fmt.Errorf("part %d: wrote %d of %d bytes", i, n, len(part))
		}
	}
	return nil
}

// 0029 R6, R9, R11: bulk framing keeps exact limit accounting (a trailing
// '\r' and the '\n' count toward frame + 1), '\r' trimming, chunked-write
// reassembly, oversize recovery on the next frame, and io.ErrUnexpectedEOF
// for a partial line at EOF.
func TestStreamFramingBulkBoundaries(t *testing.T) {
	const frame = 512
	bounds := defaults(t)
	bounds.frame = frame

	exact := paddedResponse(t, "1", frame)
	short := paddedResponse(t, "2", frame-1)
	over := paddedResponse(t, "3", frame+1)
	readCases := []struct {
		name  string
		input []byte
		want  []byte
		limit bool
	}{
		{"exact-lf", joined(exact, newline), joined(exact, newline), false},
		{"exact-crlf", joined(short, []byte("\r\n")), joined(short, newline), false},
		{"over-lf", joined(over, newline), nil, true},
		{"over-cr", joined(exact, []byte("\r\n")), nil, true},
		{"two-frames", joined(short, []byte("\r\n"), exact, newline), joined(short, newline, exact, newline), false},
		{"empty-stream", nil, nil, false},
	}
	sources := map[string]func([]byte) io.Reader{
		"whole":    func(b []byte) io.Reader { return bytes.NewReader(b) },
		"one-byte": func(b []byte) io.Reader { return iotest.OneByteReader(bytes.NewReader(b)) },
	}
	for sourceName, source := range sources {
		for _, tc := range readCases {
			got, err := readFrames(bounds, source(tc.input))
			switch {
			case tc.limit && !errors.Is(err, ErrLimit):
				t.Errorf("FAIL read %s/%s: want ErrLimit, got %v", tc.name, sourceName, err)
			case !tc.limit && err != nil:
				t.Errorf("FAIL read %s/%s: %v", tc.name, sourceName, err)
			case !tc.limit && !bytes.Equal(got, tc.want):
				t.Errorf("FAIL read %s/%s: delivered %d bytes %.60q, want %d bytes", tc.name, sourceName, len(got), got, len(tc.want))
			}
		}
		// R11: a partial line at EOF, alone or after a complete frame, is an
		// interruption wrapping io.ErrUnexpectedEOF, never a clean end.
		for name, input := range map[string][]byte{
			"partial-eof":       short,
			"partial-eof-after": joined(exact, newline, short[:100]),
		} {
			if _, err := readFrames(bounds, source(input)); !errors.Is(err, ErrInterrupted) || !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Errorf("FAIL read %s/%s: want ErrInterrupted wrapping io.ErrUnexpectedEOF, got %v", name, sourceName, err)
			}
		}
	}

	// A frame longer than the reader's buffer is gathered across refills.
	long := defaults(t)
	long.frame = 64 << 10
	if size := frameReaderBufferSize(long, false, 0); size != 4<<10 {
		t.Fatalf("FAIL fixture: buffer %d, want 4 KiB", size)
	}
	for _, tc := range []struct {
		name  string
		size  int
		limit bool
	}{{"longer-than-buffer", 20000, false}, {"longer-than-buffer-exact", 64 << 10, false}, {"longer-than-buffer-over", 64<<10 + 1, true}} {
		body := paddedResponse(t, "4", tc.size)
		got, err := readFrames(long, bytes.NewReader(joined(body, newline)))
		switch {
		case tc.limit && !errors.Is(err, ErrLimit):
			t.Errorf("FAIL read %s: want ErrLimit, got %v", tc.name, err)
		case !tc.limit && (err != nil || !bytes.Equal(got, joined(body, newline))):
			t.Errorf("FAIL read %s: delivered %d bytes, want %d: %v", tc.name, len(got), len(body)+1, err)
		}
	}

	// Writer: frames split across writes, '\r\n' split between writes, and
	// one byte per write all reassemble to the same frames.
	payload := joined(short, []byte("\r\n"), paddedResponse(t, "5", 300), newline)
	want := joined(short, newline, paddedResponse(t, "5", 300), newline)
	split := len(short) + 1 // just after the '\r'
	writeSplits := map[string][][]byte{
		"write-whole":     {payload},
		"write-split":     {payload[:100], payload[100:split], payload[split : split+50], payload[split+50:]},
		"write-crlf-edge": {payload[:split], payload[split:]},
	}
	var oneByte [][]byte
	for i := range payload {
		oneByte = append(oneByte, payload[i:i+1])
	}
	writeSplits["write-one-byte"] = oneByte
	for name, parts := range writeSplits {
		writer, sink := newTestWriter(bounds, nil)
		if err := writeParts(writer, parts...); err != nil || !bytes.Equal(sink.Bytes(), want) {
			t.Errorf("FAIL %s: sent %.60q (%d bytes), want %d bytes: %v", name, sink.Bytes(), sink.Len(), len(want), err)
		}
	}
	for name, tc := range map[string]struct {
		input, want []byte
	}{
		"write-exact":      {joined(exact, newline), joined(exact, newline)},
		"write-exact-crlf": {joined(short, []byte("\r\n")), joined(short, newline)},
		// As the reader does, the writer counts a trailing '\r': a frame of
		// exactly the limit followed by '\r\n' is over it.
		"write-over-crlf": {joined(exact, []byte("\r\n")), joined(oversizeReply([]byte("1")), newline)},
	} {
		writer, sink := newTestWriter(bounds, nil)
		if err := writeParts(writer, tc.input); err != nil || !bytes.Equal(sink.Bytes(), tc.want) {
			t.Errorf("FAIL %s: sent %.60q, want %.60q: %v", name, sink.Bytes(), tc.want, err)
		}
	}

	// R9: an oversized response is replaced by its error reply, its bytes
	// skipped across writes, and the next frame goes out unchanged.
	next := paddedResponse(t, "6", frame)
	wantRecovered := joined(oversizeReply([]byte("3")), newline, next, newline)
	for name, parts := range map[string][][]byte{
		"oversize-response-then-frame":         {joined(over, newline, next, newline)},
		"oversize-response-then-frame-writes":  {joined(over, newline), joined(next, newline)},
		"oversize-response-chunked-then-frame": {over[:200], over[200 : frame+1], joined(newline, next, newline)},
	} {
		writer, sink := newTestWriter(bounds, nil)
		if err := writeParts(writer, parts...); err != nil || !bytes.Equal(sink.Bytes(), wantRecovered) {
			t.Errorf("FAIL %s: sent %.80q, want %.80q: %v", name, sink.Bytes(), wantRecovered, err)
		}
		if err := writer.failure.Err(); err != nil {
			t.Errorf("FAIL %s: connection failed: %v", name, err)
		}
	}

	// R9: an oversized frame's skipped bytes never grow w.pending. Once the
	// frame passes its capacity (the frame plus the FA25 marker allowance),
	// pending holds exactly the frame's first capacity bytes, whether the
	// limit is crossed inside one write or across writes, until its newline.
	big := paddedResponse(t, "3", 4*frame)
	capacity := frame + rawMarkerAllowance
	for name, parts := range map[string][][]byte{
		"oversize-pending-one-write":    {big[:1500], big[1500:1800], big[1800:]},
		"oversize-pending-across-write": {big[:200], big[200:900], big[900:1400], big[1400:]},
	} {
		writer, sink := newTestWriter(bounds, NewRawResults())
		for i, part := range parts {
			if n, err := writer.Write(part); n != len(part) || err != nil {
				t.Errorf("FAIL %s: part %d: wrote %d of %d bytes: %v", name, i, n, len(part), err)
			}
			if len(writer.pending) > capacity {
				t.Errorf("FAIL %s: part %d: pending grew to %d bytes, past the capacity %d", name, i, len(writer.pending), capacity)
			} else if writer.oversized && !bytes.Equal(writer.pending, big[:capacity]) {
				t.Errorf("FAIL %s: part %d: oversized pending is %d bytes %.40q, want the frame's first %d bytes", name, i, len(writer.pending), writer.pending, capacity)
			}
		}
		if !writer.oversized {
			t.Errorf("FAIL %s: a %d-byte frame was not marked oversized", name, len(big))
		}
		if err := writeParts(writer, joined(newline, next, newline)); err != nil || !bytes.Equal(sink.Bytes(), wantRecovered) {
			t.Errorf("FAIL %s: sent %.80q, want %.80q: %v", name, sink.Bytes(), wantRecovered, err)
		}
		if len(writer.pending) != 0 || writer.oversized {
			t.Errorf("FAIL %s: after the frames, pending is %d bytes and oversized is %t, want empty and false", name, len(writer.pending), writer.oversized)
		}
	}

	// An oversized request is refused to its sender at the offset after its
	// newline, nothing is sent, and the next frame goes out.
	request := paddedRequest(t, "9", frame+1)
	writer, sink := newTestWriter(bounds, nil)
	n, err := writer.Write(joined(request, newline, next, newline))
	if !errors.Is(err, ErrLimit) || !errors.Is(err, rejectedByTransport) || n != len(request)+1 || sink.Len() != 0 {
		t.Errorf("FAIL oversize-request: wrote %d (want %d), sent %d bytes, err %v; want the per-request ErrLimit", n, len(request)+1, sink.Len(), err)
	}
	if err := writeParts(writer, joined(next, newline)); err != nil || !bytes.Equal(sink.Bytes(), joined(next, newline)) {
		t.Errorf("FAIL oversize-request-then-frame: sent %.60q: %v", sink.Bytes(), err)
	}

	// A frame the check rejects reports the offset of its own newline, after
	// the frames before it were sent.
	bad := []byte(`{"bad":`)
	writer, sink = newTestWriter(bounds, nil)
	n, err = writer.Write(joined(exact, newline, bad, newline))
	if wantOffset := len(exact) + 1 + len(bad); n != wantOffset || !errors.Is(err, ErrWire) || !bytes.Equal(sink.Bytes(), joined(exact, newline)) {
		t.Errorf("FAIL write-error-offset: wrote %d (want %d), sent %d bytes, err %v", n, wantOffset, sink.Len(), err)
	}
}

// errStallReached is what a stallSource returns from the read a stalled peer
// would block.
var errStallReached = errors.New("stall source read past its bytes")

// stallSource returns its chunks one per Read. A Read after the last chunk is
// the read a peer that stalled after those bytes would block forever, so it
// logs a FAIL line and returns errStallReached instead of blocking.
type stallSource struct {
	t      *testing.T
	name   string
	chunks [][]byte
}

func (s *stallSource) Read(p []byte) (int, error) {
	if len(s.chunks) == 0 {
		s.t.Errorf("FAIL %s: the reader read again after the over-limit bytes, a read a stalled peer would block", s.name)
		return 0, errStallReached
	}
	n := copy(p, s.chunks[0])
	if s.chunks[0] = s.chunks[0][n:]; len(s.chunks[0]) == 0 {
		s.chunks = s.chunks[1:]
	}
	return n, nil
}

// 0029 R6: a line over its limit is ErrLimit as soon as the byte past the
// limit is buffered, without another read of the source, so a peer that
// passes the limit and then stalls cannot hold the read open. A stream line
// may hold the frame plus its '\n' (frame + 2 bytes are over); an SSE line
// counts toward the event limit (event + 1 bytes are over).
func TestFrameReaderLimitBeforeNextRead(t *testing.T) {
	const limit = 512
	bounds := defaults(t)
	bounds.frame, bounds.event = limit, limit
	for _, tc := range []struct {
		name  string
		sse   bool
		input []byte
	}{
		{"stream-first-byte-over", false, bytes.Repeat([]byte("a"), limit+2)},
		{"stream-600", false, bytes.Repeat([]byte("a"), 600)},
		{"sse-first-byte-over", true, []byte("data:" + strings.Repeat("a", limit+1-len("data:")))},
		{"sse-600", true, []byte("data:" + strings.Repeat("a", 600))},
	} {
		splits := map[string][][]byte{"whole": {tc.input}}
		for i := range tc.input {
			splits["one-byte"] = append(splits["one-byte"], tc.input[i:i+1])
		}
		for split, chunks := range splits {
			name := "limit-before-read " + tc.name + "/" + split
			source := &stallSource{t: t, name: name, chunks: chunks}
			reader := newFrameReader(context.Background(), io.NopCloser(source), bounds, NewFailure(), tc.sse, false)
			if _, err := reader.Read(make([]byte, 4096)); !errors.Is(err, ErrLimit) {
				t.Errorf("FAIL %s: want ErrLimit, got %v", name, err)
			}
		}
	}
}

// markedNotification is a notifications/message of exactly size bytes before
// marking, and the same notification carrying the FA25 marker. With beside,
// the notification already has a _meta member, so the marker adds less than
// rawMarkerAllowance.
func markedNotification(t *testing.T, size int, beside bool) (unmarked, marked []byte) {
	t.Helper()
	const marker = "0123456789abcdef0123456789abcdef"
	meta, markedMeta := "", `,"_meta":{"`+RawResultMeta+`":"`+marker+`"}`
	if beside {
		meta, markedMeta = `"_meta":{"x":"y"},`, ""
	}
	head := `{"jsonrpc":"2.0","method":"notifications/message","params":{` + meta + `"data":"`
	tail := `","level":"info"}}`
	pad := size - len(head) - len(tail)
	if pad < 0 {
		t.Fatalf("FAIL fixture: %d bytes is too small", size)
	}
	data := strings.Repeat("d", pad)
	unmarked = []byte(head + data + tail)
	if beside {
		marked = []byte(`{"jsonrpc":"2.0","method":"notifications/message","params":{"_meta":{"x":"y","` + RawResultMeta + `":"` + marker + `"},"data":"` + data + tail)
	} else {
		marked = []byte(head + data + `","level":"info"` + markedMeta + `}}`)
	}
	stripped, err := NewRawResults().strip(marked)
	if err != nil || !bytes.Equal(stripped, unmarked) {
		t.Fatalf("FAIL fixture: marked notification strips to %.80q, want %.80q: %v", stripped, unmarked, err)
	}
	return unmarked, marked
}

// 0029 R7: the writer reads up to frame + rawMarkerAllowance before stripping
// the FA25 marker and applies the frame limit to the stripped frame.
func TestStreamBulkMarkerAllowance(t *testing.T) {
	const frame = 512
	bounds := defaults(t)
	bounds.frame = frame

	unmarked, marked := markedNotification(t, frame, false)
	if len(marked) != frame+rawMarkerAllowance {
		t.Fatalf("FAIL fixture: marked notification is %d bytes, want frame + allowance %d", len(marked), frame+rawMarkerAllowance)
	}
	writer, sink := newTestWriter(bounds, NewRawResults())
	if err := writeParts(writer, joined(marked, newline)); err != nil || !bytes.Equal(sink.Bytes(), joined(unmarked, newline)) {
		t.Errorf("FAIL marker-at-allowance: a frame of frame + allowance stripping to the frame was not sent as stripped (%d bytes sent): %v", sink.Len(), err)
	}

	_, overMarked := markedNotification(t, frame+1, false)
	writer, sink = newTestWriter(bounds, NewRawResults())
	if _, err := writer.Write(joined(overMarked, newline)); !errors.Is(err, ErrLimit) || sink.Len() != 0 {
		t.Errorf("FAIL marker-over-allowance: want ErrLimit and nothing sent, got %v (%d bytes sent)", err, sink.Len())
	}

	besideUnmarked, besideMarked := markedNotification(t, frame, true)
	writer, sink = newTestWriter(bounds, NewRawResults())
	if err := writeParts(writer, joined(besideMarked, newline)); err != nil || !bytes.Equal(sink.Bytes(), joined(besideUnmarked, newline)) {
		t.Errorf("FAIL marker-beside-meta-at-frame: stripped frame of exactly the limit not sent (%d bytes sent): %v", sink.Len(), err)
	}

	// Read within the allowance, but one byte over the frame once stripped.
	_, besideOver := markedNotification(t, frame+1, true)
	if len(besideOver) > frame+rawMarkerAllowance {
		t.Fatalf("FAIL fixture: %d bytes is past the read allowance", len(besideOver))
	}
	writer, sink = newTestWriter(bounds, NewRawResults())
	if _, err := writer.Write(joined(besideOver, newline)); !errors.Is(err, ErrLimit) || sink.Len() != 0 {
		t.Errorf("FAIL marker-beside-meta-over-after-strip: stripped length frame + 1 must be ErrLimit, got %v (%d bytes sent)", err, sink.Len())
	}
}

// chunkReader returns its chunks one per Read, so a test decides where the
// reader's buffer refills.
type chunkReader struct{ chunks [][]byte }

func (c *chunkReader) Read(p []byte) (int, error) {
	if len(c.chunks) == 0 {
		return 0, io.EOF
	}
	n := copy(p, c.chunks[0])
	if c.chunks[0] = c.chunks[0][n:]; len(c.chunks[0]) == 0 {
		c.chunks = c.chunks[1:]
	}
	return n, nil
}

// 0029 R10: an SSE separator whose '\r' is the last byte of the reader's
// buffer and whose '\n' starts the next refill is one '\r\n'; a bare '\r' and
// a '\n' there end the line alone; and the event limit counts every byte,
// the separators included.
func TestStreamSSEBulkCRSplitAcrossBuffer(t *testing.T) {
	bounds := defaults(t)
	bounds.event = 64 << 10
	buffer := frameReaderBufferSize(bounds, true, 0)
	if buffer != 4<<10 {
		t.Fatalf("FAIL fixture: buffer %d, want 4 KiB", buffer)
	}
	comment := ":" + strings.Repeat("c", buffer-2) // one line of buffer-1 bytes
	data := "data:" + validResponse
	want := []byte(comment + "\n" + data + "\n\n")
	cases := []struct {
		name   string
		chunks []string
	}{
		{"crlf-split", []string{comment + "\r", "\n" + data + "\r\n\r\n"}},
		{"bare-cr-split", []string{comment + "\r", data + "\r\r"}},
		{"lf-split", []string{comment + "\n", data + "\n\n"}},
		{"crlf-whole", []string{comment + "\r\n" + data + "\r\n\r\n"}},
	}
	read := func(event int, chunks []string) ([]byte, error) {
		parts := make([][]byte, len(chunks))
		for i, chunk := range chunks {
			parts[i] = []byte(chunk)
		}
		limited := bounds
		limited.event = event
		reader := newFrameReader(context.Background(), io.NopCloser(&chunkReader{chunks: parts}), limited, NewFailure(), true, false)
		if reader.reader.Size() != buffer {
			return nil, fmt.Errorf("buffer %d, want %d", reader.reader.Size(), buffer)
		}
		return io.ReadAll(reader)
	}
	for _, tc := range cases {
		if got, err := read(bounds.event, tc.chunks); err != nil || !bytes.Equal(got, want) {
			t.Errorf("FAIL sse %s: delivered %d bytes ending %q, want %d bytes: %v", tc.name, len(got), lastBytes(got), len(want), err)
		}
		// The event limit at exactly the event's bytes passes; one less is
		// ErrLimit, whichever separator holds the last byte.
		total := len(strings.Join(tc.chunks, ""))
		if got, err := read(total, tc.chunks); err != nil || !bytes.Equal(got, want) {
			t.Errorf("FAIL sse %s exact-limit %d: delivered %d bytes: %v", tc.name, total, len(got), err)
		}
		if _, err := read(total-1, tc.chunks); !errors.Is(err, ErrLimit) {
			t.Errorf("FAIL sse %s limit+1 (event limit %d): want ErrLimit, got %v", tc.name, total-1, err)
		}
	}
}

func lastBytes(b []byte) []byte { return b[max(0, len(b)-40):] }

// valueCapScans counts overValueCap's scans of each body in targets while
// installed. The test that uses it is not parallel.
func valueCapScans(t *testing.T, targets ...[]byte) func(target []byte) int {
	t.Helper()
	var mu sync.Mutex
	counts := make([]int, len(targets))
	observe := func(body []byte) {
		for i, target := range targets {
			if bytes.Equal(body, target) {
				mu.Lock()
				counts[i]++
				mu.Unlock()
			}
		}
	}
	overValueCapScanned.Store(&observe)
	t.Cleanup(func() { overValueCapScanned.Store(nil) })
	return func(target []byte) int {
		mu.Lock()
		defer mu.Unlock()
		for i, candidate := range targets {
			if bytes.Equal(candidate, target) {
				return counts[i]
			}
		}
		return -1
	}
}

// 0029 R8: the JSON value cap is scanned once per outbound stream frame (the
// writer's scan, not again in limits.raw); the inbound reader and
// limits.message still scan it once.
func TestOutboundValueCapRunsOnce(t *testing.T) {
	bounds := defaults(t)
	frame := paddedResponse(t, "7", 4096)
	reply := oversizeReply([]byte("8"))
	over := paddedResponse(t, "8", bounds.frame+1)
	t.Run("outbound", func(t *testing.T) {
		scans := valueCapScans(t, frame)
		writer, sink := newTestWriter(bounds, NewRawResults())
		writer.era = NewEra(nil)
		if err := writeParts(writer, joined(frame, newline)); err != nil || sink.Len() != len(frame)+1 {
			t.Fatalf("FAIL value-cap outbound: %v (%d bytes sent)", err, sink.Len())
		}
		if got := scans(frame); got != 1 {
			t.Errorf("FAIL value-cap outbound: overValueCap ran %d times on one outbound stream frame, want 1", got)
		}
	})
	t.Run("outbound-oversize-reply", func(t *testing.T) {
		scans := valueCapScans(t, reply)
		writer, sink := newTestWriter(bounds, NewRawResults())
		if err := writeParts(writer, joined(over, newline)); err != nil || !bytes.Equal(sink.Bytes(), joined(reply, newline)) {
			t.Fatalf("FAIL value-cap oversize-reply: %v (sent %.60q)", err, sink.Bytes())
		}
		if got := scans(reply); got != 1 {
			t.Errorf("FAIL value-cap oversize-reply: overValueCap ran %d times on the replacement reply, want 1", got)
		}
	})
	t.Run("inbound", func(t *testing.T) {
		scans := valueCapScans(t, frame)
		if got, err := readFrames(bounds, bytes.NewReader(joined(frame, newline))); err != nil || len(got) != len(frame)+1 {
			t.Fatalf("FAIL value-cap inbound: %v", err)
		}
		if got := scans(frame); got != 1 {
			t.Errorf("FAIL value-cap inbound: overValueCap ran %d times on one inbound frame, want 1", got)
		}
	})
	t.Run("message", func(t *testing.T) {
		scans := valueCapScans(t, frame)
		if _, err := bounds.message(frame); err != nil {
			t.Fatalf("FAIL value-cap message: %v", err)
		}
		if got := scans(frame); got != 1 {
			t.Errorf("FAIL value-cap message: overValueCap ran %d times in limits.message, want 1", got)
		}
	})
}
