package atomicfile

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

func removeFolderIn(parent *os.File, name string) (err error) {
	folder, err := openForChange(parent, name, windows.FILE_DIRECTORY_FILE)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, windows.CloseHandle(folder)) }()
	deleteFile := byte(1)
	return windows.SetFileInformationByHandle(folder, windows.FileDispositionInfo, &deleteFile, 1)
}
