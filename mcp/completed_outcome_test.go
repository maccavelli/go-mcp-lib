package mcp

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/maccavelli/go-mcp-lib/internal/transporthandle"
	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
)

// TestCompletedOperationKeepsItsOutcome pins FA22's boundary between a call
// and its session: a transport failure recorded after an operation's response
// arrived (a child that answers and then exits) ends the session, but the
// completed operation keeps its result. Only an operation that itself failed
// is reclassified by the retained cause. The failure is installed between the
// response and the return deterministically, by replacing the live session's
// failure state with one that has already failed.
func TestCompletedOperationKeepsItsOutcome(t *testing.T) {
	server := newTestServer(t)
	echo := func(_ context.Context, _ *ToolRequest, in echoInput) (*mcplib.CallToolResult, echoOutput, error) {
		return nil, echoOutput{Reply: in.Message}, nil
	}
	if err := AddTool(server, &ToolRegistration{Name: "echo"}, echo); err != nil {
		t.Fatal(err)
	}
	pair := connectLive(t, server, nil)
	ctx := liveContext(t)
	ended := func() *transporthandle.Failure {
		failure := transporthandle.NewFailure()
		_ = failure.Fail(&transporthandle.Error{Kind: transporthandle.ErrInterrupted,
			Message: "peer exited after answering", OutcomeUnknown: true})
		return failure
	}
	live := pair.client.failure
	pair.client.failure = ended()

	result, err := pair.client.CallTool(ctx, "echo", map[string]any{"message": "answered"})
	if err != nil || result == nil {
		t.Fatalf("FAIL answered call lost its result to a later transport failure: %+v %v", result, err)
	}
	if structured, ok := result.StructuredContent.Get(); !ok || !strings.Contains(string(structured), `"reply":"answered"`) {
		t.Errorf("FAIL answered call result changed: %s", structured)
	}
	if tools, err := pair.client.ListTools(ctx); err != nil || tools == nil || len(tools.Tools) != 1 {
		t.Errorf("FAIL answered list lost its result to a later transport failure: %+v %v", tools, err)
	}
	if _, err := pair.client.CallTool(ctx, "absent", nil); !errors.Is(err, transporthandle.ErrInterrupted) || !errors.Is(err, ErrTransport) {
		t.Errorf("FAIL a failed call is not reclassified by the retained transport cause: %v", err)
	}
	if err := pair.client.Err(); !errors.Is(err, transporthandle.ErrInterrupted) {
		t.Errorf("FAIL the session no longer reports its transport failure: %v", err)
	}
	if err := pair.client.Wait(ctx); !errors.Is(err, transporthandle.ErrInterrupted) {
		t.Errorf("FAIL session Wait no longer reports its transport failure: %v", err)
	}
	pair.client.failure = live

	pair.server.failure = ended()
	if err := pair.server.NotifyProgress(ctx, "sent", 0.5, "half"); err != nil {
		t.Errorf("FAIL delivered server notification reported as failed: %v", err)
	}
	if err := pair.server.NotifyProgress(ctx, "", 0.5, "refused"); !errors.Is(err, transporthandle.ErrInterrupted) {
		t.Errorf("FAIL a failed server operation is not reclassified by the retained transport cause: %v", err)
	}
	if err := pair.server.Err(); !errors.Is(err, transporthandle.ErrInterrupted) {
		t.Errorf("FAIL the server session no longer reports its transport failure: %v", err)
	}
}
