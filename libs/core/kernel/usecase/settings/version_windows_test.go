package settings_test

import (
	"errors"
	"io"
	"os"
	"syscall"
)

func readFileSharingDelete(path string) ([]byte, error) {
	// Windows renames over an open file only when every handle on it shares delete, and os.ReadFile does not.
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := syscall.CreateFile(
		name,
		syscall.GENERIC_READ,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE,
		nil,
		syscall.OPEN_EXISTING,
		syscall.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	file := os.NewFile(uintptr(handle), path)
	raw, err := io.ReadAll(file)
	return raw, errors.Join(err, file.Close())
}
