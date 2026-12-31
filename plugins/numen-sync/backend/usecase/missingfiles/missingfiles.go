// Package missingfiles restores the list of cloud files when a vault gets a new index.
package missingfiles

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// FindRecords returns the records of files with a known hash that the vault neither holds nor lists.
func FindRecords(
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

// List gives the host the missing files except those whose removal waits for an answer.
func List(ctx context.Context, absent ports.Absent, missing []transfer.FileRecord, pausedPaths map[string]bool) error {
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
