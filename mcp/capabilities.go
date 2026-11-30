package mcp

import (
	legacyjson "encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"slices"

	"github.com/maccavelli/go-mcp-lib/internal/transporthandle"
	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// inputCapabilities names the client capability each input request needs
// (2026-07-28 MRTR: elicitation, sampling and roots).
var inputCapabilities = map[string]string{
	"elicitation/create":     "elicitation",
	"sampling/createMessage": "sampling",
	"roots/list":             "roots",
}

// declaredCapabilities is the set of client capabilities one request
// declared. known is false when the request carries no capability
// information at all (neither a modern _meta revision nor a legacy session),
// and then nothing is enforced.
type declaredCapabilities struct {
	known bool
	names map[string]bool
}

// requestCapabilities reads what the requesting client declared: the
// request's _meta clientCapabilities on a 2026-07-28 request, the session's
// initialize capabilities on a legacy session.
func requestCapabilities(request sdk.Request) declaredCapabilities {
	if request == nil {
		return declaredCapabilities{}
	}
	if legacySession(request) {
		// The pinned SDK encodes sampling and elicitation only when declared.
		// Its roots member always encodes, so a legacy session's roots
		// declaration is not recoverable and roots is not enforced there;
		// roots, sampling and elicitation are not qualified for legacy
		// sessions (CHANGELOG known issues).
		session, _ := request.GetSession().(*sdk.ServerSession)
		names := objectMembers(session.InitializeParams().Capabilities)
		names["roots"] = true
		return declaredCapabilities{known: true, names: names}
	}
	params := request.GetParams()
	if params == nil {
		return declaredCapabilities{}
	}
	body, err := legacyjson.Marshal(params)
	if err != nil {
		return declaredCapabilities{}
	}
	var shape struct {
		Meta map[string]legacyjson.RawMessage `json:"_meta"`
	}
	if legacyjson.Unmarshal(body, &shape) != nil {
		return declaredCapabilities{}
	}
	if _, modern := shape.Meta[metaProtocolVersion]; !modern {
		return declaredCapabilities{}
	}
	return declaredCapabilities{known: true, names: objectMembers(shape.Meta[metaClientCapabilities])}
}

// objectMembers names the members of value's JSON encoding whose values are
// objects: the capabilities a ClientCapabilities object declares.
func objectMembers(value any) map[string]bool {
	names := map[string]bool{}
	body, ok := value.(legacyjson.RawMessage)
	if !ok {
		var err error
		if body, err = legacyjson.Marshal(value); err != nil {
			return names
		}
	}
	var members map[string]legacyjson.RawMessage
	_ = legacyjson.Unmarshal(body, &members)
	for name, member := range members {
		var object map[string]legacyjson.RawMessage
		names[name] = legacyjson.Unmarshal(member, &object) == nil && object != nil
	}
	return names
}

// require rejects an input-required result whose input requests need a
// capability the client did not declare (MRTR server requirement 7): an
// ErrProtocol error carrying MissingRequiredClientCapabilityError (-32021),
// whose data.requiredCapabilities is a ClientCapabilities object.
func (d declaredCapabilities) require(result *mcplib.InputRequiredResult) error {
	if !d.known || result == nil || !hasInputRequests(result) {
		return nil
	}
	body, err := jsonv2.Marshal(result)
	if err != nil {
		return typed(ErrProtocol, "input-required result rejected", err)
	}
	var shape struct {
		InputRequests map[string]struct {
			Method string `json:"method"`
		} `json:"inputRequests"`
	}
	if err := legacyjson.Unmarshal(body, &shape); err != nil {
		return typed(ErrProtocol, "input-required result rejected", err)
	}
	var missing []string
	for _, request := range shape.InputRequests {
		if name, ok := inputCapabilities[request.Method]; ok && !d.names[name] && !slices.Contains(missing, name) {
			missing = append(missing, name)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return missingCapabilities(missing)
}

func missingCapabilities(names []string) error {
	required := map[string]map[string]any{}
	for _, name := range names {
		required[name] = map[string]any{}
	}
	data, err := legacyjson.Marshal(map[string]any{"requiredCapabilities": required})
	if err != nil {
		return typed(ErrProtocol, "client capability not declared", err)
	}
	wire := &jsonrpc.Error{Code: transporthandle.CodeMissingCapabilities, Message: "Missing required client capability", Data: data}
	return typed(ErrProtocol, "client capability not declared", wire)
}

// missingCapabilityReply reports a peer's MissingRequiredClientCapabilityError.
func missingCapabilityReply(err error) bool {
	var wire *jsonrpc.Error
	return errors.As(err, &wire) && wire.Code == transporthandle.CodeMissingCapabilities
}

// wireError gives a handler or library failure its JSON-RPC code (FA35): an
// explicit JSON-RPC error in the chain keeps its code and data; request-state
// and protocol failures are invalid params (-32602); anything else is an
// internal error (-32603). The public message is the typed error's.
func wireError(err *TypedError) error {
	var explicit *jsonrpc.Error
	if errors.As(err, &explicit) {
		if explicit.Data != nil {
			// Data reaches the wire only on the SDK's own error type.
			return &jsonrpc.Error{Code: explicit.Code, Message: err.Error(), Data: explicit.Data}
		}
		return err
	}
	code := int64(jsonrpc.CodeInternalError)
	if errors.Is(err, ErrProtocol) || errors.Is(err, ErrStateInvalid) || errors.Is(err, ErrStateMismatch) ||
		errors.Is(err, ErrStateExpired) || errors.Is(err, ErrStateOversized) {
		code = jsonrpc.CodeInvalidParams
	}
	return typed(err.Kind, err.Msg, errors.Join(&jsonrpc.Error{Code: code, Message: err.Msg}, err))
}

// serverFault marks an ErrProtocol failure the server itself caused (a result
// or middleware that broke the contract), so it is an internal error on the
// wire rather than the request's invalid params.
func serverFault(message string, cause error) *TypedError {
	return typed(ErrProtocol, message, errors.Join(&jsonrpc.Error{Code: jsonrpc.CodeInternalError, Message: "Internal error"}, cause))
}
