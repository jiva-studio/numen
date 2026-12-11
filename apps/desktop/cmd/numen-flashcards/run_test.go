package main

import (
	"errors"
	"flag"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/jiva-studio/numen/apps/desktop/internal/platform"
	"github.com/jiva-studio/numen/apps/desktop/internal/shutdown"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
)

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("write failed")
}

func TestMainVersion(t *testing.T) {
	origArgs := os.Args
	origFlags := flag.CommandLine
	origStdout := os.Stdout
	t.Cleanup(func() {
		os.Args = origArgs
		flag.CommandLine = origFlags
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
	os.Args = []string{"numen-flashcards", "-version"}
	flag.CommandLine = flag.NewFlagSet("numen-flashcards", flag.ContinueOnError)

	main()

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(out), "numen-flashcards ") {
		t.Errorf("stdout = %q, want prefix %q", string(out), "numen-flashcards ")
	}
}

func TestMakeServices_IgnoresWriteFailure(t *testing.T) {
	services := makeServices("", failingWriter{})
	services.Resources.ErrorHandler(errors.New("ignored"))
}

func TestMakeServicesWritesPluginHostLogBesideIndexPath(t *testing.T) {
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

	customLogs, err := filepath.Glob(filepath.Join(customDir, "logs", "numen-*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(customLogs) != 1 {
		t.Fatalf("custom log files = %v, want 1 in %s", customLogs, filepath.Join(customDir, "logs"))
	}
}

func TestNotifyUser(t *testing.T) {
	origStderr := os.Stderr
	t.Cleanup(func() {
		os.Stderr = origStderr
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

	os.Stderr = w
	notifyUser("plugin ready")

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(out), "plugin ready\n"; got != want {
		t.Errorf("stderr = %q, want %q", got, want)
	}
}

func TestRun_InvalidSettings(t *testing.T) {
	dir := t.TempDir()
	badSettings := filepath.Join(dir, "numen.json")
	if err := os.WriteFile(badSettings, []byte("{bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := container.Config{
		Paths: container.Paths{
			IndexPath:    filepath.Join(dir, "index.db"),
			RegistryPath: filepath.Join(dir, "vaults.json"),
			SettingsPath: badSettings,
		},
	}
	services := makeServices(cfg.IndexPath, io.Discard)
	if err := run(cfg, services, debugOptions{}); err == nil {
		t.Fatal("run() with invalid settings = nil, want error")
	}
}

func TestRun_OpenShellFailure(t *testing.T) {
	dir := t.TempDir()
	cfg := container.Config{
		Paths: container.Paths{
			IndexPath:    dir,
			RegistryPath: filepath.Join(dir, "vaults.json"),
			SettingsPath: filepath.Join(dir, "numen.json"),
		},
	}
	execution, preferences, endpoints := container.PreparePluginHost(nil, nil, nil, false)
	services := platform.Installation{
		Execution:   execution,
		Preferences: preferences,
		Endpoints:   endpoints,
		Resources:   container.NewResources(),
	}
	if err := run(cfg, services, debugOptions{}); err == nil {
		t.Fatal("run() with directory as index path = nil, want error")
	}
}

func TestMakeApplication(t *testing.T) {
	shown := makeApplication(http.NotFoundHandler(), shutdown.NewSequence())
	if shown == nil {
		t.Fatal("makeApplication() returned nil")
	}
	menu := shown.Menu.GetApplicationMenu()
	if menu == nil {
		t.Fatal("application menu was not installed")
	}
	if runtime.GOOS == "darwin" {
		if menu.FindByRole(application.Quit) == nil || menu.FindByRole(application.Copy) == nil {
			t.Error("macOS application menu lacks Quit or Copy")
		}
	}
}
