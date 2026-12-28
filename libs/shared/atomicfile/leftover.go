package atomicfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// GetTempTarget returns the name of the file a temporary copy named name is written for, when name has
// the shape Replace, WriteFile and Create give a copy: a dot, the name of the file, a dot and a random number. The
// shape alone does not tell a copy from a file of the same shape; the caller decides by the target.
func GetTempTarget(name string) (string, bool) {
	dot := strings.LastIndex(name, ".")
	if dot < 2 || name[0] != '.' {
		return "", false
	}
	if _, err := strconv.ParseUint(name[dot+1:], 10, 32); err != nil {
		return "", false
	}
	return name[1:dot], true
}

// RemoveLeftover deletes the regular file at name, relative to root, which the caller has found to be a
// temporary copy that a write which did not finish, as one a crash stopped, left beside its target. A
// name without the shape of a copy is kept. The caller keeps the writes under root that may be filling
// such a copy from running meanwhile.
func RemoveLeftover(root *os.Root, name string) error {
	if _, ok := GetTempTarget(filepath.Base(name)); !ok {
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
