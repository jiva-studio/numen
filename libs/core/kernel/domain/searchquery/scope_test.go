package searchquery

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func newLeaf(leaf Leaf) Node {
	return Node{Operator: OperatorLeaf, Leaf: leaf}
}

func newGroup(operator Operator, children ...Node) Node {
	return Node{Operator: operator, Children: children}
}

func getScopeFoundPaths() FoundPaths {
	return FoundPaths{
		0: {"a/1.md", "b/2.md"},
		1: {"a/1.md"},
	}
}

func TestGetScopesJoinsTheScopesOfAConditionThatOccursTwice(t *testing.T) {
	kindNote := newLeaf(Leaf{Kind: LeafKindIn, Kinds: []string{"note"}})
	firstCall := newLeaf(Leaf{Kind: LeafFunction, CallIndex: 0})
	meaning := newLeaf(Leaf{Kind: LeafMeaning, ConditionIndex: 0})
	scopes := GetScopes(Query{
		Conditions: []Condition{{IsMeaning: true, IsPositive: true, Text: "alpha"}, {IsMeaning: true, IsPositive: false, Text: "beta"}},
		Root: newGroup(
			OperatorOr,
			newGroup(
				OperatorAnd,
				newLeaf(Leaf{Kind: LeafPathPrefix, Prefix: "a/"}), kindNote, newLeaf(Leaf{Kind: LeafSet, SetIndex: 0}),
				firstCall, newLeaf(Leaf{Kind: LeafFunction, CallIndex: 1}), meaning,
			),
			newGroup(OperatorAnd, newLeaf(Leaf{Kind: LeafPathPrefix, Prefix: "b/"}), kindNote, firstCall, meaning),
		),
	}, getScopeFoundPaths())
	if len(scopes) != 2 {
		t.Fatalf("GetScopes returned %d scopes, want 2", len(scopes))
	}
	if scopes[0].IsEveryDocument() {
		t.Error("the scope of the first condition is every document")
	}
	if !slices.Equal(scopes[0].PathPrefixes, []string{"a/", "b/"}) {
		t.Errorf("path prefixes = %v, want [a/ b/]", scopes[0].PathPrefixes)
	}
	if !slices.Equal(scopes[0].SourceKinds, []domain.SourceKind{GetSourceKind("note")}) {
		t.Errorf("source kinds = %v, want the kind of notes", scopes[0].SourceKinds)
	}
	if !scopes[0].IsWithinPaths || !slices.Equal(scopes[0].Paths, []string{"a/1.md", "b/2.md"}) {
		t.Errorf("paths = (%v, %v), want the paths of both occurrences", scopes[0].Paths, scopes[0].IsWithinPaths)
	}
	if !scopes[1].IsEveryDocument() {
		t.Error("the scope of a condition that is never positive is not every document")
	}
}

func TestScopeDoesNotNarrowAnAlternativeWithAnUnrestrictedOccurrence(t *testing.T) {
	condition := newLeaf(Leaf{Kind: LeafWords, ConditionIndex: 0})
	constrained := newGroup(OperatorAnd, condition, newLeaf(Leaf{Kind: LeafPathPrefix, Prefix: "notes/"}))
	q := Query{Conditions: []Condition{{IsPositive: true}}, Root: newGroup(OperatorOr, constrained, condition)}
	scopes := GetScopes(q, nil)
	if len(scopes) != 1 || !scopes[0].IsEveryDocument() || len(scopes[0].PathPrefixes) != 0 {
		t.Errorf("scopes = %+v, want every document", scopes)
	}
}

func TestScopeUsesOnlyPositiveDocumentConstraints(t *testing.T) {
	negative := newLeaf(Leaf{Kind: LeafFunction, CallIndex: 0})
	negative.IsNegated = true
	q := Query{
		Conditions: []Condition{{Text: "draft", IsPositive: true}},
		Root: newGroup(OperatorAnd,
			newLeaf(Leaf{Kind: LeafWords, ConditionIndex: 0}),
			newGroup(OperatorOr, newLeaf(Leaf{Kind: LeafPathPrefix, Prefix: "notes/"}), newLeaf(Leaf{Kind: LeafKindIn, Kinds: []string{"pdf"}})),
			newLeaf(Leaf{Kind: LeafKindIn, Kinds: []string{"note", "pdf"}}),
			negative, newLeaf(Leaf{Kind: LeafFunction, CallIndex: 1}),
		),
	}
	s := GetDocumentScope(q, FoundPaths{0: {"notes/hidden.md"}})
	if s.IsWithinPaths || len(s.Paths) != 0 || len(s.PathPrefixes) != 0 || len(s.SourceKinds) != 0 {
		t.Errorf("scope = %+v, want no index restriction", s)
	}
	s = GetDocumentScope(q, FoundPaths{1: {}})
	if !s.IsWithinPaths || len(s.Paths) != 0 {
		t.Errorf("scope = %+v, want a known empty set of paths", s)
	}
}

func TestGetDocumentScopeIntersectsTheFoundPathsOfTwoCalls(t *testing.T) {
	scope := GetDocumentScope(Query{
		Root: newGroup(
			OperatorAnd,
			newGroup(
				OperatorOr,
				newLeaf(Leaf{Kind: LeafPathPrefix, Prefix: "a/"}), newLeaf(Leaf{Kind: LeafPathPrefix, Prefix: "b/"}),
			),
			newGroup(OperatorAnd, newLeaf(Leaf{Kind: LeafSet, SetIndex: 0})),
			newLeaf(Leaf{Kind: LeafFunction, CallIndex: 0}),
			newLeaf(Leaf{Kind: LeafFunction, CallIndex: 1}),
			newLeaf(Leaf{Kind: LeafMeaning, ConditionIndex: 0}),
		),
	}, getScopeFoundPaths())
	if !slices.Equal(scope.PathPrefixes, []string{"a/", "b/"}) || !slices.Equal(scope.SetIndexes, []int{0}) {
		t.Errorf("scope = %+v, want the prefixes a/ and b/ and the set 0", scope)
	}
	if !scope.IsWithinPaths || !slices.Equal(scope.Paths, []string{"a/1.md"}) {
		t.Errorf("paths = (%v, %v), want [a/1.md]", scope.Paths, scope.IsWithinPaths)
	}
}
