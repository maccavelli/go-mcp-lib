package transporthandle

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Reopening a legacy GET stream (FA37). The delay before an attempt is the
// base delay doubled for each consecutive failed attempt, capped at
// legacyGetMaxDelay. The base is legacyGetBaseDelay, or the server's latest
// SSE retry when it sent a positive one (at most legacyGetMaxRetry, which then
// also lifts the cap). A successful reopen resets the failure count; after
// legacyGetAttempts consecutive failures the session fails.
const (
	legacyGetAttempts  = 5
	legacyGetBaseDelay = 100 * time.Millisecond
	legacyGetMaxDelay  = 5 * time.Second
	legacyGetMaxRetry  = 30 * time.Second
)

// sseRetry parses an SSE retry field value: ASCII digits, in milliseconds.
func sseRetry(value []byte) (time.Duration, bool) {
	if len(value) != 0 && value[0] == ' ' {
		value = value[1:]
	}
	if len(value) == 0 {
		return 0, false
	}
	for _, digit := range value {
		if digit < '0' || digit > '9' {
			return 0, false
		}
	}
	milliseconds, err := strconv.ParseInt(string(value), 10, 64)
	if err != nil || milliseconds > legacyGetMaxRetry.Milliseconds() {
		return legacyGetMaxRetry, true
	}
	return time.Duration(milliseconds) * time.Millisecond, true
}

// legacyGetStream is the body go-sdk reads for a legacy session's GET
// server-to-client stream (FA34). When the stream ends, cleanly or by a
// transport error, it reopens the stream itself without Last-Event-ID (FA12),
// so go-sdk sees one stream for the life of the session and its own
// reconnection (which fails the session on a 405 or 5xx and never resets its
// count without event IDs) never runs. go-sdk sees the stream end only with
// the connection's context, or after the session has failed.
type legacyGetStream struct {
	transport *checkedRoundTripper
	// template is the session's GET, without Last-Event-ID; each reopen sends
	// a clone of it.
	template *http.Request
	ctx      context.Context
	// retry is the server's latest SSE retry; only the reading goroutine
	// touches it.
	retry time.Duration
	done  chan struct{}

	mu       sync.Mutex
	current  *frameReader
	terminal error
	closed   bool
}

func (t *checkedRoundTripper) openLegacyGet(template *http.Request, body io.ReadCloser) *legacyGetStream {
	stream := &legacyGetStream{transport: t, template: template, ctx: template.Context(), done: make(chan struct{})}
	stream.current = stream.frames(body)
	return stream
}

// frames checks one GET response's events like any legacy stream.
func (s *legacyGetStream) frames(body io.ReadCloser) *frameReader {
	events := newFrameReader(s.ctx, body, s.transport.limits, s.transport.failure, true, false)
	events.era, events.reopened = s.transport.era, true
	return events
}

func (s *legacyGetStream) Read(body []byte) (int, error) {
	for {
		s.mu.Lock()
		current, terminal := s.current, s.terminal
		s.mu.Unlock()
		if terminal != nil {
			return 0, terminal
		}
		if current == nil {
			next, err := s.reopen()
			if err != nil {
				return 0, s.end(err)
			}
			s.mu.Lock()
			if s.closed {
				s.mu.Unlock()
				_ = next.Close()
				continue
			}
			s.current = next
			s.mu.Unlock()
			continue
		}
		n, err := current.Read(body)
		if err == nil {
			return n, nil
		}
		if current.retried {
			s.retry = current.retry
		}
		_ = current.Close()
		s.mu.Lock()
		if s.current == current {
			s.current = nil
		}
		s.mu.Unlock()
		if errors.Is(err, ErrWire) || errors.Is(err, ErrLimit) {
			// The frame reader has already failed the connection.
			return 0, s.end(err)
		}
		// An EOF, a transport cut or the context's end: reopen decides.
	}
}

