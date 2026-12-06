package main

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/apps/desktop/internal/platform"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/cli"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
)

func isolateConfigEnv(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv("AppData", filepath.Join(home, "appdata"))
	t.Setenv("LocalAppData", filepath.Join(home, "localappdata"))
}

func TestConfigureLocations(t *testing.T) {
	isolateConfigEnv(t)

	dir := t.TempDir()
	services := platform.NewPluginServices(platform.TargetEditor)
	base := container.Config{
		Paths: container.Paths{
			IndexPath:    filepath.Join(dir, "default.db"),
			SettingsPath: filepath.Join(dir, "numen.json"),
		},
	}

	where := cli.Locations{
		Index:      filepath.Join(dir, "override.db"),
		Registry:   filepath.Join(dir, "vaults.json"),
		ServiceDir: filepath.Join(dir, "service"),
		SafeMode:   true,
	}

	got := configureLocations(t.Context(), base, services.Execution, services.Preferences, services.Resources, where)
	if got.IndexPath != where.Index {
		t.Errorf("IndexPath = %q, want %q", got.IndexPath, where.Index)
	}
	if got.RegistryPath != where.Registry {
		t.Errorf("RegistryPath = %q, want %q", got.RegistryPath, where.Registry)
	}
	if got.ServiceDir != where.ServiceDir {
		t.Errorf("ServiceDir = %q, want %q", got.ServiceDir, where.ServiceDir)
	}
	if !got.SafeMode {
		t.Error("SafeMode = false, want true")
	}
}

func TestMakeDeps(t *testing.T) {
	isolateConfigEnv(t)

	dir := t.TempDir()
	services := platform.NewPluginServices(platform.TargetEditor)
	cfg := container.Config{
		Paths: container.Paths{
			IndexPath:    filepath.Join(dir, "index.db"),
			RegistryPath: filepath.Join(dir, "vaults.json"),
			SettingsPath: filepath.Join(dir, "numen.json"),
		},
	}

	open := makeDeps(t.Context(), cfg, services)
	session := open(cli.Locations{
		Index:    filepath.Join(dir, "cli.db"),
		Registry: filepath.Join(dir, "vaults.json"),
	})
	if _, err := session.Close(); err != nil {
		t.Errorf("session.Close() = %v", err)
	}
}

func TestRunHelp(t *testing.T) {
	isolateConfigEnv(t)

	origArgs := os.Args
	origStdout := os.Stdout
	origStderr := os.Stderr
	t.Cleanup(func() {
		os.Args = origArgs
		os.Stdout = origStdout
		os.Stderr = origStderr
	})

	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		if closeErr := outR.Close(); closeErr != nil {
			t.Error(closeErr)
		}
		if closeErr := outW.Close(); closeErr != nil {
			t.Error(closeErr)
		}
		t.Fatal(err)
	}
	defer func() {
		if closeErr := outR.Close(); closeErr != nil {
			t.Error(closeErr)
		}
		if closeErr := errR.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}()

	os.Stdout = outW
	os.Stderr = errW
	os.Args = []string{"numen-cli", "--help"}

	code := run()

	if err := outW.Close(); err != nil {
		t.Fatal(err)
	}
	if err := errW.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(outR); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(errR); err != nil {
		t.Fatal(err)
	}

	if code != 1 {
		t.Errorf("run(--help) = %d, want 1", code)
	}
}

func TestRunInvalidSettings(t *testing.T) {
	isolateConfigEnv(t)

	settingsPath, err := settings.GetPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settingsPath, []byte("{invalid json"), 0o600); err != nil {
		t.Fatal(err)
	}

	origArgs := os.Args
	origStderr := os.Stderr
	t.Cleanup(func() {
		os.Args = origArgs
		os.Stderr = origStderr
	})

	errR, errW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := errR.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}()

	os.Stderr = errW
	os.Args = []string{"numen-cli", "--help"}

	code := run()

	if err := errW.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(errR); err != nil {
		t.Fatal(err)
	}

	if code != 1 {
		t.Errorf("run() with invalid settings = %d, want 1", code)
	}
}
