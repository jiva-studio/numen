package searchquery

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestScopeAndCandidateDocumentsPropagateListingAndMatchingFailures(t *testing.T) {
	t.Parallel()
	failure := errors.New("documents unavailable")
	predicate := searchquery.Node{Operator: searchquery.OperatorLeaf, Leaf: searchquery.Leaf{Kind: searchquery.LeafPathPrefix, Prefix: "a"}}
	scope := searchquery.Scope{Predicate: predicate}
	for name, reader := range map[string]*documentReader{
		"listing":  {lister: &stubDocumentQueries{err: failure}, calls: &stubDocumentCalls{}},
		"matching": {lister: &stubDocumentQueries{docs: []searchquery.Document{{Path: "a.md"}}}, calls: &stubDocumentCalls{matchErr: failure}},
	} {
		reader.req = &searchquery.Evaluation{Query: searchquery.Query{Root: predicate}, Limits: searchquery.Limits{MaxDocuments: 1}}
		if got, listed, err := reader.listScopeDocuments(t.Context(), scope); !errors.Is(err, failure) || listed || got != nil {
			t.Errorf("%s scope = %v, %v, %v", name, got, listed, err)
		}
		if got, err := reader.listCandidateDocuments(t.Context()); !errors.Is(err, failure) || got != nil {
			t.Errorf("%s candidates = %v, %v", name, got, err)
		}
	}
}

func TestDocumentScopeAcceptsExactlyTheLimitAndFiltersEachPath(t *testing.T) {
	t.Parallel()
	predicate := searchquery.Node{Operator: searchquery.OperatorLeaf, Leaf: searchquery.Leaf{Kind: searchquery.LeafPathPrefix, Prefix: "notes/"}}
	lister := &stubDocumentQueries{docs: []searchquery.Document{{Path: "notes/a.md", SourceKind: domain.KindNote}, {Path: "other/b.md", SourceKind: domain.KindNote}}}
	reader := &documentReader{
		req:    &searchquery.Evaluation{Query: searchquery.Query{Root: predicate}, Limits: searchquery.Limits{MaxDocuments: 2}},
		lister: lister, calls: &stubDocumentCalls{}, kinds: queryKinds{contentTypes: &stubContentTypes{}},
		documents: map[string]searchquery.Document{}, sets: []map[string]bool{{"notes/a.md": true}},
	}
	docs, listed, err := reader.listScopeDocuments(t.Context(), searchquery.Scope{Predicate: predicate})
	if err != nil || !listed || len(docs) != 1 || docs[0].Path != "notes/a.md" || !slices.Equal(docs[0].IsInSet, []bool{true}) {
		t.Errorf("scope = %+v, %v, %v", docs, listed, err)
	}
	docs, err = reader.listCandidateDocuments(t.Context())
	if err != nil || len(docs) != 1 || docs[0].Path != "notes/a.md" {
		t.Errorf("candidates = %+v, %v", docs, err)
	}
	if got := reader.getDocument("notes/a.md", domain.KindNote); !slices.Equal(got.IsInSet, []bool{true}) {
		t.Errorf("membership = %v", got.IsInSet)
	}
}

func TestSetErrorsPropagateWithoutFrontmatterWarnings(t *testing.T) {
	t.Parallel()
	failure := errors.New("metadata unavailable")
	for _, test := range []struct {
		condition searchquery.SetCondition
		contents  *stubNoteContents
	}{
		{searchquery.SetCondition{Function: searchquery.FunctionHasHeading}, &stubNoteContents{headingsErr: failure}},
		{searchquery.SetCondition{Function: searchquery.FunctionHasProperty}, &stubNoteContents{propertiesErr: failure}},
		{searchquery.SetCondition{Function: searchquery.FunctionHasProperty}, &stubNoteContents{unreadableErr: failure}},
	} {
		reader := documentReader{contents: test.contents, req: &searchquery.Evaluation{Query: searchquery.Query{Sets: []searchquery.SetCondition{test.condition}}}, warnings: &warnings{}}
		if err := reader.findSets(t.Context()); !errors.Is(err, failure) || len(reader.warnings.list) != 0 {
			t.Errorf("set %s = %v, warnings = %v", test.condition.Function, err, reader.warnings.list)
		}
	}
}

