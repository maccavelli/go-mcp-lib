//go:build windows

package transporthandle

import (
	"syscall"
	"unsafe"
)

var processHandleCount = syscall.NewLazyDLL("kernel32.dll").NewProc("GetProcessHandleCount")

// openDescriptors counts this process's open kernel handles.
func openDescriptors() (int, error) {
	process, err := syscall.GetCurrentProcess()
	if err != nil {
		return 0, err
	}
	var count uint32
	if ok, _, err := processHandleCount.Call(uintptr(process), uintptr(unsafe.Pointer(&count))); ok == 0 {
		return 0, err
	}
	return int(count), nil
}
