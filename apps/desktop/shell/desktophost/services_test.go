package desktophost

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/platform"
)

func TestNewServices_WritesAnErrorOfTheCoreUnderTheAppName(t *testing.T) {
	for target, appName := range map[string]string{platform.TargetNotes: "numen-notes", platform.TargetCards: "numen-cards"} {
		var out strings.Builder
		services := NewServices(target, appName, "", &out)
		if services.Resources.ErrorHandler == nil {
			t.Fatalf("%s: the core has no error handler", target)
		}

		services.Resources.ErrorHandler(errors.New("the schedules are worked out at every launch"))

		if got, want := out.String(), appName+": the schedules are worked out at every launch\n"; got != want {
			t.Errorf("%s: output = %q, want %q", target, got, want)
		}
	}
}

func TestNewServices_IgnoresWriteFailure(t *testing.T) {
	services := NewServices(platform.TargetNotes, "numen-notes", "", failingWriter{})
	services.Resources.ErrorHandler(errors.New("ignored"))
}

func TestNewServices_WritesPluginHostLogNextToIndexPath(t *testing.T) {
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
	_ = NewServices(platform.TargetNotes, "numen-notes", filepath.Join(customDir, "index.db"), io.Discard)

	logs, err := filepath.Glob(filepath.Join(customDir, "logs", "numen-*.jsonl"))
	if err != nil || len(logs) != 1 {
		t.Fatalf("log files = %v, %v; want one in %s", logs, err, filepath.Join(customDir, "logs"))
	}
	written, err := os.ReadFile(logs[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(written) == 0 {
		t.Errorf("%s is empty, want the failure of the plugin host", logs[0])
	}
}
