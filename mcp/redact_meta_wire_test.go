package mcp

// Wire tests of 0025-MADR-add-a-pre-observation-request-hook.md: rows H05 and H06, H07's raw-frame cases,
// H12 and H13. Raw newline-framed frames go through transport.IO over pipes, as a stdio client sends them,
// in the legacy (2025-06-18, after initialize) and the modern (2026-07-28, per-request _meta) eras; no process
// is started and no network is used. Every failure line starts FAIL and names its case.

import (
	"bufio"
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// redactPipe is io.Pipe with its reader first.
func redactPipe() (*io.PipeReader, *io.PipeWriter) { return io.Pipe() }

// redactWire sends raw frames to one server session over transport.IO pipes.
type redactWire struct {
	t       *testing.T
	writer  *io.PipeWriter
	lines   chan string
	session *ServerSession
}

// newRedactWire connects server over transport.IO. A legacy wire completes a 2025-06-18 initialize first.
func newRedactWire(t *testing.T, server *Server, legacy bool) *redactWire {
	t.Helper()
	clientToServer, clientWriter := redactPipe()
	serverToClient, serverWriter := redactPipe()
	handle, err := transport.IO(clientToServer, serverWriter, nil)
	if err != nil {
		t.Fatal(err)
	}
	session, err := server.Connect(liveContext(t), handle)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close(); _ = clientWriter.Close(); _ = serverToClient.Close() })
	wire := &redactWire{t: t, writer: clientWriter, lines: make(chan string, 256), session: session}
	go func() {
		scanner := bufio.NewScanner(serverToClient)
		scanner.Buffer(make([]byte, 1<<20), 4<<20)
		for scanner.Scan() {
			wire.lines <- scanner.Text()
		}
		close(wire.lines)
	}()
	if legacy {
		if reply := wire.call(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"wire","version":"1"}}}`); redactReplyError(reply) != "" {
			t.Fatalf("FAIL legacy initialize: %.300s", reply)
		}
		wire.notify(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
		// The barrier ping carries {} params, so a missing 0019 Phase 6 shows only in H06's params-absent cases.
		if reply := wire.call(`{"jsonrpc":"2.0","id":0,"method":"ping","params":{}}`); redactReplyError(reply) != "" {
			t.Fatalf("FAIL legacy barrier ping: %.300s", reply)
		}
	}
	return wire
}

// notify writes one frame and waits, bounded, for the write to be taken.
func (w *redactWire) notify(frame string) {
	done := make(chan struct{})
	go func() {
		_, _ = io.WriteString(w.writer, frame+"\n")
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
	}
}

// call writes one frame and returns the next frame the server writes, "<closed>" when the connection ended,
// or "<timeout>".
func (w *redactWire) call(frame string) string {
	w.t.Helper()
	w.notify(frame)
	select {
	case line, ok := <-w.lines:
		if !ok {
			return "<closed>"
		}
		return line
	case <-time.After(10 * time.Second):
		return "<timeout>"
	}
}

// redactFrame is a modern request frame.
func redactFrame(id int, method, params string) string {
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"%s","params":%s}`, id, method, params)
}

// redactReplyError returns a reply's error as "code message", "" for a result, or the reply itself when it is
// not a JSON-RPC response.
func redactReplyError(reply string) string {
	var parsed struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(reply), &parsed); err != nil {
		return "not a response: " + reply
	}
	if parsed.Error != nil {
		return fmt.Sprintf("%d %s", parsed.Error.Code, parsed.Error.Message)
	}
	if parsed.Result == nil {
		return "no result: " + reply
	}
	return ""
}

// sessionFailure waits, bounded, for the session to end and returns its recorded failure chain, or "" when it
// is still open.
func (w *redactWire) sessionFailure() (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := w.session.Wait(ctx); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return redactChain(err), true
	}
	return "", false
}

