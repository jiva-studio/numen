package localchanges

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// DetectDeps are what the use case needs. Delay is how long a removed file is watched before its removal is sent. Settle is
// told when a removal it leaves for later is due; it may be nil.
type DetectDeps struct {
	Host   ports.Host
	State  ports.Absences
	Clock  ports.Clock
	Delay  func() time.Duration
	Settle ports.SettleWaker
}

// DetectMoves finds the synced files that have another path and the ones that are gone, from the sightings the scan
// of changes returns.
type DetectMoves struct{ deps DetectDeps }

// NewDetectMoves returns the use case over the dependencies.
func NewDetectMoves(deps DetectDeps) *DetectMoves { return &DetectMoves{deps: deps} }

type key struct {
	hash string
	size int64
}

// Execute returns the moves and the removals of the records from seen. A move is a record whose file is gone and a
// settled file without a record that has its hash and size, when both are the only ones with them. A removal is a
// record whose file stayed gone for the removal delay, or at once when the input asks for it, once every file with its
// content is on the server: a device never sees the vault without a file that moved. A file on the list of absent files
// is no removal even when a stat does not find it: the host hides it while the plugin that serves it is disabled. A file the vault lists
// as absent has no sighting and is no gone record; when it is renamed, the listed file no record names takes the place
// of the file without a record, and listed files of one content are paired in the order of their paths, since they
// are interchangeable.
func (u *DetectMoves) Execute(ctx context.Context, in transfer.ScanInput, seen map[string]note.FileSnapshot) (transfer.Scan, error) {
	since, err := u.deps.State.ReadAbsences(ctx, in.VaultID)
	if err != nil {
		return transfer.Scan{}, err
	}
	gone, fresh := u.split(seen, in.Records)
	sighted := getSightedPaths(seen)
	scan := transfer.Scan{}
	listed, err := u.listAbsentFiles(ctx, in.VaultID, gone)
	if err != nil {
		return transfer.Scan{}, err
	}
	moves, err := u.findMoves(ctx, in, sighted, matchInput{gone: gone, fresh: fresh, listed: listed})
	if err != nil {
		return transfer.Scan{}, err
	}
	scan.Moves = moves
	moved := map[string]bool{}
	for _, move := range scan.Moves {
		moved[move.Record.Path] = true
	}
	removals, kept, err := u.findRemovals(ctx, in, sighted, gone, moved, since)
	if err != nil {
		return transfer.Scan{}, err
	}
	scan.Removals = u.excludeUnsent(in, seen, excludeListed(removals, listed))
	if maps.Equal(since, kept) {
		return scan, nil
	}
	return scan, u.deps.State.WriteAbsences(ctx, in.VaultID, kept)
}

// FindMoves returns the moves of Execute and the moves of files that have not settled, and keeps nothing.
func (u *DetectMoves) FindMoves(ctx context.Context, in transfer.ScanInput, seen map[string]note.FileSnapshot) ([]transfer.Move, error) {
	gone, fresh := splitRecords(seen, in.Records, func(note.FileSnapshot) bool { return true })
	listed, err := u.listAbsentFiles(ctx, in.VaultID, gone)
	if err != nil {
		return nil, err
	}
	return u.findMoves(ctx, in, getSightedPaths(seen), matchInput{gone: gone, fresh: fresh, listed: listed})
}

type matchInput struct {
	gone   []transfer.FileRecord
	fresh  map[string]note.FileSnapshot
	listed []host.AbsentFile
}

func (u *DetectMoves) findMoves(ctx context.Context, in transfer.ScanInput, sighted map[string]bool, match matchInput) ([]transfer.Move, error) {
	unclaimed := excludeRecorded(match.listed, in.Records)
	return u.keepGone(ctx, in, sighted, matchMoves(excludeListed(match.gone, match.listed), match.fresh, unclaimed))
}

func getSightedPaths(seen map[string]note.FileSnapshot) map[string]bool {
	sighted := map[string]bool{}
	for path := range seen {
		sighted[strings.ToLower(path)] = true
	}
	return sighted
}

