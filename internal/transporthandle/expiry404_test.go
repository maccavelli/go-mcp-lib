package transporthandle

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/maccavelli/go-mcp-lib/protocol"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	legacyCall         = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"x"}}`
	legacyNotification = `{"jsonrpc":"2.0","method":"notifications/progress","params":{"progressToken":"p","progress":1}}`
)

// awaitClosed waits for ch under the test's own deadline; it never decides an
// outcome by elapsed time.
func awaitClosed(t *testing.T, what string, ch <-chan struct{}) bool {
	t.Helper()
	guard := time.Minute
	if deadline, ok := t.Deadline(); ok {
		guard = time.Until(deadline) - 5*time.Second
	}
	timer := time.NewTimer(guard)
	defer timer.Stop()
	select {
	case <-ch:
		return true
	case <-timer.C:
		t.Errorf("FAIL %s: not seen before the hang guard ended", what)
		return false
	}
}

// legacyTrip is a legacy session's guarded round tripper over next, which
// also carries the library's own cancel notices.
func legacyTrip(t *testing.T, next roundTripFunc) *checkedRoundTripper {
	t.Helper()
	bounds, err := resolveLimits(Limits{})
	if err != nil {
		t.Fatal(err)
	}
	era := NewEra(nil)
	era.state = eraLegacy
	return &checkedRoundTripper{next: next, limits: bounds, failure: NewFailure(), era: era, raw: NewRawResults(), get: &http.Client{Transport: next}}
}

// sessionPost is a POST of body; session adds the session ID go-sdk sends on
// every request after initialize.
func sessionPost(t *testing.T, ctx context.Context, body string, session bool) *http.Request {
	t.Helper()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://server.invalid/mcp", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	if session {
		request.Header.Set("Mcp-Session-Id", "session-1")
	}
	return request
}

func answer(request *http.Request, status int, contentType string, body io.ReadCloser) *http.Response {
	return &http.Response{StatusCode: status, Status: http.StatusText(status), Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header: http.Header{"Content-Type": {contentType}}, Body: body, Request: request}
}

func notFound(request *http.Request) (*http.Response, error) {
	return answer(request, http.StatusNotFound, "text/plain", io.NopCloser(strings.NewReader("session not found\n"))), nil
}

// expiredWith waits for the session's failure and checks that it is the
// missing session, with the first 404's message.
func expiredWith(t *testing.T, failure *Failure, message string) {
	t.Helper()
	if !awaitClosed(t, "the drained session's failure", failure.Done()) {
		return
	}
	err := failure.Err()
	if !errors.Is(err, sdk.ErrSessionMissing) || !strings.Contains(err.Error(), message) {
		t.Errorf("FAIL session failure: %v; want the missing session, %q", err, message)
	}
}