// redactRawFrameCases are H07's raw-frame cases over transport.IO, in both eras: the key twice in one _meta is
// refused by the transport before any layer, naming no value; the key spelled with an escape is the
// registered key and is removed.
func redactRawFrameCases(t *testing.T) {
	t.Helper()
	for _, era := range []string{"modern", "legacy"} {
		prefix := ""
		if era == "modern" {
			prefix = redactModernMeta + ","
		}
		name := "duplicate-key/" + era
		rec := &redactRecorder{}
		wire := newRedactWire(t, newRedactServer(t, rec, redactFixture{keys: []string{redactKey}}), era == "legacy")
		rec.reset()
		reply := wire.call(redactFrame(20, "tools/call", `{"_meta":{`+prefix+redactGrant(`"`+redactCanary+`-A"`)+`,`+redactGrant(`"`+redactCanary+`-B"`)+`},"name":"t","arguments":{}}`))
		if strings.Contains(reply, redactCanary) {
			t.Errorf("FAIL %s: the reply holds a value: %.300s", name, reply)
		}
		if sights := rec.sightsFor("tools/call"); len(sights) != 0 {
			t.Errorf("FAIL %s: %d layers ran for a frame the transport must refuse", name, len(sights))
		}
		if failure, ended := wire.sessionFailure(); ended && strings.Contains(failure, redactCanary) {
			t.Errorf("FAIL %s: the recorded failure holds a value: %.300s", name, failure)
		}

		name = "escaped-key/" + era
		rec = &redactRecorder{}
		wire = newRedactWire(t, newRedactServer(t, rec, redactFixture{keys: []string{redactKey}}), era == "legacy")
		rec.reset()
		reply = wire.call(redactFrame(21, "tools/call", `{"_meta":{`+prefix+`"io.github.maccavelli\/h`+`fscGrant":"`+redactCanary+`"},"name":"t","arguments":{}}`))
		if message := redactReplyError(reply); message != "" {
			t.Errorf("FAIL %s: the call failed: %s", name, message)
		}
		checkLayersClean(t, name, rec, "tools/call", redactLayers)
		if handler, ok := onlyHandler(t, name, rec, "tool:t"); ok && (handler.topKey || !handler.ok) {
			t.Errorf("FAIL %s: handler Params key %v, RedactedMeta %v; want false, true", name, handler.topKey, handler.ok)
		}
	}
}

