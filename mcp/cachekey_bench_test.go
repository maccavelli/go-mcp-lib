package mcp_test

import (
	"context"
	"fmt"
	"testing"

	mcp "github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

type benchIn struct {
	Query string `json:"query"`
	Limit int    `json:"limit,omitempty"`
}

type benchOut struct {
	Count int `json:"count"`
}

func benchPair(b *testing.B, tools int) *mcp.ClientSession {
	b.Helper()
	server, err := mcp.NewServer(&mcp.ServerOptions{Implementation: &p.Implementation{Name: "bench", Version: "1"}})
	if err != nil {
		b.Fatal(err)
	}
	for i := range tools {
		if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: fmt.Sprintf("tool%02d", i), Description: "bench tool"},
			func(_ context.Context, _ *mcp.ToolRequest, in benchIn) (*p.CallToolResult, benchOut, error) {
				return nil, benchOut{Count: len(in.Query)}, nil
			}); err != nil {
			b.Fatal(err)
		}
	}
	serverEnd, clientEnd := transport.InMemory()
	ready := make(chan *mcp.ServerSession, 1)
	go func() {
		s, err := server.Connect(context.Background(), serverEnd)
		if err != nil {
			b.Error(err)
		}
		ready <- s
	}()
	client, err := mcp.NewClient(&mcp.ClientOptions{Implementation: &p.Implementation{Name: "bench-client", Version: "1"}})
	if err != nil {
		b.Fatal(err)
	}
	session, err := client.Connect(context.Background(), clientEnd)
	if err != nil {
		b.Fatal(err)
	}
	ss := <-ready
	b.Cleanup(func() { _ = session.Close(); _ = ss.Close() })
	return session
}

// BenchmarkToolsCall is one tools/call round trip over the in-memory transport.
func BenchmarkToolsCall(b *testing.B) {
	session := benchPair(b, 1)
	ctx := context.Background()
	args := map[string]any{"query": "go release", "limit": 3}
	if _, err := session.CallTool(ctx, "tool00", args); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		result, err := session.CallTool(ctx, "tool00", args)
		if err != nil || isError(result) {
			b.Fatalf("call: %v %v", result, err)
		}
	}
}

// BenchmarkToolsCallRejected fails the tool's input schema (tool execution error).
func BenchmarkToolsCallRejected(b *testing.B) {
	session := benchPair(b, 1)
	ctx := context.Background()
	args := map[string]any{"query": "go", "surplus": true}
	if _, err := session.CallTool(ctx, "tool00", args); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		result, err := session.CallTool(ctx, "tool00", args)
		if err != nil || !isError(result) {
			b.Fatalf("call: %v %v", result, err)
		}
	}
}

// BenchmarkToolsList lists ten registered tools.
func BenchmarkToolsList(b *testing.B) {
	session := benchPair(b, 10)
	ctx := context.Background()
	if _, err := session.ListTools(ctx); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := session.ListTools(ctx); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkToolsCallParallel shows contention on the shared adapter mutex.
func BenchmarkToolsCallParallel(b *testing.B) {
	session := benchPair(b, 1)
	args := map[string]any{"query": "go release", "limit": 3}
	if _, err := session.CallTool(context.Background(), "tool00", args); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		ctx := context.Background()
		for pb.Next() {
			result, err := session.CallTool(ctx, "tool00", args)
			if err != nil || isError(result) {
				b.Errorf("call: %v %v", result, err)
				return
			}
		}
	})
}
