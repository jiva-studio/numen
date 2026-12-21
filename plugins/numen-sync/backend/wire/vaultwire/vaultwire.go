// Package vaultwire answers the methods of the settings view about the vaults of the installation and of the account:
// listing, connecting, previewing a connection, the status and the answer to the pause before many removals.
package vaultwire

import (
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/api"
	domaintransfer "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/catalog"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/deletions"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/listvaults"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/preview"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/report"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/unlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/vaultstatus"
)

const (
	keyConflicts    = "conflicts"
	keyNotSyncing   = "not-syncing"
	keyUpdatingKey  = "updating-key"
	textUpdatingKey = "Updating Sync key"
)

// Vaults answers the methods about the vaults, as the three parts below.
type Vaults struct {
	*VaultList
	*Connections
	*Removals
}

// VaultList answers the methods about the state of the vaults of the installation.
type VaultList struct {
	list    *listvaults.ListVaults
	status  *vaultstatus.GetStatus
	resolve *deletions.ResolveDeletions
	wake    Waker
}

// Connections answers the methods about connecting a vault to a synced vault. Each of them chooses Numen Sync on this device
// first, once SetChooser gave them the choice.
type Connections struct {
	list    *catalog.ListRemoteVaults
	connect *catalog.ConnectVault
	preview *preview.PreviewConnect
	choose  Chooser
	wake    Waker
}

// Chooser records that the person chose Numen Sync on this device.
type Chooser interface {
	Execute(ctx context.Context) error
}

// Waker asks the sync loop for a pass over a vault that neither the server nor its files name: one just connected, or one
// whose paused removals were answered.
type Waker interface {
	PassVault(vault domain.VaultID)
}

// Removals answers the methods that end the sync of a vault or delete a synced vault.
type Removals struct {
	stop       *unlink.StopSync
	delete     *catalog.DeleteCloudVault
	disconnect *unlink.Disconnect
}

// New returns the methods over the three parts.
func New(vaults *VaultList, connections *Connections, removals *Removals) *Vaults {
	return &Vaults{VaultList: vaults, Connections: connections, Removals: removals}
}

// NewVaultList returns the methods about the state of the vaults over the use cases they run. The answer to the pause
// before many removals comes with SetResolver.
func NewVaultList(list *listvaults.ListVaults, status *vaultstatus.GetStatus) *VaultList {
	return &VaultList{list: list, status: status, resolve: nil, wake: nil}
}

// NewConnections returns the methods about connecting a vault over the use cases they run.
func NewConnections(list *catalog.ListRemoteVaults, connect *catalog.ConnectVault, previewing *preview.PreviewConnect) *Connections {
	return &Connections{list: list, connect: connect, preview: previewing, choose: nil, wake: nil}
}

// NewRemovals returns the methods that end the sync of a vault or delete a synced vault over the use cases they run.
func NewRemovals(stop *unlink.StopSync, remove *catalog.DeleteCloudVault) *Removals {
	return &Removals{stop: stop, delete: remove, disconnect: nil}
}

// SetWaker gives the methods that connect a vault or answer its paused removals the loop they ask for a pass over it.
func (v *Vaults) SetWaker(wake Waker) { v.VaultList.wake, v.Connections.wake = wake, wake }

func passVault(wake Waker, vault domain.VaultID, err error) error {
	if err == nil && wake != nil {
		wake.PassVault(vault)
	}
	return err
}

// SetChooser gives the methods that connect a vault the choice of Numen Sync.
func (v *Connections) SetChooser(choose Chooser) { v.choose = choose }

func (v *Connections) chooseSync(ctx context.Context) error {
	if v.choose == nil {
		return nil
	}
	return v.choose.Execute(ctx)
}

// SetList gives the methods the use case that lists the vaults.
func (v *VaultList) SetList(list *listvaults.ListVaults) { v.list = list }

// SetResolver gives the methods the answer to the pause before many removals.
func (v *VaultList) SetResolver(resolve *deletions.ResolveDeletions) { v.resolve = resolve }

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
	if !one.Status.LastSyncedAt.IsZero() {
		lastSynced = one.Status.LastSyncedAt.UTC().Format(time.RFC3339)
	}
	var paused *api.PausedDeletions
	if one.Paused != nil {
		paused = &api.PausedDeletions{ID: one.Paused.ID, Count: one.Paused.Count, Tracked: one.Paused.Tracked, Direction: api.Direction(one.Paused.Direction)}
	}
	return api.Vault{
		ID: string(one.ID), Name: one.Name, Path: one.Path, State: api.State(one.State), LastSyncedAt: lastSynced, ConflictCount: one.Status.ConflictCount,
		PausedDeletions: paused, RemoteID: one.RemoteID, Syncing: one.Progress.Syncing, SyncedBytes: one.Progress.SyncedBytes, TotalBytes: one.Progress.TotalBytes,
		PendingFiles: one.Progress.PendingFiles, OnDemandFiles: one.Progress.OnDemandFiles, OnDemandBytes: one.Progress.OnDemandBytes, Problem: one.Problem,
	}
}

