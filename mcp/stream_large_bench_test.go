package mcp_test

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	mcp "github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

// streamLargeImageBytes is the image BenchmarkStreamLargeImageCall returns,
// and streamLargeFrameBytes the frame both ends use (0029 R5).
const (
	streamLargeImageBytes = 5 << 20
	streamLargeFrameBytes = 16 << 20
)

// streamLargePair connects a client to a server with one image tool over the
// guarded stream transport on two synchronous io.Pipe pairs, as streamEnds
// does, at a 16 MiB frame on both ends.
func streamLargePair(ctx context.Context, b *testing.B, image string) *mcp.ClientSession {
	b.Helper()
	server, err := mcp.NewServer(&mcp.ServerOptions{Implementation: &p.Implementation{Name: "bench", Version: "1"}})
	if err != nil {
		b.Fatal(err)
	}
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "image"},
		func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, any, error) {
			result, err := mcp.ImageResult("image/png", image)
			return result, nil, err
		}); err != nil {
		b.Fatal(err)
	}
	frame := streamLargeFrameBytes
	limits := &transport.Limits{FrameBytes: &frame}
	toServer, fromClient := io.Pipe()
	toClient, fromServer := io.Pipe()
	closePipes := func() {
		_ = fromClient.Close()
		_ = fromServer.Close()
		_ = toServer.Close()
		_ = toClient.Close()
	}
	serverEnd, err := transport.IO(toServer, fromServer, limits)
	if err != nil {
		closePipes()
		b.Fatal(err)
	}
	clientEnd, err := transport.IO(toClient, fromClient, limits)
	if err != nil {
		closePipes()
		b.Fatal(err)
	}
	// The ends and the pipes are released from here on, however the setup
	// ends: a Fatal below still runs this cleanup.
	var session *mcp.ClientSession
	var served *mcp.ServerSession
	b.Cleanup(func() {
		if session != nil {
			_ = session.Close()
		}
		if served != nil {
			_ = served.Close()
		}
		closePipes()
	})
	ready := make(chan *mcp.ServerSession, 1)
	go func() {
		session, err := server.Connect(ctx, serverEnd)
		if err != nil {
			b.Error(err)
		}
		ready <- session
	}()
	// abandon ends a setup that failed after the server's Connect started:
	// closing the pipes ends that Connect, and its session, if any, is kept
	// for the cleanup to close.
	abandon := func() {
		closePipes()
		served = <-ready
	}
	client, err := mcp.NewClient(&mcp.ClientOptions{Implementation: &p.Implementation{Name: "bench-client", Version: "1"}})
	if err != nil {
		abandon()
		b.Fatal(err)
	}
	session, err = client.Connect(ctx, clientEnd)
	if err != nil {
		abandon()
		b.Fatal(err)
	}
	served = <-ready
	return session
}

// streamLargeDeadline bounds the benchmark's live work as consumerDeadline does
// for a test: the binary's -test.timeout less 5 s (the whole timeout when that
// leaves nothing), else 10 minutes. testing.B has no Deadline method, so the
// flag is read directly. A hang guard that makes a stall fail with a named
// FAIL, never a speed assertion.
func streamLargeDeadline(b *testing.B) context.Context {
	b.Helper()
	limit := 10 * time.Minute
	if f := flag.Lookup("test.timeout"); f != nil {
		if timeout, err := time.ParseDuration(f.Value.String()); err == nil && timeout > 0 {
			limit = timeout - 5*time.Second
			if limit <= 0 {
				limit = timeout
			}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	b.Cleanup(cancel)
	return ctx
}

// streamLargeOutcome describes a failed call without printing its payload.
func streamLargeOutcome(result *p.CallToolResult, err error) string {
	if result == nil {
		return fmt.Sprintf("no result, error %v", err)
	}
	return fmt.Sprintf("isError=%t, %d content blocks, error %v", isError(result), len(result.Content), err)
}

// BenchmarkStreamLargeImageCall is one tools/call round trip that returns a
// 5 MiB mcp.ImageResult over the guarded stream transport at a 16 MiB frame:
// the whole large-result path, so the framing share of the end-to-end cost
// shows beside BenchmarkStreamFrameRoundTrip* (0029 R5). The warm-up call
// checks the image arrives byte for byte; each timed call checks the result.
func BenchmarkStreamLargeImageCall(b *testing.B) {
	image := strings.Repeat("A", streamLargeImageBytes)
	ctx := streamLargeDeadline(b)
	session := streamLargePair(ctx, b, image)
	warm, err := session.CallTool(ctx, "image", nil)
	if err != nil || isError(warm) || len(warm.Content) != 1 {
		b.Fatalf("FAIL stream large image warm-up: %s", streamLargeOutcome(warm, err))
	}
	if delivered, err := warm.Content[0].AsImageContent(); err != nil || delivered.Data != image || delivered.MIMEType != "image/png" {
		b.Fatalf("FAIL stream large image warm-up: image not delivered byte for byte (%d bytes, %v)", len(delivered.Data), err)
	}
	b.ReportAllocs()
	for b.Loop() {
		result, err := session.CallTool(ctx, "image", nil)
		if err != nil || isError(result) || len(result.Content) != 1 {
			b.Fatalf("FAIL stream large image call: %s", streamLargeOutcome(result, err))
		}
	}
}
