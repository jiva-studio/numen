package vectorrecipe

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

// DeleteVaultFiles is the files of vectors of a vault as data the person deletes. The vectors stay in the index, and
// a device writes those of the recipe it uses again.
type DeleteVaultFiles struct {
	lock   *FilesLock
	files  Files
	states FileStates
	report VaultReport
}

// NewDeleteVaultFiles returns the deletion. report receives a vault that lost its files.
func NewDeleteVaultFiles(lock *FilesLock, files Files, states FileStates, report VaultReport) *DeleteVaultFiles {
	return &DeleteVaultFiles{lock: lock, files: files, states: states, report: report}
}

// RemoveData deletes the files of vectors of the vault. It returns vault.ErrClaimed while another process changes
// them.
func (u *DeleteVaultFiles) RemoveData(ctx context.Context, v domain.Vault) error {
	err := u.lock.RunLocked(ctx, v, func() error {
		found, err := listVectorFiles(ctx, u.files, v)
		if err != nil {
			return err
		}
		for _, one := range found {
			if err := u.files.Remove(ctx, v, one.Path); err != nil && !errors.Is(err, edit.ErrNotExist) {
				return err
			}
			if err := u.states.ForgetFile(ctx, v.ID, one.Path); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("delete the files of vectors of %s: %w", v.ID, err)
	}
	u.report(v.ID)
	return nil
}
