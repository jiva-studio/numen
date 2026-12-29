package note_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/port/noteport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/search"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

// trashSources is the index saying which sources sit under a path.
type trashSources struct {
	note.SourcesUnder
	underCtx []domain.FileStat
	err      error
}

func (s trashSources) GetSourcesUnder(context.Context, domain.VaultID, string) ([]domain.FileStat, error) {
	return s.underCtx, s.err
}

// trashLinks is the index reporting which notes point at a path, and recording
// which paths it was queried for.
type trashLinks struct {
	noteport.LinkQueries
	pointing  map[string][]domain.ResolvedLink
	err       error
	requested *[]string
}

func (l trashLinks) ListBacklinks(_ context.Context, _ domain.VaultID, to string) ([]domain.ResolvedLink, error) {
	*l.requested = append(*l.requested, to)
	return l.pointing[to], l.err
}

// trashWriter is a vault whose move and remove return the results configured for them.
type trashWriter struct {
	vaultport.FileMover
	move   func(from, to string) error
	remove func(path string) error
}

func (w trashWriter) Move(_ context.Context, from, to string) error { return w.move(from, to) }

func (w trashWriter) Remove(_ context.Context, path string) error { return w.remove(path) }

type trashWriters struct {
	writer  trashWriter
	openErr error
}

func (w trashWriters) OpenFileMover(domain.Vault) (vaultport.FileMover, error) {
	return w.writer, w.openErr
}

func (trashWriters) LockMove(context.Context, domain.Vault) (func(), error) { return func() {}, nil }

// trashScene is one removal with every vault call faked.
type trashScene struct {
	sources   trashSources
	links     trashLinks
	writers   trashWriters
	moves     *[]string
	requested *[]string
	updated   *[][]string
	levelErr  error
}

func newTrashScene() *trashScene {
	moves, request, updated := &[]string{}, &[]string{}, &[][]string{}
	tr := &trashScene{moves: moves, requested: request, updated: updated}
	tr.sources = trashSources{}
	tr.links = trashLinks{requested: request}
	tr.writers = trashWriters{writer: trashWriter{
		move: func(_, to string) error {
			*moves = append(*moves, to)
			return nil
		},
		remove: func(string) error { return nil },
	}}
	return tr
}

func (tr *trashScene) remove() note.Remove {
	return note.NewRemove(tr.writers, tr.links, tr.sources, tr.sources, func(_ context.Context, _ domain.Vault, paths []string) error {
		*tr.updated = append(*tr.updated, slices.Clone(paths))
		return tr.levelErr
	},
		nil,
	)
}

func noteAt(path string) domain.FileStat {
	return domain.FileStat{Path: path, Kind: domain.KindNote}
}

func TestRemovingStopsWhenTheIndexCannotSayWhatIsBelowThePath(t *testing.T) {
	t.Parallel()
	tr := newTrashScene()
	broken := errors.New("the index is gone")
	tr.sources.err = broken

	got, err := tr.remove().Execute(t.Context(), domain.Vault{}, "Entropy.md")
	if !errors.Is(err, broken) {
		t.Fatalf("want the index's own error, got %v", err)
	}
	if got.Path != "Entropy.md" {
		t.Errorf("the answer lost the path: %+v", got)
	}
	if len(*tr.moves) != 0 {
		t.Errorf("a note was moved with nothing known about it: %v", *tr.moves)
	}
}

func TestRemove_StopsWhenLinksQueryFails(t *testing.T) {
	t.Parallel()
	tr := newTrashScene()
	tr.sources.underCtx = []domain.FileStat{noteAt("Entropy.md")}
	broken := errors.New("the index is gone")
	tr.links.err = broken

	got, err := tr.remove().Execute(t.Context(), domain.Vault{}, "Entropy.md")
	if !errors.Is(err, broken) {
		t.Fatalf("want the index's own error, got %v", err)
	}
	if got.Path != "Entropy.md" {
		t.Errorf("the answer lost the path: %+v", got)
	}
	if len(*tr.moves) != 0 {
		t.Errorf("a note was moved before its links were known: %v", *tr.moves)
	}
}

