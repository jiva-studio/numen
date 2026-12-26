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
	objects := historyobjects.New(filepath.Join(filepath.Dir(indexPath), "history"))
	writers := vaultwriter.VaultWriters{
		Locks: vaultwriter.NewLocks(), History: historylog.NewRecorder(db.Vaults().History(), objects, testsupport.NewClock(), testsupport.NewHistoryLimits()),
	}
	undo := note.NewUndoRun(note.UndoRunDeps{Entries: db.Vaults().History(), Contents: objects, Readers: vaultreader.Readers{}, Writers: writers})
	restore := note.NewRestoreChange(note.RestoreChangeDeps{Vaults: vaultList{v}, Entries: db.Vaults().History(), Contents: objects, Writers: writers})
	handler := windowhistory.NewHandler(historyusecase.NewListChanges(db.Vaults().History(), func(id string) string { return id }), restore, note.NewUndoVaultRun(vaultList{v}, undo))
	mux := http.NewServeMux()
	mux.Handle(windowhistory.NewRoute(handler, connect.WithInterceptors()))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return numenv1connect.NewHistoryServiceClient(server.Client(), server.URL), v, writers
}

func TestUndoRunRestoresTheNotesOfTheRunAndNamesThem(t *testing.T) {
	client, v, writers := openGarden(t)
	w, err := writers.OpenNoteWriter(v)
	if err != nil {
		t.Fatal(err)
	}
	ctx := vaultdomain.WithRun(vaultdomain.WithCaller(t.Context(), "md.numen.agents.tools.vault"), run)
	if _, err := w.Write(ctx, "Beds/Tomatoes.md", []byte("Water every evening.\n"), domain.FileStat{}); err != nil {
		t.Fatal(err)
	}

	answer, err := client.UndoRun(t.Context(), connect.NewRequest(&v1.UndoRunRequest{VaultId: string(v.ID), Run: run}))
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

	answer, err := client.UndoRun(t.Context(), connect.NewRequest(&v1.UndoRunRequest{VaultId: "orchard", Run: run}))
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
	ctx := vaultdomain.WithRun(vaultdomain.WithCaller(t.Context(), "md.numen.agents.tools.vault"), run)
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
	if got.GetKind() != "write" || got.GetPath() != "Beds/Tomatoes.md" || got.GetCaller() != "md.numen.agents.tools.vault" || got.GetRun() != run || got.GetId() == 0 {
		t.Errorf("the change was answered as %v", got)
	}
}

func TestRestoreChangeAnswersChangedForAChangeWithALaterOne(t *testing.T) {
	client, v, writers := openGarden(t)
	w, err := writers.OpenNoteWriter(v)
	if err != nil {
		t.Fatal(err)
	}
	agent := vaultdomain.WithRun(vaultdomain.WithCaller(t.Context(), "md.numen.agents.tools.vault"), run)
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

func TestListChangesMarksTheChangesOfAnUndoneRun(t *testing.T) {
	client, v, writers := openGarden(t)
	w, err := writers.OpenNoteWriter(v)
	if err != nil {
		t.Fatal(err)
	}
	const later = "01JRUNFROST000000000000000"
	for _, write := range []struct{ run, content string }{
		{run, "Water every evening.\n"},
		{later, "Water twice a week.\n"},
	} {
		ctx := vaultdomain.WithRun(t.Context(), write.run)
		if _, err := w.Write(ctx, "Beds/Tomatoes.md", []byte(write.content), domain.FileStat{}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := client.UndoRun(t.Context(), connect.NewRequest(&v1.UndoRunRequest{VaultId: string(v.ID), Run: run})); err != nil {
		t.Fatal(err)
	}

	answer, err := client.ListChanges(t.Context(), connect.NewRequest(&v1.ListChangesRequest{VaultId: string(v.ID)}))
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range answer.Msg.GetChanges() {
		if got, want := change.GetIsRunUndone(), change.GetRun() == run; got != want {
			t.Errorf("the change of run %q is marked undone: %v, want %v", change.GetRun(), got, want)
		}
	}
}
