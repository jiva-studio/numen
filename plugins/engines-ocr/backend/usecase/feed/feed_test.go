package feed_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/changes"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/settings"

	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/progress"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/internal/adapter/pendingjson"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/internal/adapter/progressjson"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/usecase/feed"
)

const (
	ohm     = "books/ohm.pdf"
	faraday = "books/faraday.pdf"
	board   = "photos/board.png"
)

var errDisk = errors.New("disk full")

// recordedRuns is the recognitions of a process: the files it started, those running, and those
// whose text the vault holds. A start of a file in failing fails.
type recordedRuns struct {
	mu         sync.Mutex
	started    []string
	canceled   []string
	running    map[string]bool
	done       map[string]bool
	failing    map[string]bool
	runningErr error
}

func newRuns(done ...string) *recordedRuns {
	r := &recordedRuns{running: map[string]bool{}, done: map[string]bool{}, failing: map[string]bool{}}
	for _, path := range done {
		r.done[path] = true
	}
	return r
}

func (r *recordedRuns) Start(ctx context.Context, _ domain.VaultID, path string, _ settings.RecognizeMode) (feed.State, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case r.failing[path]:
		return 0, errors.New("the host is busy")
	case r.done[path]:
		return feed.StateDone, nil
	case r.running[path]:
		return feed.StateRunning, nil
	}
	r.running[path] = true
	r.started = append(r.started, path)
	return feed.StateStarted, nil
}

func (r *recordedRuns) IsRunning(ctx context.Context, _ domain.VaultID, path string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running[path], r.runningErr
}

func (r *recordedRuns) Cancel(_ domain.VaultID, path string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.canceled = append(r.canceled, path)
	delete(r.running, path)
}

func (r *recordedRuns) finish(path string, isRecognized bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.running, path)
	r.done[path] = isRecognized
}

func (r *recordedRuns) getStartedPaths() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.started)
}

func getCursor(seq int64) host.FileChangeCursor {
	return host.FileChangeCursor{FeedID: "feed", Seq: seq}
}

func listAddedFiles(files []string) []host.FileChange {
	added := make([]host.FileChange, 0, len(files))
	for i, path := range files {
		added = append(added, host.FileChange{SourceID: int64(i + 1), Path: path, Event: host.EventFileAdded, Seq: int64(i + 1)})
	}
	return added
}

// scene is the follower of the vault Physics. seq is the end of its feed.
type scene struct {
	space    *testsupport.Space
	seq      int64
	runs     *recordedRuns
	follower *feed.Follower
	reported []error
}

func newScene(t *testing.T, files ...string) *scene {
	t.Helper()
	s := &scene{space: testsupport.NewSpace("Physics")}
	s.resetFeed(files...)
	s.restart(newRuns())
	return s
}

func (s *scene) resetFeed(files ...string) {
	for _, path := range files {
		s.space.Vault.SetFile(path, "the bytes of "+path)
	}
	reset := host.FileChangePage{Next: getCursor(s.seq + 100), IsReset: true}
	s.space.Feed.SetPage(getCursor(s.seq), reset)
	s.space.Feed.SetPage(host.FileChangeCursor{}, reset)
	s.space.Feed.SetPage(getCursor(0), host.FileChangePage{Changes: listAddedFiles(files), Next: reset.Next})
	s.seq = reset.Next.Seq
}

func (s *scene) addChange(event string, id int64, path string) {
	since := getCursor(s.seq)
	s.seq++
	s.space.Feed.SetPage(since, host.FileChangePage{
		Changes: []host.FileChange{{SourceID: id, Path: path, Event: event, Seq: s.seq}}, Next: getCursor(s.seq),
	})
}

func (s *scene) restart(runs *recordedRuns) {
	s.runs = runs
	s.follower = newFollower(s.space, s.space.NewReader(), runs, func(_ string, err error) { s.reported = append(s.reported, err) })
}

func newFollower(space *testsupport.Space, files feed.Files, runs feed.Runs, report func(string, error)) *feed.Follower {
	return feed.New(func(domain.VaultID) feed.Vault {
		return feed.Vault{Feed: files, Store: space.Folder, Pending: pendingjson.Codec{}, Records: progressjson.Codec{}}
	}, runs, report)
}

func (s *scene) update(t *testing.T) {
	t.Helper()
	if err := s.follower.Execute(t.Context(), "Physics", settings.ModeAlways); err != nil {
		t.Fatal(err)
	}
}

