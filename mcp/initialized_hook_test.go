package mcp

// Tests of 0036-MADR-add-stdio-streams-initialized-hook-and-notify-tools-changed.md rows IH1 to IH9:
// ServerOptions.Initialized. Stream legs run in a synctest bubble, so "not dispatched yet" is decided from
// goroutine states and a missing event fails at the bubble's virtual guard; HTTP legs wait on replies
// bounded by liveContext. No clock decides any leg.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

const (
	hookInitialize  = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"hook","version":"1"}}}`
	hookInitialized = `{"jsonrpc":"2.0","method":"notifications/initialized"}`
)

func hookPing(id int) string { return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"ping"}`, id) }

func hookCall(id int) string {
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"probe"}}`, id)
}

func hookModernCall(id int) string {
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"probe",%s}}`, id, cancelModernMeta)
}

// hookMarks records the order of hook and handler events.
type hookMarks struct {
	mu       sync.Mutex
	marks    []string
	sessions []*ServerSession
}

func (m *hookMarks) add(mark string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.marks = append(m.marks, mark)
}

func (m *hookMarks) session(session *ServerSession) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions = append(m.sessions, session)
}

func (m *hookMarks) snapshot() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.marks)
}

func (m *hookMarks) count(mark string) int {
	n := 0
	for _, got := range m.snapshot() {
		if got == mark {
			n++
		}
	}
	return n
}

// hookServer serves a "probe" tool that records its runs.
func hookServer(t *testing.T, marks *hookMarks, hook func(context.Context, *ServerSession), diagnostics func(context.Context, Diagnostic)) *Server {
	t.Helper()
	server, err := NewServer(&ServerOptions{Implementation: &mcplib.Implementation{Name: "hook", Version: "1"}, Initialized: hook, Diagnostics: diagnostics})
	if err != nil {
		t.Fatal(err)
	}
	if err := AddTool(server, &ToolRegistration{Name: "probe"}, func(context.Context, *ToolRequest, map[string]any) (*mcplib.CallToolResult, any, error) {
		marks.add("tool")
		return TextResult("probed"), nil, nil
	}); err != nil {
		t.Fatal(err)
	}
	return server
}

type hookWire struct {
	client  net.Conn
	frames  *frameCollector
	session *ServerSession
}

func newHookWire(t *testing.T, server *Server) *hookWire {
	t.Helper()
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
	return &hookWire{client: clientEnd, frames: collectFrames(clientEnd), session: session}
}

func (w *hookWire) send(t *testing.T, frames ...string) {
	t.Helper()
	if _, err := w.client.Write([]byte(strings.Join(frames, "\n") + "\n")); err != nil {
		t.Fatalf("FAIL write: %v", err)
	}
}

// await waits for the frame with id, bounded by ctx.
func (w *hookWire) await(ctx context.Context, t *testing.T, id string) rawFrame {
	t.Helper()
	frame, err := w.tryAwait(ctx, id)
	if err != nil {
		t.Fatalf("FAIL %v", err)
	}
	return frame
}

// tryAwait is await that reports a missing frame to the caller.
func (w *hookWire) tryAwait(ctx context.Context, id string) (rawFrame, error) {
	for {
		select {
		case got, ok := <-w.frames.ids:
			if !ok {
				return rawFrame{}, fmt.Errorf("the connection ended before frame %s", id)
			}
			if got == id {
				frame, _ := w.frames.frame(id)
				return frame, nil
			}
		case <-ctx.Done():
			return rawFrame{}, fmt.Errorf("no frame %s before the hang guard", id)
		}
	}
}

// handshake runs a legacy initialize and returns once it is answered.
func (w *hookWire) handshake(ctx context.Context, t *testing.T) {
	t.Helper()
	w.send(t, hookInitialize)
	if frame := w.await(ctx, t, "1"); frame.Result == nil {
		t.Fatalf("FAIL initialize: %s", frame.Error)
	}
}

func bubbleContext(t *testing.T) context.Context {
	inBubble(t)
	return liveContext(t)
}

