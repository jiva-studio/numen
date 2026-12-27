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

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/search"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
)

// changeFixture is a vault that can be both queried and written to, with the index
// kept current as a real caller would keep it.
type changeFixture struct {
	db    *index.DB
	vault domain.Vault
	index func(ctx context.Context, v domain.Vault, paths []string) error
}

func newIndexedVault(t *testing.T, notes map[string]string) (*index.DB, domain.Vault) {
	t.Helper()
	v := vaulttest.NewVault(t, notes)
	db, err := index.Open(t.Context(), indexfile.GetPath(t))
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)

	scan := indexing.NewScan(vaultreader.Readers{}, db.Vaults().Repository(), db.Notes().Repository(), db.Notes().Queries(), db.Maintenance(), db.Chunks().Sources())
	if _, err := scan.Execute(t.Context(), v); err != nil {
		t.Fatal(err)
	}
	return db, v
}

func openChangeFixture(t *testing.T, notes map[string]string) changeFixture {
	t.Helper()
	db, v := newIndexedVault(t, notes)
	refresh := indexing.NewRefreshFrom(indexing.RefreshDeps{
		Readers: vaultreader.Readers{}, Vaults: db.Vaults().Repository(), Notes: db.Notes().Repository(),
		Queries: db.Chunks().Sources(), Sources: db.Chunks().Sources(), Now: testsupport.NewClock(),
		Ledger: indexing.NewLedger(),
	})

	return changeFixture{
		db:    db,
		vault: v,
		index: func(ctx context.Context, v domain.Vault, paths []string) error {
			_, err := refresh.Execute(ctx, v, paths)
			return err
		},
	}
}

func (c changeFixture) search() search.Search {
	return search.New(c.db.Chunks().Search(), vaultreader.Readers{}, nil, nil, search.SourceStatus{})
}

func (c changeFixture) create() note.Create {
	return note.NewCreate(vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, c.db.Notes().Queries(), c.index, testsupport.NewClock(), testsupport.NewEntropy(), nil)
}

func (c changeFixture) moveDeps() note.MoveDeps {
	return note.MoveDeps{
		Readers: vaultreader.Readers{}, Writers: vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()},
		Links: c.db.Notes().Queries(), Names: c.db.Notes().Queries(), Sources: c.db.Chunks().Sources(), Index: c.index, Now: testsupport.NewClock(), Entropy: testsupport.NewEntropy(),
	}
}

func (c changeFixture) move() note.Move { return note.NewMove(c.moveDeps()) }

func (c changeFixture) remove() note.Remove {
	return note.NewRemove(
		vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, c.db.Notes().Queries(), c.db.Chunks().Sources(), c.db.Chunks().Sources(), c.index,
		nil,
	)
}

func (c changeFixture) newEditLinks() note.EditLinks {
	return note.NewEditLinks(
		vaultreader.Readers{}, vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, c.index, testsupport.NewClock(), testsupport.NewEntropy())
}

func (c changeFixture) listLinks(t *testing.T, path string) []domain.ResolvedLink {
	t.Helper()
	found, err := c.db.Notes().Queries().ListLinks(t.Context(), c.vault.ID, path)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func (c changeFixture) read(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(c.vault.Path, filepath.FromSlash(path)))
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(raw)
}

func TestACreatedNoteIsNamedAfterItsTitleAndFoundByIt(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{"other.md": "# Other\n"})

	created, err := c.create().Execute(t.Context(), c.vault, note.NewNote{
		Title: "Entropy", Body: "A measure of disorder.\n", Path: "physics",
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.Path != "physics/Entropy.md" {
		t.Errorf("want physics/Entropy.md, got %s", created.Path)
	}
	if created.ID == "" {
		t.Error("a note the application made carries an identifier")
	}
	if len(created.Shares) != 0 {
		t.Errorf("nothing else answers to this name: %v", created.Shares)
	}

	// The index is current before the caller is notified, so this finds it.
	found, err := c.search().Execute(t.Context(), c.vault, "disorder", search.Parameters{})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].Path != created.Path {
		t.Errorf("the new note is not searchable yet: %v", found)
	}
}

