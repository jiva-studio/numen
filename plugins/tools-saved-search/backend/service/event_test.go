package service_test

import (
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/domain/resultcache"
)

func addWinterNote(f *fixture) {
	f.feed.add(host.EventFileIndexed, 2, "Harbor/Winter.md", "winter")
	f.vault.WriteFile("Harbor/Winter.md", "# Winter\n\n"+winterText+"\n")
	f.searches.SetAnswer(stormsQuery, getStormsAnswer(mooringText, passage("Harbor/Winter.md", "Winter", winterText, 0.5)))
}

func TestOnlyIndexedFilesAndRemovalsRefreshExistingResults(t *testing.T) {
	f := newFixture(t, 0)
	f.addStormsNote()
	f.handleFilesChanged(t)
	f.feed.add(host.EventFileAdded, 2, "Harbor/Winter.md", "winter")
	f.handleFilesChanged(t)
	if got := f.getStartCount(); got != 1 {
		t.Fatalf("searches before indexing = %d, want 1", got)
	}

	addWinterNote(f)
	f.handleFilesChanged(t)
	f.handleFilesChanged(t)
	if got := f.getStartCount(); got != 2 {
		t.Fatalf("searches after two deliveries = %d, want 2", got)
	}
	if got := getResultPaths(f.getResults(t, stormsPath)); !slices.Contains(got, "Harbor/Winter.md") {
		t.Errorf("results = %v, want the new match", got)
	}

	f.feed.add(host.EventFileRemoved, 2, "Harbor/Winter.md", "")
	f.searches.SetAnswer(stormsQuery, getStormsAnswer(mooringText))
	f.handleFilesChanged(t)
	if got := getResultPaths(f.getResults(t, stormsPath)); slices.Contains(got, "Harbor/Winter.md") {
		t.Errorf("results = %v, want the removed file gone", got)
	}
}

func TestAReindexedFileWithTheSameTextRefreshesTheSearch(t *testing.T) {
	f := newFixture(t, 0)
	f.addStormsNote()
	f.handleFilesChanged(t)
	f.feed.recipe = "another model"
	f.feed.add(host.EventFileIndexed, 1, "Harbor/Gale.md", "gale")
	f.handleFilesChanged(t)
	if got := f.getStartCount(); got != 2 {
		t.Errorf("searches = %d, want 2 after the model changed", got)
	}
}

func TestChangesDuringTheFirstRunStayPending(t *testing.T) {
	f := newFixture(t, 0)
	f.addStormsNote()
	started := make(chan struct{})
	release := f.searches.HoldSearch(stormsQuery)
	defer release()
	f.search.setHooks(sync.OnceFunc(func() { close(started) }), nil)
	if err := f.app.HandleEvent(t.Context(), filesChangedEvent); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("the first search did not start")
	}
	addWinterNote(f)
	if err := f.app.HandleEvent(t.Context(), filesChangedEvent); err != nil {
		t.Fatal(err)
	}
	release()
	f.app.Wait()
	if got := f.getStartCount(); got != 2 {
		t.Errorf("searches = %d, want a second run for the file indexed during the first", got)
	}
}

func TestARepeatedBatchAfterLosingTheCursorDoesNotRunTheSearchAgain(t *testing.T) {
	f := newFixture(t, 0)
	f.addStormsNote()
	f.handleFilesChanged(t)
	cursor, err := f.store.Read(t.Context(), "search.cursor")
	if err != nil {
		t.Fatal(err)
	}
	addWinterNote(f)
	f.handleFilesChanged(t)
	if err := f.store.Write(t.Context(), "search.cursor", cursor); err != nil {
		t.Fatal(err)
	}
	f.handleFilesChanged(t)
	if got := f.getStartCount(); got != 2 {
		t.Errorf("searches = %d, want a single run per indexed file", got)
	}
}

func TestAChangeOfTheRerankingSettingRerunsOnlyRerankedSearches(t *testing.T) {
	f := newFixture(t, 0)
	f.feed.reranking = "local"
	answer := getStormsAnswer(mooringText)
	answer.ScoreKind, answer.Reranks = "rerank", []host.SearchRerank{{ConnectionName: "Local"}}
	f.searches.SetAnswer(stormsQuery, answer)
	f.addStormsNote()
	f.vault.WriteFile("Harbor/Words.md", formatSearchNote("01JCX6Q4ZB3W8N2V7T5R9K1M0W", wordsQuery))
	f.handleFilesChanged(t)
	f.handleFilesChanged(t)
	if got := f.getStartCount(); got != 2 {
		t.Fatalf("searches with an unchanged setting = %d, want 2", got)
	}

	f.feed.reranking = "cloud"
	f.handleFilesChanged(t)
	f.handleFilesChanged(t)

	started := f.searches.ListStarted()
	if len(started) != 3 || started[2].Query != stormsQuery {
		t.Errorf("searches after changing the setting = %+v, want one more run of the reranked search", started)
	}
}

func TestAWordSearchWorksWithoutAnEmbeddingModel(t *testing.T) {
	f := newFixture(t, 0)
	f.feed.recipe = ""
	f.vault.WriteFile(stormsPath, formatSearchNote(stormsID, wordsQuery))
	f.handleFilesChanged(t)
	if got := f.getStartCount(); got != 1 {
		t.Errorf("searches = %d, want one word search", got)
	}
}

