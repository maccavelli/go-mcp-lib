package mcp

// Tests of 0019-MADR-accept-a-legacy-ping-that-carries-no-params.md: a legacy-negotiated session answers
// ping whether its params are absent, null, empty or carry _meta (S1 to S4), and every other method keeps
// its validation (S6). The wire tests send raw newline-framed legacy frames through transport.IO over two
// pipes, as a stdio client does; no process is started and no network is used.

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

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
func TestMiddlewareRequestAbsentParams(t *testing.T) {
	ctx := context.Background()
	if _, err := middlewareRequest(ctx, "ping", &sdk.ServerRequest[*sdk.PingParams]{}); err != nil {
		t.Fatalf("ping with absent params: %v", err)
	}
	if _, err := middlewareRequest(ctx, "resources/subscribe", &sdk.ServerRequest[*sdk.SubscribeParams]{}); err == nil {
		t.Fatal("resources/subscribe with absent params was accepted; the tolerance must be ping's alone")
	}
}
