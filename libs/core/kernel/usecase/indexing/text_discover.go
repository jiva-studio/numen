package indexing

import (
	"context"
	"fmt"
	"slices"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vaultreading"
	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/port/sourceport"
)

type sourceQueries struct {
	records SourceRecords
	backlog SourceBacklog
	lookup  RemovalLookup
}

// discoverer is the first pass: it records every file of the vault by its path, size and modification time,
// and moves or removes the sources of the files that went. Their text versions stay: a file the walk did not meet
// need not be deleted from the vault.
type discoverer struct {
	sources       sourceport.SourceRepository
	records       SourceRecords
	lookup        RemovalLookup
	shouldRebuild bool
}

func newDiscoverer(u Index) discoverer {
	return discoverer{
		sources: u.sources, records: u.queries.records, lookup: u.queries.lookup,
		shouldRebuild: u.shouldRebuildIndex,
	}
}

func (u discoverer) discover(
	ctx context.Context,
	v domain.Vault,
	on openVault,
	res *vaultreading.IndexResult,
) (map[string]domain.FileStat, []string, error) {
	recognized, err := u.readKnownStats(ctx, v)
	if err != nil {
		return nil, nil, err
	}
	noteStats, err := u.readNoteStats(ctx, v)
	if err != nil {
		return nil, nil, err
	}
	found, notePaths, err := u.walkAndRecord(ctx, v, on, recognized, noteStats, res)
	if err != nil {
		return nil, nil, err
	}
	return noteStats, notePaths, u.removeGoneFiles(ctx, v, on, recognized, found, res)
}

func (u discoverer) readKnownStats(ctx context.Context, v domain.Vault) (map[string]domain.FileStat, error) {
	stats, err := u.records.GetFileStats(ctx, v.ID, domain.KindFile)
	if err != nil {
		return nil, fmt.Errorf("read index: %w", err)
	}
	return stats, nil
}

func (u discoverer) readNoteStats(ctx context.Context, v domain.Vault) (map[string]domain.FileStat, error) {
	sources, err := u.records.GetRecognizedSources(ctx, v.ID, domain.KindNote)
	if err != nil {
		return nil, fmt.Errorf("read index: %w", err)
	}
	if len(sources) == 0 {
		return nil, nil
	}
	stats, err := u.records.GetFileStats(ctx, v.ID, domain.KindNote)
	if err != nil {
		return nil, fmt.Errorf("read index: %w", err)
	}
	noteStats := make(map[string]domain.FileStat, len(sources))
	for _, one := range sources {
		if stat, ok := stats[one.Path]; ok {
			noteStats[one.Path] = stat
		}
	}
	return noteStats, nil
}

func (u discoverer) walkAndRecord(
	ctx context.Context,
	v domain.Vault,
	on openVault,
	stats map[string]domain.FileStat,
	noteStats map[string]domain.FileStat,
	res *vaultreading.IndexResult,
) (map[string]bool, []string, error) {
	found := make(map[string]bool)
	var notePaths []string
	err := on.files.WalkFiles(ctx, func(ref domain.FileStat) error {
		switch ref.Kind {
		case domain.KindFile:
			found[ref.Path] = true
			return u.recordFile(ctx, v, on, stats, ref, res)
		case domain.KindNote:
			hasCut, err := u.checkNote(ctx, on, noteStats, ref, res)
			if err != nil {
				return err
			}
			if hasCut {
				notePaths = append(notePaths, ref.Path)
			}
			return nil
		default:
			return nil
		}
	})
	return found, notePaths, err
}

func (u discoverer) recordFile(
	ctx context.Context,
	v domain.Vault,
	on openVault,
	stats map[string]domain.FileStat,
	ref domain.FileStat,
	res *vaultreading.IndexResult,
) error {
	previous, isKnown := stats[ref.Path]
	if ref.IsAbsent && !isKnown {
		// The row of a file with no text would hide the arrival of its bytes from the plugins that make texts.
		hasText, err := on.texts.IsTextSource(ctx, ref.Path)
		if err != nil {
			return fmt.Errorf("find the text of %s: %w", ref.Path, err)
		}
		if !hasText {
			return nil
		}
	}
	res.Seen++
	if isKnown && !u.shouldRebuild {
		isSame, err := u.hasSameContent(ctx, v, on, previous, ref)
		if err != nil {
			return err
		}
		if isSame {
			res.Unchanged++
			return nil
		}
	}
	if err := u.sources.SaveSource(ctx, v.ID, domain.Source{FileStat: ref}); err != nil {
		return fmt.Errorf("record %s: %w", ref.Path, err)
	}
	res.Recorded++
	return nil
}

