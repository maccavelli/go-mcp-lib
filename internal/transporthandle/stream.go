package transporthandle

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

type frameReader struct {
	source  io.ReadCloser
	reader  *bufio.Reader
	limits  limits
	failure *Failure
	era     *Era
	// raw records exact results of marked requests (FA25); nil on servers'
	// own output checks.
	raw *RawResults
	// outbound marks a reader that validates this side's own SSE output.
	outbound     bool
	sse          bool
	requireFinal bool
	complete     bool
	// reopened marks a legacy GET stream whose owner reopens it when it ends
	// (FA37): an EOF, a transport cut or the end of its context is returned
	// without failing the connection. Wire and limit violations still do.
	reopened bool
	// retry is the latest SSE retry field the stream sent, and retried
	// reports whether it sent one.
	retry   time.Duration
	retried bool
	// request is the ID of the HTTP request whose response stream this is;
	// nil on every other stream. Such a stream stands alone (FA38): its end
	// never fails the connection unless the peer broke the wire or a limit.
	request json.RawMessage
	// interrupted marks a stream that ended before its response, by a cut
	// (FA38a) or by its request's context (FA38d); the synthesised reply in
	// pending is its last frame.
	interrupted bool
	// ended, when set, is told the cause once a request's own context ends
	// its stream before the response (FA38d-1).
	ended func(error)
	// delivered reports a complete SSE event with at least one field: a
	// comment-only block is not one (FA37j).
	delivered bool
	// carrier marks the reader of a stream carrier (transport.IO, Stdio,
	// Command): its Close is the carrier's own close (0029 R2).
	carrier bool
	// last is the envelope of the latest message an SSE event carried, read
	// by the outbound check to mark a written reply (0029 R48).
	last      *envelope
	ctx       context.Context
	pending   []byte
	terminal  error
	closeOnce sync.Once
	closeErr  error
}

// Reader buffer bounds (0029 R4): the buffer is a sixteenth of the active
// limit, clamped to [frameReaderMinBuffer, frameReaderMaxBuffer].
const (
	frameReaderMinBuffer = 4 << 10
	frameReaderMaxBuffer = 4 << 20
)

// frameReaderBufferSize is the bufio buffer for a reader bounded by bounds:
// clamp(limit / 16, 4 KiB, 4 MiB) of the frame limit, or of the event limit
// on SSE (0029 R4, R26). A positive hint is the size of an in-memory source,
// such as one outbound SSE event, and caps the buffer at max(16, hint), so a
// small event never allocates a buffer sized for the limit.
func frameReaderBufferSize(bounds limits, sse bool, hint int) int {
	limit := bounds.frame
	if sse {
		limit = bounds.event
	}
	size := min(max(limit/16, frameReaderMinBuffer), frameReaderMaxBuffer)
	if hint > 0 {
		size = min(size, max(16, hint))
	}
	return size
}

// frameReaderBuilt, when set (tests only), is told each reader's mode and
// buffer size as it is built; nil in production.
var frameReaderBuilt atomic.Pointer[func(sse bool, size int)]

func newFrameReader(ctx context.Context, source io.ReadCloser, bounds limits, failure *Failure, sse, requireFinal bool) *frameReader {
	return newSizedFrameReader(ctx, source, bounds, failure, sse, requireFinal, 0)
}

// newSizedFrameReader is newFrameReader with the in-memory size hint of
// frameReaderBufferSize; only the outbound SSE check passes one.
func newSizedFrameReader(ctx context.Context, source io.ReadCloser, bounds limits, failure *Failure, sse, requireFinal bool, hint int) *frameReader {
	reader := bufio.NewReaderSize(source, frameReaderBufferSize(bounds, sse, hint))
	if observe := frameReaderBuilt.Load(); observe != nil {
		(*observe)(sse, reader.Size())
	}
	return &frameReader{source: source, reader: reader, limits: bounds, failure: failure, sse: sse, requireFinal: requireFinal, ctx: ctx}
}

func (r *frameReader) Close() error {
	if r.carrier {
		// Set before the source closes, which may take a child's whole stop
		// sequence: a client close's drain bound then waits for it (0029 R2).
		r.failure.MarkCloseStarted()
	}
	r.closeOnce.Do(func() { r.closeErr = r.source.Close() })
	return r.closeErr
}

