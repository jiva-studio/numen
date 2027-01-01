package searchquery

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestExactVectorScanContinuesAfterTheLastChunkOfAFullPage(t *testing.T) {
	t.Parallel()
	var cursors []domain.ChunkID
	vectors := &stubVectorQueries{docVecFn: func(_ context.Context, _ domain.VaultID, q searchquery.DocumentVectorQuery) ([]source.StoredVector, error) {
		cursors = append(cursors, q.After)
		if q.Limit != 1000 {
			t.Fatalf("page limit = %d, want 1000", q.Limit)
		}
		if q.After == "" {
			page := make([]source.StoredVector, 1000)
			page[999] = source.StoredVector{Chunk: "last", Vector: []byte{127, 0}}
			return page, nil
		}
		if q.After != "last" {
			t.Fatalf("unexpected cursor %q", q.After)
		}
		return []source.StoredVector{{Chunk: "next", Vector: []byte{127, 0}}}, nil
	}}
	m := meaningSearch{vectors: vectors, req: &searchquery.Evaluation{Limits: searchquery.Limits{ExactScanChunks: 1001, CandidatesPerCondition: 2}}}
	ids, err := m.findMeaning(t.Context(), 0, []float32{1, 0}, []searchquery.Document{{Path: "a.md", ChunkCount: 1001}}, true)
	if err != nil || !slices.Equal(cursors, []domain.ChunkID{"", "last"}) || !slices.Equal(ids, []domain.ChunkID{"last", "next"}) {
		t.Errorf("exact scan = %v, %v, cursors = %v", ids, err, cursors)
	}
}

func TestVectorFailuresStopTheSearch(t *testing.T) {
	t.Parallel()
	failure := errors.New("vectors unavailable")
	req := &searchquery.Evaluation{Limits: searchquery.DefaultLimits(), Scopes: []searchquery.Scope{{}}}
	for _, test := range []struct {
		name    string
		listed  bool
		vectors *stubVectorQueries
	}{
		{"exact", true, &stubVectorQueries{docVecFn: func(context.Context, domain.VaultID, searchquery.DocumentVectorQuery) ([]source.StoredVector, error) {
			return nil, failure
		}}},
		{"coarse", false, &stubVectorQueries{coarseFn: func(context.Context, domain.VaultID, source.CoarseQuery) ([]domain.ChunkID, error) {
			return nil, failure
		}}},
		{"stored", false, &stubVectorQueries{storedFn: func(context.Context, source.StoredVectorQuery) ([]source.StoredVector, error) { return nil, failure }}},
	} {
		m := meaningSearch{vectors: test.vectors, req: req}
		ids, err := m.findMeaning(t.Context(), 0, []float32{1, 0}, []searchquery.Document{{Path: "a.md"}}, test.listed)
		if !errors.Is(err, failure) || ids != nil {
			t.Errorf("%s = %v, %v, want failure", test.name, ids, err)
		}
	}
}

func TestCoarseSearchFiltersOnlyChunksAboveTheFloor(t *testing.T) {
	t.Parallel()
	req := &searchquery.Evaluation{Floor: 0.5, Limits: searchquery.Limits{CandidatesPerCondition: 2, CoarseOversample: 1, MaxCoarseCandidates: 8}}
	scope := searchquery.Scope{Predicate: searchquery.Node{Operator: searchquery.OperatorLeaf, Leaf: searchquery.Leaf{Kind: searchquery.LeafPathPrefix}}}
	vectors := &stubVectorQueries{
		coarseFn: func(context.Context, domain.VaultID, source.CoarseQuery) ([]domain.ChunkID, error) {
			return []domain.ChunkID{"near", "far"}, nil
		},
		storedFn: func(context.Context, source.StoredVectorQuery) ([]source.StoredVector, error) {
			return []source.StoredVector{{Chunk: "near", Vector: []byte{127, 0}}, {Chunk: "far", Vector: []byte{0, 127}}}, nil
		},
	}
	m := meaningSearch{vectors: vectors, req: req, warnings: &warnings{}}
	m.filter = func(_ context.Context, _ searchquery.Scope, ids []domain.ChunkID) (map[domain.ChunkID]bool, error) {
		if !slices.Equal(ids, []domain.ChunkID{"near"}) {
			t.Errorf("scope candidates = %v, want only near", ids)
		}
		return map[domain.ChunkID]bool{"near": true}, nil
	}
	found, err := m.searchCoarse(t.Context(), scope, []float32{1, 0})
	if err != nil || len(found) != 1 || found[0].id != "near" || len(vectors.coarseReq) != 1 || len(m.warnings.list) != 0 {
		t.Errorf("coarse search = %+v, %v, requests = %v", found, err, vectors.coarseReq)
	}
	failure := errors.New("scope unavailable")
	m.filter = func(context.Context, searchquery.Scope, []domain.ChunkID) (map[domain.ChunkID]bool, error) {
		return nil, failure
	}
	if _, err := m.searchCoarse(t.Context(), scope, []float32{1, 0}); !errors.Is(err, failure) {
		t.Errorf("scope failure = %v", err)
	}
}

