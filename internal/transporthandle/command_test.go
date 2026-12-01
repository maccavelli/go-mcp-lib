package transporthandle

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"testing"
	"time"
)

// commandChildEnv re-executes this test binary as a plain child process.
const commandChildEnv = "GO_MCP_LIB_TRANSPORTHANDLE_CHILD"

func init() {
	if mode := os.Getenv(commandChildEnv); mode != "" {
		os.Exit(runCommandChild(mode))
	}
}

// runCommandChild: "cat" echoes stdin and exits 0 on EOF; "close-stdout"
// closes stdout and then outlives stdin EOF; "exit-now" exits 4 at once.
func runCommandChild(mode string) int {
	switch mode {
	case "cat":
		if _, err := io.Copy(os.Stdout, os.Stdin); err != nil {
			return 1
		}
		return 0
	case "close-stdout":
		_ = os.Stdout.Close()
		_, _ = io.Copy(io.Discard, os.Stdin)
		for {
			time.Sleep(time.Hour)
		}
	case "exit-now":
		fmt.Fprintln(os.Stderr, "exit-now")
		return 4
	}
	return 2
}

func commandGuard(t *testing.T) (context.Context, context.CancelFunc) {
	t.Helper()
	deadline, ok := t.Deadline()
	if !ok {
		deadline = time.Now().Add(10 * time.Minute)
	}
	return context.WithDeadline(context.Background(), deadline.Add(-10*time.Second))
}

func childCmd(t *testing.T, mode string) *exec.Cmd {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(executable)
	cmd.Env = append(os.Environ(), commandChildEnv+"="+mode)
	return cmd
}

func commandOf(t *testing.T, handle Handle) *commandTransport {
	t.Helper()
	guarded, ok := Unwrap(handle).(*guardedTransport)
	if !ok {
		t.Fatalf("FAIL command handle is %T", Unwrap(handle))
	}
	command, ok := guarded.source.(*commandTransport)
	if !ok {
		t.Fatalf("FAIL command source is %T", guarded.source)
	}
	return command
}

func TestCommandRejectsInvalidCmd(t *testing.T) {
	started := childCmd(t, "cat")
	stdin, err := started.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := started.Start(); err != nil {
		t.Fatal(err)
	}
	_ = stdin.Close()
	defer func() { _ = started.Wait() }()
	withStdin, withStdout := childCmd(t, "cat"), childCmd(t, "cat")
	withStdin.Stdin, withStdout.Stdout = os.Stdin, io.Discard
	negative := childCmd(t, "cat")
	negative.WaitDelay = -time.Second
	zero := 0
	cases := map[string]struct {
		cmd    *exec.Cmd
		limits Limits
	}{
		"nil":            {nil, Limits{}},
		"started":        {started, Limits{}},
		"stdin owned":    {withStdin, Limits{}},
		"stdout owned":   {withStdout, Limits{}},
		"negative grace": {negative, Limits{}},
		"invalid limits": {childCmd(t, "cat"), Limits{FrameBytes: &zero}},
	}
	for name, entry := range cases {
		if handle, err := Command(entry.cmd, entry.limits); err == nil || Unwrap(handle) != nil {
			t.Errorf("FAIL %s accepted: %v", name, err)
		}
	}
}

