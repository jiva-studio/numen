//go:build unix

package atomicfile

import (
	"os"

	"golang.org/x/sys/unix"
)

func removeFolderIn(parent *os.File, name string) error {
	return unix.Unlinkat(int(parent.Fd()), name, unix.AT_REMOVEDIR)
}
