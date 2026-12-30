package mcp

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/maccavelli/go-mcp-lib/codec"
	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
)

// livePair is one in-memory connection seen from both ends.
type livePair struct {
	client *ClientSession
	server *ServerSession
}

// connectLive connects server to a client built from options over the
// in-memory transport. Both ends are closed when the test ends.
func connectLive(t *testing.T, server *Server, options *ClientOptions) livePair {
	t.Helper()
	serverTransport, clientTransport := InMemoryTransport()
	type served struct {
		session *ServerSession
		err     error
	}
	ready := make(chan served, 1)
	go func() {
		session, err := server.Connect(context.Background(), serverTransport)
		ready <- served{session, err}
	}()
	configured := ClientOptions{}
	if options != nil {
		configured = *options
	}
	if configured.Implementation == nil {
		configured.Implementation = &mcplib.Implementation{Name: "live-client", Version: "1.0.0"}
	}
	client, err := NewClient(&configured)
	if err != nil {
		t.Fatalf("FAIL NewClient: %v", err)
	}
	session, err := client.Connect(liveContext(t), clientTransport)
	if err != nil {
		t.Fatalf("FAIL client connect: %v", err)
	}
	result := <-ready
	if result.err != nil {
		t.Fatalf("FAIL server connect: %v", result.err)
	}
	t.Cleanup(func() {
		_ = session.Close()
		_ = result.session.Close()
	})
	return livePair{client: session, server: result.session}
}

// decodeOwned builds a canonical protocol DTO from its wire form, so test
// fixtures read as the JSON a peer would send.
func decodeOwned[T any](t *testing.T, body string) *T {
	t.Helper()
	var value T
	if err := codec.Unmarshal([]byte(body), &value, codec.DefaultBounds()); err != nil {
		t.Fatalf("FAIL fixture %T rejected: %v", value, err)
	}
	return &value
}

// bubbled holds the tests that run in a synctest bubble, where t.Deadline
// panics and time is the bubble's own: their hang guard is bubbleGuard of it,
// longer than any bound a test injects, and no real time.
var bubbled sync.Map

const bubbleGuard = 10 * time.Minute

func inBubble(t *testing.T) {
	bubbled.Store(t, true)
	t.Cleanup(func() { bubbled.Delete(t) })
}

// hangGuard is how long a live wait may last before the test is declared hung.
// It is a guard only, never a speed assertion: it ends shortly before the test
// binary's own deadline, or after ten minutes when no deadline is set.
func hangGuard(t *testing.T) time.Duration {
	t.Helper()
	if _, ok := bubbled.Load(t); ok {
		return bubbleGuard
	}
	if deadline, ok := t.Deadline(); ok {
		if remaining := time.Until(deadline) - 10*time.Second; remaining > 0 {
			return remaining
		}
		return time.Until(deadline)
	}
	return 10 * time.Minute
}

// liveContext bounds one test's live operations by the hang guard.
func liveContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), hangGuard(t))
	t.Cleanup(cancel)
	return ctx
}
