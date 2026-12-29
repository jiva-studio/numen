package container_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	vaultapi "github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const (
	journalPlugin = "org.example.journal"
	journalFile   = ".numen/org.example.journal/days/monday.db"
	coreFile      = ".numen/history/rivers.db"
)

type dataVault struct {
	vault     domain.Vault
	shared    *vaultapi.Access
	woken     []string
	coreWoken []string
}

func openDataVault(t *testing.T) *dataVault {
	t.Helper()
	plugins := t.TempDir()
	if err := os.MkdirAll(filepath.Join(plugins, "journal"), 0o755); err != nil {
		t.Fatal(err)
	}
	declared := `{"id": "` + journalPlugin + `", "name": "Journal", "version": "1.0.0", "targets": ["desktop.notes"],
		"vaultData": [{"id": "days", "files": "days/*.db", "title": "data.days", "description": "data.days.description"},
			{"id": "moods", "files": "mood-*.json", "title": "data.moods", "description": "data.moods.description"}]}`
	if err := os.WriteFile(filepath.Join(plugins, "journal", "manifest.json"), []byte(declared), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := container.NewTestInstallation(container.Config{
		Paths: container.Paths{
			IndexPath:       indexfile.GetPath(t),
			PluginCachePath: t.TempDir(),
			RegistryPath:    filepath.Join(t.TempDir(), "vaults.json"),
		},
	}, newExternalPluginHost(t, "desktop.notes", plugins))
	db, err := container.OpenIndex(cfg.Config, cfg.Resources, t.Context())
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)
	out := &dataVault{vault: vaulttest.NewVault(t, map[string]string{"Reading list.md": "# Reading list\n"})}
	testsupport.SaveVaults(t, cfg.RegistryPath, out.vault)
	out.shared, err = windowVaults{cfg: cfg, db: db}.OpenPluginVault(
		func() (domain.Vault, bool) { return out.vault, true },
		container.PluginVaultHooks{
			ListPlugins:  cfg.Execution.Runtime.Listing.ListPlugins,
			CoreData:     manifest.VaultDataList{{ID: "history", Files: "history/*.db", Title: "data.history", Description: "data.history.description"}},
			WakePlugins:  func(_ domain.VaultID, name string) { out.woken = append(out.woken, name) },
			WakeCoreData: func(_ domain.VaultID, entry string) { out.coreWoken = append(out.coreWoken, entry) },
		})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func (d *dataVault) put(t *testing.T, path, content string) {
	t.Helper()
	target := filepath.Join(d.vault.Path, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (d *dataVault) read(t *testing.T, path string) (string, bool) {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(d.vault.Path, filepath.FromSlash(path)))
	if errors.Is(err, fs.ErrNotExist) {
		return "", false
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(content), true
}

func TestAVaultProviderWritesReadsAndRemovesADeclaredFile(t *testing.T) {
	d := openDataVault(t)
	ctx := vaultdomain.WithVaultProvider(t.Context())
	const content = "\x00\x01 a binary day \xff"

	if err := d.shared.Writer.CreateFile(ctx, journalFile, []byte(content)); err != nil {
		t.Fatal(err)
	}
	stat, err := d.shared.Files.StatFile(ctx, journalFile)
	if err != nil || stat.Hash != domain.HashContent([]byte(content)) || stat.Size != int64(len(content)) || stat.Path != journalFile {
		t.Fatalf("the stat was %+v (%v)", stat, err)
	}
	got, _, err := d.shared.Ranges.ReadFileRange(ctx, journalFile, 2, 5)
	if err != nil || string(got) != content[2:7] {
		t.Fatalf("the range was %q (%v)", got, err)
	}
	written, err := d.shared.Writer.WriteFile(ctx, journalFile, []byte("a text day"), stat)
	if err != nil {
		t.Fatal(err)
	}
	read, _, err := d.shared.Files.Read(ctx, journalFile)
	if err != nil || string(read) != "a text day" {
		t.Fatalf("the file read %q (%v)", read, err)
	}
	if count, err := d.shared.Ops.RemoveFile(ctx, journalFile, &written); err != nil || count != 1 {
		t.Fatalf("the removal was %d (%v)", count, err)
	}
	if _, err := d.shared.Files.StatFile(ctx, journalFile); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a removed file is %v, want fs.ErrNotExist", err)
	}
	if _, ok := d.read(t, ".trash/"+journalFile); ok {
		t.Error("a removed file of the data went to the trash")
	}
	name := journalPlugin + "/days/monday.db"
	if want := []string{name, name, name}; !slices.Equal(d.woken, want) {
		t.Errorf("the plugins were woken for %q, want once for each write and removal", d.woken)
	}
	if len(d.coreWoken) != 0 {
		t.Errorf("the core callback received %q for a file of a plugin, want none", d.coreWoken)
	}
}

func TestAStagedFileIsPlacedAtADeclaredPathAndNotifiesTheCore(t *testing.T) {
	d := openDataVault(t)
	ctx := vaultdomain.WithVaultProvider(t.Context())
	store, err := d.shared.Storage.OpenStoreWriter(journalPlugin)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Write(ctx, "staged", []byte("rivers")); err != nil {
		t.Fatal(err)
	}

	_, err = d.shared.Ops.PlaceFile(ctx, journalPlugin, "staged", coreFile, domain.HashContent([]byte("rivers")), nil)

	if err != nil {
		t.Fatal(err)
	}
	if got, _ := d.read(t, coreFile); got != "rivers" {
		t.Errorf("the placed file has %q", got)
	}
	if !slices.Equal(d.coreWoken, []string{"history"}) || len(d.woken) != 1 {
		t.Errorf("the core callback received %q and the plugin callback ran %d times", d.coreWoken, len(d.woken))
	}
}

func TestADeclaredFileAPluginChangesItselfWakesThePlugins(t *testing.T) {
	d := openDataVault(t)
	store, err := d.shared.Storage.OpenStoreWriter(journalPlugin)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []func() error{
		func() error { return store.Write(t.Context(), "mood-monday.json", []byte("calm")) },
		func() error { return store.Append(t.Context(), "mood-monday.json", []byte("er")) },
		func() error { return store.Write(t.Context(), "draft.json", []byte("busy")) },
		func() error { return store.Rename(t.Context(), "draft.json", "mood-tuesday.json") },
		func() error { return store.Delete(t.Context(), "mood-monday.json") },
		func() error { return store.Rename(t.Context(), "mood-tuesday.json", "draft.json") },
		func() error { return store.Delete(t.Context(), "draft.json") },
	} {
		if err := change(); err != nil {
			t.Fatal(err)
		}
	}

	var want []string
	for _, day := range []string{"monday", "monday", "tuesday", "monday", "tuesday"} {
		want = append(want, journalPlugin+"/mood-"+day+".json")
	}
	if !slices.Equal(d.woken, want) {
		t.Errorf("the plugins were woken for %q, want %q", d.woken, want)
	}
	if len(d.coreWoken) != 0 {
		t.Errorf("the core callback received %q for the files of a plugin, want none", d.coreWoken)
	}
}

// A path no entry names answers as outside the vault and never as a missing file, which a sync would send as a
// deletion, for instance after the plugin that declared it was removed.
func TestAPathOfTheServiceFolderThatNoEntryNamesIsClosed(t *testing.T) {
	d := openDataVault(t)
	ctx := vaultdomain.WithVaultProvider(t.Context())
	closed := []string{
		".numen/config.json",
		".numen/org.example.removed/days/monday.db",
		".numen/org.example.journal/keys",
		".numen/org.example.journal/days/.monday.db",
		".numen/org.example.journal/days/Monday.db",
		".numen/org.example.journal/days/old/monday.db",
		".numen/org.example.journal/days/../../config.json",
		".Numen/org.example.journal/days/monday.db",
		"Notes/../.numen/org.example.journal/days/monday.db",
	}
	config, _ := d.read(t, ".numen/config.json")

	for _, path := range closed {
		if _, err := d.shared.Files.StatFile(ctx, path); !errors.Is(err, vaultdomain.ErrOutside) || errors.Is(err, fs.ErrNotExist) {
			t.Errorf("the stat of %s was %v, want ErrOutside", path, err)
		}
		if _, _, err := d.shared.Files.Read(ctx, path); !errors.Is(err, vaultdomain.ErrOutside) {
			t.Errorf("the read of %s was %v, want ErrOutside", path, err)
		}
		if _, err := d.shared.Writer.WriteFile(ctx, path, []byte("theirs"), domain.FileStat{}); !errors.Is(err, vaultdomain.ErrOutside) {
			t.Errorf("the write of %s was %v, want ErrOutside", path, err)
		}
		if _, err := d.shared.Ops.RemoveFile(ctx, path, nil); !errors.Is(err, vaultdomain.ErrOutside) {
			t.Errorf("the removal of %s was %v, want ErrOutside", path, err)
		}
	}
	if now, _ := d.read(t, ".numen/config.json"); now != config {
		t.Error("the settings of the vault were written")
	}
}

func TestOnlyAVaultProviderReachesADeclaredFile(t *testing.T) {
	d := openDataVault(t)
	d.put(t, journalFile, "monday")

	if _, _, err := d.shared.Files.Read(t.Context(), journalFile); err == nil {
		t.Error("a caller that is no vault provider read the file")
	}
	if _, err := d.shared.Writer.WriteFile(t.Context(), journalFile, []byte("theirs"), domain.FileStat{}); err == nil {
		t.Error("a caller that is no vault provider wrote the file")
	}
	if _, err := d.shared.Ranges.ListVaultData(t.Context()); !errors.Is(err, vaultdomain.ErrOutside) {
		t.Errorf("the listing was %v, want ErrOutside", err)
	}
}

func TestTheListingHasEveryEntryAndTheFilesItNames(t *testing.T) {
	d := openDataVault(t)
	d.put(t, journalFile, "monday")
	d.put(t, ".numen/org.example.journal/days/notes.txt", "not named")
	d.put(t, ".numen/org.example.journal/days/.monday.db.123", "a copy a write left")

	listed, err := d.shared.Ranges.ListVaultData(vaultdomain.WithVaultProvider(t.Context()))

	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, one := range listed {
		got = append(got, one.Entry.Owner+" "+one.Entry.ID+" "+one.Entry.Title+" "+one.Entry.Description+" "+one.Entry.Mask)
		for _, file := range one.Files {
			if file.Size != 6 || file.ModTime.IsZero() {
				t.Errorf("the file was %+v", file)
			}
			got = append(got, file.Path)
		}
	}
	want := []string{
		" history data.history data.history.description .numen/history/*.db",
		journalPlugin + " days data.days data.days.description .numen/org.example.journal/days/*.db",
		journalFile,
		journalPlugin + " moods data.moods data.moods.description .numen/org.example.journal/mood-*.json",
	}
	if !slices.Equal(got, want) {
		t.Errorf("listed %q, want %q", got, want)
	}
}
