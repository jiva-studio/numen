package container_test

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func openPluginVault(t *testing.T, notes map[string]string) (domain.Vault, func() (domain.Vault, bool), windowVaults) {
	t.Helper()
	cfg := container.NewTestInstallation(container.Config{
		Paths: container.Paths{
			IndexPath:       indexfile.GetPath(t),
			PluginCachePath: t.TempDir(),
			RegistryPath:    filepath.Join(t.TempDir(), "vaults.json"),
		},
	}, newExternalPluginHost(t, "md.numen.test", t.TempDir()))
	db, err := container.OpenIndex(cfg.Config, cfg.Resources, t.Context())
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)
	v := vaulttest.NewVault(t, notes)
	testsupport.SaveVaults(t, cfg.RegistryPath, v)
	return v, func() (domain.Vault, bool) { return v, true }, windowVaults{cfg: cfg, db: db}
}

func TestAPluginNoteIsInTheIndexOnceItsFileIsScanned(t *testing.T) {
	t.Parallel()
	v, current, assembly := openPluginVault(t, getNote())
	shared, err := assembly.OpenPluginVault(current, container.PluginVaultHooks{})
	if err != nil {
		t.Fatal(err)
	}

	if err := shared.Writer.CreateFile(t.Context(), "Made.md", []byte("---\ntitle: Made\n---\n\n# Made\n")); err != nil {
		t.Fatal(err)
	}
	if err := shared.Writer.ScanFiles(t.Context(), []string{"Made.md"}); err != nil {
		t.Fatal(err)
	}

	got, err := shared.Notes.GetNotes(t.Context(), []string{"Made.md"})
	if err != nil || got["Made.md"].Title != "Made" {
		t.Errorf("got %+v (%v) in %s", got, err, v.Name)
	}
}

func TestAPluginKeepsItsFolderAndItsCacheApart(t *testing.T) {
	t.Parallel()
	_, current, assembly := openPluginVault(t, getNote())
	shared, err := assembly.OpenPluginVault(current, container.PluginVaultHooks{})
	if err != nil {
		t.Fatal(err)
	}
	data, err := shared.Storage.OpenStore("org.example.sample")
	if err != nil {
		t.Fatal(err)
	}
	writer, err := shared.Storage.OpenStoreWriter("org.example.sample")
	if err != nil {
		t.Fatal(err)
	}

	if err := writer.Append(t.Context(), "log", []byte("a")); err != nil {
		t.Fatal(err)
	}
	if err := shared.Storage.WriteCache(t.Context(), "org.example.sample", "due", []byte("3")); err != nil {
		t.Fatal(err)
	}

	got, err := data.Read(t.Context(), "log")
	cached, found, cacheErr := shared.Storage.ReadCache(t.Context(), "org.example.sample", "due")
	_, missing := data.Read(t.Context(), "due")
	if err != nil || string(got) != "a" || cacheErr != nil || !found || string(cached) != "3" || !errors.Is(missing, fs.ErrNotExist) {
		t.Errorf("data %q (%v), cache %q %v (%v), missing %v", got, err, cached, found, cacheErr, missing)
	}
}

func TestAnotherVaultOfTheInstallationIsWorkedByItsIdentity(t *testing.T) {
	t.Parallel()
	v, _, assembly := openPluginVault(t, getNote())
	nothing := func() (domain.Vault, bool) { return domain.Vault{}, false }
	shared, err := assembly.OpenPluginVault(nothing, container.PluginVaultHooks{})
	if err != nil {
		t.Fatal(err)
	}

	recognized, listErr := shared.Switch.GetVaults()
	linked, withErr := shared.Switch.With(v.ID)
	_, unknown := shared.Switch.With("nobody")

	if listErr != nil || len(recognized) != 1 || recognized[0].ID != v.ID {
		t.Errorf("the vaults were %v (%v)", recognized, listErr)
	}
	if withErr != nil {
		t.Fatal(withErr)
	}
	if got, showing := linked.Switch.GetVault(); !showing || got.ID != v.ID {
		t.Errorf("the bound vault was %v", got)
	}
	if !errors.Is(unknown, fs.ErrNotExist) {
		t.Errorf("an unknown identity was answered %v", unknown)
	}
}

