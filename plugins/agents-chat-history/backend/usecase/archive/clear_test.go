package archive_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/adapter/records"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/usecase/archive"
)

type failingClear struct {
	*testsupport.Folder
}

func (s failingClear) Delete(ctx context.Context, name string) error {
	if strings.HasPrefix(name, "pending-") {
		return errors.New("disk full")
	}
	return s.Folder.Delete(ctx, name)
}

func TestClearFencesLateWritesAndRetriesAfterRestart(t *testing.T) {
	a, store, clock := createArchive()
	begin(t, a, createQuestion())
	vaults := archive.NewVaults(func(string) ports.Records { return records.New(failingClear{store}) }, clock)
	if err := vaults.PrepareClear(t.Context(), "writing"); err != nil {
		t.Fatal(err)
	}
	if err := vaults.FinishClear(t.Context(), "writing"); err == nil {
		t.Fatal("accepted a partial deletion")
	}
	restarted := archive.NewVaults(func(string) ports.Records { return records.New(store) }, clock)
	chat := restarted.GetArchive(t.Context(), "writing")
	if _, err := chat.ListChats(t.Context(), archive.Query{Limit: 20}); !errors.Is(err, conversation.ErrConflict) {
		t.Fatalf("exposed a partially deleted archive: %v", err)
	}
	if err := restarted.PrepareClear(t.Context(), "writing"); err != nil {
		t.Fatal(err)
	}
	if err := restarted.FinishClear(t.Context(), "writing"); err != nil {
		t.Fatal(err)
	}
	list, err := chat.ListChats(t.Context(), archive.Query{Limit: 20})
	if err != nil || len(list.Chats) != 0 || list.Revision <= 1 {
		t.Fatalf("cleared archive: %+v, %v", list, err)
	}
	files, err := store.List(t.Context())
	if err != nil || len(files) != 1 || files[0].Name != "catalog.json" {
		t.Fatalf("remaining files: %+v, %v", files, err)
	}
	if _, err := chat.BeginTurn(t.Context(), createQuestion()); !errors.Is(err, conversation.ErrMissing) {
		t.Fatalf("late import: %v", err)
	}
	if err := chat.FinishTurn(t.Context(), archive.Output{ChatID: chatID, RunID: runID, Sequence: 1, Text: "late", Status: conversation.Completed}); !errors.Is(err, conversation.ErrMissing) {
		t.Fatalf("late output: %v", err)
	}
}
