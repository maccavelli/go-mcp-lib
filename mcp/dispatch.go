package mcp

import (
	"context"
	legacyjson "encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/maccavelli/go-mcp-lib/internal/transporthandle"
	"github.com/maccavelli/go-mcp-lib/internal/validation"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	metaProtocolVersion    = "io.modelcontextprotocol/protocolVersion"
	metaClientCapabilities = "io.modelcontextprotocol/clientCapabilities"
	metaClientInfo         = "io.modelcontextprotocol/clientInfo"
)

// legacyRequestView projects a request received on a legacy session onto the
// owned 2026-07-28 request shape. Legacy requests carry no per-request _meta;
// the owned view reads the session's negotiated revision and no declared
// client capabilities. The wire input itself was admitted by the era-aware
// transport policy (EI13); notifications need no projection.
func legacyRequestView(method string, request sdk.Request) (sdk.Request, error) {
	if strings.HasPrefix(method, "notifications/") || method == "initialize" || method == "ping" || request == nil {
		return request, nil
	}
	session, ok := request.GetSession().(*sdk.ServerSession)
	if !ok || session == nil || session.InitializeParams() == nil {
		return request, nil
	}
	version := session.InitializeParams().ProtocolVersion
	if transporthandle.IsModernRevision(version) {
		return request, nil
	}
	params := map[string]any{}
	if source := request.GetParams(); source != nil {
		body, err := legacyjson.Marshal(source)
		if err != nil {
			return nil, err
		}
		if string(body) != "null" {
			if err := legacyjson.Unmarshal(body, &params); err != nil {
				return nil, err
			}
		}
	}
	meta, _ := params["_meta"].(map[string]any)
	if meta == nil {
		meta = map[string]any{}
	}
	if _, present := meta[metaProtocolVersion]; present {
		return request, nil
	}
	meta[metaProtocolVersion] = version
	if _, present := meta[metaClientCapabilities]; !present {
		meta[metaClientCapabilities] = map[string]any{}
	}
	params["_meta"] = meta
	return cloneMiddlewareRequest(request, params)
}

func legacySession(request sdk.Request) bool {
	session, ok := request.GetSession().(*sdk.ServerSession)
	return ok && session != nil && session.InitializeParams() != nil &&
		!transporthandle.IsModernRevision(session.InitializeParams().ProtocolVersion)
}

// finalResultCheck validates the emitted result in the owned shape, era-aware
// for the request's session (EI13).
func finalResultCheck(method string, request sdk.Request, result sdk.Result) error {
	_, err := middlewareResultFor(method, request, result)
	return err
}

// listCapability answers whether a list method's capability is declared
// (FA31): through ServerOptions or by a registration of that kind.
func (s *Server) listCapability(method string) (bool, bool) {
	switch method {
	case "tools/list":
		return s.opts.DeclareTools || s.hasKind("tool"), true
	case "prompts/list":
		return s.opts.DeclarePrompts || s.hasKind("prompt"), true
	case "resources/list", "resources/templates/list":
		return s.opts.DeclareResources || s.hasKind("resource") || s.hasKind("resource-template"), true
	}
	return false, false
}

func (s *Server) liveReceiving() sdk.Middleware {
	return s.liveReceivingWith(copyRequestParams)
}

