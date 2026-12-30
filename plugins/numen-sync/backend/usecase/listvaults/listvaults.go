// Package listvaults lists the vaults of the installation with their state: whether each is connected, a copy or
// received, the phase of its sync, when it last synced, and how much of it is synced, waiting or kept on the server.
package listvaults

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/syncphase"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// State is how a vault relates to a synced vault.
type State string

const (
	// StateNotConnected is a vault with no link, or whose key this identity cannot open.
	StateNotConnected State = "notConnected"
	// StateConnected is a vault tied to a synced vault.
	StateConnected State = "connected"
	// StateCopy is a vault whose folder is a copy of a connected vault.
	StateCopy State = "copy"
	// StateReceived is a vault that holds a folder another person shares.
	StateReceived State = "received"
)

// PausedRemovals is the removals of a vault that wait for an answer. ID names the pause an answer is given for.
type PausedRemovals struct {
	ID        string
	Count     int
	Tracked   int
	Direction transfer.Direction
}

// Vault is a vault of the installation, Local, with its state. LastSyncedAt is zero when it never synced. Problem is why
// the state of the vault could not be read; nil when it was read. Failure is why its last pass failed.
type Vault struct {
	Local    domain.Vault
	State    State
	Phase    syncphase.Phase
	RemoteID string
	Paused   *PausedRemovals
	Status   ports.Status
	Progress transfer.Progress
	Problem  error
	Failure  Failure
}

// Failure is why a pass failed, Text as a key of the locale files with its Params; empty when the pass did not fail.
type Failure struct {
	Text   string
	Params map[string]string
}

func (v *Vault) isSynced() bool {
	return v.State == StateConnected || v.State == StateReceived || v.Problem != nil
}

func (v *Vault) isInOverallPhase() bool { return v.State == StateConnected || v.Problem != nil }

func (v *Vault) getFacts() syncphase.Vault {
	return syncphase.Vault{
		IsKeyPending: v.Status.IsKeyPending, IsPaused: v.Paused != nil,
		NeedsAttention: v.Status.ConflictCount > 0 || v.Problem != nil, IsSyncing: v.Progress.Syncing,
	}
}

// DeviceVaults is the state of the sync of this device and its vaults. Phase is the one phase of its connected vaults and
// of those whose state could not be read.
type DeviceVaults struct {
	Device syncphase.Device
	Phase  syncphase.Phase
	Vaults []Vault
}

// Status reads the state of the sync of this device.
type Status interface {
	Execute(ctx context.Context) (syncphase.Device, error)
}

// Failures tells why the last pass over a vault failed, empty when it did not.
type Failures interface {
	GetFailure(id domain.VaultID) (text string, params map[string]string)
}

// Deps are what the list reads. Pending, Downloads, Uploads, Transfers and Failures may be nil.
type Deps struct {
	Status    Status
	Host      ports.Host
	Links     ports.Links
	Records   ports.Records
	Statuses  ports.Statuses
	Crypto    ports.Crypto
	Pending   ports.PausedStore
	Downloads ports.DownloadEntries
	Uploads   ports.UploadEntries
	Transfers ports.TransferProgress
	Failures  Failures
}

// ListVaults lists every vault of the installation with its state.
type ListVaults struct{ deps Deps }

// NewListVaults returns the use case over the dependencies.
func NewListVaults(deps Deps) *ListVaults { return &ListVaults{deps: deps} }

// Execute returns the state of the device with its vaults, none on a device without identity. The vaults are ordered by
// name, then by id. Of vaults linked to one synced vault only the first is connected and the others are copies. A vault
// whose key this identity cannot open is not connected. A vault whose state cannot be read is listed with the problem, and
// the others as they are. The state of the device is part of each phase.
func (u *ListVaults) Execute(ctx context.Context) (DeviceVaults, error) {
	device, err := u.deps.Status.Execute(ctx)
	if err != nil {
		return DeviceVaults{}, err
	}
	if !device.HasIdentity {
		return DeviceVaults{Device: device, Phase: syncphase.None, Vaults: nil}, nil
	}
	vaults, err := u.deps.Host.GetVaults(ctx)
	if err != nil {
		return DeviceVaults{}, err
	}
	slices.SortStableFunc(vaults, func(a, c domain.Vault) int {
		return strings.Compare(a.Name+"\x00"+string(a.ID), c.Name+"\x00"+string(c.ID))
	})
	listed := make([]Vault, 0, len(vaults))
	facts := make([]syncphase.Vault, 0, len(vaults))
	holders := map[string]bool{}
	for _, vault := range vaults {
		one, err := u.getVault(ctx, vault, holders)
		if err != nil {
			if ctx.Err() != nil {
				return DeviceVaults{}, err
			}
			one.Problem = err
		}
		if one.isSynced() {
			one.Phase = syncphase.GetPhase(device, one.getFacts())
		}
		if one.isInOverallPhase() {
			facts = append(facts, one.getFacts())
		}
		listed = append(listed, one)
	}
	return DeviceVaults{Device: device, Phase: syncphase.GetPhase(device, facts...), Vaults: listed}, nil
}

