package format

import (
	"cmp"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// CompareDecks orders the paths of decks that hold one card id: the deck the card belongs to is the first. A deck
// comes before its conflict copy, whose name ends with one mark more, as in "Animals (conflict 2026-12-27).md". Decks
// with the same number of marks are ordered by path.
func CompareDecks(a, b string) int {
	return cmp.Or(cmp.Compare(domain.CountConflictMarks(a), domain.CountConflictMarks(b)), cmp.Compare(a, b))
}
