package indexing_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/noteport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

func newRefresh(t *testing.T, notes map[string]string) (indexing.Refresh, *scanIndex, domain.Vault) {
	t.Helper()
	v := vaulttest.NewVault(t, notes)
	db := openIndex(t)
	if _, err := scanner(vaultreader.Readers{}, db).Execute(t.Context(), v); err != nil {
		t.Fatal(err)
	}
	refresh := indexing.NewRefreshFrom(indexing.RefreshDeps{
		Readers: vaultreader.Readers{}, Vaults: db.Vaults().Repository(), Notes: db.Notes().Repository(),
		Queries: db.Chunks().Sources(), Sources: db.Chunks().Sources(), Now: testsupport.GetMachine(),
		Ledger: indexing.NewLedger(),
	})
	return refresh, db, v
}

func findResults(t *testing.T, db *scanIndex, v domain.Vault, query string) []domain.SearchResult {
	t.Helper()
	found, err := db.Chunks().Search().FindLexical(
		t.Context(), v.ID, source.LexicalQuery{Text: query, Kinds: []domain.SourceKind{domain.KindFile}, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func titles(t *testing.T, db *scanIndex, v domain.Vault, query string) []string {
	t.Helper()
	paths := searchNotes(t, db, v, query)
	named, err := db.Notes().Queries().GetNotes(t.Context(), v.ID, paths)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(paths))
	for _, path := range paths {
		out = append(out, named[path].Title)
	}
	slices.Sort(out)
	return out
}

// TestANoteIsIndexedInAVaultNothingHasWalked checks that a note is stored
// under the vault's row in the index, and that a vault that has not been walked
// has none. A write at the moment a vault opens races the first walk, and the
// note is findable either way.
func TestANoteIsIndexedInAVaultNothingHasWalked(t *testing.T) {
	t.Parallel()
	v := vaulttest.NewVault(t, map[string]string{
		"Note.md": "---\ntitle: Note\n---\n\n# Note\n\nentropy\n",
	})
	db := openIndex(t)
	refresh := indexing.NewRefreshFrom(indexing.RefreshDeps{
		Readers: vaultreader.Readers{}, Vaults: db.Vaults().Repository(), Notes: db.Notes().Repository(),
		Queries: db.Chunks().Sources(), Sources: db.Chunks().Sources(), Now: testsupport.GetMachine(),
		Ledger: indexing.NewLedger(),
	})

	if _, err := refresh.Execute(t.Context(), v, []string{"Note.md"}); err != nil {
		t.Fatal(err)
	}
	if found := titles(t, db, v, "entropy"); !slices.Equal(found, []string{"Note"}) {
		t.Errorf("the note is found as %v", found)
	}
}

func TestARefreshedNoteIsWhatIsOnDisk(t *testing.T) {
	t.Parallel()
	refresh, db, v := newRefresh(t, map[string]string{
		"Note.md": "---\ntitle: Note\n---\n\n# Note\n\nentropy\n",
	})

	if err := os.WriteFile(filepath.Join(v.Path, "Note.md"),
		[]byte("---\ntitle: Renamed\n---\n\n# Renamed\n\nentropy\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := refresh.Execute(t.Context(), v, []string{"Note.md"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.Indexed, []string{"Note.md"}) {
		t.Errorf("indexed %v", res.Indexed)
	}
	if got := titles(t, db, v, "entropy"); !slices.Equal(got, []string{"Renamed"}) {
		t.Errorf("the index holds %v", got)
	}
}

// TestADeletedNoteLeavesTheIndex. The vault is authoritative: what is not on
// disk is not in the index, and a note that stays behind is still searchable
// and opens nothing.
func TestADeletedNotePreservesTheIndex(t *testing.T) {
	t.Parallel()
	refresh, db, v := newRefresh(t, map[string]string{
		"Note.md":  "---\ntitle: Note\n---\n\n# Note\n\nentropy\n",
		"Other.md": "---\ntitle: Other\n---\n\n# Other\n\nentropy\n",
	})

	if err := os.Remove(filepath.Join(v.Path, "Note.md")); err != nil {
		t.Fatal(err)
	}
	res, err := refresh.Execute(t.Context(), v, []string{"Note.md"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.Removed, []string{"Note.md"}) {
		t.Errorf("removed %v", res.Removed)
	}
	if got := titles(t, db, v, "entropy"); !slices.Equal(got, []string{"Other"}) {
		t.Errorf("the index holds %v", got)
	}
}

// TestARefreshDoesNotTakeABookForARemovedNote checks that a refresh queries the
// reader about each path and reads fs.ErrNotExist as removed. A book the vault
// holds exists; extracting its text is a separate step.
func TestARefreshDoesNotAcceptABookForARemovedNote(t *testing.T) {
	t.Parallel()
	refresh, db, v := newRefresh(t, map[string]string{
		"Note.md": "---\ntitle: Note\n---\n\n# Note\n\nentropy\n",
	})
	vaulttest.WriteBook(t, v.Path, "library/A Book.epub")

	res, err := refresh.Execute(t.Context(), v, []string{"library/A Book.epub", "Note.md"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Removed) != 0 {
		t.Errorf("removed %v — the vault holds the book", res.Removed)
	}
	if !slices.Equal(res.Assets, []string{"library/A Book.epub"}) {
		t.Errorf("reported %v as sources of another kind", res.Assets)
	}
	if !slices.Equal(res.Indexed, []string{"Note.md"}) {
		t.Errorf("indexed %v", res.Indexed)
	}
	if !slices.Equal(res.GetChangedPaths(), []string{"Note.md"}) {
		t.Errorf("the caller received to look at %v", res.GetChangedPaths())
	}
	if got := titles(t, db, v, "entropy"); !slices.Equal(got, []string{"Note"}) {
		t.Errorf("the index holds %v", got)
	}
}

// TestABookThatWentLeavesTheIndex. A book is filed by kind and carries chunks
// that opens nothing.
func TestABookThatWentPreservesTheIndex(t *testing.T) {
	t.Parallel()
	refresh, db, v := newRefresh(t, map[string]string{
		"Note.md": "---\ntitle: Note\n---\n\n# Note\n",
	})
	const book = "library/A Book.epub"
	vaulttest.WriteBook(t, v.Path, book)
	if err := db.Chunks().Sources().SaveExtraction(t.Context(), v.ID, domain.SourceChunks{
		Source: domain.Source{
			FileStat:    domain.FileStat{Path: book, Kind: domain.KindFile, Size: 1, ModTime: time.Unix(0, 1)},
			ContentHash: "a-hash",
			Recipe:      "epub",
		},
		Chunks: []domain.Chunk{{Start: 0, Length: 19, Text: "a reversible engine"}},
	}); err != nil {
		t.Fatal(err)
	}
	if len(findResults(t, db, v, "reversible")) == 0 {
		t.Fatal("the book was not in the index to begin with")
	}

	if err := os.Remove(filepath.Join(v.Path, filepath.FromSlash(book))); err != nil {
		t.Fatal(err)
	}
	if _, err := refresh.Execute(t.Context(), v, []string{book}); err != nil {
		t.Fatal(err)
	}

	if found := findResults(t, db, v, "reversible"); len(found) != 0 {
		t.Errorf("the index answers with %d passages of a book the vault does not hold", len(found))
	}
	target, err := db.Chunks().Sources().GetSourcesUnder(t.Context(), v.ID, "library")
	if err != nil {
		t.Fatal(err)
	}
	if len(target) != 0 {
		t.Errorf("the index still holds %v", target)
	}
}

// TestARefreshedBookThatWentIsStillMissing checks that a second source type
// does not change what a missing path means.
func TestARefreshedBookThatWentIsStillMissing(t *testing.T) {
	t.Parallel()
	refresh, _, v := newRefresh(t, map[string]string{
		"Note.md": "---\ntitle: Note\n---\n\n# Note\n\nentropy\n",
	})

	res, err := refresh.Execute(t.Context(), v, []string{"library/Never Existed.epub"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.Removed, []string{"library/Never Existed.epub"}) {
		t.Errorf("removed %v", res.Removed)
	}
	if len(res.Assets) != 0 {
		t.Errorf("reported %v as sources the vault holds", res.Assets)
	}
}

// unreadableReaders answers one path with a failure that is not "gone" — a
// permission, a broken link, a device that went away.
type unreadableReaders struct {
	vaultport.VaultReaders
	unreadablePath string
}

func (u unreadableReaders) Open(vault domain.Vault) (vaultport.VaultReader, error) {
	reader, err := u.VaultReaders.Open(vault)
	if err != nil {
		return nil, err
	}
	return unreadableReader{VaultReader: reader, unreadablePath: u.unreadablePath}, nil
}

type unreadableReader struct {
	vaultport.VaultReader
	unreadablePath string
}

func (u unreadableReader) Read(ctx context.Context, path string) ([]byte, error) {
	if path == u.unreadablePath {
		return nil, fs.ErrPermission
	}
	return u.VaultReader.Read(ctx, path)
}

// TestOneUnreadableFileDoesNotCostTheRest. A watcher's event arrives once, so
// anything dropped alongside a failure is dropped until the next full scan.
func TestOneUnreadableFileDoesNotCostTheRest(t *testing.T) {
	t.Parallel()
	_, db, v := newRefresh(t, map[string]string{
		"Locked.md": "---\ntitle: Locked\n---\n\n# Locked\n\nentropy\n",
		"Note.md":   "---\ntitle: Note\n---\n\n# Note\n\nentropy\n",
	})

	for _, name := range []string{"Locked.md", "Note.md"} {
		body := "---\ntitle: " + name + " edited\n---\n\n# Edited\n\nentropy\n"
		if err := os.WriteFile(filepath.Join(v.Path, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	refresh := indexing.NewRefreshFrom(indexing.RefreshDeps{
		Readers: unreadableReaders{VaultReaders: vaultreader.Readers{}, unreadablePath: "Locked.md"}, Vaults: db.Vaults().Repository(), Notes: db.Notes().Repository(),
		Queries: db.Chunks().Sources(), Sources: db.Chunks().Sources(), Now: testsupport.GetMachine(),
		Ledger: indexing.NewLedger(),
	})

	res, err := refresh.Execute(t.Context(), v, []string{"Locked.md", "Note.md"})
	if err != nil {
		t.Fatalf("one unreadable file ended the refresh: %v", err)
	}
	if !slices.Equal(res.Unreadable, []string{"Locked.md"}) {
		t.Errorf("unreadable %v", res.Unreadable)
	}
	if !slices.Equal(res.Indexed, []string{"Note.md"}) {
		t.Errorf("indexed %v — the file that could be read was not", res.Indexed)
	}
	if got := titles(t, db, v, "entropy"); !slices.Equal(got, []string{"Locked", "Note.md edited"}) {
		t.Errorf("the index holds %v", got)
	}
}

// TestARefreshWritesInGroups. One event can name a whole folder, so the bound
// on what is held in memory and on the length of one write is the same one a
// scan keeps.
func TestARefreshWritesInGroups(t *testing.T) {
	t.Parallel()
	notes := map[string]string{}
	paths := make([]string, 0, 1200)
	for i := range 1200 {
		path := fmt.Sprintf("note-%04d.md", i)
		notes[path] = fmt.Sprintf("---\ntitle: Note %d\n---\n\n# Note %d\n\nentropy\n", i, i)
		paths = append(paths, path)
	}

	v := vaulttest.NewVault(t, notes)
	db := openIndex(t)
	content := &countingNotes{}
	refresh := indexing.NewRefreshFrom(indexing.RefreshDeps{
		Readers: vaultreader.Readers{}, Vaults: &vaultRows{}, Notes: content,
		Queries: db.Chunks().Sources(), Sources: db.Chunks().Sources(), Now: testsupport.GetMachine(),
		Ledger: indexing.NewLedger(),
	})

	if _, err := refresh.Execute(t.Context(), v, paths); err != nil {
		t.Fatal(err)
	}
	if content.groups < 3 {
		t.Errorf("wrote %d notes in %d groups, want groups of at most 500",
			content.notes, content.groups)
	}
	for _, size := range content.sizes {
		if size > 500 {
			t.Errorf("a group held %d notes", size)
		}
	}
	if content.notes != 1200 {
		t.Errorf("wrote %d notes of 1200", content.notes)
	}
}

// countingNotes records how a repository was written to, and stores nothing.
type countingNotes struct {
	groups int
	notes  int
	sizes  []int
}

func (c *countingNotes) Save(_ context.Context, _ domain.VaultID, notes []domain.NoteChunks) error {
	c.groups++
	c.notes += len(notes)
	c.sizes = append(c.sizes, len(notes))
	return nil
}

func (c *countingNotes) Remove(context.Context, domain.VaultID, []string) error { return nil }

// TestANoteThatVanishesMidReadKeepsItsRow. A file that is briefly absent is
// what an editor saving through a temporary file looks like, and the save that
// follows arrives as its own event.
func TestANoteThatVanishesMidReadKeepsItsRow(t *testing.T) {
	t.Parallel()
	_, db, v := newRefresh(t, map[string]string{
		"Note.md": "---\ntitle: Note\n---\n\n# Note\n\nentropy\n",
	})

	refresh := indexing.NewRefreshFrom(indexing.RefreshDeps{
		Readers: vanishingReaders{VaultReaders: vaultreader.Readers{}, vanishedVal: "Note.md"}, Vaults: db.Vaults().Repository(), Notes: db.Notes().Repository(),
		Queries: db.Chunks().Sources(), Sources: db.Chunks().Sources(), Now: testsupport.GetMachine(),
		Ledger: indexing.NewLedger(),
	})

	res, err := refresh.Execute(t.Context(), v, []string{"Note.md"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Removed) != 0 {
		t.Errorf("removed %v — it was there when it was looked at", res.Removed)
	}
	if got := titles(t, db, v, "entropy"); !slices.Equal(got, []string{"Note"}) {
		t.Errorf("the index holds %v", got)
	}
}

// savesCounted is the index's note repository, savesCounted the notes saved through it.
type savesCounted struct {
	noteport.NoteRepository
	saved atomic.Int32
}

func (c *savesCounted) Save(ctx context.Context, vaultID domain.VaultID, notes []domain.NoteChunks) error {
	c.saved.Add(checkedint.ClampInt32(len(notes)))
	return c.NoteRepository.Save(ctx, vaultID, notes)
}

const settledNote = "---\ntitle: Note\n---\n\n# Note\n\nentropy\n"

// countingRefresh is a refresh over a vault that was scanned: the refresh, the count of what it saved, the
// index and the vault.
type countingRefresh struct {
	refresh indexing.Refresh
	saves   *savesCounted
	db      *scanIndex
	vault   domain.Vault
}

func newCountingRefresh(t *testing.T, notes map[string]string) countingRefresh {
	t.Helper()
	v := vaulttest.NewVault(t, notes)
	for name := range notes {
		backdate(t, v, name)
	}
	db := openIndex(t)
	if _, err := scanner(vaultreader.Readers{}, db).Execute(t.Context(), v); err != nil {
		t.Fatal(err)
	}
	saves := &savesCounted{NoteRepository: db.Notes().Repository()}
	// The clock stops once the files are settled, so a file a test writes afterwards stays recent
	// however long the test takes.
	refresh := indexing.NewRefreshFrom(indexing.RefreshDeps{
		Readers: vaultreader.Readers{}, Vaults: db.Vaults().Repository(), Notes: saves,
		Queries: db.Chunks().Sources(), Sources: db.Chunks().Sources(), Now: testsupport.NewClockAt(testsupport.GetMachine().Now()),
		Ledger: indexing.NewLedger(),
	})

	return countingRefresh{refresh: refresh, saves: saves, db: db, vault: v}
}

func backdate(t *testing.T, v domain.Vault, name string) {
	t.Helper()
	pos := testsupport.GetMachine().Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(v.Path, name), pos, pos); err != nil {
		t.Fatal(err)
	}
}

func rewrite(t *testing.T, v domain.Vault, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(v.Path, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func refreshOne(t *testing.T, refresh indexing.Refresh, v domain.Vault, name string) indexing.RefreshResult {
	t.Helper()
	res, err := refresh.Execute(t.Context(), v, []string{name})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestAnUnchangedNoteIsReportedAsIndexedAndNotSavedAgain(t *testing.T) {
	t.Parallel()
	counting := newCountingRefresh(t, map[string]string{"Note.md": settledNote})
	refresh, saves, v := counting.refresh, counting.saves, counting.vault

	res := refreshOne(t, refresh, v, "Note.md")

	if !slices.Equal(res.Indexed, []string{"Note.md"}) {
		t.Errorf("indexed %v", res.Indexed)
	}
	if n := saves.saved.Load(); n != 0 {
		t.Errorf("%d notes were saved", n)
	}
}

func TestANoteEditedOutsideTheAppWithAnotherSizeIsIndexed(t *testing.T) {
	t.Parallel()
	counting := newCountingRefresh(t, map[string]string{"Note.md": settledNote})
	refresh, saves, db, v := counting.refresh, counting.saves, counting.db, counting.vault

	rewrite(t, v, "Note.md", settledNote+"more entropy\n")
	backdate(t, v, "Note.md")
	refreshOne(t, refresh, v, "Note.md")

	if n := saves.saved.Load(); n != 1 {
		t.Errorf("%d notes were saved", n)
	}
	if got := searchNotes(t, db, v, "more"); !slices.Equal(got, []string{"Note.md"}) {
		t.Errorf("the index finds %v", got)
	}
}

func TestRefresh_IndexesNoteWithChangedModTime(t *testing.T) {
	t.Parallel()
	counting := newCountingRefresh(t, map[string]string{"Note.md": settledNote})
	refresh, saves, db, v := counting.refresh, counting.saves, counting.db, counting.vault

	rewrite(t, v, "Note.md", "---\ntitle: Note\n---\n\n# Note\n\nenthalpy\n")
	pos := testsupport.GetMachine().Now().Add(-30 * time.Minute)
	if err := os.Chtimes(filepath.Join(v.Path, "Note.md"), pos, pos); err != nil {
		t.Fatal(err)
	}
	refreshOne(t, refresh, v, "Note.md")

	if n := saves.saved.Load(); n != 1 {
		t.Errorf("%d notes were saved", n)
	}
	if got := searchNotes(t, db, v, "enthalpy"); !slices.Equal(got, []string{"Note.md"}) {
		t.Errorf("the index finds %v", got)
	}
}

func TestForceSavesANoteTheIndexContainsAsItIs(t *testing.T) {
	t.Parallel()
	counting := newCountingRefresh(t, map[string]string{"Note.md": settledNote})
	refresh, saves, v := counting.refresh, counting.saves, counting.vault
	refresh.Force = true

	res := refreshOne(t, refresh, v, "Note.md")

	if !slices.Equal(res.Indexed, []string{"Note.md"}) {
		t.Errorf("indexed %v", res.Indexed)
	}
	if n := saves.saved.Load(); n != 1 {
		t.Errorf("%d notes were saved", n)
	}
}

func TestAWriteFollowedByTheWatchersRefreshIsIndexedOnce(t *testing.T) {
	t.Parallel()
	counting := newCountingRefresh(t, map[string]string{"Note.md": settledNote})
	refresh, saves, db, v := counting.refresh, counting.saves, counting.db, counting.vault

	rewrite(t, v, "Note.md", "---\ntitle: Note\n---\n\n# Note\n\nenthalpy\n")
	refreshOne(t, refresh, v, "Note.md")
	res := refreshOne(t, refresh, v, "Note.md")

	if !slices.Equal(res.Indexed, []string{"Note.md"}) {
		t.Errorf("the second refresh reported %v", res.Indexed)
	}
	if n := saves.saved.Load(); n != 1 {
		t.Errorf("%d notes were saved", n)
	}
	if got := searchNotes(t, db, v, "enthalpy"); !slices.Equal(got, []string{"Note.md"}) {
		t.Errorf("the index finds %v", got)
	}
}

func TestRefresh_IndexesSameSizeEditWithinMtimeGranularity(t *testing.T) {
	t.Parallel()
	counting := newCountingRefresh(t, map[string]string{"Note.md": settledNote})
	refresh, saves, db, v := counting.refresh, counting.saves, counting.db, counting.vault

	path := filepath.Join(v.Path, "Note.md")
	rewrite(t, v, "Note.md", "---\ntitle: Note\n---\n\n# Note\n\nenthalpy\n")
	refreshOne(t, refresh, v, "Note.md")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	rewrite(t, v, "Note.md", "---\ntitle: Note\n---\n\n# Note\n\nenthalpx\n")
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	refreshOne(t, refresh, v, "Note.md")

	if n := saves.saved.Load(); n != 2 {
		t.Errorf("%d notes were saved", n)
	}
	if got := searchNotes(t, db, v, "enthalpx"); !slices.Equal(got, []string{"Note.md"}) {
		t.Errorf("the index finds %v", got)
	}
}

func TestADeletedNoteIsRemovedWithoutBeingSaved(t *testing.T) {
	t.Parallel()
	counting := newCountingRefresh(t, map[string]string{"Note.md": settledNote})
	refresh, saves, db, v := counting.refresh, counting.saves, counting.db, counting.vault

	if err := os.Remove(filepath.Join(v.Path, "Note.md")); err != nil {
		t.Fatal(err)
	}
	res := refreshOne(t, refresh, v, "Note.md")

	if !slices.Equal(res.Removed, []string{"Note.md"}) || len(res.Indexed) != 0 {
		t.Errorf("removed %v, indexed %v", res.Removed, res.Indexed)
	}
	if n := saves.saved.Load(); n != 0 {
		t.Errorf("%d notes were saved", n)
	}
	if got := searchNotes(t, db, v, "entropy"); len(got) != 0 {
		t.Errorf("the index finds %v", got)
	}
}

// vaultRows is a VaultRepository that accepts every vault.
type vaultRows struct{}

func (*vaultRows) Register(context.Context, domain.VaultID) error { return nil }

func (*vaultRows) Unregister(context.Context, domain.VaultID) error { return nil }

func TestARefreshOfNoPathsOpensNothing(t *testing.T) {
	t.Parallel()
	w := newMemWorld()
	w.openErr = errMemory

	res, err := w.refresh().Execute(t.Context(), getMemVault(), nil)
	if err != nil {
		t.Fatalf("no paths were named, yet: %v", err)
	}
	if len(res.GetChangedPaths()) != 0 {
		t.Errorf("changed %v", res.GetChangedPaths())
	}
	if w.opens != 0 || w.registers != 0 {
		t.Errorf("opened %d times and registered %d times", w.opens, w.registers)
	}
}

func TestARefreshFailsWhenTheVaultCannotBeOpened(t *testing.T) {
	t.Parallel()
	w := newMemWorld()
	w.openErr = errMemory
	w.addNote("Note.md", "entropy", getMemBase().Add(-time.Hour))

	_, err := w.refresh().Execute(t.Context(), getMemVault(), []string{"Note.md"})
	if !errors.Is(err, errMemory) {
		t.Fatalf("got %v", err)
	}
	if w.registers != 0 {
		t.Errorf("the vault was registered %d times", w.registers)
	}
}

func TestARefreshFailsWhenTheVaultCannotBeRegistered(t *testing.T) {
	t.Parallel()
	w := newMemWorld()
	w.registerErr = errMemory
	w.addNote("Note.md", "entropy", getMemBase().Add(-time.Hour))

	_, err := w.refresh().Execute(t.Context(), getMemVault(), []string{"Note.md"})
	if !errors.Is(err, errMemory) {
		t.Fatalf("got %v", err)
	}
	if len(w.saves) != 0 {
		t.Errorf("saved %v", w.saves)
	}
}

func TestACanceledRefreshSavesNothing(t *testing.T) {
	t.Parallel()
	w := newMemWorld()
	w.addNote("Note.md", "entropy", getMemBase().Add(-time.Hour))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := w.refresh().Execute(ctx, getMemVault(), []string{"Note.md"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	if len(w.saves) != 0 {
		t.Errorf("saved %v", w.saves)
	}
}

func TestEveryNamedPathIsSortedIntoItsOutcome(t *testing.T) {
	t.Parallel()
	w := newMemWorld()
	old := getMemBase().Add(-time.Hour)
	w.addNote("Settled.md", "settled", old)
	w.index("Settled.md")
	w.files["Gone.md"] = &memFile{statErr: fs.ErrNotExist}
	w.files["Foreign.png"] = &memFile{statErr: edit.ErrNotANote}
	w.files["Locked.md"] = &memFile{statErr: fs.ErrPermission}
	w.addNote("Vanish.md", "vanish", old).readErr = fs.ErrNotExist
	w.addNote("Denied.md", "denied", old).readErr = fs.ErrPermission
	w.files["Book.epub"] = &memFile{fp: domain.FileStat{Path: "Book.epub", Kind: domain.KindFile, Size: 3, ModTime: old}}
	w.addNote("Edited.md", "edited", old)

	res := execute(t, w.refresh(),
		"Settled.md", "Gone.md", "Foreign.png", "Locked.md", "Vanish.md", "Denied.md", "Book.epub", "Edited.md")

	want := map[string][]string{
		"indexed":    {"Settled.md", "Edited.md"},
		"removed":    {"Gone.md"},
		"left alone": {"Foreign.png"},
		"unreadable": {"Locked.md", "Denied.md"},
		"assets":     {"Book.epub"},
	}
	got := map[string][]string{
		"indexed":    res.Indexed,
		"removed":    res.Removed,
		"left alone": res.LeftAlone,
		"unreadable": res.Unreadable,
		"assets":     res.Assets,
	}
	for name, paths := range want {
		if fmt.Sprint(got[name]) != fmt.Sprint(paths) {
			t.Errorf("%s: %v, want %v", name, got[name], paths)
		}
	}
	if changed := []string{"Settled.md", "Edited.md", "Gone.md"}; !slices.Equal(res.GetChangedPaths(), changed) {
		t.Errorf("the changed paths are %v, want %v", res.GetChangedPaths(), changed)
	}
	if fmt.Sprint(w.savedPaths()) != "[Edited.md]" {
		t.Errorf("saved %v", w.savedPaths())
	}
	if fmt.Sprint(w.removedNotes) != "[[Gone.md Foreign.png]]" {
		t.Errorf("took %v out of the note index", w.removedNotes)
	}
}

func TestARefreshFailsWhenTheIndexCannotSaveTheLastGroup(t *testing.T) {
	t.Parallel()
	w := newMemWorld()
	w.saveFailures = 1
	w.addNote("Note.md", "entropy", getMemBase().Add(-time.Hour))

	res, err := w.refresh().Execute(t.Context(), getMemVault(), []string{"Note.md"})
	if !errors.Is(err, errMemory) {
		t.Fatalf("got %v", err)
	}
	if len(res.Indexed) == 0 {
		t.Errorf("the result lost what was done before the failure")
	}
}

func TestARefreshFailsWhenTheIndexCannotSaveAFullGroup(t *testing.T) {
	t.Parallel()
	w := newMemWorld()
	w.saveFailures = 1
	paths := make([]string, 0, 1200)
	for i := range 1200 {
		path := fmt.Sprintf("note-%04d.md", i)
		w.addNote(path, "entropy", getMemBase().Add(-time.Hour))
		paths = append(paths, path)
	}

	res, err := w.refresh().Execute(t.Context(), getMemVault(), paths)
	if !errors.Is(err, errMemory) {
		t.Fatalf("got %v", err)
	}
	if len(res.Indexed) == 0 {
		t.Errorf("the result lost what was done before the failure")
	}
}

func TestARefreshFailsWhenTheIndexCannotRemoveANote(t *testing.T) {
	t.Parallel()
	w := newMemWorld()
	w.removeErr = errMemory
	w.files["Gone.md"] = &memFile{statErr: fs.ErrNotExist}

	res, err := w.refresh().Execute(t.Context(), getMemVault(), []string{"Gone.md"})
	if !errors.Is(err, errMemory) {
		t.Fatalf("got %v", err)
	}
	if len(res.Removed) == 0 {
		t.Errorf("the result lost what was done before the failure")
	}
}

func TestRefresh_ErrorsWhenSourceListingFailsForRemovedPath(t *testing.T) {
	t.Parallel()
	w := newMemWorld()
	w.queriesErr = errMemory
	w.files["Gone.md"] = &memFile{statErr: fs.ErrNotExist}

	res, err := w.refresh().Execute(t.Context(), getMemVault(), []string{"Gone.md"})
	if !errors.Is(err, errMemory) {
		t.Fatalf("got %v", err)
	}
	if len(res.Removed) == 0 {
		t.Errorf("the result lost what was done before the failure")
	}
}

func TestARefreshFailsWhenASourceCannotBeRemoved(t *testing.T) {
	t.Parallel()
	w := newMemWorld()
	w.sourcesErr = errMemory
	w.files["Gone"] = &memFile{statErr: fs.ErrNotExist}
	w.item["Gone"] = []domain.FileStat{{Path: "Gone/b.epub", Kind: domain.KindFile}}

	_, err := w.refresh().Execute(t.Context(), getMemVault(), []string{"Gone"})
	if !errors.Is(err, errMemory) {
		t.Fatalf("got %v", err)
	}
}

func TestRefresh_RemovedFolderRemovesSourcesByKind(t *testing.T) {
	t.Parallel()
	w := newMemWorld()
	w.files["Gone"] = &memFile{statErr: fs.ErrNotExist}
	w.item["Gone"] = []domain.FileStat{
		{Path: "Gone/a.md", Kind: domain.KindNote},
		{Path: "Gone/c.mp3", Kind: domain.KindFile},
		{Path: "Gone/b.epub", Kind: domain.KindFile},
	}

	execute(t, w.refresh(), "Gone")

	want := []sourceRemoval{
		{kind: domain.KindFile, paths: []string{"Gone/c.mp3", "Gone/b.epub"}},
	}
	if fmt.Sprint(w.removedSources) != fmt.Sprint(want) {
		t.Errorf("removed %v, want %v", w.removedSources, want)
	}
}

func TestACanceledRefreshReportsWhatItDidFirst(t *testing.T) {
	t.Parallel()
	w := newMemWorld()
	w.addNote("First.md", "entropy", getMemBase().Add(-time.Hour))
	w.addNote("Second.md", "entropy", getMemBase().Add(-time.Hour))
	ctx, cancel := context.WithCancel(t.Context())
	w.afterRead = cancel

	res, err := w.refresh().Execute(ctx, getMemVault(), []string{"First.md", "Second.md"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	if fmt.Sprint(res.Indexed) != "[First.md]" {
		t.Errorf("indexed %v", res.Indexed)
	}
}
