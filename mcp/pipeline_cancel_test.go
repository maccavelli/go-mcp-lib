package mcp

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"strings"
	"testing"
	"time"

	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
)

// waitCancelled waits for ctx to end, bounded by the hang guard; it reports
// whether the cancellation arrived.
func waitCancelled(t *testing.T, ctx context.Context) bool {
	timer := time.NewTimer(hangGuard(t))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return true
	case <-timer.C:
		return false
	}
}

// observedErrors installs an Observation middleware that sends the error of
// each operation of method on the returned channel.
func observedErrors(t *testing.T, server *Server, method string) <-chan error {
	t.Helper()
	seen := make(chan error, 4)
	if err := server.Observation(func(next MethodHandler) MethodHandler {
		return func(ctx context.Context, name string, request Request) (any, error) {
			result, err := next(ctx, name, request)
			if name == method {
				seen <- err
			}
			return result, err
		}
	}); err != nil {
		t.Fatal(err)
	}
	return seen
}

// cancelAfter runs call with a context it cancels once ready closes, and
// returns the observed error of that operation.
func cancelAfter(t *testing.T, name string, ready <-chan struct{}, observed <-chan error, call func(context.Context) error) (error, bool) {
	t.Helper()
	ctx, cancel := context.WithCancel(liveContext(t))
	defer cancel()
	go func() { _ = call(ctx) }()
	if !awaitSignal(t, name+": pass waiting for cancellation", ready) {
		return nil, false
	}
	cancel()
	return within(t, name+": observed outcome", func() error { return <-observed })
}

// expectCancelledNot pins R23's outcome: the pass that ran after cancellation
// is ErrCancelled, not that pass's own outcome.
func expectCancelledNot(t *testing.T, name string, err error, not string) {
	t.Helper()
	if !errors.Is(err, ErrCancelled) || (not != "" && strings.Contains(errorText(err), not)) {
		t.Errorf("FAIL %s: observed %v (chain %v); want ErrCancelled, not %q", name, err, errorChain(err), not)
	}
}

func errorText(err error) string {
	if err == nil {
		return "<nil>"
	}
	return strings.Join(errorChain(err), " | ")
}

// 0029 R23: a cancelled call stops at the first pass boundary after its
// cancellation, with ErrCancelled, instead of running the pass that follows.
// Each leg puts the cancellation just before one boundary; an Observation
// middleware records the outcome.
func TestServerPipelineStopsAfterCancel(t *testing.T) {
	// Before ownedToolResult: the handler returns, after cancellation, a
	// result ownedToolResult would reject.
	t.Run("before-owned-tool-result", func(t *testing.T) {
		t.Parallel()
		server := newTestServer(t)
		ready := make(chan struct{})
		if err := AddTool(server, &ToolRegistration{Name: "rejected"}, func(ctx context.Context, _ *ToolRequest, _ map[string]any) (*mcplib.CallToolResult, any, error) {
			close(ready)
			waitCancelled(t, ctx)
			return &mcplib.CallToolResult{Content: []mcplib.ContentBlock{{}}}, nil, nil
		}); err != nil {
			t.Fatal(err)
		}
		observed := observedErrors(t, server, "tools/call")
		pair := connectLive(t, server, nil)
		err, ok := cancelAfter(t, "before-owned-tool-result", ready, observed, func(ctx context.Context) error {
			_, err := pair.client.CallTool(ctx, "rejected", nil)
			return err
		})
		if ok {
			expectCancelledNot(t, "before-owned-tool-result", err, "tool result rejected")
		}
	})

	// Before the structured-content check: a user middleware waits, after the
	// handler returned, for the cancellation and then returns structured
	// content that violates the tool's output schema.
	t.Run("before-structured-content", func(t *testing.T) {
		t.Parallel()
		server := newTestServer(t)
		type counted struct {
			Count int `json:"count"`
		}
		if err := AddTool(server, &ToolRegistration{Name: "counted"}, func(context.Context, *ToolRequest, map[string]any) (*mcplib.CallToolResult, counted, error) {
			return nil, counted{Count: 1}, nil
		}); err != nil {
			t.Fatal(err)
		}
		ready := make(chan struct{})
		if err := server.UseMiddleware(func(next MethodHandler) MethodHandler {
			return func(ctx context.Context, method string, request Request) (any, error) {
				result, err := next(ctx, method, request)
				if call, ok := result.(*mcplib.CallToolResult); ok && err == nil {
					close(ready)
					waitCancelled(t, ctx)
					call.StructuredContent = mcplib.Present(jsontext.Value(`{"count":"two"}`))
				}
				return result, err
			}
		}); err != nil {
			t.Fatal(err)
		}
		observed := observedErrors(t, server, "tools/call")
		pair := connectLive(t, server, nil)
		err, ok := cancelAfter(t, "before-structured-content", ready, observed, func(ctx context.Context) error {
			_, err := pair.client.CallTool(ctx, "counted", nil)
			return err
		})
		if ok {
			expectCancelledNot(t, "before-structured-content", err, "/count")
		}
	})

	// Before the final result check: on prompts/get, which the structured
	// content boundary does not cover, a user middleware waits for the
	// cancellation after the handler returned and then returns its result.
	// A user middleware's result is converted and checked inside its own
	// link, so a result the final check would reject cannot reach it; the
	// boundary is pinned by the outcome it changes: ErrCancelled instead of
	// the result.
	t.Run("before-final-result-check", func(t *testing.T) {
		t.Parallel()
		server := newTestServer(t)
		if err := AddPrompt(server, &PromptRegistration{Name: "brief"}, func(context.Context, *PromptRequest) (*mcplib.GetPromptResult, error) {
			return &mcplib.GetPromptResult{Description: mcplib.Present("brief"), ResultType: "complete"}, nil
		}); err != nil {
			t.Fatal(err)
		}
		ready := make(chan struct{})
		if err := server.UseMiddleware(func(next MethodHandler) MethodHandler {
			return func(ctx context.Context, method string, request Request) (any, error) {
				result, err := next(ctx, method, request)
				if method == "prompts/get" && err == nil {
					close(ready)
					waitCancelled(t, ctx)
				}
				return result, err
			}
		}); err != nil {
			t.Fatal(err)
		}
		observed := observedErrors(t, server, "prompts/get")
		pair := connectLive(t, server, nil)
		err, ok := cancelAfter(t, "before-final-result-check", ready, observed, func(ctx context.Context) error {
			_, err := pair.client.GetPrompt(ctx, "brief", nil)
			return err
		})
		if ok {
			expectCancelledNot(t, "before-final-result-check", err, "")
		}
	})
}
