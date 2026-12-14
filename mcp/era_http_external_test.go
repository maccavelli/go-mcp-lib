package mcp_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	mcp "github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

const modernMeta = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}`

type rpcError struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Supported []string `json:"supported"`
			Requested string   `json:"requested"`
		} `json:"data"`
	} `json:"error"`
}

func eraServer(t *testing.T, options *mcp.ServerOptions) *mcp.Server {
	t.Helper()
	if options == nil {
		options = &mcp.ServerOptions{}
	}
	options.Implementation = &p.Implementation{Name: "era-http", Version: "1"}
	server, err := mcp.NewServer(options)
	if err != nil {
		t.Fatal(err)
	}
	type input struct {
		Msg string `json:"msg"`
	}
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "echo"},
		func(_ context.Context, _ *mcp.ToolRequest, in input) (*p.CallToolResult, any, error) {
			return &p.CallToolResult{Content: []p.ContentBlock{}}, nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	return server
}

func post(t *testing.T, handler http.Handler, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "http://example.invalid/mcp", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

// EI16: rejections carry JSON-RPC error bodies, never plain text.
func TestHTTPRejectionJSONRPCBody(t *testing.T) {
	dual, err := eraServer(t, nil).HTTPHandler(nil)
	if err != nil {
		t.Fatal(err)
	}
	modernOnly, err := eraServer(t, &mcp.ServerOptions{ProtocolVersions: []string{"2026-07-28"}}).HTTPHandler(nil)
	if err != nil {
		t.Fatal(err)
	}
	list := `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{` + modernMeta + `}}`
	call := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo","arguments":{"msg":"x"},` + modernMeta + `}}`
	future := `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2099-01-01","io.modelcontextprotocol/clientCapabilities":{}}}}`
	initialize := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"legacy","version":"1"}}}`
	for _, tc := range []struct {
		name      string
		handler   http.Handler
		body      string
		headers   map[string]string
		code      int
		supported bool
	}{
		{"missing-version-header", dual, list, map[string]string{"Mcp-Method": "tools/list"}, -32020, false},
		{"missing-method-header", dual, list, map[string]string{"MCP-Protocol-Version": "2026-07-28"}, -32020, false},
		{"method-mismatch", dual, list, map[string]string{"MCP-Protocol-Version": "2026-07-28", "Mcp-Method": "prompts/list"}, -32020, false},
		{"name-mismatch", dual, call, map[string]string{"MCP-Protocol-Version": "2026-07-28", "Mcp-Method": "tools/call", "Mcp-Name": "other"}, -32020, false},
		{"header-body-version-mismatch", dual, future, map[string]string{"MCP-Protocol-Version": "2026-07-28", "Mcp-Method": "tools/list"}, -32020, false},
		{"unsupported-version", dual, future, map[string]string{"MCP-Protocol-Version": "2099-01-01", "Mcp-Method": "tools/list"}, -32022, true},
		{"missing-meta", dual, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, map[string]string{"MCP-Protocol-Version": "2026-07-28", "Mcp-Method": "tools/list"}, -32602, false},
		{"modern-only-initialize", modernOnly, initialize, nil, -32022, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := post(t, tc.handler, tc.body, tc.headers)
			var reply rpcError
			if response.Code != http.StatusBadRequest || !strings.HasPrefix(response.Header().Get("Content-Type"), "application/json") ||
				json.Unmarshal(response.Body.Bytes(), &reply) != nil || reply.JSONRPC != "2.0" || reply.Error == nil {
				t.Fatalf("FAIL rejection is not a JSON-RPC error body: %d %q %s", response.Code, response.Header().Get("Content-Type"), response.Body.Bytes())
			}
			if reply.Error.Code != tc.code || string(reply.ID) != "1" {
				t.Errorf("FAIL rejection code %d id %s, want %d id 1", reply.Error.Code, reply.ID, tc.code)
			}
			if tc.supported && !slices.Contains(reply.Error.Data.Supported, "2026-07-28") {
				t.Errorf("FAIL -32022 does not name the supported versions: %s", response.Body.Bytes())
			}
			if tc.name == "modern-only-initialize" && !slices.Equal(reply.Error.Data.Supported, []string{"2026-07-28"}) {
				t.Errorf("FAIL modern-only server names %v", reply.Error.Data.Supported)
			}
		})
	}
}

// The era dispatcher bounds the body before routing and never truncates it.
func TestHTTPDispatcherOversizeBody413(t *testing.T) {
	limit := 1024
	handler, err := eraServer(t, nil).HTTPHandler(&mcp.HTTPServerOptions{Limits: transport.Limits{FrameBytes: &limit}})
	if err != nil {
		t.Fatal(err)
	}
	pad := strings.Repeat("x", 2*limit)
	for name, tc := range map[string]struct {
		body    string
		headers map[string]string
	}{
		"legacy": {`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"` + pad + `","version":"1"}}}`, nil},
		"modern": {`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"cursor":"` + pad + `",` + modernMeta + `}}`, map[string]string{"MCP-Protocol-Version": "2026-07-28", "Mcp-Method": "tools/list"}},
	} {
		t.Run(name, func(t *testing.T) {
			if response := post(t, handler, tc.body, tc.headers); response.Code != http.StatusRequestEntityTooLarge {
				t.Errorf("FAIL oversize %s body: %d %s", name, response.Code, response.Body.Bytes())
			}
		})
	}
	exact := `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{` + modernMeta + `}}`
	exact += strings.Repeat(" ", limit-len(exact))
	if response := post(t, handler, exact, map[string]string{"MCP-Protocol-Version": "2026-07-28", "Mcp-Method": "tools/list"}); response.Code != http.StatusOK {
		t.Errorf("FAIL body at the exact limit: %d %s", response.Code, response.Body.Bytes())
	}
}

type headerLog struct {
	mu      sync.Mutex
	headers []http.Header
}

func (l *headerLog) RoundTrip(request *http.Request) (*http.Response, error) {
	l.mu.Lock()
	l.headers = append(l.headers, request.Header.Clone())
	l.mu.Unlock()
	return http.DefaultTransport.RoundTrip(request)
}

// FA30: Mcp-Param-* headers pass the guarded gate in both directions.
func TestHTTPGateAllowsMcpParam(t *testing.T) {
	server, err := mcp.NewServer(&mcp.ServerOptions{Implementation: &p.Implementation{Name: "param", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	type input struct {
		Region string `json:"region"`
	}
	schema := map[string]any{"type": "object", "properties": map[string]any{"region": map[string]any{"type": "string", "x-mcp-header": "Region"}}, "required": []any{"region"}}
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "regional", InputSchema: schema},
		func(_ context.Context, _ *mcp.ToolRequest, in input) (*p.CallToolResult, any, error) {
			return &p.CallToolResult{Content: []p.ContentBlock{}}, nil, nil
		}); err != nil {
		t.Fatalf("FAIL register x-mcp-header tool: %v", err)
	}
	handler, err := server.HTTPHandler(nil)
	if err != nil {
		t.Fatal(err)
	}
	listener := httptest.NewServer(handler)
	defer listener.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	log := &headerLog{}
	client, _ := mcp.NewClient(&mcp.ClientOptions{Implementation: &p.Implementation{Name: "param-client", Version: "1"}})
	handle, err := transport.HTTPClient(listener.URL, &transport.HTTPClientOptions{Client: &http.Client{Transport: log}})
	if err != nil {
		t.Fatal(err)
	}
	session, err := client.Connect(ctx, handle)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()
	if _, err := session.ListTools(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := session.CallTool(ctx, "regional", map[string]any{"region": "eu"}); err != nil {
		t.Errorf("FAIL call with an x-mcp-header parameter: %v", err)
	}
	seen := false
	log.mu.Lock()
	for _, header := range log.headers {
		if header.Get("Mcp-Method") == "tools/call" && header.Get("Mcp-Param-Region") == "eu" {
			seen = true
		}
	}
	log.mu.Unlock()
	if !seen {
		t.Error("FAIL Mcp-Param-Region did not leave the guarded client")
	}
}

// FA30: a foreign tool whose x-mcp-header violates the spec is excluded.
func TestHTTPClientInvalidXMCPHeaderExcluded(t *testing.T) {
	tools := `[{"name":"good","inputSchema":{"type":"object","properties":{"region":{"type":"string","x-mcp-header":"Region"}}}},` +
		`{"name":"bad","inputSchema":{"type":"object","properties":{"nested":{"type":"object","x-mcp-header":"Nested"}}}},` +
		`{"name":"badname","inputSchema":{"type":"object","properties":{"region":{"type":"string","x-mcp-header":"Bad Header"}}}}]`
	listener := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		var message struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		_ = json.Unmarshal(body, &message)
		writer.Header().Set("Content-Type", "application/json")
		switch message.Method {
		case "server/discover":
			_, _ = fmt.Fprintf(writer, `{"jsonrpc":"2.0","id":%s,"result":{"resultType":"complete","supportedVersions":["2026-07-28"],"capabilities":{"tools":{}}}}`, message.ID)
		case "tools/list":
			_, _ = fmt.Fprintf(writer, `{"jsonrpc":"2.0","id":%s,"result":{"resultType":"complete","ttlMs":0,"cacheScope":"private","tools":%s}}`, message.ID, tools)
		default:
			writer.WriteHeader(http.StatusAccepted)
		}
	}))
	defer listener.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client, _ := mcp.NewClient(&mcp.ClientOptions{Implementation: &p.Implementation{Name: "foreign", Version: "1"}})
	handle, err := transport.HTTPClient(listener.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	session, err := client.Connect(ctx, handle)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()
	result, err := session.ListTools(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range result.Tools {
		names = append(names, tool.Name)
	}
	if !slices.Equal(names, []string{"good"}) {
		t.Errorf("FAIL invalid x-mcp-header tools not excluded: %v", names)
	}
}

// rawStdio exchanges single frames with a library server.
type rawStdio struct {
	reader *bufio.Reader
	writer io.WriteCloser
}

func rawServer(t *testing.T, server *mcp.Server) *rawStdio {
	t.Helper()
	clientReader, serverWriter := io.Pipe()
	serverReader, clientWriter := io.Pipe()
	handle, err := transport.IO(serverReader, serverWriter, nil)
	if err != nil {
		t.Fatal(err)
	}
	session, err := server.Connect(context.Background(), handle)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = clientWriter.Close(); _ = session.Shutdown(context.Background()) })
	return &rawStdio{reader: bufio.NewReader(clientReader), writer: clientWriter}
}

// readResponse reads frames until the response to an outstanding request
// arrives, skipping server-initiated notifications. A server may legally
// deliver notifications (for example notifications/tools/list_changed after
// a tool is removed mid-call) ahead of, or interleaved with, a response; a
// raw client that assumes the first frame is the response reads the wrong
// frame under contention. Frames with an "id" are responses; frames with a
// "method" but no "id" are notifications and are logged and skipped.
func (r *rawStdio) readResponse(t *testing.T) map[string]json.RawMessage {
	t.Helper()
	for skipped := 0; ; skipped++ {
		if skipped >= 32 {
			t.Fatalf("FAIL no response frame after %d consecutive notifications", skipped)
		}
		line, err := r.reader.ReadBytes('\n')
		if err != nil {
			t.Fatalf("FAIL no response: %v", err)
		}
		var reply map[string]json.RawMessage
		if err := json.Unmarshal(bytes.TrimSpace(line), &reply); err != nil {
			t.Fatalf("FAIL unreadable frame %q: %v", bytes.TrimSpace(line), err)
		}
		if _, hasID := reply["id"]; hasID {
			return reply
		}
		method, isNotification := reply["method"]
		if !isNotification {
			t.Fatalf("FAIL frame is neither a response nor a notification: %s", bytes.TrimSpace(line))
		}
		t.Logf("skipping interleaved notification: %s", method)
	}
}

func (r *rawStdio) call(t *testing.T, method string) map[string]json.RawMessage {
	t.Helper()
	request := `{"jsonrpc":"2.0","id":1,"method":"` + method + `","params":{` + modernMeta + `}}` + "\n"
	if _, err := io.WriteString(r.writer, request); err != nil {
		t.Fatal(err)
	}
	return r.readResponse(t)
}

var listMethods = map[string]string{"tools/list": "tools", "prompts/list": "prompts", "resources/list": "resources", "resources/templates/list": "resourceTemplates"}

// FA31: a declared capability answers its current set, possibly empty.
func TestListEmptyWithCapability(t *testing.T) {
	server, err := mcp.NewServer(&mcp.ServerOptions{Implementation: &p.Implementation{Name: "declared", Version: "1"},
		DeclareTools: true, DeclarePrompts: true, DeclareResources: true})
	if err != nil {
		t.Fatal(err)
	}
	raw := rawServer(t, server)
	for method, field := range listMethods {
		reply := raw.call(t, method)
		if reply["error"] != nil {
			t.Errorf("FAIL %s with a declared capability: %s", method, reply["error"])
			continue
		}
		var result map[string]json.RawMessage
		if json.Unmarshal(reply["result"], &result) != nil || string(result[field]) != "[]" {
			t.Errorf("FAIL %s did not answer an empty set: %s", method, reply["result"])
		}
	}
	reply := raw.call(t, "server/discover")
	var discovered struct {
		Capabilities map[string]json.RawMessage `json:"capabilities"`
	}
	if json.Unmarshal(reply["result"], &discovered) != nil || discovered.Capabilities["tools"] == nil || discovered.Capabilities["prompts"] == nil || discovered.Capabilities["resources"] == nil {
		t.Errorf("FAIL declared capabilities not advertised: %s", reply["result"])
	}
}

// FA31: an undeclared capability answers -32601 Method not found.
func TestListWithoutCapabilityMethodNotFound(t *testing.T) {
	bare, err := mcp.NewServer(&mcp.ServerOptions{Implementation: &p.Implementation{Name: "bare", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	raw := rawServer(t, bare)
	for method := range listMethods {
		var failure struct {
			Code int `json:"code"`
		}
		reply := raw.call(t, method)
		if json.Unmarshal(reply["error"], &failure) != nil || failure.Code != -32601 {
			t.Errorf("FAIL %s without its capability: %s %s", method, reply["error"], reply["result"])
		}
	}
	tools := rawServer(t, eraServer(t, nil))
	if reply := tools.call(t, "tools/list"); reply["error"] != nil {
		t.Errorf("FAIL registered tools did not declare the capability: %s", reply["error"])
	}
	var failure struct {
		Code int `json:"code"`
	}
	if reply := tools.call(t, "prompts/list"); json.Unmarshal(reply["error"], &failure) != nil || failure.Code != -32601 {
		t.Errorf("FAIL prompts/list on a tools-only server: %s", reply["error"])
	}
}

func legacyPost(t *testing.T, endpoint, session, body string) (int, string) {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(body))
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
	_, _ = io.Copy(io.Discard, response.Body)
	return response.StatusCode, response.Header.Get("Mcp-Session-Id")
}

// FA33: the legacy session idle timeout is an HTTPServerOptions field; zero
// selects the 30-minute default, so a briefly idle session survives, and a
// negative value is rejected.
func TestLegacySessionTimeoutOption(t *testing.T) {
	if _, err := eraServer(t, nil).HTTPHandler(&mcp.HTTPServerOptions{LegacySessionTimeout: -time.Second}); err == nil || !errorsIsRegistration(err) {
		t.Errorf("FAIL negative LegacySessionTimeout accepted: %v", err)
	}
	for name, timeout := range map[string]time.Duration{"default": 0, "configured": time.Hour} {
		t.Run(name, func(t *testing.T) {
			handler, err := eraServer(t, nil).HTTPHandler(&mcp.HTTPServerOptions{LegacySessionTimeout: timeout})
			if err != nil {
				t.Fatal(err)
			}
			listener := httptest.NewServer(handler)
			defer listener.Close()
			status, session := legacyPost(t, listener.URL, "", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"legacy","version":"1"}}}`)
			if status != http.StatusOK || session == "" {
				t.Fatalf("FAIL legacy initialize: %d %q", status, session)
			}
			if status, _ := legacyPost(t, listener.URL, session, `{"jsonrpc":"2.0","method":"notifications/initialized"}`); status != http.StatusAccepted {
				t.Fatalf("FAIL legacy initialized: %d", status)
			}
			time.Sleep(700 * time.Millisecond)
			if status, _ := legacyPost(t, listener.URL, session, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`); status != http.StatusOK {
				t.Errorf("FAIL legacy session expired early under %s timeout: %d", name, status)
			}
		})
	}
}

func errorsIsRegistration(err error) bool { return errors.Is(err, mcp.ErrRegistration) }
