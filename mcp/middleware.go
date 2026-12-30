package mcp

import (
	"context"
	"errors"
	"reflect"
	"slices"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Middleware wraps an owned MethodHandler. Requests, connection handles and
// canonical results cross the private SDK bridge through their wire codecs.
type Middleware func(MethodHandler) MethodHandler

// serverChain snapshots observation, mandatory ingress, final-output validation,
// authorization, admission, user links and SDK dispatch, in that nesting order.
// Result validation runs on return after user transformations and short-circuits.
// Observation is trusted: it surrounds rejections as well as successful dispatch.
type serverChain struct {
	observe  Middleware // observation: surrounds everything user-visible
	user     []Middleware
	auth     Middleware
	admit    Middleware
	validate sdk.Middleware // private result validation after handler
}

// enforce is the mandatory outermost layer. It rejects before any
// user-visible middleware runs. It is not configurable.
func (c *serverChain) enforce(inner sdk.MethodHandler) sdk.MethodHandler {
	return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
		if err := mandatoryGate(ctx, method, req); err != nil {
			return nil, typed(ErrProtocol, "rejected before user middleware", err)
		}
		return inner(ctx, method, req)
	}
}

// wrap builds the full chain around the SDK's final handler.
func (c *serverChain) wrap(final sdk.MethodHandler) sdk.MethodHandler {
	next := final
	for _, v := range slices.Backward(c.user) {
		next = receivingMiddleware(v)(next)
	}
	if c.admit != nil {
		next = receivingMiddleware(c.admit)(next)
	}
	if c.auth != nil {
		next = receivingMiddleware(c.auth)(next)
	}
	if c.validate != nil {
		next = c.validate(next)
	}
	next = c.enforce(next)
	if c.observe != nil {
		next = observationMiddleware(c.observe)(next)
	}
	return next
}

// outputValidation returns the chain's final-result validation link for
// a server: results validate after the handler and after every
// transformation middleware, before emission. Tools with a declared
// output schema have their structured content checked; undeclared
// tools pass through.
func (s *Server) outputValidation() sdk.Middleware {
	return func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
			result, err := next(ctx, method, req)
			if err != nil {
				return result, err
			}
			// Only tools/call results carry structured output.
			call, ok := req.(*sdk.CallToolRequest)
			if !ok {
				return result, err
			}
			toolResult, ok := result.(*sdk.CallToolResult)
			if !ok || toolResult == nil || toolResult.NeedsInput() || toolResult.IsError {
				return result, err
			}
			if ctx.Err() != nil {
				// 0029 R23: a cancelled call stops at this pass boundary, before
				// the structured-content check.
				return nil, typed(ErrCancelled, "operation cancelled", ctx.Err())
			}
			if admitted, ok := ctx.Value(admittedToolKey{}).(admittedTool); ok && admitted.name == call.Params.Name {
				// FA24: the schema captured at admission governs, even if the
				// tool was removed or replaced while the call ran.
				if admitted.compiled == nil {
					return result, err
				}
				if toolResult.StructuredContent == nil {
					return nil, typed(ErrToolCall, "required structured output is missing", nil)
				}
				if verr := checkCompiled(call.Params.Name, admitted.compiled, toolResult.StructuredContent); verr != nil {
					return nil, verr
				}
				return result, err
			}
			if toolResult.StructuredContent == nil && s.output.required(call.Params.Name) {
				return nil, typed(ErrToolCall, "required structured output is missing", nil)
			}
			if verr := s.output.check(call.Params.Name, toolResult.StructuredContent); verr != nil {
				// Reject the emission: the result never leaves with a
				// declared-schema violation.
				return nil, verr
			}
			return result, err
		}
	}
}

// mandatoryGate is the raw/schema/version enforcement. It runs for
// every method, before user middleware can observe the request.
func mandatoryGate(ctx context.Context, method string, req sdk.Request) error {
	if method == "" {
		return errors.New("empty method")
	}
	// Raw-byte and schema validation occur in the guarded transports
	// (stage 7) before the SDK parses; this gate asserts the contract
	// at dispatch level and rejects structurally invalid requests.
	if req == nil || reflect.ValueOf(req).IsNil() {
		return errors.New("nil request")
	}
	return nil
}

// UseMiddleware appends user middleware to the server's receiving
// chain. The mandatory layer stays outside everything user-added;
// order among user middleware is call order.
func (s *Server) UseMiddleware(m ...Middleware) error {
	if s == nil {
		return errors.New("mcp: server is required")
	}
	for _, link := range m {
		if link == nil {
			return errors.New("mcp: middleware must not be nil")
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.userChain = append(s.userChain, m...)
	return nil
}

// Observation installs the observation layer, which surrounds every
// user-visible operation. Installing it twice returns an error rather
// than silently double-wrapping.
func (s *Server) Observation(m Middleware) error {
	if s == nil {
		return errors.New("mcp: server is required")
	}
	if m == nil {
		return errors.New("mcp: observation middleware must not be nil")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.observeChain != nil {
		return errors.New("mcp: observation already installed")
	}
	s.observeChain = m
	return nil
}

// Authorize installs the application authorization layer, which
// precedes side effects. Replacing an installed policy is an error:
// authorization changes require a fresh server.
func (s *Server) Authorize(m Middleware) error {
	if s == nil {
		return errors.New("mcp: server is required")
	}
	if m == nil {
		return errors.New("mcp: authorization middleware must not be nil")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.authChain != nil {
		return errors.New("mcp: authorization already installed")
	}
	s.authChain = m
	return nil
}

// Admission installs the admission layer, which precedes handler
// execution and controls concurrency. See the limits table for the
// default bounds (stage 8 wires the counts).
func (s *Server) Admission(m Middleware) error {
	if s == nil {
		return errors.New("mcp: server is required")
	}
	if m == nil {
		return errors.New("mcp: admission middleware must not be nil")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.admitChain != nil {
		return errors.New("mcp: admission already installed")
	}
	s.admitChain = m
	return nil
}

// chainSnapshot renders the current owned chain for serving; the
// mandatory gate always wraps the result.
func (s *Server) chainSnapshot() serverChain {
	s.mu.Lock()
	defer s.mu.Unlock()
	return serverChain{
		observe:  s.observeChain,
		user:     append([]Middleware(nil), s.userChain...),
		auth:     s.authChain,
		admit:    s.admitChain,
		validate: s.outputValidation(),
	}
}
