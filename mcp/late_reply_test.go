package mcp

// Tests of 0032-MADR-move-the-go-sdk-pin-to-1-9-1.md row U36 (go-sdk #1370): a reply that arrived is returned even
// when the caller's context ends before go-sdk would have checked it. A standard context cannot place its end
// between Await returning and go-sdk's check, so armedContext ends at the first Err call after it is armed: under
// go-sdk v1.9.1 nothing consults Err before the ready reply is returned. No timer or deadline decides the outcome.

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
)

// armedContext keeps the context.Context contract: Done always returns the same channel; before arming Err is nil
// and Done is open; the first Err call after arming closes Done and returns context.Canceled, and every later Err
// call returns it too. Its Done channel must be created inside the synctest bubble.
type armedContext struct {
	done  chan struct{}
	armed atomic.Bool
	once  sync.Once
}

func newArmedContext() *armedContext { return &armedContext{done: make(chan struct{})} }

func (c *armedContext) Deadline() (time.Time, bool) { return time.Time{}, false }
func (c *armedContext) Done() <-chan struct{}       { return c.done }
func (c *armedContext) Value(any) any               { return nil }
func (c *armedContext) arm()                        { c.armed.Store(true) }

func (c *armedContext) Err() error {
	if !c.armed.Load() {
		return nil
	}
	c.once.Do(func() { close(c.done) })
	return context.Canceled
}

func TestReplyBeatsEndedContext(t *testing.T) {
	synctest.Test(t, testReplyBeatsEndedContext)
}

func testReplyBeatsEndedContext(t *testing.T) {
	server := newTestServer(t)
	started := make(chan struct{})
	release := make(chan struct{})
	if err := AddTool(server, &ToolRegistration{Name: "late"}, func(context.Context, *ToolRequest, map[string]any) (*mcplib.CallToolResult, any, error) {
		close(started)
		<-release
		return TextResult("late reply"), nil, nil
	}); err != nil {
		t.Fatal(err)
	}
	session, shutdown := startPair(t, server)
	defer shutdown()
	ctx := newArmedContext()
	type outcome struct {
		result *mcplib.CallToolResult
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		result, err := session.CallTool(ctx, "late", nil)
		done <- outcome{result, err}
	}()
	<-started
	// The request is written and the caller is parked in go-sdk's Await, its only blocking point now.
	synctest.Wait()
	ctx.arm()
	close(release)
	got := <-done
	if got.err != nil {
		t.Fatalf("FAIL CallTool failed on a reply that was ready before its context ended: %v", got.err)
	}
	if text := lateReplyText(got.result); text != "late reply" {
		t.Errorf("FAIL CallTool returned %q, want %q", text, "late reply")
	}
	if !errors.Is(ctx.Err(), context.Canceled) {
		t.Errorf("FAIL the armed context's Err = %v, want context.Canceled", ctx.Err())
	}
	select {
	case <-ctx.Done():
	default:
		t.Error("FAIL the armed context's Done is open after Err")
	}
}

func lateReplyText(result *mcplib.CallToolResult) string {
	if result == nil || len(result.Content) != 1 {
		return ""
	}
	text, err := result.Content[0].AsTextContent()
	if err != nil {
		return ""
	}
	return text.Text
}