// line reads one line of at most remaining bytes, its terminator included,
// and returns it without the terminator and the bytes it consumed (0029 R6,
// R10, R11). A stream line ends at '\n' and loses one trailing '\r'; an SSE
// line ends at '\n', '\r\n' or a bare '\r'. A line that would pass remaining
// is ErrLimit as soon as the byte past it is seen, before it is kept and
// before the source is read again; a non-empty line cut by EOF is
// io.ErrUnexpectedEOF.
func (r *frameReader) line(remaining int) ([]byte, int, error) {
	if r.sse {
		return r.eventLine(remaining)
	}
	var line []byte
	count := 0
	for {
		// Each pass scans only the bytes already buffered, refilling with one
		// read when none are: bufio.Reader.ReadSlice would keep reading until
		// a '\n' or a full buffer, so a peer that passed the limit and then
		// stalled would block the read instead of ending it (0029 R6).
		if r.reader.Buffered() == 0 {
			if _, err := r.reader.Peek(1); err != nil {
				if errors.Is(err, io.EOF) && count != 0 {
					err = io.ErrUnexpectedEOF
				}
				return nil, count, err
			}
		}
		window, _ := r.reader.Peek(r.reader.Buffered())
		end := bytes.IndexByte(window, '\n')
		if end < 0 {
			if count+len(window) > remaining {
				return nil, remaining + 1, &Error{Kind: ErrLimit, Message: "frame or event limit exceeded"}
			}
			line = append(line, window...)
			count += len(window)
			_, _ = r.reader.Discard(len(window))
			continue
		}
		if count+end+1 > remaining {
			return nil, remaining + 1, &Error{Kind: ErrLimit, Message: "frame or event limit exceeded"}
		}
		// window aliases the reader's buffer; the line returned is a copy the
		// caller owns.
		line = append(line, window[:end]...)
		count += end + 1
		_, _ = r.reader.Discard(end + 1)
		return bytes.TrimSuffix(line, []byte{'\r'}), count, nil
	}
}

// eventLine is line for SSE. A '\r' that ends the buffered bytes is followed
// by a refill before deciding between '\r\n' and a bare '\r' (R10).
func (r *frameReader) eventLine(remaining int) ([]byte, int, error) {
	var line []byte
	count := 0
	for {
		if r.reader.Buffered() == 0 {
			if _, err := r.reader.Peek(1); err != nil {
				if errors.Is(err, io.EOF) && count != 0 {
					err = io.ErrUnexpectedEOF
				}
				return nil, count, err
			}
		}
		window, _ := r.reader.Peek(r.reader.Buffered())
		end := bytes.IndexByte(window, '\n')
		if end < 0 {
			end = len(window)
		}
		if cr := bytes.IndexByte(window[:end], '\r'); cr >= 0 {
			end = cr
		}
		if end == len(window) {
			if count+len(window) > remaining {
				return nil, remaining + 1, &Error{Kind: ErrLimit, Message: "frame or event limit exceeded"}
			}
			line = append(line, window...)
			count += len(window)
			_, _ = r.reader.Discard(len(window))
			continue
		}
		if count+end+1 > remaining {
			return nil, remaining + 1, &Error{Kind: ErrLimit, Message: "frame or event limit exceeded"}
		}
		line = append(line, window[:end]...)
		terminator := window[end]
		count += end + 1
		_, _ = r.reader.Discard(end + 1)
		if terminator == '\r' {
			// Peek refills when the '\r' was the last buffered byte.
			if next, _ := r.reader.Peek(1); len(next) == 1 && next[0] == '\n' {
				_, _ = r.reader.Discard(1)
				count++
				if count > remaining {
					return nil, count, &Error{Kind: ErrLimit, Message: "event framing limit exceeded"}
				}
			}
		}
		return line, count, nil
	}
}

func (r *frameReader) frame() ([]byte, error) {
	if !r.sse {
		line, _, err := r.line(r.limits.frame + 1)
		if err != nil {
			return nil, err
		}
		message, err := r.limits.check(line, r.era, r.outbound)
		if err != nil {
			return nil, err
		}
		r.raw.record(message, line)
		if r.failure != nil && r.failure.tracking() {
			// A server carrier: the admitted call's entry exists before go-sdk
			// can read the call, and a cancel ends the entry of the call it
			// names (0029 R49, R55).
			r.failure.observeInbound(message)
		}
		return append(line, '\n'), nil
	}
	var output, data []byte
	name := ""
	used := 0
	fields := false
	for {
		line, count, err := r.line(r.limits.event - used)
		used += count
		if err != nil {
			return nil, err
		}
		if !utf8.Valid(line) {
			return nil, rejection("invalid UTF-8 in SSE event")
		}
		output = append(output, line...)
		output = append(output, '\n')
		if len(line) == 0 {
			r.delivered = r.delivered || fields
			if len(data) != 0 && (name == "" || name == "message") {
				message, err := r.limits.check(data, r.era, r.outbound)
				if err != nil {
					return nil, err
				}
				r.last = message
				r.raw.record(message, data)
				if message.Method == "" {
					r.complete = true
				}
			}
			return output, nil
		}
		key, value, _ := bytes.Cut(line, []byte{':'})
		fields = fields || len(key) != 0
		switch string(key) {
		case "event":
			name = strings.TrimSpace(string(value))
		case "data":
			if len(data) != 0 {
				data = append(data, '\n')
			}
			data = append(data, bytes.TrimSpace(value)...)
		case "retry":
			if delay, ok := sseRetry(value); ok {
				r.retry, r.retried = delay, true
			}
		}
	}
}

