package vaultwire

import (
	"context"
	"encoding/hex"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

type transfers struct {
	downloads ports.DownloadEntries
	uploads   ports.UploadEntries
}

// SetTransfers gives the methods the unfinished downloads and uploads of the vaults.
func (v *VaultList) SetTransfers(downloads ports.DownloadEntries, uploads ports.UploadEntries) {
	v.moving = transfers{downloads: downloads, uploads: uploads}
}

func (v *VaultList) setProgress(ctx context.Context, id domain.VaultID, one *api.Vault) error {
	absent, err := v.deps.Host.GetAbsent(id).ListAbsentFiles(ctx)
	if err != nil {
		return err
	}
	records, err := v.deps.State.ReadRecords(ctx, id)
	if err != nil {
		return err
	}
	waiting, err := v.getWaitingPaths(ctx, id)
	if err != nil {
		return err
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
	one.Syncing = v.deps.Locker.IsLocked(id) || len(waiting) > 0
	one.TotalBytes = one.SyncedBytes + one.OnDemandBytes
	return nil
}

func getStoredSize(record transfer.FileRecord) uint64 {
	if record.BlobSize != 0 {
		return record.BlobSize
	}
	return uint64(max(record.Size, 0))
}

func (v *VaultList) getWaitingPaths(ctx context.Context, id domain.VaultID) (map[string]bool, error) {
	waiting := map[string]bool{}
	if v.moving.downloads != nil {
		entries, err := v.moving.downloads.ReadDownloads(ctx, id)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			waiting[entry.Path] = true
		}
	}
	if v.moving.uploads != nil {
		entries, err := v.moving.uploads.ReadUploads(ctx, id)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			waiting[entry.Path] = true
		}
	}
	return waiting, nil
}

func (v *VaultList) setCloudTotals(ctx context.Context, listed []api.Vault) {
	if v.deps.Cloud == nil {
		return
	}
	isSyncing := false
	for _, one := range listed {
		isSyncing = isSyncing || (one.Syncing && one.RemoteID != "")
	}
	if !isSyncing {
		return
	}
	rows, err := v.deps.Cloud.GetUsage(ctx)
	if err != nil {
		return
	}
	usage := make(map[string]uint64, len(rows))
	for _, row := range rows {
		usage[hex.EncodeToString(row.VaultID)] = row.UsedBytes
	}
	for i := range listed {
		if listed[i].Syncing && listed[i].RemoteID != "" {
			listed[i].TotalBytes = max(listed[i].TotalBytes, usage[listed[i].RemoteID])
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