// A title that cannot be a filename still names the note, from the `title` key.
func TestATitleThatCannotBeAFilenameGoesIntoTheKey(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, nil)

	created, err := c.create().Execute(t.Context(), c.vault, note.NewNote{Title: "TCP/IP"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(created.Path, "TCP/IP") {
		t.Errorf("the slash made a folder: %s", created.Path)
	}
	if body := c.read(t, created.Path); !strings.Contains(body, "title: TCP/IP") {
		t.Errorf("the exact title is not in the note:\n%s", body)
	}

	displayed, err := c.db.Notes().Queries().GetNotes(t.Context(), c.vault.ID, []string{created.Path})
	if err != nil {
		t.Fatal(err)
	}
	if displayed[created.Path].Title != "TCP/IP" {
		t.Errorf("want the title back, got %q", displayed[created.Path].Title)
	}
}

func TestCreatingReturnsWhenTheNameIsAlreadyTaken(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{"archive/Entropy.md": "# Entropy\n"})

	created, err := c.create().Execute(t.Context(), c.vault, note.NewNote{Title: "Entropy"})
	if err != nil {
		t.Fatal(err)
	}
	if len(created.Shares) != 1 || created.Shares[0] != "archive/Entropy.md" {
		t.Errorf("want the note that already answers to the name, got %v", created.Shares)
	}
}

func TestCreate_RejectsExistingNote(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{"Entropy.md": "# Entropy\n"})

	_, err := c.create().Execute(t.Context(), c.vault, note.NewNote{Title: "Entropy"})
	if !errors.Is(err, vaultdomain.ErrAlreadyExists) {
		t.Fatalf("want ErrAlreadyExists, got %v", err)
	}
}

// A name is resolved at the moment it is requested: a note moves and the links
// written by its name follow it, unchanged.
func TestMovingPreservesLinksSavedByNameAlone(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{
		"Entropy.md": "# Entropy\n",
		"Heat.md":    "---\nlinks:\n  - to: Entropy\n    role: parent\n---\n# Heat\n",
	})
	moveWithoutRepair(t, c, "Entropy.md", "physics/Entropy.md", "Heat.md")

	found := c.listLinks(t, "Heat.md")
	if len(found) != 1 || found[0].To != "physics/Entropy.md" {
		t.Errorf("the link did not follow the note: %+v", found)
	}
}

// A note its title names is called that wherever its file goes, so the name a
// link is written by still finds it after the file is renamed.
func TestMove_RetitledNoteKeepsNameLinksResolving(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{
		"physics/Old.md": "---\ntitle: Entropy\n---\nA measure of disorder.\n",
		"Heat.md":        "---\nlinks:\n  - to: Old\n    role: parent\n---\n# Heat\n",
	})
	moveWithoutRepair(t, c, "physics/Old.md", "physics/Thermodynamics.md", "Heat.md")

	found := c.listLinks(t, "Heat.md")
	if len(found) != 1 || found[0].To != "physics/Thermodynamics.md" {
		t.Errorf("the link written by the name reaches %+v", found)
	}
}

// A `title` key names the note regardless of the filename, so a file renamed
// under it leaves the note named by its `title`.
func TestRenamingTheFileOfATitledNotePreservesTheTitleAlone(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{
		"physics/Entropy.md": "---\ntitle: Entropy\n---\nA measure of disorder.\n",
	})

	if _, err := c.move().Execute(t.Context(), c.vault, "physics/Entropy.md", "physics/Old.md"); err != nil {
		t.Fatal(err)
	}

	if got := c.title(t, "physics/Old.md"); got != "Entropy" {
		t.Errorf("the vault shows the note as %q, and the file says Entropy", got)
	}
	named, err := c.db.Notes().Queries().ListNamedPaths(t.Context(), c.vault.ID, "Entropy")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(named, []string{"physics/Old.md"}) {
		t.Errorf("the vault files %v under the name the note carries", named)
	}
}

// A note with neither a title nor a heading is called by its filename, so
// renaming the file renames the note, and a link written by the old name is
// written again by the new one.
func TestRenamingTheFileOfAnUntitledNoteNamesItByItsNewFilename(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{
		"physics/Old.md": "A measure of disorder.\n",
		"Heat.md":        "---\nlinks:\n  - to: Old\n    role: parent\n---\n# Heat\n",
	})

	moved, err := c.move().Execute(t.Context(), c.vault, "physics/Old.md", "physics/Entropy.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(moved.Repaired) != 1 || moved.Repaired[0] != "Heat.md" {
		t.Fatalf("want the note whose link stopped resolving, got %+v", moved)
	}
	if body := c.read(t, "Heat.md"); !strings.Contains(body, "to: Entropy") {
		t.Errorf("the repair writes the new name:\n%s", body)
	}

	found := c.listLinks(t, "Heat.md")
	if len(found) != 1 || found[0].To != "physics/Entropy.md" {
		t.Errorf("the repaired link reaches %+v", found)
	}

	// The note answers to the name it is filed under now, wherever a link
	// naming it is written.
	named, err := c.db.Notes().Queries().ListNamedPaths(t.Context(), c.vault.ID, "Entropy")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(named, "physics/Entropy.md") {
		t.Errorf("the vault files %v under the name", named)
	}
}