func (r *frameReader) Read(body []byte) (int, error) {
	if len(body) == 0 {
		return 0, nil
	}
	if r.terminal != nil {
		return 0, r.terminal
	}
	if len(r.pending) == 0 {
		if r.interrupted {
			r.terminal = io.EOF
			return 0, io.EOF
		}
		frame, err := r.frame()
		if err != nil {
			// A probe cut short by the transport never selects legacy (EI11).
			r.era.ProbeFailed(&Error{Kind: ErrInterrupted, Cause: err, Message: "connection ended during the protocol probe"})
			if !r.sse && errors.Is(err, io.EOF) {
				r.failure.PeerEOF()
			}
			if r.failure.LocalClosing() && (errors.Is(err, io.EOF) || errors.Is(err, io.ErrClosedPipe) || errors.Is(err, os.ErrClosed)) {
				r.terminal = io.EOF
				return 0, io.EOF
			}
			if r.request != nil && !errors.Is(err, ErrWire) && !errors.Is(err, ErrLimit) {
				_ = r.Close()
				if r.complete {
					// FA38: the request's response arrived; however its stream
					// ends after that, the call has its result.
					r.terminal = io.EOF
					return 0, io.EOF
				}
				if cause := requestEnded(r.ctx); cause != nil {
					// FA38d: the request's own context ended (the caller's
					// cancel or deadline, or the client's Timeout). Only this
					// call ends, with that context's error; the session goes on.
					if r.ended != nil {
						r.ended(cause)
					}
					r.pending, r.interrupted = cancelledReply(r.request, cause), true
					return r.copyPending(body), nil
				}
				// FA38a: the stream ended before the response. Only this call
				// fails, with a typed interruption; nothing is replayed.
				r.pending, r.interrupted = interruptedReply(r.request), true
				return r.copyPending(body), nil
			}
			if r.ctx.Err() != nil {
				err = r.ctx.Err()
			} else if errors.Is(err, io.EOF) && (!r.requireFinal || r.complete) {
				r.terminal = io.EOF
				return 0, io.EOF
			} else if !errors.Is(err, ErrWire) && !errors.Is(err, ErrLimit) {
				err = &Error{Kind: ErrInterrupted, Cause: err, Message: "stream interrupted; caller recovery required", OutcomeUnknown: true}
			}
			if r.reopened && !errors.Is(err, ErrWire) && !errors.Is(err, ErrLimit) {
				// FA37: the legacy GET stream's owner reopens it.
				r.terminal = err
				_ = r.Close()
				return 0, err
			}
			r.terminal = r.failure.Fail(err)
			_ = r.Close()
			return 0, r.terminal
		}
		r.pending = frame
	}
	return r.copyPending(body), nil
}

// requestEnded returns the error of a request's own context once it has ended
// (FA38d). An http.Client.Timeout aborts a request through two timers that
// fire at the context's deadline, so the transport can fail before the context
// reports it: a passed deadline counts as ended.
func requestEnded(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if deadline, ok := ctx.Deadline(); ok && !time.Now().Before(deadline) {
		return context.DeadlineExceeded
	}
	return nil
}

func (r *frameReader) copyPending(body []byte) int {
	n := copy(body, r.pending)
	r.pending = r.pending[n:]
	return n
}

type frameWriter struct {
	source  io.WriteCloser
	limits  limits
	failure *Failure
	era     *Era
	raw     *RawResults
	mu      Gate
	pending []byte
	// oversized marks a frame that passed the limit: pending keeps only its
	// prefix and the rest is discarded up to the newline (FA21).
	oversized bool
	closeOnce sync.Once
	closeErr  error
}

func (w *frameWriter) Write(body []byte) (int, error) {
	if err := w.mu.Lock(context.Background()); err != nil {
		return 0, err
	}
	n, err := w.write(body)
	w.mu.Unlock()
	if err != nil {
		if errors.Is(err, rejectedByTransport) {
			// FA21: one message over the limit fails its own request only.
			return n, err
		}
		return n, w.failure.Fail(err)
	}
	return n, nil
}