func TestWordSearchRespectsEmptyScopesAndPropagatesFailures(t *testing.T) {
	t.Parallel()
	failure := errors.New("index unavailable")
	req := &searchquery.Evaluation{
		Limits: searchquery.DefaultLimits(),
		Query:  searchquery.Query{Conditions: []searchquery.Condition{{Text: "tide"}}},
		Scopes: []searchquery.Scope{{Predicate: searchquery.Node{Operator: searchquery.OperatorLeaf, Leaf: searchquery.Leaf{Kind: searchquery.LeafPathPrefix}}}},
	}
	words := &stubWordQueries{findFn: func(context.Context, domain.VaultID, searchquery.WordQuery) ([]searchquery.WordMatch, error) {
		return nil, failure
	}}
	w := wordSearch{words: words, req: req}
	if got, err := w.findWords(t.Context(), 0, nil, true); err != nil || len(got) != 0 {
		t.Errorf("empty scope = %v, %v", got, err)
	}
	if _, err := w.findWords(t.Context(), 0, nil, false); !errors.Is(err, failure) {
		t.Errorf("word search failure = %v", err)
	}
	words.findFn = func(context.Context, domain.VaultID, searchquery.WordQuery) ([]searchquery.WordMatch, error) {
		return []searchquery.WordMatch{{Chunk: "a"}}, nil
	}
	w.filter = func(context.Context, searchquery.Scope, []domain.ChunkID) (map[domain.ChunkID]bool, error) {
		return nil, failure
	}
	if _, err := w.findWords(t.Context(), 0, nil, false); !errors.Is(err, failure) {
		t.Errorf("word scope failure = %v", err)
	}
}

func TestWordSearchStopsAtTheCandidateThreshold(t *testing.T) {
	t.Parallel()
	req := &searchquery.Evaluation{
		Limits: searchquery.Limits{CandidatesPerCondition: 2, MaxCoarseCandidates: 8},
		Query:  searchquery.Query{Conditions: []searchquery.Condition{{Text: "tide"}}},
		Scopes: []searchquery.Scope{{Predicate: searchquery.Node{Operator: searchquery.OperatorLeaf, Leaf: searchquery.Leaf{Kind: searchquery.LeafPathPrefix}}}},
	}
	var limits []int
	words := &stubWordQueries{findFn: func(_ context.Context, _ domain.VaultID, q searchquery.WordQuery) ([]searchquery.WordMatch, error) {
		limits = append(limits, q.Limit)
		return []searchquery.WordMatch{{Chunk: "a"}, {Chunk: "b"}}, nil
	}}
	w := wordSearch{words: words, req: req, warnings: &warnings{}}
	w.filter = func(context.Context, searchquery.Scope, []domain.ChunkID) (map[domain.ChunkID]bool, error) {
		return map[domain.ChunkID]bool{"a": true, "b": true}, nil
	}
	ids, err := w.findWords(t.Context(), 0, nil, false)
	if err != nil || !slices.Equal(ids, []domain.ChunkID{"a", "b"}) || !slices.Equal(limits, []int{2}) {
		t.Errorf("words = %v, %v, limits = %v", ids, err, limits)
	}
}
