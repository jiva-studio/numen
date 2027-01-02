package derivedfile_test

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/derivedfile"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
)

const pluginID = "md.numen.a"

func openPluginStore(t *testing.T) (derivedfile.PluginFolder, string) {
	t.Helper()
	root := t.TempDir()
	if _, err := vaultconfig.Initialize(root, vaultconfig.DefaultServiceDir, testsupport.GetEpoch()); err != nil {
		t.Fatal(err)
	}
	store, err := derivedfile.PluginStores{}.OpenWriter(domain.Vault{ID: "v", Path: root}, pluginID)
	if err != nil {
		t.Fatal(err)
	}
	return store, filepath.Join(root, vaultconfig.DefaultServiceDir, pluginID)
}

func TestPluginStoreWritesToFolderNamedByPluginID(t *testing.T) {
	store, folder := openPluginStore(t)
	ctx := t.Context()

	if err := store.Append(ctx, "log.jsonl", []byte("one\n")); err != nil {
		t.Fatal(err)
	}
	if err := store.Append(ctx, "log.jsonl", []byte("two\n")); err != nil {
		t.Fatal(err)
	}
	if err := store.Append(ctx, "a.jsonl", []byte("a")); err != nil {
		t.Fatal(err)
	}

	on, err := os.ReadFile(filepath.Join(folder, "log.jsonl"))
	if err != nil || string(on) != "one\ntwo\n" {
		t.Errorf("the folder holds %q (%v)", on, err)
	}
	read, err := store.Read(ctx, "log.jsonl")
	if err != nil || string(read) != "one\ntwo\n" {
		t.Errorf("read %q (%v)", read, err)
	}
	listed, err := store.List(ctx)
	if err != nil || !slices.Equal(listed, []plugin.StoreFile{{Name: "a.jsonl", Size: 1}, {Name: "log.jsonl", Size: 8}}) {
		t.Errorf("listed %v (%v)", listed, err)
	}
	if _, err := store.Read(ctx, "none"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file that is not there was read with %v", err)
	}
}

func TestAnEmptyFolderListsNothing(t *testing.T) {
	store, _ := openPluginStore(t)

	listed, err := store.List(t.Context())

	if err != nil || len(listed) != 0 {
		t.Errorf("listed %v (%v)", listed, err)
	}
}

func TestAPluginReachesNothingOutsideItsFolder(t *testing.T) {
	store, folder := openPluginStore(t)
	ctx := t.Context()
	root := filepath.Dir(filepath.Dir(folder))
	if err := os.WriteFile(filepath.Join(root, "note.md"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "note.md"), filepath.Join(folder, "out")); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"", "..", "../config.json", "../md.numen.b/a", "/etc/passwd", ".hidden", `a\b`} {
		if _, err := store.Read(ctx, name); !errors.Is(err, vault.ErrOutside) {
			t.Errorf("%q was read with %v", name, err)
		}
		if err := store.Append(ctx, name, []byte("x")); !errors.Is(err, vault.ErrOutside) {
			t.Errorf("%q was appended to with %v", name, err)
		}
		if err := store.Write(ctx, name, []byte("x")); !errors.Is(err, vault.ErrOutside) {
			t.Errorf("Write(%q) = %v, want outside", name, err)
		}
		if err := store.Delete(ctx, name); !errors.Is(err, vault.ErrOutside) {
			t.Errorf("Delete(%q) = %v, want outside", name, err)
		}
		if err := store.Rename(ctx, name, "target"); !errors.Is(err, vault.ErrOutside) {
			t.Errorf("Rename(%q) = %v, want outside", name, err)
		}
		if file, size, err := store.Open(ctx, name); !errors.Is(err, vault.ErrOutside) || file != nil || size != 0 {
			t.Errorf("Open(%q) = (%v, %d, %v), want nil, zero and outside", name, file, size, err)
		}
	}
	if err := store.Append(ctx, "out", []byte("x")); !errors.Is(err, vault.ErrOutside) {
		t.Errorf("a link out of the folder was appended to with %v", err)
	}
	on, onErr := os.ReadFile(filepath.Join(root, "note.md"))
	if onErr != nil {
		t.Fatal(onErr)
	}
	if string(on) != "mine" {
		t.Errorf("the note now holds %q", on)
	}
}

func TestPluginFoldersPropagateOpeningAndListingErrors(t *testing.T) {
	root := t.TempDir()
	stores := derivedfile.PluginStores{}
	v := domain.Vault{Path: filepath.Join(root, "missing")}
	if _, err := stores.OpenWriter(v, pluginID); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("opening missing vault = %v, want missing", err)
	}
	if err := stores.DeleteFolder(t.Context(), v, pluginID); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("deleting from missing vault = %v, want missing", err)
	}
	if _, err := stores.OpenWriter(v, "texts"); !errors.Is(err, vault.ErrOutside) {
		t.Errorf("opening reserved folder = %v, want outside", err)
	}
	store, folder := openPluginStore(t)
	if err := os.MkdirAll(filepath.Dir(folder), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(folder, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if files, err := store.List(t.Context()); err == nil || files != nil {
		t.Errorf("listing a file = (%v, %v), want error", files, err)
	}
}

func TestAPluginFileIsRenamedWholeAndOpenedAtAnyPart(t *testing.T) {
	store, folder := openPluginStore(t)
	ctx := t.Context()

	if err := store.Append(ctx, "clip.part", []byte("the bytes of a copy")); err != nil {
		t.Fatal(err)
	}
	if err := store.Write(ctx, "clip.mp4", []byte("a copy made before")); err != nil {
		t.Fatal(err)
	}
	if err := store.Rename(ctx, "clip.part", "clip.mp4"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(folder, "clip.part")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the old name is still there (%v)", err)
	}
	body, size, err := store.Open(ctx, "clip.mp4")
	if err != nil {
		t.Fatal(err)
	}
	defer testsupport.Close(t, body)
	if _, err := body.Seek(4, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	rest, err := io.ReadAll(body)
	if err != nil || size != 19 || string(rest) != "bytes of a copy" {
		t.Errorf("the renamed file holds %d bytes and %q from its fifth (%v)", size, rest, err)
	}
	for _, name := range []string{"../escape.mp4", ".hidden"} {
		if err := store.Rename(ctx, "clip.mp4", name); !errors.Is(err, vault.ErrOutside) {
			t.Errorf("a rename to %q was answered %v", name, err)
		}
	}
	if _, _, err := store.Open(ctx, "none.mp4"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file that is not there opened as %v", err)
	}
}
