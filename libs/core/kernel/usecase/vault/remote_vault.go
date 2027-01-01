package vault

import (
	"context"
	"errors"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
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

// Execute returns the remote vaults. An absent or disabled provider offers an empty list.
// A failed listing returns its error, including the reason of a provider refusal.
func (u *ListRemoteVaults) Execute(ctx context.Context) ([]vaultdomain.RemoteVault, error) {
	listed, err := u.provider.ListRemoteVaults(ctx)
	if err == nil && listed != nil {
		return listed, nil
	}
	if unavailable, ok := errors.AsType[*plugindomain.UnavailableError](err); ok {
		switch unavailable.Reason {
		case plugindomain.NotInstalled, plugindomain.Disabled, plugindomain.RequirementUnmet, plugindomain.WithoutBackend:
			return []vaultdomain.RemoteVault{}, nil
		case plugindomain.Failed, plugindomain.NotStarted:
			return []vaultdomain.RemoteVault{}, err
		}
	}
	if refused, ok := errors.AsType[vaultdomain.RemoteListRefusedError](err); ok {
		return []vaultdomain.RemoteVault{}, refused
	}
	return []vaultdomain.RemoteVault{}, err
}
