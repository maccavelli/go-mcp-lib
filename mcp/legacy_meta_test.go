package mcp

// 0029 R57 to R61 (OC2, owner ruling 2026-12-29: "Fix the client before
// v0.3.0"): a library client's requests on a legacy session carry none of the
// three _meta members the library stamps, so a library server does not route
// them as modern (EI06). A modern session is unchanged. Every leg reads the
// requests the client put on the wire.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/maccavelli/go-mcp-lib/codec"
	"github.com/maccavelli/go-mcp-lib/internal/transporthandle"
	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
)

const legacyRevision = "2025-11-25"

var libraryMetaMembers = []string{
	"io.modelcontextprotocol/protocolVersion",
	"io.modelcontextprotocol/clientCapabilities",
	"io.modelcontextprotocol/clientInfo",
}

// wireRecord keeps every frame a client sent.
type wireRecord struct {
	mu     sync.Mutex
	frames [][]byte
}

func (w *wireRecord) add(frame []byte) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.frames = append(w.frames, bytes.Clone(bytes.TrimSpace(frame)))
}

// since returns the requests recorded after the first n frames, and the frame
// count. Connect's own server/discover and initialize are left out: no
// revision is negotiated yet, and the client leaves them alone (R59).
func (w *wireRecord) since(t *testing.T, n int) ([]sentRequest, int) {
	t.Helper()
	w.mu.Lock()
	defer w.mu.Unlock()
	var requests []sentRequest
	for _, frame := range w.frames[n:] {
		if len(frame) == 0 {
			continue
		}
		var message sentRequest
		if err := json.Unmarshal(frame, &message); err != nil {
			t.Fatalf("FAIL the client sent a frame that is not a message: %v: %s", err, frame)
		}
		if message.ID == nil || message.Method == "" || message.Method == "initialize" || message.Method == "server/discover" {
			continue
		}
		requests = append(requests, message)
	}
	return requests, len(w.frames)
}

type sentRequest struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params struct {
		Meta *map[string]json.RawMessage `json:"_meta"`
	} `json:"params"`
}

