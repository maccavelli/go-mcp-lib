package mcp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

func receive[T any](t *testing.T, values <-chan T, what string) T {
	t.Helper()
	select {
	case value := <-values:
		return value
	case <-time.After(hangGuard(t)):
		t.Fatalf("FAIL %s never arrived", what)
		var zero T
		return zero
	}
}

// TestProgressBothDirectionsLive covers request-independent progress from the
// client to the server and from the server to the client, with string and
// numeric tokens, and each side's parameter refusals.
func TestProgressBothDirectionsLive(t *testing.T) {
	toServer := make(chan *mcplib.ProgressNotificationParams, 4)
	server, err := NewServer(&ServerOptions{Implementation: &mcplib.Implementation{Name: "progress-server", Version: "1"},
		Progress: func(_ context.Context, params *mcplib.ProgressNotificationParams) { toServer <- params }})
	if err != nil {
		t.Fatal(err)
	}
	toClient := make(chan *mcplib.ProgressNotificationParams, 4)
	pair := connectLive(t, server, &ClientOptions{Progress: func(_ context.Context, params *mcplib.ProgressNotificationParams) { toClient <- params }})
	ctx := liveContext(t)

	sent := &mcplib.ProgressNotificationParams{ProgressToken: "upload", Progress: 0.5, Total: 1, Message: "half"}
	if err := pair.client.NotifyProgress(ctx, sent); err != nil {
		t.Fatalf("FAIL client progress: %v", err)
	}
	got := receive(t, toServer, "client progress")
	if got.ProgressToken != "upload" || got.Progress != 0.5 || got.Total != 1 || got.Message != "half" {
		t.Errorf("FAIL client progress delivered as %+v", got)
	}

	if err := pair.server.NotifyProgressWithParams(ctx, &mcplib.ProgressNotificationParams{ProgressToken: 7, Progress: 2, Total: 4}); err != nil {
		t.Fatalf("FAIL server numeric-token progress: %v", err)
	}
	got = receive(t, toClient, "server numeric-token progress")
	if fmt.Sprint(got.ProgressToken) != "7" || got.Progress != 2 || got.Total != 4 {
		t.Errorf("FAIL server numeric-token progress delivered as %+v", got)
	}
	if err := pair.server.NotifyProgress(ctx, "build", 0.25, "quarter"); err != nil {
		t.Fatalf("FAIL server string-token progress: %v", err)
	}
	got = receive(t, toClient, "server string-token progress")
	if got.ProgressToken != "build" || got.Progress != 0.25 || got.Message != "quarter" {
		t.Errorf("FAIL server string-token progress delivered as %+v", got)
	}

	invalid := []*mcplib.ProgressNotificationParams{nil, {Progress: 1}, {ProgressToken: true, Progress: 1}}
	for _, params := range invalid {
		if err := pair.client.NotifyProgress(ctx, params); !errors.Is(err, ErrProtocol) {
			t.Errorf("FAIL client progress %+v accepted: %v", params, err)
		}
		if err := pair.server.NotifyProgressWithParams(ctx, params); !errors.Is(err, ErrProtocol) {
			t.Errorf("FAIL server progress %+v accepted: %v", params, err)
		}
	}
	if err := (&ServerSession{}).NotifyProgressWithParams(ctx, sent); !errors.Is(err, ErrTransport) {
		t.Errorf("FAIL progress on an unavailable server session: %v", err)
	}
	select {
	case extra := <-toServer:
		t.Errorf("FAIL refused progress reached the server: %+v", extra)
	case extra := <-toClient:
		t.Errorf("FAIL refused progress reached the client: %+v", extra)
	case <-time.After(50 * time.Millisecond):
	}
}

