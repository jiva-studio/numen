package service

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/vaultprovider"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/providerwire"
)

// vaultProvider serves the cloud vaults of the account to the core as the vault provider.
type vaultProvider struct{ runtime *runtime }

func newVaultProvider(r *runtime) vaultProvider { return vaultProvider{runtime: r} }

// ListRemoteVaults returns the cloud vaults of the account. No configured server, no identity and no choice of
// Numen Sync give an empty list. A temporarily unreachable server reports an unavailable listing.
func (p vaultProvider) ListRemoteVaults(ctx context.Context) ([]vaultprovider.RemoteVault, error) {
	backend, err := p.runtime.getBackend()
	if errors.Is(err, errNotConfigured) {
		return []vaultprovider.RemoteVault{}, nil
	}
	if err != nil {
		return nil, err
	}
	return backend.cloudVaults.List(ctx, providerwire.CatalogSources{
		Identity: backend.catalogs.Log.Identity, Status: backend.listing.Status,
		Vaults: backend.Vaults, Failures: p.runtime.failures,
	})
}

// ConnectRemoteVault connects the empty local vault to the cloud vault and starts the download, as the command to get a vault from the cloud does.
func (p vaultProvider) ConnectRemoteVault(ctx context.Context, remoteID string, vaultID domain.VaultID) error {
	_, err := handle(ctx, p.runtime, api.MethodConnectVault, func(b *Backend) (api.ConnectVaultResponse, error) {
		return b.Vaults.ConnectVault(ctx, api.ConnectVaultRequest{VaultID: string(vaultID), Mode: api.ModeExisting, RemoteID: remoteID})
	})
	return providerwire.NewActionError(err)
}

// operationDisconnect names the disconnection of a vault in the log of the failures.
const operationDisconnect = "DisconnectRemoteVault"

// DisconnectRemoteVault ends the sync of the vault on this device when the cloud holds every change of it. It sends
// nothing: a change that did not reach the cloud refuses it, and the vault stays connected.
func (p vaultProvider) DisconnectRemoteVault(ctx context.Context, vaultID domain.VaultID) error {
	_, err := handle(ctx, p.runtime, operationDisconnect, func(b *Backend) (struct{}, error) {
		return struct{}{}, b.Vaults.DisconnectVault(ctx, vaultID)
	})
	return providerwire.NewActionError(err)
}
