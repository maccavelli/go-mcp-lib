package mcp

import (
	"context"
	"net/http"

	"github.com/maccavelli/go-mcp-lib/mcp/internal/sdkbridge"
	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// RequestContext carries an owned, independently decoded parameter snapshot and
// a connection-scoped handle. The underlying SDK request is never exposed.
type RequestContext[P any] struct {
	Params *P

	session         *ServerSession
	protocolVersion string
	headers         http.Header
	inputRequired   *mcplib.InputRequiredResult
	clientSession   *ClientSession
	declared        declaredCapabilities
}

// Request is the owned middleware view. Parameters returns a canonical protocol
// DTO; extension payloads use protocol.JSONValue. Concrete handler contexts keep
// their typed Params field. SDK requests cannot implement this sealed interface.
type Request interface {
	Parameters() any
	Session() *ServerSession
	ProtocolVersion() string
	Headers() http.Header
	ownedRequest()
}

func (*RequestContext[P]) ownedRequest() {}

// Parameters returns this request's independently decoded parameter snapshot.
func (r *RequestContext[P]) Parameters() any {
	if r == nil {
		return nil
	}
	return r.Params
}

// Headers returns a copy of the transport headers, when present.
func (r *RequestContext[P]) Headers() http.Header {
	if r == nil {
		return nil
	}
	return r.headers.Clone()
}

// MethodHandler receives owned requests and returns canonical protocol DTOs.
// The private receiving bridge checks parameter/result types before SDK dispatch.
type MethodHandler func(context.Context, string, Request) (any, error)

// Session returns the owned handle for this request's connection.
func (r *RequestContext[P]) Session() *ServerSession {
	if r == nil {
		return nil
	}
	return r.session
}

// ClientConnection returns this notification's client-side connection, if any.
func (r *RequestContext[P]) ClientConnection() *ClientSession {
	if r == nil {
		return nil
	}
	return r.clientSession
}

// ProtocolVersion returns the version associated with this request.
func (r *RequestContext[P]) ProtocolVersion() string {
	if r == nil {
		return ""
	}
	return r.protocolVersion
}

// RequireInput returns an input-required result for this invocation. The SDK
// retains dispatch ownership; the client fulfills the requests and echoes state
// on the next invocation. Handlers must use state to avoid repeating side effects.
//
// The result must carry inputRequests, a non-empty requestState, or both (the
// 2026-07-28 MRTR server MUST). A state-only result asks a 2026-07-28 client to
// retry at once with the state and no inputs. A session negotiated at an
// earlier revision has no retry loop, so a state-only result there fails the
// request with an ErrProtocol error instead of reaching the client.
//
// The returned requestState comes back attacker-controlled; see StateSealer.
//
// A server must not rely on a client capability the request did not declare
// (2026-07-28 MRTR, server requirement 7). An input request that needs one
// (elicitation/create, sampling/createMessage, roots/list) makes RequireInput
// return an ErrProtocol error: returned from the handler, it answers the
// request with MissingRequiredClientCapabilityError (-32021, HTTP 400) naming
// the missing capabilities. The declared set is the request's _meta
// clientCapabilities, or the initialize capabilities on a legacy session.
func (r *RequestContext[P]) RequireInput(result *mcplib.InputRequiredResult) error {
	if r == nil || result == nil {
		return typed(ErrProtocol, "input-required result is required", nil)
	}
	if !hasInputRequests(result) && !hasRequestState(result) {
		return typed(ErrProtocol, "input-required result needs inputRequests or requestState", nil)
	}
	if err := r.declared.require(result); err != nil {
		return err
	}
	owned, err := cloneValue(result)
	if err != nil {
		return typed(ErrProtocol, "input-required result rejected", err)
	}
	r.inputRequired = owned
	return nil
}

// InputRequired builds an input-required result for RequireInput. A nil or
// empty requests map and an empty state each mean absent; at least one must
// be present. The result is validated against the protocol schema and shares
// no memory with requests.
func InputRequired(requests map[string]mcplib.InputRequest, state string) (*mcplib.InputRequiredResult, error) {
	result := &mcplib.InputRequiredResult{ResultType: "input_required"}
	if len(requests) > 0 {
		result.InputRequests = mcplib.Present(mcplib.InputRequests{Additional: requests})
	}
	if state != "" {
		result.RequestState = mcplib.Present(state)
	}
	if !hasInputRequests(result) && !hasRequestState(result) {
		return nil, typed(ErrProtocol, "input-required result needs inputRequests or requestState", nil)
	}
	owned, err := cloneValue(result)
	if err != nil {
		return nil, typed(ErrProtocol, "input-required result rejected", err)
	}
	return owned, nil
}

func hasInputRequests(result *mcplib.InputRequiredResult) bool {
	_, present := result.InputRequests.Get()
	return present
}

func hasRequestState(result *mcplib.InputRequiredResult) bool {
	state, _ := result.RequestState.Get()
	return state != ""
}

// inputRequiredResult converts a handler's input-required result for the
// session that received the request. A pre-2026-07-28 session has no client
// retry loop and the pinned SDK's legacy middleware only fulfills input
// requests, so a state-only result fails here, once, instead of reaching the
// client as an empty success.
func inputRequiredResult[SDK any](request sdk.Request, result *mcplib.InputRequiredResult) (*SDK, error) {
	if !hasInputRequests(result) && legacySession(request) {
		return nil, typed(ErrProtocol, "state-only input-required result needs a 2026-07-28 session", nil)
	}
	// A middleware may produce the result without RequireInput: the
	// capability rule holds on every path.
	if err := requestCapabilities(request).require(result); err != nil {
		return nil, err
	}
	return sdkbridge.InputRequired[SDK](result)
}

// ToolRequest is the owned context delivered to a typed tool handler.
type ToolRequest = RequestContext[mcplib.CallToolRequestParams]

// PromptRequest is the owned context delivered to a prompt handler.
type PromptRequest = RequestContext[mcplib.GetPromptRequestParams]

// ResourceRequest is the owned context delivered to a resource handler.
type ResourceRequest = RequestContext[mcplib.ReadResourceRequestParams]

// ToolHandler preserves SDK input inference and typed output fulfillment while
// keeping the request, session and explicit result on the owned API. Out is
// encoded with JSON v2 except that the omitempty tag keeps its encoding/json v1
// meaning (zero numbers and false are omitted); use omitzero for the v2 meaning.
type ToolHandler[In, Out any] func(context.Context, *ToolRequest, In) (*mcplib.CallToolResult, Out, error)

// PromptHandler returns the owned response to a prompts/get request.
type PromptHandler func(context.Context, *PromptRequest) (*mcplib.GetPromptResult, error)

// ResourceHandler returns the owned response to a resources/read request.
type ResourceHandler func(context.Context, *ResourceRequest) (*mcplib.ReadResourceResult, error)
