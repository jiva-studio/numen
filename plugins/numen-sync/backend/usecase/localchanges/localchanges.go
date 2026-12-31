// Package localchanges finds the notes of a vault that changed on this device and are old enough to commit.
package localchanges

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/changes"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

const (
	cursorFile = "feed.json"
	settleTime = 10 * time.Second
	// unreadableRetry is how long after a scan that could not read a file Settle is notified to read it again.
	unreadableRetry = time.Minute
)

// MissingFiles lists the cloud files a new index no longer knows.
type MissingFiles interface {
	Execute(ctx context.Context, id domain.VaultID, records []transfer.FileRecord, seen map[string]note.FileSnapshot) error
}

// Deps are what the use case needs. Settle is notified at the time a change it leaves for later is old enough to send,
// by the rule of note.FileSnapshot.IsSettled, and a minute after a scan that could not read a changed file; it may be nil.
type Deps struct {
	Host    ports.Host
	State   ports.Sightings
	Missing MissingFiles
	Clock   ports.Clock
	Settle  ports.SettleWaker
}

// ScanLocalChanges follows the file change feed of a vault and lists the notes that are not what their base says.
type ScanLocalChanges struct{ deps Deps }

// NewScanLocalChanges returns the use case over the dependencies.
func NewScanLocalChanges(deps Deps) *ScanLocalChanges { return &ScanLocalChanges{deps: deps} }

// Execute returns the changed notes in the order of their paths and the sightings it read and wrote. A note listed
// once is listed again until its base is its hash; a note written less than ten seconds ago is listed once it is
// older, or at once when the input asks for it. A host whose index was built anew has lost its list of the absent files, so
// the scan first lists every recorded file that is not on this device, except those the person removed in a pause.
func (u *ScanLocalChanges) Execute(ctx context.Context, in transfer.ScanInput) ([]transfer.Change, map[string]note.FileSnapshot, error) {
	seen, err := u.deps.State.ReadSightings(ctx, in.VaultID)
	if err != nil {
		return nil, nil, err
	}
	before := maps.Clone(seen)
	files := u.deps.Host.GetFiles(in.VaultID)
	if seen, err = u.follow(ctx, in, files, seen); err != nil {
		return nil, nil, err
	}
	found, err := u.list(ctx, files, seen, in)
	if err != nil {
		return nil, nil, err
	}
	if maps.Equal(before, seen) {
		return found, seen, nil
	}
	if err := u.deps.State.WriteSightings(ctx, in.VaultID, seen); err != nil {
		return nil, nil, err
	}
	return found, seen, nil
}

func (u *ScanLocalChanges) follow(
	ctx context.Context, in transfer.ScanInput, files ports.Files, seen map[string]note.FileSnapshot,
) (map[string]note.FileSnapshot, error) {
	events := []string{host.EventFileAdded, host.EventFileChanged, host.EventFileMoved, host.EventFileRemoved}
	from := changes.Source{Feed: files, Store: u.deps.Host.Store(in.VaultID), CursorFile: cursorFile}
	apply := func(ctx context.Context, batch []host.FileChange) error {
		applyChanges(seen, batch)
		return u.deps.State.WriteSightings(ctx, in.VaultID, seen)
	}
	review := func(ctx context.Context) error { return u.review(ctx, in, from, seen) }
	return seen, changes.Follow(ctx, from, events, apply, review)
}

func (u *ScanLocalChanges) review(ctx context.Context, in transfer.ScanInput, from changes.Source, seen map[string]note.FileSnapshot) error {
	clear(seen)
	last, err := changes.ReadCursor(ctx, from)
	if err != nil {
		return err
	}
	end, err := changes.ReadAll(ctx, from.Feed, func(_ context.Context, batch []host.FileChange) error {
		applyChanges(seen, batch)
		return nil
	})
	if err != nil {
		return err
	}
	// The id of the feed is made with the index, which holds the list of the absent files too.
	if last.FeedID != "" && last.FeedID != end.FeedID {
		if err := u.deps.Missing.Execute(ctx, in.VaultID, in.Records, seen); err != nil {
			return err
		}
	}
	return u.deps.State.WriteSightings(ctx, in.VaultID, seen)
}