// Only a note has links, so nothing else under a folder is queried.
func TestRemove_QueriesBacklinksForNotesOnly(t *testing.T) {
	t.Parallel()
	tr := newTrashScene()
	tr.sources.underCtx = []domain.FileStat{
		{Path: "physics/figure.epub", Kind: domain.KindFile},
		noteAt("physics/Entropy.md"),
	}
	tr.links.pointing = map[string][]domain.ResolvedLink{
		"physics/figure.epub": {{From: "Outside.md"}},
	}

	got, err := tr.remove().Execute(t.Context(), domain.Vault{}, "physics")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"physics/Entropy.md"}; !slices.Equal(*tr.requested, want) {
		t.Errorf("asked about %v, want %v", *tr.requested, want)
	}
	if len(got.Dangling) != 0 {
		t.Errorf("a note was left pointing at a file that is not a note: %v", got.Dangling)
	}
}

// The trash takes the note under the first name that is free, counting up from
// two.
func TestTheTrashNumbersACopyFromTwoUpward(t *testing.T) {
	t.Parallel()
	tr := newTrashScene()
	tr.writers.writer.move = func(_, to string) error {
		*tr.moves = append(*tr.moves, to)
		switch {
		case len(*tr.moves) < 4:
			return vault.ErrAlreadyExists
		case len(*tr.moves) < 150:
			return nil
		}
		return errors.New("the trash was queried too many times")
	}

	got, err := tr.remove().Execute(t.Context(), domain.Vault{}, "Entropy.md")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{".trash/Entropy.md", ".trash/Entropy-2.md", ".trash/Entropy-3.md", ".trash/Entropy-4.md"}
	if !slices.Equal(*tr.moves, want) {
		t.Errorf("the note was offered to the trash as %v, want %v", *tr.moves, want)
	}
	if got.Trashed != ".trash/Entropy-4.md" {
		t.Errorf("want the last name offered, got %q", got.Trashed)
	}
}

// A trash that already holds a hundred copies is full: the hundredth is the
// last name tried.
func TestRemove_FullTrashFailsAfter100Names(t *testing.T) {
	t.Parallel()
	tr := newTrashScene()
	tr.writers.writer.move = func(_, to string) error {
		*tr.moves = append(*tr.moves, to)
		return vault.ErrAlreadyExists
	}

	got, err := tr.remove().Execute(t.Context(), domain.Vault{}, "Entropy.md")
	if err == nil || !strings.Contains(err.Error(), "the trash already has 100 files of that name") {
		t.Fatalf("want the trash refusing, got %v", err)
	}
	if len(*tr.moves) != 100 {
		t.Errorf("the trash was offered the note %d times, want 100", len(*tr.moves))
	}
	if got.Path != "Entropy.md" || got.Trashed != "" {
		t.Errorf("the answer to a rejected removal is %+v", got)
	}
	if len(*tr.updated) != 0 {
		t.Errorf("the index was updated for a note that is still there: %v", *tr.updated)
	}
}

func TestRemovingLevelsTheIndexAtEachSourceThatWent(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		path     string
		underCtx []domain.FileStat
		want     []string
	}{
		"a note": {"Entropy.md", []domain.FileStat{noteAt("Entropy.md")}, []string{"Entropy.md"}},
		"a folder with one note": {
			"physics", []domain.FileStat{noteAt("physics/Entropy.md")}, []string{"physics/Entropy.md"},
		},
		"a folder with two": {
			"physics",
			[]domain.FileStat{noteAt("physics/Entropy.md"), noteAt("physics/Heat.md")},
			[]string{"physics/Entropy.md", "physics/Heat.md"},
		},
		"a path the index knows nothing under": {"physics", nil, []string{"physics"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tr := newTrashScene()
			tr.sources.underCtx = tc.underCtx

			if _, err := tr.remove().Execute(t.Context(), domain.Vault{}, tc.path); err != nil {
				t.Fatal(err)
			}
			if len(*tr.updated) != 1 || !slices.Equal((*tr.updated)[0], tc.want) {
				t.Errorf("the index was updated at %v, want one call at %v", *tr.updated, tc.want)
			}
		})
	}
}

