//go:build !unix && !windows

package atomicfile

import (
	"errors"
	"os"
)

func removeFolderIn(*os.File, string) error { return errors.ErrUnsupported }
