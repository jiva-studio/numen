package editor_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/appstate"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	noteusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// The two vaults a swap targets, and one note in each.
const (
	entropy  = "Entropy.md"
	enthalpy = "Enthalpy.md"
)

func noteNamed(title string) string {
	return "---\ntitle: " + title + "\n---\n\n# " + title + "\n"
}

// showing is one installation holding two vaults, with a window open on the
// first and a client talking to it the way the window does.
type showing struct {
	client       questions
	canvas       numenv1connect.WindowServiceClient
	installation *editor.Installation
	cfg          testInstallation
	first        domain.Vault
	second       domain.Vault
}

func openTwoVaults(t *testing.T) *showing {
	t.Helper()
	return openTwoVaultsWith(t, container.Config.OpenWindow)
}

type openTestWindow func(
	container.Config, *container.PluginExecution, *container.PluginPreferences, *container.PluginEndpoints,
	*container.Resources, context.Context, container.WindowRequest,
) (*editor.Installation, error)

func openTwoVaultsWith(t *testing.T, open openTestWindow) *showing {
	t.Helper()

	cfg := newTestInstallation(container.Config{
		Paths: container.Paths{
			IndexPath:    filepath.Join(t.TempDir(), "index.db"),
			RegistryPath: filepath.Join(t.TempDir(), "vaults.json"),
		},
	})
	first := newListedVault(t, cfg, "one", map[string]string{entropy: noteNamed("Entropy")})
	second := newListedVault(t, cfg, "two", map[string]string{enthalpy: noteNamed("Enthalpy")})

	shown, err := getVaultToShow(cfg.Config, "one")
	if err != nil {
		t.Fatal(err)
	}
	installation, err := open(cfg.Config, cfg.Execution, cfg.Preferences, cfg.Endpoints, cfg.Resources, t.Context(), container.WindowRequest{Vault: shown, Out: os.Stderr})
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, installation)

	going, itself := numenv1connect.NewWindowServiceHandler(editor.PagesOf(installation).Window)
	mux := http.NewServeMux()
	mountQuestionsServices(mux, installation)
	mux.Handle(going, itself)
	server := httptest.NewUnstartedServer(mux)
	server.EnableHTTP2 = true
	server.StartTLS()
	t.Cleanup(server.CloseClientConnections)
	t.Cleanup(server.Close)

	f := &showing{
		client:       newQuestionsClient(server.Client(), server.URL),
		canvas:       numenv1connect.NewWindowServiceClient(server.Client(), server.URL),
		installation: installation,
		cfg:          cfg,
		first:        first,
		second:       second,
	}
	f.read(t)
	return f
}

