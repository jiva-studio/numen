package vault

import (
	"context"
	"errors"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// RemoteVaultProvider is the plugin that keeps vaults remotely.
type RemoteVaultProvider interface {
	// ListRemoteVaults lists the remote vaults the provider offers this device.
	ListRemoteVaults(ctx context.Context) ([]vaultdomain.RemoteVault, error)
	// ConnectRemoteVault connects the remote vault to the registered vault with the id and returns once
	// the connection is made.
	ConnectRemoteVault(ctx context.Context, remoteID string, vaultID domain.VaultID) error
	// DisconnectRemoteVault ends the connection of the vault with the id to its remote vault once the remote vault
	// holds every note of it, and refuses it otherwise.
	DisconnectRemoteVault(ctx context.Context, vaultID domain.VaultID) error
}

// ListRemoteVaults lists the vaults the remote vault provider offers.
type ListRemoteVaults struct{ provider RemoteVaultProvider }

func NewListRemoteVaults(provider RemoteVaultProvider) *ListRemoteVaults {
	return &ListRemoteVaults{provider: provider}
}

// Execute returns the remote vaults. No provider, a provider that is off and a provider that fails give an
// empty list: a remote vault is an offer, and none to offer is not a failure. A provider that refuses to list
// gives an empty list and its vaultdomain.RemoteListRefusedError, so the reason can be shown.
func (u *ListRemoteVaults) Execute(ctx context.Context) ([]vaultdomain.RemoteVault, error) {
	listed, err := u.provider.ListRemoteVaults(ctx)
	if err != nil || listed == nil {
		return []vaultdomain.RemoteVault{}, getRefusal(err)
	}
	return listed, nil
}

func getRefusal(err error) error {
	if refused, ok := errors.AsType[vaultdomain.RemoteListRefusedError](err); ok {
		return refused
	}
	return nil
}
