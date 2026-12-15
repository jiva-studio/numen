package vaultabsent_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vaultabsent"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

// vaultReaders opens one reader, or fails with err.
type vaultReaders struct {
	reader vaultport.VaultReader
	err    error
}

func (r vaultReaders) Open(domain.Vault) (vaultport.VaultReader, error) { return r.reader, r.err }

// unreadableVault is a vault whose disk fails every read.
type unreadableVault struct {
	vaultport.VaultReader
	err error
}

func (u unreadableVault) WalkFiles(context.Context, func(domain.FileStat) error) error { return u.err }

func (u unreadableVault) List(context.Context, string) ([]domain.Entry, error) { return nil, u.err }

func (u unreadableVault) Read(context.Context, string) ([]byte, error) { return nil, u.err }

func (u unreadableVault) StatFile(context.Context, string) (domain.FileStat, error) {
	return domain.FileStat{}, u.err
}

// unreadableRegistry is a registry of absent files that cannot be read.
type unreadableRegistry struct {
	vaultport.AbsentFiles
	err error
}

func (u unreadableRegistry) ListAbsentFiles(context.Context, domain.Vault) ([]vault.AbsentFile, error) {
	return nil, u.err
}

func (u unreadableRegistry) GetAbsentFile(context.Context, domain.Vault, string) (vault.AbsentFile, bool, error) {
	return vault.AbsentFile{}, false, u.err
}

func getPhone(t *testing.T, notes map[string]string) domain.Vault {
	t.Helper()
	return domain.Vault{ID: "01VAULT0000000000000000000", Path: vaulttest.CreateVault(t, notes, nil)}
}

func openRegistry(t *testing.T, v domain.Vault, absent ...vault.AbsentFile) vaultport.AbsentFiles {
	t.Helper()
	db, err := index.Open(t.Context(), indexfile.GetPath(t), index.DisableSync())
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)
	if err := db.Vaults().AbsentFiles().PutAbsentFiles(t.Context(), v, absent); err != nil {
		t.Fatal(err)
	}
	return db.Vaults().AbsentFiles()
}

func openOver(t *testing.T, inner vaultport.VaultReaders, registry vaultport.AbsentFiles, v domain.Vault) vaultport.VaultReader {
	t.Helper()
	reader, err := vaultabsent.NewReaders(inner, registry).Open(v)
	if err != nil {
		t.Fatal(err)
	}
	return reader
}

func TestAVaultThatCannotBeReadReturnsItsError(t *testing.T) {
	v := getPhone(t, nil)
	diskFailed := errors.New("the disk failed")
	reader := openOver(t, vaultReaders{reader: unreadableVault{err: diskFailed}}, openRegistry(t, v, getGuide()), v)

	if err := reader.WalkFiles(t.Context(), func(domain.FileStat) error { return nil }); !errors.Is(err, diskFailed) {
		t.Errorf("WalkFiles() = %v, want %v", err, diskFailed)
	}
	if _, err := reader.List(t.Context(), "Books"); !errors.Is(err, diskFailed) {
		t.Errorf("List() = %v, want %v", err, diskFailed)
	}
	if _, err := reader.Read(t.Context(), guidePath); !errors.Is(err, diskFailed) {
		t.Errorf("Read() = %v, want %v", err, diskFailed)
	}
	if _, err := reader.StatFile(t.Context(), guidePath); !errors.Is(err, diskFailed) {
		t.Errorf("StatFile() = %v, want %v", err, diskFailed)
	}
}

func TestARegistryThatCannotBeReadReturnsItsError(t *testing.T) {
	v := getPhone(t, map[string]string{"Shopping list.md": "milk"})
	locked := errors.New("the index is locked")
	reader := openOver(t, vaultreader.Readers{Options: vaultconfig.Options{}}, unreadableRegistry{err: locked}, v)

	if err := reader.WalkFiles(t.Context(), func(domain.FileStat) error { return nil }); !errors.Is(err, locked) {
		t.Errorf("WalkFiles() = %v, want %v", err, locked)
	}
	if _, err := reader.List(t.Context(), ""); !errors.Is(err, locked) {
		t.Errorf("List() = %v, want %v", err, locked)
	}
	if _, err := reader.StatFile(t.Context(), guidePath); !errors.Is(err, locked) {
		t.Errorf("StatFile() = %v, want %v", err, locked)
	}
	if _, err := reader.Read(t.Context(), guidePath); !errors.Is(err, locked) {
		t.Errorf("Read() = %v, want %v", err, locked)
	}
}

func TestWalkFilesReturnsTheErrorOfTheCallbackForAnAbsentFile(t *testing.T) {
	stop := errors.New("stop the walk")
	reader := openPhone(t, map[string]string{"Shopping list.md": "milk"}, getGuide())

	err := reader.WalkFiles(t.Context(), func(stat domain.FileStat) error {
		if stat.IsAbsent {
			return stop
		}
		return nil
	})

	if !errors.Is(err, stop) {
		t.Fatalf("WalkFiles() = %v, want %v", err, stop)
	}
}

func TestReadOfAPathWithNothingReturnsNotExist(t *testing.T) {
	if _, err := openPhone(t, nil, getGuide()).Read(t.Context(), "Books/None.pdf"); !errors.Is(err, edit.ErrNotExist) {
		t.Fatalf("Read() = %v, want %v", err, edit.ErrNotExist)
	}
}

