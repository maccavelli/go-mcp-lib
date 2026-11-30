package mcp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/maccavelli/go-mcp-lib/codec"
	mcp "github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

// conformanceGuard is a hang guard only, never a speed assertion: it ends
// shortly before the test binary's own deadline, or after ten minutes.
func conformanceGuard(t *testing.T) time.Duration {
	t.Helper()
	if deadline, ok := t.Deadline(); ok {
		if remaining := time.Until(deadline) - 10*time.Second; remaining > 0 {
			return remaining
		}
		return time.Until(deadline)
	}
	return 10 * time.Minute
}

// wireReply is one JSON-RPC response read from an HTTP answer, JSON or SSE.
type wireReply struct {
	ID     json.RawMessage `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int             `json:"code"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	} `json:"error"`
}

func readReply(t *testing.T, contentType string, body []byte) wireReply {
	t.Helper()
	if strings.HasPrefix(contentType, "text/event-stream") {
		var found []byte
		for line := range bytes.SplitSeq(body, []byte("\n")) {
			if data, ok := bytes.CutPrefix(bytes.TrimSpace(line), []byte("data:")); ok {
				data = bytes.TrimSpace(data)
				var probe wireReply
				if json.Unmarshal(data, &probe) == nil && len(probe.ID) != 0 && (probe.Result != nil || probe.Error != nil) {
					found = data
				}
			}
		}
		body = found
	}
	var reply wireReply
	if err := json.Unmarshal(body, &reply); err != nil {
		t.Fatalf("FAIL reply is not a JSON-RPC response: %v: %q", err, body)
	}
	return reply
}

func modernPost(t *testing.T, handler http.Handler, method, name, params string) (int, wireReply) {
	t.Helper()
	headers := map[string]string{"MCP-Protocol-Version": "2026-07-28", "Mcp-Method": method}
	if name != "" {
		headers["Mcp-Name"] = name
	}
	response := post(t, handler, `{"jsonrpc":"2.0","id":7,"method":"`+method+`","params":`+params+`}`, headers)
	return response.Code, readReply(t, response.Header().Get("Content-Type"), response.Body.Bytes())
}

func metaWith(capabilities string) string {
	return `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":` + capabilities + `}`
}

