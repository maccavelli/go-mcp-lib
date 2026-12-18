package mcp

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
)

// resourceErrorMark is the private marker that identifies a ResourceError.
// Detection is by this type in the cause chain, never by the shape of a
// TypedError plus a JSON-RPC cause.
type resourceErrorMark struct{}

func (*resourceErrorMark) Error() string { return "resource error" }

// ResourceError returns a protocol error a resource handler uses for an
// unknown, expired, foreign or out-of-range read. The wire error is JSON-RPC
// -32602 with data {"uri": <uri>}. uri is not validated: it is the requested
// URI the handler echoes. Invalid UTF-8 becomes U+FFFD in that data.
// Construction does not fail. A tool or prompt handler may return it too;
// resource handlers are its use.
func ResourceError(uri string) error {
	body, err := json.Marshal(struct {
		URI string `json:"uri"`
	}{strings.ToValidUTF8(uri, "\uFFFD")})
	if err != nil {
		body = []byte(`{"uri":""}`)
	}
	wire := &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Data: body}
	return typed(ErrProtocol, "resource not found", errors.Join(wire, &resourceErrorMark{}))
}

// resourceErrorReply builds V42's wire error when err's chain holds the
// marker. The handler message keeps the caller's wrapper and drops one copy
// of the constructor's own text, so the prefix is not doubled.
func resourceErrorReply(err error) *jsonrpc.Error {
	var mark *resourceErrorMark
	if !errors.As(err, &mark) {
		return nil
	}
	var wire *jsonrpc.Error
	if !errors.As(err, &wire) || len(wire.Data) == 0 {
		return nil
	}
	text := err.Error()
	const needle = "mcp: protocol error: resource not found"
	if at := strings.LastIndex(text, needle); at >= 0 {
		text = text[:at] + "resource not found" + text[at+len(needle):]
	}
	return &jsonrpc.Error{
		Code:    jsonrpc.CodeInvalidParams,
		Message: "mcp: protocol error: " + publicMessage(text),
		Data:    append(json.RawMessage(nil), wire.Data...),
	}
}
