package format_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/format"
)

func TestCompareDecks_OrdersADeckBeforeItsConflictCopy(t *testing.T) {
	t.Parallel()
	for _, one := range []struct{ name, first, second string }{
		{"a copy", "Shopping.md", "Shopping (conflict 2026-12-27).md"},
		{"a numbered copy", "Shopping.md", "Shopping (conflict 2026-12-27 12).md"},
		{"a deck in a later folder", "food/Shopping.md", "Shopping (conflict 2026-12-27).md"},
		{"a deck in a folder with a mark", "z (conflict 2026-12-27)/Shopping.md", "Shopping (conflict 2026-12-27).md"},
		{
			"a copy of a deck named with a mark",
			"Shopping (conflict 2026-12-27).md", "Shopping (conflict 2026-12-27) (conflict 2026-12-28).md",
		},
		{"a mark inside the name", "Shopping (conflict 2026-12-27) milk.md", "Bread (conflict 2026-12-27).md"},
		{"a mark with no day", "Shopping (conflict).md", "Bread (conflict 2026-12-27).md"},
		{"two decks with no mark", "Bread.md", "Shopping.md"},
		{"two copies", "Shopping (conflict 2026-12-27).md", "Shopping (conflict 2026-12-28).md"},
	} {
		t.Run(one.name, func(t *testing.T) {
			t.Parallel()
			if got := format.CompareDecks(one.first, one.second); got != -1 {
				t.Errorf("%q against %q is %d, want -1", one.first, one.second, got)
			}
			if got := format.CompareDecks(one.second, one.first); got != 1 {
				t.Errorf("%q against %q is %d, want 1", one.second, one.first, got)
			}
		})
	}
	if got := format.CompareDecks("Shopping.md", "Shopping.md"); got != 0 {
		t.Errorf("a deck against itself is %d, want 0", got)
	}
}
