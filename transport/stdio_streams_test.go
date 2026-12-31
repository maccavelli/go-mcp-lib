package transport_test

// Tests of 0036-MADR-add-stdio-streams-initialized-hook-and-notify-tools-changed.md rows ST1 to ST13:
// transport.StdioStreams serves over caller-supplied files with transport.Stdio's close, ownership and
// flag-restore contract. Every wait is an event bounded by stdioDeadline, a hang guard; no clock decides.

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"testing"

	mcp "github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
	"github.com/maccavelli/go-mcp-lib/transport"
)

const (
	streamsInitialize  = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"streams","version":"1"}}}`
	streamsInitialized = `{"jsonrpc":"2.0","method":"notifications/initialized"}`
)

// streamPipes are two pipes: the server reads in and writes out; the peer
// writes peerOut and reads peerIn.
type streamPipes struct {
	in, out         *os.File
	peerIn, peerOut *os.File
}

// newStreamPipes puts the server's files into blocking mode (File.Fd does so
// on unix), as a process's inherited standard streams are: closing such a
// file does not interrupt a read already blocked on it (MADR ST8).
func newStreamPipes(t *testing.T) *streamPipes {
	t.Helper()
	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	_, _ = inR.Fd(), outW.Fd()
	pipes := &streamPipes{in: inR, out: outW, peerIn: outR, peerOut: inW}
	t.Cleanup(func() {
		for _, file := range []*os.File{inW, outR, inR, outW} {
			_ = file.Close()
		}
	})
	return pipes
}

// lines delivers every line the server writes; the channel closes at EOF.
func (s *streamPipes) lines() <-chan string {
	out := make(chan string, 64)
	go func() {
		defer close(out)
		reader := bufio.NewReader(s.peerIn)
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			out <- strings.TrimSuffix(line, "\n")
		}
	}()
	return out
}

func (s *streamPipes) send(t *testing.T, frames ...string) {
	t.Helper()
	if _, err := io.WriteString(s.peerOut, strings.Join(frames, "\n")+"\n"); err != nil {
		t.Fatalf("FAIL write to the server: %v", err)
	}
}

type streamReply struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Result json.RawMessage `json:"result"`
	Error  json.RawMessage `json:"error"`
}

// awaitReply returns the reply with id, skipping notifications; every line
// must parse as one message.
func awaitReply(ctx context.Context, t *testing.T, lines <-chan string, id string) streamReply {
	t.Helper()
	for {
		select {
		case line, ok := <-lines:
			if !ok {
				t.Fatalf("FAIL the server's output ended before reply %s", id)
			}
			var reply streamReply
			if err := json.Unmarshal([]byte(line), &reply); err != nil {
				t.Fatalf("FAIL unparsable line on out (%d bytes): %v", len(line), err)
			}
			if string(reply.ID) == id {
				return reply
			}
		case <-ctx.Done():
			t.Fatalf("FAIL no reply %s before the hang guard", id)
		}
	}
}

func streamServer(t *testing.T) *mcp.Server {
	t.Helper()
	server, err := mcp.NewServer(&mcp.ServerOptions{Implementation: &p.Implementation{Name: "streams", Version: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "echo"}, func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, any, error) {
		return mcp.TextResult("ok"), nil, nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "big"}, func(context.Context, *mcp.ToolRequest, map[string]any) (*p.CallToolResult, any, error) {
		return mcp.TextResult(strings.Repeat("a", 5<<20)), nil, nil
	}); err != nil {
		t.Fatal(err)
	}
	return server
}

func connectStreams(ctx context.Context, t *testing.T, server *mcp.Server, pipes *streamPipes, limits *transport.Limits) *mcp.ServerSession {
	t.Helper()
	handle, err := transport.StdioStreams(pipes.in, pipes.out, limits)
	if err != nil {
		t.Fatalf("FAIL StdioStreams: %v", err)
	}
	session, err := server.Connect(ctx, handle)
	if err != nil {
		t.Fatalf("FAIL connect over StdioStreams: %v", err)
	}
	t.Cleanup(func() { _ = session.Shutdown(context.Background()) })
	return session
}

func callFrame(id int, tool string) string {
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":%q}}`, id, tool)
}