// FA36: a modern server that sends Mcp-Session-Id anyway does not break the
// client: the header is ignored, never echoed, and Close sends no DELETE and
// returns.
func TestHTTPModernSessionHeaderIgnored(t *testing.T) {
	handler, err := eraServer(t, nil).HTTPHandler(nil)
	if err != nil {
		t.Fatal(err)
	}
	var deletes, echoed atomic.Int32
	listener := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodDelete {
			deletes.Add(1)
		}
		if request.Header.Get("Mcp-Session-Id") != "" {
			echoed.Add(1)
		}
		writer.Header().Set("Mcp-Session-Id", "stray-session")
		handler.ServeHTTP(writer, request)
	}))
	defer listener.Close()
	ctx, cancel := context.WithTimeout(context.Background(), conformanceGuard(t))
	defer cancel()
	client, err := mcp.NewClient(&mcp.ClientOptions{Implementation: &p.Implementation{Name: "fa36", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	handle, err := transport.HTTPClient(listener.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	session, err := client.Connect(ctx, handle)
	if err != nil {
		t.Fatalf("FAIL connect to a modern server sending Mcp-Session-Id: %v", err)
	}
	if _, err := session.CallTool(ctx, "echo", map[string]any{"msg": "hi"}); err != nil {
		t.Errorf("FAIL call on a modern server sending Mcp-Session-Id: %v", err)
	}
	closed := make(chan error, 1)
	go func() { closed <- session.Close() }()
	select {
	case err := <-closed:
		if err != nil {
			t.Errorf("FAIL close: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("FAIL Close hung on a modern connection that saw Mcp-Session-Id")
	}
	if deletes.Load() != 0 || echoed.Load() != 0 {
		t.Errorf("FAIL modern client treated Mcp-Session-Id as a session: %d DELETE, %d echoed", deletes.Load(), echoed.Load())
	}
}

// EI06 (Conformance Amendment 2026-11-30): a modern marker on an initialize
// POST selects the modern handler, which answers the removed method with 404
// and -32601; an initialize without a modern marker is still legacy.
func TestEraInitializeModernMarkerRoutesModern(t *testing.T) {
	handler, err := eraServer(t, nil).HTTPHandler(nil)
	if err != nil {
		t.Fatal(err)
	}
	legacyParams := `"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"c","version":"1"}`
	for _, tc := range []struct {
		name    string
		body    string
		headers map[string]string
		status  int
		code    int
		legacy  bool
	}{
		{"header-and-meta", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{` + modernMeta + `}}`,
			map[string]string{"MCP-Protocol-Version": "2026-07-28", "Mcp-Method": "initialize"}, http.StatusNotFound, -32601, false},
		{"header-and-meta-with-legacy-params", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{` + legacyParams + `,` + modernMeta + `}}`,
			map[string]string{"MCP-Protocol-Version": "2026-07-28", "Mcp-Method": "initialize"}, http.StatusNotFound, -32601, false},
		{"meta-only", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{` + legacyParams + `,` + modernMeta + `}}`,
			nil, http.StatusBadRequest, -32020, false},
		{"header-only", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{` + legacyParams + `}}`,
			map[string]string{"MCP-Protocol-Version": "2026-07-28", "Mcp-Method": "initialize"}, http.StatusBadRequest, -32602, false},
		{"no-marker", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{` + legacyParams + `}}`,
			nil, http.StatusOK, 0, true},
		{"legacy-header", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{` + legacyParams + `}}`,
			map[string]string{"MCP-Protocol-Version": "2025-11-25"}, http.StatusOK, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := post(t, handler, tc.body, tc.headers)
			session := response.Header().Get("Mcp-Session-Id")
			if tc.legacy != (session != "") {
				t.Errorf("FAIL legacy session created=%v, want %v", session != "", tc.legacy)
			}
			if response.Code != tc.status {
				t.Errorf("FAIL status %d, want %d: %s", response.Code, tc.status, response.Body.String())
			}
			reply := readReply(t, response.Header().Get("Content-Type"), response.Body.Bytes())
			if tc.code == 0 {
				if reply.Error != nil || reply.Result == nil {
					t.Errorf("FAIL legacy initialize not answered: %s", response.Body.String())
				}
				return
			}
			if reply.Error == nil || reply.Error.Code != tc.code {
				t.Errorf("FAIL reply %s, want code %d", response.Body.String(), tc.code)
			}
		})
	}
}

func inputRequest(t *testing.T, raw string) p.InputRequest {
	t.Helper()
	var request p.InputRequest
	if err := codec.Unmarshal([]byte(raw), &request, codec.DefaultBounds()); err != nil {
		t.Fatalf("FAIL input request fixture: %v", err)
	}
	return request
}

var capabilityInputs = map[string]string{
	"sampling":    `{"method":"sampling/createMessage","params":{"maxTokens":16,"messages":[{"role":"user","content":{"type":"text","text":"hi"}}]}}`,
	"elicitation": `{"method":"elicitation/create","params":{"message":"Name?","requestedSchema":{"type":"object","properties":{"name":{"type":"string"}}}}}`,
	"roots":       `{"method":"roots/list","params":{}}`,
}

type requireLog struct {
	mu   sync.Mutex
	errs map[string]error
}

func (l *requireLog) set(key string, err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.errs[key] = err
}

func (l *requireLog) get(key string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.errs[key]
}

// capabilityServer registers, per capability, a tool, a prompt and a resource
// whose handlers ask for that capability's input request through RequireInput
// and record what RequireInput returned.
func capabilityServer(t *testing.T, log *requireLog) *mcp.Server {
	t.Helper()
	server, err := mcp.NewServer(&mcp.ServerOptions{Implementation: &p.Implementation{Name: "fa35", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	for capability, raw := range capabilityInputs {
		require := func(key string, r interface {
			RequireInput(*p.InputRequiredResult) error
		}) error {
			result, err := mcp.InputRequired(map[string]p.InputRequest{"ask": inputRequest(t, raw)}, "")
			if err != nil {
				return err
			}
			err = r.RequireInput(result)
			log.set(key, err)
			return err
		}
		if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "need_" + capability},
			func(_ context.Context, r *mcp.ToolRequest, _ map[string]any) (*p.CallToolResult, any, error) {
				return nil, nil, require("tool:"+capability, r)
			}); err != nil {
			t.Fatal(err)
		}
		if err := mcp.AddPrompt(server, &mcp.PromptRegistration{Name: "need_" + capability},
			func(_ context.Context, r *mcp.PromptRequest) (*p.GetPromptResult, error) {
				return nil, require("prompt:"+capability, r)
			}); err != nil {
			t.Fatal(err)
		}
		if err := mcp.AddResource(server, &mcp.ResourceRegistration{Name: "need_" + capability, URI: "test://need/" + capability},
			func(_ context.Context, r *mcp.ResourceRequest) (*p.ReadResourceResult, error) {
				return nil, require("resource:"+capability, r)
			}); err != nil {
			t.Fatal(err)
		}
	}
	return server
}

// FA35 (MRTR server requirement 7): a request whose input requests need a
// client capability the request did not declare is rejected with -32021,
// data.requiredCapabilities naming it, and HTTP 400. RequireInput itself
// reports the rejection to the handler.
func TestRequireInputUndeclaredCapability(t *testing.T) {
	log := &requireLog{errs: map[string]error{}}
	handler, err := capabilityServer(t, log).HTTPHandler(&mcp.HTTPServerOptions{JSONResponse: true})
	if err != nil {
		t.Fatal(err)
	}
	for capability := range capabilityInputs {
		for _, kind := range []string{"tool", "prompt", "resource"} {
			method, name, params := "tools/call", "need_"+capability, `{"name":"need_`+capability+`","arguments":{},`
			switch kind {
			case "prompt":
				method, params = "prompts/get", `{"name":"need_`+capability+`",`
			case "resource":
				method, name, params = "resources/read", "test://need/"+capability, `{"uri":"test://need/`+capability+`",`
			}
			key := kind + ":" + capability
			t.Run(key+"/undeclared", func(t *testing.T) {
				status, reply := modernPost(t, handler, method, name, params+metaWith(`{"other":{}}`)+`}`)
				if status != http.StatusBadRequest || reply.Error == nil || reply.Error.Code != -32021 {
					t.Fatalf("FAIL undeclared %s: HTTP %d %+v, want 400 -32021", capability, status, reply.Error)
				}
				var data struct {
					RequiredCapabilities map[string]json.RawMessage `json:"requiredCapabilities"`
				}
				if err := json.Unmarshal(reply.Error.Data, &data); err != nil || len(data.RequiredCapabilities) != 1 ||
					!bytes.HasPrefix(bytes.TrimSpace(data.RequiredCapabilities[capability]), []byte("{")) {
					t.Errorf("FAIL data.requiredCapabilities does not name %s as an object: %s", capability, reply.Error.Data)
				}
				if err := log.get(key); err == nil || !errors.Is(err, mcp.ErrProtocol) {
					t.Errorf("FAIL RequireInput did not report the undeclared %s capability: %v", capability, err)
				}
			})
			t.Run(key+"/declared", func(t *testing.T) {
				status, reply := modernPost(t, handler, method, name, params+metaWith(`{"`+capability+`":{}}`)+`}`)
				var result struct {
					ResultType string `json:"resultType"`
				}
				if status != http.StatusOK || reply.Error != nil || json.Unmarshal(reply.Result, &result) != nil || result.ResultType != "input_required" {
					t.Errorf("FAIL declared %s: HTTP %d %+v %s", capability, status, reply.Error, reply.Result)
				}
				if err := log.get(key); err != nil {
					t.Errorf("FAIL RequireInput rejected a declared %s capability: %v", capability, err)
				}
			})
		}
	}
}

// FA35 on a legacy session: the declared set is the session's initialize
// capabilities, so an undeclared sampling or elicitation capability is
// rejected before any server-to-client request is sent.
func TestRequireInputUndeclaredCapabilityLegacy(t *testing.T) {
	log := &requireLog{errs: map[string]error{}}
	handler, err := capabilityServer(t, log).HTTPHandler(&mcp.HTTPServerOptions{JSONResponse: true})
	if err != nil {
		t.Fatal(err)
	}
	listener := httptest.NewServer(handler)
	defer listener.Close()
	exchange := func(session, body string) (int, string, wireReply) {
		request, err := http.NewRequest(http.MethodPost, listener.URL, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Accept", "application/json, text/event-stream")
		if session != "" {
			request.Header.Set("Mcp-Session-Id", session)
			request.Header.Set("MCP-Protocol-Version", "2025-11-25")
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()
		reply, _ := io.ReadAll(response.Body)
		if len(bytes.TrimSpace(reply)) == 0 {
			return response.StatusCode, response.Header.Get("Mcp-Session-Id"), wireReply{}
		}
		return response.StatusCode, response.Header.Get("Mcp-Session-Id"), readReply(t, response.Header.Get("Content-Type"), reply)
	}
	_, session, reply := exchange("", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{"elicitation":{}},"clientInfo":{"name":"legacy","version":"1"}}}`)
	if session == "" || reply.Error != nil {
		t.Fatalf("FAIL legacy initialize: %+v", reply.Error)
	}
	if status, _, _ := exchange(session, `{"jsonrpc":"2.0","method":"notifications/initialized"}`); status != http.StatusAccepted {
		t.Fatalf("FAIL initialized notification: %d", status)
	}
	// Roots is not enforced on legacy sessions: the pinned SDK's decoded
	// initialize capabilities do not say whether roots was declared.
	for _, capability := range []string{"sampling"} {
		_, _, reply := exchange(session, fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"need_%s","arguments":{}}}`, capability))
		if reply.Error == nil || reply.Error.Code != -32021 {
			t.Errorf("FAIL legacy session without %s: %+v, want -32021", capability, reply.Error)
		}
		if err := log.get("tool:" + capability); err == nil {
			t.Errorf("FAIL RequireInput accepted %s on a legacy session that did not declare it", capability)
		}
	}
}

