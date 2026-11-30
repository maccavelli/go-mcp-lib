package recall_test

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/maccavelli/go-mcp-lib/fleet/recall"
	"github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

// hangGuard bounds a wait by the test deadline; it never budgets behavior.
func hangGuard(t *testing.T) context.Context {
	t.Helper()
	end, ok := t.Deadline()
	if !ok {
		end = time.Now().Add(2 * time.Minute)
	}
	ctx, cancel := context.WithDeadline(t.Context(), end.Add(-2*time.Second))
	t.Cleanup(cancel)
	return ctx
}

// reply is what one recall-shaped tool answers.
type reply struct {
	structured string // raw structuredContent; empty means absent
	text       string
	isError    bool
	empty      bool
}

// recallServer is an in-process library server shaped like mcp-server-recall:
// its tools answer structuredContent {"summary": ..., "data": ...}.
type recallServer struct {
	mu       sync.Mutex
	replies  map[string]reply
	received map[string][]map[string]any
}

func newRecallServer(t *testing.T, name string) (*recallServer, *mcp.Server) {
	t.Helper()
	shape := &recallServer{replies: map[string]reply{}, received: map[string][]map[string]any{}}
	server, err := mcp.NewServer(&mcp.ServerOptions{Implementation: &p.Implementation{Name: name, Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"get", "list", "search", "save_to_recall", "get_metrics", "custom"} {
		if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: tool, Description: tool, InputSchema: map[string]any{"type": "object"}},
			func(_ context.Context, _ *mcp.ToolRequest, args map[string]any) (*p.CallToolResult, any, error) {
				shape.mu.Lock()
				shape.received[tool] = append(shape.received[tool], args)
				answer, ok := shape.replies[tool]
				shape.mu.Unlock()
				if !ok {
					answer = reply{structured: `{"summary":"` + tool + ` ok","data":{"tool":"` + tool + `","server":"` + name + `"}}`}
				}
				return answer.result(t), nil, nil
			}); err != nil {
			t.Fatal(err)
		}
	}
	return shape, server
}

func (r reply) result(t *testing.T) *p.CallToolResult {
	result := &p.CallToolResult{ResultType: "complete", Content: []p.ContentBlock{}}
	if r.text != "" {
		block, err := p.ContentBlockFromTextContent(p.TextContent{Type: "text", Text: r.text})
		if err != nil {
			t.Error(err)
		}
		result.Content = append(result.Content, block)
	}
	if r.structured != "" {
		result.StructuredContent = p.Present(jsontext.Value(r.structured))
	}
	if r.isError {
		result.IsError = p.Present(true)
	}
	return result
}

func (r *recallServer) set(tool string, answer reply) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.replies[tool] = answer
}

func (r *recallServer) last(t *testing.T, tool string) map[string]any {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	calls := r.received[tool]
	if len(calls) == 0 {
		t.Fatalf("FAIL %s never received", tool)
	}
	return calls[len(calls)-1]
}

// switchHandler swaps what one origin serves: a restart or an outage.
type switchHandler struct {
	mu   sync.Mutex
	next http.Handler
}

func (s *switchHandler) set(next http.Handler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next = next
}

func (s *switchHandler) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	s.mu.Lock()
	next := s.next
	s.mu.Unlock()
	next.ServeHTTP(writer, request)
}

var unavailable = http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
	http.Error(writer, "restarting", http.StatusServiceUnavailable)
})

