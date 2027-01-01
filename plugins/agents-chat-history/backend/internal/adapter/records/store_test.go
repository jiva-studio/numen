package records

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
)

func TestReadTurnRejectsMismatchedIdentities(t *testing.T) {
	store, folder := createStore(t)
	ctx := t.Context()
	turn := createTurn(firstChatID, firstRunID, time.UnixMilli(1))
	name := getFinishedName(firstChatID, firstRunID)
	for _, change := range []struct {
		field string
		id    *string
		value string
	}{
		{"chat", &turn.ChatID, secondChatID},
		{"run", &turn.Reference.RunID, secondRunID},
		{"question", &turn.Reference.QuestionID, "invalid"},
		{"answer", &turn.Reference.AnswerID, "invalid"},
	} {
		original := *change.id
		*change.id = change.value
		if err := writeValue(ctx, folder, name, encodeTurn(turn)); err != nil {
			t.Fatal(err)
		}
		*change.id = original
		got, err := store.ReadTurn(ctx, firstChatID, firstRunID)
		if !errors.Is(err, conversation.ErrCorrupt) || got != (conversation.Turn{}) {
			t.Fatalf("wrong %s: got %+v, %v", change.field, got, err)
		}
	}
}

func TestReadTurnReportsFinishedFileErrorsWithPendingTurnPresent(t *testing.T) {
	store, folder := createStore(t)
	ctx := t.Context()
	turn := createTurn(firstChatID, firstRunID, time.UnixMilli(1))
	turn.Status = conversation.Pending
	if err := store.SaveTurn(ctx, createCatalog(), turn); err != nil {
		t.Fatal(err)
	}
	name := getFinishedName(firstChatID, firstRunID)
	failure := errors.New("read unavailable")
	folder.SetError(name, failure)
	if _, err := store.ReadTurn(ctx, firstChatID, firstRunID); !errors.Is(err, failure) {
		t.Fatalf("failed read: %v, want %v", err, failure)
	}
	folder.SetError(name, nil)
	if err := folder.Write(ctx, name, []byte("{")); err != nil {
		t.Fatal(err)
	}
	_, err := store.ReadTurn(ctx, firstChatID, firstRunID)
	_, isSyntaxError := errors.AsType[*json.SyntaxError](err)
	if !errors.Is(err, conversation.ErrCorrupt) || !isSyntaxError || !strings.Contains(err.Error(), name) {
		t.Fatalf("damaged finished turn: %v", err)
	}
}

