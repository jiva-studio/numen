package extract_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/usecase/extract"
)

func getCursor(seq int64) host.FileChangeCursor {
	return host.FileChangeCursor{FeedID: "feed", Seq: seq}
}

func setCursor(t *testing.T, space *testsupport.Space, cursor host.FileChangeCursor) {
	t.Helper()
	content, err := json.Marshal(cursor)
	if err != nil {
		t.Fatal(err)
	}
	if err := space.Folder.Write(t.Context(), extract.CursorFile, content); err != nil {
		t.Fatal(err)
	}
}

func readCursor(t *testing.T, space *testsupport.Space) host.FileChangeCursor {
	t.Helper()
	content, err := space.Folder.Read(t.Context(), extract.CursorFile)
	if err != nil {
		t.Fatal(err)
	}
	var cursor host.FileChangeCursor
	if err := json.Unmarshal(content, &cursor); err != nil {
		t.Fatal(err)
	}
	return cursor
}

func newFollower(t *testing.T, space *testsupport.Space, writer extract.TextWriter) *extract.Follower {
	t.Helper()
	return testsupport.NewFollower(t, testsupport.NewSpaces(space), writer, func(what string, err error) { t.Errorf("%s: %v", what, err) })
}

func TestTheFollowerWritesTheLayersOfThePDFsAddedAndChangedSinceItsCursor(t *testing.T) {
	space, writer := testsupport.NewSpace("vault"), testsupport.NewTextRequests()
	setCursor(t, space, getCursor(3))
	space.Feed.SetPage(getCursor(3), host.FileChangePage{
		Changes: []host.FileChange{
			{SourceID: 1, Path: "books/tiny.pdf", Event: host.EventFileAdded, Seq: 4},
			{SourceID: 2, Path: "notes/a.md", Event: host.EventFileAdded, Seq: 5},
			{SourceID: 1, Path: "books/tiny.pdf", Event: host.EventFileChanged, Seq: 6},
			{SourceID: 3, Path: "books/moved.pdf", Event: host.EventFileMoved, Seq: 7},
			{SourceID: 4, Path: "books/removed.pdf", Event: host.EventFileRemoved, Seq: 8},
			{SourceID: 5, Path: "books/LABELS.PDF", Event: host.EventFileChanged, Seq: 9},
		},
		Next: getCursor(9),
	})
	follower := newFollower(t, space, writer)

	for range 2 {
		if err := follower.Follow(t.Context(), "vault"); err != nil {
			t.Fatal(err)
		}
	}

	want := []extract.Request{{Vault: "vault", Path: "books/tiny.pdf"}, {Vault: "vault", Path: "books/LABELS.PDF"}}
	if got := writer.TakeRequests(); !slices.Equal(got, want) {
		t.Errorf("the layers asked for are %+v, want %+v", got, want)
	}
	if cursor := readCursor(t, space); cursor != getCursor(9) {
		t.Errorf("the cursor is %+v, want the end of the page", cursor)
	}
	events := []string{host.EventFileAdded, host.EventFileChanged, host.EventFileMoved, host.EventFileRemoved}
	if queries := space.Feed.ListQueries(); len(queries) != 2 || !slices.Equal(queries[0].Events, events) {
		t.Errorf("the feed was asked for %+v, want the events %v twice", queries, events)
	}
}

func TestAResetOfTheFeedAsksForTheLayerOfEveryPDFOfTheVault(t *testing.T) {
	space, writer := testsupport.NewSpace("vault"), testsupport.NewTextRequests()
	space.Feed.SetPage(host.FileChangeCursor{}, host.FileChangePage{Next: getCursor(9), IsReset: true})
	space.Feed.SetPage(getCursor(0), host.FileChangePage{
		Changes: []host.FileChange{
			{SourceID: 1, Path: "tiny.pdf", Event: host.EventFileAdded, Seq: 1}, {SourceID: 2, Path: "notes/a.md", Event: host.EventFileAdded, Seq: 2},
		},
		Next: getCursor(2), HasMore: true,
	})
	space.Feed.SetPage(getCursor(2), host.FileChangePage{
		Changes: []host.FileChange{{SourceID: 3, Path: "labels.pdf", Event: host.EventFileAdded, Seq: 9}}, Next: getCursor(9),
	})

	if err := newFollower(t, space, writer).Follow(t.Context(), "vault"); err != nil {
		t.Fatal(err)
	}

	want := []extract.Request{{Vault: "vault", Path: "tiny.pdf"}, {Vault: "vault", Path: "labels.pdf"}}
	if got := writer.TakeRequests(); !slices.Equal(got, want) {
		t.Errorf("the layers asked for are %+v, want %+v", got, want)
	}
	if cursor := readCursor(t, space); cursor != getCursor(9) {
		t.Errorf("the cursor is %+v, want the end of the feed", cursor)
	}
}

