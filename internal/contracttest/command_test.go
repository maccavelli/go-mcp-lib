package contracttest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

// The command child is this test binary re-executed: commandChildEnv selects
// its role and commandShutdownEnv how it reacts to stdin EOF and SIGTERM. It
// runs from init, before the test framework, and never returns.
const (
	commandChildEnv    = "GO_MCP_LIB_CONTRACT_CHILD"
	commandShutdownEnv = "GO_MCP_LIB_CONTRACT_CHILD_SHUTDOWN"
)

func init() {
	if mode := os.Getenv(commandChildEnv); mode != "" {
		os.Exit(runCommandChild(mode, os.Getenv(commandShutdownEnv)))
	}
}

// runCommandChild is the child's whole life. "server" serves a library server
// on its standard streams; "probe-exit" reads one frame and exits 5.
// Shutdown "cooperative" exits 0 on stdin EOF, "term" exits 7 on SIGTERM only,
// and "stubborn" ignores both until it is killed.
func runCommandChild(mode, shutdown string) int {
	fmt.Fprintf(os.Stderr, "CHILD start pid=%d\n", os.Getpid())
	terms := make(chan os.Signal, 1)
	switch shutdown {
	case "term":
		signal.Notify(terms, syscall.SIGTERM)
	case "stubborn":
		signal.Ignore(syscall.SIGTERM)
	}
	switch mode {
	case "probe-exit":
		line := make([]byte, 1)
		for {
			if _, err := os.Stdin.Read(line); err != nil || line[0] == '\n' {
				break
			}
		}
		fmt.Fprintln(os.Stderr, "CHILD probe-exit")
		return 5
	case "server":
		if err := serveCommandChild(); err != nil {
			fmt.Fprintf(os.Stderr, "CHILD serve error: %v\n", err)
		}
	default:
		fmt.Fprintf(os.Stderr, "CHILD unknown mode %q\n", mode)
		return 2
	}
	switch shutdown {
	case "term", "stubborn":
		for {
			select {
			case <-terms:
				return 7
			case <-time.After(time.Hour):
			}
		}
	}
	return 0
}

type commandCrashInput struct {
	Token string `json:"token"`
	Code  int    `json:"code"`
}

type commandEmpty struct{}

func serveCommandChild() error {
	server, err := mcp.NewServer(&mcp.ServerOptions{Implementation: implementation("command-child")})
	if err != nil {
		return err
	}
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "echo", Description: "echo msg"},
		func(_ context.Context, _ *mcp.ToolRequest, input echoInput) (*p.CallToolResult, echoOutput, error) {
			return nil, echoOutput{Echo: input.Msg}, nil
		}); err != nil {
		return err
	}
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "slow", Description: "sleep ms or until cancelled"},
		func(ctx context.Context, _ *mcp.ToolRequest, input slowInput) (*p.CallToolResult, slowOutput, error) {
			select {
			case <-time.After(time.Duration(input.MS) * time.Millisecond):
				return nil, slowOutput{Done: true}, nil
			case <-ctx.Done():
				return nil, slowOutput{}, ctx.Err()
			}
		}); err != nil {
		return err
	}
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "crash", Description: "write a stderr tail, then exit mid-call"},
		func(_ context.Context, _ *mcp.ToolRequest, input commandCrashInput) (*p.CallToolResult, commandEmpty, error) {
			// stdout ends before the last stderr line, as when a crashing
			// process's output stream is torn down first: the parent's EOF
			// then precedes the tail, which only the reap ordering delivers.
			_ = os.Stdout.Close()
			time.Sleep(100 * time.Millisecond)
			fmt.Fprintf(os.Stderr, "CHILD crash-tail %s\n", input.Token)
			os.Exit(input.Code)
			return nil, commandEmpty{}, nil
		}); err != nil {
		return err
	}
	stdout := &exitAfterAnswer{WriteCloser: os.Stdout}
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "exit-later", Description: "answer, then exit 0 while idle"},
		func(context.Context, *mcp.ToolRequest, commandEmpty) (*p.CallToolResult, commandEmpty, error) {
			stdout.armed.Store(true)
			return nil, commandEmpty{}, nil
		}); err != nil {
		return err
	}
	handle, err := transport.IO(&commandMethodTap{ReadCloser: os.Stdin}, stdout, nil)
	if err != nil {
		return err
	}
	return server.Run(context.Background(), handle)
}

