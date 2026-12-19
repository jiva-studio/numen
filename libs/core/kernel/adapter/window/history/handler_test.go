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
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

const run = "01JRUNHEAT0000000000000000"

type vaultList []domain.Vault

func (l vaultList) List() ([]domain.Vault, error) { return l, nil }

// openGarden serves the undo over a vault whose writes are recorded in a real index, and returns the writers that
// write into it.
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
		Locks: vaultwriter.NewLocks(), History: historylog.NewRecorder(db.Vaults().History(), objects, testsupport.NewClock()),
	}
	undo := note.NewUndoRun(note.UndoRunDeps{Entries: db.Vaults().History(), Contents: objects, Readers: vaultreader.Readers{}, Writers: writers})
	handler := windowhistory.NewHandler(note.NewUndoVaultRun(vaultList{v}, undo))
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
