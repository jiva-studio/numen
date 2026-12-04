package note_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
	"github.com/jiva-studio/numen/libs/shared/note/markdown"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/noteport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

func isolate(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
}

// staleLinks behaves as the index, except that it can fail or return no links.
type staleLinks struct {
	noteport.LinkQueries
	backlinksErr error
	linksErr     error
	isLinksEmpty bool
	emptyFor     string
}

func (f staleLinks) ListBacklinks(ctx context.Context, id domain.VaultID, to string) ([]domain.ResolvedLink, error) {
	if f.backlinksErr != nil {
		return nil, f.backlinksErr
	}
	return f.LinkQueries.ListBacklinks(ctx, id, to)
}

func (f staleLinks) ListLinks(ctx context.Context, id domain.VaultID, from string) ([]domain.ResolvedLink, error) {
	if f.linksErr != nil {
		return nil, f.linksErr
	}
	if f.isLinksEmpty || from == f.emptyFor {
		return nil, nil
	}
	return f.LinkQueries.ListLinks(ctx, id, from)
}

// failingNames is a vault that cannot say which notes share a name.
type failingNames struct{ err error }

func (f failingNames) ListNamedPaths(context.Context, domain.VaultID, string) ([]string, error) {
	return nil, f.err
}

// failingWriters behaves as the filesystem writers, except that it can fail on
// open (on the nth call), on lock, or on file write.
type failingWriters struct {
	vaultwriter.VaultWriters
	holdErr  error
	openErr  error
	failOpen int
	writeErr error
	opened   *int
}

func (f failingWriters) Lock(ctx context.Context, v domain.Vault) (func(), error) {
	if f.holdErr != nil {
		return nil, f.holdErr
	}
	return f.VaultWriters.Lock(ctx, v)
}

func (f failingWriters) failToOpen() error {
	*f.opened++
	if f.openErr != nil && *f.opened == f.failOpen {
		return f.openErr
	}
	return nil
}

func (f failingWriters) OpenFileMover(v domain.Vault) (vaultport.FileMover, error) {
	if err := f.failToOpen(); err != nil {
		return nil, err
	}
	return f.VaultWriters.OpenFileMover(v)
}

func (f failingWriters) OpenNoteWriter(v domain.Vault) (vaultport.NoteWriter, error) {
	if err := f.failToOpen(); err != nil {
		return nil, err
	}
	w, err := f.VaultWriters.OpenNoteWriter(v)
	if err != nil {
		return nil, err
	}
	return failingWriter{NoteWriter: w, err: f.writeErr}, nil
}

type failingWriter struct {
	vaultport.NoteWriter
	err error
}

func (f failingWriter) Write(ctx context.Context, path string, content []byte, fp domain.FileStat) (vault.WriteResult, error) {
	if f.err != nil {
		return vault.WriteResult{}, f.err
	}
	return f.NoteWriter.Write(ctx, path, content, fp)
}

// moveParts are the collaborators of a move that a test replaces. Unset fields
// use the production implementation.
type moveParts struct {
	links    noteport.LinkQueries
	names    edit.NameQueries
	readers  vaultport.VaultReaders
	writers  note.MoveWriter
	index    edit.IndexUpdater
	hasIndex bool
}

func (c changeFixture) moveOf(p moveParts) note.Move {
	if p.links == nil {
		p.links = c.db.NoteQueries()
	}
	if p.names == nil {
		p.names = c.db.NoteQueries()
	}
	if p.readers == nil {
		p.readers = vaultreader.Readers{}
	}
	if p.writers == nil {
		p.writers = vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}
	}
	if !p.hasIndex {
		p.index = c.index
	}
	return note.NewMove(note.MoveDeps{
		Readers: p.readers, Writers: p.writers, Links: p.links, Names: p.names,
		Sources: c.db.Sources(), Index: p.index, Now: testsupport.NewClock(),
	})
}

const heatLinkedToEntropy = "---\nlinks:\n  - to: physics/Entropy.md\n    role: parent\n---\n# Heat\n"

func openLinkedVault(t *testing.T) changeFixture {
	t.Helper()
	isolate(t)
	return openChangeFixture(t, map[string]string{
		"physics/Entropy.md": "A measure of disorder.\n",
		"physics/Heat.md":    heatLinkedToEntropy,
	})
}

