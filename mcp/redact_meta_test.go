package mcp

// Tests of 0025-MADR-add-a-pre-observation-request-hook.md, in-package: rows H04, H06's typed-nil case, H07
// to H11, H14 to H19 and H21. A server registers _meta keys with RedactMeta; the library removes them before
// Observation and every other layer, and only the request's handlers read them with RedactedMeta. Every
// failure line starts FAIL and names its case, and a test goes on to its next case after a failure. The wire
// fixtures (raw frames over transport.IO) are in redact_meta_wire_test.go.

import (
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/maccavelli/go-mcp-lib/codec"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	// redactKey is the grant key of 0025 H09, spelled in two parts as FA45 spells its needle
	// (TestNoHFSCDependency; PLAN deviation D3, owner ruling "Split the literal (Recommended)").
	redactKey    = "io.github.maccavelli/h" + "fscGrant"
	redactCanary = "grant-canary-0025"
	redactOther  = "other/member"
	// redactModernMeta is the per-request _meta a 2026-07-28 raw frame carries.
	redactModernMeta = `"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}`
)

// redactLayers names the owned layers the fixture server installs, outermost first.
var redactLayers = []string{"observe", "authorize", "admission", "user1", "user2"}

// redactSight is what one layer saw of one message.
type redactSight struct {
	layer, method string
	topKey        bool     // the view's top-level _meta holds the registered key
	canary        bool     // the view's encoding holds the canary
	printed       bool     // fmt %+v of the view holds the canary
	redacted      bool     // RedactedMeta(ctx, redactKey) reported a value in this layer
	siblings      []string // the view's top-level _meta members other than the key
	view          any      // the view's Parameters()
	request       Request  // the request the layer received
	errText       string   // the error chain next returned, if any
}

// redactHandlerSight is what one handler saw.
type redactHandlerSight struct {
	kind       string
	topKey     bool
	siblings   []string
	additional jsontext.Value // Params.Meta.Additional[redactKey], the unredacted path (H09)
	value      jsontext.Value // RedactedMeta(ctx, redactKey)
	ok         bool
	otherOK    bool // RedactedMeta(ctx, redactOther): an unregistered key
	ctxPrinted bool // fmt %v or %+v of the handler's context holds the canary
	arguments  string
}

// redactDiagnostic is one event the Diagnostics sink received.
type redactDiagnostic struct {
	event      string
	text       string // Detail and the Cause chain
	ok         bool   // RedactedMeta on the sink's context
	ctxPrinted bool
}

type redactRecorder struct {
	mu          sync.Mutex
	sights      []redactSight
	handlers    []redactHandlerSight
	diagnostics []redactDiagnostic
}

func (r *redactRecorder) reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sights, r.handlers, r.diagnostics = nil, nil, nil
}

func (r *redactRecorder) snapshot() ([]redactSight, []redactHandlerSight, []redactDiagnostic) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.sights), slices.Clone(r.handlers), slices.Clone(r.diagnostics)
}

// sightsFor returns the sights of method.
func (r *redactRecorder) sightsFor(method string) []redactSight {
	sights, _, _ := r.snapshot()
	var out []redactSight
	for _, sight := range sights {
		if sight.method == method {
			out = append(out, sight)
		}
	}
	return out
}

// redactInspect encodes a view and reports its top-level _meta: whether it holds the registered key, the
// other members, and whether the encoding or the %+v text holds the canary.
func redactInspect(value any) (topKey, canary, printed bool, siblings []string) {
	defer func() {
		if recovered := recover(); recovered != nil {
			siblings = []string{fmt.Sprintf("inspect-panic: %v", recovered)}
		}
	}()
	body, err := codec.Marshal(value, codec.DefaultBounds())
	text := string(body)
	if err != nil {
		text = "marshal-error: " + err.Error()
	}
	var object map[string]any
	if json.Unmarshal(body, &object) == nil {
		if meta, ok := object["_meta"].(map[string]any); ok {
			for member := range meta {
				if member == redactKey {
					topKey = true
					continue
				}
				siblings = append(siblings, member)
			}
		}
	}
	slices.Sort(siblings)
	return topKey, strings.Contains(text, redactCanary), strings.Contains(fmt.Sprintf("%+v", value), redactCanary), siblings
}

func redactCtxPrinted(ctx context.Context) bool {
	return strings.Contains(fmt.Sprintf("%v|%+v", ctx, ctx), redactCanary)
}

// redactChain renders an error and everything it wraps.
func redactChain(err error) string {
	var parts []string
	for current := err; current != nil; {
		parts = append(parts, fmt.Sprintf("%T(%+v)", current, current))
		if joined, ok := current.(interface{ Unwrap() []error }); ok {
			for _, inner := range joined.Unwrap() {
				parts = append(parts, "{"+redactChain(inner)+"}")
			}
			break
		}
		current = errors.Unwrap(current)
	}
	return strings.Join(parts, " <- ")
}

// layer records what an owned layer sees, then forwards.
func (r *redactRecorder) layer(name string) Middleware {
	return func(next MethodHandler) MethodHandler {
		return func(ctx context.Context, method string, request Request) (any, error) {
			sight := r.see(ctx, name, method, request)
			result, err := next(ctx, method, request)
			if err != nil {
				r.mu.Lock()
				r.sights[sight].errText = redactChain(err)
				r.mu.Unlock()
			}
			return result, err
		}
	}
}

func (r *redactRecorder) see(ctx context.Context, name, method string, request Request) int {
	view := request.Parameters()
	topKey, canary, printed, siblings := redactInspect(view)
	_, redacted := RedactedMeta(ctx, redactKey)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sights = append(r.sights, redactSight{layer: name, method: method, topKey: topKey, canary: canary, printed: printed,
		redacted: redacted, siblings: siblings, view: view, request: request})
	return len(r.sights) - 1
}

