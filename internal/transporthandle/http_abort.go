package transporthandle

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sync"
	"time"
)

type responseScopeKey struct{}

type writeDeadlineSetter interface {
	SetWriteDeadline(time.Time) error
}

var errHTTPAbortUnavailable = errors.New("transport: HTTP response abort capability unavailable")

// responseScope owns uses of one borrowed response's abort capability. It never
// changes a deadline to discover support and never outlives its ServeHTTP call.
type responseScope struct {
	mu       sync.Mutex
	active   bool
	retired  bool
	owner    *responseGuard
	deadline writeDeadlineSetter
	users    sync.WaitGroup
	abort    sync.Once
	abortErr error
}

func newResponseScope(writer http.ResponseWriter) *responseScope {
	scope := &responseScope{active: true}
	// Bound malformed or cyclic application Unwrap chains without invoking an
	// unsupported controller operation or changing the application's deadline.
	for range 64 {
		if setter, ok := writer.(writeDeadlineSetter); ok {
			scope.deadline = setter
			break
		}
		unwrapper, ok := writer.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			break
		}
		writer = unwrapper.Unwrap()
	}
	return scope
}

func (s *responseScope) claim(owner *responseGuard, required bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if owner == nil || !s.active || s.retired || s.owner != nil {
		return io.ErrClosedPipe
	}
	if required && s.deadline == nil {
		return errHTTPAbortUnavailable
	}
	s.owner = owner
	return nil
}

func (s *responseScope) acquire(owner *responseGuard) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.active || s.retired || s.owner != owner {
		return io.ErrClosedPipe
	}
	s.users.Add(1)
	return nil
}

func (s *responseScope) interrupt(owner *responseGuard) error {
	if err := s.acquire(owner); err != nil {
		return err
	}
	defer s.users.Done()
	s.abort.Do(func() {
		if s.deadline == nil {
			s.abortErr = errHTTPAbortUnavailable
			return
		}
		// A past deadline interrupts this response. In HTTP/2 this belongs to
		// the stream; no shared connection is acquired or closed here.
		s.abortErr = s.deadline.SetWriteDeadline(time.Unix(1, 0))
	})
	return s.abortErr
}

func (s *responseScope) finish() {
	s.mu.Lock()
	s.active = false
	s.mu.Unlock()
	// No Add can begin after active becomes false. Existing IO and abort users
	// finish before the caller returns the borrowed ResponseWriter.
	s.users.Wait()
}

func (s *responseScope) retire() {
	s.mu.Lock()
	s.retired = true
	s.mu.Unlock()
}

type httpAbortBoundary struct{ next http.Handler }

// HTTPAbortBoundary retains response-local interruption before middleware can
// hide optional ResponseWriter methods. See the public transport wrapper.
func HTTPAbortBoundary(next http.Handler) (http.Handler, error) {
	if next == nil {
		return nil, errors.New("transport: HTTP abort boundary requires a handler")
	}
	if _, ok := next.(*httpAbortBoundary); ok {
		return next, nil
	}
	return &httpAbortBoundary{next: next}, nil
}

func (h *httpAbortBoundary) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	if _, ok := request.Context().Value(responseScopeKey{}).(*responseScope); ok {
		// Nested boundaries share the outer request's lifetime. Only the actual
		// protocol guard may claim it, once; expired/reused claims fail closed.
		h.next.ServeHTTP(writer, request)
		return
	}
	scope := newResponseScope(writer)
	defer scope.finish()
	ctx := context.WithValue(request.Context(), responseScopeKey{}, scope)
	h.next.ServeHTTP(writer, request.WithContext(ctx))
}
