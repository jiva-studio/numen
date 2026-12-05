//go:build windows

package trash

import (
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The shell operation flags: a delete that the recycle bin can undo, with no
// window, no confirmation and no error dialog.
const (
	deletion       = 0x0003
	allowUndo      = 0x0040
	noConfirmation = 0x0010
	silent         = 0x0004
	noErrorUI      = 0x0400
)

type shFileOpStruct struct {
	window        windows.Handle
	operation     uint32
	source        *uint16
	destination   *uint16
	flags         uint16
	aborted       int32
	nameMappings  uintptr
	progressTitle *uint16
}

func moveToTrash(path string, _ time.Time) error {
	// The shell reads a list of paths, and the list ends with a NUL of its own
	// after the one that ends the last path in it.
	from, err := windows.UTF16FromString(path)
	if err != nil {
		return err
	}
	from = append(from, 0)

	op := shFileOpStruct{
		operation: deletion,
		source:    &from[0],
		flags:     allowUndo | noConfirmation | noErrorUI | silent,
	}
	shFileOperationW := windows.NewLazySystemDLL("shell32.dll").NewProc("SHFileOperationW")
	if rc, _, callErr := shFileOperationW.Call(uintptr(unsafe.Pointer(&op))); rc != 0 {
		return fmt.Errorf("%s: the shell would not delete it (0x%x): %w", path, rc, callErr)
	}
	if op.aborted != 0 {
		return fmt.Errorf("%s: the deletion stopped part way", path)
	}
	return nil
}
