package searchquery

import (
	"context"
	"errors"
	"strings"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchrun"
)

// CheckSearchQuery checks the language of a query with the parser, catalog, limits and clock of the search.
type CheckSearchQuery struct {
	find *FindSearchResults
}

// NewCheckSearchQuery uses the search's parser and its current catalog.
func NewCheckSearchQuery(find *FindSearchResults) *CheckSearchQuery {
	return &CheckSearchQuery{find: find}
}

// Execute returns the problems of the query and reports an unavailable parser or cancellation as an error.
func (u *CheckSearchQuery) Execute(ctx context.Context, query string) ([]searchrun.Problem, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(query) == "" {
		return []searchrun.Problem{{Message: messageEmptyQuery}}, nil
	}
	_, err := u.find.parse(query, u.find.clock.Now().Location())
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	if _, isProblem := errors.AsType[*searchquery.ParseError](err); isProblem {
		return searchrun.ReadProblems(err), nil
	}
	return nil, err
}
