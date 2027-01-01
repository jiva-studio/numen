package searchquery

import (
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestWordErrorsUseTheMatchingConditionPosition(t *testing.T) {
	t.Parallel()
	position := searchquery.Position{Line: 2, Column: 11}
	req := &searchquery.Evaluation{Query: searchquery.Query{Root: searchquery.Node{
		Operator: searchquery.OperatorAnd,
		Children: []searchquery.Node{
			{Operator: searchquery.OperatorLeaf, Leaf: searchquery.Leaf{Kind: searchquery.LeafKindIn}},
			{Operator: searchquery.OperatorLeaf, Leaf: searchquery.Leaf{Kind: searchquery.LeafWords, ConditionIndex: 0}},
			{Operator: searchquery.OperatorOr, Children: []searchquery.Node{
				{Operator: searchquery.OperatorLeaf, Leaf: searchquery.Leaf{Kind: searchquery.LeafWords, ConditionIndex: 1, Position: position}},
			}},
		},
	}}}
	for index, want := range map[int]searchquery.Position{1: position, 2: searchquery.StartPosition()} {
		err := getWordsError(req, index, source.ErrInvalidWords)
		parse, ok := errors.AsType[*searchquery.ParseError](err)
		if !ok || len(parse.Problems) != 1 || parse.Problems[0].Position != want || parse.Problems[0].Message != messageInvalidWords {
			t.Errorf("condition %d = %v, want invalid words at %+v", index, err, want)
		}
	}
	if _, found := findConditionPosition(req.Query.Root, 2); found {
		t.Error("unknown condition found")
	}
}

func TestWordScoringReportsTheMatcherError(t *testing.T) {
	t.Parallel()
	failure := errors.New("words unavailable")
	s := scorer{
		places:  &stubChunkPlaces{},
		matcher: &stubWordMatcher{err: failure},
		words:   &stubWordQueries{},
		req:     newMeaningAndWordsEvaluation(),
	}
	_, err := s.score(t.Context(), []domain.SearchResult{{ChunkID: "c1"}}, nil, nil)
	if !errors.Is(err, failure) {
		t.Errorf("matcher error = %v, want %v", err, failure)
	}
}

func TestMeaningRequiresADescribedModel(t *testing.T) {
	t.Parallel()
	for _, u := range []*EvaluateQuery{{}, {source: &stubQuerySource{}}} {
		if u.hasModel() {
			t.Error("an unavailable model was accepted")
		}
	}
}

func TestEvaluationMergesMatchingChunksAndIncludesDocumentOnlyResults(t *testing.T) {
	t.Parallel()
	req := &searchquery.Evaluation{
		Query: searchquery.Query{
			Root:       searchquery.Node{Operator: searchquery.OperatorLeaf, Leaf: searchquery.Leaf{Kind: searchquery.LeafWords}},
			Conditions: []searchquery.Condition{{Text: "tide", IsPositive: true}},
		},
		Limits: searchquery.DefaultLimits(),
	}
	e := evaluator{req: req, getDocument: func(path string, kind domain.SourceKind) searchquery.Document {
		return searchquery.Document{Path: path, SourceKind: kind}
	}}
	candidates := []domain.SearchResult{
		{Path: "a.md", ChunkID: "a", Length: 4},
		{Path: "b.md", ChunkID: "b", Length: 4},
		{Path: "a.md", ChunkID: "c", Start: 4, Length: 4},
		{Path: "c.md", ChunkID: "d", Length: 4},
	}
	scores := [][]searchquery.ConditionScore{{{IsMatch: true}}, {{IsMatch: true}}, {{IsMatch: true}}, {{IsMatch: false}}}
	texts := map[string]fileText{"a.md": {prose: "tidetide", isRead: true}, "d.md": {prose: "whole document", isRead: true}}
	docs := []searchquery.Document{{Path: "a.md"}, {Path: "d.md"}}
	results := e.evaluate(candidates, scores, texts, docs, searchquery.ScoreWords)
	if len(results) != 3 || results[0].Document.Path != "a.md" || len(results[0].Chunks) != 2 ||
		results[1].Document.Path != "b.md" || results[2].Document.Path != "d.md" || results[2].Text != "whole document" {
		t.Errorf("evaluation = %+v, want two matching files and one document", results)
	}
}

func TestChunkLocationUsesTheMatchOffsetWithinTheVersion(t *testing.T) {
	t.Parallel()
	version := domain.NewVersionText(domain.TextVersion{}, []domain.TextSegment{
		{Text: "title\n", Selector: "heading"},
		{Text: "tide\n", Selector: "body"},
	})
	c := domain.SearchResult{Path: "book.pdf", Start: 2, Length: 8, MatchOffset: 4}
	result := newChunkResult(searchquery.Document{}, c, searchquery.Outcome{}, fileText{isRead: true, prose: version.Text, version: &version})
	if result.Text != "tle\ntide" || result.MatchLine != 1 || result.Selector != "body" {
		t.Errorf("chunk = %+v, want line 1 and body selector", result)
	}
}

func TestTextPathsRetainTheFirstVersionOfEachFile(t *testing.T) {
	t.Parallel()
	paths, versions := listTextPaths([]domain.SearchResult{
		{Path: "book.pdf", VersionID: "v1"}, {Path: "book.pdf", VersionID: "v2"},
	}, []searchquery.Document{{Path: "note.md", SourceKind: domain.KindNote}})
	if !slices.Equal(paths, []string{"book.pdf", "note.md"}) || versions["book.pdf"] != "v1" {
		t.Errorf("paths = %v, versions = %v", paths, versions)
	}
	if version, found := versions["note.md"]; !found || version != "" {
		t.Errorf("note version = %q, found = %v", version, found)
	}
}
