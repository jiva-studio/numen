package app

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/jiva-studio/numen/apps/desktop/internal/platform"
	"github.com/jiva-studio/numen/apps/desktop/internal/shutdown"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/machine"
	windowdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/window"
)

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("write failed")
}

func makeTestServices() platform.Installation {
	execution, preferences, endpoints := container.PreparePluginHost(nil, nil, nil, false)
	return platform.Installation{
		Execution:   execution,
		Preferences: preferences,
		Endpoints:   endpoints,
		Resources:   container.NewResources(),
	}
}

func TestNewOptions(t *testing.T) {
	opt := NewOptions()
	if opt == nil {
		t.Fatal("NewOptions() returned nil")
	}
	if opt.ShowVersion || opt.SafeMode || opt.RebuildIndex {
		t.Errorf("NewOptions() = %+v, want zero flags", opt)
	}
}

func TestRun_ShowVersion(t *testing.T) {
	origStdout := os.Stdout
	t.Cleanup(func() {
		os.Stdout = origStdout
	})

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := r.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}()

	os.Stdout = w
	opt := NewOptions()
	opt.ShowVersion = true
	if err := Run(opt); err != nil {
		t.Fatalf("Run(ShowVersion) = %v, want nil", err)
	}

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(out), "numen ") {
		t.Errorf("stdout = %q, want prefix %q", string(out), "numen ")
	}
}

func TestMakeServices_IgnoresWriteFailure(t *testing.T) {
	services := makeServices(failingWriter{})
	services.Resources.ErrorHandler(errors.New("ignored"))
}

func TestScaleSettingsValidate(t *testing.T) {
	cases := []struct {
		name    string
		scales  scaleSettings
		wantErr bool
	}{
		{name: "zero values", scales: scaleSettings{}},
		{name: "valid scales", scales: scaleSettings{interfaceScale: 1.0, textScale: 1.0}},
		{name: "invalid interface scale", scales: scaleSettings{interfaceScale: 100.0}, wantErr: true},
		{name: "invalid text scale", scales: scaleSettings{textScale: 100.0}, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.scales.validate()
			if (err != nil) != tc.wantErr {
				t.Errorf("validate() = %v, wantErr = %v", err, tc.wantErr)
			}
		})
	}
}

func TestRun_ErrorPaths(t *testing.T) {
	t.Run("invalid scale", func(t *testing.T) {
		dir := t.TempDir()
		cfg := container.Config{
			Paths: container.Paths{
				IndexPath:    filepath.Join(dir, "index.db"),
				RegistryPath: filepath.Join(dir, "vaults.json"),
				SettingsPath: filepath.Join(dir, "numen.json"),
			},
		}
		err := run(cfg, makeTestServices(), "", scaleSettings{interfaceScale: 100.0}, &DebugOptions{})
		if err == nil {
			t.Fatal("run() with invalid scale = nil, want error")
		}
	})

	t.Run("invalid settings json", func(t *testing.T) {
		dir := t.TempDir()
		badSettings := filepath.Join(dir, "numen.json")
		if err := os.WriteFile(badSettings, []byte("{bad json"), 0o600); err != nil {
			t.Fatal(err)
		}
		cfg := container.Config{
			Paths: container.Paths{
				IndexPath:    filepath.Join(dir, "index.db"),
				RegistryPath: filepath.Join(dir, "vaults.json"),
				SettingsPath: badSettings,
			},
		}
		err := run(cfg, makeTestServices(), "", scaleSettings{}, &DebugOptions{})
		if err == nil {
			t.Fatal("run() with invalid settings = nil, want error")
		}
	})

	t.Run("open installation failure", func(t *testing.T) {
		dir := t.TempDir()
		cfg := container.Config{
			Paths: container.Paths{
				IndexPath:    dir,
				RegistryPath: filepath.Join(dir, "vaults.json"),
				SettingsPath: filepath.Join(dir, "numen.json"),
			},
		}
		err := run(cfg, makeTestServices(), "", scaleSettings{}, &DebugOptions{})
		if err == nil {
			t.Fatal("run() with directory as index path = nil, want error")
		}
	})
}

func TestOpenInstallation(t *testing.T) {
	dir := t.TempDir()
	cfg := container.Config{
		Paths: container.Paths{
			IndexPath:    dir,
			RegistryPath: filepath.Join(dir, "vaults.json"),
		},
	}
	displayed, err := openInstallation(t.Context(), cfg, makeTestServices(), "", &windowFrame{})
	if err == nil {
		t.Cleanup(func() {
			if closeErr := displayed.opened.Close(); closeErr != nil {
				t.Error(closeErr)
			}
		})
		t.Fatal("openInstallation() with directory index = nil, want error")
	}
}