// exitAfterAnswer is the child's stdout. Once exit-later arms it, the child
// exits 0 right after the next complete frame (that call's answer) is in the
// pipe, so it answers and then exits while idle on any host. A timer started
// when the handler returns cannot promise that: under load the server can
// still be encoding the answer when the timer fires, and the child then exits
// without answering, which the parent rightly reports as an interruption.
type exitAfterAnswer struct {
	io.WriteCloser
	armed atomic.Bool
}

func (w *exitAfterAnswer) Write(body []byte) (int, error) {
	n, err := w.WriteCloser.Write(body)
	if err == nil && w.armed.Load() && bytes.HasSuffix(body, []byte{'\n'}) {
		fmt.Fprintln(os.Stderr, "CHILD exit-later")
		os.Exit(0)
	}
	return n, err
}

// commandMethodTap reports each inbound method (and tool name) on stderr, so
// the parent sees the child's wire without owning its pipes.
type commandMethodTap struct {
	io.ReadCloser
	pending []byte
}

func (r *commandMethodTap) Read(body []byte) (int, error) {
	n, err := r.ReadCloser.Read(body)
	r.pending = append(r.pending, body[:n]...)
	for {
		end := bytes.IndexByte(r.pending, '\n')
		if end < 0 {
			break
		}
		var frame struct {
			Method string `json:"method"`
			Params struct {
				Name string `json:"name"`
			} `json:"params"`
		}
		if json.Unmarshal(r.pending[:end], &frame) == nil && frame.Method != "" {
			fmt.Fprintf(os.Stderr, "CHILD method=%s name=%s\n", frame.Method, frame.Params.Name)
		}
		r.pending = r.pending[end+1:]
	}
	return n, err
}

// stderrHook is the caller's stderr hook: a buffer whose waiters wake on each
// write, so tests wait for an event instead of polling.
type stderrHook struct {
	mu      sync.Mutex
	buf     bytes.Buffer
	changed chan struct{}
}

func newStderrHook() *stderrHook { return &stderrHook{changed: make(chan struct{})} }

func (h *stderrHook) Write(body []byte) (int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	n, err := h.buf.Write(body)
	close(h.changed)
	h.changed = make(chan struct{})
	return n, err
}

func (h *stderrHook) String() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.buf.String()
}

// waitFor reports whether text appeared before ctx ended.
func (h *stderrHook) waitFor(ctx context.Context, text string) bool {
	for {
		h.mu.Lock()
		found, changed := strings.Contains(h.buf.String(), text), h.changed
		h.mu.Unlock()
		if found {
			return true
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return false
		}
	}
}

// guardContext is a hang guard derived from the test deadline; it never sets
// an outcome budget.
func guardContext(t *testing.T) (context.Context, context.CancelFunc) {
	t.Helper()
	deadline, ok := t.Deadline()
	if !ok {
		deadline = time.Now().Add(10 * time.Minute)
	}
	return context.WithDeadline(context.Background(), deadline.Add(-10*time.Second))
}

func commandChild(t *testing.T, mode, shutdown string) (*exec.Cmd, *stderrHook) {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(executable)
	cmd.Env = append(os.Environ(), commandChildEnv+"="+mode, commandShutdownEnv+"="+shutdown)
	hook := newStderrHook()
	cmd.Stderr = hook
	return cmd, hook
}

func commandHandle(t *testing.T, cmd *exec.Cmd) transport.Handle {
	t.Helper()
	handle, err := transport.Command(cmd, nil)
	if err != nil {
		t.Fatalf("FAIL transport.Command: %v", err)
	}
	return handle
}

// assertReaped checks that the child was waited for by the transport: its
// state is recorded, the process handle is released, and (on unix) the pid
// no longer exists, so no zombie remains.
func assertReaped(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	if cmd.ProcessState == nil {
		t.Fatalf("FAIL child pid %d was not reaped", cmd.Process.Pid)
	}
	if err := cmd.Process.Signal(os.Kill); !handleReleased(err) {
		t.Errorf("FAIL child process handle still live after reap: %v", err)
	}
	if err := processGone(cmd.Process.Pid); err != nil {
		t.Errorf("FAIL child pid %d still exists (zombie or leak): %v", cmd.Process.Pid, err)
	}
}

