package transporthandle

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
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
	retry     time.Duration
	retried   bool
	ctx       context.Context
	pending   []byte
	terminal  error
	closeOnce sync.Once
	closeErr  error
}

func newFrameReader(ctx context.Context, source io.ReadCloser, bounds limits, failure *Failure, sse, requireFinal bool) *frameReader {
	return &frameReader{source: source, reader: bufio.NewReaderSize(source, 4096), limits: bounds, failure: failure, sse: sse, requireFinal: requireFinal, ctx: ctx}
}

func (r *frameReader) Close() error {
	r.closeOnce.Do(func() { r.closeErr = r.source.Close() })
	return r.closeErr
}

func (r *frameReader) line(remaining int) ([]byte, int, error) {
	var line []byte
	count := 0
	for {
		value, err := r.reader.ReadByte()
		if err != nil {
			if errors.Is(err, io.EOF) && count != 0 {
				err = io.ErrUnexpectedEOF
			}
			return nil, count, err
		}
		count++
		if count > remaining {
			return nil, count, &Error{Kind: ErrLimit, Message: "frame or event limit exceeded"}
		}
		if value == '\n' {
			return bytes.TrimSuffix(line, []byte{'\r'}), count, nil
		}
		if value == '\r' && r.sse {
			if next, _ := r.reader.Peek(1); len(next) == 1 && next[0] == '\n' {
				if _, err := r.reader.ReadByte(); err != nil {
					return nil, count, err
				}
				count++
				if count > remaining {
					return nil, count, &Error{Kind: ErrLimit, Message: "event framing limit exceeded"}
				}
			}
			return line, count, nil
		}
		line = append(line, value)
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
		return append(line, '\n'), nil
	}
	var output, data []byte
	name := ""
	used := 0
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
			if len(data) != 0 && (name == "" || name == "message") {
				message, err := r.limits.check(data, r.era, r.outbound)
				if err != nil {
					return nil, err
				}
				r.raw.record(message, data)
				if message.Method == "" {
					r.complete = true
				}
			}
			return output, nil
		}
		key, value, _ := bytes.Cut(line, []byte{':'})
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
	n := copy(body, r.pending)
	r.pending = r.pending[n:]
	return n, nil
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

func (w *frameWriter) write(body []byte) (int, error) {
	if err := w.failure.Err(); err != nil {
		return 0, err
	}
	// The private FA25 marker is stripped before the frame leaves, so a frame
	// may run past the limit by the marker's allowance until then; the limit
	// applies to the frame actually sent.
	capacity := w.limits.frame + w.raw.allowance()
	for offset, value := range body {
		if value != '\n' {
			if len(w.pending) >= capacity {
				w.oversized = true
				continue
			}
			w.pending = append(w.pending, value)
			continue
		}
		frame := bytes.TrimSuffix(w.pending, []byte{'\r'})
		oversized := w.oversized
		if !oversized {
			stripped, err := w.raw.strip(frame)
			if err != nil {
				return offset, err
			}
			frame, oversized = stripped, len(stripped) > w.limits.frame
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
		message, err := w.limits.check(frame, w.era, true)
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
	}
	return len(body), nil
}

func (w *frameWriter) Close() error {
	w.closeOnce.Do(func() { w.closeErr = w.source.Close() })
	return w.closeErr
}
