package contracttest

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

// abortAfterFlush passes one flushed body write through, then aborts the
// connection: the response event has arrived, the stream's end has not. It is
// the GitHub run-3 reproduction of TestEraClientLegacyHTTP's failure (FA38).
//
// The abort happens only on the handler goroutine: at the next Write, or in
// abort once the proxy returns. httputil.ReverseProxy with FlushInterval -1
// also calls Flush from a timer goroutine, where a panic is never recovered
// and ends the test binary (GitHub run 5).
type abortAfterFlush struct {
	http.ResponseWriter

	mu      sync.Mutex
	wrote   bool
	flushed bool
}

func (w *abortAfterFlush) Write(body []byte) (int, error) {
	w.mu.Lock()
	cut := w.flushed
	w.wrote = w.wrote || len(body) != 0
	w.mu.Unlock()
	if cut {
		panic(http.ErrAbortHandler)
	}
	return w.ResponseWriter.Write(body)
}

func (w *abortAfterFlush) Flush() {
	_ = http.NewResponseController(w.ResponseWriter).Flush()
	w.mu.Lock()
	w.flushed = w.flushed || w.wrote
	w.mu.Unlock()
}

// abort cuts the connection if a body write was flushed. The handler calls it
// after the proxy returns, so a stream the upstream ended cleanly still ends
// in a cut.
func (w *abortAfterFlush) abort() {
	w.mu.Lock()
	cut := w.flushed
	w.mu.Unlock()
	if cut {
		panic(http.ErrAbortHandler)
	}
}

// postCut scripts how the front answers one matched POST (FA38).
type postCut string

const (
	// cutAfterResponse sends the request's response as one SSE event, then
	// aborts the connection.
	cutAfterResponse postCut = "sse-cut-after-response"
	// endAfterResponse sends the response as one SSE event, then ends cleanly.
	endAfterResponse postCut = "sse-eof-after-response"
	// cutBeforeResponse opens an SSE stream and aborts it with no event.
	cutBeforeResponse postCut = "sse-cut-before-response"
	// cutAfterPriming sends an SSE priming event with an ID, then aborts.
	cutAfterPriming postCut = "sse-cut-after-priming-id"
	// cutMidEvent sends part of the response event, then aborts.
	cutMidEvent postCut = "sse-cut-mid-event"
	// endBeforeResponse opens an SSE stream and ends it cleanly with no event.
	endBeforeResponse postCut = "sse-eof-before-response"
	// cutJSONBody answers application/json and aborts mid-body.
	cutJSONBody postCut = "json-cut-mid-body"
	// holdAfterResponse sends the response as one SSE event, then keeps the
	// stream open until the client ends the request.
	holdAfterResponse postCut = "sse-hold-after-response"
	// holdBeforeResponse opens an SSE stream and keeps it open, with no
	// event, until the client ends the request.
	holdBeforeResponse postCut = "sse-hold-before-response"
)

// postCutFront forwards to next, except that the first POST whose body
// contains match is answered as cut scripts. The cut request reaches next only
// when the script sends its response.
type postCutFront struct {
	next  http.Handler
	match string
	cut   postCut

	mu      sync.Mutex
	matched int
	ended   int
	gets    []string
}

