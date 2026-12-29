package hosttext_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hosttext"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/textfake"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/textstore"
	"github.com/jiva-studio/numen/libs/core/kernel/port/textport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion/textversiontest"
)

const (
	mapsPath  = "library/maps.pdf"
	pdfReader = "org.numen.readers-pdf"
)

func getMapsContent() []byte { return []byte("%PDF maps of the coast") }

func getMapsTime() time.Time { return time.Date(2026, 5, 4, 10, 0, 0, 987654321, time.UTC) }

// openFailure fails to open every vault, and records the vaults it received open requests for.
type openFailure struct {
	opened *[]domain.VaultID
}

func (o openFailure) Open(v domain.Vault) (vaultport.VaultReader, error) {
	*o.opened = append(*o.opened, v.ID)
	return nil, errors.New("vault is gone")
}

// mapsVault has the maps PDF, and counts the times it is opened or read whole.
type mapsVault struct {
	opens int
}

func (m *mapsVault) Open(domain.Vault) (vaultport.VaultReader, error) {
	return mapsReader{vault: m}, nil
}

type mapsReader struct {
	vaultport.VaultReader
	vault *mapsVault
}

func (r mapsReader) StatFile(_ context.Context, path string) (domain.FileStat, error) {
	if path != mapsPath {
		return domain.FileStat{}, fs.ErrNotExist
	}
	return domain.FileStat{Path: path, Kind: domain.KindFile, Size: int64(len(getMapsContent())), ModTime: getMapsTime(), FileID: 31}, nil
}

func (r mapsReader) Open(_ context.Context, path string) (io.ReadSeekCloser, error) {
	if path != mapsPath {
		return nil, fs.ErrNotExist
	}
	r.vault.opens++
	return memoryFile{bytes.NewReader(getMapsContent())}, nil
}

func (r mapsReader) Read(_ context.Context, path string) ([]byte, error) {
	if path != mapsPath {
		return nil, fs.ErrNotExist
	}
	r.vault.opens++
	return getMapsContent(), nil
}

type memoryFile struct{ *bytes.Reader }

func (memoryFile) Close() error { return nil }

// failingHashes is stores whose content hashes fail to be found or saved.
type failingHashes struct {
	textversion.VersionStores
	findFailure error
	saveFailure error
}

func (s failingHashes) OpenContentHashes(v domain.Vault) (textport.ContentHashes, error) {
	inner, err := s.VersionStores.OpenContentHashes(v)
	return hashes{ContentHashes: inner, failing: s}, err
}

type hashes struct {
	textport.ContentHashes
	failing failingHashes
}

func (h hashes) FindContentHash(ctx context.Context, path string) (text.ContentHash, bool, error) {
	if h.failing.findFailure != nil {
		return text.ContentHash{}, false, h.failing.findFailure
	}
	return h.ContentHashes.FindContentHash(ctx, path)
}

func (h hashes) SaveContentHash(ctx context.Context, record text.ContentHash) error {
	if h.failing.saveFailure != nil {
		return h.failing.saveFailure
	}
	return h.ContentHashes.SaveContentHash(ctx, record)
}

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

func newTexts(files textversion.TextFileStores, readers vaultport.VaultReaders, stores textversion.VersionStores) hosttext.Texts {
	clock := fixedClock{now: getMapsTime().Add(time.Hour)}
	versions := textversiontest.NewTextVersions(stores, files, textfake.Plugins{pdfReader}, readers, clock)
	return hosttext.NewTexts(versions.Versions, versions.Texts)
}

// putMaps puts the text of the maps, and records the maps as a scan does.
func putMaps(t *testing.T, readers vaultport.VaultReaders) *textstore.Stores {
	t.Helper()
	stores := textstore.Open(t, "v1")
	if _, err := newTexts(stores.Files, readers, stores.Versions).PutVersion(t.Context(), stores.Vault, pdfReader, plugin.TextPut{
		Path: mapsPath, Key: "pages", Kind: "page-text", InputHash: domain.HashContent(getMapsContent()),
		Segments: []domain.TextSegment{{Text: "The coast from north to south."}},
	}); err != nil {
		t.Fatal(err)
	}
	stores.SaveSource(t, domain.Source{FileStat: domain.FileStat{Path: mapsPath, Size: int64(len(getMapsContent())), ModTime: getMapsTime()}})
	return stores
}

