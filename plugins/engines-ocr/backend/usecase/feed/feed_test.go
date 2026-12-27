package feed_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"

	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/progress"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/internal/adapter/pendingjson"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/internal/adapter/progressjson"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/usecase/feed"
)

// recordedRuns is the recognitions of a process: the files it started, those running, and those
// whose text the vault holds. A start of a file in failing fails.
type recordedRuns struct {
	mu       sync.Mutex
	started  []string
	canceled []string
	running  map[string]bool
	done     map[string]bool
	failing  map[string]bool
}

func newRuns(done ...string) *recordedRuns {
	r := &recordedRuns{running: map[string]bool{}, done: map[string]bool{}, failing: map[string]bool{}}
	for _, path := range done {
		r.done[path] = true
	}
	return r
}

func (r *recordedRuns) Start(_ context.Context, _ domain.VaultID, path string) (feed.State, error) {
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

func (r *recordedRuns) IsRunning(_ context.Context, _ domain.VaultID, path string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running[path], nil
}

func (r *recordedRuns) Cancel(_ domain.VaultID, path string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.canceled = append(r.canceled, path)
	delete(r.running, path)
}

func (r *recordedRuns) getCanceledPaths() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.canceled)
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

// readFeed is the feed of a vault, recording the changes each read returned.
type readFeed struct {
	*hosttest.Vault
	mu   sync.Mutex
	read []host.FileChange
}

func (r *readFeed) ListFileChanges(ctx context.Context, q host.FileChangeQuery) (host.FileChangePage, error) {
	page, err := r.Vault.ListFileChanges(ctx, q)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.read = append(r.read, page.Changes...)
	return page, err
}

func (r *readFeed) take() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, 0, len(r.read))
	for _, one := range r.read {
		out = append(out, one.Path+" "+one.Event)
	}
	r.read = nil
	return out
}

type scene struct {
	vault    *hosttest.Vault
	feed     *readFeed
	store    *hosttest.Store
	runs     *recordedRuns
	follower *feed.Follower
	reported []error
}

func newScene(t *testing.T, files ...string) *scene {
	t.Helper()
	v := hosttest.New("Physics")
	for _, path := range files {
		v.WriteFile(path, "the bytes of "+path)
	}
	s := &scene{vault: v, feed: &readFeed{Vault: v}, store: v.Store()}
	s.restart(newRuns())
	return s
}

func (s *scene) restart(runs *recordedRuns) {
	s.runs = runs
	s.follower = feed.New(func(domain.VaultID) feed.Vault {
		return feed.Vault{Feed: s.feed, Store: s.store, Pending: pendingjson.Codec{}, Records: progressjson.Codec{}}
	}, runs,
		func(_ string, err error) { s.reported = append(s.reported, err) })
}

func (s *scene) update(t *testing.T) {
	t.Helper()
	if err := s.follower.Execute(t.Context(), "Physics"); err != nil {
		t.Fatal(err)
	}
}

func (s *scene) checkStartedPaths(t *testing.T, want ...string) {
	t.Helper()
	if got := s.runs.getStartedPaths(); !slices.Equal(got, want) {
		t.Errorf("started %v, want %v", got, want)
	}
}

func TestANewScanIsStartedOnce(t *testing.T) {
	s := newScene(t, "books/ohm.pdf", "notes/ohm.md")
	s.update(t)
	s.checkStartedPaths(t, "books/ohm.pdf")

	s.update(t)
	s.runs.finish("books/ohm.pdf", true)
	s.update(t)
	s.vault.WriteFile("photos/board.png", "a photo of the board")
	s.update(t)

	s.checkStartedPaths(t, "books/ohm.pdf", "photos/board.png")
}

func TestAChangedScanIsStartedAgain(t *testing.T) {
	s := newScene(t, "books/ohm.pdf")
	s.update(t)
	s.runs.finish("books/ohm.pdf", false)
	s.update(t)

	s.vault.WriteFile("books/ohm.pdf", "the second edition")
	s.update(t)

	s.checkStartedPaths(t, "books/ohm.pdf", "books/ohm.pdf")
}

