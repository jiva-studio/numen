//go:build windows

package transcriptfile

import (
	"errors"
	"os"
	"syscall"
	"unsafe"
)

func lockVault(path string) (func() error, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, fileMode)
	if err != nil {
		return nil, err
	}
	const exclusive = 0x2
	var region syscall.Overlapped
	lock := syscall.NewLazyDLL("kernel32.dll").NewProc("LockFileEx")
	if result, _, callErr := lock.Call(file.Fd(), exclusive, 0, 1, 0, uintptr(unsafe.Pointer(&region))); result == 0 {
		return nil, errors.Join(callErr, file.Close())
	}
	return file.Close, nil
}
