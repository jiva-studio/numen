package feed_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"

	"github.com/jiva-studio/numen/plugins/connections-compute/backend/internal/adapter/pendingjson"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/usecase/feed"
)

// faultyStore is the plugin's store folder of a vault whose reads of a file fail while refused, and whose next
// writes of a file fail as often as armed.
type faultyStore struct {
	*hosttest.Store
	mu         sync.Mutex
	readErrs   map[string]error
	writeFails map[string]int
}

func newFaultyStore(store *hosttest.Store) *faultyStore {
	return &faultyStore{Store: store, mu: sync.Mutex{}, readErrs: map[string]error{}, writeFails: map[string]int{}}
}

func (f *faultyStore) Read(ctx context.Context, name string) ([]byte, error) {
	f.mu.Lock()
	err := f.readErrs[name]
	f.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return f.Store.Read(ctx, name)
}

func (f *faultyStore) Write(ctx context.Context, name string, content []byte) error {
	f.mu.Lock()
	isFailed := f.writeFails[name] > 0
	if isFailed {
		f.writeFails[name]--
	}
	f.mu.Unlock()
	if isFailed {
		return errors.New("the disk is full")
	}
	return f.Store.Write(ctx, name, content)
}

func (f *faultyStore) refuseReading(name string, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.readErrs[name] = err
}

func (f *faultyStore) failNextWrite(name string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.writeFails[name]++
}

func newFollowerOver(s *scene, store *faultyStore) *feed.Follower {
	return feed.New(func(domain.VaultID) feed.Vault {
		return feed.Vault{Feed: s.feed, Store: store, Pending: pendingjson.Codec{}}
	}, s.runs, func(_ string, err error) { s.reported = append(s.reported, err) })
}

func TestAPendingFileTheStoreCannotReadFailsTheUpdate(t *testing.T) {
	s := newScene(t, "lectures/ohm.mp3")
	store := newFaultyStore(s.store)
	unreadable := errors.New("the store is unreadable")
	store.refuseReading(feed.PendingFile, unreadable)

	err := newFollowerOver(s, store).Execute(t.Context(), "Lectures")

	if !errors.Is(err, unreadable) {
		t.Errorf("the update answered %v, want the failure of the store", err)
	}
	s.checkStartedPaths(t)
}

func TestACursorTheStoreCannotForgetFailsTheUpdate(t *testing.T) {
	s := newScene(t, "lectures/ohm.mp3")
	store := newFaultyStore(s.store)
	store.failNextWrite(feed.CursorFile)

	if err := newFollowerOver(s, store).Execute(t.Context(), "Lectures"); err == nil {
		t.Error("an update whose cursor was not forgotten succeeded")
	}
	s.checkStartedPaths(t)
}

func TestARunWhoseEndTheStoreRefusedIsNotStartedAgain(t *testing.T) {
	s := newScene(t, "lectures/ohm.mp3")
	store := newFaultyStore(s.store)
	follower := newFollowerOver(s, store)
	if err := follower.Execute(t.Context(), "Lectures"); err != nil {
		t.Fatal(err)
	}
	s.runs.finish("lectures/ohm.mp3", false)
	store.failNextWrite(feed.PendingFile)

	if err := follower.Execute(t.Context(), "Lectures"); err == nil {
		t.Fatal("an update whose pending file was not written succeeded")
	}
	if err := follower.Execute(t.Context(), "Lectures"); err != nil {
		t.Fatal(err)
	}

	s.checkStartedPaths(t, "lectures/ohm.mp3")
}

func TestAPendingFileOfAnotherVersionWalksEveryRecording(t *testing.T) {
	s := newScene(t, "lectures/ohm.mp3")
	s.store.WriteFile(feed.PendingFile, []byte(`{"version":2,"files":{}}`))

	s.update(t)

	s.checkStartedPaths(t, "lectures/ohm.mp3")
}

func TestAMovedRecordingThatDidNotStartIsStartedAtItsNewPath(t *testing.T) {
	s := newScene(t, "lectures/ohm.mp3")
	s.runs.failing["lectures/ohm.mp3"] = true
	s.update(t)

	if _, err := s.vault.MoveNotes(t.Context(), []string{"lectures/ohm.mp3"}, "physics"); err != nil {
		t.Fatal(err)
	}
	s.update(t)

	s.checkStartedPaths(t, "physics/ohm.mp3")
}

func TestARecordingRenamedToAnotherKindIsNotStarted(t *testing.T) {
	s := newScene(t, "lectures/ohm.mp3")
	s.runs.failing["lectures/ohm.mp3"] = true
	s.update(t)

	if _, err := s.vault.MoveFile(t.Context(), "lectures/ohm.mp3", "lectures/ohm.mp3.bak", nil); err != nil {
		t.Fatal(err)
	}
	s.runs.failing["lectures/ohm.mp3"] = false
	s.update(t)

	s.checkStartedPaths(t)
}

