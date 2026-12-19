package note

import (
	"context"
	"fmt"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// UndoVaultRun undoes an agent run in the vault of the list with the identity.
type UndoVaultRun struct {
	vaults vaultport.VaultList
	undo   *UndoRun
}

// NewUndoVaultRun returns the use case over the list of vaults and the undo of a run in one.
func NewUndoVaultRun(vaults vaultport.VaultList, undo *UndoRun) *UndoVaultRun {
	return &UndoVaultRun{vaults: vaults, undo: undo}
}

// Execute undoes the run in the vault, or fails with vault.ErrUnknown for a vault not on the list.
func (u *UndoVaultRun) Execute(ctx context.Context, vaultID domain.VaultID, run string) (historydomain.UndoResult, error) {
	listed, err := u.vaults.List()
	if err != nil {
		return historydomain.UndoResult{}, fmt.Errorf("undo run %s: %w", run, err)
	}
	for _, v := range listed {
		if v.ID == vaultID {
			return u.undo.Execute(ctx, v, run)
		}
	}
	return historydomain.UndoResult{}, &vaultdomain.UnknownError{Name: string(vaultID)}
}
