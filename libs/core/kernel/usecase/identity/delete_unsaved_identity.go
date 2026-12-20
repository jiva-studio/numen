package identity

import (
	"context"
	"errors"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

func (c restoreCompletion) checkBackupState(ctx context.Context, backup BackupSource) error {
	state, err := c.records.readState(ctx)
	if errors.Is(err, identitydomain.ErrNoIdentity) {
		return nil
	}
	if err != nil {
		return err
	}
	isBackedUp, err := backup.IsBackedUp(ctx, state)
	if err != nil {
		return err
	}
	if isBackedUp {
		return identitydomain.ErrIdentityExists
	}
	return nil
}

func (c restoreCompletion) startOverUnsaved(ctx context.Context, store *pendingStore, secret identitylib.RecoverySecret, mark restoreMark, replaced BackupSource) error {
	if err := c.checkBackupState(ctx, replaced); err != nil {
		return err
	}
	return c.start(ctx, store, secret, mark.text, mark.isUnmarkedConfirmed)
}
