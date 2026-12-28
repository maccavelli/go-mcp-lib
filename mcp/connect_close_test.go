package mcp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/maccavelli/go-mcp-lib/internal/transporthandle"
	mcplib "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// connectChildEnv re-executes this test binary as a library server child on
// its standard streams, for transport.Command. Its value selects what the
// child refuses: connectChildRefuseListen answers subscriptions/listen with a
// JSON-RPC error, connectChildRefuseDiscover answers server/discover with
// -32021.
const (
	connectChildEnv            = "GO_MCP_LIB_MCP_CONNECT_CHILD"
	connectChildRefuseListen   = "refuse-listen"
	connectChildRefuseDiscover = "refuse-discover"
)

// listenRefusedCode is the JSON-RPC error code a peer answers
// subscriptions/listen with in these tests. It is one go-sdk gives no meaning
// (its -32004 means the connection is closing).
const listenRefusedCode = -32050

func init() {
	mode := os.Getenv(connectChildEnv)
	if mode == "" {
		return
	}
	server, err := connectPeer()
	if err == nil {
		switch mode {
		case connectChildRefuseListen:
			refuseMethod(server, "subscriptions/listen", listenRefusedCode)
		case connectChildRefuseDiscover:
			refuseMethod(server, "server/discover", -32021)
		}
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

// connectPeer is a library server with one tool, noop, so it advertises
// tools with listChanged and a client with ToolsChanged opens its
// list-changed listen.
func connectPeer() (*Server, error) {
	server, err := NewServer(&ServerOptions{Implementation: &mcplib.Implementation{Name: "connect-peer", Version: "1"}})
	if err != nil {
		return nil, err
	}
	err = AddTool(server, &ToolRegistration{Name: "noop"}, func(context.Context, *ToolRequest, map[string]any) (*mcplib.CallToolResult, any, error) {
		return nil, nil, nil
	})
	return server, err
}

// refuseMethod answers method with a JSON-RPC error before any of the
// server's own middleware runs.
func refuseMethod(server *Server, method string, code int64) {
	server.sdk.AddReceivingMiddleware(func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, received string, request sdk.Request) (sdk.Result, error) {
			if received == method {
				return nil, &jsonrpc.Error{Code: code, Message: method + " refused by test"}
			}
			return next(ctx, received, request)
		}
	})
}

// listenFailures records every ListenFailed call.
type listenFailures struct {
	mu       sync.Mutex
	failures []ListenFailure
	reported chan struct{}
}

func newListenFailures() *listenFailures {
	return &listenFailures{reported: make(chan struct{}, 8)}
}

func (l *listenFailures) record(_ context.Context, failure ListenFailure) {
	l.mu.Lock()
	l.failures = append(l.failures, failure)
	l.mu.Unlock()
	l.reported <- struct{}{}
}

func (l *listenFailures) snapshot() []ListenFailure {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.failures)
}

