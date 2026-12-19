package identity

import (
	"context"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
)

// AccountSetup is what a plugin with the identity permission may ask to set up the identity of this device: its
// creation where there is none, and the restore of an identity that waits for the chain of the server. It reads the
// stores of the Account it is made from when a call is made.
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

// GetPendingRestore returns the public keys of the pending restore.
func (s *AccountSetup) GetPendingRestore(ctx context.Context) (identitydomain.PendingRestore, error) {
	deps, err := s.stores.open()
	if err != nil {
		return identitydomain.PendingRestore{}, err
	}
	return NewGetPendingRestore(deps).Execute(ctx)
}

// SignAsRecovery signs the message with the recovery key of the pending restore.
func (s *AccountSetup) SignAsRecovery(ctx context.Context, pluginID string, message []byte) ([]byte, error) {
	deps, err := s.stores.open()
	if err != nil {
		return nil, err
	}
	return NewSignAsRecovery(deps).Execute(ctx, pluginID, message)
}

// CompleteRestore completes the pending restore with the chain of the server, or with none.
func (s *AccountSetup) CompleteRestore(ctx context.Context, pluginID string, chain []byte) error {
	deps, err := s.stores.open()
	if err != nil {
		return err
	}
	return NewCompleteRestore(deps).Execute(ctx, pluginID, chain)
}
