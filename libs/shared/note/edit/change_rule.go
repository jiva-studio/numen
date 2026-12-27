package edit

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// foundNote is a note as an edit finds it. statErr is the error of its file stat, nil also when no stat was asked for.
type foundNote struct {
	path    string
	stat    domain.FileStat
	statErr error
	content []byte
	prose   string
}

func (n foundNote) isFound() bool { return n.statErr == nil }

type noteWrite func(ctx context.Context, files Files, content []byte) (domain.FileStat, error)

func replaceNote(path string, stat domain.FileStat) noteWrite {
	return func(ctx context.Context, files Files, content []byte) (domain.FileStat, error) {
		return files.Write(ctx, path, content, stat)
	}
}

func createNote(path string) noteWrite {
	return func(ctx context.Context, files Files, content []byte) (domain.FileStat, error) {
		return files.Create(ctx, path, content)
	}
}

// changeRule says what an edit does with a note that another writer changed, created or removed.
type changeRule interface {
	// isStatCompared reports whether the edit compares the note with its file stat.
	isStatCompared() bool
	// isReadStale reports whether the note was created or removed between its stat and its read.
	isReadStale(statErr, readErr error) bool
	// planWrite returns the write of the note, which fails with ErrStale when the note is no longer as it was found.
	planWrite(note foundNote) (noteWrite, error)
	// checkChange runs before the edit and returns ErrStale for a changed note that is not to be written.
	checkChange(note foundNote) error
	// keepVersion runs before the write of prose over the note.
	keepVersion(ctx context.Context, note foundNote, prose string) error
}

func (e Edit) getChangeRule() changeRule {
	if e.KeepOther != nil {
		return keepingRule{baseline: e.Baseline, keep: e.KeepOther}
	}
	return refusingRule{baseline: e.Baseline, fileStat: e.FileStat, shouldOverwrite: e.ShouldOverwrite}
}

// refusingRule does not write a note that changed since the baseline or the file stat of the caller.
type refusingRule struct {
	baseline        *Baseline
	fileStat        domain.FileStat
	shouldOverwrite bool
}

func (r refusingRule) isStatCompared() bool {
	return r.baseline != nil || (r.fileStat.IsZero() && !r.shouldOverwrite)
}

func (refusingRule) isReadStale(_, _ error) bool { return false }

func (r refusingRule) planWrite(note foundNote) (noteWrite, error) {
	if !r.isStatCompared() {
		return replaceNote(note.path, r.fileStat), nil
	}
	if r.baseline != nil && errors.Is(note.statErr, fs.ErrNotExist) {
		return nil, fmt.Errorf("write %s: %w", note.path, ErrStale)
	}
	return planReplacement(note)
}

func (r refusingRule) checkChange(note foundNote) error {
	if r.baseline.isStale(note.stat, note.prose) {
		return fmt.Errorf("write %s: %w", note.path, ErrStale)
	}
	return nil
}

func (refusingRule) keepVersion(context.Context, foundNote, string) error { return nil }

// keepingRule writes a changed note after keep has taken the content it had.
type keepingRule struct {
	baseline *Baseline
	keep     func(ctx context.Context, content []byte) error
}

func (keepingRule) isStatCompared() bool { return true }

func (keepingRule) isReadStale(statErr, readErr error) bool {
	if statErr == nil {
		return errors.Is(readErr, fs.ErrNotExist)
	}
	return readErr == nil && errors.Is(statErr, fs.ErrNotExist)
}

func (r keepingRule) planWrite(note foundNote) (noteWrite, error) {
	if r.baseline == nil && errors.Is(note.statErr, fs.ErrNotExist) {
		return createNote(note.path), nil
	}
	return planReplacement(note)
}

func (keepingRule) checkChange(foundNote) error { return nil }

func (r keepingRule) keepVersion(ctx context.Context, note foundNote, prose string) error {
	if !r.isOtherVersion(note) || IsSameProse(note.prose, prose) {
		return nil
	}
	return r.keep(ctx, note.content)
}

func (r keepingRule) isOtherVersion(note foundNote) bool {
	if !note.isFound() {
		return false
	}
	return r.baseline == nil ||
		r.baseline.isStale(note.stat, note.prose) && !IsSameProse(note.prose, r.baseline.Prose)
}

func planReplacement(note foundNote) (noteWrite, error) {
	if note.statErr != nil {
		return nil, fmt.Errorf("look at %s: %w", note.path, MapMissingNote(note.statErr))
	}
	if note.stat.Kind != "" && note.stat.Kind != domain.KindNote {
		return nil, fmt.Errorf("look at %s: %w", note.path, ErrNotANote)
	}
	return replaceNote(note.path, note.stat), nil
}