// liveReceivingWith is liveReceiving with the strip's copy function as a
// parameter, so a failing copy can be injected (H18).
func (s *Server) liveReceivingWith(copier paramsCopier) sdk.Middleware {
	return func(dispatch sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, request sdk.Request) (returned sdk.Result, returnedErr error) {
			// FA07: a panic anywhere below (middleware, prompt, resource or
			// completion handlers) is a sanitized -32603 and a private event.
			// Tool handlers recover earlier, into an isError result.
			defer func() {
				if recovered := recover(); recovered != nil {
					diagnose(ctx, s.opts.Diagnostics, Diagnostic{Event: DiagnosticHandlerPanic, Detail: method + " handler panicked", Cause: panicCause(recovered)})
					returned, returnedErr = nil, &jsonrpc.Error{Code: jsonrpc.CodeInternalError, Message: "Internal error"}
				}
			}()
			ctx = context.WithValue(ctx, serverOwnerKey{}, s)
			request, err := legacyRequestView(method, request)
			if err != nil {
				return nil, typed(ErrProtocol, "legacy request rejected", err)
			}
			// 0025 H04: registered _meta keys leave the request here, before
			// observation and every other layer; their values wait in held
			// for checkedDispatch.
			stripped, held, stripErr := stripMeta(request, s.redactKeysSnapshot(), copier)
			if stripErr == nil {
				request = stripped
			}
			snapshot := s.chainSnapshot()
			observe := snapshot.observe
			snapshot.observe = nil
			guarded := func(ctx context.Context, method string, request sdk.Request) (sdk.Result, error) {
				ctx, request, err := s.checkIngress(ctx, method, request)
				if violation, ok := errors.AsType[*inputViolation](err); ok {
					// FA26: an inputSchema failure is a tool execution error,
					// visible to the model; the handler never runs.
					return toolErrorResult(violation.message), nil
				}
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
						return nil, serverFault("middleware changed authorized operation identity", nil)
					}
					if ctx.Value(operationKey{}) != operation {
						return nil, serverFault("middleware changed active request context", nil)
					}
					// WithoutCancel retains values but must not detach the actual
					// handler from connection/client cancellation.
					child, cancel := context.WithCancel(ctx)
					stop := context.AfterFunc(operation.ctx, cancel)
					defer func() { stop(); cancel() }()
					// 0025 H08: removed values reach only the handlers.
					child = withRedacted(child, held)
					result, err := dispatch(child, method, forwarded)
					if call, ok := forwarded.(*sdk.CallToolRequest); ok && call.Params != nil && sdkUnknownTool(err, call.Params.Name) {
						// FA24: a tool removed after admission is answered like
						// one that was never there, in the library's words.
						return nil, unknownTool(call.Params.Name)
					}
					return result, err
				}
				result, err := snapshot.wrap(checkedDispatch)(ctx, method, request)
				if err != nil {
					return nil, err
				}
				if !operation.listen && ctx.Err() != nil {
					// 0029 R23: a cancelled operation stops at this pass
					// boundary, before the final result check. A listen is
					// excluded: EndSubscription ends it through this same
					// context, and that end is its ordinary completion.
					return nil, typed(ErrCancelled, "operation cancelled", ctx.Err())
				}
				if result != nil {
					if err := finalResultCheck(method, request, result); err != nil {
						return nil, serverFault("final result rejected", err)
					}
				}
				return result, nil
			}
			var next sdk.MethodHandler = guarded
			switch {
			case stripErr != nil:
				// 0025 H18: a request that cannot be copied fails closed; it is
				// never forwarded, and observation sees only the empty view.
				next = rejectedBeforeLayers(observe, typed(ErrProtocol, "rejected before user middleware", stripErr))
			case observe != nil:
				next = observationMiddleware(observe)(next)
			}
			result, err := next(ctx, method, request)
			if wire, ok := err.(*jsonrpc.Error); ok {
				// A specification error (unknown tool, method not found) goes
				// out exactly as the library composed it.
				return nil, wire
			}
			if err != nil {
				// FA35: every failure reaches the wire with a meaningful code.
				if classified, ok := errors.AsType[*TypedError](err); ok {
					return nil, wireError(typed(classified.Kind, classified.Msg, err))
				}
				if ctx.Err() != nil {
					return nil, wireError(typed(ErrCancelled, "operation cancelled", errors.Join(ctx.Err(), err)))
				}
				return nil, wireError(typed(ErrInternal, "operation rejected", err))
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
		if method == "tools/call" {
			// FA26: a request that fails the CallToolRequest schema itself is
			// a -32602 protocol error, unlike an inputSchema failure.
			err = errors.Join(&jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "Invalid params"}, err)
		}
		return ctx, request, typed(ErrProtocol, "canonical request rejected", err)
	}
	s.mu.Lock()
	declared, listing := s.listCapability(method)
	s.mu.Unlock()
	if listing {
		// FA31: a list method follows the declared capability. With it, the
		// SDK answers the current set, possibly empty; without it, the method
		// does not exist on this server.
		if !declared {
			return ctx, request, &jsonrpc.Error{Code: jsonrpc.CodeMethodNotFound, Message: "Method not found"}
		}
		return ctx, request, nil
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
		if call, ok := request.(*sdk.CallToolRequest); ok && call.Params != nil {
			// FA24: the specification's unknown-tool error.
			return ctx, request, unknownTool(call.Params.Name)
		}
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
			return ctx, request, &inputViolation{message: argumentViolation(err)}
		}
		copy := *call
		params := *call.Params
		params.Arguments = raw
		copy.Params = &params
		ctx = context.WithValue(ctx, inputProjectionKey{}, inputProjection{name: params.Name, raw: raw})
		// FA24: the handler and the output schema are fixed at admission, so a
		// removal or a replacement during the call cannot change what runs or
		// how its result is checked.
		ctx = context.WithValue(ctx, admittedToolKey{}, admittedTool{name: params.Name, compiled: registration.output, call: registration.call})
		return ctx, &copy, nil
	}
	return ctx, request, nil
}

// unknownTool is the specification's unknown-tool error (FA24).
func unknownTool(name string) *jsonrpc.Error {
	return &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "Unknown tool: " + boundedText(name, 128)}
}

// sdkUnknownTool reports the SDK's own unknown-tool answer for name: the tool
// was removed after admission and before the SDK looked it up.
func sdkUnknownTool(err error, name string) bool {
	var wire *jsonrpc.Error
	return errors.As(err, &wire) && wire.Code == jsonrpc.CodeInvalidParams && wire.Message == fmt.Sprintf("unknown tool %q", name)
}

// inputViolation is an admitted tools/call whose arguments fail the tool's
// inputSchema; it is answered as a tool execution error (FA26).
type inputViolation struct{ message string }

func (v *inputViolation) Error() string { return v.message }

// admittedTool is the registration a tools/call was admitted to: its handler
// and its output schema.
type admittedTool struct {
	name     string
	compiled *validation.Compiled
	call     sdk.ToolHandler
}
type admittedToolKey struct{}

// hasKind requires the registry lock; registration never holds it around user code.
func (s *Server) hasKind(kind string) bool {
	for _, item := range s.registered {
		if item.kind == kind {
			return true
		}
	}
	return false
}
