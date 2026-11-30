package mcp

import (
	"context"
	"errors"
	"testing"
	"time"

	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
)

// TestClientConstructionAndConnectRefusals pins each construction and connect
// refusal's kind, before any wire traffic.
func TestClientConstructionAndConnectRefusals(t *testing.T) {
	implementation := &mcplib.Implementation{Name: "guard-client", Version: "1"}
	for name, options := range map[string]*ClientOptions{
		"nil":                nil,
		"no-implementation":  {},
		"unnamed":            {Implementation: &mcplib.Implementation{Version: "1"}},
		"unversioned":        {Implementation: &mcplib.Implementation{Name: "x"}},
		"legacy-only":        {Implementation: implementation, ProtocolVersions: []string{"2025-11-25"}},
		"negative-discovery": {Implementation: implementation, DiscoverTimeout: -time.Second},
	} {
		if client, err := NewClient(options); client != nil || !errors.Is(err, ErrRegistration) {
			t.Errorf("FAIL %s client options accepted: %v", name, err)
		}
	}

	client, err := NewClient(&ClientOptions{Implementation: implementation})
	if err != nil {
		t.Fatal(err)
	}
	var absent *Client
	serverTransport, clientTransport := InMemoryTransport()
	if _, err := absent.Connect(context.Background(), clientTransport); !errors.Is(err, ErrTransport) {
		t.Errorf("FAIL nil client connect: %v", err)
	}
	if _, err := client.ConnectWithOptions(context.Background(), clientTransport, &ConnectOptions{DiscoverTimeout: -time.Second}); !errors.Is(err, ErrRegistration) {
		t.Errorf("FAIL negative per-connect discovery timeout: %v", err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := client.Connect(cancelled, clientTransport); !errors.Is(err, ErrCancelled) {
		t.Errorf("FAIL connect with a cancelled context: %v", err)
	}
	if _, err := client.Connect(context.Background(), Transport{}); !errors.Is(err, ErrTransport) {
		t.Errorf("FAIL connect on the zero transport: %v", err)
	}
	// The refusals above never claimed the transport, so it still connects
	// exactly once.
	go func() { _, _ = newTestServer(t).Connect(context.Background(), serverTransport) }()
	session, err := client.ConnectWithOptions(liveContext(t), clientTransport, &ConnectOptions{DiscoverTimeout: hangGuard(t)})
	if err != nil {
		t.Fatalf("FAIL connect with per-connect options: %v", err)
	}
	defer func() { _ = session.Close() }()
	if _, err := client.Connect(liveContext(t), clientTransport); !errors.Is(err, ErrTransport) {
		t.Errorf("FAIL second connect on a claimed transport: %v", err)
	}
}

// TestServerConnectRefusals pins server-side connect refusals.
func TestServerConnectRefusals(t *testing.T) {
	var absent *Server
	serverTransport, _ := InMemoryTransport()
	if _, err := absent.Connect(context.Background(), serverTransport); !errors.Is(err, ErrTransport) {
		t.Errorf("FAIL nil server connect: %v", err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := newTestServer(t).Connect(cancelled, serverTransport); !errors.Is(err, ErrCancelled) {
		t.Errorf("FAIL server connect with a cancelled context: %v", err)
	}
	if _, err := newTestServer(t).Connect(context.Background(), Transport{}); !errors.Is(err, ErrTransport) {
		t.Errorf("FAIL server connect on the zero transport: %v", err)
	}
	for name, options := range map[string]*ServerOptions{
		"unnamed":            {Implementation: &mcplib.Implementation{Version: "1"}},
		"negative-keepalive": {Implementation: &mcplib.Implementation{Name: "x", Version: "1"}, KeepAlive: -time.Second},
		"legacy-only":        {Implementation: &mcplib.Implementation{Name: "x", Version: "1"}, ProtocolVersions: []string{"2025-11-25"}},
	} {
		if server, err := NewServer(options); server != nil || !errors.Is(err, ErrRegistration) {
			t.Errorf("FAIL %s server options accepted: %v", name, err)
		}
	}
}

// TestSubscriptionCapabilityLive pins the client's subscription preconditions
// against a live server, and Unsubscribe after a successful Subscribe.
func TestSubscriptionCapabilityLive(t *testing.T) {
	handler := func(context.Context, *ResourceRequest) (*mcplib.ReadResourceResult, error) {
		return nil, errors.New("not read in this test")
	}
	plain := newTestServer(t)
	if err := AddResource(plain, &ResourceRegistration{Name: "data", URI: "file:///data"}, handler); err != nil {
		t.Fatal(err)
	}
	pair := connectLive(t, plain, nil)
	ctx := liveContext(t)
	if err := pair.client.Subscribe(ctx, "file:///data"); !errors.Is(err, ErrProtocol) {
		t.Errorf("FAIL subscribe without the capability: %v", err)
	}
	if err := pair.client.Subscribe(ctx, "relative/path"); !errors.Is(err, ErrProtocol) {
		t.Errorf("FAIL subscribe to a relative URI: %v", err)
	}

	subscribing, err := NewServer(&ServerOptions{Implementation: &mcplib.Implementation{Name: "sub", Version: "1"}, ResourceSubscriptions: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := AddResource(subscribing, &ResourceRegistration{Name: "data", URI: "file:///data"}, handler); err != nil {
		t.Fatal(err)
	}
	updates := make(chan string, 2)
	live := connectLive(t, subscribing, &ClientOptions{ResourceUpdated: func(_ context.Context, params *mcplib.ResourceUpdatedNotificationParams) {
		updates <- params.URI
	}})
	if err := live.client.Subscribe(ctx, "file:///data"); err != nil {
		t.Fatalf("FAIL subscribe: %v", err)
	}
	if err := live.client.Unsubscribe(ctx, "file:///data"); err != nil {
		t.Fatalf("FAIL unsubscribe: %v", err)
	}
	if err := live.client.Unsubscribe(ctx, ""); err == nil {
		t.Error("FAIL unsubscribe from an empty URI accepted")
	}
	for name, params := range map[string]*mcplib.ResourceUpdatedNotificationParams{"nil": nil, "relative": {URI: "relative"}} {
		if err := subscribing.ResourceUpdated(ctx, params); !errors.Is(err, ErrProtocol) {
			t.Errorf("FAIL %s resource update accepted: %v", name, err)
		}
	}
	var absent *Server
	if err := absent.ResourceUpdated(ctx, &mcplib.ResourceUpdatedNotificationParams{URI: "file:///data"}); !errors.Is(err, ErrProtocol) {
		t.Errorf("FAIL resource update on a nil server: %v", err)
	}
}

// TestElicitOnModernSessionRefused pins that the modern revision's ban on
// server-initiated requests surfaces as a typed error, not a hang; modern
// servers ask for input with RequireInput instead.
func TestElicitOnModernSessionRefused(t *testing.T) {
	pair := connectLive(t, newTestServer(t), &ClientOptions{Elicitation: func(context.Context, *mcplib.InputRequest) (*mcplib.InputResponse, error) {
		t.Error("FAIL modern elicitation reached the client callback")
		return nil, errors.New("unexpected")
	}})
	schema := map[string]any{"type": "object", "properties": map[string]any{"name": map[string]any{"type": "string"}}}
	if result, err := pair.server.Elicit(liveContext(t), "Name?", schema); result != nil || !errors.Is(err, ErrToolCall) {
		t.Errorf("FAIL server-initiated elicitation on a modern session: %+v %v", result, err)
	}
}

// TestProbeAfterEndKeepsCleanOutcome pins that probing a session that already
// ended cleanly, by a local Close or by the peer, is refused without writing
// and without turning the clean outcome into a retained transport failure
// (FA32: a local close is not an interruption).
func TestProbeAfterEndKeepsCleanOutcome(t *testing.T) {
	for _, end := range []string{"local-close", "peer-close"} {
		t.Run(end, func(t *testing.T) {
			pair := connectLive(t, newTestServer(t), nil)
			ctx := liveContext(t)
			if end == "local-close" {
				if err := pair.client.Close(); err != nil {
					t.Fatalf("FAIL close: %v", err)
				}
			} else if err := pair.server.Close(); err != nil {
				t.Fatalf("FAIL server close: %v", err)
			}
			if err := pair.client.Wait(ctx); err != nil {
				t.Fatalf("FAIL clean end reported as failure: %v", err)
			}
			if err := pair.client.Probe(ctx); !errors.Is(err, ErrTransport) {
				t.Errorf("FAIL probe after %s: %v", end, err)
			}
			if err := pair.client.Err(); err != nil {
				t.Errorf("FAIL probe after %s retained a failure: %v", end, err)
			}
			if err := pair.client.Wait(ctx); err != nil {
				t.Errorf("FAIL probe after %s changed the outcome: %v", end, err)
			}
		})
	}
}

// TestClosedClientSessionOperations pins that every operation on a closed or
// absent session fails instead of reaching the wire.
func TestClosedClientSessionOperations(t *testing.T) {
	var absent *ClientSession
	if err := absent.Close(); err != nil {
		t.Errorf("FAIL closing a nil session: %v", err)
	}
	if err := absent.Probe(context.Background()); err == nil {
		t.Error("FAIL probe on a nil session accepted")
	}
	if _, err := absent.CallTool(context.Background(), "x", nil); err == nil {
		t.Error("FAIL call on a nil session accepted")
	}
	pair := connectLive(t, newTestServer(t), nil)
	if err := pair.client.Close(); err != nil {
		t.Fatalf("FAIL close: %v", err)
	}
	if err := pair.client.Close(); err != nil {
		t.Errorf("FAIL second close: %v", err)
	}
	ctx := liveContext(t)
	if err := pair.client.Probe(ctx); !errors.Is(err, ErrTransport) {
		t.Errorf("FAIL probe after close: %v", err)
	}
	if _, err := pair.client.ListPrompts(ctx); err == nil {
		t.Error("FAIL list prompts after close accepted")
	}
	if _, err := pair.client.Discover(ctx); err == nil {
		t.Error("FAIL discover after close accepted")
	}
	if err := pair.client.NotifyProgress(ctx, &mcplib.ProgressNotificationParams{ProgressToken: "t", Progress: 1}); !errors.Is(err, ErrTransport) {
		t.Errorf("FAIL progress after close: %v", err)
	}
	if err := pair.client.Wait(ctx); err != nil {
		t.Errorf("FAIL wait after a local close reports failure: %v", err)
	}
}
