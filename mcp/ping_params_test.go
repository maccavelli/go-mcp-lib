package mcp

// Tests of 0019-MADR-accept-a-legacy-ping-that-carries-no-params.md: a legacy-negotiated session answers
// ping whether its params are absent, null, empty or carry _meta (S1 to S4), and every other method keeps
// its validation (S6). The wire tests send raw newline-framed legacy frames through transport.IO over two
// pipes, as a stdio client does; no process is started and no network is used.

import (
	"bufio"
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/maccavelli/go-mcp-lib/internal/transporthandle"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// legacyWire is one server session with a completed legacy (2025-06-18) initialize.
type legacyWire struct {
	t      *testing.T
	writer *io.PipeWriter
	reader *bufio.Reader
}

type wireReply struct {
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func newLegacyWire(t *testing.T) *legacyWire {
	t.Helper()
	server, err := NewServer(&ServerOptions{Implementation: &p.Implementation{Name: "lib", Version: "1"}, DeclareTools: true})
	if err != nil {
		t.Fatal(err)
	}
	clientToServerReader, clientToServerWriter := io.Pipe()
	serverToClientReader, serverToClientWriter := io.Pipe()
	handle, err := transport.IO(clientToServerReader, serverToClientWriter, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	session, err := server.Connect(ctx, handle)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	wire := &legacyWire{t: t, writer: clientToServerWriter, reader: bufio.NewReader(serverToClientReader)}
	wire.send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"wire","version":"1"}}}`)
	go func() {
		_, _ = io.WriteString(clientToServerWriter, `{"jsonrpc":"2.0","method":"notifications/initialized"}`+"\n")
	}()
	time.Sleep(100 * time.Millisecond)
	return wire
}

// send writes one frame and returns the next frame the server answers with.
func (w *legacyWire) send(frame string) wireReply {
	w.t.Helper()
	go func() { _, _ = io.WriteString(w.writer, frame+"\n") }()
	line, err := w.reader.ReadString('\n')
	if err != nil {
		w.t.Fatalf("no reply to %s: %v", frame, err)
	}
	var reply wireReply
	if err := json.Unmarshal([]byte(strings.TrimSpace(line)), &reply); err != nil {
		w.t.Fatalf("reply to %s is not JSON: %v: %s", frame, err, line)
	}
	return reply
}

func requirePingAnswered(t *testing.T, reply wireReply) {
	t.Helper()
	if reply.Error != nil {
		t.Fatalf("ping rejected: code %d: %s", reply.Error.Code, reply.Error.Message)
	}
	if string(reply.Result) != "{}" {
		t.Fatalf("ping result = %s, want {}", reply.Result)
	}
}

func TestLegacyPingWithoutParams(t *testing.T) { // S1
	requirePingAnswered(t, newLegacyWire(t).send(`{"jsonrpc":"2.0","id":10,"method":"ping"}`))
}

func TestLegacyPingWithNullParams(t *testing.T) { // S2
	requirePingAnswered(t, newLegacyWire(t).send(`{"jsonrpc":"2.0","id":10,"method":"ping","params":null}`))
}

func TestLegacyPingWithEmptyParams(t *testing.T) { // S3: characterization, passes before and after
	requirePingAnswered(t, newLegacyWire(t).send(`{"jsonrpc":"2.0","id":10,"method":"ping","params":{}}`))
}

func TestLegacyPingWithMetaParams(t *testing.T) { // S4: characterization, passes before and after
	requirePingAnswered(t, newLegacyWire(t).send(`{"jsonrpc":"2.0","id":10,"method":"ping","params":{"_meta":{"progressToken":"t"}}}`))
}

// TestAuxiliaryMethodsKeepRejectingAbsentParams pins S6 on the wire: the tolerance is ping's alone.
func TestAuxiliaryMethodsKeepRejectingAbsentParams(t *testing.T) {
	wire := newLegacyWire(t)
	if reply := wire.send(`{"jsonrpc":"2.0","id":11,"method":"logging/setLevel"}`); reply.Error == nil || reply.Error.Code != -32600 {
		t.Fatalf("logging/setLevel without params = %+v, want error -32600", reply)
	}
	if reply := wire.send(`{"jsonrpc":"2.0","id":12,"method":"vendor/unknown"}`); reply.Error == nil || reply.Error.Code != -32601 {
		t.Fatalf("unknown method without params = %+v, want error -32601", reply)
	}
}

// TestMiddlewareRequestAbsentParams pins S6 at the function the plan changes. On the wire, the methods that
// reach middlewareRequest's default branch are rejected by an earlier layer when their params are absent, so
// only a direct call proves the tolerance did not spread beyond ping.
//
// Amended for 0019 Phase 6 (L10, L18, owner ruling "Cover both in Phase 6 (Recommended)"): the tolerated set is
// ping, notifications/initialized and notifications/roots/list_changed, each accepting absent, null and {} params;
// the refused methods below are each observed rejecting absent params at 93a5d1f. Absent and null params are the
// same value at this layer (a nil Params pointer), so one source stands for both wire shapes.
func TestMiddlewareRequestAbsentParams(t *testing.T) {
	ctx := context.Background()
	tolerated := []struct {
		method string
		absent sdk.Request
		empty  sdk.Request
	}{
		{"ping", &sdk.ServerRequest[*sdk.PingParams]{}, &sdk.ServerRequest[*sdk.PingParams]{Params: &sdk.PingParams{}}},
		{"notifications/initialized", &sdk.ServerRequest[*sdk.InitializedParams]{}, &sdk.ServerRequest[*sdk.InitializedParams]{Params: &sdk.InitializedParams{}}},
		// The SDK's roots params type is deprecated (SEP-2577) and the lint gate admits no exclusion; the function
		// reads only the nil-ness and encoding of Params, so ping's params type stands in. The wire cells of
		// TestLegacyNotificationThroughLinks cover the SDK's own type.
		{"notifications/roots/list_changed", &sdk.ServerRequest[*sdk.PingParams]{}, &sdk.ServerRequest[*sdk.PingParams]{Params: &sdk.PingParams{}}},
	}
	for _, c := range tolerated {
		if _, err := middlewareRequest(ctx, c.method, c.absent); err != nil {
			t.Errorf("FAIL %s with absent or null params: %v", c.method, err)
		}
		if _, err := middlewareRequest(ctx, c.method, c.empty); err != nil {
			t.Errorf("FAIL %s with {} params: %v", c.method, err)
		}
	}
	refused := []struct {
		method  string
		source  sdk.Request
		message string
	}{
		{"resources/subscribe", &sdk.ServerRequest[*sdk.SubscribeParams]{}, "middleware parameters"},
		{"resources/unsubscribe", &sdk.ServerRequest[*sdk.UnsubscribeParams]{}, "middleware parameters"},
		{"notifications/cancelled", &sdk.ServerRequest[*sdk.CancelledParams]{}, "middleware parameters"},
		// notifications/progress is refused by validateProgress after parsing, with its own message.
		{"notifications/progress", &sdk.ServerRequest[*sdk.ProgressNotificationParams]{}, "progress parameters rejected"},
		// logging/setLevel's SDK params type is deprecated and the lint gate admits no exclusion; the function
		// reads only the nil-ness and encoding of Params, so ping's params type stands in for the default branch.
		{"logging/setLevel", &sdk.ServerRequest[*sdk.PingParams]{}, "middleware parameters"},
	}
	for _, c := range refused {
		_, err := middlewareRequest(ctx, c.method, c.source)
		if err == nil {
			t.Errorf("FAIL %s with absent params was accepted; the tolerance is ping's and the two notifications' alone", c.method)
		} else if !errors.Is(err, ErrProtocol) || !strings.Contains(err.Error(), c.message) {
			t.Errorf("FAIL %s with absent params: error %v, want ErrProtocol %q", c.method, err, c.message)
		}
	}
}

// linkRecord is a pass-through link that records, per method, how often it ran and what next returned.
type linkRecord struct {
	mu    sync.Mutex
	calls map[string]int
	errs  map[string][]error
}

func (r *linkRecord) link() Middleware {
	return func(next MethodHandler) MethodHandler {
		return func(ctx context.Context, method string, request Request) (any, error) {
			result, err := next(ctx, method, request)
			r.mu.Lock()
			defer r.mu.Unlock()
			if r.calls == nil {
				r.calls, r.errs = map[string]int{}, map[string][]error{}
			}
			r.calls[method]++
			r.errs[method] = append(r.errs[method], err)
			return result, err
		}
	}
}

// verdict reads the record for one method: exactly one invocation, and next returned no error.
func (r *linkRecord) verdict(method string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.calls[method] != 1 {
		return fmt.Sprintf("invoked %d times, want 1", r.calls[method])
	}
	if err := r.errs[method][0]; err != nil {
		return fmt.Sprintf("next returned %v", err)
	}
	return ""
}

// linkCells are the sixteen cells of one method: four link kinds with three shapes, then authorize
// and admission (L17) with absent and null.
type linkCell struct{ kind, shape string }

func linkCells() []linkCell {
	var cells []linkCell
	for _, kind := range []string{"none", "use", "observation", "both"} {
		for _, shape := range []string{"absent", "null", "empty"} {
			cells = append(cells, linkCell{kind, shape})
		}
	}
	for _, kind := range []string{"authorize", "admission"} {
		for _, shape := range []string{"absent", "null"} {
			cells = append(cells, linkCell{kind, shape})
		}
	}
	return cells
}

// installLinks installs one pass-through link of the cell's kind(s) and returns their records.
func installLinks(server *Server, kind string) ([]*linkRecord, error) {
	var records []*linkRecord
	add := func(install func(Middleware) error) error {
		record := &linkRecord{}
		records = append(records, record)
		return install(record.link())
	}
	var err error
	switch kind {
	case "use":
		err = add(func(m Middleware) error { return server.UseMiddleware(m) })
	case "observation":
		err = add(server.Observation)
	case "both":
		if err = add(func(m Middleware) error { return server.UseMiddleware(m) }); err == nil {
			err = add(server.Observation)
		}
	case "authorize":
		err = add(server.Authorize)
	case "admission":
		err = add(server.Admission)
	}
	return records, err
}

// frame renders one JSON-RPC frame whose params follow the shape.
func frame(id, method, shape string) string {
	head := `{"jsonrpc":"2.0",`
	if id != "" {
		head += `"id":` + id + `,`
	}
	head += `"method":"` + method + `"`
	switch shape {
	case "null":
		head += `,"params":null`
	case "empty":
		head += `,"params":{}`
	}
	return head + "}"
}

// linkedWire is a server session over two pipes whose frames the cell controls; it needs no sleep.
type linkedWire struct {
	writer  *io.PipeWriter
	reader  *bufio.Reader
	session *ServerSession
	cancel  context.CancelFunc
}

func newLinkedWire(server *Server) (*linkedWire, error) {
	clientToServerReader, clientToServerWriter := io.Pipe()
	serverToClientReader, serverToClientWriter := io.Pipe()
	handle, err := transport.IO(clientToServerReader, serverToClientWriter, nil)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	session, err := server.Connect(ctx, handle)
	if err != nil {
		cancel()
		return nil, err
	}
	return &linkedWire{writer: clientToServerWriter, reader: bufio.NewReader(serverToClientReader), session: session, cancel: cancel}, nil
}

// write sends one frame and returns once the server has read it.
func (w *linkedWire) write(text string) error {
	done := make(chan error, 1)
	go func() { _, err := io.WriteString(w.writer, text+"\n"); done <- err }()
	select {
	case err := <-done:
		return err
	case <-time.After(20 * time.Second):
		return errors.New("write not consumed")
	}
}

// call sends a request frame and reads its reply.
func (w *linkedWire) call(text string) (wireReply, error) {
	var reply wireReply
	if err := w.write(text); err != nil {
		return reply, err
	}
	line, err := w.reader.ReadString('\n')
	if err != nil {
		return reply, err
	}
	err = json.Unmarshal([]byte(strings.TrimSpace(line)), &reply)
	return reply, err
}

// finish closes the client side and waits for the server session to end, so every record is complete.
func (w *linkedWire) finish() {
	_ = w.writer.Close()
	_ = w.session.Wait(context.Background())
	_ = w.session.Close()
	w.cancel()
}

const legacyInitialize = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"wire","version":"1"}}}`

// pingAnswered reports why a ping reply is not {"result":{}}, or "".
func pingAnswered(reply wireReply) string {
	if reply.Error != nil {
		return fmt.Sprintf("rejected: code %d: %s", reply.Error.Code, reply.Error.Message)
	}
	if string(reply.Result) != "{}" {
		return fmt.Sprintf("result %s, want {}", reply.Result)
	}
	return ""
}

func newLinkCellServer(kind string) (*Server, []*linkRecord, error) {
	server, err := NewServer(&ServerOptions{Implementation: &p.Implementation{Name: "lib", Version: "1"}, DeclareTools: true})
	if err != nil {
		return nil, nil, err
	}
	records, err := installLinks(server, kind)
	return server, records, err
}

func TestLegacyPingThroughLinks(t *testing.T) { // L3, L4, L17
	for _, cell := range linkCells() {
		name := cell.kind + "/" + cell.shape
		server, records, err := newLinkCellServer(cell.kind)
		if err != nil {
			t.Errorf("FAIL %s: setup: %v", name, err)
			continue
		}
		wire, err := newLinkedWire(server)
		if err != nil {
			t.Errorf("FAIL %s: connect: %v", name, err)
			continue
		}
		var failures []string
		if _, err := wire.call(legacyInitialize); err != nil {
			failures = append(failures, fmt.Sprintf("initialize: %v", err))
		} else if err := wire.write(frame("", "notifications/initialized", "empty")); err != nil {
			failures = append(failures, fmt.Sprintf("initialized: %v", err))
		} else if reply, err := wire.call(frame("10", "ping", cell.shape)); err != nil {
			failures = append(failures, fmt.Sprintf("ping: %v", err))
		} else if why := pingAnswered(reply); why != "" {
			failures = append(failures, "ping "+why)
		}
		wire.finish()
		for i, record := range records {
			if why := record.verdict("ping"); why != "" {
				failures = append(failures, fmt.Sprintf("link %d: %s", i, why))
			}
		}
		for _, failure := range failures {
			t.Errorf("FAIL %s: %s", name, failure)
		}
	}
}

func TestLegacyNotificationThroughLinks(t *testing.T) { // L10, L18, L19
	for _, method := range []string{"notifications/initialized", "notifications/roots/list_changed"} {
		for _, cell := range linkCells() {
			name := method + "/" + cell.kind + "/" + cell.shape
			server, records, err := newLinkCellServer(cell.kind)
			if err != nil {
				t.Errorf("FAIL %s: setup: %v", name, err)
				continue
			}
			wire, err := newLinkedWire(server)
			if err != nil {
				t.Errorf("FAIL %s: connect: %v", name, err)
				continue
			}
			var failures []string
			// The frame under test is the session's one initialized notification, or, for roots/list_changed, a
			// notification sent after a standard initialized with {} params.
			steps := []string{frame("", method, cell.shape)}
			if method != "notifications/initialized" {
				steps = []string{frame("", "notifications/initialized", "empty"), steps[0]}
			}
			if _, err := wire.call(legacyInitialize); err != nil {
				failures = append(failures, fmt.Sprintf("initialize: %v", err))
			} else {
				for _, step := range steps {
					if err := wire.write(step); err != nil {
						failures = append(failures, fmt.Sprintf("notification: %v", err))
					}
				}
				if reply, err := wire.call(frame("10", "ping", "empty")); err != nil {
					failures = append(failures, fmt.Sprintf("ping after notification: %v", err))
				} else if why := pingAnswered(reply); why != "" {
					failures = append(failures, "ping after notification "+why)
				}
			}
			wire.finish()
			for i, record := range records {
				if why := record.verdict(method); why != "" {
					failures = append(failures, fmt.Sprintf("link %d: %s", i, why))
				}
			}
			for _, failure := range failures {
				t.Errorf("FAIL %s: %s", name, failure)
			}
		}
	}
}

// TestRequestBeforeInitialize pins 0032 U10 (go-sdk v1.9 nopreinitinvalidrequest) at go-mcp-lib's own layer. On a
// stream, go-mcp-lib's era guard refuses a request without the 2026-07-28 revision before any handshake, so the
// connection ends and go-sdk's answer is never sent. On legacy HTTP no session exists to guard, and go-sdk answers a
// request before initialize with -32600.
func TestRequestBeforeInitialize(t *testing.T) {
	newServer := func(t *testing.T) *Server {
		t.Helper()
		server, err := NewServer(&ServerOptions{Implementation: &p.Implementation{Name: "preinit", Version: "1"}})
		if err != nil {
			t.Fatal(err)
		}
		if err := AddTool(server, &ToolRegistration{Name: "noop"}, func(context.Context, *ToolRequest, map[string]any) (*p.CallToolResult, any, error) {
			return nil, nil, nil
		}); err != nil {
			t.Fatal(err)
		}
		return server
	}
	const call = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"noop","arguments":{}}}`
	t.Run("stream", func(t *testing.T) {
		wire, err := newLinkedWire(newServer(t))
		if err != nil {
			t.Fatal(err)
		}
		defer wire.cancel()
		if err := wire.write(call); err != nil {
			t.Fatal(err)
		}
		// The era guard ends the connection: the reader sees the end of the stream, never a reply frame.
		if line, err := wire.reader.ReadString('\n'); err == nil || line != "" {
			t.Fatalf("FAIL a request before any handshake was answered: %q (%v)", line, err)
		}
		ended := wire.session.Wait(liveContext(t))
		var rejected *transporthandle.Error
		if !errors.As(ended, &rejected) || rejected.Message != "missing or unsupported request revision" {
			t.Errorf("FAIL the server session ended with %v, want the era guard's rejection", ended)
		}
		_ = wire.writer.Close()
		_ = wire.session.Close()
	})
	t.Run("legacy-http", func(t *testing.T) {
		handler, err := newServer(t).HTTPHandler(nil)
		if err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest(http.MethodPost, "http://example.invalid/mcp", strings.NewReader(call))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Accept", "application/json, text/event-stream")
		request.Header.Set("MCP-Protocol-Version", "2025-11-25")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		body := response.Body.String()
		if start := strings.Index(body, "{"); start >= 0 {
			body = body[start:]
		}
		if end := strings.LastIndex(body, "}"); end >= 0 {
			body = body[:end+1]
		}
		var reply wireReply
		if err := json.Unmarshal([]byte(body), &reply); err != nil || reply.Error == nil || reply.Error.Code != -32600 {
			t.Errorf("FAIL a legacy HTTP tools/call before initialize: HTTP %d %q (%v), want JSON-RPC error -32600", response.Code, response.Body.String(), err)
		}
	})
}

// TestOwnedNextForwardsAbsentParams (L1, L5) drives receivingMiddleware directly with a recording final handler.
func TestOwnedNextForwardsAbsentParams(t *testing.T) {
	var value p.JSONValue
	if err := jsonv2.Unmarshal([]byte(`{"_meta":{"progressToken":"t"}}`), &value); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name    string
		source  *sdk.ServerRequest[*sdk.PingParams]
		forward func(Request) Request
		check   func(got *sdk.PingParams) string
	}{
		{"zero-forwarded", &sdk.ServerRequest[*sdk.PingParams]{},
			func(Request) Request { return &RequestContext[p.JSONValue]{Params: new(p.JSONValue)} },
			func(got *sdk.PingParams) string {
				if got != nil {
					return fmt.Sprintf("final handler's Params = %+v, want nil", got)
				}
				return ""
			}},
		{"value-forwarded", &sdk.ServerRequest[*sdk.PingParams]{},
			func(Request) Request { return &RequestContext[p.JSONValue]{Params: &value} },
			func(got *sdk.PingParams) string {
				if got == nil || got.Meta["progressToken"] != "t" {
					return fmt.Sprintf("final handler's Params = %+v, want the link's value", got)
				}
				return ""
			}},
		{"empty-object-forwarded", &sdk.ServerRequest[*sdk.PingParams]{Params: &sdk.PingParams{}},
			func(received Request) Request { return received },
			func(got *sdk.PingParams) string {
				if got == nil {
					return "final handler's Params = nil, want {}"
				}
				return ""
			}},
	}
	for _, c := range cases {
		var final *sdk.ServerRequest[*sdk.PingParams]
		handler := receivingMiddleware(func(next MethodHandler) MethodHandler {
			return func(ctx context.Context, method string, received Request) (any, error) {
				result, err := next(ctx, method, c.forward(received))
				if err != nil {
					return nil, fmt.Errorf("next returned %w", err)
				}
				return result, nil
			}
		})(func(_ context.Context, _ string, request sdk.Request) (sdk.Result, error) {
			final, _ = request.(*sdk.ServerRequest[*sdk.PingParams])
			return &sdk.ListToolsResult{Tools: []*sdk.Tool{}}, nil
		})
		if _, err := handler(context.Background(), "ping", c.source); err != nil {
			t.Errorf("FAIL %s: %v", c.name, err)
			continue
		}
		if final == nil {
			t.Errorf("FAIL %s: final handler not reached", c.name)
			continue
		}
		if why := c.check(final.Params); why != "" {
			t.Errorf("FAIL %s: %s", c.name, why)
		}
	}

	// zero-on-populated (L1 amendment 2026-12-20): a link that zeroes params that were received populated must
	// still fail closed with ErrProtocol "middleware parameters"; only absent params may stay absent.
	populated := []struct {
		name   string
		method string
		source sdk.Request
	}{
		{"zero-on-populated ping", "ping", &sdk.ServerRequest[*sdk.PingParams]{Params: &sdk.PingParams{Meta: sdk.Meta{"progressToken": "t"}}}},
		{"zero-on-populated resources/subscribe", "resources/subscribe", &sdk.ServerRequest[*sdk.SubscribeParams]{Params: &sdk.SubscribeParams{URI: "file:///x"}}},
	}
	for _, c := range populated {
		reached := false
		handler := receivingMiddleware(func(next MethodHandler) MethodHandler {
			return func(ctx context.Context, method string, _ Request) (any, error) {
				return next(ctx, method, &RequestContext[p.JSONValue]{Params: new(p.JSONValue)})
			}
		})(func(context.Context, string, sdk.Request) (sdk.Result, error) {
			reached = true
			return &sdk.ListToolsResult{Tools: []*sdk.Tool{}}, nil
		})
		_, err := handler(context.Background(), c.method, c.source)
		if reached || !errors.Is(err, ErrProtocol) || !strings.Contains(err.Error(), "middleware parameters") {
			t.Errorf("FAIL %s: reached=%v err=%v, want ErrProtocol \"middleware parameters\" and no handler call", c.name, reached, err)
		}
	}
}