// A move to the note's current path is a no-op. The result reports that path.
func TestMovingANoteToItsOwnPathAnswersWithThatPath(t *testing.T) {
	c := openLinkedVault(t)

	res, err := c.move().Execute(t.Context(), c.vault, "physics/Entropy.md", "physics/Entropy.md")
	if err != nil {
		t.Fatal(err)
	}
	if res.From != "physics/Entropy.md" || res.To != "physics/Entropy.md" {
		t.Errorf("the answer names %q and %q", res.From, res.To)
	}
	if res.IsMoved {
		t.Error("nothing moved and the answer says the file landed")
	}
}

// A move that stops before the file moves reports the requested destination
// and that the file did not move.
func TestAMoveThatStopsBeforeTheFileMovedReturnsSo(t *testing.T) {
	boom := errors.New("the vault would not do it")
	for name, c := range map[string]struct {
		from  string
		parts func(c changeFixture) moveParts
		want  error
	}{
		"the links pointing at it cannot be read": {
			from: "physics/Entropy.md",
			parts: func(c changeFixture) moveParts {
				return moveParts{links: staleLinks{LinkQueries: c.db.NoteQueries(), backlinksErr: boom}}
			},
			want: boom,
		},
		"the vault cannot be opened for writing": {
			from: "physics/Entropy.md",
			parts: func(changeFixture) moveParts {
				return moveParts{writers: failingWriters{
					VaultWriters: vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, openErr: boom, failOpen: 1, opened: new(int),
				}}
			},
			want: boom,
		},
		"the note is not there": {
			from:  "physics/Missing.md",
			parts: func(changeFixture) moveParts { return moveParts{} },
			want:  edit.ErrNoNote,
		},
	} {
		t.Run(name, func(t *testing.T) {
			c2 := openLinkedVault(t)
			res, err := c2.moveOf(c.parts(c2)).Execute(t.Context(), c2.vault, c.from, "archive/Thermodynamics.md")
			if !errors.Is(err, c.want) {
				t.Fatalf("want %v, got %v", c.want, err)
			}
			if res.From != c.from || res.To != "archive/Thermodynamics.md" {
				t.Errorf("the answer names %q and %q", res.From, res.To)
			}
			if res.IsMoved {
				t.Error("the file did not move and the answer says it landed")
			}
			if !c2.exists("physics/Entropy.md") {
				t.Error("the note left its place")
			}
		})
	}
}

// A move notifies the move subscriber of the old and new paths.
func TestAMoveTellsWhoIsDrawingTheNoteWhereItWent(t *testing.T) {
	c := openLinkedVault(t)
	var notified []domain.Move
	deps := c.moveDeps()
	deps.Drawing = func(_ context.Context, _ domain.Vault, went domain.Move) error {
		notified = append(notified, went)
		return nil
	}
	mover := note.NewMove(deps)

	if _, err := mover.Execute(t.Context(), c.vault, "physics/Entropy.md", "archive/Thermodynamics.md"); err != nil {
		t.Fatal(err)
	}
	want := []domain.Move{{From: "physics/Entropy.md", To: "archive/Thermodynamics.md"}}
	if !slices.Equal(notified, want) {
		t.Errorf("told %+v", notified)
	}
}

// A note with no incoming links has no link address to compute, so a vault that
// cannot list shared names is not queried and the index is not reindexed.
func TestAMoveNothingPointsAtAsksNothingAboutLinks(t *testing.T) {
	c := openLinkedVault(t)
	var request [][]string
	parts := moveParts{
		names:    failingNames{err: errors.New("no names")},
		hasIndex: true,
		index: func(_ context.Context, _ domain.Vault, paths []string) error {
			request = append(request, paths)
			return errors.New("the index was queried")
		},
	}

	res, err := c.moveOf(parts).Execute(t.Context(), c.vault, "physics/Heat.md", "archive/Heat.md")
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsMoved || len(res.Repaired) != 0 || len(res.Dangling) != 0 {
		t.Errorf("got %+v", res)
	}
	if len(request) != 0 {
		t.Errorf("the index was updated for %v", request)
	}
}

