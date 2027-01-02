package app

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/jiva-studio/numen/apps/desktop/shell/shutdown"
	"github.com/jiva-studio/numen/apps/desktop/shell/windowframe"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/machine"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	windowdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/core/platform"
)

func TestEditorDropAcceptsOnlyDeclaredExtensions(t *testing.T) {
	files := []string{"/tmp/photo.PNG", "/tmp/note.md", "/tmp/other.jpg", "/tmp/dir"}
	want := []string{"/tmp/photo.PNG", "/tmp/other.jpg"}
	if got := selectDroppedFiles(files, "png,jpg"); !slices.Equal(got, want) {
		t.Errorf("the editor drop accepted %v, want %v", got, want)
	}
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
		{name: "interface scale below the smallest", scales: scaleSettings{interfaceScale: 0.5}, wantErr: true},
		{name: "text scale below the smallest", scales: scaleSettings{textScale: 0.5}, wantErr: true},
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
		if outside, ok := errors.AsType[*settingsdomain.OutsideBoundsError](err); !ok || outside.At != "-interface-scale" {
			t.Fatalf("run() with invalid scale = %v, want the scale refused", err)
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
		if _, ok := errors.AsType[*json.SyntaxError](err); !ok {
			t.Fatalf("run() with invalid settings = %v, want the settings file refused", err)
		}
	})
}

func TestApplicationAndWindows(t *testing.T) {
	opened, _ := windowOn(t)
	seq := shutdown.NewSequence()

	application := makeApplication(opened, http.NotFoundHandler(), seq, visibility{})
	if application == nil {
		t.Fatal("makeApplication() returned nil")
	}

	window := makeWindow(application, opened)
	if window == nil {
		t.Fatal("makeWindow() returned nil")
	}

	tracker := newWindowTracker()
	tracker.addWindow()
	frame := &windowframe.Frame{}
	connectWindow(t.Context(), application, window, opened, frame, windowHooks{tracker: tracker})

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
	if tracker.getCount() != 1 {
		t.Errorf("got %d open windows after secondary close, want 1", tracker.getCount())
	}
}

// A torn-off window outlives the main window, and the titles and file dialogs
// requested after the main window closed belong to the window still open.
func TestTheWindowFrameMovesToAnOpenWindowWhenTheMainWindowCloses(t *testing.T) {
	opened, _ := windowOn(t)
	application := makeApplication(opened, http.NotFoundHandler(), shutdown.NewSequence(), visibility{})
	window := makeWindow(application, opened)
	tracker := newWindowTracker()
	tracker.addWindow()
	frame := &windowframe.Frame{}
	connectWindow(t.Context(), application, window, opened, frame, windowHooks{tracker: tracker})
	_, mainDialog := frame.GetWindow()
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

	now, dialog := frame.GetWindow()
	if now == window {
		t.Fatal("the window frame still points at the main window after it closed")
	}
	if torn[0] != any(now) {
		t.Errorf("the window frame points at %v, want the torn-off window", now)
	}
	if dialog == mainDialog {
		t.Error("the file dialogs still open over the main window after it closed")
	}
}

// A start that stops before its window opens, here for a vault the registry does not hold, has already recorded the
// start beside the index and bounded its memory by the compute settings.
func TestRun_AStartThatStopsBeforeTheWindowHasRecordedItself(t *testing.T) {
	limit := debug.SetMemoryLimit(math.MaxInt64)
	t.Cleanup(func() { debug.SetMemoryLimit(limit) })
	t.Setenv("GOMEMLIMIT", "")
	dir := t.TempDir()
	cfg := container.Config{
		Paths: container.Paths{
			IndexPath:    filepath.Join(dir, "index.db"),
			RegistryPath: filepath.Join(dir, "vaults.json"),
			SettingsPath: filepath.Join(dir, "numen.json"),
		},
	}

	err := run(cfg, makeTestServices(), "Garden", scaleSettings{}, &DebugOptions{})

	if err == nil {
		t.Fatal("run() for a vault the registry does not hold = nil, want error")
	}
	if got := debug.SetMemoryLimit(-1); got == math.MaxInt64 {
		t.Error("the start set no memory limit")
	}
	if lines := readLogLines(t, filepath.Join(dir, "logs")); findLogLine(lines, `"Numen started"`) < 0 {
		t.Errorf("the start is not in the log: %q", lines)
	}
}

