package note_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/naming"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/core/kernel/port/noteport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/sourceport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/search"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

type scanIndex struct {
	*index.DB
	walks indexing.Walks
}

func openIndex(t *testing.T) *scanIndex {
	t.Helper()
	db, err := index.Open(t.Context(), indexfile.GetPath(t))
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)
	return &scanIndex{DB: db}
}

func scanner(readers vaultport.VaultReaders, db *scanIndex) indexing.Scan {
	scan := indexing.NewScan(readers, db.Vaults().Repository(), db.Notes().Repository(), db.Notes().Queries(), db.Maintenance(), db.Chunks().Sources())
	scan.Walks = &db.walks
	return scan
}

// countingReaders records the number of files a scan opens.
type countingReaders struct {
	vaultport.VaultReaders
	reads int
}

func (c *countingReaders) Open(v domain.Vault) (vaultport.VaultReader, error) {
	reader, err := c.VaultReaders.Open(v)
	if err != nil {
		return nil, err
	}
	return &countingReader{VaultReader: reader, parent: c}, nil
}

type countingReader struct {
	vaultport.VaultReader
	parent *countingReaders
}

func (c *countingReader) Read(ctx context.Context, path string) ([]byte, error) {
	c.parent.reads++
	return c.VaultReader.Read(ctx, path)
}

// unwritable is a set of writers that cannot open any vault for moving.
type unwritable struct {
	note.MoveWriter
	err error
}

func (u unwritable) OpenFileMover(domain.Vault) (vaultport.FileMover, error) { return nil, u.err }

// tree is the move of a file or a folder without the admission and the follow of a write.
type tree struct{ note.MoveFile }

func (t tree) Execute(ctx context.Context, v domain.Vault, from, to string) (domain.MoveResult, error) {
	moved, _, err := t.MoveFile.Execute(ctx, v, from, to)
	return moved, err
}

// filing is a scanned vault whose files can be moved about, with the index kept
// up to date as a real caller keeps it.
type filing struct {
	db      *scanIndex
	vault   domain.Vault
	index   func(ctx context.Context, v domain.Vault, paths []string) error
	readers *countingReaders
	went    *[]domain.Move
}

func openFiling(t *testing.T, notes map[string]string) filing {
	t.Helper()
	v := vaulttest.NewVault(t, notes)
	db := openIndex(t)
	if _, err := scanner(vaultreader.Readers{}, db).Execute(t.Context(), v); err != nil {
		t.Fatal(err)
	}
	readers := &countingReaders{VaultReaders: vaultreader.Readers{}}
	refresh := indexing.NewRefreshFrom(indexing.RefreshDeps{
		Readers: readers, Vaults: db.Vaults().Repository(), Notes: db.Notes().Repository(),
		Queries: db.Chunks().Sources(), Sources: db.Chunks().Sources(), Now: testsupport.NewClock(),
		Ledger: indexing.NewLedger(),
	})
	return filing{
		db:      db,
		vault:   v,
		readers: readers,
		went:    &[]domain.Move{},
		index: func(ctx context.Context, v domain.Vault, paths []string) error {
			_, err := refresh.Execute(ctx, v, paths)
			return err
		},
	}
}

func (f filing) move() tree { return f.newMove(true) }

func (f filing) moveApart() tree { return f.newMove(false) }

func (f filing) newMove(preserved naming.FollowTitle) tree {
	notes := note.NewMove(note.MoveDeps{
		Readers: f.readers, Writers: vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()},
		Links: f.db.Notes().Queries(), Names: f.db.Notes().Queries(), Sources: f.db.Chunks().Sources(), Index: f.index, Now: testsupport.NewClock(), Entropy: testsupport.NewEntropy(),
		Sync: func() naming.FollowTitle { return preserved },
		Drawing: func(_ context.Context, _ domain.Vault, went domain.Move) error {
			*f.went = append(*f.went, went)
			return nil
		},
	})
	return tree{note.NewMoveFile(notes, f.db.Chunks().Sources(), nil)}
}

func (f filing) resolves(t *testing.T, in string) string {
	t.Helper()
	found, err := f.db.Notes().Queries().ListLinks(t.Context(), f.vault.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 {
		t.Fatalf("%s holds %d links, want one: %+v", in, len(found), found)
	}
	return found[0].To
}

func (f filing) read(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(f.vault.Path, filepath.FromSlash(path)))
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(raw)
}

