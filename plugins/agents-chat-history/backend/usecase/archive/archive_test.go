package archive_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/adapter/records"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/usecase/archive"
)

const (
	chatID     = "00000000-0000-4000-8000-000000000001"
	otherID    = "00000000-0000-4000-8000-000000000002"
	questionID = "00000000-0000-4000-8000-000000000003"
	answerID   = "00000000-0000-4000-8000-000000000004"
	runID      = "00000000-0000-4000-8000-000000000005"
)

func createArchive() (*archive.Archive, *hosttest.Store, *clocktest.Fake) {
	store := hosttest.New("writing").Store()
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

type failingCatalog struct {
	*hosttest.Store
	writes int
}

func (s *failingCatalog) Write(ctx context.Context, name string, content []byte) error {
	if name == "catalog.json" {
		s.writes++
		if s.writes == 2 {
			return errors.New("disk full")
		}
	}
	return s.Store.Write(ctx, name, content)
}

func TestRetryAfterTheCatalogWriteFailsKeepsTheQuestion(t *testing.T) {
	_, store, clock := createArchive()
	a := archive.New("writing", records.New(&failingCatalog{Store: store, writes: 0}), clock)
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

func TestFailedRunStoresTheFullAnswerOnceInOnePair(t *testing.T) {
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
	if err != nil || len(files) != 2 || files[0].Name != "catalog.json" || files[1].Name != "turn-"+chatID+"-0000000000000000.json" {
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
	store.Refuse("turn-"+chatID+"-0000000000000000.json", errors.New("disk full"))
	output := archive.Output{ChatID: chatID, RunID: runID, Text: "first", Sequence: 1, Status: conversation.Completed}
	if err := a.FinishTurn(t.Context(), output); err == nil {
		t.Fatal("the failed write was accepted")
	}
	store.Refuse("turn-"+chatID+"-0000000000000000.json", nil)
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

func TestMissingOrDamagedCatalogCannotRestoreOrphans(t *testing.T) {
	a, store, _ := createArchive()
	begin(t, a, createQuestion())
	if err := store.Delete(t.Context(), "catalog.json"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ListChats(t.Context(), archive.Query{}); !errors.Is(err, conversation.ErrCorrupt) {
		t.Fatalf("missing catalog: %v", err)
	}
	store.WriteFile("catalog.json", []byte("{"))
	if _, err := a.ListChats(t.Context(), archive.Query{}); !errors.Is(err, conversation.ErrCorrupt) {
		t.Fatalf("damaged catalog: %v", err)
	}
}

func TestInterruptedDeletionFinishesOnReopen(t *testing.T) {
	a, store, clock := createArchive()
	begin(t, a, createQuestion())
	name := "turn-" + chatID + "-0000000000000000.json"
	store.Refuse(name, errors.New("file busy"))
	if err := a.Delete(t.Context(), chatID); err == nil {
		t.Fatal("the unfinished deletion was accepted")
	}
	store.Refuse(name, nil)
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
	store.Refuse("catalog.json", errors.New("disk full"))
	if err := a.Delete(t.Context(), chatID); err == nil {
		t.Fatal("the failed deletion was accepted")
	}
	store.Refuse("catalog.json", nil)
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
		if strings.HasPrefix(file.Name, "turn-") {
			store.Refuse(file.Name, errors.New("unexpected transcript read"))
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

func TestFailedEntryCleanupRemainsHiddenUntilRecovery(t *testing.T) {
	_, store, clock := createArchive()
	failure := errors.New("provider unavailable")
	var calls int
	invalidate := func(_ context.Context, id string) error {
		if id != chatID {
			t.Fatalf("invalidated %q", id)
		}
		calls++
		return failure
	}
	a := archive.New("writing", records.NewWithInvalidation(store, invalidate), clock)
	begin(t, a, createQuestion())
	other := createContinuation()
	other.ChatID, other.ParentID = otherID, ""
	begin(t, a, other)
	if err := a.Delete(t.Context(), chatID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	restarted := archive.New("writing", records.NewWithInvalidation(store, invalidate), clock)
	if _, err := restarted.GetMessages(t.Context(), archive.Selection{ChatID: chatID}); !errors.Is(err, conversation.ErrMissing) {
		t.Fatalf("read before a successful cleanup: %v", err)
	}
	if got := getPage(t, restarted, archive.Selection{ChatID: otherID}); len(got.Messages) != 2 {
		t.Fatalf("unrelated chat before retry: %+v", got)
	}
	failure = nil
	if _, err := restarted.GetMessages(t.Context(), archive.Selection{ChatID: chatID}); !errors.Is(err, conversation.ErrMissing) {
		t.Fatalf("deleted chat: %v", err)
	}
	if _, err := restarted.BeginTurn(t.Context(), createQuestion()); !errors.Is(err, conversation.ErrMissing) {
		t.Fatalf("stale question: %v", err)
	}
	if got := getPage(t, restarted, archive.Selection{ChatID: otherID}); len(got.Messages) != 2 || calls != 4 {
		t.Fatalf("other chat: %+v, cleanup attempts: %d", got, calls)
	}
}

func TestNewQuestionFirstAppliesTheCleanupThatFailedEarlier(t *testing.T) {
	_, store, clock := createArchive()
	isAvailable := false
	var forgotten []string
	a := archive.New("writing", records.NewWithInvalidation(store, func(_ context.Context, id string) error {
		if !isAvailable {
			return errors.New("the agent is disabled")
		}
		forgotten = append(forgotten, id)
		return nil
	}), clock)
	begin(t, a, createQuestion())
	if err := a.Delete(t.Context(), chatID); err != nil {
		t.Fatal(err)
	}
	isAvailable = true
	other := createContinuation()
	other.ChatID, other.ParentID = otherID, ""
	begin(t, a, other)
	if len(forgotten) != 1 || forgotten[0] != chatID {
		t.Fatalf("forgotten before the new question: %v", forgotten)
	}
}