// A registry that cannot be read stops the start before any vault is chosen.
func TestOpenEditor_ARegistryThatCannotBeReadStopsTheStart(t *testing.T) {
	dir := t.TempDir()
	registry := filepath.Join(dir, "vaults.json")
	if err := os.WriteFile(registry, []byte("{ not a registry"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := container.Config{Paths: container.Paths{IndexPath: filepath.Join(dir, "index.db"), RegistryPath: registry}}

	installation, err := openEditor(t.Context(), cfg, makeTestServices(), "", &windowframe.Frame{})
	if err == nil {
		if closeErr := installation.Close(); closeErr != nil {
			t.Error(closeErr)
		}
		t.Fatal("openEditor() with a registry that cannot be read = nil, want error")
	}
}

func TestOpenEditor_AnIndexPathThatIsAFolderStopsTheStart(t *testing.T) {
	cfg := newWindowConfig(t)
	services := makeTestServices()
	ensure, err := cfg.OpenEnsureRegistered(services.Resources)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ensure.Execute(t.TempDir(), "one", false); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cfg.IndexPath, 0o700); err != nil {
		t.Fatal(err)
	}

	installation, err := openEditor(t.Context(), cfg, services, "one", &windowframe.Frame{})
	if err == nil {
		if closeErr := installation.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}
	if failure, ok := index.GetOpenFailure(cfg.IndexPath, err); !ok || failure != index.PathIsFolder {
		t.Fatalf("openEditor() with a folder as index path = %v, want the index refused as a folder", err)
	}
}

// A crash report that cannot be read is logged, and the vault opens all the same.
func TestOpenEditor_ACrashReportThatCannotBeReadIsLogged(t *testing.T) {
	cfg := newWindowConfig(t)
	services := makeTestServices()
	ensure, err := cfg.OpenEnsureRegistered(services.Resources)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ensure.Execute(t.TempDir(), "one", false); err != nil {
		t.Fatal(err)
	}
	logs := filepath.Join(filepath.Dir(cfg.IndexPath), "logs")
	if err := os.MkdirAll(filepath.Join(logs, "crash.txt"), 0o700); err != nil {
		t.Fatal(err)
	}

	installation, err := openEditor(t.Context(), cfg, services, "one", &windowframe.Frame{})
	if err != nil {
		t.Fatal(err)
	}
	if err := installation.Close(); err != nil {
		t.Fatal(err)
	}

	if lines := readLogLines(t, logs); findLogLine(lines, "report crash") < 0 {
		t.Errorf("the crash report that could not be read is not in the log: %q", lines)
	}
}

// A torn-off window whose vault is written closes: the close is not canceled, so the hooks after the window's own
// run.
func TestATornOffWindowWithASavedVaultCloses(t *testing.T) {
	opened, _ := windowOn(t)
	shown := makeApplication(opened, http.NotFoundHandler(), shutdown.NewSequence(), visibility{})
	window := makeWindow(shown, opened)
	tracker := newWindowTracker()
	tracker.addWindow()
	frame := &windowframe.Frame{}
	connectWindow(t.Context(), shown, window, opened, frame, windowHooks{tracker: tracker})
	before := map[application.Window]bool{}
	for _, w := range shown.Window.GetAll() {
		before[w] = true
	}
	if err := frame.DetachTab(t.Context(), windowdomain.DetachedTab{ID: "a", Width: 800, Height: 600}); err != nil {
		t.Fatalf("DetachTab() = %v, want nil", err)
	}
	var torn *application.WebviewWindow
	for _, w := range shown.Window.GetAll() {
		if one, ok := w.(*application.WebviewWindow); ok && !before[w] {
			torn = one
		}
	}
	if torn == nil {
		t.Fatal("the torn-off tab opened no window")
	}
	isClosing := false
	torn.RegisterHook(events.Common.WindowClosing, func(*application.WindowEvent) { isClosing = true })

	torn.HandleWindowEvent(uint(events.Common.WindowClosing))

	if !isClosing {
		t.Error("the close of a torn-off window whose vault is written was canceled")
	}
	if tracker.getCount() != 1 {
		t.Errorf("got %d open windows after the torn-off window closed, want 1", tracker.getCount())
	}
}
