package mcp

// Tests of 0036-MADR-add-stdio-streams-initialized-hook-and-notify-tools-changed.md rows NT0 to NT10:
// Server.NotifyToolsChanged. Live legs run in a synctest bubble: go-sdk's debounced send is awaited as an
// event, and a notification that never comes fails at the bubble's virtual guard. No clock decides any leg.

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/maccavelli/go-mcp-lib/codec"
	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
)

const toolsListChanged = "notifications/tools/list_changed"

// notifyServer registers no-op tools and records every name
// NotifyToolsChanged registers with go-sdk.
func notifyServer(t *testing.T, declare bool, names ...string) (*Server, *hookMarks) {
	t.Helper()
	server, err := NewServer(&ServerOptions{Implementation: &mcplib.Implementation{Name: "notify", Version: "1"}, DeclareTools: declare})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if err := AddTool(server, &ToolRegistration{Name: name, Description: "tool " + name}, func(context.Context, *ToolRequest, map[string]any) (*mcplib.CallToolResult, any, error) {
			return TextResult(name), nil, nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	reregistered := &hookMarks{}
	server.reregistered = reregistered.add
	return server, reregistered
}

// methodCount counts the frames with method the collector has read.
func (c *frameCollector) methodCount(method string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, frame := range c.frames {
		if frame.Method == method {
			n++
		}
	}
	return n
}

// awaitMethod waits until a frame with method has arrived, bounded by ctx.
func (w *hookWire) awaitMethod(ctx context.Context, t *testing.T, method string) bool {
	t.Helper()
	for w.frames.methodCount(method) == 0 {
		select {
		case _, ok := <-w.frames.ids:
			if !ok {
				return w.frames.methodCount(method) != 0
			}
		case <-ctx.Done():
			return false
		}
	}
	return true
}

// legacyReady opens a legacy stream session and finishes its handshake.
func legacyReady(ctx context.Context, t *testing.T, server *Server) *hookWire {
	t.Helper()
	wire := newHookWire(t, server)
	wire.handshake(ctx, t)
	wire.send(t, hookInitialized, hookPing(2))
	wire.await(ctx, t, "2")
	return wire
}

func notifyNoPanic(t *testing.T, row string, server *Server) {
	t.Helper()
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Errorf("FAIL %s NotifyToolsChanged panicked: %v", row, recovered)
		}
	}()
	server.NotifyToolsChanged()
}

// NT1, NT3, NT10: each legacy session gets one notifications/tools/list_changed,
// with or without DeclareTools; a nil server is a no-op.
func TestNotifyToolsChangedLegacy(t *testing.T) {
	for _, declare := range []bool{true, false} {
		t.Run(fmt.Sprintf("declare=%v", declare), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx := bubbleContext(t)
				server, _ := notifyServer(t, declare, "alpha")
				first, second := legacyReady(ctx, t, server), legacyReady(ctx, t, server)
				server.NotifyToolsChanged()
				for index, wire := range []*hookWire{first, second} {
					if !wire.awaitMethod(ctx, t, toolsListChanged) {
						t.Errorf("FAIL NT3 legacy session %d (DeclareTools %v) got no %s", index+1, declare, toolsListChanged)
					}
				}
			})
		})
	}
	t.Run("nil-server", func(t *testing.T) {
		var server *Server
		notifyNoPanic(t, "NT1", server)
	})
}

// NT4: a 2026-07-28 client listening for tool changes is told.
func TestNotifyToolsChangedModern(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := bubbleContext(t)
		server, _ := notifyServer(t, false, "alpha")
		changed := make(chan struct{}, 8)
		acknowledged := make(chan struct{}, 1)
		connectLive(t, server, &ClientOptions{
			ToolsChanged: func(context.Context) { changed <- struct{}{} },
			SubscriptionsAcknowledged: func(context.Context, *RequestContext[mcplib.SubscriptionsAcknowledgedNotificationParams]) {
				acknowledged <- struct{}{}
			},
		})
		select {
		case <-acknowledged:
		case <-ctx.Done():
			t.Fatal("FAIL NT4 subscriptions/listen was not acknowledged")
		}
		server.NotifyToolsChanged()
		select {
		case <-changed:
		case <-ctx.Done():
			t.Error("FAIL NT4 the modern client's listen got no tools list_changed")
		}
	})
}

