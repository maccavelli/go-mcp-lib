package transporthandle

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
)

type legacyRouteKey struct{}

type routeFrame struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

// legacyRoute is the era dispatcher's predicate (MADR 0016 Phase 0 amendment
// and Conformance Amendment 2026-11-30, EI06): non-POST is legacy; an
// MCP-Protocol-Version header at or above 2026-07-28 is modern; a request
// whose params carry a non-empty _meta protocolVersion is modern; a body
// containing initialize with neither marker is legacy; anything else is
// legacy. A modern marker takes precedence over an initialize body, so the
// modern handler answers that removed method with 404 and -32601.
func legacyRoute(request *http.Request, body []byte) bool {
	if request.Method != http.MethodPost {
		return true
	}
	var frames []routeFrame
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) != 0 && trimmed[0] == '[' {
		_ = json.Unmarshal(trimmed, &frames)
	} else {
		var frame routeFrame
		if json.Unmarshal(trimmed, &frame) == nil {
			frames = []routeFrame{frame}
		}
	}
	if IsModernRevision(request.Header.Get("MCP-Protocol-Version")) {
		return false
	}
	for _, frame := range frames {
		var params struct {
			Meta map[string]json.RawMessage `json:"_meta"`
		}
		if json.Unmarshal(frame.Params, &params) != nil {
			continue
		}
		var version string
		if json.Unmarshal(params.Meta["io.modelcontextprotocol/protocolVersion"], &version) == nil && version != "" {
			return false
		}
	}
	return true
}

// rpcRejection is an HTTP rejection carried as a JSON-RPC error body (EI16).
type rpcRejection struct {
	status int
	code   int
	text   string
	data   any
}

func (r *rpcRejection) Error() string { return "transport: " + r.text }

func headerMismatch(text string) *rpcRejection {
	return &rpcRejection{status: http.StatusBadRequest, code: CodeHeaderMismatch, text: text}
}

func unsupportedVersion(supported []string, requested string) *rpcRejection {
	return &rpcRejection{status: http.StatusBadRequest, code: CodeUnsupportedVersion, text: "Unsupported protocol version",
		data: map[string]any{"supported": supported, "requested": requested}}
}

func writeRejection(writer http.ResponseWriter, id json.RawMessage, rejection *rpcRejection) {
	body := map[string]any{"jsonrpc": "2.0", "error": map[string]any{"code": rejection.code, "message": rejection.text}}
	if rejection.data != nil {
		body["error"].(map[string]any)["data"] = rejection.data
	}
	if len(id) != 0 {
		body["id"] = id
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		http.Error(writer, "request rejected", rejection.status)
		return
	}
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(rejection.status)
	_, _ = writer.Write(encoded)
}

// modernRejection checks a modern-routed request's envelope and headers and
// classifies a failure as -32700, -32600, -32020, -32022 or -32602.
func modernRejection(request *http.Request, body []byte, bounds limits, served []string) (*envelope, *rpcRejection) {
	if err := bounds.raw(body, scanValueCap); err != nil {
		return nil, &rpcRejection{status: http.StatusBadRequest, code: jsonrpc.CodeParseError, text: "Parse error"}
	}
	var message envelope
	if err := json.Unmarshal(body, &message); err != nil || message.JSONRPC != "2.0" || message.Method == "" {
		return nil, &rpcRejection{status: http.StatusBadRequest, code: jsonrpc.CodeInvalidRequest, text: "Invalid Request"}
	}
	if message.Result != nil || message.Error != nil {
		return &message, &rpcRejection{status: http.StatusBadRequest, code: jsonrpc.CodeInvalidRequest, text: "Invalid Request"}
	}
	header := request.Header.Get("MCP-Protocol-Version")
	if header == "" {
		return &message, headerMismatch("missing MCP-Protocol-Version header")
	}
	if header != protocol.ProtocolRevision {
		return &message, unsupportedVersion(served, header)
	}
	if request.Header.Get("Mcp-Method") != message.Method {
		return &message, headerMismatch("missing or mismatched Mcp-Method header")
	}
	key := ""
	switch message.Method {
	case "tools/call", "prompts/get":
		key = "name"
	case "resources/read":
		key = "uri"
	}
	if key != "" {
		var name string
		value, err := decodedHeader(request.Header.Get("Mcp-Name"))
		if err != nil || json.Unmarshal(message.Params[key], &name) != nil || name == "" || value != name {
			return &message, headerMismatch("missing or mismatched Mcp-Name header")
		}
	}
	if message.ID != nil {
		version, ok := revision(message.Params["_meta"])
		if !ok || version == "" {
			return &message, &rpcRejection{status: http.StatusBadRequest, code: jsonrpc.CodeInvalidParams, text: "missing request _meta protocol version"}
		}
		if version != header {
			return &message, headerMismatch("MCP-Protocol-Version header does not match the request _meta")
		}
	}
	if message.Method == "initialize" {
		// EI06 amendment: initialize is removed in 2026-07-28; a modern
		// request for it is answered like any unimplemented method.
		return &message, &rpcRejection{status: http.StatusNotFound, code: jsonrpc.CodeMethodNotFound, text: "Method not found"}
	}
	if _, err := bounds.message(body); err != nil {
		var limit *Error
		if errors.As(err, &limit) && errors.Is(limit.Kind, ErrLimit) {
			return &message, &rpcRejection{status: http.StatusRequestEntityTooLarge, code: jsonrpc.CodeInvalidRequest, text: "request too large"}
		}
		return &message, &rpcRejection{status: http.StatusBadRequest, code: jsonrpc.CodeInvalidRequest, text: "Invalid Request"}
	}
	return &message, nil
}

// legacyRejection answers legacy traffic on a server narrowed to modern
// revisions (EI07): initialize and other legacy POSTs get -32022 naming the
// supported versions; legacy GET and DELETE are 405.
func legacyRejection(request *http.Request, body []byte, served []string) (json.RawMessage, *rpcRejection) {
	if request.Method != http.MethodPost {
		return nil, &rpcRejection{status: http.StatusMethodNotAllowed, code: jsonrpc.CodeInvalidRequest, text: "method unavailable"}
	}
	var frame struct {
		ID     json.RawMessage `json:"id"`
		Params struct {
			ProtocolVersion string `json:"protocolVersion"`
		} `json:"params"`
	}
	_ = json.Unmarshal(body, &frame)
	requested := frame.Params.ProtocolVersion
	if requested == "" {
		requested = request.Header.Get("MCP-Protocol-Version")
	}
	return frame.ID, unsupportedVersion(served, requested)
}
