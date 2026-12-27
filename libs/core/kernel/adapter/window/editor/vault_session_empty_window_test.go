package editor_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/appstate"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/windowlifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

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
			IndexPath:    indexfile.GetPath(t),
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
		connect.NewRequest(&v1.GetCurrentVaultRequest{WindowId: windowlifecycle.Editor}))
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

	tasks, err := f.canvas.WatchTasks(listening, connect.NewRequest(&v1.WatchTasksRequest{WindowId: windowlifecycle.Editor}))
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
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.After(4 * time.Second)
	for {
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
		select {
		case <-ticker.C:
		case <-deadline:
			t.Fatal("the vault was not read in time")
		}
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
