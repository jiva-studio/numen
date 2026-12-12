package container

import (
	"context"
	"io"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/windowwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
)

func TestAnEditorWhosePluginVaultFailsToOpenIsClosed(t *testing.T) {
	cfg := NewTestInstallation(Config{Paths: Paths{
		IndexPath:    indexfile.GetPath(t),
		RegistryPath: filepath.Join(t.TempDir(), "vaults.json"),
		SettingsPath: filepath.Join(t.TempDir(), "numen.json"),
		ThemesPath:   t.TempDir(),
	}}, nil)
	ports, db, err := cfg.Config.openRegistryIndex(cfg.Resources, t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var closed atomic.Bool
	startup := newWindowStartup(WindowRequest{Out: io.Discard}, ports, db, windowwiring.GetEditorProfile())
	startup.Closers = append(startup.Closers, func(context.Context) error {
		closed.Store(true)
		return nil
	})
	isolateWithNoHome(t)

	installation, err := cfg.Config.openWindow(cfg.Execution, cfg.Preferences, cfg.Endpoints, cfg.Resources, t.Context(), startup)
	if err == nil {
		t.Cleanup(func() {
			if err := installation.Close(); err != nil {
				t.Error(err)
			}
		})
		t.Fatal("the editor opened with no folder for the plugin caches")
	}
	if !closed.Load() {
		t.Error("the editor that failed to open was left open")
	}
}
