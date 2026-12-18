package transporthandle

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
)

type nativeWriteResult struct {
	n   int
	err error
}

func TestNativeOutputAbort(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stream, err := newNativeStream(writer, false)
	if err != nil {
		_ = reader.Close()
		_ = writer.Close()
		t.Fatal(err)
	}
	done := make(chan nativeWriteResult, 1)
	closed := make(chan error, 1)
	go func() { n, err := stream.Write(bytes.Repeat([]byte{'x'}, 1<<20)); done <- nativeWriteResult{n, err} }()
	joinedWrite, joinedClose, joinedFirst := false, false, false
	first := make(chan error, 1)
	defer func() {
		// Drain only after the cancellation assertions. This releases broken
		// scratch plants as well, so the test never abandons their goroutines.
		drained := make(chan struct{})
		go func() { _, _ = io.Copy(io.Discard, reader); close(drained) }()
		if !joinedWrite {
			select {
			case <-done:
			case <-time.After(2 * time.Second):
				t.Error("FAIL SE09.output-cleanup: write did not join")
			}
		}
		if !joinedClose {
			select {
			case err := <-closed:
				if err != nil {
					t.Errorf("FAIL SE09.output-cleanup: close: %v", err)
				}
			case <-time.After(2 * time.Second):
				t.Error("FAIL SE09.output-cleanup: close did not join")
			}
		}
		_ = writer.Close()
		_ = reader.Close()
		if !joinedFirst {
			select {
			case err := <-first:
				if err != nil {
					t.Logf("entry observer cleanup: %v", err)
				}
			case <-time.After(2 * time.Second):
				t.Error("FAIL SE09.output-cleanup: entry observer did not join")
			}
		}
		select {
		case <-drained:
		case <-time.After(2 * time.Second):
			t.Error("FAIL SE09.output-cleanup: drain did not join")
		}
	}()
	go func() { _, err := io.ReadFull(reader, make([]byte, 1)); first <- err }()
	select {
	case err := <-first:
		joinedFirst = true
		if err != nil {
			t.Error("FAIL SE09.output-entry: ", err)
		}
	case <-time.After(2 * time.Second):
		t.Error("FAIL SE09.output-entry: real pipe write was not observed")
	}
	select {
	case result := <-done:
		joinedWrite = true
		t.Errorf("FAIL SE09.output-not-blocked: %+v", result)
	default:
	}
	go func() { closed <- stream.Close() }()
	select {
	case err := <-closed:
		joinedClose = true
		if err != nil {
			t.Error("FAIL SE09.output-close: ", err)
		}
	case <-time.After(time.Second):
		t.Error("FAIL SE09.output-abort: close failed to release a real blocked pipe")
	}
	if !joinedWrite {
		select {
		case result := <-done:
			joinedWrite = true
			if result.err == nil || result.n == 1<<20 {
				t.Errorf("FAIL SE09.output-cause: %+v", result)
			}
		case <-time.After(time.Second):
			t.Error("FAIL SE09.output-join: write remained blocked")
		}
	}
	if _, err := writer.Stat(); err != nil {
		t.Error("FAIL SE09.borrowed-output-closed: ", err)
	}
}

func TestNativeInputAbort(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeNativeTestFile(t, writer) })
	stream, err := newNativeStream(reader, true)
	if err != nil {
		_ = reader.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { closeNativeTestFile(t, reader) })
	done := make(chan error, 1)
	go func() { _, err := stream.Read(make([]byte, 1)); done <- err }()
	closed := make(chan error, 1)
	go func() { closed <- stream.Close() }()
	select {
	case err := <-closed:
		if err != nil {
			t.Error("FAIL SE09.input-close: ", err)
		}
	case <-time.After(time.Second):
		_ = writer.Close()
		if err := <-closed; err != nil {
			t.Errorf("FAIL SE09.input-cleanup-close: %v", err)
		}
		t.Error("FAIL SE09.input-abort: close failed to release read")
	}
	select {
	case err := <-done:
		if err == nil {
			t.Error("FAIL SE09.input-cause: missing close error")
		}
	case <-time.After(time.Second):
		_ = writer.Close()
		if err := <-done; err == nil {
			t.Error("FAIL SE09.input-cleanup-cause")
		}
		t.Error("FAIL SE09.input-join: read remained blocked")
	}
	if err := reader.Close(); !errors.Is(err, os.ErrClosed) {
		t.Errorf("FAIL SE09.owned-input-open: %v", err)
	}
	if err := stream.Close(); err != nil {
		t.Error("FAIL SE09.repeated-close: ", err)
	}
}

