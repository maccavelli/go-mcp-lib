package mcp

// Tests of 0032-MADR-move-the-go-sdk-pin-to-1-9-1.md row U6: go-sdk v1.9.1 labels a tools/call, prompts/get or
// resources/read result only after receiving middleware returns, so go-mcp-lib's own checks label a JSON copy by
// go-sdk's rule on a modern session, and leave a legacy session's projection as it was.

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"sync"
	"testing"

	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// decodedSDKResult decodes a wire result into go-sdk's own type, as go-sdk's UnmarshalJSON does, so a
// resultType on the wire becomes the unexported label NeedsInput reads.
func decodedSDKResult[T any](t *testing.T, body string) *T {
	t.Helper()
	result := new(T)
	if err := json.Unmarshal([]byte(body), result); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	return result
}

// capturedRequest returns the go-sdk request a server session received for method, from a server whose
// receiving middleware records it.
type capturedRequest struct {
	mu       sync.Mutex
	requests map[string]sdk.Request
}

func (c *capturedRequest) install(server *Server) {
	server.sdk.AddReceivingMiddleware(func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, request sdk.Request) (sdk.Result, error) {
			c.mu.Lock()
			if c.requests == nil {
				c.requests = map[string]sdk.Request{}
			}
			c.requests[method] = request
			c.mu.Unlock()
			return next(ctx, method, request)
		}
	})
}

func (c *capturedRequest) get(method string) sdk.Request {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.requests[method]
}