func (f *postCutFront) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	if request.Method == http.MethodGet {
		f.mu.Lock()
		f.gets = append(f.gets, request.Header.Get("Last-Event-ID"))
		f.mu.Unlock()
	}
	var body []byte
	if request.Body != nil {
		body, _ = io.ReadAll(request.Body)
		request.Body = io.NopCloser(bytes.NewReader(body))
	}
	if request.Method != http.MethodPost || !bytes.Contains(body, []byte(f.match)) {
		f.next.ServeHTTP(writer, request)
		return
	}
	f.mu.Lock()
	f.matched++
	f.mu.Unlock()
	defer func() {
		f.mu.Lock()
		f.ended++
		f.mu.Unlock()
	}()
	switch f.cut {
	case cutAfterResponse, endAfterResponse, holdAfterResponse:
		recorder := httptest.NewRecorder()
		f.next.ServeHTTP(recorder, request)
		for key, values := range recorder.Header() {
			if key != "Content-Length" {
				writer.Header()[key] = values
			}
		}
		writer.Header().Set("Content-Type", "text/event-stream")
		writer.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintf(writer, "event: message\ndata: %s\n\n", responseJSON(recorder))
		_ = http.NewResponseController(writer).Flush()
		if f.cut == holdAfterResponse {
			<-request.Context().Done()
		}
		if f.cut == cutAfterResponse {
			panic(http.ErrAbortHandler)
		}
	case cutJSONBody:
		writer.Header().Set("Content-Type", "application/json")
		writer.Header().Set("Content-Length", "512")
		writer.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(writer, `{"jsonrpc":"2.0","id":`)
		_ = http.NewResponseController(writer).Flush()
		panic(http.ErrAbortHandler)
	default:
		writer.Header().Set("Content-Type", "text/event-stream")
		writer.WriteHeader(http.StatusOK)
		switch f.cut {
		case cutAfterPriming:
			_, _ = io.WriteString(writer, "id: 1\ndata:\n\n")
		case cutMidEvent:
			_, _ = io.WriteString(writer, "event: message\ndata: {\"jsonrpc\":\"2.0\",")
		}
		_ = http.NewResponseController(writer).Flush()
		if f.cut == holdBeforeResponse {
			<-request.Context().Done()
			return
		}
		if f.cut != endBeforeResponse {
			panic(http.ErrAbortHandler)
		}
	}
}

func (f *postCutFront) answered() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.ended
}

func (f *postCutFront) matches() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.matched
}

func (f *postCutFront) replays() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var replays []string
	for _, id := range f.gets {
		if id != "" {
			replays = append(replays, id)
		}
	}
	return replays
}

// responseJSON is the JSON-RPC message a recorded answer carries, whether the
// server sent it as JSON or as an SSE event.
func responseJSON(recorder *httptest.ResponseRecorder) string {
	body := recorder.Body.String()
	if !strings.HasPrefix(recorder.Header().Get("Content-Type"), "text/event-stream") {
		return strings.TrimSpace(body)
	}
	message := ""
	scanner := bufio.NewScanner(strings.NewReader(body))
	for scanner.Scan() {
		if data, ok := strings.CutPrefix(scanner.Text(), "data:"); ok && strings.TrimSpace(data) != "" {
			message = strings.TrimSpace(data)
		}
	}
	return message
}

// interrupted checks the typed transport interruption that a cut call fails
// with (FA38a).
func interrupted(t *testing.T, err error) {
	t.Helper()
	var typed *mcp.TypedError
	if err == nil || !errors.As(err, &typed) || !errors.Is(err, mcp.ErrTransport) || !errors.Is(err, transport.ErrInterrupted) {
		t.Errorf("FAIL cut call must fail with a typed transport interruption: %v", err)
	}
}

// survives checks that a session outlived a cut: Err is nil, a later call
// succeeds and Close succeeds.
func survives(t *testing.T, ctx context.Context, session *mcp.ClientSession, label string) {
	t.Helper()
	if err := session.Err(); err != nil {
		t.Errorf("FAIL %s ended the session: %v", label, err)
	}
	callEcho(t, ctx, session, "after-"+label)
	if err := session.Close(); err != nil {
		t.Errorf("FAIL close after %s: %v", label, err)
	}
}

