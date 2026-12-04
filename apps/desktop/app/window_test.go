package app

import (
	"io"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	windowdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/window"
)

func windowOn(t *testing.T) (*editor.Installation, container.Config) {
	t.Helper()
	cfg := newWindowConfig(t)
	return openWindowAt(t, cfg, t.TempDir()), cfg
}

func newWindowConfig(t *testing.T) container.Config {
	t.Helper()
	return container.Config{
		Paths: container.Paths{IndexPath: filepath.Join(t.TempDir(), "index.db"), RegistryPath: filepath.Join(t.TempDir(), "vaults.json")},
	}
}

func openWindowAt(t *testing.T, cfg container.Config, root string) *editor.Installation {
	t.Helper()
	res := container.NewResources()
	execution, preferences, endpoints := container.PreparePluginHost(nil, nil, nil, false)
	ensure, err := cfg.OpenEnsureRegistered(res)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ensure.Execute(root, "one", false); err != nil {
		t.Fatal(err)
	}
	toShow, err := cfg.OpenVaultToShow()
	if err != nil {
		t.Fatal(err)
	}
	shown, err := toShow.Execute("one")
	if err != nil {
		t.Fatal(err)
	}
	opened, err := cfg.OpenWindow(execution, preferences, endpoints, res, t.Context(), container.WindowRequest{Vault: shown, Out: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := opened.Close(); err != nil {
			t.Error(err)
		}
	})
	return opened
}

func TestGetSecondaryWindowURL(t *testing.T) {
	cases := []struct {
		tab  windowdomain.DetachedTab
		want string
	}{
		{windowdomain.DetachedTab{ID: "plex:4f1c", X: 40}, "/?id=plex%3A4f1c&window=secondary"},
		{windowdomain.DetachedTab{}, "/?window=secondary"},
	}
	for _, c := range cases {
		if got := getSecondaryWindowURL(c.tab); got != c.want {
			t.Errorf("getSecondaryWindowURL(%+v) = %q, want %q", c.tab, got, c.want)
		}
	}
}