func (r *redactRecorder) handler(ctx context.Context, kind string, params any, additional jsontext.Value, arguments string) {
	topKey, _, _, siblings := redactInspect(params)
	value, ok := RedactedMeta(ctx, redactKey)
	_, otherOK := RedactedMeta(ctx, redactOther)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.handlers = append(r.handlers, redactHandlerSight{kind: kind, topKey: topKey, siblings: siblings, additional: additional,
		value: value, ok: ok, otherOK: otherOK, ctxPrinted: redactCtxPrinted(ctx), arguments: arguments})
}

// redactFixture configures the fixture server.
type redactFixture struct {
	keys      []string   // registered with RedactMeta before any connection; none registers nothing
	admission Middleware // replaces the recording admission link when set
}

// newRedactServer builds a server with every owned layer recording, the tools t, deny (refused by
// Authorize), boom (panics) and strict (an inputSchema), the prompt pr, the resource file:///r, completion,
// a progress callback and a Diagnostics sink.
func newRedactServer(t *testing.T, rec *redactRecorder, fixture redactFixture) *Server {
	t.Helper()
	server, err := NewServer(&ServerOptions{
		Implementation: &p.Implementation{Name: "redact", Version: "1"},
		DeclareTools:   true, DeclarePrompts: true, DeclareResources: true,
		Diagnostics: func(ctx context.Context, event Diagnostic) {
			_, ok := RedactedMeta(ctx, redactKey)
			text := event.Detail + " " + redactChain(event.Cause)
			rec.mu.Lock()
			rec.diagnostics = append(rec.diagnostics, redactDiagnostic{event: event.Event, text: text, ok: ok, ctxPrinted: redactCtxPrinted(ctx)})
			rec.mu.Unlock()
		},
		Completion: func(ctx context.Context, request *RequestContext[p.CompleteRequestParams]) (*p.CompleteResult, error) {
			rec.handler(ctx, "completion", request.Params, request.Params.Meta.Additional[redactKey], "")
			return nil, errors.New("redact fixture: completion recorded")
		},
		Progress: func(ctx context.Context, params *p.ProgressNotificationParams) {
			rec.handler(ctx, "progress", params, nil, "")
		},
	})
	if err != nil {
		t.Fatalf("FAIL fixture NewServer: %v", err)
	}
	if len(fixture.keys) > 0 {
		if err := server.RedactMeta(fixture.keys...); err != nil {
			t.Fatalf("FAIL fixture RedactMeta(%q): %v", fixture.keys, err)
		}
	}
	if err := server.Observation(rec.layer("observe")); err != nil {
		t.Fatal(err)
	}
	authorize := rec.layer("authorize")
	if err := server.Authorize(func(next MethodHandler) MethodHandler {
		inner := authorize(next)
		return func(ctx context.Context, method string, request Request) (any, error) {
			if call, ok := request.Parameters().(*p.CallToolRequestParams); ok && call.Name == "deny" {
				rec.see(ctx, "authorize", method, request)
				return nil, typed(ErrProtocol, "redact fixture: denied", nil)
			}
			return inner(ctx, method, request)
		}
	}); err != nil {
		t.Fatal(err)
	}
	admission := fixture.admission
	if admission == nil {
		admission = rec.layer("admission")
	}
	if err := server.Admission(admission); err != nil {
		t.Fatal(err)
	}
	if err := server.UseMiddleware(rec.layer("user1"), rec.layer("user2")); err != nil {
		t.Fatal(err)
	}
	object := map[string]any{"type": "object"}
	record := func(ctx context.Context, request *ToolRequest, in jsontext.Value) (*p.CallToolResult, any, error) {
		rec.handler(ctx, "tool:"+request.Params.Name, request.Params, request.Params.Meta.Additional[redactKey], string(in))
		return nil, nil, nil
	}
	for _, name := range []string{"t", "deny"} {
		if err := AddTool(server, &ToolRegistration{Name: name, InputSchema: object}, record); err != nil {
			t.Fatal(err)
		}
	}
	if err := AddTool(server, &ToolRegistration{Name: "boom", InputSchema: object}, func(ctx context.Context, request *ToolRequest, in jsontext.Value) (*p.CallToolResult, any, error) {
		rec.handler(ctx, "tool:boom", request.Params, request.Params.Meta.Additional[redactKey], string(in))
		panic("redact fixture: boom")
	}); err != nil {
		t.Fatal(err)
	}
	strict := map[string]any{"type": "object", "properties": map[string]any{"n": map[string]any{"type": "integer"}}, "required": []any{"n"}}
	if err := AddTool(server, &ToolRegistration{Name: "strict", InputSchema: strict}, record); err != nil {
		t.Fatal(err)
	}
	if err := AddPrompt(server, &PromptRegistration{Name: "pr"}, func(ctx context.Context, request *PromptRequest) (*p.GetPromptResult, error) {
		rec.handler(ctx, "prompt", request.Params, request.Params.Meta.Additional[redactKey], "")
		return nil, errors.New("redact fixture: prompt recorded")
	}); err != nil {
		t.Fatal(err)
	}
	if err := AddResource(server, &ResourceRegistration{Name: "r", URI: "file:///r"}, func(ctx context.Context, request *ResourceRequest) (*p.ReadResourceResult, error) {
		rec.handler(ctx, "resource", request.Params, request.Params.Meta.Additional[redactKey], "")
		return nil, errors.New("redact fixture: resource recorded")
	}); err != nil {
		t.Fatal(err)
	}
	return server
}

// redactMeta builds a modern _meta body with extra members.
func redactMeta(extra string) string {
	if extra == "" {
		return `{` + redactModernMeta + `}`
	}
	return `{` + redactModernMeta + `,` + extra + `}`
}

// redactGrant is the _meta member carrying value under the registered key.
func redactGrant(value string) string { return `"` + redactKey + `":` + value }