// A folder moves with everything under it, whatever the file type. The notes are
// filed at their new paths, and links written by name follow them.
func TestAFolderMovesWithTheNotesBelowIt(t *testing.T) {
	t.Parallel()
	f := openFiling(t, map[string]string{
		"physics/Entropy.md": "# Entropy\n",
		"physics/Heat.md":    "# Heat\n",
		"ByName.md":          "---\nlinks:\n  - to: Entropy\n    role: parent\n---\n# By name\n",
		"ByPath.md":          "---\nlinks:\n  - to: physics/Heat.md\n    role: parent\n---\n# By path\n",
	})
	vaulttest.WriteBook(t, f.vault.Path, "physics/A Book.epub")
	byName := f.read(t, "ByName.md")

	moved, err := f.move().Execute(t.Context(), f.vault, "physics", "science/physics")
	if err != nil {
		t.Fatal(err)
	}
	if !moved.IsMoved {
		t.Fatal("the folder did not land")
	}

	for _, path := range []string{"science/physics/Entropy.md", "science/physics/Heat.md", "science/physics/A Book.epub"} {
		if _, err := os.Stat(filepath.Join(f.vault.Path, filepath.FromSlash(path))); err != nil {
			t.Errorf("%s did not arrive: %v", path, err)
		}
	}

	if got := f.resolves(t, "ByName.md"); got != "science/physics/Entropy.md" {
		t.Errorf("the link written by name reaches %q", got)
	}
	if got := f.read(t, "ByName.md"); got != byName {
		t.Errorf("a link that was not broken was rewritten\n want %q\n  got %q", byName, got)
	}

	if got := f.resolves(t, "ByPath.md"); got != "science/physics/Heat.md" {
		t.Errorf("the link written by the path it had reaches %q", got)
	}
	if len(moved.Repaired) != 0 {
		t.Errorf("a name reaches its note wherever it is, so nothing is repaired: %v", moved.Repaired)
	}
}

func (f filing) sources(t *testing.T, path string) []string {
	t.Helper()
	found, err := f.db.Chunks().Sources().GetSourcesUnder(t.Context(), f.vault.ID, path)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(found))
	for _, ref := range found {
		out = append(out, ref.Path)
	}
	return out
}

// A moved folder is filed at its new path, and what was derived from each source
// is still that source's. The file contents are unchanged, so none is opened.
func TestAFolderThatMovedIsFiledWhereItIsWithoutBeingRead(t *testing.T) {
	t.Parallel()
	f := openFiling(t, map[string]string{
		"physics/Entropy.md":   "# Entropy\n\nA measure of disorder.\n",
		"physics/heat/Heat.md": "---\nlinks:\n  - to: Entropy\n    role: parent\n---\n# Heat\n",
		"physics-old/Stray.md": "# Stray\n",
	})
	f.readers.reads = 0

	if _, err := f.move().Execute(t.Context(), f.vault, "physics", "science/physics"); err != nil {
		t.Fatal(err)
	}

	if read := f.readers.reads; read != 0 {
		t.Errorf("the move read %d files, and a file that moved says what it said", read)
	}

	want := []string{"science/physics/Entropy.md", "science/physics/heat/Heat.md"}
	if got := f.sources(t, "science/physics"); !slices.Equal(got, want) {
		t.Errorf("the index files the folder as %v, want %v", got, want)
	}
	if got := f.sources(t, "physics"); len(got) != 0 {
		t.Errorf("the index still files %v under the folder it left", got)
	}
	if got := f.sources(t, "physics-old"); !slices.Equal(got, []string{"physics-old/Stray.md"}) {
		t.Errorf("a folder whose name begins with the one that moved traveled: %v", got)
	}

	// The chunks are still the source's, so a search answers with the note at
	// the path it is filed under now.
	searching := search.New(f.db.Chunks().Search(), vaultreader.Readers{}, nil, nil, search.SourceStatus{})
	found, err := searching.Execute(t.Context(), f.vault, "disorder", search.Parameters{})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].Path != "science/physics/Entropy.md" {
		t.Errorf("the passages of the note that moved are %+v", found)
	}
	if got := f.resolves(t, "science/physics/heat/Heat.md"); got != "science/physics/Entropy.md" {
		t.Errorf("the link inside the folder reaches %q", got)
	}
}

// A move to a taken destination fails, and nothing has moved when the caller is
// notified.
func TestAMoveOntoATakenNameMovesNothing(t *testing.T) {
	t.Parallel()
	f := openFiling(t, map[string]string{
		"physics/Entropy.md":     "# Entropy\n",
		"archive/physics/Old.md": "# Old\n",
	})

	moved, err := f.move().Execute(t.Context(), f.vault, "physics", "archive/physics")
	if !errors.Is(err, vault.ErrAlreadyExists) {
		t.Fatalf("want ErrAlreadyExists, got %v", err)
	}
	if moved.IsMoved {
		t.Error("the move says it landed")
	}
	if moved.From != "physics" || moved.To != "archive/physics" {
		t.Errorf("the rejection names the move as %q to %q", moved.From, moved.To)
	}
	if _, err := os.Stat(filepath.Join(f.vault.Path, "physics", "Entropy.md")); err != nil {
		t.Errorf("the note did not stay where it was: %v", err)
	}
	if got := f.read(t, "archive/physics/Old.md"); got != "# Old\n" {
		t.Errorf("what was already there was written over:\n%s", got)
	}
}