// ST1, ST2: frames go to out only. With the variable os.Stdout swapped to a
// pipe across Connect, nothing reaches that pipe and every reply is on out.
func TestStdioStreamsRoundTrip(t *testing.T) {
	ctx := stdioDeadline(t)
	pipes := newStreamPipes(t)
	swapR, swapW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = swapR.Close(); _ = swapW.Close() })
	swapped := make(chan []byte, 64)
	go func() {
		defer close(swapped)
		for {
			chunk := make([]byte, 64<<10)
			n, err := swapR.Read(chunk)
			if n > 0 {
				swapped <- chunk[:n]
			}
			if err != nil {
				return
			}
		}
	}()
	saved := os.Stdout
	os.Stdout = swapW
	handle, err := transport.StdioStreams(pipes.in, pipes.out, nil)
	var session *mcp.ServerSession
	if err == nil {
		session, err = streamServer(t).Connect(ctx, handle)
	}
	// Acquisition happens at Connect; the test's own output needs the real stdout back.
	os.Stdout = saved
	if err != nil {
		t.Fatalf("FAIL ST1 StdioStreams connect: %v", err)
	}
	lines := pipes.lines()
	exchange := func(id string, frames ...string) streamReply {
		t.Helper()
		pipes.send(t, frames...)
		done := make(chan streamReply, 1)
		go func() {
			for line := range lines {
				var reply streamReply
				if json.Unmarshal([]byte(line), &reply) == nil && string(reply.ID) == id {
					done <- reply
					return
				}
			}
		}()
		select {
		case reply := <-done:
			return reply
		case chunk := <-swapped:
			t.Fatalf("FAIL ST2 a frame went to the swapped os.Stdout instead of out: %q", chunk)
		case <-ctx.Done():
			t.Fatalf("FAIL ST2 no reply %s on out before the hang guard", id)
		}
		return streamReply{}
	}
	if reply := exchange("1", streamsInitialize); reply.Result == nil {
		t.Fatalf("FAIL ST1 initialize over out: %s", reply.Error)
	}
	if reply := exchange("2", streamsInitialized, callFrame(2, "echo")); !strings.Contains(string(reply.Result), `"ok"`) {
		t.Errorf("FAIL ST1 tools/call over out: %s %s", reply.Result, reply.Error)
	}
	if err := session.Shutdown(ctx); err != nil {
		t.Errorf("FAIL ST1 shutdown: %v", err)
	}
	if err := swapW.Close(); err != nil {
		t.Fatal(err)
	}
	var leaked []byte
	for chunk := range swapped {
		leaked = append(leaked, chunk...)
	}
	if len(leaked) != 0 {
		t.Errorf("FAIL ST2 %d bytes reached the swapped os.Stdout: %q", len(leaked), leaked)
	}
}

// ST3, ST4: a nil file or one file for both directions is a construction
// error with no handle.
func TestStdioStreamsRejectsInput(t *testing.T) {
	pipes := newStreamPipes(t)
	for _, tc := range []struct {
		name    string
		in, out *os.File
	}{
		{"ST3 nil input", nil, pipes.out},
		{"ST3 nil output", pipes.in, nil},
		{"ST3 both nil", nil, nil},
		{"ST4 input is output", pipes.in, pipes.in},
		{"ST4 output is input", pipes.out, pipes.out},
	} {
		handle, err := transport.StdioStreams(tc.in, tc.out, nil)
		if err == nil || handle != (transport.Handle{}) {
			t.Errorf("FAIL %s: handle returned, error %v", tc.name, err)
		}
	}
}

// ST6: acquisition is deferred to Connect. A closed output fails Connect and
// closes the owned input; a closed input fails Connect and leaves the output
// usable.
func TestStdioStreamsClosedFile(t *testing.T) {
	t.Run("output-closed", func(t *testing.T) {
		ctx := stdioDeadline(t)
		pipes := newStreamPipes(t)
		if err := pipes.out.Close(); err != nil {
			t.Fatal(err)
		}
		handle, err := transport.StdioStreams(pipes.in, pipes.out, nil)
		if err != nil {
			t.Fatalf("FAIL ST6 construction must defer acquisition: %v", err)
		}
		session, err := streamServer(t).Connect(ctx, handle)
		if err == nil {
			_ = session.Shutdown(context.Background())
			t.Fatal("FAIL ST6 Connect succeeded over a closed output")
		}
		if err := pipes.in.Close(); !errors.Is(err, os.ErrClosed) {
			t.Errorf("FAIL ST6 the owned input was not closed after the output failed: %v", err)
		}
	})
	t.Run("input-closed", func(t *testing.T) {
		ctx := stdioDeadline(t)
		pipes := newStreamPipes(t)
		if err := pipes.in.Close(); err != nil {
			t.Fatal(err)
		}
		handle, err := transport.StdioStreams(pipes.in, pipes.out, nil)
		if err != nil {
			t.Fatalf("FAIL ST6 construction must defer acquisition: %v", err)
		}
		session, err := streamServer(t).Connect(ctx, handle)
		if err == nil {
			_ = session.Shutdown(context.Background())
			t.Fatal("FAIL ST6 Connect succeeded over a closed input")
		}
		lines := pipes.lines()
		if _, err := io.WriteString(pipes.out, "still-open\n"); err != nil {
			t.Fatalf("FAIL ST6 the output is not usable after a failed Connect: %v", err)
		}
		select {
		case line := <-lines:
			if line != "still-open" {
				t.Errorf("FAIL ST6 output carried %q", line)
			}
		case <-ctx.Done():
			t.Error("FAIL ST6 the output write never arrived")
		}
	})
}

