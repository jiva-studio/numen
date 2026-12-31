package records

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/testsupport"
)

const (
	firstChatID  = "00000000-0000-4000-8000-000000000001"
	secondChatID = "00000000-0000-4000-8000-000000000002"
	firstRunID   = "00000000-0000-4000-8000-000000000003"
	secondRunID  = "00000000-0000-4000-8000-000000000004"
	thirdChatID  = "00000000-0000-4000-8000-000000000007"
)

type faultFolder struct {
	*testsupport.Folder
	listError  error
	writeError error
}

func (f *faultFolder) List(ctx context.Context) ([]host.StoreFile, error) {
	if f.listError != nil {
		return nil, f.listError
	}
	return f.Folder.List(ctx)
}

func (f *faultFolder) Write(ctx context.Context, name string, data []byte) error {
	if name == catalogFile && f.writeError != nil {
		return f.writeError
	}
	return f.Folder.Write(ctx, name, data)
}

func createStore(t *testing.T) (Store, *faultFolder) {
	t.Helper()
	folder := &faultFolder{Folder: testsupport.NewFolder()}
	store, ok := New(folder).RecordReader.(Store)
	if !ok {
		t.Fatal("record reader is not a store")
	}
	return store, folder
}

func TestPrepareClearReservesCatalogOnlyChatsAndResetsPendingWork(t *testing.T) {
	store, folder := createStore(t)
	ctx := t.Context()
	catalog := createCatalog()
	catalog.PutChat(conversation.Chat{Summary: conversation.Summary{ChatID: firstChatID}})
	catalog.Waits = map[string]conversation.Wait{firstChatID: {FoundAt: time.UnixMilli(1)}}
	pending := encodeCatalog(catalog)
	pending.Deleting = secondChatID
	if err := writeCatalog(ctx, folder, pending); err != nil {
		t.Fatal(err)
	}
	if err := folder.Write(ctx, getPendingName(secondChatID, firstRunID), []byte("{}")); err != nil {
		t.Fatal(err)
	}
	if err := store.PrepareClear(ctx); err != nil {
		t.Fatal(err)
	}
	listError := errors.New("listing unavailable")
	folder.listError = listError
	if err := store.PrepareClear(ctx); err != nil {
		t.Fatalf("repeated preparation: %v", err)
	}
	if err := store.FinishClear(ctx); !errors.Is(err, listError) {
		t.Fatalf("finish with failed listing: %v, want %v", err, listError)
	}
	got, err := readStoredCatalog(ctx, folder)
	if err != nil {
		t.Fatal(err)
	}
	if !got.IsClearing || got.Revision != catalog.Revision+1 || len(got.Chats) != 0 ||
		len(got.Waits) != 0 || got.Deleting != "" || !got.Deleted[firstChatID] || !got.Deleted[secondChatID] {
		t.Fatalf("catalog during clear: %+v", got)
	}
	folder.listError = nil
	if err := store.FinishClear(ctx); err != nil {
		t.Fatal(err)
	}
	folder.listError = listError
	if err := store.FinishClear(ctx); err != nil {
		t.Fatalf("repeated completion: %v", err)
	}
}

func TestClearReportsCatalogReadAndListingFailures(t *testing.T) {
	store, folder := createStore(t)
	readError := errors.New("catalog unavailable")
	listError := errors.New("listing unavailable")
	folder.SetError(catalogFile, readError)
	folder.listError = listError
	if err := store.PrepareClear(t.Context()); !errors.Is(err, readError) {
		t.Fatalf("prepare: %v, want %v", err, readError)
	}
	if err := store.FinishClear(t.Context()); !errors.Is(err, readError) {
		t.Fatalf("finish: %v, want %v", err, readError)
	}
	folder.SetError(catalogFile, nil)
	if err := store.PrepareClear(t.Context()); !errors.Is(err, listError) {
		t.Fatalf("prepare: %v, want %v", err, listError)
	}
	if _, err := folder.Read(t.Context(), catalogFile); !errors.Is(err, host.ErrNotExist) {
		t.Fatalf("catalog after failed listing: %v, want no file", err)
	}
}

func TestDeleteChatRecordsTheDeletionBeforeRemovingOnlyItsFiles(t *testing.T) {
	store, folder := createStore(t)
	ctx := t.Context()
	removed := getFinishedName(firstChatID, firstRunID)
	missing := getPendingName(firstChatID, firstRunID)
	other := getFinishedName(secondChatID, firstRunID)
	invalid := getFinishedName(firstChatID, "invalid")
	for _, name := range []string{removed, other, invalid} {
		if err := folder.Write(ctx, name, []byte("{}")); err != nil {
			t.Fatal(err)
		}
	}
	catalog := createCatalog()
	catalog.Deleted[firstChatID] = true
	writeError := errors.New("catalog unavailable")
	folder.writeError = writeError
	if err := store.DeleteChat(ctx, catalog, firstChatID); !errors.Is(err, writeError) {
		t.Fatalf("delete with failed write: %v, want %v", err, writeError)
	}
	if _, err := folder.Read(ctx, removed); err != nil {
		t.Fatalf("file after failed write: %v", err)
	}
	folder.writeError = nil
	listError := errors.New("listing unavailable")
	folder.listError = listError
	if err := store.DeleteChat(ctx, catalog, firstChatID); !errors.Is(err, listError) {
		t.Fatalf("delete with failed listing: %v, want %v", err, listError)
	}
	pending, err := readStoredCatalog(ctx, folder)
	if err != nil || pending.Deleting != firstChatID {
		t.Fatalf("deletion to resume: %+v, %v", pending, err)
	}
	folder.listError = nil
	folder.SetError(missing, host.ErrNotExist)
	if err := deleteFile(ctx, folder, missing); err != nil {
		t.Fatalf("removing a missing file: %v", err)
	}
	if err := store.finishDeletion(ctx, pending); err != nil {
		t.Fatal(err)
	}
	if _, err := folder.Read(ctx, removed); !errors.Is(err, host.ErrNotExist) {
		t.Fatalf("removed file: %v, want missing", err)
	}
	for _, name := range []string{other, invalid} {
		if _, err := folder.Read(ctx, name); err != nil {
			t.Fatalf("retained file %q: %v", name, err)
		}
	}
}