func (s *scene) checkStartedPaths(t *testing.T, want ...string) {
	t.Helper()
	if got := s.runs.getStartedPaths(); !slices.Equal(got, want) {
		t.Errorf("started %v, want %v", got, want)
	}
}

func (s *scene) waitUntilStarted(t *testing.T, want ...string) {
	t.Helper()
	deadline := time.After(time.Minute)
	for !slices.Equal(s.runs.getStartedPaths(), want) {
		select {
		case <-deadline:
			t.Fatalf("started %v, want %v", s.runs.getStartedPaths(), want)
		case <-time.After(time.Millisecond):
		}
	}
}

func TestAlwaysReconsidersPDFsSkippedInTheOtherMode(t *testing.T) {
	s := newScene(t, ohm)
	s.runs.done[ohm] = true
	for range 2 {
		if err := s.follower.Execute(t.Context(), "Physics", settings.ModeWhenNoTextLayer); err != nil {
			t.Fatal(err)
		}
	}
	s.checkStartedPaths(t)
	delete(s.runs.done, ohm)
	s.update(t)
	s.checkStartedPaths(t, ohm)
	s.update(t)
	s.checkStartedPaths(t, ohm)
}

func TestANewScanIsStartedOnce(t *testing.T) {
	s := newScene(t, ohm, "notes/ohm.md")
	s.update(t)
	s.checkStartedPaths(t, ohm)

	s.update(t)
	s.runs.finish(ohm, true)
	s.update(t)
	s.addChange(host.EventFileAdded, 3, board)
	s.update(t)

	s.checkStartedPaths(t, ohm, board)
}

func TestTheFeedIsAskedForTheEventsOfFiles(t *testing.T) {
	s := newScene(t)

	s.update(t)

	want := []string{host.EventFileAdded, host.EventFileChanged, host.EventFileMoved, host.EventFileRemoved}
	if queries := s.space.Feed.ListQueries(); len(queries) == 0 || !slices.Equal(queries[0].Events, want) {
		t.Errorf("the feed was asked for %+v, want the events %v first", queries, want)
	}
}

func TestAChangedScanIsStartedAgain(t *testing.T) {
	s := newScene(t, ohm)
	s.update(t)
	s.runs.finish(ohm, false)
	s.update(t)

	s.addChange(host.EventFileChanged, 1, ohm)
	s.update(t)

	s.checkStartedPaths(t, ohm, ohm)
}

func TestAScanChangedDuringItsRunIsStartedAgainAfterTheRun(t *testing.T) {
	s := newScene(t, ohm)
	s.update(t)

	s.addChange(host.EventFileChanged, 1, ohm)
	s.update(t)
	s.runs.finish(ohm, false)
	s.update(t)

	s.checkStartedPaths(t, ohm, ohm)
}

func TestAMovedScanIsNotRecognizedAgain(t *testing.T) {
	s := newScene(t, ohm)
	s.update(t)
	s.runs.finish(ohm, true)
	s.update(t)

	s.addChange(host.EventFileMoved, 1, "physics/ohm.pdf")
	s.runs.finish("physics/ohm.pdf", true)
	s.update(t)

	s.checkStartedPaths(t, ohm)
}

func TestAScanMovedBeforeItsStartIsStartedAtItsNewPath(t *testing.T) {
	s := newScene(t, ohm)
	s.runs.failing[ohm] = true
	s.update(t)

	s.addChange(host.EventFileMoved, 1, "physics/ohm.pdf")
	s.update(t)

	s.checkStartedPaths(t, "physics/ohm.pdf")
}

func TestARemovedScanIsNotStarted(t *testing.T) {
	s := newScene(t, ohm)
	s.runs.failing[ohm] = true
	s.update(t)
	if len(s.reported) != 1 {
		t.Fatalf("reported %v, want the failed start", s.reported)
	}

	s.addChange(host.EventFileRemoved, 1, ohm)
	s.runs.failing[ohm] = false
	s.update(t)
	s.restart(newRuns())
	s.update(t)

	s.checkStartedPaths(t)
}

