package archive_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/adapter/records"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/usecase/archive"
)

const (
	chatID     = "00000000-0000-4000-8000-000000000001"
	otherID    = "00000000-0000-4000-8000-000000000002"
	questionID = "00000000-0000-4000-8000-000000000003"
	answerID   = "00000000-0000-4000-8000-000000000004"
	runID      = "00000000-0000-4000-8000-000000000005"

	pendingFile  = "pending-" + chatID + "-" + runID + ".json"
	finishedFile = "chat-" + chatID + "-" + runID + ".json"
)

func createArchive() (*archive.Archive, *testsupport.Folder, *clocktest.Fake) {
	store := testsupport.NewFolder()
	clock := &clocktest.Fake{}
	clock.Set(time.Date(2026, 12, 24, 8, 40, 0, 0, time.UTC))
	return archive.New("writing", records.New(store), clock), store, clock
}

func createQuestion() archive.Start {
	return archive.Start{ChatID: chatID, Reference: conversation.Reference{RunID: runID, QuestionID: questionID, AnswerID: answerID}, Text: "\n  Wolves\nA draft"}
}

func createContinuation() archive.Start {
	next := createQuestion()
	next.ParentID = answerID
	next.Reference = conversation.Reference{RunID: "00000000-0000-4000-8000-000000000006", QuestionID: "00000000-0000-4000-8000-000000000007", AnswerID: "00000000-0000-4000-8000-000000000008"}
	return next
}

func begin(t *testing.T, a *archive.Archive, start archive.Start) {
	t.Helper()
	receipt, err := a.BeginTurn(t.Context(), start)
	if err != nil || !receipt.IsStarted {
		t.Fatalf("start: %+v, %v", receipt, err)
	}
}

func getPage(t *testing.T, a *archive.Archive, selection archive.Selection) archive.Page {
	t.Helper()
	page, err := a.GetMessages(t.Context(), selection)
	if err != nil {
		t.Fatal(err)
	}
	return page
}

func TestTwoWindowsCanDispatchAQuestionOnce(t *testing.T) {
	a, _, _ := createArchive()
	var group sync.WaitGroup
	replies := make(chan archive.Receipt, 2)
	for range 2 {
		group.Go(func() {
			r, err := a.BeginTurn(t.Context(), createQuestion())
			if err != nil {
				t.Error(err)
			}
			replies <- r
		})
	}
	group.Wait()
	close(replies)
	count := 0
	for r := range replies {
		if r.IsStarted {
			count++
		}
	}
	if count != 1 {
		t.Errorf("got %d dispatches, want 1", count)
	}
	if got := len(getPage(t, a, archive.Selection{ChatID: chatID}).Messages); got != 2 {
		t.Errorf("got %d messages, want 2", got)
	}
}

// failingCatalog fails the write of the catalog that brings left to zero.
type failingCatalog struct {
	*testsupport.Folder
	left int
}

func (s *failingCatalog) Write(ctx context.Context, name string, content []byte) error {
	if name == "catalog.json" {
		s.left--
		if s.left == 0 {
			return errors.New("disk full")
		}
	}
	return s.Folder.Write(ctx, name, content)
}

func TestRetryAfterTheCatalogWriteFailsKeepsTheQuestion(t *testing.T) {
	_, store, clock := createArchive()
	a := archive.New("writing", records.New(&failingCatalog{Folder: store, left: 1}), clock)
	if _, err := a.BeginTurn(t.Context(), createQuestion()); err == nil {
		t.Fatal("the missing catalog acknowledgment was accepted")
	}
	restarted := archive.New("writing", records.New(store), clock)
	receipt, err := restarted.BeginTurn(t.Context(), createQuestion())
	if err != nil || receipt.IsStarted {
		t.Fatalf("retry: %+v, %v", receipt, err)
	}
	page := getPage(t, restarted, archive.Selection{ChatID: chatID})
	if len(page.Messages) != 2 || !page.Messages[1].IsInterrupted {
		t.Fatalf("restored messages: %+v", page.Messages)
	}
	if err := restarted.FinishTurn(t.Context(), archive.Output{ChatID: chatID, RunID: runID, Sequence: 1, Status: conversation.Interrupted}); err != nil {
		t.Fatal(err)
	}
	begin(t, restarted, createContinuation())
	page = getPage(t, restarted, archive.Selection{ChatID: chatID, MessageID: answerID, Limit: 1})
	if len(page.Messages) != 1 || page.Messages[0].Status != conversation.Interrupted || !page.HasLater || !page.HasEarlier {
		t.Fatalf("address after continuation: %+v", page)
	}
	page = getPage(t, restarted, archive.Selection{ChatID: chatID, AfterID: answerID})
	if len(page.Messages) != 2 || page.Messages[0].ParentID != answerID {
		t.Fatalf("continuation: %+v", page)
	}
}

