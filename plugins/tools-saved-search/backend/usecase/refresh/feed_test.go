package refresh

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/changes"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/domain/indexstate"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/internal/adapter/recordjson"
)

type indexFeed struct {
	pages   []host.FileChangePage
	queries []host.FileChangeQuery
	err     error
}

func (f *indexFeed) ListFileChanges(_ context.Context, query host.FileChangeQuery) (host.FileChangePage, error) {
	f.queries = append(f.queries, query)
	if len(f.pages) == 0 {
		if f.err == nil {
			return host.FileChangePage{}, errors.New("unexpected read after the last feed page")
		}
		return host.FileChangePage{}, f.err
	}
	page := f.pages[0]
	f.pages = f.pages[1:]
	return page, nil
}

func (r *fakeRig) setIndexFeed(feed *indexFeed) {
	v := r.batch.open(unitVault)
	v.Feed = feed
	v.IndexStates = recordjson.IndexCodec{}
	v.GetEmbeddingState = func(context.Context) (host.EmbeddingState, error) {
		return host.EmbeddingState{Recipe: "model"}, nil
	}
	v.GetRerankingRevision = func(context.Context) (string, error) { return "", nil }
	r.batch.open = func(domain.VaultID) Vault { return v }
}

func TestAReviewStartsAtTheBeginningOfTheFeed(t *testing.T) {
	head := host.FileChangeCursor{FeedID: "first", Seq: 8}
	feed := &indexFeed{pages: []host.FileChangePage{{Next: head}, {Next: head}}}
	state, err := readIndexedFiles(t.Context(), feed)
	if err != nil || state.FeedID != head.FeedID || state.Seq != 0 {
		t.Fatalf("empty index = %+v, err = %v, want sequence zero on %q", state, err, head.FeedID)
	}
	if len(feed.queries) != 2 {
		t.Fatalf("queries = %+v, want a head and a page", feed.queries)
	}
	for i, cursor := range []host.FileChangeCursor{{}, {FeedID: head.FeedID}} {
		query := feed.queries[i]
		if query.Since != cursor || query.Limit != 0 || !slices.Equal(query.Events, getIndexEvents()) {
			t.Errorf("query %d = %+v, want all index events from %+v", i, query, cursor)
		}
	}
}

func TestReviewReadsThroughTheLastFeedPage(t *testing.T) {
	first := host.FileChangeCursor{FeedID: "first", Seq: 1}
	last := host.FileChangeCursor{FeedID: "first", Seq: 2}
	feed := &indexFeed{pages: []host.FileChangePage{
		{Next: last},
		{Next: first, HasMore: true, Changes: []host.FileChange{{SourceID: 1, Event: host.EventFileIndexed, Path: "A.md", Seq: 1}}},
		{Next: last, Changes: []host.FileChange{{SourceID: 2, Event: host.EventFileIndexed, Path: "B.md", Seq: 2}}},
	}}
	state, err := readIndexedFiles(t.Context(), feed)
	if err != nil || state.Seq != last.Seq || len(state.Files) != 2 || state.Files[2].Path != "B.md" {
		t.Fatalf("review = %+v, %v", state, err)
	}
	if len(feed.queries) != 3 || feed.queries[2].Since != first {
		t.Errorf("feed queries = %+v, want the last page after %v", feed.queries, first)
	}
}

func TestAReviewFailurePreservesTheCursorAndIndex(t *testing.T) {
	failure := errors.New("feed unavailable")
	reset := host.FileChangePage{IsReset: true, Next: host.FileChangeCursor{FeedID: "first", Seq: 1}}
	head := host.FileChangePage{Next: reset.Next}
	for name, test := range map[string]struct {
		pages []host.FileChangePage
		want  error
	}{
		"head read failed":         {[]host.FileChangePage{reset}, failure},
		"page read failed":         {[]host.FileChangePage{reset, head}, failure},
		"feed reset during review": {[]host.FileChangePage{reset, head, reset}, changes.ErrReset},
	} {
		t.Run(name, func(t *testing.T) {
			rig := newFakeRig(t, 0)
			feed := &indexFeed{pages: test.pages, err: failure}
			rig.setIndexFeed(feed)
			if err := rig.batch.Follow(t.Context(), unitVault); !errors.Is(err, test.want) {
				t.Errorf("Follow = %v, want %v", err, test.want)
			}
			if len(feed.queries) > 3 || (name == "head read failed" && len(feed.queries) != 2) {
				t.Errorf("queries after failure = %+v, want no more reads", feed.queries)
			}
			if _, ok := rig.store.files[indexFile]; ok {
				t.Error("the failed review saved an index")
			}
			cursor, err := changes.ReadCursor(t.Context(), changes.Source{Store: rig.store, CursorFile: cursorFile})
			if err != nil || cursor != (host.FileChangeCursor{}) {
				t.Errorf("cursor = %+v, err = %v, want the initial cursor", cursor, err)
			}
		})
	}
}