// FA38: a legacy POST's SSE stream that ends, cleanly or by a cut, after its
// request's response arrived returns the result, and the session survives.
// The cut subcase is the GitHub run-3 reproduction of TestEraClientLegacyHTTP:
// tools/list's stream is cut just after its response, then echo and Close.
//
// The cut-initialize subcase cuts initialize's stream just after its response:
// GitHub run 4's TestEraProbeHTTPStatusNoFallback/307 failure, where connect
// ended with "connection terminated ([server/discover initialize GET])".
func TestClientLegacyPostStreamEndsAfterResponse(t *testing.T) {
	for name, cut := range map[string]string{"eof": "", "cut": `"tools/list"`, "cut-initialize": `"method":"initialize"`} {
		t.Run(name, func(t *testing.T) {
			// The peer starts (and may build) before the bounded context.
			proxy := proxyTo(t, startPeerHTTP(t))
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			listener := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				body, _ := io.ReadAll(request.Body)
				request.Body = io.NopCloser(bytes.NewReader(body))
				if cut != "" && request.Method == http.MethodPost && bytes.Contains(body, []byte(cut)) {
					cutter := &abortAfterFlush{ResponseWriter: writer}
					proxy.ServeHTTP(cutter, request)
					cutter.abort()
					return
				}
				proxy.ServeHTTP(writer, request)
			}))
			defer listener.Close()
			log := &httpLog{}
			session := connectLegacy(t, ctx, listener.URL+"/mcp", nil, log)
			if !hasTool(t, ctx, session, "echo") {
				t.Error("FAIL legacy tools/list lacks echo")
			}
			survives(t, ctx, session, "post-stream-"+name)
		})
	}
	// The stream stays open after the response, and the caller's context then
	// ends it: that end, too, follows the response.
	t.Run("cancelled", func(t *testing.T) {
		front, endpoint := startLegacyCutFront(t, holdAfterResponse)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		session := connectLegacy(t, ctx, endpoint, nil, &httpLog{})
		callCtx, callCancel := context.WithCancel(ctx)
		_, err := session.CallTool(callCtx, "echo", map[string]any{"msg": "cut-me"})
		callCancel()
		if err != nil {
			t.Errorf("FAIL call whose response arrived failed: %v", err)
		}
		if !waitFor(5*time.Second, func() bool { return front.answered() == 1 }) {
			t.Fatal("FAIL the held response stream did not end with the caller's context")
		}
		// The client sees the end of the stream shortly after the server does.
		if waitFor(500*time.Millisecond, func() bool { return session.Err() != nil }) {
			t.Errorf("FAIL the end of a response stream after its response failed the session: %v", session.Err())
		}
		survives(t, ctx, session, "post-stream-cancelled")
	})
}

// startLegacyCutFront puts a postCutFront before the legacy HTTP peer.
func startLegacyCutFront(t *testing.T, cut postCut) (*postCutFront, string) {
	t.Helper()
	front := &postCutFront{next: proxyTo(t, startPeerHTTP(t)), match: "cut-me", cut: cut}
	listener := httptest.NewServer(front)
	t.Cleanup(listener.Close)
	return front, listener.URL + "/mcp"
}

// legacyCutCall runs FA38a/FA38b on one cut: the cut call fails with a typed
// interruption and is not replayed, while an in-flight call, later calls and
// Close succeed.
func legacyCutCall(t *testing.T, cut postCut) {
	front, endpoint := startLegacyCutFront(t, cut)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	log := &httpLog{}
	session := connectLegacy(t, ctx, endpoint, nil, log)
	inFlight := make(chan error, 1)
	go func() {
		_, err := session.CallTool(ctx, "slow", map[string]any{"ms": 400})
		inFlight <- err
	}()
	time.Sleep(100 * time.Millisecond)
	_, err := session.CallTool(ctx, "echo", map[string]any{"msg": "cut-me"})
	interrupted(t, err)
	if err := <-inFlight; err != nil {
		t.Errorf("FAIL in-flight call failed by another call's cut: %v", err)
	}
	if n := front.matches(); n != 1 {
		t.Errorf("FAIL cut call sent %d times, want once (no replay, FA12)", n)
	}
	if replays := front.replays(); len(replays) != 0 {
		t.Errorf("FAIL cut POST stream resumed with Last-Event-ID %v (FA12)", replays)
	}
	survives(t, ctx, session, string(cut))
}

// FA38a: a legacy POST's SSE stream cut, or ended, before its request's
// response arrived fails only that call.
func TestClientLegacyPostStreamCutBeforeResponse(t *testing.T) {
	for _, cut := range []postCut{cutBeforeResponse, cutAfterPriming, cutMidEvent, endBeforeResponse} {
		t.Run(string(cut), func(t *testing.T) { legacyCutCall(t, cut) })
	}
}

// FA38b: a legacy POST answered application/json whose body is cut mid-body
// fails only that call.
func TestClientLegacyPostJSONBodyCut(t *testing.T) {
	legacyCutCall(t, cutJSONBody)
}

