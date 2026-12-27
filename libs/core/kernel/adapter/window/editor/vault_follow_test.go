package editor

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vaultreading"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/sourcefake"
	"github.com/jiva-studio/numen/libs/core/kernel/port/searchsourceport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note/query"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/run"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// noTabKinds gives no note a kind of tab.
type noTabKinds struct{}

func (noTabKinds) ListTabKinds(context.Context, domain.Vault, []string) (map[string]string, error) {
	return map[string]string{}, nil
}

func bindNotes(services *Services, db *testIndex) {
	refs, links := db.NoteQueries.NoteRefs, db.NoteQueries.Links
	services.NoteCases.OpeningNote = query.NewGetOpeningNote(db.NoteQueries.OpeningNote)
	services.NoteCases.Headings = query.NewListHeadings(db.NoteQueries.Headings)
	services.NoteCases.ResolveLinks = query.NewResolveLinks(links)
	services.NoteCases.RelatedNotes = query.NewGetRelatedNotesView(db.NoteQueries.LinkBatches, refs, db.NoteQueries.NoteTypes, noTabKinds{})
	services.UseNotes()
}

// Vault watcher driven manually by the test, so reading a vault needs no filesystem or timer.
type hand struct {
	changes  chan []string
	lostChan chan struct{}
}

func newManualWatcher() *hand {
	return &hand{changes: make(chan []string), lostChan: make(chan struct{}, 1)}
}

func (h *hand) WatchVault(context.Context, domain.Vault) (vaultreading.VaultWatch, error) {
	return vaultreading.VaultWatch{Changes: h.changes, Lost: h.lostChan}, nil
}

// unwatchable is a watch that will not start, which is what an operating system
// out of watches looks like from here.
type unwatchable struct{}

func (unwatchable) WatchVault(context.Context, domain.Vault) (vaultreading.VaultWatch, error) {
	return vaultreading.VaultWatch{}, errors.New("no watches left")
}

// waiting is a set of readers whose reads block until the test releases them,
// which simulates a vault that takes minutes to read.
type waiting struct {
	vaultport.VaultReaders
	begun chan string
	until chan struct{}
	once  sync.Once
}

func newSlowWait() *waiting {
	return &waiting{
		VaultReaders: vaultreader.Readers{},
		begun:        make(chan string, 1),
		until:        make(chan struct{}),
	}
}

func (w *waiting) release() { w.once.Do(func() { close(w.until) }) }

func (w *waiting) Open(v domain.Vault) (vaultport.VaultReader, error) {
	reader, err := w.VaultReaders.Open(v)
	if err != nil {
		return nil, err
	}
	return waits{VaultReader: reader, posVal: w}, nil
}

// waits holds a read open after the bytes are read, so a test can change the
// file while the reader holds the earlier content.
type waits struct {
	vaultport.VaultReader
	posVal *waiting
}