func TestAReviewInvalidatesSearchesWhenTheIndexChanges(t *testing.T) {
	for name, test := range map[string]struct {
		oldFeed string
		oldSeq  int64
		isStale bool
	}{
		"first empty index":                     {"", 0, true},
		"same feed and sequence":                {"first", 2, false},
		"same feed with later events":           {"first", 1, true},
		"replacement feed with identical files": {"previous", 1, false},
	} {
		t.Run(name, func(t *testing.T) {
			rig := newFakeRig(t, 0)
			rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
			if _, err := rig.interactive.RunNow(t.Context(), unitVault, unitPathA); err != nil {
				t.Fatal(err)
			}
			if test.oldFeed != "" {
				state := indexstate.State{FeedID: test.oldFeed, Seq: test.oldSeq, Recipe: "model", Files: map[int64]indexstate.File{1: {Path: "Gale.md"}}}
				raw, err := (recordjson.IndexCodec{}).Encode(state)
				if err != nil {
					t.Fatal(err)
				}
				rig.store.files[indexFile] = raw
			}
			head := host.FileChangePage{Next: host.FileChangeCursor{FeedID: "first"}}
			page := head
			if test.oldFeed != "" {
				head.Next.Seq = 2
				page.Next = head.Next
				page.Changes = []host.FileChange{{SourceID: 1, Event: host.EventFileIndexed, Path: "Gale.md", Seq: 2}}
			}
			reset := head
			reset.IsReset = true
			rig.setIndexFeed(&indexFeed{pages: []host.FileChangePage{reset, head, page, head}})
			if test.oldFeed == "" {
				v := rig.batch.open(unitVault)
				v.GetEmbeddingState = func(context.Context) (host.EmbeddingState, error) {
					return host.EmbeddingState{}, host.ErrNoSearchSource
				}
				rig.batch.open = func(domain.VaultID) Vault { return v }
			}
			before := rig.runs.records.getGeneration(unitVault)
			if err := rig.batch.Follow(t.Context(), unitVault); err != nil {
				t.Fatal(err)
			}
			if changed := rig.runs.records.getGeneration(unitVault) != before; changed != test.isStale {
				t.Errorf("generation changed = %v, want %v", changed, test.isStale)
			}
			record, ok := rig.readRecord(unitIDA + ".json")
			if !ok || (record.StaleSince != nil) != test.isStale {
				t.Errorf("record = %+v, want stale = %v", record, test.isStale)
			}
		})
	}
}

func TestAFileRemovalDropsItsSourceFromTheIndex(t *testing.T) {
	state := indexstate.State{Files: map[int64]indexstate.File{1: {Path: "Gale.md"}, 2: {Path: "Log.md"}}}
	applyChanges(&state, []host.FileChange{{SourceID: 1, Event: host.EventFileRemoved, Seq: 3}})
	if _, ok := state.Files[1]; ok || len(state.Files) != 1 || state.Files[2].Path != "Log.md" || state.Seq != 3 {
		t.Errorf("index = %+v, want only Log.md at sequence 3", state)
	}
}

type unreadableIndexStore struct {
	*fakeStore
	err error
}

func (s unreadableIndexStore) Read(ctx context.Context, name string) ([]byte, error) {
	if name == indexFile {
		return nil, s.err
	}
	return s.fakeStore.Read(ctx, name)
}