func handlerFor(t *testing.T, server *mcp.Server) http.Handler {
	t.Helper()
	handler, err := server.HTTPHandler(nil)
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

func serveHTTP(t *testing.T, handler http.Handler) string {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server.URL + "/mcp"
}

func newClient(t *testing.T, endpoint string, adjust func(*recall.Options)) *recall.Client {
	t.Helper()
	options := recall.Options{Endpoint: endpoint, Name: "fleet-test", MinBackoff: 10 * time.Millisecond, MaxBackoff: 50 * time.Millisecond}
	if adjust != nil {
		adjust(&options)
	}
	client, err := recall.New(options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

// run starts the reconnect loop and waits for its first session.
func run(t *testing.T, client *recall.Client) <-chan error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- client.Run(t.Context()) }()
	if err := client.WaitReady(hangGuard(t)); err != nil {
		t.Fatalf("FAIL client never ready: %v", err)
	}
	return done
}

func members(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var value map[string]any
	if err := json.Unmarshal(body, &value); err != nil {
		t.Fatalf("FAIL result %q is not an object: %v", body, err)
	}
	return value
}

func TestNewValidation(t *testing.T) {
	for name, options := range map[string]recall.Options{
		"empty-endpoint":   {Name: "n"},
		"relative":         {Endpoint: "/mcp", Name: "n"},
		"scheme":           {Endpoint: "ftp://host/mcp", Name: "n"},
		"userinfo":         {Endpoint: "http://user:pw@host/mcp", Name: "n"},
		"empty-name":       {Endpoint: "http://host/mcp"},
		"negative-backoff": {Endpoint: "http://host/mcp", Name: "n", MinBackoff: -1},
		"inverted-backoff": {Endpoint: "http://host/mcp", Name: "n", MinBackoff: time.Second, MaxBackoff: time.Millisecond},
	} {
		if _, err := recall.New(options); err == nil {
			t.Errorf("FAIL %s accepted", name)
		}
	}
	if _, err := recall.New(recall.Options{Endpoint: "http://127.0.0.1:1/mcp", Name: "n"}); err != nil {
		t.Errorf("FAIL defaults rejected: %v", err)
	}
}

func TestModernServerCalls(t *testing.T) {
	shape, server := newRecallServer(t, "modern")
	shape.set("get_metrics", reply{structured: `{"summary":"metrics","data":{"records":9007199254740993,"ratio":0.12345678901234567890}}`})
	client := newClient(t, serveHTTP(t, handlerFor(t, server)), nil)
	run(t, client)
	if !client.Ready() {
		t.Fatal("FAIL not ready after WaitReady")
	}
	ctx := hangGuard(t)
	for name, call := range map[string]func() ([]byte, error){
		"get":    func() ([]byte, error) { return client.Get(ctx, recall.Args{"key": "k1", "namespace": "sessions"}) },
		"list":   func() ([]byte, error) { return client.List(ctx, recall.Args{"namespace": "sessions", "limit": 20}) },
		"search": func() ([]byte, error) { return client.Search(ctx, recall.Args{"query": "q", "namespace": "standards"}) },
		"custom": func() ([]byte, error) { return client.Call(ctx, "custom", nil) },
	} {
		body, err := call()
		if err != nil {
			t.Fatalf("FAIL %s: %v", name, err)
		}
		if got := members(t, body); got["tool"] != name || got["server"] != "modern" {
			t.Errorf("FAIL %s returned %s, want its structuredContent.data", name, body)
		}
	}
	if got := shape.last(t, "get"); got["key"] != "k1" || got["namespace"] != "sessions" {
		t.Errorf("FAIL get arguments %v", got)
	}
	body, err := client.Metrics(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// The recall client adds no decoding of its own: data is byte for byte
	// the member of the structuredContent the library client delivered.
	// (End-to-end number exactness is the core's FA25.)
	if want := coreData(t, endpointOf(t, server), "get_metrics"); string(body) != want {
		t.Errorf("FAIL metrics data %s, want the delivered member %s", body, want)
	}
}

func endpointOf(t *testing.T, server *mcp.Server) string {
	t.Helper()
	return serveHTTP(t, handlerFor(t, server))
}

// coreData calls tool with a plain library client and returns the raw data
// member of the structuredContent it delivers.
func coreData(t *testing.T, endpoint, tool string) string {
	t.Helper()
	client, err := mcp.NewClient(&mcp.ClientOptions{Implementation: &p.Implementation{Name: "core", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	handle, err := transport.HTTPClient(endpoint, nil)
	if err != nil {
		t.Fatal(err)
	}
	session, err := client.Connect(hangGuard(t), handle)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()
	result, err := session.CallTool(hangGuard(t), tool, nil)
	if err != nil {
		t.Fatal(err)
	}
	structured, ok := result.StructuredContent.Get()
	if !ok {
		t.Fatalf("FAIL %s delivered no structuredContent", tool)
	}
	var fields map[string]jsontext.Value
	if err := json.Unmarshal(structured, &fields); err != nil {
		t.Fatal(err)
	}
	return string(fields["data"])
}

func TestResultExtraction(t *testing.T) {
	shape, server := newRecallServer(t, "shapes")
	client := newClient(t, serveHTTP(t, handlerFor(t, server)), nil)
	run(t, client)
	ctx := hangGuard(t)
	cases := []struct {
		name  string
		reply reply
		want  string
		err   func(error) bool
	}{
		{"whole-object", reply{structured: `{"count":2,"entries":[]}`}, `{"count":2,"entries":[]}`, nil},
		{"data-null", reply{structured: `{"summary":"s","data":null}`}, `null`, nil},
		{"array", reply{structured: `[1,2]`}, `[1,2]`, nil},
		{"text-fallback", reply{text: `{"from":"text"}`}, `{"from":"text"}`, nil},
		{"structured-wins", reply{structured: `{"data":{"a":1}}`, text: "ignored"}, `{"a":1}`, nil},
		{"tool-error", reply{isError: true, text: "namespace not authorized"}, "", func(err error) bool {
			var tool *recall.ToolError
			return errors.As(err, &tool) && tool.Tool == "custom" && tool.Message == "namespace not authorized"
		}},
		{"tool-error-silent", reply{isError: true}, "", func(err error) bool {
			var tool *recall.ToolError
			return errors.As(err, &tool) && tool.Message == "unknown error"
		}},
		{"no-content", reply{empty: true}, "", func(err error) bool { return errors.Is(err, recall.ErrNoContent) }},
	}
	for _, test := range cases {
		shape.set("custom", test.reply)
		body, err := client.Call(ctx, "custom", recall.Args{"case": test.name})
		if test.err != nil {
			if err == nil || !test.err(err) {
				t.Errorf("FAIL %s: error %v, body %s", test.name, err, body)
			}
			continue
		}
		if err != nil || string(body) != test.want {
			t.Errorf("FAIL %s: %s, %v; want %s", test.name, body, err, test.want)
		}
	}
	long := strings.Repeat("x", 4096)
	shape.set("custom", reply{isError: true, text: long})
	_, err := client.Call(ctx, "custom", nil)
	var tool *recall.ToolError
	if !errors.As(err, &tool) || len(tool.Error()) > 1200 {
		t.Errorf("FAIL tool error text unbounded: %d bytes", len(tool.Error()))
	}
}

// A JSON-RPC error reply from a live recall is the caller's failure, not a
// lost session: the client stays connected.
func TestErrorReplyKeepsSession(t *testing.T) {
	_, server := newRecallServer(t, "live")
	client := newClient(t, serveHTTP(t, handlerFor(t, server)), nil)
	run(t, client)
	_, err := client.Call(hangGuard(t), "no_such_tool", nil)
	if err == nil || errors.Is(err, recall.ErrUnavailable) {
		t.Fatalf("FAIL unknown tool: %v", err)
	}
	if !client.Ready() {
		t.Error("FAIL session withdrawn after a server error reply")
	}
	if _, err := client.Get(hangGuard(t), nil); err != nil {
		t.Errorf("FAIL next call after an error reply: %v", err)
	}
}

func TestSave(t *testing.T) {
	shape, server := newRecallServer(t, "save")
	client := newClient(t, serveHTTP(t, handlerFor(t, server)), nil)
	run(t, client)
	ctx := hangGuard(t)
	if err := client.Save(ctx, recall.Record{SessionID: "s-1", State: map[string]any{"stage": "plan", "n": 3}}); err != nil {
		t.Fatal(err)
	}
	got := shape.last(t, "save_to_recall")
	want := map[string]any{"server_id": "fleet-test", "project_id": "global", "outcome": "saved", "session_id": "s-1"}
	for key, value := range want {
		if got[key] != value {
			t.Errorf("FAIL %s = %v, want %v", key, got[key], value)
		}
	}
	if state, _ := got["state_data"].(string); state != `{"n":3,"stage":"plan"}` && state != `{"stage":"plan","n":3}` {
		t.Errorf("FAIL state_data %q is not the JSON-encoded state", got["state_data"])
	}
	for _, absent := range []string{"namespace", "key", "category", "model", "token_spend", "trace_context"} {
		if _, ok := got[absent]; ok {
			t.Errorf("FAIL empty optional %s sent", absent)
		}
	}
	full := recall.Record{ServerID: "magictools", ProjectID: "/p", Outcome: "approved", Namespace: "server_status", Key: "k",
		Category: "c", Model: "m", TraceContext: "tc", TokenSpend: 7}
	if err := client.Save(ctx, full); err != nil {
		t.Fatal(err)
	}
	got = shape.last(t, "save_to_recall")
	for key, value := range map[string]any{"server_id": "magictools", "project_id": "/p", "outcome": "approved", "namespace": "server_status",
		"key": "k", "category": "c", "model": "m", "trace_context": "tc", "state_data": "{}"} {
		if got[key] != value {
			t.Errorf("FAIL full record %s = %v, want %v", key, got[key], value)
		}
	}
	if fmt.Sprint(got["token_spend"]) != "7" {
		t.Errorf("FAIL token_spend %v", got["token_spend"])
	}
	if _, ok := got["session_id"]; ok {
		t.Error("FAIL absent session_id invented")
	}
	if err := client.Save(ctx, recall.Record{State: func() {}}); err == nil {
		t.Error("FAIL unencodable state accepted")
	}
	shape.set("save_to_recall", reply{isError: true, text: "StateData exceeds maximum"})
	var tool *recall.ToolError
	if err := client.Save(ctx, recall.Record{}); !errors.As(err, &tool) {
		t.Errorf("FAIL save tool error not surfaced: %v", err)
	}
}

func TestCallBeforeReady(t *testing.T) {
	client := newClient(t, "http://127.0.0.1:1/mcp", nil)
	if client.Ready() {
		t.Error("FAIL ready before Run")
	}
	if _, err := client.Get(hangGuard(t), nil); !errors.Is(err, recall.ErrUnavailable) {
		t.Errorf("FAIL call before connect: %v", err)
	}
	if err := client.Save(hangGuard(t), recall.Record{}); !errors.Is(err, recall.ErrUnavailable) {
		t.Errorf("FAIL save before connect: %v", err)
	}
}

// closedEndpoint is an address with nothing listening.
func closedEndpoint(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	return "http://" + address + "/mcp"
}

func TestWaitReady(t *testing.T) {
	client := newClient(t, closedEndpoint(t), nil)
	done := make(chan error, 1)
	go func() { done <- client.Run(t.Context()) }()
	ctx, cancel := context.WithCancel(hangGuard(t))
	cancel()
	if err := client.WaitReady(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("FAIL wait on an unreachable server: %v", err)
	}
	wait, stop := context.WithTimeout(hangGuard(t), 100*time.Millisecond)
	defer stop()
	if err := client.WaitReady(wait); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("FAIL bounded wait: %v", err)
	}
	waiting := make(chan error, 1)
	go func() { waiting <- client.WaitReady(hangGuard(t)) }()
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-waiting:
		if !errors.Is(err, recall.ErrClosed) {
			t.Errorf("FAIL wait across Close: %v", err)
		}
	case <-hangGuard(t).Done():
		t.Fatal("FAIL WaitReady outlived Close")
	}
	select {
	case err := <-done:
		if !errors.Is(err, recall.ErrClosed) {
			t.Errorf("FAIL Run after Close: %v", err)
		}
	case <-hangGuard(t).Done():
		t.Fatal("FAIL Run outlived Close")
	}
	if err := client.WaitReady(hangGuard(t)); !errors.Is(err, recall.ErrClosed) {
		t.Errorf("FAIL wait after Close: %v", err)
	}
}

func TestReconnect(t *testing.T) {
	_, first := newRecallServer(t, "first")
	_, second := newRecallServer(t, "second")
	origin := &switchHandler{next: handlerFor(t, first)}
	var attempts atomic.Int64
	counting := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		attempts.Add(1)
		origin.ServeHTTP(writer, request)
	})
	client := newClient(t, serveHTTP(t, counting), nil)
	done := run(t, client)
	ctx := hangGuard(t)
	body, err := client.Get(ctx, nil)
	if err != nil || members(t, body)["server"] != "first" {
		t.Fatalf("FAIL first server: %s %v", body, err)
	}
	origin.set(unavailable)
	if _, err := client.Get(ctx, nil); err == nil {
		t.Fatal("FAIL call during the outage succeeded")
	}
	if client.Ready() {
		t.Error("FAIL session still offered after it failed")
	}
	if _, err := client.Get(ctx, nil); !errors.Is(err, recall.ErrUnavailable) {
		t.Errorf("FAIL call while reconnecting: %v", err)
	}
	// The loop keeps retrying, with backoff, while the outage lasts.
	before := attempts.Load()
	for attempts.Load() < before+3 {
		select {
		case <-ctx.Done():
			t.Fatal("FAIL no reconnect attempts during the outage")
		case <-time.After(5 * time.Millisecond):
		}
	}
	origin.set(handlerFor(t, second))
	if err := client.WaitReady(ctx); err != nil {
		t.Fatalf("FAIL never reconnected: %v", err)
	}
	body, err = client.Get(ctx, nil)
	if err != nil || members(t, body)["server"] != "second" {
		t.Fatalf("FAIL after reconnect: %s %v", body, err)
	}
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, recall.ErrClosed) {
		t.Errorf("FAIL Run result after Close: %v", err)
	}
}