// legacyHTTPSession opens a legacy HTTP session, sends initialized, and
// returns once a ping sent after it is answered: the notification is handled
// synchronously, so the hook has returned by then.
func legacyHTTPSession(t *testing.T, endpoint string) {
	t.Helper()
	exchange := func(session, body string) (string, []byte) {
		t.Helper()
		request, err := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Accept", "application/json, text/event-stream")
		if session != "" {
			request.Header.Set("Mcp-Session-Id", session)
			request.Header.Set("MCP-Protocol-Version", "2025-11-25")
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatalf("FAIL legacy HTTP post: %v", err)
		}
		defer func() { _ = response.Body.Close() }()
		reply, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatalf("FAIL legacy HTTP reply: %v", err)
		}
		return response.Header.Get("Mcp-Session-Id"), reply
	}
	session, _ := exchange("", hookInitialize)
	if session == "" {
		t.Fatal("FAIL legacy HTTP initialize opened no session")
	}
	exchange(session, hookInitialized)
	if _, reply := exchange(session, hookPing(2)); !strings.Contains(string(reply), `"result"`) {
		t.Fatalf("FAIL legacy HTTP ping after initialized: %s", reply)
	}
}

// IH1, IH3, IH7: the hook runs once per legacy session, after go-sdk accepts
// notifications/initialized; never for a duplicate or for one before
// initialize; on stream carriers and once per legacy HTTP session. The
// session it receives is the connection's owned session.
func TestInitializedHookOncePerSession(t *testing.T) {
	t.Run("stream", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx := bubbleContext(t)
			marks := &hookMarks{}
			server := hookServer(t, marks, func(_ context.Context, session *ServerSession) {
				marks.session(session)
				marks.add("hook")
			}, nil)
			wire := newHookWire(t, server)
			wire.handshake(ctx, t)
			if marks.count("hook") != 0 {
				t.Errorf("FAIL IH3 the hook ran before notifications/initialized: %v", marks.snapshot())
			}
			wire.send(t, hookInitialized, hookPing(2))
			wire.await(ctx, t, "2")
			if got := marks.count("hook"); got != 1 {
				t.Errorf("FAIL IH1 the hook ran %d times after notifications/initialized, want 1", got)
			}
			wire.send(t, hookInitialized, hookPing(3))
			wire.await(ctx, t, "3")
			if got := marks.count("hook"); got != 1 {
				t.Errorf("FAIL IH3 a duplicate notifications/initialized ran the hook: %d calls", got)
			}
			marks.mu.Lock()
			sessions := slices.Clone(marks.sessions)
			marks.mu.Unlock()
			if len(sessions) != 1 || sessions[0] == nil || sessions[0].connection != wire.session.connection {
				t.Errorf("FAIL IH1 the hook did not receive the connection's owned session: %v", sessions)
			}
		})
	})
	t.Run("premature", func(t *testing.T) {
		// A stream ends the connection on a message without the 2026-07-28
		// revision before any handshake (the era policy), so a premature
		// notifications/initialized never reaches go-sdk: the hook does not run.
		synctest.Test(t, func(t *testing.T) {
			ctx := bubbleContext(t)
			marks := &hookMarks{}
			server := hookServer(t, marks, func(context.Context, *ServerSession) { marks.add("hook") }, nil)
			wire := newHookWire(t, server)
			wire.send(t, hookInitialized)
			for ended := false; !ended; {
				select {
				case _, open := <-wire.frames.ids:
					ended = !open
				case <-ctx.Done():
					t.Fatal("FAIL IH3 the stream kept a connection whose first message was notifications/initialized")
				}
			}
			synctest.Wait()
			if got := marks.count("hook"); got != 0 {
				t.Errorf("FAIL IH3 notifications/initialized before initialize ran the hook: %d calls", got)
			}
		})
	})
	// Phase 1, pass 4 (owner, 2026-12-30: "Pass 4: gate on session version
	// (Recommended)"): on a session whose initialize negotiated 2025-11-25, a
	// call that declares 2026-07-28 in its _meta before notifications/initialized
	// does not run the hook; the notification does. The second leg requests
	// 2026-07-28 in initialize, which go-sdk negotiates down to 2025-11-25.
	for _, requested := range []string{"2025-11-25", "2026-07-28"} {
		t.Run("legacy-session-modern-meta-"+requested, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx := bubbleContext(t)
				marks := &hookMarks{}
				server := hookServer(t, marks, func(context.Context, *ServerSession) { marks.add("hook") }, nil)
				wire := newHookWire(t, server)
				wire.send(t, strings.Replace(hookInitialize, "2025-11-25", requested, 1))
				if frame := wire.await(ctx, t, "1"); frame.Result == nil || !strings.Contains(string(frame.Result), `"2025-11-25"`) {
					t.Fatalf("FAIL initialize requesting %s did not negotiate 2025-11-25: %s %s", requested, frame.Result, frame.Error)
				}
				wire.send(t, hookModernCall(2))
				wire.await(ctx, t, "2")
				if got := marks.snapshot(); slices.Contains(got, "hook") {
					t.Errorf("FAIL IH3 a call with a 2026-07-28 _meta on a 2025-11-25 session ran the hook before notifications/initialized: %v", got)
				}
				wire.send(t, hookInitialized, hookPing(3))
				wire.await(ctx, t, "3")
				if got := marks.count("hook"); got != 1 {
					t.Errorf("FAIL IH3 the hook ran %d times after notifications/initialized, want 1", got)
				}
			})
		})
	}
	t.Run("legacy-http", func(t *testing.T) {
		marks := &hookMarks{}
		server := hookServer(t, marks, func(context.Context, *ServerSession) { marks.add("hook") }, nil)
		handler, err := server.HTTPHandler(&HTTPServerOptions{JSONResponse: true})
		if err != nil {
			t.Fatal(err)
		}
		listener := httptest.NewServer(handler)
		t.Cleanup(listener.Close)
		for session := 1; session <= 2; session++ {
			legacyHTTPSession(t, listener.URL)
			if got := marks.count("hook"); got != session {
				t.Errorf("FAIL IH7 after %d legacy HTTP sessions the hook ran %d times", session, got)
			}
		}
	})
}

