package mcp

// Tests of 0032-MADR-move-the-go-sdk-pin-to-1-9-1.md row U35: go-sdk v1.9.1 drops the response to a call the peer
// cancelled with notifications/cancelled on a 2026-07-28 stream session; a legacy session still replies. The
// synctest bubble decides "the handler's response path finished" from goroutine states, so no clock decides it.

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"sync"
	"testing"
	"testing/synctest"

	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

const cancelModernMeta = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{},"io.modelcontextprotocol/clientInfo":{"name":"raw","version":"1"}}`

// frameCollector reads every frame the server writes, so the server never blocks on the pipe.
type frameCollector struct {
	mu     sync.Mutex
	frames []rawFrame
	ids    chan string
}

func collectFrames(conn net.Conn) *frameCollector {
	collector := &frameCollector{ids: make(chan string, 64)}
	go func() {
		reader := bufio.NewReader(conn)
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				close(collector.ids)
				return
			}
			var frame rawFrame
			if json.Unmarshal([]byte(line), &frame) != nil {
				continue
			}
			collector.mu.Lock()
			collector.frames = append(collector.frames, frame)
			collector.mu.Unlock()
			collector.ids <- string(frame.ID)
		}
	}()
	return collector
}

// await returns once a frame with id arrived, or reports false when the stream ended first.
func (c *frameCollector) await(id string) bool {
	for got := range c.ids {
		if got == id {
			return true
		}
	}
	return false
}

func (c *frameCollector) has(id string) bool {
	_, ok := c.frame(id)
	return ok
}

func (c *frameCollector) frame(id string) (rawFrame, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, frame := range c.frames {
		if string(frame.ID) == id {
			return frame, true
		}
	}
	return rawFrame{}, false
}

func TestCancelledCallGetsNoReply(t *testing.T) {
	t.Run("2026-07-28", func(t *testing.T) { synctest.Test(t, func(t *testing.T) { testCancelledCall(t, true) }) })
	t.Run("legacy", func(t *testing.T) { synctest.Test(t, func(t *testing.T) { testCancelledCall(t, false) }) })
}

func testCancelledCall(t *testing.T, modern bool) {
	started := make(chan struct{})
	ended := make(chan struct{})
	release := make(chan struct{})
	server, err := NewServer(&ServerOptions{Implementation: &mcplib.Implementation{Name: "cancel", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := AddTool(server, &ToolRegistration{Name: "hold"}, func(ctx context.Context, _ *ToolRequest, _ map[string]any) (*mcplib.CallToolResult, any, error) {
		close(started)
		<-ctx.Done()
		close(ended)
		<-release
		return TextResult("late"), nil, nil
	}); err != nil {
		t.Fatal(err)
	}
	serverEnd, clientEnd := net.Pipe()
	handle, err := transport.IO(serverEnd, serverEnd, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	session, err := server.Connect(ctx, handle)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()
	defer func() { _ = clientEnd.Close() }()
	collector := collectFrames(clientEnd)
	write := func(frame string) {
		t.Helper()
		if _, err := clientEnd.Write([]byte(frame + "\n")); err != nil {
			t.Fatalf("write %s: %v", frame, err)
		}
	}
	meta := cancelModernMeta + ","
	if !modern {
		meta = ""
		write(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"raw","version":"1"}}}`)
		if !collector.await("1") {
			t.Fatal("no initialize reply")
		}
		write(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	}
	write(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{` + meta + `"name":"hold","arguments":{}}}`)
	<-started
	write(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":7,"reason":"test"}}`)
	// go-sdk records the drop before it cancels the handler (internal/jsonrpc2/conn.go), so the drop is armed here.
	<-ended
	close(release)
	// go-sdk runs calls asynchronously; only the bubble proves the handler's response path has finished.
	synctest.Wait()
	if modern {
		write(`{"jsonrpc":"2.0","id":8,"method":"server/discover","params":{` + cancelModernMeta + `}}`)
	} else {
		write(`{"jsonrpc":"2.0","id":8,"method":"ping"}`)
	}
	if !collector.await("8") {
		t.Fatal("FAIL the barrier request got no reply")
	}
	if barrier, _ := collector.frame("8"); len(barrier.Result) == 0 {
		t.Fatalf("FAIL the barrier request was not answered with a result: %s", barrier.Error)
	}
	switch got := collector.has("7"); {
	case modern && got:
		t.Error("FAIL a frame carries cancelled id 7")
	case !modern && !got:
		t.Error("FAIL the legacy session sent no reply for cancelled id 7")
	}
}