func TestBackoff(t *testing.T) {
	options := recall.Options{MinBackoff: 100 * time.Millisecond, MaxBackoff: time.Second}
	want := []time.Duration{100, 200, 400, 800, 1000, 1000}
	delay := time.Duration(0)
	for step, expected := range want {
		delay = recall.NextBackoff(delay, options)
		if delay != expected*time.Millisecond {
			t.Errorf("FAIL step %d: %v, want %v", step, delay, expected*time.Millisecond)
		}
	}
	defaults := recall.NextBackoff(0, recall.Options{})
	if defaults != recall.DefaultMinBackoff || recall.NextBackoff(time.Hour, recall.Options{}) != recall.DefaultMaxBackoff {
		t.Errorf("FAIL default bounds: %v", defaults)
	}
}

// failingCalls passes every request to next except tools/call while a failure
// mode is set: "plain" answers a plain 503 (recall restarting), "jsonrpc" a
// 503 whose body is a JSON-RPC error response for that call.
type failingCalls struct {
	next http.Handler
	mode atomic.Value
}

func (f *failingCalls) set(mode string) { f.mode.Store(mode) }

func (f *failingCalls) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	mode, _ := f.mode.Load().(string)
	if mode == "" || request.Method != http.MethodPost {
		f.next.ServeHTTP(writer, request)
		return
	}
	body, err := io.ReadAll(request.Body)
	if err != nil {
		http.Error(writer, "unreadable", http.StatusBadRequest)
		return
	}
	var message struct {
		ID     jsontext.Value `json:"id"`
		Method string         `json:"method"`
	}
	_ = json.Unmarshal(body, &message)
	if message.Method != "tools/call" {
		request.Body = io.NopCloser(bytes.NewReader(body))
		f.next.ServeHTTP(writer, request)
		return
	}
	if mode == "jsonrpc" {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusServiceUnavailable)
		_, _ = fmt.Fprintf(writer, `{"jsonrpc":"2.0","id":%s,"error":{"code":-32001,"message":"recall busy"}}`, message.ID)
		return
	}
	http.Error(writer, "restarting", http.StatusServiceUnavailable)
}

