package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// Error kinds are sentinel values for errors.Is classification. Each
// carries a bounded, sanitized public message; diagnostics stay with
// the error chain, never the wire.
var (
	// ErrInternal classifies an unexpected internal operation failure.
	ErrInternal = errors.New("mcp: internal error")

	// ErrProtocol is a wire-level protocol violation: malformed
	// frames, invalid JSON-RPC shapes, unsupported revisions.
	ErrProtocol = errors.New("mcp: protocol error")

	// ErrRegistration is a rejected registration: invalid schema,
	// duplicate name, invalid handler signature.
	ErrRegistration = errors.New("mcp: registration error")

	// ErrToolCall is a failed tool invocation: schema rejection,
	// handler failure, or cancellation.
	ErrToolCall = errors.New("mcp: tool call error")

	// ErrTransport is a transport-level failure: broken pipe,
	// connection closed, TLS trust.
	ErrTransport = errors.New("mcp: transport error")

	// ErrResourceLimit is a resource limit hit: body size, event
	// size, depth, token bounds.
	ErrResourceLimit = errors.New("mcp: resource limit error")

	// ErrOverload is admission overflow: handler or queue saturation.
	ErrOverload = errors.New("mcp: overload error")

	// ErrCancelled is an operation cancelled by its caller context.
	ErrCancelled = errors.New("mcp: cancelled")
)

// Request-state failure classes. OpenState and SealState return a TypedError
// whose Kind is ErrProtocol (ErrResourceLimit for ErrStateOversized) and whose
// cause is one of these; match the class with errors.Is. No message carries
// key material, the state, or its plaintext.
var (
	// ErrStateInvalid is a request state that does not authenticate: not
	// unpadded base64url, truncated, an unknown format version, altered in any
	// byte, or sealed under a key the sealer no longer holds.
	ErrStateInvalid = errors.New("mcp: request state invalid")

	// ErrStateMismatch is an authentic request state presented on a different
	// request: another method, other parameters, or another principal.
	ErrStateMismatch = errors.New("mcp: request state bound to another request")

	// ErrStateExpired is an authentic request state presented after its TTL.
	ErrStateExpired = errors.New("mcp: request state expired")

	// ErrStateOversized is a request state longer than MaxStateBytes. Incoming
	// state is measured before any decoding or cryptography.
	ErrStateOversized = errors.New("mcp: request state oversized")
)

// TypedError classifies an error with a kind and bounded public
// message. Wrap with %w so errors.Is reaches both the sentinel and
// the underlying cause.
type TypedError struct {
	Kind  error
	Cause error
	Msg   string
}

func (e *TypedError) Error() string {
	return fmt.Sprintf("%v: %s", publicKind(e.Kind), publicMessage(e.Msg))
}

func publicKind(kind error) error {
	switch kind {
	case ErrProtocol, ErrRegistration, ErrToolCall, ErrTransport, ErrResourceLimit, ErrOverload, ErrCancelled, ErrInternal:
		return kind
	default:
		return ErrInternal
	}
}

func publicMessage(message string) string {
	var result strings.Builder
	count := 0
	for _, char := range message {
		if count == 200 {
			break
		}
		if unicode.IsControl(char) || unicode.Is(unicode.Cf, char) || char == '\u2028' || char == '\u2029' {
			char = ' '
		}
		result.WriteRune(char)
		count++
	}
	return result.String()
}

func (e *TypedError) Unwrap() error { return e.Cause }

// Is matches the kind sentinel or the cause chain.
func (e *TypedError) Is(target error) bool {
	return errors.Is(e.Kind, target) || errors.Is(e.Cause, target)
}

// As exposes the cause for errors.As, and itself for TypedError.
func (e *TypedError) As(target any) bool {
	if typed, ok := target.(**TypedError); ok {
		*typed = e
		return true
	}
	return false
}

// classify maps transport and registration call sites to typed
// errors. Callers wrap their specific context message.
func typed(kind error, msg string, cause error) *TypedError {
	return &TypedError{Kind: kind, Msg: publicMessage(msg), Cause: cause}
}

func operationError(ctx context.Context, kind error, message string, cause error) error {
	if ctx.Err() != nil {
		return typed(ErrCancelled, "operation cancelled", errors.Join(ctx.Err(), cause))
	}
	return typed(kind, message, cause)
}

// errorsAsProtocol reports a typed failure that ends the request with a
// JSON-RPC error rather than a tool error: a protocol failure, or any
// request-state failure from OpenState (an oversized state is ErrResourceLimit).
func errorsAsProtocol(err error, result **TypedError) bool {
	return errors.As(err, result) && (errors.Is(err, ErrProtocol) || errors.Is(err, ErrStateOversized))
}
