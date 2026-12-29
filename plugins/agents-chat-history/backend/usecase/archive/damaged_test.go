package archive_test

import (
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/adapter/records"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/usecase/archive"
)

type reportingReader struct {
	ports.RecordReader
	reported map[string]bool
}

func (r *reportingReader) ReportSkipped(chatID string, _ error) {
	r.reported[chatID] = true
}

func TestAnUnreadableExpiredChatDoesNotBlockTheVault(t *testing.T) {
	a, store, clock := createArchive()
	begin(t, a, createQuestion())
	finishQuestion(t, a, chatID)
	clock.Advance(23 * time.Hour)
	other := createQuestion()
	other.ChatID = otherID
	begin(t, a, other)
	finishQuestion(t, a, otherID)
	if err := store.Write(t.Context(), finishedFile, []byte("{")); err != nil {
		t.Fatal(err)
	}
	clock.Advance(time.Hour)
	opened := records.New(store)
	reporting := &reportingReader{RecordReader: opened.RecordReader, reported: map[string]bool{}}
	opened.RecordReader = reporting
	restarted := openWithDayPolicy(t, opened, clock)
	if _, err := restarted.ListChats(t.Context(), archive.Query{}); err != nil {
		t.Fatalf("list: %v", err)
	}
	if got := getPage(t, restarted, archive.Selection{ChatID: otherID}); len(got.Messages) != 2 {
		t.Fatalf("other chat: %+v", got)
	}
	next := createContinuation()
	next.ChatID = otherID
	begin(t, restarted, next)
	if len(reporting.reported) != 1 || !reporting.reported[chatID] {
		t.Fatalf("reported: %v", reporting.reported)
	}
}

func TestADamagedCatalogCanStillBeCleared(t *testing.T) {
	a, store, clock := createArchive()
	begin(t, a, createQuestion())
	if err := store.Write(t.Context(), "catalog.json", []byte("{")); err != nil {
		t.Fatal(err)
	}
	vaults := archive.NewVaults(func(string) ports.Records { return records.New(store) }, clock)
	t.Cleanup(func() {
		if err := vaults.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := vaults.PrepareClear(t.Context(), "writing"); err != nil {
		t.Fatal(err)
	}
	if err := vaults.FinishClear(t.Context(), "writing"); err != nil {
		t.Fatal(err)
	}
	cleared := vaults.GetArchive(t.Context(), "writing")
	list, err := cleared.ListChats(t.Context(), archive.Query{})
	if err != nil || len(list.Chats) != 0 {
		t.Fatalf("cleared archive: %+v, %v", list, err)
	}
	files, err := store.List(t.Context())
	if err != nil || len(files) != 1 {
		t.Fatalf("remaining files: %+v, %v", files, err)
	}
	if _, err := cleared.BeginTurn(t.Context(), createQuestion()); !errors.Is(err, conversation.ErrMissing) {
		t.Fatalf("late write: %v", err)
	}
}
