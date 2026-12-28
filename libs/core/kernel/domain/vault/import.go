package vault

import (
	"errors"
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

var (
	// ErrIntoItself is a dropped folder that holds the folder it is dropped into, the vault included.
	ErrIntoItself = errors.New("it would be copied into itself")
	// ErrNotAFile is a device, a socket or a link handed to the window. The vault holds files and folders.
	ErrNotAFile = errors.New("it is neither a file nor a folder")
)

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

// DescribeFailures returns the key of the sentence that names the first files that stayed outside, with its params, empty
// when nothing failed. Where one reason a person can act on kept every file outside, the sentence says it.
func (r ImportResult) DescribeFailures() (text string, params map[string]string) {
	if len(r.Errors) == 0 {
		return "", nil
	}
	names := make([]string, 0, namedInAFailureText)
	for _, one := range r.Errors[:min(len(r.Errors), namedInAFailureText)] {
		names = append(names, one.Name)
	}
	params = map[string]string{"names": strings.Join(names, ", ")}
	if rest := len(r.Errors) - len(names); rest > 0 {
		params["count"] = strconv.Itoa(rest)
		return "task.importFiles.moreFailed", params
	}
	for reason, key := range map[error]string{
		ErrAlreadyExists: "task.importFiles.alreadyExists",
		ErrIntoItself:    "task.importFiles.intoItself",
		ErrNotAFile:      "task.importFiles.notAFile",
	} {
		if r.isFailedOnlyBy(reason) {
			return key, params
		}
	}
	return "task.importFiles.someFailed", params
}

func (r ImportResult) isFailedOnlyBy(reason error) bool {
	for _, one := range r.Errors {
		if !errors.Is(one.Why, reason) {
			return false
		}
	}
	return true
}

// JoinFailures returns the technical errors of the files that stayed outside as one, nil when nothing failed.
func (r ImportResult) JoinFailures() error {
	failures := make([]error, 0, len(r.Errors))
	for _, one := range r.Errors {
		failures = append(failures, fmt.Errorf("%s: %w", one.Name, one.Why))
	}
	return errors.Join(failures...)
}
