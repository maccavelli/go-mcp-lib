//go:build !windows

package contracttest

import (
	"errors"
	"os"
	"syscall"
)

// processGone reports a pid that no longer exists: kill(pid, 0) succeeds for
// a running process and for an unreaped zombie alike.
func processGone(pid int) error {
	if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		return errors.Join(errors.New("kill(pid, 0) did not report ESRCH"), err)
	}
	return nil
}

// handleReleased reports the error Process.Signal returns once Wait has
// reaped the child: os.ErrProcessDone on unix.
func handleReleased(err error) bool { return errors.Is(err, os.ErrProcessDone) }

// forciblyTerminated reports a child ended by SIGKILL.
func forciblyTerminated(state *os.ProcessState) bool {
	status, ok := state.Sys().(syscall.WaitStatus)
	return ok && status.Signaled() && status.Signal() == syscall.SIGKILL
}
