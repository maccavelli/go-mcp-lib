package transporthandle

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// ErrExec classifies a child process that could not be started.
var ErrExec = errors.New("transport: child process could not be started")

// defaultGrace bounds each shutdown step when cmd.WaitDelay is zero.
const defaultGrace = 5 * time.Second

// errExitedCleanly is the cause recorded for a child that ended with status 0
// without a local close: its outcome is still unknown to in-flight callers.
var errExitedCleanly = errors.New("transport: child process exited with status 0")

type commandTransport struct {
	cmd     *exec.Cmd
	bounds  limits
	failure *Failure
	era     *Era
	raw     *RawResults
	child   *child
}

// Command validates a child process transport; Connect starts the child.
func Command(cmd *exec.Cmd, options Limits) (Handle, error) {
	switch {
	case cmd == nil:
		return Handle{}, errors.New("transport: command is required")
	case cmd.Process != nil:
		return Handle{}, errors.New("transport: command already started")
	case cmd.Stdin != nil || cmd.Stdout != nil:
		return Handle{}, errors.New("transport: command stdin and stdout belong to the transport")
	case cmd.WaitDelay < 0:
		return Handle{}, errors.New("transport: command grace period must not be negative")
	}
	bounds, err := resolveLimits(options)
	if err != nil {
		return Handle{}, err
	}
	failure := NewFailure()
	era := NewEra(nil)
	raw := NewRawResults()
	handle := New(&guardedTransport{source: &commandTransport{cmd: cmd, bounds: bounds, failure: failure, era: era, raw: raw}, failure: failure})
	handle.state.failure, handle.state.era, handle.state.stream, handle.state.raw = failure, era, true, raw
	return handle, nil
}

// Connect starts the child before the SDK can write anything, so a start
// failure is an ErrExec error that precedes any probe (FA22).
func (t *commandTransport) Connect(ctx context.Context) (sdk.Connection, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	process, err := startChild(t.cmd)
	if err != nil {
		return nil, err
	}
	t.child = process
	writerGuard := &frameWriter{source: childWriter{process}, limits: t.bounds, failure: t.failure, era: t.era, raw: t.raw}
	t.failure.BindEmitter(writerGuard.emit)
	// Like IO, the reader outlives Connect's context: a later child exit is an
	// interruption, never a cancellation of the finished Connect.
	frames := newFrameReader(context.Background(), childReader{process}, t.bounds, t.failure, false, false)
	frames.era, frames.raw, frames.carrier = t.era, t.raw, true
	return (&sdk.IOTransport{Reader: frames, Writer: writerGuard, MaxLineLength: t.bounds.frame + 2}).Connect(ctx)
}

// child owns one started process and the parent's ends of its stdio pipes.
type child struct {
	cmd    *exec.Cmd
	grace  time.Duration
	stdin  *os.File
	stdout *os.File
	// exited closes after cmd.Wait returns; waitErr is written before.
	exited  chan struct{}
	waitErr error
	// local marks a close requested by this side.
	local     atomic.Bool
	stopOnce  sync.Once
	closeOnce sync.Once
	closeErr  error
}

// startChild connects the child to pipes the transport owns as *os.File
// values, so exec copies nothing on stdin/stdout and Wait never closes the
// parent's ends under a pending read.
func startChild(cmd *exec.Cmd) (*child, error) {
	if cmd.WaitDelay == 0 {
		cmd.WaitDelay = defaultGrace
	}
	inRead, inWrite, err := os.Pipe()
	if err != nil {
		return nil, &Error{Kind: ErrExec, Cause: err, Message: "child process pipes unavailable"}
	}
	outRead, outWrite, err := os.Pipe()
	if err != nil {
		return nil, &Error{Kind: ErrExec, Cause: errors.Join(err, inRead.Close(), inWrite.Close()), Message: "child process pipes unavailable"}
	}
	cmd.Stdin, cmd.Stdout = inRead, outWrite
	started := cmd.Start()
	// The child holds its own copies; the parent keeps only its ends, so the
	// child's exit is the parent's EOF.
	released := errors.Join(inRead.Close(), outWrite.Close())
	if started != nil {
		return nil, &Error{Kind: ErrExec, Cause: errors.Join(started, inWrite.Close(), outRead.Close()), Message: "child process could not be started"}
	}
	process := &child{cmd: cmd, grace: cmd.WaitDelay, stdin: inWrite, stdout: outRead, exited: make(chan struct{})}
	go process.reap()
	if released != nil {
		_ = process.close()
		return nil, &Error{Kind: ErrExec, Cause: released, Message: "child process pipes unavailable"}
	}
	return process, nil
}

// reap waits for the child as soon as it starts, so it never lingers as a
// zombie; Wait also drains cmd.Stderr into the caller's hook.
func (c *child) reap() {
	c.waitErr = c.cmd.Wait()
	close(c.exited)
}

// await reports whether the child exited within d.
func (c *child) await(d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-c.exited:
		return true
	case <-timer.C:
		return false
	}
}

// stop runs the stdio shutdown sequence once: close stdin, wait a grace
// period, terminate where the platform can (SIGTERM) and wait again, then
// kill. It returns after the child is reaped.
func (c *child) stop() {
	c.stopOnce.Do(func() {
		_ = c.stdin.Close()
		if c.await(c.grace) {
			return
		}
		if terminate(c.cmd.Process) == nil && c.await(c.grace) {
			return
		}
		_ = c.cmd.Process.Kill()
		<-c.exited
	})
}

// close is a local close: stop and reap the child, then release stdout.
func (c *child) close() error {
	c.local.Store(true)
	c.stop()
	c.closeOnce.Do(func() { c.closeErr = c.stdout.Close() })
	return c.closeErr
}

// ended handles a child that went away without a local close: it lets the
// child finish exiting (Wait drains its stderr into the hook), stops it if
// it lingers, and reports the interruption with the exit status.
func (c *child) ended(cause error) error {
	if !c.await(c.grace) {
		c.stop()
	}
	exit := c.waitErr
	if exit == nil {
		exit = errExitedCleanly
	}
	return &Error{Kind: ErrInterrupted, Cause: errors.Join(cause, exit), Message: "child process ended; caller recovery required", OutcomeUnknown: true}
}

type childReader struct{ c *child }

func (r childReader) Read(body []byte) (int, error) {
	n, err := r.c.stdout.Read(body)
	if err == nil || n > 0 {
		return n, nil
	}
	if r.c.local.Load() {
		return 0, io.EOF
	}
	if errors.Is(err, io.EOF) {
		// EOF stays out of the chain: it would read as an ordinary end.
		err = nil
	}
	return 0, r.c.ended(err)
}

func (r childReader) Close() error { return r.c.close() }

type childWriter struct{ c *child }

func (w childWriter) Write(body []byte) (int, error) {
	n, err := w.c.stdin.Write(body)
	if err != nil && !w.c.local.Load() {
		return n, w.c.ended(err)
	}
	return n, err
}

func (w childWriter) Close() error { return w.c.close() }