func (r waits) Read(ctx context.Context, path string) ([]byte, error) {
	raw, err := r.VaultReader.Read(ctx, path)
	select {
	case r.posVal.begun <- path:
	default:
	}
	select {
	case <-r.posVal.until:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return raw, err
}

// unwalkable is a set of readers that cannot list the vault, which is what a
// folder the walk fails looks like from here. A note named outright is
// still read.
type unwalkable struct{ vaultport.VaultReaders }

func (u unwalkable) Open(v domain.Vault) (vaultport.VaultReader, error) {
	reader, err := u.VaultReaders.Open(v)
	if err != nil {
		return nil, err
	}
	return unlisted{VaultReader: reader}, nil
}

type unlisted struct{ vaultport.VaultReader }

func (unlisted) WalkFiles(context.Context, func(domain.FileStat) error) error {
	return errors.New("the vault cannot be listed")
}

// unreadable is a set of readers whose walk fails, which simulates a device that
// disappeared. A single unreadable file is counted and skipped, so only a walk
// failure exercises this path.
type unreadable struct{ vaultport.VaultReaders }

func (u unreadable) Open(v domain.Vault) (vaultport.VaultReader, error) {
	reader, err := u.VaultReaders.Open(v)
	if err != nil {
		return nil, err
	}
	return failingWalkReader{VaultReader: reader}, nil
}

type failingWalkReader struct{ vaultport.VaultReader }

func (failingWalkReader) WalkFiles(context.Context, func(domain.FileStat) error) error {
	return errors.New("the vault cannot be read")
}

// behind is one vault with the background work of a window: the index it fills,
// the first scan, the watch, and the changes sent to a subscribed client.
type behind struct {
	api         *Services
	vault       domain.Vault
	index       *testIndex
	recordedVal <-chan window.Change
}

func opening(t *testing.T, notes map[string]string, watcher indexing.VaultWatcher, readers vaultport.VaultReaders) *behind {
	t.Helper()
	return openingWith(t, notes, watcher, readers, nil, indexing.QuietPeriod)
}

func openingWith(
	t *testing.T,
	notes map[string]string,
	watcher indexing.VaultWatcher,
	readers vaultport.VaultReaders,
	embedder sourcefake.Embedder,
	idleDuration time.Duration,
) *behind {
	t.Helper()

	v := vaulttest.NewVault(t, notes)
	wired := newWiring(indexfile.GetPath(t), false, nil)
	db := wired.openIndex(t)

	writing := note.NewWrite(
		vaultreader.Readers{}, vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, levelNothing, testsupport.NewClock(), testsupport.NewEntropy(),
		nil,
	)
	read := note.NewRead(vaultreader.Readers{})
	api := createServices(newTestWindow(run.NewTasks(), nil, nil))
	bindNotes(api, db)
	api.NoteCases.Read, api.NoteCases.Write = &read, &writing
	api.UseNotes()
	api.state.Runtime.SetVault(v)
	if embedder != nil {
		if err := db.VectorIndex().FitVectors(t.Context(), embedder.Describe().Width, embedder.Describe().Recipe(), "test model"); err != nil {
			t.Fatal(err)
		}
		api.state.Runtime.RecordModel(embedder.Describe().String(), "")
	}
	var source searchsourceport.Source
	if embedder != nil {
		source = sourcefake.Wrap(embedder)
	}
	line, isDone := api.state.Notices.ChangeEvents.Subscribe()
	t.Cleanup(isDone)

	end := wired.startSession(t, t.Context(), db, api.state, v, readers, watcher, sessionOptions{
		embedding: indexing.NewEmbedding(source, nil, db.Chunks.Progress), idle: idleDuration, out: io.Discard,
	})
	t.Cleanup(end)

	return &behind{api: api, vault: v, index: db, recordedVal: line}
}

func write(t *testing.T, v domain.Vault, path, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(v.Path, filepath.FromSlash(path)), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func save(t *testing.T, f *behind, path, body string) {
	t.Helper()
	out, err := f.api.Note.WriteNote(t.Context(), connect.NewRequest(&v1.WriteNoteRequest{Path: path, Body: body}))
	if err != nil {
		t.Fatal(err)
	}
	if code := out.Msg.GetError(); code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("the save of %s failed: %v", path, code)
	}
}

func sendChange(t *testing.T, watcher *hand, paths ...string) {
	t.Helper()
	select {
	case watcher.changes <- paths:
	case <-time.After(5 * time.Second):
		t.Fatal("nothing is acting on the watch")
	}
}

func next[T any](t *testing.T, from <-chan T) T {
	t.Helper()
	select {
	case value := <-from:
		return value
	case <-time.After(5 * time.Second):
		t.Fatal("nothing was reported")
		var zero T
		return zero
	}
}

func waitFor(t *testing.T, what string, is func() bool) {
	t.Helper()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.After(5 * time.Second)
	for {
		if is() {
			return
		}
		select {
		case <-ticker.C:
		case <-deadline:
			t.Fatal(what)
		}
	}
}

func titleOf(t *testing.T, db *testIndex, v domain.Vault, path string) string {
	t.Helper()
	found, err := db.NoteQueries.NoteRefs.GetNotes(t.Context(), v.ID, []string{path})
	if err != nil {
		t.Fatal(err)
	}
	return found[path].Title
}

// TestAChangeArrivesWhileTheVaultIsStillBeingRead. A change arrives at the window
// only through the watch, and the vault is read for the first time while the
// user is already editing.
func TestAChangeArrivesWhileTheVaultIsStillBeingRead(t *testing.T) {
	t.Parallel()
	watcher := newManualWatcher()
	readers := newSlowWait()
	defer readers.release()

	f := opening(t, map[string]string{
		"Note.md": "---\ntitle: Note\n---\n\n# Note\n",
	}, watcher, readers)

	// A read is under way and held, so the vault has not been read yet.
	if path := next(t, readers.begun); path != "Note.md" {
		t.Fatalf("the scan is reading %q", path)
	}
	if f.api.state.Runtime.IsReady() {
		t.Fatal("the scan finished with its reads held")
	}

	write(t, f.vault, "Note.md", "---\ntitle: Renamed\n---\n\n# Renamed\n")
	sendChange(t, watcher, "Note.md")

	if got := next(t, f.recordedVal); len(got.Paths) != 1 || got.Paths[0] != "Note.md" {
		t.Errorf("the window received %+v", got)
	}
	if title := titleOf(t, f.index, f.vault, "Note.md"); title != "Renamed" {
		t.Errorf("the index says %q", title)
	}
	if f.api.state.Runtime.IsReady() {
		t.Error("the scan finished with its reads held")
	}
}

// TestANoteChangedUnderTheScanIsReadAgain. The scan writes in groups from what
// it read, so its copy of a note lands last however early the note was read.
func TestANoteChangedBelowTheScanIsReadAgain(t *testing.T) {
	t.Parallel()
	watcher := newManualWatcher()
	readers := newSlowWait()
	defer readers.release()

	f := opening(t, map[string]string{
		"Note.md": "---\ntitle: One\n---\n\n# One\n",
	}, watcher, readers)

	// The scan holds the note as it was.
	next(t, readers.begun)

	write(t, f.vault, "Note.md", "---\ntitle: Two\n---\n\n# Two\n")
	sendChange(t, watcher, "Note.md")
	next(t, f.recordedVal)

	// Now the scan writes what it read, and finishes.
	readers.release()
	waitFor(t, "the scan did not finish", f.api.state.Runtime.IsReady)

	if title := titleOf(t, f.index, f.vault, "Note.md"); title != "Two" {
		t.Errorf("the index says %q", title)
	}
}

// TestANoteDeletedUnderTheScanStaysDeleted. The scan holds a copy of a note it
// read, and the note went while it held it.
func TestANoteDeletedBelowTheScanStaysDeleted(t *testing.T) {
	t.Parallel()
	watcher := newManualWatcher()
	readers := newSlowWait()
	defer readers.release()

	f := opening(t, map[string]string{
		"Note.md": "---\ntitle: Note\n---\n\n# Note\n",
	}, watcher, readers)

	next(t, readers.begun)

	if err := os.Remove(filepath.Join(f.vault.Path, "Note.md")); err != nil {
		t.Fatal(err)
	}
	sendChange(t, watcher, "Note.md")
	next(t, f.recordedVal)

	readers.release()
	waitFor(t, "the scan did not finish", f.api.state.Runtime.IsReady)

	if title := titleOf(t, f.index, f.vault, "Note.md"); title != "" {
		t.Errorf("the index still holds %q", title)
	}
}

// TestANoteMadeWhileTheVaultIsBeingReadStays. The scan takes the vault as it
// was when it walked it, and what it does not hold in that list it leaves
// alone.
func TestANoteMadeWhileTheVaultIsBeingReadStays(t *testing.T) {
	t.Parallel()
	watcher := newManualWatcher()
	readers := newSlowWait()
	defer readers.release()

	f := opening(t, map[string]string{
		"Note.md": "---\ntitle: Note\n---\n\n# Note\n",
	}, watcher, readers)

	// The walk is over and the first read is under way, so the vault the scan
	// is working from does not hold what is written now.
	next(t, readers.begun)

	write(t, f.vault, "Later.md", "---\ntitle: Later\n---\n\n# Later\n")
	sendChange(t, watcher, "Later.md")
	next(t, f.recordedVal)

	readers.release()
	waitFor(t, "the scan did not finish", f.api.state.Runtime.IsReady)

	if title := titleOf(t, f.index, f.vault, "Later.md"); title != "Later" {
		t.Errorf("the index says %q of a note made while it was being read", title)
	}
}

func TestAVaultWhoseScanFailedIsStillFollowed(t *testing.T) {
	t.Parallel()
	watcher := newManualWatcher()
	f := opening(t, map[string]string{
		"Note.md": "---\ntitle: Note\n---\n\n# Note\n",
	}, watcher, unreadable{VaultReaders: vaultreader.Readers{}})

	waitFor(t, "the scan was not reported as failed", func() bool {
		return f.api.state.Runtime.GetError() != ""
	})

	write(t, f.vault, "Note.md", "---\ntitle: Renamed\n---\n\n# Renamed\n")
	sendChange(t, watcher, "Note.md")

	if got := next(t, f.recordedVal); len(got.Paths) != 1 || got.Paths[0] != "Note.md" {
		t.Errorf("the window received %+v", got)
	}
}

// TestAVaultThatCannotBeWatchedSaysSo. The window shows a warning from this
// error, because an unwatched vault is indistinguishable from an idle one.
func TestAVaultThatCannotBeWatchedReturnsSo(t *testing.T) {
	t.Parallel()
	f := opening(t, map[string]string{
		"Note.md": "---\ntitle: Note\n---\n\n# Note\n",
	}, unwatchable{}, vaultreader.Readers{})

	if why := f.api.state.Runtime.GetWatchError(); why == "" {
		t.Error("a vault whose watch never started is shown as followed")
	}
}

func TestAWatchThatStopsReturnsSo(t *testing.T) {
	t.Parallel()
	watcher := newManualWatcher()
	f := opening(t, map[string]string{
		"Note.md": "---\ntitle: Note\n---\n\n# Note\n",
	}, watcher, vaultreader.Readers{})

	close(watcher.changes)

	waitFor(t, "a vault whose watch stopped is shown as followed", func() bool {
		return f.api.state.Runtime.GetWatchError() != ""
	})
}

// saying is where the reading behind the window writes what it did, kept for a
// test to read back. It is written from the pass and read from the test.
type saying struct {
	mu     sync.Mutex
	outMsg strings.Builder
}

func (s *saying) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.outMsg.Write(p)
}

