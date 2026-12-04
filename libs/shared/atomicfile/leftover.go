package atomicfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// IsTempName reports whether name has the shape of the temporary copy Replace and WriteFile write a
// file to before the rename: a dot, the name of the file, a dot and a random number.
func IsTempName(name string) bool {
	dot := strings.LastIndex(name, ".")
	if dot < 2 || name[0] != '.' {
		return false
	}
	_, err := strconv.ParseUint(name[dot+1:], 10, 32)
	return err == nil
}

// RemoveLeftover deletes the regular file at name, relative to root, when its name is that of a
// temporary copy: one a write that did not finish, as one a crash stopped, left beside its target. The
// caller keeps the writes under root that may be filling such a copy from running meanwhile.
func RemoveLeftover(root *os.Root, name string) error {
	if !IsTempName(filepath.Base(name)) {
		return nil
	}
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return nil
	}
	if err := root.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
