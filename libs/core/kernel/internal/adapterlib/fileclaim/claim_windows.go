package fileclaim

import (
	"errors"
	"fmt"
	"os"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"golang.org/x/sys/windows"
)

// Acquire claims the path across processes until the returned function releases it.
func Acquire(path string) (func() error, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	handle, err := windows.CreateFile(
		name,
		windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_ALWAYS,
		windows.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	file := os.NewFile(uintptr(handle), path)
	var region windows.Overlapped
	flags := uint32(windows.LOCKFILE_EXCLUSIVE_LOCK | windows.LOCKFILE_FAIL_IMMEDIATELY)
	if err := windows.LockFileEx(handle, flags, 0, 1, 0, &region); err != nil {
		closeErr := file.Close()
		if errors.Is(err, windows.ERROR_LOCK_VIOLATION) || errors.Is(err, windows.ERROR_IO_PENDING) {
			return nil, errors.Join(fmt.Errorf("%s: %w", path, vault.ErrClaimed), closeErr)
		}
		return nil, errors.Join(err, closeErr)
	}
	return func() error {
		if err := windows.UnlockFileEx(handle, 0, 1, 0, &region); err != nil {
			return errors.Join(err, file.Close())
		}
		return file.Close()
	}, nil
}