// checkLayersClean reports a FAIL for every layer view of method that holds the key or the canary, or in
// whose context RedactedMeta reports a value, and for every expected layer that did not run.
func checkLayersClean(t *testing.T, name string, rec *redactRecorder, method string, expected []string) {
	t.Helper()
	sights := rec.sightsFor(method)
	ran := map[string]bool{}
	for _, sight := range sights {
		ran[sight.layer] = true
		if sight.topKey {
			t.Errorf("FAIL %s: layer %s saw the registered key in %s's _meta (siblings %v)", name, sight.layer, method, sight.siblings)
		}
		if sight.canary || sight.printed {
			t.Errorf("FAIL %s: layer %s saw the canary in %s (encoded %v, printed %v)", name, sight.layer, method, sight.canary, sight.printed)
		}
		if sight.redacted {
			t.Errorf("FAIL %s: RedactedMeta reported a value in layer %s's context", name, sight.layer)
		}
	}
	for _, layer := range expected {
		if !ran[layer] {
			t.Errorf("FAIL %s: layer %s did not run for %s", name, layer, method)
		}
	}
}

// onlyHandler returns the one handler sight of kind, or reports a FAIL.
func onlyHandler(t *testing.T, name string, rec *redactRecorder, kind string) (redactHandlerSight, bool) {
	t.Helper()
	_, handlers, _ := rec.snapshot()
	var found []redactHandlerSight
	for _, handler := range handlers {
		if handler.kind == kind {
			found = append(found, handler)
		}
	}
	if len(found) != 1 {
		t.Errorf("FAIL %s: %d %s handler runs, want 1", name, len(found), kind)
		return redactHandlerSight{}, false
	}
	return found[0], true
}

// TestRedactMetaRunsBeforeEveryLayer pins H04: the removal runs before Observation, Authorize, Admission and
// every UseMiddleware link, on a successful call and on rejected ones.
func TestRedactMetaRunsBeforeEveryLayer(t *testing.T) {
	cases := []struct {
		name, frame string
		expected    []string
	}{
		{"success", redactFrame(2, "tools/call", `{"_meta":`+redactMeta(redactGrant(`"`+redactCanary+`"`))+`,"name":"t","arguments":{}}`), redactLayers},
		{"authorize-rejects", redactFrame(3, "tools/call", `{"_meta":`+redactMeta(redactGrant(`"`+redactCanary+`"`))+`,"name":"deny","arguments":{}}`), []string{"observe", "authorize"}},
		{"canonical-rejection", redactFrame(4, "tools/call", `{"_meta":`+redactMeta(redactGrant(`"`+redactCanary+`"`)+`,"progressToken":{"a":1}`)+`,"name":"t","arguments":{}}`), []string{"observe"}},
	}
	for _, c := range cases {
		rec := &redactRecorder{}
		wire := newRedactWire(t, newRedactServer(t, rec, redactFixture{keys: []string{redactKey}}), false)
		rec.reset()
		reply := wire.call(c.frame)
		if strings.Contains(reply, redactCanary) {
			t.Errorf("FAIL %s: the reply holds the canary: %.300s", c.name, reply)
		}
		checkLayersClean(t, c.name, rec, "tools/call", c.expected)
	}
}

// TestRedactedKeyNeverInLayers pins H07: whatever JSON value the key carries, no layer view and not the
// handler's Params hold it, the other _meta members are kept, and several registered keys are all removed.
// Its raw-frame cases (the key twice, the key spelled with an escape) are redactRawFrameCases.
func TestRedactedKeyNeverInLayers(t *testing.T) {
	second := "com.example/second"
	values := []struct{ name, value string }{
		{"string", `"` + redactCanary + `"`},
		{"number", `4242424242`},
		{"object", `{"secret":"` + redactCanary + `"}`},
		{"array", `["` + redactCanary + `",1]`},
		{"true", `true`},
		{"null", `null`},
	}
	for _, v := range values {
		name := "value-" + v.name
		rec := &redactRecorder{}
		wire := newRedactWire(t, newRedactServer(t, rec, redactFixture{keys: []string{redactKey, second}}), false)
		rec.reset()
		extra := redactGrant(v.value) + `,"` + second + `":"` + redactCanary + `","progressToken":7,"` + redactOther + `":"kept"`
		reply := wire.call(redactFrame(2, "tools/call", `{"_meta":`+redactMeta(extra)+`,"name":"t","arguments":{}}`))
		if redactReplyError(reply) != "" {
			t.Errorf("FAIL %s: the call failed: %.300s", name, reply)
		}
		checkLayersClean(t, name, rec, "tools/call", redactLayers)
		for _, sight := range rec.sightsFor("tools/call") {
			if slices.Contains(sight.siblings, second) {
				t.Errorf("FAIL %s: layer %s saw the second registered key", name, sight.layer)
			}
			for _, kept := range []string{"io.modelcontextprotocol/protocolVersion", "progressToken", redactOther} {
				if !slices.Contains(sight.siblings, kept) {
					t.Errorf("FAIL %s: layer %s lost the _meta member %s (has %v)", name, sight.layer, kept, sight.siblings)
				}
			}
		}
		if handler, ok := onlyHandler(t, name, rec, "tool:t"); ok {
			if handler.topKey || slices.Contains(handler.siblings, second) {
				t.Errorf("FAIL %s: the handler's Params hold a registered key (siblings %v)", name, handler.siblings)
			}
			for _, kept := range []string{"io.modelcontextprotocol/protocolVersion", "progressToken", redactOther} {
				if !slices.Contains(handler.siblings, kept) {
					t.Errorf("FAIL %s: the handler's Params lost the _meta member %s (has %v)", name, kept, handler.siblings)
				}
			}
		}
	}
	redactRawFrameCases(t)
}

