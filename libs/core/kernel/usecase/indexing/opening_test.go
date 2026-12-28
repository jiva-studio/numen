package indexing_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/note"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/version"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/textfake"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func getLeaf() map[string]string {
	return map[string]string{"Leaf.md": "---\ntitle: Leaf\n---\n\n# Leaf\n"}
}

func openIndexedVault(t *testing.T, notes map[string]string) (*scanIndex, domain.Vault) {
	t.Helper()
	return openIndex(t), vaulttest.NewVault(t, notes)
}

func newOpener(db *scanIndex, readers vaultport.VaultReaders, watcher indexing.VaultWatcher) *indexing.VaultOpener {
	files, writers := vaultreader.Readers{}, vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}
	orphans := textversion.NewTrashVersions(version.NewIndexVersions(db.Vaults().TextVersions()), &textfake.Folders{}, files, writers)
	buffered := &note.BufferedNoteRepository{NoteRepository: db.Notes().Repository()}
	refresh := indexing.NewRefreshFrom(indexing.RefreshDeps{
		Readers: files, Vaults: db.Vaults().Repository(), Notes: buffered,
		Queries: db.Chunks().Sources(), Sources: db.Chunks().Sources(), Now: testsupport.GetMachine(),
		Ledger: indexing.NewLedger(), Versions: orphans,
	})
	sweep := indexing.NewSweepVersions(files, db.Chunks().Sources(), orphans, ".trash")
	return indexing.ConfigureVaultOpener(watcher, scanner(readers, db), buffered, refresh, sweep, writers)
}

func getTitle(t *testing.T, db *scanIndex, v domain.Vault, path string) string {
	t.Helper()
	found, err := db.Notes().Queries().GetNotes(t.Context(), v.ID, []string{path})
	if err != nil {
		t.Fatal(err)
	}
	one, isIndexed := found[path]
	if !isIndexed {
		t.Fatalf("the index has no note at %s", path)
	}
	return one.Title
}

func TestRead_ReadsANoteSavedDuringTheWalkAgain(t *testing.T) {
	t.Parallel()
	db, v := openIndexedVault(t, getLeaf())
	opening := newOpener(db, vaultreader.Readers{}, newManualWatcher())
	open := opening.Begin(t.Context(), v, nil, nil)

	// Written through the refresh while the walk is running, as the window does when
	// the user saves.
	if _, err := open.Read(t.Context(), func() {
		rewrite(t, v, "Leaf.md", "---\ntitle: Renamed\n---\n\n# Renamed\n")
		if _, err := opening.GetRefresh().Execute(t.Context(), v, []string{"Leaf.md"}); err != nil {
			t.Error(err)
		}
	}); err != nil {
		t.Fatal(err)
	}

	if got := getTitle(t, db, v, "Leaf.md"); got != "Renamed" {
		t.Errorf("the index says %q", got)
	}
}

func TestRead_ReadsANoteSavedDuringASecondWalkAgain(t *testing.T) {
	t.Parallel()
	db, v := openIndexedVault(t, getLeaf())

	target := newGatedReaders()
	opening := newOpener(db, target, newManualWatcher())
	open := opening.Begin(t.Context(), v, nil, nil)

	// The first walk completes, and the second is held while it carries the
	// note's old bytes.
	target.release()
	if _, err := open.Read(t.Context(), nil); err != nil {
		t.Fatal(err)
	}

	// Changed on disk, so the second walk has the note to read again.
	rewrite(t, v, "Leaf.md", "---\ntitle: Middle\n---\n\n# Middle\n")
	target.forget()
	target.hold()

	walked := make(chan error, 1)
	go func() {
		_, err := open.Read(t.Context(), nil)
		walked <- err
	}()

	if path := <-target.begun; path != "Leaf.md" {
		t.Fatalf("the walk is reading %q", path)
	}
	rewrite(t, v, "Leaf.md", "---\ntitle: Renamed\n---\n\n# Renamed\n")
	if _, err := opening.GetRefresh().Execute(t.Context(), v, []string{"Leaf.md"}); err != nil {
		t.Fatal(err)
	}
	target.release()

	if err := <-walked; err != nil {
		t.Fatal(err)
	}
	if got := getTitle(t, db, v, "Leaf.md"); got != "Renamed" {
		t.Errorf("the index says %q after a second walk", got)
	}
}

