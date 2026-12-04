package vaultwriter

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
)

func isHardLinked(root *os.Root, name string) (_ bool, err error) {
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return false, err
	}
	file, err := root.Open(name)
	if err != nil {
		return false, err
	}
	defer closeAndJoin(&err, file)
	var data syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &data); err != nil {
		return false, err
	}
	return data.NumberOfLinks > 1, nil
}
