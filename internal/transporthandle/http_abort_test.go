package transporthandle

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type abortTestWriter struct {
	*httptest.ResponseRecorder
	mu           sync.Mutex
	deadlines    []time.Time
	writeErr     error
	flushErr     error
	deadlineErr  error
	short        bool
	started      chan struct{}
	release      chan struct{}
	startOnce    sync.Once
	abortOnce    sync.Once
	abortStarted chan struct{}
	abortRelease chan struct{}
}

func (w *abortTestWriter) SetWriteDeadline(deadline time.Time) error {
	w.mu.Lock()
	w.deadlines = append(w.deadlines, deadline)
	w.mu.Unlock()
	if w.abortStarted != nil {
		close(w.abortStarted)
		<-w.abortRelease
	}
	if w.release != nil {
		w.abortOnce.Do(func() { close(w.release) })
	}
	return w.deadlineErr
}

func (w *abortTestWriter) Write(body []byte) (int, error) {
	if w.started != nil {
		w.startOnce.Do(func() { close(w.started) })
		<-w.release
		return 0, io.ErrClosedPipe
	}
	if w.writeErr != nil {
		return 0, w.writeErr
	}
	if w.short {
		return len(body) - 1, nil
	}
	return w.ResponseRecorder.Write(body)
}

func (w *abortTestWriter) FlushError() error { return w.flushErr }

type abortOpaqueWriter struct{ http.ResponseWriter }

func (w abortOpaqueWriter) FlushError() error {
	return http.NewResponseController(w.ResponseWriter).Flush()
}

type abortUnwrapper struct{ http.ResponseWriter }

func (w *abortUnwrapper) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func abortGuard(t *testing.T, writer http.ResponseWriter, scope *responseScope) *responseGuard {
	t.Helper()
	_, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	guard := &responseGuard{target: writer, header: make(http.Header), limits: defaults(t),
		failure: NewFailure(), cancel: cancel, scope: scope, sent: true}
	guard.header.Set("Content-Type", "text/event-stream")
	if err := scope.claim(guard, true); err != nil {
		t.Error(err)
	}
	guard.failure.Attach(httpAbort{guard: guard, cancel: cancel})
	t.Cleanup(scope.finish)
	return guard
}

func TestHTTPAbortHA02Capability(t *testing.T) {
	writer := &abortTestWriter{ResponseRecorder: httptest.NewRecorder()}
	for _, wrapped := range []http.ResponseWriter{writer, &abortUnwrapper{writer}} {
		scope := newResponseScope(wrapped)
		if err := scope.claim(&responseGuard{}, true); err != nil {
			t.Errorf("FAIL HA02.direct-capability: %v", err)
		}
		scope.finish()
	}
	for _, wrapped := range []http.ResponseWriter{abortOpaqueWriter{writer}, httptest.NewRecorder()} {
		scope := newResponseScope(wrapped)
		if err := scope.claim(&responseGuard{}, true); !errors.Is(err, errHTTPAbortUnavailable) {
			t.Errorf("FAIL HA02.missing-capability: %v", err)
		}
		scope.finish()
	}
	cycle := &abortUnwrapper{}
	cycle.ResponseWriter = cycle
	if scope := newResponseScope(cycle); scope.deadline != nil {
		t.Error("FAIL HA02.cyclic-unwrap")
	}
	if len(writer.deadlines) != 0 {
		t.Error("FAIL HA04.discovery-changed-deadline")
	}
}

func TestHTTPAbortHA03Ownership(t *testing.T) {
	writer := &abortTestWriter{ResponseRecorder: httptest.NewRecorder()}
	scope := newResponseScope(writer)
	owner, foreign := &responseGuard{}, &responseGuard{}
	if err := scope.claim(owner, true); err != nil {
		t.Fatal(err)
	}
	if err := scope.claim(foreign, true); !errors.Is(err, io.ErrClosedPipe) {
		t.Errorf("FAIL HA03.reused-binding: %v", err)
	}
	if err := scope.interrupt(foreign); !errors.Is(err, io.ErrClosedPipe) {
		t.Errorf("FAIL HA03.foreign-abort: %v", err)
	}
	scope.retire()
	if err := scope.interrupt(owner); !errors.Is(err, io.ErrClosedPipe) {
		t.Errorf("FAIL HA03.retired-abort: %v", err)
	}
	scope.finish()
	if err := scope.claim(owner, true); !errors.Is(err, io.ErrClosedPipe) {
		t.Errorf("FAIL HA03.expired-binding: %v", err)
	}
	if len(writer.deadlines) != 0 {
		t.Error("FAIL HA03.unowned-deadline-change")
	}
}