func assertInterrupted(t *testing.T, label string, err error) {
	t.Helper()
	if err == nil {
		t.Fatalf("FAIL %s: no error", label)
	}
	if !errors.Is(err, transport.ErrInterrupted) || !errors.Is(err, mcp.ErrTransport) {
		t.Errorf("FAIL %s not a classified interruption: %v", label, err)
	}
	var transportErr *transport.Error
	if !errors.As(err, &transportErr) || !transportErr.OutcomeUnknown {
		t.Errorf("FAIL %s does not flag an unknown outcome: %v", label, err)
	}
	if errors.Is(err, mcp.ErrCancelled) {
		t.Errorf("FAIL %s classified as cancellation: %v", label, err)
	}
}

// FA09: the transport spawns, wires and reaps a child, and the dual-era
// client probes and falls back through it exactly as on any stream.
func TestTransportCommandLifecycle(t *testing.T) {
	ctx, cancel := guardContext(t)
	defer cancel()
	t.Run("modern", func(t *testing.T) {
		cmd, stderr := commandChild(t, "server", "cooperative")
		session, err := newClient(t, nil).Connect(ctx, commandHandle(t, cmd))
		if err != nil {
			t.Fatalf("FAIL connect to modern child: %v; stderr:\n%s", err, stderr)
		}
		callEcho(t, ctx, session, "modern-child")
		if err := session.Close(); err != nil {
			t.Errorf("FAIL close: %v", err)
		}
		assertReaped(t, cmd)
		if code := cmd.ProcessState.ExitCode(); code != 0 {
			t.Errorf("FAIL cooperative child exit %d, want 0", code)
		}
		log := stderr.String()
		if !strings.Contains(log, "CHILD method=server/discover") || strings.Contains(log, "CHILD method=initialize") {
			t.Errorf("FAIL modern child did not see a probe without initialize:\n%s", log)
		}
		if !strings.Contains(log, "CHILD method=tools/call name=echo") {
			t.Errorf("FAIL child stderr not forwarded to the hook:\n%s", log)
		}
	})
	for name, args := range map[string][]string{
		"legacy-answer": {"-mode", "server-stdio"},
		"legacy-silent": {"-mode", "server-stdio", "-discover", "silent"},
	} {
		t.Run(name, func(t *testing.T) {
			cmd := exec.Command(legacyPeerBinary(t), args...)
			stderr := newStderrHook()
			cmd.Stderr = stderr
			options := &mcp.ConnectOptions{DiscoverTimeout: 300 * time.Millisecond}
			session, err := newClient(t, nil).ConnectWithOptions(ctx, commandHandle(t, cmd), options)
			if err != nil {
				t.Fatalf("FAIL connect to go-sdk v1.6.1 child: %v; stderr:\n%s", err, stderr)
			}
			if !hasTool(t, ctx, session, "echo") {
				t.Error("FAIL legacy child tools/list lacks echo")
			}
			callEcho(t, ctx, session, name)
			if err := session.Probe(ctx); err != nil {
				t.Errorf("FAIL legacy child probe: %v", err)
			}
			if err := session.Close(); err != nil {
				t.Errorf("FAIL close: %v", err)
			}
			assertReaped(t, cmd)
			if name == "legacy-silent" && !strings.Contains(stderr.String(), "LEGACYPEER discover") {
				t.Errorf("FAIL legacy child stderr not forwarded to the hook: %q", stderr)
			}
		})
	}
}

