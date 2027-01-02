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

type candidatePlaces struct {
	stubVectorQueries
	err      error
	requests [][]domain.ChunkID
}

func (p *candidatePlaces) ListSmallChunks(context.Context, domain.VaultID, []domain.ChunkID) ([]source.SmallChunk, error) {
	return nil, p.err
}

func (p *candidatePlaces) GetEnclosingResults(_ context.Context, _ domain.VaultID, ids []domain.ChunkID) ([]domain.SearchResult, error) {
	p.requests = append(p.requests, slices.Clone(ids))
	if p.err != nil {
		return nil, p.err
	}
	return []domain.SearchResult{
		{ChunkID: "a", Path: "a.md", Length: 4},
		{ChunkID: "b", Path: "b.md", Length: 4},
		{ChunkID: "same", Path: "a.md", Length: 4},
		{ChunkID: "next", Path: "a.md", Start: 4, Length: 4},
	}, nil
}

func TestCandidateListsAlternateAndDeduplicateByFileRange(t *testing.T) {
	t.Parallel()
	source := &candidatePlaces{}
	cache := placeCache{source: source, found: map[domain.ChunkID]domain.SearchResult{}}
	lists := [][]domain.ChunkID{{"a", "same", "next"}, {"b"}}
	for _, test := range []struct {
		limit     int
		ids       []domain.ChunkID
		truncated bool
	}{
		{3, []domain.ChunkID{"a", "b", "next"}, false},
		{2, []domain.ChunkID{"a", "b"}, true},
	} {
		got, truncated, err := cache.mergeLists(t.Context(), lists, test.limit)
		var ids []domain.ChunkID
		for _, result := range got {
			ids = append(ids, result.ChunkID)
		}
		if err != nil || truncated != test.truncated || !slices.Equal(ids, test.ids) {
			t.Errorf("limit %d = %v, %v, %v, want %v, %v", test.limit, ids, truncated, err, test.ids, test.truncated)
		}
	}
	if len(source.requests) != 1 || !slices.Equal(source.requests[0], []domain.ChunkID{"a", "same", "next", "b"}) {
		t.Errorf("requests = %v, want a single lookup of all candidates", source.requests)
	}
}

func TestCandidateListsSkipUnknownAndRepeatedRanges(t *testing.T) {
	cache := placeCache{source: &candidatePlaces{}, found: map[domain.ChunkID]domain.SearchResult{}}
	lists := [][]domain.ChunkID{{"missing", "a", "same", "next"}, {"b", "next"}}
	results, truncated, err := cache.mergeLists(t.Context(), lists, 4)
	if err != nil || truncated || len(results) != 3 || results[0].ChunkID != "b" || results[1].ChunkID != "a" || results[2].ChunkID != "next" {
		t.Errorf("results = %v, truncated = %t, error = %v, want [b a next]", results, truncated, err)
	}
}

func TestCandidateScopeLoadsOnlyKnownPathsAndChecksEachDocument(t *testing.T) {
	t.Parallel()
	var loaded []string
	cache := placeCache{
		source: &candidatePlaces{}, found: map[domain.ChunkID]domain.SearchResult{},
		load: func(_ context.Context, paths []string) error { loaded = paths; return nil },
		getDocument: func(path string, kind domain.SourceKind) searchquery.Document {
			return searchquery.Document{Path: path, SourceKind: kind}
		},
	}
	scope := searchquery.Scope{Predicate: searchquery.Node{Operator: searchquery.OperatorLeaf, Leaf: searchquery.Leaf{Kind: searchquery.LeafPathPrefix, Prefix: "a"}}}
	within, err := cache.filterScope(t.Context(), scope, []domain.ChunkID{"a", "missing", "b"})
	if err != nil || !slices.Equal(loaded, []string{"a.md", "b.md"}) || !within["a"] || within["b"] || within["missing"] {
		t.Errorf("loaded = %v, within = %v, err = %v", loaded, within, err)
	}
}

func TestCandidateLookupsPropagateIndexAndDocumentFailures(t *testing.T) {
	t.Parallel()
	failure := errors.New("lookup failed")
	cache := placeCache{source: &candidatePlaces{err: failure}, found: map[domain.ChunkID]domain.SearchResult{}}
	ids := []domain.ChunkID{"a"}
	if _, truncated, err := cache.mergeLists(t.Context(), [][]domain.ChunkID{ids}, 1); truncated || !errors.Is(err, failure) {
		t.Errorf("merge = %v, want index failure", err)
	}
	if _, err := cache.filterScope(t.Context(), searchquery.Scope{}, ids); !errors.Is(err, failure) {
		t.Errorf("scope = %v, want index failure", err)
	}
	cache.source = &candidatePlaces{}
	cache.load = func(context.Context, []string) error { return failure }
	if _, err := cache.filterScope(t.Context(), searchquery.Scope{}, ids); !errors.Is(err, failure) {
		t.Errorf("scope = %v, want document failure", err)
	}
}

func TestCandidatePathsPreserveOrderAndRepeatedFiles(t *testing.T) {
	t.Parallel()
	paths := getCandidatePaths([]domain.SearchResult{{Path: "a.md"}, {Path: "b.md"}, {Path: "a.md"}})
	if !slices.Equal(paths, []string{"a.md", "b.md", "a.md"}) {
		t.Errorf("candidate paths = %v", paths)
	}
}
