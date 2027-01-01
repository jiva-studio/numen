package searchquery_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/celquery"
	searchquerydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/searchquery"
)

func TestTheQueryCheckReadsTheCurrentCatalogWithoutEvaluatingTheQuery(t *testing.T) {
	catalog := getShelfCatalog()
	find := searchquery.NewFindSearchResults(searchquery.FindSearchResultsDeps{
		Parser: celquery.NewParser(searchquerydomain.DefaultLimits()), Clock: newClock(),
		GetCatalog: func() searchquerydomain.Catalog { return catalog },
	})
	check := searchquery.NewCheckSearchQuery(find)
	query := `(shelved("east") && meaning("tide")).rerank("tide")`
	if problems, err := check.Execute(t.Context(), query); err != nil || len(problems) != 0 {
		t.Fatalf("query with the plugin enabled: %+v, %v", problems, err)
	}
	if problems, err := check.Execute(t.Context(), `shelved(1)`); err != nil || len(problems) == 0 {
		t.Errorf("wrong argument type: %+v, %v", problems, err)
	}
	catalog = getReaderCatalog()
	if problems, err := check.Execute(t.Context(), query); err != nil || len(problems) == 0 {
		t.Errorf("query with the plugin disabled: %+v, %v", problems, err)
	}
}

func TestTheQueryCheckReportsPositionsAndRulesOfTheLanguage(t *testing.T) {
	find := searchquery.NewFindSearchResults(searchquery.FindSearchResultsDeps{
		Parser: celquery.NewParser(searchquerydomain.DefaultLimits()), Clock: newClock(),
	})
	check := searchquery.NewCheckSearchQuery(find)
	problems, err := check.Execute(t.Context(), "meaning(\"река\") &&\n  (meanin(\"b\"))")
	if err != nil || len(problems) != 1 || problems[0].Line != 2 || problems[0].Column != 4 || problems[0].Suggestion != "meaning" {
		t.Fatalf("misspelled function: %+v, %v", problems, err)
	}
	for _, query := range []string{`words("a") &&`, `!words("a")`, `kind == "unknown"`} {
		if problems, err := check.Execute(t.Context(), query); err != nil || len(problems) == 0 {
			t.Errorf("query %q: %+v, %v", query, problems, err)
		}
	}
	if problems, err := check.Execute(t.Context(), " \t "); err != nil || len(problems) != 1 || problems[0].Message != "searchQuery.empty" {
		t.Errorf("empty query: %+v, %v", problems, err)
	}
	find.Limits.MaxQueryBytes = 3
	if problems, err := check.Execute(t.Context(), `words("a")`); err != nil || len(problems) != 1 || problems[0].Message != "searchQuery.queryTooLong" {
		t.Errorf("query length: %+v, %v", problems, err)
	}
}

type failedParser struct {
	err error
}

func (p failedParser) ParseQuery(string, searchquerydomain.Catalog) (searchquerydomain.RawNode, error) {
	return searchquerydomain.RawNode{}, p.err
}

func TestTheQueryCheckReturnsCancellationAndParserFailures(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	find := searchquery.NewFindSearchResults(searchquery.FindSearchResultsDeps{
		Parser: celquery.NewParser(searchquerydomain.DefaultLimits()), Clock: newClock(),
		GetCatalog: func() searchquerydomain.Catalog {
			cancel()
			return getReaderCatalog()
		},
	})
	check := searchquery.NewCheckSearchQuery(find)
	if problems, err := check.Execute(ctx, `words("a")`); !errors.Is(err, context.Canceled) || len(problems) != 0 {
		t.Errorf("cancel during the check: %+v, %v", problems, err)
	}
	if problems, err := check.Execute(ctx, ""); !errors.Is(err, context.Canceled) || len(problems) != 0 {
		t.Errorf("cancel before the check: %+v, %v", problems, err)
	}
	failure := errors.New("cannot declare the functions")
	find = searchquery.NewFindSearchResults(searchquery.FindSearchResultsDeps{Parser: failedParser{err: failure}, Clock: newClock()})
	if problems, err := searchquery.NewCheckSearchQuery(find).Execute(t.Context(), `words("a")`); !errors.Is(err, failure) || len(problems) != 0 {
		t.Errorf("invalid catalog: %+v, %v", problems, err)
	}
}
