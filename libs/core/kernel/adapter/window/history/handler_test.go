package history_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/historylog"
	windowhistory "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/history"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/historyobjects"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/revisions"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	historyusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/history"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

const run = "01JRUNHEAT0000000000000000"

type vaultList []domain.Vault

func (l vaultList) List() ([]domain.Vault, error) { return l, nil }

func openGarden(t *testing.T) (numenv1connect.HistoryServiceClient, domain.Vault, vaultwriter.VaultWriters) {
	t.Helper()
	v := vaulttest.NewVault(t, map[string]string{"Beds/Tomatoes.md": "Water every morning.\n"})
	indexPath := indexfile.GetPath(t)
	db, err := index.Open(t.Context(), indexPath, index.DisableSync())
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)
	objects := historyobjects.New(filepath.Join(filepath.Dir(indexPath), "history"), testsupport.NewClock())
	writers := vaultwriter.VaultWriters{
		Locks: vaultwriter.NewLocks(), History: historylog.NewRecorder(db.Vaults().History(), objects, testsupport.NewClock(), testsupport.NewEntropy(), testsupport.NewHistoryLimits()),
	}
	undo := note.NewUndoChangeSet(note.UndoChangeSetDeps{
		Entries: db.Vaults().History(), Contents: objects, Readers: vaultreader.Readers{}, Writers: writers,
		Now: testsupport.NewClock(), Entropy: testsupport.NewEntropy(),
	})
	restore := note.NewRestoreChange(note.RestoreChangeDeps{
		Vaults: vaultList{v}, Entries: db.Vaults().History(), Contents: objects,
		Readers: vaultreader.Readers{}, Writers: writers, Creator: writers,
	})
	list := historyusecase.NewListChanges(db.Vaults().History(), func(id string) string { return id })
	handler := windowhistory.NewHandler(list, restore,
		note.NewUndoVaultChangeSet(vaultList{v}, undo), revisions.NewCounter[domain.VaultID]())
	mux := http.NewServeMux()
	mux.Handle(windowhistory.NewRoute(handler, connect.WithInterceptors()))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return numenv1connect.NewHistoryServiceClient(server.Client(), server.URL), v, writers
}

func TestWatchChangesSendsTheCountAtOnceAndOnAChange(t *testing.T) {
	changes := revisions.NewCounter[domain.VaultID]()
	handler := windowhistory.NewHandler(nil, nil, nil, changes)
	mux := http.NewServeMux()
	mux.Handle(windowhistory.NewRoute(handler, connect.WithInterceptors()))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	client := numenv1connect.NewHistoryServiceClient(server.Client(), server.URL)
	stream, err := client.WatchChanges(t.Context(), connect.NewRequest(&v1.WatchChangesRequest{VaultId: "garden"}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := stream.Close(); err != nil {
			t.Log(err)
		}
	})
	if !stream.Receive() || stream.Msg().GetRevision() != 0 {
		t.Fatalf("the watch did not start at no change: %v", stream.Err())
	}

	changes.Report("garden")

	for stream.Receive() {
		if stream.Msg().GetRevision() == 1 {
			return
		}
	}
	t.Fatalf("the change was not sent: %v", stream.Err())
}

func TestUndoRunRestoresTheNotesOfTheRunAndNamesThem(t *testing.T) {
	client, v, writers := openGarden(t)
	w, err := writers.OpenNoteWriter(v)
	if err != nil {
		t.Fatal(err)
	}
	ctx := vaultdomain.WithChangeSet(vaultdomain.WithCaller(t.Context(), "md.numen.agents.tools.vault"), run)
	if _, err := w.Write(ctx, "Beds/Tomatoes.md", []byte("Water every evening.\n"), domain.FileStat{}); err != nil {
		t.Fatal(err)
	}

	answer, err := client.UndoChangeSet(t.Context(), connect.NewRequest(&v1.UndoChangeSetRequest{VaultId: string(v.ID), ChangeSet: run}))
	if err != nil {
		t.Fatal(err)
	}
	if got := answer.Msg.GetUndone(); !slices.Equal(got, []string{"Beds/Tomatoes.md"}) || len(answer.Msg.GetKept()) != 0 {
		t.Errorf("undone %v and kept %v, want only Beds/Tomatoes.md undone", got, answer.Msg.GetKept())
	}
	raw, err := os.ReadFile(filepath.Join(v.Path, "Beds", "Tomatoes.md"))
	if err != nil || string(raw) != "Water every morning.\n" {
		t.Errorf("the note reads %q (%v) after the undo, want what it read before the run", raw, err)
	}
}

func TestUndoRunInAVaultNotOnTheListAnswersNotFound(t *testing.T) {
	client, _, _ := openGarden(t)

	answer, err := client.UndoChangeSet(t.Context(), connect.NewRequest(&v1.UndoChangeSetRequest{VaultId: "orchard", ChangeSet: run}))
	if err != nil {
		t.Fatal(err)
	}
	if answer.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NOT_FOUND {
		t.Errorf("the answer carries %v, want ERROR_CODE_NOT_FOUND", answer.Msg.GetError())
	}
}

