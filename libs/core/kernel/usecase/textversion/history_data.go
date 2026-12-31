package textversion

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
)

// claimAttempts and claimWait bound the wait for another writer to finish with the files of the history.
const (
	claimAttempts = 50
	claimWait     = 100 * time.Millisecond
)

// HistoryFiles claims, lists and removes the files of the history of a vault.
type HistoryFiles interface {
	// Claim returns vault.ErrClaimed while another writer holds the folder.
	Claim(ctx context.Context, v domain.Vault, folder string) (func() error, error)
	List(ctx context.Context, v domain.Vault, folder string) ([]domain.FileStat, error)
	Remove(ctx context.Context, v domain.Vault, name string) error
}

// HistoryEntries are dropped whole for a vault, the entries in no file of the history included.
type HistoryEntries interface {
	// ListVaultHashes returns every content hash an entry of the vault references.
	ListVaultHashes(ctx context.Context, vaultID domain.VaultID) ([]string, error)
	// RemoveVaultEntries drops the entries of the vault and the states of its files.
	RemoveVaultEntries(ctx context.Context, vaultID domain.VaultID) error
}

// HistoryReferences are the contents the history of every vault names.
type HistoryReferences interface {
	ListReferencedHashes(ctx context.Context) ([]string, error)
}

// HistoryContents removes kept contents.
type HistoryContents interface {
	RunLocked(ctx context.Context, run func() error) error
	RemoveContent(ctx context.Context, hash string) error
}

// HistoryData is the history of a vault as data the person deletes: its entries, those in no file included, its
// files, and the contents no other entry names.
type HistoryData struct {
	files      HistoryFiles
	entries    HistoryEntries
	references HistoryReferences
	contents   HistoryContents
	timer      machineport.Timer
	report     func(domain.VaultID)
}

// HistoryDataDeps are the parts the deletion drops. Report receives the vault.
type HistoryDataDeps struct {
	Files      HistoryFiles
	Entries    HistoryEntries
	References HistoryReferences
	Contents   HistoryContents
	Timer      machineport.Timer
	Report     func(domain.VaultID)
}

// NewHistoryData returns the history of the vaults as data to delete.
func NewHistoryData(deps HistoryDataDeps) *HistoryData {
	return &HistoryData{
		files: deps.Files, entries: deps.Entries, references: deps.References,
		contents: deps.Contents, timer: deps.Timer, report: deps.Report,
	}
}

// RemoveData deletes the history of the vault, waiting for another writer of its files.
func (u *HistoryData) RemoveData(ctx context.Context, v domain.Vault) error {
	release, err := u.claim(ctx, v)
	if err == nil {
		err = errors.Join(u.remove(ctx, v), release())
	}
	if err != nil {
		return fmt.Errorf("delete the history of %s: %w", v.ID, err)
	}
	u.report(v.ID)
	return nil
}

func (u *HistoryData) claim(ctx context.Context, v domain.Vault) (func() error, error) {
	release, err := u.files.Claim(ctx, v, historydomain.FilesFolder)
	for attempt := 1; attempt < claimAttempts && errors.Is(err, vault.ErrClaimed); attempt++ {
		if waitErr := u.timer.Wait(ctx, claimWait); waitErr != nil {
			return nil, waitErr
		}
		release, err = u.files.Claim(ctx, v, historydomain.FilesFolder)
	}
	return release, err
}

func (u *HistoryData) remove(ctx context.Context, v domain.Vault) error {
	var hashes []string
	if err := u.contents.RunLocked(ctx, func() error {
		var err error
		hashes, err = u.entries.ListVaultHashes(ctx, v.ID)
		if err != nil {
			return err
		}
		return u.entries.RemoveVaultEntries(ctx, v.ID)
	}); err != nil {
		return err
	}
	if err := u.removeFiles(ctx, v); err != nil {
		return err
	}
	return u.contents.RunLocked(ctx, func() error { return u.removeContents(ctx, hashes) })
}

func (u *HistoryData) removeContents(ctx context.Context, hashes []string) error {
	referenced, err := u.references.ListReferencedHashes(ctx)
	if err != nil {
		return err
	}
	isReferenced := make(map[string]bool, len(referenced))
	for _, hash := range referenced {
		isReferenced[hash] = true
	}
	for _, hash := range slices.DeleteFunc(hashes, func(hash string) bool { return isReferenced[hash] }) {
		if err := u.contents.RemoveContent(ctx, hash); err != nil {
			return err
		}
	}
	return nil
}

func (u *HistoryData) removeFiles(ctx context.Context, v domain.Vault) error {
	found, err := u.files.List(ctx, v, historydomain.FilesFolder)
	if errors.Is(err, edit.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, one := range found {
		if !historydomain.IsFileName(one.Path) {
			continue
		}
		if err := u.files.Remove(ctx, v, one.Path); err != nil && !errors.Is(err, edit.ErrNotExist) {
			return err
		}
	}
	return nil
}