// reopen opens the stream again with bounded backoff (FA37). It returns an
// error only when the stream must not be reopened: the connection is ending
// (its context's error), the session expired (404, FA37b) or the attempts are
// exhausted (FA37a); the last two fail the session first.
func (s *legacyGetStream) reopen() (*frameReader, error) {
	var last error
	for failures := range legacyGetAttempts {
		if err := s.wait(s.delay(failures)); err != nil {
			return nil, err
		}
		response, err := s.transport.next.RoundTrip(s.template.Clone(s.ctx))
		if err != nil {
			if response != nil && response.Body != nil {
				_ = response.Body.Close()
			}
			last = err
			continue
		}
		if response.Body != nil && response.StatusCode >= 200 && response.StatusCode < 300 &&
			mediaType(response.Header.Get("Content-Type")) == "text/event-stream" {
			return s.frames(response.Body), nil
		}
		if response.Body != nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, int64(s.transport.limits.frame)))
			_ = response.Body.Close()
		}
		switch response.StatusCode {
		case http.StatusNotFound:
			// FA37b: the server no longer knows the session. As for a legacy
			// 404 elsewhere, the session ends as expired, and the failure keeps
			// Close from sending DELETE for it.
			return nil, s.transport.failure.Fail(&Error{Kind: sdk.ErrSessionMissing,
				Message: "legacy session expired: the GET stream reopen was answered HTTP 404"})
		case http.StatusMethodNotAllowed:
			// FA37c: the server offers no GET stream; the session goes on
			// without one, as when the first GET is answered 405.
			return nil, s.idle()
		}
		last = fmt.Errorf("HTTP %d", response.StatusCode)
	}
	return nil, s.transport.failure.Fail(&Error{Kind: ErrInterrupted, Cause: last,
		Message: fmt.Sprintf("legacy GET stream not reopened after %d attempts", legacyGetAttempts)})
}

// delay is the backoff before an attempt that follows the given number of
// consecutive failures.
func (s *legacyGetStream) delay(failures int) time.Duration {
	base, ceiling := legacyGetBaseDelay, legacyGetMaxDelay
	if s.retry > 0 {
		base, ceiling = s.retry, max(ceiling, s.retry)
	}
	return min(base<<failures, ceiling)
}

// wait sleeps out one backoff unless the connection ends first. Once the
// session is closing or has ended there is no reopen (FA37d).
func (s *legacyGetStream) wait(delay time.Duration) error {
	if err := s.stopped(); err != nil {
		return err
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-s.ctx.Done():
	case <-s.done:
	case <-s.transport.failure.Done():
	case <-timer.C:
	}
	return s.stopped()
}

// stopped returns an error when the stream must not be reopened.
func (s *legacyGetStream) stopped() error {
	if err := s.ctx.Err(); err != nil {
		return err
	}
	select {
	case <-s.done:
		return io.EOF
	case <-s.transport.failure.Done():
		return s.idle()
	default:
	}
	if s.transport.failure.LocalClosing() {
		return s.idle()
	}
	return nil
}

// idle keeps the stream open, without events, until the connection's context
// ends. go-sdk then sees its own cancellation and does not reconnect.
func (s *legacyGetStream) idle() error {
	select {
	case <-s.ctx.Done():
		return s.ctx.Err()
	case <-s.done:
		return io.EOF
	}
}

// end makes err the stream's final answer.
func (s *legacyGetStream) end(err error) error {
	s.mu.Lock()
	if s.terminal == nil {
		s.terminal = err
	}
	err = s.terminal
	current := s.current
	s.current = nil
	s.mu.Unlock()
	if current != nil {
		_ = current.Close()
	}
	return err
}

func (s *legacyGetStream) Close() error {
	s.mu.Lock()
	current := s.current
	s.current = nil
	if !s.closed {
		s.closed = true
		close(s.done)
	}
	if s.terminal == nil {
		s.terminal = io.EOF
	}
	s.mu.Unlock()
	if current != nil {
		return current.Close()
	}
	return nil
}
