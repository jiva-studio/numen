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
}

func (s failingCatalog) Write(ctx context.Context, name string, content []byte) error {
	if name == "catalog.json" {
		return errors.New("disk full")
	}
	return s.Store.Write(ctx, name, content)
}

func TestRetryAfterTheCatalogWriteFailsKeepsTheQuestion(t *testing.T) {
	_, store, clock := createArchive()
	a := archive.New("writing", records.New(failingCatalog{store}), clock)
	if _, err := a.BeginTurn(t.Context(), createQuestion()); err == nil {
		t.Fatal("the missing catalog acknowledgement was accepted")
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
	next := createQuestion()
	next.ParentID = answerID
	next.Reference = conversation.Reference{RunID: "00000000-0000-4000-8000-000000000006", QuestionID: "00000000-0000-4000-8000-000000000007", AnswerID: "00000000-0000-4000-8000-000000000008"}
	begin(t, restarted, next)
	page = getPage(t, restarted, archive.Selection{ChatID: chatID, MessageID: answerID, Limit: 1})
	if len(page.Messages) != 1 || page.Messages[0].Status != conversation.Interrupted || !page.HasLater || !page.HasEarlier {
		t.Fatalf("address after continuation: %+v", page)
	}
	page = getPage(t, restarted, archive.Selection{ChatID: chatID, AfterID: answerID})
	if len(page.Messages) != 2 || page.Messages[0].ParentID != answerID {
		t.Fatalf("continuation: %+v", page)
	}
}

func TestPrivateMarkerFailurePreventsAnyHistoryWrite(t *testing.T) {
	a, store, _ := createArchive()
	failure := errors.New("private marker unavailable")
	store.Refuse("numen.private", failure)
	if _, err := a.BeginTurn(t.Context(), createQuestion()); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	files, err := store.List(t.Context())
	if err != nil || len(files) != 0 {
		t.Fatalf("files: %+v, %v", files, err)
	}
}

func TestOutputRejectsChangedReplayAndMissingSequence(t *testing.T) {
	a, _, _ := createArchive()
	begin(t, a, createQuestion())
	output := archive.Output{ChatID: chatID, RunID: runID, Text: "first", Sequence: 1}
	if err := a.AppendOutput(t.Context(), output); err != nil {
		t.Fatal(err)
	}
	output.Text = "different"
	if err := a.AppendOutput(t.Context(), output); !errors.Is(err, conversation.ErrConflict) {
		t.Errorf("changed replay: %v", err)
	}
	output.Sequence = 3
	if err := a.AppendOutput(t.Context(), output); !errors.Is(err, conversation.ErrConflict) {
		t.Errorf("gap: %v", err)
	}
}

func TestPartialAnswerSurvivesAStopAndARepeatedChunk(t *testing.T) {
	a, store, clock := createArchive()
	begin(t, a, createQuestion())
	part := strings.Repeat("волк🐾", 12000)
	output := archive.Output{ChatID: chatID, RunID: runID, Text: part, Sequence: 1}
	for range 2 {
		if err := a.AppendOutput(t.Context(), output); err != nil {
			t.Fatal(err)
		}
	}
	restarted := archive.New("writing", records.New(store), clock)
	page := getPage(t, restarted, archive.Selection{ChatID: chatID, MessageID: answerID, Limit: 1})
	if !page.HasEarlier || len(page.Messages) != 1 || page.Messages[0].Text != part || !page.Messages[0].IsInterrupted {
		t.Fatal("the partial answer was not restored once")
	}
	last := archive.Output{ChatID: chatID, RunID: runID, Sequence: 2, Status: conversation.Failed, Failure: "connection closed"}
	for range 2 {
		if err := restarted.FinishTurn(t.Context(), last); err != nil {
			t.Fatal(err)
		}
	}
	got := getPage(t, restarted, archive.Selection{ChatID: chatID, AfterID: questionID}).Messages[0]
	if got.Text != part || got.Status != conversation.Failed || got.Failure != last.Failure {
		t.Fatal("the failure replaced the answer")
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
	store.WriteFile("catalog.json", []byte("{"))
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
	if err := restarted.AppendOutput(t.Context(), archive.Output{ChatID: chatID, RunID: runID, Sequence: 1, Text: "late"}); !errors.Is(err, conversation.ErrMissing) {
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