// TestRedactedMetaReachesHandler pins H08: the value reaches a tool, prompt, resource or completion handler
// of that request through RedactedMeta, and no layer's context; an unregistered key, a request without the
// key, and a context of no request report nothing.
func TestRedactedMetaReachesHandler(t *testing.T) {
	grant := `"` + redactCanary + `"`
	extra := redactGrant(grant) + `,"` + redactOther + `":"kept"`
	cases := []struct{ name, method, kind, params string }{
		{"tool", "tools/call", "tool:t", `{"_meta":` + redactMeta(extra) + `,"name":"t","arguments":{}}`},
		{"prompt", "prompts/get", "prompt", `{"_meta":` + redactMeta(extra) + `,"name":"pr"}`},
		{"resource", "resources/read", "resource", `{"_meta":` + redactMeta(extra) + `,"uri":"file:///r"}`},
		{"completion", "completion/complete", "completion", `{"_meta":` + redactMeta(extra) + `,"ref":{"type":"ref/prompt","name":"pr"},"argument":{"name":"a","value":"b"}}`},
	}
	for _, c := range cases {
		rec := &redactRecorder{}
		wire := newRedactWire(t, newRedactServer(t, rec, redactFixture{keys: []string{redactKey}}), false)
		rec.reset()
		wire.call(redactFrame(2, c.method, c.params))
		for _, sight := range rec.sightsFor(c.method) {
			if sight.redacted {
				t.Errorf("FAIL %s: RedactedMeta reported a value in layer %s's context", c.name, sight.layer)
			}
		}
		handler, ok := onlyHandler(t, c.name, rec, c.kind)
		if !ok {
			continue
		}
		if !handler.ok || string(handler.value) != grant {
			t.Errorf("FAIL %s: RedactedMeta in the handler = (%s, %v), want (%s, true)", c.name, handler.value, handler.ok, grant)
		}
		if handler.otherOK {
			t.Errorf("FAIL %s: RedactedMeta reported a value for the unregistered key %s", c.name, redactOther)
		}
	}
	rec := &redactRecorder{}
	wire := newRedactWire(t, newRedactServer(t, rec, redactFixture{keys: []string{redactKey}}), false)
	wire.call(redactFrame(2, "tools/call", `{"_meta":`+redactMeta(extra)+`,"name":"t","arguments":{}}`))
	rec.reset()
	wire.call(redactFrame(3, "tools/call", `{"_meta":`+redactMeta(`"`+redactOther+`":"kept"`)+`,"name":"t","arguments":{}}`))
	if handler, ok := onlyHandler(t, "next-request-without-key", rec, "tool:t"); ok && (handler.ok || handler.value != nil) {
		t.Errorf("FAIL next-request-without-key: RedactedMeta = (%s, %v) in a request that carried no key", handler.value, handler.ok)
	}
	if value, ok := RedactedMeta(context.Background(), redactKey); ok || value != nil {
		t.Errorf("FAIL no-request-context: RedactedMeta(context.Background()) = (%s, %v)", value, ok)
	}
}

// TestRedactedMetaMatchesUnredactedProjection pins H09: RedactedMeta returns exactly the bytes
// Params.Meta.Additional[key] holds for the same frame on a server with nothing registered; the grant object
// arrives sorted, without whitespace, each value byte for byte.
func TestRedactedMetaMatchesUnredactedProjection(t *testing.T) {
	secret := strings.Repeat("A", 21) + "-_" + strings.Repeat("z", 20)
	grant := `{ "secret": "` + secret + `", "grantId": "00112233445566778899aabbccddeeff", "expiresAt": "2026-12-15T10:00:00Z" }`
	wantGrant := `{"expiresAt":"2026-12-15T10:00:00Z","grantId":"00112233445566778899aabbccddeeff","secret":"` + secret + `"}`
	vectors := []struct{ name, sent, want string }{
		{"grant-object", grant, wantGrant},
		{"string-escapes", `"café <tag>"`, ""},
		{"big-integer", `9007199254740993`, ""},
		{"big-exponent", `1.5e300`, ""},
		{"array", `[1,"<",2]`, ""},
		{"null", `null`, ""},
	}
	for _, v := range vectors {
		frame := redactFrame(2, "tools/call", `{"_meta":`+redactMeta(redactGrant(v.sent)+`,"progressToken":7`)+`,"name":"t","arguments":{}}`)
		plain := &redactRecorder{}
		newRedactWire(t, newRedactServer(t, plain, redactFixture{}), false).call(frame)
		unredacted, ok := onlyHandler(t, v.name+"/unredacted", plain, "tool:t")
		if !ok {
			continue
		}
		rec := &redactRecorder{}
		newRedactWire(t, newRedactServer(t, rec, redactFixture{keys: []string{redactKey}}), false).call(frame)
		redacted, ok := onlyHandler(t, v.name, rec, "tool:t")
		if !ok {
			continue
		}
		if !redacted.ok {
			t.Errorf("FAIL %s: RedactedMeta reported no value", v.name)
			continue
		}
		if string(redacted.value) != string(unredacted.additional) {
			t.Errorf("FAIL %s: RedactedMeta = %s, the unredacted handler's bytes = %s", v.name, redacted.value, unredacted.additional)
		}
		if v.want != "" && string(redacted.value) != v.want {
			t.Errorf("FAIL %s: RedactedMeta = %s, want %s", v.name, redacted.value, v.want)
		}
		if !slices.Contains(redacted.siblings, "progressToken") {
			t.Errorf("FAIL %s: progressToken lost (siblings %v)", v.name, redacted.siblings)
		}
	}
}

// TestRedactedMetaNotPrinted pins H10: fmt of the handler's context, and of the context the Diagnostics sink
// receives on a tool panic, holds the value yet never prints it.
func TestRedactedMetaNotPrinted(t *testing.T) {
	rec := &redactRecorder{}
	wire := newRedactWire(t, newRedactServer(t, rec, redactFixture{keys: []string{redactKey}}), false)
	rec.reset()
	wire.call(redactFrame(2, "tools/call", `{"_meta":`+redactMeta(redactGrant(`"`+redactCanary+`"`))+`,"name":"t","arguments":{}}`))
	if handler, ok := onlyHandler(t, "handler-context", rec, "tool:t"); ok {
		if !handler.ok {
			t.Errorf("FAIL handler-context: the handler's context holds no redacted value, so its printing proves nothing")
		}
		if handler.ctxPrinted {
			t.Errorf("FAIL handler-context: fmt of the handler's context prints the canary")
		}
	}
	rec.reset()
	wire.call(redactFrame(3, "tools/call", `{"_meta":`+redactMeta(redactGrant(`"`+redactCanary+`"`))+`,"name":"boom","arguments":{}}`))
	_, _, diagnostics := rec.snapshot()
	panics := 0
	for _, event := range diagnostics {
		if event.event != DiagnosticToolPanic {
			continue
		}
		panics++
		if !event.ok {
			t.Errorf("FAIL sink-context: the sink's context holds no redacted value, so its printing proves nothing")
		}
		if event.ctxPrinted {
			t.Errorf("FAIL sink-context: fmt of the sink's context prints the canary")
		}
	}
	if panics != 1 {
		t.Errorf("FAIL sink-context: %d tool-panic events, want 1", panics)
	}
}

