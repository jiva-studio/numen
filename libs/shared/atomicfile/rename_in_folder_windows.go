package atomicfile

import (
	"errors"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// renameInformation is FILE_RENAME_INFORMATION of the Windows driver kit.
type renameInformation struct {
	replaceIfExists bool
	rootDirectory   windows.Handle
	fileNameLength  uint32
	fileName        [windows.MAX_PATH]uint16
}

func renameInFolder(folder *os.File, from, to string) (err error) {
	target, err := windows.NewNTUnicodeString(to)
	if err != nil {
		return err
	}
	info := renameInformation{rootDirectory: windows.Handle(folder.Fd()), fileNameLength: uint32(target.Length)}
	if len(target.Slice()) > len(info.fileName) {
		return windows.ERROR_FILENAME_EXCED_RANGE
	}
	copy(info.fileName[:], target.Slice())

	file, err := openForChange(folder, from, 0)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, windows.CloseHandle(file)) }()
	return getWindowsError(windows.NtSetInformationFile(
		file, &windows.IO_STATUS_BLOCK{}, (*byte)(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)), windows.FileRenameInformation,
	))
}

func openForChange(folder *os.File, name string, options uint32) (windows.Handle, error) {
	objectName, err := windows.NewNTUnicodeString(name)
	if err != nil {
		return 0, err
	}
	attributes := windows.OBJECT_ATTRIBUTES{RootDirectory: windows.Handle(folder.Fd()), ObjectName: objectName}
	attributes.Length = uint32(unsafe.Sizeof(attributes))
	var file windows.Handle
	err = windows.NtCreateFile(
		&file, windows.SYNCHRONIZE|windows.DELETE, &attributes, &windows.IO_STATUS_BLOCK{}, nil, 0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, windows.FILE_OPEN,
		windows.FILE_OPEN_REPARSE_POINT|windows.FILE_SYNCHRONOUS_IO_NONALERT|options, 0, 0,
	)
	return file, getWindowsError(err)
}

func getWindowsError(err error) error {
	if status, ok := errors.AsType[windows.NTStatus](err); ok {
		return status.Errno()
	}
	return err
}
