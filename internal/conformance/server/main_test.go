package main

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

// TestRunServesUntilCancelled pins the runner contract: one url= line, a
// live endpoint behind it, and a clean exit on cancellation.
func TestRunServesUntilCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	reader, writer := io.Pipe()
	done := make(chan int, 1)
	var stderr bytes.Buffer
	go func() {
		done <- run(ctx, []string{"-addr", "127.0.0.1:0"}, writer, &stderr, os.Interrupt)
		_ = writer.Close()
	}()
	line, err := bufio.NewReader(reader).ReadString('\n')
	if err != nil || !strings.HasPrefix(line, "url=http://127.0.0.1:") {
		t.Fatalf("FAIL url line %q: %v", line, err)
	}
	go func() { _, _ = io.Copy(io.Discard, reader) }()
	url := strings.TrimSpace(strings.TrimPrefix(line, "url="))
	response, err := http.Get(url)
	if err != nil {
		t.Fatalf("FAIL endpoint unreachable: %v", err)
	}
	_ = response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		t.Errorf("FAIL endpoint not mounted at /mcp: %d", response.StatusCode)
	}
	cancel()
	guard := 30 * time.Second
	if end, ok := t.Deadline(); ok {
		guard = time.Until(end) - 5*time.Second
	}
	select {
	case code := <-done:
		if code != 0 {
			t.Errorf("FAIL exit %d: %s", code, stderr.String())
		}
	case <-time.After(guard):
		t.Fatal("FAIL server did not stop")
	}
}

// TestRunRejectsBadArguments pins the usage and listen failures.
func TestRunRejectsBadArguments(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run(context.Background(), []string{"-unknown"}, &stdout, &stderr, os.Interrupt); code != 2 {
		t.Errorf("FAIL unknown flag exit %d", code)
	}
	if code := run(context.Background(), nil, &stdout, &stderr); code != 2 {
		t.Errorf("FAIL run without signals exit %d", code)
	}
	if code := run(context.Background(), []string{"-addr", "256.0.0.1:x"}, &stdout, &stderr, os.Interrupt); code != 1 {
		t.Errorf("FAIL bad address exit %d", code)
	}
	if stdout.Len() != 0 {
		t.Errorf("FAIL url printed on failure: %q", stdout.String())
	}
}
