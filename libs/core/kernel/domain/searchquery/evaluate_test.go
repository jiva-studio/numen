package searchquery

import "testing"

func TestEvaluateReturnsTheScoresOfMeaningAndOfWords(t *testing.T) {
	conditions := []Condition{
		{IsMeaning: true, IsPositive: true},
		{IsMeaning: true, IsPositive: false},
		{IsMeaning: false, IsPositive: true},
	}
	root := Node{
		Operator: OperatorAnd,
		Children: []Node{
			{Operator: OperatorLeaf, Leaf: Leaf{Kind: LeafMeaning, ConditionIndex: 0}},
			{Operator: OperatorLeaf, IsNegated: true, Leaf: Leaf{Kind: LeafMeaning, ConditionIndex: 1}},
			{Operator: OperatorLeaf, Leaf: Leaf{Kind: LeafWords, ConditionIndex: 2}},
		},
	}
	got := Evaluate(root, conditions, []ConditionScore{
		{Similarity: new(0.8)},
		{Similarity: new(0.7)},
		{IsMatch: true, WordScore: new(0.6)},
	}, 0.5, Document{})
	if !got.IsMatch || *got.MeaningScore != 0.8 || *got.WordScore != 0.6 {
		t.Errorf("Evaluate = %+v, want a match with 0.8 by meaning and 0.6 by words", got)
	}
}

func TestEvaluateMatchesNoNodeItCannotRead(t *testing.T) {
	for name, node := range map[string]Node{
		"an operator Normalize removes":       {Operator: OperatorNot},
		"a condition the query does not have": {Operator: OperatorLeaf, Leaf: Leaf{Kind: LeafMeaning, ConditionIndex: 99}},
	} {
		t.Run(name, func(t *testing.T) {
			if Evaluate(node, nil, nil, 0.5, Document{}).IsMatch {
				t.Error("Evaluate reported a match")
			}
		})
	}
}