func TestARecordingMovedBackAfterItsRunEndedWithoutTextIsStartedAgain(t *testing.T) {
	s := newScene(t, "lectures/ohm.mp3")
	s.update(t)
	s.runs.finish("lectures/ohm.mp3", false)
	s.update(t)

	for _, move := range [][2]string{{"lectures/ohm.mp3", "physics"}, {"physics/ohm.mp3", "lectures"}} {
		if _, err := s.vault.MoveNotes(t.Context(), []string{move[0]}, move[1]); err != nil {
			t.Fatal(err)
		}
	}
	s.update(t)

	s.checkStartedPaths(t, "lectures/ohm.mp3", "lectures/ohm.mp3")
}

// queriedFeed is a feed that answers each read with the next page and keeps the cursor each read started from.
type queriedFeed struct {
	pages  []host.FileChangePage
	sinces []host.FileChangeCursor
}

func (f *queriedFeed) ListFileChanges(_ context.Context, q host.FileChangeQuery) (host.FileChangePage, error) {
	f.sinces = append(f.sinces, q.Since)
	if len(f.pages) == 0 {
		return host.FileChangePage{}, nil
	}
	page := f.pages[0]
	f.pages = f.pages[1:]
	return page, nil
}

func added(id int64, path string) host.FileChange {
	return host.FileChange{Event: host.EventFileAdded, Path: path, SourceID: id}
}

func newWalk(t *testing.T, pages ...host.FileChangePage) (*queriedFeed, *recordedRuns, error) {
	t.Helper()
	walked := &queriedFeed{pages: append([]host.FileChangePage{{IsReset: true}, {Next: host.FileChangeCursor{FeedID: "f1"}}}, pages...)}
	runs := newRuns()
	follower := feed.New(func(domain.VaultID) feed.Vault {
		return feed.Vault{Feed: walked, Store: hosttest.New("Lectures").Store(), Pending: pendingjson.Codec{}}
	}, runs, func(string, error) {})
	return walked, runs, follower.Execute(t.Context(), "Lectures")
}

func TestAWalkReadsEachPageFromTheEndOfThePageBefore(t *testing.T) {
	first := host.FileChangeCursor{FeedID: "f1", Seq: 4}
	walked, runs, err := newWalk(t,
		host.FileChangePage{Changes: []host.FileChange{added(1, "lectures/ohm.mp3")}, Next: first, HasMore: true},
		host.FileChangePage{Changes: []host.FileChange{added(2, "lectures/faraday.mp3")}, Next: host.FileChangeCursor{FeedID: "f1", Seq: 9}},
	)

	if err != nil {
		t.Fatal(err)
	}
	if len(walked.sinces) < 4 || walked.sinces[3] != first {
		t.Errorf("the walk read from %v, want the second page from %v", walked.sinces, first)
	}
	if started := runs.getStartedPaths(); len(started) != 2 {
		t.Errorf("started %v, want both recordings", started)
	}
}

// resetWalkFeed is a feed that was rebuilt before the cursor was kept and is rebuilt again under every walk of its
// files.
type resetWalkFeed struct{}

func (resetWalkFeed) ListFileChanges(_ context.Context, q host.FileChangeQuery) (host.FileChangePage, error) {
	head := host.FileChangeCursor{FeedID: "f1", Seq: 3}
	switch q.Since {
	case host.FileChangeCursor{}:
		return host.FileChangePage{Next: head, IsReset: true}, nil
	case head:
		return host.FileChangePage{Next: head}, nil
	}
	return host.FileChangePage{Next: host.FileChangeCursor{FeedID: "f2", Seq: 1}, IsReset: true}, nil
}

func TestAWalkStopsAtAResetAndReportsIt(t *testing.T) {
	var reported []error
	follower := feed.New(func(domain.VaultID) feed.Vault {
		return feed.Vault{Feed: resetWalkFeed{}, Store: hosttest.New("Lectures").Store(), Pending: pendingjson.Codec{}}
	}, newRuns(), func(_ string, err error) { reported = append(reported, err) })

	if err := follower.Execute(t.Context(), "Lectures"); err != nil {
		t.Fatal(err)
	}
	if len(reported) != 1 {
		t.Errorf("reported %v, want the reset of the walk once", reported)
	}
}

func TestARecordingRemovedWhileTheFeedWasRebuiltIsNotStarted(t *testing.T) {
	s := newScene(t, "lectures/ohm.mp3")
	s.runs.failing["lectures/ohm.mp3"] = true
	s.update(t)

	s.vault.Remove("lectures/ohm.mp3")
	s.vault.ResetFeed()
	s.runs.failing["lectures/ohm.mp3"] = false
	s.update(t)

	s.checkStartedPaths(t)
}

func TestAnUpdateThatEndsNoRunDoesNotWriteThePendingFile(t *testing.T) {
	s := newScene(t, "lectures/ohm.mp3")
	store := newFaultyStore(s.store)
	follower := newFollowerOver(s, store)
	if err := follower.Execute(t.Context(), "Lectures"); err != nil {
		t.Fatal(err)
	}
	store.failNextWrite(feed.PendingFile)

	if err := follower.Execute(t.Context(), "Lectures"); err != nil {
		t.Errorf("an update with the run still going answered %v, want nothing written", err)
	}
}