// hasSameContent reports whether the file is the one the index read. A file of the same size and another time has the
// same content where its hash is the recorded one, as a listed file has after its bytes came.
func (u discoverer) hasSameContent(ctx context.Context, v domain.Vault, on openVault, previous, ref domain.FileStat) (bool, error) {
	if previous.IsUnchanged(ref) {
		return true, nil
	}
	if previous.Size != ref.Size {
		return false, nil
	}
	recorded, isKnown, err := u.lookup.GetSourceText(ctx, v.ID, ref.Path)
	if err != nil {
		return false, fmt.Errorf("read the index of %s: %w", ref.Path, err)
	}
	if !isKnown || recorded.ContentHash == "" {
		return false, nil
	}
	hash, err := on.texts.GetContentHash(ctx, ref.Path)
	if err != nil {
		// The pass that cuts the file reports why it cannot be read.
		return false, ctx.Err()
	}
	return hash == recorded.ContentHash, nil
}

func (u discoverer) checkNote(
	ctx context.Context,
	on openVault,
	noteStats map[string]domain.FileStat,
	ref domain.FileStat,
	res *vaultreading.IndexResult,
) (bool, error) {
	previous, isKnown := noteStats[ref.Path]
	if !isKnown {
		hasText, err := on.texts.IsTextSource(ctx, ref.Path)
		if err != nil {
			return false, fmt.Errorf("find the text of %s: %w", ref.Path, err)
		}
		if !hasText {
			return false, nil
		}
	}
	res.Seen++
	if isKnown && !u.shouldRebuild && previous.IsUnchanged(ref) {
		res.Unchanged++
		return false, nil
	}
	res.Recorded++
	return true, nil
}

func (u discoverer) removeGoneFiles(
	ctx context.Context,
	v domain.Vault,
	on openVault,
	stats map[string]domain.FileStat,
	found map[string]bool,
	res *vaultreading.IndexResult,
) error {
	var removed []string
	for path := range stats {
		if !found[path] {
			removed = append(removed, path)
		}
	}
	if len(removed) == 0 {
		return nil
	}
	moved, err := u.moveRenamed(ctx, v, on, removed, getAddedPaths(stats, found))
	if err != nil {
		return err
	}
	paths := slices.DeleteFunc(removed, func(path string) bool { return slices.Contains(moved, path) })
	if len(paths) == 0 {
		return nil
	}
	slices.Sort(paths)
	if err := u.sources.RemoveSources(ctx, v.ID, domain.KindFile, paths); err != nil {
		return fmt.Errorf("remove: %w", err)
	}
	res.Removed += len(paths)
	return nil
}

func (u discoverer) moveRenamed(ctx context.Context, v domain.Vault, on openVault, removed, added []string) ([]string, error) {
	if len(added) == 0 {
		return nil, nil
	}
	slices.Sort(added)
	stats := make([]domain.FileStat, 0, len(added))
	for _, path := range added {
		ref, err := on.files.StatFile(ctx, path)
		if err != nil {
			// A file that cannot be stated stays where the walk recorded it, and pairs with nothing.
			continue
		}
		stats = append(stats, ref)
	}
	follower := moveFollower{keys: u.lookup, mover: u.sources, reader: on.files}
	moves, err := follower.follow(ctx, v, removed, stats)
	if err != nil {
		return nil, fmt.Errorf("move: %w", err)
	}
	moved := make([]string, 0, len(moves))
	for _, move := range moves {
		moved = append(moved, move.From)
	}
	return moved, nil
}

func getAddedPaths(stats map[string]domain.FileStat, found map[string]bool) []string {
	var added []string
	for path := range found {
		if _, isKnown := stats[path]; !isKnown {
			added = append(added, path)
		}
	}
	return added
}
