package mcp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"testing"

	"github.com/maccavelli/go-mcp-lib/internal/transporthandle"
	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// connectChildEnv re-executes this test binary as a library server child on
// its standard streams, for transport.Command.
const connectChildEnv = "GO_MCP_LIB_MCP_CONNECT_CHILD"

func init() {
	if os.Getenv(connectChildEnv) == "" {
		return
	}
	server, err := NewServer(&ServerOptions{Implementation: &mcplib.Implementation{Name: "connect-child", Version: "1"}})
	if err == nil {
		err = AddTool(server, &ToolRegistration{Name: "noop"}, func(context.Context, *ToolRequest, map[string]any) (*mcplib.CallToolResult, any, error) {
			return nil, nil, nil
		})
	}
	if err == nil {
		var handle Transport
		if handle, err = transporthandle.IO(os.Stdin, os.Stdout, transporthandle.Limits{}); err == nil {
			err = server.Run(context.Background(), handle)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "CHILD", err)
		os.Exit(2)
	}
	os.Exit(0)
}

// failingListenClient fails the SDK's subscriptions/listen send during
// Connect. go-sdk v1.8.0 then returns from Client.Connect without closing its
// session (client.go, "opening subscriptions/listen").
func failingListenClient(t *testing.T) *Client {
	t.Helper()
	client, err := NewClient(&ClientOptions{Implementation: &mcplib.Implementation{Name: "listen-fails", Version: "1"}, ToolsChanged: func(context.Context) {}})
	if err != nil {
		t.Fatal(err)
	}
	client.sdk.AddSendingMiddleware(func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, request sdk.Request) (sdk.Result, error) {
			if method == "subscriptions/listen" {
				return nil, errors.New("listen refused by test")
			}
			return next(ctx, method, request)
		}
	})
	return client
}

// A Connect that fails after the transport was claimed closes it: the peer
// sees the connection end, and a transport.Command child is reaped.
func TestConnectFailureClosesTransport(t *testing.T) {
	t.Run("memory", func(t *testing.T) {
		server, err := NewServer(&ServerOptions{Implementation: &mcplib.Implementation{Name: "peer", Version: "1"}})
		if err != nil {
			t.Fatal(err)
		}
		if err := AddTool(server, &ToolRegistration{Name: "noop"}, func(context.Context, *ToolRequest, map[string]any) (*mcplib.CallToolResult, any, error) {
			return nil, nil, nil
		}); err != nil {
			t.Fatal(err)
		}
		serverEnd, clientEnd := InMemoryTransport()
		served := make(chan *ServerSession, 1)
		go func() {
			session, _ := server.Connect(context.Background(), serverEnd)
			served <- session
		}()
		ctx := liveContext(t)
		if session, err := failingListenClient(t).Connect(ctx, clientEnd); err == nil {
			_ = session.Close()
			t.Fatal("FAIL connect succeeded although subscriptions/listen failed")
		}
		peer := <-served
		if peer == nil {
			t.Fatal("FAIL server never connected")
		}
		if err := peer.Wait(ctx); errors.Is(err, ErrCancelled) {
			t.Errorf("FAIL the claimed transport stayed open after a failed Connect: %v", err)
		}
	})
	t.Run("command", func(t *testing.T) {
		executable, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(executable)
		cmd.Env = append(os.Environ(), connectChildEnv+"=1")
		handle, err := transporthandle.Command(cmd, transporthandle.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		if session, err := failingListenClient(t).Connect(liveContext(t), handle); err == nil {
			_ = session.Close()
			t.Fatal("FAIL connect succeeded although subscriptions/listen failed")
		}
		if cmd.ProcessState == nil {
			t.Errorf("FAIL child pid %d still running after a failed Connect", cmd.Process.Pid)
		}
	})
}
