package mcp

import (
	"context"
	"errors"
	"maps"
	"strings"

	"github.com/maccavelli/go-mcp-lib/codec"
	"github.com/maccavelli/go-mcp-lib/internal/transporthandle"
	"github.com/maccavelli/go-mcp-lib/mcp/internal/sdkbridge"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func (s *ClientSession) ready() error {
	if s == nil || s.sdk == nil {
		return typed(ErrTransport, "session is unavailable", nil)
	}
	return nil
}

func (s *ClientSession) requestMeta(source p.RequestMetaObject) p.RequestMetaObject {
	result := source
	result.IoModelcontextprotocolProtocolVersion = s.sdk.InitializeResult().ProtocolVersion
	body, err := codec.Marshal(clientCapabilities(s.opts), codec.DefaultBounds())
	if err != nil {
		panic(err)
	} // Only private, fixed capability objects reach here.
	if err := codec.Unmarshal(body, &result.IoModelcontextprotocolClientCapabilities, codec.DefaultBounds()); err != nil {
		panic(err)
	}
	result.IoModelcontextprotocolClientInfo = p.Present(*mustClone(s.opts.Implementation))
	return result
}

func pagination[SDK any](s *ClientSession, parameters []*p.PaginatedRequestParams) (*SDK, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if len(parameters) > 1 {
		return nil, typed(ErrProtocol, "at most one pagination parameter set is allowed", nil)
	}
	var params p.PaginatedRequestParams
	if len(parameters) == 1 && parameters[0] != nil {
		params = *parameters[0]
	}
	params.Meta = s.requestMeta(params.Meta)
	result, err := sdkbridge.ToSDK[SDK](&params)
	if err != nil {
		return nil, typed(ErrProtocol, "pagination parameters rejected", err)
	}
	return result, nil
}

// ListPrompts discovers one page, preserving the SDK's opaque cursor contract.
func (s *ClientSession) ListPrompts(ctx context.Context, parameters ...*p.PaginatedRequestParams) (returned *p.ListPromptsResult, returnedErr error) {
	done, refused := s.admit()
	defer done()
	defer func() {
		returnedErr = s.operationFailure(returnedErr)
		if returnedErr != nil {
			returned = nil
		}
	}()
	if refused != nil {
		return nil, refused
	}
	params, err := pagination[sdk.ListPromptsParams](s, parameters)
	if err != nil {
		return nil, err
	}
	result, err := s.sdk.ListPrompts(ctx, params)
	if err != nil {
		return nil, requestFailure(ctx, ErrProtocol, "list prompts failed", err)
	}
	return convertClientResult[p.ListPromptsResult]("list prompts", result)
}

// ListResourceTemplates discovers the configured RFC 6570 templates.
func (s *ClientSession) ListResourceTemplates(ctx context.Context, parameters ...*p.PaginatedRequestParams) (returned *p.ListResourceTemplatesResult, returnedErr error) {
	done, refused := s.admit()
	defer done()
	defer func() {
		returnedErr = s.operationFailure(returnedErr)
		if returnedErr != nil {
			returned = nil
		}
	}()
	if refused != nil {
		return nil, refused
	}
	params, err := pagination[sdk.ListResourceTemplatesParams](s, parameters)
	if err != nil {
		return nil, err
	}
	result, err := s.sdk.ListResourceTemplates(ctx, params)
	if err != nil {
		return nil, requestFailure(ctx, ErrProtocol, "list templates failed", err)
	}
	return convertClientResult[p.ListResourceTemplatesResult]("list templates", result)
}

// GetPrompt executes a prompt and fulfills explicit input-required rounds.
func (s *ClientSession) GetPrompt(ctx context.Context, name string, arguments map[string]string) (returned *p.GetPromptResult, returnedErr error) {
	done, refused := s.admit()
	defer done()
	defer func() {
		returnedErr = s.operationFailure(returnedErr)
		if returnedErr != nil {
			returned = nil
		}
	}()
	if refused != nil {
		return nil, refused
	}
	return s.getPromptWithParams(ctx, &p.GetPromptRequestParams{Name: name, Arguments: p.Present(p.GetPromptRequestParamsFieldsArguments{Additional: arguments})})
}

// GetPromptWithParams preserves request metadata and state in a detached request.
func (s *ClientSession) GetPromptWithParams(ctx context.Context, parameters *p.GetPromptRequestParams) (returned *p.GetPromptResult, returnedErr error) {
	done, refused := s.admit()
	defer done()
	defer func() {
		returnedErr = s.operationFailure(returnedErr)
		if returnedErr != nil {
			returned = nil
		}
	}()
	if refused != nil {
		return nil, refused
	}
	return s.getPromptWithParams(ctx, parameters)
}

// getPromptWithParams is GetPromptWithParams's body, for a caller that has admitted the
// operation (0029 R64: one admission each).
func (s *ClientSession) getPromptWithParams(ctx context.Context, parameters *p.GetPromptRequestParams) (*p.GetPromptResult, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if parameters == nil || parameters.Name == "" {
		return nil, typed(ErrProtocol, "prompt name is required", nil)
	}
	copy := *parameters
	copy.Meta = s.requestMeta(copy.Meta)
	params, err := sdkbridge.ToSDK[sdk.GetPromptParams](&copy)
	if err != nil {
		return nil, typed(ErrProtocol, "prompt parameters rejected", err)
	}
	result, err := s.getPromptRounds(ctx, params)
	if err != nil {
		return nil, err
	}
	return convertClientResult[p.GetPromptResult]("get prompt", result)
}

// omitLegacyRequestMeta removes the three _meta members the library stamps
// from a request on a session whose negotiated revision is not modern, so a
// server does not take the request for a modern one (0029 R57, R60). The
// caller's other members are sent. Notifications, and the requests sent before
// a revision is negotiated, pass through (R59).
func omitLegacyRequestMeta(next sdk.MethodHandler) sdk.MethodHandler {
	return func(ctx context.Context, method string, request sdk.Request) (sdk.Result, error) {
		session, ok := request.GetSession().(*sdk.ClientSession)
		if ok && !strings.HasPrefix(method, "notifications/") && sdk.HasParams(request) {
			if negotiated := session.InitializeResult(); negotiated != nil && !transporthandle.IsModernRevision(negotiated.ProtocolVersion) {
				params := request.GetParams()
				meta := maps.Clone(params.GetMeta())
				delete(meta, metaProtocolVersion)
				delete(meta, metaClientCapabilities)
				delete(meta, metaClientInfo)
				if len(meta) == 0 {
					meta = nil
				}
				params.SetMeta(meta)
			}
		}
		return next(ctx, method, request)
	}
}

// absentToolArgumentsKey marks a CallToolWithParams call whose caller left
// arguments absent.
type absentToolArgumentsKey struct{}

// omitAbsentToolArguments sends a marked tools/call without an arguments
// member. The pinned SDK's ClientSession.CallTool replaces nil Arguments with
// {} (go-sdk v1.9.1 client.go CallTool); the raw parameter type encodes a nil
// json.RawMessage as absent. Unmarked calls, including an explicit {}, pass
// through unchanged.
func omitAbsentToolArguments(next sdk.MethodHandler) sdk.MethodHandler {
	return func(ctx context.Context, method string, request sdk.Request) (sdk.Result, error) {
		if marked, _ := ctx.Value(absentToolArgumentsKey{}).(bool); marked && method == "tools/call" {
			// The SDK sends a ClientRequest[Params] holding *CallToolParams.
			if call, ok := request.(*sdk.ClientRequest[sdk.Params]); ok {
				if params, ok := call.Params.(*sdk.CallToolParams); ok && params != nil {
					raw := &sdk.CallToolParamsRaw{Meta: params.Meta, Name: params.Name,
						InputResponses: params.InputResponses, RequestState: params.RequestState}
					request = &sdk.ClientRequest[sdk.Params]{Session: call.Session, Params: raw}
				}
			}
		}
		return next(ctx, method, request)
	}
}

// CallToolWithParams preserves metadata, exact raw arguments and request state.
// An absent arguments field is omitted from the wire.
func (s *ClientSession) CallToolWithParams(ctx context.Context, parameters *p.CallToolRequestParams) (returned *p.CallToolResult, returnedErr error) {
	done, refused := s.admit()
	defer done()
	defer func() {
		returnedErr = s.operationFailure(returnedErr)
		if returnedErr != nil {
			returned = nil
		}
	}()
	if refused != nil {
		return nil, refused
	}
	return s.callToolWithParams(ctx, parameters)
}

// callToolWithParams is CallToolWithParams's body, for a caller that has admitted the
// operation (0029 R64: one admission each).
func (s *ClientSession) callToolWithParams(ctx context.Context, parameters *p.CallToolRequestParams) (*p.CallToolResult, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if parameters == nil || parameters.Name == "" {
		return nil, typed(ErrProtocol, "tool name is required", nil)
	}
	copy := *parameters
	copy.Meta = s.requestMeta(copy.Meta)
	params, err := sdkbridge.ToSDK[sdk.CallToolParamsRaw](&copy)
	if err != nil {
		return nil, typed(ErrProtocol, "tool parameters rejected", err)
	}
	call := &sdk.CallToolParams{Meta: params.Meta, Name: params.Name, InputResponses: params.InputResponses, RequestState: params.RequestState}
	// Arguments is optional. A nil json.RawMessage stored in the SDK's `any`
	// field is a non-nil interface and would encode as "arguments":null, which
	// omitempty does not drop. Leave the interface nil, and mark the call so
	// omitAbsentToolArguments also removes the SDK's {} default.
	if params.Arguments != nil {
		call.Arguments = params.Arguments
	} else {
		ctx = context.WithValue(ctx, absentToolArgumentsKey{}, true)
	}
	result, err := s.callToolRounds(ctx, call)
	if err != nil {
		return nil, err
	}
	return convertClientResult[p.CallToolResult]("call tool", result)
}

// ReadResourceWithParams preserves request metadata and input-required state.
func (s *ClientSession) ReadResourceWithParams(ctx context.Context, parameters *p.ReadResourceRequestParams) (returned *p.ReadResourceResult, returnedErr error) {
	done, refused := s.admit()
	defer done()
	defer func() {
		returnedErr = s.operationFailure(returnedErr)
		if returnedErr != nil {
			returned = nil
		}
	}()
	if refused != nil {
		return nil, refused
	}
	return s.readResourceWithParams(ctx, parameters)
}

// readResourceWithParams is ReadResourceWithParams's body, for a caller that has admitted the
// operation (0029 R64: one admission each).
func (s *ClientSession) readResourceWithParams(ctx context.Context, parameters *p.ReadResourceRequestParams) (*p.ReadResourceResult, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if parameters == nil {
		return nil, typed(ErrProtocol, "resource parameters are required", nil)
	}
	copy := *parameters
	copy.Meta = s.requestMeta(copy.Meta)
	params, err := sdkbridge.ToSDK[sdk.ReadResourceParams](&copy)
	if err != nil {
		return nil, typed(ErrProtocol, "resource parameters rejected", err)
	}
	result, err := s.readResourceRounds(ctx, params)
	if err != nil {
		return nil, err
	}
	return convertClientResult[p.ReadResourceResult]("read resource", result)
}

// Complete requests configured prompt/resource argument completion.
func (s *ClientSession) Complete(ctx context.Context, parameters *p.CompleteRequestParams) (returned *p.CompleteResult, returnedErr error) {
	done, refused := s.admit()
	defer done()
	defer func() {
		returnedErr = s.operationFailure(returnedErr)
		if returnedErr != nil {
			returned = nil
		}
	}()
	if refused != nil {
		return nil, refused
	}
	if err := s.ready(); err != nil {
		return nil, err
	}
	if parameters == nil {
		return nil, typed(ErrProtocol, "completion parameters are required", nil)
	}
	copy := *parameters
	copy.Meta = s.requestMeta(copy.Meta)
	params, err := sdkbridge.ToSDK[sdk.CompleteParams](&copy)
	if err != nil {
		return nil, typed(ErrProtocol, "completion parameters rejected", err)
	}
	result, err := s.sdk.Complete(ctx, params)
	if err != nil {
		return nil, requestFailure(ctx, ErrProtocol, "completion failed", err)
	}
	return convertClientResult[p.CompleteResult]("complete", result)
}

// Capabilities returns a detached snapshot from SDK discovery during Connect.
// It is not an operation with a response, so a failed session reports its
// transport failure here, as Wait and Err do.
func (s *ClientSession) Capabilities() (returned *p.ServerCapabilities, returnedErr error) {
	defer func() {
		returnedErr = s.transportFailure(returnedErr)
		if returnedErr != nil {
			returned = nil
		}
	}()
	if err := s.ready(); err != nil {
		return nil, err
	}
	return sdkbridge.FromSDK[p.ServerCapabilities](s.sdk.InitializeResult().Capabilities)
}

// Discover performs server/discover through the SDK's registered standard method.
func (s *ClientSession) Discover(ctx context.Context) (returned *p.DiscoverResult, returnedErr error) {
	done, refused := s.admit()
	defer done()
	defer func() {
		returnedErr = s.operationFailure(returnedErr)
		if returnedErr != nil {
			returned = nil
		}
	}()
	if refused != nil {
		return nil, refused
	}
	if err := s.ready(); err != nil {
		return nil, err
	}
	result, err := sdk.CallCustomMethod[*sdk.DiscoverParams, *sdk.DiscoverResult](ctx, s.sdk, "server/discover", &sdk.DiscoverParams{})
	if err != nil {
		return nil, operationError(ctx, ErrProtocol, "discovery failed", err)
	}
	return convertClientResult[p.DiscoverResult]("discover", result)
}

// NotifyProgress sends request-correlated progress with canonical parameters.
func (s *ClientSession) NotifyProgress(ctx context.Context, parameters *p.ProgressNotificationParams) (returnedErr error) {
	done, refused := s.admit()
	defer done()
	defer func() { returnedErr = s.operationFailure(returnedErr) }()
	if refused != nil {
		return refused
	}
	if err := s.ready(); err != nil {
		return err
	}
	if err := validateProgress(parameters); err != nil {
		return err
	}
	snapshot, err := cloneValue(parameters)
	if err != nil {
		return typed(ErrProtocol, "progress parameters rejected", err)
	}
	if err := s.sdk.NotifyProgress(ctx, snapshot); err != nil {
		if errors.Is(err, transporthandle.ErrLimit) {
			return typed(ErrResourceLimit, "request exceeds the transport frame limit", err)
		}
		return operationError(ctx, ErrTransport, "progress notification failed", err)
	}
	return nil
}