// IH4: the hook returns before any message read after notifications/initialized
// is dispatched on that session.
func TestInitializedHookPrecedesLaterRequests(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := bubbleContext(t)
		marks := &hookMarks{}
		entered := make(chan struct{})
		release := make(chan struct{})
		server := hookServer(t, marks, func(context.Context, *ServerSession) {
			marks.add("hook-enter")
			close(entered)
			<-release
			marks.add("hook-return")
		}, nil)
		wire := newHookWire(t, server)
		wire.handshake(ctx, t)
		wire.send(t, hookInitialized, hookCall(2))
		select {
		case <-entered:
		case <-ctx.Done():
			t.Fatal("FAIL IH4 the hook never ran")
		}
		synctest.Wait()
		if got := marks.snapshot(); !slices.Equal(got, []string{"hook-enter"}) {
			t.Errorf("FAIL IH4 a request read after notifications/initialized was dispatched while the hook ran: %v", got)
		}
		close(release)
		wire.await(ctx, t, "2")
		if got := marks.snapshot(); !slices.Equal(got, []string{"hook-enter", "hook-return", "tool"}) {
			t.Errorf("FAIL IH4 order %v, want the hook's return before the later call", got)
		}
	})
}

// IH5: a hook that blocks holds its own session's dispatch only; another
// session is served meanwhile, and the held session's queued call is answered
// after the release.
func TestInitializedHookBlocks(t *testing.T) {
	ctx := liveContext(t)
	marks := &hookMarks{}
	entered := make(chan struct{})
	release := make(chan struct{})
	var first sync.Once
	server := hookServer(t, marks, func(context.Context, *ServerSession) {
		held := false
		first.Do(func() { held = true })
		if held {
			close(entered)
			<-release
		}
	}, nil)
	// Deferred, so a failed wait releases the hook before the wires' cleanups
	// close the sessions.
	unhold := sync.OnceFunc(func() { close(release) })
	defer unhold()
	held := newHookWire(t, server)
	held.handshake(ctx, t)
	held.send(t, hookInitialized, hookCall(2))
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("FAIL IH5 the first session's hook never ran")
	}
	other := newHookWire(t, server)
	other.send(t, hookInitialize)
	if _, err := other.tryAwait(ctx, "1"); err != nil {
		t.Fatalf("FAIL IH5 a second session was not served while the first session's hook was held: %v", err)
	}
	other.send(t, hookInitialized, hookCall(2))
	frame, err := other.tryAwait(ctx, "2")
	if err != nil {
		t.Fatalf("FAIL IH5 a second session was not served while the first session's hook was held: %v", err)
	}
	if frame.Result == nil {
		t.Errorf("FAIL IH5 the second session's call failed while the first hook was held: %s", frame.Error)
	}
	if held.frames.has("2") || marks.count("tool") != 1 {
		t.Errorf("FAIL IH5 the held session's queued call ran before the hook returned: %v", marks.snapshot())
	}
	unhold()
	if frame := held.await(ctx, t, "2"); frame.Result == nil {
		t.Errorf("FAIL IH5 the held session's queued call after release: %s", frame.Error)
	}
}

