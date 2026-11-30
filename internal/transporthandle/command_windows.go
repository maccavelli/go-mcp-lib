//go:build windows

package transporthandle

import (
	"errors"
	"os"
)

// terminate has no windows equivalent of SIGTERM for a console-less child:
// the stdio binding's forced step there is TerminateProcess (Process.Kill).
func terminate(*os.Process) error { return errors.ErrUnsupported }
