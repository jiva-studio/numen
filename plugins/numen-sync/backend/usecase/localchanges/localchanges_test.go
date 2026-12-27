package localchanges

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
)

func (sf *scanFixture) addToFeed(path, hash string, modifiedAt time.Time) host.FileChangeCursor {
	end := host.FileChangeCursor{FeedID: "feed-1", Seq: 2}
	added := host.FileChange{Event: host.EventFileAdded, Path: path, Hash: hash, Size: 4, ModifiedAt: modifiedAt.UnixNano(), SourceID: 1}
	sf.files.stats[path] = domain.FileStat{Path: path, Hash: hash, Size: 4, ModTime: modifiedAt}
	sf.files.listFn = func(_ context.Context, q host.FileChangeQuery) (host.FileChangePage, error) {
		if q.Since == end {
			return host.FileChangePage{Next: end}, nil
		}
		return host.FileChangePage{Changes: []host.FileChange{added}, Next: end}, nil
	}
	return end
}

func (sf *scanFixture) listPaths(t *testing.T, bases map[string]string) []string {
	t.Helper()
	changes, _, err := sf.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1", Bases: bases})
	if err != nil {
		t.Fatal(err)
	}
	paths := make([]string, len(changes))
	for i, change := range changes {
		paths[i] = change.Path
	}
	return paths
}

func TestScanLocalChanges_ListsAChangeAgainUntilItsBaseIsSet(t *testing.T) {
	sf := newScanFixture()
	sf.addToFeed("Shopping list.md", "milk", sf.clock.now.Add(-time.Minute))

	first, again := sf.listPaths(t, nil), sf.listPaths(t, nil)
	settled := sf.listPaths(t, map[string]string{"Shopping list.md": "milk"})

	if len(first) != 1 || len(again) != 1 {
		t.Errorf("scans before the base is set = %v and %v, want the note in both", first, again)
	}
	if len(settled) != 0 {
		t.Errorf("scan after the base is set = %v, want none", settled)
	}
}

func TestScanLocalChanges_ListsANoteYoungerThanTenSecondsWhenTheInputAsksForIt(t *testing.T) {
	sf := newScanFixture()
	sf.addToFeed("Shopping list.md", "milk", sf.clock.now.Add(-3*time.Second))
	mode := transfer.ScanMode{IsSettlingListed: true, IsUnreadableRefused: false}

	changes, _, err := sf.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1", Bases: nil, Records: nil, ScanMode: mode})

	if err != nil || len(changes) != 1 || changes[0].Path != "Shopping list.md" {
		t.Errorf("Execute() = (%+v, %v), want the note written 3 seconds ago", changes, err)
	}
}

func TestScanLocalChanges_KeepsItsPositionInFeedJSON(t *testing.T) {
	sf := newScanFixture()
	end := sf.addToFeed("Shopping list.md", "milk", sf.clock.now.Add(-time.Minute))

	sf.listPaths(t, nil)

	var position host.FileChangeCursor
	if err := json.Unmarshal(sf.store.data["feed.json"], &position); err != nil {
		t.Fatalf("feed.json is not JSON: %v", err)
	}
	if position != end {
		t.Errorf("position in feed.json = %+v, want %+v", position, end)
	}
}

func TestScanLocalChanges_ListsANoteAgainWhenTheSightingsCouldNotBeStored(t *testing.T) {
	sf := newScanFixture()
	sf.addToFeed("Shopping list.md", "milk", sf.clock.now.Add(-time.Minute))
	errFull := errors.New("disk full")
	sf.sightings.writeFn = func(call int, _ map[string]note.FileSnapshot) error {
		if call == 1 {
			return errFull
		}
		return nil
	}
	if _, _, err := sf.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1"}); !errors.Is(err, errFull) {
		t.Fatalf("Execute() err = %v, want %v", err, errFull)
	}

	if paths := sf.listPaths(t, nil); len(paths) != 1 {
		t.Errorf("paths of the next scan = %v, want the note", paths)
	}
}

func TestScanLocalChanges_ListsANoteAgainWhenTheSightingsOfANewFeedCouldNotBeStored(t *testing.T) {
	sf := newScanFixture()
	end := sf.addToFeed("Shopping list.md", "milk", sf.clock.now.Add(-time.Minute))
	listFeed := sf.files.listFn
	sf.setCursor(host.FileChangeCursor{FeedID: "feed-0", Seq: 9})
	sf.files.listFn = func(ctx context.Context, q host.FileChangeQuery) (host.FileChangePage, error) {
		if q.Since.FeedID == "feed-0" {
			return host.FileChangePage{IsReset: true, Next: end}, nil
		}
		return listFeed(ctx, q)
	}
	errFull := errors.New("disk full")
	sf.sightings.writeFn = func(call int, _ map[string]note.FileSnapshot) error {
		if call == 1 {
			return errFull
		}
		return nil
	}
	if _, _, err := sf.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1"}); !errors.Is(err, errFull) {
		t.Fatalf("Execute() err = %v, want %v", err, errFull)
	}

	if paths := sf.listPaths(t, nil); len(paths) != 1 {
		t.Errorf("paths of the next scan = %v, want the note", paths)
	}
}