func TestAScanChangedDuringItsRunIsStartedAgainAfterTheRun(t *testing.T) {
	s := newScene(t, "books/ohm.pdf")
	s.update(t)

	s.vault.WriteFile("books/ohm.pdf", "the second edition")
	s.update(t)
	s.runs.finish("books/ohm.pdf", false)
	s.update(t)

	s.checkStartedPaths(t, "books/ohm.pdf", "books/ohm.pdf")
}

func TestAMovedScanIsNotRecognizedAgain(t *testing.T) {
	s := newScene(t, "books/ohm.pdf")
	s.update(t)
	s.runs.finish("books/ohm.pdf", true)
	s.update(t)

	if _, err := s.vault.MoveNotes(t.Context(), []string{"books/ohm.pdf"}, "physics"); err != nil {
		t.Fatal(err)
	}
	s.runs.finish("physics/ohm.pdf", true)
	s.feed.take()
	s.update(t)

	s.checkStartedPaths(t, "books/ohm.pdf")
	if read := s.feed.take(); !slices.Equal(read, []string{"physics/ohm.pdf file.moved"}) {
		t.Errorf("read %v, want the move alone", read)
	}
}

func TestARemovedScanIsNotStarted(t *testing.T) {
	s := newScene(t, "books/ohm.pdf")
	s.runs.failing["books/ohm.pdf"] = true
	s.update(t)
	if len(s.reported) != 1 {
		t.Fatalf("reported %v, want the failed start", s.reported)
	}

	s.vault.Remove("books/ohm.pdf")
	s.runs.failing["books/ohm.pdf"] = false
	s.update(t)
	s.restart(newRuns())
	s.update(t)

	s.checkStartedPaths(t)
}

func TestABatchAppliedTwiceStartsNothingMore(t *testing.T) {
	s := newScene(t, "books/ohm.pdf")
	s.update(t)
	cursor, err := s.store.Read(t.Context(), feed.CursorFile)
	if err != nil {
		t.Fatal(err)
	}
	s.vault.WriteFile("books/faraday.pdf", "the bytes of Faraday")
	s.update(t)

	s.store.WriteFile(feed.CursorFile, cursor)
	s.update(t)
	s.runs.finish("books/faraday.pdf", true)
	s.store.WriteFile(feed.CursorFile, cursor)
	s.update(t)

	s.checkStartedPaths(t, "books/ohm.pdf", "books/faraday.pdf")
}

func TestAnUpdateThatFailedIsRetriedOnTheNextUpdate(t *testing.T) {
	s := newScene(t, "books/ohm.pdf")
	s.update(t)
	s.vault.WriteFile("books/faraday.pdf", "the bytes of Faraday")
	s.store.Refuse(feed.CursorFile, errors.New("disk full"))

	if err := s.follower.Execute(t.Context(), "Physics"); err == nil {
		t.Fatal("an update whose cursor was not written succeeded")
	}
	s.store.Refuse(feed.CursorFile, nil)
	s.update(t)
	s.update(t)

	s.checkStartedPaths(t, "books/ohm.pdf", "books/faraday.pdf")
}

func TestAResetStartsOnlyTheScansWithoutText(t *testing.T) {
	s := newScene(t, "books/ohm.pdf", "books/faraday.pdf")
	s.restart(newRuns("books/ohm.pdf"))
	s.update(t)
	s.checkStartedPaths(t, "books/faraday.pdf")
	s.runs.finish("books/faraday.pdf", true)

	s.vault.ResetFeed()
	s.update(t)

	s.checkStartedPaths(t, "books/faraday.pdf")
}