func TestWindowFrame_UnconnectedAndDetach(t *testing.T) {
	f := &windowFrame{}
	f.ShowOpenTabs(windowdomain.OpenTabs{})

	if _, ok, err := f.ChooseFolder(t.Context(), "Pick", ""); ok || !errors.Is(err, machine.ErrNoFolderDialog) {
		t.Errorf("ChooseFolder() = (%v, %v), want (false, ErrNoFolderDialog)", ok, err)
	}
	if _, ok, err := f.ChooseFile(t.Context(), "Pick", "", nil); ok || !errors.Is(err, machine.ErrNoFolderDialog) {
		t.Errorf("ChooseFile() = (%v, %v), want (false, ErrNoFolderDialog)", ok, err)
	}
	if _, ok, err := f.ChooseSaveFile(t.Context(), "Save", "note.md", nil); ok || !errors.Is(err, machine.ErrNoFolderDialog) {
		t.Errorf("ChooseSaveFile() = (%v, %v), want (false, ErrNoFolderDialog)", ok, err)
	}
	if err := f.DetachTab(t.Context(), windowdomain.DetachedTab{ID: "t1"}); !errors.Is(err, errNoWindow) {
		t.Errorf("DetachTab() without handler = %v, want errNoWindow", err)
	}

	var detached windowdomain.DetachedTab
	f.detach = func(tab windowdomain.DetachedTab) error {
		detached = tab
		return nil
	}
	want := windowdomain.DetachedTab{ID: "t2"}
	if err := f.DetachTab(t.Context(), want); err != nil {
		t.Errorf("DetachTab() with handler = %v, want nil", err)
	}
	if detached.ID != want.ID {
		t.Errorf("detached tab ID = %q, want %q", detached.ID, want.ID)
	}
}

func TestApplicationAndWindows(t *testing.T) {
	opened, _ := windowOn(t)
	going := &vaultFlush{flush: opened.FlushPending, flushKeepOpen: opened.FlushPendingKeepOpen}
	seq := shutdown.NewSequence()

	application := makeApplication(opened, http.NotFoundHandler(), seq, going, visibility{})
	if application == nil {
		t.Fatal("makeApplication() returned nil")
	}

	for _, goos := range []string{"darwin", "linux"} {
		if menu := makeApplicationMenu(goos); menu == nil {
			t.Fatalf("makeApplicationMenu(%q) returned nil", goos)
		}
	}

	window := makeWindow(application, opened)
	if window == nil {
		t.Fatal("makeWindow() returned nil")
	}

	tracker := newWindowTracker()
	tracker.addWindow()
	frame := &windowFrame{}
	connectWindow(t.Context(), application, window, opened, frame, windowHooks{tracker: tracker, going: going})

	frame.ShowOpenTabs(windowdomain.OpenTabs{
		ActiveID: "a",
		Tabs:     []windowdomain.Tab{{ID: "a", Kind: "note", Path: "Notes/Alpha.md"}},
	})

	if _, _, err := frame.ChooseFolder(t.Context(), "Folder", ""); err != nil && !errors.Is(err, machine.ErrNoFolderDialog) {
		t.Errorf("ChooseFolder() = %v", err)
	}
	if _, _, err := frame.ChooseFile(t.Context(), "File", "", []string{".md"}); err != nil && !errors.Is(err, machine.ErrNoFolderDialog) {
		t.Errorf("ChooseFile() = %v", err)
	}
	if _, _, err := frame.ChooseSaveFile(t.Context(), "Save", "note.md", []string{".md"}); err != nil && !errors.Is(err, machine.ErrNoFolderDialog) {
		t.Errorf("ChooseSaveFile() = %v", err)
	}

	if err := frame.DetachTab(t.Context(), windowdomain.DetachedTab{ID: "a", Width: 800, Height: 600}); err != nil {
		t.Fatalf("DetachTab() = %v, want nil", err)
	}
	for _, w := range application.Window.GetAll() {
		if w != window {
			w.HandleWindowEvent(uint(events.Common.WindowClosing))
		}
	}
	if tracker.closeSecondaryWindow() {
		t.Error("expected secondary window closing event to decrement tracker")
	}
}

// A torn-off window outlives the main window, and the titles and file dialogs
// requested after the main window closed belong to the window still open.
func TestTheWindowFrameMovesToAnOpenWindowWhenTheMainWindowCloses(t *testing.T) {
	opened, _ := windowOn(t)
	going := &vaultFlush{flush: opened.FlushPending, flushKeepOpen: opened.FlushPendingKeepOpen}
	application := makeApplication(opened, http.NotFoundHandler(), shutdown.NewSequence(), going, visibility{})
	window := makeWindow(application, opened)
	tracker := newWindowTracker()
	tracker.addWindow()
	frame := &windowFrame{}
	connectWindow(t.Context(), application, window, opened, frame, windowHooks{tracker: tracker, going: going})
	mainDialog := frame.dialog
	before := map[any]bool{}
	for _, w := range application.Window.GetAll() {
		before[w] = true
	}

	if err := frame.DetachTab(t.Context(), windowdomain.DetachedTab{ID: "a", Width: 800, Height: 600}); err != nil {
		t.Fatalf("DetachTab() = %v, want nil", err)
	}
	var torn []any
	for _, w := range application.Window.GetAll() {
		if !before[w] {
			torn = append(torn, w)
		}
	}
	if len(torn) != 1 {
		t.Fatalf("the torn-off tab opened %d windows, want 1", len(torn))
	}

	window.HandleWindowEvent(uint(events.Common.WindowClosing))

	if frame.window == window {
		t.Fatal("the window frame still points at the main window after it closed")
	}
	if torn[0] != any(frame.window) {
		t.Errorf("the window frame points at %v, want the torn-off window", frame.window)
	}
	if frame.dialog == mainDialog {
		t.Error("the file dialogs still open over the main window after it closed")
	}
}