func TestABatchAppliedTwiceStartsNothingMore(t *testing.T) {
	s := newScene(t, ohm)
	s.update(t)
	cursor := s.space.Folder.GetFile(feed.CursorFile)
	s.addChange(host.EventFileAdded, 2, faraday)
	s.update(t)

	s.space.Folder.SetFile(feed.CursorFile, cursor)
	s.update(t)
	s.runs.finish(faraday, true)
	s.space.Folder.SetFile(feed.CursorFile, cursor)
	s.update(t)

	s.checkStartedPaths(t, ohm, faraday)
}

func TestAnUpdateThatFailedIsRetriedOnTheNextUpdate(t *testing.T) {
	s := newScene(t, ohm)
	s.update(t)
	s.addChange(host.EventFileAdded, 2, faraday)
	s.space.Folder.SetError("Write "+feed.CursorFile, errDisk)

	if err := s.follower.Execute(t.Context(), "Physics", settings.ModeAlways); !errors.Is(err, errDisk) {
		t.Fatalf("an update whose cursor was not written returned %v, want %v", err, errDisk)
	}
	s.space.Folder.SetError("Write "+feed.CursorFile, nil)
	s.update(t)
	s.update(t)

	s.checkStartedPaths(t, ohm, faraday)
}

func TestAResetStartsOnlyTheScansWithoutText(t *testing.T) {
	s := newScene(t, ohm, faraday)
	s.restart(newRuns(ohm))
	s.update(t)
	s.checkStartedPaths(t, faraday)
	s.runs.finish(faraday, true)

	s.resetFeed(ohm, faraday)
	s.update(t)

	s.checkStartedPaths(t, faraday)
}

func TestAResetBetweenTwoPagesOfTheScansFailsTheUpdateAndTheNextOneStartsThemAll(t *testing.T) {
	s := newScene(t, ohm)
	s.update(t)
	cursor, pending := s.space.Folder.GetFile(feed.CursorFile), s.space.Folder.GetFile(feed.PendingFile)
	s.resetFeed(ohm)
	s.space.Feed.SetPage(getCursor(0), host.FileChangePage{Changes: listAddedFiles([]string{ohm, faraday}), Next: getCursor(2), HasMore: true})
	s.space.Feed.SetPage(getCursor(2), host.FileChangePage{Next: getCursor(s.seq), IsReset: true})

	if err := s.follower.Execute(t.Context(), "Physics", settings.ModeAlways); !errors.Is(err, changes.ErrReset) {
		t.Errorf("the update answered %v, want %v", err, changes.ErrReset)
	}
	s.checkStartedPaths(t, ohm)
	if got := s.space.Folder.GetFile(feed.CursorFile); got != cursor {
		t.Errorf("the cursor moved from %s to %s", cursor, got)
	}
	if got := s.space.Folder.GetFile(feed.PendingFile); got != pending {
		t.Errorf("the pending file holds %s, want it unchanged with %s", got, pending)
	}

	s.space.Feed.SetPage(getCursor(2), host.FileChangePage{
		Changes: []host.FileChange{{SourceID: 3, Path: board, Event: host.EventFileAdded, Seq: 3}}, Next: getCursor(s.seq),
	})
	s.update(t)

	s.checkStartedPaths(t, ohm, faraday, board)
}

func TestARestartReadsOnlyTheChangesAfterTheCursor(t *testing.T) {
	s := newScene(t, ohm)
	s.update(t)
	s.runs.finish(ohm, true)
	s.update(t)
	end := s.seq
	before := len(s.space.Feed.ListQueries())

	s.restart(newRuns(ohm))
	s.addChange(host.EventFileAdded, 2, faraday)
	s.update(t)

	s.checkStartedPaths(t, faraday)
	if queries := s.space.Feed.ListQueries()[before:]; len(queries) != 1 || queries[0].Since != getCursor(end) {
		t.Errorf("the feed was read with %+v, want one read after the cursor %+v", queries, getCursor(end))
	}
}

func TestARestartStartsAgainARecognitionThatDidNotEnd(t *testing.T) {
	s := newScene(t, ohm)
	s.update(t)

	s.restart(newRuns())
	s.update(t)

	s.checkStartedPaths(t, ohm)
}

func TestARecognitionThatEndedWithoutTextIsNotStartedAgain(t *testing.T) {
	s := newScene(t, ohm)
	s.update(t)
	s.runs.finish(ohm, false)

	s.update(t)
	s.addChange(host.EventFileAdded, 2, board)
	s.update(t)

	s.checkStartedPaths(t, ohm, board)
}

