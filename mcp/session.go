package mcp

import (
	"context"
	"errors"
	"github.com/maccavelli/go-mcp-lib/internal/transporthandle"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
)

// ServerSession is an owned server-side connection handle. The SDK
// session stays inside; the public surface is context-first and never
// exposes a mutable global routing authority.
type ServerSession struct {
	sdk        *sdk.ServerSession
	failure    *transporthandle.Failure
	connection *serverConnection
}

// ID returns the connection's stable session identifier.
func (s *ServerSession) ID() string {
	if s == nil || s.sdk == nil {
		return ""
	}
	return s.sdk.ID()
}

// Ping checks liveness with the caller's deadline.
func (s *ServerSession) Ping(ctx context.Context) (returnedErr error) {
	defer func() { returnedErr = s.transportFailure(returnedErr) }()
	if s == nil || s.sdk == nil {
		return errors.New("mcp: session is closed")
	}
	if err := s.sdk.Ping(ctx, nil); err != nil {
		return operationError(ctx, ErrTransport, "ping failed", err)
	}
	return nil
}

// NotifyProgress reports progress on a long-running request to
// the connected client, scoped to this session's connection.
func (s *ServerSession) NotifyProgress(ctx context.Context, progressToken string, progress float64, message string) (returnedErr error) {
	defer func() { returnedErr = s.transportFailure(returnedErr) }()
	if s == nil || s.sdk == nil {
		return errors.New("mcp: session is closed")
	}
	if progressToken == "" {
		return errors.New("mcp: progress token is required")
	}
	params := &sdk.ProgressNotificationParams{
		Progress:      progress,
		ProgressToken: progressToken,
	}
	params.Message = message
	return s.NotifyProgressWithParams(ctx, params)
}

// NotifyProgressWithParams supports canonical string and numeric progress tokens.
func (s *ServerSession) NotifyProgressWithParams(ctx context.Context, params *mcplib.ProgressNotificationParams) (returnedErr error) {
	defer func() { returnedErr = s.transportFailure(returnedErr) }()
	if s == nil || s.sdk == nil {
		return typed(ErrTransport, "session is unavailable", nil)
	}
	if err := validateProgress(params); err != nil {
		return err
	}
	snapshot, err := cloneValue(params)
	if err != nil {
		return typed(ErrProtocol, "progress parameters rejected", err)
	}
	err = s.sdk.NotifyProgress(ctx, snapshot)
	if err != nil {
		return typed(ErrTransport, "notify progress", err)
	}
	return nil
}

// Elicit asks the connected client's user for structured input. The
// request blocks with the caller's deadline and routes through this
// session only.
func (s *ServerSession) Elicit(ctx context.Context, message string, schema any) (returned *mcplib.ElicitResult, returnedErr error) {
	defer func() {
		returnedErr = s.transportFailure(returnedErr)
		if returnedErr != nil {
			returned = nil
		}
	}()
	if s == nil || s.sdk == nil {
		return nil, errors.New("mcp: session is closed")
	}
	if message == "" {
		return nil, errors.New("mcp: elicitation message is required")
	}
	if schema == nil {
		return nil, errors.New("mcp: elicitation schema is required")
	}
	result, err := s.sdk.Elicit(ctx, &sdk.ElicitParams{
		Message:         message,
		RequestedSchema: schema,
	})
	if err != nil {
		return nil, typed(ErrToolCall, "elicit", err)
	}
	return result, nil
}

// Close tears the connection down. It is safe to call more than once.
func (s *ServerSession) Close() (returnedErr error) {
	defer func() { returnedErr = s.transportFailure(returnedErr) }()
	if s == nil || s.sdk == nil {
		return nil
	}
	return s.Shutdown(context.Background())
}
