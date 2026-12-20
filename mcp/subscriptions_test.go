package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json/jsontext"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/maccavelli/go-mcp-lib/codec"
	"github.com/maccavelli/go-mcp-lib/internal/transporthandle"
	p "github.com/maccavelli/go-mcp-lib/protocol"
)

func endTestSession(t *testing.T, id p.RequestID, emit func(context.Context, []byte) error) (*ServerSession, *serverOperation) {
	t.Helper()
	key, err := requestIDKey(id)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	c := &serverConnection{failure: transporthandle.NewFailure(), changed: make(chan struct{}),
		listens: make(map[string]*serverOperation), operations: make(map[*serverOperation]struct{})}
	op := &serverOperation{connection: c, ctx: ctx, cancel: cancel, id: id, key: key, ready: true, listen: true}
	c.listens[key], c.operations[op] = op, struct{}{}
	c.failure.BindEmitter(emit)
	return c.view(), op
}

func subscriptionTestID(t *testing.T, body string) p.RequestID {
	t.Helper()
	var id p.RequestID
	if err := codec.Unmarshal([]byte(body), &id, codec.DefaultBounds()); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestSubscriptionEndParameters(t *testing.T) {
	for _, identity := range []string{`0`, `9007199254740993`, `"9007199254740993"`} {
		t.Run(identity, func(t *testing.T) {
			id := subscriptionTestID(t, identity)
			var frames [][]byte
			session, op := endTestSession(t, id, func(_ context.Context, body []byte) error {
				frames = append(frames, append([]byte(nil), body...))
				return nil
			})
			foreign := subscriptionTestID(t, `"foreign"`)
			for name, params := range map[string]*p.CancelledNotificationParams{
				"nil":        nil,
				"invalid-id": {},
				"foreign":    {RequestID: foreign},
				"conflicting-meta": {RequestID: id, Meta: p.Present(p.NotificationMetaObject{
					IoModelcontextprotocolSubscriptionID: p.Present(foreign)})},
			} {
				if err := session.EndSubscription(t.Context(), params); !errors.Is(err, ErrProtocol) {
					t.Errorf("FAIL SE03.%s: %v", name, err)
				}
			}
			op.ready = false
			if err := session.EndSubscription(t.Context(), &p.CancelledNotificationParams{RequestID: id}); !errors.Is(err, ErrProtocol) {
				t.Errorf("FAIL SE04.pre-ack: %v", err)
			}
			op.ready = true
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			if err := session.EndSubscription(ctx, &p.CancelledNotificationParams{RequestID: id}); !errors.Is(err, context.Canceled) || !errors.Is(err, ErrCancelled) {
				t.Errorf("FAIL SE08.expired: %v", err)
			}
			if len(frames) != 0 || op.ctx.Err() != nil {
				t.Errorf("FAIL SE03-08.rejection-mutated: frames=%d canceled=%v", len(frames), op.ctx.Err())
			}
			params := &p.CancelledNotificationParams{RequestID: id, Reason: p.Present(""),
				Additional: map[string]jsontext.Value{"test/extension": jsontext.Value(`{"exact":9007199254740993}`)},
				Meta:       p.Present(p.NotificationMetaObject{Additional: map[string]jsontext.Value{"test/meta": jsontext.Value(`false`)}})}
			if err := session.EndSubscription(t.Context(), params); err != nil {
				t.Errorf("FAIL SE05.valid: %v", err)
			}
			if len(frames) != 1 || op.ctx.Err() == nil {
				t.Errorf("FAIL SE01.exactly-one-and-stop: frames=%d canceled=%v", len(frames), op.ctx.Err())
			}
			for _, frame := range frames {
				var decoded p.CancelledNotification
				if err := codec.Unmarshal(frame, &decoded, codec.DefaultBounds()); err != nil {
					t.Errorf("FAIL SE05.wire: %v", err)
					continue
				}
				key, err := requestIDKey(decoded.Params.RequestID)
				meta, present := decoded.Params.Meta.Get()
				metaID, hasID := meta.IoModelcontextprotocolSubscriptionID.Get()
				metaKey, metaErr := requestIDKey(metaID)
				if err != nil || metaErr != nil || key != identity || !present || !hasID || metaKey != identity || !decoded.Params.Reason.IsPresent() {
					t.Errorf("FAIL SE05.identity-presence: key=%s meta=%s errors=%v,%v", key, metaKey, err, metaErr)
				}
				if string(decoded.Params.Additional["test/extension"]) != `{"exact":9007199254740993}` || string(meta.Additional["test/meta"]) != `false` {
					t.Error("FAIL SE05.extensions-lost")
				}
			}
			if err := session.EndSubscription(t.Context(), params); !errors.Is(err, ErrProtocol) || len(frames) != 1 {
				t.Errorf("FAIL SE07.repeated: %v frames=%d", err, len(frames))
			}
		})
	}
	if err := (*ServerSession)(nil).EndSubscription(t.Context(), nil); !errors.Is(err, ErrTransport) {
		t.Errorf("FAIL SE03.nil-session: %v", err)
	}
}

func TestSubscriptionEndConcurrency(t *testing.T) {
	id := subscriptionTestID(t, `"listen"`)
	var writes, wins atomic.Int32
	session, _ := endTestSession(t, id, func(context.Context, []byte) error { writes.Add(1); return nil })
	var group sync.WaitGroup
	for range 32 {
		group.Go(func() {
			err := session.EndSubscription(t.Context(), &p.CancelledNotificationParams{RequestID: id})
			if err == nil {
				wins.Add(1)
			} else if !errors.Is(err, ErrProtocol) {
				t.Errorf("FAIL SE07.loser: %v", err)
			}
		})
	}
	group.Wait()
	if writes.Load() != 1 || wins.Load() != 1 {
		t.Errorf("FAIL SE07.terminal-owner: writes=%d winners=%d", writes.Load(), wins.Load())
	}
	session, op := endTestSession(t, id, func(context.Context, []byte) error { writes.Add(1); return nil })
	if err := op.gate.Lock(t.Context()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	err := session.EndSubscription(ctx, &p.CancelledNotificationParams{RequestID: id})
	op.gate.Unlock()
	if !errors.Is(err, context.DeadlineExceeded) || op.ctx.Err() != nil || writes.Load() != 1 {
		t.Errorf("FAIL SE08.queued-end: err=%v handler=%v writes=%d", err, op.ctx.Err(), writes.Load())
	}
}

func TestSubscriptionReadyReentrant(t *testing.T) {
	callback := make(chan error, 1)
	server, err := NewServer(&ServerOptions{Implementation: &p.Implementation{Name: "reentrant", Version: "1"},
		SubscriptionReady: func(ctx context.Context, session *ServerSession, id p.RequestID) {
			callback <- session.EndSubscription(ctx, &p.CancelledNotificationParams{RequestID: id})
		}})
	if err != nil {
		t.Fatal(err)
	}
	if err := AddResource(server, &ResourceRegistration{Name: "data", URI: "test://data"},
		func(context.Context, *ResourceRequest) (*p.ReadResourceResult, error) {
			return nil, errors.New("not called")
		}); err != nil {
		t.Fatal(err)
	}
	a, b := net.Pipe()
	transport, err := transporthandle.IO(a, a, transporthandle.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := server.Connect(t.Context(), transport)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := b.Close(); err != nil {
			t.Errorf("FAIL SE01.peer-close: %v", err)
		}
		if err := session.Close(); err != nil && !errors.Is(err, io.EOF) {
			t.Errorf("FAIL SE01.session-close: %v", err)
		}
	})
	if err := b.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(b, `{"jsonrpc":"2.0","id":"reentrant","method":"subscriptions/listen","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}},"notifications":{"resourcesListChanged":true}}}`+"\n"); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(b)
	for index, expected := range []string{"notifications/subscriptions/acknowledged", "notifications/cancelled", ""} {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			t.Errorf("FAIL SE01.reentrant-wire.%d: %v", index, err)
			break
		}
		var message struct {
			Method string         `json:"method,omitzero"`
			Result jsontext.Value `json:"result,omitzero"`
		}
		if err := codec.Unmarshal(line, &message, codec.DefaultBounds()); err != nil || message.Method != expected || index == 2 && len(message.Result) == 0 {
			t.Errorf("FAIL SE01.reentrant-order.%d: %s %v", index, line, err)
		}
	}
	select {
	case err := <-callback:
		if err != nil {
			t.Errorf("FAIL SE04.reentrant: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Error("FAIL SE04.reentrant-deadlock")
	}
}

// subscriptionEndFrame is the server's small limit in TestSubscriptionEndOverFrame:
// small, so a cancellation just over it encodes in milliseconds under -race
// and EndSubscription's five-second bound never decides the outcome (D7).
const subscriptionEndFrame = 16 << 10

// sseEventFraming is what the HTTP carrier adds around a notification it
// emits on a listen's event stream: "event: message\ndata: " before the body
// and a blank line after it.
const sseEventFraming = len("event: message\ndata: ") + len("\n\n")

const subscriptionListenBody = `{"jsonrpc":"2.0","id":"listen","method":"subscriptions/listen","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}},"notifications":{"resourcesListChanged":true}}}`

type readiedListen struct {
	session *ServerSession
	id      p.RequestID
}

// subscriptionPeerDeadline is a hang guard from the test binary's own
// deadline, never a speed check; zero when the binary has none.
func subscriptionPeerDeadline(t *testing.T) time.Time {
	t.Helper()
	if deadline, ok := t.Deadline(); ok {
		return deadline.Add(-5 * time.Second)
	}
	return time.Time{}
}

// streamListen serves server over a real stream transport with limits and
// opens a listen from a raw peer. It returns each message the peer reads,
// without its newline.
func streamListen(t *testing.T, server *Server, limits transporthandle.Limits) <-chan []byte {
	t.Helper()
	a, b := net.Pipe()
	carrier, err := transporthandle.IO(a, a, limits)
	if err != nil {
		t.Fatal(err)
	}
	session, err := server.Connect(t.Context(), carrier)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := b.Close(); err != nil {
			t.Errorf("FAIL subscription-end: peer close: %v", err)
		}
		if err := session.Close(); err != nil && !errors.Is(err, io.EOF) {
			t.Errorf("FAIL subscription-end: session close: %v", err)
		}
	})
	if err := b.SetDeadline(subscriptionPeerDeadline(t)); err != nil {
		t.Fatal(err)
	}
	messages := make(chan []byte, 8)
	go func() {
		defer close(messages)
		reader := bufio.NewReader(b)
		for {
			line, err := reader.ReadBytes('\n')
			if err != nil {
				return
			}
			messages <- bytes.TrimSuffix(line, []byte{'\n'})
		}
	}()
	if _, err := io.WriteString(b, subscriptionListenBody+"\n"); err != nil {
		t.Fatal(err)
	}
	return messages
}

