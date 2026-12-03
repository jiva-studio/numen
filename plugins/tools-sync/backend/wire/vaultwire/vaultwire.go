// Package vaultwire answers the methods of the settings view about the vaults of the installation and of the account:
// listing, connecting, previewing a connection, the status and the answer to the pause before many removals.
package vaultwire

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/api"
	domaintransfer "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/catalog"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/deletions"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/listvaults"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/preview"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/unlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/vaultstatus"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/sharewire"
)

const (
	keyNoIdentity = "no-identity"
	keyConflicts  = "conflicts"
)

// Vaults answers the methods about the vaults, as the three parts below.
type Vaults struct {
	*VaultList
	*Connections
	*Removals
}

// VaultList answers the methods about the state of the vaults of the installation.
type VaultList struct {
	listing listvaults.Deps
	list    *listvaults.ListVaults
	status  *vaultstatus.GetStatus
	resolve *deletions.ResolveDeletions
}

// Connections answers the methods about connecting a vault to a synced vault.
type Connections struct {
	deps    syncvault.Deps
	catalog catalog.Deps
	connect *catalog.ConnectVault
	heads   preview.Heads
}

// Removals answers the methods that end the sync of a vault or delete a synced vault.
type Removals struct {
	stop   *unlink.StopSync
	delete *catalog.DeleteCloudVault
}

// New returns the methods over the dependencies of a pass and the heads of a synced vault.
func New(deps syncvault.Deps, heads preview.Heads) *Vaults {
	catalogDeps := catalog.Deps{
		Catalog: deps.CatalogAccess, Format: deps.CatalogFormat, Chain: deps.Chain, Crypto: deps.Crypto, Identity: deps.Identity, Host: deps.Host, State: deps.State,
		Journals: deps.Restore.Mirror, Cloud: deps.Cloud, Challenges: deps.Challenges, Forget: deps.Forget, Health: deps.Health,
		Random: deps.Random, Locker: deps.Locker,
	}
	deleting := catalog.NewDeleteCloudVault(catalogDeps, share.NewCloseShares(sharewire.NewShareDeps(deps)))
	return &Vaults{
		VaultList:   newVaultList(deps),
		Connections: &Connections{deps: deps, catalog: catalogDeps, connect: catalog.NewConnectVault(catalogDeps), heads: heads},
		Removals: &Removals{
			stop:   unlink.NewStopSync(unlink.Deps{Links: deps.State, Forget: deps.Forget, Vaults: deps.Vaults, Cloud: deleting, Locker: deps.Locker}),
			delete: deleting,
		},
	}
}

func newVaultList(deps syncvault.Deps) *VaultList {
	listing := listvaults.Deps{
		Host: deps.Host, Links: deps.State, Records: deps.State, Statuses: deps.Progress, Crypto: deps.Crypto, Locker: deps.Locker, Cloud: deps.Cloud,
		Pending: nil, Downloads: nil, Uploads: nil,
	}
	return &VaultList{
		listing: listing, list: listvaults.NewListVaults(listing), resolve: nil,
		status: vaultstatus.NewGetStatus(vaultstatus.Deps{Identity: deps.Identity, Chain: deps.Chain, Host: deps.Host, Statuses: deps.Progress}),
	}
}

// SetDeletions gives the methods the answer to the pause before many removals.
func (v *VaultList) SetDeletions(pending ports.PausedStore, resolve *deletions.ResolveDeletions) {
	v.listing.Pending, v.resolve = pending, resolve
	v.list = listvaults.NewListVaults(v.listing)
}

// SetTransfers gives the methods the unfinished downloads and uploads of the vaults.
func (v *VaultList) SetTransfers(downloads ports.DownloadEntries, uploads ports.UploadEntries) {
	v.listing.Downloads, v.listing.Uploads = downloads, uploads
	v.list = listvaults.NewListVaults(v.listing)
}

// ListVaults lists every vault of the installation with its state.
func (v *VaultList) ListVaults(ctx context.Context, _ api.ListVaultsRequest) (api.ListVaultsResponse, error) {
	vaults, err := v.list.Execute(ctx)
	if err != nil {
		return api.ListVaultsResponse{Vaults: nil}, err
	}
	listed := make([]api.Vault, len(vaults))
	for i, one := range vaults {
		listed[i] = getAPIVault(one)
	}
	return api.ListVaultsResponse{Vaults: listed}, nil
}

func getAPIVault(one listvaults.Vault) api.Vault {
	lastSynced := ""
	if !one.LastSyncedAt.IsZero() {
		lastSynced = one.LastSyncedAt.UTC().Format(time.RFC3339)
	}
	var paused *api.PausedDeletions
	if one.Paused != nil {
		paused = &api.PausedDeletions{Count: one.Paused.Count, Tracked: one.Paused.Tracked, Direction: api.Direction(one.Paused.Direction)}
	}
	return api.Vault{
		ID: string(one.ID), Name: one.Name, Path: one.Path, State: api.State(one.State), LastSyncedAt: lastSynced, ConflictCount: one.ConflictCount,
		PausedDeletions: paused, RemoteID: one.RemoteID, Syncing: one.Syncing, SyncedBytes: one.SyncedBytes, TotalBytes: one.TotalBytes,
		PendingFiles: one.PendingFiles, OnDemandFiles: one.OnDemandFiles, OnDemandBytes: one.OnDemandBytes,
	}
}