// IH6: a panicking hook is recovered: a DiagnosticHandlerPanic event, the
// session stays initialized and serves later requests, and the hook is not
// called again. On a 2026-07-28 stream connection the request that triggered
// it is still served.
func TestInitializedHookPanics(t *testing.T) {
	recorder := func() (*sync.Mutex, *[]Diagnostic, func(context.Context, Diagnostic)) {
		var mu sync.Mutex
		var events []Diagnostic
		return &mu, &events, func(_ context.Context, event Diagnostic) {
			mu.Lock()
			defer mu.Unlock()
			events = append(events, event)
		}
	}
	panics := func(mu *sync.Mutex, events *[]Diagnostic) int {
		mu.Lock()
		defer mu.Unlock()
		n := 0
		for _, event := range *events {
			if event.Event == DiagnosticHandlerPanic {
				n++
			}
		}
		return n
	}
	t.Run("legacy", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx := bubbleContext(t)
			marks := &hookMarks{}
			mu, events, record := recorder()
			server := hookServer(t, marks, func(context.Context, *ServerSession) {
				marks.add("hook")
				panic("hook failed")
			}, record)
			wire := newHookWire(t, server)
			wire.handshake(ctx, t)
			wire.send(t, hookInitialized, hookPing(2))
			wire.await(ctx, t, "2")
			if got := panics(mu, events); got != 1 {
				t.Errorf("FAIL IH6 %d DiagnosticHandlerPanic events for the hook's panic, want 1", got)
			}
			wire.send(t, hookCall(3))
			if frame := wire.await(ctx, t, "3"); frame.Result == nil {
				t.Errorf("FAIL IH6 the session did not serve a call after the hook panicked: %s", frame.Error)
			}
			if got := marks.count("hook"); got != 1 {
				t.Errorf("FAIL IH6 the hook ran %d times", got)
			}
		})
	})
	t.Run("2026-07-28", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx := bubbleContext(t)
			marks := &hookMarks{}
			mu, events, record := recorder()
			server := hookServer(t, marks, func(context.Context, *ServerSession) {
				marks.add("hook")
				panic("hook failed")
			}, record)
			wire := newHookWire(t, server)
			wire.send(t, hookModernCall(1))
			if frame := wire.await(ctx, t, "1"); frame.Result == nil {
				t.Errorf("FAIL IH6 the request that triggered the panicking hook was not served: %s", frame.Error)
			}
			if got := panics(mu, events); got != 1 {
				t.Errorf("FAIL IH6 %d DiagnosticHandlerPanic events for the hook's panic, want 1", got)
			}
			wire.send(t, hookModernCall(2))
			if frame := wire.await(ctx, t, "2"); frame.Result == nil {
				t.Errorf("FAIL IH6 a later request after the hook panicked: %s", frame.Error)
			}
			if got := marks.count("hook"); got != 1 {
				t.Errorf("FAIL IH6 the hook ran %d times", got)
			}
		})
	})
}