// ResolveDeletions takes the answer of the person to the removals of a vault that wait for it.
func (v *VaultList) ResolveDeletions(ctx context.Context, request api.ResolveDeletionsRequest) (api.ResolveDeletionsResponse, error) {
	if v.resolve == nil {
		return api.ResolveDeletionsResponse{}, deletions.ErrNothingPending
	}
	_, err := v.resolve.Execute(ctx, domain.VaultID(request.VaultID), request.PauseID, domaintransfer.Choice(request.Choice))
	return api.ResolveDeletionsResponse{}, passVault(v.wake, domain.VaultID(request.VaultID), err)
}

// StopSyncingVault ends the sync of the vault on this device. Its files and its synced vault on the server stay.
func (v *Removals) StopSyncingVault(ctx context.Context, request api.StopSyncingVaultRequest) (api.StopSyncingVaultResponse, error) {
	return api.StopSyncingVaultResponse{}, v.stop.Execute(ctx, domain.VaultID(request.VaultID), request.DeleteCloudCopy)
}

// DeleteCloudVault deletes a synced vault of the account from the cloud. The files of the vaults that were synced stay.
func (v *Removals) DeleteCloudVault(ctx context.Context, request api.DeleteCloudVaultRequest) (api.DeleteCloudVaultResponse, error) {
	return api.DeleteCloudVaultResponse{}, v.delete.Execute(ctx, request.RemoteID)
}

// ListRemoteVaults chooses Numen Sync on this device and lists the synced vaults of the account.
func (v *Connections) ListRemoteVaults(ctx context.Context, request api.ListRemoteVaultsRequest) (api.ListRemoteVaultsResponse, error) {
	if err := v.chooseSync(ctx); err != nil {
		return api.ListRemoteVaultsResponse{Vaults: nil}, err
	}
	return v.ReadRemoteVaults(ctx, request)
}

// ReadRemoteVaults lists the synced vaults of the account without choosing Numen Sync, for a list the person did not ask for:
// before the choice it returns session.ErrSyncNotChosen.
func (v *Connections) ReadRemoteVaults(ctx context.Context, _ api.ListRemoteVaultsRequest) (api.ListRemoteVaultsResponse, error) {
	remote, err := v.list.Execute(ctx)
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
	if err := v.chooseSync(ctx); err != nil {
		return api.ConnectVaultResponse{}, err
	}
	return api.ConnectVaultResponse{}, passVault(v.wake, input.VaultID, v.connect.Execute(ctx, input))
}

// GetConnectPreview counts the notes of a vault that have another text than the note at the same path of a synced vault.
func (v *Connections) GetConnectPreview(ctx context.Context, request api.PreviewConnectRequest) (api.PreviewConnectResponse, error) {
	if !vaultlink.IsRemoteID(request.RemoteID) {
		return api.PreviewConnectResponse{}, catalog.ErrUnknownRemoteVault
	}
	if err := v.chooseSync(ctx); err != nil {
		return api.PreviewConnectResponse{}, err
	}
	found, err := v.preview.Execute(ctx, preview.Input{VaultID: domain.VaultID(request.VaultID), RemoteID: request.RemoteID})
	return api.PreviewConnectResponse{DifferCount: len(found.Differ)}, err
}

// GetStatus returns whether this device has an identity, whether the person chose Numen Sync on it, whether the server
// answers and what warns. A device with no identity gets no item.
func (v *VaultList) GetStatus(ctx context.Context, _ api.GetStatusRequest) (api.GetStatusResponse, error) {
	status, err := v.status.Execute(ctx)
	if err != nil {
		return api.GetStatusResponse{HasIdentity: true, IsSyncChosen: false, IsReachable: false, Items: nil, SubscriptionChanges: 0, CatalogChanges: 0}, err
	}
	response := api.GetStatusResponse{HasIdentity: status.HasIdentity, IsSyncChosen: status.IsChosen, IsReachable: status.IsReachable, Items: []api.StatusItem{},
		SubscriptionChanges: status.SubscriptionChanges, CatalogChanges: status.CatalogChanges}
	if status.Error != "" {
		response.Items = append(response.Items, api.StatusItem{Key: keyNotSyncing, Text: status.Error})
	}
	if status.ConflictCount > 0 {
		response.Items = append(response.Items, api.StatusItem{Key: keyConflicts, Text: report.GetConflictText(status.ConflictCount)})
	}
	if status.IsKeyPending {
		response.Items = append(response.Items, api.StatusItem{Key: keyUpdatingKey, Text: textUpdatingKey})
	}
	return response, nil
}

// errNoDisconnect means the backend was built without the use case that disconnects a vault.
var errNoDisconnect = errors.New("this backend does not disconnect vaults")

// SetDisconnect gives the methods the use case that ends the sync of a vault whose changes all reached the server.
func (v *Removals) SetDisconnect(disconnect *unlink.Disconnect) { v.disconnect = disconnect }

// DisconnectVault ends the sync of the vault on this device when the server holds every change of it. Nothing is sent.
func (v *Removals) DisconnectVault(ctx context.Context, id domain.VaultID) error {
	if v.disconnect == nil {
		return errNoDisconnect
	}
	return v.disconnect.Execute(ctx, id)
}