// FA09: Close stops the child with the stdio shutdown sequence (stdin EOF,
// then SIGTERM on unix, then a forced kill) within bounded grace periods,
// and always reaps it.
func TestTransportCommandReap(t *testing.T) {
	ctx, cancel := guardContext(t)
	defer cancel()
	for _, shutdown := range []string{"cooperative", "term", "stubborn"} {
		t.Run(shutdown, func(t *testing.T) {
			cmd, stderr := commandChild(t, "server", shutdown)
			if shutdown != "cooperative" {
				// The child never exits on stdin EOF, so any grace ends in escalation.
				cmd.WaitDelay = 200 * time.Millisecond
			}
			session, err := newClient(t, nil).Connect(ctx, commandHandle(t, cmd))
			if err != nil {
				t.Fatalf("FAIL connect: %v; stderr:\n%s", err, stderr)
			}
			callEcho(t, ctx, session, shutdown)
			closed := make(chan error, 1)
			go func() { closed <- session.Close() }()
			select {
			case err := <-closed:
				if err != nil {
					t.Errorf("FAIL close: %v", err)
				}
			case <-ctx.Done():
				_ = cmd.Process.Kill()
				t.Fatalf("FAIL close did not return; stderr:\n%s", stderr)
			}
			assertReaped(t, cmd)
			code := cmd.ProcessState.ExitCode()
			switch {
			case shutdown == "cooperative":
				if code != 0 {
					t.Errorf("FAIL cooperative child exit %d, want 0 (stdin EOF must come first)", code)
				}
			case shutdown == "term" && runtime.GOOS != "windows":
				if code != 7 {
					t.Errorf("FAIL term child exit %d, want 7 (SIGTERM before SIGKILL)", code)
				}
			default:
				// stubborn everywhere, and term on windows, which has no SIGTERM.
				if !forciblyTerminated(cmd.ProcessState) {
					t.Errorf("FAIL %s child not forcibly terminated: %v", shutdown, cmd.ProcessState)
				}
			}
			if count := strings.Count(stderr.String(), "CHILD start"); count != 1 {
				t.Errorf("FAIL child started %d times", count)
			}
		})
	}
}

// FA22: an absent binary is a typed exec error from Connect, before any
// process or probe exists.
func TestCommandMissingBinary(t *testing.T) {
	ctx, cancel := guardContext(t)
	defer cancel()
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	for name, path := range map[string]string{
		"bare":     fmt.Sprintf("go-mcp-lib-absent-%d%s", time.Now().UnixNano(), suffix),
		"absolute": filepath.Join(t.TempDir(), "absent"+suffix),
	} {
		t.Run(name, func(t *testing.T) {
			cmd := exec.Command(path)
			session, err := newClient(t, nil).Connect(ctx, commandHandle(t, cmd))
			assertExecError(t, session, cmd, err)
			if !errors.Is(err, exec.ErrNotFound) && !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("FAIL missing-binary cause lost: %v", err)
			}
		})
	}
}

// FA22: a file that is not executable is a typed exec error from Connect.
func TestCommandNotExecutable(t *testing.T) {
	ctx, cancel := guardContext(t)
	defer cancel()
	path := filepath.Join(t.TempDir(), "not-executable.txt")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(path)
	session, err := newClient(t, nil).Connect(ctx, commandHandle(t, cmd))
	assertExecError(t, session, cmd, err)
	if runtime.GOOS != "windows" && !errors.Is(err, fs.ErrPermission) {
		t.Errorf("FAIL not-executable cause lost: %v", err)
	}
}

func assertExecError(t *testing.T, session *mcp.ClientSession, cmd *exec.Cmd, err error) {
	t.Helper()
	if session != nil {
		_ = session.Close()
		t.Fatal("FAIL connect succeeded without a child")
	}
	if !errors.Is(err, transport.ErrExec) || !errors.Is(err, mcp.ErrTransport) {
		t.Errorf("FAIL not a typed exec error: %v", err)
	}
	if errors.Is(err, transport.ErrInterrupted) || errors.Is(err, mcp.ErrProtocol) {
		t.Errorf("FAIL exec failure reached the probe: %v", err)
	}
	if cmd.Process != nil {
		t.Errorf("FAIL a process exists after a start failure: pid %d", cmd.Process.Pid)
	}
}

