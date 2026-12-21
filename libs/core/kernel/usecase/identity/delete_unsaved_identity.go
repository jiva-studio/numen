package identity

import (
	"context"
	"errors"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

// isUnsavedPresent reports whether this device holds an identity whose backup is not made, which a restore or a join may
// replace; a backed up identity is identity.ErrIdentityExists.
func (r records) isUnsavedPresent(ctx context.Context, backup BackupSource) (bool, error) {
	state, err := r.readState(ctx)
	if errors.Is(err, identitydomain.ErrNoIdentity) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	isBackedUp, err := backup.IsBackedUp(ctx, state)
	if err != nil {
		return false, err
	}
	if isBackedUp {
		return false, identitydomain.ErrIdentityExists
	}
	return true, nil
}

func (c restoreCompletion) startOverUnsaved(ctx context.Context, store *pendingStore, secret identitylib.RecoverySecret, mark restoreMark, replaced BackupSource) error {
	isPresent, err := c.records.isUnsavedPresent(ctx, replaced)
	if err != nil {
		return err
	}
	if err := c.start(ctx, store, secret, mark.text, mark.isUnmarkedConfirmed); err != nil {
		return err
	}
	if !isPresent {
		return nil
	}
	if err := c.records.keys.DeleteKey(ctx, keyName); err != nil && !isNoKey(err) {
		return errors.Join(err, store.discardLocked(ctx))
	}
	return c.records.chains.Delete(ctx)
}