// TestOptionsAreDetachedSnapshots pins that Options returns copies the caller
// cannot use to change a constructed client or server.
func TestOptionsAreDetachedSnapshots(t *testing.T) {
	versions := []string{"2026-07-28"}
	client, err := NewClient(&ClientOptions{Implementation: &mcplib.Implementation{Name: "snap-client", Version: "1"},
		ProtocolVersions: versions, DiscoverTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	versions[0] = "caller-mutated"
	first := client.Options()
	if first.Implementation.Name != "snap-client" || !slices.Equal(first.ProtocolVersions, []string{"2026-07-28"}) || first.DiscoverTimeout != time.Second {
		t.Fatalf("FAIL client options snapshot: %+v", first)
	}
	first.Implementation.Name = "mutated"
	first.ProtocolVersions[0] = "mutated"
	if again := client.Options(); again.Implementation.Name != "snap-client" || again.ProtocolVersions[0] != "2026-07-28" {
		t.Errorf("FAIL client options alias internal state: %+v", again)
	}

	server, err := NewServer(&ServerOptions{Implementation: &mcplib.Implementation{Name: "snap-server", Version: "1"},
		ProtocolVersions: []string{"2026-07-28"}, PageSize: 3, Instructions: "kept"})
	if err != nil {
		t.Fatal(err)
	}
	options := server.Options()
	if options.Implementation.Name != "snap-server" || options.PageSize != 3 || options.Instructions != "kept" || !slices.Equal(options.ProtocolVersions, []string{"2026-07-28"}) {
		t.Fatalf("FAIL server options snapshot: %+v", options)
	}
	options.Implementation.Name = "mutated"
	options.ProtocolVersions[0] = "mutated"
	if again := server.Options(); again.Implementation.Name != "snap-server" || again.ProtocolVersions[0] != "2026-07-28" {
		t.Errorf("FAIL server options alias internal state: %+v", again)
	}
}

// TestServerRunLifecycle covers Run until the caller cancels, Run until the
// peer closes, and Run's refusals.
func TestServerRunLifecycle(t *testing.T) {
	t.Run("caller-cancel", func(t *testing.T) {
		server := newTestServer(t)
		serverTransport, clientTransport := InMemoryTransport()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		ran := make(chan error, 1)
		go func() { ran <- server.Run(ctx, serverTransport) }()
		client, err := NewClient(&ClientOptions{Implementation: &mcplib.Implementation{Name: "run-client", Version: "1"}})
		if err != nil {
			t.Fatal(err)
		}
		session, err := client.Connect(liveContext(t), clientTransport)
		if err != nil {
			t.Fatalf("FAIL connect to Run: %v", err)
		}
		defer func() { _ = session.Close() }()
		if _, err := session.Discover(liveContext(t)); err != nil {
			t.Fatalf("FAIL request served by Run: %v", err)
		}
		cancel()
		if err := receive(t, ran, "Run return after cancel"); !errors.Is(err, ErrCancelled) {
			t.Errorf("FAIL Run after caller cancel: %v", err)
		}
		if err := session.Wait(liveContext(t)); errors.Is(err, ErrCancelled) {
			t.Errorf("FAIL client never observed Run's shutdown: %v", err)
		}
	})
	t.Run("peer-close", func(t *testing.T) {
		server := newTestServer(t)
		serverTransport, clientTransport := InMemoryTransport()
		ran := make(chan error, 1)
		go func() { ran <- server.Run(context.Background(), serverTransport) }()
		client, err := NewClient(&ClientOptions{Implementation: &mcplib.Implementation{Name: "run-client", Version: "1"}})
		if err != nil {
			t.Fatal(err)
		}
		session, err := client.Connect(liveContext(t), clientTransport)
		if err != nil {
			t.Fatalf("FAIL connect to Run: %v", err)
		}
		if err := session.Close(); err != nil {
			t.Fatalf("FAIL client close: %v", err)
		}
		if err := receive(t, ran, "Run return after peer close"); err != nil {
			t.Errorf("FAIL clean peer close reported as failure: %v", err)
		}
		if err := session.Wait(liveContext(t)); err != nil {
			t.Errorf("FAIL locally closed client reports failure: %v", err)
		}
	})
	t.Run("refusals", func(t *testing.T) {
		var absent *Server
		serverTransport, _ := InMemoryTransport()
		if err := absent.Run(context.Background(), serverTransport); !errors.Is(err, ErrTransport) {
			t.Errorf("FAIL nil server Run: %v", err)
		}
		cancelled, cancel := context.WithCancel(context.Background())
		cancel()
		if err := newTestServer(t).Run(cancelled, serverTransport); !errors.Is(err, ErrCancelled) {
			t.Errorf("FAIL Run with a cancelled context: %v", err)
		}
		if err := newTestServer(t).Run(context.Background(), Transport{}); !errors.Is(err, ErrTransport) {
			t.Errorf("FAIL Run on an invalid transport: %v", err)
		}
	})
}

// TestServerShutdownLive covers server-wide shutdown of live connections:
// every connection ends, peers observe it, and later connects are refused.
func TestServerShutdownLive(t *testing.T) {
	server := newTestServer(t)
	first := connectLive(t, server, nil)
	second := connectLive(t, server, nil)
	if err := server.Shutdown(liveContext(t)); err != nil {
		t.Fatalf("FAIL server shutdown: %v", err)
	}
	for name, pair := range map[string]livePair{"first": first, "second": second} {
		if err := pair.server.Wait(liveContext(t)); err != nil {
			t.Errorf("FAIL %s server connection after local shutdown: %v", name, err)
		}
		if err := pair.server.Err(); err != nil {
			t.Errorf("FAIL %s server connection retained a failure: %v", name, err)
		}
		if err := pair.client.Wait(liveContext(t)); errors.Is(err, ErrCancelled) {
			t.Errorf("FAIL %s client never observed the shutdown: %v", name, err)
		}
	}
	serverTransport, _ := InMemoryTransport()
	if _, err := server.Connect(liveContext(t), serverTransport); !errors.Is(err, ErrTransport) {
		t.Errorf("FAIL connect after shutdown: %v", err)
	}
	if err := server.Shutdown(liveContext(t)); err != nil {
		t.Errorf("FAIL repeated shutdown: %v", err)
	}
	var absent *Server
	if err := absent.Shutdown(context.Background()); err != nil {
		t.Errorf("FAIL nil server shutdown: %v", err)
	}
}

// TestSessionWaitBounds pins Wait's deadline handling and its refusal for a
// handle without a lifecycle.
func TestSessionWaitBounds(t *testing.T) {
	pair := connectLive(t, newTestServer(t), nil)
	short, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := pair.client.Wait(short); !errors.Is(err, ErrCancelled) {
		t.Errorf("FAIL client Wait past its deadline: %v", err)
	}
	if err := pair.server.Wait(short); !errors.Is(err, ErrCancelled) {
		t.Errorf("FAIL server Wait past its deadline: %v", err)
	}
	if err := pair.client.Err(); err != nil {
		t.Errorf("FAIL healthy client connection reports failure: %v", err)
	}
	if err := pair.server.Err(); err != nil {
		t.Errorf("FAIL healthy server connection reports failure: %v", err)
	}
	var client *ClientSession
	var server *ServerSession
	for name, err := range map[string]error{
		"nil client": client.Wait(context.Background()), "empty client": (&ClientSession{}).Wait(context.Background()),
		"nil server": server.Wait(context.Background()), "empty server": (&ServerSession{}).Wait(context.Background()),
	} {
		if !errors.Is(err, ErrTransport) {
			t.Errorf("FAIL %s Wait without a lifecycle: %v", name, err)
		}
	}
	if err := server.Err(); err != nil {
		t.Errorf("FAIL nil server session Err: %v", err)
	}
}

// TestToolHandlerErrorClassesLive pins the two failure channels: a protocol
// error from the handler becomes a JSON-RPC error, any other error an isError
// result the model can read.
func TestToolHandlerErrorClassesLive(t *testing.T) {
	server := newTestServer(t)
	failing := func(_ context.Context, _ *ToolRequest, in echoInput) (*mcplib.CallToolResult, echoOutput, error) {
		if in.Message == "protocol" {
			return nil, echoOutput{}, typed(ErrProtocol, "handler refused the request shape", nil)
		}
		return nil, echoOutput{}, errors.New("disk full")
	}
	if err := AddTool(server, &ToolRegistration{Name: "failing"}, failing); err != nil {
		t.Fatal(err)
	}
	pair := connectLive(t, server, nil)
	ctx := liveContext(t)
	if result, err := pair.client.CallTool(ctx, "failing", map[string]any{"message": "protocol"}); err == nil || !errors.Is(err, ErrToolCall) {
		t.Errorf("FAIL protocol-class handler error delivered as a result: %+v %v", result, err)
	}
	result, err := pair.client.CallTool(ctx, "failing", map[string]any{"message": "other"})
	if err != nil {
		t.Fatalf("FAIL ordinary handler error became a protocol error: %v", err)
	}
	if isError, _ := result.IsError.Get(); !isError || len(result.Content) != 1 {
		t.Fatalf("FAIL ordinary handler error result: %+v", result)
	}
	if text, err := result.Content[0].AsTextContent(); err != nil || text.Text != "mcp: tool call error: tool handler failed" {
		t.Errorf("FAIL handler error text leaks or is missing: %+v %v", text, err)
	}
}

// TestLegacyHTTPSessionIdentity connects to a peer that serves only a legacy
// revision. The client falls back to a legacy HTTP session whose identifier
// is the one the peer assigned, and probes it with the legacy ping.
func TestLegacyHTTPSessionIdentity(t *testing.T) {
	peer := sdk.NewServer(&sdk.Implementation{Name: "legacy-peer", Version: "1"}, &sdk.ServerOptions{SupportedProtocolVersions: []string{"2025-11-25"}})
	listener := httptest.NewServer(sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return peer }, nil))
	defer listener.Close()
	handle, err := transport.HTTPClient(listener.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	client, err := NewClient(&ClientOptions{Implementation: &mcplib.Implementation{Name: "legacy-client", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := liveContext(t)
	session, err := client.Connect(ctx, handle)
	if err != nil {
		t.Fatalf("FAIL connect to legacy peer: %v", err)
	}
	defer func() { _ = session.Close() }()
	var assigned []string
	for peerSession := range peer.Sessions() {
		assigned = append(assigned, peerSession.ID())
	}
	if len(assigned) != 1 || assigned[0] == "" || session.ID() != assigned[0] {
		t.Errorf("FAIL legacy session identity: client %q, peer %v", session.ID(), assigned)
	}
	if err := session.Probe(ctx); err != nil {
		t.Errorf("FAIL legacy probe: %v", err)
	}
	if _, err := session.Discover(ctx); err == nil {
		t.Error("FAIL legacy-only peer answered server/discover")
	}
}