func (u *DetectMoves) findRemovals(
	ctx context.Context, in transfer.ScanInput, sighted map[string]bool, gone []transfer.FileRecord, moved map[string]bool,
	since map[string]int64,
) ([]transfer.FileRecord, map[string]int64, error) {
	now := u.deps.Clock.Now().UnixNano()
	kept := map[string]int64{}
	var removals []transfer.FileRecord
	for _, record := range gone {
		if moved[record.Path] {
			continue
		}
		first, isKnown := since[record.Path]
		if !isKnown {
			first = now
		}
		kept[record.Path] = first
		if !in.IsSettlingListed && time.Duration(now-first) < u.deps.Delay() {
			wakeAt(u.deps.Settle, in.VaultID, time.Unix(0, first).Add(u.deps.Delay()))
			continue
		}
		isGone, err := u.isGone(ctx, in, sighted, record)
		if err != nil {
			return nil, nil, err
		}
		if isGone {
			removals = append(removals, record)
		}
	}
	return removals, kept, nil
}

func (u *DetectMoves) excludeUnsent(in transfer.ScanInput, seen map[string]note.FileSnapshot, removals []transfer.FileRecord) []transfer.FileRecord {
	unsent := map[key]bool{}
	for path, one := range seen {
		if note.IsSyncable(path) && in.Bases[path] != one.Hash {
			unsent[key{one.Hash, one.Size}] = true
		}
	}
	isUnsent := func(record transfer.FileRecord) bool { return unsent[key{record.BaseHash, record.Size}] }
	if slices.ContainsFunc(removals, isUnsent) {
		wakeAt(u.deps.Settle, in.VaultID, u.deps.Clock.Now().Add(u.deps.Delay()))
	}
	return slices.DeleteFunc(removals, isUnsent)
}

func (u *DetectMoves) isGone(ctx context.Context, in transfer.ScanInput, sighted map[string]bool, record transfer.FileRecord) (bool, error) {
	_, err := u.deps.Host.GetFiles(in.VaultID).StatFile(ctx, record.Path)
	// The record's own spelling has no sighting; on a case-insensitive file system a stat of it still finds the file
	// renamed to another case, so a sighting of that other case means the record's name is gone.
	if err == nil {
		return sighted[strings.ToLower(record.Path)], nil
	}
	if errors.Is(err, host.ErrFileAbsent) {
		return false, nil
	}
	if errors.Is(err, host.ErrNotExist) || errors.Is(err, host.ErrIsFolder) {
		return true, nil
	}
	// A file the vault ignores is still on disk; its removal is never sent.
	if errors.Is(err, host.ErrNotANote) {
		return false, nil
	}
	return false, err
}

func (u *DetectMoves) split(seen map[string]note.FileSnapshot, records []transfer.FileRecord) (gone []transfer.FileRecord, fresh map[string]note.FileSnapshot) {
	now := u.deps.Clock.Now()
	return splitRecords(seen, records, func(one note.FileSnapshot) bool { return one.IsSettled(now, settleTime) })
}

func splitRecords(
	seen map[string]note.FileSnapshot, records []transfer.FileRecord, isCounted func(note.FileSnapshot) bool,
) (gone []transfer.FileRecord, fresh map[string]note.FileSnapshot) {
	byPath := map[string]bool{}
	for _, record := range records {
		byPath[record.Path] = true
		if _, isThere := seen[record.Path]; !isThere {
			gone = append(gone, record)
		}
	}
	fresh = map[string]note.FileSnapshot{}
	for path, one := range seen {
		if !byPath[path] && note.IsSyncable(path) && isCounted(one) {
			fresh[path] = one
		}
	}
	return gone, fresh
}

func (u *DetectMoves) listAbsentFiles(ctx context.Context, id domain.VaultID, gone []transfer.FileRecord) ([]host.AbsentFile, error) {
	if len(gone) == 0 {
		return nil, nil
	}
	return u.deps.Host.GetAbsent(id).ListAbsentFiles(ctx)
}

