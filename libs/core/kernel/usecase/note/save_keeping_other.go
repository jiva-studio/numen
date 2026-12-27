package note

import (
	"context"
	"slices"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/conflictcopy"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

// SaveKeepingOther saves a note as Save does, and writes also a note that changed since the baseline. The version it
// finds goes first into a conflict copy beside the note, so both texts are on disk at every moment. A version whose
// prose is the text being saved, and one that a copy of the same day already holds, gets no new copy.
// With no baseline every version found counts as changed. A note that is gone since the baseline is edit.ErrNoNote and
// is not created. When the copy cannot be created, the note is left unchanged and the error is returned; no free name
// for it is domain.ErrNoFreeName and edit.ErrStale. A note that changes at every attempt is edit.ErrStale.
func (u Write) SaveKeepingOther(
	ctx context.Context, v domain.Vault, path, body string, baseline *edit.Baseline,
) (SaveResult, error) {
	stat, err := writeUnder(ctx, v, u.admission, func() (domain.FileStat, error) {
		return u.overwriteKeepingOther(ctx, v, path, body, baseline)
	})
	return newSaveResult(stat, err)
}

func (u Write) overwriteKeepingOther(
	ctx context.Context, v domain.Vault, path, body string, baseline *edit.Baseline,
) (domain.FileStat, error) {
	var copies []string
	day := u.now.Now()
	e := u.newSaveEdit(baseline, func(ctx context.Context, content []byte) error {
		copyPath, err := conflictcopy.Keep(ctx, u.getCopyFiles(v), path, day, content)
		if err == nil {
			copies = append(copies, copyPath)
		}
		return err
	})
	e.index = func(ctx context.Context, v domain.Vault, paths []string) error {
		return getIndexUpdater(u.index)(ctx, v, slices.Concat(paths, copies))
	}
	return conflictcopy.Save(func() (domain.FileStat, error) { return overwrite(ctx, v, path, body, e) })
}

func (u Write) getCopyFiles(v domain.Vault) conflictcopy.Files {
	return conflictcopy.Files{
		Create: func(ctx context.Context, path string, content []byte) error {
			writer, err := u.writers.OpenNoteWriter(v)
			if err != nil {
				return err
			}
			return writer.Create(ctx, path, content)
		},
		Read: func(ctx context.Context, path string) ([]byte, error) {
			reader, err := u.readers.Open(v)
			if err != nil {
				return nil, err
			}
			return reader.Read(ctx, path)
		},
	}
}