// FA38c: on a modern connection each request stands alone, so a cut fails
// only that request; one cut after its response returns the result.
func TestClientModernPostCutFailsOnlyThatCall(t *testing.T) {
	for _, cut := range []postCut{cutAfterResponse, endAfterResponse, cutBeforeResponse, cutAfterPriming, cutMidEvent, endBeforeResponse, cutJSONBody} {
		t.Run(string(cut), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			front := &postCutFront{next: libraryHTTPHandler(t, newEraServer(t, nil)), match: "cut-me", cut: cut}
			listener := httptest.NewServer(front)
			defer listener.Close()
			log := &httpLog{}
			session, err := newClient(t, nil).Connect(ctx, httpHandle(t, listener.URL, recordingClient(log)))
			if err != nil {
				t.Fatalf("FAIL modern connect: %v", err)
			}
			defer func() { _ = session.Close() }()
			if rpcs := log.rpcs(); len(rpcs) == 0 || rpcs[0] != "server/discover" || strings.Contains(strings.Join(rpcs, " "), "initialize") {
				t.Fatalf("FAIL connection is not modern: %v", rpcs)
			}
			_, err = session.CallTool(ctx, "echo", map[string]any{"msg": "cut-me"})
			switch cut {
			case cutAfterResponse, endAfterResponse:
				if err != nil {
					t.Errorf("FAIL call whose response arrived before the cut failed: %v", err)
				}
			default:
				interrupted(t, err)
			}
			if n := front.matches(); n != 1 {
				t.Errorf("FAIL cut call sent %d times, want once", n)
			}
			survives(t, ctx, session, string(cut))
		})
	}
}

// subscribable forwards to the legacy peer, whose initialize result it
// amends to offer resource subscriptions, so the library client sends
// Subscribe; the peer never sees one, because the front cuts each first.
func subscribable(t *testing.T, next http.Handler) http.Handler {
	t.Helper()
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		request.Body = io.NopCloser(bytes.NewReader(body))
		if request.Method != http.MethodPost || rpcMethod(body) != "initialize" {
			next.ServeHTTP(writer, request)
			return
		}
		recorder := httptest.NewRecorder()
		next.ServeHTTP(recorder, request)
		var reply map[string]any
		if err := json.Unmarshal([]byte(responseJSON(recorder)), &reply); err != nil {
			t.Errorf("FAIL legacy peer initialize reply: %v", err)
			http.Error(writer, "bad initialize reply", http.StatusBadGateway)
			return
		}
		result, _ := reply["result"].(map[string]any)
		capabilities, _ := result["capabilities"].(map[string]any)
		if capabilities == nil {
			t.Errorf("FAIL legacy peer initialize reply has no capabilities: %v", reply)
			http.Error(writer, "bad initialize reply", http.StatusBadGateway)
			return
		}
		capabilities["resources"] = map[string]any{"subscribe": true, "listChanged": true}
		amended, _ := json.Marshal(reply)
		for key, values := range recorder.Header() {
			if key != "Content-Length" && key != "Content-Type" {
				writer.Header()[key] = values
			}
		}
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(recorder.Code)
		_, _ = writer.Write(amended)
	})
}

// FA38e: every client operation classifies an FA38a or FA38b cut the same
// way, ErrTransport with an ErrInterrupted cause and never ErrToolCall,
// including Subscribe, Unsubscribe and the legacy Probe (ping). The session
// is legacy, with the go-sdk peer that the front presents as offering
// resource subscriptions.
func TestClientOperationsClassifyInterruption(t *testing.T) {
	operations := []struct {
		name  string
		match string
		run   func(context.Context, *mcp.ClientSession) error
	}{
		{"subscribe", `"resources/subscribe"`, func(ctx context.Context, session *mcp.ClientSession) error {
			return session.Subscribe(ctx, "file:///watched")
		}},
		{"unsubscribe", `"resources/unsubscribe"`, func(ctx context.Context, session *mcp.ClientSession) error {
			return session.Unsubscribe(ctx, "file:///watched")
		}},
		{"probe", `"ping"`, func(ctx context.Context, session *mcp.ClientSession) error {
			return session.Probe(ctx)
		}},
		{"list-tools", `"tools/list"`, func(ctx context.Context, session *mcp.ClientSession) error {
			_, err := session.ListTools(ctx)
			return err
		}},
	}
	for _, operation := range operations {
		for _, cut := range []postCut{cutBeforeResponse, cutJSONBody} {
			t.Run(operation.name+"/"+string(cut), func(t *testing.T) {
				// The peer starts (and may build) before the bounded context.
				front := &postCutFront{next: subscribable(t, proxyTo(t, startPeerHTTP(t))), match: operation.match, cut: cut}
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				listener := httptest.NewServer(front)
				// Registered before the session's own cleanup, so it runs after
				// Close has ended the GET stream.
				t.Cleanup(listener.Close)
				log := &httpLog{}
				session := connectLegacy(t, ctx, listener.URL+"/mcp", nil, log)
				if rpcs := log.rpcs(); !slices.Contains(rpcs, "initialize") {
					t.Fatalf("FAIL session is not legacy: %v", rpcs)
				}
				err := operation.run(ctx, session)
				interrupted(t, err)
				if errors.Is(err, mcp.ErrToolCall) {
					t.Errorf("FAIL %s cut classified as a tool error: %v", operation.name, err)
				}
				if n := front.matches(); n != 1 {
					t.Errorf("FAIL cut %s sent %d times, want once", operation.name, n)
				}
				survives(t, ctx, session, operation.name+"-"+string(cut))
			})
		}
	}
}

