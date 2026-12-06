package process

import (
	"errors"

	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"golang.org/x/sys/windows"
)

// SetNice maps a lower scheduling priority to the Windows background priority class.
func SetNice(pid, nice int) (err error) {
	handle, err := windows.OpenProcess(windows.PROCESS_SET_INFORMATION, false, checkedint.ClampUint32(pid))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, windows.CloseHandle(handle)) }()
	class := uint32(windows.NORMAL_PRIORITY_CLASS)
	if nice > 0 {
		class = windows.BELOW_NORMAL_PRIORITY_CLASS
	}
	return windows.SetPriorityClass(handle, class)
}
