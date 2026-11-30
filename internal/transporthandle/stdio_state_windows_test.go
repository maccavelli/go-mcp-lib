package transporthandle

import (
	"os"
	"testing"

	"golang.org/x/sys/windows"
)

func nativeDescriptorState(t *testing.T, file *os.File) int {
	t.Helper()
	raw, err := file.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	var flags uint32
	var stateErr error
	err = raw.Control(func(fd uintptr) { flags, stateErr = windows.GetFileType(windows.Handle(fd)) })
	if err != nil || stateErr != nil {
		t.Fatalf("descriptor state: %v %v", err, stateErr)
	}
	return int(flags)
}

func prepareNativeDescriptor(_ *testing.T, _ *os.File) {}
