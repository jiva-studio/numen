package note

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// ErrFolder reports an attempt to remove a path that is a folder. Notes are
// removed one by one.
var ErrFolder = errors.New("the path is a folder; pass the paths of the notes to remove")

// noteRemover is the removal of a note that RemoveNote guards.
type noteRemover interface {
	Execute(ctx context.Context, v domain.Vault, path string) (RemoveResult, error)
	Destroy(ctx context.Context, v domain.Vault, path string) (RemoveResult, error)
}

// RemoveNote removes one note, to the trash or permanently, and rejects a folder.
type RemoveNote struct {
	remove  noteRemover
	readers vaultport.VaultReaders
	report  WriteReporter
}

func NewRemoveNote(remove noteRemover, readers vaultport.VaultReaders) RemoveNote {
	return RemoveNote{remove: remove, readers: readers}
}

// WithReporter returns the use case that tells the reporter of each note it removed.
func (u RemoveNote) WithReporter(r WriteReporter) RemoveNote {
	u.report = r
	return u
}

func (u RemoveNote) Execute(
	ctx context.Context, v domain.Vault, path string, shouldDestroy bool,
) (RemoveResult, error) {
	res, err := u.removeOne(ctx, v, path, shouldDestroy)
	if errors.Is(err, ErrFolder) {
		return RemoveResult{}, domain.NewDetailError(fmt.Sprintf("%s is a folder; pass the paths of the notes to remove", path), edit.ErrNotANote, err)
	}
	if res.Trashed != "" {
		reportWrites(u.report, v.ID, nil)
	}
	return res, err
}

func (u RemoveNote) removeOne(
	ctx context.Context, v domain.Vault, path string, shouldDestroy bool,
) (RemoveResult, error) {
	reader, err := u.readers.Open(v)
	if err != nil {
		return RemoveResult{}, err
	}
	if _, err := reader.List(ctx, path); err == nil {
		return RemoveResult{}, ErrFolder
	}
	if shouldDestroy {
		return u.remove.Destroy(ctx, v, path)
	}
	return u.remove.Execute(ctx, v, path)
}
