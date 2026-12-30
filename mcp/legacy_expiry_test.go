package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/maccavelli/go-mcp-lib/internal/transporthandle"
	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// expiryFront stands in front of a library server on a legacy session. It
// holds every call of the "held" tool until the test says how to answer it,
// ends the GET stream on demand and answers every later GET 404, after which,
// as a server that has ended the session does, it answers new POSTs 404.
type expiryFront struct {
	inner   http.Handler
	endGet  chan struct{}
	arrived chan *heldPost

	gets    atomic.Int32
	gone    atomic.Bool
	posts   atomic.Int32
	deletes atomic.Int32
	// reopened closes at the first GET reopen, which is answered 404;
	// noticeNotFound answers the library's cancel notices 404 (0029 R65).
	reopened       chan struct{}
	reopenOnce     sync.Once
	noticeNotFound atomic.Bool
}

// heldPost is one held call: the test sends one of "serve", "error", "drop" or
// "404" on answer.
type heldPost struct {
	n      int
	answer chan string
}

func (f *expiryFront) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	switch request.Method {
	case http.MethodGet:
		if f.gets.Add(1) > 1 {
			f.gone.Store(true)
			f.reopenOnce.Do(func() { close(f.reopened) })
			http.Error(writer, "session not found", http.StatusNotFound)
			return
		}
		writer.Header().Set("Content-Type", "text/event-stream")
		writer.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(writer, "retry: 1\n\n")
		_ = http.NewResponseController(writer).Flush()
		select {
		case <-f.endGet:
		case <-request.Context().Done():
		}
	case http.MethodDelete:
		f.deletes.Add(1)
		f.inner.ServeHTTP(writer, request)
	default:
		f.servePost(writer, request)
	}
}

func (f *expiryFront) servePost(writer http.ResponseWriter, request *http.Request) {
	f.posts.Add(1)
	body, err := io.ReadAll(request.Body)
	if err != nil {
		panic(http.ErrAbortHandler)
	}
	request.Body = io.NopCloser(bytes.NewReader(body))
	var message struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params struct {
			Name      string `json:"name"`
			Arguments struct {
				N int `json:"n"`
			} `json:"arguments"`
		} `json:"params"`
	}
	_ = json.Unmarshal(body, &message)
	if message.Method == "notifications/cancelled" && f.noticeNotFound.Load() {
		http.Error(writer, "session not found", http.StatusNotFound)
		return
	}
	if message.Method != "tools/call" || message.Params.Name != "held" {
		if f.gone.Load() {
			http.Error(writer, "session not found", http.StatusNotFound)
			return
		}
		f.inner.ServeHTTP(writer, request)
		return
	}
	held := &heldPost{n: message.Params.Arguments.N, answer: make(chan string, 1)}
	f.arrived <- held
	select {
	case answer := <-held.answer:
		switch answer {
		case "serve":
			f.inner.ServeHTTP(writer, request)
		case "error":
			writer.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(writer, `{"jsonrpc":"2.0","id":%s,"error":{"code":-32000,"message":"front-error"}}`, message.ID)
		case "404":
			http.Error(writer, "session not found", http.StatusNotFound)
		default:
			panic(http.ErrAbortHandler)
		}
	case <-request.Context().Done():
		panic(http.ErrAbortHandler)
	}
}

// expiryCall is one held call in flight on the client.
type expiryCall struct {
	held    *heldPost
	cancel  context.CancelFunc
	outcome chan callOutcome
}

type expiryFixture struct {
	front   *expiryFront
	session *ClientSession
	calls   []*expiryCall
}

// startExpiry connects a legacy session through the front and starts n held
// calls, each already at the front.
func startExpiry(t *testing.T, n int) *expiryFixture {
	t.Helper()
	fixture := startHeld(t, n, []string{"2025-11-25"})
	if !fixture.session.legacy() {
		t.Fatal("FAIL the session negotiated a modern revision")
	}
	return fixture
}

// heldOptions vary startHeld: bubble is set by a test in a synctest bubble,
// which needs the front served over an in-memory network; configure adjusts the
// client before it connects.
type heldOptions struct {
	bubble    bool
	configure func(*Client)
}

