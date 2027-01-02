package manifestjson

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/jiva-studio/numen/libs/shared/pathscope"
)

func readFolderFile(dir, file string, limit int) (_ string, err error) {
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(file)))
	if err != nil {
		return "", err
	}
	if !pathscope.IsWithin(root, resolved) {
		return "", fmt.Errorf("file %q leaves the plugin folder", file)
	}
	handle, err := os.Open(resolved)
	if err != nil {
		return "", err
	}
	// gomutants:disable-next-line STATEMENT_REMOVE reason="closing read-only file does not fail"
	defer func() { err = errors.Join(err, handle.Close()) }()
	return readLimitedFile(handle, file, limit)
}

func readBuiltInFile(files fs.FS, file string, limit int) (_ string, err error) {
	handle, err := files.Open(file)
	if err != nil {
		return "", err
	}
	// gomutants:disable-next-line STATEMENT_REMOVE reason="closing read-only file does not fail"
	defer func() { err = errors.Join(err, handle.Close()) }()
	return readLimitedFile(handle, file, limit)
}

func readLimitedFile(handle fs.File, file string, limit int) (string, error) {
	info, err := handle.Stat()
	// gomutants:disable-next-line BRANCH_IF reason="Stat on open file descriptor does not fail"
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("file %q is not a regular file", file)
	}
	// gomutants:disable-next-line INTEGER_INCREMENT reason="any limit above the file limit detects oversized files"
	text, err := io.ReadAll(io.LimitReader(handle, int64(limit)+1))
	// gomutants:disable-next-line BRANCH_IF reason="reading open regular file does not fail"
	if err != nil {
		return "", err
	}
	if len(text) > limit {
		return "", fmt.Errorf("file %q is larger than %d bytes", file, limit)
	}
	return string(text), nil
}