// modernRequest is a tools/call request received on a modern (2026-07-28) in-memory session.
func modernRequest(t *testing.T) sdk.Request {
	t.Helper()
	server, err := NewServer(&ServerOptions{Implementation: &mcplib.Implementation{Name: "label", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := AddTool(server, &ToolRegistration{Name: "noop"}, func(context.Context, *ToolRequest, map[string]any) (*mcplib.CallToolResult, any, error) {
		return nil, nil, nil
	}); err != nil {
		t.Fatal(err)
	}
	captured := &capturedRequest{}
	captured.install(server)
	serverEnd, clientEnd := InMemoryTransport()
	ctx := liveContext(t)
	go func() { _, _ = server.Connect(ctx, serverEnd) }()
	client, err := NewClient(&ClientOptions{Implementation: &mcplib.Implementation{Name: "label-client", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	session, err := client.Connect(ctx, clientEnd)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	// The call's own outcome depends on the labelling under test; only the request it carried matters here.
	_, _ = session.CallTool(ctx, "noop", nil)
	request := captured.get("tools/call")
	if request == nil || legacySession(request) {
		t.Fatalf("no modern tools/call request captured: %v", request)
	}
	return request
}

// legacyRequest is a ping request received on a legacy-negotiated (2025-06-18) session; middlewareResultFor
// reads only the session from it.
func legacyRequest(t *testing.T) sdk.Request {
	t.Helper()
	server, err := NewServer(&ServerOptions{Implementation: &mcplib.Implementation{Name: "label", Version: "1"}, DeclareTools: true})
	if err != nil {
		t.Fatal(err)
	}
	captured := &capturedRequest{}
	captured.install(server)
	wire, err := newLinkedWire(server)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(wire.finish)
	if _, err := wire.call(legacyInitialize); err != nil {
		t.Fatal(err)
	}
	if err := wire.write(frame("", "notifications/initialized", "empty")); err != nil {
		t.Fatal(err)
	}
	if reply, err := wire.call(frame("10", "ping", "empty")); err != nil || pingAnswered(reply) != "" {
		t.Fatalf("legacy ping: %v %s", err, pingAnswered(reply))
	}
	request := captured.get("ping")
	if request == nil || !legacySession(request) {
		t.Fatalf("no legacy request captured: %v", request)
	}
	return request
}

// resultLabel reads the owned projection's type and resultType.
func resultLabel(value any) string {
	if value == nil || reflect.ValueOf(value).IsNil() {
		return "nil"
	}
	switch owned := value.(type) {
	case *mcplib.CallToolResult:
		return "CallToolResult/" + owned.ResultType
	case *mcplib.GetPromptResult:
		return "GetPromptResult/" + owned.ResultType
	case *mcplib.ReadResourceResult:
		return "ReadResourceResult/" + owned.ResultType
	case *mcplib.InputRequiredResult:
		return "InputRequiredResult/" + owned.ResultType
	default:
		return fmt.Sprintf("%T", value)
	}
}

func TestMiddlewareResultLabelsMultiRoundTrip(t *testing.T) {
	modern := modernRequest(t)
	cases := []struct {
		name   string
		method string
		source sdk.Result
		want   string
	}{
		{"tools/call unlabelled", "tools/call", &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "x"}}}, "CallToolResult/complete"},
		{"prompts/get unlabelled", "prompts/get", decodedSDKResult[sdk.GetPromptResult](t, `{"messages":[{"role":"user","content":{"type":"text","text":"x"}}]}`), "GetPromptResult/complete"},
		{"resources/read unlabelled", "resources/read", decodedSDKResult[sdk.ReadResourceResult](t, `{"contents":[{"uri":"test://r","text":"x"}],"ttlMs":0,"cacheScope":"public"}`), "ReadResourceResult/complete"},
		{"tools/call asks for input", "tools/call", &sdk.CallToolResult{RequestState: "state-1"}, "InputRequiredResult/input_required"},
		{"tools/call NeedsInput", "tools/call", decodedSDKResult[sdk.CallToolResult](t, `{"resultType":"input_required","requestState":"state-1"}`), "InputRequiredResult/input_required"},
		{"tools/call labelled complete asks nothing", "tools/call", decodedSDKResult[sdk.CallToolResult](t, `{"content":[{"type":"text","text":"x"}],"resultType":"complete"}`), "CallToolResult/complete"},
		// go-sdk's annotateResultType relabels unconditionally, so a label the result carries never decides.
		{"tools/call labelled complete asks for state relabels", "tools/call", decodedSDKResult[sdk.CallToolResult](t, `{"resultType":"complete","requestState":"s"}`), "InputRequiredResult/input_required"},
		{"tools/call labelled input_required asks nothing relabels", "tools/call", decodedSDKResult[sdk.CallToolResult](t, `{"content":[{"type":"text","text":"x"}],"resultType":"input_required"}`), "CallToolResult/complete"},
		// inputRequests alone, with no requestState, is go-sdk's other way to ask for input.
		{"tools/call asks by inputRequests only", "tools/call", &sdk.CallToolResult{InputRequests: sdk.InputRequestMap{"a": &sdk.ElicitParams{Mode: "url", Message: "m", URL: "https://example.invalid/auth", ElicitationID: "e1"}}}, "InputRequiredResult/input_required"},
	}
	for _, c := range cases {
		got, err := middlewareResultFor(c.method, modern, c.source)
		if err != nil {
			t.Errorf("FAIL modern %s: %v", c.name, err)
			continue
		}
		if label := resultLabel(got); label != c.want {
			t.Errorf("FAIL modern %s: %s, want %s", c.name, label, c.want)
		}
	}
	if input, ok := cases[4].source.(*sdk.CallToolResult); !ok || !input.NeedsInput() {
		t.Errorf("FAIL the NeedsInput fixture does not report NeedsInput")
	}

	// A legacy session keeps its projection: middlewareResultFor answers exactly what ownedLegacyResult does.
	legacy := legacyRequest(t)
	for _, c := range cases {
		got, err := middlewareResultFor(c.method, legacy, c.source)
		var want any
		var wantErr error
		switch c.method {
		case "tools/call":
			want, wantErr = ownedLegacyResult[mcplib.CallToolResult](c.source)
		case "prompts/get":
			want, wantErr = ownedLegacyResult[mcplib.GetPromptResult](c.source)
		case "resources/read":
			want, wantErr = ownedLegacyResult[mcplib.ReadResourceResult](c.source)
		}
		if fmt.Sprint(err) != fmt.Sprint(wantErr) || resultLabel(got) != resultLabel(want) {
			t.Errorf("FAIL legacy %s: %s %v, want %s %v", c.name, resultLabel(got), err, resultLabel(want), wantErr)
		}
	}
	if got, err := middlewareResultFor("tools/call", legacy, cases[0].source); err != nil || resultLabel(got) != "CallToolResult/complete" {
		t.Errorf("FAIL legacy tools/call unlabelled: %s %v, want CallToolResult/complete", resultLabel(got), err)
	}
}