// ST7: at termination the input is closed and the output is not; the caller
// can still write to it.
func TestStdioStreamsOwnership(t *testing.T) {
	ctx := stdioDeadline(t)
	pipes := newStreamPipes(t)
	session := connectStreams(ctx, t, streamServer(t), pipes, nil)
	lines := pipes.lines()
	pipes.send(t, streamsInitialize)
	if reply := awaitReply(ctx, t, lines, "1"); reply.Result == nil {
		t.Fatalf("FAIL ST7 initialize: %s", reply.Error)
	}
	if err := session.Shutdown(ctx); err != nil {
		t.Errorf("FAIL ST7 shutdown: %v", err)
	}
	if err := pipes.in.Close(); !errors.Is(err, os.ErrClosed) {
		t.Errorf("FAIL ST7 the input was not closed at termination: %v", err)
	}
	if _, err := io.WriteString(pipes.out, "caller-owned\n"); err != nil {
		t.Fatalf("FAIL ST7 the output was closed at termination: %v", err)
	}
	select {
	case line := <-lines:
		if line != "caller-owned" {
			t.Errorf("FAIL ST7 output after termination carried %q", line)
		}
	case <-ctx.Done():
		t.Error("FAIL ST7 the caller's write after termination never arrived")
	}
}

// ST8: Shutdown while the transport's read on the (blocking) input is
// pending returns, the session ends, and the read end is released: a write
// from the peer then fails, because no reader holds the pipe open.
func TestStdioStreamsCloseUnblocksRead(t *testing.T) {
	ctx := stdioDeadline(t)
	pipes := newStreamPipes(t)
	session := connectStreams(ctx, t, streamServer(t), pipes, nil)
	lines := pipes.lines()
	pipes.send(t, streamsInitialize)
	if reply := awaitReply(ctx, t, lines, "1"); reply.Result == nil {
		t.Fatalf("FAIL ST8 initialize: %s", reply.Error)
	}
	// The transport's reader is now blocked on the input, waiting for the
	// next frame.
	stopped := make(chan error, 1)
	go func() { stopped <- session.Shutdown(context.Background()) }()
	select {
	case err := <-stopped:
		if err != nil {
			t.Errorf("FAIL ST8 shutdown with a pending read: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("FAIL ST8 Shutdown did not return while a read on the input was pending")
	}
	if err := session.Wait(ctx); errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("FAIL ST8 the session did not end: %v", err)
	}
	if _, err := io.WriteString(pipes.peerOut, "late\n"); err == nil {
		t.Error("FAIL ST8 the input's read end is still held after Shutdown returned")
	}
}

// ST9: the peer closes its read end; the reply write fails (EPIPE or a broken
// pipe, never a SIGPIPE exit) and the session ends with a transport error.
func TestStdioStreamsWriterError(t *testing.T) {
	ctx := stdioDeadline(t)
	pipes := newStreamPipes(t)
	session := connectStreams(ctx, t, streamServer(t), pipes, nil)
	if err := pipes.peerIn.Close(); err != nil {
		t.Fatal(err)
	}
	pipes.send(t, streamsInitialize)
	err := session.Wait(ctx)
	switch {
	case errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil:
		t.Fatalf("FAIL ST9 the session did not end after the writer failed: %v", err)
	case err == nil:
		t.Error("FAIL ST9 the session ended without a transport error")
	case !errors.Is(err, mcp.ErrTransport):
		t.Errorf("FAIL ST9 the session ended with %v, want an mcp.ErrTransport", err)
	}
}

// ST10: replies and progress notifications written from many goroutines never
// interleave: every line on out parses as one message.
func TestStdioStreamsConcurrentFrames(t *testing.T) {
	const calls = 24
	ctx := stdioDeadline(t)
	server := streamServer(t)
	var progressErrs sync.Map
	if err := mcp.AddTool(server, &mcp.ToolRegistration{Name: "chatty"}, func(ctx context.Context, request *mcp.ToolRequest, input struct {
		N int `json:"n"`
	}) (*p.CallToolResult, any, error) {
		if err := request.Session().NotifyProgress(ctx, fmt.Sprintf("p%d", input.N), 1, strings.Repeat("m", 32<<10)); err != nil {
			progressErrs.Store(input.N, err)
		}
		return mcp.TextResult(strings.Repeat(fmt.Sprintf("%02d", input.N%100), 64<<10)), nil, nil
	}); err != nil {
		t.Fatal(err)
	}
	pipes := newStreamPipes(t)
	connectStreams(ctx, t, server, pipes, nil)
	lines := pipes.lines()
	pipes.send(t, streamsInitialize)
	if reply := awaitReply(ctx, t, lines, "1"); reply.Result == nil {
		t.Fatalf("FAIL ST10 initialize: %s", reply.Error)
	}
	frames := []string{streamsInitialized}
	for n := range calls {
		frames = append(frames, fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"chatty","arguments":{"n":%d},"_meta":{"progressToken":"p%d"}}}`, n+10, n, n))
	}
	pipes.send(t, frames...)
	replies, notes := map[string]bool{}, 0
	for len(replies) < calls {
		select {
		case line, ok := <-lines:
			if !ok {
				t.Fatalf("FAIL ST10 output ended after %d replies", len(replies))
			}
			var reply streamReply
			if err := json.Unmarshal([]byte(line), &reply); err != nil {
				t.Fatalf("FAIL ST10 interleaved frame: an unparsable line of %d bytes: %v", len(line), err)
			}
			if reply.Method == "notifications/progress" {
				notes++
				continue
			}
			if reply.Result == nil || replies[string(reply.ID)] {
				t.Fatalf("FAIL ST10 reply %s: %s", reply.ID, reply.Error)
			}
			replies[string(reply.ID)] = true
		case <-ctx.Done():
			t.Fatalf("FAIL ST10 %d of %d replies before the hang guard", len(replies), calls)
		}
	}
	progressErrs.Range(func(key, value any) bool {
		t.Errorf("FAIL ST10 progress from call %v: %v", key, value)
		return true
	})
	if notes == 0 {
		t.Error("FAIL ST10 no progress notification was written alongside the replies")
	}
}

// ST13: limits as StdioWithLimits: nil selects defaults, the value is copied
// and resolved at construction, and an invalid value returns no handle.
func TestStdioStreamsLimits(t *testing.T) {
	bigReply := func(t *testing.T, limits *transport.Limits, mutate func()) streamReply {
		t.Helper()
		ctx := stdioDeadline(t)
		pipes := newStreamPipes(t)
		handle, err := transport.StdioStreams(pipes.in, pipes.out, limits)
		if err != nil {
			t.Fatalf("FAIL ST13 StdioStreams: %v", err)
		}
		mutate()
		session, err := streamServer(t).Connect(ctx, handle)
		if err != nil {
			t.Fatalf("FAIL ST13 connect: %v", err)
		}
		t.Cleanup(func() { _ = session.Shutdown(context.Background()) })
		lines := pipes.lines()
		pipes.send(t, streamsInitialize)
		awaitReply(ctx, t, lines, "1")
		pipes.send(t, streamsInitialized, callFrame(2, "big"))
		reply := awaitReply(ctx, t, lines, "2")
		pipes.send(t, callFrame(3, "echo"))
		if next := awaitReply(ctx, t, lines, "3"); !strings.Contains(string(next.Result), `"ok"`) {
			t.Errorf("FAIL ST13 the call after the large reply: %s %s", next.Result, next.Error)
		}
		return reply
	}
	t.Run("nil-defaults", func(t *testing.T) {
		if reply := bigReply(t, nil, func() {}); reply.Result != nil || reply.Error == nil {
			t.Errorf("FAIL ST13 a 5 MiB reply crossed the default 4 MiB frame (result %d bytes)", len(reply.Result))
		}
	})
	t.Run("copied-at-construction", func(t *testing.T) {
		frame := 16 << 20
		if reply := bigReply(t, &transport.Limits{FrameBytes: &frame}, func() { frame = 4 << 20 }); reply.Result == nil {
			t.Errorf("FAIL ST13 a later change to the caller's limits took effect: %s", reply.Error)
		}
	})
	t.Run("invalid", func(t *testing.T) {
		pipes := newStreamPipes(t)
		zero, negative, over := 0, -1, 16<<20+1
		for _, limits := range []transport.Limits{{FrameBytes: &zero}, {FrameBytes: &negative}, {FrameBytes: &over}, {AllowLargeFrames: true}} {
			handle, err := transport.StdioStreams(pipes.in, pipes.out, &limits)
			if err == nil || handle != (transport.Handle{}) {
				t.Errorf("FAIL ST13 invalid limits %+v returned a handle, error %v", limits, err)
			}
		}
	})
}
