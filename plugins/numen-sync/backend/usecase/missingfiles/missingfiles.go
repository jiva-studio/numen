// Package missingfiles restores the list of cloud files when a vault gets a new index.
package missingfiles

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

// ListMissingFiles restores the cloud files of a vault after its index changes.
type ListMissingFiles struct {
	host    ports.Host
	pending ports.PausedStore
}

// NewListMissingFiles takes the removals that wait for an answer. A received share has none.
func NewListMissingFiles(host ports.Host, pending ports.PausedStore) *ListMissingFiles {
	return &ListMissingFiles{host: host, pending: pending}
}

// Execute lists the recorded files that the vault neither holds nor lists, except removals waiting for an answer.
func (u *ListMissingFiles) Execute(ctx context.Context, id domain.VaultID, records []transfer.FileRecord, seen map[string]note.FileSnapshot) error {
	missing, err := findRecords(ctx, u.host.GetFiles(id), records, seen)
	if err != nil || len(missing) == 0 {
		return err
	}
	pausedPaths, err := u.getPausedPaths(ctx, id)
	if err != nil {
		return err
	}
	return list(ctx, u.host.GetAbsent(id), missing, pausedPaths)
}

func findRecords(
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

func list(ctx context.Context, absent ports.Absent, missing []transfer.FileRecord, pausedPaths map[string]bool) error {
	var entries []host.AbsentFile
	for _, record := range missing {
		if !pausedPaths[record.Path] {
			entries = append(entries, host.AbsentFile{Path: record.Path, Size: record.Size, ModTime: time.Unix(0, record.ModifiedAt), Hash: record.BaseHash})
		}
	}
	if len(entries) == 0 {
		return nil
	}
	if err := absent.PutAbsentFiles(ctx, entries); err != nil {
		return fmt.Errorf("list the files that are not on this device: %w", err)
	}
	return nil
}

func (u *ListMissingFiles) getPausedPaths(ctx context.Context, id domain.VaultID) (map[string]bool, error) {
	if u.pending == nil {
		return nil, nil
	}
	paused, err := u.pending.ReadPending(ctx, id)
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
