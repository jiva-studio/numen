package searchquery

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestFillDocumentsOfNoResultReadsNothing(t *testing.T) {
	t.Parallel()
	lister := &stubDocumentQueries{}
	u := &EvaluateQuery{documents: lister}
	if err := u.FillDocuments(t.Context(), domain.Vault{ID: "v1"}, nil); err != nil || len(lister.calls) != 0 {
		t.Fatalf("FillDocuments = %v after %d reads, want no read", err, len(lister.calls))
	}
}

func TestFillDocumentsReturnsTheErrorOfTheIndex(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	u := &EvaluateQuery{documents: &stubDocumentQueries{err: boom}}
	results := []searchquery.SearchResult{{Document: searchquery.Document{Path: "a.md"}}}
	if err := u.FillDocuments(t.Context(), domain.Vault{ID: "v1"}, results); !errors.Is(err, boom) {
		t.Fatalf("FillDocuments = %v, want boom", err)
	}
}

func TestFillDocumentsSetsTheTitleTheTimeAndTheSize(t *testing.T) {
	t.Parallel()
	modifiedAt := time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)
	u := &EvaluateQuery{documents: &stubDocumentQueries{
		docs: []searchquery.Document{{Path: "a.md", Title: "Alpha", ModifiedAt: modifiedAt, Size: 42}},
	}}
	results := []searchquery.SearchResult{{Document: searchquery.Document{Path: "a.md"}}}
	if err := u.FillDocuments(t.Context(), domain.Vault{ID: "v1"}, results); err != nil {
		t.Fatal(err)
	}
	if got := results[0].Document; got.Title != "Alpha" || !got.ModifiedAt.Equal(modifiedAt) || got.Size != 42 {
		t.Fatalf("the document = %+v", got)
	}
}

func TestListScopeDocumentsListsOnlyANarrowScope(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		scope      searchquery.Scope
		documents  []searchquery.Document
		wantListed bool
	}{
		"every document":                {searchquery.Scope{Predicate: searchquery.Node{Operator: searchquery.OperatorAnd}}, []searchquery.Document{{Path: "a.md"}}, false},
		"an empty set":                  {searchquery.Scope{SetIndexes: []int{0}}, []searchquery.Document{{Path: "a.md"}}, true},
		"more documents than the limit": {searchquery.Scope{PathPrefixes: []string{"a"}}, []searchquery.Document{{Path: "a.md"}, {Path: "b.md"}}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := &documentReader{
				lister:    &stubDocumentQueries{docs: c.documents},
				kinds:     queryKinds{contentTypes: &stubContentTypes{}},
				calls:     &stubDocumentCalls{},
				documents: map[string]searchquery.Document{},
				sets:      []map[string]bool{{}},
				req:       &searchquery.Evaluation{Vault: domain.Vault{ID: "v1"}, Limits: searchquery.Limits{MaxDocuments: 1}},
			}
			docs, isListed, err := r.listScopeDocuments(t.Context(), c.scope)
			if err != nil || isListed != c.wantListed || docs != nil {
				t.Errorf("listScopeDocuments = (%v, %v, %v), want (nil, %v, nil)", docs, isListed, err, c.wantListed)
			}
		})
	}
}

func TestHasPositiveDocumentLeafIgnoresANegatedLeaf(t *testing.T) {
	t.Parallel()
	for _, isNegated := range []bool{true, false} {
		node := searchquery.Node{Operator: searchquery.OperatorLeaf, IsNegated: isNegated, Leaf: searchquery.Leaf{Kind: searchquery.LeafCompare}}
		if got := hasPositiveDocumentLeaf(node); got == isNegated {
			t.Errorf("hasPositiveDocumentLeaf with IsNegated %v = %v", isNegated, got)
		}
	}
}

func TestGetChunkTotalAddsTheChunksOfEachDocument(t *testing.T) {
	t.Parallel()
	if total := getChunkTotal([]searchquery.Document{{ChunkCount: 3}, {ChunkCount: 4}}); total != 7 {
		t.Fatalf("getChunkTotal = %d, want 7", total)
	}
}

func TestGetPathsKeepsTheOrderOfTheDocuments(t *testing.T) {
	t.Parallel()
	if got := getPaths([]searchquery.Document{{Path: "x"}, {Path: "y"}}); !slices.Equal(got, []string{"x", "y"}) {
		t.Fatalf("getPaths = %v, want [x y]", got)
	}
}