func TestAFailedLayerKeepsTheCursorAndWritesTheOthers(t *testing.T) {
	space, writer := testsupport.NewSpace("vault"), testsupport.NewTextRequests()
	setCursor(t, space, getCursor(3))
	space.Feed.SetPage(getCursor(3), host.FileChangePage{
		Changes: []host.FileChange{
			{SourceID: 1, Path: "tiny.pdf", Event: host.EventFileAdded, Seq: 4}, {SourceID: 2, Path: "labels.pdf", Event: host.EventFileAdded, Seq: 5},
		},
		Next: getCursor(5),
	})
	writer.SetError("WriteMissingText tiny.pdf", errDisk)

	err := newFollower(t, space, writer).Follow(t.Context(), "vault")

	if !errors.Is(err, errDisk) {
		t.Errorf("Follow = %v, want %v", err, errDisk)
	}
	if got := writer.TakeRequests(); len(got) != 2 {
		t.Errorf("the layers asked for are %+v, want those of both files", got)
	}
	if cursor := readCursor(t, space); cursor != getCursor(3) {
		t.Errorf("the cursor is %+v, want the one of before", cursor)
	}
}

// blockedWriter sends each request on requests and returns when the test releases it or its context is canceled.
type blockedWriter struct {
	requests chan extract.Request
	release  chan struct{}
}

func newBlockedWriter() blockedWriter {
	return blockedWriter{requests: make(chan extract.Request), release: make(chan struct{})}
}

