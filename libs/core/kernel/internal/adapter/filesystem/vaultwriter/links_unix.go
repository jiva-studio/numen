//go:build unix

package vaultwriter

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
)

func isHardLinked(root *os.Root, name string) (bool, error) {
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && info.Mode().IsRegular() && stat.Nlink > 1, nil
}
