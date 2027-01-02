package searchquery

import (
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func newSetReader(contents *stubNoteContents, set searchquery.SetCondition) *documentReader {
	return &documentReader{
		contents: contents,
		warnings: &warnings{},
		req: &searchquery.Evaluation{
			Vault: domain.Vault{ID: "v1"},
			Query: searchquery.Query{Sets: []searchquery.SetCondition{set}},
		},
	}
}

func TestAHeadingSetDoesNotCountUnreadableFrontmatter(t *testing.T) {
	t.Parallel()
	contents := &stubNoteContents{
		headings: []searchquery.HeadingEntry{
			{Path: "a.md", Text: "Intro Guide"},
			{Path: "b.md", Text: "Unrelated"},
		},
		unreadable: 3,
	}
	r := newSetReader(contents, searchquery.SetCondition{Function: searchquery.FunctionHasHeading, Text: "intro guide"})
	if err := r.findSets(t.Context()); err != nil {
		t.Fatal(err)
	}
	if contents.countCalls != 0 || len(r.warnings.list) != 0 {
		t.Errorf("findSets counted %d times and warned %v", contents.countCalls, r.warnings.list)
	}
	if !r.sets[0]["a.md"] || r.sets[0]["b.md"] {
		t.Errorf("the notes with the heading = %v, want a.md", r.sets[0])
	}
}

func TestFindSetsOfALinkFunctionNeedsLinks(t *testing.T) {
	t.Parallel()
	r := newSetReader(&stubNoteContents{}, searchquery.SetCondition{Function: "isParentOf", Target: "a"})
	if err := r.findSets(t.Context()); !errors.Is(err, searchquery.ErrNoLinks) {
		t.Fatalf("findSets = %v, want ErrNoLinks", err)
	}
}

func TestFindSetsReturnsTheErrorOfTheFrontmatterCount(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	r := newSetReader(&stubNoteContents{unreadableErr: boom}, searchquery.SetCondition{Function: searchquery.FunctionHasProperty, Key: "k"})
	if err := r.findSets(t.Context()); !errors.Is(err, boom) {
		t.Fatalf("findSets = %v, want boom", err)
	}
}

func TestPropertySetWithoutFrontmatterErrors(t *testing.T) {
	r := newSetReader(&stubNoteContents{}, searchquery.SetCondition{Function: searchquery.FunctionHasProperty, Key: "k"})
	if err := r.findSets(t.Context()); err != nil || len(r.warnings.list) != 0 {
		t.Errorf("sets = %v, warnings = %v, want success without warnings", err, r.warnings.list)
	}
}

func TestGetMembershipHasOneFieldForEachSet(t *testing.T) {
	t.Parallel()
	r := &documentReader{sets: []map[string]bool{{"c.md": true, "a.md": true}, {"a.md": true}}}
	if got := r.getMembership("c.md"); !slices.Equal(got, []bool{true, false}) {
		t.Fatalf("getMembership = %v, want [true false]", got)
	}
}

func TestEqualSizeSetsPreferFirstCandidateList(t *testing.T) {
	r := &documentReader{sets: []map[string]bool{{"a.md": true}, {"b.md": true}}}
	got, ok := r.getSetPaths([]int{0, 1})
	if !ok || !slices.Equal(got, []string{"a.md"}) {
		t.Errorf("paths = %v, %v, want a.md", got, ok)
	}
}

func TestGetSetPathsSortsThePathsOfTheSmallestSet(t *testing.T) {
	t.Parallel()
	r := &documentReader{sets: []map[string]bool{
		{"c.md": true, "a.md": true, "b.md": true},
		{"b.md": true, "a.md": true},
	}}
	paths, ok := r.getSetPaths([]int{0, 1})
	if !ok || !slices.Equal(paths, []string{"a.md", "b.md"}) {
		t.Errorf("getSetPaths = (%v, %v), want [a.md b.md]", paths, ok)
	}
	if _, ok := r.getSetPaths(nil); ok {
		t.Error("getSetPaths of no set reported paths")
	}
}

func newCompareReader(lister *stubDocumentQueries, root searchquery.Node) *documentReader {
	return &documentReader{
		lister:    lister,
		kinds:     queryKinds{contentTypes: &stubContentTypes{}},
		calls:     &stubDocumentCalls{},
		documents: map[string]searchquery.Document{"a.md": {Path: "a.md"}},
		req:       &searchquery.Evaluation{Vault: domain.Vault{ID: "v1"}, Query: searchquery.Query{Root: root}},
	}
}

func TestLoadDocumentsSkipsKnownPathsAndReportsIndexFailure(t *testing.T) {
	failure := errors.New("read failure")
	lister := &stubDocumentQueries{err: failure}
	r := newCompareReader(lister, searchquery.Node{Operator: searchquery.OperatorLeaf, Leaf: searchquery.Leaf{Kind: searchquery.LeafCompare}})
	if err := r.loadDocuments(t.Context(), []string{"a.md"}); err != nil || len(lister.calls) != 0 {
		t.Errorf("known path: %v, calls = %v", err, lister.calls)
	}
	if err := r.loadDocuments(t.Context(), []string{"b.md"}); !errors.Is(err, failure) {
		t.Errorf("unknown path: %v, want index failure", err)
	}
}

func TestLoadDocumentsReadsNothingForAQueryWithoutAComparison(t *testing.T) {
	t.Parallel()
	lister := &stubDocumentQueries{}
	r := newCompareReader(lister, searchquery.Node{Operator: searchquery.OperatorLeaf, Leaf: searchquery.Leaf{Kind: searchquery.LeafWords}})
	if err := r.loadDocuments(t.Context(), []string{"b.md"}); err != nil || len(lister.calls) != 0 {
		t.Fatalf("loadDocuments = %v after %d reads, want no read", err, len(lister.calls))
	}
}

func TestLoadDocumentsReadsEachMissingDocumentOnce(t *testing.T) {
	t.Parallel()
	lister := &stubDocumentQueries{
		docs: []searchquery.Document{{Path: "b.md", Title: "B", SourceKind: domain.KindNote}},
	}
	r := newCompareReader(lister, searchquery.Node{
		Operator: searchquery.OperatorAnd,
		Children: []searchquery.Node{
			{Operator: searchquery.OperatorLeaf, Leaf: searchquery.Leaf{Kind: searchquery.LeafCompare}},
		},
	})
	if err := r.loadDocuments(t.Context(), []string{"a.md", "b.md", "b.md"}); err != nil {
		t.Fatal(err)
	}
	if len(lister.calls) != 1 || !slices.Equal(lister.calls[0].Paths, []string{"b.md"}) {
		t.Errorf("loadDocuments read %+v, want b.md once", lister.calls)
	}
	if r.documents["b.md"].Title != "B" {
		t.Errorf("the loaded document = %+v", r.documents["b.md"])
	}
}
