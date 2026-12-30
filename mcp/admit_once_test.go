package mcp

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// whenAdmitted runs told at each admission of session until the test ends.
func whenAdmitted(t *testing.T, session *ClientSession, told func()) {
	t.Helper()
	hook := func(s *ClientSession) {
		if s == session {
			told()
		}
	}
	// A compare-and-swap, so two tests never share the one hook.
	if !clientAdmitted.CompareAndSwap(nil, &hook) {
		t.Fatal("FAIL the admission hook is already set")
	}
	t.Cleanup(func() { clientAdmitted.CompareAndSwap(&hook, nil) })
}

// 0029 R64: an operation is admitted once. An expiry that lands just after its
// admission does not refuse it: it is sent and ends with its own outcome.
func TestAdmittedOperationOutlivesALaterExpiry(t *testing.T) {
	for _, test := range []struct {
		name, method string
		call         func(context.Context, *ClientSession) error
	}{
		{"CallTool", "tools/call", func(ctx context.Context, s *ClientSession) error {
			_, err := s.CallTool(ctx, "quick", nil)
			return err
		}},
		{"ReadResource", "resources/read", func(ctx context.Context, s *ClientSession) error {
			_, err := s.ReadResource(ctx, "file:///x")
			return err
		}},
		{"GetPrompt", "prompts/get", func(ctx context.Context, s *ClientSession) error {
			_, err := s.GetPrompt(ctx, "x", nil)
			return err
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var mu sync.Mutex
			var sent []string
			f := startHeld(t, 0, []string{"2025-11-25"}, heldOptions{configure: func(client *Client) {
				client.sdk.AddSendingMiddleware(func(next sdk.MethodHandler) sdk.MethodHandler {
					return func(ctx context.Context, method string, request sdk.Request) (sdk.Result, error) {
						if method == test.method {
							mu.Lock()
							sent = append(sent, method)
							mu.Unlock()
						}
						return next(ctx, method, request)
					}
				})
			}})
			var once sync.Once
			whenAdmitted(t, f.session, func() {
				once.Do(func() {
					close(f.front.endGet)
					awaitSignal(t, "the client to see the reopen's 404", f.session.failure.Expiring())
				})
			})
			err, ok := within(t, test.name, func() error { return test.call(liveContext(t), f.session) })
			if !ok {
				return
			}
			if f.session.failure.Expired() == nil {
				t.Fatal("FAIL fixture: the session did not expire")
			}
			mu.Lock()
			defer mu.Unlock()
			if !slices.Equal(sent, []string{test.method}) {
				t.Errorf("FAIL %s: sent %q; want the admitted operation sent once, not refused after its admission: %v", test.name, sent, errorChain(err))
			}
			if !errors.Is(err, sdk.ErrSessionMissing) {
				t.Errorf("FAIL %s: %v; want its own outcome, the missing session", test.name, errorChain(err))
			}
		})
	}
}

// 0029 R64: every client operation that may send to the peer admits exactly
// once. The operations' own outcomes are not this test's subject.
func TestEveryClientOperationAdmitsOnce(t *testing.T) {
	f := startHeld(t, 0, []string{"2025-11-25"})
	var admitted atomic.Int32
	whenAdmitted(t, f.session, func() { admitted.Add(1) })
	for _, operation := range []struct {
		name string
		call func(context.Context)
	}{
		{"CallTool", func(ctx context.Context) { _, _ = f.session.CallTool(ctx, "quick", nil) }},
		{"CallToolWithParams", func(ctx context.Context) {
			_, _ = f.session.CallToolWithParams(ctx, &mcplib.CallToolRequestParams{Name: "quick"})
		}},
		{"Complete", func(ctx context.Context) { _, _ = f.session.Complete(ctx, nil) }},
		{"Discover", func(ctx context.Context) { _, _ = f.session.Discover(ctx) }},
		{"GetPrompt", func(ctx context.Context) { _, _ = f.session.GetPrompt(ctx, "x", nil) }},
		{"GetPromptWithParams", func(ctx context.Context) {
			_, _ = f.session.GetPromptWithParams(ctx, &mcplib.GetPromptRequestParams{Name: "x"})
		}},
		{"ListPrompts", func(ctx context.Context) { _, _ = f.session.ListPrompts(ctx) }},
		{"ListResourceTemplates", func(ctx context.Context) { _, _ = f.session.ListResourceTemplates(ctx) }},
		{"ListResources", func(ctx context.Context) { _, _ = f.session.ListResources(ctx) }},
		{"ListTools", func(ctx context.Context) { _, _ = f.session.ListTools(ctx) }},
		{"NotifyProgress", func(ctx context.Context) {
			_ = f.session.NotifyProgress(ctx, &mcplib.ProgressNotificationParams{ProgressToken: "p", Progress: 1})
		}},
		{"Probe", func(ctx context.Context) { _ = f.session.Probe(ctx) }},
		{"ReadResource", func(ctx context.Context) { _, _ = f.session.ReadResource(ctx, "file:///x") }},
		{"ReadResourceWithParams", func(ctx context.Context) {
			_, _ = f.session.ReadResourceWithParams(ctx, &mcplib.ReadResourceRequestParams{URI: "file:///x"})
		}},
		{"Subscribe", func(ctx context.Context) { _ = f.session.Subscribe(ctx, "file:///x") }},
		{"Unsubscribe", func(ctx context.Context) { _ = f.session.Unsubscribe(ctx, "file:///x") }},
	} {
		admitted.Store(0)
		if _, ok := within(t, operation.name, func() bool { operation.call(liveContext(t)); return true }); !ok {
			return
		}
		if n := admitted.Load(); n != 1 {
			t.Errorf("FAIL %s: admitted %d times; want once", operation.name, n)
		}
	}
}
