package transport_test

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	mcp "github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

const (
	stdioLimitsChild = "GO_MCP_LIB_STDIO_LIMITS_CHILD"
	stdioLimitsMode  = "GO_MCP_LIB_STDIO_MODE"
)

func init() {
	if os.Getenv(stdioLimitsChild) == "" {
		return
	}
	os.Exit(runStdioLimitsChild(os.Getenv(stdioLimitsMode)))
}

// stdioChildHandle builds the child's stdio handle for one test mode.
func stdioChildHandle(mode string) (transport.Handle, error) {
	switch mode {
	case "stdio":
		return transport.Stdio(), nil
	case "empty":
		return transport.StdioWithLimits(&transport.Limits{})
	case "nil":
		return transport.StdioWithLimits(nil)
	case "raised":
		frame := 16 << 20
		return transport.StdioWithLimits(&transport.Limits{FrameBytes: &frame})
	case "read-once":
		// The frame is 16 MiB at construction and lowered afterwards: the
		// handle must keep the frame it was built with.
		frame := 16 << 20
		limits := transport.Limits{FrameBytes: &frame}
		handle, err := transport.StdioWithLimits(&limits)
		frame = 4 << 20
		return handle, err
	default:
		return transport.Handle{}, os.ErrInvalid
	}
}

func runStdioLimitsChild(mode string) int {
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
	handle, err := stdioChildHandle(mode)
	if err != nil {
		return 2
	}
	if err := server.Run(context.Background(), handle); err != nil {
		return 2
	}
	return 0
}

// stdioDeadline is a hang guard derived from the test binary's deadline,
// never a speed assertion.
func stdioDeadline(t *testing.T) context.Context {
	t.Helper()
	limit := 10 * time.Minute
	if deadline, ok := t.Deadline(); ok {
		limit = time.Until(deadline) - 5*time.Second
		if limit <= 0 {
			limit = time.Until(deadline)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	t.Cleanup(cancel)
	return ctx
}

// V53: the child serves through the constructor; transport.Command drives it
// with the same limits.
func TestStdioWithLimits(t *testing.T) {
	sixteen := 16 << 20
	for _, mode := range []string{"stdio", "empty"} {
		t.Run("default-unchanged/"+mode, func(t *testing.T) {
			client := stdioLimitsClient(t, nil, mode)
			overFrameFailsThenSmall(t, "default-unchanged "+mode, client)
		})
	}
	t.Run("nil-limits", func(t *testing.T) {
		client := stdioLimitsClient(t, nil, "nil")
		overFrameFailsThenSmall(t, "nil-limits", client)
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
		client := stdioLimitsClient(t, &transport.Limits{FrameBytes: &sixteen}, "read-once")
		fiveMiBDelivered(t, "read-once", client)
	})
	t.Run("frame-raised", func(t *testing.T) {
		client := stdioLimitsClient(t, &transport.Limits{FrameBytes: &sixteen}, "raised")
		fiveMiBDelivered(t, "frame-raised", client)
	})
}

// overFrameFailsThenSmall: at the default frame the 5 MiB result fails that
// call, and the next call succeeds on the same session.
func overFrameFailsThenSmall(t *testing.T, name string, client *mcp.ClientSession) {
	t.Helper()
	if result, err := client.CallTool(stdioDeadline(t), "big", nil); err == nil {
		t.Errorf("FAIL %s: the 5 MiB result was delivered at the default frame (%d blocks)", name, len(result.Content))
	}
	result, err := client.CallTool(stdioDeadline(t), "small", nil)
	if err != nil || result == nil || len(result.Content) != 1 {
		t.Fatalf("FAIL %s: the next call failed: %v", name, err)
	}
	if text, err := result.Content[0].AsTextContent(); err != nil || text.Text != "ok" {
		t.Errorf("FAIL %s: the next call returned %v %v", name, text, err)
	}
	if err := client.Err(); err != nil {
		t.Errorf("FAIL %s: session ended: %v", name, err)
	}
}

// fiveMiBDelivered: the 5 MiB result arrives byte for byte.
func fiveMiBDelivered(t *testing.T, name string, client *mcp.ClientSession) {
	t.Helper()
	result, err := client.CallTool(stdioDeadline(t), "big", nil)
	if err != nil || result == nil || len(result.Content) != 1 {
		t.Fatalf("FAIL %s: 5 MiB result not delivered: %v", name, err)
	}
	text, err := result.Content[0].AsTextContent()
	if err != nil || text.Text != strings.Repeat("a", 5<<20) {
		t.Errorf("FAIL %s: got %d bytes, %v", name, len(text.Text), err)
	}
}

func stdioLimitsClient(t *testing.T, limits *transport.Limits, mode string) *mcp.ClientSession {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(executable)
	cmd.Env = append(os.Environ(), stdioLimitsChild+"=1", stdioLimitsMode+"="+mode)
	handle, err := transport.Command(cmd, limits)
	if err != nil {
		t.Fatal(err)
	}
	client, err := mcp.NewClient(&mcp.ClientOptions{Implementation: &p.Implementation{Name: "stdio-parent", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	session, err := client.Connect(stdioDeadline(t), handle)
	if err != nil {
		t.Fatalf("FAIL %s: connect: %v", mode, err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}
