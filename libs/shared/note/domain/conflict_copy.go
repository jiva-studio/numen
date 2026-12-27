package domain

import (
	"regexp"
	"strings"
)

const conflictMarkStart = " (conflict "

var conflictMarksPattern = regexp.MustCompile(`(?:` + regexp.QuoteMeta(conflictMarkStart) + `\d{4}-\d{2}-\d{2}(?: \d+)?\))+$`)

// CountConflictMarks returns how many conflict marks end the name of a file: " (conflict 2026-12-27)", or
// " (conflict 2026-12-27 2)" with a number. A conflict copy has one mark more than its note and holds the same
// identifier, so of the files that hold one identifier the one with the fewest marks is the note.
func CountConflictMarks(filePath string) int {
	return strings.Count(conflictMarksPattern.FindString(GetBasename(filePath)), conflictMarkStart)
}