func (w blockedWriter) WriteMissingText(ctx context.Context, req extract.Request) error {
	w.requests <- req
	select {
	case <-w.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func setChangedFile(space *testsupport.Space, seq int64, path string) {
	space.Feed.SetPage(getCursor(seq), host.FileChangePage{
		Changes: []host.FileChange{{SourceID: seq, Path: path, Event: host.EventFileChanged, Seq: seq + 1}}, Next: getCursor(seq + 1),
	})
}

func TestAWakeWhileTheFeedIsFollowedFollowsItAgain(t *testing.T) {
	synctest.Test(t, checkRepeatedWake)
}

func checkRepeatedWake(t *testing.T) {
	space, writer := testsupport.NewSpace("vault"), newBlockedWriter()
	setCursor(t, space, getCursor(3))
	setChangedFile(space, 3, "tiny.pdf")
	follower := newFollower(t, space, writer)

	follower.Wake(t.Context(), "vault")
	first := <-writer.requests
	setChangedFile(space, 4, "labels.pdf")
	follower.Wake(t.Context(), "vault")
	writer.release <- struct{}{}
	second := <-writer.requests
	writer.release <- struct{}{}
	follower.Wait()

	if first.Path != "tiny.pdf" || second.Path != "labels.pdf" {
		t.Errorf("the layers asked for are %+v and %+v, want those of tiny.pdf and labels.pdf", first, second)
	}
	setChangedFile(space, 5, "outline.pdf")
	follower.Wake(t.Context(), "vault")
	if third := <-writer.requests; third.Path != "outline.pdf" {
		t.Errorf("the layer asked for after the end is %+v, want the one of outline.pdf", third)
	}
	writer.release <- struct{}{}
	follower.Wait()
}

func TestCloseStopsTheFollowingAndALaterWakeStartsNone(t *testing.T) {
	synctest.Test(t, checkWakeAfterClose)
}

func checkWakeAfterClose(t *testing.T) {
	space, writer := testsupport.NewSpace("vault"), newBlockedWriter()
	setCursor(t, space, getCursor(3))
	setChangedFile(space, 3, "tiny.pdf")
	follows := 0
	follower := extract.NewFollower(writer, func(domain.VaultID) extract.Feed {
		follows++
		return extract.Feed{Changes: space.Feed, Store: space.Folder}
	}, func(what string, err error) { t.Errorf("%s: %v", what, err) })
	t.Cleanup(follower.Close)
	follower.Wake(t.Context(), "vault")
	<-writer.requests
	follower.Wake(t.Context(), "vault")

	follower.Close()
	follower.Wake(t.Context(), "vault")
	follower.Wait()

	if follows != 1 {
		t.Errorf("following started %d times, want one before Close", follows)
	}
	if queries := space.Feed.ListQueries(); len(queries) != 1 {
		t.Errorf("the feed was asked for %+v, want one query, before Close", queries)
	}
	if cursor := readCursor(t, space); cursor != getCursor(3) {
		t.Errorf("the cursor is %+v, want the one of before", cursor)
	}
}

func TestAFollowingThatFailsIsReported(t *testing.T) {
	space := testsupport.NewSpace("vault")
	space.Feed.SetError("ListFileChanges", errDisk)
	var reported []string
	follower := testsupport.NewFollower(t, testsupport.NewSpaces(space), testsupport.NewTextRequests(), func(what string, err error) {
		if !errors.Is(err, errDisk) {
			t.Errorf("%q was reported with %v, want %v", what, err, errDisk)
		}
		reported = append(reported, what)
	})

	follower.Wake(t.Context(), "vault")
	follower.Wait()

	if !slices.Equal(reported, []string{"follow the file changes of vault"}) {
		t.Errorf("reported %q, want the failure to follow the vault", reported)
	}
}

func TestAResetWhoseReadingFailsKeepsNoCursor(t *testing.T) {
	space, writer := testsupport.NewSpace("vault"), testsupport.NewTextRequests()
	space.Feed.SetPage(host.FileChangeCursor{}, host.FileChangePage{Next: getCursor(9), IsReset: true})
	space.Feed.SetPage(getCursor(0), host.FileChangePage{
		Changes: []host.FileChange{{SourceID: 1, Path: "tiny.pdf", Event: host.EventFileAdded, Seq: 1}}, Next: getCursor(9),
	})
	writer.SetError("WriteMissingText tiny.pdf", errDisk)

	if err := newFollower(t, space, writer).Follow(t.Context(), "vault"); !errors.Is(err, errDisk) {
		t.Errorf("Follow = %v, want %v", err, errDisk)
	}
	if _, err := space.Folder.Read(t.Context(), extract.CursorFile); !errors.Is(err, host.ErrNotExist) {
		t.Errorf("reading the cursor = %v, want ErrNotExist", err)
	}
}

// heldWriter returns from a request after its context is canceled and the test releases it.
type heldWriter struct{ started, canceled, release chan struct{} }

func (w heldWriter) WriteMissingText(ctx context.Context, _ extract.Request) error {
	close(w.started)
	<-ctx.Done()
	close(w.canceled)
	<-w.release
	return ctx.Err()
}

func TestCloseWaitsForTheRunningFollow(t *testing.T) {
	synctest.Test(t, checkCloseWaitsForFollow)
}

func checkCloseWaitsForFollow(t *testing.T) {
	space := testsupport.NewSpace("vault")
	writer := heldWriter{started: make(chan struct{}), canceled: make(chan struct{}), release: make(chan struct{})}
	setCursor(t, space, getCursor(3))
	setChangedFile(space, 3, "tiny.pdf")
	follower := newFollower(t, space, writer)
	follower.Wake(t.Context(), "vault")
	<-writer.started

	closed := make(chan struct{})
	go func() {
		follower.Close()
		close(closed)
	}()
	<-writer.canceled
	synctest.Wait()
	select {
	case <-closed:
		t.Error("Close returned while the follow was running")
	default:
	}
	close(writer.release)
	<-closed
}
