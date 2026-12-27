package note

import (
	"context"
	"fmt"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// UndoVaultChangeSet finds the vault by its identity in the list of vaults, then runs UndoChangeSet in it.
type UndoVaultChangeSet struct {
	vaults vaultport.VaultList
	undo   *UndoChangeSet
}

// NewUndoVaultChangeSet returns the use case over the list of vaults and the undo of a change set in one.
func NewUndoVaultChangeSet(vaults vaultport.VaultList, undo *UndoChangeSet) *UndoVaultChangeSet {
	return &UndoVaultChangeSet{vaults: vaults, undo: undo}
}

// Execute undoes the change set in the vault, or fails with vault.ErrUnknown for a vault not on the list.
func (u *UndoVaultChangeSet) Execute(ctx context.Context, vaultID domain.VaultID, changeSet string) (historydomain.UndoResult, error) {
	listed, err := u.vaults.List()
	if err != nil {
		return historydomain.UndoResult{}, fmt.Errorf("undo change set %s: %w", changeSet, err)
	}
	for _, v := range listed {
		if v.ID == vaultID {
			return u.undo.Execute(ctx, v, changeSet)
		}
	}
	return historydomain.UndoResult{}, &vaultdomain.UnknownError{Name: string(vaultID)}
}
