package editor_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/appstate"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/windowlifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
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
			IndexPath:    indexfile.GetPath(t),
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

	testsupport.WaitFor(t, func() bool {
		if state := f.state(t); state.GetScan().GetIsReady() {
			return true
		} else if reason := state.GetScan().GetError(); reason != "" {
			t.Fatalf("the vault could not be read: %s", reason)
		}
		return false
	})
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
	t.Parallel()
	f := openTwoVaults(t)

	if got := f.getShownVault(t, windowlifecycle.Editor); got != string(f.first.ID) {
		t.Errorf("the window says it is showing %q, want %s", got, string(f.first.ID))
	}

	if err := f.installation.Show(t.Context(), f.second, nil); err != nil {
		t.Fatalf("the second vault would not open: %v", err)
	}
	f.read(t)

	if got := f.getShownVault(t, windowlifecycle.Editor); got != string(f.second.ID) {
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
		WindowId: windowlifecycle.Editor,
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
	t.Parallel()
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
	t.Parallel()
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
				WindowId: windowlifecycle.Editor,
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
	t.Parallel()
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
				WindowId: windowlifecycle.Editor,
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