func TestBegin_OpensAVaultThatCannotBeWatched(t *testing.T) {
	t.Parallel()
	db, v := openIndexedVault(t, getLeaf())
	open := newOpener(db, vaultreader.Readers{}, failingWatcher{}).Begin(t.Context(), v, nil, nil)

	if open.GetUnwatchedReason() == nil {
		t.Fatal("an unwatched vault has no reason")
	}
	if _, err := open.Read(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if got := getTitle(t, db, v, "Leaf.md"); got != "Leaf" {
		t.Errorf("the index says %q", got)
	}
}

func TestRun_RescansOnlyAfterTheFirstWalk(t *testing.T) {
	t.Parallel()
	db, v := openIndexedVault(t, getLeaf())

	watcher := newManualWatcher()
	readers := newStagedReaders()
	opening := newOpener(db, readers, watcher)

	changesCh := make(chan indexing.VaultChanges, 8)

	open := opening.Begin(t.Context(), v, func(m indexing.VaultChanges) { changesCh <- m }, nil)
	go open.Run(t.Context())

	walked := make(chan error, 1)
	go func() {
		_, err := open.Read(t.Context(), nil)
		walked <- err
	}()

	// The first walk holds the note's old bytes.
	if path := receiveFrom(t, readers.read, "the walk read nothing"); path != "Leaf.md" {
		t.Fatalf("the walk is reading %q", path)
	}
	rewrite(t, v, "Leaf.md", "---\ntitle: Renamed\n---\n\n# Renamed\n")

	// More changed at once than the watch could follow, which is answered by
	// reading the vault again.
	watcher.lostChan <- struct{}{}
	select {
	case m := <-changesCh:
		t.Fatalf("the vault was read again beside the first walk: %+v", m)
	case <-time.After(250 * time.Millisecond):
	}

	readers.release()
	if err := receiveFrom(t, walked, "the first walk did not finish"); err != nil {
		t.Fatal(err)
	}
	if m := receiveFrom(t, changesCh, "the vault was never read again"); !m.ShouldReload {
		t.Fatalf("reported %+v", m)
	}
	if got := getTitle(t, db, v, "Leaf.md"); got != "Renamed" {
		t.Errorf("the index says %q", got)
	}
}

func receiveFrom[T any](t *testing.T, from <-chan T, what string) T {
	t.Helper()
	select {
	case value := <-from:
		return value
	case <-time.After(10 * time.Second):
		t.Fatal(what)
		var zero T
		return zero
	}
}

func newStagedReaders() *staged {
	return &staged{
		VaultReaders: vaultreader.Readers{},
		read:         make(chan string, 1),
		first:        make(chan struct{}),
	}
}

type staged struct {
	vaultport.VaultReaders
	read  chan string
	first chan struct{}
	walks atomic.Int64
}

func (s *staged) release() { close(s.first) }

func (s *staged) Open(v domain.Vault) (vaultport.VaultReader, error) {
	reader, err := s.VaultReaders.Open(v)
	if err != nil {
		return nil, err
	}
	return stagedRead{VaultReader: reader, targetPath: s, isHolding: s.walks.Add(1) == 1}, nil
}

type stagedRead struct {
	vaultport.VaultReader
	targetPath *staged
	isHolding  bool
}

func (r stagedRead) Read(ctx context.Context, path string) ([]byte, error) {
	raw, err := r.VaultReader.Read(ctx, path)
	if !r.isHolding {
		return raw, err
	}
	select {
	case r.targetPath.read <- path:
	default:
	}
	select {
	case <-r.targetPath.first:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return raw, err
}

func newGatedReaders() *gate {
	return &gate{
		VaultReaders: vaultreader.Readers{},
		begun:        make(chan string, 1),
		until:        make(chan struct{}),
	}
}

type gate struct {
	vaultport.VaultReaders
	begun chan string

	mu    sync.Mutex
	until chan struct{}
}

func (g *gate) forget() {
	select {
	case <-g.begun:
	default:
	}
}

func (g *gate) hold() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.until = make(chan struct{})
}

func (g *gate) release() {
	g.mu.Lock()
	defer g.mu.Unlock()
	select {
	case <-g.until:
	default:
		close(g.until)
	}
}

func (g *gate) getWaitingChannel() chan struct{} {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.until
}

func (g *gate) Open(v domain.Vault) (vaultport.VaultReader, error) {
	reader, err := g.VaultReaders.Open(v)
	if err != nil {
		return nil, err
	}
	return gating{VaultReader: reader, targetPath: g}, nil
}

type gating struct {
	vaultport.VaultReader
	targetPath *gate
}

func (r gating) Read(ctx context.Context, path string) ([]byte, error) {
	raw, err := r.VaultReader.Read(ctx, path)
	select {
	case r.targetPath.begun <- path:
	default:
	}
	select {
	case <-r.targetPath.getWaitingChannel():
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return raw, err
}

// unopenable is readers on a machine that cannot open any vault.
type unopenable struct{ err error }

func (u unopenable) Open(domain.Vault) (vaultport.VaultReader, error) { return nil, u.err }

func TestRead_CountsTheNotesOfTheVault(t *testing.T) {
	t.Parallel()
	db, v := openIndexedVault(t, map[string]string{
		"One.md":     "---\ntitle: One\n---\n\n# One\n",
		"Two.md":     "---\ntitle: Two\n---\n\n# Two\n",
		"sub/Six.md": "---\ntitle: Six\n---\n\n# Six\n",
	})
	open := newOpener(db, vaultreader.Readers{}, newManualWatcher()).Begin(t.Context(), v, nil, nil)

	got, err := open.Read(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Notes != 3 {
		t.Errorf("the vault holds %d notes, the walk says %d", 3, got.Notes)
	}
}

func TestRead_ReturnsTheErrorOfAVaultThatCannotBeOpened(t *testing.T) {
	t.Parallel()
	db, v := openIndexedVault(t, getLeaf())
	broken := errors.New("the disk is gone")
	open := newOpener(db, unopenable{err: broken}, newManualWatcher()).Begin(t.Context(), v, nil, nil)

	got, err := open.Read(t.Context(), nil)
	if !errors.Is(err, broken) {
		t.Errorf("the walk said %v", err)
	}
	if got.Notes != 0 {
		t.Errorf("the walk read %d notes", got.Notes)
	}
}

func TestRun_ReturnsForAnUnwatchedVault(t *testing.T) {
	t.Parallel()
	db, v := openIndexedVault(t, getLeaf())
	open := newOpener(db, vaultreader.Readers{}, failingWatcher{}).Begin(t.Context(), v, nil, nil)

	isDone := make(chan struct{})
	go func() {
		open.Run(t.Context())
		close(isDone)
	}()
	receiveFrom(t, isDone, "running an unwatched vault went on")
}

func TestGetScan_RebuildsTheIndexWhenTheOpenerDoes(t *testing.T) {
	t.Parallel()
	db, _ := openIndexedVault(t, getLeaf())
	opening := newOpener(db, vaultreader.Readers{}, newManualWatcher())

	if opening.GetScan().ShouldRebuildIndex {
		t.Error("the walk rebuilds the index, and the opener did not say so")
	}
	opening.ShouldRebuild = true
	if !opening.GetScan().ShouldRebuildIndex {
		t.Error("the opener says to rebuild the index, and the walk does not")
	}
	opening.ShouldRebuild = false
	if opening.GetScan().ShouldRebuildIndex {
		t.Error("the walk rebuilds the index after the opener stopped saying so")
	}
}

func TestVaultOpener_ReportsFollowErrorsAndEnd(t *testing.T) {
	t.Parallel()
	db, v := openIndexedVault(t, getLeaf())
	watcher := newManualWatcher()
	opening := newOpener(db, vaultreader.Readers{}, watcher)
	received := make(chan error, 4)
	changesCh := make(chan indexing.VaultChanges, 4)

	open := opening.Begin(t.Context(), v, func(m indexing.VaultChanges) { changesCh <- m }, func(err error) { received <- err })
	go open.Run(t.Context())

	watcher.lostChan <- struct{}{}
	if err := receiveFrom(t, received, "the handler heard nothing"); err != nil {
		t.Errorf("the handler heard %v, where the vault was read again without trouble", err)
	}
	receiveFrom(t, changesCh, "the vault was not read again")
}

func TestGetRefresh_IndexesTheNamedNotes(t *testing.T) {
	t.Parallel()
	db, v := openIndexedVault(t, getLeaf())

	res, err := newOpener(db, vaultreader.Readers{}, newManualWatcher()).GetRefresh().Execute(t.Context(), v, []string{"Leaf.md"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Indexed) != 1 {
		t.Errorf("indexed %v", res.Indexed)
	}
	if got := getTitle(t, db, v, "Leaf.md"); got != "Leaf" {
		t.Errorf("the index says %q", got)
	}
}

func TestRead_CountsTheNotesOfACanceledWalk(t *testing.T) {
	t.Parallel()
	notes := map[string]string{}
	for _, name := range []string{"a", "b", "c", "d"} {
		notes[name+".md"] = "---\ntitle: " + name + "\n---\n\n# " + name + "\n"
	}
	db, v := openIndexedVault(t, notes)
	open := newOpener(db, vaultreader.Readers{}, newManualWatcher()).Begin(t.Context(), v, nil, nil)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()

	got, err := open.Read(ctx, func() { stop() })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("the walk said %v", err)
	}
	if got.Notes == 0 {
		t.Error("the walk says it read nothing")
	}
}
