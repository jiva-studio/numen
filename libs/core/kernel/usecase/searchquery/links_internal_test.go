package searchquery

import (
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
)

func TestGetTargetMessageReadsOnlyTheErrorsOfATarget(t *testing.T) {
	t.Parallel()
	for name, err := range map[string]error{
		"an ambiguous target": &searchquery.AmbiguousTargetError{Target: "x"},
		"a missing target":    searchquery.ErrNoTarget,
	} {
		if message, ok := getTargetMessage(err); !ok || message == "" {
			t.Errorf("getTargetMessage of %s = (%q, %v), want a message", name, message, ok)
		}
	}
	if message, ok := getTargetMessage(&targetError{message: "not a note"}); !ok || message != "not a note" {
		t.Errorf("getTargetMessage = (%q, %v), want \"not a note\"", message, ok)
	}
	if _, ok := getTargetMessage(errors.New("other")); ok {
		t.Error("getTargetMessage read an error of no target")
	}
}

func TestMarkVisitedReturnsEachNewPathOnce(t *testing.T) {
	t.Parallel()
	fresh := markVisited(map[string]bool{"a.md": true}, []string{"a.md", "b.md", "b.md", "c.md"})
	if !slices.Equal(fresh, []string{"b.md", "c.md"}) {
		t.Fatalf("markVisited = %v, want [b.md c.md]", fresh)
	}
}

func TestCheckHierarchyFailsPastTheDepthOrTheNumberOfDocuments(t *testing.T) {
	t.Parallel()
	f := &linkFinder{req: &searchquery.Evaluation{Limits: searchquery.Limits{MaxLinkDepth: 2, MaxDocuments: 3}}}
	for _, c := range []struct {
		depth, fresh, total int
		want                error
	}{
		{2, 1, 3, nil},
		{3, 0, 3, nil},
		{3, 1, 3, searchquery.ErrLimitExceeded},
		{1, 1, 4, searchquery.ErrLimitExceeded},
	} {
		if err := f.checkHierarchy("a.md", c.depth, c.fresh, c.total); !errors.Is(err, c.want) {
			t.Errorf("checkHierarchy(%d, %d, %d) = %v, want %v", c.depth, c.fresh, c.total, err, c.want)
		}
	}
}