func TestListVersionsReturnsTheReaderFailure(t *testing.T) {
	var opened []domain.VaultID
	stores := textstore.Open(t, "v1")
	texts := newTexts(stores.Files, openFailure{opened: &opened}, stores.Versions)
	if _, err := texts.ListVersions(t.Context(), stores.Vault, "talk.mp3"); err == nil || errors.Is(err, text.ErrNoText) {
		t.Fatalf("got %v, want the reader's failure", err)
	}
}

func TestListVersionsReadsTheVaultItIsGiven(t *testing.T) {
	var opened []domain.VaultID
	stores := textstore.Open(t, "v1")
	texts := newTexts(stores.Files, openFailure{opened: &opened}, stores.Versions)
	if _, err := texts.ListVersions(t.Context(), domain.Vault{ID: "v2"}, "talk.mp3"); err == nil {
		t.Error("expected the reader's failure")
	}
	if len(opened) != 1 || opened[0] != "v2" {
		t.Errorf("opened %v, want v2", opened)
	}
}

// library_read lists the versions of a book on every call; an unchanged book is
// opened for its hash once.
func TestListingTheVersionsOfAnUnchangedPDFTwiceOpensItOnce(t *testing.T) {
	stores := putMaps(t, &mapsVault{})
	files := &mapsVault{}
	texts := newTexts(stores.Files, files, stores.Versions)

	for i := range 2 {
		listing, err := texts.ListVersions(t.Context(), stores.Vault, mapsPath)
		if err != nil || len(listing.Versions) != 1 || listing.Live != listing.Versions[0].GetID() {
			t.Fatalf("listing %d is %+v (%v), want the one version live", i+1, listing, err)
		}
	}
	if files.opens != 1 {
		t.Fatalf("the PDF was opened or read %d times over two listings, want once", files.opens)
	}
}

func assertLive(t *testing.T, listing plugin.TextVersionList, err error) {
	t.Helper()
	if err != nil || len(listing.Versions) != 1 || listing.Live != listing.Versions[0].GetID() {
		t.Fatalf("the listing is %+v (%v), want the one version live", listing, err)
	}
}

// The recorded hash is a cache: a hash that cannot be recorded still decides the live version.
func TestListVersionsListsLiveVersionWhenHashCannotBeRecorded(t *testing.T) {
	stores := putMaps(t, &mapsVault{})
	texts := newTexts(stores.Files, &mapsVault{}, failingHashes{VersionStores: stores.Versions, saveFailure: errors.New("database is locked")})

	listing, err := texts.ListVersions(t.Context(), stores.Vault, mapsPath)
	assertLive(t, listing, err)
}

func TestListVersionsReturnsAFailureOfTheIndexAsItIs(t *testing.T) {
	failure := errors.New("database is locked")
	stores := putMaps(t, &mapsVault{})
	texts := newTexts(stores.Files, &mapsVault{}, failingHashes{VersionStores: stores.Versions, findFailure: failure})

	_, err := texts.ListVersions(t.Context(), stores.Vault, mapsPath)
	if !errors.Is(err, failure) || errors.Is(err, text.ErrNoText) {
		t.Fatalf("got %v, want the index's failure, not ErrNoText", err)
	}
}

// dirReaders opens every vault on the folder, read by the filesystem reader with the options.
type dirReaders struct {
	root string
	opts vaultconfig.Options
}

func (d dirReaders) Open(domain.Vault) (vaultport.VaultReader, error) {
	return vaultreader.Open(d.root, d.opts)
}

// A file of a folder the vault ignores has no index row; its versions still have a live one.
func TestListVersionsOfAPDFInAnIgnoredFolderListsItsLiveVersion(t *testing.T) {
	root := vaulttest.CopyVault(t)
	target := filepath.Join(root, filepath.FromSlash(mapsPath))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, getMapsContent(), 0o600); err != nil {
		t.Fatal(err)
	}
	readers := dirReaders{root: root, opts: vaultconfig.Options{Ignore: []string{"library/"}}}
	stores := putMaps(t, readers)

	listing, err := newTexts(stores.Files, readers, stores.Versions).ListVersions(t.Context(), stores.Vault, mapsPath)
	assertLive(t, listing, err)
}
