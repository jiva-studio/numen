package atomicfile

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func renameInFolder(folder *os.File, from, to string) error {
	if !isRenameat2Allowed() {
		return errors.ErrUnsupported
	}
	dir := int(folder.Fd())
	return unix.Renameat2(dir, from, dir, to, unix.RENAME_NOREPLACE)
}
