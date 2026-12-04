package manifest

import (
	"errors"
	"fmt"
	"strings"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// ErrInvalidReader is a reader declared wrongly.
var ErrInvalidReader = errors.New("invalid reader")

// Reader is a tab of the plugin that opens files of the types it names.
type Reader struct {
	ID           string
	ContentTypes []domain.ContentType
	Rank         domain.HandlerRank
}

// Readers are the readers a plugin declares.
type Readers []Reader

// ListContentHandlers returns one handler for each content type of each reader, owned by the plugin of
// the id.
func (r Readers) ListContentHandlers(pluginID string) []domain.ContentHandler {
	var out []domain.ContentHandler
	for _, reader := range r {
		for _, one := range reader.ContentTypes {
			out = append(out, domain.ContentHandler{PluginID: pluginID, ID: reader.ID, Type: one, Rank: reader.Rank})
		}
	}
	return out
}

// ListIssues returns every rule the readers break, one error each.
func (r Readers) ListIssues() []error {
	var issues []error
	observed := map[string]bool{}
	for _, reader := range r {
		switch {
		case strings.TrimSpace(reader.ID) == "":
			issues = append(issues, fmt.Errorf("%w: a reader has no id", ErrInvalidReader))
		case observed[reader.ID]:
			issues = append(issues, fmt.Errorf("%w: %q is declared twice", ErrInvalidReader, reader.ID))
		}
		observed[reader.ID] = true
		if !reader.Rank.IsValid() {
			issues = append(issues, fmt.Errorf("%w: %q has rank %q, expected %q or %q", ErrInvalidReader, reader.ID, reader.Rank, domain.RankDefault, domain.RankAlternate))
		}
		if len(reader.ContentTypes) == 0 {
			issues = append(issues, fmt.Errorf("%w: %q opens no content type", ErrInvalidReader, reader.ID))
		}
		issues = append(issues, listContentTypesIssues(ErrInvalidReader, reader.ContentTypes)...)
	}
	return issues
}

func listContentTypesIssues(kind error, types []domain.ContentType) []error {
	var issues []error
	for _, one := range types {
		if err := checkContentType(one); err != nil {
			issues = append(issues, fmt.Errorf("%w: %w", kind, err))
		}
	}
	return issues
}

func checkContentType(contentType domain.ContentType) error {
	parsed, err := domain.ParseContentType(string(contentType))
	if err != nil {
		return err
	}
	if parsed != contentType {
		return fmt.Errorf("%w: %q is not written in lowercase", domain.ErrInvalidContentType, contentType)
	}
	return nil
}