// TestRedactMetaEveryMethod pins H05 and H06. H05: tools/call, prompts/get, resources/read,
// completion/complete and a notifications/progress frame are each stripped, the sibling member kept, and a
// _meta nested inside arguments stays. H06: with the key absent, _meta absent, or params absent or null, the
// message is forwarded as received and RedactedMeta reports nothing; the strip helper given a typed-nil params
// value returns the request unchanged without panicking.
func TestRedactMetaEveryMethod(t *testing.T) {
	extra := redactGrant(`"`+redactCanary+`"`) + `,"` + redactOther + `":"kept"`
	requests := []struct{ name, method, kind, params string }{
		{"tools/call", "tools/call", "tool:t", `{"_meta":` + redactMeta(extra) + `,"name":"t","arguments":{}}`},
		{"prompts/get", "prompts/get", "prompt", `{"_meta":` + redactMeta(extra) + `,"name":"pr"}`},
		{"resources/read", "resources/read", "resource", `{"_meta":` + redactMeta(extra) + `,"uri":"file:///r"}`},
		{"completion/complete", "completion/complete", "completion", `{"_meta":` + redactMeta(extra) + `,"ref":{"type":"ref/prompt","name":"pr"},"argument":{"name":"a","value":"b"}}`},
	}
	for _, c := range requests {
		rec := &redactRecorder{}
		wire := newRedactWire(t, newRedactServer(t, rec, redactFixture{keys: []string{redactKey}}), false)
		rec.reset()
		wire.call(redactFrame(2, c.method, c.params))
		checkLayersClean(t, c.name, rec, c.method, redactLayers)
		handler, ok := onlyHandler(t, c.name, rec, c.kind)
		if !ok {
			continue
		}
		if handler.topKey {
			t.Errorf("FAIL %s: the handler's Params hold the key", c.name)
		}
		if !slices.Contains(handler.siblings, redactOther) {
			t.Errorf("FAIL %s: the handler's Params lost %s (has %v)", c.name, redactOther, handler.siblings)
		}
		if !handler.ok {
			t.Errorf("FAIL %s: RedactedMeta reported no value in the handler", c.name)
		}
	}

	name := "notifications/progress"
	rec := &redactRecorder{}
	wire := newRedactWire(t, newRedactServer(t, rec, redactFixture{keys: []string{redactKey}}), false)
	rec.reset()
	wire.notify(`{"jsonrpc":"2.0","method":"notifications/progress","params":{"_meta":` + redactMeta(extra) + `,"progressToken":"tok","progress":1}}`)
	wire.call(redactFrame(3, "tools/list", `{"_meta":`+redactMeta("")+`}`))
	checkLayersClean(t, name, rec, name, redactLayers)
	if handler, ok := onlyHandler(t, name, rec, "progress"); ok {
		if handler.topKey {
			t.Errorf("FAIL %s: the progress callback's params hold the key", name)
		}
		if !slices.Contains(handler.siblings, redactOther) {
			t.Errorf("FAIL %s: the progress callback lost %s (has %v)", name, redactOther, handler.siblings)
		}
	}

	name = "nested-arguments-meta"
	rec = &redactRecorder{}
	wire = newRedactWire(t, newRedactServer(t, rec, redactFixture{keys: []string{redactKey}}), false)
	rec.reset()
	wire.call(redactFrame(4, "tools/call", `{"_meta":`+redactMeta(extra)+`,"name":"t","arguments":{"_meta":{"`+redactKey+`":"nested-value"}}}`))
	checkLayersClean(t, name, rec, "tools/call", redactLayers)
	if handler, ok := onlyHandler(t, name, rec, "tool:t"); ok {
		if !strings.Contains(handler.arguments, redactKey) || !strings.Contains(handler.arguments, "nested-value") {
			t.Errorf("FAIL %s: the nested arguments._meta did not stay: %s", name, handler.arguments)
		}
		if handler.topKey || !handler.ok {
			t.Errorf("FAIL %s: handler Params key %v, RedactedMeta %v; want false, true", name, handler.topKey, handler.ok)
		}
	}

	// H06.
	name = "key-absent"
	rec = &redactRecorder{}
	wire = newRedactWire(t, newRedactServer(t, rec, redactFixture{keys: []string{redactKey}}), false)
	rec.reset()
	if message := redactReplyError(wire.call(redactFrame(5, "tools/call", `{"_meta":`+redactMeta(`"`+redactOther+`":"kept"`)+`,"name":"t","arguments":{}}`))); message != "" {
		t.Errorf("FAIL %s: the call failed: %s", name, message)
	}
	if handler, ok := onlyHandler(t, name, rec, "tool:t"); ok {
		if handler.ok || handler.value != nil {
			t.Errorf("FAIL %s: RedactedMeta = (%s, %v), want (nil, false)", name, handler.value, handler.ok)
		}
		if !slices.Contains(handler.siblings, redactOther) {
			t.Errorf("FAIL %s: the handler's Params lost %s", name, redactOther)
		}
	}

	name = "meta-absent"
	rec = &redactRecorder{}
	wire = newRedactWire(t, newRedactServer(t, rec, redactFixture{keys: []string{redactKey}}), true)
	rec.reset()
	if message := redactReplyError(wire.call(`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"t","arguments":{}}}`)); message != "" {
		t.Errorf("FAIL %s: the call failed: %s", name, message)
	}
	if handler, ok := onlyHandler(t, name, rec, "tool:t"); ok && (handler.ok || handler.value != nil) {
		t.Errorf("FAIL %s: RedactedMeta = (%s, %v), want (nil, false)", name, handler.value, handler.ok)
	}

	for name, frame := range map[string]string{
		"params-absent":      `{"jsonrpc":"2.0","id":7,"method":"ping"}`,
		"params-absent-null": `{"jsonrpc":"2.0","id":8,"method":"ping","params":null}`,
	} {
		rec := &redactRecorder{}
		wire := newRedactWire(t, newRedactServer(t, rec, redactFixture{keys: []string{redactKey}}), true)
		rec.reset()
		reply := wire.call(frame)
		var parsed struct {
			Result json.RawMessage `json:"result"`
		}
		if message := redactReplyError(reply); message != "" || json.Unmarshal([]byte(reply), &parsed) != nil || string(parsed.Result) != "{}" {
			t.Errorf("FAIL %s: a legacy ping through installed layers = %.300s, want result {}", name, reply)
		}
		if sights := rec.sightsFor("ping"); len(sights) != len(redactLayers) {
			t.Errorf("FAIL %s: %d layers ran, want %d", name, len(sights), len(redactLayers))
		}
	}

	name = "typed-nil-params"
	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				t.Errorf("FAIL %s: stripMeta panicked: %v", name, recovered)
			}
		}()
		source := &sdk.ServerRequest[*sdk.PingParams]{}
		forwarded, held, err := stripMeta(source, []string{redactKey}, copyRequestParams)
		if err != nil || held != nil || forwarded != sdk.Request(source) {
			t.Errorf("FAIL %s: stripMeta = (same %v, held %v, %v), want the same request, nothing held, nil", name, forwarded == sdk.Request(source), held != nil, err)
		}
	}()
}