func TestListChangesAnswersTheChangesOfTheVaultWithTheirSource(t *testing.T) {
	client, v, writers := openGarden(t)
	w, err := writers.OpenNoteWriter(v)
	if err != nil {
		t.Fatal(err)
	}
	ctx := vaultdomain.WithChangeSet(vaultdomain.WithCaller(t.Context(), "md.numen.agents.tools.vault"), run)
	if _, err := w.Write(ctx, "Beds/Tomatoes.md", []byte("Water every evening.\n"), domain.FileStat{}); err != nil {
		t.Fatal(err)
	}

	answer, err := client.ListChanges(t.Context(), connect.NewRequest(&v1.ListChangesRequest{
		VaultId: string(v.ID), Source: v1.HistorySource_HISTORY_SOURCE_AGENT,
	}))
	if err != nil {
		t.Fatal(err)
	}
	changes := answer.Msg.GetChanges()
	if len(changes) != 1 {
		t.Fatalf("listed %d changes, want the write of the agent", len(changes))
	}
	got := changes[0]
	if got.GetKind() != "write" || got.GetPath() != "Beds/Tomatoes.md" || got.GetCaller() != "md.numen.agents.tools.vault" || got.GetChangeSet() != run || got.GetId() == 0 {
		t.Errorf("the change was answered as %v", got)
	}
}

func TestRestoreChangeAnswersChangedForAChangeWithALaterOne(t *testing.T) {
	client, v, writers := openGarden(t)
	w, err := writers.OpenNoteWriter(v)
	if err != nil {
		t.Fatal(err)
	}
	agent := vaultdomain.WithChangeSet(vaultdomain.WithCaller(t.Context(), "md.numen.agents.tools.vault"), run)
	if _, err := w.Write(agent, "Beds/Tomatoes.md", []byte("Water every evening.\n"), domain.FileStat{}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(t.Context(), "Beds/Tomatoes.md", []byte("Water at noon.\n"), domain.FileStat{}); err != nil {
		t.Fatal(err)
	}
	listed, err := client.ListChanges(t.Context(), connect.NewRequest(&v1.ListChangesRequest{VaultId: string(v.ID)}))
	if err != nil {
		t.Fatal(err)
	}
	changes := listed.Msg.GetChanges()
	if len(changes) != 2 {
		t.Fatalf("listed %d changes, want two", len(changes))
	}

	earlier, err := client.RestoreChange(t.Context(), connect.NewRequest(&v1.RestoreChangeRequest{VaultId: string(v.ID), Id: changes[1].GetId()}))
	if err != nil {
		t.Fatal(err)
	}
	latest, err := client.RestoreChange(t.Context(), connect.NewRequest(&v1.RestoreChangeRequest{VaultId: string(v.ID), Id: changes[0].GetId()}))
	if err != nil {
		t.Fatal(err)
	}

	if earlier.Msg.GetError() != v1.ErrorCode_ERROR_CODE_CHANGED {
		t.Errorf("the earlier change answered %v, want ERROR_CODE_CHANGED", earlier.Msg.GetError())
	}
	if latest.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Errorf("the latest change answered %v", latest.Msg.GetError())
	}
	raw, err := os.ReadFile(filepath.Join(v.Path, "Beds", "Tomatoes.md"))
	if err != nil || string(raw) != "Water every evening.\n" {
		t.Errorf("the note reads %q (%v), want its content before the latest change", raw, err)
	}
}

func TestListChangesReadsEverySourceOfTheWire(t *testing.T) {
	client, v, _ := openGarden(t)
	for value, name := range v1.HistorySource_name {
		answer, err := client.ListChanges(t.Context(), connect.NewRequest(&v1.ListChangesRequest{
			VaultId: string(v.ID), Source: v1.HistorySource(value),
		}))
		if err != nil {
			t.Fatal(err)
		}
		if answer.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
			t.Errorf("source %s answered %v", name, answer.Msg.GetError())
		}
	}

	answer, err := client.ListChanges(t.Context(), connect.NewRequest(&v1.ListChangesRequest{
		VaultId: string(v.ID), Source: v1.HistorySource(1 << 10),
	}))
	if err != nil {
		t.Fatal(err)
	}
	if answer.Msg.GetError() != v1.ErrorCode_ERROR_CODE_INVALID {
		t.Errorf("a source past the schema answered %v, want ERROR_CODE_INVALID", answer.Msg.GetError())
	}
}

func TestListChangesAnswersWhichChangeSetsWereReverted(t *testing.T) {
	client, v, writers := openGarden(t)
	w, err := writers.OpenNoteWriter(v)
	if err != nil {
		t.Fatal(err)
	}
	ctx := vaultdomain.WithChangeSet(t.Context(), run)
	if _, err := w.Write(ctx, "Beds/Tomatoes.md", []byte("Water every evening.\n"), domain.FileStat{}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.UndoChangeSet(t.Context(), connect.NewRequest(&v1.UndoChangeSetRequest{VaultId: string(v.ID), ChangeSet: run})); err != nil {
		t.Fatal(err)
	}

	answer, err := client.ListChanges(t.Context(), connect.NewRequest(&v1.ListChangesRequest{VaultId: string(v.ID)}))
	if err != nil {
		t.Fatal(err)
	}
	changes := answer.Msg.GetChanges()
	if len(changes) != 2 {
		t.Fatalf("listed %d changes, want the write and its undo", len(changes))
	}
	undo, written := changes[0], changes[1]
	if undo.GetRevertsChangeSet() != run || undo.GetChangeSet() == "" || undo.GetChangeSet() == run || undo.GetIsReverted() {
		t.Errorf("the undo was answered as %v", undo)
	}
	if written.GetRevertsChangeSet() != "" || !written.GetIsReverted() {
		t.Errorf("the write was answered as %v", written)
	}
}