// One file moves by the same use case, whether or not anything reads it.
func TestMoveFile_MovesABookAndAPicture(t *testing.T) {
	t.Parallel()
	const picture = "\x89PNG\r\n\x1a\n"
	f := openFiling(t, map[string]string{"Diagram.png": picture})
	vaulttest.WriteBook(t, f.vault.Path, "A Book.epub")

	for from, to := range map[string]string{"A Book.epub": "library/A Book.epub", "Diagram.png": "pictures/Diagram.png"} {
		before := f.read(t, from)
		if _, err := f.move().Execute(t.Context(), f.vault, from, to); err != nil {
			t.Fatal(err)
		}
		if f.read(t, to) != before {
			t.Errorf("%s changed when it moved", from)
		}
		if _, err := os.Lstat(filepath.Join(f.vault.Path, from)); err == nil {
			t.Errorf("%s is still where it was", from)
		}
	}
}

// watchedLinks answers like the index, records each note whose backlinks were
// queried, and fails where configured.
type watchedLinks struct {
	noteport.LinkQueries
	requested    []string
	backlinksErr error
	linksErr     error
}

func (w *watchedLinks) ListBacklinks(ctx context.Context, id domain.VaultID, to string) ([]domain.ResolvedLink, error) {
	w.requested = append(w.requested, to)
	if w.backlinksErr != nil {
		return nil, w.backlinksErr
	}
	return w.LinkQueries.ListBacklinks(ctx, id, to)
}

func (w *watchedLinks) ListLinks(ctx context.Context, id domain.VaultID, from string) ([]domain.ResolvedLink, error) {
	if w.linksErr != nil {
		return nil, w.linksErr
	}
	return w.LinkQueries.ListLinks(ctx, id, from)
}

// unknowing is an index that cannot say what the vault holds under a path.
type unknowing struct {
	note.SourcesUnder
	err error
}

func (u unknowing) GetSourcesUnder(context.Context, domain.VaultID, string) ([]domain.FileStat, error) {
	return nil, u.err
}

// unfiling is an index that cannot file a source under another path.
type unfiling struct {
	sourceport.SourceRepository
	err error
}

func (u unfiling) MoveSources(context.Context, domain.VaultID, string, string) error { return u.err }

// wiring is everything a Move relies on that a test may replace.
type wiring struct {
	links   noteport.LinkQueries
	queries note.SourcesUnder
	sources sourceport.SourceRepository
	writers note.MoveWriter
	index   func(context.Context, domain.Vault, []string) error
	drawing note.TellMove
}

func (f filing) wiring() wiring {
	return wiring{
		links:   f.db.Notes().Queries(),
		queries: f.db.Chunks().Sources(),
		sources: f.db.Chunks().Sources(),
		writers: vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()},
		index:   f.index,
		drawing: func(_ context.Context, _ domain.Vault, went domain.Move) error {
			*f.went = append(*f.went, went)
			return nil
		},
	}
}

func (f filing) moveOver(w wiring) tree {
	notes := note.NewMove(note.MoveDeps{
		Readers: f.readers, Writers: w.writers,
		Links: w.links, Names: f.db.Notes().Queries(), Sources: w.sources, Index: w.index, Now: testsupport.NewClock(), Entropy: testsupport.NewEntropy(),
		Sync:    func() naming.FollowTitle { return true },
		Drawing: w.drawing,
	})
	return tree{note.NewMoveFile(notes, w.queries, nil)}
}

func (f filing) recordBooks(t *testing.T) {
	t.Helper()
	extract := indexing.NewIndex(indexing.IndexDeps{
		Readers: vaultreader.Readers{}, Sources: f.db.Chunks().Sources(), Records: f.db.Chunks().Sources(), Backlog: f.db.Chunks().Sources(), Lookup: f.db.Chunks().Sources(),
		Texts: testsupport.Texts{Readers: vaultreader.Readers{}},
	})
	if _, err := extract.Execute(t.Context(), f.vault); err != nil {
		t.Fatal(err)
	}
}

func (f filing) exists(path string) bool {
	_, err := os.Lstat(filepath.Join(f.vault.Path, filepath.FromSlash(path)))
	return err == nil
}

