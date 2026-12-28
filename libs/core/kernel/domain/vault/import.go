package vault

import (
	"fmt"
	"path"
	"strconv"
	"strings"
)

// ImportedFile is one item the user supplied to this application, by the name
// the source machine gives it.
type ImportedFile struct {
	Name     string
	Handle   string
	IsFolder bool
	IsFile   bool
}

// ImportFailure is one file that stayed outside the vault, by the name it
// carries on this machine and by what stopped it.
type ImportFailure struct {
	Name string
	Why  error
}

// ImportResult is what a drop came to: what the vault now holds, and what it
// does not.
type ImportResult struct {
	Imported []string
	Errors   []ImportFailure
}

// namedInAFailureText is how many of the files that stayed outside are named
// before the rest are counted.
const namedInAFailureText = 3

// ListDirectChildren returns the imported paths that sit directly in the folder
// into; the root is the empty path.
func (r ImportResult) ListDirectChildren(into string) []string {
	children := make([]string, 0, len(r.Imported))
	for _, imported := range r.Imported {
		if path.Dir(imported) == into || (into == "" && !strings.Contains(imported, "/")) {
			children = append(children, imported)
		}
	}
	return children
}

// DescribeFailures returns one line naming the first files that stayed outside, empty when nothing
// failed. Where more failed it is the key of a sentence, whose params are that line and the count of the rest.
func (r ImportResult) DescribeFailures() (text string, params map[string]string) {
	messages := make([]string, 0, namedInAFailureText)
	for _, one := range r.Errors[:min(len(r.Errors), namedInAFailureText)] {
		messages = append(messages, fmt.Sprintf("%s: %v", one.Name, one.Why))
	}
	failures := strings.Join(messages, "; ")
	if rest := len(r.Errors) - len(messages); rest > 0 {
		return "task.importFiles.moreFailed", map[string]string{"failures": failures, "count": strconv.Itoa(rest)}
	}
	return failures, nil
}
