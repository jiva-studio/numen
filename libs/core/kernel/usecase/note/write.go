package note

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
	"github.com/jiva-studio/numen/libs/shared/note/markdown"

	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// Write replaces the prose of a note and leaves its frontmatter unchanged.
//
// The body belongs to the user and is replaced entirely. The frontmatter is
// shared with the user, and keys the application does not own are preserved
// because nothing here rewrites them. The user's YAML formatting is retained.
type Write struct {
	readers   vaultport.VaultReaders
	writers   NoteWriter
	index     edit.IndexUpdater
	now       machineport.Clock
	entropy   machineport.Entropy
	Bound     int
	Drawing   TellEdit
	admission vaultport.WriteAdmission
}

func NewWrite(
	readers vaultport.VaultReaders, writers NoteWriter, index edit.IndexUpdater, now machineport.Clock, entropy machineport.Entropy, admission vaultport.WriteAdmission,
) Write {
	return Write{readers: readers, writers: writers, index: index, now: now, entropy: entropy, admission: admission}
}

// Execute writes body to the note at path.
// FileStat, when set, is the file state the caller expects on disk. A note
// changed since it was read is left unchanged and port.ErrStale is returned:
// the user's edits take precedence over a caller working from an older read.
// The returned file stat describes the file this write produced.
func (u Write) Execute(
	ctx context.Context, v domain.Vault, path, body string, stat domain.FileStat,
) (domain.FileStat, error) {
	return writeUnder(ctx, v, u.admission, func() (domain.FileStat, error) { return u.replace(ctx, v, path, body, stat) })
}

func (u Write) replace(
	ctx context.Context, v domain.Vault, path, body string, stat domain.FileStat,
) (result domain.FileStat, err error) {
	if err := domain.CheckPath(path); err != nil {
		return domain.FileStat{}, err
	}
	if markdown.IsFrontmatterStart(body) {
		return domain.FileStat{}, edit.ErrBodyUnwritable
	}

	e := NewEdit(u.readers, u.writers, u.index, u.now, u.entropy)
	e.FileStat = stat
	e.Bound = u.maxBound()
	ends := func() error { return nil }
	defer func() { err = errors.Join(err, ends()) }()

	return e.Apply(ctx, v, path, func(doc *markdown.Document) error {
		// A note rewritten whole is rendered as the changed range, so an
		// observer sees the change and not the whole note.
		was := markdown.Normalize(doc.Body())
		pos, insert := markdown.Diff(was, markdown.Normalize(body))
		// watching should see change.
		if err := doc.SetBody(body); err != nil {
			return err
		}
		if pos.Start != pos.End || insert != "" {
			finish, tellErr := u.Drawing.beginChange(ctx, u.now, u.entropy, domain.Edit{
				Path: path,
				From: markdown.CountUTF16(was, pos.Start),
				To:   markdown.CountUTF16(was, pos.End),
				Text: insert,
			})
			if tellErr != nil {
				return tellErr
			}
			ends = finish
		}
		return nil
	})
}

// Save writes body to the note at path. A save without a baseline can create the note.
// This is the user saving their own note. The body is written onto the
// frontmatter the file holds when the write begins; a note without an
// identifier keeps none, and a created note has no frontmatter.
// Baseline is the state the caller last read: a differing note is left unchanged and port.ErrStale is returned; nil skips the check.
// A note that is written and not indexed is saved: the result says so in IndexOutdated.
func (u Write) Save(
	ctx context.Context, v domain.Vault, path, body string, baseline *edit.Baseline,
) (SaveResult, error) {
	e := u.newSaveEdit(baseline, nil)
	stat, err := writeUnder(ctx, v, u.admission, func() (domain.FileStat, error) { return overwrite(ctx, v, path, body, e) })
	return newSaveResult(stat, err)
}

// SaveResult is the file a save wrote, and whether the index did not follow it.
type SaveResult struct {
	domain.FileStat
	IndexOutdated bool
}

func newSaveResult(stat domain.FileStat, err error) (SaveResult, error) {
	if isIndexOutdated(err) {
		return SaveResult{FileStat: stat, IndexOutdated: true}, nil
	}
	return SaveResult{FileStat: stat}, err
}

func (u Write) newSaveEdit(
	baseline *edit.Baseline, keepOther func(ctx context.Context, content []byte) error,
) Edit {
	return Edit{
		readers: u.readers, writers: u.writers, index: u.index, now: u.now, entropy: u.entropy,
		ShouldOverwrite: true, Baseline: baseline, Bound: u.maxBound(), KeepOther: keepOther,
	}
}

func overwrite(ctx context.Context, v domain.Vault, path, body string, e Edit) (domain.FileStat, error) {
	if err := domain.CheckPath(path); err != nil {
		return domain.FileStat{}, err
	}
	if markdown.IsFrontmatterStart(body) {
		return domain.FileStat{}, edit.ErrBodyUnwritable
	}
	return e.Apply(ctx, v, path, func(doc *markdown.Document) error {
		return doc.SetBody(body)
	})
}

func (u Write) maxBound() int {
	if u.Bound == 0 {
		return edit.MaxBytes
	}
	return u.Bound
}