func (s *scene) endRun(t *testing.T, path string) {
	t.Helper()
	s.runs.finish(path, false)
	if err := s.follower.ExecuteAfterRun(t.Context(), "Physics", path, settings.ModeAlways); err != nil {
		t.Fatal(err)
	}
}

func TestAScanChangedDuringItsRunIsStartedOnceMoreWhenTheRunsFail(t *testing.T) {
	s := newScene(t, ohm)
	s.update(t)
	s.addChange(host.EventFileChanged, 1, ohm)
	s.update(t)

	s.endRun(t, ohm)
	s.checkStartedPaths(t, ohm, ohm)
	s.endRun(t, ohm)
	s.update(t)

	s.checkStartedPaths(t, ohm, ohm)
}

func TestTheEndOfTheRunOfAnUnchangedScanStartsNothing(t *testing.T) {
	s := newScene(t, ohm)
	s.update(t)
	s.addChange(host.EventFileAdded, 2, faraday)

	s.endRun(t, ohm)

	s.checkStartedPaths(t, ohm)
}

func TestAnUpdateReturnsTheErrorOfTheFolder(t *testing.T) {
	for _, call := range []string{"Read " + feed.PendingFile, "Write " + feed.CursorFile, "Write " + feed.PendingFile, "List"} {
		t.Run(call, func(t *testing.T) {
			s := newScene(t, ohm)
			s.space.Folder.SetError(call, errDisk)

			if err := s.follower.Execute(t.Context(), "Physics", settings.ModeAlways); !errors.Is(err, errDisk) {
				t.Errorf("Execute = %v, want %v", err, errDisk)
			}
			s.checkStartedPaths(t)
		})
	}
}

// scriptedFeed returns the pages and the errors it is given in the order of the reads.
type scriptedFeed struct {
	*testsupport.Vault
	calls int
	pages []host.FileChangePage
	errs  []error
}

func (f *scriptedFeed) ListFileChanges(ctx context.Context, _ host.FileChangeQuery) (host.FileChangePage, error) {
	if err := ctx.Err(); err != nil {
		return host.FileChangePage{}, err
	}
	i := f.calls
	f.calls++
	return f.pages[i], f.errs[i]
}

func TestAnUpdateReturnsTheErrorOfTheFeed(t *testing.T) {
	errFeed := errors.New("the feed cannot be read")
	reset := host.FileChangePage{Next: getCursor(100), IsReset: true}
	for _, tc := range []struct {
		name string
		feed *scriptedFeed
	}{
		{"the end of the feed", &scriptedFeed{pages: []host.FileChangePage{reset, {}}, errs: []error{nil, errFeed}}},
		{"the first page of the files", &scriptedFeed{pages: []host.FileChangePage{reset, reset, {}}, errs: []error{nil, nil, errFeed}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			space := testsupport.NewSpace("Physics")
			tc.feed.Vault = space.Vault
			follower := newFollower(space, tc.feed, newRuns(), func(string, error) {})

			if err := follower.Execute(t.Context(), "Physics", settings.ModeAlways); !errors.Is(err, errFeed) {
				t.Errorf("Execute = %v, want %v", err, errFeed)
			}
		})
	}
}

func TestAnUpdateReturnsTheErrorOfAskingForARun(t *testing.T) {
	s := newScene(t, ohm)
	s.update(t)
	errRun := errors.New("the runs cannot be read")
	s.runs.runningErr = errRun

	if err := s.follower.Execute(t.Context(), "Physics", settings.ModeAlways); !errors.Is(err, errRun) {
		t.Errorf("Execute = %v, want %v", err, errRun)
	}
}

func (s *scene) setRecord(t *testing.T, path string) string {
	t.Helper()
	raw, err := progressjson.Codec{}.EncodeRecord(&progress.Record{Path: path, InputHash: "h1", PageCount: 16, Pages: [][]progress.Part{{{Text: "page 1\n\n"}}}})
	if err != nil {
		t.Fatal(err)
	}
	name := progress.GetRecordName(path)
	s.space.Folder.SetFile(name, string(raw))
	return name
}

func (s *scene) checkRecords(t *testing.T, want ...string) {
	t.Helper()
	got := slices.DeleteFunc(s.space.Folder.ListNames(), func(name string) bool { return !progress.IsRecordName(name) })
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("the folder holds the records %v, want %v", got, want)
	}
}