func TestAMoveOntoItselfIsNothingCompleted(t *testing.T) {
	isolate(t)
	f := openFiling(t, map[string]string{"physics/Entropy.md": "# Entropy\n"})

	moved, err := f.move().Execute(t.Context(), f.vault, "physics/Entropy.md", "physics/Entropy.md")
	if err != nil {
		t.Fatal(err)
	}
	if moved.From != "physics/Entropy.md" || moved.To != "physics/Entropy.md" {
		t.Errorf("the answer names the move as %q to %q", moved.From, moved.To)
	}
	if moved.IsMoved {
		t.Error("a move onto itself says it landed")
	}
	if got := f.read(t, "physics/Entropy.md"); got != "# Entropy\n" {
		t.Errorf("the note became %q", got)
	}
}

// A move that cannot query the index for the affected notes moves nothing.
func TestAMoveThatCannotAskWhatTravelsMovesNothing(t *testing.T) {
	isolate(t)
	f := openFiling(t, map[string]string{"physics/Entropy.md": "# Entropy\n"})
	cannot := errors.New("the index cannot be read")
	w := f.wiring()
	w.queries = unknowing{SourcesUnder: w.queries, err: cannot}

	moved, err := f.moveOver(w).Execute(t.Context(), f.vault, "physics/Entropy.md", "archive/Entropy.md")
	if !errors.Is(err, cannot) {
		t.Fatalf("got %v", err)
	}
	if moved.From != "physics/Entropy.md" || moved.To != "archive/Entropy.md" {
		t.Errorf("the rejection names the move as %q to %q", moved.From, moved.To)
	}
	if !f.exists("physics/Entropy.md") {
		t.Error("the note moved")
	}
}

// Backlinks are queried for every note under a folder, and for nothing else.
func TestMove_QueriesBacklinksForNotesInFolderOnly(t *testing.T) {
	isolate(t)
	f := openFiling(t, map[string]string{
		"physics/Entropy.md":   "# Entropy\n",
		"physics/heat/Heat.md": "# Heat\n",
		"physics/Carnot.md":    "# Carnot\n",
	})
	vaulttest.WriteBook(t, f.vault.Path, "physics/A Book.epub")
	f.recordBooks(t)
	watched := &watchedLinks{LinkQueries: f.db.Notes().Queries()}
	w := f.wiring()
	w.links = watched

	if _, err := f.moveOver(w).Execute(t.Context(), f.vault, "physics", "science/physics"); err != nil {
		t.Fatal(err)
	}

	slices.Sort(watched.requested)
	want := []string{"physics/Carnot.md", "physics/Entropy.md", "physics/heat/Heat.md"}
	if !slices.Equal(watched.requested, want) {
		t.Errorf("what points at %v was asked, want %v", watched.requested, want)
	}
}

// Every note of a folder is reported with its new path, and the folder is reported
// for the files in it that are not notes.
func TestEveryNoteOfAFolderIsReportedWhereItWent(t *testing.T) {
	isolate(t)
	f := openFiling(t, map[string]string{
		"physics/Entropy.md":   "# Entropy\n",
		"physics/heat/Heat.md": "# Heat\n",
		"physics/Carnot.md":    "# Carnot\n",
	})
	vaulttest.WriteBook(t, f.vault.Path, "physics/A Book.epub")
	f.recordBooks(t)

	moved, err := f.moveOver(f.wiring()).Execute(t.Context(), f.vault, "physics", "science/physics")
	if err != nil {
		t.Fatal(err)
	}
	if !moved.IsMoved {
		t.Fatal("the folder did not land")
	}

	got := make([]string, 0, len(*f.went))
	for _, went := range *f.went {
		got = append(got, went.From+" -> "+went.To)
	}
	slices.Sort(got)
	want := []string{
		"physics -> science/physics",
		"physics/Carnot.md -> science/physics/Carnot.md",
		"physics/Entropy.md -> science/physics/Entropy.md",
		"physics/heat/Heat.md -> science/physics/heat/Heat.md",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the moves told are %v, want %v", got, want)
	}
}

func TestAMoveThatCannotAskWhatPointsAtANoteMovesNothing(t *testing.T) {
	isolate(t)
	f := openFiling(t, map[string]string{"physics/Entropy.md": "# Entropy\n"})
	cannot := errors.New("the links cannot be read")
	w := f.wiring()
	w.links = &watchedLinks{LinkQueries: f.db.Notes().Queries(), backlinksErr: cannot}

	moved, err := f.moveOver(w).Execute(t.Context(), f.vault, "physics/Entropy.md", "archive/Entropy.md")
	if !errors.Is(err, cannot) {
		t.Fatalf("got %v", err)
	}
	if moved.From != "physics/Entropy.md" || moved.To != "archive/Entropy.md" {
		t.Errorf("the rejection names the move as %q to %q", moved.From, moved.To)
	}
	if !f.exists("physics/Entropy.md") {
		t.Error("the note moved")
	}
}

