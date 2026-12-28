package atomicfile

import (
	"os"

	"golang.org/x/sys/unix"
)

func renameInFolder(folder *os.File, from, to string) error {
	dir := int(folder.Fd())
	return unix.RenameatxNp(dir, from, dir, to, unix.RENAME_EXCL)
}
