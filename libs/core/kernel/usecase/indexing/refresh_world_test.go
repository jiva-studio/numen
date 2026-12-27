package indexing_test

import (
	"context"
	"errors"
	"io/fs"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/port/sourceport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

var (
	errMemory = errors.New("the memory vault failed")
)

func getMemBase() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) }

func getMemVault() domain.Vault { return domain.Vault{ID: "memory", Name: "memory", Path: "/memory"} }

// memFile is one path of a vault held in memory: what a stat answers, what a
// read answers, and the failures either gives instead.
type memFile struct {
	fp      domain.FileStat
	content []byte
	statErr error
	readErr error
}

type sourceRemoval struct {
	kind  domain.SourceKind
	paths []string
}

// memWorld is a vault, the index rows of its sources and the clock, all in
// memory. A note saved into it is what the index answers for that path
// afterwards.
type memWorld struct {
	files map[string]*memFile
	item  map[string][]domain.FileStat
	clock func() time.Time

	openErr      error
	registerErr  error
	queriesErr   error
	removeErr    error
	sourcesErr   error
	saveFailures int
	afterRead    func()

	opens          int
	registers      int
	saves          [][]string
	removedNotes   [][]string
	removedSources []sourceRemoval
}

func newMemWorld() *memWorld {
	w := &memWorld{files: map[string]*memFile{}, item: map[string][]domain.FileStat{}}
	w.clock = getMemBase
	return w
}

func (w *memWorld) setNow(pos time.Time) { w.clock = func() time.Time { return pos } }

func (w *memWorld) addNote(path, content string, mtime time.Time) *memFile {
	f := &memFile{
		fp:      domain.FileStat{Path: path, Kind: domain.KindNote, Size: int64(len(content)), ModTime: mtime},
		content: []byte(content),
	}
	w.files[path] = f
	return f
}

func (w *memWorld) index(path string) {
	w.item[path] = []domain.FileStat{w.files[path].fp}
}

// memClock reads the clock function of a memWorld.
type memClock struct{ w *memWorld }

func (c memClock) Now() time.Time { return c.w.clock() }

func (w *memWorld) refresh() indexing.Refresh {
	return indexing.NewRefreshFrom(indexing.RefreshDeps{
		Readers: memReaders{w}, Vaults: memRows{w}, Notes: memNotes{w},
		Queries: memQueries{w: w}, Sources: memSources{w: w}, Now: memClock{w},
		Ledger: indexing.NewLedger(),
	})

}

func (w *memWorld) savedPaths() []string {
	var out []string
	for _, group := range w.saves {
		out = append(out, group...)
	}
	return out
}

type memReaders struct{ w *memWorld }

func (r memReaders) Open(domain.Vault) (vaultport.VaultReader, error) {
	r.w.opens++
	if r.w.openErr != nil {
		return nil, r.w.openErr
	}
	return memReader{w: r.w}, nil
}

type memReader struct {
	vaultport.VaultReader
	w *memWorld
}

func (r memReader) StatFile(_ context.Context, path string) (domain.FileStat, error) {
	f, ok := r.w.files[path]
	if !ok {
		return domain.FileStat{}, fs.ErrNotExist
	}
	if f.statErr != nil {
		return domain.FileStat{}, f.statErr
	}
	return f.fp, nil
}

func (r memReader) Read(_ context.Context, path string) ([]byte, error) {
	f, ok := r.w.files[path]
	if !ok {
		return nil, fs.ErrNotExist
	}
	if f.readErr != nil {
		return nil, f.readErr
	}
	if r.w.afterRead != nil {
		r.w.afterRead()
	}
	return append([]byte(nil), f.content...), nil
}

type memRows struct{ w *memWorld }

func (r memRows) Register(context.Context, domain.VaultID) error {
	r.w.registers++
	return r.w.registerErr
}

func (r memRows) Unregister(context.Context, domain.VaultID) error { return nil }

type memNotes struct{ w *memWorld }

func (n memNotes) Save(_ context.Context, _ domain.VaultID, notes []domain.NoteChunks) error {
	if n.w.saveFailures > 0 {
		n.w.saveFailures--
		return errMemory
	}
	var paths []string
	for _, note := range notes {
		paths = append(paths, note.Note.FileStat.Path)
		n.w.item[note.Note.FileStat.Path] = []domain.FileStat{note.Note.FileStat}
	}
	n.w.saves = append(n.w.saves, paths)
	return nil
}

func (n memNotes) Remove(_ context.Context, _ domain.VaultID, paths []string) error {
	if n.w.removeErr != nil {
		return n.w.removeErr
	}
	n.w.removedNotes = append(n.w.removedNotes, append([]string(nil), paths...))
	return nil
}

type memQueries struct {
	indexing.RemovalLookup
	w *memWorld
}

func (q memQueries) GetSourcesUnder(_ context.Context, _ domain.VaultID, path string) ([]domain.FileStat, error) {
	if q.w.queriesErr != nil {
		return nil, q.w.queriesErr
	}
	return q.w.item[path], nil
}

func (q memQueries) GetMoveKeys(_ context.Context, _ domain.VaultID, paths []string) ([]source.FileKey, error) {
	if q.w.queriesErr != nil {
		return nil, q.w.queriesErr
	}
	var out []source.FileKey
	for _, path := range paths {
		for _, one := range q.w.item[path] {
			if one.Path == path {
				out = append(out, source.FileKey{Path: path, Kind: one.Kind, Size: one.Size})
			}
		}
	}
	return out, nil
}

type memSources struct {
	sourceport.SourceRepository
	w *memWorld
}

func (s memSources) RemoveSources(_ context.Context, _ domain.VaultID, kind domain.SourceKind, paths []string) error {
	if s.w.sourcesErr != nil {
		return s.w.sourcesErr
	}
	s.w.removedSources = append(s.w.removedSources, sourceRemoval{kind: kind, paths: paths})
	return nil
}

func execute(t *testing.T, refresh indexing.Refresh, paths ...string) indexing.RefreshResult {
	t.Helper()
	res, err := refresh.Execute(t.Context(), getMemVault(), paths)
	if err != nil {
		t.Fatal(err)
	}
	return res
}
