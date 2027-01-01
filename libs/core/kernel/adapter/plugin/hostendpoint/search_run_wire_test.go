package hostendpoint

import (
	"math"
	"strconv"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	searchqueryusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/searchquery"
)

func TestSearchResultsPreserveTheLastRepresentableByteAndLine(t *testing.T) {
	passage := domain.SearchResult{Path: "notes/sea.md", Start: math.MaxInt32 - 1, Length: 1, MatchLine: math.MaxInt32}
	results, err := writeSearchResults([]domain.SearchResult{passage})
	if err != nil || len(results) != 1 {
		t.Fatalf("text results = %v, error = %v", results, err)
	}
	query, err := writeQueryResult(searchquery.SearchResult{
		Document: searchquery.Document{Path: passage.Path}, Chunks: []searchquery.ChunkRange{{ID: "c1"}},
		Start: passage.Start, Length: passage.Length, MatchLine: passage.MatchLine,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, result := range []*v1.SearchResult{results[0], query} {
		if result.GetMatchLine() != math.MaxInt32 || result.GetByteRange().GetEnd() != math.MaxInt32 {
			t.Errorf("passage = %v", result)
		}
	}
}

func TestSearchResultsRejectUnrepresentablePassagesWithoutReturningAPartialPage(t *testing.T) {
	invalids := map[string]domain.SearchResult{
		"negative start":  {Start: -1, Length: 2},
		"negative length": {Start: 2, Length: -1},
		"negative line":   {MatchLine: -1},
	}
	if strconv.IntSize == 64 {
		line := int(math.MaxInt32)
		invalids["end too large"] = domain.SearchResult{Start: line, Length: 1}
		invalids["line too large"] = domain.SearchResult{MatchLine: line + 1}
	}
	for name, invalid := range invalids {
		results, err := writeSearchResults([]domain.SearchResult{{Path: "good.md"}, invalid})
		if results != nil || connect.CodeOf(err) != connect.CodeOutOfRange {
			t.Errorf("%s: text results = %v, error = %v", name, results, err)
		}
		page := searchqueryusecase.Page{}
		page.Record.Results.Results = []searchquery.SearchResult{
			{Document: searchquery.Document{Path: "good.md"}},
			{Start: invalid.Start, Length: invalid.Length, MatchLine: invalid.MatchLine},
		}
		state, err := writeSearchState(page)
		if state != nil || connect.CodeOf(err) != connect.CodeOutOfRange {
			t.Errorf("%s: query state = %v, error = %v", name, state, err)
		}
	}
}

func TestSearchStateNamesTheScoringMethod(t *testing.T) {
	for kind, want := range map[searchquery.ScoreKind]string{
		searchquery.ScoreNone:    "none",
		searchquery.ScoreMeaning: "meaning",
		searchquery.ScoreWords:   "words",
		searchquery.ScoreFused:   "fused",
		searchquery.ScoreRerank:  "rerank",
	} {
		page := searchqueryusecase.Page{}
		page.Record.Results.ScoreKind = kind
		state, err := writeSearchState(page)
		if err != nil || state.GetScoreKind() != want {
			t.Errorf("score kind %d: state = %v, error = %v, want %q", kind, state, err, want)
		}
	}
}

func TestSearchCatalogDistinguishesStagesVariablesAndFunctions(t *testing.T) {
	catalog := searchquery.Catalog{Functions: []searchquery.Function{
		{Name: "top", IsStage: true},
		{Name: "size", IsVariable: true, Level: searchquery.LevelDocument},
		{Name: "words"},
	}}
	functions := writeSearchFunctions(catalog)
	if len(functions) != 3 || functions[0].GetKind() != "stage" || functions[0].GetLevel() != "" ||
		functions[1].GetKind() != "variable" || functions[1].GetLevel() != "document" ||
		functions[2].GetKind() != "function" || functions[2].GetLevel() != "chunk" {
		t.Errorf("functions = %v", functions)
	}
}
