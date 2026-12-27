package searchquery

import (
	"testing"
	"time"
)

func newSetNormalizer(maxConditions int) *normalizer {
	return &normalizer{limits: Limits{MaxConditions: maxConditions}, zone: time.UTC}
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
