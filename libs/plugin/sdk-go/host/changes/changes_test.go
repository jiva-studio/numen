package changes_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/changes"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
)

// follower records what Follow hands it.
type follower struct {
	reviews int
	batches [][]string
	refuse  error
}

func (f *follower) apply(_ context.Context, batch []host.FileChange) error {
	if f.refuse != nil {
		return f.refuse
	}
	paths := make([]string, 0, len(batch))
	for _, one := range batch {
		paths = append(paths, one.Path)
	}
	f.batches = append(f.batches, paths)
	return nil
}

func (f *follower) review(context.Context) error {
	f.reviews++
	return nil
}

func follow(t *testing.T, feed *fakeChangeFeed, store *fakeChangeStore, f *follower) error {
	t.Helper()
	from := changes.Source{Feed: feed, Store: store, CursorFile: "notes.cursor.json"}
	return changes.Follow(t.Context(), from, []string{host.EventFileAdded}, f.apply, f.review)
}

func getCursor(seq int64) host.FileChangeCursor { return host.FileChangeCursor{FeedID: "f1", Seq: seq} }

func TestTheFirstFollowReviewsAndTheNextOnesReadTheNewChanges(t *testing.T) {
	feed := &fakeChangeFeed{pages: []host.FileChangePage{
		{IsReset: true, Next: getCursor(1)},
		{Next: getCursor(1)},
		{Changes: []host.FileChange{{Path: "b.md"}}, Next: getCursor(2)},
		{Next: getCursor(2)},
	}}
	store := &fakeChangeStore{readErr: host.ErrNotExist}
	f := &follower{}

	if err := follow(t, feed, store, f); err != nil {
		t.Fatal(err)
	}
	if f.reviews != 1 || len(f.batches) != 0 {
		t.Fatalf("the first follow reviewed %d times and applied %v", f.reviews, f.batches)
	}
	store.readErr = nil
	for range 2 {
		if err := follow(t, feed, store, f); err != nil {
			t.Fatal(err)
		}
	}
	if f.reviews != 1 || !slices.EqualFunc(f.batches, [][]string{{"b.md"}}, slices.Equal) {
		t.Errorf("reviewed %d times and applied %v, want b.md once", f.reviews, f.batches)
	}
	if want := []host.FileChangeCursor{{}, getCursor(1), getCursor(1), getCursor(2)}; !slices.Equal(feed.sinces, want) {
		t.Errorf("read the feed after %+v, want %+v", feed.sinces, want)
	}
}

func TestAFailedApplyIsHandedTheSameChangesAgain(t *testing.T) {
	added := host.FileChangePage{Changes: []host.FileChange{{Path: "a.md"}}, Next: getCursor(2)}
	feed := &fakeChangeFeed{pages: []host.FileChangePage{added, added}}
	store := &fakeChangeStore{data: []byte(`{"feedId":"f1","seq":1}`)}
	f := &follower{refuse: errors.New("disk full")}

	if err := follow(t, feed, store, f); !errors.Is(err, f.refuse) {
		t.Fatalf("a failed apply returned %v", err)
	}
	f.refuse = nil
	if err := follow(t, feed, store, f); err != nil {
		t.Fatal(err)
	}
	if want := []host.FileChangeCursor{getCursor(1), getCursor(1)}; !slices.Equal(feed.sinces, want) {
		t.Errorf("read the feed after %+v, want %+v", feed.sinces, want)
	}
	if !slices.EqualFunc(f.batches, [][]string{{"a.md"}}, slices.Equal) {
		t.Errorf("applied %v, want a.md after the failure", f.batches)
	}
}

func TestReadAllPassesEveryPageAndReturnsTheLastCursor(t *testing.T) {
	feed := &fakeChangeFeed{pages: []host.FileChangePage{
		{IsReset: true, Next: getCursor(7)},
		{Changes: []host.FileChange{{Path: "a.md"}, {Path: "b.md"}}, HasMore: true, Next: getCursor(2)},
		{Changes: []host.FileChange{{Path: "c.md"}}, Next: getCursor(7)},
	}}
	f := &follower{}

	cursor, err := changes.ReadAll(t.Context(), feed, f.apply)

	if err != nil || cursor != getCursor(7) {
		t.Fatalf("read the cursor %+v (%v), want %+v", cursor, err, getCursor(7))
	}
	if !slices.EqualFunc(f.batches, [][]string{{"a.md", "b.md"}, {"c.md"}}, slices.Equal) {
		t.Errorf("applied %v, want the two pages", f.batches)
	}
	if want := []host.FileChangeCursor{{}, getCursor(0), getCursor(2)}; !slices.Equal(feed.sinces, want) {
		t.Errorf("read the feed after %+v, want %+v", feed.sinces, want)
	}
	for _, events := range feed.events {
		if !slices.Equal(events, []string{host.EventFileAdded}) {
			t.Errorf("read the events %v, want the added files alone", events)
		}
	}
}

