//go:build windows

package main

import (
	"os"
	"syscall"
	"testing"
	"unsafe"
)

var (
	kernel32     = syscall.NewLazyDLL("kernel32.dll")
	lockFileEx   = kernel32.NewProc("LockFileEx")
	unlockFileEx = kernel32.NewProc("UnlockFileEx")
)

// lockfileExclusiveLock is LOCKFILE_EXCLUSIVE_LOCK.
const lockfileExclusiveLock = 2

// lockRunnerFile takes golangci-lint's runner lock (LockFileEx on the first
// byte, as gofrs/flock does on windows), waiting for it, and returns its
// release. windows refuses to remove a file another handle holds open.
func lockRunnerFile(t *testing.T, path string) func() {
	t.Helper()
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	var overlapped syscall.Overlapped
	if ok, _, err := lockFileEx.Call(file.Fd(), lockfileExclusiveLock, 0, 1, 0, uintptr(unsafe.Pointer(&overlapped))); ok == 0 {
		_ = file.Close()
		t.Fatalf("LockFileEx: %v", err)
	}
	return func() {
		var overlapped syscall.Overlapped
		_, _, _ = unlockFileEx.Call(file.Fd(), 0, 1, 0, uintptr(unsafe.Pointer(&overlapped)))
		_ = file.Close()
	}
}
