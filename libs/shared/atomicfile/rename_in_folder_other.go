//go:build !linux && !darwin && !windows

package atomicfile

import (
	"errors"
	"os"
)

func renameInFolder(*os.File, string, string) error { return errors.ErrUnsupported }
