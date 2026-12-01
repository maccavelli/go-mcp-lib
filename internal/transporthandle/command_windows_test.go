//go:build windows

package transporthandle

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

var ntQueryInformationProcess = syscall.NewLazyDLL("ntdll.dll").NewProc("NtQueryInformationProcess")

const (
	processHandleInformation = 51         // PROCESSINFOCLASS ProcessHandleInformation
	statusInfoLengthMismatch = 0xC0000004 // NTSTATUS STATUS_INFO_LENGTH_MISMATCH
)

// processHandleEntry is PROCESS_HANDLE_TABLE_ENTRY_INFO.
type processHandleEntry struct {
	HandleValue      uintptr
	HandleCount      uintptr
	PointerCount     uintptr
	GrantedAccess    uint32
	ObjectTypeIndex  uint32
	HandleAttributes uint32
	Reserved         uint32
}

// processHandles snapshots this process's handle table.
func processHandles() ([]processHandleEntry, error) {
	process, err := syscall.GetCurrentProcess()
	if err != nil {
		return nil, err
	}
	words := 4096
	for {
		buffer := make([]uintptr, words)
		var needed uint32
		status, _, _ := ntQueryInformationProcess.Call(uintptr(process), processHandleInformation,
			uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer))*unsafe.Sizeof(buffer[0]), uintptr(unsafe.Pointer(&needed)))
		if uint32(status) == statusInfoLengthMismatch {
			words = int(needed)/int(unsafe.Sizeof(buffer[0])) + 1024
			continue
		}
		if status != 0 {
			return nil, fmt.Errorf("NtQueryInformationProcess: NTSTATUS %#x", uint32(status))
		}
		// PROCESS_HANDLE_SNAPSHOT_INFORMATION: NumberOfHandles, Reserved, entries.
		entries := unsafe.Slice((*processHandleEntry)(unsafe.Pointer(&buffer[2])), int(buffer[0]))
		return append([]processHandleEntry(nil), entries...), nil
	}
}

// openDescriptors counts this process's open file-object handles, the kind a
// pipe end is. The whole-process handle count is not a leak measure on
// windows: every OS thread the Go runtime starts adds its own thread, event
// and timer handles, so start failures that leak nothing still raise it.
func openDescriptors() (int, error) {
	probe, err := os.Open(os.Args[0])
	if err != nil {
		return 0, err
	}
	defer func() { _ = probe.Close() }()
	entries, err := processHandles()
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
