package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

// FA14: a legacy peer's logging notification is dropped and the session stays usable.
func TestClientIgnoresLegacyLogNotification(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	t.Cleanup(cancel)
	clientReader, peerWriter := io.Pipe()
	peerReader, clientWriter := io.Pipe()
	t.Cleanup(func() {
		_ = peerWriter.Close()
		_ = clientWriter.Close()
	})
	var wire bytes.Buffer
	var wireMu sync.Mutex
	sent := make(chan struct{})
	release := make(chan struct{})
	go legacyLogPeer(peerReader, peerWriter, &wire, &wireMu, release, sent)
	var mu sync.Mutex
	var seen []Diagnostic
	handle, err := transport.IO(clientReader, clientWriter, nil)
	if err != nil {
		t.Fatal(err)
	}
	client, err := NewClient(&ClientOptions{
		Implementation: &mcplib.Implementation{Name: "legacy-client", Version: "1"},
		Diagnostics: func(_ context.Context, event Diagnostic) {
			mu.Lock()
			seen = append(seen, event)
			mu.Unlock()
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	session, err := client.Connect(ctx, handle)
	if err != nil {
		t.Fatalf("FAIL connect to legacy peer: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	close(release)
	select {
	case <-sent:
	case <-ctx.Done():
		t.Fatal("FAIL peer did not send a logging notification")
	}
	wireMu.Lock()
	body := wire.Bytes()
	wireMu.Unlock()
	if !bytes.Contains(body, []byte(`"method":"notifications/message"`)) || !bytes.Contains(body, []byte("legacy-log-marker")) {
		t.Fatalf("FAIL peer did not put a logging notification on the wire\n%s", body)
	}
	if err := session.Probe(ctx); err != nil {
		t.Fatalf("FAIL session after a legacy logging notification: %v", err)
	}
	if err := session.Err(); err != nil {
		t.Fatalf("FAIL session recorded a terminal failure: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, event := range seen {
		cause := ""
		if event.Cause != nil {
			cause = event.Cause.Error()
		}
		if strings.Contains(event.Detail, "legacy-log-marker") || strings.Contains(cause, "legacy-log-marker") || strings.Contains(event.Event, "legacy-log-marker") {
			t.Errorf("FAIL logging notification was delivered: %+v", event)
		}
	}
}

// legacyLogPeer speaks the legacy handshake and then writes one
// notifications/message. It does not call a logging API.
func legacyLogPeer(reader io.Reader, writer io.WriteCloser, wire *bytes.Buffer, wireMu *sync.Mutex, release <-chan struct{}, sent chan<- struct{}) {
	go func() {
		<-release
		body := map[string]any{
			"jsonrpc": "2.0",
			"method":  "notifications/message",
			"params":  map[string]any{"level": "info", "data": "legacy-log-marker"},
		}
		encoded, err := json.Marshal(body)
		if err != nil {
			return
		}
		encoded = append(encoded, '\n')
		barrier, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": "barrier", "method": "ping"})
		if err != nil {
			return
		}
		barrier = append(barrier, '\n')
		wireMu.Lock()
		_, _ = wire.Write(encoded)
		wireMu.Unlock()
		_, _ = writer.Write(append(encoded, barrier...))
	}()
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 1<<20), 4<<20)
	for scanner.Scan() {
		var frame struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		if json.Unmarshal(scanner.Bytes(), &frame) != nil {
			continue
		}
		if frame.Method == "" && bytes.Equal(frame.ID, []byte(`"barrier"`)) {
			close(sent)
			continue
		}
		switch frame.Method {
		case "server/discover":
			legacyLogReply(writer, frame.ID, nil, map[string]any{
				"code": -32022, "message": "Unsupported protocol version",
				"data": map[string]any{"supported": []string{"2025-11-25"}, "requested": "2026-07-28"},
			})
		case "initialize":
			legacyLogReply(writer, frame.ID, map[string]any{
				"protocolVersion": "2025-11-25",
				"capabilities":    map[string]any{},
				"serverInfo":      map[string]any{"name": "legacy-peer", "version": "1"},
			}, nil)
		case "ping":
			legacyLogReply(writer, frame.ID, map[string]any{}, nil)
		default:
			if len(frame.ID) != 0 && string(frame.ID) != "null" {
				legacyLogReply(writer, frame.ID, map[string]any{}, nil)
			}
		}
	}
}

func legacyLogReply(writer io.Writer, id json.RawMessage, result any, rpcErr any) {
	message := map[string]any{"jsonrpc": "2.0", "id": id}
	if rpcErr != nil {
		message["error"] = rpcErr
	} else {
		message["result"] = result
	}
	body, err := json.Marshal(message)
	if err != nil {
		return
	}
	body = append(body, '\n')
	_, _ = writer.Write(body)
}
