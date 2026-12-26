package note

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// RunEntries lists what an agent run wrote to a vault, and keeps that it was undone.
type RunEntries interface {
	// ListRunEntries returns the entries of the run, oldest first.
	ListRunEntries(ctx context.Context, vaultID domain.VaultID, run string) ([]historydomain.Entry, error)
	// MarkRunUndone marks the entries of the run up to and including last as gone over by an undo.
	MarkRunUndone(ctx context.Context, vaultID domain.VaultID, run string, last historydomain.EntryID) error
}

// HistoryContents reads the contents the history keeps.
type HistoryContents interface {
	// ReadContent returns the content with the hash, or history.ErrContentNotKept.
	ReadContent(ctx context.Context, hash string) ([]byte, error)
}

// FileWriters opens a vault for replacing its files.
type FileWriters interface {
	OpenFileWriter(v domain.Vault) (vaultport.FileWriter, error)
}

// FileMove moves a file the way a person does, with the links that point at it, when its hash is still the one given.
type FileMove interface {
	ExecuteIfUnchanged(ctx context.Context, v domain.Vault, from, to, hash string) (domain.MoveResult, bool, error)
}

// FileRemove puts a file in the trash the way a person does, when its hash is still the one given.
type FileRemove interface {
	ExecuteIfUnchanged(ctx context.Context, v domain.Vault, path, hash string) (RemoveResult, bool, error)
}

// UndoRunDeps are what an undo of an agent run reads and writes through.
type UndoRunDeps struct {
	Entries  RunEntries
	Contents HistoryContents
	Readers  vaultport.VaultReaders
	Writers  FileWriters
	Move     FileMove
	Remove   FileRemove
}

// UndoRun gives the files an agent run wrote the state they had before it. A file changed since the run is left as
// it is and named in the answer.
type UndoRun struct {
	entries  RunEntries
	contents HistoryContents
	readers  vaultport.VaultReaders
	writers  FileWriters
	move     FileMove
	remove   FileRemove
}

// NewUndoRun returns the use case over the history of the run and the steps a person moves and removes files with.
func NewUndoRun(deps UndoRunDeps) *UndoRun {
	return &UndoRun{
		entries: deps.Entries, contents: deps.Contents, readers: deps.Readers, writers: deps.Writers,
		move: deps.Move, remove: deps.Remove,
	}
}

// Execute walks the entries of the run newest first. A file still as the run left it gets its content before the
// write back, goes to the trash when the run created it, and goes back where it was when the run moved or removed
// it. Moves back go through the move a person makes, so the links that followed the file follow it back. The writes
// of the undo are the person's.
func (u *UndoRun) Execute(ctx context.Context, v domain.Vault, run string) (historydomain.UndoResult, error) {
	if run == "" {
		return historydomain.UndoResult{}, historydomain.ErrNoRun
	}
	entries, err := u.entries.ListRunEntries(ctx, v.ID, run)
	if err != nil {
		return historydomain.UndoResult{}, fmt.Errorf("undo run %s: %w", run, err)
	}
	reader, err := u.readers.Open(v)
	if err != nil {
		return historydomain.UndoResult{}, fmt.Errorf("undo run %s: %w", run, err)
	}
	ctx = vaultdomain.WithRun(vaultdomain.WithCaller(ctx, ""), "")
	var outcome undoOutcome
	for _, entry := range slices.Backward(entries) {
		undone, err := u.undoEntry(ctx, v, reader, entry)
		if err != nil {
			return outcome.getResult(), fmt.Errorf("undo run %s: %w", run, err)
		}
		outcome.add(getEntryName(entry), undone)
	}
	if len(entries) > 0 {
		if err := u.entries.MarkRunUndone(ctx, v.ID, run, entries[len(entries)-1].ID); err != nil {
			return outcome.getResult(), fmt.Errorf("undo run %s: %w", run, err)
		}
	}
	return outcome.getResult(), nil
}

func (u *UndoRun) undoEntry(ctx context.Context, v domain.Vault, reader vaultport.VaultReader, entry historydomain.Entry) (bool, error) {
	isAsLeft, err := isAsTheRunLeft(ctx, reader, entry)
	if err != nil || !isAsLeft {
		return false, err
	}
	switch {
	case entry.Kind == historydomain.KindWrite:
		err = u.restoreContent(ctx, v, entry)
	case entry.Kind == historydomain.KindCreate:
		_, _, err = u.remove.ExecuteIfUnchanged(ctx, v, entry.Path, entry.HashAfter)
	case entry.PathBefore != "" && entry.PathBefore != entry.Path:
		_, _, err = u.move.ExecuteIfUnchanged(ctx, v, entry.Path, entry.PathBefore, entry.HashAfter)
	default:
		return false, nil
	}
	if isConflict(err) {
		return false, nil
	}
	return err == nil, err
}

func (u *UndoRun) restoreContent(ctx context.Context, v domain.Vault, entry historydomain.Entry) error {
	if entry.HashBefore == "" {
		return historydomain.ErrContentNotKept
	}
	content, err := u.contents.ReadContent(ctx, entry.HashBefore)
	if err != nil {
		return err
	}
	writer, err := u.writers.OpenFileWriter(v)
	if err != nil {
		return err
	}
	_, err = writer.WriteFile(ctx, entry.Path, content, domain.FileStat{Path: entry.Path, Hash: entry.HashAfter})
	return err
}

func isAsTheRunLeft(ctx context.Context, reader vaultport.VaultReader, entry historydomain.Entry) (bool, error) {
	if entry.HashAfter == "" {
		return isFolder(ctx, reader, entry.Path), nil
	}
	file, err := reader.Open(ctx, entry.Path)
	if errors.Is(err, edit.ErrNotExist) || errors.Is(err, edit.ErrNotANote) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	hash, err := domain.HashReader(file)
	err = errors.Join(err, file.Close())
	if err != nil {
		return false, err
	}
	return hash == entry.HashAfter, nil
}

func isFolder(ctx context.Context, reader vaultport.VaultReader, path string) bool {
	_, err := reader.List(ctx, path)
	return err == nil
}

func isConflict(err error) bool {
	return errors.Is(err, edit.ErrStale) || errors.Is(err, vaultdomain.ErrAlreadyExists) ||
		errors.Is(err, edit.ErrNotExist) || errors.Is(err, historydomain.ErrContentNotKept)
}

func getEntryName(entry historydomain.Entry) string {
	if entry.PathBefore != "" {
		return entry.PathBefore
	}
	return entry.Path
}

// undoOutcome is what the undo did to each file, in the order the files were met. A file of which one entry was
// kept is kept.
type undoOutcome struct {
	names []string
	kept  map[string]bool
}

func (o *undoOutcome) add(name string, undone bool) {
	if o.kept == nil {
		o.kept = map[string]bool{}
	}
	if _, seen := o.kept[name]; !seen {
		o.names = append(o.names, name)
	}
	o.kept[name] = o.kept[name] || !undone
}

func (o *undoOutcome) getResult() historydomain.UndoResult {
	var res historydomain.UndoResult
	for _, name := range o.names {
		if o.kept[name] {
			res.Kept = append(res.Kept, name)
		} else {
			res.Undone = append(res.Undone, name)
		}
	}
	return res
}
