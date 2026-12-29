package note

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// ChangeEntries finds an entry of the history and whether its file changed after it.
type ChangeEntries interface {
	// FindEntry returns the entry of the vault with the id, or history.ErrEntryNotFound.
	FindEntry(ctx context.Context, vaultID domain.VaultID, id historydomain.EntryID) (historydomain.Entry, error)
	// HasChangeAfter reports whether an entry after the position wrote the path, or moved or removed the file or a folder above it.
	HasChangeAfter(ctx context.Context, vaultID domain.VaultID, path string, after historydomain.Position) (bool, error)
}

// FileCreator creates files of a vault.
type FileCreator interface {
	// CreateFile writes the file at path, and returns vault.ErrAlreadyExists when something is there.
	CreateFile(ctx context.Context, v domain.Vault, path string, content []byte) error
}

// RestoreChangeDeps are what a restore of one change reads and writes through.
type RestoreChangeDeps struct {
	Vaults   vaultport.VaultList
	Entries  ChangeEntries
	Contents HistoryContents
	Readers  vaultport.VaultReaders
	Writers  FileWriters
	Creator  FileCreator
	Move     FileMove
	Remove   FileRemove
}

// RestoreChange gives a file the state it had before one entry of the history, when that entry is the latest of the
// file.
type RestoreChange struct {
	vaults   vaultport.VaultList
	entries  ChangeEntries
	contents HistoryContents
	readers  vaultport.VaultReaders
	writers  FileWriters
	creator  FileCreator
	move     FileMove
	remove   FileRemove
}

// NewRestoreChange returns the use case over the history and the steps a person moves and removes files with.
func NewRestoreChange(deps RestoreChangeDeps) *RestoreChange {
	return &RestoreChange{
		vaults: deps.Vaults, entries: deps.Entries, contents: deps.Contents, readers: deps.Readers,
		writers: deps.Writers, creator: deps.Creator,
		move: deps.Move, remove: deps.Remove,
	}
}

// Execute restores the state before the entry with the id: a written file gets its content before back, a created
// file goes to the trash, a moved or removed file goes back where it was, and a deleted file gets its content back.
// An entry with a later entry of its file is refused with history.ErrChangedSince, so no later change is lost; the
// latest entry is restored over what is on disk when the restore starts. A file written during the restore is left as
// it is and fails with history.ErrChangedSince. The writes of the restore are the person's. A vault not on the list
// fails with vault.ErrUnknown, an id the history does not hold with history.ErrEntryNotFound, and a content before
// that was not kept with history.ErrContentNotKept.
func (u *RestoreChange) Execute(ctx context.Context, vaultID domain.VaultID, id historydomain.EntryID) error {
	v, err := u.findVault(vaultID)
	if err != nil {
		return fmt.Errorf("restore change %d: %w", id, err)
	}
	entry, err := u.entries.FindEntry(ctx, vaultID, id)
	if err != nil {
		return fmt.Errorf("restore change %d: %w", id, err)
	}
	// The hash is read before the check: a save the check does not see has another hash at the write.
	hash, err := u.readHash(ctx, v, entry.Path)
	isMissing := errors.Is(err, edit.ErrNotExist)
	if err != nil && !isMissing {
		return fmt.Errorf("restore change %d of %s: %w", id, entry.Path, err)
	}
	if err := u.checkLatest(ctx, vaultID, entry); err != nil {
		return fmt.Errorf("restore change %d of %s: %w", id, entry.Path, err)
	}
	ctx = vaultdomain.WithChangeSet(vaultdomain.WithCaller(ctx, ""), "")
	err = u.restore(ctx, v, entry, fileState{hash: hash, isMissing: isMissing})
	if errors.Is(err, edit.ErrStale) {
		err = fmt.Errorf("%w: %w", historydomain.ErrChangedSince, err)
	}
	if err != nil {
		return fmt.Errorf("restore change %d of %s: %w", id, entry.Path, err)
	}
	return nil
}

func (u *RestoreChange) findVault(vaultID domain.VaultID) (domain.Vault, error) {
	listed, err := u.vaults.List()
	if err != nil {
		return domain.Vault{}, err
	}
	for _, v := range listed {
		if v.ID == vaultID {
			return v, nil
		}
	}
	return domain.Vault{}, &vaultdomain.UnknownError{Name: string(vaultID)}
}

func (u *RestoreChange) checkLatest(ctx context.Context, vaultID domain.VaultID, entry historydomain.Entry) error {
	isChanged, err := u.entries.HasChangeAfter(ctx, vaultID, entry.Path, entry.GetPosition())
	if err != nil {
		return err
	}
	if isChanged {
		return historydomain.ErrChangedSince
	}
	return nil
}

func (u *RestoreChange) readHash(ctx context.Context, v domain.Vault, path string) (string, error) {
	reader, err := u.readers.Open(v)
	if err != nil {
		return "", err
	}
	return readFileHash(ctx, reader, path)
}

// fileState is the file of an entry as the restore found it. A folder has an empty hash.
type fileState struct {
	hash      string
	isMissing bool
}

func (u *RestoreChange) restore(ctx context.Context, v domain.Vault, entry historydomain.Entry, file fileState) error {
	switch {
	case entry.Kind == historydomain.KindCreate:
		_, _, err := u.remove.ExecuteIfUnchanged(ctx, v, entry.Path, file.hash)
		return err
	case entry.PathBefore != "" && entry.PathBefore != entry.Path:
		_, _, err := u.move.ExecuteIfUnchanged(ctx, v, entry.Path, entry.PathBefore, file.hash)
		return err
	default:
		return u.writeContentBefore(ctx, v, entry, file)
	}
}

func (u *RestoreChange) writeContentBefore(
	ctx context.Context, v domain.Vault, entry historydomain.Entry, file fileState,
) error {
	if entry.HashBefore == "" {
		return historydomain.ErrContentNotKept
	}
	content, err := u.contents.ReadContent(ctx, entry.HashBefore)
	if err != nil {
		return err
	}
	if file.isMissing {
		err := u.creator.CreateFile(ctx, v, entry.Path, content)
		if errors.Is(err, vaultdomain.ErrAlreadyExists) {
			return fmt.Errorf("%w: %w", historydomain.ErrChangedSince, err)
		}
		return err
	}
	writer, err := u.writers.OpenFileWriter(v)
	if err != nil {
		return err
	}
	_, err = writer.WriteFile(ctx, entry.Path, content, domain.FileStat{Path: entry.Path, Hash: file.hash})
	return err
}
