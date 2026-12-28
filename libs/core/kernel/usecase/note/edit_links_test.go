package note_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
	"github.com/jiva-studio/numen/libs/shared/note/markdown"
)

func toEntropy(role domain.LinkRole) domain.Link {
	return domain.Link{Target: domain.Address{Scheme: domain.SchemeName, Value: "Entropy"}, Role: role}
}

const linkedHeat = "---\nid: 01K5QF7T4ZPWY6X0N3EV8HMJRC\nlinks:\n  - to: Entropy\n    role: parent\n    type: series\n---\n# Heat\n"

func TestEditLinks_RejectsLinksNoteCannotHold(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		first domain.Link
		more  []domain.Link
	}{
		"the first":  {toEntropy("sibling"), nil},
		"a later":    {toEntropy(domain.RoleParent), []domain.Link{toEntropy(domain.RoleRef), toEntropy("sibling")}},
		"no address": {toEntropy(domain.RoleParent), []domain.Link{{Role: domain.RoleRef}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := openChangeFixture(t, map[string]string{"Heat.md": "# Heat\n"})

			_, err := c.newEditLinks().Add(t.Context(), c.vault, "Heat.md", domain.FileStat{}, tc.first, tc.more...)

			if err == nil {
				t.Error("a link the note cannot carry was written")
			}
			if body := c.read(t, "Heat.md"); body != "# Heat\n" {
				t.Errorf("the note was written anyway:\n%s", body)
			}
		})
	}
}

func TestCheckingALinkNamesWhatItLacks(t *testing.T) {
	t.Parallel()
	if err := note.CheckWritable(toEntropy(domain.RoleChild)); err != nil {
		t.Errorf("a link with a role and a place failed: %v", err)
	}
	if err := note.CheckWritable(toEntropy("sibling")); err == nil || !strings.Contains(err.Error(), "sibling") {
		t.Errorf("a role the application does not act on was not rejected by name: %v", err)
	}
	if err := note.CheckWritable(domain.Link{Role: domain.RoleParent}); err == nil || !strings.Contains(err.Error(), "somewhere to go") {
		t.Errorf("a link with nowhere to go was not rejected for that: %v", err)
	}
}

func TestEditLinks_ChecksCallerFingerprint(t *testing.T) {
	t.Parallel()
	edits := map[string]func(c changeFixture, item domain.FileStat) error{
		"adding": func(c changeFixture, activeItem domain.FileStat) error {
			_, err := c.newEditLinks().Add(t.Context(), c.vault, "Heat.md", activeItem, toEntropy(domain.RoleRef))
			return err
		},
		"pointing": func(c changeFixture, retained domain.FileStat) error {
			_, err := c.newEditLinks().SetLink(t.Context(), c.vault, "Heat.md", note.LinkPoint{Of: "series",
				To: domain.Address{Scheme: domain.SchemeName, Value: "Order"}, Role: domain.RoleParent, Stat: retained})
			return err
		},
		"removing": func(c changeFixture, targetItem domain.FileStat) error {
			_, err := c.newEditLinks().Remove(t.Context(), c.vault, "Heat.md",
				domain.LinkKey{Target: domain.Address{Scheme: domain.SchemeName, Value: "Entropy"}, Role: domain.RoleParent, Type: "series"}, targetItem)
			return err
		},
	}
	for name, change := range edits {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := openChangeFixture(t, map[string]string{"Heat.md": linkedHeat})
			target := c.openNote(t, "Heat.md").FileStat
			theirs := linkedHeat + "\nSaved in the meantime.\n"
			c.overwrite(t, "Heat.md", theirs)

			if err := change(c, target); !errors.Is(err, edit.ErrStale) {
				t.Errorf("want ErrStale, got %v", err)
			}
			if body := c.read(t, "Heat.md"); body != theirs {
				t.Errorf("the edit wrote over a note that had changed:\n%s", body)
			}
		})
	}
}