func excludeListed(records []transfer.FileRecord, listed []host.AbsentFile) []transfer.FileRecord {
	isListed := map[string]bool{}
	for _, one := range listed {
		isListed[one.Path] = true
	}
	return slices.DeleteFunc(slices.Clone(records), func(record transfer.FileRecord) bool { return isListed[record.Path] })
}

func excludeRecorded(listed []host.AbsentFile, records []transfer.FileRecord) []host.AbsentFile {
	isRecorded := map[string]bool{}
	for _, record := range records {
		isRecorded[record.Path] = true
	}
	return slices.DeleteFunc(slices.Clone(listed), func(one host.AbsentFile) bool {
		return isRecorded[one.Path] || !note.IsSyncable(one.Path)
	})
}

func matchMoves(gone []transfer.FileRecord, fresh map[string]note.FileSnapshot, listed []host.AbsentFile) []transfer.Move {
	moves, gone, fresh := matchRespelled(gone, fresh)
	goneCount, freshCount, listedCount := map[key]int{}, map[key]int{}, map[key]int{}
	for _, record := range gone {
		goneCount[key{record.BaseHash, record.Size}]++
	}
	for _, one := range fresh {
		freshCount[key{one.Hash, one.Size}]++
	}
	for _, one := range listed {
		listedCount[key{strings.ToLower(one.Hash), one.Size}]++
	}
	for _, record := range gone {
		k := key{record.BaseHash, record.Size}
		if goneCount[k] != 1 || freshCount[k] != 1 || listedCount[k] != 0 {
			continue
		}
		for path, one := range fresh {
			if (key{one.Hash, one.Size}) == k {
				moves = append(moves, transfer.Move{Record: record, To: path})
			}
		}
	}
	moves = append(moves, matchListed(gone, listed, goneCount, freshCount)...)
	slices.SortFunc(moves, func(a, b transfer.Move) int { return strings.Compare(a.To, b.To) })
	return moves
}

func matchRespelled(
	gone []transfer.FileRecord, fresh map[string]note.FileSnapshot,
) (moves []transfer.Move, goneLeft []transfer.FileRecord, freshLeft map[string]note.FileSnapshot) {
	// The server takes no second file at a path that differs in case or composition only.
	byPathKey := map[string]string{}
	for path := range fresh {
		byPathKey[note.GetPathKey(path)] = path
	}
	freshLeft = maps.Clone(fresh)
	for _, record := range gone {
		pathKey := note.GetPathKey(record.Path)
		path, isFound := byPathKey[pathKey]
		if one := fresh[path]; !isFound || (key{one.Hash, one.Size}) != (key{record.BaseHash, record.Size}) {
			goneLeft = append(goneLeft, record)
			continue
		}
		moves = append(moves, transfer.Move{Record: record, To: path})
		delete(freshLeft, path)
		delete(byPathKey, pathKey)
	}
	return moves, goneLeft, freshLeft
}

func matchListed(gone []transfer.FileRecord, listed []host.AbsentFile, goneCount, freshCount map[key]int) []transfer.Move {
	targets := map[key][]string{}
	for _, one := range listed {
		k := key{strings.ToLower(one.Hash), one.Size}
		targets[k] = append(targets[k], one.Path)
	}
	sorted := slices.Clone(gone)
	slices.SortFunc(sorted, func(a, b transfer.FileRecord) int { return strings.Compare(a.Path, b.Path) })
	var moves []transfer.Move
	taken := map[key]int{}
	for _, record := range sorted {
		k := key{record.BaseHash, record.Size}
		if freshCount[k] != 0 || len(targets[k]) != goneCount[k] {
			continue
		}
		paths := slices.Sorted(slices.Values(targets[k]))
		moves = append(moves, transfer.Move{Record: record, To: paths[taken[k]]})
		taken[k]++
	}
	return moves
}

func (u *DetectMoves) keepGone(ctx context.Context, in transfer.ScanInput, sighted map[string]bool, moves []transfer.Move) ([]transfer.Move, error) {
	var kept []transfer.Move
	for _, move := range moves {
		isGone, err := u.isGone(ctx, in, sighted, move.Record)
		if err != nil {
			return nil, err
		}
		if isGone {
			kept = append(kept, move)
		}
	}
	return kept, nil
}
