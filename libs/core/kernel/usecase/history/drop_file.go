package history

import (
	"context"
	"fmt"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
)

// DropFile drops the entries of a file of the history that the sync is about to delete.
type DropFile struct {
	entries FileEntries
}

// NewDropFile returns the drop over the entries.
func NewDropFile(entries FileEntries) *DropFile { return &DropFile{entries: entries} }

// Execute drops the entries of the file at name, a path in the service folder of the vault, where entryID is the
// data the history is declared under. It does nothing for a file of other data.
func (u *DropFile) Execute(ctx context.Context, vaultID domain.VaultID, entryID, name string) error {
	if entryID != historydomain.DataID {
		return nil
	}
	if err := u.entries.RemoveFileEntries(ctx, vaultID, name); err != nil {
		return fmt.Errorf("drop the history of %s: %w", name, err)
	}
	return nil
}
