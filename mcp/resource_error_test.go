package mcp_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	mcp "github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
)

// Rows V42, V43 and V55. The constructor in this clone is a stub that returns
// a plain error, so V42 and V43 are red. V55 characterizes today's wire forms.

type resourceWire struct {
	Code    int64           `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func (w resourceWire) String() string {
	return fmt.Sprintf("code=%d message=%q data=%s", w.Code, w.Message, w.Data)
}

func parseResourceWire(t *testing.T, name string, raw json.RawMessage) resourceWire {
	t.Helper()
	var wire resourceWire
	if len(raw) == 0 || json.Unmarshal(raw, &wire) != nil {
		t.Fatalf("FAIL %s: no error object: %s", name, raw)
	}
	return wire
}

func firstRunes(value string, n int) string {
	count := 0
	for i := range value {
		if count == n {
			return value[:i]
		}
		count++
	}
	return value
}

func jsonString(value string) string {
	body, _ := json.Marshal(value)
	return string(body)
}

func resourceReadFrame(id, uri string, modern bool) string {
	if modern {
		return `{"jsonrpc":"2.0","id":` + id + `,"method":"resources/read","params":{"uri":` + jsonString(uri) + `,` + modernMeta + `}}`
	}
	return `{"jsonrpc":"2.0","id":` + id + `,"method":"resources/read","params":{"uri":` + jsonString(uri) + `}}`
}

func streamResourceError(t *testing.T, server *mcp.Server, uri string, modern bool) resourceWire {
	t.Helper()
	raw := rawServer(t, server)
	if !modern {
		if reply := raw.exchange(t, legacyInitialize); reply["result"] == nil {
			t.Fatalf("FAIL legacy initialize: %s", reply["error"])
		}
		if _, err := io.WriteString(raw.writer, `{"jsonrpc":"2.0","method":"notifications/initialized"}`+"\n"); err != nil {
			t.Fatal(err)
		}
	}
	reply := raw.exchange(t, resourceReadFrame("2", uri, modern))
	return parseResourceWire(t, "stream", reply["error"])
}

func httpResourceError(t *testing.T, server *mcp.Server, uri string, modern bool) resourceWire {
	t.Helper()
	handler, err := server.HTTPHandler(&mcp.HTTPServerOptions{JSONResponse: true})
	if err != nil {
		t.Fatal(err)
	}
	listener := httptest.NewServer(handler)
	t.Cleanup(listener.Close)
	headers := map[string]string{"Content-Type": "application/json", "Accept": "application/json, text/event-stream"}
	frame := resourceReadFrame("2", uri, modern)
	if modern {
		headers["MCP-Protocol-Version"] = "2026-07-28"
		headers["Mcp-Method"] = "resources/read"
		headers["Mcp-Name"] = uri
	} else {
		status, session := legacyPost(t, listener.URL, "", legacyInitialize)
		if status != http.StatusOK || session == "" {
			t.Fatalf("FAIL legacy HTTP initialize: %d %q", status, session)
		}
		request, err := http.NewRequest(http.MethodPost, listener.URL, strings.NewReader(`{"jsonrpc":"2.0","method":"notifications/initialized"}`))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Mcp-Session-Id", session)
		request.Header.Set("MCP-Protocol-Version", "2025-11-25")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, response.Body)
		_ = response.Body.Close()
		headers["Mcp-Session-Id"] = session
		headers["MCP-Protocol-Version"] = "2025-11-25"
	}
	response := post(t, handler, frame, headers)
	var reply map[string]json.RawMessage
	if err := json.Unmarshal(response.Body.Bytes(), &reply); err != nil {
		t.Fatalf("FAIL http body: %v %s", err, response.Body.Bytes())
	}
	return parseResourceWire(t, "http", reply["error"])
}

func registerResource(t *testing.T, server *mcp.Server, uri string, fail func(string) error) {
	t.Helper()
	if err := mcp.AddResource(server, &mcp.ResourceRegistration{Name: "item", URI: uri},
		func(_ context.Context, request *mcp.ResourceRequest) (*p.ReadResourceResult, error) {
			return nil, fail(request.Params.URI)
		}); err != nil {
		t.Fatal(err)
	}
}

func registerTemplate(t *testing.T, server *mcp.Server, fail func(string) error) {
	t.Helper()
	if err := mcp.AddResourceTemplate(server, &mcp.ResourceTemplateRegistration{Name: "parts", URITemplate: "file:///t/parts/{id}"},
		func(_ context.Context, request *mcp.ResourceRequest) (*p.ReadResourceResult, error) {
			return nil, fail(request.Params.URI)
		}); err != nil {
		t.Fatal(err)
	}
}

func wantWire(t *testing.T, name string, got resourceWire, code int64, message, data string) {
	t.Helper()
	if got.Code != code || got.Message != message {
		t.Errorf("FAIL %s: %s, want code %d message %q", name, got, code, message)
	}
	if data == "" {
		if len(got.Data) != 0 {
			t.Errorf("FAIL %s: unexpected data %s", name, got.Data)
		}
		return
	}
	if string(got.Data) != data {
		t.Errorf("FAIL %s: data %s, want %s", name, got.Data, data)
	}
}

func TestResourceErrorWire(t *testing.T) {
	const uri = "file:///t/missing"
	fail := func(requested string) error { return mcp.ResourceError(requested) }
	cases := []struct {
		name   string
		modern bool
		http   bool
		tmpl   bool
	}{
		{"modern-stream-resource", true, false, false},
		{"legacy-stream-resource", false, false, false},
		{"modern-http-resource", true, true, false},
		{"legacy-http-resource", false, true, false},
		{"modern-stream-template", true, false, true},
		{"legacy-stream-template", false, false, true},
		{"modern-http-template", true, true, true},
		{"legacy-http-template", false, true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := consumerServer(t, nil)
			readURI := uri
			if tc.tmpl {
				registerTemplate(t, server, fail)
				readURI = "file:///t/parts/1"
			} else {
				registerResource(t, server, uri, fail)
			}
			var got resourceWire
			if tc.http {
				got = httpResourceError(t, server, readURI, tc.modern)
			} else {
				got = streamResourceError(t, server, readURI, tc.modern)
			}
			want := `{"uri":` + jsonString(readURI) + `}`
			wantWire(t, tc.name, got, -32602, "mcp: protocol error: resource not found", want)
		})
	}
}

func TestResourceErrorKeepsHandlerMessage(t *testing.T) {
	const uri = "file:///t/expired"
	long := strings.Repeat("x", 300)
	cases := []struct {
		name    string
		fail    func(string) error
		message string
	}{
		{"unwrapped", func(string) error { return mcp.ResourceError(uri) }, "mcp: protocol error: resource not found"},
		{"wrapped", func(string) error { return fmt.Errorf("part 3 expired: %w", mcp.ResourceError(uri)) }, "mcp: protocol error: part 3 expired: resource not found"},
		{"long", func(string) error { return fmt.Errorf("%s: %w", long, mcp.ResourceError(uri)) }, "mcp: protocol error: " + firstRunes(long+": resource not found", 200)},
		{"newline", func(string) error { return fmt.Errorf("part\n3: %w", mcp.ResourceError(uri)) }, "mcp: protocol error: part 3: resource not found"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := consumerServer(t, nil)
			registerResource(t, server, uri, tc.fail)
			got := streamResourceError(t, server, uri, true)
			wantWire(t, tc.name, got, -32602, tc.message, `{"uri":`+jsonString(uri)+`}`)
		})
	}
}

func TestResourceErrorURIInputs(t *testing.T) {
	cases := map[string]string{
		"empty":               "",
		"invalid-utf8":        "bad\xff",
		"quote-and-backslash": "a\"b\\c",
		"mcp-scheme":          partURI(),
	}
	for name, uri := range cases {
		t.Run(name, func(t *testing.T) {
			server := consumerServer(t, nil)
			const readURI = "file:///t/echo"
			registerResource(t, server, readURI, func(string) error { return mcp.ResourceError(uri) })
			got := streamResourceError(t, server, readURI, true)
			wantData := `{"uri":` + jsonString(strings.ToValidUTF8(uri, "\uFFFD")) + `}`
			wantWire(t, name, got, -32602, "mcp: protocol error: resource not found", wantData)
		})
	}
	t.Run("tool", func(t *testing.T) {
		const uri = "file:///t/tool"
		server := consumerServer(t, nil)
		if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "missing"},
			func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, any, error) {
				return nil, nil, mcp.ResourceError(uri)
			}); err != nil {
			t.Fatal(err)
		}
		raw := rawServer(t, server)
		reply := raw.exchange(t, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"missing","arguments":{},`+modernMeta+`}}`)
		if reply["error"] == nil {
			t.Errorf("FAIL tool: no JSON-RPC error, result=%s", reply["result"])
			return
		}
		got := parseResourceWire(t, "tool", reply["error"])
		wantWire(t, "tool", got, -32602, "mcp: protocol error: resource not found", `{"uri":`+jsonString(uri)+`}`)
	})
}

