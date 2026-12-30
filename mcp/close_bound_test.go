package mcp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/maccavelli/go-mcp-lib/internal/transporthandle"
	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
)

// relayChildEnv re-executes this test binary as a library server behind a
// relay on its standard streams (0029 R13, R24): "stall" stops reading inside
// the first tools/call frame after writing stalledMarker to stderr;
// "ignore-eof" keeps running after its stdin ends.
const (
	relayChildEnv = "GO_MCP_LIB_MCP_RELAY_CHILD"
	stalledMarker = "RELAY-CHILD-STALLED"
)

func init() {
	if mode := os.Getenv(relayChildEnv); mode != "" {
		os.Exit(runRelayChild(mode))
	}
}

// runRelayChild serves a library server whose input is relayed from stdin
// one byte at a time, so it can stop reading at a known point.
func runRelayChild(mode string) int {
	server, err := NewServer(&ServerOptions{Implementation: &mcplib.Implementation{Name: "relay-child", Version: "1"}})
	if err == nil {
		err = AddTool(server, &ToolRegistration{Name: "noop"}, func(context.Context, *ToolRequest, map[string]any) (*mcplib.CallToolResult, any, error) {
			return nil, nil, nil
		})
	}
	serverIn, relay := io.Pipe()
	var handle Transport
	if err == nil {
		handle, err = transporthandle.IO(serverIn, os.Stdout, transporthandle.Limits{})
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "CHILD", err)
		return 2
	}
	go func() { _ = server.Run(context.Background(), handle) }()
	one := make([]byte, 1)
	var frame []byte
	for {
		n, err := os.Stdin.Read(one)
		if n == 1 {
			frame = append(frame, one[0])
			if mode == "stall" && bytes.Contains(frame, []byte(`"method":"tools/call"`)) {
				fmt.Fprintln(os.Stderr, stalledMarker)
				idleForever()
			}
			if one[0] == '\n' {
				if _, err := relay.Write(frame); err != nil {
					return 2
				}
				frame = frame[:0]
			}
		}
		if err != nil {
			break
		}
	}
	// "ignore-eof": stdin ended; the child neither exits nor closes its
	// server, so only the parent's stop sequence ends it.
	idleForever()
	return 0
}

// idleForever parks the child without reading; a timer keeps the runtime's
// deadlock check from ending it.
func idleForever() {
	for {
		time.Sleep(time.Hour)
	}
}

// Test hooks are dispatched by connection or session, so parallel tests each
// see only their own.
var (
	hookInstall      sync.Once
	awaitingHooks    sync.Map // *serverConnection -> func()
	beforeCloseHooks sync.Map // *serverConnection -> func()
	boundHooks       sync.Map // *ClientSession -> func(bool)
	recordHooks      sync.Map // *ClientSession -> func()
	recordWaitHooks  sync.Map // *ClientSession -> func()
)

func installTestHooks() {
	hookInstall.Do(func() {
		awaiting := func(c *serverConnection) {
			if hook, ok := awaitingHooks.Load(c); ok {
				hook.(func())()
			}
		}
		shutdownAwaitingReplies.Store(&awaiting)
		before := func(c *serverConnection) {
			if hook, ok := beforeCloseHooks.Load(c); ok {
				hook.(func())()
			}
		}
		shutdownBeforeSDKClose.Store(&before)
		bound := func(s *ClientSession, stoodDown bool) {
			if hook, ok := boundHooks.Load(s); ok {
				hook.(func(bool))(stoodDown)
			}
		}
		clientCloseBoundFired.Store(&bound)
		record := func(s *ClientSession) {
			if hook, ok := recordHooks.Load(s); ok {
				hook.(func())()
			}
		}
		clientBeforeWaitRecorded.Store(&record)
		waiting := func(s *ClientSession) {
			if hook, ok := recordWaitHooks.Load(s); ok {
				hook.(func())()
			}
		}
		clientCloseAwaitingRecord.Store(&waiting)
	})
}

// onBound records what the drain bound chose for session, if it fired.
type boundReport struct {
	mu        sync.Mutex
	fired     bool
	stoodDown bool
	also      func(bool)
}

