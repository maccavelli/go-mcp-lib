//go:build !windows

package transporthandle

import "os"

// openDescriptors counts this process's open file descriptors.
func openDescriptors() (int, error) {
	entries, err := os.ReadDir("/dev/fd")
	return len(entries), err
}
