package transport_test

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"

	mcp "github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

const stdioLimitsChild = "GO_MCP_LIB_STDIO_LIMITS_CHILD"

func init() {
	if os.Getenv(stdioLimitsChild) == "" {
		return
	}
	os.Exit(runStdioLimitsChild())
}

func runStdioLimitsChild() int {
	frame := 4 << 20
	if os.Getenv("GO_MCP_LIB_STDIO_FRAME") == "16" {
		frame = 16 << 20
	}
	server, err := mcp.NewServer(&mcp.ServerOptions{Implementation: &p.Implementation{Name: "stdio-child", Version: "1"}})
	if err != nil {
		return 2
	}
	err = mcp.AddTool(server, &mcp.ToolRegistration{Name: "big"}, func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, any, error) {
		return mcp.TextResult(strings.Repeat("a", 5<<20)), nil, nil
	})
	if err != nil {
		return 2
	}
	err = mcp.AddTool(server, &mcp.ToolRegistration{Name: "small"}, func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, any, error) {
		return mcp.TextResult("ok"), nil, nil
	})
	if err != nil {
		return 2
	}
	handle, err := transport.StdioWithLimits(&transport.Limits{FrameBytes: &frame})
	if err != nil {
		return 2
	}
	if err := server.Run(context.Background(), handle); err != nil {
		return 2
	}
	return 0
}

func TestStdioWithLimits(t *testing.T) {
	t.Run("nil-limits", func(t *testing.T) {
		handle, err := transport.StdioWithLimits(nil)
		if err != nil || handle == (transport.Handle{}) {
			t.Errorf("FAIL nil-limits: %v", err)
		}
	})
	t.Run("default-unchanged", func(t *testing.T) {
		handle, err := transport.StdioWithLimits(&transport.Limits{})
		if err != nil || handle == (transport.Handle{}) {
			t.Errorf("FAIL default-unchanged: %v", err)
		}
	})
	t.Run("invalid", func(t *testing.T) {
		zero := 0
		negative := -1
		over := 16<<20 + 1
		cases := []transport.Limits{
			{FrameBytes: &zero},
			{FrameBytes: &negative},
			{FrameBytes: &over},
			{AllowLargeFrames: true},
		}
		for _, limits := range cases {
			handle, err := transport.StdioWithLimits(&limits)
			if err == nil || handle != (transport.Handle{}) {
				t.Errorf("FAIL invalid: limits %+v returned %v", limits, err)
			}
		}
	})
	t.Run("read-once", func(t *testing.T) {
		frame := 16 << 20
		limits := transport.Limits{FrameBytes: &frame}
		if _, err := transport.StdioWithLimits(&limits); err != nil {
			t.Fatalf("FAIL read-once: %v", err)
		}
		frame = 4 << 20
		again, err := transport.StdioWithLimits(&limits)
		if err != nil || again == (transport.Handle{}) {
			t.Errorf("FAIL read-once: a later change to the integer failed construction: %v", err)
		}
	})
	t.Run("frame-raised", func(t *testing.T) {
		frame := 16 << 20
		client := stdioLimitsClient(t, frame, "16")
		result, err := client.CallTool(context.Background(), "big", nil)
		if err != nil || result == nil || len(result.Content) != 1 {
			t.Fatalf("FAIL frame-raised: 5 MiB result not delivered: %v", err)
		}
		text, err := result.Content[0].AsTextContent()
		if err != nil || len(text.Text) != 5<<20 {
			t.Errorf("FAIL frame-raised: got %d bytes", len(text.Text))
		}
	})
}

func stdioLimitsClient(t *testing.T, frame int, childFrame string) *mcp.ClientSession {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(executable)
	cmd.Env = append(os.Environ(), stdioLimitsChild+"=1", "GO_MCP_LIB_STDIO_FRAME="+childFrame)
	handle, err := transport.Command(cmd, &transport.Limits{FrameBytes: &frame})
	if err != nil {
		t.Fatal(err)
	}
	client, err := mcp.NewClient(&mcp.ClientOptions{Implementation: &p.Implementation{Name: "stdio-parent", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	session, err := client.Connect(context.Background(), handle)
	if err != nil {
		t.Fatalf("FAIL frame-raised: connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}
