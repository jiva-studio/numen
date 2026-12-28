package note

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
	"github.com/jiva-studio/numen/libs/shared/note/ulid"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// ChangeSetEntries lists what a change set wrote to a vault.
type ChangeSetEntries interface {
	// ListChangeSetEntries returns the entries of the change set, oldest first.
	ListChangeSetEntries(ctx context.Context, vaultID domain.VaultID, changeSet string) ([]historydomain.Entry, error)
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

// UndoChangeSetDeps are what an undo of a change set reads and writes through.
type UndoChangeSetDeps struct {
	Entries  ChangeSetEntries
	Contents HistoryContents
	Readers  vaultport.VaultReaders
	Writers  FileWriters
	Move     FileMove
	Remove   FileRemove
	Now      machineport.Clock
	Entropy  machineport.Entropy
}

// UndoChangeSet gives the files a change set wrote the state they had before it. A file changed since is left as
// it is and named in the answer.
type UndoChangeSet struct {
	deps UndoChangeSetDeps
}

// NewUndoChangeSet returns the use case over the history of the change set and the steps a person moves and removes
// files with.
func NewUndoChangeSet(deps UndoChangeSetDeps) *UndoChangeSet {
	return &UndoChangeSet{deps: deps}
}

// Execute walks the entries of the change set newest first. A file still as the change set left it gets its content
// before the write back, goes to the trash when the change set created it, and goes back where it was when the change
// set moved or removed it. Moves back go through the move a person makes, so the links that followed the file follow
// it back. The writes of the undo are the person's, in a change set of their own that reverts this one.
func (u *UndoChangeSet) Execute(ctx context.Context, v domain.Vault, changeSet string) (historydomain.UndoResult, error) {
	if changeSet == "" {
		return historydomain.UndoResult{}, historydomain.ErrNoChangeSet
	}
	entries, err := u.deps.Entries.ListChangeSetEntries(ctx, v.ID, changeSet)
	if err != nil {
		return historydomain.UndoResult{}, fmt.Errorf("undo change set %s: %w", changeSet, err)
	}
	reader, err := u.deps.Readers.Open(v)
	if err != nil {
		return historydomain.UndoResult{}, fmt.Errorf("undo change set %s: %w", changeSet, err)
	}
	own, err := ulid.NewGenerator(u.deps.Entropy).NewID(u.deps.Now.Now())
	if err != nil {
		return historydomain.UndoResult{}, fmt.Errorf("undo change set %s: %w", changeSet, err)
	}
	ctx = vaultdomain.WithChangeSet(vaultdomain.WithCaller(ctx, ""), own)
	ctx = vaultdomain.WithRevertedChangeSet(ctx, changeSet)
	var outcome undoOutcome
	for _, entry := range slices.Backward(entries) {
		undone, err := u.undoEntry(ctx, v, reader, entry)
		if err != nil {
			return outcome.getResult(), fmt.Errorf("undo change set %s: %w", changeSet, err)
		}
		outcome.add(getEntryName(entry), undone)
	}
	return outcome.getResult(), nil
}

func (u *UndoChangeSet) undoEntry(ctx context.Context, v domain.Vault, reader vaultport.VaultReader, entry historydomain.Entry) (bool, error) {
	isAsLeft, err := isAsTheChangeSetLeft(ctx, reader, entry)
	if err != nil || !isAsLeft {
		return false, err
	}
	switch {
	case entry.Kind == historydomain.KindWrite:
		err = u.restoreContent(ctx, v, entry)
	case entry.Kind == historydomain.KindCreate:
		_, _, err = u.deps.Remove.ExecuteIfUnchanged(ctx, v, entry.Path, entry.HashAfter)
	case entry.PathBefore != "" && entry.PathBefore != entry.Path:
		_, _, err = u.deps.Move.ExecuteIfUnchanged(ctx, v, entry.Path, entry.PathBefore, entry.HashAfter)
	default:
		return false, nil
	}
	if isConflict(err) {
		return false, nil
	}
	return err == nil, err
}

func (u *UndoChangeSet) restoreContent(ctx context.Context, v domain.Vault, entry historydomain.Entry) error {
	if entry.HashBefore == "" {
		return historydomain.ErrContentNotKept
	}
	content, err := u.deps.Contents.ReadContent(ctx, entry.HashBefore)
	if err != nil {
		return err
	}
	writer, err := u.deps.Writers.OpenFileWriter(v)
	if err != nil {
		return err
	}
	_, err = writer.WriteFile(ctx, entry.Path, content, domain.FileStat{Path: entry.Path, Hash: entry.HashAfter})
	return err
}

func isAsTheChangeSetLeft(ctx context.Context, reader vaultport.VaultReader, entry historydomain.Entry) (bool, error) {
	if entry.HashAfter == "" {
		return isFolder(ctx, reader, entry.Path), nil
	}
	hash, err := readFileHash(ctx, reader, entry.Path)
	if errors.Is(err, edit.ErrNotExist) || errors.Is(err, edit.ErrNotANote) {
		return false, nil
	}
	return err == nil && hash == entry.HashAfter, err
}

// readFileHash returns the hash of the file at path, an empty hash for a folder, and edit.ErrNotExist for a path with
// nothing.
func readFileHash(ctx context.Context, reader vaultport.VaultReader, path string) (string, error) {
	if isFolder(ctx, reader, path) {
		return "", nil
	}
	file, err := reader.Open(ctx, path)
	if err != nil {
		return "", err
	}
	hash, err := domain.HashReader(file)
	return hash, errors.Join(err, file.Close())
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