func TestCommandDefersStart(t *testing.T) {
	cmd := childCmd(t, "cat")
	handle, err := Command(cmd, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Process != nil {
		t.Fatal("FAIL Command started the child before Connect")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Unwrap(handle).Connect(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("FAIL cancelled Connect: %v", err)
	}
	if cmd.Process != nil {
		t.Error("FAIL a cancelled Connect started the child")
	}
}

// C12, C16: a local close stops and reaps the child and closes both of the
// parent's pipe ends; a zero WaitDelay selects the default grace.
func TestCommandClosesPipes(t *testing.T) {
	ctx, cancel := commandGuard(t)
	defer cancel()
	cmd := childCmd(t, "cat")
	handle, err := Command(cmd, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	connection, err := Unwrap(handle).Connect(ctx)
	if err != nil {
		t.Fatalf("FAIL connect: %v", err)
	}
	if cmd.WaitDelay != defaultGrace {
		t.Errorf("FAIL grace %s, want default %s", cmd.WaitDelay, defaultGrace)
	}
	if err := connection.Close(); err != nil {
		t.Errorf("FAIL close: %v", err)
	}
	process := commandOf(t, handle).child
	select {
	case <-process.exited:
	default:
		t.Fatal("FAIL close returned before the child was reaped")
	}
	if code := cmd.ProcessState.ExitCode(); code != 0 {
		t.Errorf("FAIL cat child exit %d, want 0 after stdin EOF", code)
	}
	for name, file := range map[string]*os.File{"stdin": process.stdin, "stdout": process.stdout} {
		if err := file.Close(); !errors.Is(err, os.ErrClosed) {
			t.Errorf("FAIL parent %s end left open: %v", name, err)
		}
	}
	if err := State(handle).Err(); err != nil {
		t.Errorf("FAIL local close recorded a failure: %v", err)
	}
}

// C21: a child that closes stdout but keeps running is stopped and reaped,
// and the end is an interruption carrying its exit status.
func TestCommandStdoutClosedChildAlive(t *testing.T) {
	ctx, cancel := commandGuard(t)
	defer cancel()
	cmd := childCmd(t, "close-stdout")
	cmd.WaitDelay = 100 * time.Millisecond
	handle, err := Command(cmd, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	connection, err := Unwrap(handle).Connect(ctx)
	if err != nil {
		t.Fatalf("FAIL connect: %v", err)
	}
	defer func() { _ = connection.Close() }()
	if _, err := connection.Read(ctx); err == nil {
		t.Fatal("FAIL read succeeded from a closed stdout")
	}
	failure := State(handle).Err()
	var exitErr *exec.ExitError
	if !errors.Is(failure, ErrInterrupted) || !errors.As(failure, &exitErr) {
		t.Errorf("FAIL stdout close not an interruption with exit status: %v", failure)
	}
	if cmd.ProcessState == nil {
		t.Error("FAIL lingering child not reaped")
	}
}

// C22: a write to a child that already exited is an interruption carrying
// its exit status; after a local close the raw error is returned.
func TestCommandWriteAfterExit(t *testing.T) {
	cmd := childCmd(t, "exit-now")
	process, err := startChild(cmd)
	if err != nil {
		t.Fatal(err)
	}
	<-process.exited
	_, err = childWriter{process}.Write([]byte("{}\n"))
	var transportErr *Error
	var exitErr *exec.ExitError
	if !errors.As(err, &transportErr) || !transportErr.OutcomeUnknown || !errors.Is(err, ErrInterrupted) ||
		!errors.As(err, &exitErr) || exitErr.ExitCode() != 4 {
		t.Errorf("FAIL write to an exited child: %v", err)
	}
	if err := (childReader{process}).Close(); err != nil {
		t.Errorf("FAIL close: %v", err)
	}
	if _, err := (childWriter{process}).Write([]byte("{}\n")); err == nil || errors.Is(err, ErrInterrupted) {
		t.Errorf("FAIL write after a local close: %v", err)
	}
	if n, err := (childReader{process}).Read(make([]byte, 8)); n != 0 || !errors.Is(err, io.EOF) {
		t.Errorf("FAIL read after a local close: %d %v", n, err)
	}
}

// C6, C8: a start failure is ErrExec and releases every pipe end.
func TestCommandStartFailure(t *testing.T) {
	const attempts = 16
	before, err := openDescriptors()
	if err != nil {
		t.Fatal(err)
	}
	for range attempts {
		cmd := exec.Command(fmt.Sprintf("go-mcp-lib-absent-%d", time.Now().UnixNano()))
		if _, err := startChild(cmd); !errors.Is(err, ErrExec) || !errors.Is(err, exec.ErrNotFound) {
			t.Fatalf("FAIL start failure: %v", err)
		}
	}
	after, err := openDescriptors()
	if err != nil {
		t.Fatal(err)
	}
	// Four pipe ends per attempt are at stake; one leaked end per attempt
	// already reaches the bound. openDescriptors counts only file descriptors
	// (unix) or file-object handles (windows), never the runtime's own thread
	// handles, which grow as the scheduler starts threads.
	if after-before >= attempts {
		t.Errorf("FAIL %d start failures leaked %d descriptors", attempts, after-before)
	}
}