// startHeld is startExpiry for a session of either era: versions seeds the
// client's era cache (none: a modern session).
func startHeld(t *testing.T, n int, versions []string, options ...heldOptions) *expiryFixture {
	t.Helper()
	var option heldOptions
	if len(options) > 0 {
		option = options[0]
	}
	if option.bubble {
		inBubble(t)
	}
	server := newTestServer(t)
	// Registered first, so it runs last: the server ends the sessions that no
	// DELETE ended, which a bubble requires.
	t.Cleanup(func() { _ = server.Shutdown(context.Background()) })
	if err := AddTool(server, &ToolRegistration{Name: "held"}, func(_ context.Context, _ *ToolRequest, arguments map[string]any) (*mcplib.CallToolResult, any, error) {
		return TextResult(fmt.Sprintf("done-%v", arguments["n"])), nil, nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := AddTool(server, &ToolRegistration{Name: "quick"}, func(context.Context, *ToolRequest, map[string]any) (*mcplib.CallToolResult, any, error) {
		return TextResult("quick"), nil, nil
	}); err != nil {
		t.Fatal(err)
	}
	handler, err := server.HTTPHandler(&HTTPServerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	front := &expiryFront{inner: handler, endGet: make(chan struct{}), arrived: make(chan *heldPost, n+1), reopened: make(chan struct{})}
	var endpoint string
	var clientOptions *transporthandle.HTTPClientOptions
	if option.bubble {
		memory := httptest.NewTestServer(t, front)
		clientOptions = &transporthandle.HTTPClientOptions{Client: memory.Client()}
		endpoint = "http://example.com"
	} else {
		listener := httptest.NewServer(front)
		t.Cleanup(listener.Close)
		endpoint = listener.URL
	}
	handle, err := transporthandle.HTTPClient(endpoint, clientOptions)
	if err != nil {
		t.Fatal(err)
	}
	client := legacyClient(t, versions, handle)
	if option.configure != nil {
		option.configure(client)
	}
	session, err := client.Connect(liveContext(t), handle)
	if err != nil {
		t.Fatalf("FAIL connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	fixture := &expiryFixture{front: front, session: session}
	for i := range n {
		// A caller with no deadline: only the test's own cancel, the session's
		// outcome or the cleanup ends the call, never a clock (0029 R66).
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		call := &expiryCall{cancel: cancel, outcome: make(chan callOutcome, 1)}
		go func() {
			result, err := session.CallTool(ctx, "held", map[string]any{"n": i})
			call.outcome <- callOutcome{result, err}
		}()
		fixture.calls = append(fixture.calls, call)
	}
	for range n {
		held, ok := within(t, "a held call at the front", func() *heldPost { return <-front.arrived })
		if !ok {
			t.FailNow()
		}
		fixture.calls[held.n].held = held
	}
	return fixture
}

// expire ends the GET stream and waits until the client has seen the 404.
func (f *expiryFixture) expire(t *testing.T) {
	t.Helper()
	close(f.front.endGet)
	if !awaitSignal(t, "the client to see the reopen's 404", f.session.failure.Expiring()) {
		t.FailNow()
	}
}

func (f *expiryFixture) outcome(t *testing.T, i int) callOutcome {
	t.Helper()
	outcome, ok := within(t, fmt.Sprintf("held call %d's outcome", i), func() callOutcome { return <-f.calls[i].outcome })
	if !ok {
		t.FailNow()
	}
	return outcome
}

// serve releases call i to the server and expects its result.
func (f *expiryFixture) serve(t *testing.T, i int) {
	t.Helper()
	f.calls[i].held.answer <- "serve"
	f.delivered(t, i)
}

func (f *expiryFixture) delivered(t *testing.T, i int) {
	t.Helper()
	outcome := f.outcome(t, i)
	if outcome.err != nil || textOf(outcome.result) != fmt.Sprintf("done-%d", i) {
		t.Errorf("FAIL in-flight call %d: got %q, %v; want its result", i, textOf(outcome.result), outcome.err)
	}
}

// ended expects the session to fail as expired and no DELETE to be sent.
func (f *expiryFixture) ended(t *testing.T) {
	t.Helper()
	err, ok := within(t, "the expired session's end", func() error { return f.session.Wait(liveContext(t)) })
	if ok && (!errors.Is(err, ErrTransport) || !errors.Is(err, sdk.ErrSessionMissing)) {
		t.Errorf("FAIL session end: %v; want ErrTransport wrapping the missing session", err)
	}
	_ = f.session.Close()
	if n := f.front.deletes.Load(); n != 0 {
		t.Errorf("FAIL %d DELETEs sent for an expired session", n)
	}
}

// endedWith is ended, and the session's error names the 404 that came first.
func (f *expiryFixture) endedWith(t *testing.T, first string) {
	t.Helper()
	f.ended(t)
	if err := f.session.Err(); !strings.Contains(fmt.Sprint(errorChain(err)), first) {
		t.Errorf("FAIL session error: %v; want the first 404's, %q", errorChain(err), first)
	}
}

// refusesNew expects a new call to be refused as expired with nothing sent.
func (f *expiryFixture) refusesNew(t *testing.T) {
	t.Helper()
	posts := f.front.posts.Load()
	err, ok := within(t, "a new call after the 404", func() error {
		_, err := f.session.CallTool(liveContext(t), "quick", nil)
		return err
	})
	if ok {
		refusedAsExpired(t, "new call", err)
	}
	if n := f.front.posts.Load(); n != posts {
		t.Errorf("FAIL %d POSTs sent for an operation after the 404", n-posts)
	}
}

func refusedAsExpired(t *testing.T, what string, err error) {
	t.Helper()
	if !errors.Is(err, ErrTransport) || !errors.Is(err, sdk.ErrSessionMissing) {
		t.Errorf("FAIL %s after the 404: %v; want ErrTransport wrapping the missing session", what, err)
	}
}

// testExpiryCloseDuringDrain runs in a bubble: the drain bound passes in the
// bubble's time, with the client and the server on an in-memory network.
func testExpiryCloseDuringDrain(t *testing.T) {
	f := startHeld(t, 2, []string{"2025-11-25"}, heldOptions{bubble: true})
	if !f.session.legacy() {
		t.Fatal("FAIL the session negotiated a modern revision")
	}
	f.expire(t)
	f.serve(t, 0)
	f.session.drainBound = injectedBound
	start := time.Now()
	if err, ok := within(t, "Close with a call that never ends", f.session.Close); ok {
		expectBoundAbort(t, "close during the drain", err)
	}
	if elapsed := time.Since(start); elapsed != injectedBound {
		t.Errorf("FAIL Close during the drain took %s; want the injected bound, %s", elapsed, injectedBound)
	}
	endedByClose(t, "held call after Close", f.outcome(t, 1).err)
	if n := f.front.deletes.Load(); n != 0 {
		t.Errorf("FAIL %d DELETEs sent for an expired session", n)
	}
}

// 0029 R64 (FA37b as amended): a legacy session whose GET reopen is answered
// 404 admits no new operation, lets those in flight finish with their own
// outcome and then fails.
func TestLegacySessionExpiryLetsInFlightFinish(t *testing.T) {
	// ok: in-flight results are delivered; a new call, probe and notification
	// are refused and send nothing.
	t.Run("ok", func(t *testing.T) {
		t.Parallel()
		f := startExpiry(t, 3)
		f.expire(t)
		posts := f.front.posts.Load()
		err, ok := within(t, "a new call after the 404", func() error {
			_, err := f.session.CallTool(liveContext(t), "quick", nil)
			return err
		})
		if ok {
			refusedAsExpired(t, "new call", err)
		}
		if err, ok := within(t, "a probe after the 404", func() error { return f.session.Probe(liveContext(t)) }); ok {
			refusedAsExpired(t, "probe", err)
		}
		if err, ok := within(t, "a notification after the 404", func() error {
			return f.session.NotifyProgress(liveContext(t), &mcplib.ProgressNotificationParams{ProgressToken: "p", Progress: 1})
		}); ok {
			refusedAsExpired(t, "notification", err)
		}
		if n := f.front.posts.Load(); n != posts {
			t.Errorf("FAIL %d POSTs sent for operations after the 404", n-posts)
		}
		for i := range f.calls {
			f.serve(t, i)
		}
		f.ended(t)
	})
	// error-reply, post-dropped, post-404: an in-flight call that fails keeps
	// its own outcome, first or last, and the others are delivered.
	for _, test := range []struct {
		name, answer string
		check        func(t *testing.T, err error)
	}{
		{"error-reply", "error", func(t *testing.T, err error) {
			if err == nil || !strings.Contains(fmt.Sprint(errorChain(err)), "front-error") || errors.Is(err, sdk.ErrSessionMissing) {
				t.Errorf("FAIL error reply: %v; want the server's error", errorChain(err))
			}
		}},
		{"post-dropped", "drop", func(t *testing.T, err error) {
			if !errors.Is(err, ErrTransport) || !errors.Is(err, transporthandle.ErrInterrupted) || errors.Is(err, sdk.ErrSessionMissing) {
				t.Errorf("FAIL dropped POST: %v; want its own interruption", errorChain(err))
			}
		}},
		{"post-404", "404", func(t *testing.T, err error) {
			if !errors.Is(err, sdk.ErrSessionMissing) {
				t.Errorf("FAIL POST answered 404: %v; want the missing session", errorChain(err))
			}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			f := startExpiry(t, 3)
			f.expire(t)
			f.calls[0].held.answer <- test.answer
			test.check(t, f.outcome(t, 0).err)
			f.serve(t, 1)
			f.calls[2].held.answer <- test.answer
			test.check(t, f.outcome(t, 2).err)
			f.ended(t)
		})
	}
	// cancel: a cancelled in-flight call ends alone; a POST that never ends is
	// bounded by its caller's context, and the session then fails.
	t.Run("cancel", func(t *testing.T) {
		t.Parallel()
		f := startExpiry(t, 3)
		f.expire(t)
		f.calls[0].cancel()
		if err := f.outcome(t, 0).err; !errors.Is(err, ErrCancelled) || !errors.Is(err, context.Canceled) {
			t.Errorf("FAIL cancelled call: %v; want ErrCancelled", errorChain(err))
		}
		f.serve(t, 1)
		f.calls[2].cancel()
		if err := f.outcome(t, 2).err; !errors.Is(err, ErrCancelled) || !errors.Is(err, context.Canceled) {
			t.Errorf("FAIL last cancelled call: %v; want ErrCancelled", errorChain(err))
		}
		f.ended(t)
	})
	// close: Close during the drain wins (R66): a call finished before it is
	// delivered; one whose POST still awaits its headers at Close's bound ends
	// with the session's closed error, its own context untouched.
	t.Run("close", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, testExpiryCloseDuringDrain)
	})
	// post-404-first (R65): a call's POST answered 404 before any other 404
	// starts the expiry; the GET stream is still open, so the transport ends
	// the session once the others have finished, one with its own error.
	t.Run("post-404-first", func(t *testing.T) {
		t.Parallel()
		f := startExpiry(t, 3)
		f.calls[0].held.answer <- "404"
		if err := f.outcome(t, 0).err; !errors.Is(err, sdk.ErrSessionMissing) {
			t.Errorf("FAIL first POST answered 404: %v; want the missing session", errorChain(err))
		}
		if !awaitSignal(t, "the expiry after the POST's 404", f.session.failure.Expiring()) {
			t.FailNow()
		}
		f.refusesNew(t)
		f.calls[1].held.answer <- "error"
		if err := f.outcome(t, 1).err; err == nil || !strings.Contains(fmt.Sprint(errorChain(err)), "front-error") {
			t.Errorf("FAIL error reply after the POST's 404: %v; want the server's error", errorChain(err))
		}
		f.serve(t, 2)
		f.endedWith(t, "a request was answered HTTP 404")
		if n := f.front.gets.Load(); n != 1 {
			t.Errorf("FAIL %d GETs: the session's end waited for a reopen", n)
		}
	})
	// notice-404 (R65): the library's cancel notice answered 404 first.
	t.Run("notice-404", func(t *testing.T) {
		t.Parallel()
		f := startExpiry(t, 3)
		f.front.noticeNotFound.Store(true)
		f.calls[0].cancel()
		if err := f.outcome(t, 0).err; !errors.Is(err, ErrCancelled) {
			t.Errorf("FAIL cancelled call: %v; want ErrCancelled", errorChain(err))
		}
		if !awaitSignal(t, "the expiry after the notice's 404", f.session.failure.Expiring()) {
			t.FailNow()
		}
		f.refusesNew(t)
		f.serve(t, 1)
		f.serve(t, 2)
		f.endedWith(t, "cancel notice was answered HTTP 404")
	})
	// post-404-then-reopen (R65): one expiry; the first 404's error is kept.
	t.Run("post-404-then-reopen", func(t *testing.T) {
		t.Parallel()
		f := startExpiry(t, 3)
		f.calls[0].held.answer <- "404"
		if err := f.outcome(t, 0).err; !errors.Is(err, sdk.ErrSessionMissing) {
			t.Errorf("FAIL first POST answered 404: %v; want the missing session", errorChain(err))
		}
		close(f.front.endGet)
		if !awaitSignal(t, "the GET reopen's 404", f.front.reopened) {
			t.FailNow()
		}
		f.serve(t, 1)
		f.serve(t, 2)
		f.endedWith(t, "a request was answered HTTP 404")
	})
	// concurrent: many calls finish while new ones arrive.
	t.Run("concurrent", func(t *testing.T) {
		t.Parallel()
		const n = 16
		f := startExpiry(t, n)
		f.expire(t)
		var group sync.WaitGroup
		refused := make([]error, n)
		for i := range n {
			group.Add(2)
			go func() {
				defer group.Done()
				f.calls[i].held.answer <- "serve"
			}()
			go func() {
				defer group.Done()
				_, refused[i] = f.session.CallTool(liveContext(t), "quick", nil)
			}()
		}
		for i := range n {
			f.delivered(t, i)
		}
		if _, ok := within(t, "the refused calls", func() bool { group.Wait(); return true }); !ok {
			return
		}
		for _, err := range refused {
			refusedAsExpired(t, "concurrent new call", err)
		}
		f.ended(t)
	})
}
