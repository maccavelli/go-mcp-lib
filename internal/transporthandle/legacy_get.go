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

// legacyGetHeaderTimeout bounds each reopen attempt's wait for response
// headers (FA37i). A variable only so that tests can shorten it.
var legacyGetHeaderTimeout = 10 * time.Second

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
	// ctx is the connection's lifetime without the deadline an
	// http.Client.Timeout put on the first GET (FA37f); cancel ends it.
	ctx    context.Context
	cancel context.CancelFunc
	// Only the reading goroutine touches retry, the server's latest SSE retry,
	// failures, the consecutive failed attempts (FA37j), and last, the latest
	// attempt's failure.
	retry    time.Duration
	failures int
	last     error
	done     chan struct{}

	mu       sync.Mutex
	current  *frameReader
	terminal error
	closed   bool
}

func (t *checkedRoundTripper) openLegacyGet(template *http.Request, body io.ReadCloser) *legacyGetStream {
	request := template.Context()
	ctx, cancel := context.WithCancel(context.WithoutCancel(request))
	// A fresh request, not a clone: the cancel channel a Client.Timeout put
	// on the first GET belongs to that GET only.
	fresh := &http.Request{Method: http.MethodGet, URL: template.URL, Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header: template.Header.Clone(), Host: template.Host}
	stream := &legacyGetStream{transport: t, template: fresh.WithContext(ctx), ctx: ctx, cancel: cancel, done: make(chan struct{})}
	// The application's client re-adds its jar's cookies on every reopen.
	if t.get != nil && t.get.Jar != nil {
		stream.template.Header.Del("Cookie")
	}
	stop := context.AfterFunc(request, func() {
		// The connection ending cancels the first GET; a Client.Timeout ends
		// only that response, and the stream is reopened (FA37f).
		if !errors.Is(request.Err(), context.DeadlineExceeded) {
			cancel()
		}
	})
	go stream.watch(stop)
	stream.current = stream.frames(body)
	return stream
}

// watch ends the stream's context once the stream is closed or the session
// has ended, which a connection context past a Client.Timeout no longer shows.
func (s *legacyGetStream) watch(stop func() bool) {
	select {
	case <-s.ctx.Done():
	case <-s.done:
	case <-s.transport.failure.Done():
	}
	stop()
	s.cancel()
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
		if current.delivered {
			// FA37j: only a stream that delivered an event resets the count.
			s.failures = 0
		} else {
			s.failures++
			s.last = errors.New("stream ended before any event")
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
// (its context's error), the session expired (404, FA37b), the server refused
// authorization (401 or 403, FA37g) or the attempts are exhausted (FA37a); the
// last three fail the session first. The count of consecutive failed attempts
// carries over from the stream that ended (FA37j).
func (s *legacyGetStream) reopen() (*frameReader, error) {
	for ; s.failures < legacyGetAttempts; s.failures++ {
		if err := s.wait(s.delay(s.failures)); err != nil {
			return nil, err
		}
		response, release, err := s.attempt()
		if err != nil {
			s.last = err
			continue
		}
		success := response.StatusCode >= 200 && response.StatusCode < 300
		if success && mediaType(response.Header.Get("Content-Type")) == "text/event-stream" {
			return s.frames(&releasingBody{ReadCloser: response.Body, release: release}), nil
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, int64(s.transport.limits.frame)))
		_ = response.Body.Close()
		release()
		switch response.StatusCode {
		case http.StatusNotFound:
			return nil, s.expire()
		case http.StatusUnauthorized, http.StatusForbidden:
			// FA37g: an authorization refusal fails the session at once.
			return nil, s.transport.failure.Fail(unauthorizedGet("the legacy GET stream reopen", response.StatusCode))
		case http.StatusMethodNotAllowed:
			// FA37c: the server offers no GET stream; the session goes on
			// without one, as when the first GET is answered 405.
			return nil, s.idle()
		}
		if success {
			// FA37h: a 2xx without an SSE body is no stream, as go-sdk treats
			// that answer to the first GET; the session goes on without one.
			return nil, s.idle()
		}
		s.last = fmt.Errorf("HTTP %d", response.StatusCode)
	}
	return nil, s.transport.failure.Fail(&Error{Kind: ErrInterrupted, Cause: s.last,
		Message: fmt.Sprintf("legacy GET stream not reopened after %d attempts", legacyGetAttempts)})
}

// expire ends a session whose server no longer knows it (FA37b as amended,
// 0029 R64). No new operation is admitted and those in flight finish, so their
// replies are delivered. Then the session ends as expired, as for a legacy 404
// elsewhere, and no DELETE is sent for it. No timer bounds the wait: an
// operation ends with its caller's context, and the connection's end stops the
// wait. A 404 that came first, on any request, started the same expiry, and
// its error is the session's (R65).
func (s *legacyGetStream) expire() error {
	drained, expired := s.transport.expire(&Error{Kind: sdk.ErrSessionMissing,
		Message: "legacy session expired: the GET stream reopen was answered HTTP 404"})
	select {
	case <-drained:
	case <-s.ctx.Done():
		return s.ctx.Err()
	case <-s.done:
		return io.EOF
	case <-s.transport.failure.Done():
		return s.idle()
	}
	// A session that is closing by now is not failed (FA37d).
	if err := s.stopped(); err != nil {
		return err
	}
	return s.transport.failure.Fail(expired)
}

// attempt sends one reopen through the application's client (FA37f), so its
// redirect policy, cookie jar and Timeout apply. No response headers within
// legacyGetHeaderTimeout fail the attempt (FA37i). The caller calls release
// once it is done with the response.
func (s *legacyGetStream) attempt() (response *http.Response, release context.CancelFunc, err error) {
	ctx, cancel := context.WithCancel(s.ctx)
	timer := time.AfterFunc(legacyGetHeaderTimeout, cancel)
	response, err = s.transport.get.Do(s.template.Clone(ctx))
	if !timer.Stop() && s.ctx.Err() == nil {
		if err == nil {
			_ = response.Body.Close()
		}
		cancel()
		return nil, nil, fmt.Errorf("no response headers within %s", legacyGetHeaderTimeout)
	}
	if err != nil {
		cancel()
		return nil, nil, err
	}
	return response, cancel, nil
}

// releasingBody ends a reopened stream's attempt context when the stream is
// closed.
type releasingBody struct {
	io.ReadCloser
	release context.CancelFunc
}

func (b *releasingBody) Close() error {
	defer b.release()
	return b.ReadCloser.Close()
}

// unauthorizedGet is the session failure for a GET stream answered 401 or 403
// (FA37g), following the protocol probe's precedent: a transport interruption
// that names the status.
func unauthorizedGet(what string, status int) error {
	return &Error{Kind: ErrInterrupted, Message: fmt.Sprintf("%s was answered HTTP %d", what, status)}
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
