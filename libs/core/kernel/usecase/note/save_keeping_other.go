package note

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	pathpkg "path"
	"slices"
	"time"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

const (
	maxSaveAttempts = 4
	maxCopyNumber   = 100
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
	copies := conflictCopies{readers: u.readers, writers: u.writers, vault: v, note: path, day: u.now.Now()}
	e := u.newSaveEdit(baseline)
	e.KeepOther = copies.keep
	e.index = func(ctx context.Context, v domain.Vault, paths []string) error {
		return getIndexUpdater(u.index)(ctx, v, slices.Concat(paths, copies.paths))
	}
	for attempt := 1; ; attempt++ {
		stat, err := overwrite(ctx, v, path, body, e)
		if attempt == maxSaveAttempts || !errors.Is(err, edit.ErrStale) || errors.Is(err, domain.ErrNoFreeName) {
			return stat, err
		}
	}
}

// conflictCopies puts versions of one note beside it and collects the paths they have.
type conflictCopies struct {
	readers vaultport.VaultReaders
	writers NoteWriters
	vault   domain.Vault
	note    string
	day     time.Time
	paths   []string
}

func (c *conflictCopies) keep(ctx context.Context, content []byte) error {
	writer, err := c.writers.OpenNoteWriter(c.vault)
	if err != nil {
		return err
	}
	for number := 1; number <= maxCopyNumber; number++ {
		named, hasRoom := domain.GetConflictCopyPath(c.note, c.day, number)
		if !hasRoom {
			break
		}
		// The folder keeps the spelling it has on disk, which can be in another normal form than the name.
		copyPath := pathpkg.Join(pathpkg.Dir(c.note), pathpkg.Base(named))
		err := writer.Create(ctx, copyPath, content)
		if errors.Is(err, vaultdomain.ErrAlreadyExists) && !c.isHeldAt(ctx, copyPath, content) {
			continue
		}
		if err != nil && !errors.Is(err, vaultdomain.ErrAlreadyExists) {
			return fmt.Errorf("keep the other version of %s: %w", c.note, err)
		}
		c.paths = append(c.paths, copyPath)
		return nil
	}
	return fmt.Errorf("keep the other version of %s: %w: %w", c.note, domain.ErrNoFreeName, edit.ErrStale)
}

func (c *conflictCopies) isHeldAt(ctx context.Context, copyPath string, content []byte) bool {
	reader, err := c.readers.Open(c.vault)
	if err != nil {
		return false
	}
	held, err := reader.Read(ctx, copyPath)
	return err == nil && bytes.Equal(held, content)
}
