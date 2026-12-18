package mcp

import (
	"bufio"
	"context"
	"encoding/json/jsontext"
	"errors"
	"io"
	"net"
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

// TestSubscriptionEndOverFrame pins V54 for a cancellation whose encoding
// exceeds the default frame. The listen is active. The emitter refuses the
// oversized body as a transport limit, which is the over-frame branch.
func TestSubscriptionEndOverFrame(t *testing.T) {
	id := subscriptionTestID(t, `"listen"`)
	session, _ := endTestSession(t, id, func(context.Context, []byte) error {
		return &transporthandle.Error{Kind: transporthandle.ErrLimit, Message: "outbound message exceeds the transport frame limit"}
	})
	err := session.EndSubscription(t.Context(), &p.CancelledNotificationParams{
		RequestID: id, Reason: p.Present(strings.Repeat("r", 5<<20)),
	})
	if err == nil || !errors.Is(err, ErrResourceLimit) || !errors.Is(err, transporthandle.ErrLimit) || !strings.Contains(err.Error(), "request exceeds the transport frame limit") {
		t.Errorf("FAIL subscription-end: want ErrResourceLimit, got %v", err)
	}
	if err := session.Err(); err != nil {
		t.Errorf("FAIL subscription-end: session ended: %v", err)
	}
}
