package note

import (
	"context"
	"fmt"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// ChangeEntries finds an entry of the history and whether its file changed after it.
type ChangeEntries interface {
	// FindEntry returns the entry of the vault with the id, or history.ErrEntryNotFound.
	FindEntry(ctx context.Context, vaultID domain.VaultID, id historydomain.EntryID) (historydomain.Entry, error)
	// HasChangeAfter reports whether an entry after id wrote the path, or moved or removed the file or a folder above it.
	HasChangeAfter(ctx context.Context, vaultID domain.VaultID, path string, id historydomain.EntryID) (bool, error)
}

// RestoreChangeDeps are what a restore of one change reads and writes through.
type RestoreChangeDeps struct {
	Vaults   vaultport.VaultList
	Entries  ChangeEntries
	Contents HistoryContents
	Writers  FileWriters
	Move     FileMove
	Remove   FileRemove
}

// RestoreChange gives a file the state it had before one entry of the history, when that entry is the latest of the
// file.
type RestoreChange struct {
	vaults   vaultport.VaultList
	entries  ChangeEntries
	contents HistoryContents
	writers  FileWriters
	move     FileMove
	remove   FileRemove
}

// NewRestoreChange returns the use case over the history and the steps a person moves and removes files with.
func NewRestoreChange(deps RestoreChangeDeps) *RestoreChange {
	return &RestoreChange{
		vaults: deps.Vaults, entries: deps.Entries, contents: deps.Contents, writers: deps.Writers,
		move: deps.Move, remove: deps.Remove,
	}
}

// Execute restores the state before the entry with the id: a written file gets its content before back, a created
// file goes to the trash, a moved or removed file goes back where it was, and a deleted file gets its content back.
// An entry with a later entry of its file is refused with history.ErrChangedSince, so no later change is lost; the
// latest entry is restored over whatever is on disk now. The writes of the restore are the person's. A vault not on
// the list fails with vault.ErrUnknown, an id the history does not hold with history.ErrEntryNotFound, and a content
// before that was not kept with history.ErrContentNotKept.
func (u *RestoreChange) Execute(ctx context.Context, vaultID domain.VaultID, id historydomain.EntryID) error {
	v, err := u.findVault(vaultID)
	if err != nil {
		return fmt.Errorf("restore change %d: %w", id, err)
	}
	entry, err := u.entries.FindEntry(ctx, vaultID, id)
	if err != nil {
		return fmt.Errorf("restore change %d: %w", id, err)
	}
	if err := u.checkLatest(ctx, vaultID, entry); err != nil {
		return fmt.Errorf("restore change %d of %s: %w", id, entry.Path, err)
	}
	ctx = vaultdomain.WithChangeSet(vaultdomain.WithCaller(ctx, ""), "")
	if err := u.restore(ctx, v, entry); err != nil {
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
	isChanged, err := u.entries.HasChangeAfter(ctx, vaultID, entry.Path, entry.ID)
	if err != nil {
		return err
	}
	if isChanged {
		return historydomain.ErrChangedSince
	}
	return nil
}

func (u *RestoreChange) restore(ctx context.Context, v domain.Vault, entry historydomain.Entry) error {
	switch {
	case entry.Kind == historydomain.KindCreate:
		_, _, err := u.remove.ExecuteIfUnchanged(ctx, v, entry.Path, "")
		return err
	case entry.PathBefore != "" && entry.PathBefore != entry.Path:
		_, _, err := u.move.ExecuteIfUnchanged(ctx, v, entry.Path, entry.PathBefore, "")
		return err
	default:
		return u.writeContentBefore(ctx, v, entry)
	}
}

func (u *RestoreChange) writeContentBefore(ctx context.Context, v domain.Vault, entry historydomain.Entry) error {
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
	_, err = writer.WriteFile(ctx, entry.Path, content, domain.FileStat{})
	return err
}