// A note that went with its target has nothing left to reach from, and the
// notes after it are still named.
func TestRemovingNamesTheNotesAfterOneThatWentWithTheFolder(t *testing.T) {
	t.Parallel()
	tr := newTrashScene()
	tr.sources.underCtx = []domain.FileStat{noteAt("physics/A.md"), noteAt("physics/B.md")}
	tr.links.pointing = map[string][]domain.ResolvedLink{
		"physics/A.md": {{From: "physics/B.md"}},
		"physics/B.md": {{From: "Outside.md"}},
	}

	got, err := tr.remove().Execute(t.Context(), domain.Vault{}, "physics")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"Outside.md"}; !slices.Equal(got.Dangling, want) {
		t.Errorf("left pointing at nothing: %v, want %v", got.Dangling, want)
	}
}

func TestAMoveThatFailsOtherwiseThanByAnOccupiedNameIsReported(t *testing.T) {
	t.Parallel()
	tr := newTrashScene()
	tr.writers.writer.move = func(string, string) error { return fs.ErrNotExist }

	_, err := tr.remove().Execute(t.Context(), domain.Vault{}, "Entropy.md")
	if !errors.Is(err, edit.ErrNoNote) {
		t.Fatalf("want ErrNoNote, got %v", err)
	}
}

// Without an index to level, a removal is the move alone.
func TestRemovingWithNoIndexIsTheMoveAlone(t *testing.T) {
	t.Parallel()
	tr := newTrashScene()
	tr.sources.underCtx = []domain.FileStat{noteAt("Entropy.md")}
	removing := note.NewRemove(tr.writers, tr.links, tr.sources, tr.sources, nil, nil)

	got, err := removing.Execute(t.Context(), domain.Vault{}, "Entropy.md")
	if err != nil {
		t.Fatal(err)
	}
	if got.Trashed != ".trash/Entropy.md" {
		t.Errorf("want the note in the trash, got %q", got.Trashed)
	}
	if _, err := removing.Destroy(t.Context(), domain.Vault{}, "Entropy.md"); err != nil {
		t.Fatalf("a destroy with no index failed: %v", err)
	}
	if len(*tr.updated) != 0 {
		t.Errorf("an index that was not given was updated: %v", *tr.updated)
	}
}

// The file is gone and the index is not level: the response reports both.
func TestRemove_ReportsIndexFailureWithRemoval(t *testing.T) {
	t.Parallel()
	tr := newTrashScene()
	tr.sources.underCtx = []domain.FileStat{noteAt("Entropy.md")}
	tr.links.pointing = map[string][]domain.ResolvedLink{"Entropy.md": {{From: "Heat.md"}}}
	broken := errors.New("the index is gone")
	tr.levelErr = broken

	got, err := tr.remove().Execute(t.Context(), domain.Vault{}, "Entropy.md")
	if !errors.Is(err, edit.ErrIndexOutdated) || !errors.Is(err, broken) {
		t.Fatalf("want the index's error said as an outdated index, got %v", err)
	}
	if got.Trashed != ".trash/Entropy.md" || !slices.Equal(got.Dangling, []string{"Heat.md"}) {
		t.Errorf("the removal that landed is not reported: %+v", got)
	}

	destroyed, err := tr.remove().Destroy(t.Context(), domain.Vault{}, "Entropy.md")
	if !errors.Is(err, edit.ErrIndexOutdated) || !errors.Is(err, broken) {
		t.Fatalf("want the index's error said as an outdated index, got %v", err)
	}
	if !slices.Equal(destroyed.Dangling, []string{"Heat.md"}) {
		t.Errorf("the destroy that landed is not reported: %+v", destroyed)
	}
}

func TestAFailureToOpenTheVaultForWritingKeepsThePathInTheAnswer(t *testing.T) {
	t.Parallel()
	tr := newTrashScene()
	broken := errors.New("the vault is read-only")
	tr.writers.openErr = broken

	got, err := tr.remove().Execute(t.Context(), domain.Vault{}, "Entropy.md")
	if !errors.Is(err, broken) || got.Path != "Entropy.md" {
		t.Errorf("want the error of the vault and the path, got %+v and %v", got, err)
	}
	got, err = tr.remove().Destroy(t.Context(), domain.Vault{}, "Entropy.md")
	if !errors.Is(err, broken) || got.Path != "Entropy.md" {
		t.Errorf("want the error of the vault and the path, got %+v and %v", got, err)
	}
	if len(*tr.moves) != 0 {
		t.Errorf("a note was moved in a vault that cannot be written: %v", *tr.moves)
	}
}

