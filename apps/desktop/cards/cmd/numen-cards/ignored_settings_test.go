package main

import (
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/apps/desktop/shell/desktophost"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/platform"
)

// The notes window and the cards window read one settings file, so the file holds settings of plugins that run only in
// the notes window.
func TestTheCardsWindowReportsASettingItIgnores(t *testing.T) {
	limit := debug.SetMemoryLimit(math.MaxInt64)
	t.Cleanup(func() { debug.SetMemoryLimit(limit) })
	t.Setenv("NUMEN_DEV", "")
	pluginsDir, dir := t.TempDir(), t.TempDir()
	t.Setenv("NUMEN_PLUGINS_PATH", pluginsDir)
	cfg := container.Config{
		Paths: container.Paths{
			IndexPath:    filepath.Join(dir, "index.db"),
			RegistryPath: filepath.Join(dir, "vaults.json"),
			SettingsPath: filepath.Join(dir, "numen.json"),
		},
	}
	for path, content := range map[string]string{
		filepath.Join(pluginsDir, "list", "manifest.json"): `{"id":"org.example.list","name":"Shopping list","version":"1.0.0","targets":["desktop.notes"]}`,
		cfg.SettingsPath: `{"v":1,"app":{"appearance":{"textScale":9}},"org.example.list":{"enabled":true}}`,
		// The index path is a folder, so the start stops before a window opens.
		filepath.Join(cfg.IndexPath, "milk.txt"): "",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	stderr, err := os.Create(filepath.Join(dir, "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	services := desktophost.NewServices(platform.TargetCards, appName, cfg.IndexPath, io.Discard)
	origStderr := os.Stderr
	os.Stderr = stderr
	t.Cleanup(func() { os.Stderr = origStderr })

	if err := run(cfg, services, debugOptions{}); err == nil {
		t.Error("the window opened over an index path that is a folder")
	}

	if err := stderr.Close(); err != nil {
		t.Fatal(err)
	}
	reported, err := os.ReadFile(stderr.Name())
	if err != nil {
		t.Fatal(err)
	}
	want := `numen-cards: numen.json: "app.appearance.textScale": 9 is out of range 0.8..1.75; the value is ignored` + "\n"
	if got := string(reported); got != want {
		t.Errorf("stderr = %q, want %q", got, want)
	}
	if logged := readLoggedMessages(t, cfg.IndexPath, "core"); !slices.Contains(logged, "Read settings") {
		t.Errorf("the log holds %q, want the ignored setting under %q", logged, "Read settings")
	}
}
