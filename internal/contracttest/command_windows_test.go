//go:build windows

package contracttest

import (
	"errors"
	"os"
	"syscall"
)

// processGone has no handle-free probe on windows: the released process
// handle (handleReleased, checked by assertReaped) is the observable reap.
func processGone(int) error { return nil }

// handleReleased reports the error Process.Signal returns once Wait has
// reaped the child. On windows Wait closes the process handle with the
// "released" status (os/exec_windows.go, "For compatibility we use
// statusReleased here rather than statusDone"), so Signal answers EINVAL; an
// unreaped child would instead be killed and answer nil.
func handleReleased(err error) bool { return errors.Is(err, syscall.EINVAL) }

// forciblyTerminated reports a child ended by TerminateProcess, which the
// standard library calls with exit code 1.
func forciblyTerminated(state *os.ProcessState) bool { return state.ExitCode() == 1 }
