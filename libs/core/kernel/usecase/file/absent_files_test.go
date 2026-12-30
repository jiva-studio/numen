package file_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/absent"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vaultabsent"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const (
	guidePath    = "Books/Guide.pdf"
	guideContent = "the guide, page one"

	cloudProvider = "org.example.cloud"
)

// phone is a vault on disk with the registry and the readers of a phone.
type phone struct {
	vault   domain.Vault
	absent  vaultport.AbsentFiles
	lists   *absent.Repository
	readers vaultport.VaultReaders
}

func newPhone(t *testing.T, held map[string]string) phone {
	t.Helper()
	v := domain.Vault{ID: "01VAULT0000000000000000000", Path: vaulttest.CreateVault(t, held, nil)}
	db, err := index.Open(t.Context(), indexfile.GetPath(t), index.DisableSync())
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)
	return phone{
		vault: v, absent: db.Vaults().AbsentFiles(), lists: db.Vaults().AbsentFiles(),
		readers: vaultabsent.NewReaders(vaultreader.Readers{Options: vaultconfig.Options{}}, db.Vaults().AbsentFiles()),
	}
}

func getHash(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

func getGuideEntry(content string) vault.AbsentFile {
	return vault.AbsentFile{
		Path: guidePath, Size: int64(len(content)), Mtime: time.Date(2026, time.November, 20, 9, 30, 0, 0, time.UTC),
		Hash: getHash(content), Provider: cloudProvider,
	}
}

func (p phone) putEntry(t *testing.T, entry vault.AbsentFile) {
	t.Helper()
	if err := file.NewPutAbsentFiles(p.readers, p.absent, p.lists, nil).Execute(t.Context(), p.vault, cloudProvider, []vault.AbsentFile{entry}); err != nil {
		t.Fatal(err)
	}
}

func (p phone) getEntries(t *testing.T) []vault.AbsentFile {
	t.Helper()
	entries, err := p.absent.ListAbsentFiles(t.Context(), p.vault)
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func (p phone) hasBytes(path string) bool {
	_, err := os.Stat(filepath.Join(p.vault.Path, filepath.FromSlash(path)))
	return err == nil
}

func writeStoreFile(t *testing.T, content string) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "guide.part")
	if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestStoreAbsentFilesListsTheFileInTheRegistry(t *testing.T) {
	p := newPhone(t, nil)
	p.putEntry(t, getGuideEntry(guideContent))
	if got := p.getEntries(t); len(got) != 1 || got[0].Path != guidePath {
		t.Fatalf("got %+v, want the entry of %s", got, guidePath)
	}
}

func TestAnEmptyListTellsThatTheProviderListsFilesOfTheVault(t *testing.T) {
	p := newPhone(t, nil)

	if err := file.NewPutAbsentFiles(p.readers, p.absent, p.lists, nil).Execute(t.Context(), p.vault, cloudProvider, nil); err != nil {
		t.Fatal(err)
	}

	times, err := p.lists.ListCompleteTimes(t.Context(), p.vault)
	if at, isListing := times[cloudProvider]; err != nil || len(times) != 1 || !isListing || !at.IsZero() {
		t.Errorf("the lists are %v (%v), want one of %s without a time", times, err, cloudProvider)
	}
}

func TestStoreAbsentFilesReportsTheListingAfterItIsVisible(t *testing.T) {
	p := newPhone(t, nil)
	reader, err := p.readers.Open(p.vault)
	if err != nil {
		t.Fatal(err)
	}
	before, err := reader.List(t.Context(), "")
	if err != nil || len(before) != 0 {
		t.Fatalf("got %+v (%v), want the root to be empty before the listing", before, err)
	}
	reports := 0
	put := file.NewPutAbsentFiles(p.readers, p.absent, p.lists, func(ctx context.Context, v domain.Vault, paths []string) {
		reports++
		if v.ID != p.vault.ID || len(paths) != 1 || paths[0] != guidePath {
			t.Errorf("reported vault %s and paths %v, want %s and %s", v.ID, paths, p.vault.ID, guidePath)
		}
		root, err := reader.List(ctx, "")
		if err != nil || len(root) != 1 || root[0].Path != "Books" || !root[0].IsFolder {
			t.Errorf("got %+v (%v), want the folder visible when the change is reported", root, err)
		}
		books, err := reader.List(ctx, "Books")
		if err != nil || len(books) != 1 || books[0].Path != guidePath || !books[0].IsAbsent {
			t.Errorf("got %+v (%v), want the cloud file visible when the change is reported", books, err)
		}
	})
	if err := put.Execute(t.Context(), p.vault, cloudProvider, []vault.AbsentFile{getGuideEntry(guideContent)}); err != nil {
		t.Fatal(err)
	}
	if reports != 1 {
		t.Errorf("the window received %d changes, want 1", reports)
	}
	if p.hasBytes(guidePath) {
		t.Fatal("the listed file already has local bytes")
	}
}

func TestStoreAbsentFilesRefusesAPathWithAFileOfAnotherHash(t *testing.T) {
	p := newPhone(t, map[string]string{guidePath: "my own notes in a file"})
	err := file.NewPutAbsentFiles(p.readers, p.absent, p.lists, nil).Execute(t.Context(), p.vault, cloudProvider, []vault.AbsentFile{getGuideEntry(guideContent)})
	if !errors.Is(err, vault.ErrFilePresent) {
		t.Fatalf("got %v, want ErrFilePresent", err)
	}
	if got := p.getEntries(t); len(got) != 0 {
		t.Fatalf("got %+v, want no entry beside a file that differs", got)
	}
}

func TestStoreAbsentFilesAcceptsAPathWithTheSameContent(t *testing.T) {
	p := newPhone(t, map[string]string{guidePath: guideContent})
	p.putEntry(t, getGuideEntry(guideContent))
}

func TestFillFilePlacesTheBytesAndRemovesTheEntry(t *testing.T) {
	p := newPhone(t, nil)
	p.putEntry(t, getGuideEntry(guideContent))
	if err := p.newFill().Execute(t.Context(), p.vault, guidePath, writeStoreFile(t, guideContent)); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(p.vault.Path, "Books", "Guide.pdf"))
	if err != nil || string(got) != guideContent {
		t.Fatalf("got %q, %v, want the bytes of the store file", got, err)
	}
	if entries := p.getEntries(t); len(entries) != 0 {
		t.Fatalf("got %+v, want the entry removed once the file is held", entries)
	}
}

