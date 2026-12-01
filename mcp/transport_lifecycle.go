package mcp

import (
	"context"
	"errors"
	"net/http"

	"github.com/maccavelli/go-mcp-lib/internal/transporthandle"
)

// HTTPServerOptions configure owned HTTP assembly without exposing SDK options.
type HTTPServerOptions = transporthandle.HTTPServerOptions

// HTTPHandler serves both protocol eras on one endpoint over an application
// listener: modern stateless POSTs and legacy sessions (EI06).
// The application owns listener, TLS, authentication and HTTP shutdown.
func (s *Server) HTTPHandler(options *HTTPServerOptions) (http.Handler, error) {
	if s == nil {
		return nil, typed(ErrRegistration, "server is required", nil)
	}
	handler, err := transporthandle.HTTPHandler(s.sdk, s.opts.ProtocolVersions, options)
	if err != nil {
		return nil, typed(ErrRegistration, "HTTP configuration rejected", err)
	}
	return handler, nil
}

func transportFailure(failure *transporthandle.Failure, fallback error) error {
	if failure == nil || failure.Err() == nil {
		return fallback
	}
	cause := failure.Err()
	kind := ErrTransport
	if errors.Is(cause, transporthandle.ErrWire) {
		kind = ErrProtocol
	}
	if errors.Is(cause, transporthandle.ErrLimit) {
		kind = ErrResourceLimit
	}
	if errors.Is(cause, context.Canceled) || errors.Is(cause, context.DeadlineExceeded) {
		kind = ErrCancelled
	}
	return typed(kind, "connection terminated", cause)
}

func (s *ClientSession) transportFailure(fallback error) error {
	if s == nil {
		return fallback
	}
	return transportFailure(s.failure, fallback)
}

func (s *ServerSession) transportFailure(fallback error) error {
	if s == nil {
		return fallback
	}
	return transportFailure(s.failure, fallback)
}

// operationFailure classifies one operation's error by the retained transport
// cause. A completed operation keeps its outcome: a failure recorded after the
// peer's response arrived (a child that answers and then exits) ends the
// session, which Wait and Err report, but never rewrites that result (FA22).
func (s *ClientSession) operationFailure(err error) error {
	if err == nil {
		return nil
	}
	return s.transportFailure(err)
}

// operationFailure is the server form: a completed operation keeps its outcome.
func (s *ServerSession) operationFailure(err error) error {
	if err == nil {
		return nil
	}
	return s.transportFailure(err)
}

// Wait waits for termination or the caller deadline; it never retries operations.
func (s *ClientSession) Wait(ctx context.Context) error {
	if s == nil || s.failure == nil {
		return typed(ErrTransport, "session lifecycle unavailable", nil)
	}
	select {
	case <-ctx.Done():
		return operationError(ctx, ErrTransport, "wait cancelled", ctx.Err())
	case <-s.failure.Done():
		return s.transportFailure(nil)
	}
}

// Err returns the first retained transport cause, if any.
func (s *ClientSession) Err() error { return s.transportFailure(nil) }

// Wait observes a server connection without supervising application processes.
func (s *ServerSession) Wait(ctx context.Context) error {
	if s == nil || s.failure == nil {
		return typed(ErrTransport, "session lifecycle unavailable", nil)
	}
	select {
	case <-ctx.Done():
		return operationError(ctx, ErrTransport, "wait cancelled", ctx.Err())
	case <-s.failure.Done():
		return s.transportFailure(nil)
	}
}

// Err returns the server connection's first retained transport cause.
func (s *ServerSession) Err() error { return s.transportFailure(nil) }
