package searchquery

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestDocumentReaderSetsAndLoadDocuments(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	boom := errors.New("boom")

	// Heading set does not trigger CountUnreadableFrontmatter.
	contents := &stubNoteContents{
		headings: []searchquery.HeadingEntry{
			{Path: "a.md", Text: "Intro Guide"},
			{Path: "b.md", Text: "Unrelated"},
		},
		unreadable: 3,
	}
	warns := &warnings{}
	r := &documentReader{
		contents: contents,
		warnings: warns,
		req: &searchquery.Evaluation{
			Vault: domain.Vault{ID: "v1"},
			Query: searchquery.Query{
				Sets: []searchquery.SetCondition{
					{Function: searchquery.FunctionHasHeading, Text: "intro guide"},
				},
			},
		},
	}
	if err := r.findSets(ctx); err != nil {
		t.Fatalf("findSets heading: %v", err)
	}
	if contents.countCalls != 0 || len(warns.list) != 0 {
		t.Fatalf("heading set should not count unreadable frontmatter: calls=%d warns=%v", contents.countCalls, warns.list)
	}
	if !r.sets[0]["a.md"] || r.sets[0]["b.md"] {
		t.Fatalf("heading members = %v", r.sets[0])
	}

	// Property set counts unreadable frontmatter and warns when count > 0.
	contents = &stubNoteContents{
		properties: []searchquery.PropertyEntry{
			{Path: "a.md", Value: searchquery.PropertyValue{Kind: searchquery.PropertyString, Text: "done"}},
			{Path: "b.md", Value: searchquery.PropertyValue{Kind: searchquery.PropertyString, Text: "draft"}},
		},
		unreadable: 2,
	}
	warns = &warnings{}
	r = &documentReader{
		contents: contents,
		warnings: warns,
		req: &searchquery.Evaluation{
			Vault: domain.Vault{ID: "v1"},
			Zone:  time.UTC,
			Query: searchquery.Query{
				Sets: []searchquery.SetCondition{
					{
						Function:   searchquery.FunctionProperty,
						Key:        "status",
						Comparison: searchquery.ComparisonEqual,
						Operands:   []searchquery.Value{{Kind: searchquery.ValueString, Text: "done"}},
					},
				},
			},
		},
	}
	if err := r.findSets(ctx); err != nil {
		t.Fatalf("findSets property: %v", err)
	}
	if contents.countCalls != 1 || len(warns.list) != 1 || !strings.Contains(warns.list[0], "2 notes") {
		t.Fatalf("expected unreadable warning, got calls=%d warns=%v", contents.countCalls, warns.list)
	}
	if !r.sets[0]["a.md"] || r.sets[0]["b.md"] {
		t.Fatalf("property members = %v", r.sets[0])
	}

	// Link function with nil links returns ErrNoLinks.
	r.req.Query.Sets = []searchquery.SetCondition{{Function: "isParentOf", Target: "a"}}
	if err := r.findSets(ctx); !errors.Is(err, ErrNoLinks) {
		t.Fatalf("expected ErrNoLinks, got %v", err)
	}

	// CountUnreadableFrontmatter error propagates.
	r.contents = &stubNoteContents{unreadableErr: boom}
	r.req.Query.Sets = []searchquery.SetCondition{{Function: searchquery.FunctionHasProperty, Key: "k"}}
	if err := r.findSets(ctx); !errors.Is(err, boom) {
		t.Fatalf("expected unreadable error, got %v", err)
	}

	// getMembership and getSetPaths choose smallest set and sort paths.
	r.sets = []map[string]bool{
		{"c.md": true, "a.md": true, "b.md": true},
		{"b.md": true, "a.md": true},
	}
	if got := r.getMembership("c.md"); !slices.Equal(got, []bool{true, false}) {
		t.Fatalf("getMembership = %v", got)
	}
	paths, ok := r.getSetPaths([]int{0, 1})
	if !ok || !slices.Equal(paths, []string{"a.md", "b.md"}) {
		t.Fatalf("getSetPaths = (%v, %v)", paths, ok)
	}
	if _, ok := r.getSetPaths(nil); ok {
		t.Fatalf("empty indexes should return ok=false")
	}

	// loadDocuments skips when no compare leaf, deduplicates missing paths, and fills kinds.
	lister := &stubDocumentQueries{
		docs: []searchquery.Document{{Path: "b.md", Title: "B", SourceKind: domain.KindNote}},
	}
	r = &documentReader{
		lister:    lister,
		kinds:     queryKinds{contentTypes: &stubContentTypes{}},
		calls:     &stubDocumentCalls{},
		documents: map[string]searchquery.Document{"a.md": {Path: "a.md"}},
		req: &searchquery.Evaluation{
			Vault: domain.Vault{ID: "v1"},
			Query: searchquery.Query{Root: searchquery.Node{Operator: searchquery.OperatorLeaf, Leaf: searchquery.Leaf{Kind: searchquery.LeafWords}}},
		},
	}
	if err := r.loadDocuments(ctx, []string{"b.md"}); err != nil || len(lister.calls) != 0 {
		t.Fatalf("no compare leaf should skip lister: calls=%d err=%v", len(lister.calls), err)
	}
	r.req.Query.Root = searchquery.Node{
		Operator: searchquery.OperatorAnd,
		Children: []searchquery.Node{
			{Operator: searchquery.OperatorLeaf, Leaf: searchquery.Leaf{Kind: searchquery.LeafCompare}},
		},
	}
	if err := r.loadDocuments(ctx, []string{"a.md", "b.md", "b.md"}); err != nil {
		t.Fatalf("loadDocuments: %v", err)
	}
	if len(lister.calls) != 1 || !slices.Equal(lister.calls[0].Paths, []string{"b.md"}) {
		t.Fatalf("expected deduplicated missing [b.md], got %+v", lister.calls)
	}
	if r.documents["b.md"].Title != "B" {
		t.Fatalf("loaded doc = %+v", r.documents["b.md"])
	}
}

