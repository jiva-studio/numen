package textversion_test

import (
	"context"
	"errors"
	"io"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	textdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/port/textport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion/textversiontest"
)

// errBroken is the failure of a store or of the vault that a test breaks.
var errBroken = errors.New("the disk is unreadable")

// faults is the operations of the stores and the vault that fail with errBroken. An operation is failed
// for every path, or for one path as "<operation> <path>".
type faults struct {
	mu      sync.Mutex
	failing map[string]bool
}

func (f *faults) fail(operations ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failing == nil {
		f.failing = map[string]bool{}
	}
	for _, one := range operations {
		f.failing[one] = true
	}
}

func (f *faults) clear() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failing = nil
}

func (f *faults) check(operation string, path ...string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failing[operation] {
		return errBroken
	}
	for _, one := range path {
		if f.failing[operation+" "+one] {
			return errBroken
		}
	}
	return nil
}

// faultyStores is the version stores of memoryVersions with the faults.
type faultyStores struct {
	store  *memoryVersions
	faults *faults
}

func (s faultyStores) getRepo(v domain.Vault) faultyRepo {
	return faultyRepo{repo: memoryRepo{store: s.store, vault: v.ID}, faults: s.faults}
}

func (s faultyStores) OpenVersionReader(v domain.Vault) (textport.VersionReader, error) {
	if err := s.faults.check("open reader"); err != nil {
		return nil, err
	}
	return s.getRepo(v), nil
}

func (s faultyStores) OpenVersionWriter(v domain.Vault) (textport.VersionWriter, error) {
	if err := s.faults.check("open writer"); err != nil {
		return nil, err
	}
	return s.getRepo(v), nil
}

func (s faultyStores) OpenContentHashes(v domain.Vault) (textport.ContentHashes, error) {
	if err := s.faults.check("open hashes"); err != nil {
		return nil, err
	}
	return s.getRepo(v), nil
}

type faultyRepo struct {
	repo   memoryRepo
	faults *faults
}

func (r faultyRepo) GetVersions(ctx context.Context, path string) ([]domain.TextVersion, error) {
	if err := r.faults.check("get versions", path); err != nil {
		return nil, err
	}
	return r.repo.GetVersions(ctx, path)
}

func (r faultyRepo) GetVersionsUnder(ctx context.Context, path string) ([]domain.TextVersion, error) {
	if err := r.faults.check("get versions under"); err != nil {
		return nil, err
	}
	return r.repo.GetVersionsUnder(ctx, path)
}

func (r faultyRepo) SaveVersion(ctx context.Context, version domain.TextVersion) error {
	if err := r.faults.check("save version"); err != nil {
		return err
	}
	return r.repo.SaveVersion(ctx, version)
}

func (r faultyRepo) RemoveVersion(ctx context.Context, path string, id domain.TextVersionID) error {
	if err := r.faults.check("remove version", path); err != nil {
		return err
	}
	return r.repo.RemoveVersion(ctx, path, id)
}

func (r faultyRepo) RemovePluginVersions(ctx context.Context, pluginID string) ([]domain.TextVersion, error) {
	if err := r.faults.check("remove plugin versions"); err != nil {
		return nil, err
	}
	return r.repo.RemovePluginVersions(ctx, pluginID)
}

func (r faultyRepo) FindContentHash(ctx context.Context, path string) (textdomain.ContentHash, bool, error) {
	if err := r.faults.check("find hash"); err != nil {
		return textdomain.ContentHash{}, false, err
	}
	return r.repo.FindContentHash(ctx, path)
}

func (r faultyRepo) SaveContentHash(ctx context.Context, record textdomain.ContentHash) error {
	if err := r.faults.check("save hash"); err != nil {
		return err
	}
	return r.repo.SaveContentHash(ctx, record)
}

// faultyFiles is the version files of memoryFiles with the faults.
type faultyFiles struct {
	files  *memoryFiles
	faults *faults
}

func (f faultyFiles) Open(domain.Vault) (textport.TextFiles, error) {
	if err := f.faults.check("open files"); err != nil {
		return nil, err
	}
	return f, nil
}

func (f faultyFiles) ReadTextFile(ctx context.Context, pluginID, name string) (textdomain.File, error) {
	if err := f.faults.check("read file"); err != nil {
		return textdomain.File{}, err
	}
	return f.files.ReadTextFile(ctx, pluginID, name)
}

func (f faultyFiles) WriteTextFile(ctx context.Context, pluginID, name string, segments []domain.TextSegment) (string, error) {
	if err := f.faults.check("write file"); err != nil {
		return "", err
	}
	return f.files.WriteTextFile(ctx, pluginID, name, segments)
}

func (f faultyFiles) DeleteTextFile(ctx context.Context, pluginID, name string) error {
	if err := f.faults.check("delete file", pluginID+"/"+name); err != nil {
		return err
	}
	return f.files.DeleteTextFile(ctx, pluginID, name)
}

type faultyReaders struct {
	readers vaultport.VaultReaders
	faults  *faults
}

func (r faultyReaders) Open(v domain.Vault) (vaultport.VaultReader, error) {
	if err := r.faults.check("open vault"); err != nil {
		return nil, err
	}
	inner, err := r.readers.Open(v)
	return faultyReader{VaultReader: inner, faults: r.faults}, err
}

type faultyReader struct {
	vaultport.VaultReader
	faults *faults
}

func (r faultyReader) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	if err := r.faults.check("stat", path); err != nil {
		return domain.FileStat{}, err
	}
	return r.VaultReader.StatFile(ctx, path)
}

func (r faultyReader) Read(ctx context.Context, path string) ([]byte, error) {
	if err := r.faults.check("read"); err != nil {
		return nil, err
	}
	return r.VaultReader.Read(ctx, path)
}

func (r faultyReader) Open(ctx context.Context, path string) (io.ReadSeekCloser, error) {
	if err := r.faults.check("open"); err != nil {
		return nil, err
	}
	file, err := r.VaultReader.Open(ctx, path)
	if err != nil {
		return nil, err
	}
	return faultyFile{ReadSeekCloser: file, faults: r.faults}, nil
}

type faultyFile struct {
	io.ReadSeekCloser
	faults *faults
}

func (f faultyFile) Read(p []byte) (int, error) {
	if err := f.faults.check("read stream"); err != nil {
		return 0, err
	}
	return f.ReadSeekCloser.Read(p)
}

func (f faultyFile) Close() error {
	if err := f.faults.check("close"); err != nil {
		return err
	}
	return f.ReadSeekCloser.Close()
}

func newFaultyScene(t *testing.T) (*scene, *faults) {
	t.Helper()
	s := newScene(t)
	broken := &faults{}
	readers := faultyReaders{readers: readCounter{fileReaders: s.files, reads: &s.reads}, faults: broken}
	versions := textversiontest.NewTextVersions(
		faultyStores{store: s.repo, faults: broken}, faultyFiles{files: s.folders, faults: broken}, s.plugins, readers, steppingClock(),
	)
	s.versions = versions
	versions.Changes.SetListener(s.listener)
	for _, p := range []*fakeProvider{s.reader, s.ocr, s.fixer} {
		p.versions = versions
	}
	return s, broken
}