// 0029 R65 (amends R64 and 0016 FA33): whichever of a legacy session's
// requests is answered 404 first starts the expiry; a 404 go-sdk would not
// count, and a modern session's, change nothing.
func TestLegacy404StartsExpiry(t *testing.T) {
	t.Run("call", func(t *testing.T) {
		var sent atomic.Int32
		trip := legacyTrip(t, func(request *http.Request) (*http.Response, error) {
			sent.Add(1)
			return notFound(request)
		})
		other, err := trip.failure.Admit()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := trip.RoundTrip(sessionPost(t, context.Background(), legacyCall, true)); !errors.Is(err, sdk.ErrSessionMissing) {
			t.Errorf("FAIL call answered 404: %v; want the missing session", err)
		}
		if trip.failure.Expired() == nil {
			t.Error("FAIL a POST's 404 did not start the expiry")
		}
		if err := trip.failure.Err(); err != nil {
			t.Errorf("FAIL the session failed at once with an operation in flight: %v", err)
		}
		if _, err := trip.failure.Admit(); !errors.Is(err, sdk.ErrSessionMissing) {
			t.Errorf("FAIL an operation was admitted after the 404: %v", err)
		}
		if _, err := trip.RoundTrip(sessionPost(t, context.Background(), legacyCall, true)); !errors.Is(err, sdk.ErrSessionMissing) || sent.Load() != 1 {
			t.Errorf("FAIL a call after the 404: %v, %d sent; want the missing session and nothing sent", err, sent.Load()-1)
		}
		// A later 404 (the GET reopen's) joins the same expiry; the first error
		// is kept (row 50).
		_, _ = trip.expire(&Error{Kind: sdk.ErrSessionMissing, Message: "legacy session expired: the GET stream reopen was answered HTTP 404"})
		other()
		expiredWith(t, trip.failure, "a request was answered HTTP 404")
	})
	t.Run("notification", func(t *testing.T) {
		trip := legacyTrip(t, notFound)
		other, err := trip.failure.Admit()
		if err != nil {
			t.Fatal(err)
		}
		response, err := trip.RoundTrip(sessionPost(t, context.Background(), legacyNotification, true))
		if err != nil || response.StatusCode != http.StatusAccepted {
			t.Errorf("FAIL notification answered 404: %v, %v; want it accepted locally", response, err)
		}
		if trip.failure.Expired() == nil {
			t.Error("FAIL a notification's 404 did not start the expiry")
		}
		other()
		expiredWith(t, trip.failure, "a request was answered HTTP 404")
	})
	t.Run("library-notice", func(t *testing.T) {
		trip := legacyTrip(t, notFound)
		trip.cancelRequest(sessionPost(t, context.Background(), legacyCall, true), []byte("1"), context.Canceled)
		if !awaitClosed(t, "the expiry after the notice's 404", trip.failure.Expiring()) {
			return
		}
		expiredWith(t, trip.failure, "cancel notice was answered HTTP 404")
	})
	t.Run("jsonrpc-error-404", func(t *testing.T) {
		const reply = `{"jsonrpc":"2.0","id":1,"error":{"code":-32601,"message":"gone"}}`
		trip := legacyTrip(t, func(request *http.Request) (*http.Response, error) {
			return answer(request, http.StatusNotFound, "application/json", io.NopCloser(strings.NewReader(reply))), nil
		})
		response, err := trip.RoundTrip(sessionPost(t, context.Background(), legacyCall, true))
		if err != nil || response.StatusCode != http.StatusNotFound {
			t.Fatalf("FAIL JSON-RPC error 404: %v, %v; want it handed to go-sdk", response, err)
		}
		if body, err := io.ReadAll(response.Body); err != nil || string(body) != reply {
			t.Errorf("FAIL JSON-RPC error 404 body: %q, %v; want %q", body, err, reply)
		}
		if expired := trip.failure.Expired(); expired != nil {
			t.Errorf("FAIL a JSON-RPC error 404 started the expiry: %v", expired)
		}
	})
	t.Run("no-session-id", func(t *testing.T) {
		trip := legacyTrip(t, notFound)
		response, err := trip.RoundTrip(sessionPost(t, context.Background(), legacyCall, false))
		if err != nil || response.StatusCode != http.StatusNotFound {
			t.Errorf("FAIL 404 without a session ID: %v, %v; want it handed to go-sdk", response, err)
		}
		if expired := trip.failure.Expired(); expired != nil {
			t.Errorf("FAIL a 404 without a session ID started the expiry: %v", expired)
		}
	})
	t.Run("modern", func(t *testing.T) {
		trip := legacyTrip(t, notFound)
		trip.era.state = eraModern
		request := sessionPost(t, context.Background(), legacyNotification, true)
		request.Header.Set("MCP-Protocol-Version", protocol.ProtocolRevision)
		request.Header.Set("Mcp-Method", "notifications/progress")
		response, err := trip.RoundTrip(request)
		if err != nil || response.StatusCode != http.StatusNotFound {
			t.Errorf("FAIL modern 404: %v, %v; want it handed to go-sdk", response, err)
		}
		if expired := trip.failure.Expired(); expired != nil {
			t.Errorf("FAIL a modern 404 started the expiry: %v", expired)
		}
	})
	t.Run("closing", func(t *testing.T) {
		trip := legacyTrip(t, notFound)
		trip.drainWatched = make(chan struct{})
		other, err := trip.failure.Admit()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := trip.RoundTrip(sessionPost(t, context.Background(), legacyCall, true)); !errors.Is(err, sdk.ErrSessionMissing) {
			t.Errorf("FAIL call answered 404: %v; want the missing session", err)
		}
		trip.failure.BeginShutdown()
		other()
		if !awaitClosed(t, "the drain watcher", trip.drainWatched) {
			return
		}
		if err := trip.failure.Err(); err != nil {
			t.Errorf("FAIL a closing session was failed as expired: %v", err)
		}
	})
}

// ctxBody is a response body that blocks until its request's context ends.
type ctxBody struct {
	ctx     context.Context
	once    sync.Once
	started chan struct{}
}

func (b *ctxBody) Read([]byte) (int, error) {
	b.once.Do(func() { close(b.started) })
	<-b.ctx.Done()
	return 0, b.ctx.Err()
}

func (b *ctxBody) Close() error { return nil }

// isNotice reports the library's own cancel notice, which these tests accept.
func isNotice(request *http.Request) bool {
	if request.Body == nil {
		return false
	}
	body, _ := io.ReadAll(request.Body)
	request.Body = io.NopCloser(bytes.NewReader(body))
	return bytes.Contains(body, []byte("notifications/cancelled"))
}

