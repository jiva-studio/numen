package feed_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/changes"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/adapter/pendingjson"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/feed"
)

const (
	ohm     = "lectures/ohm.mp3"
	faraday = "lectures/faraday.mp3"
	board   = "interviews/board.wav"
)

var errDisk = errors.New("disk full")

// recordedRuns is the transcriptions of a process: the files it started, those running, and those
// whose text the vault holds. A start of a file in failing fails. retries is the function each start was given.
type recordedRuns struct {
	mu         sync.Mutex
	started    []string
	running    map[string]bool
	done       map[string]bool
	failing    map[string]bool
	retries    map[string]func()
	runningErr error
}

func newRuns(done ...string) *recordedRuns {
	r := &recordedRuns{running: map[string]bool{}, done: map[string]bool{}, failing: map[string]bool{}, retries: map[string]func(){}}
	for _, path := range done {
		r.done[path] = true
	}
	return r
}

func (r *recordedRuns) Start(ctx context.Context, _ domain.VaultID, path string, retry func()) (feed.State, error) {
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
	r.retries[path] = retry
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

func (r *recordedRuns) finish(path string, isTranscribed bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.running, path)
	r.done[path] = isTranscribed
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

// scene is the follower of the vault Lectures. seq is the end of its feed.
type scene struct {
	space    *testsupport.Space
	seq      int64
	runs     *recordedRuns
	follower *feed.Follower
	reported []error
}

func newScene(t *testing.T, files ...string) *scene {
	t.Helper()
	s := &scene{space: testsupport.NewSpace("Lectures")}
	s.resetFeed(files...)
	s.restart(newRuns())
	return s
}

func (s *scene) resetFeed(files ...string) {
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
	s.follower = newFollower(s.space, s.space.Feed, runs, func(_ string, err error) { s.reported = append(s.reported, err) })
}

func newFollower(space *testsupport.Space, lister host.FileChangeLister, runs feed.Runs, report func(string, error)) *feed.Follower {
	return feed.New(func(domain.VaultID) feed.Vault {
		return feed.Vault{Feed: lister, Store: space.Folder, Pending: pendingjson.Codec{}}
	}, func(context.Context, domain.VaultID) feed.Runs { return runs }, report)
}

func (s *scene) update(t *testing.T) {
	t.Helper()
	if err := s.follower.Execute(t.Context(), "Lectures"); err != nil {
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

func TestANewRecordingIsStartedOnce(t *testing.T) {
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

func TestAChangedRecordingIsStartedAgain(t *testing.T) {
	s := newScene(t, ohm)
	s.update(t)
	s.runs.finish(ohm, false)
	s.update(t)

	s.addChange(host.EventFileChanged, 1, ohm)
	s.update(t)

	s.checkStartedPaths(t, ohm, ohm)
}

func TestARecordingChangedDuringItsRunIsStartedAgainAfterTheRun(t *testing.T) {
	s := newScene(t, ohm)
	s.update(t)

	s.addChange(host.EventFileChanged, 1, ohm)
	s.update(t)
	s.runs.finish(ohm, false)
	s.update(t)

	s.checkStartedPaths(t, ohm, ohm)
}

func TestAMovedRecordingIsNotTranscribedAgain(t *testing.T) {
	s := newScene(t, ohm)
	s.update(t)
	s.runs.finish(ohm, true)
	s.update(t)

	s.addChange(host.EventFileMoved, 1, "physics/ohm.mp3")
	s.runs.finish("physics/ohm.mp3", true)
	s.update(t)

	s.checkStartedPaths(t, ohm)
}

func TestARecordingMovedBeforeItsStartIsStartedAtItsNewPath(t *testing.T) {
	s := newScene(t, ohm)
	s.runs.failing[ohm] = true
	s.update(t)

	s.addChange(host.EventFileMoved, 1, "physics/ohm.mp3")
	s.update(t)

	s.checkStartedPaths(t, "physics/ohm.mp3")
}

func TestARemovedRecordingIsNotStarted(t *testing.T) {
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

	if err := s.follower.Execute(t.Context(), "Lectures"); !errors.Is(err, errDisk) {
		t.Fatalf("an update whose cursor was not written returned %v, want %v", err, errDisk)
	}
	s.space.Folder.SetError("Write "+feed.CursorFile, nil)
	s.update(t)
	s.update(t)

	s.checkStartedPaths(t, ohm, faraday)
}

func TestAResetStartsOnlyTheRecordingsWithoutText(t *testing.T) {
	s := newScene(t, ohm, faraday)
	s.restart(newRuns(ohm))
	s.update(t)
	s.checkStartedPaths(t, faraday)
	s.runs.finish(faraday, true)

	s.resetFeed(ohm, faraday)
	s.update(t)

	s.checkStartedPaths(t, faraday)
}

func TestAResetBetweenTwoPagesOfTheRecordingsFailsTheUpdateAndTheNextOneStartsThemAll(t *testing.T) {
	s := newScene(t, ohm)
	s.update(t)
	cursor, pending := s.space.Folder.GetFile(feed.CursorFile), s.space.Folder.GetFile(feed.PendingFile)
	s.resetFeed(ohm)
	s.space.Feed.SetPage(getCursor(0), host.FileChangePage{Changes: listAddedFiles([]string{ohm, faraday}), Next: getCursor(2), HasMore: true})
	s.space.Feed.SetPage(getCursor(2), host.FileChangePage{Next: getCursor(s.seq), IsReset: true})

	if err := s.follower.Execute(t.Context(), "Lectures"); !errors.Is(err, changes.ErrReset) {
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

func TestARestartStartsAgainATranscriptionThatDidNotEnd(t *testing.T) {
	s := newScene(t, ohm)
	s.update(t)

	s.restart(newRuns())
	s.update(t)

	s.checkStartedPaths(t, ohm)
}

func TestATranscriptionThatEndedWithoutTextIsNotStartedAgain(t *testing.T) {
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
	if err := s.follower.ExecuteAfterRun(t.Context(), "Lectures", path); err != nil {
		t.Fatal(err)
	}
}

func TestARecordingChangedDuringItsRunIsStartedOnceMoreWhenTheRunsFail(t *testing.T) {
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

func TestTheEndOfTheRunOfAnUnchangedRecordingStartsNothing(t *testing.T) {
	s := newScene(t, ohm)
	s.update(t)
	s.addChange(host.EventFileAdded, 2, faraday)

	s.endRun(t, ohm)

	s.checkStartedPaths(t, ohm)
}

func TestAnUpdateReturnsTheErrorOfTheFolder(t *testing.T) {
	for call, isFeedRead := range map[string]bool{"Read " + feed.PendingFile: false, "Write " + feed.CursorFile: false, "Write " + feed.PendingFile: true} {
		t.Run(call, func(t *testing.T) {
			s := newScene(t, ohm)
			s.space.Folder.SetError(call, errDisk)

			if err := s.follower.Execute(t.Context(), "Lectures"); !errors.Is(err, errDisk) {
				t.Errorf("Execute = %v, want %v", err, errDisk)
			}
			if queries := s.space.Feed.ListQueries(); (len(queries) != 0) != isFeedRead {
				t.Errorf("the feed was read with %+v, want it read: %v", queries, isFeedRead)
			}
			s.checkStartedPaths(t)
		})
	}
}

// scriptedFeed returns the pages and the errors it is given in the order of the reads.
type scriptedFeed struct {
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
			follower := newFollower(testsupport.NewSpace("Lectures"), tc.feed, newRuns(), func(string, error) {})

			if err := follower.Execute(t.Context(), "Lectures"); !errors.Is(err, errFeed) {
				t.Errorf("Execute = %v, want %v", err, errFeed)
			}
		})
	}
}

func TestAnUpdateReturnsTheErrorOfAskingForARun(t *testing.T) {
	s := newScene(t, ohm)
	s.update(t)
	s.runs.finish(ohm, false)
	errRun := errors.New("the runs cannot be read")
	s.runs.runningErr = errRun

	if err := s.follower.Execute(t.Context(), "Lectures"); !errors.Is(err, errRun) {
		t.Errorf("Execute = %v, want %v", err, errRun)
	}
}

func TestARunThatCalledRetryIsStartedAgainOnTheNextUpdate(t *testing.T) {
	s := newScene(t, ohm)
	s.update(t)

	s.runs.retries[ohm]()
	s.update(t)
	s.checkStartedPaths(t, ohm)
	s.runs.finish(ohm, false)
	s.update(t)

	s.checkStartedPaths(t, ohm, ohm)
}

func TestARecordingWhoseRunCalledRetryStaysPendingWhileItCannotBeStarted(t *testing.T) {
	s := newScene(t, ohm)
	s.update(t)
	pending := s.space.Folder.GetFile(feed.PendingFile)

	s.runs.retries[ohm]()
	s.runs.finish(ohm, false)
	s.runs.failing[ohm] = true
	s.update(t)

	if got := s.space.Folder.GetFile(feed.PendingFile); got != pending {
		t.Errorf("the pending file is %s, want the recording in it still as in %s", got, pending)
	}
	s.runs.failing[ohm] = false
	s.update(t)
	s.checkStartedPaths(t, ohm, ohm)
}

func (s *scene) checkPendingFiles(t *testing.T, want map[int64]string) {
	t.Helper()
	files, isRead := (pendingjson.Codec{}).ParseFiles([]byte(s.space.Folder.GetFile(feed.PendingFile)))
	if !isRead || !maps.Equal(files, want) {
		t.Errorf("the pending file holds %v, want %v", files, want)
	}
}

func TestARecordingIsPendingUntilItsTextIsMade(t *testing.T) {
	s := newScene(t, ohm)

	s.update(t)
	s.checkPendingFiles(t, map[int64]string{1: ohm})
	s.runs.finish(ohm, true)
	s.update(t)

	s.checkPendingFiles(t, map[int64]string{})
}

// brokenFormat is the format of a pending file that cannot be written.
type brokenFormat struct {
	pendingjson.Codec
}

var errFormat = errors.New("the format cannot hold the files")

func (brokenFormat) EncodeFiles(map[int64]string) ([]byte, error) { return nil, errFormat }

func TestAPendingFileThatCannotBeEncodedFailsTheUpdate(t *testing.T) {
	s := newScene(t, ohm)
	follower := feed.New(func(domain.VaultID) feed.Vault {
		return feed.Vault{Feed: s.space.Feed, Store: s.space.Folder, Pending: brokenFormat{Codec: pendingjson.Codec{}}}
	}, func(context.Context, domain.VaultID) feed.Runs { return s.runs }, func(string, error) {})

	if err := follower.Execute(t.Context(), "Lectures"); !errors.Is(err, errFormat) {
		t.Errorf("Execute = %v, want %v", err, errFormat)
	}
	if got := s.space.Folder.GetFile(feed.PendingFile); got != "" {
		t.Errorf("the pending file is %s, want none written", got)
	}
}

func TestARunWhoseEndCouldNotBeStoredIsNotStartedAgain(t *testing.T) {
	s := newScene(t, ohm)
	s.update(t)
	s.runs.finish(ohm, false)
	s.space.Folder.SetError("Write "+feed.PendingFile, errDisk)

	if err := s.follower.Execute(t.Context(), "Lectures"); !errors.Is(err, errDisk) {
		t.Fatalf("Execute = %v, want %v", err, errDisk)
	}
	s.space.Folder.SetError("Write "+feed.PendingFile, nil)
	s.update(t)

	s.checkStartedPaths(t, ohm)
}

func TestAPendingFileOfAnotherVersionStartsEveryRecording(t *testing.T) {
	s := newScene(t, ohm)
	s.space.Folder.SetFile(feed.PendingFile, `{"version":2,"files":{}}`)

	s.update(t)

	s.checkStartedPaths(t, ohm)
}

func TestARecordingRenamedToAnotherKindIsNotStarted(t *testing.T) {
	s := newScene(t, ohm)
	s.runs.failing[ohm] = true
	s.update(t)

	s.addChange(host.EventFileMoved, 1, "lectures/ohm.mp3.bak")
	s.runs.failing[ohm] = false
	s.update(t)

	s.checkStartedPaths(t)
	s.checkPendingFiles(t, map[int64]string{})
}

func TestARecordingMovedBackAfterItsRunEndedWithoutTextIsStartedAgain(t *testing.T) {
	s := newScene(t, ohm)
	s.update(t)
	s.runs.finish(ohm, false)
	s.update(t)

	s.space.Feed.SetPage(getCursor(s.seq), host.FileChangePage{Next: getCursor(s.seq + 2), Changes: []host.FileChange{
		{SourceID: 1, Path: "physics/ohm.mp3", Event: host.EventFileMoved, Seq: s.seq + 1}, {SourceID: 1, Path: ohm, Event: host.EventFileMoved, Seq: s.seq + 2},
	}})
	s.update(t)

	s.checkStartedPaths(t, ohm, ohm)
}

func TestARecordingRemovedWhileTheFeedWasRebuiltIsNotStarted(t *testing.T) {
	s := newScene(t, ohm)
	s.runs.failing[ohm] = true
	s.update(t)

	s.resetFeed()
	s.runs.failing[ohm] = false
	s.update(t)

	s.checkStartedPaths(t)
}

func TestAnUpdateThatEndsNoRunDoesNotWriteThePendingFile(t *testing.T) {
	s := newScene(t, ohm)
	s.update(t)
	s.space.Folder.SetError("Write "+feed.PendingFile, errDisk)

	s.update(t)
}
