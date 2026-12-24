package mcp_test

import (
	"bytes"
	"context"
	"net"
	"sync"
	"testing"
	"testing/synctest"

	mcp "github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

// ackHold passes every server frame through. After the first
// subscriptions/acknowledged frame has reached the client, it holds the
// server's write of that frame until release is closed: the client then has
// the acknowledgement while the server has not returned from sending it.
type ackHold struct {
	net.Conn
	once    sync.Once
	written chan struct{}
	release chan struct{}
}

func (h *ackHold) Write(frame []byte) (int, error) {
	n, err := h.Conn.Write(frame)
	if err == nil && bytes.Contains(frame, []byte(`"notifications/subscriptions/acknowledged"`)) {
		h.once.Do(func() {
			close(h.written)
			<-h.release
		})
	}
	return n, err
}

// TestResourceUpdateDuringAcknowledgement pins 0028 MADR rows K23 and K24. An
// update sent once the client holds the acknowledgement, while the server is
// still returning from sending it, waits for the listen to become ready and
// is delivered; it is never dropped. The synctest bubble decides "still
// waiting" and "delivered" from goroutine states, so no clock decides either.
func TestResourceUpdateDuringAcknowledgement(t *testing.T) {
	synctest.Test(t, testResourceUpdateDuringAcknowledgement)
}

func testResourceUpdateDuringAcknowledgement(t *testing.T) {
	const uri = "file:///data"
	server, err := mcp.NewServer(&mcp.ServerOptions{Implementation: &p.Implementation{Name: "ack-window-server", Version: "1"}, ResourceSubscriptions: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := mcp.AddResource(server, &mcp.ResourceRegistration{Name: "data", URI: uri}, func(context.Context, *mcp.ResourceRequest) (*p.ReadResourceResult, error) {
		return &p.ReadResourceResult{Contents: []p.ReadResourceResultFieldsContentsItem{}, CacheScope: "private", TTLMs: "0", ResultType: "complete"}, nil
	}); err != nil {
		t.Fatal(err)
	}
	serverEnd, clientEnd := net.Pipe()
	hold := &ackHold{Conn: serverEnd, written: make(chan struct{}), release: make(chan struct{})}
	release := sync.OnceFunc(func() { close(hold.release) })
	defer release()
	serverTransport, err := transport.IO(serverEnd, hold, nil)
	if err != nil {
		t.Fatal(err)
	}
	clientTransport, err := transport.IO(clientEnd, clientEnd, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	connection, err := server.Connect(ctx, serverTransport)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = connection.Close() }()
	acknowledged := make(chan struct{}, 1)
	updates := make(chan string, 1)
	client, err := mcp.NewClient(&mcp.ClientOptions{
		Implementation: &p.Implementation{Name: "ack-window-client", Version: "1"},
		SubscriptionsAcknowledged: func(context.Context, *mcp.RequestContext[p.SubscriptionsAcknowledgedNotificationParams]) {
			acknowledged <- struct{}{}
		},
		ResourceUpdated: func(_ context.Context, params *p.ResourceUpdatedNotificationParams) { updates <- params.URI },
	})
	if err != nil {
		t.Fatal(err)
	}
	session, err := client.Connect(ctx, clientTransport)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()
	if err := session.Subscribe(ctx, uri); err != nil {
		t.Fatal(err)
	}
	<-hold.written
	<-acknowledged

	updated := make(chan error, 1)
	go func() { updated <- server.ResourceUpdated(ctx, &p.ResourceUpdatedNotificationParams{URI: uri}) }()
	synctest.Wait()
	select {
	case err := <-updated:
		t.Errorf("FAIL update finished while the acknowledgement was still being sent, so it was dropped: %v", err)
		updated <- err
	default:
	}
	release()
	synctest.Wait()
	select {
	case got := <-updates:
		if got != uri {
			t.Errorf("FAIL update delivered for %q, want %q", got, uri)
		}
	default:
		t.Error("FAIL update sent after the client held the acknowledgement was never delivered")
	}
	if err := <-updated; err != nil {
		t.Errorf("FAIL update returned an error: %v", err)
	}
	if err := session.Unsubscribe(ctx, uri); err != nil {
		t.Errorf("FAIL unsubscribe: %v", err)
	}
}
