package mcp

import (
	"context"
	legacyjson "encoding/json"
	"errors"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func (s *Server) liveReceiving() sdk.Middleware {
	return func(dispatch sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, request sdk.Request) (sdk.Result, error) {
			ctx = context.WithValue(ctx, serverOwnerKey{}, s)
			snapshot := s.chainSnapshot()
			observe := snapshot.observe
			snapshot.observe = nil
			guarded := func(ctx context.Context, method string, request sdk.Request) (sdk.Result, error) {
				ctx, request, err := s.checkIngress(ctx, method, request)
				if err != nil {
					return nil, err
				}
				ctx, operation, err := s.beginOperation(ctx, method, request)
				if err != nil {
					return nil, err
				}
				defer operation.finish()
				identity := operationIdentity(request)
				checkedDispatch := func(ctx context.Context, method string, forwarded sdk.Request) (sdk.Result, error) {
					if operationIdentity(forwarded) != identity {
						return nil, typed(ErrProtocol, "middleware changed authorized operation identity", nil)
					}
					if ctx.Value(operationKey{}) != operation {
						return nil, typed(ErrProtocol, "middleware changed active request context", nil)
					}
					// WithoutCancel retains values but must not detach the actual
					// handler from connection/client cancellation.
					child, cancel := context.WithCancel(ctx)
					stop := context.AfterFunc(operation.ctx, cancel)
					defer func() { stop(); cancel() }()
					return dispatch(child, method, forwarded)
				}
				result, err := snapshot.wrap(checkedDispatch)(ctx, method, request)
				if err != nil {
					return nil, err
				}
				if result != nil {
					if _, err := middlewareResult(method, result); err != nil {
						return nil, typed(ErrProtocol, "final result rejected", err)
					}
				}
				return result, nil
			}
			var next sdk.MethodHandler = guarded
			if observe != nil {
				next = observationMiddleware(observe)(next)
			}
			result, err := next(ctx, method, request)
			if err != nil {
				var classified *TypedError
				if errors.As(err, &classified) {
					return nil, typed(classified.Kind, classified.Msg, err)
				}
				return nil, operationError(ctx, ErrInternal, "operation rejected", err)
			}
			return result, nil
		}
	}
}

func operationIdentity(request sdk.Request) string {
	switch value := request.(type) {
	case *sdk.CallToolRequest:
		return "tool:" + value.Params.Name
	case *sdk.GetPromptRequest:
		return "prompt:" + value.Params.Name
	case *sdk.ReadResourceRequest:
		return "resource:" + value.Params.URI
	case *sdk.SubscriptionsListenRequest:
		body, err := legacyjson.Marshal(value.Params.Notifications)
		if err != nil {
			return "invalid subscription"
		}
		return "subscription:" + string(body)
	case *sdk.CompleteRequest:
		body, err := legacyjson.Marshal(value.Params.Ref)
		if err != nil {
			return "invalid completion"
		}
		return "completion:" + string(body)
	default:
		return ""
	}
}

func (s *Server) checkIngress(ctx context.Context, method string, request sdk.Request) (context.Context, sdk.Request, error) {
	if err := mandatoryGate(ctx, method, request); err != nil {
		return ctx, request, typed(ErrProtocol, "invalid request", err)
	}
	if _, err := middlewareRequest(ctx, method, request); err != nil {
		return ctx, request, typed(ErrProtocol, "canonical request rejected", err)
	}
	s.mu.Lock()
	var registration registration
	available := true
	switch {
	case method == "tools/call":
		call, ok := request.(*sdk.CallToolRequest)
		if !ok || call.Params == nil {
			available = false
			break
		}
		registration, available = s.registered["tool:"+call.Params.Name]
	case strings.HasPrefix(method, "tools/"):
		available = s.hasKind("tool")
	case method == "prompts/get":
		prompt, ok := request.(*sdk.GetPromptRequest)
		if !ok || prompt.Params == nil {
			available = false
			break
		}
		registration, available = s.registered["prompt:"+prompt.Params.Name]
	case strings.HasPrefix(method, "prompts/"):
		available = s.hasKind("prompt")
	case strings.HasPrefix(method, "resources/"):
		available = s.hasKind("resource") || s.hasKind("resource-template")
	case method == "completion/complete":
		available = s.opts.Completion != nil
	}
	s.mu.Unlock()
	if !available {
		return ctx, request, typed(ErrProtocol, "capability or registration unavailable", nil)
	}
	if prompt, ok := request.(*sdk.GetPromptRequest); ok {
		if err := checkPromptArguments(registration.required, prompt.Params.Arguments); err != nil {
			return ctx, request, err
		}
	}
	if call, ok := request.(*sdk.CallToolRequest); ok {
		raw, err := normalizedToolInput(ctx, call.Params.Name, call.Params.Arguments, registration.input)
		if err != nil {
			return ctx, request, typed(ErrProtocol, "tool arguments rejected", err)
		}
		copy := *call
		params := *call.Params
		params.Arguments = raw
		copy.Params = &params
		ctx = context.WithValue(ctx, inputProjectionKey{}, inputProjection{name: params.Name, raw: raw})
		return ctx, &copy, nil
	}
	return ctx, request, nil
}

// hasKind requires the registry lock; registration never holds it around user code.
func (s *Server) hasKind(kind string) bool {
	for _, item := range s.registered {
		if item.kind == kind {
			return true
		}
	}
	return false
}