// FA35: typed library errors returned by handlers reach the wire with a
// meaningful JSON-RPC code, never 0. Request-state failures are invalid
// params; any other non-protocol failure is an internal error.
func TestTypedErrorWireCodes(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	var clock atomic.Int64
	clock.Store(now.UnixNano())
	sealer, err := mcp.NewStateSealer([][]byte{bytes.Repeat([]byte{7}, 32)}, &mcp.StateSealerOptions{TTL: time.Minute,
		Clock: func() time.Time { return time.Unix(0, clock.Load()) }})
	if err != nil {
		t.Fatal(err)
	}
	server, err := mcp.NewServer(&mcp.ServerOptions{Implementation: &p.Implementation{Name: "codes", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	protocolErr := &mcp.TypedError{Kind: mcp.ErrProtocol, Msg: "bad request"}
	stateful := func(r *mcp.ToolRequest) error {
		if _, err := mcp.OpenState(sealer, r, "", nil); err != nil {
			return err
		}
		state, err := mcp.SealState(sealer, r, "", map[string]any{"round": 1})
		if err != nil {
			return err
		}
		result, err := mcp.InputRequired(nil, state)
		if err != nil {
			return err
		}
		return r.RequireInput(result)
	}
	tools := map[string]func(*mcp.ToolRequest) error{
		"protocol": func(*mcp.ToolRequest) error { return protocolErr },
		"state":    stateful,
		"renamed":  func(*mcp.ToolRequest) error { return nil },
	}
	// A middleware that changes the admitted operation is the server's own
	// fault, not the request's: an internal error on the wire.
	if err := server.UseMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, request mcp.Request) (any, error) {
			if call, ok := request.Parameters().(*p.CallToolRequestParams); ok && call.Name == "renamed" {
				call.Name = "protocol"
			}
			return next(ctx, method, request)
		}
	}); err != nil {
		t.Fatal(err)
	}
	for name, run := range tools {
		if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: name},
			func(_ context.Context, r *mcp.ToolRequest, _ map[string]any) (*p.CallToolResult, any, error) {
				return nil, nil, run(r)
			}); err != nil {
			t.Fatal(err)
		}
	}
	prompts := map[string]error{
		"plain":    errors.New("prompt backend unavailable"),
		"protocol": protocolErr,
		"internal": &mcp.TypedError{Kind: mcp.ErrInternal, Msg: "broken"},
	}
	for name, failure := range prompts {
		if err := mcp.AddPrompt(server, &mcp.PromptRegistration{Name: name},
			func(context.Context, *mcp.PromptRequest) (*p.GetPromptResult, error) { return nil, failure }); err != nil {
			t.Fatal(err)
		}
	}
	resources := map[string]error{
		"plain": errors.New("disk unavailable"),
		"limit": &mcp.TypedError{Kind: mcp.ErrResourceLimit, Msg: "too big"},
	}
	for name, failure := range resources {
		if err := mcp.AddResource(server, &mcp.ResourceRegistration{Name: name, URI: "test://codes/" + name},
			func(context.Context, *mcp.ResourceRequest) (*p.ReadResourceResult, error) { return nil, failure }); err != nil {
			t.Fatal(err)
		}
	}
	handler, err := server.HTTPHandler(&mcp.HTTPServerOptions{JSONResponse: true})
	if err != nil {
		t.Fatal(err)
	}
	call := func(name, extra string) wireReply {
		_, reply := modernPost(t, handler, "tools/call", name, `{"name":"`+name+`","arguments":{},`+extra+modernMeta+`}`)
		return reply
	}
	// A fresh state from the first round, then the same state after expiry.
	first := call("state", "")
	var round struct {
		RequestState string `json:"requestState"`
	}
	if first.Error != nil || json.Unmarshal(first.Result, &round) != nil || round.RequestState == "" {
		t.Fatalf("FAIL first stateful round: %+v %s", first.Error, first.Result)
	}
	tampered := []byte(round.RequestState)
	if middle := len(tampered) / 2; tampered[middle] == 'A' {
		tampered[middle] = 'B'
	} else {
		tampered[middle] = 'A'
	}
	cases := []struct {
		name  string
		reply func() wireReply
		code  int
	}{
		{"tool-protocol", func() wireReply { return call("protocol", "") }, -32602},
		{"middleware-changed-operation", func() wireReply { return call("renamed", "") }, -32603},
		{"tool-state-tampered", func() wireReply { return call("state", `"requestState":"`+string(tampered)+`",`) }, -32602},
		{"tool-state-oversized", func() wireReply { return call("state", `"requestState":"`+strings.Repeat("A", 5000)+`",`) }, -32602},
		{"tool-state-expired", func() wireReply {
			clock.Store(now.Add(2 * time.Minute).UnixNano())
			defer clock.Store(now.UnixNano())
			return call("state", `"requestState":"`+round.RequestState+`",`)
		}, -32602},
		{"prompt-plain", func() wireReply {
			_, reply := modernPost(t, handler, "prompts/get", "plain", `{"name":"plain",`+modernMeta+`}`)
			return reply
		}, -32603},
		{"prompt-protocol", func() wireReply {
			_, reply := modernPost(t, handler, "prompts/get", "protocol", `{"name":"protocol",`+modernMeta+`}`)
			return reply
		}, -32602},
		{"prompt-internal", func() wireReply {
			_, reply := modernPost(t, handler, "prompts/get", "internal", `{"name":"internal",`+modernMeta+`}`)
			return reply
		}, -32603},
		{"resource-plain", func() wireReply {
			_, reply := modernPost(t, handler, "resources/read", "test://codes/plain", `{"uri":"test://codes/plain",`+modernMeta+`}`)
			return reply
		}, -32603},
		{"resource-limit", func() wireReply {
			_, reply := modernPost(t, handler, "resources/read", "test://codes/limit", `{"uri":"test://codes/limit",`+modernMeta+`}`)
			return reply
		}, -32603},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reply := tc.reply()
			if reply.Error == nil || reply.Error.Code != tc.code {
				t.Errorf("FAIL %s reached the wire as %+v, want code %d", tc.name, reply.Error, tc.code)
			}
		})
	}
}