func TestAnAbsentMarkdownFileIsANote(t *testing.T) {
	plan := getGuide()
	plan.Path = "Notes/Plan.md"

	got := walk(t, openPhone(t, nil, plan))

	if got[plan.Path].Kind != domain.KindNote || !got[plan.Path].IsAbsent {
		t.Fatalf("got %+v, want an absent note", got[plan.Path])
	}
}

func listNames(t *testing.T, reader vaultport.VaultReader, folder string) []string {
	t.Helper()
	entries, err := reader.List(t.Context(), folder)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name)
	}
	return names
}

func TestListSortsFoldersFirstAndNamesWithoutCase(t *testing.T) {
	absent := []vault.AbsentFile{getGuide(), getGuide(), getGuide(), getGuide()}
	absent[0].Path, absent[1].Path, absent[2].Path, absent[3].Path = "Beta.pdf", "Zoo/a.pdf", "Zoo/b.pdf", "alpha.pdf"

	names := listNames(t, openPhone(t, map[string]string{"cards.md": "deck"}, absent...), "")

	if want := []string{"Zoo", "alpha.pdf", "Beta.pdf", "cards.md"}; !slices.Equal(names, want) {
		t.Fatalf("names = %v, want %v", names, want)
	}
}

func TestListOfAFolderListsOnlyTheAbsentFilesInsideIt(t *testing.T) {
	atlas := getGuide()
	atlas.Path = "Atlas.pdf"

	names := listNames(t, openPhone(t, nil, atlas, getGuide()), "Books")

	if want := []string{"Guide.pdf"}; !slices.Equal(names, want) {
		t.Fatalf("names = %v, want %v", names, want)
	}
}

func TestOpenReturnsTheErrorOfAVaultThatCannotBeOpened(t *testing.T) {
	v := getPhone(t, nil)
	missing := errors.New("the vault folder is missing")

	reader, err := vaultabsent.NewReaders(vaultReaders{err: missing}, openRegistry(t, v)).Open(v)

	if !errors.Is(err, missing) || reader != nil {
		t.Fatalf("Open() = (%v, %v), want no reader and %v", reader, err, missing)
	}
}

func TestWrapShowsTheAbsentFilesOnlyWhereThereIsARegistry(t *testing.T) {
	v := getPhone(t, nil)
	inner := vaultReaders{reader: unreadableVault{err: edit.ErrNotExist}}

	if wrapped := vaultabsent.Wrap(inner, nil, nil); wrapped != vaultport.VaultReaders(inner) {
		t.Errorf("Wrap without a registry = %+v, want the inner readers", wrapped)
	}
	reader, err := vaultabsent.Wrap(vaultreader.Readers{Options: vaultconfig.Options{}}, openRegistry(t, v, getGuide()), nil).Open(v)
	if err != nil {
		t.Fatal(err)
	}
	if got := walk(t, reader); !got[guidePath].IsAbsent {
		t.Errorf("walk = %+v, want the absent guide", got)
	}
}

func isServedByAll(string) bool { return true }

func TestStatFileWithEveryProviderServingFindsOnlyTheListedFiles(t *testing.T) {
	reader := openPhoneServing(t, isServedByAll, nil, getGuide())

	stat, err := reader.StatFile(t.Context(), guidePath)
	if err != nil || stat.Size != getGuide().Size || !stat.IsAbsent {
		t.Errorf("StatFile of the guide = (%+v, %v), want the absent guide", stat, err)
	}
	if _, err := reader.StatFile(t.Context(), "Books/None.pdf"); !errors.Is(err, edit.ErrNotExist) {
		t.Errorf("StatFile of a path with nothing = %v, want %v", err, edit.ErrNotExist)
	}
}

func TestWalkFilesListsTheAbsentFilesAfterADownloadedOne(t *testing.T) {
	atlas := getGuide()
	atlas.Path = "Books/Zeta.pdf"

	got := walk(t, openPhone(t, map[string]string{guidePath: "bytes"}, getGuide(), atlas))

	if len(got) != 2 || got[guidePath].IsAbsent || !got[atlas.Path].IsAbsent {
		t.Fatalf("got %+v, want the downloaded guide and the absent Zeta", got)
	}
}

func TestARegistryThatCannotBeReadReturnsItsErrorWhereProvidersAreChecked(t *testing.T) {
	v := getPhone(t, map[string]string{"Shopping list.md": "milk"})
	locked := errors.New("the index is locked")
	readers := vaultabsent.NewReaders(vaultreader.Readers{Options: vaultconfig.Options{}}, unreadableRegistry{err: locked}).WithServing(isServedByAll)
	reader, err := readers.Open(v)
	if err != nil {
		t.Fatal(err)
	}

	if err := reader.WalkFiles(t.Context(), func(domain.FileStat) error { return nil }); !errors.Is(err, locked) {
		t.Errorf("WalkFiles() = %v, want %v", err, locked)
	}
	if _, err := reader.StatFile(t.Context(), guidePath); !errors.Is(err, locked) {
		t.Errorf("StatFile() = %v, want %v", err, locked)
	}
}

func TestListOfAFolderNamedWithSlashesListsItsAbsentFiles(t *testing.T) {
	names := listNames(t, openPhone(t, map[string]string{"Books/Atlas.md": "maps"}, getGuide()), "Books/")

	if want := []string{"Atlas.md", "Guide.pdf"}; !slices.Equal(names, want) {
		t.Fatalf("names = %v, want %v", names, want)
	}
}
