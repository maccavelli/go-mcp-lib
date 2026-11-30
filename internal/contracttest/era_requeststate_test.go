package contracttest

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
)

// TestEraServerLegacyStateOnlyBounded pins what a 2025-11-25 session sees
// when a library handler answers with a state-only input-required result. A
// legacy client has no retry loop, and the pinned SDK's legacy middleware only
// fulfills input requests, so the library refuses the result: the handler runs
// once and the legacy client receives a JSON-RPC error, never an empty success
// and never a reinvocation loop.
func TestEraServerLegacyStateOnlyBounded(t *testing.T) {
	server, err := mcp.NewServer(&mcp.ServerOptions{Implementation: implementation("era-server")})
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "echo", Description: "state-only echo"},
		func(_ context.Context, request *mcp.ToolRequest, _ echoInput) (*p.CallToolResult, echoOutput, error) {
			calls.Add(1)
			state := &p.InputRequiredResult{ResultType: "input_required", RequestState: p.Present("legacy-state")}
			return nil, echoOutput{}, request.RequireInput(state)
		}); err != nil {
		t.Fatal(err)
	}
	child, log := serveLegacyClient(t, server)
	if err := child.wait(t, 15*time.Second); err == nil {
		t.Errorf("FAIL legacy client accepted a state-only result as success:\n%s", child.stderr.String())
	}
	output := child.stderr.String()
	t.Logf("legacy client saw: %s", strings.TrimSpace(output))
	if !strings.Contains(output, "LEGACYPEER error: call echo:") || !strings.Contains(output, "2026-07-28") {
		t.Errorf("FAIL legacy client error does not name the state-only refusal:\n%s", output)
	}
	if got := calls.Load(); got != 1 {
		t.Errorf("FAIL state-only handler ran %d times on a legacy session, want 1", got)
	}
	if sent := log.count(false, "tools/call"); sent != 1 {
		t.Errorf("FAIL legacy client sent %d tools/call requests, want 1", sent)
	}
	refused := false
	for _, frame := range log.decoded(true) {
		if state, leaked := frame.Result["requestState"]; leaked {
			t.Errorf("FAIL state-only result reached a legacy session: requestState=%s", state)
		}
		if frame.Error != nil {
			refused = true
		}
	}
	if !refused {
		t.Error("FAIL no JSON-RPC error was sent to the legacy client")
	}
}