func TestAWriteByAPluginIsReportedToTheWindow(t *testing.T) {
	t.Parallel()
	_, current, assembly := openPluginVault(t, getNote())
	notifyCount := 0
	shared, err := assembly.OpenPluginVault(current, container.PluginVaultHooks{WriteWake: func(domain.VaultID) { notifyCount++ }})
	if err != nil {
		t.Fatal(err)
	}

	if err := shared.Writer.CreateFile(t.Context(), "Made.md", []byte("# Made\n")); err != nil {
		t.Fatal(err)
	}

	if notifyCount != 1 {
		t.Errorf("the window received %d times", notifyCount)
	}
}

func TestAPluginLooksUpTheNotesAndTheLinksOfTheVault(t *testing.T) {
	t.Parallel()
	_, shared := openScannedPluginVault(t, map[string]string{
		"Rivers/Danube.md": "# Danube\n",
		"Ships/Danube.md":  "# Danube\n",
		"Rhine.md":         "---\ntype: river\n---\n# Rhine\n",
		"Deltas.md":        "---\nlinks:\n  - to: Rhine\n    role: parent\n---\n# Deltas\n",
		"Lakes.md":         "---\nlinks:\n  - to: Baikal\n---\n# Lakes\n",
	}, container.PluginVaultHooks{})
	ctx := t.Context()

	notes, err := shared.Notes.GetNotes(ctx, []string{"Rhine.md", "Gone.md"})
	if err != nil || len(notes) != 1 || notes["Rhine.md"].Title != "Rhine" {
		t.Errorf("the notes were %+v (%v)", notes, err)
	}
	types, err := shared.Notes.GetTypes(ctx, []string{"Rhine.md"})
	if err != nil || types["Rhine.md"] != "river" {
		t.Errorf("the types were %v (%v)", types, err)
	}
	named, err := shared.Notes.ListNamedPaths(ctx, "Danube")
	slices.Sort(named)
	if want := []string{"Rivers/Danube.md", "Ships/Danube.md"}; err != nil || !slices.Equal(named, want) {
		t.Errorf("the notes named Danube were %v (%v), want %v", named, err, want)
	}
	typed, err := shared.Notes.ListPathsOfType(ctx, "river")
	if err != nil || !slices.Equal(typed, []string{"Rhine.md"}) {
		t.Errorf("the rivers were %v (%v)", typed, err)
	}

	links, err := shared.Links.ListLinks(ctx, "Deltas.md")
	if err != nil || len(links) != 1 || links[0].To != "Rhine.md" {
		t.Errorf("the links of Deltas were %+v (%v)", links, err)
	}
	backlinks, err := shared.Links.ListBacklinks(ctx, "Rhine.md")
	if err != nil || len(backlinks) != 1 || backlinks[0].From != "Deltas.md" || backlinks[0].Role != domain.RoleParent {
		t.Errorf("the backlinks of Rhine were %+v (%v)", backlinks, err)
	}
	resolved, err := shared.Links.ResolveLinks(ctx, "Deltas.md", []string{"Rhine"})
	if err != nil || resolved["Rhine"].To != "Rhine.md" {
		t.Errorf("Rhine resolved to %+v (%v)", resolved, err)
	}

	problems, err := shared.Arranger.ListParseProblems(ctx)
	if err != nil || len(problems) != 1 || problems[0].Path != "Lakes.md" {
		t.Errorf("the parse problems were %+v (%v)", problems, err)
	}
}

func getNote() map[string]string {
	return map[string]string{"Leaf.md": "---\ntitle: Leaf\n---\n\n# Leaf\n"}
}
