// Package listvaults lists the vaults of the installation with their state: whether each is connected, a copy or
// received, when it last synced, and how much of it is synced, waiting or kept on the server.
package listvaults

import (
	"context"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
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

// PausedRemovals is the removals of a vault that wait for an answer.
type PausedRemovals struct {
	Count     int
	Tracked   int
	Direction transfer.Direction
}

// Vault is a vault of the installation with its state. Status.LastSyncedAt is zero when it never synced.
type Vault struct {
	ID       domain.VaultID
	Name     string
	Path     string
	State    State
	RemoteID string
	Status   ports.Status
	Paused   *PausedRemovals
	Progress transfer.Progress
}

// Deps are what the list reads. Pending, Downloads, Uploads and Cloud may be nil.
type Deps struct {
	Host      ports.Host
	Links     ports.Links
	Records   ports.Records
	Statuses  ports.Statuses
	Crypto    ports.Crypto
	Locker    ports.VaultLocker
	Cloud     ports.CloudVaults
	Pending   ports.PausedStore
	Downloads ports.DownloadEntries
	Uploads   ports.UploadEntries
}

// ListVaults lists every vault of the installation with its state.
type ListVaults struct{ deps Deps }

// NewListVaults returns the use case over the dependencies.
func NewListVaults(deps Deps) *ListVaults { return &ListVaults{deps: deps} }

// Execute returns the vaults ordered by name, then by id. Of vaults linked to one synced vault only the first is
// connected and the others are copies. A vault whose key this identity cannot open is not connected.
func (u *ListVaults) Execute(ctx context.Context) ([]Vault, error) {
	vaults, err := u.deps.Host.GetVaults(ctx)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(vaults, func(a, c domain.Vault) int {
		return strings.Compare(a.Name+"\x00"+string(a.ID), c.Name+"\x00"+string(c.ID))
	})
	listed := make([]Vault, 0, len(vaults))
	holders := map[string]bool{}
	for _, vault := range vaults {
		one, err := u.getVault(ctx, vault, holders)
		if err != nil {
			return nil, err
		}
		listed = append(listed, one)
	}
	u.setCloudTotals(ctx, listed)
	return listed, nil
}

func (u *ListVaults) getVault(ctx context.Context, vault domain.Vault, holders map[string]bool) (Vault, error) {
	one := Vault{
		ID: vault.ID, Name: vault.Name, Path: vault.Path, State: StateNotConnected, RemoteID: "", Status: ports.Status{LastSyncedAt: time.Time{}, ConflictCount: 0},
		Paused: nil, Progress: newProgress(),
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
	if err != nil || state == nil {
		return nil, err
	}
	return &PausedRemovals{Count: len(state.Files), Tracked: state.Tracked, Direction: state.Direction}, nil
}

func newProgress() transfer.Progress {
	return transfer.Progress{Syncing: false, SyncedBytes: 0, TotalBytes: 0, PendingFiles: 0, OnDemandFiles: 0, OnDemandBytes: 0}
}

func (u *ListVaults) getProgress(ctx context.Context, id domain.VaultID) (transfer.Progress, error) {
	one := newProgress()
	absent, err := u.deps.Host.GetAbsent(id).ListAbsentFiles(ctx)
	if err != nil {
		return one, err
	}
	records, err := u.deps.Records.ReadRecords(ctx, id)
	if err != nil {
		return one, err
	}
	waiting, err := u.getWaitingPaths(ctx, id)
	if err != nil {
		return one, err
	}
	confirmed := getConfirmedPaths(records)
	onDemand := map[string]bool{}
	unconfirmed := 0
	for _, file := range absent {
		if !confirmed[file.Path] {
			if !waiting[file.Path] {
				unconfirmed++
			}
			continue
		}
		onDemand[file.Path] = true
		one.OnDemandBytes += uint64(max(file.Size, 0))
		if !waiting[file.Path] {
			one.OnDemandFiles++
		}
	}
	for _, record := range records {
		if !onDemand[record.Path] {
			one.SyncedBytes += getStoredSize(record)
		}
	}
	one.PendingFiles = len(waiting) + unconfirmed
	one.Syncing = u.deps.Locker.IsLocked(id) || len(waiting) > 0
	one.TotalBytes = one.SyncedBytes + one.OnDemandBytes
	return one, nil
}

func getStoredSize(record transfer.FileRecord) uint64 {
	if record.BlobSize != 0 {
		return record.BlobSize
	}
	return uint64(max(record.Size, 0))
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

func (u *ListVaults) setCloudTotals(ctx context.Context, listed []Vault) {
	if u.deps.Cloud == nil {
		return
	}
	isSyncing := false
	for _, one := range listed {
		isSyncing = isSyncing || (one.Progress.Syncing && one.RemoteID != "")
	}
	if !isSyncing {
		return
	}
	rows, err := u.deps.Cloud.GetUsage(ctx)
	if err != nil {
		return
	}
	usage := make(map[string]uint64, len(rows))
	for _, row := range rows {
		usage[hex.EncodeToString(row.VaultID)] = row.UsedBytes
	}
	for i := range listed {
		if listed[i].Progress.Syncing && listed[i].RemoteID != "" {
			listed[i].Progress.TotalBytes = max(listed[i].Progress.TotalBytes, usage[listed[i].RemoteID])
		}
	}
}

func getConfirmedPaths(records []transfer.FileRecord) map[string]bool {
	confirmed := make(map[string]bool, len(records))
	for _, record := range records {
		if len(record.HeadRev) > 0 {
			confirmed[record.Path] = true
		}
	}
	return confirmed
}
