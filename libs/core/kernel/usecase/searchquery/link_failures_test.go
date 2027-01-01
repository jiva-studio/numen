package searchquery

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type failingLinkReader struct {
	step string
	err  error
}

func (r failingLinkReader) GetNoteCandidates(context.Context, domain.VaultID, domain.Address) ([]string, error) {
	if r.step == "notes" {
		return nil, r.err
	}
	return []string{"a.md"}, nil
}

func (r failingLinkReader) ListFilePaths(context.Context, domain.VaultID) ([]string, error) {
	if r.step == "files" {
		return nil, r.err
	}
	return []string{"book.pdf"}, nil
}

func (r failingLinkReader) ListLinksByName(context.Context, domain.VaultID, string) ([]domain.ResolvedLink, error) {
	if r.step == "by name" {
		return nil, r.err
	}
	return nil, nil
}

func (r failingLinkReader) ListLinksOf(context.Context, domain.VaultID, []string) (map[string][]domain.ResolvedLink, error) {
	if r.step == "links" {
		return nil, r.err
	}
	return nil, nil
}

func (r failingLinkReader) ListBacklinksOf(context.Context, domain.VaultID, []string) (map[string][]domain.ResolvedLink, error) {
	if r.step == "backlinks" {
		return nil, r.err
	}
	return nil, nil
}

func TestLinkQueriesPropagateIndexFailures(t *testing.T) {
	t.Parallel()
	failure := errors.New("index unavailable")
	for _, test := range []struct{ step, function, target string }{
		{"notes", "hasLinkTo", "a"},
		{"notes", "hasLinkTo", "note://01M02ACGM0FYMSXNDP29C90JNR"},
		{"files", "hasLinkTo", "asset://book.pdf"},
		{"by name", "hasLinkTo", "https://example.org/page"},
		{"files", "hasLinkTo", "https://example.org/page"},
		{"backlinks", "hasLinkTo", "a"},
		{"links", "hasLinkFrom", "a"},
		{"files", "hasLinkFrom", "a"},
		{"links", "isParentOf", "a"},
		{"backlinks", "isParentOf", "a"},
	} {
		finder := linkFinder{
			links: failingLinkReader{step: test.step, err: failure},
			req:   &searchquery.Evaluation{Vault: domain.Vault{ID: "v1"}, Limits: searchquery.DefaultLimits()},
		}
		set, err := finder.findLinkSet(t.Context(), searchquery.SetCondition{Function: test.function, Target: test.target})
		if !errors.Is(err, failure) || set != nil {
			t.Errorf("%s(%q) with failed %s = %v, %v, want index error", test.function, test.target, test.step, set, err)
		}
	}
}

func TestHierarchyErrorsIdentifyTheRootAndLimit(t *testing.T) {
	t.Parallel()
	finder := linkFinder{req: &searchquery.Evaluation{Limits: searchquery.Limits{MaxLinkDepth: 2, MaxDocuments: 5}}}
	for _, test := range []struct {
		step, visited  int
		message, limit string
	}{
		{3, 4, messageHierarchyTooDeep, "2"},
		{1, 6, messageHierarchyTooLarge, "5"},
	} {
		err := finder.checkHierarchy("root.md", test.step, 1, test.visited)
		limit, ok := errors.AsType[*searchquery.LimitError](err)
		if !ok || limit.Message != test.message || limit.Params["path"] != "root.md" || limit.Params[paramCount] != test.limit {
			t.Errorf("hierarchy error = %v, want %s with limit %s", err, test.message, test.limit)
		}
	}
}

func TestLinkTargetsDistinguishMissingNotesFilesAndAddresses(t *testing.T) {
	t.Parallel()
	finder := linkFinder{
		links: failingLinkReader{},
		req:   &searchquery.Evaluation{Vault: domain.Vault{ID: "v1"}},
	}
	for _, test := range []struct {
		target, message string
	}{
		{"asset://absent.pdf", messageNoTarget},
		{"https://example.org/page", messageNotNote},
	} {
		set, err := finder.findLinkSet(t.Context(), searchquery.SetCondition{Function: "hasLinkFrom", Target: test.target})
		if set != nil || err == nil || err.Error() != test.message {
			t.Errorf("hasLinkFrom(%q) = %v, %v, want %s", test.target, set, err, test.message)
		}
	}
	set, err := finder.findLinkSet(t.Context(), searchquery.SetCondition{Function: "hasLinkFrom", Target: "asset://book.pdf"})
	if err != nil || set == nil || len(set) != 0 {
		t.Errorf("file links = %v, %v, want an empty set", set, err)
	}
}
