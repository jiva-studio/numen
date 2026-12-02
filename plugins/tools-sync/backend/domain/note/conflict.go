package note

import (
	"fmt"
	"path"
	"strings"
	"time"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// GetConflictCopyPath returns the path of the copy that keeps the other version of a file changed on two computers, in the
// folder of the file, with its extension, in normal form C. Number 1 has no number in its name.
func GetConflictCopyPath(filePath string, day time.Time, number int) string {
	composed := norm.NFC.String(filePath)
	ext := path.Ext(composed)
	stem := strings.TrimSuffix(path.Base(composed), ext)
	name := fmt.Sprintf("%s (conflict %s", stem, day.Format(time.DateOnly))
	if number > 1 {
		name = fmt.Sprintf("%s %d", name, number)
	}
	return path.Join(path.Dir(composed), name+")"+ext)
}

// IsCaseClash reports whether two paths are different names that differ in letter case once both are in normal form C.
func IsCaseClash(a, b string) bool {
	composedA, composedB := norm.NFC.String(a), norm.NFC.String(b)
	return composedA != composedB && cases.Fold().String(composedA) == cases.Fold().String(composedB)
}