// The work after the file move stops at the first failure and reports it, and
// the file stays at its new path.
func TestAMoveThatFailsAfterTheFileLandedReturnsWhatFailed(t *testing.T) {
	boom := errors.New("the vault would not do it")
	unterminated := "---\nlinks:\n  - to: physics/Entropy.md\n    role: parent\n# Heat\n"
	for name, c := range map[string]struct {
		before     func(t *testing.T, c changeFixture)
		parts      func(c changeFixture) moveParts
		want       error
		isRepaired bool
	}{
		"the names cannot be asked": {
			parts: func(changeFixture) moveParts { return moveParts{names: failingNames{err: boom}} },
			want:  boom,
		},
		"the links of the note holding the link cannot be read": {
			parts: func(c changeFixture) moveParts {
				return moveParts{links: staleLinks{LinkQueries: c.db.NoteQueries(), linksErr: boom}}
			},
			want: boom,
		},
		"the vault cannot be held": {
			parts: func(changeFixture) moveParts {
				return moveParts{writers: failingWriters{
					VaultWriters: vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, holdErr: boom, opened: new(int),
				}}
			},
			want: boom,
		},
		"the vault cannot be read": {
			parts: func(changeFixture) moveParts { return moveParts{readers: brokenReaders{open: boom}} },
			want:  boom,
		},
		"the vault cannot be opened again for the repair": {
			parts: func(changeFixture) moveParts {
				return moveParts{writers: failingWriters{
					VaultWriters: vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, openErr: boom, failOpen: 2, opened: new(int),
				}}
			},
			want: boom,
		},
		"the repaired note cannot be written": {
			parts: func(changeFixture) moveParts {
				return moveParts{writers: failingWriters{
					VaultWriters: vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, writeErr: boom, opened: new(int),
				}}
			},
			want: boom,
		},
		"the note holding the link opens a frontmatter block it never closes": {
			before: func(t *testing.T, c changeFixture) {
				t.Helper()
				c.overwrite(t, "physics/Heat.md", unterminated)
			},
			parts: func(changeFixture) moveParts { return moveParts{} },
			want:  markdown.ErrUnterminated,
		},
		"the index cannot be updated": {
			parts: func(changeFixture) moveParts {
				return moveParts{hasIndex: true, index: func(context.Context, domain.Vault, []string) error { return boom }}
			},
			want:       edit.ErrIndexOutdated,
			isRepaired: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			c2 := openLinkedVault(t)
			if c.before != nil {
				c.before(t, c2)
			}
			before := c2.read(t, "physics/Heat.md")

			res, err := c2.moveOf(c.parts(c2)).Execute(t.Context(), c2.vault, "physics/Entropy.md", "archive/Thermodynamics.md")
			if !errors.Is(err, c.want) {
				t.Fatalf("want %v, got %v", c.want, err)
			}
			if !res.IsMoved {
				t.Error("the file landed and the answer says it did not")
			}
			if !c2.exists("archive/Thermodynamics.md") {
				t.Error("the file is not where it was sent")
			}
			if c.isRepaired {
				return
			}
			if got := c2.read(t, "physics/Heat.md"); got != before {
				t.Errorf("a note that could not be repaired was written:\n%s", got)
			}
		})
	}
}

// A link the note does not contain is neither repaired nor reported.
func TestALinkTheNoteNoLongerContainsIsLeftOut(t *testing.T) {
	c := openLinkedVault(t)
	parts := moveParts{links: staleLinks{LinkQueries: c.db.NoteQueries(), isLinksEmpty: true}}

	res, err := c.moveOf(parts).Execute(t.Context(), c.vault, "physics/Entropy.md", "archive/Thermodynamics.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Repaired) != 0 || len(res.Dangling) != 0 {
		t.Errorf("got %+v", res)
	}
	if got := c.read(t, "physics/Heat.md"); got != heatLinkedToEntropy {
		t.Errorf("the note was written:\n%s", got)
	}
}

func TestANoteThatWentSinceTheLinksWereReadIsLeftOut(t *testing.T) {
	c := openLinkedVault(t)
	if err := os.Remove(filepath.Join(c.vault.Path, "physics", "Heat.md")); err != nil {
		t.Fatal(err)
	}

	res, err := c.move().Execute(t.Context(), c.vault, "physics/Entropy.md", "archive/Thermodynamics.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Repaired) != 0 || len(res.Dangling) != 0 {
		t.Errorf("got %+v", res)
	}
}

// A note that does not contain the address the index recorded has nothing to
// repair and is not written.
func TestANoteThatNoLongerReturnsTheLinkIsNotSaved(t *testing.T) {
	c := openLinkedVault(t)
	c.overwrite(t, "physics/Heat.md", "# Heat\n")

	res, err := c.move().Execute(t.Context(), c.vault, "physics/Entropy.md", "archive/Thermodynamics.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Repaired) != 0 || len(res.Dangling) != 0 {
		t.Errorf("got %+v", res)
	}
	if got := c.read(t, "physics/Heat.md"); got != "# Heat\n" {
		t.Errorf("the note was written:\n%s", got)
	}
}

