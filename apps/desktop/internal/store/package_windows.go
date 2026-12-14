package store

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var getCurrentPackagePath = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetCurrentPackagePath")

func getPackagePath() string {
	if getCurrentPackagePath.Find() != nil {
		return ""
	}
	var length uint32
	code, _, _ := getCurrentPackagePath.Call(uintptr(unsafe.Pointer(&length)), 0)
	if windows.Errno(code) != windows.ERROR_INSUFFICIENT_BUFFER || length == 0 {
		return ""
	}
	path := make([]uint16, length)
	code, _, _ = getCurrentPackagePath.Call(uintptr(unsafe.Pointer(&length)), uintptr(unsafe.Pointer(&path[0])))
	if code != 0 {
		return ""
	}
	return windows.UTF16ToString(path)
}