func TestARemovedScanLosesItsRecordAndItsRun(t *testing.T) {
	s := newScene(t, ohm, faraday)
	s.update(t)
	s.setRecord(t, ohm)
	kept := s.setRecord(t, faraday)

	s.space.Vault.RemoveFile(ohm)
	s.addChange(host.EventFileRemoved, 1, ohm)
	s.update(t)

	s.checkRecords(t, kept)
	if !slices.Equal(s.runs.canceled, []string{ohm}) {
		t.Errorf("the runs canceled are %v, want that of %s", s.runs.canceled, ohm)
	}
}

func TestAMovedScanLosesTheRecordOfItsOldPath(t *testing.T) {
	s := newScene(t, ohm)
	s.update(t)
	s.setRecord(t, ohm)

	s.space.Vault.RemoveFile(ohm)
	s.space.Vault.SetFile("physics/ohm.pdf", "the bytes of ohm")
	s.addChange(host.EventFileMoved, 1, "physics/ohm.pdf")
	s.update(t)

	s.checkRecords(t)
	if !slices.Equal(s.runs.canceled, []string{ohm}) {
		t.Errorf("the runs canceled are %v, want that of %s", s.runs.canceled, ohm)
	}
	s.checkStartedPaths(t, ohm, "physics/ohm.pdf")
}

func TestTheRecordsOfRemovedScansAreDeletedAtAStartAndAtAReset(t *testing.T) {
	s := newScene(t, ohm)
	kept := s.setRecord(t, ohm)
	const malformed = "deadbeef.progress.json"
	s.space.Folder.SetFile(malformed, "not json")
	s.setRecord(t, "books/gone.pdf")
	s.update(t)
	s.checkRecords(t, malformed, kept)

	left := s.setRecord(t, "books/gone-later.pdf")
	s.update(t)
	s.checkRecords(t, malformed, kept, left)

	s.restart(newRuns())
	s.update(t)
	s.checkRecords(t, malformed, kept)

	s.setRecord(t, "books/gone-later.pdf")
	s.resetFeed(ohm)
	s.update(t)
	s.checkRecords(t, malformed, kept)
}

func TestARecordWithTheNameOfAnotherScanIsNotDeleted(t *testing.T) {
	s := newScene(t, ohm)
	gone := s.setRecord(t, "books/gone.pdf")
	misnamed := progress.GetRecordName("books/other.pdf")
	s.space.Folder.SetFile(misnamed, s.space.Folder.GetFile(gone))

	s.update(t)

	s.checkRecords(t, misnamed)
}

func TestAnUpdateReturnsTheErrorOfARecord(t *testing.T) {
	gone := progress.GetRecordName("books/gone.pdf")
	for _, call := range []string{"Read " + gone, "Delete " + gone} {
		t.Run(call, func(t *testing.T) {
			s := newScene(t, ohm)
			s.setRecord(t, "books/gone.pdf")
			s.space.Folder.SetError(call, errDisk)

			if err := s.follower.Execute(t.Context(), "Physics", settings.ModeAlways); !errors.Is(err, errDisk) {
				t.Errorf("Execute = %v, want %v", err, errDisk)
			}
			s.space.Folder.SetError(call, nil)
			s.update(t)
			s.checkRecords(t)
		})
	}
}

func TestARemovedScanWhoseRecordCannotBeDeletedFailsTheUpdate(t *testing.T) {
	s := newScene(t, ohm)
	s.update(t)
	s.setRecord(t, ohm)
	s.space.Vault.RemoveFile(ohm)
	s.addChange(host.EventFileRemoved, 1, ohm)
	s.space.Folder.SetError("Delete", errDisk)

	if err := s.follower.Execute(t.Context(), "Physics", settings.ModeAlways); !errors.Is(err, errDisk) {
		t.Errorf("Execute = %v, want %v", err, errDisk)
	}
	s.space.Folder.SetError("Delete", nil)
	s.update(t)

	s.checkRecords(t)
}

func TestARecordWhoseScanCannotBeLookedUpIsNotDeleted(t *testing.T) {
	s := newScene(t)
	kept := s.setRecord(t, "books/gone.pdf")
	s.space.Vault.SetError("StatFile", errDisk)

	s.update(t)

	s.checkRecords(t, kept)
}