func TestALinkInTheBlockAndOneInTheProseAreBothRepaired(t *testing.T) {
	isolate(t)
	c := openChangeFixture(t, map[string]string{
		"physics/Entropy.md": "A measure of disorder.\n",
		"physics/Heat.md": "---\nlinks:\n  - to: physics/Entropy.md\n    role: parent\n---\n" +
			"# Heat\nSee [[physics/Entropy.md]].\n",
	})

	res, err := c.move().Execute(t.Context(), c.vault, "physics/Entropy.md", "archive/Thermodynamics.md")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.Repaired, []string{"physics/Heat.md"}) {
		t.Fatalf("the notes written again are %v", res.Repaired)
	}
	if body := c.read(t, "physics/Heat.md"); strings.Contains(body, "physics/Entropy.md") {
		t.Errorf("a path is still written:\n%s", body)
	}
}

// An installation with no index to update repairs all the same.
func TestARepairNeedsNoIndexToBringLevel(t *testing.T) {
	c := openLinkedVault(t)

	res, err := c.moveOf(moveParts{hasIndex: true}).Execute(
		t.Context(), c.vault, "physics/Entropy.md", "archive/Thermodynamics.md")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.Repaired, []string{"physics/Heat.md"}) {
		t.Errorf("the notes written again are %v", res.Repaired)
	}
}

// A note whose name carries a character a link is read up to is reached by no
func TestANoteNoLinkReachesCanStillBeMoved(t *testing.T) {
	c := openLinkedVault(t)

	res, err := c.move().Execute(t.Context(), c.vault, "physics/Entropy.md", "archive/Hot#Air.md")
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsMoved {
		t.Error("the file did not land")
	}
	if len(res.Repaired) != 0 {
		t.Errorf("a link was written for a name no link reaches: %v", res.Repaired)
	}
	if got := c.read(t, "physics/Heat.md"); got != heatLinkedToEntropy {
		t.Errorf("the note was written:\n%s", got)
	}
}

// A link that is gone from one note does not stop the notes after it from
// being repaired.
func TestALinkTheNoteNoLongerContainsDoesNotStopTheNextRepair(t *testing.T) {
	isolate(t)
	c := openChangeFixture(t, map[string]string{
		"physics/Entropy.md": "A measure of disorder.\n",
		"physics/Cold.md":    "---\nlinks:\n  - to: physics/Entropy.md\n    role: parent\n---\n# Cold\n",
		"physics/Heat.md":    heatLinkedToEntropy,
	})
	parts := moveParts{links: staleLinks{LinkQueries: c.db.NoteQueries(), emptyFor: "physics/Cold.md"}}

	res, err := c.moveOf(parts).Execute(t.Context(), c.vault, "physics/Entropy.md", "archive/Thermodynamics.md")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.Repaired, []string{"physics/Heat.md"}) {
		t.Errorf("the notes written again are %v", res.Repaired)
	}
}

func TestMoveRepairsTheOtherNotesWhenOneHasFlowFrontmatter(t *testing.T) {
	isolate(t)
	c := openChangeFixture(t, map[string]string{
		"physics/Entropy.md": "A measure of disorder.\n",
		"physics/A.md":       "---\nlinks:\n  - to: physics/Entropy.md\n    role: parent\n---\n# A\n",
		"physics/Heat.md":    heatLinkedToEntropy,
		"physics/Zeta.md":    "---\nlinks:\n  - to: physics/Entropy.md\n    role: parent\n---\n# Zeta\n",
	})
	flow := "---\n{title: Heat, links: [{to: physics/Entropy.md, role: parent}]}\n---\n# Heat\n"
	c.overwrite(t, "physics/Heat.md", flow)

	res, err := c.move().Execute(t.Context(), c.vault, "physics/Entropy.md", "archive/Thermodynamics.md")
	if err != nil {
		t.Fatalf("one note with flow frontmatter stopped the move: %v", err)
	}
	if !slices.Equal(res.Repaired, []string{"physics/A.md", "physics/Zeta.md"}) {
		t.Errorf("the notes written again are %v", res.Repaired)
	}
	if !slices.Equal(res.Dangling, []string{"physics/Heat.md"}) {
		t.Errorf("the notes left with a link to nothing are %v", res.Dangling)
	}
	for _, path := range []string{"physics/A.md", "physics/Zeta.md"} {
		if body := c.read(t, path); strings.Contains(body, "physics/Entropy.md") {
			t.Errorf("%s still points to the old path:\n%s", path, body)
		}
	}
	if got := c.read(t, "physics/Heat.md"); got != flow {
		t.Errorf("the note with flow frontmatter was written:\n%s", got)
	}
	backlinks, err := c.db.NoteQueries().ListBacklinks(t.Context(), c.vault.ID, "archive/Thermodynamics.md")
	if err != nil {
		t.Fatal(err)
	}
	var from []string
	for _, l := range backlinks {
		from = append(from, l.From)
	}
	slices.Sort(from)
	if !slices.Equal(from, []string{"physics/A.md", "physics/Zeta.md"}) {
		t.Errorf("the index has links to the new path from %v", from)
	}
}

