package identity

import (
	"context"
	"errors"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
)

func (c restoreCompletion) deleteUnsaved(ctx context.Context, backup BackupSource) error {
	release, err := c.gate.acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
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
	if err := c.records.keys.DeleteKey(ctx, keyName); err != nil && !isNoKey(err) {
		return err
	}
	return c.records.chains.Delete(ctx)
}
