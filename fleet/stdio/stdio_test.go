package stdio_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/maccavelli/go-mcp-lib/fleet/stdio"
	"github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

func TestExpectedShutdown(t *testing.T) {
	cancelled := &mcp.TypedError{Kind: mcp.ErrCancelled, Msg: "server run stopped"}
	expected := map[string]error{
		"eof":            io.EOF,
		"unexpected-eof": io.ErrUnexpectedEOF,
		"net-closed":     net.ErrClosed,
		"os-closed":      os.ErrClosed,
		"closed-pipe":    io.ErrClosedPipe,
		"epipe":          syscall.EPIPE,
		"econnreset":     syscall.ECONNRESET,
		"canceled":       context.Canceled,
		"mcp-cancelled":  cancelled,
		"wrapped":        fmt.Errorf("serve: %w", &os.PathError{Op: "write", Path: "/dev/stdout", Err: syscall.EPIPE}),
		"joined":         errors.Join(errors.New("first"), io.EOF),
		"typed-cause":    &mcp.TypedError{Kind: mcp.ErrTransport, Msg: "connection terminated", Cause: io.ErrClosedPipe},
	}
	for name, err := range expected {
		if !stdio.ExpectedShutdown(err) {
			t.Errorf("FAIL %s: %v not classified as an expected shutdown", name, err)
		}
	}
	unexpected := map[string]error{
		"nil":       nil,
		"deadline":  context.DeadlineExceeded,
		"plain":     errors.New("disk full"),
		"eof-text":  errors.New("got EOF from reader"),
		"pipe-text": errors.New("broken pipe"),
		"transport": &mcp.TypedError{Kind: mcp.ErrTransport, Msg: "connection terminated", Cause: errors.New("frame rejected")},
		"protocol":  &mcp.TypedError{Kind: mcp.ErrProtocol, Msg: "bad frame"},
	}
	for name, err := range unexpected {
		if stdio.ExpectedShutdown(err) {
			t.Errorf("FAIL %s: %v classified as an expected shutdown", name, err)
		}
	}
}

func newServer(t *testing.T) *mcp.Server {
	t.Helper()
	server, err := mcp.NewServer(&mcp.ServerOptions{Implementation: &p.Implementation{Name: "stdio-shutdown", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	return server
}

// limit is a hang guard only, derived from the test deadline.
func limit(t *testing.T) time.Duration {
	t.Helper()
	if end, ok := t.Deadline(); ok {
		return time.Until(end) - time.Second
	}
	return time.Minute
}

func serve(t *testing.T, ctx context.Context, reader io.ReadCloser, writer io.WriteCloser) <-chan error {
	t.Helper()
	handle, err := transport.IO(reader, writer, nil)
	if err != nil {
		t.Fatal(err)
	}
	server := newServer(t)
	done := make(chan error, 1)
	go func() { done <- server.Run(ctx, handle) }()
	return done
}

func await(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(limit(t)):
		t.Fatal("FAIL server.Run did not return")
		return nil
	}
}

// S3: the core's own results for the three ordinary stdio endings. A clean
// EOF needs no classification at all; the other two are expected shutdowns.
func TestRunShutdownClassified(t *testing.T) {
	t.Run("client-closes", func(t *testing.T) {
		inReader, inWriter := io.Pipe()
		outReader, outWriter := io.Pipe()
		go func() { _, _ = io.Copy(io.Discard, outReader) }()
		done := serve(t, t.Context(), inReader, outWriter)
		if err := inWriter.Close(); err != nil {
			t.Fatal(err)
		}
		if err := await(t, done); err != nil {
			t.Errorf("FAIL clean EOF returned %v", err)
		}
	})
	t.Run("context-cancelled", func(t *testing.T) {
		inReader, inWriter := io.Pipe()
		defer func() { _ = inWriter.Close() }()
		outReader, outWriter := io.Pipe()
		go func() { _, _ = io.Copy(io.Discard, outReader) }()
		ctx, cancel := context.WithCancel(t.Context())
		done := serve(t, ctx, inReader, outWriter)
		cancel()
		err := await(t, done)
		if err == nil || !stdio.ExpectedShutdown(err) {
			t.Errorf("FAIL cancellation result %v not an expected shutdown", err)
		}
		if !errors.Is(err, mcp.ErrCancelled) {
			t.Errorf("FAIL cancellation result %v is not mcp.ErrCancelled", err)
		}
	})
	t.Run("peer-stops-reading", func(t *testing.T) {
		inReader, inWriter := io.Pipe()
		outReader, outWriter := io.Pipe()
		done := serve(t, t.Context(), inReader, outWriter)
		if err := outReader.Close(); err != nil {
			t.Fatal(err)
		}
		request := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"c","version":"1"}}}` + "\n"
		if _, err := inWriter.Write([]byte(request)); err != nil {
			t.Fatal(err)
		}
		err := await(t, done)
		if err == nil || !stdio.ExpectedShutdown(err) {
			t.Errorf("FAIL closed output result %v not an expected shutdown", err)
		}
		if !errors.Is(err, mcp.ErrTransport) || !errors.Is(err, io.ErrClosedPipe) {
			t.Errorf("FAIL closed output result %v lacks the transport kind or its write cause", err)
		}
		_ = inWriter.Close()
	})
}
