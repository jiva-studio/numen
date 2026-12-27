package format

import (
	"cmp"
	"regexp"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

var conflictMarksRe = regexp.MustCompile(`(?: \(conflict \d{4}-\d{2}-\d{2}(?: \d+)?\))+$`)

// CompareDecks orders the paths of decks that hold one card id: the deck the card belongs to is the first. A deck
// comes before its conflict copy, whose name ends with one mark more, as in "Animals (conflict 2026-12-27).md". Decks
// with the same number of marks are ordered by path.
func CompareDecks(a, b string) int {
	return cmp.Or(cmp.Compare(countConflictMarks(a), countConflictMarks(b)), cmp.Compare(a, b))
}

func countConflictMarks(path string) int {
	return strings.Count(conflictMarksRe.FindString(domain.GetBasename(path)), "(")
}
