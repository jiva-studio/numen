//go:build !unix && !windows

package atomicfile

import (
	"errors"
	"os"
)

func openFolder(*os.Root, string) (*os.File, error) { return nil, errors.ErrUnsupported }

func removeFolderIn(*os.File, string) error { return errors.ErrUnsupported }
