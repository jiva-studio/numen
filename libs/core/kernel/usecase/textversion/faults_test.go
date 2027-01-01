package textversion_test

import (
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	textdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/port/textport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion/textversiontest"
)

// errBroken is the failure of a store or of the vault that a test breaks.
var errBroken = errors.New("the disk is unreadable")

// faults is the operations of the stores and the vault that fail with errBroken. An operation is failed
// for every path, or for one path as "<operation> <path>".
type faults struct {
	mu               sync.Mutex
	failing          map[string]bool
	beforeReadRecord func(context.Context, string) error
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

// faultyStores is the version stores of the index with the faults.
type faultyStores struct {
	stores textversion.VersionStores
	faults *faults
}

func (s faultyStores) OpenVersionReader(v domain.Vault) (textport.VersionReader, error) {
	if err := s.faults.check("open reader"); err != nil {
		return nil, err
	}
	inner, err := s.stores.OpenVersionReader(v)
	return versionReader{VersionReader: inner, faults: s.faults}, err
}

func (s faultyStores) OpenVersionWriter(v domain.Vault) (textport.VersionWriter, error) {
	if err := s.faults.check("open writer"); err != nil {
		return nil, err
	}
	inner, err := s.stores.OpenVersionWriter(v)
	return versionWriter{VersionWriter: inner, faults: s.faults}, err
}

func (s faultyStores) OpenLostVersions(v domain.Vault) (textport.LostVersions, error) {
	if err := s.faults.check("open lost"); err != nil {
		return nil, err
	}
	inner, err := s.stores.OpenLostVersions(v)
	return lostVersions{LostVersions: inner, faults: s.faults}, err
}

func (s faultyStores) OpenContentHashes(v domain.Vault) (textport.ContentHashes, error) {
	if err := s.faults.check("open hashes"); err != nil {
		return nil, err
	}
	inner, err := s.stores.OpenContentHashes(v)
	return contentHashes{ContentHashes: inner, faults: s.faults}, err
}

type versionReader struct {
	textport.VersionReader
	faults *faults
}

func (r versionReader) ListContentVersions(ctx context.Context, hash string) ([]textdomain.Record, error) {
	if err := r.faults.check("get versions"); err != nil {
		return nil, err
	}
	return r.VersionReader.ListContentVersions(ctx, hash)
}

func (r versionReader) ListNoteVersions(ctx context.Context, path string) ([]textdomain.Record, error) {
	if err := r.faults.check("get versions", path); err != nil {
		return nil, err
	}
	return r.VersionReader.ListNoteVersions(ctx, path)
}

func (r versionReader) ListVersionsUnder(ctx context.Context, path string) ([]textdomain.Record, error) {
	if err := r.faults.check("get versions under"); err != nil {
		return nil, err
	}
	return r.VersionReader.ListVersionsUnder(ctx, path)
}

func (r versionReader) HasContentSize(ctx context.Context, size int64) (bool, error) {
	if err := r.faults.check("find size"); err != nil {
		return false, err
	}
	return r.VersionReader.HasContentSize(ctx, size)
}

func (r versionReader) ListRootPaths(ctx context.Context, roots []textdomain.Root) ([]string, error) {
	if err := r.faults.check("list paths"); err != nil {
		return nil, err
	}
	return r.VersionReader.ListRootPaths(ctx, roots)
}

type lostVersions struct {
	textport.LostVersions
	faults *faults
}

func (l lostVersions) ListVersionsWithoutFile(ctx context.Context) ([]textdomain.Record, error) {
	if err := l.faults.check("list lost"); err != nil {
		return nil, err
	}
	return l.LostVersions.ListVersionsWithoutFile(ctx)
}

func (l lostVersions) SetVersionLost(ctx context.Context, file string, lostTime time.Time) error {
	if err := l.faults.check("set lost"); err != nil {
		return err
	}
	return l.LostVersions.SetVersionLost(ctx, file, lostTime)
}

type versionWriter struct {
	textport.VersionWriter
	faults *faults
}

func (w versionWriter) SaveVersion(ctx context.Context, record textdomain.Record) error {
	if err := w.faults.check("save version"); err != nil {
		return err
	}
	return w.VersionWriter.SaveVersion(ctx, record)
}

func (w versionWriter) SetVersionPath(ctx context.Context, file, path string) error {
	if err := w.faults.check("set path"); err != nil {
		return err
	}
	return w.VersionWriter.SetVersionPath(ctx, file, path)
}

func (w versionWriter) RemoveVersion(ctx context.Context, file string) error {
	if err := w.faults.check("remove version", file); err != nil {
		return err
	}
	return w.VersionWriter.RemoveVersion(ctx, file)
}

type contentHashes struct {
	textport.ContentHashes
	faults *faults
}

func (h contentHashes) FindContentHash(ctx context.Context, path string) (textdomain.ContentHash, bool, error) {
	if err := h.faults.check("find hash"); err != nil {
		return textdomain.ContentHash{}, false, err
	}
	return h.ContentHashes.FindContentHash(ctx, path)
}

func (h contentHashes) SaveContentHash(ctx context.Context, record textdomain.ContentHash) error {
	if err := h.faults.check("save hash"); err != nil {
		return err
	}
	return h.ContentHashes.SaveContentHash(ctx, record)
}

type faultyFiles struct {
	stores textversion.TextFileStores
	faults *faults
}

func (f faultyFiles) Open(v domain.Vault) (textport.TextFiles, error) {
	if err := f.faults.check("open files"); err != nil {
		return nil, err
	}
	inner, err := f.stores.Open(v)
	return textFiles{TextFiles: inner, faults: f.faults}, err
}

type textFiles struct {
	textport.TextFiles
	faults *faults
}

func (f textFiles) ListTextFiles(ctx context.Context) ([]domain.FileStat, error) {
	if err := f.faults.check("list files"); err != nil {
		return nil, err
	}
	return f.TextFiles.ListTextFiles(ctx)
}

func (f textFiles) ReadTextRecord(ctx context.Context, name string) (textdomain.Record, error) {
	if err := f.faults.check("read record", name); err != nil {
		return textdomain.Record{}, err
	}
	if f.faults.beforeReadRecord != nil {
		if err := f.faults.beforeReadRecord(ctx, name); err != nil {
			return textdomain.Record{}, err
		}
	}
	return f.TextFiles.ReadTextRecord(ctx, name)
}

func (f textFiles) ReadTextFile(ctx context.Context, name string) (textdomain.File, error) {
	if err := f.faults.check("read file"); err != nil {
		return textdomain.File{}, err
	}
	return f.TextFiles.ReadTextFile(ctx, name)
}

func (f textFiles) WriteTextFile(ctx context.Context, record textdomain.Record, segments []domain.TextSegment) (string, error) {
	if err := f.faults.check("write file"); err != nil {
		return "", err
	}
	return f.TextFiles.WriteTextFile(ctx, record, segments)
}

func (f textFiles) DeleteTextFile(ctx context.Context, name string) error {
	if err := f.faults.check("delete file", name); err != nil {
		return err
	}
	return f.TextFiles.DeleteTextFile(ctx, name)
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

func (r faultyReader) WalkFiles(ctx context.Context, report func(domain.FileStat) error) error {
	if err := r.faults.check("walk"); err != nil {
		return err
	}
	return r.VaultReader.WalkFiles(ctx, report)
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
		faultyStores{stores: s.stores.Versions, faults: broken}, faultyFiles{stores: s.stores.Files, faults: broken}, s.plugins, readers, steppingClock(),
	)
	s.versions = versions
	versions.Changes.SetListener(s.listener)
	for _, p := range []*fakeProvider{s.reader, s.ocr, s.fixer} {
		p.versions = versions
	}
	return s, broken
}
