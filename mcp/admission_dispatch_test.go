package mcp_test

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"

	mcp "github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
)

// S2 (0016 cross-phase review): admission and dispatch agree. User middleware
// runs after admission and before the SDK looks the tool up, so it forces the
// interleaving deterministically. A replacement registered in that window does
// not run for the admitted call: the admitted handler runs and its result is
// checked against the admitted output schema. A tool removed in that window
// is the library's own -32602 "Unknown tool: x".
func TestAdmittedToolDispatchedExactly(t *testing.T) {
	type replacement struct {
		Label string `json:"label"`
	}
	server := consumerServer(t, nil)
	register := func() {
		t.Helper()
		if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "x"},
			func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, searchOutput, error) {
				return nil, searchOutput{Count: 5}, nil
			}); err != nil {
			t.Fatal(err)
		}
	}
	register()
	var replacements atomic.Int32
	var mode atomic.Value
	mode.Store("")
	if err := server.UseMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, request mcp.Request) (any, error) {
			if call, ok := request.Parameters().(*p.CallToolRequestParams); ok && call.Name == "x" {
				switch mode.Load() {
				case "replace":
					server.RemoveTools("x")
					if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "x"},
						func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, replacement, error) {
							replacements.Add(1)
							return nil, replacement{Label: "new"}, nil
						}); err != nil {
						t.Error(err)
					}
				case "remove":
					server.RemoveTools("x")
				}
			}
			return next(ctx, method, request)
		}
	}); err != nil {
		t.Fatal(err)
	}
	client, _ := consumerPair(t, server, nil)
	ctx := consumerDeadline(t)

	mode.Store("replace")
	result, err := client.CallTool(ctx, "x", nil)
	if err != nil || isError(result) {
		t.Fatalf("FAIL admitted call replaced mid-dispatch: %v %v", result, err)
	}
	if raw, ok := result.StructuredContent.Get(); !ok || canonicalJSON(t, string(raw)) != `{"count":5}` {
		t.Errorf("FAIL admitted call did not run its admitted handler: %s", raw)
	}
	if got := replacements.Load(); got != 0 {
		t.Errorf("FAIL replacement handler ran %d times for a call admitted before it", got)
	}
	// The replacement serves calls admitted after it.
	mode.Store("")
	result, err = client.CallTool(ctx, "x", nil)
	if err != nil {
		t.Fatalf("FAIL call admitted to the replacement: %v", err)
	}
	if raw, _ := result.StructuredContent.Get(); canonicalJSON(t, string(raw)) != `{"label":"new"}` || replacements.Load() != 1 {
		t.Errorf("FAIL replacement call: %s (ran %d)", raw, replacements.Load())
	}

	mode.Store("remove")
	raw := rawServer(t, server)
	reply := raw.exchange(t, `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"x","arguments":{},`+modernMeta+`}}`)
	var failure struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if json.Unmarshal(reply["error"], &failure) != nil || failure.Code != -32602 || failure.Message != "Unknown tool: x" {
		t.Errorf("FAIL tool removed after admission: want -32602 \"Unknown tool: x\", got %s %s", reply["error"], reply["result"])
	}
}