// IH9: the hook receives its session and may wait on it from a goroutine;
// the wait returns when the session ends.
func TestInitializedHookWaitInGoroutine(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := bubbleContext(t)
		marks := &hookMarks{}
		waited := make(chan error, 1)
		server := hookServer(t, marks, func(_ context.Context, session *ServerSession) {
			if session == nil {
				marks.add("nil-session")
				return
			}
			go func() { waited <- session.Wait(context.Background()) }()
		}, nil)
		wire := newHookWire(t, server)
		wire.handshake(ctx, t)
		wire.send(t, hookInitialized, hookPing(2))
		wire.await(ctx, t, "2")
		if marks.count("nil-session") != 0 {
			t.Fatal("FAIL IH9 the hook received a nil session")
		}
		if err := wire.client.Close(); err != nil {
			t.Fatal(err)
		}
		select {
		case err := <-waited:
			if err != nil {
				t.Errorf("FAIL IH9 the hook's goroutine Wait returned %v when the session ended", err)
			}
		case <-ctx.Done():
			t.Error("FAIL IH9 the hook's goroutine Wait did not return when the session ended")
		}
	})
}

// IH8 (owner, 2026-12-30: "Fire on the first request"): a 2026-07-28 stream
// connection runs the hook once, before its first request is dispatched;
// concurrent first requests wait for it; later requests do not call it. The
// stateless 2026-07-28 HTTP handler never calls it.
func TestInitializedHookModernFirstRequest(t *testing.T) {
	t.Run("stream", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx := bubbleContext(t)
			marks := &hookMarks{}
			entered := make(chan struct{}, 4)
			release := make(chan struct{})
			server := hookServer(t, marks, func(context.Context, *ServerSession) {
				marks.add("hook-enter")
				entered <- struct{}{}
				<-release
				marks.add("hook-return")
			}, nil)
			wire := newHookWire(t, server)
			wire.send(t, hookModernCall(1), hookModernCall(2))
			select {
			case <-entered:
			case <-ctx.Done():
				t.Fatal("FAIL IH8 the hook never ran for the first 2026-07-28 request")
			}
			synctest.Wait()
			if got := marks.snapshot(); !slices.Equal(got, []string{"hook-enter"}) {
				t.Errorf("FAIL IH8 a first request was dispatched while the hook ran: %v", got)
			}
			close(release)
			synctest.Wait()
			if !wire.frames.has("1") || !wire.frames.has("2") {
				t.Fatal("FAIL IH8 the first requests were not answered after the hook returned")
			}
			wire.send(t, hookModernCall(3))
			wire.await(ctx, t, "3")
			if got := marks.count("hook-enter"); got != 1 {
				t.Errorf("FAIL IH8 the hook ran %d times on one connection, want 1", got)
			}
			if got := marks.snapshot(); len(got) < 2 || got[1] != "hook-return" {
				t.Errorf("FAIL IH8 order %v, want the hook's return before every request", got)
			}
		})
	})
	t.Run("stateless-http", func(t *testing.T) {
		marks := &hookMarks{}
		server := hookServer(t, marks, func(context.Context, *ServerSession) { marks.add("hook") }, nil)
		handler, err := server.HTTPHandler(&HTTPServerOptions{JSONResponse: true})
		if err != nil {
			t.Fatal(err)
		}
		for id := 1; id <= 2; id++ {
			request := httptest.NewRequest(http.MethodPost, "http://example.invalid/mcp", strings.NewReader(hookModernCall(id)))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Accept", "application/json, text/event-stream")
			request.Header.Set("MCP-Protocol-Version", "2026-07-28")
			request.Header.Set("Mcp-Method", "tools/call")
			request.Header.Set("Mcp-Name", "probe")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			var reply rawFrame
			if err := json.Unmarshal(response.Body.Bytes(), &reply); err != nil || reply.Result == nil {
				t.Fatalf("FAIL IH8 modern HTTP call %d: %v %s", id, err, response.Body.Bytes())
			}
		}
		if got := marks.count("hook"); got != 0 {
			t.Errorf("FAIL IH8 the stateless 2026-07-28 HTTP handler ran the hook %d times", got)
		}
		if got := marks.count("tool"); got != 2 {
			t.Errorf("FAIL IH8 %d tool runs over modern HTTP, want 2", got)
		}
	})
}