/* ------------------------------- meaning.go ------------------------------- */

func TestMeaningSearchEmbedScanCoarseAndBest(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	boom := errors.New("boom")

	// embed: no meaning conditions returns nil without calling source.
	src := &stubQuerySource{}
	m := &meaningSearch{
		source:   src,
		warnings: &warnings{},
		req: &searchquery.Evaluation{
			Query: searchquery.Query{Conditions: []searchquery.Condition{{IsMeaning: false, Text: "w"}}},
		},
	}
	if got, err := m.embed(ctx); err != nil || got != nil {
		t.Fatalf("no meaning = (%v, %v)", got, err)
	}

	// embed: error and vector count mismatch.
	m.req.Query.Conditions = []searchquery.Condition{
		{IsMeaning: false, Text: "w"},
		{IsMeaning: true, Text: "m1"},
	}
	src.err = boom
	if _, err := m.embed(ctx); !errors.Is(err, boom) {
		t.Fatalf("expected embed error, got %v", err)
	}
	src.err = nil
	src.vectors = [][]float32{{1, 0}, {0, 1}}
	if _, err := m.embed(ctx); err == nil {
		t.Fatalf("expected count mismatch error")
	}

	// embed: maps to condition index 1.
	src.vectors = [][]float32{{1, 0, 0, 0}}
	embedded, err := m.embed(ctx)
	if err != nil || len(embedded) != 1 || len(embedded[1]) != 4 {
		t.Fatalf("embedded = (%v, %v)", embedded, err)
	}

	// getBest orders by descending similarity, then shorter ChunkID, then lexicographical.
	best := getBest([]similarChunk{
		{id: "10", similarity: 0.8},
		{id: "2", similarity: 0.8},
		{id: "1", similarity: 0.8},
		{id: "99", similarity: 0.9},
	}, 3)
	if !slices.Equal(best, []domain.ChunkID{"99", "1", "2"}) {
		t.Fatalf("getBest = %v", best)
	}

	// keepSimilar skips mismatched length and marks isPastFloor.
	m.req.Floor = 0.5
	kept, pastFloor := m.keepSimilar([]float32{1, 0, 0, 0}, []source.StoredVector{
		{Chunk: "bad", Vector: []byte{1, 2}},
		{Chunk: "low", Vector: []byte{0, 127, 0, 0}},
		{Chunk: "hi", Vector: []byte{127, 0, 0, 0}},
	})
	if !pastFloor || len(kept) != 1 || kept[0].id != "hi" {
		t.Fatalf("keepSimilar = (%+v, pastFloor=%v)", kept, pastFloor)
	}

	// searchCoarse doubles limit up to MaxCoarseCandidates and warns when exhausted.
	vq := &stubVectorQueries{
		coarseFn: func(_ context.Context, _ domain.VaultID, q source.CoarseQuery) ([]domain.ChunkID, error) {
			ids := make([]domain.ChunkID, q.Limit)
			for i := range ids {
				ids[i] = domain.ChunkID("c")
			}
			return ids, nil
		},
		storedFn: func(_ context.Context, _ source.StoredVectorQuery) ([]source.StoredVector, error) {
			return []source.StoredVector{{Chunk: "c", Vector: []byte{127, 0, 0, 0}}}, nil
		},
	}
	warns := &warnings{}
	m = &meaningSearch{
		vectors:  vq,
		warnings: warns,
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
	found, err := m.searchCoarse(ctx, searchquery.Scope{PathPrefixes: []string{"notes/"}}, []float32{1, 0, 0, 0})
	if err != nil || len(found) != 0 {
		t.Fatalf("searchCoarse = (%v, %v)", found, err)
	}
	if len(vq.coarseReq) != 2 || vq.coarseReq[0].Limit != 4 || vq.coarseReq[1].Limit != 8 || vq.coarseReq[0].PathPrefix != "notes/" {
		t.Fatalf("coarse requests = %+v", vq.coarseReq)
	}
	if len(warns.list) != 1 {
		t.Fatalf("expected coarse exhaustion warning, got %v", warns.list)
	}

	// scanVectors returns nil for empty documents and propagates error.
	if got, err := m.scanVectors(ctx, nil, []float32{1, 0, 0, 0}); err != nil || got != nil {
		t.Fatalf("empty scanVectors = (%v, %v)", got, err)
	}
}

/* ------------------------------ documents.go ------------------------------ */

func TestDocumentsListAndFill(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	boom := errors.New("boom")

	// FillDocuments: empty no-op, error, and populated fields.
	lister := &stubDocumentQueries{}
	u := &EvaluateQuery{documents: lister}
	if err := u.FillDocuments(ctx, domain.Vault{ID: "v1"}, nil); err != nil || len(lister.calls) != 0 {
		t.Fatalf("empty FillDocuments = (%v, calls=%d)", err, len(lister.calls))
	}
	lister.err = boom
	results := []searchquery.SearchResult{{Document: searchquery.Document{Path: "a.md"}}}
	if err := u.FillDocuments(ctx, domain.Vault{ID: "v1"}, results); !errors.Is(err, boom) {
		t.Fatalf("expected FillDocuments error, got %v", err)
	}
	fixed := time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)
	lister.err = nil
	lister.docs = []searchquery.Document{{Path: "a.md", Title: "Alpha", ModifiedAt: fixed, Size: 42}}
	if err := u.FillDocuments(ctx, domain.Vault{ID: "v1"}, results); err != nil {
		t.Fatalf("FillDocuments: %v", err)
	}
	if results[0].Document.Title != "Alpha" || !results[0].Document.ModifiedAt.Equal(fixed) || results[0].Document.Size != 42 {
		t.Fatalf("filled document = %+v", results[0].Document)
	}

	// listScopeDocuments: every document, narrowed empty set, and limit exceeded.
	r := &documentReader{
		lister:    lister,
		kinds:     queryKinds{contentTypes: &stubContentTypes{}},
		calls:     &stubDocumentCalls{},
		documents: map[string]searchquery.Document{},
		sets:      []map[string]bool{{}},
		req:       &searchquery.Evaluation{Vault: domain.Vault{ID: "v1"}, Limits: searchquery.Limits{MaxDocuments: 1}},
	}
	docs, listed, err := r.listScopeDocuments(ctx, searchquery.Scope{Predicate: searchquery.Node{Operator: searchquery.OperatorAnd}})
	if err != nil || listed || docs != nil {
		t.Fatalf("every doc = (%v, %v, %v)", docs, listed, err)
	}
	docs, listed, err = r.listScopeDocuments(ctx, searchquery.Scope{SetIndexes: []int{0}})
	if err != nil || !listed || docs != nil {
		t.Fatalf("empty narrowed set = (%v, %v, %v)", docs, listed, err)
	}
	lister.docs = []searchquery.Document{{Path: "a.md"}, {Path: "b.md"}}
	docs, listed, err = r.listScopeDocuments(ctx, searchquery.Scope{PathPrefixes: []string{"a"}})
	if err != nil || listed || docs != nil {
		t.Fatalf("over MaxDocuments should fall back to unlisted: (%v, %v, %v)", docs, listed, err)
	}

	// helpers: hasPositiveDocumentLeaf, getChunkTotal, getPaths.
	if hasPositiveDocumentLeaf(searchquery.Node{Operator: searchquery.OperatorLeaf, IsNegated: true, Leaf: searchquery.Leaf{Kind: searchquery.LeafCompare}}) {
		t.Fatalf("negated document leaf must be false")
	}
	if !hasPositiveDocumentLeaf(searchquery.Node{Operator: searchquery.OperatorLeaf, Leaf: searchquery.Leaf{Kind: searchquery.LeafCompare}}) {
		t.Fatalf("positive document leaf must be true")
	}
	if total := getChunkTotal([]searchquery.Document{{ChunkCount: 3}, {ChunkCount: 4}}); total != 7 {
		t.Fatalf("getChunkTotal = %d", total)
	}
	if got := getPaths([]searchquery.Document{{Path: "x"}, {Path: "y"}}); !slices.Equal(got, []string{"x", "y"}) {
		t.Fatalf("getPaths = %v", got)
	}
}

