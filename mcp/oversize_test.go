package mcp_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync/atomic"
	"testing"

	mcp "github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

const oversizeLimit = 16 << 10

// oversizeServer serves a result far above oversizeLimit, a small one, and a
// tool that emits an oversized progress notification before answering.
func oversizeServer(t *testing.T, notified *atomic.Value) *mcp.Server {
	t.Helper()
	server := consumerServer(t, nil)
	huge := strings.Repeat("x", 4*oversizeLimit)
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "huge"},
		func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, any, error) {
			return mcp.TextResult(huge), nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "small"},
		func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, any, error) {
			return mcp.TextResult("ok"), nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "chatty"},
		func(ctx context.Context, request *mcp.ToolRequest, _ map[string]any) (*p.CallToolResult, any, error) {
			err := request.Session().NotifyProgress(ctx, "token", 1, huge)
			if notified != nil {
				notified.Store(errorBox{err})
			}
			return mcp.TextResult("done"), nil, nil
		}); err != nil {
		t.Fatal(err)
	}
	return server
}

type errorBox struct{ err error }

func streamEnds(t *testing.T, serverLimits, clientLimits *transport.Limits) (transport.Handle, transport.Handle) {
	t.Helper()
	toServer, fromClient := io.Pipe()
	toClient, fromServer := io.Pipe()
	serverEnd, err := transport.IO(toServer, fromServer, serverLimits)
	if err != nil {
		t.Fatal(err)
	}
	clientEnd, err := transport.IO(toClient, fromClient, clientLimits)
	if err != nil {
		t.Fatal(err)
	}
	return serverEnd, clientEnd
}

func limited() *transport.Limits {
	frame, event := oversizeLimit, oversizeLimit
	return &transport.Limits{FrameBytes: &frame, EventBytes: &event}
}

// expectSurvives asserts that the session still serves a small call.
func expectSurvives(t *testing.T, ctx context.Context, client *mcp.ClientSession) {
	t.Helper()
	result, err := client.CallTool(ctx, "small", nil)
	if err != nil || resultText(t, result) != "ok" {
		t.Errorf("FAIL connection did not survive: %v %v", result, err)
	}
	if err := client.Err(); err != nil {
		t.Errorf("FAIL session recorded a terminal failure: %v", err)
	}
}

// FA21: an outbound message over the frame limit fails only its own request;
// the connection survives, on stream and HTTP transports, in both directions.
func TestOutboundOversizePerRequest(t *testing.T) {
	big := map[string]any{"blob": strings.Repeat("y", 4*oversizeLimit)}
	t.Run("stream-server", func(t *testing.T) {
		serverEnd, clientEnd := streamEnds(t, limited(), nil)
		client, serverSession := connectEnds(t, oversizeServer(t, nil), nil, serverEnd, clientEnd)
		ctx := consumerDeadline(t)
		if result, err := client.CallTool(ctx, "huge", nil); err == nil {
			t.Errorf("FAIL oversized result delivered: %d blocks", len(result.Content))
		}
		expectSurvives(t, ctx, client)
		if err := serverSession.Err(); err != nil {
			t.Errorf("FAIL server session ended: %v", err)
		}
	})
	t.Run("stream-client", func(t *testing.T) {
		serverEnd, clientEnd := streamEnds(t, nil, limited())
		client, _ := connectEnds(t, oversizeServer(t, nil), nil, serverEnd, clientEnd)
		ctx := consumerDeadline(t)
		_, err := client.CallTool(ctx, "small", big)
		if err == nil || !errors.Is(err, mcp.ErrResourceLimit) {
			t.Errorf("FAIL oversized request: want ErrResourceLimit, got %v", err)
		}
		expectSurvives(t, ctx, client)
	})
	t.Run("stream-notification", func(t *testing.T) {
		notified := &atomic.Value{}
		serverEnd, clientEnd := streamEnds(t, limited(), nil)
		client, serverSession := connectEnds(t, oversizeServer(t, notified), nil, serverEnd, clientEnd)
		ctx := consumerDeadline(t)
		result, err := client.CallTool(ctx, "chatty", nil)
		if err != nil || resultText(t, result) != "done" {
			t.Errorf("FAIL call after an oversized notification: %v %v", result, err)
		}
		if box, _ := notified.Load().(errorBox); box.err == nil {
			t.Error("FAIL oversized notification reported as sent")
		}
		expectSurvives(t, ctx, client)
		if err := serverSession.Err(); err != nil {
			t.Errorf("FAIL server session ended: %v", err)
		}
	})
	for name, json := range map[string]bool{"http-server-json": true, "http-server-sse": false} {
		t.Run(name, func(t *testing.T) {
			client := httpPair(t, oversizeServer(t, nil), &mcp.HTTPServerOptions{JSONResponse: json, Limits: *limited()}, nil, nil)
			ctx := consumerDeadline(t)
			if result, err := client.CallTool(ctx, "huge", nil); err == nil {
				t.Errorf("FAIL oversized result delivered: %d blocks", len(result.Content))
			}
			expectSurvives(t, ctx, client)
		})
	}
	t.Run("http-client", func(t *testing.T) {
		client := httpPair(t, oversizeServer(t, nil), nil, &transport.HTTPClientOptions{Limits: *limited()}, nil)
		ctx := consumerDeadline(t)
		_, err := client.CallTool(ctx, "small", big)
		if err == nil || !errors.Is(err, mcp.ErrResourceLimit) {
			t.Errorf("FAIL oversized request: want ErrResourceLimit, got %v", err)
		}
		expectSurvives(t, ctx, client)
	})
}

// FA21: an inbound frame over the limit stays connection-fatal, classified
// as a resource limit. Two payloads: four frames' length, and two frames'
// length, between one and four frames (0024 D5: a reader that allowed four
// frames' length would serve the second).
func TestInboundOversizeClassified(t *testing.T) {
	for _, tc := range []struct {
		name string
		size int
	}{
		{"four-frames", 4 * oversizeLimit},
		{"two-frames", 2 * oversizeLimit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			serverEnd, clientEnd := streamEnds(t, limited(), nil)
			client, serverSession := connectEnds(t, oversizeServer(t, nil), nil, serverEnd, clientEnd)
			ctx := consumerDeadline(t)
			if _, err := client.CallTool(ctx, "small", map[string]any{"blob": strings.Repeat("y", tc.size)}); err == nil {
				t.Error("FAIL oversized inbound frame was served")
			}
			err := serverSession.Wait(ctx)
			if err == nil || !errors.Is(err, mcp.ErrResourceLimit) || !errors.Is(err, transport.ErrLimit) {
				t.Errorf("FAIL inbound oversize: want a terminal ErrResourceLimit, got %v", err)
			}
		})
	}
}