func newListedVault(
	t *testing.T,
	cfg testInstallation,
	name string,
	notes map[string]string,
) domain.Vault {
	t.Helper()

	root := t.TempDir()
	for item, body := range notes {
		path := filepath.Join(root, filepath.FromSlash(item))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := vaultconfig.Initialize(root, vaultconfig.DefaultServiceDir, testsupport.GetEpoch()); err != nil {
		t.Fatal(err)
	}
	ensure, err := cfg.OpenEnsureRegistered(cfg.Resources)
	if err != nil {
		t.Fatal(err)
	}
	v, err := ensure.Execute(root, name, false)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func (f *showing) read(t *testing.T) {
	t.Helper()

	for range 400 {
		if state := f.state(t); state.GetScan().GetIsReady() {
			return
		} else if reason := state.GetScan().GetError(); reason != "" {
			t.Fatalf("the vault could not be read: %s", reason)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the vault in the window was never read")
}

func (f *showing) state(t *testing.T) *v1.GetVaultStateResponse {
	t.Helper()

	out, err := f.client.GetVaultState(t.Context(), connect.NewRequest(&v1.GetVaultStateRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	return out.Msg
}

func (f *showing) getFoundNames(t *testing.T, query string) []string {
	t.Helper()

	found, err := f.client.SearchNames(t.Context(), connect.NewRequest(&v1.SearchNamesRequest{Query: query}))
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(found.Msg.GetMatches()))
	for _, one := range found.Msg.GetMatches() {
		out = append(out, one.GetNote().GetPath())
	}
	return out
}

// TestTheWindowSaysWhichVaultItIsShowing. Two windows are open on one
// installation, so the vault identity is the window's answer and not the
// list's.
func TestTheWindowReturnsWhichVaultItIsShowing(t *testing.T) {
	f := openTwoVaults(t)

	if got := f.getShownVault(t, wire.Editor); got != string(f.first.ID) {
		t.Errorf("the window says it is showing %q, want %s", got, string(f.first.ID))
	}

	if err := f.installation.Show(t.Context(), f.second, nil); err != nil {
		t.Fatalf("the second vault would not open: %v", err)
	}
	f.read(t)

	if got := f.getShownVault(t, wire.Editor); got != string(f.second.ID) {
		t.Errorf("after the swap it says %q, want %s", got, string(f.second.ID))
	}

	// The query targets this window, so another window's name matches nothing here.
	_, err := f.canvas.GetCurrentVault(t.Context(),
		connect.NewRequest(&v1.GetCurrentVaultRequest{WindowId: "another"}))
	if connect.CodeOf(err) != connect.CodeNotFound {
		t.Errorf("err = %v, want the question about another window turned away", err)
	}
}

func (f *showing) getShownVault(t *testing.T, window string) string {
	t.Helper()

	out, err := f.canvas.GetCurrentVault(t.Context(),
		connect.NewRequest(&v1.GetCurrentVaultRequest{WindowId: window}))
	if err != nil {
		t.Fatal(err)
	}
	return out.Msg.GetVaultId()
}

// TestAnotherVaultOpensInTheWindowThatIsOpen. Afterwards the window reports
// the new vault only, and every page is notified that its content was read
// from another vault.
func TestAnotherVaultOpensInTheWindowThatIsOpen(t *testing.T) {
	f := openTwoVaults(t)

	changes := openChanges(t, f.client)

	signalCh := make(chan bool, 1)
	go func() {
		for changes.Receive() {
			if changes.Msg().GetIsReloadRequired() {
				signalCh <- true
				return
			}
		}
	}()

	if err := f.installation.Show(t.Context(), f.second, nil); err != nil {
		t.Fatalf("the second vault would not open: %v", err)
	}
	f.read(t)

	if name := f.state(t).GetName(); name != "two" {
		t.Errorf("the window says it is showing %q", name)
	}
	if got := f.getFoundNames(t, "Enthalpy"); len(got) == 0 {
		t.Error("the vault that arrived does not answer for the note it holds")
	}
	if got := f.getFoundNames(t, "Entropy"); len(got) != 0 {
		t.Errorf("the vault that went still answers for %v", got)
	}

	// The swap closes writes on the old vault; the new vault accepts edits.
	if _, err := f.client.WriteNote(t.Context(), connect.NewRequest(&v1.WriteNoteRequest{
		Path: enthalpy,
		Body: "what the user typed in the vault that arrived\n",
	})); err != nil {
		t.Errorf("the vault that arrived cannot be written in: %v", err)
	}

	select {
	case <-signalCh:
	case <-time.After(5 * time.Second):
		t.Error("no page received that what it holds is from another vault")
	}

	// The next window opens on it.
	switch last, found, err := appstate.OpenAt(f.cfg.RegistryPath).GetLastVault(); {
	case err != nil:
		t.Fatal(err)
	case !found || last.ID != f.second.ID:
		t.Errorf("the list says the vault opened last is %+v", last)
	}
}

// TestTheWindowOpensTheVaultItShowedLast: the vault shown last is reopened on
// the next start.
func TestTheWindowOpensTheVaultItShowedLast(t *testing.T) {
	f := openTwoVaults(t)

	if err := f.installation.Show(t.Context(), f.second, nil); err != nil {
		t.Fatalf("the second vault would not open: %v", err)
	}
	if err := f.installation.Close(); err != nil {
		t.Fatal(err)
	}

	again, err := openRegisteredWindow(f.cfg, t.Context(), "", os.Stderr)
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, again)

	if got := again.GetCurrentVault(); got.ID != f.second.ID {
		t.Errorf("the window opened on %s, want the vault it showed last", got.Name)
	}
}

// TestTheVaultThatWentIsNoLongerFollowed. The watch and the passes behind a
// vault end with it, so later changes in that vault produce no events.
func TestTheVaultThatWentIsNoLongerFollowed(t *testing.T) {
	f := openTwoVaults(t)

	if err := f.installation.Show(t.Context(), f.second, nil); err != nil {
		t.Fatalf("the second vault would not open: %v", err)
	}
	f.read(t)

	changes := openChanges(t, f.client)

	reported := make(chan []string, 8)
	go func() {
		for changes.Receive() {
			if paths := changes.Msg().GetPaths(); len(paths) > 0 {
				reported <- paths
			}
		}
	}()

	write(t, f.first, entropy, noteNamed("Entropy, written again"))
	time.Sleep(200 * time.Millisecond)
	write(t, f.second, enthalpy, noteNamed("Enthalpy, written again"))

	until := time.After(5 * time.Second)
	for {
		select {
		case paths := <-reported:
			if slices.Contains(paths, entropy) {
				t.Fatalf("the vault that went is still being followed: %v", paths)
			}
			if slices.Contains(paths, enthalpy) {
				return
			}
		case <-until:
			t.Fatal("the vault in the window is not being followed")
		}
	}
}

func write(t *testing.T, v domain.Vault, path, body string) {
	t.Helper()

	pos := filepath.Join(v.Path, filepath.FromSlash(path))
	if err := os.WriteFile(pos, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestTheVaultAlreadyShownIsNotOpenedAgain. Nothing is taken down and nothing
// is read again, and the window is where it was.
func TestTheVaultAlreadyShownIsNotOpenedAgain(t *testing.T) {
	f := openTwoVaults(t)

	if err := f.installation.Show(t.Context(), f.first, nil); err != nil {
		t.Fatalf("the vault already shown failed: %v", err)
	}
	if state := f.state(t); !state.GetScan().GetIsReady() {
		t.Error("the vault already shown is being read again")
	}
	if got := f.getFoundNames(t, "Entropy"); len(got) == 0 {
		t.Error("the window stopped answering for the vault it is showing")
	}
}

// TestAVaultThatCannotBeShownIsRefusedAndTheWindowStays. Nothing changes
// until the requested vault can be shown by the window.
func TestAVaultThatCannotBeShownIsRefusedAndTheWindowStays(t *testing.T) {
	for _, one := range []struct {
		name  string
		spoil func(t *testing.T, v domain.Vault)
	}{
		{"the folder is gone", func(t *testing.T, v domain.Vault) {
			t.Helper()
			if err := os.RemoveAll(v.Path); err != nil {
				t.Fatal(err)
			}
		}},
		{"the folder is no longer that vault", func(t *testing.T, v domain.Vault) {
			t.Helper()
			if err := os.RemoveAll(filepath.Join(v.Path, vaultconfig.DefaultServiceDir)); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(one.name, func(t *testing.T) {
			f := openTwoVaults(t)
			one.spoil(t, f.second)

			if err := f.installation.Show(t.Context(), f.second, nil); err == nil {
				t.Fatal("the window opened a vault it cannot read")
			}
			state := f.state(t)
			if state.GetName() != "one" || !state.GetScan().GetIsReady() {
				t.Errorf("the window is on %+v", state)
			}
			if got := f.getFoundNames(t, "Entropy"); len(got) == 0 {
				t.Error("the window stopped answering for the vault it had")
			}
		})
	}
}

func (f *showing) watchWindowClose(t *testing.T) (*connect.ServerStreamForClient[v1.WatchWindowCloseResponse], func()) {
	t.Helper()

	listening, hangUp := context.WithCancel(t.Context())
	stream, err := f.canvas.WatchWindowClose(listening, connect.NewRequest(&v1.WatchWindowCloseRequest{
		WindowId: wire.Editor,
	}))
	if err != nil {
		hangUp()
		t.Fatal(err)
	}
	// The token before the first request.
	if !stream.Receive() {
		hangUp()
		t.Fatalf("the stream never opened: %v", stream.Err())
	}
	return stream, func() {
		testsupport.Close(t, stream)
		hangUp()
	}
}

// TestAPageThatSaysNothingCostsTheSwapItsBound. A page whose script stopped
// responding never answers; the swap proceeds once the bound elapses.
func TestAPageThatReturnsNothingCostsTheSwapItsBound(t *testing.T) {
	f := openTwoVaults(t)

	// A page that subscribes and never answers.
	_, isDone := f.watchWindowClose(t)
	defer isDone()

	swapped := make(chan error, 1)
	go func() { swapped <- f.installation.Show(t.Context(), f.second, nil) }()

	select {
	case err := <-swapped:
		if err != nil {
			t.Fatalf("the second vault would not open: %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("a page that says nothing held the swap with nothing to wait for")
	}
	if got := f.installation.GetCurrentVault(); got.ID != f.second.ID {
		t.Errorf("the window is showing %s", got.Name)
	}
}

// TestAPageHoldingAnUnansweredQuestionCallsTheSwapOff. A pending prompt
// belongs to the user to answer, and the vault it was entered in stays
// displayed.
func TestAPageContainingAnUnansweredQuestionCallsTheSwapOff(t *testing.T) {
	f := openTwoVaults(t)

	stream, isDone := f.watchWindowClose(t)
	defer isDone()

	request := make(chan struct{})
	go func() {
		defer close(request)
		for stream.Receive() {
			if !stream.Msg().GetIsFlushRequired() {
				continue
			}
			if _, err := f.canvas.ReportPendingWork(t.Context(), connect.NewRequest(&v1.ReportPendingWorkRequest{
				WindowId: wire.Editor,
				Token:    stream.Msg().GetToken(),
				Result:   v1.FlushResult_FLUSH_RESULT_UNSAVED,
			})); err != nil {
				t.Error(err)
			}
			return
		}
	}()

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if err := f.installation.Show(ctx, f.second, nil); err == nil {
		t.Fatal("a page with unsaved changes that prompts the user did not cancel the switch")
	}

	select {
	case <-request:
	case <-time.After(5 * time.Second):
		t.Fatal("the page was never asked for what it holds")
	}
	if name := f.state(t).GetName(); name != "one" {
		t.Errorf("the window is showing %q", name)
	}
	if got := f.getFoundNames(t, "Entropy"); len(got) == 0 {
		t.Error("the window stopped answering for the vault it had")
	}
}

// TestVaultSession_ConcurrentSwapAndCloseDoNotCancel. One settling runs at a
// time. The second to arrive fails, and the first runs to its end.
func TestVaultSession_ConcurrentSwapAndCloseDoNotCancel(t *testing.T) {
	f := openTwoVaults(t)

	stream, isDone := f.watchWindowClose(t)
	defer isDone()

	signalCh := make(chan struct{})
	release := make(chan struct{})
	wrote := make(chan struct{})
	go func() {
		defer close(wrote)
		for stream.Receive() {
			if !stream.Msg().GetIsFlushRequired() {
				continue
			}
			close(signalCh)
			<-release
			if _, err := f.canvas.ReportPendingWork(t.Context(), connect.NewRequest(&v1.ReportPendingWorkRequest{
				WindowId: wire.Editor,
				Token:    stream.Msg().GetToken(),
				Result:   v1.FlushResult_FLUSH_RESULT_NOTHING,
			})); err != nil {
				t.Error(err)
			}
			return
		}
	}()

	resolved := make(chan bool, 1)
	go func() {
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		resolved <- f.installation.FlushPending(ctx)
	}()

	select {
	case <-signalCh:
	case <-time.After(5 * time.Second):
		t.Fatal("the close never asked the page for what it holds")
	}

	if err := f.installation.Show(t.Context(), f.second, nil); err == nil {
		t.Fatal("a vault was opened while the window was settling to close")
	}
	close(release)

	select {
	case ok := <-resolved:
		if !ok {
			t.Error("the close was called off by the vault asked for beside it")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the close never settled")
	}
	select {
	case <-wrote:
	case <-time.After(5 * time.Second):
		t.Fatal("the page never wrote what it holds")
	}
	if got := f.installation.GetCurrentVault(); got.ID != f.first.ID {
		t.Errorf("the window is showing %s", got.Name)
	}
}

// Two processes write the index, so a write can complete while the index is
// behind: the file is on disk and search does not yet contain its content.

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
		WindowId: wire.Editor,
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
	f := openWindow(t, nil, nil)
	waitForScan(t, f)
	create := noteusecase.NewCreate(newVaultWriters(), f.index.NoteQueries(), refuseToUpdate, testsupport.NewClock(), testsupport.NewEntropy(), nil)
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
	f := openWindow(t, nil, map[string]string{
		"Ontology.md": "---\ntitle: Ontology\n---\n\n# Ontology\n",
		"Entropy.md": "---\ntitle: Entropy\nlinks:\n  - to: Ontology\n    role: parent\n---\n\n" +
			"# Entropy\n",
	})
	waitForScan(t, f)
	remove := noteusecase.NewRemove(newVaultWriters(), f.index.NoteQueries(), f.index.Sources(), f.index.Sources(), refuseToUpdate, nil)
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
			IndexPath:    filepath.Join(t.TempDir(), "index.db"),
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

	found, err := db.ChunkSearch().FindLexical(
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

// nothing is an installation holding no vault, the window it opens, and a
// client asking about it the way the window does.
type nothing struct {
	installation *editor.Installation
	vault        questions
	canvas       numenv1connect.WindowServiceClient
	holds        numenv1connect.VaultsServiceClient
	server       *httptest.Server
	cfg          testInstallation
	elsewhere    string
}

func openEmptyWindow(t *testing.T) *nothing {
	t.Helper()

	elsewhere := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DOCUMENTS_DIR", elsewhere)

	cfg := newTestInstallation(container.Config{
		Paths: container.Paths{
			IndexPath:    filepath.Join(t.TempDir(), "index.db"),
			RegistryPath: filepath.Join(t.TempDir(), "vaults.json"),
		},
	})
	installation, err := openRegisteredWindow(cfg, t.Context(), "", os.Stderr)
	if err != nil {
		t.Fatalf("an installation holding no vault would not open: %v", err)
	}
	testsupport.CloseAfter(t, installation)

	server := httptest.NewUnstartedServer(installation.NewHandler(http.NotFoundHandler()))
	server.EnableHTTP2 = true
	server.StartTLS()
	t.Cleanup(server.CloseClientConnections)
	t.Cleanup(server.Close)

	return &nothing{
		installation: installation,
		vault:        newQuestionsClient(server.Client(), server.URL),
		canvas:       numenv1connect.NewWindowServiceClient(server.Client(), server.URL),
		holds:        numenv1connect.NewVaultsServiceClient(server.Client(), server.URL),
		server:       server,
		cfg:          cfg,
		elsewhere:    elsewhere,
	}
}

// TestAnInstallationHoldingNoVaultOpensAWindowStandingOnNothing, and creates
// no folder. A folder appearing in the user's documents is unrequested.
func TestOpenWindow_NoVaultCreatesNothing(t *testing.T) {
	f := openEmptyWindow(t)

	if got := f.installation.GetCurrentVault(); got != (domain.Vault{}) {
		t.Errorf("the window opened on %+v, want no vault", got)
	}

	target, err := os.ReadDir(f.elsewhere)
	if err != nil {
		t.Fatal(err)
	}
	if len(target) != 0 {
		t.Errorf("%d things were made where this user keeps documents: %v", len(target), target)
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("HOME"), "Documents")); err == nil {
		t.Error("a documents folder was made in this user's home")
	}

	switch last, found, err := appstate.OpenAt(f.cfg.RegistryPath).GetLastVault(); {
	case err != nil:
		t.Fatal(err)
	case found:
		t.Errorf("the list says a vault was opened: %+v", last)
	}
}

// TestTheWindowActiveOnNothingAnswersWhatItAsksAsItOpens. These run before the
// user can do anything; if one fails, the window never opens.
func TestTheWindowActiveOnNothingAnswersWhatItAsksAsItOpens(t *testing.T) {
	f := openEmptyWindow(t)

	state, err := f.vault.GetVaultState(t.Context(), connect.NewRequest(&v1.GetVaultStateRequest{}))
	if err != nil {
		t.Fatalf("the window cannot say what it is showing: %v", err)
	}
	if got := state.Msg; got.GetName() != "" || got.GetPath() != "" {
		t.Errorf("the window says it is showing %q at %q", got.GetName(), got.GetPath())
	}
	if !state.Msg.GetScan().GetIsReady() {
		t.Error("the window says it is still being read, and nothing is reading")
	}
	if reason := state.Msg.GetScan().GetError(); reason != "" {
		t.Errorf("the window says it could not be read: %s", reason)
	}

	opening, err := f.vault.GetOpeningNote(t.Context(), connect.NewRequest(&v1.GetOpeningNoteRequest{}))
	if err != nil {
		t.Fatalf("the window cannot say which note it opens on: %v", err)
	}
	if note := opening.Msg.GetNote(); note != nil {
		t.Errorf("the window opens on %q, and holds no vault to hold it", note.GetPath())
	}

	displayed, err := f.canvas.GetCurrentVault(t.Context(),
		connect.NewRequest(&v1.GetCurrentVaultRequest{WindowId: wire.Editor}))
	if err != nil {
		t.Fatalf("the window cannot say which vault it is showing: %v", err)
	}
	if got := displayed.Msg.GetVaultId(); got != "" {
		t.Errorf("the window says it is showing %q", got)
	}

	items, err := f.holds.ListVaults(t.Context(), connect.NewRequest(&v1.ListVaultsRequest{}))
	if err != nil {
		t.Fatalf("the window cannot list the vaults this installation holds: %v", err)
	}
	if got := items.Msg.GetVaults(); len(got) != 0 {
		t.Errorf("the list holds %d vaults, and none were added", len(got))
	}
}

// TestTheWindowStandingOnNothingIsFollowedTheWayAnyWindowIs. The window
// subscribes to four streams as it opens and renders nothing until each has
// delivered its first message.
func TestTheWindowActiveOnNothingIsFollowedTheWayAnyWindowIs(t *testing.T) {
	f := openEmptyWindow(t)

	listening, hangUp := context.WithCancel(t.Context())
	defer hangUp()

	changes, err := f.vault.WatchVaultChanges(listening, connect.NewRequest(&v1.WatchVaultChangesRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	defer testsupport.Close(t, changes)
	if !changes.Receive() {
		t.Fatalf("the changes stream never opened: %v", changes.Err())
	}

	editing, err := f.vault.WatchEdits(listening, connect.NewRequest(&v1.WatchEditsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	defer testsupport.Close(t, editing)
	if !editing.Receive() {
		t.Fatalf("the editing stream never opened: %v", editing.Err())
	}

	tasks, err := f.canvas.WatchTasks(listening, connect.NewRequest(&v1.WatchTasksRequest{WindowId: wire.Editor}))
	if err != nil {
		t.Fatal(err)
	}
	defer testsupport.Close(t, tasks)
	if !tasks.Receive() {
		t.Fatalf("the tasks stream never opened: %v", tasks.Err())
	}
	if executing := tasks.Msg().GetTasks(); len(executing) != 0 {
		t.Errorf("a window standing on nothing is doing %+v", executing)
	}

	// Focus opens on the first requested place, and a place arrives only at a stream
	// that is already subscribed. The place is therefore requested repeatedly
	// while the stream opens, until it arrives.
	asking, cancel := context.WithCancel(t.Context())
	defer cancel()
	view := editor.ViewOf(editor.SessionOf(t, f.installation).Notices)
	go func() {
		for {
			select {
			case <-asking.Done():
				return
			case <-time.After(20 * time.Millisecond):
				if err := view.FocusPlace(asking, domain.Place{Path: "Somewhere.md"}); err != nil && asking.Err() == nil {
					t.Error(err)
				}
			}
		}
	}()

	waiting, elapsed := context.WithTimeout(listening, 5*time.Second)
	defer elapsed()

	focus, err := f.vault.WatchFocus(waiting, connect.NewRequest(&v1.WatchFocusRequest{}))
	if err != nil {
		t.Fatalf("the focus stream never opened: %v", err)
	}
	defer testsupport.Close(t, focus)
	if !focus.Receive() {
		t.Fatalf("the focus stream said nothing: %v", focus.Err())
	}
	if pos := focus.Msg().GetPath(); pos != "Somewhere.md" {
		t.Errorf("the window was sent to %q", pos)
	}
}

// TestAWindowStandingOnNothingRefusesEveryQuestionAboutAVault.
//
// A vault with no identity is every vault at once in one database, and a vault
// with no path is whichever folder this process happens to be standing in.
func TestVaultService_RejectsCallsWithoutActiveVault(t *testing.T) {
	f := openEmptyWindow(t)

	request := map[string]func() error{
		"list a folder of the vault": func() error {
			_, err := f.vault.ListFiles(t.Context(), connect.NewRequest(&v1.ListFilesRequest{}))
			return err
		},
		"read a note": func() error {
			_, err := f.vault.ReadNote(t.Context(), connect.NewRequest(&v1.ReadNoteRequest{Path: "One.md"}))
			return err
		},
		"write a note": func() error {
			_, err := f.vault.WriteNote(t.Context(), connect.NewRequest(&v1.WriteNoteRequest{
				Path: "One.md", Body: "what nobody asked to keep\n",
			}))
			return err
		},
		"make a note": func() error {
			_, err := f.vault.CreateNote(t.Context(), connect.NewRequest(&v1.CreateNoteRequest{Title: "One"}))
			return err
		},
		"rename a note": func() error {
			_, err := f.vault.RenameNote(t.Context(), connect.NewRequest(&v1.RenameNoteRequest{
				Path: "One.md", Title: "Two",
			}))
			return err
		},
		"move a file": func() error {
			_, err := f.vault.MoveFile(t.Context(), connect.NewRequest(&v1.MoveFileRequest{
				From: "One.md", To: "Two.md",
			}))
			return err
		},
		"remove a file": func() error {
			_, err := f.vault.RemoveFile(t.Context(), connect.NewRequest(&v1.RemoveFileRequest{Path: "One.md"}))
			return err
		},
		"make a folder": func() error {
			_, err := f.vault.CreateFolder(t.Context(), connect.NewRequest(&v1.CreateFolderRequest{
				Path: "somewhere",
			}))
			return err
		},
		"show what a note is joined to": func() error {
			_, err := f.vault.ListRelatedNotes(t.Context(), connect.NewRequest(&v1.ListRelatedNotesRequest{
				Paths: []string{"One.md"},
			}))
			return err
		},
	}

	for what, ask := range request {
		t.Run(what, func(t *testing.T) {
			err := ask()
			if err == nil {
				t.Fatal("the window answered, and it has no vault to answer about")
			}
			if got := connect.CodeOf(err); got != connect.CodeFailedPrecondition {
				t.Errorf("the error is %v: %v", got, err)
			}
			if !strings.Contains(err.Error(), "no vault") {
				t.Errorf("the rejection does not say why: %v", err)
			}
		})
	}
}

// TestAWindowStandingOnNothingSearchesNothing. The palette is reachable
// without any vault added, and a query in it returns no results.
func TestAWindowActiveOnNothingSearchesNothing(t *testing.T) {
	f := openEmptyWindow(t)

	named, err := f.vault.SearchNames(t.Context(), connect.NewRequest(&v1.SearchNamesRequest{Query: "one"}))
	if err != nil {
		t.Fatalf("the palette cannot be typed in: %v", err)
	}
	if found := named.Msg.GetMatches(); len(found) != 0 {
		t.Errorf("a window standing on nothing knows the names %+v", found)
	}

	found, err := f.vault.SearchText(t.Context(), connect.NewRequest(&v1.SearchTextRequest{
		Query: "one", Mode: v1.SearchMode_SEARCH_MODE_HYBRID,
	}))
	if err != nil {
		t.Fatalf("the vault cannot be searched: %v", err)
	}
	if results := found.Msg.GetResults(); len(results) != 0 {
		t.Errorf("a window standing on nothing holds the text %+v", results)
	}
}

// TestAVaultAddedToAWindowStandingOnNothingIsShown, which is where the welcome
// screen's two ways in both end.
func TestAVaultAddedToAWindowActiveOnNothingIsShown(t *testing.T) {
	f := openEmptyWindow(t)

	root := t.TempDir()
	if err := os.WriteFile(
		filepath.Join(root, "Entropy.md"), []byte(noteNamed("Entropy")), 0o644,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := vaultconfig.Initialize(root, vaultconfig.DefaultServiceDir, testsupport.GetEpoch()); err != nil {
		t.Fatal(err)
	}

	added, err := f.holds.AddVault(t.Context(), connect.NewRequest(&v1.AddVaultRequest{
		Path: root, Name: "the first one",
	}))
	if err != nil {
		t.Fatalf("a folder could not be added: %v", err)
	}
	if rejected := added.Msg.GetError(); rejected != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("the folder failed: %v", rejected)
	}

	if _, err := f.holds.OpenVault(t.Context(), connect.NewRequest(&v1.OpenVaultRequest{
		Id: added.Msg.GetVault().GetId(),
	})); err != nil {
		t.Fatalf("the vault just added would not open: %v", err)
	}

	if got := string(f.installation.GetCurrentVault().ID); got != added.Msg.GetVault().GetId() {
		t.Fatalf("the window is showing %q, want the vault just added", got)
	}

	// The vault is read, and answers about the note it holds.
	for range 400 {
		state, err := f.vault.GetVaultState(t.Context(), connect.NewRequest(&v1.GetVaultStateRequest{}))
		if err != nil {
			t.Fatal(err)
		}
		if reason := state.Msg.GetScan().GetError(); reason != "" {
			t.Fatalf("the vault could not be read: %s", reason)
		}
		if state.Msg.GetScan().GetIsReady() {
			if got := state.Msg.GetName(); got != "the first one" {
				t.Errorf("the window says it is showing %q", got)
			}
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	named, err := f.vault.SearchNames(t.Context(), connect.NewRequest(&v1.SearchNamesRequest{Query: "Entropy"}))
	if err != nil {
		t.Fatal(err)
	}
	if len(named.Msg.GetMatches()) == 0 {
		t.Error("the vault that arrived does not answer for the note it holds")
	}

	// The next window opens on it.
	switch last, found, err := appstate.OpenAt(f.cfg.RegistryPath).GetLastVault(); {
	case err != nil:
		t.Fatal(err)
	case !found || string(last.ID) != added.Msg.GetVault().GetId():
		t.Errorf("the list says the vault opened last is %+v", last)
	}
}

func newVaultWriters() vaultwriter.VaultWriters {
	return vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}
}