// A vault that cannot be written moves nothing.
func TestAMoveInAVaultThatCannotBeSavedIsAnError(t *testing.T) {
	isolate(t)
	f := openFiling(t, map[string]string{"physics/Entropy.md": "# Entropy\n"})
	cannot := errors.New("the vault cannot be written")
	w := f.wiring()
	w.writers = unwritable{MoveWriter: w.writers, err: cannot}

	moved, err := f.moveOver(w).Execute(t.Context(), f.vault, "physics/Entropy.md", "archive/Entropy.md")
	if !errors.Is(err, cannot) {
		t.Fatalf("got %v", err)
	}
	if moved.From != "physics/Entropy.md" || moved.To != "archive/Entropy.md" {
		t.Errorf("the rejection names the move as %q to %q", moved.From, moved.To)
	}
}

// A path the vault holds nothing at is no note, and nothing landed.
func TestAMoveOfAPathThatContainsNothingIsNoNote(t *testing.T) {
	isolate(t)
	f := openFiling(t, map[string]string{"physics/Entropy.md": "# Entropy\n"})

	moved, err := f.move().Execute(t.Context(), f.vault, "physics/Missing.md", "archive/2026/Missing.md")
	if !errors.Is(err, edit.ErrNoNote) {
		t.Fatalf("got %v", err)
	}
	if moved.IsMoved {
		t.Error("the move says it landed")
	}
	if moved.From != "physics/Missing.md" || moved.To != "archive/2026/Missing.md" {
		t.Errorf("the rejection names the move as %q to %q", moved.From, moved.To)
	}
	if f.exists("archive") {
		t.Error("moving a missing note created the archive folder")
	}
}

// A file that landed whose filing in the index failed is reported with the
// error, and it is where it was sent.
func TestAMoveThatCannotFileTheSourcesIsAnErrorAfterTheFileLanded(t *testing.T) {
	isolate(t)
	f := openFiling(t, map[string]string{"physics/Entropy.md": "# Entropy\n"})
	cannot := errors.New("the index cannot be written")
	w := f.wiring()
	w.sources = unfiling{SourceRepository: w.sources, err: cannot}

	moved, err := f.moveOver(w).Execute(t.Context(), f.vault, "physics/Entropy.md", "archive/Entropy.md")
	if !errors.Is(err, cannot) {
		t.Fatalf("got %v", err)
	}
	if !moved.IsMoved || !f.exists("archive/Entropy.md") {
		t.Error("the file is not where it was sent")
	}
}

// A book given another name is a file renamed, and its bytes stay as they
// were.
func TestARenamedBookKeepsItsBytes(t *testing.T) {
	isolate(t)
	body := "---\ntitle: A Book\n---\nWords.\n"
	f := openFiling(t, map[string]string{"A Book.epub": body})
	f.recordBooks(t)

	if _, err := f.move().Execute(t.Context(), f.vault, "A Book.epub", "Another Book.epub"); err != nil {
		t.Fatal(err)
	}
	if got := f.read(t, "Another Book.epub"); got != body {
		t.Errorf("the book became\n%s", got)
	}
}

// A link nothing could be written into is named as one now reaching nothing.
func TestALinkThatCouldNotBeRepairedIsNamed(t *testing.T) {
	isolate(t)
	f := openFiling(t, map[string]string{
		"physics/Entropy.md": "A measure of disorder.\n",
		"physics/Cold.md":    "---\nlinks:\n  - to: physics/Entropy.md\n    role: parent\n---\n# Cold\n",
	})
	broken := "---\nlinks:\n\t- to: physics/Entropy.md\n    role: parent\n---\n# Cold\n"
	if err := os.WriteFile(filepath.Join(f.vault.Path, "physics", "Cold.md"), []byte(broken), 0o644); err != nil {
		t.Fatal(err)
	}

	moved, err := f.move().Execute(t.Context(), f.vault, "physics/Entropy.md", "archive/Thermodynamics.md")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(moved.Dangling, []string{"physics/Cold.md"}) {
		t.Errorf("the links now reaching nothing are %v", moved.Dangling)
	}
}

// A note that cannot be settled after it moved is an error, and the file is
// where it was sent.
func TestANoteThatCannotBeSettledIsAnErrorAfterTheFileLanded(t *testing.T) {
	isolate(t)
	f := openFiling(t, map[string]string{
		"physics/Entropy.md": "A measure of disorder.\n",
		"physics/Heat.md":    "---\nlinks:\n  - to: physics/Entropy.md\n    role: parent\n---\n# Heat\n",
	})
	cannot := errors.New("the links cannot be read")
	w := f.wiring()
	w.links = &watchedLinks{LinkQueries: f.db.Notes().Queries(), linksErr: cannot}

	moved, err := f.moveOver(w).Execute(t.Context(), f.vault, "physics/Entropy.md", "archive/Thermodynamics.md")
	if !errors.Is(err, cannot) {
		t.Fatalf("got %v", err)
	}
	if !moved.IsMoved {
		t.Error("the file is not where it was sent")
	}
}

