package searchquery

import (
	"context"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func newWordSearch() *wordSearch {
	return &wordSearch{
		warnings: &warnings{},
		req: &searchquery.Evaluation{
			Vault:  domain.Vault{ID: "v1"},
			Query:  searchquery.Query{Conditions: []searchquery.Condition{{Text: "hello"}}},
			Scopes: []searchquery.Scope{{PathPrefixes: []string{"notes/"}}},
			Limits: searchquery.Limits{
				CandidatesPerCondition: 2,
				ExactScanChunks:        5,
				MaxCoarseCandidates:    8,
			},
		},
	}
}

func TestNewWordQueryNamesThePathsOfAFewListedDocuments(t *testing.T) {
	t.Parallel()
	s := newWordSearch()
	if q, ok := s.newWordQuery(0, nil, true); ok || q.Expression != "hello" || q.Limit != 2 {
		t.Errorf("empty scope = %+v, %v, want expression hello, limit 2 and no documents", q, ok)
	}
	q, ok := s.newWordQuery(0, []searchquery.Document{{Path: "a.md", ChunkCount: 5}}, true)
	if !ok || !slices.Equal(q.Paths, []string{"a.md"}) {
		t.Errorf("newWordQuery at the limit = (%+v, %v), want the path a.md", q, ok)
	}
	q, ok = s.newWordQuery(0, []searchquery.Document{{Path: "a.md", ChunkCount: 6}}, true)
	if !ok || len(q.Paths) != 0 || !slices.Equal(q.PathPrefixes, []string{"notes/"}) {
		t.Errorf("newWordQuery over the limit = (%+v, %v), want the prefix notes/", q, ok)
	}
}

func TestFindWordsReturnsOnlyIndexedMatchesInOpenScope(t *testing.T) {
	s := newWordSearch()
	s.req.Scopes[0] = searchquery.Scope{Predicate: searchquery.Node{Operator: searchquery.OperatorAnd}}
	s.words = &stubWordQueries{findFn: func(_ context.Context, _ domain.VaultID, _ searchquery.WordQuery) ([]searchquery.WordMatch, error) {
		return []searchquery.WordMatch{{Chunk: "a"}}, nil
	}}
	ids, err := s.findWords(t.Context(), 0, nil, false)
	if err != nil || !slices.Equal(ids, []domain.ChunkID{"a"}) {
		t.Errorf("words = %v, %v, want a", ids, err)
	}
}

func TestFindWordsDoublesTheLimitUpToItsMaximumAndWarns(t *testing.T) {
	t.Parallel()
	s := newWordSearch()
	var limits []int
	s.words = &stubWordQueries{
		findFn: func(_ context.Context, _ domain.VaultID, q searchquery.WordQuery) ([]searchquery.WordMatch, error) {
			limits = append(limits, q.Limit)
			return slices.Repeat([]searchquery.WordMatch{{Chunk: "c"}}, q.Limit), nil
		},
	}
	s.filter = func(_ context.Context, _ searchquery.Scope, _ []domain.ChunkID) (map[domain.ChunkID]bool, error) {
		return map[domain.ChunkID]bool{}, nil
	}
	ids, err := s.findWords(t.Context(), 0, nil, false)
	if err != nil || len(ids) != 0 || !slices.Equal(limits, []int{2, 4, 8}) || len(s.warnings.list) != 1 || s.warnings.list[0].Params["limit"] != "8" || s.warnings.list[0].Params["total"] != "2" {
		t.Fatalf("findWords = (%v, %v) with the limits %v and the warnings %v", ids, err, limits, s.warnings.list)
	}
}