func TestReadCatalogReportsReadFailureAndResumesDeletion(t *testing.T) {
	store, folder := createStore(t)
	ctx := t.Context()
	catalog := encodeCatalog(createCatalog())
	catalog.Deleting = firstChatID
	if err := writeCatalog(ctx, folder, catalog); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("catalog unavailable")
	folder.SetError(catalogFile, failure)
	if _, err := store.ReadCatalog(ctx); !errors.Is(err, failure) {
		t.Fatalf("catalog read: %v, want %v", err, failure)
	}
	folder.SetError(catalogFile, nil)
	folder.writeError = failure
	if _, err := store.ReadCatalog(ctx); !errors.Is(err, failure) {
		t.Fatalf("finishing deletion: %v, want %v", err, failure)
	}
	folder.writeError = nil
	if _, err := store.ReadCatalog(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := readStoredCatalog(ctx, folder)
	if err != nil || got.Deleting != "" {
		t.Fatalf("after retry: %+v, %v", got, err)
	}
	folder.listError = errors.New("listing unavailable")
	if _, err := store.ReadCatalog(ctx); err != nil {
		t.Fatalf("reading the current catalog: %v", err)
	}
}

func TestReadStoredCatalogRequiresBothMaps(t *testing.T) {
	_, folder := createStore(t)
	for _, catalog := range []storedCatalog{
		{Chats: map[string]storedChat{}},
		{Deleted: map[string]bool{}},
	} {
		if err := writeCatalog(t.Context(), folder, catalog); err != nil {
			t.Fatal(err)
		}
		if _, err := readStoredCatalog(t.Context(), folder); !errors.Is(err, conversation.ErrCorrupt) {
			t.Fatalf("incomplete catalog %+v: %v", catalog, err)
		}
	}
}

func TestSaveTurnKeepsPendingWhenFinishedWriteFails(t *testing.T) {
	store, folder := createStore(t)
	ctx := t.Context()
	turn := createTurn(firstChatID, firstRunID, time.UnixMilli(1))
	turn.Status = conversation.Pending
	if err := store.SaveTurn(ctx, createCatalog(), turn); err != nil {
		t.Fatal(err)
	}
	catalog, err := store.ReadCatalog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	turn.Status = conversation.Completed
	name := getFinishedName(firstChatID, firstRunID)
	failure := errors.New("write unavailable")
	folder.SetError(name, failure)
	if err := store.SaveTurn(ctx, catalog, turn); !errors.Is(err, failure) {
		t.Fatalf("finished write: %v, want %v", err, failure)
	}
	folder.SetError(name, nil)
	got, err := store.ReadTurn(ctx, firstChatID, firstRunID)
	if err != nil || got.Status != conversation.Pending {
		t.Fatalf("after failed write: %+v, %v", got, err)
	}
	stored, err := readStoredCatalog(ctx, folder)
	if err != nil || stored.Revision != catalog.Revision {
		t.Fatalf("catalog after failed write: %+v, %v", stored, err)
	}
}

func TestSaveTurnRecoversAfterCatalogWriteFails(t *testing.T) {
	store, folder := createStore(t)
	ctx := t.Context()
	if err := store.SaveCatalog(ctx, createCatalog()); err != nil {
		t.Fatal(err)
	}
	catalog, err := store.ReadCatalog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	turn := createTurn(firstChatID, firstRunID, time.UnixMilli(1))
	failure := errors.New("catalog unavailable")
	folder.writeError = failure
	if err := store.SaveTurn(ctx, catalog, turn); !errors.Is(err, failure) {
		t.Fatalf("catalog write: %v, want %v", err, failure)
	}
	folder.writeError = nil
	recovered, err := store.ReadCatalog(ctx)
	if err != nil || recovered.Chats[firstChatID].FindTurn(firstRunID) != 0 {
		t.Fatalf("catalog after recovery: %+v, %v", recovered, err)
	}
}

func TestSaveTurnRetriesPendingCleanupAfterDeleteFailure(t *testing.T) {
	store, folder := createStore(t)
	ctx := t.Context()
	turn := createTurn(firstChatID, firstRunID, time.UnixMilli(1))
	turn.Status = conversation.Pending
	if err := store.SaveTurn(ctx, createCatalog(), turn); err != nil {
		t.Fatal(err)
	}
	catalog, err := store.ReadCatalog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	pending := getPendingName(firstChatID, firstRunID)
	failure := errors.New("delete unavailable")
	folder.SetError(pending, failure)
	turn.Status = conversation.Completed
	if err := store.SaveTurn(ctx, catalog, turn); !errors.Is(err, failure) {
		t.Fatalf("pending cleanup: %v, want %v", err, failure)
	}
	folder.SetError(pending, nil)
	got, err := store.ReadTurn(ctx, firstChatID, firstRunID)
	if err != nil || got.Status != conversation.Completed {
		t.Fatalf("finished turn: %+v, %v", got, err)
	}
	if _, err := store.ReadCatalog(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := folder.Read(ctx, pending); !errors.Is(err, host.ErrNotExist) {
		t.Fatalf("pending file after recovery: %v", err)
	}
}

func TestSaveCatalogPreservesPreviousFileOnEncodingFailure(t *testing.T) {
	store, folder := createStore(t)
	ctx := t.Context()
	catalog := createCatalog()
	if err := store.SaveCatalog(ctx, catalog); err != nil {
		t.Fatal(err)
	}
	catalog.Waits = map[string]conversation.Wait{firstChatID: {FoundAt: time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)}}
	if err := store.SaveCatalog(ctx, catalog); err == nil {
		t.Fatal("accepted a date outside the JSON time range")
	}
	got, err := readStoredCatalog(ctx, folder)
	if err != nil || len(got.Waits) != 0 {
		t.Fatalf("catalog after encoding failure: %+v, %v", got, err)
	}
}