// listenClient opens the list-changed listen on Connect and reports a failed
// listen to failures.
func listenClient(t *testing.T, failures *listenFailures) *Client {
	t.Helper()
	client, err := NewClient(&ClientOptions{
		Implementation: &mcplib.Implementation{Name: "listen-client", Version: "1"},
		ToolsChanged:   func(context.Context) {},
		ListenFailed:   failures.record,
	})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

// checkListenRefusal reports why one recorded failure is not the peer's
// refusal of the list-changed listen, or "".
func checkListenRefusal(failure ListenFailure) string {
	var wire *jsonrpc.Error
	if !errors.As(failure.Err, &wire) || wire.Code != listenRefusedCode {
		return fmt.Sprintf("ListenFailure.Err = %v, want the peer's JSON-RPC error %d", failure.Err, listenRefusedCode)
	}
	if len(failure.Resources) != 0 {
		return fmt.Sprintf("ListenFailure.Resources = %v, want empty for the list-changed listen", failure.Resources)
	}
	return ""
}

// TestListenFailureReported pins 0032 U21: since go-sdk v1.9, Connect no
// longer fails when its list-changed subscriptions/listen fails; the session
// serves calls and ClientOptions.ListenFailed reports the failure once.
func TestListenFailureReported(t *testing.T) {
	t.Run("memory", func(t *testing.T) { synctest.Test(t, testListenFailureReportedMemory) })
	t.Run("command", testListenFailureReportedCommand)
}

func testListenFailureReportedMemory(t *testing.T) {
	server, err := connectPeer()
	if err != nil {
		t.Fatal(err)
	}
	refuseMethod(server, "subscriptions/listen", listenRefusedCode)
	serverEnd, clientEnd := InMemoryTransport()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	served := make(chan *ServerSession, 1)
	go func() {
		session, _ := server.Connect(ctx, serverEnd)
		served <- session
	}()
	failures := newListenFailures()
	session, err := listenClient(t, failures).Connect(ctx, clientEnd)
	if err != nil {
		t.Fatalf("FAIL Connect failed although only its list-changed listen was refused: %v", err)
	}
	synctest.Wait()
	got := failures.snapshot()
	if len(got) != 1 {
		t.Fatalf("FAIL ListenFailed called %d times, want 1", len(got))
	}
	if why := checkListenRefusal(got[0]); why != "" {
		t.Errorf("FAIL %s", why)
	}
	if _, err := session.CallTool(ctx, "noop", nil); err != nil {
		t.Errorf("FAIL CallTool after the refused listen: %v", err)
	}
	if err := session.Close(); err != nil {
		t.Errorf("FAIL Close: %v", err)
	}
	synctest.Wait()
	if n := len(failures.snapshot()); n != 1 {
		t.Errorf("FAIL ListenFailed called %d times after Close, want 1", n)
	}
	if peer := <-served; peer != nil {
		_ = peer.Close()
	}
}

func testListenFailureReportedCommand(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(executable)
	cmd.Env = append(os.Environ(), connectChildEnv+"="+connectChildRefuseListen)
	handle, err := transporthandle.Command(cmd, transporthandle.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	ctx := liveContext(t)
	failures := newListenFailures()
	session, err := listenClient(t, failures).Connect(ctx, handle)
	if err != nil {
		t.Fatalf("FAIL Connect failed although only its list-changed listen was refused: %v", err)
	}
	select {
	case <-failures.reported:
	case <-ctx.Done():
		t.Fatal("FAIL ListenFailed was not called before the test's context ended")
	}
	if got := failures.snapshot(); len(got) != 1 {
		t.Errorf("FAIL ListenFailed called %d times, want 1", len(got))
	} else if why := checkListenRefusal(got[0]); why != "" {
		t.Errorf("FAIL %s", why)
	}
	if _, err := session.CallTool(ctx, "noop", nil); err != nil {
		t.Errorf("FAIL CallTool after the refused listen: %v", err)
	}
	if err := session.Close(); err != nil {
		t.Errorf("FAIL Close: %v", err)
	}
	if cmd.ProcessState == nil {
		t.Errorf("FAIL child pid %d still running after Close", cmd.Process.Pid)
	}
	if n := len(failures.snapshot()); n != 1 {
		t.Errorf("FAIL ListenFailed called %d times after Close, want 1", n)
	}
}

// A Connect that fails after the transport was claimed closes it: the peer
// sees the connection end, and a transport.Command child is reaped. The peer
// refuses server/discover with -32021, which ends Connect with a typed error.
func TestConnectFailureClosesTransport(t *testing.T) {
	t.Run("memory", func(t *testing.T) {
		server, err := connectPeer()
		if err != nil {
			t.Fatal(err)
		}
		refuseMethod(server, "server/discover", -32021)
		serverEnd, clientEnd := InMemoryTransport()
		served := make(chan *ServerSession, 1)
		go func() {
			session, _ := server.Connect(context.Background(), serverEnd)
			served <- session
		}()
		ctx := liveContext(t)
		if session, err := listenClient(t, newListenFailures()).Connect(ctx, clientEnd); err == nil {
			_ = session.Close()
			t.Fatal("FAIL connect succeeded although server/discover was refused with -32021")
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
		cmd.Env = append(os.Environ(), connectChildEnv+"="+connectChildRefuseDiscover)
		handle, err := transporthandle.Command(cmd, transporthandle.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		if session, err := listenClient(t, newListenFailures()).Connect(liveContext(t), handle); err == nil {
			_ = session.Close()
			t.Fatal("FAIL connect succeeded although server/discover was refused with -32021")
		}
		if cmd.ProcessState == nil {
			t.Errorf("FAIL child pid %d still running after a failed Connect", cmd.Process.Pid)
		}
	})
}