func (u *ScanLocalChanges) list(ctx context.Context, files ports.Files, seen map[string]note.FileSnapshot, in transfer.ScanInput) ([]transfer.Change, error) {
	paths := make([]string, 0, len(seen))
	for path := range seen {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	var found []transfer.Change
	for _, path := range paths {
		change, err := u.scanFile(ctx, files, path, seen, in)
		if errors.Is(err, errUnreadable) && in.IsUnreadableRefused {
			return nil, fmt.Errorf("%s: %w", path, transfer.ErrUnreadable)
		}
		if errors.Is(err, errUnreadable) {
			wakeAt(u.deps.Settle, in.VaultID, u.deps.Clock.Now().Add(unreadableRetry))
			continue
		}
		if err != nil {
			return nil, err
		}
		if change != nil {
			found = append(found, *change)
		}
	}
	return found, nil
}

func (u *ScanLocalChanges) scanFile(ctx context.Context, files ports.Files, path string, seen map[string]note.FileSnapshot, in transfer.ScanInput) (*transfer.Change, error) {
	if seen[path].Hash != "" && seen[path].Hash == in.Bases[path] {
		return nil, nil
	}
	stat, err := files.StatFile(ctx, path)
	if errors.Is(err, host.ErrFileAbsent) {
		return nil, nil
	}
	if errors.Is(err, host.ErrNotExist) || errors.Is(err, host.ErrNotANote) {
		delete(seen, path)
		return nil, nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	if err != nil {
		return nil, errUnreadable
	}
	now := u.deps.Clock.Now()
	seen[path] = updateSnapshot(seen[path], stat, now)
	if stat.Hash == in.Bases[path] {
		return nil, nil
	}
	if !in.IsSettlingListed && !seen[path].IsSettled(now, settleTime) {
		wakeAt(u.deps.Settle, in.VaultID, getSettledAt(seen[path], now))
		return nil, nil
	}
	return &transfer.Change{Path: path, Hash: stat.Hash, Size: stat.Size, ModifiedAt: stat.ModTime.UnixNano()}, nil
}

func getSettledAt(snapshot note.FileSnapshot, now time.Time) time.Time {
	at := time.Unix(0, snapshot.ModifiedAt)
	if at.After(now) {
		at = time.Unix(0, snapshot.SeenAt)
	}
	return at.Add(settleTime)
}

func wakeAt(settle ports.SettleWaker, id domain.VaultID, at time.Time) {
	if settle != nil {
		settle.WakeAt(id, at)
	}
}

func updateSnapshot(before note.FileSnapshot, stat domain.FileStat, now time.Time) note.FileSnapshot {
	seenAt := now.UnixNano()
	if before.Hash == stat.Hash && before.ModifiedAt == stat.ModTime.UnixNano() && before.SeenAt != 0 {
		seenAt = before.SeenAt
	}
	return note.FileSnapshot{Hash: stat.Hash, Size: stat.Size, ModifiedAt: stat.ModTime.UnixNano(), SourceID: before.SourceID, SeenAt: seenAt}
}

// errUnreadable is a file that could not be read now; the next scan reads it again.
var errUnreadable = errors.New("the file could not be read")

func applyChanges(seen map[string]note.FileSnapshot, batch []host.FileChange) {
	bySource := map[int64]string{}
	for path, one := range seen {
		bySource[one.SourceID] = path
	}
	for _, change := range batch {
		if !note.IsSyncable(change.Path) {
			if change.Event == host.EventFileMoved && change.SourceID != 0 {
				dropSource(seen, bySource, change.SourceID)
			}
			continue
		}
		if change.Event == host.EventFileRemoved {
			dropPath(seen, bySource, change.Path)
			continue
		}
		if old, isMoved := bySource[change.SourceID]; isMoved && old != change.Path && change.Event == host.EventFileMoved {
			delete(seen, old)
		}
		bySource[change.SourceID] = change.Path
		seen[change.Path] = note.FileSnapshot{Hash: change.Hash, Size: change.Size, ModifiedAt: change.ModifiedAt, SourceID: change.SourceID, SeenAt: 0}
	}
}

func dropSource(seen map[string]note.FileSnapshot, bySource map[int64]string, sourceID int64) {
	if old, isSeen := bySource[sourceID]; isSeen {
		delete(seen, old)
		delete(bySource, sourceID)
	}
}

func dropPath(seen map[string]note.FileSnapshot, bySource map[int64]string, path string) {
	if one, isSeen := seen[path]; isSeen && bySource[one.SourceID] == path {
		delete(bySource, one.SourceID)
	}
	delete(seen, path)
}