func TestAMoveThatFailsKeepsThePathInTheAnswer(t *testing.T) {
	t.Parallel()
	tr := newTrashScene()
	tr.writers.writer.move = func(string, string) error { return errors.New("the disk is gone") }

	got, err := tr.remove().Execute(t.Context(), domain.Vault{}, "Entropy.md")
	if err == nil || got.Path != "Entropy.md" {
		t.Errorf("want an error beside the path, got %+v and %v", got, err)
	}
}

func TestDestroy_StopsWhenLinksQueryFails(t *testing.T) {
	t.Parallel()
	tr := newTrashScene()
	broken := errors.New("the index is gone")
	tr.links.err = broken
	removed := false
	tr.writers.writer.remove = func(string) error {
		removed = true
		return nil
	}

	got, err := tr.remove().Destroy(t.Context(), domain.Vault{}, "Entropy.md")
	if !errors.Is(err, broken) || got.Path != "Entropy.md" {
		t.Errorf("want the index's error beside the path, got %+v and %v", got, err)
	}
	if removed {
		t.Error("the file was destroyed before its links were known")
	}
}

func TestDestroyingReportsAFileThatCannotBeRemoved(t *testing.T) {
	t.Parallel()
	tr := newTrashScene()
	tr.writers.writer.remove = func(string) error { return fs.ErrNotExist }

	got, err := tr.remove().Destroy(t.Context(), domain.Vault{}, "Entropy.md")
	if !errors.Is(err, edit.ErrNoNote) || got.Path != "Entropy.md" {
		t.Errorf("want ErrNoNote beside the path, got %+v and %v", got, err)
	}
	if len(*tr.updated) != 0 {
		t.Errorf("the index was updated for a file that is still there: %v", *tr.updated)
	}
}

func (s trashSources) MoveVersions(context.Context, domain.VaultID, string, string) error { return nil }

func (s trashSources) ReleaseVersions(context.Context, domain.VaultID, string) error { return nil }

// A removal the index did not follow keeps the file in the trash and says the index is outdated.
func TestRemoveFile_ReportsTheIndexDidNotFollow(t *testing.T) {
	t.Parallel()
	tr := newTrashScene()
	tr.sources.underCtx = []domain.FileStat{noteAt("Entropy.md")}
	tr.levelErr = errors.New("the index is gone")
	remove := tr.remove()
	got, isOutdated, err := note.NewRemoveFile(&remove).Execute(t.Context(), domain.Vault{}, "Entropy.md")
	if !isOutdated {
		t.Errorf("want the index reported outdated, got followed (err %v)", err)
	}
	if got.Trashed != ".trash/Entropy.md" {
		t.Errorf("want the note in the trash, got %q", got.Trashed)
	}
}

// A removal the index followed is reported as followed, so the report can clear what it showed before.
func TestRemoveFile_ReportsTheIndexFollowed(t *testing.T) {
	t.Parallel()
	tr := newTrashScene()
	tr.sources.underCtx = []domain.FileStat{noteAt("Entropy.md")}
	remove := tr.remove()
	_, isOutdated, err := note.NewRemoveFile(&remove).Execute(t.Context(), domain.Vault{}, "Entropy.md")
	if err != nil {
		t.Fatal(err)
	}
	if isOutdated {
		t.Error("want the index reported followed, got outdated")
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

// Removing a note deletes it from the vault. Removing a note that does not
// exist reports it as missing, not as a vault failure.
func TestRemovingReturnsWhenThereIsNoSuchNote(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{"Old.md": "# Old\n"})
	remove := note.NewRemove(vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, c.db.Notes().Queries(), c.db.Chunks().Sources(), c.db.Chunks().Sources(), c.index, nil)

	if _, err := remove.Execute(t.Context(), c.vault, "Missing.md"); !errors.Is(err, edit.ErrNoNote) {
		t.Errorf("want ErrNoNote, got %v", err)
	}
}
