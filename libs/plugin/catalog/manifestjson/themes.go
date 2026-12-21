package manifestjson

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/pathscope"
)

// ReadThemeFile returns the stylesheet of a theme declared by the plugin in dir. The file is
// resolved through symbolic links and must be a regular file inside the folder, of at most
// manifest.MaxThemeSize bytes.
func ReadThemeFile(dir, file string) (_ string, err error) {
	if err := manifest.CheckThemeFile(file); err != nil {
		return "", err
	}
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
	return readThemeText(handle, file)
}

// ReadBuiltInThemeFile returns the stylesheet of a theme declared by a plugin linked into the binary, from files, the
// files of the plugin rooted at its folder. The file must be a regular file of at most manifest.MaxThemeSize bytes.
func ReadBuiltInThemeFile(files fs.FS, file string) (_ string, err error) {
	if err := manifest.CheckThemeFile(file); err != nil {
		return "", err
	}
	handle, err := files.Open(file)
	if err != nil {
		return "", err
	}
	// gomutants:disable-next-line STATEMENT_REMOVE reason="closing read-only file does not fail"
	defer func() { err = errors.Join(err, handle.Close()) }()
	return readThemeText(handle, file)
}

func readThemeText(handle fs.File, file string) (string, error) {
	info, err := handle.Stat()
	// gomutants:disable-next-line BRANCH_IF reason="Stat on open file descriptor does not fail"
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("file %q is not a regular file", file)
	}
	// gomutants:disable-next-line INTEGER_INCREMENT reason="any limit above MaxThemeSize detects oversized files"
	text, err := io.ReadAll(io.LimitReader(handle, manifest.MaxThemeSize+1))
	// gomutants:disable-next-line BRANCH_IF reason="reading open regular file does not fail"
	if err != nil {
		return "", err
	}
	if len(text) > manifest.MaxThemeSize {
		return "", fmt.Errorf("file %q is larger than %d bytes", file, manifest.MaxThemeSize)
	}
	return string(text), nil
}
