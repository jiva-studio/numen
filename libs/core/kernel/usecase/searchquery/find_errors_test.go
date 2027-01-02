package searchquery_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/celquery"
	searchquerydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/searchquery"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type searchVaultLookup struct{}

func (searchVaultLookup) FindVault(name string) (domain.Vault, bool, error) {
	return domain.Vault{ID: "v1"}, name == "tide", nil
}

func TestSearchByNameReportsLookupAndPreparationErrors(t *testing.T) {
	t.Parallel()
	failure := errors.New("index unavailable")
	find := searchquery.NewFindSearchResultsByName(searchVaultLookup{}, func(_ context.Context, v domain.Vault) (*searchquery.FindSearchResults, error) {
		if v.ID != "v1" {
			t.Errorf("prepared vault %q, want v1", v.ID)
		}
		return nil, failure
	})
	for name, want := range map[string]error{"missing": vault.ErrUnknown, "tide": failure} {
		results, err := find.ExecuteByName(t.Context(), name, searchquerydomain.Request{Text: "words(\"tide\")"})
		if !errors.Is(err, want) || len(results.Results) != 0 {
			t.Errorf("search in %q = %+v, %v, want %v", name, results, err, want)
		}
	}
}

func TestSearchPropagatesErrorsFromEachExecutionStep(t *testing.T) {
	t.Parallel()
	failure := errors.New("index unavailable")
	for _, test := range []struct {
		step, query string
	}{
		{"evaluate", "words(\"a\")"},
		{"fill", "words(\"a\")"},
		{"fill", "words(\"a\").top(1)"},
		{"stage", "words(\"a\").top(1)"},
	} {
		find := searchquery.NewFindSearchResults(searchquery.FindSearchResultsDeps{
			Clock:  testsupport.NewClock(),
			Parser: celquery.NewParser(searchquerydomain.DefaultLimits()),
			Evaluate: func(context.Context, domain.Vault, searchquerydomain.Query, *time.Location, searchquerydomain.Limits, string) (searchquerydomain.SearchResults, error) {
				if test.step == "evaluate" {
					return searchquerydomain.SearchResults{}, failure
				}
				return searchquerydomain.SearchResults{Results: []searchquerydomain.SearchResult{{Document: searchquerydomain.Document{Path: "a.md"}}}}, nil
			},
			FillDocuments: func(context.Context, domain.Vault, []searchquerydomain.SearchResult) error {
				if test.step == "fill" {
					return failure
				}
				return nil
			},
			RunStages: func(_ context.Context, _ domain.Vault, _ searchquerydomain.Query, results searchquerydomain.SearchResults, _ searchquerydomain.Request) (searchquerydomain.SearchResults, error) {
				if test.step == "stage" {
					return searchquerydomain.SearchResults{}, failure
				}
				return results, nil
			},
		})
		results, err := find.Execute(t.Context(), domain.Vault{ID: "v1"}, searchquerydomain.Request{Text: test.query})
		if !errors.Is(err, failure) || len(results.Results) != 0 {
			t.Errorf("%s for %s = %+v, %v, want only the error", test.step, test.query, results, err)
		}
	}
}

func TestSearchCancellationBeforeAndAfterEvaluation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	find := searchquery.NewFindSearchResults(searchquery.FindSearchResultsDeps{
		Clock: testsupport.NewClock(), Parser: celquery.NewParser(searchquerydomain.DefaultLimits()),
		Evaluate: func(context.Context, domain.Vault, searchquerydomain.Query, *time.Location, searchquerydomain.Limits, string) (searchquerydomain.SearchResults, error) {
			return searchquerydomain.SearchResults{}, nil
		},
		FillDocuments: func(context.Context, domain.Vault, []searchquerydomain.SearchResult) error { cancel(); return nil },
	})
	if _, err := find.Execute(ctx, domain.Vault{}, searchquerydomain.Request{Text: `words("a")`}); !errors.Is(err, context.Canceled) {
		t.Errorf("after filling documents: %v, want cancellation", err)
	}
	if _, err := find.Execute(ctx, domain.Vault{}, searchquerydomain.Request{Limit: -1}); !errors.Is(err, context.Canceled) {
		t.Errorf("before validation: %v, want cancellation", err)
	}
}

func TestSearchValidatesTheLimitBeforeParsing(t *testing.T) {
	t.Parallel()
	find := searchquery.NewFindSearchResults(searchquery.FindSearchResultsDeps{Clock: testsupport.NewClock(), Parser: celquery.NewParser(searchquerydomain.DefaultLimits())})
	_, err := find.Execute(t.Context(), domain.Vault{}, searchquerydomain.Request{Limit: -1})
	if !errors.Is(err, searchquery.ErrNegativeLimit) {
		t.Errorf("limit -1 = %v, want ErrNegativeLimit", err)
	}
	_, err = find.Execute(t.Context(), domain.Vault{}, searchquerydomain.Request{Text: "words("})
	if _, ok := errors.AsType[*searchquerydomain.ParseError](err); !ok {
		t.Errorf("malformed query = %v, want ParseError", err)
	}
}