func TestARestartReadsOnlyTheChangesAfterTheCursor(t *testing.T) {
	s := newScene(t, "books/ohm.pdf")
	s.update(t)
	s.runs.finish("books/ohm.pdf", true)
	s.update(t)

	s.restart(newRuns("books/ohm.pdf"))
	s.vault.WriteFile("books/faraday.pdf", "the bytes of Faraday")
	s.feed.take()
	s.update(t)

	s.checkStartedPaths(t, "books/faraday.pdf")
	if read := s.feed.take(); !slices.Equal(read, []string{"books/faraday.pdf file.added"}) {
		t.Errorf("read %v, want the new scan alone", read)
	}
}

func TestARestartStartsAgainARecognitionThatDidNotEnd(t *testing.T) {
	s := newScene(t, "books/ohm.pdf")
	s.update(t)

	s.restart(newRuns())
	s.update(t)

	s.checkStartedPaths(t, "books/ohm.pdf")
}

func TestARecognitionThatEndedWithoutTextIsNotStartedAgain(t *testing.T) {
	s := newScene(t, "books/ohm.pdf")
	s.update(t)
	s.runs.finish("books/ohm.pdf", false)

	s.update(t)
	s.vault.WriteFile("photos/board.png", "a photo of the board")
	s.update(t)

	s.checkStartedPaths(t, "books/ohm.pdf", "photos/board.png")
}

func (s *scene) writeProgressRecord(t *testing.T, rec *progress.Record) string {
	t.Helper()
	raw, err := (progressjson.Codec{}).EncodeRecord(rec)
	if err != nil {
		t.Fatal(err)
	}
	name := progress.GetRecordName(rec.Path)
	s.store.WriteFile(name, raw)
	return name
}

func (s *scene) hasStoreFile(t *testing.T, name string) bool {
	t.Helper()
	_, err := s.store.Read(t.Context(), name)
	if errors.Is(err, host.ErrNotExist) {
		return false
	}
	if err != nil {
		t.Fatal(err)
	}
	return true
}

func TestARemovedScanDeletesItsProgressRecordAndCancelsARunningRecognition(t *testing.T) {
	s := newScene(t, "books/failed.pdf", "books/partway.pdf", "books/kept.pdf")
	s.update(t)
	s.runs.finish("books/failed.pdf", false)

	failedRecord := s.writeProgressRecord(t, &progress.Record{
		Path: "books/failed.pdf", InputHash: "h1", Failure: "corrupt pdf",
	})
	partwayRecord := s.writeProgressRecord(t, &progress.Record{
		Path: "books/partway.pdf", InputHash: "h2", PageCount: 16,
		Pages: [][]progress.Part{{{Text: "page 1\n\n"}}},
	})
	keptRecord := s.writeProgressRecord(t, &progress.Record{
		Path: "books/kept.pdf", InputHash: "h3", PageCount: 16,
		Pages: [][]progress.Part{{{Text: "page 1\n\n"}}},
	})

	s.vault.Remove("books/failed.pdf")
	s.vault.Remove("books/partway.pdf")
	s.update(t)

	if s.hasStoreFile(t, failedRecord) {
		t.Error("progress record of failed deleted scan remained in store")
	}
	if s.hasStoreFile(t, partwayRecord) {
		t.Error("progress record of partway deleted scan remained in store")
	}
	if !s.hasStoreFile(t, keptRecord) {
		t.Error("progress record of scan still in vault was deleted")
	}
	if got := s.runs.getCanceledPaths(); !slices.Equal(got, []string{"books/failed.pdf", "books/partway.pdf"}) {
		t.Errorf("canceled = %v, want [books/failed.pdf books/partway.pdf]", got)
	}
}

