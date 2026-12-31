package localchanges

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/missingfiles"
)

type recordingAbsent struct {
	ports.Absent
	put    []host.AbsentFile
	putErr error
}

func (a *recordingAbsent) PutAbsentFiles(_ context.Context, files []host.AbsentFile) error {
	if a.putErr != nil {
		return a.putErr
	}
	a.put = append(a.put, files...)
	return nil
}

type listingHost struct {
	*scanFakeHost
	absent *recordingAbsent
}

func (h *listingHost) GetAbsent(domain.VaultID) ports.Absent { return h.absent }

type stubPending struct {
	ports.PausedStore
	paused *transfer.PausedRemovals
	err    error
}

func (s *stubPending) ReadPending(context.Context, domain.VaultID) (*transfer.PausedRemovals, error) {
	return s.paused, s.err
}

// lostListFixture is a vault whose recorded heavy file is not on this device, read last by the feed "feed-1".
type lostListFixture struct {
	*scanFixture
	absent  *recordingAbsent
	pending *stubPending
	record  transfer.FileRecord
}

func newLostListFixture(feedID string) *lostListFixture {
	sf := newScanFixture()
	f := &lostListFixture{scanFixture: sf, absent: &recordingAbsent{}, pending: &stubPending{}, record: makeDetectRecord(1, "Harvest.csv", "beans,40\n")}
	f.record.ModifiedAt = sf.clock.now.Add(-time.Hour).UnixNano()
	end := host.FileChangeCursor{FeedID: feedID, Seq: 9}
	sf.files.listFn = func(_ context.Context, q host.FileChangeQuery) (host.FileChangePage, error) {
		return host.FileChangePage{Next: end, IsReset: q.Since.FeedID != feedID || q.Since.Seq == 1}, nil
	}
	vault := &listingHost{scanFakeHost: &scanFakeHost{files: sf.files, store: sf.store}, absent: f.absent}
	sf.uc = NewScanLocalChanges(Deps{Host: vault, State: sf.sightings, Missing: missingfiles.NewListMissingFiles(vault, f.pending), Clock: sf.clock})
	return f
}

func (f *lostListFixture) scan(t *testing.T) error {
	t.Helper()
	_, _, err := f.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1", Records: []transfer.FileRecord{f.record}})
	return err
}

func TestScanLocalChangesListsTheMissingFilesOnceInANewIndex(t *testing.T) {
	f := newLostListFixture("feed-2")

	for range 2 {
		if err := f.scan(t); err != nil {
			t.Fatal(err)
		}
	}

	want := host.AbsentFile{Path: "Harvest.csv", Size: f.record.Size, ModTime: time.Unix(0, f.record.ModifiedAt), Hash: f.record.BaseHash}
	if !slices.Equal(f.absent.put, []host.AbsentFile{want}) {
		t.Errorf("listed files = %+v, want %+v once", f.absent.put, want)
	}
}

func TestScanLocalChangesListsNoFile(t *testing.T) {
	for name, test := range map[string]struct {
		feedID  string
		prepare func(f *lostListFixture)
	}{
		"the same index dropped old removals": {feedID: "feed-1", prepare: func(*lostListFixture) {}},
		"the vault was never read":            {feedID: "feed-2", prepare: func(f *lostListFixture) { delete(f.store.data, cursorFile) }},
		"the file is on the disk": {feedID: "feed-2", prepare: func(f *lostListFixture) {
			f.files.stats[f.record.Path] = domain.FileStat{Path: f.record.Path, Hash: f.record.BaseHash}
		}},
		"the file is listed":       {feedID: "feed-2", prepare: func(f *lostListFixture) { f.files.statErr[f.record.Path] = host.ErrFileAbsent }},
		"the vault ignores it":     {feedID: "feed-2", prepare: func(f *lostListFixture) { f.files.statErr[f.record.Path] = host.ErrNotANote }},
		"a folder is at its path":  {feedID: "feed-2", prepare: func(f *lostListFixture) { f.files.statErr[f.record.Path] = host.ErrIsFolder }},
		"its content is not known": {feedID: "feed-2", prepare: func(f *lostListFixture) { f.record.BaseHash = "" }},
		"its removal waits for an answer": {feedID: "feed-2", prepare: func(f *lostListFixture) {
			f.pending.paused = &transfer.PausedRemovals{Direction: transfer.DirectionSend, Files: []transfer.Removal{{Path: f.record.Path}}}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newLostListFixture(test.feedID)
			test.prepare(f)

			if err := f.scan(t); err != nil {
				t.Fatal(err)
			}

			if len(f.absent.put) != 0 {
				t.Errorf("listed files = %+v, want none", f.absent.put)
			}
		})
	}
}

func TestScanLocalChangesListsAFileAnotherComputerRemovedDuringAPause(t *testing.T) {
	f := newLostListFixture("feed-2")
	f.pending.paused = &transfer.PausedRemovals{Direction: transfer.DirectionApply, Files: []transfer.Removal{{Path: f.record.Path}}}

	if err := f.scan(t); err != nil {
		t.Fatal(err)
	}

	if len(f.absent.put) != 1 {
		t.Errorf("listed files = %+v, want the file", f.absent.put)
	}
}

func TestScanLocalChangesListsTheMissingFilesAgainAfterAFailure(t *testing.T) {
	failed := errors.New("the host refuses")
	for name, setFailure := range map[string]func(f *lostListFixture, err error){
		"stat": func(f *lostListFixture, err error) {
			f.files.statFn = func(context.Context, string) (domain.FileStat, error) {
				if err == nil {
					err = host.ErrNotExist
				}
				return domain.FileStat{}, err
			}
		},
		"pause":     func(f *lostListFixture, err error) { f.pending.err = err },
		"list":      func(f *lostListFixture, err error) { f.absent.putErr = err },
		"sightings": func(f *lostListFixture, err error) { f.sightings.writeErr = err },
	} {
		t.Run(name, func(t *testing.T) {
			f := newLostListFixture("feed-2")
			setFailure(f, failed)
			if err := f.scan(t); !errors.Is(err, failed) {
				t.Fatalf("Execute() err = %v, want %v", err, failed)
			}
			f.absent.put = nil
			setFailure(f, nil)

			if err := f.scan(t); err != nil {
				t.Fatal(err)
			}

			if len(f.absent.put) != 1 {
				t.Errorf("listed files = %+v, want the file", f.absent.put)
			}
		})
	}
}

func TestScanLocalChangesDoesNotListAnIndexedFile(t *testing.T) {
	f := newLostListFixture("feed-2")
	added := host.FileChange{Event: host.EventFileAdded, Path: f.record.Path, Hash: f.record.BaseHash, Seq: 1, SourceID: 1}
	listFeed := f.files.listFn
	f.files.listFn = func(ctx context.Context, q host.FileChangeQuery) (host.FileChangePage, error) {
		page, err := listFeed(ctx, q)
		if q.Since == (host.FileChangeCursor{FeedID: "feed-2", Seq: 0}) {
			page.Changes = []host.FileChange{added}
		}
		return page, err
	}
	in := transfer.ScanInput{VaultID: "v1", Bases: map[string]string{f.record.Path: f.record.BaseHash}, Records: []transfer.FileRecord{f.record}}

	_, seen, err := f.uc.Execute(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}

	if want := (note.FileSnapshot{Hash: f.record.BaseHash, SourceID: 1}); len(f.absent.put) != 0 || seen[f.record.Path] != want {
		t.Errorf("listed files = %+v and the sighting = %+v, want none and %+v", f.absent.put, seen[f.record.Path], want)
	}
}