func writeNotes(v *hosttest.Vault, count int) {
	for i := range count {
		v.WriteFile(fmt.Sprintf("%04d.md", i), "milk\n")
	}
}

func readAllChanging(t *testing.T, v *hosttest.Vault, change func()) host.FileChangeCursor {
	t.Helper()
	pages := 0
	cursor, err := changes.ReadAll(t.Context(), v, func(context.Context, []host.FileChange) error {
		if pages++; pages == 1 {
			change()
		}
		return nil
	})
	if err != nil || pages < 2 {
		t.Fatalf("read %d pages (%v), want at least two", pages, err)
	}
	return cursor
}

func TestTheCursorOfReadAllIsBeforeTheChangesMadeBetweenTwoPages(t *testing.T) {
	v := hosttest.New("garden")
	writeNotes(v, 1100)

	cursor := readAllChanging(t, v, func() {
		if _, err := v.MoveFile(t.Context(), "0000.md", "Shopping list.md", nil); err != nil {
			t.Error(err)
		}
		v.Remove("0001.md")
		v.WriteFile("0002.md", "bread\n")
	})

	events := []string{host.EventFileAdded, host.EventFileChanged, host.EventFileMoved, host.EventFileRemoved}
	page, err := v.ListFileChanges(t.Context(), host.FileChangeQuery{Since: cursor, Events: events})
	if err != nil || page.IsReset {
		t.Fatalf("read after the cursor: reset %v (%v)", page.IsReset, err)
	}
	got := make([]string, 0, len(page.Changes))
	for _, one := range page.Changes {
		got = append(got, one.Event+" "+one.Path)
	}
	want := []string{host.EventFileMoved + " Shopping list.md", host.EventFileRemoved + " 0001.md", host.EventFileChanged + " 0002.md"}
	if !slices.Equal(got, want) {
		t.Errorf("after the cursor come %q, want %q", got, want)
	}
}

func TestReadAllAfterRemovalsWereDroppedReturnsACursorThatDoesNotReset(t *testing.T) {
	v := hosttest.New("garden")
	writeNotes(v, 1100)
	isReset := func(cursor host.FileChangeCursor) bool {
		page, err := v.ListFileChanges(t.Context(), host.FileChangeQuery{Since: cursor, Events: []string{host.EventFileRemoved}})
		if err != nil {
			t.Fatal(err)
		}
		return page.IsReset
	}

	during := readAllChanging(t, v, func() {
		v.Remove("0001.md")
		v.TrimRemovals()
	})
	after := readAllChanging(t, v, func() {})

	if isDuring, isAfter := isReset(during), isReset(after); !isDuring || isAfter {
		t.Errorf("the cursor of the read with the dropped removal resets: %v, that of the next read: %v, want only the first", isDuring, isAfter)
	}
}

func TestReadAllOfAnEmptyVaultAppliesNothing(t *testing.T) {
	feed := &fakeChangeFeed{pages: []host.FileChangePage{{IsReset: true, Next: getCursor(0)}, {Next: getCursor(0)}}}
	f := &follower{}

	cursor, err := changes.ReadAll(t.Context(), feed, f.apply)

	if err != nil || cursor != getCursor(0) || len(f.batches) != 0 {
		t.Errorf("read the cursor %+v (%v) and applied %v, want the head of the feed alone", cursor, err, f.batches)
	}
}

func TestReadAllFailsWhenTheFeedResetsBetweenTwoPages(t *testing.T) {
	feed := &fakeChangeFeed{pages: []host.FileChangePage{
		{IsReset: true, Next: getCursor(7)},
		{Changes: []host.FileChange{{Path: "a.md"}}, HasMore: true, Next: getCursor(2)},
		{IsReset: true, Next: host.FileChangeCursor{FeedID: "f2", Seq: 7}},
	}}

	cursor, err := changes.ReadAll(t.Context(), feed, (&follower{}).apply)

	if !errors.Is(err, changes.ErrReset) || cursor != (host.FileChangeCursor{}) {
		t.Errorf("read the cursor %+v (%v), want none and %v", cursor, err, changes.ErrReset)
	}
}

