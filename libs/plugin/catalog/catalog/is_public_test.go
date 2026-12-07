package catalog_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/catalog/catalog"
	"github.com/jiva-studio/numen/libs/plugin/catalog/indexsource"
	"github.com/jiva-studio/numen/libs/plugin/catalog/localsource"
)

func privateManifest(id, kind string, isPublic bool) map[string]any {
	return map[string]any{
		"id": id, "name": id, "version": "1.0.0", "targets": []string{editor},
		"frontend":    map[string]any{},
		"isPublic":    isPublic,
		"contributes": map[string]any{"tabKinds": []map[string]string{{"kind": kind, "title": kind}}, "feature": "f", "category": "views"},
	}
}

func writeIndexOf(t *testing.T, manifests ...map[string]any) *indexsource.Source {
	t.Helper()
	data, err := json.Marshal(map[string]any{"plugins": manifests})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), indexsource.FileName)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return indexsource.New([]string{path}, nil)
}

func writeLocalPlugin(t *testing.T, dir string, manifest map[string]any) {
	t.Helper()
	id, isString := manifest["id"].(string)
	if !isString {
		t.Fatal("the manifest has no id")
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, id), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, id, "manifest.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestAPrivatePluginThatIsNotOnDiskIsNotListed(t *testing.T) {
	service := newService(t, writeIndexOf(t,
		privateManifest("org.example.hidden", "hidden", false),
		privateManifest("org.example.shown", "shown", true)))

	listing := list(t, service)
	_, getErr := service.Get(t.Context(), "org.example.hidden")
	_, installErr := service.PrepareInstall(t.Context(), "org.example.hidden")

	if _, ok := find(listing, "org.example.hidden"); ok {
		t.Error("a private plugin that is not on disk is listed")
	}
	if _, ok := find(listing, "org.example.shown"); !ok {
		t.Error("a public plugin is not listed")
	}
	if !errors.Is(getErr, catalog.ErrNotFound) || !errors.Is(installErr, catalog.ErrNotFound) {
		t.Errorf("Get = %v, PrepareInstall = %v; want ErrNotFound", getErr, installErr)
	}
}

func TestAPrivatePluginOnDiskIsListedWhetherEnabledOrNot(t *testing.T) {
	dir := t.TempDir()
	installed := privateManifest("org.example.installed", "installed", false)
	disabled := privateManifest("org.example.disabled", "disabled", false)
	writeLocalPlugin(t, dir, installed)
	writeLocalPlugin(t, dir, disabled)
	local := localsource.New([]string{dir}, localsource.SettingsFunc(func(id string) bool { return id != "org.example.disabled" }))

	listing := list(t, newService(t, writeIndexOf(t, installed, disabled), local))

	if one, ok := find(listing, "org.example.installed"); !ok || one.State != catalog.StateInstalled {
		t.Errorf("installed = %+v, %v", one, ok)
	}
	if one, ok := find(listing, "org.example.disabled"); !ok || one.State != catalog.StateDisabled {
		t.Errorf("disabled = %+v, %v", one, ok)
	}
}

func TestAKindOfTabIsNotFoundInAPrivatePluginThatIsNotOnDisk(t *testing.T) {
	service := newService(t, writeIndexOf(t, privateManifest("org.example.hidden", "plex", false)))

	_, err := service.FindByTabKind(t.Context(), "plex")

	if !errors.Is(err, catalog.ErrNotFound) {
		t.Errorf("FindByTabKind = %v, want ErrNotFound", err)
	}
}