// A link written as a path is the one that can break. A note its filename names
// is called by the filename it lands under, so neither the path nor the name
// finds it any more — and the repair writes the new name, which survives every
// later move.
func TestMovingRepairsALinkThatStoppedResolving(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{
		"physics/Entropy.md": "A measure of disorder.\n",
		"physics/Heat.md":    "---\nlinks:\n  - to: physics/Entropy.md\n    role: parent\n---\n# Heat\n",
	})

	moved, err := c.move().Execute(t.Context(), c.vault, "physics/Entropy.md", "archive/Thermodynamics.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(moved.Repaired) != 1 || moved.Repaired[0] != "physics/Heat.md" {
		t.Fatalf("want the note whose link broke, got %+v", moved)
	}

	body := c.read(t, "physics/Heat.md")
	if strings.Contains(body, "physics/Entropy.md") {
		t.Errorf("the broken path is still written:\n%s", body)
	}
	if !strings.Contains(body, "to: Thermodynamics") {
		t.Errorf("the repair writes the new name:\n%s", body)
	}

	found := c.listLinks(t, "physics/Heat.md")
	if len(found) != 1 || found[0].To != "archive/Thermodynamics.md" {
		t.Errorf("the repaired link does not reach the note: %+v", found)
	}
}

// A link that resolves to a different note of the same name is not broken, so it
// is left unchanged: which of two notes with one name it means is the user's choice.
func TestMovingPreservesALinkThatNowMeansAnotherNote(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{
		"physics/Entropy.md":   "# Entropy\n",
		"chemistry/Entropy.md": "# Entropy\n",
		"chemistry/Heat.md":    "---\nlinks:\n  - to: physics/Entropy.md\n    role: parent\n---\n# Heat\n",
	})
	moveWithoutRepair(t, c, "physics/Entropy.md", "archive/Entropy.md", "chemistry/Heat.md")
	if to := c.listLinks(t, "chemistry/Heat.md")[0].To; to != "chemistry/Entropy.md" {
		t.Errorf("the link reaches %q", to)
	}
}

// The note lands under a name another note already uses, and a name is
// resolved as an exact path from the root first. The repair writes the path,
// which resolves to the moved note.
func TestRepairingALinkWritesThePathWhereTheNameIsShared(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{
		"Entropy.md":      "# Entropy\n",
		"physics/Heat.md": "# Heat\n",
		"Ref.md":          "---\nlinks:\n  - to: physics/Heat.md\n    role: parent\n---\n# Ref\n",
	})

	moved, err := c.move().Execute(t.Context(), c.vault, "physics/Heat.md", "archive/Entropy.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(moved.Repaired) != 1 || moved.Repaired[0] != "Ref.md" {
		t.Fatalf("want the note whose link broke, got %+v", moved)
	}
	if to := c.listLinks(t, "Ref.md")[0].To; to != "archive/Entropy.md" {
		t.Errorf("the repaired link reaches %q", to)
	}
}

func TestRemovingInsertsTheNoteInTheTrashAndOutOfTheIndex(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{
		"Entropy.md": "# Entropy\n\nA measure of disorder.\n",
		"Heat.md":    "---\nlinks:\n  - to: Entropy\n    role: parent\n---\n# Heat\n",
	})

	removeToTrash(t, c, "Entropy.md", "Heat.md")
	if _, err := os.Stat(filepath.Join(c.vault.Path, ".trash", "Entropy.md")); err != nil {
		t.Errorf("the note is not in the trash: %v", err)
	}

	checkNoNoteMentions(t, c, "disorder")
}

func TestRemovingRemadeNoteInsertsItInTrashWithSuffix(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{
		"Entropy.md": "# Entropy\n\nA measure of disorder.\n",
	})

	removed1, err := c.remove().Execute(t.Context(), c.vault, "Entropy.md")
	if err != nil {
		t.Fatal(err)
	}
	if removed1.Trashed != ".trash/Entropy.md" {
		t.Fatalf("want .trash/Entropy.md, got %q", removed1.Trashed)
	}

	_, err = c.create().Execute(t.Context(), c.vault, note.NewNote{
		Title: "Entropy", Body: "New Entropy content\n",
	})
	if err != nil {
		t.Fatal(err)
	}

	removed2, err := c.remove().Execute(t.Context(), c.vault, "Entropy.md")
	if err != nil {
		t.Fatalf("remove remade note failed: %v", err)
	}
	if removed2.Trashed != ".trash/Entropy-2.md" {
		t.Fatalf("want .trash/Entropy-2.md, got %q", removed2.Trashed)
	}
	if _, err := os.Stat(filepath.Join(c.vault.Path, ".trash", "Entropy-2.md")); err != nil {
		t.Errorf("the second note is not in the trash: %v", err)
	}
}

