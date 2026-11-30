//go:build !windows

package transporthandle

import (
	"os"
	"syscall"
)

// terminate asks the child to stop with SIGTERM, the stdio binding's POSIX
// step between closing stdin and SIGKILL.
func terminate(process *os.Process) error { return process.Signal(syscall.SIGTERM) }