// A title that could not be indexed on a rename is reported as an index that did not follow once the file is
// where it was sent.
func TestMoveFileReportsAnIndexThatDidNotFollowTheRename(t *testing.T) {
	isolate(t)
	f := openFiling(t, map[string]string{
		"physics/Entropy.md": "---\ntitle: Entropy\n---\nA measure of disorder.\n",
	})
	cannot := errors.New("the index cannot be updated")
	w := f.wiring()
	w.index = func(context.Context, domain.Vault, []string) error { return cannot }

	moved, isOutdated, err := f.moveOver(w).MoveFile.Execute(t.Context(), f.vault, "physics/Entropy.md", "physics/Thermo.md")
	if err != nil || !isOutdated {
		t.Fatalf("got outdated %v, %v, want the index reported as not following", isOutdated, err)
	}
	if !moved.IsMoved || !f.exists("physics/Thermo.md") {
		t.Error("the file is not where it was sent")
	}
}

// The file tree renames a file, and the note in it is called by the name the
// file now carries.

func (f filing) title(t *testing.T, path string) string {
	t.Helper()
	displayed, err := f.db.Notes().Queries().GetNotes(t.Context(), f.vault.ID, []string{path})
	if err != nil {
		t.Fatal(err)
	}
	return displayed[path].Title
}

// Whichever of the title and the filename names the note is the one brought
// into line, and a note its filename names has nothing to write.
func TestARenamedFileCallsTheNoteByTheNameItNowCarries(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		raw   string
		holds []string
		lacks []string
	}{
		"a title in the frontmatter, with a heading below it left alone": {
			raw:   "---\ntitle: Entropy\n---\n# Entropy\n",
			holds: []string{"title: Disorder", "# Entropy"},
		},
		"a level-one heading, which names nothing and is left standing": {
			raw:   "# Entropy\n\nA measure.\n",
			holds: []string{"# Entropy", "A measure."},
			lacks: []string{"# Disorder", "title:", "id: "},
		},
		"neither, so the file carried the name and nothing was added": {
			raw:   "A measure.\n",
			holds: []string{"A measure."},
			lacks: []string{"title:", "id: ", "# "},
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := openFiling(t, map[string]string{"Entropy.md": c.raw})

			moved, err := f.move().Execute(t.Context(), f.vault, "Entropy.md", "Disorder.md")
			if err != nil {
				t.Fatal(err)
			}
			if !moved.IsMoved {
				t.Fatal("the file did not move")
			}
			body := f.read(t, "Disorder.md")
			for _, holdItem := range c.holds {
				if !strings.Contains(body, holdItem) {
					t.Errorf("want %q in\n%s", holdItem, body)
				}
			}
			for _, missing := range c.lacks {
				if strings.Contains(body, missing) {
					t.Errorf("want no %q in\n%s", missing, body)
				}
			}
			if got := f.title(t, "Disorder.md"); got != "Disorder" {
				t.Errorf("the vault shows it as %q", got)
			}
		})
	}
}

// Where title and filename are distinct, renaming the file leaves the note
// content unchanged. A note whose name derives from its filename changes its
// name, since the filename is its only source.
func TestMoveFile_PreservesNoteContentWhenNameAndTitleDiffer(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		raw      string
		expected string
	}{
		"a title in the frontmatter": {
			raw: "---\ntitle: Entropy\n---\nA measure.\n", expected: "Entropy",
		},
		"a level-one heading, which names nothing": {
			raw: "# Entropy\n\nA measure.\n", expected: "Disorder",
		},
		"neither, so the file carries the name": {
			raw: "A measure.\n", expected: "Disorder",
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := openFiling(t, map[string]string{"Entropy.md": c.raw})

			if _, err := f.moveApart().Execute(t.Context(), f.vault, "Entropy.md", "Disorder.md"); err != nil {
				t.Fatal(err)
			}
			if got := f.read(t, "Disorder.md"); got != c.raw {
				t.Errorf("the note was written to:\n%s", got)
			}
			if got := f.title(t, "Disorder.md"); got != c.expected {
				t.Errorf("the vault shows it as %q", got)
			}
		})
	}
}

