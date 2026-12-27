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

func newEmbedSearch(src *stubQuerySource, conditions ...searchquery.Condition) *meaningSearch {
	return &meaningSearch{
		source:   src,
		warnings: &warnings{},
		req:      &searchquery.Evaluation{Query: searchquery.Query{Conditions: conditions}},
	}
}

func TestEmbedOfAQueryWithoutMeaningReturnsNoVector(t *testing.T) {
	t.Parallel()
	m := newEmbedSearch(&stubQuerySource{}, searchquery.Condition{Text: "w"})
	if got, err := m.embed(t.Context()); err != nil || got != nil {
		t.Fatalf("embed = (%v, %v), want nothing", got, err)
	}
}

func TestEmbedReturnsOneVectorForEachMeaningCondition(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	conditions := []searchquery.Condition{{Text: "w"}, {IsMeaning: true, Text: "m1"}}

	if _, err := newEmbedSearch(&stubQuerySource{err: boom}, conditions...).embed(t.Context()); !errors.Is(err, boom) {
		t.Errorf("embed = %v, want boom", err)
	}
	if _, err := newEmbedSearch(&stubQuerySource{vectors: [][]float32{{1, 0}, {0, 1}}}, conditions...).embed(t.Context()); err == nil {
		t.Error("embed accepted two vectors for one condition")
	}
	got, err := newEmbedSearch(&stubQuerySource{vectors: [][]float32{{1, 0, 0, 0}}}, conditions...).embed(t.Context())
	if err != nil || len(got) != 1 || len(got[1]) != 4 {
		t.Errorf("embed = (%v, %v), want the vector of the condition 1", got, err)
	}
}

func TestGetBestSortsEqualChunksByTheirNumber(t *testing.T) {
	t.Parallel()
	best := getBest([]similarChunk{
		{id: "10", similarity: 0.8},
		{id: "2", similarity: 0.8},
		{id: "1", similarity: 0.8},
		{id: "99", similarity: 0.9},
	}, 3)
	if !slices.Equal(best, []domain.ChunkID{"99", "1", "2"}) {
		t.Fatalf("getBest = %v, want [99 1 2]", best)
	}
}

func TestKeepSimilarDropsTheChunksBelowTheFloorAndOfAnotherSize(t *testing.T) {
	t.Parallel()
	m := &meaningSearch{req: &searchquery.Evaluation{Floor: 0.5}}
	kept, isPastFloor := m.keepSimilar([]float32{1, 0, 0, 0}, []source.StoredVector{
		{Chunk: "bad", Vector: []byte{1, 2}},
		{Chunk: "low", Vector: []byte{0, 127, 0, 0}},
		{Chunk: "hi", Vector: []byte{127, 0, 0, 0}},
	})
	if !isPastFloor || len(kept) != 1 || kept[0].id != "hi" {
		t.Fatalf("keepSimilar = (%+v, %v), want hi past the floor", kept, isPastFloor)
	}
}

func TestSearchCoarseDoublesTheLimitUpToItsMaximumAndWarns(t *testing.T) {
	t.Parallel()
	vectors := &stubVectorQueries{
		coarseFn: func(_ context.Context, _ domain.VaultID, q source.CoarseQuery) ([]domain.ChunkID, error) {
			return slices.Repeat([]domain.ChunkID{"c"}, q.Limit), nil
		},
		storedFn: func(_ context.Context, _ source.StoredVectorQuery) ([]source.StoredVector, error) {
			return []source.StoredVector{{Chunk: "c", Vector: []byte{127, 0, 0, 0}}}, nil
		},
	}
	m := &meaningSearch{
		vectors:  vectors,
		warnings: &warnings{},
		filter: func(_ context.Context, _ searchquery.Scope, _ []domain.ChunkID) (map[domain.ChunkID]bool, error) {
			return map[domain.ChunkID]bool{}, nil
		},
		req: &searchquery.Evaluation{
			Vault: domain.Vault{ID: "v1"},
			Floor: 0.5,
			Limits: searchquery.Limits{
				CandidatesPerCondition: 2,
				CoarseOversample:       2,
				MaxCoarseCandidates:    8,
			},
		},
	}
	found, err := m.searchCoarse(t.Context(), searchquery.Scope{PathPrefixes: []string{"notes/"}}, []float32{1, 0, 0, 0})
	if err != nil || len(found) != 0 {
		t.Fatalf("searchCoarse = (%v, %v), want nothing", found, err)
	}
	if got := vectors.coarseReq; len(got) != 2 || got[0].Limit != 4 || got[1].Limit != 8 || got[0].PathPrefix != "notes/" {
		t.Errorf("the requests = %+v, want the limits 4 and 8 in notes/", got)
	}
	if len(m.warnings.list) != 1 {
		t.Errorf("warnings = %v, want one", m.warnings.list)
	}
}

func TestScanVectorsOfNoDocumentReturnsNothing(t *testing.T) {
	t.Parallel()
	m := &meaningSearch{
		vectors: &stubVectorQueries{},
		req:     &searchquery.Evaluation{Vault: domain.Vault{ID: "v1"}, Floor: 0.5},
	}
	if got, err := m.scanVectors(t.Context(), nil, []float32{1, 0, 0, 0}); err != nil || got != nil {
		t.Fatalf("scanVectors = (%v, %v), want nothing", got, err)
	}
}
