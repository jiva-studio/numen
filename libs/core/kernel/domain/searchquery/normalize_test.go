package searchquery

import (
	"errors"
	"maps"
	"strconv"
	"strings"
	"testing"
	"time"
)

func requireQueryProblems(t *testing.T, raw RawNode, want ...Problem) {
	t.Helper()
	_, err := Normalize(raw, []string{"note", "pdf"}, DefaultLimits(), time.UTC)
	failure, ok := errors.AsType[*ParseError](err)
	if !ok || len(failure.Problems) != len(want) {
		t.Fatalf("error = %v, want %+v", err, want)
	}
	for i, got := range failure.Problems {
		expected := want[i]
		if got.Position != expected.Position || got.End != expected.End || got.Message != expected.Message ||
			got.Suggestion != expected.Suggestion || !maps.Equal(got.Params, expected.Params) {
			t.Errorf("problem %d = %+v, want %+v", i, got, expected)
		}
	}
}

func TestQueryTextCountsBytesAtTheExactLimit(t *testing.T) {
	limits := DefaultLimits()
	limits.MaxQueryBytes = 4
	if err := CheckQueryText("月a", limits); err != nil {
		t.Errorf("four bytes: %v", err)
	}
	err := CheckQueryText("月ab", limits)
	failure, ok := errors.AsType[*ParseError](err)
	if !ok || len(failure.Problems) != 1 {
		t.Fatalf("five bytes: %v", err)
	}
	p := failure.Problems[0]
	if p.Position != StartPosition() || p.Message != "searchQuery.queryTooLong" || p.Params["count"] != "4" {
		t.Errorf("problem = %+v", p)
	}
}

func TestNormalizeAcceptsTheExactConditionSizeAndRejectsOneMoreCondition(t *testing.T) {
	limits := DefaultLimits()
	limits.MaxConditionBytes = 4
	limits.MaxConditions = 1
	raw := RawNode{Operator: OperatorAnd, Children: []RawNode{
		{Leaf: RawLeaf{Kind: LeafWords, Text: "月a"}},
	}}
	if _, err := Normalize(raw, nil, limits, time.UTC); err != nil {
		t.Fatalf("one condition of four bytes: %v", err)
	}
	raw.Children = append(raw.Children, RawNode{Leaf: RawLeaf{Kind: LeafWords, Text: "sea"}})
	_, err := Normalize(raw, nil, limits, time.UTC)
	failure, ok := errors.AsType[*ParseError](err)
	if !ok || len(failure.Problems) != 1 || failure.Problems[0].Message != "searchQuery.tooManyConditions" {
		t.Errorf("two conditions: %v, want the condition count error", err)
	}
}

func TestNormalizeReportsEachInvalidLeafAtItsOwnPosition(t *testing.T) {
	limits := DefaultLimits()
	count := strconv.Itoa(limits.MaxConditionBytes)
	raw := RawNode{Operator: OperatorAnd, Children: []RawNode{
		{Leaf: RawLeaf{Kind: LeafWords, Text: " \t", Position: Position{Line: 1, Column: 3}}},
		{Leaf: RawLeaf{Kind: LeafMeaning, Text: strings.Repeat("a", limits.MaxConditionBytes+1), Position: Position{Line: 2, Column: 4}}},
		{Leaf: RawLeaf{Kind: LeafKindIn, Kinds: []string{"note", "unknown"}, Position: Position{Line: 3, Column: 5}}},
		{Leaf: RawLeaf{Kind: LeafSet, Function: FunctionHasProperty, Key: " ", Position: Position{Line: 4, Column: 6}}},
		{Leaf: RawLeaf{Kind: LeafCompare, Attribute: AttributeModified, Operands: []Value{
			{Kind: ValueDate, Text: "2026-02-30", Position: Position{Line: 5, Column: 7}},
		}}},
	}}
	requireQueryProblems(t, raw,
		Problem{Position: Position{Line: 1, Column: 3}, Message: "searchQuery.textSize", Params: map[string]string{"function": "words", "count": count}},
		Problem{Position: Position{Line: 2, Column: 4}, Message: "searchQuery.textSize", Params: map[string]string{"function": "meaning", "count": count}},
		Problem{Position: Position{Line: 3, Column: 5}, Message: "searchQuery.unknownKind", Params: map[string]string{"kinds": `"note", "pdf"`}},
		Problem{Position: Position{Line: 4, Column: 6}, Message: "searchQuery.keyEmpty", Params: map[string]string{"function": "hasProperty"}},
		Problem{Position: Position{Line: 5, Column: 7}, Message: "searchQuery.invalidDate"},
	)
}