// A move between folders is not a rename, so the note keeps the name it had
// however the two are held.
func TestAFileFiledBelowAnotherFolderKeepsTheNameItHad(t *testing.T) {
	t.Parallel()
	for name, moveFunc := range map[string]func(filing) tree{
		"one name":   filing.move,
		"told apart": filing.moveApart,
	} {
		t.Run(name, func(t *testing.T) {
			f := openFiling(t, map[string]string{
				"physics/Entropy.md": "---\ntitle: Entropy\n---\nA measure.\n",
			})

			_, err := moveFunc(f).Execute(t.Context(), f.vault, "physics/Entropy.md", "archive/Disorder.md")
			if err != nil {
				t.Fatal(err)
			}
			if got := f.read(t, "archive/Disorder.md"); !strings.Contains(got, "title: Entropy") {
				t.Errorf("the note was written to:\n%s", got)
			}
			if got := f.title(t, "archive/Disorder.md"); got != "Entropy" {
				t.Errorf("the vault shows it as %q", got)
			}
		})
	}
}

// A folder renamed is not a note renamed, so nothing under it is written to
// however the two are held.
func TestARenamedFolderWritesToNothingBelowIt(t *testing.T) {
	t.Parallel()
	const entropy = "---\ntitle: Entropy\n---\nA measure.\n"
	for name, notes := range map[string]map[string]string{
		"one note":  {"physics/Entropy.md": entropy},
		"two notes": {"physics/Entropy.md": entropy, "physics/Heat.md": "# Heat\n"},
	} {
		for setting, moveFunc := range map[string]func(filing) tree{
			"one name":   filing.move,
			"told apart": filing.moveApart,
		} {
			t.Run(name+", "+setting, func(t *testing.T) {
				t.Parallel()
				f := openFiling(t, notes)

				if _, err := moveFunc(f).Execute(t.Context(), f.vault, "physics", "chemistry"); err != nil {
					t.Fatal(err)
				}
				for path, raw := range notes {
					pos := "chemistry" + strings.TrimPrefix(path, "physics")
					if got := f.read(t, pos); got != raw {
						t.Errorf("%s was written to:\n%s", pos, got)
					}
				}
			})
		}
	}
}

// A note its filename names carries its name nowhere else, so a renamed file is
// the whole of the rename and the prose is left as it was written.
func TestARenamedFilePreservesANoteCarryingNoTitleAlone(t *testing.T) {
	t.Parallel()
	raw := "# Entropy\n\nA measure.\n"
	f := openFiling(t, map[string]string{"Entropy.md": raw})

	moved, err := f.move().Execute(t.Context(), f.vault, "Entropy.md", "Note #.md")
	if err != nil {
		t.Fatalf("the rename failed: %v", err)
	}
	if !moved.IsMoved {
		t.Error("the file is at Note #.md and the answer says it did not move")
	}
	if got := f.read(t, "Note #.md"); got != raw {
		t.Errorf("the note was written to:\n%s", got)
	}
}

// A completed move is final regardless of the note's own name. A consumer that
// displays the note under its old name would be reading a name with no file.
func TestAMoveThatLandedIsSettled(t *testing.T) {
	t.Parallel()
	f := openFiling(t, map[string]string{"Entropy.md": "# Entropy\n\nA measure.\n"})

	if _, err := f.move().Execute(t.Context(), f.vault, "Entropy.md", "Note #.md"); err != nil {
		t.Fatal(err)
	}
	if len(*f.went) != 1 || (*f.went)[0].To != "Note #.md" {
		t.Errorf("whoever is drawing it received %+v", *f.went)
	}
}

// A note whose frontmatter cannot be read is never written, and renaming its
// file is not the moment to repair it.
func TestMoveFile_PreservesNoteWithUnreadableFrontmatter(t *testing.T) {
	t.Parallel()
	raw := "---\nid: [unterminated\n---\n# Entropy\n"
	f := openFiling(t, map[string]string{"Entropy.md": raw})

	moved, err := f.move().Execute(t.Context(), f.vault, "Entropy.md", "Disorder.md")
	if err != nil {
		t.Fatalf("the rename failed: %v", err)
	}
	if !moved.IsMoved {
		t.Fatal("the file did not move")
	}
	if got := f.read(t, "Disorder.md"); got != raw {
		t.Errorf("the note was written to:\n%s", got)
	}
}

// Where title and filename are distinct, a renamed file is not read. The note
// is opened only when the setting rewrites it.
func TestARenamedFileIsNotReadWhereTheTwoAreReportedApart(t *testing.T) {
	t.Parallel()
	f := openFiling(t, map[string]string{"Entropy.md": "---\ntitle: Entropy\n---\nA measure.\n"})
	before := f.readers.reads

	if _, err := f.moveApart().Execute(t.Context(), f.vault, "Entropy.md", "Disorder.md"); err != nil {
		t.Fatal(err)
	}
	if got := f.readers.reads - before; got != 0 {
		t.Errorf("%d files were read", got)
	}
}

