package hostvault

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/appstate"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/derivedfile"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
)

// diskHooks are what a test sets of the vault: the notice of a written file, the indexing of paths, the
// lookup of a vault by identity, the use case that adds links and the one that edits them.
type diskHooks struct {
	onWrite  func(domain.VaultID)
	index    func(ctx context.Context, v domain.Vault, paths []string) error
	find     func(id domain.VaultID) (domain.Vault, error)
	addLinks note.AddLinks
	links    note.EditLinks
}

func diskVault(t *testing.T, files map[string]string, hooks diskHooks) (*vault.Access, domain.Vault) {
	t.Helper()
	v := vaulttest.NewVault(t, files)
	writers := vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}
	index := hooks.index
	if index == nil {
		index = func(context.Context, domain.Vault, []string) error { return nil }
	}
	return NewAccess(
		Session{GetCurrent: func() (domain.Vault, bool) { return v, true }, WriteWake: hooks.onWrite, Find: hooks.find},
		Files{
			Stat:        file.NewHashFile(vaultreader.Readers{}, writers),
			ReadFile:    file.NewReadFile(vaultreader.Readers{}, writers),
			RangeReader: file.Read{Readers: vaultreader.Readers{}},
		},
		Writer{
			Write:  file.NewWriteFile(writers, index),
			Create: file.NewCreateFile(writers, index),
			Index:  file.NewScanFiles(index),
		},
		Lookups{},
		Arranger{Notes: NoteChanges{AddLinks: hooks.addLinks, Links: hooks.links}},
		Stores{
			StoreReaders: func(v domain.Vault, pluginID string) (vault.StoreReader, error) {
				return derivedfile.PluginStores{}.OpenWriter(v, pluginID)
			},
			StoreWriters: func(v domain.Vault, pluginID string) (vault.StoreWriter, error) {
				return derivedfile.PluginStores{}.OpenWriter(v, pluginID)
			},
			Cache: appstate.NewPluginCaches(t.TempDir()),
		},
	), v
}

func TestAFileIsReadWithTheFingerprintItHadBeforeItsBytesWereRead(t *testing.T) {
	access, _ := diskVault(t, map[string]string{"samples/A.md": "body"}, diskHooks{})

	content, pos, err := access.Files.Read(t.Context(), "samples/A.md")
	if err != nil {
		t.Fatal(err)
	}

	if string(content) != "body" || pos.Path != "samples/A.md" || pos.Size != 4 {
		t.Errorf("read %q with %+v", content, pos)
	}
	if _, _, err := access.Files.Read(t.Context(), "gone.md"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file that is not there was read with %v", err)
	}
}