func (s *saying) getBooks(t *testing.T) []int {
	t.Helper()

	s.mu.Lock()
	defer s.mu.Unlock()

	var out []int
	for line := range strings.SplitSeq(s.outMsg.String(), "\n") {
		_, response, found := strings.Cut(line, ": ")
		if !found {
			continue
		}
		count, _, found := strings.Cut(response, " file texts,")
		if !found {
			continue
		}
		n, err := strconv.Atoi(count)
		if err != nil {
			t.Fatalf("a pass said %q", line)
		}
		out = append(out, n)
	}
	return out
}

// TestReadingEveryFileAgainIsSpentOnOnePass. A launch that requests a full re-read
// applies it once. A flag left set marks every book in the vault for text
// extraction on each watch notification, so a library of thousands is
// reprocessed for one added file.
func TestReadingEveryFileAgainIsSpentOnOnePass(t *testing.T) {
	t.Parallel()
	const (
		target  = "library/A Book.epub"
		dropped = "library/Another Book.epub"
	)

	v := vaulttest.NewVault(t, map[string]string{"Note.md": "---\ntitle: Note\n---\n\n# Note\n"})
	vaulttest.WriteBook(t, v.Path, target)

	wired := newWiring(indexfile.GetPath(t), true, testsupport.Texts{Readers: vaultreader.Readers{}})
	db := wired.openIndex(t)

	readers := vaultreader.Readers{}
	watcher := newManualWatcher()
	api := createServices(newTestWindow(run.NewTasks(), nil, nil))
	bindNotes(api, db)
	api.state.Runtime.SetVault(v)

	out := &saying{}
	end := wired.startSession(t, t.Context(), db, api.state, v, readers, watcher, sessionOptions{
		idle: indexing.QuietPeriod, rebuild: true, out: out,
	})
	t.Cleanup(end)

	waitFor(t, "the book the vault held was never taken apart", func() bool {
		return len(out.getBooks(t)) == 1
	})

	// A second book is added to the vault and the watch reports it, which runs
	// another pass over an already-read library.
	vaulttest.WriteBook(t, v.Path, dropped)
	sendChange(t, watcher, dropped)

	waitFor(t, "the book dropped into the vault was never taken apart", func() bool {
		return len(out.getBooks(t)) == 2
	})

	if took := out.getBooks(t); took[1] != 1 {
		t.Errorf("the second pass took %d books apart for the one file dropped in", took[1])
	}
}
