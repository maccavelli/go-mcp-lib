//go:build !windows

package main

import (
	"os"
	"syscall"
	"testing"
)

// lockRunnerFile takes golangci-lint's runner lock (flock(2), as gofrs/flock
// does on unix) and returns its release. golangci-lint removes the file when
// it releases it, and a lock on a removed file excludes nobody, so the lock is
// retaken until the held file is the one at path.
func lockRunnerFile(t *testing.T, path string) func() {
	t.Helper()
	for {
		file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX); err != nil {
			_ = file.Close()
			t.Fatal(err)
		}
		held, heldErr := file.Stat()
		current, currentErr := os.Stat(path)
		if heldErr == nil && currentErr == nil && os.SameFile(held, current) {
			return func() {
				_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
				_ = file.Close()
			}
		}
		_ = file.Close()
	}
}