func (w *frameWriter) emit(ctx context.Context, body []byte) error {
	// A notification over the frame is refused here, as write would refuse
	// it, before the strict check reports it as a wire error and before
	// commitEmission marks its outcome unknown: nothing was written, so the
	// outcome is known and the connection survives (FA21, 0024 V54).
	if w.overFrame(body) {
		return oversizeLimitError()
	}
	if _, err := w.limits.message(body); err != nil {
		return err
	}
	if err := w.mu.Lock(ctx); err != nil {
		return err
	}
	defer w.mu.Unlock()
	if len(w.pending) != 0 {
		return rejection("notification cannot interrupt a partial frame")
	}
	frame := append(bytes.Clone(body), '\n')
	err := commitEmission(ctx, func() error {
		_, err := w.write(frame)
		return err
	}, w.failure.record)
	if err != nil {
		var transportError *Error
		if errors.As(err, &transportError) && transportError.OutcomeUnknown {
			w.failure.record(err)
		}
	}
	return err
}

// overFrame reports whether write would refuse body, one message that is not
// a response, as over the frame. It measures as write does: a message longer
// than the frame plus the FA25 marker allowance is over; otherwise the frame
// left once the marker is stripped is compared with the frame. A body write
// would refuse for another reason is left to the checks that follow.
func (w *frameWriter) overFrame(body []byte) bool {
	if _, response := oversizeHead(body); response {
		return false
	}
	if len(body) > w.limits.frame+w.raw.allowance() {
		return true
	}
	stripped, err := w.raw.strip(bytes.TrimSuffix(body, []byte{'\r'}))
	return err == nil && len(stripped) > w.limits.frame
}

func (w *frameWriter) write(body []byte) (int, error) {
	if err := w.failure.Err(); err != nil {
		return 0, err
	}
	// The private FA25 marker is stripped before the frame leaves, so a frame
	// may run past the limit by the marker's allowance until then; the limit
	// applies to the frame actually sent.
	capacity := w.limits.frame + w.raw.allowance()
	// Bulk scan (0029 R6, R9): each pass takes the bytes up to the next '\n'
	// (or the rest of body). A frame keeps at most capacity bytes, the prefix
	// oversizeHead reads; past that the frame is marked oversized and the rest
	// of it is skipped without copying. offset is the index in body of the
	// '\n' ending the frame, the offset every error path reports.
	rest := body
	for start := 0; len(rest) != 0; {
		end := bytes.IndexByte(rest, '\n')
		chunk := rest
		if end >= 0 {
			chunk = rest[:end]
		}
		if !w.oversized {
			room := max(capacity-len(w.pending), 0)
			if len(chunk) > room {
				w.pending = append(w.pending, chunk[:room]...)
				w.oversized = true
			} else {
				// A frame that arrives whole in one write is copied once,
				// into a pending slice sized for it by append.
				w.pending = append(w.pending, chunk...)
			}
		}
		if end < 0 {
			break
		}
		offset := start + end
		rest, start = rest[end+1:], offset+1
		frame := bytes.TrimSuffix(w.pending, []byte{'\r'})
		oversized := w.oversized
		if !oversized {
			stripped, err := w.raw.strip(frame)
			if err != nil {
				return offset, err
			}
			frame, oversized = stripped, len(stripped) > w.limits.frame
		}
		// The value cap is scanned here once per outbound frame; check is told
		// so and does not scan the same frame again (0029 R8). An oversize
		// reply below is a new frame and is scanned by check.
		scan := scanValueCap
		if !oversized {
			if oversized = overValueCap(frame); !oversized {
				scan = valueCapScanned
			}
		}
		if oversized {
			// FA21: a response over the limit is replaced by an error for the
			// same request; any other message is refused to its sender. The
			// connection survives either way.
			id, response := oversizeHead(frame)
			w.pending, w.oversized = nil, false
			if !response {
				return offset + 1, oversizeLimitError()
			}
			frame = oversizeReply(id)
		}
		message, err := w.limits.checkScanned(frame, w.era, true, scan)
		if err != nil {
			return offset, err
		}
		if message.Method == "initialize" && w.era != nil {
			if frame, err = w.era.rewriteInitialize(frame); err != nil {
				return offset, err
			}
		}
		frame = append(bytes.Clone(frame), '\n')
		n, err := w.source.Write(frame)
		if err != nil {
			return offset, &Error{Kind: ErrInterrupted, Cause: err, Message: "write failed; execution outcome may be unknown", OutcomeUnknown: true}
		}
		if n != len(frame) {
			return offset, &Error{Kind: ErrInterrupted, Cause: io.ErrShortWrite, Message: "short frame write", OutcomeUnknown: true}
		}
		w.pending = nil
		if message.Method == "" {
			// A response, an oversize reply included, is written: its entry in
			// the reply ledger ends (0029 R31). Requests and notifications
			// never mark.
			w.failure.markReply(message.ID)
		}
	}
	return len(body), nil
}

func (w *frameWriter) Close() error {
	w.closeOnce.Do(func() { w.closeErr = w.source.Close() })
	return w.closeErr
}