// A note that cannot be read is named in the error, and the reason stays in it.
func TestAMoveNamesTheNoteItCouldNotRead(t *testing.T) {
	c := openLinkedVault(t)
	boom := errors.New("the disk would not answer")

	_, err := c.moveOf(moveParts{readers: brokenReaders{read: boom}}).Execute(
		t.Context(), c.vault, "physics/Entropy.md", "archive/Thermodynamics.md")
	if !errors.Is(err, boom) {
		t.Fatalf("got %v", err)
	}
	if !strings.Contains(err.Error(), "physics/Heat.md") {
		t.Errorf("the note is not named: %v", err)
	}
}

// A note whose frontmatter is written on one line cannot be repaired a key at a
// time, and is not written.
func TestANoteWithInlineFrontmatterIsReportedAndNotSaved(t *testing.T) {
	c := openLinkedVault(t)
	inline := "---\n{title: Heat, links: []}\n---\n# Heat\n"
	c.overwrite(t, "physics/Heat.md", inline)

	_, err := c.move().Execute(t.Context(), c.vault, "physics/Entropy.md", "archive/Thermodynamics.md")
	if !errors.Is(err, markdown.ErrInline) {
		t.Fatalf("got %v", err)
	}
	if got := c.read(t, "physics/Heat.md"); got != inline {
		t.Errorf("the note was written:\n%s", got)
	}
}

// A move to a name no file can have leaves the note where it is.
func TestMoveRejectsInvalidFileName(t *testing.T) {
	for _, to := range []string{"physics/note:Entropy.md", "physics/Entropy?.md", "physics/Entropy.md "} {
		c := openLinkedVault(t)

		res, err := c.move().Execute(t.Context(), c.vault, "physics/Entropy.md", to)

		if !errors.Is(err, domain.ErrInvalidName) {
			t.Errorf("Execute to %q = %v, want the invalid name error", to, err)
		}
		if res.IsMoved {
			t.Errorf("the note moved to %q", to)
		}
	}
}

// A link is read up to the first `[` or `]`, so a move to a name holding one
// would rewrite every link to the note into text that is no link.
func TestMoveRefusesANameWithABracket(t *testing.T) {
	const heat = "# Heat\nSee [[Entropy]].\n"
	for _, to := range []string{"physics/Chapter [1].md", "physics/[draft.md", "physics/draft].md"} {
		isolate(t)
		c := openChangeFixture(t, map[string]string{
			"physics/Entropy.md": "A measure of disorder.\n",
			"physics/Heat.md":    heat,
		})

		res, err := c.move().Execute(t.Context(), c.vault, "physics/Entropy.md", to)

		if !errors.Is(err, domain.ErrInvalidName) {
			t.Errorf("Execute to %q = %v, want the invalid name error", to, err)
		}
		if res.IsMoved {
			t.Errorf("the note moved to %q", to)
		}
		if got := c.read(t, "physics/Heat.md"); got != heat {
			t.Errorf("the move to %q rewrote the link into:\n%s", to, got)
		}
	}
}

// A note already named with a bracket keeps its name when it moves to another
// folder, so the move goes through and the links to it are left as written.
func TestANoteNamedWithABracketMovesToAnotherFolder(t *testing.T) {
	const heat = "---\nlinks:\n  - to: Chapter [1]\n    role: parent\n---\n# Heat\n"
	c := openChangeFixture(t, map[string]string{
		"physics/Chapter [1].md": "A measure of disorder.\n",
		"physics/Heat.md":        heat,
	})

	res, err := c.move().Execute(t.Context(), c.vault, "physics/Chapter [1].md", "archive/Chapter [1].md")

	if err != nil || !res.IsMoved {
		t.Fatalf("Execute = %+v, %v", res, err)
	}
	if !c.exists("archive/Chapter [1].md") {
		t.Error("the note is not in the archive")
	}
	if got := c.read(t, "physics/Heat.md"); got != heat {
		t.Errorf("the link was rewritten into:\n%s", got)
	}
}
