package atomicfile

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
)

// publishCalls are the calls that give a finished temporary file its final name and fail when the name is taken.
type publishCalls struct {
	rename func(from, to string) error
	link   func(from, to string) error
}

// Create writes content to a new file, whole or not at all, and returns an error that is fs.ErrExist when
// the name is taken. The mode is subject to the umask. The content is flushed under a temporary name beside
// the target before the file gets its own name.
//
// The name is given by a rename that does not replace, or by a hard link where the filesystem has no such
// rename. Where it has neither, the target is created exclusively and filled under its own name, and a
// crash at that moment can leave it cut short.
func Create(ctx context.Context, root *os.Root, target string, from io.Reader, mode fs.FileMode) error {
	calls := publishCalls{
		rename: func(from, to string) error {
			return retryRename(getContextWait(ctx), func() error { return renameWithoutReplacing(root, from, to) }, isFileInUse, getWaits())
		},
		link: root.Link,
	}
	return create(root, target, from, mode, calls, (*os.File).Sync)
}

func create(root *os.Root, target string, from io.Reader, mode fs.FileMode, calls publishCalls, sync func(*os.File) error) (err error) {
	if _, err := root.Lstat(target); err == nil {
		return &fs.PathError{Op: "create", Path: target, Err: fs.ErrExist}
	}
	dir := filepath.Dir(target)
	tmp, name, err := createTempFile(root, dir, getTempPattern(filepath.Base(target)), mode, getRandomSuffix)
	if err != nil {
		return err
	}
	defer func() {
		if removeErr := root.Remove(name); !errors.Is(removeErr, fs.ErrNotExist) {
			err = errors.Join(err, removeErr)
		}
	}()
	if err := fillFile(tmp, from, sync); err != nil {
		return err
	}
	if err := publish(root, name, target, mode, calls, sync); err != nil {
		return err
	}
	return syncDirectory(root, dir, runtime.GOOS, sync)
}

func fillFile(file *os.File, from io.Reader, sync func(*os.File) error) error {
	if _, err := io.Copy(file, from); err != nil {
		return errors.Join(err, file.Close())
	}
	if err := sync(file); err != nil {
		return errors.Join(err, file.Close())
	}
	return file.Close()
}

func publish(root *os.Root, from, to string, mode fs.FileMode, calls publishCalls, sync func(*os.File) error) error {
	if err := calls.rename(from, to); !isUnsupported(err) {
		return err
	}
	if err := calls.link(from, to); !isUnsupported(err) {
		return err
	}
	return copyToNewFile(root, from, to, mode, sync)
}

func isUnsupported(err error) bool {
	// Where the filesystem does not have the call, Linux returns EINVAL for a rename flag and EPERM for a hard
	// link. Android denies every hard link of an app with EACCES.
	return errors.Is(err, errors.ErrUnsupported) || errors.Is(err, syscall.EINVAL) || errors.Is(err, fs.ErrPermission)
}

func copyToNewFile(root *os.Root, from, to string, mode fs.FileMode, sync func(*os.File) error) (err error) {
	source, err := root.Open(from)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, source.Close()) }()
	file, err := root.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if err := fillFile(file, source, sync); err != nil {
		return errors.Join(err, root.Remove(to))
	}
	return nil
}

func renameWithoutReplacing(root *os.Root, from, to string) (err error) {
	folder, err := root.Open(filepath.Dir(to))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, folder.Close()) }()
	if err := renameInFolder(folder, filepath.Base(from), filepath.Base(to)); err != nil {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
	}
	return nil
}
