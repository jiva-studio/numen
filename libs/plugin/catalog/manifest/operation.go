package manifest

import (
	"fmt"
	"strings"
)

// Operation titles an operation of connection types in words a person reads. Name is lowercase
// words joined by dots; Title is a lowercase verb phrase that completes "This type cannot ...".
type Operation struct {
	Name  string
	Title string
}

// Operations are the operations of connection types a plugin titles.
type Operations []Operation

// ListIssues returns every rule the operations break, one error each.
func (o Operations) ListIssues() []error {
	var issues []error
	observed := map[string]bool{}
	for _, one := range o {
		switch {
		case !connectionOperationPattern.MatchString(one.Name):
			issues = append(issues, newOperationIssue("%q is not lowercase words joined by dots", one.Name))
		case observed[one.Name]:
			issues = append(issues, newOperationIssue("%q is declared twice", one.Name))
		}
		observed[one.Name] = true
		if strings.TrimSpace(one.Title) == "" {
			issues = append(issues, newOperationIssue("%q has no title", one.Name))
		}
	}
	return issues
}

func newOperationIssue(format string, args ...any) error {
	return fmt.Errorf("%w: operation %s", ErrInvalidContribution, fmt.Sprintf(format, args...))
}
