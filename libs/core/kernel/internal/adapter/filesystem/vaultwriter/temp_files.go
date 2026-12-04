package vaultwriter

import (
	"context"
	"errors"
	"io/fs"
	"os"
	pathpkg "path"
	"path/filepath"

	"github.com/jiva-studio/numen/libs/shared/atomicfile"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// RemoveTempFiles deletes the temporary copies that saves which did not finish left in the folders of
// the vault the writer writes to. A folder that cannot be read is passed over.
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
		case err != nil && entry != nil && entry.IsDir():
			return fs.SkipDir
		case err != nil:
			return nil
		case entry.IsDir() && path != "." && !opened.isWritableFolder(path):
			return fs.SkipDir
		case entry.Type().IsRegular():
			failed = errors.Join(failed, atomicfile.RemoveLeftover(root, filepath.FromSlash(path)))
		}
		return nil
	})
	return errors.Join(walkErr, failed)
}

func (w *VaultWriter) isWritableFolder(path string) bool {
	return !w.opts.IsService(pathpkg.Base(path)) && !w.ignored.IsMatch(path+"/")
}
