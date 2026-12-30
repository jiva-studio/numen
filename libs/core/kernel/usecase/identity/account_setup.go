package identity

import (
	"context"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
)

// AccountSetup is what a plugin with the identity permission may ask to set up the identity of this device: its
// creation where there is none, the join of a restored identity to a chain of its root, and what the core forgets of an
// account the server deleted. It reads the stores of the Account it is made from when a call is made.
type AccountSetup struct {
	stores accountStores
}

// NewAccountSetup returns the setup of the identity over the stores of account.
func NewAccountSetup(account *Account) *AccountSetup { return &AccountSetup{stores: account.stores} }

// GetOrCreateIdentity returns what is public of the identity of this device, creating the identity without showing its
// words where there is none (GetOrCreateIdentity).
func (s *AccountSetup) GetOrCreateIdentity(ctx context.Context) (identitydomain.Public, error) {
	deps, err := s.stores.open()
	if err != nil {
		return identitydomain.Public{}, err
	}
	if _, err := NewGetOrCreateIdentity(deps).Execute(ctx); err != nil {
		return identitydomain.Public{}, err
	}
	return NewGetPublicIdentity(deps).Execute(ctx)
}

// GetPendingRestore returns the public keys of the pending join of a restored identity.
func (s *AccountSetup) GetPendingRestore(ctx context.Context) (identitydomain.PendingRestore, error) {
	deps, err := s.stores.open()
	if err != nil {
		return identitydomain.PendingRestore{}, err
	}
	return NewGetPendingRestore(deps).Execute(ctx)
}

// SignAsRecovery signs the message with the recovery key of a restored identity whose join is pending.
func (s *AccountSetup) SignAsRecovery(ctx context.Context, pluginID string, message []byte) ([]byte, error) {
	deps, err := s.stores.open()
	if err != nil {
		return nil, err
	}
	return NewSignAsRecovery(deps).Execute(ctx, pluginID, message)
}

// CompleteRestore joins the restored identity to the chain read for its root, or keeps it as it is when none exists.
func (s *AccountSetup) CompleteRestore(ctx context.Context, pluginID string, chain []byte) error {
	deps, err := s.stores.open()
	if err != nil {
		return err
	}
	return NewCompleteRestore(deps).Execute(ctx, pluginID, chain)
}

// PutAccountDeleted forgets the chain length and the chain mark kept of the account of the fingerprint (ForgetDeletedAccount).
func (s *AccountSetup) PutAccountDeleted(ctx context.Context, fingerprint string) error {
	deps, err := s.stores.open()
	if err != nil {
		return err
	}
	return NewForgetDeletedAccount(deps).Execute(ctx, fingerprint)
}
