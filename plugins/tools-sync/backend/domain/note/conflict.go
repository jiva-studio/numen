package note

import (
	"fmt"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// GetConflictCopyPath returns the path of the copy that keeps the other version of a file changed on two computers, in the
// folder of the file, with its extension, in normal form C. Number 1 has no number in its name. The name stays within
// maxSegmentBytes: the stem is cut first, and the extension too when it leaves no room for the day, both on a rune boundary.
func GetConflictCopyPath(filePath string, day time.Time, number int) string {
	composed := norm.NFC.String(filePath)
	ext := path.Ext(composed)
	stem := strings.TrimSuffix(path.Base(composed), ext)
	mark := fmt.Sprintf(" (conflict %s", day.Format(time.DateOnly))
	if number > 1 {
		mark = fmt.Sprintf("%s %d", mark, number)
	}
	mark += ")"
	ext = strings.TrimRight(cutOnRune(ext, maxSegmentBytes-len(mark)), ". ")
	suffix := mark + ext
	return path.Join(path.Dir(composed), cutOnRune(stem, maxSegmentBytes-len(suffix))+suffix)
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

// IsCaseClash reports whether two paths are different names that differ in letter case once both are in normal form C.
func IsCaseClash(a, b string) bool {
	composedA, composedB := norm.NFC.String(a), norm.NFC.String(b)
	return composedA != composedB && cases.Fold().String(composedA) == cases.Fold().String(composedB)
}
