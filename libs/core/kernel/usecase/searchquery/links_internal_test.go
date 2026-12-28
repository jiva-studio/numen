package searchquery

import (
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
)

func TestFindTargetProblemReadsOnlyTheErrorsOfATarget(t *testing.T) {
	t.Parallel()
	ambiguous, ok := findTargetProblem(&searchquery.AmbiguousTargetError{Target: "x", Paths: []string{"a/x.md", "b/x.md"}})
	if !ok || ambiguous.Params["target"] != `"x"` || ambiguous.Params["count"] != "2" || ambiguous.Params["paths"] != "a/x.md, b/x.md" {
		t.Errorf("findTargetProblem of an ambiguous target = (%+v, %v)", ambiguous, ok)
	}
	missing, ok := findTargetProblem(&targetError{message: messageNoTarget, params: map[string]string{"target": "x"}})
	if !ok || missing.Message != messageNoTarget || missing.Params["target"] != "x" {
		t.Errorf("findTargetProblem of a missing target = (%+v, %v)", missing, ok)
	}
	if _, ok := findTargetProblem(errors.New("other")); ok {
		t.Error("findTargetProblem read an error of no target")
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
