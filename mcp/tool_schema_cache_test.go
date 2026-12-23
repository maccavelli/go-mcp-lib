package mcp_test

import (
	"context"
	"testing"

	mcp "github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
)

// Tool schemas compile once per registration, each on its own adapter, so the
// protocol cache key does not reach them (0028 MADR rows K8 and K10).

func textTool(t *testing.T, server *mcp.Server, name, reply string, schema map[string]any) {
	t.Helper()
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: name, InputSchema: schema},
		func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, any, error) {
			return mcp.TextResult(reply), nil, nil
		}); err != nil {
		t.Fatalf("FAIL add tool %s: %v", name, err)
	}
}

func requiredMember(kind string) map[string]any {
	return map[string]any{
		"type":       "object",
		"properties": map[string]any{"n": map[string]any{"type": kind}},
		"required":   []any{"n"},
	}
}

// expectCall reports a FAIL line when the call's acceptance differs from want;
// an accepted call must answer with the registration's reply.
func expectCall(t *testing.T, ctx context.Context, client *mcp.ClientSession, label, name string, args map[string]any, accepted bool, reply string) {
	t.Helper()
	result, err := client.CallTool(ctx, name, args)
	if err != nil {
		t.Errorf("FAIL %s: call error %v", label, err)
		return
	}
	if isError(result) == accepted {
		t.Errorf("FAIL %s: accepted=%v, want %v (%s)", label, !isError(result), accepted, resultText(t, result))
		return
	}
	if accepted && resultText(t, result) != reply {
		t.Errorf("FAIL %s: reply %q, want %q", label, resultText(t, result), reply)
	}
}

// K8: a tool removed and added again under its name validates with the new
// registration's input schema, never a compilation kept from the old one.
func TestReAddedToolUsesNewSchema(t *testing.T) {
	server := consumerServer(t, nil)
	textTool(t, server, "reload", "v1", requiredMember("string"))
	client, _ := consumerPair(t, server, nil)
	ctx := consumerDeadline(t)
	expectCall(t, ctx, client, "first registration, string", "reload", map[string]any{"n": "x"}, true, "v1")
	expectCall(t, ctx, client, "first registration, integer", "reload", map[string]any{"n": 1}, false, "")
	server.RemoveTools("reload")
	textTool(t, server, "reload", "v2", requiredMember("integer"))
	expectCall(t, ctx, client, "second registration, integer", "reload", map[string]any{"n": 1}, true, "v2")
	expectCall(t, ctx, client, "second registration, string", "reload", map[string]any{"n": "x"}, false, "")
}

// K10: two tools with identical input schemas compile independently; removing
// one leaves the other accepting and rejecting as before.
func TestIdenticalToolSchemasIndependent(t *testing.T) {
	server := consumerServer(t, nil)
	textTool(t, server, "left", "left", requiredMember("string"))
	textTool(t, server, "right", "right", requiredMember("string"))
	client, _ := consumerPair(t, server, nil)
	ctx := consumerDeadline(t)
	expectCall(t, ctx, client, "right before removal, valid", "right", map[string]any{"n": "x"}, true, "right")
	server.RemoveTools("left")
	expectCall(t, ctx, client, "right after removal, valid", "right", map[string]any{"n": "x"}, true, "right")
	expectCall(t, ctx, client, "right after removal, wrong type", "right", map[string]any{"n": 1}, false, "")
	expectCall(t, ctx, client, "right after removal, missing member", "right", map[string]any{}, false, "")
}