// NT0, NT2: the call re-registers one of the registry's own tools unchanged;
// tools/list content and order do not change, and no name outside the
// registry ever reaches go-sdk.
func TestNotifyToolsChangedListUnchanged(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		inBubble(t)
		server, reregistered := notifyServer(t, true, "beta", "alpha", "gamma")
		client := connectLive(t, server, nil).client
		listed := func() string {
			t.Helper()
			tools, err := client.ListTools(liveContext(t))
			if err != nil {
				t.Fatalf("FAIL list tools: %v", err)
			}
			body, err := codec.Marshal(tools.Tools, codec.DefaultBounds())
			if err != nil {
				t.Fatal(err)
			}
			// Members re-encoded in sorted order: an object's member order in
			// tools/list varies between calls with or without this record.
			var decoded any
			if err := json.Unmarshal(body, &decoded); err != nil {
				t.Fatal(err)
			}
			canonical, err := json.Marshal(decoded)
			if err != nil {
				t.Fatal(err)
			}
			return string(canonical)
		}
		before := listed()
		server.NotifyToolsChanged()
		server.NotifyToolsChanged()
		if after := listed(); after != before {
			t.Errorf("FAIL NT2 tools/list changed:\nbefore %s\n after %s", before, after)
		}
		names := reregistered.snapshot()
		if len(names) == 0 {
			t.Error("FAIL NT2 NotifyToolsChanged registered nothing with go-sdk")
		}
		for _, name := range names {
			if !slices.Contains([]string{"alpha", "beta", "gamma"}, name) {
				t.Errorf("FAIL NT0 NotifyToolsChanged registered %q with go-sdk, a name outside the registry", name)
			}
		}
	})
}

// NT6: with no session, before and after Server.Shutdown, the call is a
// no-op with no panic.
func TestNotifyToolsChangedNoSessions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := bubbleContext(t)
		server, _ := notifyServer(t, true, "alpha")
		notifyNoPanic(t, "NT6 (no session)", server)
		legacyReady(ctx, t, server)
		if err := server.Shutdown(ctx); err != nil {
			t.Errorf("FAIL NT6 shutdown: %v", err)
		}
		notifyNoPanic(t, "NT6 (after Shutdown)", server)
	})
}

// NT7 (owner, 2026-12-30: "No-op, return nil"): with no tool registered the
// call registers nothing with go-sdk and returns.
func TestNotifyToolsChangedEmptyRegistry(t *testing.T) {
	server, reregistered := notifyServer(t, true)
	notifyNoPanic(t, "NT7", server)
	if names := reregistered.snapshot(); len(names) != 0 {
		t.Errorf("FAIL NT7 NotifyToolsChanged registered %v with an empty registry", names)
	}
}

// NT8: a session that has closed does not stop the others' notification.
func TestNotifyToolsChangedClosedSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := bubbleContext(t)
		server, _ := notifyServer(t, true, "alpha")
		closed, open := legacyReady(ctx, t, server), legacyReady(ctx, t, server)
		if err := closed.client.Close(); err != nil {
			t.Fatal(err)
		}
		_ = closed.session.Wait(ctx)
		server.NotifyToolsChanged()
		if !open.awaitMethod(ctx, t, toolsListChanged) {
			t.Error("FAIL NT8 the open session got no tools list_changed after another session closed")
		}
	})
}

// NT9: concurrent AddTool, RemoveTools and NotifyToolsChanged are serialised
// by the registry lock: no race report, and the registry and go-sdk's set
// stay equal.
func TestNotifyToolsChangedConcurrent(t *testing.T) {
	server, _ := notifyServer(t, true, "base")
	client := connectLive(t, server, nil).client
	var workers sync.WaitGroup
	for worker := range 4 {
		workers.Go(func() {
			for round := range 8 {
				name := fmt.Sprintf("w%d-r%d", worker, round)
				if err := AddTool(server, &ToolRegistration{Name: name}, func(context.Context, *ToolRequest, map[string]any) (*mcplib.CallToolResult, any, error) {
					return TextResult(name), nil, nil
				}); err != nil {
					t.Errorf("FAIL NT9 add %s: %v", name, err)
				}
				server.NotifyToolsChanged()
				if round%2 == 1 {
					server.RemoveTools(name)
				}
				server.NotifyToolsChanged()
			}
		})
	}
	workers.Wait()
	server.mu.Lock()
	var registry []string
	for _, entry := range server.registered {
		if entry.kind == "tool" {
			registry = append(registry, entry.name)
		}
	}
	server.mu.Unlock()
	tools, err := client.ListTools(liveContext(t))
	if err != nil {
		t.Fatalf("FAIL NT9 list tools: %v", err)
	}
	var listed []string
	for _, tool := range tools.Tools {
		listed = append(listed, tool.Name)
	}
	sort.Strings(registry)
	sort.Strings(listed)
	if !slices.Equal(registry, listed) || len(listed) != 17 {
		t.Errorf("FAIL NT9 registry %v and go-sdk's set %v differ (want 17 tools)", registry, listed)
	}
}
