package wiretest

import (
	"errors"
	"os"
	"syscall"
)

// IsReaped reports whether a signal or a wait failed because the process was already waited for: os.Process
// releases its handle on Wait and answers EINVAL after it.
func IsReaped(err error) bool {
	return errors.Is(err, os.ErrProcessDone) || errors.Is(err, syscall.EINVAL)
}

// TerminateProcess answers ERROR_ACCESS_DENIED for a process that has exited and was not waited for yet.
func hasExited(err error) bool {
	return IsReaped(err) || errors.Is(err, syscall.ERROR_ACCESS_DENIED)
}