// slowLibraryServer is newEraServer with a slow tool that sleeps ms or until
// its call is cancelled.
func slowLibraryServer(t *testing.T) *mcp.Server {
	t.Helper()
	server := newEraServer(t, nil)
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "slow", Description: "sleep ms or until cancelled"},
		func(ctx context.Context, _ *mcp.ToolRequest, input slowInput) (*p.CallToolResult, slowOutput, error) {
			select {
			case <-time.After(time.Duration(input.MS) * time.Millisecond):
				return nil, slowOutput{Done: true}, nil
			case <-ctx.Done():
				return nil, slowOutput{}, ctx.Err()
			}
		}); err != nil {
		t.Fatal(err)
	}
	return server
}

// endedCall runs one slow call that ends before its response: by the caller's
// deadline, by the caller's explicit cancel, or by the application client's
// Timeout, before the response headers ("client-timeout") or during a held
// response stream ("stream-timeout", an echo of "cut-me" that a
// holdBeforeResponse front keeps open). The call returns that context's
// error, never an interruption, and the session survives: Err stays nil and a
// later call succeeds (FA38d).
func endedCall(t *testing.T, ctx context.Context, session *mcp.ClientSession, end string) {
	t.Helper()
	callCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	want := context.DeadlineExceeded
	switch end {
	case "deadline":
		callCtx, cancel = context.WithTimeout(ctx, 300*time.Millisecond)
		defer cancel()
	case "cancel":
		want = context.Canceled
		time.AfterFunc(300*time.Millisecond, cancel)
	}
	name, arguments := "slow", map[string]any{"ms": 10000}
	if end == "stream-timeout" {
		name, arguments = "echo", map[string]any{"msg": "cut-me"}
	}
	started := time.Now()
	_, err := session.CallTool(callCtx, name, arguments)
	if !errors.Is(err, want) || errors.Is(err, transport.ErrInterrupted) || errors.Is(err, mcp.ErrTransport) || errors.Is(err, mcp.ErrToolCall) {
		t.Errorf("FAIL %s: want the context's error %v, never an interruption: %v", end, want, err)
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Errorf("FAIL %s: the call outlived its context by %s", end, elapsed)
	}
	if waitFor(300*time.Millisecond, func() bool { return session.Err() != nil }) {
		t.Errorf("FAIL %s ended the session: %v", end, session.Err())
	}
	callEcho(t, ctx, session, "after-"+end)
}

// eraServer is the peer behind the test fronts: the legacy go-sdk peer, or a
// library server with the slow tool for a modern connection.
func eraServer(t *testing.T, era string) http.Handler {
	t.Helper()
	if era == "legacy" {
		return proxyTo(t, startPeerHTTP(t))
	}
	return libraryHTTPHandler(t, slowLibraryServer(t))
}

// connectEra connects through the application's client to endpoint and
// checks that the connection has the wanted era.
func connectEra(t *testing.T, ctx context.Context, era, endpoint string, client *http.Client, log *httpLog) *mcp.ClientSession {
	t.Helper()
	session, err := newClient(t, nil).Connect(ctx, httpHandle(t, endpoint, client))
	if err != nil {
		t.Fatalf("FAIL %s connect: %v", era, err)
	}
	t.Cleanup(func() { _ = session.Close() })
	if legacy := slices.Contains(log.rpcs(), "initialize"); legacy != (era == "legacy") {
		t.Fatalf("FAIL connection era is not %s: %v", era, log.rpcs())
	}
	return session
}

