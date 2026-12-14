package machine

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// errNoPackage is APPMODEL_ERROR_NO_PACKAGE: the process has no package identity.
const errNoPackage = windows.Errno(15700)

func getPackagePath() (string, error) {
	proc := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetCurrentPackagePath")
	if err := proc.Find(); err != nil {
		return "", err
	}
	var length uint32
	code, _, lastErr := proc.Call(uintptr(unsafe.Pointer(&length)), 0)
	switch windows.Errno(code) {
	case windows.ERROR_INSUFFICIENT_BUFFER:
	case errNoPackage:
		return "", nil
	default:
		return "", fmt.Errorf("read the package path: %w (%w)", windows.Errno(code), lastErr)
	}
	path := make([]uint16, length)
	code, _, lastErr = proc.Call(uintptr(unsafe.Pointer(&length)), uintptr(unsafe.Pointer(&path[0])))
	if code != 0 {
		return "", fmt.Errorf("read the package path: %w (%w)", windows.Errno(code), lastErr)
	}
	return windows.UTF16ToString(path), nil
}