// ResolveDeletions takes the answer of the person to the removals of a vault that wait for it.
func (v *VaultList) ResolveDeletions(ctx context.Context, request api.ResolveDeletionsRequest) (api.ResolveDeletionsResponse, error) {
	if v.resolve == nil {
		return api.ResolveDeletionsResponse{}, deletions.ErrNothingPending
	}
	_, err := v.resolve.Execute(ctx, domain.VaultID(request.VaultID), domaintransfer.Choice(request.Choice))
	return api.ResolveDeletionsResponse{}, err
}

// StopSyncingVault ends the sync of the vault on this device. Its files and its synced vault on the server stay.
func (v *Removals) StopSyncingVault(ctx context.Context, request api.StopSyncingVaultRequest) (api.StopSyncingVaultResponse, error) {
	return api.StopSyncingVaultResponse{}, v.stop.Execute(ctx, domain.VaultID(request.VaultID), request.DeleteCloudCopy)
}

// DeleteCloudVault deletes a synced vault of the account from the cloud. The files of the vaults that were synced stay.
func (v *Removals) DeleteCloudVault(ctx context.Context, request api.DeleteCloudVaultRequest) (api.DeleteCloudVaultResponse, error) {
	return api.DeleteCloudVaultResponse{}, v.delete.Execute(ctx, request.RemoteID)
}

// ListRemoteVaults lists the synced vaults of the account.
func (v *Connections) ListRemoteVaults(ctx context.Context, _ api.ListRemoteVaultsRequest) (api.ListRemoteVaultsResponse, error) {
	remote, err := catalog.NewListRemoteVaults(v.catalog).Execute(ctx)
	if err != nil {
		return api.ListRemoteVaultsResponse{Vaults: nil}, err
	}
	listed := make([]api.RemoteVault, len(remote))
	for i, one := range remote {
		listed[i] = api.RemoteVault{RemoteID: one.RemoteID, Name: one.Name, IsConnected: one.IsConnected, SizeBytes: one.SizeBytes}
	}
	return api.ListRemoteVaultsResponse{Vaults: listed}, nil
}

// ConnectVault connects a vault of the installation to a synced vault, or to a new one.
func (v *Connections) ConnectVault(ctx context.Context, request api.ConnectVaultRequest) (api.ConnectVaultResponse, error) {
	input := catalog.ConnectInput{VaultID: domain.VaultID(request.VaultID), Mode: 0, RemoteID: request.RemoteID}
	switch request.Mode {
	case api.ModeNew:
		input.Mode = catalog.ModeNew
	case api.ModeExisting:
		input.Mode = catalog.ModeExisting
	}
	if !vaultlink.IsRemoteID(request.RemoteID) {
		return api.ConnectVaultResponse{}, catalog.ErrUnknownRemoteVault
	}
	return api.ConnectVaultResponse{}, v.connect.Execute(ctx, input)
}

// GetConnectPreview counts the notes of a vault that have another text than the note at the same path of a synced vault.
func (v *Connections) GetConnectPreview(ctx context.Context, request api.PreviewConnectRequest) (api.PreviewConnectResponse, error) {
	if !vaultlink.IsRemoteID(request.RemoteID) {
		return api.PreviewConnectResponse{}, catalog.ErrUnknownRemoteVault
	}
	use := preview.NewPreviewConnect(preview.Deps{
		Heads: v.heads,
		Host:  v.deps.Host,
	})
	found, err := use.Execute(ctx, preview.Input{VaultID: domain.VaultID(request.VaultID), RemoteID: request.RemoteID})
	return api.PreviewConnectResponse{DifferCount: len(found.Differ)}, err
}

// GetStatus returns whether this device has an identity, whether the server answers and what warns.
func (v *VaultList) GetStatus(ctx context.Context, _ api.GetStatusRequest) (api.GetStatusResponse, error) {
	status, err := v.status.Execute(ctx)
	if err != nil {
		return api.GetStatusResponse{HasIdentity: true, IsReachable: false, Items: nil}, err
	}
	response := api.GetStatusResponse{HasIdentity: status.HasIdentity, IsReachable: status.IsReachable, Items: nil}
	if !status.HasIdentity {
		response.Items = append(response.Items, api.StatusItem{Key: keyNoIdentity, Text: "No identity on this device"})
	}
	if status.ConflictCount > 0 {
		response.Items = append(response.Items, api.StatusItem{Key: keyConflicts, Text: syncvault.GetConflictText(status.ConflictCount)})
	}
	return response, nil
}