/* ------------------------------ functions.go ------------------------------ */

func TestFunctionCallsFindMatchAndErrors(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	boom := errors.New("boom")
	q := searchquery.Query{
		Calls: []searchquery.Call{
			{PluginID: "p1", Function: "fnA", IsPositive: true},
			{PluginID: "p1", Function: "fnB", IsPositive: false},
		},
	}
	limits := searchquery.Limits{MaxDocuments: 2}

	// Nil functions with calls returns ErrNoFunctions.
	fc := newFunctionCalls(nil, domain.Vault{ID: "v1"}, q, limits, "g1")
	if err := fc.find(ctx); !errors.Is(err, ErrNoFunctions) {
		t.Fatalf("expected ErrNoFunctions, got %v", err)
	}

	// Invalid arguments wraps into ParseError; canceled ctx returns ctx.Err().
	fc = newFunctionCalls(&stubSearchFunctions{
		findFn: func(_ context.Context, _ searchquery.FunctionCall, _ int) (searchquery.FunctionAnswer, error) {
			return searchquery.FunctionAnswer{}, searchquery.ErrInvalidFunctionArguments
		},
	}, domain.Vault{ID: "v1"}, q, limits, "g1")
	if parseErr, ok := errors.AsType[*searchquery.ParseError](fc.find(ctx)); !ok || parseErr == nil {
		t.Fatalf("expected ParseError")
	}
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()
	if err := fc.getError(cancelCtx, 0, boom); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	// find caches positive call under limit, match only calls non-found call and deduplicates paths.
	var matchCalls [][]string
	fc = newFunctionCalls(&stubSearchFunctions{
		findFn: func(_ context.Context, _ searchquery.FunctionCall, limit int) (searchquery.FunctionAnswer, error) {
			if limit != 3 {
				t.Errorf("find limit = %d, want 3", limit)
			}
			return searchquery.FunctionAnswer{Paths: []string{"a.md"}, Warning: "note"}, nil
		},
		matchFn: func(_ context.Context, _ searchquery.FunctionCall, paths []string) (searchquery.FunctionAnswer, error) {
			matchCalls = append(matchCalls, paths)
			return searchquery.FunctionAnswer{Paths: []string{"b.md", "unasked.md"}, Warning: "warn"}, nil
		},
	}, domain.Vault{ID: "v1"}, q, limits, "g1")
	if err := fc.find(ctx); err != nil {
		t.Fatalf("find: %v", err)
	}
	if err := fc.match(ctx, []string{"a.md", "b.md", "b.md"}); err != nil {
		t.Fatalf("match: %v", err)
	}
	// Second match with same paths must not re-query.
	if err := fc.match(ctx, []string{"a.md", "b.md"}); err != nil {
		t.Fatalf("second match: %v", err)
	}
	if len(matchCalls) != 1 || !slices.Equal(matchCalls[0], []string{"a.md", "b.md"}) {
		t.Fatalf("matchCalls = %v", matchCalls)
	}
	// Duplicate warnings are ignored.
	fc.addWarning("fnA", "note")
	fc.addWarning("fnA", "")
	if len(fc.warning) != 2 {
		t.Fatalf("warnings = %v", fc.warning)
	}
	docA := fc.withCalls(searchquery.Document{Path: "a.md"})
	docB := fc.withCalls(searchquery.Document{Path: "b.md"})
	docU := fc.withCalls(searchquery.Document{Path: "unasked.md"})
	if !slices.Equal(docA.MatchedCalls, []bool{true, false}) {
		t.Fatalf("docA matched = %v", docA.MatchedCalls)
	}
	if !slices.Equal(docB.MatchedCalls, []bool{false, true}) {
		t.Fatalf("docB matched = %v", docB.MatchedCalls)
	}
	if !slices.Equal(docU.MatchedCalls, []bool{false, false}) {
		t.Fatalf("unasked path must not be recorded as matched: %v", docU.MatchedCalls)
	}
}