func TestHTTPAbortHA04Emission(t *testing.T) {
	fault := errors.New("deliberate flush fault")
	abortFault := errors.New("deliberate abort fault")
	for _, mode := range []string{"normal", "short", "flush", "write", "blocked"} {
		t.Run(mode, func(t *testing.T) {
			writer := &abortTestWriter{ResponseRecorder: httptest.NewRecorder()}
			var expected error
			switch mode {
			case "short":
				writer.short, expected = true, io.ErrShortWrite
			case "flush":
				writer.flushErr, writer.deadlineErr, expected = fault, abortFault, fault
			case "write":
				writer.writeErr, expected = fault, fault
			case "blocked":
				writer.started, writer.release = make(chan struct{}), make(chan struct{})
				expected = context.Canceled
			}
			scope := newResponseScope(writer)
			guard := abortGuard(t, abortOpaqueWriter{writer}, scope)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if mode == "blocked" {
				go func() { <-writer.started; cancel() }()
			}
			err := guard.emit(ctx, []byte(validResponse))
			if expected == nil {
				if err != nil || len(writer.deadlines) != 0 {
					t.Errorf("FAIL HA04.normal-preserves-deadline: %v %v", err, writer.deadlines)
				}
				return
			}
			var interrupted *Error
			if !errors.Is(err, expected) || !errors.As(err, &interrupted) || !interrupted.OutcomeUnknown {
				t.Errorf("FAIL HA04.emission-cause-uncertainty: %v", err)
			}
			if mode == "flush" && (!errors.Is(guard.failure.Err(), fault) || !errors.Is(guard.failure.Err(), abortFault)) {
				t.Errorf("FAIL HA04.secondary-abort-cause: %v", guard.failure.Err())
			}
			if len(writer.deadlines) != 1 || writer.deadlines[0].IsZero() {
				t.Errorf("FAIL HA04.abort-deadline: %v", writer.deadlines)
			}
		})
	}
}

func TestHTTPAbortHA04Join(t *testing.T) {
	writer := &abortTestWriter{ResponseRecorder: httptest.NewRecorder(),
		abortStarted: make(chan struct{}), abortRelease: make(chan struct{})}
	scope := newResponseScope(writer)
	owner := &responseGuard{}
	if err := scope.claim(owner, true); err != nil {
		t.Fatal(err)
	}
	aborted := make(chan error, 1)
	go func() { aborted <- scope.interrupt(owner) }()
	<-writer.abortStarted
	finished := make(chan struct{})
	go func() { scope.finish(); close(finished) }()
	select {
	case <-finished:
		t.Error("FAIL HA04.abort-not-joined")
	case <-time.After(20 * time.Millisecond):
	}
	close(writer.abortRelease)
	if err := <-aborted; err != nil {
		t.Errorf("FAIL HA04.abort-error: %v", err)
	}
	<-finished
	if err := scope.interrupt(owner); !errors.Is(err, io.ErrClosedPipe) || len(writer.deadlines) != 1 {
		t.Errorf("FAIL HA04.late-abort: %v %v", err, writer.deadlines)
	}
}

func TestHTTPAbortHA05Assembly(t *testing.T) {
	if _, err := HTTPAbortBoundary(nil); err == nil {
		t.Error("FAIL HA05.nil-handler")
	}
	var first *responseScope
	inner, err := HTTPAbortBoundary(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		second, _ := r.Context().Value(responseScopeKey{}).(*responseScope)
		if first == nil || second != first {
			t.Error("FAIL HA05.nested-scope")
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	if err != nil {
		t.Fatal(err)
	}
	duplicate, err := HTTPAbortBoundary(inner)
	if err != nil || duplicate != inner {
		t.Errorf("FAIL HA05.duplicate: %v", err)
	}
	outer, err := HTTPAbortBoundary(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		first, _ = r.Context().Value(responseScopeKey{}).(*responseScope)
		inner.ServeHTTP(abortOpaqueWriter{w}, r)
	}))
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	outer.ServeHTTP(response, httptest.NewRequest("GET", "/", nil))
	if response.Code != http.StatusNoContent || first.active {
		t.Error("FAIL HA05.scope-lifetime")
	}
}