func TestOutputRejectsChangedReplayAndMissingSequence(t *testing.T) {
	a, _, _ := createArchive()
	begin(t, a, createQuestion())
	output := archive.Output{ChatID: chatID, RunID: runID, Text: "first", Sequence: 1, Status: conversation.Completed}
	if err := a.FinishTurn(t.Context(), output); err != nil {
		t.Fatal(err)
	}
	output.Text = "different"
	if err := a.FinishTurn(t.Context(), output); !errors.Is(err, conversation.ErrConflict) {
		t.Errorf("changed replay: %v", err)
	}
	output.Sequence = 3
	if err := a.FinishTurn(t.Context(), output); !errors.Is(err, conversation.ErrInvalid) {
		t.Errorf("gap: %v", err)
	}
}

func TestFailedRunStoresTheFullAnswerOnceInOneFile(t *testing.T) {
	a, store, clock := createArchive()
	begin(t, a, createQuestion())
	answer := strings.Repeat("волк🐾", 12000)
	output := archive.Output{ChatID: chatID, RunID: runID, Text: answer, Sequence: 1, Status: conversation.Failed, Failure: "connection closed"}
	for range 2 {
		if err := a.FinishTurn(t.Context(), output); err != nil {
			t.Fatal(err)
		}
	}
	files, err := store.List(t.Context())
	if err != nil || len(files) != 2 || files[0].Name != "catalog.json" || files[1].Name != finishedFile {
		t.Fatalf("archive files: %+v, %v", files, err)
	}
	restarted := archive.New("writing", records.New(store), clock)
	page := getPage(t, restarted, archive.Selection{ChatID: chatID, MessageID: answerID, Limit: 1})
	got := page.Messages[0]
	if page.Revision != 2 || got.Text != answer || got.Status != conversation.Failed || got.Failure != output.Failure {
		t.Fatal("the failure replaced or duplicated the answer")
	}
}

func TestFailedFinalWritePreservesAnInterruptedQuestionForRetry(t *testing.T) {
	_, store, clock := createArchive()
	a := archive.NewWithRetention("writing", records.New(store), clock, getDayPolicy(t))
	begin(t, a, createQuestion())
	clock.Advance(24 * time.Hour)
	store.SetError(finishedFile, errors.New("disk full"))
	output := archive.Output{ChatID: chatID, RunID: runID, Text: "first", Sequence: 1, Status: conversation.Completed}
	if err := a.FinishTurn(t.Context(), output); err == nil {
		t.Fatal("the failed write was accepted")
	}
	store.SetError(finishedFile, nil)
	if err := archive.CheckExpiry(t.Context(), a); err != nil {
		t.Fatal(err)
	}
	page := getPage(t, a, archive.Selection{ChatID: chatID})
	if !page.Messages[1].IsInterrupted || page.Messages[1].Text != "" {
		t.Fatal("the failed answer is missing its interruption state")
	}
	if err := a.FinishTurn(t.Context(), output); err != nil {
		t.Fatal(err)
	}
	begin(t, a, createContinuation())
	page = getPage(t, a, archive.Selection{ChatID: chatID})
	if len(page.Messages) != 4 || page.Messages[1].Text != output.Text || page.Messages[3].IsInterrupted {
		t.Fatalf("continuation after retry: %+v", page)
	}
}

func TestMissingOrDamagedCatalogIsBuiltFromTheFiles(t *testing.T) {
	a, store, clock := createArchive()
	begin(t, a, createQuestion())
	finishQuestion(t, a, chatID)
	clock.Advance(time.Minute)
	if err := a.Rename(t.Context(), chatID, "Ravens"); err != nil {
		t.Fatal(err)
	}
	clock.Advance(time.Minute)
	begin(t, a, createContinuation())
	want := getPage(t, a, archive.Selection{ChatID: chatID})
	if err := store.Delete(t.Context(), "catalog.json"); err != nil {
		t.Fatal(err)
	}
	checkRebuilt(t, a, want)
	if err := store.Write(t.Context(), "catalog.json", []byte("{")); err != nil {
		t.Fatal(err)
	}
	checkRebuilt(t, a, want)
}

func checkRebuilt(t *testing.T, a *archive.Archive, want archive.Page) {
	t.Helper()
	got := getPage(t, a, archive.Selection{ChatID: chatID})
	if got.Revision <= want.Revision || !slices.Equal(got.Messages, want.Messages) {
		t.Fatalf("rebuilt messages: %+v, want %+v", got, want)
	}
	want.Summary.Revision = got.Summary.Revision
	if got.Summary != want.Summary {
		t.Fatalf("rebuilt summary: %+v, want %+v", got.Summary, want.Summary)
	}
}

