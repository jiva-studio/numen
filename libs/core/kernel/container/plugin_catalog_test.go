package container

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/catalog/localsource"

	"github.com/jiva-studio/numen/libs/plugin/catalog/catalog"
	"github.com/jiva-studio/numen/libs/plugin/catalog/indexsource"
)

func writeCatalogPlugin(t *testing.T, dir, id, targets string) {
	t.Helper()
	folder := filepath.Join(dir, id)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	text := `{"id":"` + id + `","name":"` + id + `","version":"1.0.0","targets":[` + targets + `],
		"frontend":{},
		"contributes":{"tabKinds":[{"kind":"` + strings.ReplaceAll(id, ".", "-") + `","title":"Tab"}],"feature":"a feature","category":"views"}}`
	if err := os.WriteFile(filepath.Join(folder, "manifest.json"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTheCatalogListsThePluginsOnDiskWithTheirEnabledFlagAndTheAvailableOnes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeCatalogPlugin(t, dir, "org.example.on", `"desktop.notes"`)
	writeCatalogPlugin(t, dir, "org.example.off", `"desktop.notes"`)
	writeCatalogPlugin(t, dir, "org.example.cards", `"desktop.cards"`)
	availableDir := t.TempDir()
	writeCatalogPlugin(t, availableDir, "org.example.offered", `"desktop.notes"`)
	host := newPluginHost(t, "desktop.notes", dir)
	host.Preferences.configuration.SetSettings(map[string]map[string]any{"org.example.off": {"enabled": false}})
	cfg := NewTestInstallation(Config{}, host)
	cfg.Resources.PluginCatalog = catalog.Config{
		Target: "desktop.notes", InstallDir: "", CacheDir: "",
		Sources: []catalog.Source{
			localsource.New([]string{dir}, localsource.SettingsFunc(host.Execution.Runtime.Listing.IsPluginEnabled)),
			indexsource.New(nil, []string{availableDir}),
		},
	}

	service := getPluginCatalog(cfg.Resources.PluginCatalog, getErrorHandler(cfg.IndexPath, cfg.Resources))
	if service == nil {
		t.Fatal("no catalog")
	}
	listing, err := service.List(t.Context())

	if err != nil {
		t.Fatalf("List: %v", err)
	}
	states := map[string]catalog.State{}
	for _, one := range listing.Entries {
		states[one.ID] = one.State
	}
	if states["org.example.on"] != catalog.StateInstalled || states["org.example.off"] != catalog.StateDisabled {
		t.Errorf("states = %v, want the enabled plugin installed and the other disabled", states)
	}
	if states["org.example.offered"] != catalog.StateAvailable {
		t.Errorf("a plugin of a source that is not on disk is %q, want available", states["org.example.offered"])
	}
	cards, ok := findEntry(listing, "org.example.cards")
	if !ok || cards.Incompatibility == nil {
		t.Errorf("a plugin of another window is %+v, want it listed with the reason it cannot run here", cards)
	}
	found, findErr := service.FindByTabKind(t.Context(), "org-example-off")
	if findErr != nil || found.ID != "org.example.off" {
		t.Errorf("FindByTabKind = %+v, %v; want the disabled plugin", found, findErr)
	}
}

func findEntry(listing catalog.EntryList, id string) (catalog.Entry, bool) {
	for _, one := range listing.Entries {
		if one.ID == id {
			return one, true
		}
	}
	return catalog.Entry{}, false
}

func TestAnInstallationThatNamesNoTargetHasNoCatalog(t *testing.T) {
	t.Parallel()
	cfg := NewTestInstallation(Config{}, newPluginHost(t, "desktop.notes", t.TempDir()))

	if getPluginCatalog(cfg.Resources.PluginCatalog, getErrorHandler(cfg.IndexPath, cfg.Resources)) != nil {
		t.Error("a catalog was made with no target")
	}
}