// FA38d: on both eras over HTTP, a call whose own context is cancelled or
// reaches its deadline before the response, including the application
// client's Timeout before the response headers or during the response
// stream, ends only that call. Later calls and Close succeed.
func TestClientCallDeadlineKeepsSession(t *testing.T) {
	for _, era := range []string{"legacy", "modern"} {
		for _, timeout := range []bool{false, true} {
			name := era
			if timeout {
				name += "/client-timeout"
			}
			t.Run(name, func(t *testing.T) {
				// The legacy peer starts (and may build) before the bounded
				// context.
				front := &postCutFront{next: eraServer(t, era), match: "cut-me", cut: holdBeforeResponse}
				listener := httptest.NewServer(front)
				t.Cleanup(listener.Close)
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				log := &httpLog{}
				client := recordingClient(log)
				ends := []string{"deadline", "cancel"}
				if timeout {
					client.Timeout, ends = time.Second, []string{"client-timeout", "stream-timeout"}
				}
				session := connectEra(t, ctx, era, listener.URL+"/mcp", client, log)
				for _, end := range ends {
					endedCall(t, ctx, session, end)
				}
				if err := session.Close(); err != nil {
					t.Errorf("FAIL close after ended calls: %v", err)
				}
			})
		}
	}
}

// cancelCounter forwards to next and records, as the server sees them, the
// IDs of the calls a test ends (slow, or an echo of "cut-me") and the request
// IDs that notifications/cancelled names.
type cancelCounter struct {
	next http.Handler

	mu      sync.Mutex
	ended   []string
	notices []string
}

func (c *cancelCounter) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	body, _ := io.ReadAll(request.Body)
	request.Body = io.NopCloser(bytes.NewReader(body))
	var message struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params struct {
			Name      string          `json:"name"`
			RequestID json.RawMessage `json:"requestId"`
		} `json:"params"`
	}
	if request.Method == http.MethodPost && json.Unmarshal(body, &message) == nil {
		c.mu.Lock()
		switch {
		case message.Method == "tools/call" && (message.Params.Name == "slow" || bytes.Contains(body, []byte("cut-me"))):
			c.ended = append(c.ended, string(message.ID))
		case message.Method == "notifications/cancelled":
			c.notices = append(c.notices, string(message.Params.RequestID))
		}
		c.mu.Unlock()
	}
	c.next.ServeHTTP(writer, request)
}

func (c *cancelCounter) seen() (ended, notices []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.ended), slices.Clone(c.notices)
}

// FA38d-1: on a legacy session the server gets exactly one
// notifications/cancelled for a call that ended before its response: the
// library's own for a Client.Timeout, before the response headers or during
// the response stream, and one, not two, for the caller's deadline or cancel.
// A modern connection gets no library-owned notice, so a Client.Timeout sends
// none; go-sdk's own notice for a caller's end is the only one.
func TestClientTimeoutSendsCancelOnce(t *testing.T) {
	for _, era := range []string{"legacy", "modern"} {
		for _, end := range []string{"client-timeout", "stream-timeout", "deadline", "cancel"} {
			t.Run(era+"/"+end, func(t *testing.T) {
				// The legacy peer starts (and may build) before the bounded
				// context.
				counter := &cancelCounter{next: &postCutFront{next: eraServer(t, era), match: "cut-me", cut: holdBeforeResponse}}
				listener := httptest.NewServer(counter)
				t.Cleanup(listener.Close)
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				log := &httpLog{}
				client := recordingClient(log)
				timeout := strings.HasSuffix(end, "-timeout")
				if timeout {
					client.Timeout = time.Second
				}
				session := connectEra(t, ctx, era, listener.URL+"/mcp", client, log)
				endedCall(t, ctx, session, end)
				want := 1
				if era == "modern" && timeout {
					want = 0
				}
				count := func() int { _, notices := counter.seen(); return len(notices) }
				if want > 0 && !waitFor(5*time.Second, func() bool { return count() >= want }) {
					t.Errorf("FAIL %s/%s: %d notifications/cancelled reached the server, want %d", era, end, count(), want)
				}
				if waitFor(time.Second, func() bool { return count() > want }) {
					t.Errorf("FAIL %s/%s: %d notifications/cancelled reached the server, want %d", era, end, count(), want)
				}
				ended, notices := counter.seen()
				for _, id := range notices {
					if len(ended) != 1 || id != ended[0] {
						t.Errorf("FAIL %s/%s: notifications/cancelled names %s, want the ended call %v", era, end, id, ended)
					}
				}
				if err := session.Close(); err != nil {
					t.Errorf("FAIL close after %s/%s: %v", era, end, err)
				}
			})
		}
	}
}