func TestEditingLinksInABlockSavedOnOneLineChangesNothing(t *testing.T) {
	t.Parallel()
	const inline = "---\nid: 01K5QF7T4ZPWY6X0N3EV8HMJRC\nlinks: [Entropy, Order]\n---\n# Heat\n"
	c := openChangeFixture(t, map[string]string{"Heat.md": inline})

	_, added := c.newEditLinks().Add(t.Context(), c.vault, "Heat.md", domain.FileStat{}, toEntropy(domain.RoleRef))
	_, removed := c.newEditLinks().Remove(t.Context(), c.vault, "Heat.md",
		domain.LinkKey{Target: domain.Address{Scheme: domain.SchemeName, Value: "Entropy"}, Role: domain.RoleParent, Type: "series"}, domain.FileStat{})

	if !errors.Is(added, markdown.ErrInline) {
		t.Errorf("adding: want ErrInline, got %v", added)
	}
	if !errors.Is(removed, markdown.ErrInline) {
		t.Errorf("removing: want ErrInline, got %v", removed)
	}
	if body := c.read(t, "Heat.md"); body != inline {
		t.Errorf("the note was written anyway:\n%s", body)
	}
}

func TestRemovingALinkThatIsNotThereIsRefused(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{"Heat.md": linkedHeat})

	_, err := c.newEditLinks().Remove(t.Context(), c.vault, "Heat.md",
		domain.LinkKey{Target: domain.Address{Scheme: domain.SchemeName, Value: "Order"}, Role: domain.RoleParent, Type: "series"}, domain.FileStat{})

	if err == nil || !strings.Contains(err.Error(), "no link to") {
		t.Errorf("want an error naming the missing link, got %v", err)
	}
	if body := c.read(t, "Heat.md"); body != linkedHeat {
		t.Errorf("the note was written anyway:\n%s", body)
	}
}

func TestUpdatingALinkThatIsNotThereIsRefused(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{"Heat.md": linkedHeat})

	_, err := c.newEditLinks().Update(t.Context(), c.vault, "Heat.md",
		domain.Address{Scheme: domain.SchemeName, Value: "Order"}, domain.Link{Label: "flows into"}, domain.FileStat{})

	if want := "Heat.md: no link to Order is written here"; err == nil || err.Error() != want {
		t.Errorf("the update returned %v, want %q", err, want)
	}
	if body := c.read(t, "Heat.md"); body != linkedHeat {
		t.Errorf("the note was written anyway:\n%s", body)
	}
}

func TestPointingALinkNeedsATypeAndARoleThatIsKnown(t *testing.T) {
	t.Parallel()
	order := domain.Address{Scheme: domain.SchemeName, Value: "Order"}

	t.Run("no type", func(t *testing.T) {
		t.Parallel()
		c := openChangeFixture(t, map[string]string{"Heat.md": linkedHeat})
		_, err := c.newEditLinks().SetLink(t.Context(), c.vault, "Heat.md", note.LinkPoint{To: order, Role: domain.RoleParent})
		if err == nil {
			t.Error("a link pointed at under no type was written")
		}
		if body := c.read(t, "Heat.md"); body != linkedHeat {
			t.Errorf("the note was written anyway:\n%s", body)
		}
	})
	t.Run("a role no one acts on", func(t *testing.T) {
		t.Parallel()
		c := openChangeFixture(t, map[string]string{"Heat.md": linkedHeat})
		_, err := c.newEditLinks().SetLink(t.Context(), c.vault, "Heat.md", note.LinkPoint{Of: "series", To: order, Role: "sibling"})
		if err == nil || !strings.Contains(err.Error(), "sibling") {
			t.Errorf("want an error naming the role, got %v", err)
		}
		if body := c.read(t, "Heat.md"); body != linkedHeat {
			t.Errorf("the note was written anyway:\n%s", body)
		}
	})
	t.Run("a role is not asked for when the link is taken out", func(t *testing.T) {
		t.Parallel()
		c := openChangeFixture(t, map[string]string{"Heat.md": linkedHeat})
		if _, err := c.newEditLinks().SetLink(t.Context(), c.vault, "Heat.md", note.LinkPoint{Of: "series"}); err != nil {
			t.Fatalf("taking a link out failed: %v", err)
		}
		if body := c.read(t, "Heat.md"); strings.Contains(body, "Entropy") {
			t.Errorf("the link is still written:\n%s", body)
		}
	})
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