// TestRedactMetaRejectionPaths pins H11: no library rejection, observed error chain, wire message or
// diagnostic holds the value.
func TestRedactMetaRejectionPaths(t *testing.T) {
	grant := redactGrant(`"` + redactCanary + `"`)
	cases := []struct{ name, params string }{
		{"progressToken-object", `{"_meta":` + redactMeta(grant+`,"progressToken":{"a":1}`) + `,"name":"t","arguments":{}}`},
		{"arguments-string", `{"_meta":` + redactMeta(grant) + `,"name":"t","arguments":"x"}`},
		{"unknown-tool", `{"_meta":` + redactMeta(grant) + `,"name":"nosuchtool","arguments":{}}`},
		{"input-schema", `{"_meta":` + redactMeta(grant) + `,"name":"strict","arguments":{}}`},
		{"tool-panic", `{"_meta":` + redactMeta(grant) + `,"name":"boom","arguments":{}}`},
	}
	for _, c := range cases {
		rec := &redactRecorder{}
		wire := newRedactWire(t, newRedactServer(t, rec, redactFixture{keys: []string{redactKey}}), false)
		rec.reset()
		reply := wire.call(redactFrame(2, "tools/call", c.params))
		if reply == "<timeout>" || reply == "<closed>" {
			t.Errorf("FAIL %s: no reply (%s)", c.name, reply)
		}
		if strings.Contains(reply, redactCanary) {
			t.Errorf("FAIL %s: the wire message holds the canary: %.300s", c.name, reply)
		}
		sights, _, diagnostics := rec.snapshot()
		for _, sight := range sights {
			if strings.Contains(sight.errText, redactCanary) {
				t.Errorf("FAIL %s: layer %s observed an error chain holding the canary: %.300s", c.name, sight.layer, sight.errText)
			}
		}
		for _, event := range diagnostics {
			if strings.Contains(event.text, redactCanary) {
				t.Errorf("FAIL %s: diagnostic %s holds the canary", c.name, event.event)
			}
		}
	}
}

// TestRedactMetaRegistration pins H14 and H15: what RedactMeta refuses and accepts, that a refused call
// registers nothing, and that a key registered after Connect strips the next call.
func TestRedactMetaRegistration(t *testing.T) {
	if err := (*Server)(nil).RedactMeta(redactKey); err == nil {
		t.Errorf("FAIL nil-server: RedactMeta on a nil server returned nil")
	}
	rejected := []struct {
		name string
		keys []string
	}{
		{"no-keys", nil},
		{"empty-key", []string{""}},
		{"invalid-utf8", []string{"com.example/\xff"}},
		{"bad key", []string{"bad key"}},
		{"-x", []string{"-x"}},
		{"x-", []string{"x-"}},
		{"com./x", []string{"com./x"}},
		{"1com/x", []string{"1com/x"}},
		{"/x", []string{"/x"}},
		{"io.modelcontextprotocol/x", []string{"io.modelcontextprotocol/x"}},
		{"dev.mcp/x", []string{"dev.mcp/x"}},
		{"org.modelcontextprotocol.api/x", []string{"org.modelcontextprotocol.api/x"}},
		{"com.mcp.tools/x", []string{"com.mcp.tools/x"}},
		{"dev.MCP/x", []string{"dev.MCP/x"}},
		{"progressToken", []string{"progressToken"}},
	}
	for _, c := range rejected {
		server := newBareRedactServer(t)
		if err := server.RedactMeta(c.keys...); err == nil {
			t.Errorf("FAIL %s: RedactMeta(%q) returned nil, want an error", c.name, c.keys)
		}
	}
	accepted := []struct {
		name string
		keys []string
	}{
		{"grant-key", []string{redactKey}},
		{"com.example.mcp/x", []string{"com.example.mcp/x"}},
		{"x", []string{"x"}},
		{"com.example/", []string{"com.example/"}},
		{"repeated-in-one-call", []string{redactKey, redactKey}},
	}
	for _, c := range accepted {
		server := newBareRedactServer(t)
		if err := server.RedactMeta(c.keys...); err != nil {
			t.Errorf("FAIL %s: RedactMeta(%q) = %v, want nil", c.name, c.keys, err)
		}
	}
	server := newBareRedactServer(t)
	if err := server.RedactMeta(redactKey); err != nil {
		t.Errorf("FAIL already-registered: first RedactMeta = %v", err)
	}
	if err := server.RedactMeta(redactKey); err != nil {
		t.Errorf("FAIL already-registered: second RedactMeta = %v, want nil", err)
	}

	frame := redactFrame(2, "tools/call", `{"_meta":`+redactMeta(redactGrant(`"`+redactCanary+`"`))+`,"name":"t","arguments":{}}`)
	// A refused call registers nothing, not even its valid keys.
	rec := &redactRecorder{}
	mixed := newRedactServer(t, rec, redactFixture{})
	if err := mixed.RedactMeta(redactKey, "bad key"); err == nil {
		t.Errorf("FAIL refused-call-registers-nothing: RedactMeta(valid, %q) returned nil", "bad key")
	}
	wire := newRedactWire(t, mixed, false)
	rec.reset()
	wire.call(frame)
	if sights := rec.sightsFor("tools/call"); len(sights) == 0 || !sights[0].topKey {
		t.Errorf("FAIL refused-call-registers-nothing: the valid key of a refused call was registered (observation saw no key)")
	}

	// after-connect (H15): the next call after RedactMeta returns is stripped.
	rec = &redactRecorder{}
	late := newRedactServer(t, rec, redactFixture{})
	wire = newRedactWire(t, late, false)
	rec.reset()
	wire.call(frame)
	if sights := rec.sightsFor("tools/call"); len(sights) == 0 || !sights[0].topKey {
		t.Errorf("FAIL after-connect: before registration observation should see the key (the detector is blind)")
	}
	if err := late.RedactMeta(redactKey); err != nil {
		t.Errorf("FAIL after-connect: RedactMeta after Connect = %v", err)
	}
	rec.reset()
	wire.call(redactFrame(3, "tools/call", `{"_meta":`+redactMeta(redactGrant(`"`+redactCanary+`"`))+`,"name":"t","arguments":{}}`))
	checkLayersClean(t, "after-connect", rec, "tools/call", redactLayers)
}

