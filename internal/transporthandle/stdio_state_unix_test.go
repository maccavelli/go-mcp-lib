//go:build darwin || linux

package transporthandle

import (
	"os"
	"testing"

	"golang.org/x/sys/unix"
)

func nativeDescriptorState(t *testing.T, file *os.File) int {
	t.Helper()
	raw, err := file.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	flags := 0
	var stateErr error
	err = raw.Control(func(fd uintptr) { flags, stateErr = unix.FcntlInt(fd, unix.F_GETFL, 0) })
	if err != nil || stateErr != nil {
		t.Fatalf("descriptor state: %v %v", err, stateErr)
	}
	return flags
}

func prepareNativeDescriptor(t *testing.T, file *os.File) {
	t.Helper()
	raw, err := file.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	var stateErr error
	err = raw.Control(func(fd uintptr) { stateErr = unix.SetNonblock(int(fd), false) })
	if err != nil || stateErr != nil {
		t.Fatalf("blocking descriptor setup: %v %v", err, stateErr)
	}
}

// nativeCallPending reports a transfer under way: it holds the stream's mutex.
func nativeCallPending(stream *nativeStream) bool {
	if stream.mu.TryLock() {
		stream.mu.Unlock()
		return false
	}
	return true
}
