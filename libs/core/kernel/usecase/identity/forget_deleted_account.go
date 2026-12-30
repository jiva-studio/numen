package identity

import (
	"context"
	"fmt"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
)

// ForgetDeletedAccount forgets the length of the longest chain this device held of an account that the server deleted, so that the
// shorter chain of a new account of the same root is accepted.
type ForgetDeletedAccount struct{ records records }

// NewForgetDeletedAccount returns the use case that forgets the chain length of a deleted account.
func NewForgetDeletedAccount(d Deps) *ForgetDeletedAccount {
	return &ForgetDeletedAccount{records: d.records}
}

// Execute forgets the chain length when fingerprint is the one of the account of this device, and changes nothing for another one.
// The identity and its chain stay. A device with no identity is ErrNoIdentity.
func (u *ForgetDeletedAccount) Execute(ctx context.Context, fingerprint string) error {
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
	if err := u.records.keys.DeleteKey(ctx, getHighWaterName(fingerprint)); err != nil && !isNoKey(err) {
		return fmt.Errorf("%w: forget the chain length: %w", identitydomain.ErrKeyStore, err)
	}
	return nil
}
