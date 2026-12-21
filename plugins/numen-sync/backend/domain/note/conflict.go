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
// maxSegmentBytes and the path within maxPathBytes: the stem is cut first, and the extension too when it leaves no room
// for the day, both on a rune boundary. It reports false when the folder leaves no room for the day.
func GetConflictCopyPath(filePath string, day time.Time, number int) (string, bool) {
	composed := norm.NFC.String(filePath)
	folder := path.Dir(composed)
	ext := path.Ext(composed)
	stem := strings.TrimSuffix(path.Base(composed), ext)
	mark := fmt.Sprintf(" (conflict %s", day.Format(time.DateOnly))
	if number > 1 {
		mark = fmt.Sprintf("%s %d", mark, number)
	}
	mark += ")"
	limit := maxSegmentBytes
	if folder != "." {
		limit = min(limit, maxPathBytes-len(folder+"/"))
	}
	if limit < len(mark) {
		return "", false
	}
	ext = strings.TrimRight(cutOnRune(ext, limit-len(mark)), ". ")
	suffix := mark + ext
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

// IsCaseClash reports whether two paths are different names that differ in letter case once both are in normal form C.
func IsCaseClash(a, b string) bool {
	composedA, composedB := norm.NFC.String(a), norm.NFC.String(b)
	return composedA != composedB && cases.Fold().String(composedA) == cases.Fold().String(composedB)
}