func TestNativeStreamOwnership(t *testing.T) {
	if os.Getenv("GO_MCP_STDIO_LIMITS_CHILD") == "1" {
		runStdioLimitsOwnershipChild()
		return
	}
	t.Run("constructor", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		command := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestNativeStreamOwnership$")
		command.Env = append(os.Environ(), "GO_MCP_STDIO_LIMITS_CHILD=1")
		stdout, err := command.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := command.Start(); err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(stdout)
		if err != nil {
			t.Fatal(err)
		}
		if err := command.Wait(); err != nil {
			t.Errorf("FAIL constructor-restore: %v", err)
		}
		if !bytes.Contains(body, []byte("limits-output-still-open")) {
			t.Errorf("FAIL constructor-restore: %q", body)
		}
	})
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeNativeTestFile(t, reader) })
	t.Cleanup(func() { closeNativeTestFile(t, writer) })
	prepareNativeDescriptor(t, writer)
	before := nativeDescriptorState(t, writer)
	stream, err := newNativeStream(writer, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := stream.Close(); err != nil {
		t.Fatal(err)
	}
	if after := nativeDescriptorState(t, writer); after != before {
		t.Errorf("FAIL SE09.borrowed-state: before %d after %d", before, after)
	}
	got := make(chan string, 1)
	go func() { body := make([]byte, len("borrowed")); _, _ = io.ReadFull(reader, body); got <- string(body) }()
	if _, err := io.WriteString(writer, "borrowed"); err != nil {
		t.Error("FAIL SE09.borrowed-write: ", err)
	}
	if value := <-got; value != "borrowed" {
		t.Errorf("FAIL SE09.borrowed-data: %q", value)
	}
	if _, err := stream.Write([]byte("late")); !errors.Is(err, os.ErrClosed) {
		t.Errorf("FAIL SE09.write-after-close: %v", err)
	}
}

func closeNativeTestFile(t *testing.T, file *os.File) {
	t.Helper()
	if err := file.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
		t.Errorf("FAIL SE09.file-cleanup: %v", err)
	}
}

type cleanupFailure struct {
	io.Reader
	err error
}

func (c *cleanupFailure) Close() error { return c.err }

func TestTransportCleanupCauses(t *testing.T) {
	primary := errors.New("primary failure")
	cleanup := errors.New("cleanup failure")
	failure := NewFailure()
	failure.Attach(&cleanupFailure{err: cleanup})
	if err := failure.Fail(primary); !errors.Is(err, primary) || !errors.Is(err, cleanup) {
		t.Errorf("FAIL SE09.failure-cleanup-cause: %v", err)
	}
	if err := failure.Err(); !errors.Is(err, primary) || !errors.Is(err, cleanup) {
		t.Errorf("FAIL SE09.observable-cleanup-cause: %v", err)
	}
	if body, err := readBody(&cleanupFailure{Reader: strings.NewReader("body"), err: cleanup}, 32); string(body) != "body" || !errors.Is(err, cleanup) {
		t.Errorf("FAIL SE09.body-close-cause: %q %v", body, err)
	}
}

func TestStdioBlockedProcess(t *testing.T) {
	if os.Getenv("GO_MCP_STDIO_ABORT_CHILD") == "1" {
		runStdioAbortChild()
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestStdioBlockedProcess$")
	command.Env = append(os.Environ(), "GO_MCP_STDIO_ABORT_CHILD=1")
	stdin, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	stderr, err := command.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	waited := false
	defer func() {
		if !waited {
			_ = command.Process.Kill()
			_ = command.Wait()
		}
		_ = stdin.Close()
		_ = stdout.Close()
		_ = stderr.Close()
	}()
	if _, err := io.ReadFull(stdout, make([]byte, 1)); err != nil {
		t.Fatal("FAIL SE09.stdio-entry: ", err)
	}
	if _, err := io.WriteString(stdin, "{\"jsonrpc\":\"2.0\",\"method\":\"notifications/cancelled\",\"params\":{\"requestId\":\"one\"}}\n"); err != nil {
		t.Fatal(err)
	}
	// Output stays blocked until the child confirms cancellation and join.
	line, err := bufio.NewReader(stderr).ReadString('\n')
	if err != nil || line != "closed-and-joined\n" {
		t.Fatalf("FAIL SE09.stdio-abort: %q %v", line, err)
	}
	body, err := io.ReadAll(stdout)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasSuffix(body, []byte("borrowed-output-still-open")) {
		t.Error("FAIL SE09.stdio-borrowed-output")
	}
	err = command.Wait()
	waited = true
	if err != nil {
		t.Error("FAIL SE09.stdio-exit: ", err)
	}
}

func runStdioAbortChild() {
	fail := func(err error) { _, _ = fmt.Fprintln(os.Stderr, "FAIL SE09.stdio-child:", err); os.Exit(1) }
	connection, err := Unwrap(Stdio()).Connect(context.Background())
	if err != nil {
		fail(err)
	}
	message, err := jsonrpc.DecodeMessage([]byte(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"one","reason":"` + strings.Repeat("x", 1<<20) + `"}}`))
	if err != nil {
		fail(err)
	}
	done := make(chan error, 1)
	go func() { done <- connection.Write(context.Background(), message) }()
	if _, err := connection.Read(context.Background()); err != nil {
		fail(err)
	}
	if err := connection.Close(); err != nil {
		fail(err)
	}
	if err := <-done; err == nil {
		fail(errors.New("blocked write unexpectedly succeeded"))
	}
	_, _ = fmt.Fprintln(os.Stderr, "closed-and-joined")
	if _, err := io.WriteString(os.Stdout, "borrowed-output-still-open"); err != nil {
		fail(err)
	}
	os.Exit(0)
}

func runStdioLimitsOwnershipChild() {
	handle, err := StdioWithLimits(Limits{})
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "FAIL constructor-restore:", err)
		os.Exit(1)
	}
	connection, err := Unwrap(handle).Connect(context.Background())
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "FAIL constructor-restore:", err)
		os.Exit(1)
	}
	if err := connection.Close(); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "FAIL constructor-restore:", err)
		os.Exit(1)
	}
	if _, err := io.WriteString(os.Stdout, "limits-output-still-open"); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "FAIL constructor-restore:", err)
		os.Exit(1)
	}
	os.Exit(0)
}