func TestResourceHandlerErrorsUnchanged(t *testing.T) {
	const uri = "file:///t/plain"
	cases := []struct {
		name    string
		fail    func(string) error
		code    int64
		message string
		data    string
	}{
		{"plain", func(string) error { return errors.New("missing") }, -32603, "mcp: tool call error: resource handler failed", ""},
		{"typed-protocol", func(string) error { return &mcp.TypedError{Kind: mcp.ErrProtocol, Msg: "nope"} }, -32602, "mcp: tool call error: resource handler failed", ""},
		{"jsonrpc-data", func(string) error {
			return &mcp.TypedError{Kind: mcp.ErrProtocol, Msg: "nope", Cause: &jsonrpc.Error{Code: -32602, Message: "nope", Data: json.RawMessage(`{"uri":"file:///t/jsonrpc-data"}`)}}
		}, -32602, "mcp: tool call error: resource handler failed", `{"uri":"file:///t/jsonrpc-data"}`},
	}
	for _, era := range []bool{true, false} {
		eraName := "legacy"
		if era {
			eraName = "modern"
		}
		for _, tc := range cases {
			t.Run(eraName+"-"+tc.name, func(t *testing.T) {
				server := consumerServer(t, nil)
				registerResource(t, server, uri, tc.fail)
				got := streamResourceError(t, server, uri, era)
				wantWire(t, eraName+"-"+tc.name, got, tc.code, tc.message, tc.data)
			})
		}
	}
}