func TestFollowStopsWhenTheIndexOrCursorIsUnavailable(t *testing.T) {
	failure := errors.New("store unavailable")
	for _, isRead := range []bool{true, false} {
		rig := newFakeRig(t, 0)
		feed := &indexFeed{}
		rig.setIndexFeed(feed)
		if isRead {
			v := rig.batch.open(unitVault)
			v.Store = unreadableIndexStore{fakeStore: rig.store, err: failure}
			rig.batch.open = func(domain.VaultID) Vault { return v }
		} else {
			rig.store.writeErr = failure
		}
		if err := rig.batch.Follow(t.Context(), unitVault); !errors.Is(err, failure) || len(feed.queries) != 0 {
			t.Errorf("Follow = %v, queries = %+v, want %v before reading the feed", err, feed.queries, failure)
		}
	}
}

type failingIndexCodec struct {
	recordjson.IndexCodec
	err error
}

func TestFollowReturnsCancellationWhileWaitingForTheFeed(t *testing.T) {
	rig := newFakeRig(t, 0)
	feed := &indexFeed{}
	rig.setIndexFeed(feed)
	release, err := rig.batch.locks.lockFeed(t.Context(), unitVault)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := rig.batch.Follow(ctx, unitVault); !errors.Is(err, context.Canceled) || len(feed.queries) != 0 {
		t.Errorf("Follow = %v, queries = %+v, want cancellation before reading the feed", err, feed.queries)
	}
}

func (c failingIndexCodec) Encode(indexstate.State) ([]byte, error) {
	return nil, c.err
}

func TestAnIndexUpdateFailurePreventsSavingTheIndex(t *testing.T) {
	failure := errors.New("index update failed")
	for _, stage := range []string{"model", "invalidation", "encoding"} {
		t.Run(stage, func(t *testing.T) {
			rig := newFakeRig(t, 0)
			rig.setIndexFeed(&indexFeed{})
			v := rig.batch.open(unitVault)
			switch stage {
			case "model":
				v.GetEmbeddingState = func(context.Context) (host.EmbeddingState, error) {
					return host.EmbeddingState{}, failure
				}
			case "invalidation":
				rig.notes.listErr = failure
			case "encoding":
				v.IndexStates = failingIndexCodec{err: failure}
			}
			state := indexstate.State{FeedID: "first"}
			if err := rig.batch.saveIndexState(t.Context(), unitVault, v, &state, true); !errors.Is(err, failure) {
				t.Errorf("saveIndexState = %v, want %v", err, failure)
			}
			if _, ok := rig.store.files[indexFile]; ok {
				t.Error("the failed update saved the index")
			}
		})
	}
}

func TestAFailedRerankingCheckKeepsThePreviousRevision(t *testing.T) {
	failure := errors.New("reranking check failed")
	for stage, want := range map[string]error{
		"setting": failure, "no search source": nil, "searches": failure, "record": failure, "encoding": failure,
	} {
		t.Run(stage, func(t *testing.T) {
			rig := newFakeRig(t, 0)
			rig.setSearchNote(unitPathA, unitIDA, unitQueryA)
			rig.setIndexFeed(&indexFeed{})
			v := rig.batch.open(unitVault)
			v.GetRerankingRevision = func(context.Context) (string, error) { return "cloud", nil }
			switch stage {
			case "setting":
				v.GetRerankingRevision = func(context.Context) (string, error) { return "", failure }
			case "no search source":
				v.GetRerankingRevision = func(context.Context) (string, error) { return "", host.ErrNoSearchSource }
			case "searches":
				rig.notes.listErr = failure
			case "record":
				v.Store = unreadableRecordStore{fakeStore: rig.store, err: failure}
			case "encoding":
				v.IndexStates = failingIndexCodec{err: failure}
			}
			state := indexstate.State{FeedID: "first", Reranking: "local"}
			if err := rig.batch.updateRerankRevision(t.Context(), unitVault, v, &state); !errors.Is(err, want) {
				t.Errorf("updateRerankRevision = %v, want %v", err, want)
			}
			if _, ok := rig.store.files[indexFile]; ok {
				t.Error("the failed check saved the index")
			}
		})
	}
}

type unreadableRecordStore struct {
	*fakeStore
	err error
}

func (s unreadableRecordStore) Read(context.Context, string) ([]byte, error) {
	return nil, s.err
}