func TestResetComparesTheIndexedFilesAndTheModel(t *testing.T) {
	f := newFixture(t, 0)
	f.addStormsNote()
	f.handleFilesChanged(t)
	f.feed.id = "rebuilt"
	f.handleFilesChanged(t)
	if got := f.getStartCount(); got != 1 {
		t.Fatalf("searches after an unchanged reset = %d, want 1", got)
	}
	f.feed.id = "second rebuild"
	f.feed.add(host.EventFileIndexed, 1, "Harbor/Gale.md", "new text")
	f.handleFilesChanged(t)
	if got := f.getStartCount(); got != 2 {
		t.Fatalf("searches after a changed reset = %d, want 2", got)
	}
	f.feed.id = "third rebuild"
	f.feed.recipe = "another model"
	f.handleFilesChanged(t)
	if got := f.getStartCount(); got != 3 {
		t.Errorf("searches after changing the model = %d, want 3", got)
	}
}

func TestHandleEventMarksTheSearchesOfTheVaultAndRunsTheDueOnes(t *testing.T) {
	f := newFixture(t, 10)
	f.addStormsNote()
	f.handleFilesChanged(t)
	if record := f.readRecord(t, stormsID); len(record.Results) != 2 {
		t.Fatalf("record = %+v, want the first run of the search without a cache", record)
	}

	addWinterNote(f)
	markedAt := f.clock.Advance(time.Minute)
	f.handleFilesChanged(t)

	record := f.readRecord(t, stormsID)
	if record.StaleSince == nil || !record.StaleSince.Equal(markedAt) || slices.ContainsFunc(record.Results, func(r resultcache.Result) bool { return r.Path == "Harbor/Winter.md" }) {
		t.Errorf("record = %+v, want the search marked stale and not run within the cooldown", record)
	}

	f.clock.Set(getStartTime().Add(10 * time.Minute))
	f.handleFilesChanged(t)

	if got := getResultPaths(f.getResults(t, stormsPath)); !slices.Contains(got, "Harbor/Winter.md") {
		t.Errorf("results = %v at the end of the cooldown, want the new note included", got)
	}
}

func TestHandleEventIgnoresAnotherEvent(t *testing.T) {
	f := newFixture(t, 0)
	f.addStormsNote()

	for _, event := range []string{"onStartup", "onSearchSourceReady:" + testVault, "onIndexChanged:" + testVault} {
		if err := f.app.HandleEvent(t.Context(), event); err != nil {
			t.Errorf("HandleEvent(%q) = %v, want nil", event, err)
		}
	}

	if f.getStartCount() != 0 {
		t.Errorf("%d searches for other events, want none", f.getStartCount())
	}
	if files, err := f.store.List(t.Context()); err != nil || len(files) != 0 {
		t.Errorf("store = %v, %v, want nothing written", files, err)
	}
}

func TestHandleEventReturnsBeforeTheBatchEnds(t *testing.T) {
	f := newFixture(t, 0)
	f.addStormsNote()
	release := f.searches.HoldSearch(stormsQuery)
	defer release()

	returned := make(chan error, 1)
	go func() { returned <- f.app.HandleEvent(t.Context(), filesChangedEvent) }()

	select {
	case err := <-returned:
		if err != nil {
			t.Fatalf("HandleEvent = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("HandleEvent waits for the held search, want it to return at once")
	}
	if _, err := f.store.Read(t.Context(), stormsID+".json"); !errors.Is(err, host.ErrNotExist) {
		t.Errorf("result while the search is held = %v, want no cached results yet", err)
	}
	release()
	f.app.Wait()
	if record := f.readRecord(t, stormsID); len(record.Results) != 2 {
		t.Errorf("record = %+v, want the batch to run the search after the event returned", record)
	}
}

func TestCloseCancelsAndWaitsForBackgroundDueRuns(t *testing.T) {
	f := newFixture(t, 0)
	f.addStormsNote()
	release := f.searches.HoldSearch(stormsQuery)
	defer release()

	searchEntered := make(chan struct{})
	removeEntered := make(chan struct{})
	allowRemove := make(chan struct{})
	var isRemoved atomic.Bool
	f.search.setHooks(
		sync.OnceFunc(func() { close(searchEntered) }),
		sync.OnceFunc(func() {
			close(removeEntered)
			<-allowRemove
			isRemoved.Store(true)
		}),
	)

	if err := f.app.HandleEvent(t.Context(), filesChangedEvent); err != nil {
		t.Fatalf("HandleEvent = %v", err)
	}
	select {
	case <-searchEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("background search did not start")
	}

	var wasRemovedAtClose atomic.Bool
	shutdownErr := make(chan error, 1)
	ctx := t.Context()
	go func() {
		err := f.shutdown(ctx)
		wasRemovedAtClose.Store(isRemoved.Load())
		shutdownErr <- err
	}()

	select {
	case <-removeEntered:
	case <-time.After(5 * time.Second):
		close(allowRemove)
		t.Fatal("Shutdown did not cancel the running background search")
	}
	close(allowRemove)
	if err := <-shutdownErr; err != nil {
		t.Fatalf("Shutdown = %v", err)
	}

	if !wasRemovedAtClose.Load() {
		t.Fatal("Shutdown returned before the background search stopped")
	}
	if finished := f.tasks.ListFinished(); len(finished) != 1 {
		t.Errorf("finished tasks = %v after Shutdown, want the one of the refresh", finished)
	}
	if _, err := f.store.Read(t.Context(), stormsID+".json"); !errors.Is(err, host.ErrNotExist) {
		t.Errorf("result after Shutdown = %v, want no cached results", err)
	}
}
