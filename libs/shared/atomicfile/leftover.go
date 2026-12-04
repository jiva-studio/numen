package atomicfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// copies is the temporary copies the writes of this process are filling.
var copies struct {
	mu   sync.Mutex
	open []fs.FileInfo
}

func createCopy(root *os.Root, dir, pattern string) (*os.File, string, func(), error) {
	copies.mu.Lock()
	defer copies.mu.Unlock()
	file, name, err := createTempFile(root, dir, pattern, getRandomSuffix)
	if err != nil {
		return nil, "", nil, err
	}
	info, err := file.Stat()
	if err != nil {
		return nil, "", nil, errors.Join(err, file.Close(), root.Remove(name))
	}
	copies.open = append(copies.open, info)
	return file, name, func() { forgetCopy(info) }, nil
}

func forgetCopy(info fs.FileInfo) {
	copies.mu.Lock()
	defer copies.mu.Unlock()
	copies.open = slices.DeleteFunc(copies.open, func(one fs.FileInfo) bool { return one == info })
}

// RemoveLeftover deletes the file at name, relative to root, when it is a temporary copy that a write
// which did not finish, as one a crash stopped, left beside its target. A copy a write of this process
// is still filling stays, and so does any other file.
func RemoveLeftover(root *os.Root, name string) error {
	if !isTempName(filepath.Base(name)) {
		return nil
	}
	copies.mu.Lock()
	defer copies.mu.Unlock()
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	isFilling := slices.ContainsFunc(copies.open, func(one fs.FileInfo) bool { return os.SameFile(one, info) })
	if !info.Mode().IsRegular() || isFilling {
		return nil
	}
	if err := root.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// isTempName reports whether name has the shape getTempPattern gives a copy: a dot, the name of the
// target, a dot and a random number.
func isTempName(name string) bool {
	dot := strings.LastIndex(name, ".")
	if dot < 2 || name[0] != '.' {
		return false
	}
	_, err := strconv.ParseUint(name[dot+1:], 10, 32)
	return err == nil
}