func TestNormalizeRequiresAPositiveLeafOnlyWhenTheTreeIsOtherwiseValid(t *testing.T) {
	raw := RawNode{Operator: OperatorNot, Children: []RawNode{{Leaf: RawLeaf{Kind: LeafWords, Text: "sea"}}}}
	requireQueryProblems(t, raw, Problem{Position: StartPosition(), Message: "searchQuery.noPositiveCondition"})
	raw.Children[0].Leaf.Text = ""
	raw.Children[0].Leaf.Position = Position{Line: 2, Column: 8}
	requireQueryProblems(t, raw, Problem{
		Position: Position{Line: 2, Column: 8}, Message: "searchQuery.textSize",
		Params: map[string]string{"function": "words", "count": strconv.Itoa(DefaultLimits().MaxConditionBytes)},
	})
}

func TestNormalizeCountsDistinctPrefixesAndPreservesTheirPositions(t *testing.T) {
	limits := DefaultLimits()
	raw := RawNode{Operator: OperatorOr}
	for i := range limits.MaxPathPrefixes {
		raw.Children = append(raw.Children, RawNode{Leaf: RawLeaf{
			Kind: LeafPathPrefix, Prefix: strconv.Itoa(i) + "/", Position: Position{Line: i + 1, Column: 2},
		}})
	}
	raw.Children = append(raw.Children, raw.Children[0])
	q, err := Normalize(raw, nil, limits, time.UTC)
	if err != nil || q.IsSearchResults || len(q.Root.Children) != limits.MaxPathPrefixes+1 {
		t.Fatalf("query = %+v, error = %v", q, err)
	}
	for i, child := range q.Root.Children {
		if child.Leaf.Prefix != raw.Children[i].Leaf.Prefix || child.Leaf.Position != raw.Children[i].Leaf.Position {
			t.Errorf("child %d = %+v", i, child)
		}
	}
	pos := Position{Line: 10, Column: 6}
	raw.Children = append(raw.Children, RawNode{Leaf: RawLeaf{Kind: LeafPathPrefix, Prefix: "other/", Position: pos}})
	requireQueryProblems(t, raw, Problem{Position: pos, Message: "searchQuery.tooManyPathPrefixes", Params: map[string]string{"count": "8"}})
}

func TestNormalizeSharesOnlyEqualConditionsAndKeepsPositiveOccurrences(t *testing.T) {
	words := RawNode{Leaf: RawLeaf{Kind: LeafWords, Text: "sea"}}
	meaning := RawNode{Leaf: RawLeaf{Kind: LeafMeaning, Text: "sea"}}
	raw := RawNode{Operator: OperatorAnd, Children: []RawNode{
		{Operator: OperatorNot, Children: []RawNode{words}}, meaning, words,
		{Operator: OperatorNot, Children: []RawNode{meaning}},
	}}
	q, err := Normalize(raw, nil, DefaultLimits(), time.UTC)
	if err != nil || len(q.Conditions) != 2 || !q.IsSearchResults {
		t.Fatalf("query = %+v, error = %v", q, err)
	}
	if q.Conditions[0] != (Condition{Text: "sea", IsPositive: true}) ||
		q.Conditions[1] != (Condition{Text: "sea", IsMeaning: true, IsPositive: true}) {
		t.Errorf("conditions = %+v", q.Conditions)
	}
	for i, index := range []int{0, 1, 0, 1} {
		if q.Root.Children[i].Leaf.ConditionIndex != index || q.Root.Children[i].IsNegated != (i == 0 || i == 3) {
			t.Errorf("child %d = %+v", i, q.Root.Children[i])
		}
	}
}

func TestNormalizeIdentifiesPluginCallsByOwnerNameAndArguments(t *testing.T) {
	call := Call{PluginID: "one", Function: "tagged", Arguments: []Argument{{Name: "tag", Type: TypeString, String: "sea"}}}
	leaf := RawNode{Leaf: RawLeaf{Kind: LeafFunction, Call: call}}
	raw := RawNode{Operator: OperatorAnd, Children: []RawNode{{Operator: OperatorNot, Children: []RawNode{leaf}}, leaf}}
	for _, other := range []Call{
		{PluginID: "two", Function: call.Function, Arguments: call.Arguments},
		{PluginID: call.PluginID, Function: "related", Arguments: call.Arguments},
		{PluginID: call.PluginID, Function: call.Function, Arguments: []Argument{{Name: "tag", Type: TypeString, String: "land"}}},
	} {
		raw.Children = append(raw.Children, RawNode{Leaf: RawLeaf{Kind: LeafFunction, Call: other}})
	}
	q, err := Normalize(raw, nil, DefaultLimits(), time.UTC)
	if err != nil || len(q.Calls) != 4 || !q.Calls[0].IsPositive || q.IsSearchResults {
		t.Fatalf("query = %+v, error = %v", q, err)
	}
	for i, index := range []int{0, 0, 1, 2, 3} {
		if q.Root.Children[i].Leaf.CallIndex != index {
			t.Errorf("child %d = %+v", i, q.Root.Children[i])
		}
	}
}
