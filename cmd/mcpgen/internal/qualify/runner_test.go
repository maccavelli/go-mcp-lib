package qualify

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRepairA11BoundedRunner(t *testing.T) {
	const modeKey = "MCP_QUALIFICATION_TEST_MODE"
	if mode := os.Getenv(modeKey); mode != "" {
		marker := os.Getenv("MCP_QUALIFICATION_TEST_MARKER")
		switch mode {
		case "spawn":
			child := exec.Command(os.Args[0], "-test.run=^TestRepairA11BoundedRunner$")
			child.Env = commandEnvironment([]string{modeKey + "=heartbeat"})
			if err := child.Start(); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(marker+".pid", []byte(strconv.Itoa(child.Process.Pid)), 0o600); err != nil {
				t.Fatal(err)
			}
			time.Sleep(5 * time.Minute)
		case "heartbeat":
			for i := 0; i < 15000; i++ {
				if err := os.WriteFile(marker, []byte(strconv.FormatInt(time.Now().UnixNano(), 10)), 0o600); err != nil {
					return
				}
				time.Sleep(20 * time.Millisecond)
			}
		case "spam":
			for i := 0; i < 100000; i++ {
				if _, err := fmt.Fprint(os.Stdout, strings.Repeat("x", 8192)); err != nil {
					return
				}
			}
		default:
			t.Fatalf("FAIL unknown helper mode %s", mode)
		}
		return
	}
	marker := filepath.Join(t.TempDir(), "heartbeat")
	// The timeout is decided by an event, not by the wall clock: the parent
	// context expires with DeadlineExceeded once the helper has written its
	// child's pid file and the child its first heartbeat. The hang guard only
	// bounds a helper that never gets there.
	guard := hangGuard(t)
	started := newStartedContext(marker, guard)
	defer started.stop()
	code, output := runCommandContext(started, os.Args[0], []string{modeKey + "=spawn", "MCP_QUALIFICATION_TEST_MARKER=" + marker}, "", []string{"-test.run=^TestRepairA11BoundedRunner$"}, 2*guard, 4096)
	if started.guarded() {
		t.Fatalf("FAIL helper did not start its child within the hang guard (%s): %d %s", guard, code, output)
	}
	if code != 124 || !strings.Contains(output, "qualification command timed out") {
		t.Fatalf("FAIL compiler timeout not enforced: %d %s", code, output)
	}
	body, err := os.ReadFile(marker + ".pid")
	if err != nil {
		t.Fatalf("FAIL cancellation fixture did not start child: %v", err)
	}
	pid, err := strconv.Atoi(string(body))
	if err != nil {
		t.Fatal(err)
	}
	// The fallback protects the test environment when a deliberately broken
	// cancellation implementation is being exercised in a scratch copy.
	defer func() {
		if child, err := os.FindProcess(pid); err == nil {
			_ = child.Kill()
			_ = child.Release()
		}
	}()
	time.Sleep(100 * time.Millisecond)
	before, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	after, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Error("FAIL compiler timeout left a child running")
	}
	code, output = runCommand(os.Args[0], []string{modeKey + "=spam"}, "", []string{"-test.run=^TestRepairA11BoundedRunner$"}, hangGuard(t), 4096)
	if code != 125 || !strings.Contains(output, "qualification command output limit exceeded") {
		t.Errorf("FAIL compiler output limit not enforced: %d %s", code, output)
	}
}

// hangGuard bounds a leg that waits on a helper process. It is a guard against
// a hang, never the condition a test decides on: half of the time left before
// the test binary's own deadline less a margin, or a fixed ceiling without one.
func hangGuard(t *testing.T) time.Duration {
	const ceiling = 2 * time.Minute
	const margin = 10 * time.Second
	guard := ceiling
	if deadline, ok := t.Deadline(); ok {
		guard = min(guard, (time.Until(deadline)-margin)/2)
	}
	return max(guard, time.Second)
}

// startedContext is a parent context that expires with DeadlineExceeded once
// the helper's child pid file and its first heartbeat both exist.
type startedContext struct {
	context.Context
	done    chan struct{}
	quit    chan struct{}
	timeout atomic.Bool
}

func newStartedContext(marker string, guard time.Duration) *startedContext {
	c := &startedContext{Context: context.Background(), done: make(chan struct{}), quit: make(chan struct{})}
	go c.watch(marker, guard)
	return c
}

func (c *startedContext) watch(marker string, guard time.Duration) {
	defer close(c.done)
	limit := time.NewTimer(guard)
	defer limit.Stop()
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for {
		if startedFile(marker+".pid", true) && startedFile(marker, false) {
			return
		}
		select {
		case <-tick.C:
		case <-limit.C:
			c.timeout.Store(true)
			return
		case <-c.quit:
			return
		}
	}
}

// startedFile reports whether the file holds a complete value: a whole pid, or
// any heartbeat bytes (a writer truncates before it writes).
func startedFile(path string, pid bool) bool {
	body, err := os.ReadFile(path)
	if err != nil || len(body) == 0 {
		return false
	}
	if pid {
		_, err = strconv.Atoi(string(body))
		return err == nil
	}
	return true
}

func (c *startedContext) Done() <-chan struct{} { return c.done }

func (c *startedContext) Err() error {
	select {
	case <-c.done:
		return context.DeadlineExceeded
	default:
		return nil
	}
}

func (c *startedContext) guarded() bool { return c.timeout.Load() }

func (c *startedContext) stop() {
	select {
	case <-c.quit:
	default:
		close(c.quit)
	}
}

// TestRepairA11CommandLogCancelsAtLimit checks the output-limit leg directly:
// a write that pushes the total past the limit cancels the command's context and
// fails the write. No helper process is involved, so no timing decides it.
func TestRepairA11CommandLogCancelsAtLimit(t *testing.T) {
	var cancelled atomic.Int32
	log := &commandLog{limit: 4, cancel: func() { cancelled.Add(1) }}
	if n, err := log.Write([]byte("abcd")); n != 4 || err != nil {
		t.Fatalf("FAIL write at the limit was refused: %d %v", n, err)
	}
	if cancelled.Load() != 0 || log.exceeded {
		t.Fatalf("FAIL cancel called at the limit: calls=%d exceeded=%v", cancelled.Load(), log.exceeded)
	}
	n, err := log.Write([]byte("e"))
	if err == nil || !strings.Contains(err.Error(), "output limit exceeded") || n != 0 {
		t.Fatalf("FAIL write past the limit not refused: %d %v", n, err)
	}
	if got := cancelled.Load(); got != 1 {
		t.Fatalf("FAIL cancel called %d times past the limit, want 1", got)
	}
	if !log.exceeded {
		t.Fatal("FAIL exceeded flag not set past the limit")
	}
}
