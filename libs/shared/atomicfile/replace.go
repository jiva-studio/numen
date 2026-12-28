package atomicfile

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

// nameMax is how many bytes one component of a path may be. It is 255 on every
// filesystem the library is used on.
const (
	nameMax          = 255
	tempFileAttempts = 10_000
)

// Stat is the size, the modification time and the content hash of the file that Replace wrote.
// Hash is the SHA-256 of the bytes copied from the reader, in lowercase hex, taken while they are
// written. It is the same value as HashContent of libs/shared/note/domain for the same bytes, so the two
// can be compared.
type Stat struct {
	Size    int64
	ModTime time.Time
	Hash    string
}

// WriteFile writes the content of from to the file at path, whole or not at all: a reader of the
// path sees the old file or the new one, and a failed read of from or a failed write leaves the old
// file and no temporary file. The folder of the path must exist.
//
// The new file has the mode, whatever the old one had. A from that returns an error before its
// end, as one does that checks what it read, stops the write. The rename waits out a handle another
// process holds on the target as Rename does, without a context to end the wait early.
func WriteFile(path string, from io.Reader, mode fs.FileMode) error {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	rename := func(from, to string) error {
		return retryRename(sleep, func() error { return root.Rename(from, to) }, isFileInUse, getWaits())
	}
	_, err = replace(root, filepath.Base(path), from, mode, rename, (*os.File).Sync)
	return errors.Join(err, root.Close())
}

// Replace writes content beside the target and renames it over the top.
// The temporary file is named with a leading dot. The contents are flushed
// before the rename, so a power loss leaves the old file or the new one. The
// stat comes from the temporary file's descriptor; the rename carries the file
// across whole, so size and modification time are the target's.
// The temporary name is the target name cut on a rune boundary to fit the limit of a path component,
// so a target whose name fills the limit can still be written.
func Replace(ctx context.Context, root *os.Root, target string, from io.Reader, mode fs.FileMode) (Stat, error) {
	return replace(
		root,
		target,
		from,
		mode,
		func(from, to string) error { return Rename(ctx, root, from, to) },
		(*os.File).Sync,
	)
}

func replace(
	root *os.Root,
	target string,
	from io.Reader,
	mode fs.FileMode,
	rename func(from, to string) error,
	sync func(*os.File) error,
) (stat Stat, err error) {
	dir := filepath.Dir(target)
	tmp, pos, err := createTempFile(root, dir, getTempPattern(filepath.Base(target)), 0o600, getRandomSuffix)
	if err != nil {
		return Stat{}, err
	}
	defer func() {
		if removeErr := root.Remove(pos); !errors.Is(removeErr, fs.ErrNotExist) {
			err = errors.Join(err, removeErr)
		}
	}()

	hash := sha256.New()
	if _, err := io.Copy(io.MultiWriter(tmp, hash), from); err != nil {
		return Stat{}, errors.Join(err, tmp.Close())
	}
	if err := sync(tmp); err != nil {
		return Stat{}, errors.Join(err, tmp.Close())
	}
	info, statErr := tmp.Stat()
	// Changing the mode does not change the modification time. It is applied to the
	// open file, which is this one.
	if err := errors.Join(statErr, tmp.Chmod(mode), tmp.Close()); err != nil {
		return Stat{}, err
	}
	if err := rename(pos, target); err != nil {
		return Stat{}, err
	}
	stat = Stat{Size: info.Size(), ModTime: info.ModTime(), Hash: hex.EncodeToString(hash.Sum(nil))}
	return stat, syncDirectory(root, dir, runtime.GOOS, sync)
}

func getTempPattern(name string) string {
	const room = len(".") + len(".") + 10
	for len(name)+room > nameMax {
		_, size := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-size]
	}
	return "." + name + ".*"
}

func createTempFile(root *os.Root, dir, pattern string, mode fs.FileMode, getSuffix func() string) (*os.File, string, error) {
	prefix, suffix, _ := strings.Cut(pattern, "*")
	for range tempFileAttempts {
		name := filepath.Join(dir, prefix+getSuffix()+suffix)
		file, err := root.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, mode)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return nil, "", err
		}
		return file, name, nil
	}
	return nil, "", fmt.Errorf("%s: no free name beside it", dir)
}

func getRandomSuffix() string {
	return fmt.Sprint(rand.Uint32())
}

// SyncDirectory flushes the folder the rename was recorded in.
// Flushing the file keeps its contents whole; flushing the folder keeps the rename.
// A folder that cannot be opened or flushed on this platform or filesystem is
// not an error: the file is written either way.
func SyncDirectory(root *os.Root, dir string) error {
	return syncDirectory(root, dir, runtime.GOOS, (*os.File).Sync)
}

func syncDirectory(root *os.Root, dir, goos string, sync func(*os.File) error) error {
	if goos == "windows" {
		return nil
	}
	folder, err := root.Open(dir)
	if err != nil {
		if errors.Is(err, os.ErrClosed) {
			return err
		}
		return nil
	}
	return errors.Join(ignoreSyncError(sync(folder)), folder.Close())
}

func ignoreSyncError(err error) error {
	if errors.Is(err, syscall.EINVAL) || errors.Is(err, errors.ErrUnsupported) {
		return nil
	}
	return err
}

// ReplaceUnder is Replace with the rename handed to commit, which runs it, or does not, as one step with a check of
// the target: the content is written to the temporary file first, and commit decides whether the rename happens. An
// error of commit, or of the rename it runs, leaves the target as it was and removes the temporary file.
func ReplaceUnder(ctx context.Context, root *os.Root, target string, from io.Reader, mode fs.FileMode, commit func(rename func() error) error) (Stat, error) {
	return replace(
		root,
		target,
		from,
		mode,
		func(from, to string) error {
			return commit(func() error { return Rename(ctx, root, from, to) })
		},
		(*os.File).Sync,
	)
}