func TestFillFileWithOtherBytesPlacesNothing(t *testing.T) {
	p := newPhone(t, nil)
	p.putEntry(t, getGuideEntry(guideContent))
	err := p.newFill().Execute(t.Context(), p.vault, guidePath, writeStoreFile(t, "damaged bytes"))
	if !errors.Is(err, plugin.ErrHashMismatch) {
		t.Fatalf("got %v, want ErrHashMismatch", err)
	}
	if p.hasBytes(guidePath) {
		t.Fatal("a file is at the path after a mismatch")
	}
	if entries := p.getEntries(t); len(entries) != 1 {
		t.Fatalf("got %+v, want the entry kept", entries)
	}
}

func TestFillFileOfAPathWithoutAnEntryPlacesNothing(t *testing.T) {
	p := newPhone(t, nil)
	if err := p.newFill().Execute(t.Context(), p.vault, guidePath, writeStoreFile(t, guideContent)); err == nil {
		t.Fatal("got nil, want an error for a path that is not listed as absent")
	}
	if p.hasBytes(guidePath) {
		t.Fatal("a file is at a path nothing listed")
	}
}

func TestEvictFileDeletesTheBytesAndListsTheFile(t *testing.T) {
	p := newPhone(t, map[string]string{guidePath: guideContent})
	if err := p.newEvict().Execute(t.Context(), p.vault, guidePath, getHash(guideContent), cloudProvider); err != nil {
		t.Fatal(err)
	}
	if p.hasBytes(guidePath) {
		t.Fatal("the bytes are still on the disk")
	}
	entries := p.getEntries(t)
	if len(entries) != 1 || entries[0].Path != guidePath || entries[0].Hash != getHash(guideContent) || entries[0].Provider != cloudProvider {
		t.Fatalf("got %+v, want an entry of the file with its hash and the provider", entries)
	}
	if _, err := os.Stat(filepath.Join(p.vault.Path, vaultconfig.DefaultServiceDir, "trash")); err == nil {
		t.Fatal("an eviction made a trash folder")
	}
}

func TestEvictFileRefusesAFileWithChanges(t *testing.T) {
	p := newPhone(t, map[string]string{guidePath: guideContent + ", then my notes"})
	err := p.newEvict().Execute(t.Context(), p.vault, guidePath, getHash(guideContent), cloudProvider)
	if !errors.Is(err, vault.ErrChanged) {
		t.Fatalf("got %v, want ErrChanged", err)
	}
	if !p.hasBytes(guidePath) {
		t.Fatal("a file with changes lost its bytes")
	}
	if entries := p.getEntries(t); len(entries) != 0 {
		t.Fatalf("got %+v, want no entry for a file that was kept", entries)
	}
}

func TestEvictThenFillRestoresTheFile(t *testing.T) {
	p := newPhone(t, map[string]string{guidePath: guideContent})
	if err := p.newEvict().Execute(t.Context(), p.vault, guidePath, getHash(guideContent), cloudProvider); err != nil {
		t.Fatal(err)
	}
	if err := p.newFill().Execute(t.Context(), p.vault, guidePath, writeStoreFile(t, guideContent)); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(p.vault.Path, "Books", "Guide.pdf"))
	if err != nil || string(got) != guideContent {
		t.Fatalf("got %q, %v, want the file as it was", got, err)
	}
}

func (p phone) newFill() *file.FillFile {
	noIndex := func(context.Context, domain.Vault, []string) error { return nil }
	return file.NewFillFile(p.readers, p.absent, vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, filesystem.ImportedFiles{}, noIndex)
}

func (p phone) newEvict() *file.EvictFile {
	return file.NewEvictFile(p.readers, p.absent, vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()})
}

func TestCompleteAbsentFilesReportsTheVaultOnceItsTimeIsRecorded(t *testing.T) {
	db, err := index.Open(t.Context(), indexfile.GetPath(t), index.DisableSync())
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)
	times, v, at := db.Vaults().AbsentFiles(), domain.Vault{ID: "01VAULT0000000000000000000"}, testsupport.GetEpoch()
	var reported []domain.VaultID
	complete := file.NewCompleteAbsentFiles(times, func(ctx context.Context, v domain.Vault) {
		recorded, err := times.ListCompleteTimes(ctx, v)
		if err != nil || !recorded[cloudProvider].Equal(at) {
			t.Errorf("reported with the times %v (%v), want %v", recorded, err, at)
		}
		reported = append(reported, v.ID)
	})

	if err := complete.Execute(t.Context(), v, cloudProvider, at); err != nil {
		t.Fatal(err)
	}
	if len(reported) != 1 || reported[0] != v.ID {
		t.Errorf("reported %v, want the vault once", reported)
	}

	ended, cancel := context.WithCancel(t.Context())
	cancel()
	if err := complete.Execute(ended, v, cloudProvider, at); err == nil || len(reported) != 1 {
		t.Errorf("a time that was not recorded gave %v and the reports %v, want an error and no report", err, reported)
	}
}