func watchBound(t *testing.T, session *ClientSession, also func(bool)) *boundReport {
	t.Helper()
	installTestHooks()
	report := &boundReport{also: also}
	boundHooks.Store(session, func(stoodDown bool) {
		report.mu.Lock()
		report.fired, report.stoodDown = true, stoodDown
		report.mu.Unlock()
		if report.also != nil {
			report.also(stoodDown)
		}
	})
	t.Cleanup(func() { boundHooks.Delete(session) })
	return report
}

func (r *boundReport) get() (fired, stoodDown bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.fired, r.stoodDown
}

// within runs work and waits for it under the hang guard; a hang is a FAIL
// line naming what, never a silent stall.
func within[T any](t *testing.T, what string, work func() T) (T, bool) {
	t.Helper()
	done := make(chan T, 1)
	go func() { done <- work() }()
	timer := time.NewTimer(hangGuard(t))
	defer timer.Stop()
	select {
	case value := <-done:
		return value, true
	case <-timer.C:
		t.Errorf("FAIL %s: still blocked when the hang guard ended", what)
		var zero T
		return zero, false
	}
}

// awaitSignal waits for ch under the hang guard.
func awaitSignal(t *testing.T, what string, ch <-chan struct{}) bool {
	t.Helper()
	timer := time.NewTimer(hangGuard(t))
	defer timer.Stop()
	select {
	case <-ch:
		return true
	case <-timer.C:
		t.Errorf("FAIL %s: not seen before the hang guard ended", what)
		return false
	}
}

// abortedChain reports whether err carries the drain bound's abort cause.
func abortedChain(err error) bool {
	var cause *transporthandle.Error
	return errors.As(err, &cause) && cause.Message == "client close incomplete"
}

// expectBoundAbort pins R14's result: ErrCancelled wrapping
// context.DeadlineExceeded, with the abort cause in the chain.
func expectBoundAbort(t *testing.T, name string, err error) {
	t.Helper()
	if !errors.Is(err, ErrCancelled) || !errors.Is(err, context.DeadlineExceeded) || !abortedChain(err) {
		t.Errorf("FAIL %s: Close returned %v; want ErrCancelled wrapping context.DeadlineExceeded with the client close incomplete cause", name, err)
	}
}

