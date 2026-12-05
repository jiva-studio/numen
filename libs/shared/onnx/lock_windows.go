//go:build windows

package onnx

import (
	"errors"
	"os"
	"syscall"
	"unsafe"
)

func lockFile(path string) (func() error, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	handle := syscall.Handle(file.Fd())
	var region syscall.Overlapped
	const exclusive = 0x2
	if result, _, callErr := kernel32.NewProc("LockFileEx").Call(uintptr(handle), exclusive, 0, 1, 0, uintptr(unsafe.Pointer(&region))); result == 0 {
		return nil, errors.Join(callErr, file.Close())
	}
	return func() error {
		var unlocked error
		if result, _, callErr := kernel32.NewProc("UnlockFileEx").Call(uintptr(handle), 0, 1, 0, uintptr(unsafe.Pointer(&region))); result == 0 {
			unlocked = callErr
		}
		return errors.Join(unlocked, file.Close())
	}, nil
}