/* --------------------------- words.go & links.go -------------------------- */

func TestWordSearchAndLinkHelpers(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	warns := &warnings{}
	ws := &wordSearch{
		warnings: warns,
		req: &searchquery.Evaluation{
			Vault: domain.Vault{ID: "v1"},
			Query: searchquery.Query{Conditions: []searchquery.Condition{{Text: "hello"}}},
			Scopes: []searchquery.Scope{
				{PathPrefixes: []string{"notes/"}},
			},
			Limits: searchquery.Limits{
				CandidatesPerCondition: 2,
				ExactScanChunks:        5,
				MaxCoarseCandidates:    4,
			},
		},
	}

	// newWordQuery: empty listed documents -> false; under limit -> paths; over limit -> prefixes.
	if _, ok := ws.newWordQuery(0, nil, true); ok {
		t.Fatalf("empty listed documents should return ok=false")
	}
	q, ok := ws.newWordQuery(0, []searchquery.Document{{Path: "a.md", ChunkCount: 5}}, true)
	if !ok || !slices.Equal(q.Paths, []string{"a.md"}) {
		t.Fatalf("exact paths query = (%+v, %v)", q, ok)
	}
	q, ok = ws.newWordQuery(0, []searchquery.Document{{Path: "a.md", ChunkCount: 6}}, true)
	if !ok || len(q.Paths) != 0 || !slices.Equal(q.PathPrefixes, []string{"notes/"}) {
		t.Fatalf("over exact scan should use scope prefixes: (%+v, %v)", q, ok)
	}

	// findWords doubles limit up to MaxCoarseCandidates and adds warning.
	var seenLimits []int
	ws.words = &stubWordQueries{
		findFn: func(_ context.Context, _ domain.VaultID, q searchquery.WordQuery) ([]searchquery.WordMatch, error) {
			seenLimits = append(seenLimits, q.Limit)
			matches := make([]searchquery.WordMatch, q.Limit)
			for i := range matches {
				matches[i] = searchquery.WordMatch{Chunk: domain.ChunkID("c")}
			}
			return matches, nil
		},
	}
	ws.filter = func(_ context.Context, _ searchquery.Scope, _ []domain.ChunkID) (map[domain.ChunkID]bool, error) {
		return map[domain.ChunkID]bool{}, nil
	}
	ids, err := ws.findWords(ctx, 0, nil, false)
	if err != nil || len(ids) != 0 || !slices.Equal(seenLimits, []int{2, 4}) || len(warns.list) != 1 {
		t.Fatalf("findWords = (%v, %v, limits=%v, warns=%v)", ids, err, seenLimits, warns.list)
	}

	// links.go helpers: getTargetMessage, markVisited, checkHierarchy.
	if msg, ok := getTargetMessage(&searchquery.AmbiguousTargetError{Target: "x"}); !ok || msg == "" {
		t.Fatalf("AmbiguousTargetError = (%q, %v)", msg, ok)
	}
	if msg, ok := getTargetMessage(&targetError{message: "not a note"}); !ok || msg != "not a note" {
		t.Fatalf("targetError = (%q, %v)", msg, ok)
	}
	if msg, ok := getTargetMessage(searchquery.ErrNoTarget); !ok || msg == "" {
		t.Fatalf("ErrNoTarget = (%q, %v)", msg, ok)
	}
	if _, ok := getTargetMessage(errors.New("other")); ok {
		t.Fatalf("unrelated error should not be target message")
	}

	visited := map[string]bool{"a.md": true}
	fresh := markVisited(visited, []string{"a.md", "b.md", "b.md", "c.md"})
	if !slices.Equal(fresh, []string{"b.md", "c.md"}) {
		t.Fatalf("markVisited = %v", fresh)
	}

	lf := &linkFinder{req: &searchquery.Evaluation{Limits: searchquery.Limits{MaxLinkDepth: 2, MaxDocuments: 3}}}
	if err := lf.checkHierarchy("a.md", 2, 1, 3); err != nil {
		t.Fatalf("at boundary should succeed: %v", err)
	}
	if err := lf.checkHierarchy("a.md", 3, 0, 3); err != nil {
		t.Fatalf("zero fresh past depth should succeed: %v", err)
	}
	if err := lf.checkHierarchy("a.md", 3, 1, 3); !errors.Is(err, searchquery.ErrLimitExceeded) {
		t.Fatalf("past MaxLinkDepth should fail: %v", err)
	}
	if err := lf.checkHierarchy("a.md", 1, 1, 4); !errors.Is(err, searchquery.ErrLimitExceeded) {
		t.Fatalf("past MaxDocuments should fail: %v", err)
	}
}
