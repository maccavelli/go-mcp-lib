package mcp

// Tests of 0032-MADR-move-the-go-sdk-pin-to-1-9-1.md rows U8 and U9: two go-sdk v1.9 defaults that go-mcp-lib's own
// checks already cover, pinned at go-mcp-lib's layer. U8: a missing required prompt argument is answered by
// go-mcp-lib's check, before go-sdk's own. U9: a client refuses notifications/resources/updated without params.

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"sync"
	"testing"

	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
)

// promptArgumentMessage is go-mcp-lib's own answer to a missing required prompt argument (checkPromptArguments);
// go-sdk's own check answers "missing required argument ...".
const promptArgumentMessage = "required prompt argument is missing"

func requiredArgumentServer(t *testing.T) *Server {
	t.Helper()
	server, err := NewServer(&ServerOptions{Implementation: &mcplib.Implementation{Name: "prompt-args", Version: "1"}, DeclareTools: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := AddPrompt(server, &PromptRegistration{Name: "greet", Arguments: []*mcplib.PromptArgument{{Name: "who", Required: true}}},
		func(context.Context, *PromptRequest) (*mcplib.GetPromptResult, error) {
			return &mcplib.GetPromptResult{Messages: []mcplib.PromptMessage{}, ResultType: "complete"}, nil
		}); err != nil {
		t.Fatal(err)
	}
	return server
}

func TestPromptMissingRequiredArgument(t *testing.T) {
	t.Run("modern", func(t *testing.T) {
		server := requiredArgumentServer(t)
		serverEnd, clientEnd := InMemoryTransport()
		ctx := liveContext(t)
		go func() { _, _ = server.Connect(ctx, serverEnd) }()
		client, err := NewClient(&ClientOptions{Implementation: &mcplib.Implementation{Name: "prompt-client", Version: "1"}})
		if err != nil {
			t.Fatal(err)
		}
		session, err := client.Connect(ctx, clientEnd)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = session.Close() }()
		_, err = session.GetPrompt(ctx, "greet", map[string]string{})
		var wire *jsonrpc.Error
		if !errors.As(err, &wire) || wire.Code != jsonrpc.CodeInvalidParams || !strings.Contains(wire.Message, promptArgumentMessage) {
			t.Errorf("FAIL modern prompts/get without its required argument: %v, want -32602 with go-mcp-lib's %q", err, promptArgumentMessage)
		}
	})
	t.Run("legacy", func(t *testing.T) {
		wire, err := newLinkedWire(requiredArgumentServer(t))
		if err != nil {
			t.Fatal(err)
		}
		defer wire.finish()
		if _, err := wire.call(legacyInitialize); err != nil {
			t.Fatal(err)
		}
		if err := wire.write(frame("", "notifications/initialized", "empty")); err != nil {
			t.Fatal(err)
		}
		reply, err := wire.call(`{"jsonrpc":"2.0","id":5,"method":"prompts/get","params":{"name":"greet","arguments":{}}}`)
		if err != nil {
			t.Fatal(err)
		}
		if reply.Error == nil || reply.Error.Code != jsonrpc.CodeInvalidParams || !strings.Contains(reply.Error.Message, promptArgumentMessage) {
			t.Errorf("FAIL legacy prompts/get without its required argument: %+v, want -32602 with go-mcp-lib's %q", reply.Error, promptArgumentMessage)
		}
	})
}

// rawPeer is the server side of a modern stream connection, scripted frame by frame.
type rawPeer struct {
	t      *testing.T
	conn   net.Conn
	reader *bufio.Reader
	mu     sync.Mutex
}

type rawFrame struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  json.RawMessage `json:"error"`
}

func (r *rawPeer) read() rawFrame {
	r.t.Helper()
	line, err := r.reader.ReadString('\n')
	if err != nil {
		r.t.Fatalf("raw peer read: %v", err)
	}
	var frame rawFrame
	if err := json.Unmarshal([]byte(line), &frame); err != nil {
		r.t.Fatalf("raw peer frame %q: %v", line, err)
	}
	return frame
}

func (r *rawPeer) write(frame string) {
	r.t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, err := r.conn.Write([]byte(frame + "\n")); err != nil {
		r.t.Fatalf("raw peer write: %v", err)
	}
}

const rawDiscoverResult = `{"resultType":"complete","supportedVersions":["2026-07-28"],"capabilities":{"tools":{},"resources":{"subscribe":true}},"serverInfo":{"name":"raw","version":"1"}}`

func TestClientRejectsParamlessResourceUpdated(t *testing.T) {
	serverEnd, clientEnd := net.Pipe()
	defer func() { _ = serverEnd.Close() }()
	peer := &rawPeer{t: t, conn: serverEnd, reader: bufio.NewReader(serverEnd)}
	handle, err := transport.IO(clientEnd, clientEnd, nil)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var updated []string
	barrier := make(chan struct{})
	client, err := NewClient(&ClientOptions{
		Implementation: &mcplib.Implementation{Name: "updates", Version: "1"},
		ResourceUpdated: func(_ context.Context, params *mcplib.ResourceUpdatedNotificationParams) {
			uri := "<nil params>"
			if params != nil {
				uri = params.URI
			}
			mu.Lock()
			updated = append(updated, uri)
			mu.Unlock()
			if uri == "test://barrier" {
				close(barrier)
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := liveContext(t)
	type connected struct {
		session *ClientSession
		err     error
	}
	done := make(chan connected, 1)
	go func() {
		session, err := client.Connect(ctx, handle)
		done <- connected{session, err}
	}()
	discover := peer.read()
	if discover.Method != "server/discover" {
		t.Fatalf("first client frame is %q, want server/discover", discover.Method)
	}
	peer.write(`{"jsonrpc":"2.0","id":` + string(discover.ID) + `,"result":` + rawDiscoverResult + `}`)
	result := <-done
	if result.err != nil {
		t.Fatal(result.err)
	}
	session := result.session
	defer func() { _ = session.Close() }()
	// Client notifications are handled in order, one at a time (go-sdk v1.9.1 client.go handles only a call
	// asynchronously), so once the barrier's callback ran, the paramless notification was already decided.
	peer.write(`{"jsonrpc":"2.0","method":"notifications/resources/updated"}`)
	peer.write(`{"jsonrpc":"2.0","method":"notifications/resources/updated","params":{"uri":"test://barrier"}}`)
	select {
	case <-barrier:
	case <-ctx.Done():
		t.Fatal("FAIL the barrier notification never reached ResourceUpdated")
	}
	mu.Lock()
	got := append([]string(nil), updated...)
	mu.Unlock()
	if len(got) != 1 || got[0] != "test://barrier" {
		t.Errorf("FAIL ResourceUpdated calls = %q, want exactly [test://barrier]: a paramless notification was delivered", got)
	}
	called := make(chan error, 1)
	go func() {
		_, err := session.CallTool(ctx, "noop", nil)
		called <- err
	}()
	call := peer.read()
	if call.Method != "tools/call" {
		t.Fatalf("client frame is %q, want tools/call", call.Method)
	}
	peer.write(`{"jsonrpc":"2.0","id":` + string(call.ID) + `,"result":{"resultType":"complete","content":[]}}`)
	if err := <-called; err != nil {
		t.Errorf("FAIL the session did not serve a call after the paramless notification: %v", err)
	}
}
