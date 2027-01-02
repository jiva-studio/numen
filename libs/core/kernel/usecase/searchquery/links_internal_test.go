package searchquery

import (
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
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

func TestLinkFinderReusesFilePathsAcrossTargets(t *testing.T) {
	finder := linkFinder{links: failingLinkReader{step: "files", err: errors.New("unexpected read")}, req: &searchquery.Evaluation{}, files: map[string][]string{"book.pdf": {"book.pdf"}}}
	got, err := finder.resolveFile(t.Context(), "book.pdf", "book.pdf")
	if err != nil || got.path != "book.pdf" {
		t.Errorf("file = %v, %v, want cached book.pdf", got, err)
	}
}

func TestLinkTargetRequiresExactAddressOrFile(t *testing.T) {
	files := map[string][]string{"book.pdf": {"library/book.pdf"}}
	link := domain.ResolvedLink{From: "a.md", Link: domain.Link{Target: domain.ParseAddress("asset://book.pdf")}}
	if !isLinkToFile(link, target{path: "library/book.pdf"}, files) || isLinkToFile(link, target{path: "other/book.pdf"}, files) {
		t.Errorf("wrong file match for %v", link)
	}
	link.Target = domain.ParseAddress("https://example.org/page")
	if !isLinkToFile(link, target{address: "https://example.org/page"}, files) || isLinkToFile(link, target{address: "https://other.org/page"}, files) {
		t.Errorf("wrong address match for %v", link)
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