func TestAFileIsSavedOverWhatWasReadAndRefusedOverWhatMoved(t *testing.T) {
	var indexed []string
	var writeCount int
	var v domain.Vault
	access, v := diskVault(t, map[string]string{"samples/A.md": "body"}, diskHooks{
		onWrite: func(domain.VaultID) { writeCount++ },
		index: func(_ context.Context, got domain.Vault, paths []string) error {
			if got.ID == v.ID {
				indexed = append(indexed, paths...)
			}
			return nil
		},
	})
	_, pos, err := access.Files.Read(t.Context(), "samples/A.md")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(v.Path, "samples", "A.md"), []byte("moved under it"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err = access.Writer.WriteFile(t.Context(), "samples/A.md", []byte("mine"), pos)

	if !errors.Is(err, edit.ErrStale) {
		t.Errorf("a write over a file that moved was %v", err)
	}
	if writeCount != 0 || len(indexed) != 0 {
		t.Errorf("a refused write notified %d times and indexed %v", writeCount, indexed)
	}
	_, now, err := access.Files.Read(t.Context(), "samples/A.md")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := access.Writer.WriteFile(t.Context(), "samples/A.md", []byte("mine"), now); err != nil {
		t.Errorf("a write over what was read was %v", err)
	}
	if writeCount != 1 || !slices.Equal(indexed, []string{"samples/A.md"}) {
		t.Errorf("a write notified %d times and indexed %v", writeCount, indexed)
	}
}

func TestVaultAccess_CreateFileAndLockWriters(t *testing.T) {
	var indexed []string
	var v domain.Vault
	access, v := diskVault(t, map[string]string{"samples/A.md": "body"}, diskHooks{
		index: func(_ context.Context, got domain.Vault, paths []string) error {
			if got.ID == v.ID {
				indexed = append(indexed, paths...)
			}
			return nil
		},
	})

	const path = "samples/audio.m4a"
	content := []byte{0, 255, 128}
	if err := access.Writer.CreateFile(t.Context(), path, content); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(indexed, []string{path}) {
		t.Errorf("a created file indexed %v", indexed)
	}
	if err := access.Writer.CreateFile(t.Context(), path, []byte{1}); !errors.Is(err, vaultdomain.ErrAlreadyExists) {
		t.Errorf("a file made over one was %v", err)
	}
	recorded, _, err := access.Files.Read(t.Context(), path)
	if err != nil || !slices.Equal(recorded, content) {
		t.Fatalf("read created file = %x, %v", recorded, err)
	}
	if !slices.Equal(indexed, []string{path}) {
		t.Errorf("a refused create indexed %v", indexed)
	}
}

func TestAPluginsFolderIsTheFolderOfItsIdentityInTheVaultsStore(t *testing.T) {
	access, v := diskVault(t, nil, diskHooks{})
	store, err := access.Storage.OpenStoreWriter("md.numen.a")
	if err != nil {
		t.Fatal(err)
	}
	reader, err := access.Storage.OpenStore("md.numen.a")
	if err != nil {
		t.Fatal(err)
	}

	if err := store.Append(t.Context(), "one.log", []byte("one\n")); err != nil {
		t.Fatal(err)
	}
	on, err := os.ReadFile(filepath.Join(v.Path, ".numen", "md.numen.a", "one.log"))
	items, listErr := reader.List(t.Context())

	if err != nil || string(on) != "one\n" {
		t.Errorf("the folder holds %q (%v)", on, err)
	}
	if listErr != nil || !slices.Equal(items, []plugin.StoreFile{{Name: "one.log", Size: 4}}) {
		t.Errorf("listed %v (%v)", items, listErr)
	}
	for _, id := range []string{"", "samples", "index", "..", "a/b.c", ".a.b"} {
		if _, err := access.Storage.OpenStore(id); !errors.Is(err, vaultdomain.ErrOutside) {
			t.Errorf("the folder of %q was opened with %v", id, err)
		}
	}
}

func TestVaultAccess_CacheKeyedByPluginAndNameRejectsEscape(t *testing.T) {
	access, _ := diskVault(t, nil, diskHooks{})

	if _, found, err := access.Storage.ReadCache(t.Context(), "md.numen.a", "schedules"); err != nil || found {
		t.Fatalf("an empty cache answered %v, %v", found, err)
	}
	if err := access.Storage.WriteCache(t.Context(), "md.numen.a", "schedules", []byte("{}")); err != nil {
		t.Fatal(err)
	}
	mine, found, err := access.Storage.ReadCache(t.Context(), "md.numen.a", "schedules")
	other, otherFound, otherErr := access.Storage.ReadCache(t.Context(), "md.numen.b", "schedules")

	if err != nil || !found || string(mine) != "{}" {
		t.Errorf("the cache held %q, %v (%v)", mine, found, err)
	}
	if otherErr != nil || otherFound || other != nil {
		t.Errorf("another plugin's cache held %q, %v (%v)", other, otherFound, otherErr)
	}
	for _, name := range []string{"", "../x", "a/b", ".days"} {
		if err := access.Storage.WriteCache(t.Context(), "md.numen.a", name, nil); err == nil {
			t.Errorf("a cache was written under %q", name)
		}
	}
}

func TestVault_NoCurrentVaultReturnsErrNoVault(t *testing.T) {
	access := NewAccess(
		Session{GetCurrent: func() (domain.Vault, bool) { return domain.Vault{}, false }},
		Files{}, Writer{}, Lookups{}, Arranger{}, Stores{},
	)

	_, _, readErr := access.Files.Read(t.Context(), "a.md")
	_, writeErr := access.Writer.WriteFile(t.Context(), "a.md", nil, domain.FileStat{})
	_, notesErr := access.Notes.GetNotes(t.Context(), nil)
	_, openErr := access.Storage.OpenStore("md.numen.a")

	for name, err := range map[string]error{"read": readErr, "write": writeErr, "notes": notesErr, "store": openErr} {
		if !errors.Is(err, plugin.ErrNoVault) {
			t.Errorf("%s was %v", name, err)
		}
	}
	if err := access.Writer.ScanFiles(t.Context(), []string{"a.md"}); !errors.Is(err, plugin.ErrNoVault) {
		t.Errorf("a scan was %v", err)
	}
}

func TestAddLinksCanceledAfterTheFirstNoteSendsOneFileWriteNotification(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	writeCount := 0
	cancelAfterIndex := func(context.Context, domain.Vault, []string) error {
		cancel()
		return nil
	}
	access, _ := diskVault(t, map[string]string{
		"Danube.md": "# Danube\n", "Rhine.md": "# Rhine\n", "Volga.md": "# Volga\n",
	}, diskHooks{
		onWrite: func(domain.VaultID) { writeCount++ },
		addLinks: note.NewAddLinks(note.NewEditLinks(
			vaultreader.Readers{}, vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, cancelAfterIndex, testsupport.NewClock(), testsupport.NewEntropy())),
	})
	estuary := domain.Link{Target: domain.Address{Scheme: domain.SchemeName, Value: "Estuary"}, Role: domain.RoleRef}

	added, err := access.LinkEditor.AddLinks(ctx, []plugin.LinkAddition{
		{From: "Danube.md", Link: estuary}, {From: "Rhine.md", Link: estuary}, {From: "Volga.md", Link: estuary},
	})
	if err != nil {
		t.Fatalf("AddLinks returned %v, want the results and no error", err)
	}
	if len(added) != 3 || added[0].Err != nil || !errors.Is(added[1].Err, plugin.ErrNotAttempted) || !errors.Is(added[2].Err, plugin.ErrNotAttempted) {
		t.Fatalf("AddLinks returned %+v, want Danube.md written and the rest not attempted", added)
	}
	if writeCount != 1 {
		t.Errorf("the file-written notification fired %d times, want 1", writeCount)
	}
}

func TestAddLinksCanceledBeforeAnyWriteDoesNotNotify(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	writeCount := 0
	access, _ := diskVault(t, map[string]string{"Danube.md": "# Danube\n"}, diskHooks{
		onWrite: func(domain.VaultID) { writeCount++ },
		addLinks: note.NewAddLinks(note.NewEditLinks(
			vaultreader.Readers{}, vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, nil, testsupport.NewClock(), testsupport.NewEntropy())),
	})
	estuary := domain.Link{Target: domain.Address{Scheme: domain.SchemeName, Value: "Estuary"}, Role: domain.RoleRef}

	added, err := access.LinkEditor.AddLinks(ctx, []plugin.LinkAddition{{From: "Danube.md", Link: estuary}})
	if err != nil {
		t.Fatalf("AddLinks returned %v, want the results and no error", err)
	}
	if len(added) != 1 || !errors.Is(added[0].Err, plugin.ErrNotAttempted) {
		t.Fatalf("AddLinks returned %+v, want Danube.md not attempted", added)
	}
	if writeCount != 0 {
		t.Errorf("the file-written notification fired %d times, want 0", writeCount)
	}
}

func TestAnEditOfAnUnlinkedTargetReturnsTheErrorOfTheUseCase(t *testing.T) {
	access, _ := diskVault(t, map[string]string{"Deltas.md": "# Deltas\n"}, diskHooks{
		links: note.NewEditLinks(
			vaultreader.Readers{}, vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, nil, testsupport.NewClock(), testsupport.NewEntropy()),
	})
	volga := domain.Address{Scheme: domain.SchemeName, Value: "Volga"}

	_, removeErr := access.LinkEditor.RemoveLinks(t.Context(), "Deltas.md", volga, "", domain.FileStat{})
	_, updateErr := access.LinkEditor.UpdateLinks(t.Context(), "Deltas.md", volga, domain.Link{Label: "flows into"}, domain.FileStat{})

	const want = "Deltas.md: no link to Volga is written here"
	for call, err := range map[string]error{"RemoveLinks": removeErr, "UpdateLinks": updateErr} {
		if err == nil || err.Error() != want {
			t.Errorf("%s returned %v, want %q", call, err, want)
		}
	}
}

func TestAVaultNamedByIdentityIsWorkedAsTheVaultShown(t *testing.T) {
	other := vaulttest.NewVault(t, map[string]string{"Baikal.md": "# Baikal\n"})
	access, current := diskVault(t, map[string]string{"samples/A.md": "body"}, diskHooks{
		find: func(id domain.VaultID) (domain.Vault, error) {
			if id == other.ID {
				return other, nil
			}
			return domain.Vault{}, fs.ErrNotExist
		},
	})

	linked, err := access.Switch.With(other.ID)
	if err != nil {
		t.Fatal(err)
	}
	got, isShowing := linked.Switch.GetVault()
	_, _, readErr := linked.Files.Read(t.Context(), "Baikal.md")
	_, _, notThere := linked.Files.Read(t.Context(), "samples/A.md")
	_, unknown := access.Switch.With("nobody")

	if !isShowing || got.ID != other.ID || readErr != nil || !errors.Is(notThere, fs.ErrNotExist) {
		t.Errorf("the linked vault was %+v (%v), read %v and %v", got, isShowing, readErr, notThere)
	}
	if !errors.Is(unknown, fs.ErrNotExist) {
		t.Errorf("a vault nobody holds was %v", unknown)
	}
	if now, _ := access.Switch.GetVault(); now.ID != current.ID {
		t.Errorf("the vault current changed to %v", now.ID)
	}
}

func TestWriteFile_IndexFailureReturnsErrIndexOutdated(t *testing.T) {
	refused := errors.New("the index is closed")
	writeCount := 0
	access, v := diskVault(t, map[string]string{"samples/A.md": "body"}, diskHooks{
		onWrite: func(domain.VaultID) { writeCount++ },
		index:   func(context.Context, domain.Vault, []string) error { return refused },
	})
	_, pos, err := access.Files.Read(t.Context(), "samples/A.md")
	if err != nil {
		t.Fatal(err)
	}

	written, writeErr := access.Writer.WriteFile(t.Context(), "samples/A.md", []byte("mine"), pos)
	createErr := access.Writer.CreateFile(t.Context(), "samples/B.md", []byte("b"))

	for _, err := range []error{writeErr, createErr} {
		if !errors.Is(err, edit.ErrIndexOutdated) || !errors.Is(err, refused) {
			t.Errorf("a file written and not indexed returned %v, want edit.ErrIndexOutdated", err)
		}
	}
	if written.Size != 4 || writeCount != 2 {
		t.Errorf("the write returned %+v and notified %d times", written, writeCount)
	}
	for path, want := range map[string]string{"samples/A.md": "mine", "samples/B.md": "b"} {
		if got, err := os.ReadFile(filepath.Join(v.Path, filepath.FromSlash(path))); err != nil || string(got) != want {
			t.Errorf("%s holds %q (%v), want %q", path, got, err, want)
		}
	}
}

func TestAWriteToANamedVaultReportsTheIdentityOfThatVault(t *testing.T) {
	other := vaulttest.NewVault(t, nil)
	var wakes []domain.VaultID
	access, shown := diskVault(t, nil, diskHooks{
		find:    func(domain.VaultID) (domain.Vault, error) { return other, nil },
		onWrite: func(id domain.VaultID) { wakes = append(wakes, id) },
	})
	linked, err := access.Switch.With(other.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := linked.Writer.CreateFile(t.Context(), "Other.md", []byte("# Other")); err != nil {
		t.Fatal(err)
	}

	if err := access.Writer.CreateFile(t.Context(), "Here.md", []byte("# Here")); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(wakes, []domain.VaultID{other.ID, shown.ID}) {
		t.Errorf("writes reported vaults %v, want %s then %s", wakes, other.ID, shown.ID)
	}
}
