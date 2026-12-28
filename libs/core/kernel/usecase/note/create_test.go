package note_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/search"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

func TestATitleNoFileCanBeNamedAfterMakesNothing(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, nil)

	for _, title := range []string{"two\nlines"} {
		if _, err := c.create().Execute(t.Context(), c.vault, note.NewNote{Title: title}); !errors.Is(err, domain.ErrInvalidName) {
			t.Errorf("title %q: want ErrInvalidName, got %v", title, err)
		}
	}
}

// A link the note cannot carry leaves no file, wherever it is in the list.
func TestALinkTheNoteCannotCarryPreservesNoFile(t *testing.T) {
	t.Parallel()
	good := domain.Link{Target: domain.Address{Scheme: domain.SchemeName, Value: "Entropy"}, Role: domain.RoleParent}
	bad := domain.Link{Target: domain.Address{Scheme: domain.SchemeName, Value: "Order"}, Role: "sibling"}

	for name, links := range map[string][]domain.Link{
		"the first":  {bad, good},
		"the second": {good, bad},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := openChangeFixture(t, nil)

			if _, err := c.create().Execute(t.Context(), c.vault, note.NewNote{Title: "Heat", Links: links}); err == nil {
				t.Error("a link with no role the application acts on was written")
			}
			if c.exists("Heat.md") {
				t.Error("a rejected link left a note behind")
			}
		})
	}
}

func TestANoteIsCreatedWithTheLinksItWasGiven(t *testing.T) {
	t.Parallel()
	link := func(to string) domain.Link {
		return domain.Link{Target: domain.Address{Scheme: domain.SchemeName, Value: to}, Role: domain.RoleParent}
	}

	for name, links := range map[string][]domain.Link{
		"one":  {link("Entropy")},
		"two":  {link("Entropy"), link("Order")},
		"none": nil,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := openChangeFixture(t, nil)

			created, err := c.create().Execute(t.Context(), c.vault, note.NewNote{Title: "Heat", Links: links})
			if err != nil {
				t.Fatal(err)
			}

			body := c.read(t, created.Path)
			for _, l := range links {
				if !strings.Contains(body, "to: "+l.Target.Value) {
					t.Errorf("the link to %s is not written:\n%s", l.Target.Value, body)
				}
			}
			if len(links) == 0 && strings.Contains(body, "links:") {
				t.Errorf("a link was written that nobody gave:\n%s", body)
			}
		})
	}
}

// A filename that carries the whole title names the note, and the frontmatter
// holds no `title` key.
func TestATitleTheFilenameCarriesWritesNoTitleKey(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, nil)

	created, err := c.create().Execute(t.Context(), c.vault, note.NewNote{Title: "Entropy"})
	if err != nil {
		t.Fatal(err)
	}

	if body := c.read(t, created.Path); strings.Contains(body, "title:") {
		t.Errorf("the filename already carries the title:\n%s", body)
	}
}

func TestCreatingNeedsNoIndexToLeaveTheNoteSaved(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, nil)
	create := note.NewCreate(vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, c.db.Notes().Queries(), nil, testsupport.NewClock(), testsupport.NewEntropy(), nil)

	created, err := create.Execute(t.Context(), c.vault, note.NewNote{Title: "Heat"})
	if err != nil {
		t.Fatalf("a create with no index to level failed: %v", err)
	}

	if !c.exists(created.Path) {
		t.Error("the note is not on disk")
	}
}

func TestCreatingInAVaultThatWillNotOpenForWritingMakesNothing(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, nil)
	writers := brokenWriters{VaultWriters: vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, open: errDiskGone}
	create := note.NewCreate(writers, c.db.Notes().Queries(), c.index, testsupport.NewClock(), testsupport.NewEntropy(), nil)

	created, err := create.Execute(t.Context(), c.vault, note.NewNote{Title: "Heat"})

	if !errors.Is(err, errDiskGone) {
		t.Errorf("want the error the vault gave, got %v", err)
	}
	if created.Path != "" {
		t.Errorf("a note that was never made was reported as %+v", created)
	}
}

// Once the note is on disk everything after it answers with where it is.
func TestCreateReportsAnIndexThatDidNotFollowAndTheNoteMade(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, nil)
	create := note.NewCreate(
		vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, c.db.Notes().Queries(),
		func(context.Context, domain.Vault, []string) error { return errDiskGone }, testsupport.NewClock(), testsupport.NewEntropy(),
		nil,
	)

	created, err := create.Execute(t.Context(), c.vault, note.NewNote{Title: "Heat"})

	if err != nil || !created.IndexOutdated {
		t.Errorf("want the index reported as not following and no error, got %v and %+v", err, created)
	}
	if created.Path != "Heat.md" || created.ID == "" || created.Title != "Heat" {
		t.Errorf("the note that exists was reported as %+v", created)
	}
	if !c.exists("Heat.md") {
		t.Error("the note is not on disk")
	}
}

// unreachable is an index that cannot be read.
type unreachable struct{}

func (unreachable) ListNamedPaths(context.Context, domain.VaultID, string) ([]string, error) {
	return nil, errors.New("the index could not be read")
}

func TestCreate_ReportsNoteBeforeVaultNamesAvailable(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, nil)
	create := note.NewCreate(vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, unreachable{}, c.index, testsupport.NewClock(), testsupport.NewEntropy(), nil)

	created, err := create.Execute(t.Context(), c.vault, note.NewNote{Title: "Heat"})

	if err == nil {
		t.Error("a vault that could not be asked was not reported")
	}
	if created.Path != "Heat.md" || created.ID == "" {
		t.Errorf("the note that exists was reported as %+v", created)
	}
}

func TestANewNoteIsIdentifiedFromTheEntropyItIsGiven(t *testing.T) {
	t.Parallel()
	ids := make([]string, 2)
	for i := range ids {
		c := openChangeFixture(t, nil)
		create := note.NewCreate(vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, c.db.Notes().Queries(), c.index, testsupport.NewClock(), testsupport.NewEntropy(), nil)

		created, err := create.Execute(t.Context(), c.vault, note.NewNote{Title: "Heat"})
		if err != nil {
			t.Fatalf("create: %v", err)
		}
		ids[i] = created.ID
	}

	if ids[0] == "" || ids[0] != ids[1] {
		t.Errorf("the same entropy made the identifiers %q and %q", ids[0], ids[1])
	}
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
	if !errors.Is(err, vault.ErrAlreadyExists) {
		t.Fatalf("want ErrAlreadyExists, got %v", err)
	}
}

func TestCreatingMoreTextThanANoteContains(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, nil)

	made, err := c.create().Execute(t.Context(), c.vault, note.NewNote{
		Title: "Entropy", Body: strings.Repeat("x", edit.MaxBytes+1),
	})
	if !errors.Is(err, edit.ErrTooLarge) {
		t.Fatalf("want ErrTooLarge, got %v", err)
	}
	if made.Path != "" {
		t.Errorf("a rejected creation reported a note at %s", made.Path)
	}
	if _, err := os.Stat(filepath.Join(c.vault.Path, "Entropy.md")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a rejected creation left a file: %v", err)
	}
}