func TestOrphanedProgressRecordsAreSweptOnStartAndOnReset(t *testing.T) {
	s := newScene(t, "books/kept.pdf")
	orphanFailed := s.writeProgressRecord(t, &progress.Record{
		Path: "books/gone-failed.pdf", InputHash: "h1", Failure: "corrupt pdf",
	})
	orphanPartway := s.writeProgressRecord(t, &progress.Record{
		Path: "books/gone-partway.pdf", InputHash: "h2", PageCount: 12,
		Pages: [][]progress.Part{{{Text: "page 1\n\n"}}},
	})
	keptRecord := s.writeProgressRecord(t, &progress.Record{
		Path: "books/kept.pdf", InputHash: "h3", PageCount: 12,
		Pages: [][]progress.Part{{{Text: "page 1\n\n"}}},
	})
	malformedRecord := "deadbeef.progress.json"
	s.store.WriteFile(malformedRecord, []byte("not json"))

	// First Execute sweeps orphaned progress records.
	s.update(t)

	if s.hasStoreFile(t, orphanFailed) {
		t.Error("orphaned failed progress record remained after first Execute")
	}
	if s.hasStoreFile(t, orphanPartway) {
		t.Error("orphaned partway progress record remained after first Execute")
	}
	if !s.hasStoreFile(t, keptRecord) {
		t.Error("progress record of file still in vault was deleted on first Execute")
	}
	if !s.hasStoreFile(t, malformedRecord) {
		t.Error("malformed progress record was deleted")
	}

	// A new orphan left behind before a restart (with an existing cursor) is swept on the first Execute.
	orphanBeforeRestart := s.writeProgressRecord(t, &progress.Record{
		Path: "books/gone-while-stopped.pdf", InputHash: "h5", Failure: "read error",
	})
	s.restart(newRuns())
	s.update(t)

	if s.hasStoreFile(t, orphanBeforeRestart) {
		t.Error("orphaned progress record remained after restart with existing cursor")
	}
	if !s.hasStoreFile(t, keptRecord) {
		t.Error("progress record of file still in vault was deleted after restart")
	}

	// A new orphan left behind before a feed reset is swept on reset.
	orphanAfterReset := s.writeProgressRecord(t, &progress.Record{
		Path: "books/gone-later.pdf", InputHash: "h4", Failure: "read error",
	})
	s.vault.ResetFeed()
	s.update(t)

	if s.hasStoreFile(t, orphanAfterReset) {
		t.Error("orphaned progress record remained after feed reset")
	}
	if !s.hasStoreFile(t, keptRecord) {
		t.Error("progress record of file still in vault was deleted on feed reset")
	}
}

func TestAMovedScanDeletesTheProgressRecordOfItsOldPath(t *testing.T) {
	s := newScene(t, "books/ohm.pdf")
	s.update(t)
	oldRecord := s.writeProgressRecord(t, &progress.Record{
		Path: "books/ohm.pdf", InputHash: "h1", PageCount: 16,
		Pages: [][]progress.Part{{{Text: "page 1\n\n"}}},
	})

	if _, err := s.vault.MoveNotes(t.Context(), []string{"books/ohm.pdf"}, "physics"); err != nil {
		t.Fatal(err)
	}
	s.update(t)

	if s.hasStoreFile(t, oldRecord) {
		t.Error("progress record of moved scan's old path remained in store")
	}
}

func (s *scene) endRun(t *testing.T, path string) {
	t.Helper()
	s.runs.finish(path, false)
	if err := s.follower.ExecuteAfterRun(t.Context(), "Physics", path); err != nil {
		t.Fatal(err)
	}
}

func TestAScanChangedDuringItsRunIsStartedOnceMoreWhenTheRunsFail(t *testing.T) {
	s := newScene(t, "books/ohm.pdf")
	s.update(t)
	s.vault.WriteFile("books/ohm.pdf", "the second edition")
	s.update(t)

	s.endRun(t, "books/ohm.pdf")
	s.checkStartedPaths(t, "books/ohm.pdf", "books/ohm.pdf")
	s.endRun(t, "books/ohm.pdf")
	s.update(t)

	s.checkStartedPaths(t, "books/ohm.pdf", "books/ohm.pdf")
}

func TestTheEndOfTheRunOfAnUnchangedScanStartsNothing(t *testing.T) {
	s := newScene(t, "books/ohm.pdf")
	s.update(t)
	s.vault.WriteFile("books/faraday.pdf", "the bytes of Faraday")

	s.endRun(t, "books/ohm.pdf")

	s.checkStartedPaths(t, "books/ohm.pdf")
}
