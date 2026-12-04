package manifest

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// ErrInvalidLegalDocument is a legal document declared wrongly.
var ErrInvalidLegalDocument = errors.New("invalid legal document")

var legalDocumentIDPattern = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)

// LegalDocument is the address of a document the plugin is offered under, such as its terms or its privacy
// policy. The document stays on the web; the manifest holds only its address.
type LegalDocument struct {
	ID    string
	Title string
	URL   string
}

// LegalDocuments are the legal documents a plugin is offered under.
type LegalDocuments []LegalDocument

// ListIssues returns every rule the legal documents break, one error each.
func (l LegalDocuments) ListIssues() []error {
	var issues []error
	observed := map[string]bool{}
	for _, one := range l {
		switch {
		case !legalDocumentIDPattern.MatchString(one.ID):
			issues = append(issues, newLegalDocumentIssue("id %q is not lowercase words joined by hyphens", one.ID))
		case observed[one.ID]:
			issues = append(issues, newLegalDocumentIssue("%q is declared twice", one.ID))
		}
		observed[one.ID] = true
		if strings.TrimSpace(one.Title) == "" || one.Title != strings.TrimSpace(one.Title) {
			issues = append(issues, newLegalDocumentIssue("%q: title %q is empty or has surrounding space", one.ID, one.Title))
		}
		if strings.IndexFunc(one.URL, unicode.IsSpace) >= 0 || !domain.IsHTTPSAddress(one.URL) {
			issues = append(issues, newLegalDocumentIssue("%q: url %q is not an https address", one.ID, one.URL))
		}
	}
	return issues
}

func newLegalDocumentIssue(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidLegalDocument, fmt.Sprintf(format, args...))
}
