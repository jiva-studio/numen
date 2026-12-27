package editor_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/windowlifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	noteusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

func refuseToUpdate(context.Context, domain.Vault, []string) error {
	return errors.New("the index is held open elsewhere")
}

func unwritten(t *testing.T, notes map[string]string) *going {
	t.Helper()

	f := openWindow(t, nil, notes)
	waitForScan(t, f)
	*f.write = noteusecase.NewWrite(vaultreader.Readers{}, newVaultWriters(), refuseToUpdate, testsupport.NewClock(), testsupport.NewEntropy(), nil)
	return f
}

func TestWriteNote_IndexFailureStillSucceeds(t *testing.T) {
	t.Parallel()
	f := unwritten(t, map[string]string{"Note.md": "---\ntitle: Note\n---\n\n# Note\n"})

	answer, err := f.client.WriteNote(t.Context(), connect.NewRequest(&v1.WriteNoteRequest{
		Path: "Note.md",
		Body: "what the user typed\n",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if answer.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("saving answered %+v", answer.Msg)
	}
	// Without it the next save has no token to present and is rejected as a
	// conflicting external change.
	if answer.Msg.GetFileStat() == nil {
		t.Error("the save landed and the client was handed no fingerprint")
	}
	if !answer.Msg.GetIsIndexOutdated() {
		t.Error("the save is answered as findable and search does not hold it")
	}
	if target := onDisk(t, f.root, "Note.md"); !strings.Contains(target, "what the user typed") {
		t.Errorf("the note on disk is %q", target)
	}
}

// TestASaveTheIndexCameLevelWithSaysNothingIsBehind is the control. A flag set
// on every save carries no information, and a client shown a warning after
// every save learns to ignore it.
func TestASaveTheIndexCameLevelWithReturnsNothingIsPrior(t *testing.T) {
	t.Parallel()
	f := openWindow(t, nil, map[string]string{"Note.md": "---\ntitle: Note\n---\n\n# Note\n"})
	waitForScan(t, f)

	answer, err := f.client.WriteNote(t.Context(), connect.NewRequest(&v1.WriteNoteRequest{
		Path: "Note.md",
		Body: "what the user typed\n",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if answer.Msg.GetIsIndexOutdated() {
		t.Error("a save the index was updated for is answered as behind")
	}
	if pos := findUpdateIndexTask(t, f); pos != nil {
		t.Errorf("a save that went through is in the list as %+v", pos)
	}
}

// TestASaveTheIndexWouldNotComeLevelWithStandsInTheList. The task list reports
// the behind-index state of the save, so a second save does not depend on the
// response to the first.
func TestASaveTheIndexWouldNotComeLevelWithExistsInTheList(t *testing.T) {
	t.Parallel()
	f := unwritten(t, map[string]string{"Note.md": "---\ntitle: Note\n---\n\n# Note\n"})

	save := func() {
		t.Helper()
		if _, err := f.client.WriteNote(t.Context(), connect.NewRequest(&v1.WriteNoteRequest{
			Path: "Note.md",
			Body: "what the user typed\n",
		})); err != nil {
			t.Fatal(err)
		}
	}

	save()
	pos := findUpdateIndexTask(t, f)
	if pos == nil || pos.GetFailureReason() == "" {
		t.Fatalf("what the user is shown after a save search cannot see is %+v", pos)
	}

	// The index stays behind until a later write updates it, and that write
	// reports the state.
	updated := func(context.Context, domain.Vault, []string) error { return nil }
	*f.write = noteusecase.NewWrite(vaultreader.Readers{}, newVaultWriters(), updated, testsupport.NewClock(), testsupport.NewEntropy(), nil)
	save()
	if offset := findUpdateIndexTask(t, f); offset != nil {
		t.Errorf("the index came level and the user is still shown %+v", offset)
	}
}

func findUpdateIndexTask(t *testing.T, f *going) *v1.Task {
	t.Helper()

	listening, cancel := context.WithCancel(t.Context())
	defer cancel()
	tasks, err := f.canvas.WatchTasks(listening, connect.NewRequest(&v1.WatchTasksRequest{
		WindowId: windowlifecycle.Editor,
	}))
	if err != nil {
		t.Fatal(err)
	}
	defer testsupport.Close(t, tasks)
	if !tasks.Receive() {
		t.Fatalf("the tasks stream never opened: %v", tasks.Err())
	}
	for _, item := range tasks.Msg().GetTasks() {
		if item.GetId() == "update index" {
			return item
		}
	}
	return nil
}

// TestCreateNote_IndexFailureStillSucceeds. A note is made through
// its own use case, and it reports the same thing a save does.
func TestCreateNote_IndexFailureStillSucceeds(t *testing.T) {
	t.Parallel()
	f := openWindow(t, nil, nil)
	waitForScan(t, f)
	create := noteusecase.NewCreate(newVaultWriters(), f.index.Notes().Queries(), refuseToUpdate, testsupport.NewClock(), testsupport.NewEntropy(), nil)
	mountNoteEdit(t, f.mux, f.installation, numenv1connect.NoteServiceCreateNoteProcedure, nil, &create, nil)

	answer, err := f.client.CreateNote(t.Context(), connect.NewRequest(&v1.CreateNoteRequest{
		Title: "Entropy",
	}))
	if err != nil {
		t.Fatalf("the note is on disk and the client received %v", err)
	}
	if path := answer.Msg.GetPath(); path != "Entropy.md" {
		t.Fatalf("the note is filed at %q", path)
	}
	if !answer.Msg.GetIsIndexOutdated() {
		t.Error("the note is answered as findable and search does not hold it")
	}
}

// TestRemoveFile_IndexFailureStillSucceeds. The file is in the
// trash and search still answers about it, and what its links now reach is
// reported all the same.
func TestRemoveFile_IndexFailureStillSucceeds(t *testing.T) {
	t.Parallel()
	f := openWindow(t, nil, map[string]string{
		"Ontology.md": "---\ntitle: Ontology\n---\n\n# Ontology\n",
		"Entropy.md": "---\ntitle: Entropy\nlinks:\n  - to: Ontology\n    role: parent\n---\n\n" +
			"# Entropy\n",
	})
	waitForScan(t, f)
	remove := noteusecase.NewRemove(newVaultWriters(), f.index.Notes().Queries(), f.index.Chunks().Sources(), f.index.Chunks().Sources(), refuseToUpdate, nil)
	removeFile := noteusecase.NewRemoveFile(&remove)
	mountFileEdit(t, f.mux, f.installation, numenv1connect.FileServiceRemoveFileProcedure, nil, &removeFile)

	answer, err := f.client.RemoveFile(t.Context(), connect.NewRequest(&v1.RemoveFileRequest{
		Path: "Ontology.md",
	}))
	if err != nil {
		t.Fatalf("the note is in the trash and the client received %v", err)
	}
	if answer.Msg.GetTrashPath() == "" {
		t.Error("the note went to the trash and the client received nothing of where")
	}
	if !answer.Msg.GetIsIndexOutdated() {
		t.Error("the removal is answered as followed and search still holds the note")
	}
	if len(answer.Msg.GetDanglingNotes()) != 1 {
		t.Errorf("the links now reaching nothing are %q", answer.Msg.GetDanglingNotes())
	}
}

func openInstallation(t *testing.T) (*editor.Installation, *index.DB) {
	t.Helper()

	cfg := newTestInstallation(container.Config{
		Paths: container.Paths{
			IndexPath:    indexfile.GetPath(t),
			RegistryPath: filepath.Join(t.TempDir(), "vaults.json"),
		},
	})
	root := t.TempDir()
	if _, err := vaultconfig.Initialize(root, vaultconfig.DefaultServiceDir, testsupport.GetEpoch()); err != nil {
		t.Fatal(err)
	}
	ensure, err := cfg.OpenEnsureRegistered(cfg.Resources)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ensure.Execute(root, "one", false); err != nil {
		t.Fatal(err)
	}

	index := openWindowIndex(t, cfg)
	installation, err := openRegisteredWindow(cfg, t.Context(), "one", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, installation)
	return installation, index
}

// A note saved through the window is in the index when the save is answered.
func TestANoteSavedThroughTheWindowIsFindableAtOnce(t *testing.T) {
	t.Parallel()
	installation, db := openInstallation(t)

	const body = "tetragrammaton is a word nothing else in this vault holds"
	server := httptest.NewServer(installation.NewHandler(http.NotFoundHandler(), numenv1connect.NoteServiceName))
	t.Cleanup(server.Close)
	content, err := numenv1connect.NewNoteServiceClient(server.Client(), server.URL).WriteNote(t.Context(), connect.NewRequest(&v1.WriteNoteRequest{
		Path: "Kept.md",
		Body: body,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if rejected := content.Msg.GetError(); rejected != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("the save failed: %v", rejected)
	}

	found, err := db.Chunks().Search().FindLexical(
		t.Context(), installation.GetCurrentVault().ID, source.LexicalQuery{Text: "tetragrammaton", Kinds: []domain.SourceKind{domain.KindNote}, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) == 0 {
		t.Error("the note saved through the window is not found")
	}
	for _, p := range found {
		if p.Path != "Kept.md" {
			t.Errorf("the search answered with %s, and only Kept.md holds the word", p.Path)
		}
	}
}