func TestQueryStopsOnCandidateLookupFailure(t *testing.T) {
	t.Parallel()
	failure := errors.New("chunk unavailable")
	words := &stubDocumentQueries{}
	words.findFn = func(context.Context, domain.VaultID, searchquery.WordQuery) ([]searchquery.WordMatch, error) {
		return []searchquery.WordMatch{{Chunk: "a"}}, nil
	}
	u := EvaluateQuery{chunks: &candidatePlaces{err: failure}, documents: words}
	q := searchquery.Query{
		Root:       searchquery.Node{Operator: searchquery.OperatorLeaf, Leaf: searchquery.Leaf{Kind: searchquery.LeafWords}},
		Conditions: []searchquery.Condition{{Text: "tide", IsPositive: true}},
	}
	results, err := u.Execute(t.Context(), domain.Vault{ID: "v1"}, q, time.UTC, searchquery.DefaultLimits(), "g1")
	if !errors.Is(err, failure) || len(results.Results) != 0 {
		t.Errorf("search = %+v, %v, want lookup failure", results, err)
	}
}

func TestQueryStopsOnDocumentAndPluginFailures(t *testing.T) {
	t.Parallel()
	failure := errors.New("index unavailable")
	leaf := searchquery.Node{Operator: searchquery.OperatorLeaf, Leaf: searchquery.Leaf{Kind: searchquery.LeafPathPrefix, Prefix: "a"}}
	for name, test := range map[string]struct {
		query    searchquery.Query
		evaluate EvaluateQuery
		want     error
	}{
		"documents": {searchquery.Query{Root: leaf}, EvaluateQuery{documents: &stubDocumentQueries{err: failure}}, failure},
		"plugin":    {searchquery.Query{Calls: []searchquery.Call{{Function: "plugin", IsPositive: true}}}, EvaluateQuery{}, ErrNoFunctions},
		"sets":      {searchquery.Query{Sets: []searchquery.SetCondition{{Function: searchquery.FunctionHasHeading}}}, EvaluateQuery{contents: &stubNoteContents{headingsErr: failure}}, failure},
	} {
		results, err := test.evaluate.Execute(t.Context(), domain.Vault{ID: "v1"}, test.query, time.UTC, searchquery.DefaultLimits(), "g1")
		if !errors.Is(err, test.want) || len(results.Results) != 0 {
			t.Errorf("%s = %+v, %v, want %v", name, results, err, test.want)
		}
	}
}

func TestPluginMatchingPreservesBoundedSetsAndReportsFailures(t *testing.T) {
	t.Parallel()
	failure := errors.New("plugin unavailable")
	plugin := &stubSearchFunctions{
		findFn: func(_ context.Context, call searchquery.FunctionCall, limit int) (searchquery.FunctionAnswer, error) {
			if call.Function != "fnA" || limit != 3 {
				t.Errorf("find = %+v, limit %d", call, limit)
			}
			return searchquery.FunctionAnswer{Paths: []string{"a.md", "b.md"}}, nil
		},
		matchFn: func(_ context.Context, call searchquery.FunctionCall, paths []string) (searchquery.FunctionAnswer, error) {
			if call.Function != "fnB" || !slices.Equal(paths, []string{"a.md", "b.md"}) {
				t.Errorf("match = %+v, paths %v", call, paths)
			}
			return searchquery.FunctionAnswer{}, failure
		},
	}
	calls := newStubCalls(plugin)
	if err := calls.find(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := calls.withCalls(searchquery.Document{Path: "b.md"}); !slices.Equal(got.MatchedCalls, []bool{true, false}) {
		t.Errorf("matches = %v", got.MatchedCalls)
	}
	err := calls.match(t.Context(), []string{"a.md", "b.md", "a.md"})
	if !errors.Is(err, failure) {
		t.Errorf("match = %v, want plugin failure", err)
	}
}
