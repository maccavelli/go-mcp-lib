package mcp

// 0029 R55 (and R52's cancelled-call case): a call the client cancels with
// notifications/cancelled no longer holds ServerSession.Shutdown to its bound.
// On go-sdk v1.9.1 a 2026-07-28 stream session sends no reply to such a call
// (0032 U35), so without R55 its reply-ledger entry would never be marked; a
// legacy session still replies, and the late reply's mark is dropped.
//
// The handler's response path races go-sdk's Close (a reply written after
// Close began is refused with "connection is closing"), so both tests run in a
// synctest bubble and order the two with Wait: no wall clock decides anything.
// TestServerShutdownAfterCancelledCall lets the response path finish first;
// TestServerShutdownCancelledStillRunning starts the shutdown first.

import (
	"context"
	"errors"
	"net"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

func TestServerShutdownAfterCancelledCall(t *testing.T) {
	t.Run("2026-07-28", func(t *testing.T) { synctest.Test(t, func(t *testing.T) { testShutdownAfterCancelledCall(t, true) }) })
	t.Run("legacy", func(t *testing.T) { synctest.Test(t, func(t *testing.T) { testShutdownAfterCancelledCall(t, false) }) })
}

// 0029 R55 (OC1, owner ruling 2026-12-29: "Keep it, document and pin") and R62
// (OC1b: "Shutdown waits for close"): when the cancelled call's handler is
// still running as the shutdown closes go-sdk, Shutdown reports ErrTransport
// wrapping go-sdk's "connection is closing". The "wait-held" legs hold back
// the record of go-sdk Wait's error: Shutdown does not return until it is
// recorded, or, past its bound, reports the shutdown incomplete.
func TestServerShutdownCancelledStillRunning(t *testing.T) {
	for _, era := range []struct {
		name   string
		modern bool
	}{{"2026-07-28", true}, {"legacy", false}} {
		t.Run(era.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) { testShutdownCancelledStillRunning(t, era.modern) })
		})
		t.Run(era.name+"/wait-held", func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) { testShutdownWaitHeld(t, era.modern, false) })
		})
		t.Run(era.name+"/wait-held-past-bound", func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) { testShutdownWaitHeld(t, era.modern, true) })
		})
	}
}

func testShutdownCancelledStillRunning(t *testing.T, modern bool) {
	release := make(chan struct{})
	session := cancelHeldCall(t, modern, release)
	done := make(chan error, 1)
	go func() { done <- session.Shutdown(context.Background()) }()
	// Every goroutine is now blocked: Shutdown is inside go-sdk's Close,
	// waiting for the held handler.
	synctest.Wait()
	select {
	case err := <-done:
		t.Errorf("FAIL Shutdown returned %v while the cancelled call's handler was still running", err)
		close(release)
		return
	default:
	}
	close(release)
	expectConnectionClosing(t, <-done)
}

func testShutdownWaitHeld(t *testing.T, modern, pastBound bool) {
	release := make(chan struct{})
	session := cancelHeldCall(t, modern, release)
	held := make(chan struct{})
	unhold := sync.OnceFunc(func() { close(held) })
	hook := func(c *serverConnection) {
		if c == session.connection {
			<-held
		}
	}
	shutdownBeforeWaitRecorded.Store(&hook)
	t.Cleanup(func() { shutdownBeforeWaitRecorded.Store(nil) })
	defer unhold()
	done := make(chan error, 1)
	go func() { done <- session.Shutdown(context.Background()) }()
	synctest.Wait()
	close(release)
	// go-sdk's Close has now returned and its Wait's error is not recorded.
	synctest.Wait()
	select {
	case err := <-done:
		t.Errorf("FAIL Shutdown returned %v (chain %v) before go-sdk Wait's error was recorded", err, errorChain(err))
		return
	default:
	}
	if pastBound {
		// The bubble's clock reaches Shutdown's bound only once every
		// goroutine is blocked.
		if err := <-done; !errors.Is(err, ErrCancelled) || !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("FAIL Shutdown returned %v (chain %v) past its bound, want ErrCancelled wrapping context.DeadlineExceeded", err, errorChain(err))
		}
		return
	}
	unhold()
	expectConnectionClosing(t, <-done)
}

func expectConnectionClosing(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, ErrTransport) || errors.Is(err, ErrCancelled) || !strings.Contains(strings.Join(errorChain(err), "; "), "connection is closing") {
		t.Errorf("FAIL Shutdown returned %v (chain %v), want ErrTransport wrapping \"connection is closing\"", err, errorChain(err))
	}
}

func testShutdownAfterCancelledCall(t *testing.T, modern bool) {
	session := cancelHeldCall(t, modern, nil)
	// The handler returned; only the bubble proves its response path (a
	// dropped reply on 2026-07-28, an error reply on legacy) has finished.
	synctest.Wait()
	if err := session.Shutdown(context.Background()); err != nil {
		t.Errorf("FAIL Shutdown returned %v (chain %v) after a cancelled call, want nil (the cancelled call's entry must not be waited for)", err, errorChain(err))
	}
}

// cancelHeldCall serves one raw client over a pipe, calls a tool that waits
// for its context, cancels that call and returns once the handler has seen the
// cancellation. The handler then returns at once, or, with release, when
// release closes.
func cancelHeldCall(t *testing.T, modern bool, release <-chan struct{}) *ServerSession {
	started := make(chan struct{})
	ended := make(chan struct{})
	server := newTestServer(t)
	if err := AddTool(server, &ToolRegistration{Name: "hold"}, func(ctx context.Context, _ *ToolRequest, _ map[string]any) (*mcplib.CallToolResult, any, error) {
		close(started)
		<-ctx.Done()
		close(ended)
		if release != nil {
			<-release
		}
		return nil, nil, ctx.Err()
	}); err != nil {
		t.Fatal(err)
	}
	serverEnd, clientEnd := net.Pipe()
	handle, err := transport.IO(serverEnd, serverEnd, nil)
	if err != nil {
		t.Fatal(err)
	}
	session, err := server.Connect(context.Background(), handle)
	if err != nil {
		t.Fatal(err)
	}
	// Cleanups run last first: the client's end closes before the session.
	t.Cleanup(func() { _ = session.Close() })
	t.Cleanup(func() { _ = clientEnd.Close() })
	collector := collectFrames(clientEnd)
	write := func(frame string) {
		t.Helper()
		if _, err := clientEnd.Write([]byte(frame + "\n")); err != nil {
			t.Fatalf("FAIL write %s: %v", frame, err)
		}
	}
	meta := cancelModernMeta + ","
	if !modern {
		meta = ""
		write(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"raw","version":"1"}}}`)
		if !collector.await("1") {
			t.Fatal("FAIL no initialize reply")
		}
		write(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	}
	write(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{` + meta + `"name":"hold","arguments":{}}}`)
	<-started
	write(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":7,"reason":"test"}}`)
	// go-sdk cancels the handler's context only after it admitted the cancel,
	// which the guarded reader has already seen (R55).
	<-ended
	return session
}
