package recall_test

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/maccavelli/go-mcp-lib/fleet/recall"
)

// The legacy recall server is go-sdk v1.6.1, the SDK every mcplib-based fleet
// server runs today. Its sources are .txt fixtures, so the repository keeps
// exactly three modules; each test process builds them into a temporary
// module with -mod=readonly and no network.
var legacyRecall struct {
	once sync.Once
	dir  string
	path string
	err  error
}

func TestMain(m *testing.M) {
	code := m.Run()
	if legacyRecall.dir != "" {
		_ = os.RemoveAll(legacyRecall.dir)
	}
	os.Exit(code)
}

func legacyBinary(t *testing.T) string {
	t.Helper()
	legacyRecall.once.Do(func() {
		directory, err := os.MkdirTemp("", "fleet-legacyrecall-")
		if err != nil {
			legacyRecall.err = err
			return
		}
		legacyRecall.dir = directory
		for source, destination := range map[string]string{"go.mod.txt": "go.mod", "go.sum.txt": "go.sum", "main.go.txt": "main.go"} {
			body, err := os.ReadFile(filepath.Join("testdata", "legacyrecall", source))
			if err != nil {
				legacyRecall.err = err
				return
			}
			if err := os.WriteFile(filepath.Join(directory, destination), body, 0o600); err != nil {
				legacyRecall.err = err
				return
			}
		}
		name := "legacyrecall"
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		output := filepath.Join(directory, name)
		command := exec.Command("go", "build", "-o", output, ".")
		command.Dir = directory
		command.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off", "GOFLAGS=-mod=readonly", "GOPROXY=off")
		if combined, err := command.CombinedOutput(); err != nil {
			legacyRecall.err = fmt.Errorf("build legacy recall: %w: %s", err, combined)
			return
		}
		legacyRecall.path = output
	})
	if legacyRecall.err != nil {
		t.Fatalf("FAIL legacy recall fixture: %v", legacyRecall.err)
	}
	return legacyRecall.path
}

// syncBuilder collects a child's stderr; the copy goroutine and the test read
// it concurrently.
type syncBuilder struct {
	mu      sync.Mutex
	builder strings.Builder
}

func (b *syncBuilder) Write(body []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.builder.Write(body)
}

func (b *syncBuilder) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.builder.String()
}

type legacyServer struct {
	stdin io.WriteCloser
	done  chan error
	url   string
}

// startLegacy runs the fixture and returns its endpoint; stop ends it.
func startLegacy(t *testing.T, args ...string) *legacyServer {
	t.Helper()
	server, err := tryStart(t, args...)
	if err != nil {
		t.Fatalf("FAIL legacy recall start: %v", err)
	}
	return server
}

func (s *legacyServer) stop(t *testing.T) {
	t.Helper()
	if s.stdin == nil {
		return
	}
	_ = s.stdin.Close()
	s.stdin = nil
	// Cleanup runs after t.Context is cancelled, so the hang guard here is a
	// timer from the test deadline.
	guard := 2 * time.Minute
	if end, ok := t.Deadline(); ok {
		guard = time.Until(end)
	}
	select {
	case err := <-s.done:
		if err != nil {
			t.Errorf("FAIL legacy recall exit: %v", err)
		}
	case <-time.After(guard):
		t.Error("FAIL legacy recall did not exit")
	}
}

func TestLegacyServerCalls(t *testing.T) {
	server := startLegacy(t)
	client := newClient(t, server.url, nil)
	run(t, client)
	ctx := hangGuard(t)
	for name, call := range map[string]func() ([]byte, error){
		"get":    func() ([]byte, error) { return client.Get(ctx, recall.Args{"key": "k"}) },
		"list":   func() ([]byte, error) { return client.List(ctx, recall.Args{"namespace": "sessions"}) },
		"search": func() ([]byte, error) { return client.Search(ctx, recall.Args{"query": "q"}) },
	} {
		body, err := call()
		if err != nil {
			t.Fatalf("FAIL legacy %s: %v", name, err)
		}
		if got := members(t, body); got["tool"] != name || got["server"] != "legacy" {
			t.Errorf("FAIL legacy %s returned %s", name, body)
		}
	}
	body, err := client.Metrics(ctx)
	if want := coreData(t, server.url, "get_metrics"); err != nil || string(body) != want {
		t.Errorf("FAIL legacy metrics %s %v, want the delivered member %s", body, err, want)
	}
	if err := client.Save(ctx, recall.Record{SessionID: "s", State: map[string]any{"a": 1}}); err != nil {
		t.Errorf("FAIL legacy save: %v", err)
	}
}

// A legacy recall restarting (self-update) at the same address: the client's
// session is lost, it reconnects, and calls work again.
func TestLegacyServerRestart(t *testing.T) {
	first := startLegacy(t, "-name", "before")
	address := strings.TrimSuffix(strings.TrimPrefix(first.url, "http://"), "/mcp")
	client := newClient(t, first.url, nil)
	run(t, client)
	ctx := hangGuard(t)
	if body, err := client.Get(ctx, nil); err != nil || members(t, body)["server"] != "before" {
		t.Fatalf("FAIL before restart: %s %v", body, err)
	}
	first.stop(t)
	if _, err := client.Get(ctx, nil); err == nil {
		t.Fatal("FAIL call to a stopped server succeeded")
	}
	for {
		// The old listener may linger briefly; retry the bind within the guard.
		_, err := tryStart(t, "-name", "after", "-addr", address)
		if err == nil {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatalf("FAIL legacy recall could not rebind %s: %v", address, err)
		case <-time.After(20 * time.Millisecond):
		}
	}
	if err := client.WaitReady(ctx); err != nil {
		t.Fatalf("FAIL never reconnected: %v", err)
	}
	body, err := client.Get(ctx, nil)
	if err != nil || members(t, body)["server"] != "after" {
		t.Fatalf("FAIL after restart: %s %v", body, err)
	}
}

func tryStart(t *testing.T, args ...string) (*legacyServer, error) {
	t.Helper()
	command := exec.Command(legacyBinary(t), args...)
	stdin, err := command.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr syncBuilder
	command.Stderr = &stderr
	if err := command.Start(); err != nil {
		return nil, err
	}
	server := &legacyServer{stdin: stdin, done: make(chan error, 1)}
	line, err := bufio.NewReader(stdout).ReadString('\n')
	go func() { server.done <- command.Wait() }()
	if err != nil || !strings.HasPrefix(line, "LISTEN ") {
		server.stop(t)
		return nil, errors.Join(fmt.Errorf("legacy recall did not listen: %q; stderr: %s", line, stderr.String()), err)
	}
	t.Cleanup(func() { server.stop(t) })
	server.url = strings.TrimSpace(strings.TrimPrefix(line, "LISTEN "))
	return server, nil
}
