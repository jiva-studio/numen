//go:build !windows

package wiretest

import (
	"errors"
	"os"
)

// IsReaped reports whether a signal or a wait failed because the process was already waited for.
func IsReaped(err error) bool {
	return errors.Is(err, os.ErrProcessDone)
}

func hasExited(err error) bool {
	return IsReaped(err)
}
