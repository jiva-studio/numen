package container_test

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	vaultapi "github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/filechange"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const (
	cloudPlugin  = "org.example.cloud"
	guidePath    = "Books/Guide.pdf"
	guideContent = "the guide, page one"
)

func newCloudInstallation(t *testing.T, capabilities ...string) container.TestInstallation {
	t.Helper()
	declared, err := json.Marshal(append([]string{}, capabilities...))
	if err != nil {
		t.Fatal(err)
	}
	plugins := t.TempDir()
	if err := os.MkdirAll(filepath.Join(plugins, "cloud"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"id": "` + cloudPlugin + `", "name": "Cloud", "version": "1.0.0", "targets": ["desktop.notes"], "capabilities": ` + string(declared) + `}`
	if err := os.WriteFile(filepath.Join(plugins, "cloud", "manifest.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	return container.NewTestInstallation(container.Config{
		Absent: true,
		Paths: container.Paths{
			IndexPath:       indexfile.GetPath(t),
			PluginCachePath: t.TempDir(),
			RegistryPath:    filepath.Join(t.TempDir(), "vaults.json"),
		},
	}, newExternalPluginHost(t, "desktop.notes", plugins))
}

func openCloudVault(t *testing.T, files map[string]string) (domain.Vault, *container.Index, *vaultapi.Access) {
	t.Helper()
	cfg := newCloudInstallation(t)
	db, err := container.OpenIndex(cfg.Config, cfg.Resources, t.Context())
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)
	content := map[string]string{"Reading list.md": "# Reading list\n"}
	maps.Copy(content, files)
	v := vaulttest.NewVault(t, content)
	testsupport.SaveVaults(t, cfg.RegistryPath, v)
	shared, err := windowVaults{cfg: cfg, db: db}.OpenPluginVault(func() (domain.Vault, bool) { return v, true }, container.PluginVaultHooks{})
	if err != nil {
		t.Fatal(err)
	}
	scanFile(t, shared, "Reading list.md")
	return v, db, shared
}

func scanFile(t *testing.T, shared *vaultapi.Access, path string) {
	t.Helper()
	if err := shared.Writer.ScanFiles(t.Context(), []string{path}); err != nil {
		t.Fatal(err)
	}
}

func putGuide(t *testing.T, shared *vaultapi.Access) {
	t.Helper()
	entry := vault.AbsentFile{
		Path: guidePath, Size: int64(len(guideContent)), Mtime: time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC),
		Hash: domain.HashContent([]byte(guideContent)),
	}
	if err := shared.Absent.PutAbsentFiles(t.Context(), cloudPlugin, []vault.AbsentFile{entry}); err != nil {
		t.Fatal(err)
	}
}

func fillGuide(t *testing.T, shared *vaultapi.Access) {
	t.Helper()
	store, err := shared.Storage.OpenStoreWriter(cloudPlugin)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Write(t.Context(), "guide.part", []byte(guideContent)); err != nil {
		t.Fatal(err)
	}
	if err := shared.Absent.FillFile(t.Context(), cloudPlugin, guidePath, "guide.part"); err != nil {
		t.Fatal(err)
	}
}

func readFileChanges(t *testing.T, shared *vaultapi.Access, since filechange.Cursor) filechange.Page {
	t.Helper()
	page, err := shared.FileChanges.ListFileChanges(t.Context(), filechange.Query{Since: since, Events: filechange.GetEvents()})
	if err != nil {
		t.Fatal(err)
	}
	return page
}

func assertNoFileChange(t *testing.T, shared *vaultapi.Access, since filechange.Cursor) {
	t.Helper()
	// The watcher of the vault names the path after each change on the disk.
	scanFile(t, shared, guidePath)
	if page := readFileChanges(t, shared, since); page.IsReset || len(page.Changes) != 0 {
		t.Errorf("the feed has %+v (reset: %v), want no change", page.Changes, page.IsReset)
	}
}

func TestListingAnAbsentFileAddsNoFileChange(t *testing.T) {
	t.Parallel()
	_, _, shared := openCloudVault(t, nil)
	since := readFileChanges(t, shared, filechange.Cursor{}).Next

	putGuide(t, shared)

	assertNoFileChange(t, shared, since)
	if listed, err := shared.Absent.ListAbsentFiles(t.Context()); err != nil || len(listed) != 1 {
		t.Errorf("the vault lists %+v (%v), want the guide", listed, err)
	}
}

func TestFillingAnAbsentFileAddsNoFileChange(t *testing.T) {
	t.Parallel()
	v, _, shared := openCloudVault(t, nil)
	putGuide(t, shared)
	since := readFileChanges(t, shared, filechange.Cursor{}).Next

	fillGuide(t, shared)

	assertNoFileChange(t, shared, since)
	if content, _ := readVaultFile(t, v, guidePath); content != guideContent {
		t.Errorf("the guide has %q, want the bytes of the store file", content)
	}
}

func TestEvictingAnIndexedFileAddsNoRemovalToTheFileChanges(t *testing.T) {
	t.Parallel()
	v, db, shared := openCloudVault(t, map[string]string{guidePath: guideContent})
	info, err := os.Stat(filepath.Join(v.Path, filepath.FromSlash(guidePath)))
	if err != nil {
		t.Fatal(err)
	}
	guide := domain.Source{FileStat: domain.FileStat{Path: guidePath, Kind: domain.KindFile, Size: info.Size(), ModTime: info.ModTime()}}
	if err := db.Chunks().Sources().SaveSource(t.Context(), v.ID, guide); err != nil {
		t.Fatal(err)
	}
	since := readFileChanges(t, shared, filechange.Cursor{}).Next

	if err := shared.Absent.EvictFile(t.Context(), cloudPlugin, guidePath, domain.HashContent([]byte(guideContent))); err != nil {
		t.Fatal(err)
	}

	assertNoFileChange(t, shared, since)
	if _, isPresent := readVaultFile(t, v, guidePath); isPresent {
		t.Error("the bytes of the guide are still in the vault")
	}
}

func TestUpdateLinksKeepsTheOmittedFields(t *testing.T) {
	t.Parallel()
	v, shared := openScannedPluginVault(t, map[string]string{
		"Danube.md": "# Danube\n",
		"Deltas.md": "---\nlinks:\n  - to: Danube\n    role: parent\n    type: river\n    label: the longest\n    note: read in May\n---\n# Deltas\n",
	}, container.PluginVaultHooks{})

	if _, err := shared.LinkEditor.UpdateLinks(
		t.Context(), "Deltas.md", domain.ParseAddress("Danube"), domain.Link{Role: domain.RoleRef}, statFile(t, shared, "Deltas.md"),
	); err != nil {
		t.Fatal(err)
	}

	want := "links:\n  - to: Danube\n    role: ref\n    type: river\n    note: read in May\n    label: the longest\n"
	if content, _ := readVaultFile(t, v, "Deltas.md"); !strings.Contains(content, want) {
		t.Errorf("Deltas.md has %q, want the link %q", content, want)
	}
}
