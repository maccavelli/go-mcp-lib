package mcp

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"

	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
)

// Tests of 0032 U21's context guard: a listen that ends because its context
// was cancelled (ClientSession.Close, Unsubscribe) is not a failure, while a
// listen the server refuses while its context is live is, with the URIs it
// carried.

const listenGuardURI = "file:///guarded"

// listenGuardSession connects a subscribing client (no list-changed listen, so
// every listen is a Subscribe's) to a server that optionally refuses
// subscriptions/listen.
func listenGuardSession(t *testing.T, ctx context.Context, refuse bool) (*ClientSession, *listenFailures) {
	t.Helper()
	server, err := NewServer(&ServerOptions{Implementation: &mcplib.Implementation{Name: "guard-server", Version: "1"}, DeclareResources: true, ResourceSubscriptions: true})
	if err != nil {
		t.Fatal(err)
	}
	if refuse {
		refuseMethod(server, "subscriptions/listen", listenRefusedCode)
	}
	serverEnd, clientEnd := InMemoryTransport()
	served := make(chan *ServerSession, 1)
	go func() {
		peer, _ := server.Connect(ctx, serverEnd)
		served <- peer
	}()
	t.Cleanup(func() {
		if peer := <-served; peer != nil {
			_ = peer.Close()
		}
	})
	failures := newListenFailures()
	client, err := NewClient(&ClientOptions{
		Implementation: &mcplib.Implementation{Name: "guard-client", Version: "1"},
		ListenFailed:   failures.record,
	})
	if err != nil {
		t.Fatal(err)
	}
	session, err := client.Connect(ctx, clientEnd)
	if err != nil {
		t.Fatal(err)
	}
	return session, failures
}

func TestListenFailureNotReportedWhenCancelled(t *testing.T) {
	t.Run("close", func(t *testing.T) { synctest.Test(t, testListenCloseNotReported) })
	t.Run("unsubscribe", func(t *testing.T) { synctest.Test(t, testListenUnsubscribeNotReported) })
	t.Run("refused subscribe", func(t *testing.T) { synctest.Test(t, testListenRefusedSubscribeReported) })
}

// A live listen ended by Close reports nothing. The list-changed listen is the
// one Connect opens.
func testListenCloseNotReported(t *testing.T) {
	server, err := connectPeer()
	if err != nil {
		t.Fatal(err)
	}
	serverEnd, clientEnd := InMemoryTransport()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	served := make(chan *ServerSession, 1)
	go func() {
		peer, _ := server.Connect(ctx, serverEnd)
		served <- peer
	}()
	defer func() {
		if peer := <-served; peer != nil {
			_ = peer.Close()
		}
	}()
	failures := newListenFailures()
	session, err := listenClient(t, failures).Connect(ctx, clientEnd)
	if err != nil {
		t.Fatal(err)
	}
	synctest.Wait()
	if err := session.Close(); err != nil {
		t.Errorf("FAIL Close: %v", err)
	}
	synctest.Wait()
	if n := len(failures.snapshot()); n != 0 {
		t.Errorf("FAIL ListenFailed called %d times for a listen ended by Close, want 0", n)
	}
}

// A Subscribe's listen ended by Unsubscribe reports nothing.
func testListenUnsubscribeNotReported(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	session, failures := listenGuardSession(t, ctx, false)
	if err := session.Subscribe(ctx, listenGuardURI); err != nil {
		t.Fatalf("FAIL Subscribe: %v", err)
	}
	synctest.Wait()
	if err := session.Unsubscribe(ctx, listenGuardURI); err != nil {
		t.Fatalf("FAIL Unsubscribe: %v", err)
	}
	synctest.Wait()
	if n := len(failures.snapshot()); n != 0 {
		t.Errorf("FAIL ListenFailed called %d times for a listen ended by Unsubscribe, want 0", n)
	}
	if err := session.Close(); err != nil {
		t.Errorf("FAIL Close: %v", err)
	}
	synctest.Wait()
	if n := len(failures.snapshot()); n != 0 {
		t.Errorf("FAIL ListenFailed called %d times after Close, want 0", n)
	}
}

// A Subscribe's listen the server refuses while the session is live reports
// once, with the URI it carried.
func testListenRefusedSubscribeReported(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	session, failures := listenGuardSession(t, ctx, true)
	_ = session.Subscribe(ctx, listenGuardURI)
	synctest.Wait()
	got := failures.snapshot()
	if len(got) != 1 {
		t.Fatalf("FAIL ListenFailed called %d times for a refused Subscribe listen, want 1", len(got))
	}
	if !slices.Equal(got[0].Resources, []string{listenGuardURI}) {
		t.Errorf("FAIL ListenFailure.Resources = %v, want [%s]", got[0].Resources, listenGuardURI)
	}
	_ = session.Close()
	synctest.Wait()
	if n := len(failures.snapshot()); n != 1 {
		t.Errorf("FAIL ListenFailed called %d times after Close, want 1", n)
	}
}