// FA22: a child that exits during the probe ends Connect with a typed
// interruption (EI11: never a legacy fallback), its stderr already delivered
// and the child reaped.
func TestCommandExitDuringProbe(t *testing.T) {
	ctx, cancel := guardContext(t)
	defer cancel()
	cmd, stderr := commandChild(t, "probe-exit", "cooperative")
	session, err := newClient(t, nil).Connect(ctx, commandHandle(t, cmd))
	if session != nil {
		_ = session.Close()
		t.Fatal("FAIL connect succeeded against an exiting child")
	}
	if !errors.Is(err, transport.ErrInterrupted) || errors.Is(err, transport.ErrExec) {
		t.Errorf("FAIL exit during probe not classified as an interruption: %v", err)
	}
	if !strings.Contains(stderr.String(), "CHILD probe-exit") {
		t.Errorf("FAIL stderr tail not delivered before Connect returned: %q", stderr)
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 5 {
		t.Errorf("FAIL exit status not retained: %v", err)
	}
	assertReaped(t, cmd)
}

// FA22: a child exiting mid-call interrupts every in-flight call with the
// exit status in the chain and its stderr tail already at the hook; the
// library never restarts it.
func TestCommandExitMidCall(t *testing.T) {
	ctx, cancel := guardContext(t)
	defer cancel()
	for name, code := range map[string]int{"crash": 3, "exit-zero": 0} {
		t.Run(name, func(t *testing.T) {
			cmd, stderr := commandChild(t, "server", "cooperative")
			connectCtx, cancelConnect := context.WithCancel(ctx)
			session, err := newClient(t, nil).Connect(connectCtx, commandHandle(t, cmd))
			// A finished Connect's context never reclassifies a later exit.
			cancelConnect()
			if err != nil {
				t.Fatalf("FAIL connect: %v; stderr:\n%s", err, stderr)
			}
			defer func() { _ = session.Close() }()
			slow := make(chan error, 1)
			go func() {
				_, err := session.CallTool(ctx, "slow", map[string]any{"ms": 600000})
				slow <- err
			}()
			if !stderr.waitFor(ctx, "CHILD method=tools/call name=slow") {
				t.Fatalf("FAIL slow call never reached the child; stderr:\n%s", stderr)
			}
			token := fmt.Sprintf("tail-%d", time.Now().UnixNano())
			_, crashErr := session.CallTool(ctx, "crash", map[string]any{"token": token, "code": code})
			tail := stderr.String()
			assertInterrupted(t, "crashing call", crashErr)
			if !strings.Contains(tail, "CHILD crash-tail "+token) {
				t.Errorf("FAIL stderr tail not at the hook when the call returned: %q", tail)
			}
			var slowErr error
			select {
			case slowErr = <-slow:
			case <-ctx.Done():
				t.Fatal("FAIL in-flight slow call never returned")
			}
			assertInterrupted(t, "in-flight call", slowErr)
			for label, err := range map[string]error{"crashing call": crashErr, "in-flight call": slowErr} {
				var exitErr *exec.ExitError
				if code != 0 && (!errors.As(err, &exitErr) || exitErr.ExitCode() != code) {
					t.Errorf("FAIL %s lost exit status %d: %v", label, code, err)
				}
			}
			assertInterrupted(t, "session wait", session.Wait(ctx))
			if _, err := session.CallTool(ctx, "echo", map[string]any{"msg": "after"}); err == nil {
				t.Error("FAIL call succeeded after the child exited")
			}
			assertReaped(t, cmd)
			if got := cmd.ProcessState.ExitCode(); got != code {
				t.Errorf("FAIL child exit %d, want %d", got, code)
			}
			if count := strings.Count(stderr.String(), "CHILD start"); count != 1 {
				t.Errorf("FAIL child started %d times: no automatic restart allowed", count)
			}
		})
	}
	t.Run("idle", func(t *testing.T) {
		cmd, stderr := commandChild(t, "server", "cooperative")
		session, err := newClient(t, nil).Connect(ctx, commandHandle(t, cmd))
		if err != nil {
			t.Fatalf("FAIL connect: %v; stderr:\n%s", err, stderr)
		}
		defer func() { _ = session.Close() }()
		if _, err := session.CallTool(ctx, "exit-later", nil); err != nil {
			t.Fatalf("FAIL exit-later: %v", err)
		}
		assertInterrupted(t, "idle session wait", session.Wait(ctx))
		if !strings.Contains(stderr.String(), "CHILD exit-later") {
			t.Errorf("FAIL stderr tail missing: %q", stderr)
		}
		assertReaped(t, cmd)
		if count := strings.Count(stderr.String(), "CHILD start"); count != 1 {
			t.Errorf("FAIL child started %d times", count)
		}
	})
}