// 0029 R66: a client close that aborts at its drain bound ends every request
// still pending in the transport with the session's closed error and sends no
// cancel notice; a reply already read, and a caller's own cancel, are as
// before.
func TestClosedSessionEndsPendingPOST(t *testing.T) {
	abort := &Error{Kind: ErrInterrupted, Cause: context.DeadlineExceeded, Message: "client close incomplete", OutcomeUnknown: true}
	closeAtBound := func(trip *checkedRoundTripper) {
		trip.failure.BeginShutdown()
		trip.failure.Finish(abort)
		trip.failure.EndRequests()
	}
	// pending starts one call through trip and returns its outcome channel.
	pending := func(ctx context.Context, trip *checkedRoundTripper, t *testing.T) <-chan error {
		result := make(chan error, 1)
		go func() {
			response, err := trip.RoundTrip(sessionPost(t, ctx, legacyCall, true))
			if err == nil {
				_, err = io.ReadAll(response.Body)
			}
			result <- err
		}()
		return result
	}
	ended := func(t *testing.T, trip *checkedRoundTripper, result <-chan error) {
		t.Helper()
		done := make(chan struct{})
		var err error
		go func() { err = <-result; close(done) }()
		if !awaitClosed(t, "the pending call's end", done) {
			return
		}
		if !errors.Is(err, abort) {
			t.Errorf("FAIL pending call: %v; want the session's closed error", err)
		}
		if !trip.cancels.claim([]byte("1")) {
			t.Error("FAIL a cancel notice was claimed for a call the close ended")
		}
	}
	t.Run("headers", func(t *testing.T) {
		arrived := make(chan struct{})
		trip := legacyTrip(t, func(request *http.Request) (*http.Response, error) {
			if isNotice(request) {
				return answer(request, http.StatusAccepted, "text/plain", http.NoBody), nil
			}
			close(arrived)
			<-request.Context().Done()
			return nil, request.Context().Err()
		})
		result := pending(context.Background(), trip, t)
		if !awaitClosed(t, "the POST at the server", arrived) {
			return
		}
		closeAtBound(trip)
		ended(t, trip, result)
	})
	for _, mode := range []string{"json-body", "sse"} {
		t.Run(mode, func(t *testing.T) {
			started := make(chan struct{})
			trip := legacyTrip(t, func(request *http.Request) (*http.Response, error) {
				if isNotice(request) {
					return answer(request, http.StatusAccepted, "text/plain", http.NoBody), nil
				}
				contentType := "application/json"
				if mode == "sse" {
					contentType = "text/event-stream"
				}
				return answer(request, http.StatusOK, contentType, &ctxBody{ctx: request.Context(), started: started}), nil
			})
			result := pending(context.Background(), trip, t)
			if !awaitClosed(t, "the reply body's read", started) {
				return
			}
			closeAtBound(trip)
			if mode == "json-body" {
				ended(t, trip, result)
				return
			}
			// An SSE call ends with its interruption reply; go-sdk classifies it
			// by the session's error.
			done := make(chan struct{})
			var err error
			go func() { err = <-result; close(done) }()
			if !awaitClosed(t, "the SSE stream's end", done) {
				return
			}
			if err != nil {
				t.Errorf("FAIL SSE stream: %v; want the call's interruption reply", err)
			}
			if !trip.cancels.claim([]byte("1")) {
				t.Error("FAIL a cancel notice was claimed for a stream the close ended")
			}
		})
	}
	t.Run("reply-read", func(t *testing.T) {
		const reply = `{"jsonrpc":"2.0","id":1,"result":{"content":[]}}`
		trip := legacyTrip(t, func(request *http.Request) (*http.Response, error) {
			return answer(request, http.StatusOK, "application/json", io.NopCloser(strings.NewReader(reply))), nil
		})
		response, err := trip.RoundTrip(sessionPost(t, context.Background(), legacyCall, true))
		if err != nil {
			t.Fatalf("FAIL reply: %v", err)
		}
		closeAtBound(trip)
		if body, err := io.ReadAll(response.Body); err != nil || string(body) != reply {
			t.Errorf("FAIL reply read before the close: %q, %v; want %q", body, err, reply)
		}
	})
	t.Run("caller-cancel", func(t *testing.T) {
		arrived := make(chan struct{})
		trip := legacyTrip(t, func(request *http.Request) (*http.Response, error) {
			if isNotice(request) {
				return answer(request, http.StatusAccepted, "text/plain", http.NoBody), nil
			}
			close(arrived)
			<-request.Context().Done()
			return nil, request.Context().Err()
		})
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		result := pending(ctx, trip, t)
		if !awaitClosed(t, "the POST at the server", arrived) {
			return
		}
		cancel()
		done := make(chan struct{})
		var err error
		go func() { err = <-result; close(done) }()
		if !awaitClosed(t, "the cancelled call's end", done) {
			return
		}
		if !errors.Is(err, context.Canceled) || errors.Is(err, abort) {
			t.Errorf("FAIL caller cancel: %v; want the caller's own context error", err)
		}
		if trip.cancels.claim([]byte("1")) {
			t.Error("FAIL no cancel notice was claimed for the caller's cancel (FA38d-1)")
		}
	})
}