func TestHTTPAbortHA04WriteTimeout(t *testing.T) {
	completed := make(chan struct{})
	boundary, err := HTTPAbortBoundary(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope := r.Context().Value(responseScopeKey{}).(*responseScope)
		guard := abortGuard(t, abortOpaqueWriter{w}, scope)
		time.Sleep(80 * time.Millisecond)
		if err := guard.emit(r.Context(), []byte(validResponse)); err == nil {
			t.Error("FAIL HA04.application-timeout-cleared")
		}
		close(completed)
	}))
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(boundary)
	server.Config.WriteTimeout = 20 * time.Millisecond
	server.Start()
	defer server.Close()
	client := server.Client()
	client.Timeout = 3 * time.Second
	response, err := client.Get(server.URL)
	if err == nil {
		_ = response.Body.Close()
		t.Error("FAIL HA04.expired-write-succeeded")
	}
	<-completed
}

func TestHTTPAbortHA01HTTP2Isolation(t *testing.T) {
	first := make(chan *responseScope, 1)
	secondReady, releaseSecond := make(chan struct{}), make(chan struct{})
	var connections atomic.Int32
	boundary, err := HTTPAbortBoundary(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ProtoMajor != 2 {
			t.Error("FAIL HA01.http2-not-used")
		}
		scope := r.Context().Value(responseScopeKey{}).(*responseScope)
		owner := &responseGuard{}
		if err := scope.claim(owner, true); err != nil {
			t.Error(err)
			return
		}
		if r.URL.Path == "/one" {
			w.WriteHeader(200)
			if err := http.NewResponseController(w).Flush(); err != nil {
				t.Error(err)
			}
			first <- scope
			<-secondReady
			if err := scope.interrupt(owner); err != nil {
				t.Errorf("FAIL HA01.http2-abort: %v", err)
			}
			// Hold ownership until actual IO observes the abort. Returning an
			// empty response here can race a queued deadline with END_STREAM.
			_, writeErr := io.WriteString(w, "must not be delivered")
			if writeErr == nil {
				writeErr = http.NewResponseController(w).Flush()
			}
			if writeErr == nil {
				t.Error("FAIL HA01.abort-write-succeeded")
			}
			select {
			case <-r.Context().Done():
			case <-time.After(250 * time.Millisecond):
				t.Error("FAIL HA01.abort-not-observed-before-return")
			}
			close(releaseSecond)
			return
		}
		close(secondReady)
		<-releaseSecond
		if _, err := io.WriteString(w, "second response survives"); err != nil {
			t.Errorf("FAIL HA01.other-response-aborted: %v", err)
		}
	}))
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(boundary)
	server.EnableHTTP2 = true
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			connections.Add(1)
		}
	}
	server.StartTLS()
	defer server.Close()
	client := server.Client()
	client.Timeout = 3 * time.Second
	client.Transport.(*http.Transport).MaxConnsPerHost = 1
	response, err := client.Get(server.URL + "/one")
	if err != nil {
		t.Fatal(err)
	}
	<-first
	other, err := client.Get(server.URL + "/two")
	if err != nil {
		t.Fatal(err)
	}
	body, readErr := io.ReadAll(other.Body)
	closeErr := other.Body.Close()
	_, interrupted := io.ReadAll(response.Body)
	firstClose := response.Body.Close()
	if readErr != nil || closeErr != nil || string(body) != "second response survives" || interrupted == nil || connections.Load() != 1 {
		t.Errorf("FAIL HA01.response-isolation: %q %v %v interrupted=%v connections=%d", body, readErr, closeErr, interrupted, connections.Load())
	}
	if firstClose != nil && !strings.Contains(firstClose.Error(), "stream") {
		t.Errorf("FAIL HA01.first-close: %v", firstClose)
	}
}
