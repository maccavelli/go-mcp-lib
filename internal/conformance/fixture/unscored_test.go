package fixture

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

// The official runner's JSON_SCHEMA_2020_12_FIXTURE, kept independent of the
// fixture's own schema2020 so a change on either side is caught.
const runnerSchema2020 = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "type": "object",
  "$defs": {"address": {"$anchor": "addressDef", "type": "object",
    "properties": {"street": {"type": "string"}, "city": {"type": "string"}}}},
  "properties": {
    "name": {"type": "string"},
    "address": {"$ref": "#/$defs/address"},
    "contactMethod": {"type": "string", "enum": ["phone", "email"]},
    "phone": {"type": "string"},
    "email": {"type": "string"}
  },
  "allOf": [{"anyOf": [{"required": ["phone"]}, {"required": ["email"]}]}],
  "if": {"properties": {"contactMethod": {"const": "phone"}}, "required": ["contactMethod"]},
  "then": {"required": ["phone"]},
  "else": {"required": ["email"]},
  "additionalProperties": false
}`

func runnerSchema(t *testing.T) any {
	t.Helper()
	var schema any
	if err := json.Unmarshal([]byte(runnerSchema2020), &schema); err != nil {
		t.Fatal(err)
	}
	return schema
}

// rawExchange posts one modern request with exactly the given header names
// and values (no canonicalisation) and decodes its JSON-RPC answer.
func rawExchange(t *testing.T, url string, body map[string]any, headers map[string]string) (int, map[string]any) {
	t.Helper()
	params, _ := body["params"].(map[string]any)
	if params == nil {
		params = map[string]any{}
	}
	params["_meta"] = map[string]any{"io.modelcontextprotocol/protocolVersion": "2026-07-28",
		"io.modelcontextprotocol/clientInfo": map[string]any{"name": "unscored", "version": "1"}, "io.modelcontextprotocol/clientCapabilities": map[string]any{}}
	body["params"], body["jsonrpc"], body["id"] = params, "2.0", 9
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequestWithContext(deadline(t), http.MethodPost, url, bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	request.Header["Content-Type"] = []string{"application/json"}
	request.Header["Accept"] = []string{"application/json, text/event-stream"}
	request.Header["MCP-Protocol-Version"] = []string{"2026-07-28"}
	for key, value := range headers {
		request.Header[key] = []string{value}
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if index := strings.LastIndex(text, "data: "); index >= 0 {
		text = strings.TrimSpace(text[index+len("data: "):])
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(text), &decoded); err != nil {
		t.Fatalf("FAIL %v answered %d %q: %v", body["method"], response.StatusCode, raw, err)
	}
	return response.StatusCode, decoded
}

func errorCode(reply map[string]any) float64 {
	refusal, _ := reply["error"].(map[string]any)
	code, _ := refusal["code"].(float64)
	return code
}

// json-schema-2020-12 (server, unscored for 2026-07-28): tools/list carries
// the focal tool's inputSchema with every 2020-12 keyword preserved
// ($schema, $defs, $anchor, $ref, allOf/anyOf, if/then/else,
// additionalProperties), exactly as the runner's fixture.
func TestUnscoredJSONSchema2020Preserved(t *testing.T) {
	url := serve(t)
	status, listed := rawExchange(t, url, map[string]any{"method": "tools/list"}, map[string]string{"Mcp-Method": "tools/list"})
	if status != http.StatusOK {
		t.Fatalf("FAIL tools/list: %d %v", status, listed)
	}
	result, _ := listed["result"].(map[string]any)
	tools, _ := result["tools"].([]any)
	for _, entry := range tools {
		tool, _ := entry.(map[string]any)
		if tool["name"] != "json_schema_2020_12_tool" {
			continue
		}
		if !reflect.DeepEqual(tool["inputSchema"], runnerSchema(t)) {
			got, _ := json.Marshal(tool["inputSchema"])
			t.Errorf("FAIL 2020-12 inputSchema not preserved:\n got %s\nwant %s", got, runnerSchema2020)
		}
		return
	}
	t.Fatal("FAIL json_schema_2020_12_tool not listed")
}

// http-header-validation (server, unscored for 2026-07-28): standard header
// mismatches are 400 with HeaderMismatch (-32020); header names are
// case-insensitive, values case-sensitive, and surrounding whitespace is
// accepted.
func TestUnscoredHTTPHeaderValidation(t *testing.T) {
	url := serve(t)
	call := map[string]any{"name": "test_simple_text", "arguments": map[string]any{}}
	for _, tc := range []struct {
		name    string
		method  string
		params  map[string]any
		headers map[string]string
		accept  bool
	}{
		{"mismatched-method", "tools/list", nil, map[string]string{"Mcp-Method": "prompts/list"}, false},
		{"missing-method", "tools/list", nil, map[string]string{}, false},
		{"mismatched-name", "tools/call", call, map[string]string{"Mcp-Method": "tools/call", "Mcp-Name": "wrong_tool_name"}, false},
		{"whitespace-name", "tools/call", call, map[string]string{"Mcp-Method": "tools/call", "Mcp-Name": "  test_simple_text  "}, true},
		{"missing-name", "tools/call", call, map[string]string{"Mcp-Method": "tools/call"}, false},
		{"lowercase-header-name", "tools/list", nil, map[string]string{"mcp-method": "tools/list"}, true},
		{"uppercase-header-name", "tools/list", nil, map[string]string{"MCP-METHOD": "tools/list"}, true},
		{"uppercase-value", "tools/list", nil, map[string]string{"Mcp-Method": "TOOLS/LIST"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			params := map[string]any{}
			for key, value := range tc.params {
				params[key] = value
			}
			status, reply := rawExchange(t, url, map[string]any{"method": tc.method, "params": params}, tc.headers)
			if tc.accept {
				if status >= 400 || reply["error"] != nil {
					t.Errorf("FAIL %s rejected: %d %v", tc.name, status, reply["error"])
				}
				return
			}
			if status != http.StatusBadRequest || errorCode(reply) != -32020 {
				t.Errorf("FAIL %s: %d %v, want 400 -32020", tc.name, status, reply["error"])
			}
		})
	}
}

// http-custom-header-server-validation (server, unscored for 2026-07-28):
// Mcp-Param-* values are checked against the body: valid Base64 is decoded,
// bad padding or characters and an omitted header are 400 -32020, and a value
// without the complete =?base64?...?= wrapper is literal.
func TestUnscoredCustomHeaderValidation(t *testing.T) {
	url := serve(t)
	for _, tc := range []struct {
		name, body, header string
		omit, accept       bool
	}{
		{"valid-base64", "Hello", "=?base64?SGVsbG8=?=", false, true},
		{"bad-padding", "Hello", "=?base64?SGVsbG8?=", false, false},
		{"bad-characters", "Hello", "=?base64?SGVs!!!bG8=?=", false, false},
		{"missing-prefix-literal", "SGVsbG8=", "SGVsbG8=", false, true},
		{"missing-suffix-literal", "=?base64?SGVsbG8=", "=?base64?SGVsbG8=", false, true},
		{"omitted-header", "test-value", "", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			headers := map[string]string{"Mcp-Method": "tools/call", "Mcp-Name": "test_custom_header"}
			if !tc.omit {
				headers["Mcp-Param-Region"] = tc.header
			}
			status, reply := rawExchange(t, url, map[string]any{"method": "tools/call",
				"params": map[string]any{"name": "test_custom_header", "arguments": map[string]any{"region": tc.body}}}, headers)
			if tc.accept {
				raw, _ := json.Marshal(reply["result"])
				if status >= 400 || reply["error"] != nil || !strings.Contains(string(raw), "region="+tc.body) {
					t.Errorf("FAIL %s rejected: %d %v %s", tc.name, status, reply["error"], raw)
				}
				return
			}
			if status != http.StatusBadRequest || errorCode(reply) != -32020 {
				t.Errorf("FAIL %s: %d %v, want 400 -32020", tc.name, status, reply["error"])
			}
		})
	}
}

// json-schema-2020-12-preservation (client, added after the 2026-07-28
// release): the library client hands the caller a listed inputSchema with
// every 2020-12 keyword intact, and sends it back unchanged as an argument.
func TestUnscoredClientSchemaPreservation(t *testing.T) {
	var mu sync.Mutex
	var echoed json.RawMessage
	listener := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		var message struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params struct {
				Arguments struct {
					Schema json.RawMessage `json:"schema"`
				} `json:"arguments"`
			} `json:"params"`
		}
		_ = json.Unmarshal(body, &message)
		writer.Header().Set("Content-Type", "application/json")
		switch message.Method {
		case "server/discover":
			_, _ = fmt.Fprintf(writer, `{"jsonrpc":"2.0","id":%s,"result":{"resultType":"complete","supportedVersions":["2026-07-28"],"capabilities":{"tools":{}},"serverInfo":{"name":"mock","version":"1"}}}`, message.ID)
		case "tools/list":
			_, _ = fmt.Fprintf(writer, `{"jsonrpc":"2.0","id":%s,"result":{"resultType":"complete","ttlMs":0,"cacheScope":"private","tools":[`+
				`{"name":"json_schema_2020_12_tool","inputSchema":%s},{"name":"json_schema_echo","inputSchema":{"type":"object"}}]}}`, message.ID, runnerSchema2020)
		case "tools/call":
			mu.Lock()
			echoed = append(json.RawMessage(nil), message.Params.Arguments.Schema...)
			mu.Unlock()
			_, _ = fmt.Fprintf(writer, `{"jsonrpc":"2.0","id":%s,"result":{"resultType":"complete","content":[{"type":"text","text":"ok"}]}}`, message.ID)
		default:
			writer.WriteHeader(http.StatusAccepted)
		}
	}))
	defer listener.Close()
	ctx := deadline(t)
	client, err := mcp.NewClient(&mcp.ClientOptions{Implementation: &p.Implementation{Name: "preservation", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	handle, err := transport.HTTPClient(listener.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	session, err := client.Connect(ctx, handle)
	if err != nil {
		t.Fatalf("FAIL connect: %v", err)
	}
	defer func() { _ = session.Close() }()
	tools, err := session.ListTools(ctx)
	if err != nil {
		t.Fatalf("FAIL tools/list: %v", err)
	}
	var observed any
	for _, tool := range tools.Tools {
		if tool.Name == "json_schema_2020_12_tool" {
			observed = tool.InputSchema
		}
	}
	if observed == nil {
		t.Fatal("FAIL focal tool not delivered to the caller")
	}
	if _, err := session.CallTool(ctx, "json_schema_echo", map[string]any{"schema": observed}); err != nil {
		t.Fatalf("FAIL echo call: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	var got any
	if err := json.Unmarshal(echoed, &got); err != nil || !reflect.DeepEqual(got, runnerSchema(t)) {
		t.Errorf("FAIL client altered the 2020-12 inputSchema:\n got %s\nwant %s", echoed, runnerSchema2020)
	}
}
