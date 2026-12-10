// Package listvaults lists the vaults of the installation with their state: whether each is connected, a copy or
// received, when it last synced, and how much of it is synced, waiting or kept on the server.
package listvaults

import (
	"context"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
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

// PausedRemovals is the removals of a vault that wait for an answer. ID names the pause an answer is given for.
type PausedRemovals struct {
	ID        string
	Count     int
	Tracked   int
	Direction transfer.Direction
}

// Vault is a vault of the installation with its state. LastSyncedAt is zero when it never synced. Problem is why the
// state of the vault could not be read; empty when it was read.
type Vault struct {
	ID       domain.VaultID
	Name     string
	Path     string
	State    State
	RemoteID string
	Paused   *PausedRemovals
	Status   ports.Status
	Progress transfer.Progress
	Problem  string
}

// Deps are what the list reads. Pending, Downloads, Uploads, Cloud, Sent and Clock may be nil; without Clock the usage of
// the server is read at each list.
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
	Sent      ports.SendProgress
	Clock     ports.Clock
}

// usageMaxAge is how long the usage of the server read for a list serves the next lists; the status stream lists every
// second.
const usageMaxAge = 10 * time.Second

// ListVaults lists every vault of the installation with its state.
type ListVaults struct {
	deps    Deps
	mu      sync.Mutex
	usage   map[string]uint64
	usageAt time.Time
}

// NewListVaults returns the use case over the dependencies.
func NewListVaults(deps Deps) *ListVaults {
	return &ListVaults{deps: deps, mu: sync.Mutex{}, usage: nil, usageAt: time.Time{}}
}

// Execute returns the vaults ordered by name, then by id. Of vaults linked to one synced vault only the first is
// connected and the others are copies. A vault whose key this identity cannot open is not connected. A vault whose
// state cannot be read is listed with the problem, and the others as they are.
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
			if ctx.Err() != nil {
				return nil, err
			}
			one.Problem = err.Error()
		}
		listed = append(listed, one)
	}
	u.setCloudTotals(ctx, listed)
	return listed, nil
}

func (u *ListVaults) getVault(ctx context.Context, vault domain.Vault, holders map[string]bool) (Vault, error) {
	one := Vault{
		ID: vault.ID, Name: vault.Name, Path: vault.Path, State: StateNotConnected, RemoteID: "", Paused: nil,
		Status:   ports.Status{LastSyncedAt: time.Time{}, ConflictCount: 0},
		Progress: transfer.NewProgress(nil, nil, nil, false), Problem: "",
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
	one := transfer.NewProgress(records, absent, waiting, u.deps.Locker.IsLocked(id))
	if sent, pending := u.getSentBytes(id); pending > 0 {
		one.SyncedBytes, one.TotalBytes = checkedint.ClampInt64ToUint64(sent), checkedint.ClampInt64ToUint64(pending)+one.OnDemandBytes
	}
	return one, nil
}

func (u *ListVaults) getSentBytes(id domain.VaultID) (sent, pending int64) {
	if u.deps.Sent == nil {
		return 0, 0
	}
	return u.deps.Sent.GetSentBytes(id)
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
	usage, err := u.getUsage(ctx)
	if err != nil {
		return
	}
	for i := range listed {
		if _, pending := u.getSentBytes(listed[i].ID); listed[i].Progress.Syncing && listed[i].RemoteID != "" && pending == 0 {
			listed[i].Progress.TotalBytes = max(listed[i].Progress.TotalBytes, usage[listed[i].RemoteID])
		}
	}
}

func (u *ListVaults) getUsage(ctx context.Context) (map[string]uint64, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	var now time.Time
	if u.deps.Clock != nil {
		now = u.deps.Clock.Now()
		if u.usage != nil && now.Sub(u.usageAt) < usageMaxAge {
			return u.usage, nil
		}
	}
	rows, err := u.deps.Cloud.GetUsage(ctx)
	if err != nil {
		return nil, err
	}
	usage := make(map[string]uint64, len(rows))
	for _, row := range rows {
		usage[hex.EncodeToString(row.VaultID)] = row.UsedBytes
	}
	u.usage, u.usageAt = usage, now
	return usage, nil
}