func newBareRedactServer(t *testing.T) *Server {
	t.Helper()
	server, err := NewServer(&ServerOptions{Implementation: &p.Implementation{Name: "redact", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	return server
}

// TestRedactMetaConcurrentRequests pins H16 and H17: 64 concurrent calls, each with its own grant, are all
// stripped before any is dispatched (an Admission barrier holds them), each handler reads its own grant, and
// no layer sees any; on the in-memory and the stream pair.
func TestRedactMetaConcurrentRequests(t *testing.T) {
	const calls = 64
	for _, mode := range []string{"memory", "stream"} {
		rec := &redactRecorder{}
		var arrived sync.WaitGroup
		arrived.Add(calls)
		release := make(chan struct{})
		reached := make(chan struct{})
		go func() { arrived.Wait(); close(reached) }()
		admission := rec.layer("admission")
		barrier := func(next MethodHandler) MethodHandler {
			inner := admission(next)
			return func(ctx context.Context, method string, request Request) (any, error) {
				if method == "tools/call" {
					arrived.Done()
					<-release
				}
				return inner(ctx, method, request)
			}
		}
		server := newRedactServer(t, rec, redactFixture{keys: []string{redactKey}, admission: barrier})
		var client *ClientSession
		if mode == "memory" {
			client = connectLive(t, server, nil).client
		} else {
			client = redactStreamClient(t, server)
		}
		rec.reset()
		var wg sync.WaitGroup
		for i := range calls {
			wg.Go(func() {
				_, _ = client.CallToolWithParams(liveContext(t), &p.CallToolRequestParams{Name: "t",
					Arguments: p.Present(p.CallToolRequestParamsFieldsArguments{Additional: map[string]jsontext.Value{"x": jsontext.Value(fmt.Sprintf(`"%d"`, i))}}),
					Meta:      p.RequestMetaObject{Additional: map[string]jsontext.Value{redactKey: jsontext.Value(fmt.Sprintf(`"%s-%d"`, redactCanary, i))}}})
			})
		}
		select {
		case <-reached:
		case <-time.After(30 * time.Second):
			t.Errorf("FAIL %s: the %d calls did not all reach the Admission barrier within 30 s", mode, calls)
		}
		close(release)
		wg.Wait()
		for _, sight := range rec.sightsFor("tools/call") {
			if sight.topKey || sight.canary {
				t.Errorf("FAIL %s: layer %s saw a grant", mode, sight.layer)
				break
			}
		}
		_, handlers, _ := rec.snapshot()
		if len(handlers) != calls {
			t.Errorf("FAIL %s: %d handler runs, want %d", mode, len(handlers), calls)
		}
		mismatched := 0
		for _, handler := range handlers {
			var in struct {
				X string `json:"x"`
			}
			_ = json.Unmarshal([]byte(handler.arguments), &in)
			if want := fmt.Sprintf(`"%s-%s"`, redactCanary, in.X); !handler.ok || string(handler.value) != want {
				mismatched++
			}
		}
		if mismatched > 0 {
			t.Errorf("FAIL %s: %d of %d handlers did not read their own grant", mode, mismatched, len(handlers))
		}
	}
}

// redactStreamClient connects a client to server over a transport.IO stream pair.
func redactStreamClient(t *testing.T, server *Server) *ClientSession {
	t.Helper()
	clientToServer, clientWriter := redactPipe()
	serverToClient, serverWriter := redactPipe()
	serverHandle, err := transport.IO(clientToServer, serverWriter, nil)
	if err != nil {
		t.Fatal(err)
	}
	clientHandle, err := transport.IO(serverToClient, clientWriter, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := liveContext(t)
	session, err := server.Connect(ctx, serverHandle)
	if err != nil {
		t.Fatal(err)
	}
	client, err := NewClient(&ClientOptions{Implementation: &p.Implementation{Name: "redact-client", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	clientSession, err := client.Connect(ctx, clientHandle)
	if err != nil {
		t.Fatalf("FAIL stream client connect: %v", err)
	}
	t.Cleanup(func() { _ = clientSession.Close(); _ = session.Close() })
	return clientSession
}

// redactHTTPClient connects a client to server over HTTP with JSON responses.
func redactHTTPClient(t *testing.T, server *Server) *ClientSession {
	t.Helper()
	handler, err := server.HTTPHandler(&HTTPServerOptions{JSONResponse: true})
	if err != nil {
		t.Fatal(err)
	}
	listener := httptest.NewServer(handler)
	t.Cleanup(listener.Close)
	handle, err := transport.HTTPClient(listener.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	client, err := NewClient(&ClientOptions{Implementation: &p.Implementation{Name: "redact-http", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	session, err := client.Connect(liveContext(t), handle)
	if err != nil {
		t.Fatalf("FAIL HTTP connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// redactSDKToolCall is a received modern go-sdk tools/call request carrying the key and a sibling member. Its
// _meta carries the 2026-07-28 members, so the owned decode accepts it and observation would see its view.
func redactSDKToolCall() *sdk.CallToolRequest {
	return &sdk.CallToolRequest{Params: &sdk.CallToolParamsRaw{
		Meta: sdk.Meta{
			"io.modelcontextprotocol/protocolVersion":    "2026-07-28",
			"io.modelcontextprotocol/clientCapabilities": map[string]any{},
			redactKey:   redactCanary,
			redactOther: "kept",
		}, Name: "t", Arguments: json.RawMessage(`{}`)}}
}

// TestRedactMetaReceivedRequestUnchanged pins H16's copy: the received go-sdk request is never mutated. The
// strip helper's source keeps the key while its result lacks it; on a live server an outer go-sdk
// middleware's request still holds the key after the call, while observation saw none.
func TestRedactMetaReceivedRequestUnchanged(t *testing.T) {
	source := redactSDKToolCall()
	forwarded, held, err := stripMeta(source, []string{redactKey}, copyRequestParams)
	switch {
	case err != nil:
		t.Errorf("FAIL direct: stripMeta = %v", err)
	case forwarded == nil:
		t.Errorf("FAIL direct: stripMeta forwarded nil")
	default:
		if _, present := forwarded.GetParams().GetMeta()[redactKey]; present {
			t.Errorf("FAIL direct: the forwarded request still holds the key")
		}
		if held == nil {
			t.Errorf("FAIL direct: no value was held")
		}
	}
	if source.Params.Meta[redactKey] != redactCanary || source.Params.Meta[redactOther] != "kept" {
		t.Errorf("FAIL direct: the received request was changed: %v", source.Params.Meta)
	}

	rec := &redactRecorder{}
	server := newRedactServer(t, rec, redactFixture{keys: []string{redactKey}})
	var outerMu sync.Mutex
	var outerAfter []bool
	server.sdk.AddReceivingMiddleware(func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, request sdk.Request) (sdk.Result, error) {
			result, err := next(ctx, method, request)
			if method == "tools/call" {
				_, present := request.GetParams().GetMeta()[redactKey]
				outerMu.Lock()
				outerAfter = append(outerAfter, present)
				outerMu.Unlock()
			}
			return result, err
		}
	})
	wire := newRedactWire(t, server, false)
	rec.reset()
	wire.call(redactFrame(2, "tools/call", `{"_meta":`+redactMeta(redactGrant(`"`+redactCanary+`"`))+`,"name":"t","arguments":{}}`))
	outerMu.Lock()
	after := slices.Clone(outerAfter)
	outerMu.Unlock()
	if len(after) != 1 || !after[0] {
		t.Errorf("FAIL live: the outer go-sdk middleware's request after the call holds the key: %v, want [true]", after)
	}
	checkLayersClean(t, "live", rec, "tools/call", redactLayers)
}

// TestStripMetaFailsClosed pins H18: when the request cannot be copied the message is rejected as ErrProtocol
// "rejected before user middleware"; Observation receives the empty RequestContext[p.JSONValue]{} and the
// rejection, never the source request's view; the message is never forwarded; nothing holds the canary.
func TestStripMetaFailsClosed(t *testing.T) {
	refuse := func(sdk.Request) (sdk.Request, sdk.Params, error) {
		return nil, nil, errors.New("redact test: copy refused")
	}
	forwarded, held, err := stripMeta(redactSDKToolCall(), []string{redactKey}, refuse)
	if err == nil {
		t.Errorf("FAIL direct: a refused copy returned no error")
	} else if strings.Contains(fmt.Sprintf("%+v", err), redactCanary) {
		t.Errorf("FAIL direct: the error holds the canary: %+v", err)
	}
	if forwarded != nil || held != nil {
		t.Errorf("FAIL direct: a refused copy forwarded %T and held %v", forwarded, held != nil)
	}

	rec := &redactRecorder{}
	server := newRedactServer(t, rec, redactFixture{keys: []string{redactKey}})
	dispatched := false
	dispatch := func(context.Context, string, sdk.Request) (sdk.Result, error) {
		dispatched = true
		return &sdk.CallToolResult{}, nil
	}
	_, err = server.liveReceivingWith(refuse)(dispatch)(context.Background(), "tools/call", redactSDKToolCall())
	if err == nil {
		t.Errorf("FAIL live: the message was answered without an error")
	} else if strings.Contains(redactChain(err), redactCanary) {
		t.Errorf("FAIL live: the returned error chain holds the canary")
	}
	if dispatched {
		t.Errorf("FAIL live: the message was dispatched")
	}
	sights := rec.sightsFor("tools/call")
	if len(sights) != 1 || sights[0].layer != "observe" {
		names := []string{}
		for _, sight := range sights {
			names = append(names, sight.layer)
		}
		t.Errorf("FAIL live: layers that ran = %v, want only observe", names)
	}
	for _, sight := range sights {
		if sight.layer != "observe" {
			continue
		}
		if !reflect.DeepEqual(sight.request, &RequestContext[p.JSONValue]{}) {
			t.Errorf("FAIL live: observation's request = %T %+v, want the empty RequestContext[p.JSONValue]{}", sight.request, sight.view)
		}
		if !strings.Contains(sight.errText, "rejected before user middleware") {
			t.Errorf("FAIL live: observation's error = %.300s, want ErrProtocol rejected before user middleware", sight.errText)
		}
		if strings.Contains(sight.errText, redactCanary) {
			t.Errorf("FAIL live: observation's error chain holds the canary")
		}
	}
}

// TestRedactMetaUnusedUnchanged pins H19: with nothing registered the strip helper returns the very request
// value it received, every layer sees the key as today, and a second Observation still errors.
func TestRedactMetaUnusedUnchanged(t *testing.T) {
	for name, keys := range map[string][]string{"nil-set": nil, "empty-set": {}} {
		source := redactSDKToolCall()
		forwarded, held, err := stripMeta(source, keys, copyRequestParams)
		if err != nil || held != nil {
			t.Errorf("FAIL %s: stripMeta = (held %v, %v), want (nil, nil)", name, held != nil, err)
		}
		if forwarded != sdk.Request(source) {
			t.Errorf("FAIL %s: stripMeta returned a different request value", name)
		}
	}
	rec := &redactRecorder{}
	server := newRedactServer(t, rec, redactFixture{})
	wire := newRedactWire(t, server, false)
	rec.reset()
	wire.call(redactFrame(2, "tools/call", `{"_meta":`+redactMeta(redactGrant(`"`+redactCanary+`"`))+`,"name":"t","arguments":{}}`))
	sights := rec.sightsFor("tools/call")
	if len(sights) != len(redactLayers) {
		t.Errorf("FAIL layers-as-today: %d layer sights, want %d", len(sights), len(redactLayers))
	}
	for _, sight := range sights {
		if !sight.topKey {
			t.Errorf("FAIL layers-as-today: layer %s did not see the key with nothing registered", sight.layer)
		}
	}
	if handler, ok := onlyHandler(t, "layers-as-today", rec, "tool:t"); ok && (!handler.topKey || handler.ok) {
		t.Errorf("FAIL layers-as-today: handler Params key %v, RedactedMeta %v; want true, false", handler.topKey, handler.ok)
	}
	if err := server.Observation(rec.layer("again")); err == nil || !strings.Contains(err.Error(), "already installed") {
		t.Errorf("FAIL second-observation: %v, want mcp: observation already installed", err)
	}
}

// TestRedactMetaBothEras pins H20: the same on a legacy raw session, a modern in-memory pair and a modern
// HTTP JSON pair.
func TestRedactMetaBothEras(t *testing.T) {
	grant := `"` + redactCanary + `"`
	for _, mode := range []string{"legacy-raw", "memory", "http-json"} {
		rec := &redactRecorder{}
		server := newRedactServer(t, rec, redactFixture{keys: []string{redactKey}})
		switch mode {
		case "legacy-raw":
			wire := newRedactWire(t, server, true)
			rec.reset()
			wire.call(`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"_meta":{` + redactGrant(grant) + `},"name":"t","arguments":{}}}`)
		default:
			var client *ClientSession
			if mode == "memory" {
				client = connectLive(t, server, nil).client
			} else {
				client = redactHTTPClient(t, server)
			}
			rec.reset()
			if _, err := client.CallToolWithParams(liveContext(t), &p.CallToolRequestParams{Name: "t",
				Meta: p.RequestMetaObject{Additional: map[string]jsontext.Value{redactKey: jsontext.Value(grant)}}}); err != nil {
				t.Errorf("FAIL %s: call: %v", mode, err)
			}
		}
		checkLayersClean(t, mode, rec, "tools/call", redactLayers)
		if handler, ok := onlyHandler(t, mode, rec, "tool:t"); ok {
			if handler.topKey {
				t.Errorf("FAIL %s: the handler's Params hold the key", mode)
			}
			if !handler.ok || string(handler.value) != grant {
				t.Errorf("FAIL %s: RedactedMeta in the handler = (%s, %v), want (%s, true)", mode, handler.value, handler.ok, grant)
			}
		}
	}
}

// TestRedactMetaRequestStateUnaffected pins H21 (characterization): _meta is outside the sealed state's
// binding, so a state sealed on a round carrying one grant opens on a round carrying another, both directly
// and on a live server with the key registered.
func TestRedactMetaRequestStateUnaffected(t *testing.T) {
	sealer, err := NewStateSealer([][]byte{stateKey(7)}, nil)
	if err != nil {
		t.Fatalf("FAIL NewStateSealer: %v", err)
	}
	round := func(grant, state string) *ToolRequest {
		body := `{"name":"book","arguments":{"n":1},"_meta":` + redactMeta(redactGrant(`"`+grant+`"`))
		if state != "" {
			body += `,"requestState":"` + state + `"`
		}
		return &ToolRequest{Params: decodeOwned[p.CallToolRequestParams](t, body+`}`)}
	}
	state, err := SealState(sealer, round(redactCanary+"-A", ""), "", map[string]int{"step": 1})
	if err != nil {
		t.Fatalf("FAIL direct: SealState: %v", err)
	}
	if opened, err := OpenState(sealer, round(redactCanary+"-B", state), "", nil); !opened || err != nil {
		t.Errorf("FAIL direct: OpenState with another grant = (%v, %v), want (true, nil)", opened, err)
	}

	server, err := NewServer(&ServerOptions{Implementation: &p.Implementation{Name: "redact", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := server.RedactMeta(redactKey); err != nil {
		t.Fatalf("FAIL live: RedactMeta: %v", err)
	}
	var mu sync.Mutex
	opened := []bool{}
	if err := AddTool(server, &ToolRegistration{Name: "book", InputSchema: map[string]any{"type": "object"}}, func(ctx context.Context, request *ToolRequest, _ jsontext.Value) (*p.CallToolResult, any, error) {
		ok, err := OpenState(sealer, request, "", nil)
		if err != nil {
			return nil, nil, err
		}
		mu.Lock()
		opened = append(opened, ok)
		mu.Unlock()
		if ok {
			return nil, nil, nil
		}
		sealed, err := SealState(sealer, request, "", map[string]int{"step": 1})
		if err != nil {
			return nil, nil, err
		}
		result, err := InputRequired(nil, sealed)
		if err != nil {
			return nil, nil, err
		}
		return nil, nil, request.RequireInput(result)
	}); err != nil {
		t.Fatal(err)
	}
	wire := newRedactWire(t, server, false)
	first := wire.call(redactFrame(2, "tools/call", `{"_meta":`+redactMeta(redactGrant(`"`+redactCanary+`-A"`))+`,"name":"book","arguments":{"n":1}}`))
	var reply struct {
		Result struct {
			RequestState string `json:"requestState"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(first), &reply); err != nil || reply.Result.RequestState == "" {
		t.Fatalf("FAIL live: round 1 returned no requestState: %.300s", first)
	}
	second := wire.call(redactFrame(3, "tools/call", `{"_meta":`+redactMeta(redactGrant(`"`+redactCanary+`-B"`))+`,"name":"book","arguments":{"n":1},"requestState":"`+reply.Result.RequestState+`"}`))
	if message := redactReplyError(second); message != "" {
		t.Errorf("FAIL live: round 2 failed: %s", message)
	}
	mu.Lock()
	defer mu.Unlock()
	if !slices.Equal(opened, []bool{false, true}) {
		t.Errorf("FAIL live: OpenState per round = %v, want [false true]", opened)
	}
}
