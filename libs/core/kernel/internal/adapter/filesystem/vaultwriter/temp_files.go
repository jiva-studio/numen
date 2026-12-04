package vaultwriter

import (
	"context"
	"errors"
	"io/fs"
	"os"
	pathpkg "path"
	"path/filepath"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/shared/atomicfile"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// RemoveTempFiles deletes the temporary copies that saves which did not finish left in the folders of
// the vault the writer writes to. A file is taken for such a copy by its name, a dot, the name of its
// target, a dot and a number, and by its target: a note, or a file that is beside it. A hidden file of
// that shape without such a target is kept. A copy a write of this process is filling stays: the writes that fill
// one hold the copies lock shared. A folder that cannot be read is passed over.
func (w VaultWriters) RemoveTempFiles(ctx context.Context, v domain.Vault) (err error) {
	opened, err := w.Open(v)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(opened.root)
	if err != nil {
		return err
	}
	defer closeAndJoin(&err, root)
	var failed error
	walkErr := fs.WalkDir(root.FS(), ".", func(path string, entry fs.DirEntry, err error) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		switch {
		case err != nil:
			return skipUnreadable(entry)
		case entry.IsDir() && path != "." && (opened.opts.IsService(pathpkg.Base(path)) || opened.ignored.IsMatch(path+"/")):
			return fs.SkipDir
		case entry.Type().IsRegular() && isLeftover(root, opened.opts, path):
			failed = errors.Join(failed, removeLeftover(opened.lock, root, filepath.FromSlash(path)))
		}
		return nil
	})
	return errors.Join(walkErr, failed)
}

func isLeftover(root *os.Root, opts vaultconfig.Options, path string) bool {
	target, ok := atomicfile.GetTempTarget(pathpkg.Base(path))
	if !ok {
		return false
	}
	if opts.IsNote(target) {
		return true
	}
	info, err := root.Lstat(filepath.FromSlash(pathpkg.Join(pathpkg.Dir(path), target)))
	return err == nil && info.Mode().IsRegular()
}

func removeLeftover(lock *vaultLock, root *os.Root, name string) error {
	lock.copies.Lock()
	defer lock.copies.Unlock()
	return atomicfile.RemoveLeftover(root, name)
}

func skipUnreadable(entry fs.DirEntry) error {
	if entry != nil && entry.IsDir() {
		return fs.SkipDir
	}
	return nil
}
