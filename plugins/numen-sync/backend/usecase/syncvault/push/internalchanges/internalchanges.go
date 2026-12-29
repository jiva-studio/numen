// Package internalchanges finds what changed on this device in the declared files of the service folder.
package internalchanges

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// Deps are what the use case needs.
type Deps struct {
	Data ports.Data
	Host ports.Host
}

type fileKey struct {
	vault domain.VaultID
	path  string
}

type fileHash struct {
	size     int64
	modified time.Time
	hash     string
}

// FindChanges finds the changes of the declared files of a vault. The host lists them without hashes, so it keeps
// the hash of each file it read until the size or the time of the file differs.
type FindChanges struct {
	deps Deps

	mu     sync.Mutex
	hashes map[fileKey]fileHash
}

// NewFindChanges returns the use case over the dependencies.
func NewFindChanges(deps Deps) *FindChanges {
	return &FindChanges{deps: deps, mu: sync.Mutex{}, hashes: map[fileKey]fileHash{}}
}

// Execute returns the files to send and the records whose file was removed, among the entries that are on, that the last
// pull found and the vault still declares. records are those of the files of the service folder. A file that cannot be looked at
// is left out, and its failure is returned beside the others that were found.
func (u *FindChanges) Execute(
	ctx context.Context, id domain.VaultID, records []transfer.FileRecord,
) (transfer.InternalChanges, error) {
	var found transfer.InternalChanges
	kept, err := u.deps.Data.ReadDataEntries(ctx, id)
	if err != nil {
		return found, err
	}
	switches, err := u.deps.Data.ReadSwitches(ctx)
	if err != nil {
		return found, err
	}
	masks := kept.GetSyncingMasks(switches)
	if len(masks) == 0 {
		return found, nil
	}
	entries, err := u.deps.Data.ListVaultData(ctx, id)
	if err != nil {
		return found, fmt.Errorf("list the data of the vault: %w", err)
	}
	declared, files := getEntryFiles(entries, masks)
	byPath := make(map[string]transfer.FileRecord, len(records))
	for _, record := range records {
		byPath[record.Path] = record
	}
	var failed []error
	found.Changes, failed = u.findChanges(ctx, id, files, byPath)
	for _, record := range records {
		if _, isListed := files[record.Path]; isListed || !declared.IsDeclared(record.Path) {
			continue
		}
		isGone, err := u.isGone(ctx, id, record.Path)
		if err != nil {
			failed = append(failed, err)
		}
		if isGone {
			found.Removals = append(found.Removals, record)
		}
	}
	return found, errors.Join(failed...)
}

func getEntryFiles(entries []host.VaultData, masks []string) (transfer.MaskSet, map[string]domain.FileStat) {
	var declared transfer.MaskSet
	for _, entry := range entries {
		if slices.Contains(masks, entry.Mask) {
			declared = append(declared, entry.Mask)
		}
	}
	files := map[string]domain.FileStat{}
	for _, entry := range entries {
		for _, file := range entry.Files {
			if declared.IsDeclared(file.Path) {
				files[file.Path] = file
			}
		}
	}
	return declared, files
}

func (u *FindChanges) findChanges(
	ctx context.Context, id domain.VaultID, files map[string]domain.FileStat, records map[string]transfer.FileRecord,
) ([]transfer.Change, []error) {
	var changed []transfer.Change
	var failed []error
	for _, filePath := range slices.Sorted(maps.Keys(files)) {
		file := files[filePath]
		hash, err := u.getHash(ctx, id, file)
		if errors.Is(err, host.ErrNotExist) {
			continue
		}
		if err != nil {
			failed = append(failed, err)
			continue
		}
		if record, isKnown := records[filePath]; !isKnown || record.BaseHash != hash {
			changed = append(changed, transfer.Change{Path: filePath, Hash: hash, Size: file.Size, ModifiedAt: file.ModTime.UnixNano()})
		}
	}
	return changed, failed
}

func (u *FindChanges) isGone(ctx context.Context, id domain.VaultID, filePath string) (bool, error) {
	_, err := u.deps.Host.GetFiles(id).StatFile(ctx, filePath)
	if errors.Is(err, host.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("stat %s: %w", filePath, err)
	}
	return false, nil
}

func (u *FindChanges) getHash(ctx context.Context, id domain.VaultID, file domain.FileStat) (string, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	key := fileKey{vault: id, path: file.Path}
	if kept, isKept := u.hashes[key]; isKept && kept.size == file.Size && kept.modified.Equal(file.ModTime) {
		return kept.hash, nil
	}
	stat, err := u.deps.Host.GetFiles(id).StatFile(ctx, file.Path)
	if err != nil {
		return "", fmt.Errorf("stat %s: %w", file.Path, err)
	}
	u.hashes[key] = fileHash{size: file.Size, modified: file.ModTime, hash: stat.Hash}
	return stat.Hash, nil
}