func TestInterruptedDeletionFinishesOnReopen(t *testing.T) {
	a, store, clock := createArchive()
	begin(t, a, createQuestion())
	store.SetError(pendingFile, errors.New("file busy"))
	if err := a.Delete(t.Context(), chatID); err == nil {
		t.Fatal("the unfinished deletion was accepted")
	}
	store.SetError(pendingFile, nil)
	restarted := archive.New("writing", records.New(store), clock)
	list, err := restarted.ListChats(t.Context(), archive.Query{})
	if err != nil || len(list.Chats) != 0 {
		t.Fatalf("deleted chat: %+v, %v", list, err)
	}
	files, err := store.List(t.Context())
	if err != nil || len(files) != 1 || files[0].Name != "catalog.json" {
		t.Fatalf("remaining files: %+v, %v", files, err)
	}
}

func TestFailedDeleteDoesNotInterruptTheRun(t *testing.T) {
	a, store, _ := createArchive()
	begin(t, a, createQuestion())
	store.SetError("catalog.json", errors.New("disk full"))
	if err := a.Delete(t.Context(), chatID); err == nil {
		t.Fatal("the failed deletion was accepted")
	}
	store.SetError("catalog.json", nil)
	if getPage(t, a, archive.Selection{ChatID: chatID}).Messages[1].IsInterrupted {
		t.Fatal("the failed deletion interrupted the run")
	}
}

func TestListReadsOnlyTheCatalogAndBindsTheCursor(t *testing.T) {
	a, store, clock := createArchive()
	begin(t, a, createQuestion())
	other := createQuestion()
	other.ChatID = otherID
	begin(t, a, other)
	files, err := store.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if file.Name != "catalog.json" {
			store.SetError(file.Name, errors.New("unexpected transcript read"))
		}
	}
	list, err := a.ListChats(t.Context(), archive.Query{Limit: 1})
	if err != nil || len(list.Chats) != 1 || list.Chats[0].ChatID != chatID || list.Chats[0].Title != "Wolves" || list.NextCursor == "" {
		t.Fatalf("first page: %+v, %v", list, err)
	}
	next, err := a.ListChats(t.Context(), archive.Query{Limit: 1, Cursor: list.NextCursor})
	if err != nil || len(next.Chats) != 1 || next.Chats[0].ChatID != otherID {
		t.Fatalf("second page: %+v, %v", next, err)
	}
	otherVault := archive.New("another", records.New(store), clock)
	if _, err := otherVault.ListChats(t.Context(), archive.Query{Cursor: list.NextCursor}); !errors.Is(err, conversation.ErrConflict) {
		t.Errorf("another vault: %v", err)
	}
	if _, err := a.ListChats(t.Context(), archive.Query{Sort: "lastModifiedAt", Cursor: list.NextCursor}); !errors.Is(err, conversation.ErrConflict) {
		t.Errorf("other sort: %v", err)
	}
}

func TestRenameChangesOnlyTheModificationDate(t *testing.T) {
	a, store, clock := createArchive()
	begin(t, a, createQuestion())
	before := clock.Now()
	clock.Advance(time.Hour)
	if err := a.Rename(t.Context(), chatID, "A new title"); err != nil {
		t.Fatal(err)
	}
	a = archive.New("writing", records.New(store), clock)
	page := getPage(t, a, archive.Selection{ChatID: chatID})
	if page.Summary.Title != "A new title" || !page.Summary.LastMessageAt.Equal(before) || !page.Summary.LastModifiedAt.Equal(clock.Now()) {
		t.Fatalf("recovered summary: %+v", page.Summary)
	}
}

func TestDeletingAnActiveChatRejectsTheLateAnswer(t *testing.T) {
	a, store, clock := createArchive()
	begin(t, a, createQuestion())
	if err := a.Delete(t.Context(), chatID); err != nil {
		t.Fatal(err)
	}
	restarted := archive.New("writing", records.New(store), clock)
	if err := restarted.FinishTurn(t.Context(), archive.Output{ChatID: chatID, RunID: runID, Sequence: 1, Text: "late", Status: conversation.Completed}); !errors.Is(err, conversation.ErrMissing) {
		t.Errorf("late update: %v", err)
	}
	if _, err := restarted.BeginTurn(t.Context(), createQuestion()); !errors.Is(err, conversation.ErrMissing) {
		t.Errorf("old request: %v", err)
	}
	list, err := restarted.ListChats(t.Context(), archive.Query{})
	if err != nil || len(list.Chats) != 0 {
		t.Fatalf("list: %+v, %v", list, err)
	}
}

func TestWatchResumesAfterAMissedChange(t *testing.T) {
	a, _, _ := createArchive()
	begin(t, a, createQuestion())
	revision, err := a.Watch(t.Context(), 0)
	if err != nil || revision != 1 {
		t.Fatalf("revision %d, %v", revision, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := a.Watch(ctx, revision); !errors.Is(err, context.Canceled) {
		t.Errorf("closed watch: %v", err)
	}
}