func TestReadAllStopsAtTheFirstFailure(t *testing.T) {
	boom := errors.New("disk full")
	head := host.FileChangePage{IsReset: true, Next: getCursor(7)}
	page := host.FileChangePage{Changes: []host.FileChange{{Path: "a.md"}}, HasMore: true, Next: getCursor(2)}
	tests := map[string]struct {
		feed   fakeChangeFeed
		refuse error
		calls  int
	}{
		"the read of the head": {fakeChangeFeed{err: boom}, nil, 1},
		"the read of a page":   {fakeChangeFeed{pages: []host.FileChangePage{head, page}, err: boom}, nil, 3},
		"the apply of a page":  {fakeChangeFeed{pages: []host.FileChangePage{head, page, page}}, boom, 2},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			cursor, err := changes.ReadAll(t.Context(), &tc.feed, (&follower{refuse: tc.refuse}).apply)

			if !errors.Is(err, boom) || cursor != (host.FileChangeCursor{}) || tc.feed.calls != tc.calls {
				t.Errorf("read the cursor %+v (%v) in %d reads, want none and %v in %d", cursor, err, tc.feed.calls, boom, tc.calls)
			}
		})
	}
}

type fakeChangeStore struct {
	data     []byte
	readErr  error
	writeErr error
	writes   int
}

func (s *fakeChangeStore) Read(context.Context, string) ([]byte, error) {
	if s.readErr != nil {
		return nil, s.readErr
	}
	return s.data, nil
}

func (s *fakeChangeStore) Write(_ context.Context, _ string, content []byte) error {
	s.writes++
	if s.writeErr != nil {
		return s.writeErr
	}
	s.data = slices.Clone(content)
	return nil
}

// fakeChangeFeed returns its pages in turn, then err.
type fakeChangeFeed struct {
	pages  []host.FileChangePage
	err    error
	calls  int
	sinces []host.FileChangeCursor
	events [][]string
}

func (f *fakeChangeFeed) ListFileChanges(_ context.Context, q host.FileChangeQuery) (host.FileChangePage, error) {
	f.calls++
	f.sinces = append(f.sinces, q.Since)
	f.events = append(f.events, q.Events)
	switch {
	case f.calls <= len(f.pages):
		return f.pages[f.calls-1], nil
	case f.err != nil:
		return host.FileChangePage{}, f.err
	default:
		return host.FileChangePage{}, errors.New("unexpected extra feed call")
	}
}

func TestReadCursorHandlesErrorsAndPartialJSON(t *testing.T) {
	readErr := errors.New("io error")
	from := changes.Source{Store: &fakeChangeStore{readErr: readErr}, CursorFile: "c.json"}
	if _, err := changes.ReadCursor(t.Context(), from); !errors.Is(err, readErr) {
		t.Fatalf("got %v, want %v", err, readErr)
	}

	partial := changes.Source{
		Store:      &fakeChangeStore{data: []byte(`{"feedId":"f1","seq":"bad"}`)},
		CursorFile: "c.json",
	}
	cursor, err := changes.ReadCursor(t.Context(), partial)
	if err != nil || cursor != (host.FileChangeCursor{}) {
		t.Errorf("partial json cursor = %+v (%v), want zero cursor", cursor, err)
	}
}

func TestFollowPropagatesStoreAndFeedErrors(t *testing.T) {
	readErr := errors.New("store read failed")
	feed := &fakeChangeFeed{}
	from := changes.Source{Feed: feed, Store: &fakeChangeStore{readErr: readErr}, CursorFile: "c.json"}
	if err := changes.Follow(t.Context(), from, []string{host.EventFileAdded}, nil, nil); !errors.Is(err, readErr) {
		t.Fatalf("got %v, want %v", err, readErr)
	}
	if feed.calls != 0 {
		t.Errorf("feed called %d times after ReadCursor error, want 0", feed.calls)
	}

	feedErr := errors.New("feed unavailable")
	from = changes.Source{
		Feed:       &fakeChangeFeed{err: feedErr},
		Store:      &fakeChangeStore{readErr: host.ErrNotExist},
		CursorFile: "c.json",
	}
	if err := changes.Follow(t.Context(), from, []string{host.EventFileAdded}, nil, nil); !errors.Is(err, feedErr) {
		t.Fatalf("got %v, want %v", err, feedErr)
	}

	writeErr := errors.New("store write failed")
	from = changes.Source{
		Feed: &fakeChangeFeed{pages: []host.FileChangePage{
			{Next: host.FileChangeCursor{FeedID: "f1", Seq: 1}},
		}},
		Store:      &fakeChangeStore{data: []byte(`{"feedId":"f1","seq":0}`), writeErr: writeErr},
		CursorFile: "c.json",
	}
	if err := changes.Follow(t.Context(), from, []string{host.EventFileAdded}, nil, nil); !errors.Is(err, writeErr) {
		t.Fatalf("got %v, want %v", err, writeErr)
	}
}

