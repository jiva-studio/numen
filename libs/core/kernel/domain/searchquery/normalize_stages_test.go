package searchquery

import (
	"testing"
	"time"
)

func TestNormalizeKeepsStageOrderPositionsAndArgumentBoundaries(t *testing.T) {
	raw := RawNode{
		Operator: OperatorAnd,
		Children: []RawNode{
			{Leaf: RawLeaf{Kind: LeafWords, Text: "sea"}},
			{Leaf: RawLeaf{Kind: LeafMeaning, Text: "tides"}},
			{Operator: OperatorNot, Children: []RawNode{{Leaf: RawLeaf{Kind: LeafWords, Text: "land"}}}},
		},
		Stages: []RawStage{
			{Name: "rerank", Position: Position{Line: 1, Column: 5}},
			{Name: "rerank", Args: []RawArg{{Text: "custom"}, {Text: "prefer books"}, {IsInt: true, Number: 500}}},
			{Name: "rerank", Args: []RawArg{{Text: ""}, {Text: "prefer notes"}, {IsInt: true, Number: 1}}},
			{Name: "sortBy", Args: []RawArg{{Text: "size"}}},
			{Name: "sortBy", Args: []RawArg{{Text: "title"}, {Text: "desc"}}},
			{Name: "sortBy", Args: []RawArg{{Text: "score"}, {Text: "asc"}}},
			{Name: "top", Args: []RawArg{{IsInt: true, Number: 1}}},
			{Name: "top", Args: []RawArg{{IsInt: true, Number: 100}}},
		},
	}
	q, err := Normalize(raw, nil, DefaultLimits(), time.UTC)
	want := []Stage{
		{Kind: StageRerank, Position: raw.Stages[0].Position, Rerank: RerankStage{Query: "sea\ntides"}},
		{Kind: StageRerank, Rerank: RerankStage{Query: "custom", Instruction: "prefer books", Window: 500}},
		{Kind: StageRerank, Rerank: RerankStage{Query: "sea\ntides", Instruction: "prefer notes", Window: 1}},
		{Kind: StageSortBy, Sort: SortStage{Key: SortSize, IsDescending: true}},
		{Kind: StageSortBy, Sort: SortStage{Key: SortTitle, IsDescending: true}},
		{Kind: StageSortBy, Sort: SortStage{Key: SortScore}},
		{Kind: StageTop, Count: 1},
		{Kind: StageTop, Count: 100},
	}
	if err != nil || len(q.Stages) != len(want) {
		t.Fatalf("stages = %+v, error = %v", q.Stages, err)
	}
	for i, stage := range q.Stages {
		if stage != want[i] {
			t.Errorf("stage %d = %+v, want %+v", i, stage, want[i])
		}
	}
	position := Position{Line: 9, Column: 2}
	raw.Stages = append(raw.Stages, RawStage{Name: "top", Position: position}, RawStage{Name: "unknown"})
	requireQueryProblems(t, raw, Problem{Position: position, Message: "searchQuery.tooManyStages", Params: map[string]string{"count": "8"}})
}

func TestNormalizeReportsStageAndArgumentErrorsAtTheOffendingToken(t *testing.T) {
	stage := Position{Line: 2, Column: 1}
	first := Position{Line: 2, Column: 8}
	second := Position{Line: 2, Column: 14}
	integer := RawArg{IsInt: true, Number: 1, Position: first}
	title := RawArg{Text: "title", Position: first}
	top := Problem{Position: first, Message: "searchQuery.topCount", Params: map[string]string{"count": "100"}}
	window := Problem{Position: second, Message: "searchQuery.rerankWindow", Params: map[string]string{"count": "500"}}
	for _, tc := range []struct {
		name string
		args []RawArg
		want Problem
	}{
		{"top", nil, Problem{Position: stage, Message: top.Message, Params: top.Params}},
		{"top", []RawArg{integer, integer}, Problem{Position: stage, Message: top.Message, Params: top.Params}},
		{"top", []RawArg{title}, top},
		{"top", []RawArg{{Text: "1", Number: 1, Position: first}}, top},
		{"top", []RawArg{{IsInt: true, Position: first}}, top},
		{"top", []RawArg{{IsInt: true, Number: 101, Position: first}}, top},
		{"sortBy", nil, Problem{Position: stage, Message: "searchQuery.sortKey"}},
		{"sortBy", []RawArg{title, title, title}, Problem{Position: stage, Message: "searchQuery.sortKey"}},
		{"sortBy", []RawArg{integer}, Problem{Position: first, Message: "searchQuery.sortKey"}},
		{"sortBy", []RawArg{{IsInt: true, Text: "title", Position: first}}, Problem{Position: first, Message: "searchQuery.sortKey", Suggestion: "title"}},
		{"sortBy", []RawArg{{Text: "titl", Position: first}}, Problem{Position: first, Message: "searchQuery.sortKey", Suggestion: "title"}},
		{"sortBy", []RawArg{title, {Text: "up", Position: second}}, Problem{Position: second, Message: "searchQuery.sortDirection"}},
		{"sortBy", []RawArg{title, {IsInt: true, Number: 1, Position: second}}, Problem{Position: second, Message: "searchQuery.sortDirection"}},
		{"sortBy", []RawArg{title, {IsInt: true, Text: "asc", Position: second}}, Problem{Position: second, Message: "searchQuery.sortDirection"}},
		{"rerank", []RawArg{title, {IsInt: true, Position: second}}, window},
		{"rerank", []RawArg{title, {IsInt: true, Number: 501, Position: second}}, window},
		{"rerank", []RawArg{integer, title}, Problem{Position: first, Message: "searchQuery.rerankUse"}},
		{"rerank", []RawArg{title, title, title}, Problem{Position: stage, Message: "searchQuery.rerankUse"}},
		{"rerank", nil, Problem{Position: stage, Message: "searchQuery.rerankQuery"}},
		{"unknown", nil, Problem{Position: stage, Message: "searchQuery.unknownStage", Params: map[string]string{"name": "unknown"}}},
	} {
		raw := RawNode{Leaf: RawLeaf{Kind: LeafKindIn, Kinds: []string{"note"}}, Stages: []RawStage{
			{Name: tc.name, Args: tc.args, Position: stage},
		}}
		requireQueryProblems(t, raw, tc.want)
		n := normalizer{limits: DefaultLimits()}
		if _, isValid := n.convertStage(raw.Stages[0], ""); isValid {
			t.Errorf("accepted %s with arguments %+v", tc.name, tc.args)
		}
	}
}
