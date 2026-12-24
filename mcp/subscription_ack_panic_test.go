package mcp

import (
	"context"
	"testing"
	"testing/synctest"

	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestAcknowledgePanicReleasesGate pins the release path of 0028 MADR K23: a
// send of the acknowledgement that panics inside acknowledge (liveReceiving
// recovers it into an internal error) still releases the listen's gate, so an
// update already waiting on that gate is not left stuck. synctest decides
// "acquired" from goroutine states, not from a clock.
func TestAcknowledgePanicReleasesGate(t *testing.T) {
	synctest.Test(t, testAcknowledgePanicReleasesGate)
}

func testAcknowledgePanicReleasesGate(t *testing.T) {
	server, err := NewServer(&ServerOptions{Implementation: &mcplib.Implementation{Name: "ack-panic", Version: "1"}, ResourceSubscriptions: true})
	if err != nil {
		t.Fatal(err)
	}
	connection := &serverConnection{server: server, operations: make(map[*serverOperation]struct{}),
		listens: make(map[string]*serverOperation), changed: make(chan struct{}), done: make(chan struct{}), closed: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	op := &serverOperation{connection: connection, ctx: ctx, cancel: cancel, listen: true}
	connection.operations[op] = struct{}{}
	request := &sdk.ServerRequest[*sdk.SubscriptionsAcknowledgedParams]{Params: &sdk.SubscriptionsAcknowledgedParams{
		Meta: sdk.Meta{"io.modelcontextprotocol/subscriptionId": 7}}}

	acquired := make(chan struct{})
	next := func(context.Context, string, sdk.Request) (sdk.Result, error) {
		// An update has found the registered listen and waits on its gate.
		go func() {
			if op.gate.Lock(ctx) == nil {
				close(acquired)
				op.gate.Unlock()
			}
		}()
		synctest.Wait()
		panic("planted send panic")
	}
	recovered := func() (value any) {
		defer func() { value = recover() }()
		_, _ = server.acknowledge(context.WithValue(ctx, operationKey{}, op), request, next)
		return nil
	}()
	if recovered != "planted send panic" {
		t.Fatalf("FAIL the send's panic did not reach the caller: %v", recovered)
	}
	synctest.Wait()
	select {
	case <-acquired:
	default:
		t.Error("FAIL the listen's gate stayed held after a panicking send; the waiting update is stuck")
	}
	connection.mu.Lock()
	ready := op.ready
	connection.mu.Unlock()
	if ready {
		t.Error("FAIL a listen whose acknowledgement panicked was marked ready")
	}
	cancel()
}
