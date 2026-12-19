package note

import (
	"context"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// RemoveFile moves a file or a folder of the vault to the trash.
type RemoveFile struct {
	remove *Remove
}

// NewRemoveFile returns the use case over the removal of a file or a folder.
func NewRemoveFile(remove *Remove) RemoveFile {
	return RemoveFile{remove: remove}
}

// Execute puts the file or folder at path in the trash and reports whether the index did not follow.
func (u RemoveFile) Execute(ctx context.Context, v domain.Vault, path string) (RemoveResult, bool, error) {
	return u.execute(ctx, v, path, nil)
}

// ExecuteIfUnchanged puts the file at path in the trash as Execute does, when its hash under the write lock is hash,
// and returns edit.ErrStale otherwise. An empty hash removes whatever is there, a folder included.
func (u RemoveFile) ExecuteIfUnchanged(ctx context.Context, v domain.Vault, path, hash string) (RemoveResult, bool, error) {
	if hash == "" {
		return u.execute(ctx, v, path, nil)
	}
	return u.execute(ctx, v, path, &domain.FileStat{Path: path, Hash: hash})
}

func (u RemoveFile) execute(ctx context.Context, v domain.Vault, path string, baseline *domain.FileStat) (RemoveResult, bool, error) {
	removed, err := u.remove.execute(ctx, v, path, baseline)
	if isIndexOutdated(err) {
		return removed, true, nil
	}
	return removed, false, err
}
