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