// A file filed under another extension is a file of another kind, so it is not
// a note given a different name.
func TestAFileGivenAnotherExtensionIsNotANoteRenamed(t *testing.T) {
	t.Parallel()
	raw := "---\ntitle: Entropy\n---\nA measure.\n"
	f := openFiling(t, map[string]string{"Entropy.md": raw})

	if _, err := f.move().Execute(t.Context(), f.vault, "Entropy.md", "Notes.txt"); err != nil {
		t.Fatal(err)
	}
	if got := f.read(t, "Notes.txt"); got != raw {
		t.Errorf("a file that is no longer a note was written to:\n%s", got)
	}
}

// A file the index holds nothing about is renamed like any other, and there is
// no note in it to call anything.
func TestRenamingAFileTheIndexContainsNothingAbout(t *testing.T) {
	t.Parallel()
	f := openFiling(t, map[string]string{"Entropy.md": "# Entropy\n"})
	loosePath := filepath.Join(f.vault.Path, "notes.txt")
	if err := os.WriteFile(loosePath, []byte("A measure.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	moved, err := f.move().Execute(t.Context(), f.vault, "notes.txt", "other.txt")
	if err != nil {
		t.Fatal(err)
	}
	if !moved.IsMoved {
		t.Fatal("the file did not move")
	}
	if got := f.read(t, "other.txt"); got != "A measure.\n" {
		t.Errorf("the file was written to:\n%s", got)
	}
	if want := []domain.Move{{From: "notes.txt", To: "other.txt"}}; !slices.Equal(*f.went, want) {
		t.Errorf("the moves told are %v, want %v", *f.went, want)
	}
}

func TestMoveFile_ReturnsTheErrorOfTheWindowForAMovedFile(t *testing.T) {
	isolate(t)
	f := openFiling(t, map[string]string{"Entropy.md": "# Entropy\n"})
	if err := os.WriteFile(filepath.Join(f.vault.Path, "notes.txt"), []byte("A measure.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cannot := errors.New("the window is gone")
	w := f.wiring()
	w.drawing = func(context.Context, domain.Vault, domain.Move) error { return cannot }

	moved, err := f.moveOver(w).Execute(t.Context(), f.vault, "notes.txt", "other.txt")

	if !errors.Is(err, cannot) {
		t.Errorf("got %v, want %v", err, cannot)
	}
	if !moved.IsMoved || !f.exists("other.txt") {
		t.Error("the file is not where it was sent")
	}
}

// A name already taken moves nothing, so the note is not left called one thing
// and filed under another.
func TestARenameOntoATakenNamePreservesTheNoteCalledWhatItWas(t *testing.T) {
	t.Parallel()
	raw := "---\ntitle: Entropy\n---\nA measure.\n"
	f := openFiling(t, map[string]string{"Entropy.md": raw, "Disorder.md": "# Disorder\n"})

	moved, err := f.move().Execute(t.Context(), f.vault, "Entropy.md", "Disorder.md")
	if !errors.Is(err, vault.ErrAlreadyExists) {
		t.Fatalf("want ErrAlreadyExists, got %v", err)
	}
	if moved.IsMoved {
		t.Error("the move says it landed")
	}
	if got := f.read(t, "Entropy.md"); got != raw {
		t.Errorf("the note was written to:\n%s", got)
	}
	if got := f.read(t, "Disorder.md"); got != "# Disorder\n" {
		t.Errorf("the note already there was written over:\n%s", got)
	}
	if got := f.title(t, "Entropy.md"); got != "Entropy" {
		t.Errorf("the vault shows it as %q", got)
	}
}

// A link is read up to the first `[` or `]`, so the file tree gives no note a name
// holding one, while a folder holding one moves with its notes.
func TestTheFileTreeRefusesANoteNameWithABracket(t *testing.T) {
	t.Parallel()
	const heat = "# Heat\nSee [[Entropy]].\n"
	f := openFiling(t, map[string]string{
		"physics/Entropy.md": "A measure of disorder.\n",
		"physics/Heat.md":    heat,
	})

	moved, err := f.move().Execute(t.Context(), f.vault, "physics/Entropy.md", "physics/Chapter [1].md")

	if !errors.Is(err, domain.ErrInvalidName) {
		t.Errorf("the rename = %v, want the invalid name error", err)
	}
	if moved.IsMoved {
		t.Error("the note was renamed")
	}
	if got := f.read(t, "physics/Heat.md"); got != heat {
		t.Errorf("the rename rewrote the link into:\n%s", got)
	}
	if _, err := f.move().Execute(t.Context(), f.vault, "physics", "[physics]"); err != nil {
		t.Errorf("the folder did not move: %v", err)
	}
	if got := f.read(t, "[physics]/Heat.md"); got != heat {
		t.Errorf("the folder move rewrote the link into:\n%s", got)
	}
}