func TestFollowSkipsCursorWriteWhenUnchangedAndPaginates(t *testing.T) {
	store := &fakeChangeStore{data: []byte(`{"feedId":"f1","seq":5}`)}
	feed := &fakeChangeFeed{pages: []host.FileChangePage{
		{Next: host.FileChangeCursor{FeedID: "f1", Seq: 5}},
	}}
	from := changes.Source{Feed: feed, Store: store, CursorFile: "c.json"}
	if err := changes.Follow(t.Context(), from, []string{host.EventFileAdded}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if store.writes != 0 {
		t.Errorf("wrote cursor %d times when unchanged, want 0", store.writes)
	}

	// Reset followed by a change page, plus HasMore pagination.
	f := &follower{}
	pagedStore := &fakeChangeStore{data: []byte(`{"feedId":"f0","seq":1}`)}
	pagedFeed := &fakeChangeFeed{pages: []host.FileChangePage{
		{IsReset: true, HasMore: false, Next: host.FileChangeCursor{FeedID: "f1", Seq: 1}},
		{Changes: []host.FileChange{{Path: "p1.md"}}, HasMore: true, Next: host.FileChangeCursor{FeedID: "f1", Seq: 2}},
		{Changes: []host.FileChange{{Path: "p2.md"}}, HasMore: false, Next: host.FileChangeCursor{FeedID: "f1", Seq: 3}},
	}}
	pagedFrom := changes.Source{Feed: pagedFeed, Store: pagedStore, CursorFile: "c.json"}
	if err := changes.Follow(t.Context(), pagedFrom, []string{host.EventFileAdded}, f.apply, f.review); err != nil {
		t.Fatal(err)
	}
	if f.reviews != 1 || !slices.EqualFunc(f.batches, [][]string{{"p1.md"}, {"p2.md"}}, slices.Equal) {
		t.Errorf("reviews=%d batches=%v, want 1 review and p1.md, p2.md", f.reviews, f.batches)
	}
	wantSinces := []host.FileChangeCursor{
		{FeedID: "f0", Seq: 1},
		{FeedID: "f1", Seq: 1},
		{FeedID: "f1", Seq: 2},
	}
	if !slices.Equal(pagedFeed.sinces, wantSinces) {
		t.Errorf("queried cursors = %+v, want %+v", pagedFeed.sinces, wantSinces)
	}
}

func TestFollowFailsOnRepeatedResetAndForgetWritesZeroCursor(t *testing.T) {
	f := &follower{}
	feed := &fakeChangeFeed{pages: []host.FileChangePage{
		{IsReset: true, Next: host.FileChangeCursor{FeedID: "f1", Seq: 1}},
		{IsReset: true, Next: host.FileChangeCursor{FeedID: "f2", Seq: 1}},
	}}
	store := &fakeChangeStore{data: []byte(`{"feedId":"f0","seq":1}`)}
	from := changes.Source{Feed: feed, Store: store, CursorFile: "c.json"}
	err := changes.Follow(t.Context(), from, []string{host.EventFileAdded}, f.apply, f.review)
	if err == nil || !strings.Contains(err.Error(), "reset again after a review") || f.reviews != 1 {
		t.Fatalf("got err=%v reviews=%d, want repeated reset error after 1 review", err, f.reviews)
	}

	if err := changes.Forget(t.Context(), from); err != nil {
		t.Fatal(err)
	}
	cursor, err := changes.ReadCursor(t.Context(), from)
	if err != nil || cursor != (host.FileChangeCursor{}) {
		t.Errorf("after Forget cursor = %+v (%v), want zero", cursor, err)
	}

	writeErr := errors.New("read only")
	errFrom := changes.Source{Store: &fakeChangeStore{writeErr: writeErr}, CursorFile: "c.json"}
	if err := changes.Forget(t.Context(), errFrom); !errors.Is(err, writeErr) {
		t.Errorf("Forget error = %v, want %v", err, writeErr)
	}
}