// recordedHTTP serves server over streamable HTTP and connects a client whose
// era cache holds versions[0] (none for an ordinary client).
func recordedHTTP(t *testing.T, client *Client, server *Server, wire *wireRecord, versions []string) *ClientSession {
	t.Helper()
	handler, err := server.HTTPHandler(&HTTPServerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	listener := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, err := io.ReadAll(request.Body)
		if err != nil {
			t.Errorf("FAIL recording a request: %v", err)
		}
		if request.Method == http.MethodPost {
			wire.add(body)
		}
		request.Body = io.NopCloser(bytes.NewReader(body))
		handler.ServeHTTP(writer, request)
	}))
	t.Cleanup(listener.Close)
	handle, err := transporthandle.HTTPClient(listener.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(versions) != 0 {
		client.rememberEra(transporthandle.Origin(handle), versions[0])
	}
	session, err := client.Connect(liveContext(t), handle)
	if err != nil {
		t.Fatalf("FAIL HTTP connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// recordedStream connects a client to server over transport.IO through a relay
// that records the client's frames. With legacy, the relay answers
// server/discover itself with "method not found", as a legacy server does, so
// the client initializes a legacy session.
func recordedStream(t *testing.T, client *Client, server *Server, wire *wireRecord, legacy bool) *ClientSession {
	t.Helper()
	clientReader, serverWriter := io.Pipe()
	serverReader, relayWriter := io.Pipe()
	relayReader, clientWriter := io.Pipe()
	t.Cleanup(func() {
		for _, end := range []io.Closer{clientReader, serverWriter, serverReader, relayWriter, relayReader, clientWriter} {
			_ = end.Close()
		}
	})
	go func() {
		defer func() { _ = relayWriter.Close() }()
		lines := bufio.NewReader(relayReader)
		for {
			frame, err := lines.ReadBytes('\n')
			if err != nil {
				return
			}
			wire.add(frame)
			var message sentRequest
			if legacy && json.Unmarshal(frame, &message) == nil && message.Method == "server/discover" {
				reply := `{"jsonrpc":"2.0","id":` + string(message.ID) + `,"error":{"code":-32601,"message":"Method not found"}}` + "\n"
				if _, err := io.WriteString(serverWriter, reply); err != nil {
					return
				}
				continue
			}
			if _, err := relayWriter.Write(frame); err != nil {
				return
			}
		}
	}()
	serverHandle, err := transporthandle.IO(serverReader, serverWriter, transporthandle.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	clientHandle, err := transporthandle.IO(clientReader, clientWriter, transporthandle.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	served := make(chan error, 1)
	go func() {
		session, err := server.Connect(context.Background(), serverHandle)
		served <- err
		if err == nil {
			t.Cleanup(func() { _ = session.Close() })
		}
	}()
	if err := <-served; err != nil {
		t.Fatalf("FAIL stream server connect: %v", err)
	}
	session, err := client.Connect(liveContext(t), clientHandle)
	if err != nil {
		t.Fatalf("FAIL stream connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// metaServer has one tool that reports what its handler saw in _meta.
func metaServer(t *testing.T) *Server {
	t.Helper()
	server := newTestServer(t)
	if err := AddTool(server, &ToolRegistration{Name: "seen"}, func(_ context.Context, request *ToolRequest, _ map[string]any) (*mcplib.CallToolResult, any, error) {
		return TextResult(request.Params.Meta.IoModelcontextprotocolProtocolVersion), nil, nil
	}); err != nil {
		t.Fatal(err)
	}
	return server
}

// callerMeta sets all three library members and two of the caller's own.
func callerMeta(t *testing.T) mcplib.RequestMetaObject {
	t.Helper()
	var meta mcplib.RequestMetaObject
	body := `{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{},` +
		`"io.modelcontextprotocol/clientInfo":{"name":"caller","version":"9"},"progressToken":"caller-token","example.com/own":1}`
	if err := codec.Unmarshal([]byte(body), &meta, codec.DefaultBounds()); err != nil {
		t.Fatal(err)
	}
	return meta
}

// exerciseMeta sends every request kind the leg checks and then checks each one:
// revision is the session's, legacy says which side of R57/R58 it is on.
func exerciseMeta(t *testing.T, session *ClientSession, wire *wireRecord, legacy bool) {
	t.Helper()
	if session.legacy() != legacy {
		t.Fatalf("FAIL fixture: session legacy = %t, want %t", session.legacy(), legacy)
	}
	revision := session.sdk.InitializeResult().ProtocolVersion
	_, start := wire.since(t, 0)
	ctx := liveContext(t)
	result, err := session.CallTool(ctx, "seen", nil)
	if err != nil || textOf(result) != revision {
		t.Errorf("FAIL CallTool: the handler saw revision %q, want %q (err %v)", textOf(result), revision, err)
	}
	if _, err := session.CallToolWithParams(ctx, &mcplib.CallToolRequestParams{Name: "seen", Meta: callerMeta(t)}); err != nil {
		t.Errorf("FAIL CallToolWithParams: %v", err)
	}
	if _, err := session.ListTools(ctx); err != nil {
		t.Errorf("FAIL ListTools: %v", err)
	}
	if _, err := session.ListTools(ctx, &mcplib.PaginatedRequestParams{Meta: callerMeta(t)}); err != nil {
		t.Errorf("FAIL ListTools with _meta: %v", err)
	}
	if err := session.Probe(ctx); err != nil {
		t.Errorf("FAIL Probe: %v", err)
	}
	requests, _ := wire.since(t, start)
	var methods []string
	withCallerMeta := 0
	for _, request := range requests {
		methods = append(methods, request.Method)
		var meta map[string]json.RawMessage
		if request.Params.Meta != nil {
			meta = *request.Params.Meta
		}
		for _, member := range libraryMetaMembers {
			if _, present := meta[member]; present == legacy {
				t.Errorf("FAIL %s: %s present = %t on a session with legacy = %t", request.Method, member, present, legacy)
			}
		}
		if _, own := meta["example.com/own"]; own {
			withCallerMeta++
			if string(meta["progressToken"]) != `"caller-token"` || string(meta["example.com/own"]) != "1" {
				t.Errorf("FAIL %s: the caller's _meta members arrived as %s, %s", request.Method, meta["progressToken"], meta["example.com/own"])
			}
		} else if legacy && request.Params.Meta != nil {
			t.Errorf("FAIL %s: a request whose caller set no _meta carries _meta %v", request.Method, meta)
		}
	}
	probe := "server/discover"
	if legacy {
		probe = "ping"
	}
	want := []string{"tools/call", "tools/call", "tools/list", "tools/list"}
	if legacy {
		want = append(want, probe)
	}
	// server/discover is left out by since, so a modern Probe is not listed.
	for _, method := range want {
		if !slices.Contains(methods, method) {
			t.Errorf("FAIL no %s request was recorded: %v", method, methods)
		}
	}
	if withCallerMeta != 2 {
		t.Errorf("FAIL %d requests carried the caller's _meta, want 2: %v", withCallerMeta, methods)
	}
}

func TestLegacySessionCarriesNoRequestMeta(t *testing.T) {
	t.Run("http", func(t *testing.T) {
		wire := &wireRecord{}
		session := recordedHTTP(t, newBoundClient(t, nil), metaServer(t), wire, []string{legacyRevision})
		exerciseMeta(t, session, wire, true)
	})
	t.Run("stream", func(t *testing.T) {
		wire := &wireRecord{}
		session := recordedStream(t, newBoundClient(t, nil), metaServer(t), wire, true)
		exerciseMeta(t, session, wire, true)
	})
	t.Run("modern-unchanged", func(t *testing.T) {
		wire := &wireRecord{}
		exerciseMeta(t, recordedStream(t, newBoundClient(t, nil), metaServer(t), wire, false), wire, false)
		httpWire := &wireRecord{}
		exerciseMeta(t, recordedHTTP(t, newBoundClient(t, nil), metaServer(t), httpWire, nil), httpWire, false)
	})
	t.Run("one-client-both-eras", func(t *testing.T) {
		client := newBoundClient(t, nil)
		oldWire, newWire := &wireRecord{}, &wireRecord{}
		old := recordedHTTP(t, client, metaServer(t), oldWire, []string{legacyRevision})
		recent := recordedStream(t, client, metaServer(t), newWire, false)
		exerciseMeta(t, old, oldWire, true)
		exerciseMeta(t, recent, newWire, false)
		exerciseMeta(t, old, oldWire, true)
	})
}

// R61: the server's era routing is unchanged. A request that names a legacy
// revision in _meta, as an unfixed or foreign client sends, routes to the
// modern handler, which refuses the revision. go-sdk's legacy handler answers
// the same status and code, so the supported list, which names 2026-07-28 only
// from the modern handler, tells the two apart.
func TestEraLegacyRevisionInMetaRoutesModern(t *testing.T) {
	handler, err := metaServer(t).HTTPHandler(&HTTPServerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	listener := httptest.NewServer(handler)
	t.Cleanup(listener.Close)
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"` + legacyRevision + `"}}}`
	request, err := http.NewRequestWithContext(liveContext(t), http.MethodPost, listener.URL, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.Header.Set("MCP-Protocol-Version", legacyRevision)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	var reply struct {
		Error struct {
			Code int `json:"code"`
			Data struct {
				Supported []string `json:"supported"`
			} `json:"data"`
		} `json:"error"`
	}
	if err := json.NewDecoder(response.Body).Decode(&reply); err != nil {
		t.Fatalf("FAIL reply is not JSON: %v (status %d)", err, response.StatusCode)
	}
	if response.StatusCode != http.StatusBadRequest || reply.Error.Code != -32022 || !slices.Contains(reply.Error.Data.Supported, "2026-07-28") {
		t.Errorf("FAIL legacy revision in _meta: status %d code %d supported %v, want 400 and -32022 from the modern handler", response.StatusCode, reply.Error.Code, reply.Error.Data.Supported)
	}
}
