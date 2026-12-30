package identity

import (
	"context"
	"fmt"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/keyentry"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

// ForgetDeletedAccount forgets the length of the longest chain this device held of an account that the server deleted, and the chain
// mark a pending restore names of it, so that the shorter chain of a new account of the same root, or no chain, is accepted.
type ForgetDeletedAccount struct {
	records  records
	restores restoreHold
}

// NewForgetDeletedAccount returns the use case that forgets the chain length and the chain mark of a deleted account.
func NewForgetDeletedAccount(d Deps) *ForgetDeletedAccount {
	return &ForgetDeletedAccount{records: d.records, restores: d.progress.restores}
}

// Execute forgets the chain length and the mark of the pending restore when fingerprint is the one of the account of this device, and
// changes nothing for another one. The identity, its chain and the pending restore stay. A device with no identity is ErrNoIdentity.
func (u *ForgetDeletedAccount) Execute(ctx context.Context, fingerprint string) error {
	store, releaseRestores := u.restores.hold(ctx)
	defer releaseRestores()
	release, err := u.records.gate.acquire(ctx)
	if err != nil {
		return fmt.Errorf("wait for the write of the identity: %w", err)
	}
	defer release()
	state, err := u.records.readState(ctx)
	if err != nil {
		return err
	}
	if state.Chain.Root().Fingerprint().String() != fingerprint {
		return nil
	}
	if err := u.forgetMark(ctx, store.current, fingerprint); err != nil {
		return err
	}
	if err := u.records.keys.DeleteKey(ctx, getHighWaterName(fingerprint)); err != nil && !isNoKey(err) {
		return fmt.Errorf("%w: forget the chain length: %w", identitydomain.ErrKeyStore, err)
	}
	return nil
}

func (u *ForgetDeletedAccount) forgetMark(ctx context.Context, restore *pendingRestore, fingerprint string) error {
	if restore == nil || restore.mark.IsZero() || restore.recovery.Public().Fingerprint().String() != fingerprint {
		return nil
	}
	unmarked := identitylib.PendingRestore{Secret: restore.secret, Device: restore.device, Mark: identitylib.Mark{}}
	if err := u.records.keys.SetKey(ctx, keyentry.PendingRestore, encodePendingRestore(unmarked)); err != nil {
		return fmt.Errorf("%w: forget the chain mark: %w", identitydomain.ErrKeyStore, err)
	}
	restore.mark = unmarked.Mark
	return nil
}
