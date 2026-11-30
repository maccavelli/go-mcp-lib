package mcp

import (
	"context"
	"net/http"

	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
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
func (r *RequestContext[P]) RequireInput(result *mcplib.InputRequiredResult) error {
	if r == nil || result == nil {
		return typed(ErrProtocol, "input-required result is required", nil)
	}
	owned, err := cloneValue(result)
	if err != nil {
		return typed(ErrProtocol, "input-required result rejected", err)
	}
	r.inputRequired = owned
	return nil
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