// httpListen serves server over the HTTP carrier with limits and opens a listen
// with a raw POST. It returns the data of each event the client reads.
func httpListen(t *testing.T, server *Server, limits transporthandle.Limits) <-chan []byte {
	t.Helper()
	handler, err := server.HTTPHandler(&HTTPServerOptions{Limits: limits})
	if err != nil {
		t.Fatal(err)
	}
	listener := httptest.NewServer(handler)
	t.Cleanup(listener.Close)
	ctx := t.Context()
	if deadline := subscriptionPeerDeadline(t); !deadline.IsZero() {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, deadline)
		t.Cleanup(cancel)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, listener.URL, strings.NewReader(subscriptionListenBody))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.Header.Set("MCP-Protocol-Version", p.ProtocolRevision)
	request.Header.Set("Mcp-Method", "subscriptions/listen")
	response, err := listener.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := response.Body.Close(); err != nil {
			t.Errorf("FAIL subscription-end: response close: %v", err)
		}
	})
	if response.StatusCode != http.StatusOK {
		t.Fatalf("FAIL subscription-end: listen answered %s", response.Status)
	}
	messages := make(chan []byte, 8)
	go func() {
		defer close(messages)
		reader := bufio.NewReader(response.Body)
		var data []byte
		for {
			line, err := reader.ReadBytes('\n')
			if err != nil {
				return
			}
			line = bytes.TrimRight(line, "\r\n")
			if len(line) == 0 {
				if data != nil {
					messages <- data
				}
				data = nil
				continue
			}
			if value, ok := bytes.CutPrefix(line, []byte("data:")); ok {
				data = append(data, bytes.TrimPrefix(value, []byte(" "))...)
			}
		}
	}()
	return messages
}

