package records

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
)

func createTurn(chatID, runID string, at time.Time) conversation.Turn {
	return conversation.Turn{
		ChatID: chatID,
		Reference: conversation.Reference{
			RunID:      runID,
			QuestionID: "00000000-0000-4000-8000-000000000005",
			AnswerID:   "00000000-0000-4000-8000-000000000006",
		},
		Question:   "Question",
		WrittenAt:  at,
		ModifiedAt: at,
		Status:     conversation.Completed,
	}
}

func TestListChatsIgnoresInvalidFilesAndNamesWithoutTurns(t *testing.T) {
	_, folder := createStore(t)
	for _, name := range []string{
		getFinishedName(firstChatID, nameKey),
		getFinishedName(firstChatID, "invalid"),
		getPendingName(secondChatID, firstRunID),
		getFinishedName(secondChatID, secondRunID),
	} {
		if err := folder.Write(t.Context(), name, []byte("{}")); err != nil {
			t.Fatal(err)
		}
	}
	chats, err := listChats(t.Context(), folder)
	if err != nil {
		t.Fatal(err)
	}
	files := chats[secondChatID]
	if len(chats) != 1 || !files.pending[firstRunID] || !files.finished[secondRunID] {
		t.Fatalf("listed chats: %+v", chats)
	}
	chat := conversation.Chat{Turns: []conversation.Reference{{RunID: secondRunID}, {RunID: firstRunID}}}
	if !files.isListOf(chat) || !slices.Equal(files.listRuns(), []string{firstRunID, secondRunID}) {
		t.Fatalf("run order: %v", files.listRuns())
	}
}

func TestMergeReportsFailuresBeforeAdvancingTheCatalog(t *testing.T) {
	store, folder := createStore(t)
	ctx := t.Context()
	turn := createTurn(firstChatID, firstRunID, time.UnixMilli(1))
	finished := getFinishedName(firstChatID, firstRunID)
	name := getFinishedName(firstChatID, nameKey)
	if err := writeValue(ctx, folder, finished, encodeTurn(turn)); err != nil {
		t.Fatal(err)
	}
	if err := writeValue(ctx, folder, name, storedName{Title: "Atlas"}); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("store unavailable")
	folder.listError = failure
	if _, err := store.ReadCatalog(ctx); !errors.Is(err, failure) {
		t.Fatalf("failed listing: %v, want %v", err, failure)
	}
	folder.listError = nil
	for _, file := range []string{name, finished} {
		folder.SetError(file, failure)
		if _, err := store.ReadCatalog(ctx); !errors.Is(err, failure) {
			t.Fatalf("failed read of %q: %v, want %v", file, err, failure)
		}
		folder.SetError(file, nil)
	}
	folder.writeError = failure
	if _, err := store.ReadCatalog(ctx); !errors.Is(err, failure) {
		t.Fatalf("failed catalog write: %v, want %v", err, failure)
	}
	folder.writeError = nil
	catalog, err := store.ReadCatalog(ctx)
	if err != nil || catalog.Chats[firstChatID].Summary.Title != "Atlas" {
		t.Fatalf("catalog after retry: %+v, %v", catalog, err)
	}
}

func TestMergeRemovesCompletedPendingFilesAfterSavingTheCatalog(t *testing.T) {
	store, folder := createStore(t)
	ctx := t.Context()
	turn := createTurn(firstChatID, firstRunID, time.UnixMilli(1))
	if err := store.SaveTurn(ctx, createCatalog(), turn); err != nil {
		t.Fatal(err)
	}
	pending := getPendingName(firstChatID, firstRunID)
	if err := folder.Write(ctx, pending, []byte("{}")); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("pending file unavailable")
	folder.SetError(pending, failure)
	if _, err := store.ReadCatalog(ctx); !errors.Is(err, failure) {
		t.Fatalf("merge with failed cleanup: %v, want %v", err, failure)
	}
	saved, err := readStoredCatalog(ctx, folder)
	if err != nil || saved.Revision != 2 {
		t.Fatalf("saved catalog: %+v, %v", saved, err)
	}
	folder.SetError(pending, nil)
	catalog, err := store.ReadCatalog(ctx)
	if err != nil || catalog.Revision != 3 || len(catalog.Chats[firstChatID].Turns) != 1 {
		t.Fatalf("retried catalog: %+v, %v", catalog, err)
	}
	if _, err := folder.Read(ctx, pending); !errors.Is(err, host.ErrNotExist) {
		t.Fatalf("pending file: %v, want missing", err)
	}
}

func TestMergeSkipsAnUnreadableExtraTurnWithoutChangingTheRevision(t *testing.T) {
	store, folder := createStore(t)
	ctx := t.Context()
	turn := createTurn(firstChatID, firstRunID, time.UnixMilli(1))
	if err := store.SaveTurn(ctx, createCatalog(), turn); err != nil {
		t.Fatal(err)
	}
	if err := folder.Write(ctx, getFinishedName(firstChatID, secondRunID), []byte("{")); err != nil {
		t.Fatal(err)
	}
	folder.SetError(getFinishedName(firstChatID, nameKey), errors.New("unexpected name read"))
	catalog, err := store.ReadCatalog(ctx)
	chat := catalog.Chats[firstChatID]
	if err != nil || catalog.Revision != 1 || chat.Summary.Revision != 1 ||
		!slices.Equal(chat.Turns, []conversation.Reference{turn.Reference}) {
		t.Fatalf("catalog after reading an unreadable turn: %+v, %v", catalog, err)
	}
}

func TestMergeRebuildsRevisionsAndSkipsUnreadableChats(t *testing.T) {
	store, folder := createStore(t)
	ctx := t.Context()
	for _, turn := range []conversation.Turn{
		createTurn(firstChatID, firstRunID, time.UnixMilli(0)),
		createTurn(secondChatID, secondRunID, time.UnixMilli(1)),
	} {
		name := getFinishedName(turn.ChatID, turn.Reference.RunID)
		if err := writeValue(ctx, folder, name, encodeTurn(turn)); err != nil {
			t.Fatal(err)
		}
	}
	if err := folder.Write(ctx, getFinishedName(thirdChatID, secondRunID), []byte("{")); err != nil {
		t.Fatal(err)
	}
	catalog, err := store.ReadCatalog(ctx)
	if err != nil || len(catalog.Chats) != 2 || catalog.Revision != 3 ||
		catalog.Chats[firstChatID].Summary.Revision != 2 || catalog.Chats[secondChatID].Summary.Revision != 3 {
		t.Fatalf("rebuilt catalog: %+v, %v", catalog, err)
	}
	if _, reported := store.reported.Load(thirdChatID); !reported {
		t.Fatal("the unreadable chat was not reported")
	}
}