// redactProxy is a client, a frame-rewriting proxy and a server over pipes: the proxy rewrites each
// tools/call frame with rewrite and records every frame the server writes back.
type redactProxy struct {
	client  *ClientSession
	session *ServerSession
	mu      sync.Mutex
	replies []string
}

func newRedactProxy(t *testing.T, server *Server, rewrite func(params map[string]any)) *redactProxy {
	t.Helper()
	clientOut, clientWriter := redactPipe()
	serverIn, proxyWriter := redactPipe()
	serverOut, serverWriter := redactPipe()
	clientIn, proxyBack := redactPipe()
	serverHandle, err := transport.IO(serverIn, serverWriter, nil)
	if err != nil {
		t.Fatal(err)
	}
	clientHandle, err := transport.IO(clientIn, clientWriter, nil)
	if err != nil {
		t.Fatal(err)
	}
	proxy := &redactProxy{}
	go func() {
		scanner := bufio.NewScanner(clientOut)
		scanner.Buffer(make([]byte, 1<<20), 4<<20)
		for scanner.Scan() {
			line := scanner.Bytes()
			var frame map[string]any
			if json.Unmarshal(line, &frame) == nil && frame["method"] == "tools/call" {
				if params, ok := frame["params"].(map[string]any); ok {
					rewrite(params)
					line, _ = json.Marshal(frame)
				}
			}
			_, _ = proxyWriter.Write(append(slices.Clone(line), '\n'))
		}
		_ = proxyWriter.Close()
	}()
	go func() {
		scanner := bufio.NewScanner(serverOut)
		scanner.Buffer(make([]byte, 1<<20), 4<<20)
		for scanner.Scan() {
			line := scanner.Text()
			proxy.mu.Lock()
			proxy.replies = append(proxy.replies, line)
			proxy.mu.Unlock()
			_, _ = io.WriteString(proxyBack, line+"\n")
		}
		_ = proxyBack.Close()
	}()
	ctx := liveContext(t)
	proxy.session, err = server.Connect(ctx, serverHandle)
	if err != nil {
		t.Fatal(err)
	}
	client, err := NewClient(&ClientOptions{Implementation: &p.Implementation{Name: "redact-proxy", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	proxy.client, err = client.Connect(ctx, clientHandle)
	if err != nil {
		t.Fatalf("FAIL proxy client connect: %v", err)
	}
	t.Cleanup(func() { _ = proxy.client.Close(); _ = proxy.session.Close() })
	return proxy
}

// TestRedactMetaSDKPreDecode pins H12 and H13 (characterization): go-sdk refuses params it cannot decode
// before any receiving middleware, so the removal never runs and no layer, observation or Diagnostics sink
// sees the frame. On a legacy session _meta as a string is answered -32602 quoting the params; on a modern
// session the transport ends the connection with no reply and no value; name as a number is answered -32602
// in both eras and the session stays open. The broker's client receives go-sdk's message unchanged in its
// error chain.
func TestRedactMetaSDKPreDecode(t *testing.T) {
	grant := redactGrant(`"` + redactCanary + `"`)
	type outcome int
	const (
		quoted outcome = iota // -32602, the message quotes the params, the session stays open
		closed                // no reply, the session ends, no value recorded
	)
	cases := []struct {
		name, era, params string
		want              outcome
	}{
		{"meta-string-legacy", "legacy", `{"_meta":"` + redactCanary + `","name":"t","arguments":{}}`, quoted},
		{"meta-string-modern", "modern", `{"_meta":"` + redactCanary + `","name":"t","arguments":{}}`, closed},
		{"name-number/legacy", "legacy", `{"_meta":{` + grant + `},"name":5,"arguments":{}}`, quoted},
		{"name-number/modern", "modern", `{"_meta":` + redactMeta(grant) + `,"name":5,"arguments":{}}`, quoted},
	}
	for _, c := range cases {
		rec := &redactRecorder{}
		wire := newRedactWire(t, newRedactServer(t, rec, redactFixture{keys: []string{redactKey}}), c.era == "legacy")
		rec.reset()
		reply := wire.call(redactFrame(20, "tools/call", c.params))
		switch c.want {
		case quoted:
			message := redactReplyError(reply)
			if !strings.HasPrefix(message, "-32602 ") {
				t.Errorf("FAIL %s: reply = %.300s, want -32602", c.name, reply)
			}
			if !strings.Contains(message, redactCanary) {
				t.Errorf("FAIL %s (reply-quotes-params): the -32602 message does not quote the params: %.300s", c.name, message)
			}
			follow := redactFrame(21, "tools/list", `{"_meta":`+redactMeta("")+`}`)
			if c.era == "legacy" {
				follow = `{"jsonrpc":"2.0","id":22,"method":"ping","params":{}}`
			}
			next := wire.call(follow)
			if message := redactReplyError(next); message != "" {
				t.Errorf("FAIL %s: the session did not stay open: %.300s", c.name, next)
			}
		case closed:
			if reply != "<closed>" {
				t.Errorf("FAIL %s: reply = %.300s, want the connection ended with no reply", c.name, reply)
			}
			failure, ended := wire.sessionFailure()
			if !ended {
				t.Errorf("FAIL %s: the session did not end", c.name)
			}
			if strings.Contains(failure, redactCanary) {
				t.Errorf("FAIL %s: the session's recorded failure holds the canary: %.300s", c.name, failure)
			}
		}
		if sights := rec.sightsFor("tools/call"); len(sights) != 0 {
			t.Errorf("FAIL %s: %d layers ran, want none", c.name, len(sights))
		}
		if _, handlers, diagnostics := rec.snapshot(); len(handlers) != 0 || len(diagnostics) != 0 {
			t.Errorf("FAIL %s: %d handler runs and %d diagnostics, want none", c.name, len(handlers), len(diagnostics))
		}
	}

	// reply-unchanged: the broker's client gets go-sdk's message as sent, in its error chain.
	for _, mode := range []string{"name-number", "meta-string"} {
		name := "reply-unchanged/" + mode
		rec := &redactRecorder{}
		proxy := newRedactProxy(t, newRedactServer(t, rec, redactFixture{keys: []string{redactKey}}), func(params map[string]any) {
			if mode == "name-number" {
				params["name"] = 5
			} else {
				params["_meta"] = redactCanary
			}
		})
		rec.reset()
		_, err := proxy.client.CallToolWithParams(liveContext(t), &p.CallToolRequestParams{Name: "t",
			Meta: p.RequestMetaObject{Additional: map[string]jsontext.Value{redactKey: jsontext.Value(`"` + redactCanary + `"`)}}})
		if err == nil {
			t.Errorf("FAIL %s: the call succeeded", name)
			continue
		}
		if sights := rec.sightsFor("tools/call"); len(sights) != 0 {
			t.Errorf("FAIL %s: %d layers ran, want none", name, len(sights))
		}
		if _, handlers, diagnostics := rec.snapshot(); len(handlers) != 0 || len(diagnostics) != 0 {
			t.Errorf("FAIL %s: %d handler runs and %d diagnostics, want none", name, len(handlers), len(diagnostics))
		}
		if mode == "meta-string" {
			// The modern session ends with no reply: the chain holds no value.
			if strings.Contains(redactChain(err), redactCanary) {
				t.Errorf("FAIL %s: the client's error chain holds the canary with no reply sent", name)
			}
			continue
		}
		sent := ""
		proxy.mu.Lock()
		for _, line := range proxy.replies {
			if strings.Contains(line, `"error"`) && strings.Contains(line, "-32602") {
				var reply struct {
					Error struct {
						Message string `json:"message"`
					} `json:"error"`
				}
				if json.Unmarshal([]byte(line), &reply) == nil {
					sent = reply.Error.Message
				}
			}
		}
		proxy.mu.Unlock()
		if sent == "" {
			t.Errorf("FAIL %s: the proxy saw no -32602 reply", name)
			continue
		}
		var wire *jsonrpc.Error
		if !errors.As(err, &wire) {
			t.Errorf("FAIL %s: the client's error chain holds no wire error: %s", name, redactChain(err))
			continue
		}
		if wire.Code != jsonrpc.CodeInvalidParams || wire.Message != sent {
			t.Errorf("FAIL %s: the client's wire error = %d %q, want -32602 %q as sent", name, wire.Code, wire.Message, sent)
		}
	}
}