func newBoundClient(t *testing.T, versions []string) *Client {
	t.Helper()
	client, err := NewClient(&ClientOptions{Implementation: &mcplib.Implementation{Name: "bound-client", Version: "1"}, ProtocolVersions: versions})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

// legacyClient is a client that reaches a legacy session as a client does
// after one legacy negotiation: its per-origin era cache holds the legacy
// revision (versions[0]), while its ProtocolVersions keep the modern revision
// that ValidateVersions requires (0029 R13, R48). With no versions it is an
// ordinary client.
func legacyClient(t *testing.T, versions []string, handle transporthandle.Handle) *Client {
	t.Helper()
	client := newBoundClient(t, nil)
	if len(versions) != 0 {
		origin := transporthandle.Origin(handle)
		if origin == "" {
			t.Fatalf("FAIL fixture: the HTTP handle has no origin to cache a legacy revision under")
		}
		client.rememberEra(origin, versions[0])
	}
	return client
}

// relayTap sits between a client and a real server over io.Pipe: it forwards
// whole client frames to the server until the first tools/call, which it
// reads and drops, then reads exactly one byte of the next frame (the
// client's notifications/cancelled) and stops reading, so that write stays
// blocked on the pipe.
type relayTap struct {
	source    *io.PipeReader
	toolsCall chan struct{}
	oneByte   chan struct{}
	resume    chan struct{}
	drained   chan error
}

func (r *relayTap) run(server *io.PipeWriter) {
	one := make([]byte, 1)
	var frame []byte
	for {
		if _, err := io.ReadFull(r.source, one); err != nil {
			return
		}
		frame = append(frame, one[0])
		if one[0] != '\n' {
			continue
		}
		if bytes.Contains(frame, []byte(`"method":"tools/call"`)) {
			break
		}
		if _, err := server.Write(frame); err != nil {
			return
		}
		frame = frame[:0]
	}
	close(r.toolsCall)
	if _, err := io.ReadFull(r.source, one); err != nil {
		return
	}
	close(r.oneByte)
	<-r.resume
	_, err := io.Copy(io.Discard, r.source)
	r.drained <- err
}

// 0029 R14: a client close whose drain meets a write blocked on a peer that
// stopped reading returns at the bound with ErrCancelled wrapping
// context.DeadlineExceeded and aborts the carrier, releasing the writer. No
// elapsed time is measured: each wait is under the hang guard.
func TestClientCloseBoundedOnBlockedPipe(t *testing.T) {
	t.Parallel()
	server := newTestServer(t)
	clientReader, serverWriter := io.Pipe()
	serverReader, relayWriter := io.Pipe()
	relayReader, clientWriter := io.Pipe()
	tap := &relayTap{source: relayReader, toolsCall: make(chan struct{}), oneByte: make(chan struct{}), resume: make(chan struct{}), drained: make(chan error, 1)}
	go tap.run(relayWriter)
	t.Cleanup(func() {
		for _, end := range []io.Closer{clientReader, serverWriter, serverReader, relayWriter, relayReader, clientWriter} {
			_ = end.Close()
		}
	})
	serverHandle, err := transporthandle.IO(serverReader, serverWriter, transporthandle.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	clientHandle, err := transporthandle.IO(clientReader, clientWriter, transporthandle.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	served := make(chan *ServerSession, 1)
	go func() {
		session, _ := server.Connect(context.Background(), serverHandle)
		served <- session
	}()
	session, err := newBoundClient(t, nil).Connect(liveContext(t), clientHandle)
	if err != nil {
		t.Fatalf("FAIL connect: %v", err)
	}
	if peer := <-served; peer != nil {
		t.Cleanup(func() { _ = peer.Close() })
	}
	callCtx, cancel := context.WithCancel(liveContext(t))
	called := make(chan error, 1)
	go func() {
		_, err := session.CallTool(callCtx, "echo", map[string]any{"text": "never answered"})
		called <- err
	}()
	if !awaitSignal(t, "tools/call reached the stalled peer", tap.toolsCall) {
		cancel()
		return
	}
	cancel()
	if err, ok := within(t, "cancelled CallTool", func() error { return <-called }); ok && err == nil {
		t.Errorf("FAIL cancelled CallTool returned no error")
	}
	if !awaitSignal(t, "the cancellation write in progress", tap.oneByte) {
		return
	}
	report := watchBound(t, session, nil)
	closeErr, ok := within(t, "Close with a blocked cancellation write", session.Close)
	if !ok {
		close(tap.resume)
		return
	}
	expectBoundAbort(t, "blocked-pipe", closeErr)
	if fired, stoodDown := report.get(); !fired || stoodDown {
		t.Errorf("FAIL blocked-pipe: drain bound fired=%v stoodDown=%v; want it to fire and abort", fired, stoodDown)
	}
	close(tap.resume)
	if _, ok := within(t, "the stalled peer's next read seeing the carrier closed", func() error { return <-tap.drained }); !ok {
		return
	}
	if err := session.Err(); !abortedChain(err) {
		t.Errorf("FAIL blocked-pipe: session Err %v does not name the incomplete close", err)
	}
	if again := session.Close(); again == nil || again.Error() != closeErr.Error() {
		t.Errorf("FAIL blocked-pipe: repeated Close returned %v, want %v", again, closeErr)
	}
}

// 0029 R15: Close from many goroutines at once, then again in sequence,
// returns one result; a nil or zero-value session returns nil.
func TestClientCloseConcurrentIdempotent(t *testing.T) {
	t.Parallel()
	pair := connectLive(t, newTestServer(t), nil)
	results := make([]error, 16)
	var group sync.WaitGroup
	for i := range results {
		group.Go(func() { results[i] = pair.client.Close() })
	}
	group.Wait()
	results = append(results, pair.client.Close(), pair.client.Close())
	for i, err := range results {
		if err != nil {
			t.Errorf("FAIL concurrent close %d: %v", i, err)
		}
	}
	var absent *ClientSession
	if err := absent.Close(); err != nil {
		t.Errorf("FAIL nil session close: %v", err)
	}
	if err := (&ClientSession{}).Close(); err != nil {
		t.Errorf("FAIL zero-value session close: %v", err)
	}
}

// shutdownHooks registers, for one connection, a release that runs once at
// whichever of the two shutdown hooks fires first, and records which.
type shutdownHooks struct {
	once  sync.Once
	first atomic.Value
}

func watchShutdown(t *testing.T, c *serverConnection, release func()) *shutdownHooks {
	t.Helper()
	installTestHooks()
	hooks := &shutdownHooks{}
	fire := func(name string) func() {
		return func() {
			hooks.once.Do(func() {
				hooks.first.Store(name)
				release()
			})
		}
	}
	awaitingHooks.Store(c, fire("awaiting-replies"))
	beforeCloseHooks.Store(c, fire("before-sdk-close"))
	t.Cleanup(func() { awaitingHooks.Delete(c); beforeCloseHooks.Delete(c) })
	return hooks
}

func (h *shutdownHooks) firstFired() string {
	name, _ := h.first.Load().(string)
	return name
}

// replyPayload is the reply-window result: about 2 MiB, so go-sdk's marshal
// outlasts the owned chain, and under the 4 MiB default frame.
var replyPayload = strings.Repeat("r", 2<<20)

// 0029 R3, R16, R17, R30, R31, R47, R48: shutdown with a call in flight.
func TestServerShutdownAfterAbortedCall(t *testing.T) {
	// grace (R3, R30): a handler released inside the 5 s window is not
	// cancelled, its reply reaches the client and Shutdown returns nil.
	t.Run("grace", func(t *testing.T) {
		t.Parallel()
		server := newTestServer(t)
		started := make(chan struct{})
		release := make(chan struct{})
		if err := AddTool(server, &ToolRegistration{Name: "held"}, func(ctx context.Context, _ *ToolRequest, _ map[string]any) (*mcplib.CallToolResult, any, error) {
			close(started)
			select {
			case <-release:
				return TextResult("released in the grace window"), nil, nil
			case <-ctx.Done():
				return nil, nil, ctx.Err()
			}
		}); err != nil {
			t.Fatal(err)
		}
		pair := connectLive(t, server, nil)
		called := make(chan callOutcome, 1)
		go func() {
			result, err := pair.client.CallTool(liveContext(t), "held", nil)
			called <- callOutcome{result, err}
		}()
		if !awaitSignal(t, "handler start", started) {
			return
		}
		var releaseOnce sync.Once
		hooks := watchShutdown(t, pair.server.connection, func() { releaseOnce.Do(func() { close(release) }) })
		shutdown, ok := within(t, "Shutdown with a call in its grace window", func() error { return pair.server.Shutdown(context.Background()) })
		if ok && shutdown != nil {
			t.Errorf("FAIL grace: Shutdown returned %v, want nil", shutdown)
		}
		outcome, ok := within(t, "the released call's reply", func() callOutcome { return <-called })
		if ok && (outcome.err != nil || outcome.result == nil || textOf(outcome.result) != "released in the grace window") {
			t.Errorf("FAIL grace: client got %v, %v; want the handler's result (first hook %q)", outcome.result, outcome.err, hooks.firstFired())
		}
	})

	replyWindow := func(t *testing.T, connect func(t *testing.T, server *Server) *ClientSession, warmUp bool) {
		t.Helper()
		server := newTestServer(t)
		sessions := make(chan *ServerSession, 2)
		if err := AddTool(server, &ToolRegistration{Name: "big"}, func(_ context.Context, request *ToolRequest, _ map[string]any) (*mcplib.CallToolResult, any, error) {
			sessions <- request.Session()
			return TextResult(replyPayload), nil, nil
		}); err != nil {
			t.Fatal(err)
		}
		if err := AddTool(server, &ToolRegistration{Name: "small"}, func(context.Context, *ToolRequest, map[string]any) (*mcplib.CallToolResult, any, error) {
			return TextResult("ok"), nil, nil
		}); err != nil {
			t.Fatal(err)
		}
		var armed atomic.Bool
		held := make(chan struct{})
		release := make(chan struct{})
		// The observation layer runs after guarded, and so after the
		// operation's finish(), and before go-sdk builds and writes the
		// reply: it holds that reply until a shutdown hook fires.
		if err := server.Observation(func(next MethodHandler) MethodHandler {
			return func(ctx context.Context, method string, request Request) (any, error) {
				result, err := next(ctx, method, request)
				if method == "tools/call" && armed.CompareAndSwap(true, false) {
					close(held)
					<-release
				}
				return result, err
			}
		}); err != nil {
			t.Fatal(err)
		}
		client := connect(t, server)
		if warmUp {
			// Earlier exchanges of the same session: a completed call.
			if result, err := client.CallTool(liveContext(t), "small", nil); err != nil || textOf(result) != "ok" {
				t.Fatalf("FAIL reply-window warm-up call: %v %v", result, err)
			}
		}
		armed.Store(true)
		called := make(chan callOutcome, 1)
		go func() {
			result, err := client.CallTool(liveContext(t), "big", nil)
			called <- callOutcome{result, err}
		}()
		if !awaitSignal(t, "reply held after finish()", held) {
			close(release)
			return
		}
		session := <-sessions
		var releaseOnce sync.Once
		hooks := watchShutdown(t, session.connection, func() { releaseOnce.Do(func() { close(release) }) })
		if _, ok := within(t, "Shutdown with a reply still to be written", func() error { return session.Shutdown(context.Background()) }); !ok {
			releaseOnce.Do(func() { close(release) })
		}
		outcome, ok := within(t, "the held reply", func() callOutcome { return <-called })
		if ok && (outcome.err != nil || textOf(outcome.result) != replyPayload) {
			t.Errorf("FAIL reply-window: client got error %v, chain %q (first hook %q); want the 2 MiB result", outcome.err, errorChain(outcome.err), hooks.firstFired())
		}
		if first := hooks.firstFired(); ok && first != "awaiting-replies" {
			t.Errorf("FAIL reply-window: shutdown reached %q first; want it to wait for the pending reply", first)
		}
	}
	// reply window (R31, R47 finish-then-shutdown, R48): a reply still being
	// written after finish() reaches the client, on each writer.
	t.Run("reply-window-stream", func(t *testing.T) {
		t.Parallel()
		replyWindow(t, func(t *testing.T, server *Server) *ClientSession { return streamPair(t, server) }, false)
	})
	t.Run("reply-window-modern-http", func(t *testing.T) {
		t.Parallel()
		replyWindow(t, func(t *testing.T, server *Server) *ClientSession {
			return httpSession(t, server, &HTTPServerOptions{JSONResponse: true}, nil)
		}, false)
	})
	t.Run("legacy-across-exchanges", func(t *testing.T) {
		t.Parallel()
		replyWindow(t, func(t *testing.T, server *Server) *ClientSession {
			client := httpSession(t, server, &HTTPServerOptions{}, []string{"2025-11-25"})
			if !client.legacy() {
				t.Fatalf("FAIL legacy-across-exchanges: the session negotiated a modern revision")
			}
			return client
		}, true)
	})

	// expiry (R16, R17): a handler that ignores its context while the client
	// stays connected. Shutdown returns ErrCancelled wrapping
	// context.DeadlineExceeded at its bound; the AfterFunc cancels the
	// handler's context and closes the carrier, ending the client's session;
	// the server session exits once the handler is released.
	t.Run("expiry", func(t *testing.T) {
		t.Parallel()
		server := newTestServer(t)
		started := make(chan struct{})
		cancelled := make(chan struct{})
		release := make(chan struct{})
		if err := AddTool(server, &ToolRegistration{Name: "stuck"}, func(ctx context.Context, _ *ToolRequest, _ map[string]any) (*mcplib.CallToolResult, any, error) {
			close(started)
			<-ctx.Done()
			close(cancelled)
			<-release
			return nil, nil, nil
		}); err != nil {
			t.Fatal(err)
		}
		pair := connectLive(t, server, nil)
		go func() { _, _ = pair.client.CallTool(liveContext(t), "stuck", nil) }()
		if !awaitSignal(t, "handler start", started) {
			close(release)
			return
		}
		defer close(release)
		shutdown, ok := within(t, "Shutdown past its bound", func() error { return pair.server.Shutdown(context.Background()) })
		if ok && (!errors.Is(shutdown, ErrCancelled) || !errors.Is(shutdown, context.DeadlineExceeded)) {
			t.Errorf("FAIL expiry: Shutdown returned %v; want ErrCancelled wrapping context.DeadlineExceeded", shutdown)
		}
		awaitSignal(t, "the handler's context cancelled by the shutdown", cancelled)
		if _, ok := within(t, "client session end after the carrier closed", func() error { return pair.client.Wait(liveContext(t)) }); !ok {
			return
		}
		release <- struct{}{}
		_, _ = within(t, "server session exit after the handler's release", func() error { return pair.server.Wait(liveContext(t)) })
	})
}

type callOutcome struct {
	result *mcplib.CallToolResult
	err    error
}

func textOf(result *mcplib.CallToolResult) string {
	if result == nil || len(result.Content) == 0 {
		return ""
	}
	text, err := result.Content[0].AsTextContent()
	if err != nil {
		return ""
	}
	return text.Text
}

// streamPair connects server to a library client over transport.IO on two
// io.Pipe pairs.
func streamPair(t *testing.T, server *Server) *ClientSession {
	t.Helper()
	clientReader, serverWriter := io.Pipe()
	serverReader, clientWriter := io.Pipe()
	t.Cleanup(func() {
		for _, end := range []io.Closer{clientReader, serverWriter, serverReader, clientWriter} {
			_ = end.Close()
		}
	})
	serverHandle, err := transporthandle.IO(serverReader, serverWriter, transporthandle.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	clientHandle, err := transporthandle.IO(clientReader, clientWriter, transporthandle.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	served := make(chan *ServerSession, 1)
	go func() {
		session, _ := server.Connect(context.Background(), serverHandle)
		served <- session
	}()
	session, err := newBoundClient(t, nil).Connect(liveContext(t), clientHandle)
	if err != nil {
		t.Fatalf("FAIL stream connect: %v", err)
	}
	peer := <-served
	t.Cleanup(func() {
		_ = session.Close()
		if peer != nil {
			_ = peer.Close()
		}
	})
	return session
}

// httpSession connects a library client to server's HTTP handler; versions
// narrows the client (a legacy revision makes a legacy session).
func httpSession(t *testing.T, server *Server, options *HTTPServerOptions, versions []string) *ClientSession {
	t.Helper()
	handler, err := server.HTTPHandler(options)
	if err != nil {
		t.Fatal(err)
	}
	listener := httptest.NewServer(handler)
	t.Cleanup(listener.Close)
	handle, err := transporthandle.HTTPClient(listener.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	session, err := legacyClient(t, versions, handle).Connect(liveContext(t), handle)
	if err != nil {
		t.Fatalf("FAIL HTTP connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// stderrMarker reports, once, that the child wrote stalledMarker.
type stderrMarker struct {
	mu   sync.Mutex
	seen []byte
	once sync.Once
	hit  chan struct{}
}

func (m *stderrMarker) Write(body []byte) (int, error) {
	m.mu.Lock()
	m.seen = append(m.seen, body...)
	found := bytes.Contains(m.seen, []byte(stalledMarker))
	m.mu.Unlock()
	if found {
		m.once.Do(func() { close(m.hit) })
	}
	return len(body), nil
}

// relayChild builds the helper child command in mode.
func relayChild(t *testing.T, mode string) *exec.Cmd {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(executable)
	cmd.Env = append(os.Environ(), relayChildEnv+"="+mode)
	return cmd
}

// sdkDone waits, under the hang guard, for the SDK connection to be done:
// after the carrier's close returned, and so after a child's stop sequence
// reaped it.
func sdkDone(t *testing.T, session *ClientSession, what string) bool {
	t.Helper()
	_, ok := within(t, what, func() error { return session.sdk.Wait() })
	return ok
}

// stalledCommandClose runs R24's scenario: a transport.Command child stops
// reading inside a tools/call of about 1 MiB, larger than the OS pipe buffer,
// so go-sdk's write stays blocked; the call is cancelled and Close returns at
// the drain bound. cmd.WaitDelay stays at its default. It returns the command
// once the carrier's close has reaped the child.
func stalledCommandClose(t *testing.T, name string, call int) (*exec.Cmd, bool) {
	t.Helper()
	cmd := relayChild(t, "stall")
	marker := &stderrMarker{hit: make(chan struct{})}
	cmd.Stderr = marker
	handle, err := transporthandle.Command(cmd, transporthandle.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := newBoundClient(t, nil).Connect(liveContext(t), handle)
	if err != nil {
		t.Fatalf("FAIL %s: connect: %v", name, err)
	}
	callCtx, cancel := context.WithCancel(liveContext(t))
	defer cancel()
	called := make(chan error, 1)
	go func() {
		_, err := session.CallTool(callCtx, "noop", map[string]any{"blob": strings.Repeat("b", call)})
		called <- err
	}()
	if !awaitSignal(t, name+": child stalled inside the tools/call", marker.hit) {
		_ = session.Close()
		return cmd, false
	}
	cancel()
	report := watchBound(t, session, nil)
	closeErr, ok := within(t, name+": Close with the tools/call write blocked", session.Close)
	if !ok {
		return cmd, false
	}
	expectBoundAbort(t, name, closeErr)
	if fired, stoodDown := report.get(); !fired || stoodDown {
		t.Errorf("FAIL %s: drain bound fired=%v stoodDown=%v; want it to fire and abort", name, fired, stoodDown)
	}
	if err, ok := within(t, name+": the blocked CallTool returning", func() error { return <-called }); ok && err == nil {
		t.Errorf("FAIL %s: the blocked CallTool returned no error", name)
	}
	if !sdkDone(t, session, name+": carrier close reaping the child") {
		return cmd, false
	}
	if cmd.ProcessState == nil {
		t.Errorf("FAIL %s: child not reaped after the carrier's close", name)
		return cmd, false
	}
	_, _ = within(t, name+": session Wait", func() error { return session.Wait(liveContext(t)) })
	return cmd, true
}

// 0029 R24: the drain bound on an OS-pipe transport, on every OS.
func TestClientCloseBoundedOnCommandPipe(t *testing.T) {
	t.Parallel()
	stalledCommandClose(t, "command-pipe", 1<<20)
}

// endedByStopSequence checks how the stop sequence ended a child that ignored
// stdin EOF: SIGTERM on unix; on windows, which has no SIGTERM step, Kill.
func endedByStopSequence(t *testing.T, name string, state *os.ProcessState) {
	t.Helper()
	switch {
	case state == nil:
		t.Errorf("FAIL %s: child not reaped", name)
	case runtime.GOOS == "windows" && state.Success():
		t.Errorf("FAIL %s: child exited successfully, want it killed: %s", name, state)
	case runtime.GOOS != "windows" && state.String() != "signal: terminated":
		t.Errorf("FAIL %s: child ended with %q, want signal: terminated", name, state)
	}
}

// 0029 R2, R13: an idle close waits for the carrier's own close and returns
// its result, never the drain bound's ErrCancelled. Orderings come from the
// bound's hook, never from a clock.
func TestClientCloseIdleWaitsForCarrier(t *testing.T) {
	t.Run("child-ignores-stdin-eof", func(t *testing.T) {
		t.Parallel()
		cmd := relayChild(t, "ignore-eof")
		handle, err := transporthandle.Command(cmd, transporthandle.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		session, err := newBoundClient(t, nil).Connect(liveContext(t), handle)
		if err != nil {
			t.Fatalf("FAIL child-ignores-stdin-eof: connect: %v", err)
		}
		report := watchBound(t, session, nil)
		closeErr, ok := within(t, "child-ignores-stdin-eof: Close", session.Close)
		if !ok {
			return
		}
		if closeErr != nil {
			t.Errorf("FAIL child-ignores-stdin-eof: Close returned %v, want nil", closeErr)
		}
		if fired, stoodDown := report.get(); fired && !stoodDown {
			t.Errorf("FAIL child-ignores-stdin-eof: the drain bound aborted an idle close")
		}
		endedByStopSequence(t, "child-ignores-stdin-eof", cmd.ProcessState)
		if err := session.Err(); err != nil {
			t.Errorf("FAIL child-ignores-stdin-eof: session Err %v, want nil", err)
		}
	})

	t.Run("child-outlives-bound", func(t *testing.T) {
		t.Parallel()
		cmd := relayChild(t, "ignore-eof")
		// The stop sequence cannot end the child before the hang guard: only
		// the test's kill, after the bound reported, ends it.
		cmd.WaitDelay = hangGuard(t)
		handle, err := transporthandle.Command(cmd, transporthandle.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		session, err := newBoundClient(t, nil).Connect(liveContext(t), handle)
		if err != nil {
			t.Fatalf("FAIL child-outlives-bound: connect: %v", err)
		}
		report := watchBound(t, session, func(stoodDown bool) {
			if !stoodDown {
				t.Errorf("FAIL child-outlives-bound: the drain bound aborted although the carrier's close had started")
			}
			_ = cmd.Process.Kill()
		})
		closeErr, ok := within(t, "child-outlives-bound: Close", session.Close)
		if !ok {
			_ = cmd.Process.Kill()
			return
		}
		if fired, _ := report.get(); !fired {
			t.Errorf("FAIL child-outlives-bound: the drain bound never reported")
		}
		if closeErr != nil {
			t.Errorf("FAIL child-outlives-bound: Close returned %v, want nil", closeErr)
		}
	})

	// stalled-delete: the carrier's close is the session DELETE, which go-sdk
	// bounds. record-held holds back the record of go-sdk Wait's error (R63),
	// so the result cannot depend on which goroutine runs first.
	for _, leg := range []struct {
		name string
		held bool
	}{{"stalled-delete", false}, {"stalled-delete-record-held", true}} {
		t.Run(leg.name, func(t *testing.T) {
			t.Parallel()
			server := newTestServer(t)
			library, err := server.HTTPHandler(nil)
			if err != nil {
				t.Fatal(err)
			}
			listener := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if request.Method == http.MethodDelete {
					<-request.Context().Done()
					return
				}
				library.ServeHTTP(writer, request)
			}))
			t.Cleanup(listener.Close)
			handle, err := transporthandle.HTTPClient(listener.URL, nil)
			if err != nil {
				t.Fatal(err)
			}
			session, err := legacyClient(t, []string{"2025-11-25"}, handle).Connect(liveContext(t), handle)
			if err != nil {
				t.Fatalf("FAIL %s: connect: %v", leg.name, err)
			}
			if !session.legacy() {
				t.Fatalf("FAIL %s: the session negotiated a modern revision", leg.name)
			}
			report := watchBound(t, session, nil)
			held := make(chan struct{})
			waiting := make(chan struct{})
			var releaseOnce, waitingOnce sync.Once
			release := func() { releaseOnce.Do(func() { close(held) }) }
			defer release()
			if leg.held {
				recordHooks.Store(session, func() { <-held })
				recordWaitHooks.Store(session, func() { waitingOnce.Do(func() { close(waiting) }) })
				t.Cleanup(func() { recordHooks.Delete(session); recordWaitHooks.Delete(session) })
			}
			closed := make(chan error, 1)
			go func() { closed <- session.Close() }()
			var closeErr error
			returned := false
			if leg.held {
				timer := time.NewTimer(hangGuard(t))
				defer timer.Stop()
				select {
				case closeErr = <-closed:
					returned = true
					t.Errorf("FAIL %s: Close returned before go-sdk Wait's error was recorded", leg.name)
				case <-waiting:
				case <-timer.C:
					t.Errorf("FAIL %s: neither a return nor a wait before the hang guard ended", leg.name)
				}
				release()
			}
			if !returned {
				var ok bool
				closeErr, ok = within(t, leg.name+": Close", func() error { return <-closed })
				if !ok {
					return
				}
			}
			var typedErr *TypedError
			if !errors.As(closeErr, &typedErr) || !errors.Is(closeErr, ErrCancelled) || errors.Is(closeErr, ErrTransport) ||
				!errors.Is(closeErr, context.DeadlineExceeded) || typedErr.Msg != "connection terminated" || abortedChain(closeErr) {
				t.Errorf("FAIL %s: Close returned %v (chain %v); want today's ErrCancelled \"connection terminated\" wrapping context.DeadlineExceeded from go-sdk's DELETE bound, not the drain bound's", leg.name, closeErr, errorChain(closeErr))
			}
			if fired, stoodDown := report.get(); fired && !stoodDown {
				t.Errorf("FAIL %s: the drain bound aborted the close although the DELETE had started", leg.name)
			}
		})
	}
}

func errorChain(err error) []string {
	var chain []string
	for err != nil && len(chain) < 6 {
		chain = append(chain, err.Error())
		err = errors.Unwrap(err)
	}
	return chain
}