// cancellationOverhead is the length of the notification EndSubscription sends
// for id with an empty reason, built as EndSubscription builds it. An ASCII
// reason of n bytes adds n; the test checks the delivered length against it.
func cancellationOverhead(t *testing.T, id p.RequestID) int {
	t.Helper()
	meta := p.NotificationMetaObject{IoModelcontextprotocolSubscriptionID: p.Present(id)}
	body, err := codec.Marshal(p.CancelledNotification{JSONRPC: "2.0", Method: "notifications/cancelled",
		Params: p.CancelledNotificationParams{RequestID: id, Reason: p.Present(""), Meta: p.Present(meta)}}, codec.DefaultBounds())
	if err != nil {
		t.Fatal(err)
	}
	return len(body)
}

// TestSubscriptionEndOverFrame pins V54 for the subscription-end notification
// on both carriers: at a small limit, a cancellation whose encoding is over
// the limit is refused by the transport and returns ErrResourceLimit, with the
// outcome known. The session and the listen survive: the peer never sees the
// oversized message, and a cancellation exactly at the limit is then
// delivered. On stream the limit is the frame; on HTTP it is the frame for the
// event's data and the event limit for the whole event (D8).
func TestSubscriptionEndOverFrame(t *testing.T) {
	small := subscriptionEndFrame
	for _, carrier := range []struct {
		name string
		// limit is the longest notification the carrier sends.
		limit int
		open  func(*testing.T, *Server) <-chan []byte
	}{
		{"stream", small, func(t *testing.T, server *Server) <-chan []byte {
			return streamListen(t, server, transporthandle.Limits{FrameBytes: &small})
		}},
		{"http-frame", small, func(t *testing.T, server *Server) <-chan []byte {
			return httpListen(t, server, transporthandle.Limits{FrameBytes: &small})
		}},
		{"http-event", small - sseEventFraming, func(t *testing.T, server *Server) <-chan []byte {
			return httpListen(t, server, transporthandle.Limits{EventBytes: &small})
		}},
	} {
		t.Run(carrier.name, func(t *testing.T) {
			readied := make(chan readiedListen, 1)
			server, err := NewServer(&ServerOptions{Implementation: &p.Implementation{Name: "subscription-end", Version: "1"},
				SubscriptionReady: func(_ context.Context, session *ServerSession, id p.RequestID) {
					readied <- readiedListen{session: session, id: id}
				}})
			if err != nil {
				t.Fatal(err)
			}
			if err := AddResource(server, &ResourceRegistration{Name: "data", URI: "test://data"},
				func(context.Context, *ResourceRequest) (*p.ReadResourceResult, error) {
					return nil, errors.New("not called")
				}); err != nil {
				t.Fatal(err)
			}
			messages := carrier.open(t, server)
			next := func(step string) (string, jsontext.Value, int) {
				body, ok := <-messages
				if !ok {
					t.Fatalf("FAIL subscription-end %s: %s: peer read ended", carrier.name, step)
				}
				var message struct {
					Method string         `json:"method,omitzero"`
					Result jsontext.Value `json:"result,omitzero"`
				}
				if err := codec.Unmarshal(body, &message, codec.DefaultBounds()); err != nil {
					t.Fatalf("FAIL subscription-end %s: %s: %v", carrier.name, step, err)
				}
				return message.Method, message.Result, len(body)
			}
			if method, _, _ := next("acknowledged"); method != "notifications/subscriptions/acknowledged" {
				t.Fatalf("FAIL subscription-end %s: want the acknowledgement, got %q", carrier.name, method)
			}
			listen := <-readied
			session, id := listen.session, listen.id
			overhead := cancellationOverhead(t, id)
			for _, refused := range []struct {
				name   string
				reason int
			}{
				{"limit+1", carrier.limit + 1 - overhead},
				{"over", small},
			} {
				err := session.EndSubscription(t.Context(), &p.CancelledNotificationParams{
					RequestID: id, Reason: p.Present(strings.Repeat("r", refused.reason)),
				})
				if err == nil || !errors.Is(err, ErrResourceLimit) || !errors.Is(err, transporthandle.ErrLimit) || !strings.Contains(err.Error(), "request exceeds the transport frame limit") {
					t.Errorf("FAIL subscription-end %s %s: want ErrResourceLimit, got %v", carrier.name, refused.name, err)
				}
				if err := session.Err(); err != nil {
					t.Fatalf("FAIL subscription-end %s %s: session ended: %v", carrier.name, refused.name, err)
				}
			}
			if err := session.EndSubscription(t.Context(), &p.CancelledNotificationParams{
				RequestID: id, Reason: p.Present(strings.Repeat("r", carrier.limit-overhead)),
			}); err != nil {
				t.Fatalf("FAIL subscription-end %s: the cancellation at the limit failed after the refusals: %v", carrier.name, err)
			}
			if method, _, length := next("cancelled"); method != "notifications/cancelled" || length != carrier.limit {
				t.Errorf("FAIL subscription-end %s: want the cancellation at the limit (%d bytes), got %q (%d bytes)", carrier.name, carrier.limit, method, length)
			}
			if method, result, _ := next("listen-result"); method != "" || len(result) == 0 {
				t.Errorf("FAIL subscription-end %s: want the listen's result, got %q", carrier.name, method)
			}
		})
	}
}