// N3 (0016 cross-phase review): a server that accepts connections and then
// fails every call is reconnected with growing delays; the delay returns to
// MinBackoff only after a session answered a call. The delays are observed
// through the sleep seam, never by sleeping.
func TestBackoffResetsOnlyAfterServedCall(t *testing.T) {
	_, server := newRecallServer(t, "flaky")
	origin := &failingCalls{next: handlerFor(t, server)}
	origin.set("plain")
	client := newClient(t, serveHTTP(t, origin), func(options *recall.Options) {
		options.MinBackoff, options.MaxBackoff = 10*time.Millisecond, time.Second
	})
	delays := make(chan time.Duration, 16)
	recall.SetSleep(client, func(ctx context.Context, delay time.Duration) error {
		delays <- delay
		return ctx.Err()
	})
	run(t, client)
	ctx := hangGuard(t)
	lose := func(step string) time.Duration {
		t.Helper()
		if err := client.WaitReady(ctx); err != nil {
			t.Fatalf("FAIL %s: never reconnected: %v", step, err)
		}
		if _, err := client.Get(ctx, nil); !errors.Is(err, recall.ErrUnavailable) {
			t.Fatalf("FAIL %s: failing call did not withdraw the session: %v", step, err)
		}
		select {
		case delay := <-delays:
			return delay
		case <-ctx.Done():
			t.Fatalf("FAIL %s: no reconnect delay", step)
			return 0
		}
	}
	for step, want := range []time.Duration{10, 20, 40} {
		if got := lose(fmt.Sprintf("unserved session %d", step)); got != want*time.Millisecond {
			t.Errorf("FAIL unserved session %d: delay %v, want %v", step, got, want*time.Millisecond)
		}
	}
	origin.set("")
	if err := client.WaitReady(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Get(ctx, nil); err != nil {
		t.Fatalf("FAIL call on a healthy session: %v", err)
	}
	origin.set("plain")
	if got := lose("served session"); got != 10*time.Millisecond {
		t.Errorf("FAIL delay after a served session: %v, want the 10ms minimum", got)
	}
}

// chainMentions reports whether any error in err's chain says text; the core
// keeps the peer's JSON-RPC error as a cause behind its bounded message.
func chainMentions(err error, text string) bool {
	if err == nil {
		return false
	}
	if strings.Contains(err.Error(), text) {
		return true
	}
	switch wrapped := err.(type) {
	case interface{ Unwrap() []error }:
		for _, inner := range wrapped.Unwrap() {
			if chainMentions(inner, text) {
				return true
			}
		}
		return false
	default:
		return chainMentions(errors.Unwrap(err), text)
	}
}

// Item 7 (0016 cross-phase review): a 5xx carrying a JSON-RPC error for the
// call is the peer's answer, so the session is kept; a plain 5xx is a
// transport failure, so the session is withdrawn.
func TestServerErrorBodyClassified(t *testing.T) {
	_, server := newRecallServer(t, "busy")
	origin := &failingCalls{next: handlerFor(t, server)}
	client := newClient(t, serveHTTP(t, origin), nil)
	run(t, client)
	ctx := hangGuard(t)
	origin.set("jsonrpc")
	_, err := client.Get(ctx, nil)
	if err == nil || errors.Is(err, recall.ErrUnavailable) || errors.Is(err, mcp.ErrTransport) || !chainMentions(err, "recall busy") {
		t.Errorf("FAIL 503 with a JSON-RPC error body: want the peer's error, got %v", err)
	}
	if !client.Ready() {
		t.Error("FAIL session withdrawn after a 503 JSON-RPC error reply")
	}
	origin.set("")
	if _, err := client.Get(ctx, nil); err != nil {
		t.Errorf("FAIL next call after a 503 JSON-RPC error reply: %v", err)
	}
	origin.set("plain")
	if _, err := client.Get(ctx, nil); !errors.Is(err, recall.ErrUnavailable) || !errors.Is(err, mcp.ErrTransport) {
		t.Errorf("FAIL plain 503: want ErrUnavailable wrapping ErrTransport, got %v", err)
	}
	if client.Ready() {
		t.Error("FAIL session still offered after a plain 503")
	}
}

func TestRunCancellation(t *testing.T) {
	// Backing off against an unreachable server.
	client := newClient(t, closedEndpoint(t), func(options *recall.Options) { options.MinBackoff, options.MaxBackoff = time.Hour, time.Hour })
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- client.Run(ctx) }()
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("FAIL Run result on cancel: %v", err)
		}
	case <-hangGuard(t).Done():
		t.Fatal("FAIL Run ignored cancellation while backing off")
	}
	// Connected.
	_, server := newRecallServer(t, "connected")
	connected := newClient(t, serveHTTP(t, handlerFor(t, server)), nil)
	ctx, cancel = context.WithCancel(t.Context())
	done = make(chan error, 1)
	go func() { done <- connected.Run(ctx) }()
	if err := connected.WaitReady(hangGuard(t)); err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("FAIL Run result on cancel: %v", err)
		}
	case <-hangGuard(t).Done():
		t.Fatal("FAIL Run ignored cancellation while connected")
	}
	if connected.Ready() {
		t.Error("FAIL session kept after Run returned")
	}
	if _, err := connected.Get(hangGuard(t), nil); !errors.Is(err, recall.ErrUnavailable) {
		t.Errorf("FAIL call after Run returned: %v", err)
	}
}

func TestRunOnce(t *testing.T) {
	_, server := newRecallServer(t, "once")
	client := newClient(t, serveHTTP(t, handlerFor(t, server)), nil)
	run(t, client)
	if err := client.Run(t.Context()); !errors.Is(err, recall.ErrRunning) {
		t.Errorf("FAIL second Run: %v", err)
	}
}

func TestClose(t *testing.T) {
	_, server := newRecallServer(t, "close")
	client := newClient(t, serveHTTP(t, handlerFor(t, server)), nil)
	done := run(t, client)
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	if err := client.Close(); err != nil {
		t.Errorf("FAIL second Close: %v", err)
	}
	if err := <-done; !errors.Is(err, recall.ErrClosed) {
		t.Errorf("FAIL Run after Close: %v", err)
	}
	if _, err := client.Get(hangGuard(t), nil); !errors.Is(err, recall.ErrClosed) {
		t.Errorf("FAIL call after Close: %v", err)
	}
	if err := client.Run(t.Context()); !errors.Is(err, recall.ErrClosed) {
		t.Errorf("FAIL Run after Close: %v", err)
	}
	if client.Ready() {
		t.Error("FAIL ready after Close")
	}
}
