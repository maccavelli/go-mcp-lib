package mcp_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"

	mcp "github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

// S1 (0016 cross-phase review): a Diagnostics sink that panics is contained.
// The server's sink runs inside the panic-recovery paths, so a second panic
// there must not end the process or the session: the event is dropped, the
// client still gets the sanitized answer, and later calls work.
func TestDiagnosticsSinkPanicContained(t *testing.T) {
	var serverEvents atomic.Int32
	server := consumerServer(t, &mcp.ServerOptions{Diagnostics: func(context.Context, mcp.Diagnostic) {
		serverEvents.Add(1)
		panic("sink-secret")
	}})
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "boom"},
		func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, any, error) {
			panic("handler-secret")
		}); err != nil {
		t.Fatal(err)
	}
	noopTool(t, server, "after", "trap")
	if err := server.UseMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, request mcp.Request) (any, error) {
			if call, ok := request.Parameters().(*p.CallToolRequestParams); ok && call.Name == "trap" {
				panic("middleware-secret")
			}
			return next(ctx, method, request)
		}
	}); err != nil {
		t.Fatal(err)
	}
	client, serverSession := consumerPair(t, server, nil)
	ctx := consumerDeadline(t)
	result, err := client.CallTool(ctx, "boom", nil)
	if err != nil {
		t.Fatalf("FAIL tool panic with a panicking sink surfaced as an error: %v", err)
	}
	if body := wire(t, result); !isError(result) || strings.Contains(body, "secret") {
		t.Errorf("FAIL tool panic result with a panicking sink: %s", body)
	}
	raw := rawServer(t, server)
	reply := raw.exchange(t, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"trap","arguments":{},`+modernMeta+`}}`)
	var failure struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if json.Unmarshal(reply["error"], &failure) != nil || failure.Code != -32603 || strings.Contains(failure.Message, "secret") {
		t.Errorf("FAIL middleware panic with a panicking sink: %s %s", reply["error"], reply["result"])
	}
	if got := serverEvents.Load(); got != 2 {
		t.Errorf("FAIL sink reached %d times, want 2", got)
	}
	for range 2 {
		if result, err := client.CallTool(ctx, "after", nil); err != nil || resultText(t, result) != "after" {
			t.Errorf("FAIL call after a sink panic: %v %v", result, err)
		}
	}
	if err := serverSession.Err(); err != nil {
		t.Errorf("FAIL server session ended by a sink panic: %v", err)
	}

	// Client side: the sink runs inside ListTools for an excluded tool and a
	// nonconforming schema.
	tools := `[{"name":"good","inputSchema":{"type":"object"}},` +
		`{"name":"bad","inputSchema":{"type":"object","properties":{"nested":{"type":"object","x-mcp-header":"Nested"}}}},` +
		`{"name":"noType","inputSchema":{"properties":{"a":{"type":"string"}}}}]`
	var clientEvents atomic.Int32
	consumer, err := mcp.NewClient(&mcp.ClientOptions{Implementation: &p.Implementation{Name: "proxy", Version: "1"},
		Diagnostics: func(context.Context, mcp.Diagnostic) {
			clientEvents.Add(1)
			panic("client-sink-secret")
		}})
	if err != nil {
		t.Fatal(err)
	}
	handle, err := transport.HTTPClient(foreignServer(t, tools), nil)
	if err != nil {
		t.Fatal(err)
	}
	session, err := consumer.Connect(ctx, handle)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	for range 2 {
		listed, err := session.ListTools(ctx)
		if err != nil {
			t.Fatalf("FAIL client ListTools with a panicking sink: %v", err)
		}
		if len(listed.Tools) != 2 || listed.Tools[0].Name != "good" || listed.Tools[1].Name != "noType" {
			t.Errorf("FAIL tools delivered with a panicking sink: %v", listed.Tools)
		}
	}
	if got := clientEvents.Load(); got != 4 {
		t.Errorf("FAIL client sink reached %d times, want 4", got)
	}
}
