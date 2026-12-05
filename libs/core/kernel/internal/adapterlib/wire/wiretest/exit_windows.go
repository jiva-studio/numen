package wiretest

import (
	"errors"
	"syscall"

	"golang.org/x/sys/windows"
)

// On Windows os.Process answers EINVAL once Wait has released its handle, and TerminateProcess answers
// ERROR_ACCESS_DENIED for a process that has exited but was not waited for.

func isReleased(err error) bool {
	return errors.Is(err, syscall.EINVAL)
}

func isTerminated(err error) bool {
	return errors.Is(err, windows.ERROR_ACCESS_DENIED)
}