func (u *ListVaults) getVault(ctx context.Context, vault domain.Vault, holders map[string]bool) (Vault, error) {
	one := Vault{
		Local: vault, State: StateNotConnected, Phase: syncphase.None, RemoteID: "", Paused: nil,
		Status:   ports.Status{LastSyncedAt: time.Time{}, ConflictCount: 0, IsKeyPending: false},
		Progress: transfer.NewProgress(nil, nil, nil, false), Problem: nil,
		Failure: Failure{Text: "", Params: nil},
	}
	link, err := u.deps.Links.ReadLink(ctx, vault.ID)
	if errors.Is(err, vaultlink.ErrNotConnected) {
		return one, nil
	}
	if err != nil {
		return one, err
	}
	switch {
	case link.Kind == vaultlink.KindReceived:
		one.State = StateReceived
	case holders[link.RemoteVaultID]:
		one.State = StateCopy
		return one, nil
	default:
		if isForeign, keyErr := ports.IsKeyForeign(ctx, u.deps.Crypto, link); keyErr == nil && isForeign {
			return one, nil
		}
		holders[link.RemoteVaultID] = true
		one.State = StateConnected
		one.RemoteID = link.RemoteVaultID
	}
	if u.deps.Failures != nil {
		one.Failure.Text, one.Failure.Params = u.deps.Failures.GetFailure(vault.ID)
	}
	status, err := u.deps.Statuses.ReadStatus(ctx, vault.ID)
	if err != nil {
		return one, err
	}
	one.Status = status
	if one.Progress, err = u.getProgress(ctx, vault.ID); err != nil {
		return one, err
	}
	one.Paused, err = u.getPausedRemovals(ctx, vault.ID)
	return one, err
}

func (u *ListVaults) getPausedRemovals(ctx context.Context, id domain.VaultID) (*PausedRemovals, error) {
	if u.deps.Pending == nil {
		return nil, nil
	}
	state, err := u.deps.Pending.ReadPending(ctx, id)
	if err != nil || state == nil || state.Answer != nil {
		return nil, err
	}
	return &PausedRemovals{ID: state.ID, Count: len(state.Files), Tracked: state.Tracked, Direction: state.Direction}, nil
}

func (u *ListVaults) getProgress(ctx context.Context, id domain.VaultID) (transfer.Progress, error) {
	listed, err := u.deps.Host.GetAbsent(id).ListAbsentFiles(ctx)
	if err != nil {
		return transfer.Progress{}, err
	}
	records, err := u.deps.Records.ReadRecords(ctx, id)
	if err != nil {
		return transfer.Progress{}, err
	}
	waiting, err := u.getWaitingPaths(ctx, id)
	if err != nil {
		return transfer.Progress{}, err
	}
	absent := make(map[string]int64, len(listed))
	for _, file := range listed {
		absent[file.Path] = file.Size
	}
	moved, pending := u.getMovedBytes(id)
	one := transfer.NewProgress(records, absent, waiting, moved < pending)
	if pending > 0 {
		one.SyncedBytes, one.TotalBytes = checkedint.ClampInt64ToUint64(moved), checkedint.ClampInt64ToUint64(pending)+one.OnDemandBytes
	}
	return one, nil
}

func (u *ListVaults) getMovedBytes(id domain.VaultID) (moved, pending int64) {
	if u.deps.Transfers == nil {
		return 0, 0
	}
	return u.deps.Transfers.GetMovedBytes(id)
}

func (u *ListVaults) getWaitingPaths(ctx context.Context, id domain.VaultID) (map[string]bool, error) {
	waiting := map[string]bool{}
	if u.deps.Downloads != nil {
		entries, err := u.deps.Downloads.ReadDownloads(ctx, id)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			waiting[entry.Path] = true
		}
	}
	if u.deps.Uploads != nil {
		entries, err := u.deps.Uploads.ReadUploads(ctx, id)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			waiting[entry.Path] = true
		}
	}
	return waiting, nil
}
