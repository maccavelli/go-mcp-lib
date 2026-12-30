//go:build windows

package mcp

import (
	"fmt"
	"os"
	"syscall"
	"testing"
	"unsafe"
)

// A copy of internal/transporthandle/command_windows_test.go's handle count,
// which is unexported in another package.
var closeBoundNtQueryInformationProcess = syscall.NewLazyDLL("ntdll.dll").NewProc("NtQueryInformationProcess")

const (
	closeBoundProcessHandleInformation = 51         // PROCESSINFOCLASS ProcessHandleInformation
	closeBoundStatusInfoLengthMismatch = 0xC0000004 // NTSTATUS STATUS_INFO_LENGTH_MISMATCH
)

// closeBoundHandleEntry is PROCESS_HANDLE_TABLE_ENTRY_INFO.
type closeBoundHandleEntry struct {
	HandleValue      uintptr
	HandleCount      uintptr
	PointerCount     uintptr
	GrantedAccess    uint32
	ObjectTypeIndex  uint32
	HandleAttributes uint32
	Reserved         uint32
}

func closeBoundProcessHandles() ([]closeBoundHandleEntry, error) {
	process, err := syscall.GetCurrentProcess()
	if err != nil {
		return nil, err
	}
	words := 4096
	for {
		buffer := make([]uintptr, words)
		var needed uint32
		status, _, _ := closeBoundNtQueryInformationProcess.Call(uintptr(process), closeBoundProcessHandleInformation,
			uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer))*unsafe.Sizeof(buffer[0]), uintptr(unsafe.Pointer(&needed)))
		if uint32(status) == closeBoundStatusInfoLengthMismatch {
			words = int(needed)/int(unsafe.Sizeof(buffer[0])) + 1024
			continue
		}
		if status != 0 {
			return nil, fmt.Errorf("NtQueryInformationProcess: NTSTATUS %#x", uint32(status))
		}
		// PROCESS_HANDLE_SNAPSHOT_INFORMATION: NumberOfHandles, Reserved, entries.
		entries := unsafe.Slice((*closeBoundHandleEntry)(unsafe.Pointer(&buffer[2])), int(buffer[0]))
		return append([]closeBoundHandleEntry(nil), entries...), nil
	}
}

// closeBoundOpenFiles counts this process's open file-object handles, the
// kind a pipe end is.
func closeBoundOpenFiles() (int, error) {
	probe, err := os.Open(os.Args[0])
	if err != nil {
		return 0, err
	}
	defer func() { _ = probe.Close() }()
	entries, err := closeBoundProcessHandles()
	if err != nil {
		return 0, err
	}
	fileType, found := uint32(0), false
	for _, entry := range entries {
		if entry.HandleValue == probe.Fd() {
			fileType, found = entry.ObjectTypeIndex, true
		}
	}
	if !found {
		return 0, fmt.Errorf("file object type not found in the handle table")
	}
	count := -1 // the probe itself
	for _, entry := range entries {
		if entry.ObjectTypeIndex == fileType {
			count++
		}
	}
	return count, nil
}

// 0029 R24, native windows: the stalled child is ended by Kill (windows has
// no SIGTERM step), and the parent's open file-object handles return to
// their count before the connect.
func TestClientCloseBoundedOnCommandPipeWindows(t *testing.T) {
	before, err := closeBoundOpenFiles()
	if err != nil {
		t.Fatalf("FAIL handle count before connect: %v", err)
	}
	cmd, ok := stalledCommandClose(t, "command-pipe-windows", 1<<20)
	if !ok {
		return
	}
	if cmd.ProcessState.Success() {
		t.Errorf("FAIL command-pipe-windows: child exited successfully, want it killed: %s", cmd.ProcessState)
	}
	after, err := closeBoundOpenFiles()
	if err != nil {
		t.Fatalf("FAIL handle count after close: %v", err)
	}
	if after != before {
		t.Errorf("FAIL command-pipe-windows: %d open file handles after the close, %d before the connect", after, before)
	}
}
