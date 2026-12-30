package localchanges

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

func (u *ScanLocalChanges) listMissingFiles(ctx context.Context, in transfer.ScanInput, seen map[string]note.FileSnapshot) error {
	missing, err := findMissingRecords(ctx, u.deps.Host.GetFiles(in.VaultID), in.Records, seen)
	if err != nil || len(missing) == 0 {
		return err
	}
	pausedPaths, err := u.getPausedPaths(ctx, in.VaultID)
	if err != nil {
		return err
	}
	var entries []host.AbsentFile
	for _, record := range missing {
		if !pausedPaths[record.Path] {
			entries = append(entries, host.AbsentFile{Path: record.Path, Size: record.Size, ModTime: time.Unix(0, record.ModifiedAt), Hash: record.BaseHash})
		}
	}
	if len(entries) == 0 {
		return nil
	}
	if err := u.deps.Host.GetAbsent(in.VaultID).PutAbsentFiles(ctx, entries); err != nil {
		return fmt.Errorf("list the files that are not on this device: %w", err)
	}
	return nil
}

func findMissingRecords(
	ctx context.Context, files ports.Files, records []transfer.FileRecord, seen map[string]note.FileSnapshot,
) ([]transfer.FileRecord, error) {
	var missing []transfer.FileRecord
	for _, record := range records {
		if _, isSeen := seen[record.Path]; isSeen || record.BaseHash == "" {
			continue
		}
		_, err := files.StatFile(ctx, record.Path)
		if err == nil || errors.Is(err, host.ErrFileAbsent) || errors.Is(err, host.ErrNotANote) || errors.Is(err, host.ErrIsFolder) {
			continue
		}
		if !errors.Is(err, host.ErrNotExist) {
			return nil, fmt.Errorf("look for %s: %w", record.Path, err)
		}
		missing = append(missing, record)
	}
	return missing, nil
}

func (u *ScanLocalChanges) getPausedPaths(ctx context.Context, id domain.VaultID) (map[string]bool, error) {
	paused, err := u.deps.Pending.ReadPending(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("read the paused removals: %w", err)
	}
	paths := map[string]bool{}
	if paused == nil || paused.Direction != transfer.DirectionSend {
		return paths, nil
	}
	for _, file := range paused.Files {
		paths[file.Path] = true
	}
	return paths, nil
}