// A folder goes to the trash whole, in one move, and the notes that pointed
// into it are named. A note that went with the folder points at nothing from
// the trash, so it is not among them.
func TestRemovingAFolderConsumesWhatIsBelowItAndNamesTheLinksLeft(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{
		"physics/Entropy.md": "# Entropy\n\nA measure of disorder.\n",
		"physics/Heat.md":    "---\nlinks:\n  - to: Entropy\n    role: parent\n---\n# Heat\n",
		"Outside.md":         "---\nlinks:\n  - to: Entropy\n    role: parent\n---\n# Outside\n",
	})

	removeToTrash(t, c, "physics", "Outside.md")
	for _, path := range []string{"Entropy.md", "Heat.md"} {
		if _, err := os.Stat(filepath.Join(c.vault.Path, ".trash", "physics", path)); err != nil {
			t.Errorf("%s is not in the trash: %v", path, err)
		}
	}

	checkNoNoteMentions(t, c, "disorder")
}

func TestLinkingWritesTheIdentifierTheNoteDidNotHave(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{
		"Entropy.md": "# Entropy\n",
		"Heat.md":    "# Heat\n",
	})

	if _, err := c.newEditLinks().Add(t.Context(), c.vault, "Heat.md", domain.FileStat{}, domain.Link{
		Target: domain.Address{Scheme: domain.SchemeName, Value: "Entropy"},
		Role:   domain.RoleParent,
		Label:  "follows from",
	}); err != nil {
		t.Fatal(err)
	}

	body := c.read(t, "Heat.md")
	if !strings.Contains(body, "to: Entropy") || !strings.Contains(body, "role: parent") {
		t.Errorf("the link is not written:\n%s", body)
	}
	if !strings.Contains(body, "id: ") {
		t.Errorf("editing a note is when it gets an identifier:\n%s", body)
	}
	if !strings.Contains(body, "# Heat") {
		t.Errorf("the prose was lost:\n%s", body)
	}

	found := c.listLinks(t, "Heat.md")
	if len(found) != 1 || found[0].To != "Entropy.md" {
		t.Errorf("the link does not reach the note: %+v", found)
	}
}

func TestPointingANoteAtAPlaceBelowATypeReplacesTheEntryItHad(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{
		"Sanskrit.md": "# Sanskrit\n",
		"Slow.md":     "# Slow going\n",
		"Roots.md": "---\ntype: sample\nlinks:\n  - to: Sanskrit\n    role: ref\n    type: preset\n" +
			"  - to: Grammar\n    role: parent\n---\n# Roots\n",
	})

	pos, err := c.newEditLinks().SetLink(t.Context(), c.vault, "Roots.md", note.LinkPoint{Of: "preset",
		To: domain.Address{Scheme: domain.SchemeName, Value: "Slow"}, Role: domain.RoleRef})
	if err != nil {
		t.Fatal(err)
	}
	if pos.IsZero() {
		t.Error("the write says nothing about the file it made")
	}

	body := c.read(t, "Roots.md")
	if strings.Contains(body, "to: Sanskrit") || !strings.Contains(body, "to: Slow") {
		t.Errorf("the entry did not move:\n%s", body)
	}
	if !strings.Contains(body, "  - to: Grammar\n    role: parent\n") {
		t.Errorf("the other entry was rewritten:\n%s", body)
	}
	if !strings.Contains(body, "id: ") {
		t.Errorf("editing a note is when it gets an identifier:\n%s", body)
	}

	named := 0
	for _, link := range c.listLinks(t, "Roots.md") {
		if link.Type != "preset" {
			continue
		}
		named++
		if link.To != "Slow.md" {
			t.Errorf("the entry reaches %q", link.To)
		}
	}
	if named != 1 {
		t.Errorf("the note names %d places under the type", named)
	}
}

