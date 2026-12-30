package transporthandle

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// replyServer is a go-sdk server behind transport.IO's guarded stream carrier
// with a raw peer, for the legs that need go-sdk's own reading of an ID
// (0029 R50, R52). Its tool "hold" signals each call it starts and returns
// when released; replies are collected as raw frames.
type replyServer struct {
	t       *testing.T
	failure *Failure
	peer    net.Conn
	started chan struct{}
	release chan struct{}
	replies chan json.RawMessage
}

const replyModernMeta = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{},"io.modelcontextprotocol/clientInfo":{"name":"raw","version":"1"}}`

func newReplyServer(t *testing.T) *replyServer {
	t.Helper()
	server := sdk.NewServer(&sdk.Implementation{Name: "reply-ledger", Version: "1"}, nil)
	rs := &replyServer{t: t, started: make(chan struct{}, 8), release: make(chan struct{}, 8), replies: make(chan json.RawMessage, 8)}
	server.AddTool(&sdk.Tool{Name: "hold", InputSchema: map[string]any{"type": "object"}},
		func(ctx context.Context, _ *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
			rs.started <- struct{}{}
			select {
			case <-rs.release:
			case <-ctx.Done():
			}
			return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "done"}}}, nil
		})
	serverEnd, peer := net.Pipe()
	handle, err := IO(serverEnd, serverEnd, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	rs.failure, rs.peer = State(handle), peer
	rs.failure.TrackReplies()
	EraOf(handle).ConfigureServer(nil)
	ctx, cancel := context.WithCancel(context.Background())
	session, err := server.Connect(WithFailure(ctx, rs.failure), Claim(handle), nil)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); _ = peer.Close(); _ = session.Close() })
	go func() {
		reader := bufio.NewReader(peer)
		for {
			line, err := reader.ReadBytes('\n')
			if err != nil {
				return
			}
			var frame struct {
				ID     json.RawMessage `json:"id"`
				Method string          `json:"method"`
			}
			if json.Unmarshal(line, &frame) == nil && frame.Method == "" {
				rs.replies <- frame.ID
			}
		}
	}()
	return rs
}

func (rs *replyServer) send(frame string) {
	rs.t.Helper()
	if _, err := rs.peer.Write([]byte(frame + "\n")); err != nil {
		rs.t.Fatalf("FAIL fixture: write %s: %v", frame, err)
	}
}

func (rs *replyServer) call(id string) {
	rs.t.Helper()
	rs.send(`{"jsonrpc":"2.0","id":` + id + `,"method":"tools/call","params":{` + replyModernMeta + `,"name":"hold","arguments":{}}}`)
}

func (rs *replyServer) await(what string, signal <-chan struct{}) bool {
	rs.t.Helper()
	timer := time.NewTimer(replyGuard(rs.t))
	defer timer.Stop()
	select {
	case <-signal:
		return true
	case <-timer.C:
		rs.t.Errorf("FAIL %s: not reached before the test deadline", what)
		return false
	}
}

func (rs *replyServer) awaitReply(what string) (json.RawMessage, bool) {
	rs.t.Helper()
	timer := time.NewTimer(replyGuard(rs.t))
	defer timer.Stop()
	select {
	case id := <-rs.replies:
		return id, true
	case <-timer.C:
		rs.t.Errorf("FAIL %s: no reply before the test deadline", what)
		return nil, false
	}
}

// awaitPending waits until the failure's own ledger holds want pending
// entries, woken by the ledger's change channel, under the hang guard.
func (rs *replyServer) awaitPending(what string, want int) bool {
	rs.t.Helper()
	rs.failure.ledger()
	rs.failure.mu.Lock()
	signal := rs.failure.replySignalLocked()
	rs.failure.mu.Unlock()
	timer := time.NewTimer(replyGuard(rs.t))
	defer timer.Stop()
	for {
		changed := signal.channel()
		if pending(rs.failure) == want {
			return true
		}
		select {
		case <-changed:
		case <-timer.C:
			rs.t.Errorf("FAIL %s: %d entries pending, want %d", what, pending(rs.failure), want)
			return false
		}
	}
}

// 0029 R50 end to end: through a go-sdk server over a guarded stream carrier,
// each ID form's call begins an entry and its reply, written with go-sdk's
// reading of the ID, ends it. A key that missed the reply would leave the
// entry pending.
func TestReplyKeyEndToEnd(t *testing.T) {
	rs := newReplyServer(t)
	for _, id := range []string{"1", "1.0", "1e0", "1.5", "-0", "9007199254740993", `"1"`, `"abc"`} {
		rs.call(id)
		if !rs.await("call "+id+" start", rs.started) {
			return
		}
		if count := pending(rs.failure); count != 1 {
			t.Errorf("FAIL end-to-end %s: %d entries pending while the call runs, want 1", id, count)
		}
		rs.release <- struct{}{}
		if _, ok := rs.awaitReply("call " + id); !ok {
			return
		}
		if !rs.awaitPending("end-to-end "+id+" after its reply", 0) {
			return
		}
	}
}

// 0029 R52: go-sdk answers a call whose ID it still holds with no reply, but
// the transport cannot tell it from a legitimate reuse, so it begins a second
// entry. The first call's reply ends one; the carrier's close ends the other.
func TestReplyDuplicateInFlight(t *testing.T) {
	rs := newReplyServer(t)
	rs.call("7")
	if !rs.await("first call start", rs.started) {
		return
	}
	rs.call("7")
	if !rs.awaitPending("duplicate in flight", 2) {
		return
	}
	rs.release <- struct{}{}
	if _, ok := rs.awaitReply("first call"); !ok {
		return
	}
	if !rs.awaitPending("after the first call's reply", 1) {
		return
	}
	rs.failure.Finish(nil)
	if !rs.awaitPending("after the carrier closed", 0) {
		return
	}
}
