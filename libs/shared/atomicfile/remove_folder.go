package atomicfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// RemoveEmptyFolder removes a directory beneath root. The removal itself checks that the entry
// is a directory and is empty.
func RemoveEmptyFolder(root *os.Root, name string) (err error) {
	clean := filepath.Clean(name)
	if !filepath.IsLocal(name) || clean == "." {
		return &os.PathError{Op: "rmdir", Path: name, Err: fs.ErrInvalid}
	}
	parent, err := openFolder(root, filepath.Dir(clean))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, parent.Close()) }()
	if err := removeFolderIn(parent, filepath.Base(clean)); err != nil {
		return &os.PathError{Op: "rmdir", Path: name, Err: err}
	}
	return nil
}