func TestRemovingALinkPreservesTheOtherNoteAlone(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{
		"Entropy.md": "# Entropy\n",
		"Heat.md": "---\nlinks:\n  - to: Entropy\n    role: parent\n" +
			"  - to: Work\n    role: jump\n---\n# Heat\n",
		"Work.md": "# Work\n",
	})
	before := c.read(t, "Entropy.md")

	if _, err := c.newEditLinks().Remove(t.Context(), c.vault, "Heat.md",
		domain.LinkKey{Target: domain.Address{Scheme: domain.SchemeName, Value: "Entropy"}},
		domain.FileStat{}); err != nil {
		t.Fatal(err)
	}

	body := c.read(t, "Heat.md")
	if strings.Contains(body, "to: Entropy") {
		t.Errorf("the link is still there:\n%s", body)
	}
	if !strings.Contains(body, "to: Work") {
		t.Errorf("the other link was taken with it:\n%s", body)
	}
	if got := c.read(t, "Entropy.md"); got != before {
		t.Errorf("the note at the other end was written to")
	}
}

func TestWrite_RejectsStaleEdit(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{"Entropy.md": "# Entropy\n"})
	writing := note.NewWrite(
		vaultreader.Readers{}, vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, c.index, testsupport.NewClock(), testsupport.NewEntropy(),
		nil,
	)

	reader, err := (vaultreader.Readers{}).Open(c.vault)
	if err != nil {
		t.Fatal(err)
	}
	stale, err := reader.StatFile(t.Context(), "Entropy.md")
	if err != nil {
		t.Fatal(err)
	}

	// Another writer gets there first.
	if _, err := writing.Execute(t.Context(), c.vault, "Entropy.md", "# Entropy\n\nTheirs.\n", domain.FileStat{}); err != nil {
		t.Fatal(err)
	}

	_, err = writing.Execute(t.Context(), c.vault, "Entropy.md", "# Entropy\n\nMine.\n", stale)
	if !errors.Is(err, edit.ErrStale) {
		t.Fatalf("want ErrStale, got %v", err)
	}
	if body := c.read(t, "Entropy.md"); !strings.Contains(body, "Theirs.") {
		t.Errorf("the failed write landed anyway:\n%s", body)
	}
}

// A caller that wrote a note and writes it again presents the file stat its
// own write answered with. Holding the one it read would leave every session
// with one write in it.
func TestAWriteFollowsAWriteWithNoReadBetween(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{"Entropy.md": "# Entropy\n"})
	writing := note.NewWrite(
		vaultreader.Readers{}, vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, c.index, testsupport.NewClock(), testsupport.NewEntropy(),
		nil,
	)

	reader, err := (vaultreader.Readers{}).Open(c.vault)
	if err != nil {
		t.Fatal(err)
	}
	read, err := reader.StatFile(t.Context(), "Entropy.md")
	if err != nil {
		t.Fatal(err)
	}
	read.Hash = domain.HashContent([]byte("# Entropy\n"))

	pos, err := writing.Execute(t.Context(), c.vault, "Entropy.md", "# Entropy\n\nOne.\n", read)
	if err != nil {
		t.Fatal(err)
	}
	if pos.IsZero() {
		t.Fatal("the write answered with no fingerprint")
	}

	if _, err := writing.Execute(
		t.Context(), c.vault, "Entropy.md", "# Entropy\n\nTwo.\n", pos,
	); err != nil {
		t.Fatalf("the write after a write failed: %v", err)
	}
	if body := c.read(t, "Entropy.md"); !strings.Contains(body, "Two.") {
		t.Errorf("the second write did not land:\n%s", body)
	}
}

func moveWithoutRepair(t *testing.T, c changeFixture, from, to, linking string) {
	t.Helper()
	before := c.read(t, linking)
	moved, err := c.move().Execute(t.Context(), c.vault, from, to)
	if err != nil {
		t.Fatal(err)
	}
	if len(moved.Repaired) != 0 {
		t.Errorf("the links still reach the note, so nothing is repaired: %+v", moved.Repaired)
	}
	if got := c.read(t, linking); got != before {
		t.Errorf("the note that pointed at it was rewritten\n want %q\n  got %q", before, got)
	}
}

func removeToTrash(t *testing.T, c changeFixture, path, dangling string) {
	t.Helper()
	removed, err := c.remove().Execute(t.Context(), c.vault, path)
	if err != nil {
		t.Fatal(err)
	}
	if removed.Trashed != ".trash/"+path {
		t.Errorf("want %s kept under its own path, got %q", path, removed.Trashed)
	}
	if len(removed.Dangling) != 1 || removed.Dangling[0] != dangling {
		t.Errorf("want the note left pointing at nothing, got %v", removed.Dangling)
	}
}

func checkNoNoteMentions(t *testing.T, c changeFixture, word string) {
	t.Helper()
	found, err := c.search().Execute(t.Context(), c.vault, word, search.Parameters{})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 0 {
		t.Errorf("a removed note is still in the index: %v", found)
	}
}
