package domain

import (
	"fmt"
	"path"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// A file system holds a name of at most 255 bytes, and Numen Sync carries a path of at most 1000.
const (
	conflictMarkStart = " (conflict "
	maxCopyNameBytes  = 255
	maxCopyPathBytes  = 1000
)

var conflictMarksPattern = regexp.MustCompile(`(?:` + regexp.QuoteMeta(conflictMarkStart) + `\d{4}-\d{2}-\d{2}(?: \d+)?\))+$`)

// CountConflictMarks returns how many conflict marks end the name of a file: " (conflict 2026-12-27)", or
// " (conflict 2026-12-27 2)" with a number. A conflict copy has one mark more than its note and holds the same
// identifier, so of the files that hold one identifier the one with the fewest marks is the note.
func CountConflictMarks(filePath string) int {
	return strings.Count(conflictMarksPattern.FindString(GetBasename(filePath)), conflictMarkStart)
}

// GetConflictCopyPath returns the path of the copy that keeps the other version of a file changed in two places, in the
// folder of the file, with its extension, in normal form C. Number 1 has no number in its name. The copy has every
// conflict mark at the end of the name of the file and one more. The name has at most 255 bytes and the path at most
// 1000: the text before the marks is cut first, and the extension too when it leaves no room for the marks, both on a
// rune boundary. It reports false when the folder or the marks leave no room.
func GetConflictCopyPath(filePath string, day time.Time, number int) (string, bool) {
	composed := norm.NFC.String(filePath)
	folder := path.Dir(composed)
	ext := path.Ext(composed)
	stem := strings.TrimSuffix(path.Base(composed), ext)
	marks := conflictMarksPattern.FindString(stem)
	stem = strings.TrimSuffix(stem, marks)
	marks += conflictMarkStart + day.Format(time.DateOnly)
	if number > 1 {
		marks = fmt.Sprintf("%s %d", marks, number)
	}
	marks += ")"
	limit := maxCopyNameBytes
	if folder != "." {
		limit = min(limit, maxCopyPathBytes-len(folder+"/"))
	}
	if limit < len(marks) {
		return "", false
	}
	ext = strings.TrimRight(cutOnRune(ext, limit-len(marks)), ". ")
	suffix := marks + ext
	return path.Join(folder, cutOnRune(stem, limit-len(suffix))+suffix), true
}

func cutOnRune(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	limit = max(limit, 0)
	for limit > 0 && !utf8.RuneStart(text[limit]) {
		limit--
	}
	return text[:limit]
}
