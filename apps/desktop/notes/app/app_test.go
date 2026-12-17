package app

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/jiva-studio/numen/apps/desktop/shell/desktophost"
	"github.com/jiva-studio/numen/apps/desktop/shell/shutdown"
	"github.com/jiva-studio/numen/apps/desktop/shell/windowframe"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/machine"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	windowdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/core/platform"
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
	if !strings.HasPrefix(string(out), "numen-notes ") {
		t.Errorf("stdout = %q, want prefix %q", string(out), "numen-notes ")
	}
}

func TestMakeServices_IgnoresWriteFailure(t *testing.T) {
	services := makeServices("", failingWriter{})
	services.Resources.ErrorHandler(errors.New("ignored"))
}

func TestMakeServicesWritesPluginHostLogNextToIndexPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("AppData", filepath.Join(home, "appdata"))
	t.Setenv("LocalAppData", filepath.Join(home, "localappdata"))
	t.Setenv("NUMEN_DEV", "")

	pluginsDir := t.TempDir()
	brokenPlugin := filepath.Join(pluginsDir, "broken")
	if err := os.MkdirAll(brokenPlugin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(brokenPlugin, "manifest.json"), []byte("{invalid"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NUMEN_PLUGINS_PATH", pluginsDir)

	customDir := t.TempDir()
	_ = makeServices(filepath.Join(customDir, "index.db"), io.Discard)

	records := readLogRecords(t, filepath.Join(customDir, "logs"))
	if len(records) == 0 {
		t.Fatal("expected plugin host failure record beside custom index")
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
	displayed, err := openInstallation(t.Context(), cfg, makeTestServices(), "", &windowframe.Frame{})
	if err == nil {
		t.Cleanup(func() {
			if closeErr := displayed.opened.Close(); closeErr != nil {
				t.Error(closeErr)
			}
		})
		t.Fatal("openInstallation() with directory index = nil, want error")
	}
}

func TestApplicationAndWindows(t *testing.T) {
	opened, _ := windowOn(t)
	seq := shutdown.NewSequence()

	application := makeApplication(opened, http.NotFoundHandler(), seq, visibility{})
	if application == nil {
		t.Fatal("makeApplication() returned nil")
	}

	for _, goos := range []string{"darwin", "linux"} {
		if menu := desktophost.NewApplicationMenu(appName, goos); menu == nil {
			t.Fatalf("NewApplicationMenu(%q, %q) returned nil", appName, goos)
		}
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

// A version line that cannot be written is an error, so the command does not report success it did not have.
func TestRun_ShowVersionFailsWhenTheOutputRefusesWrites(t *testing.T) {
	origStdout := os.Stdout
	t.Cleanup(func() {
		os.Stdout = origStdout
	})
	readOnly, err := openReadOnly(t)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := readOnly.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})

	os.Stdout = readOnly
	opt := NewOptions()
	opt.ShowVersion = true
	if err := Run(opt); err == nil {
		t.Fatal("Run(ShowVersion) with an output that takes no writes = nil, want the write error")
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

func openReadOnly(t *testing.T) (*os.File, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "out")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return os.Open(path)
}
