package mcp

import (
	"context"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/maccavelli/go-mcp-lib/internal/transporthandle"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// A foreign peer's positive TTL must not silently enable an application cache.
func TestForeignResponseCacheDisabled(t *testing.T) {
	peer := sdk.NewServer(&sdk.Implementation{Name: "foreign", Version: "1"}, &sdk.ServerOptions{Capabilities: &sdk.ServerCapabilities{}})
	var calls atomic.Int32
	peer.AddResource(&sdk.Resource{Name: "cache", URI: "file:///cache"}, func(context.Context, *sdk.ReadResourceRequest) (*sdk.ReadResourceResult, error) {
		return &sdk.ReadResourceResult{Cacheable: sdk.Cacheable{TTLMs: 60000, CacheScope: "private"}, Contents: []*sdk.ResourceContents{{URI: "file:///cache", Text: strconv.Itoa(int(calls.Add(1)))}}}, nil
	})
	a, b := InMemoryTransport()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	remote, err := peer.Connect(ctx, transporthandle.Unwrap(a), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = remote.Close() }()
	client, err := NewClient(&ClientOptions{Implementation: &p.Implementation{Name: "owned", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	connection, err := client.Connect(ctx, b)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = connection.Close() }()
	for index := 1; index <= 2; index++ {
		result, err := connection.ReadResource(ctx, "file:///cache")
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Contents) != 1 {
			t.Fatal("FAIL foreign resource result shape")
		}
		text, err := result.Contents[0].AsTextResourceContents()
		if err != nil || text.Text != strconv.Itoa(index) {
			t.Errorf("FAIL foreign response cache reused data: %+v %v", text, err)
		}
	}
	if calls.Load() != 2 {
		t.Errorf("FAIL foreign peer response cached: %d", calls.Load())
	}
}
