package searchquery

import (
	"testing"
	"time"
)

func newSetNormalizer(maxConditions int) *normalizer {
	return &normalizer{limits: Limits{MaxConditions: maxConditions}, zone: time.UTC}
}

func TestNormalizeKeepsDistinctTypedPropertyOperandsAndIgnoresTheirPositions(t *testing.T) {
	values := []Value{
		{Kind: ValueInt, Int: 0}, {Kind: ValueInt, Int: 1},
		{Kind: ValueDouble, Double: 0}, {Kind: ValueDouble, Double: 1.5},
		{Kind: ValueBool, Bool: false}, {Kind: ValueBool, Bool: true},
		{Kind: ValueString, Text: ""}, {Kind: ValueString, Text: "sea"},
		{Kind: ValueNull},
		{Kind: ValueDate, Text: "2026-01-01"}, {Kind: ValueDate, Text: "2026-01-02"},
	}
	raw := RawNode{Operator: OperatorOr}
	for i, value := range values {
		value.Position = Position{Line: i + 1, Column: 2}
		raw.Children = append(raw.Children, RawNode{Leaf: RawLeaf{
			Kind: LeafSet, Function: FunctionProperty, Key: "value", Operands: []Value{value},
		}})
	}
	duplicate := raw.Children[0]
	duplicate.Leaf.Operands = []Value{{Kind: ValueInt, Position: Position{Line: 20, Column: 4}}}
	raw.Children = append(raw.Children, duplicate)
	q, err := Normalize(raw, nil, DefaultLimits(), time.UTC)
	if err != nil || len(q.Sets) != len(values) {
		t.Fatalf("sets = %+v, error = %v", q.Sets, err)
	}
	for i, set := range q.Sets {
		if q.Root.Children[i].Leaf.SetIndex != i || set.Operands[0].Position != (Position{}) {
			t.Errorf("set %d = %+v, leaf = %+v", i, set, q.Root.Children[i])
		}
	}
	if q.Root.Children[len(values)].Leaf.SetIndex != 0 {
		t.Error("the repeated operand did not share the first set")
	}
}

func TestAddSetReportsAnEmptyHeadingAndAnEmptyKey(t *testing.T) {
	for name, raw := range map[string]RawLeaf{
		"heading": {Function: FunctionHasHeading, Text: "  "},
		"key":     {Function: FunctionHasProperty, Key: "  "},
	} {
		t.Run(name, func(t *testing.T) {
			n := newSetNormalizer(1)
			n.addSet(raw, true)
			if len(n.problems) != 1 || len(n.sets) != 0 {
				t.Errorf("problems %+v and sets %+v, want one problem and no set", n.problems, n.sets)
			}
		})
	}
}

func TestAddSetOfAnEqualConditionMakesTheFirstOnePositive(t *testing.T) {
	n := newSetNormalizer(1)
	due := RawLeaf{Function: FunctionProperty, Key: "due", Operands: []Value{{Kind: ValueDate, Text: "bad-date"}}}
	n.addSet(due, false)
	if len(n.problems) != 1 {
		t.Errorf("problems of a date that cannot be read: %+v, want one", n.problems)
	}
	if index := n.addSet(due, true); index != 0 || len(n.sets) != 1 || !n.sets[0].IsPositive {
		t.Errorf("the equal set has the index %d in %+v, want 0 in one positive set", index, n.sets)
	}
}

func TestAddSetReportsTheConditionOverTheLimit(t *testing.T) {
	n := newSetNormalizer(1)
	n.addSet(RawLeaf{Function: FunctionHasHeading, Text: "Intro"}, true)
	n.addSet(RawLeaf{Function: FunctionHasHeading, Text: "Outro"}, true)
	if len(n.problems) != 1 || len(n.sets) != 1 {
		t.Errorf("problems %+v and sets %+v, want one problem and one set", n.problems, n.sets)
	}
}
