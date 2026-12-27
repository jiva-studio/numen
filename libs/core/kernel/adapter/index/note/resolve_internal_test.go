package note

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestCandidateNames_OmitDuplicatesAndResolvedNames(t *testing.T) {
	links := []domain.ResolvedLink{
		{Link: domain.Link{Target: domain.Address{Scheme: domain.SchemeNote, Value: "id1"}}},
		{Link: domain.Link{Target: domain.Address{Scheme: domain.SchemeName, Value: "Alpha"}}},
		{Link: domain.Link{Target: domain.Address{Scheme: domain.SchemeName, Value: "Alpha"}}},
		{Link: domain.Link{Target: domain.Address{Scheme: domain.SchemeName, Value: "Beta"}}},
	}
	named := map[string][]string{"Beta": {"beta.md"}}
	requested := getRequestedNames(links, named)
	if !slices.Equal(requested, []string{"Alpha"}) {
		t.Fatalf("getRequestedNames = %v", requested)
	}
	if missing := getMissingNames([]string{"Alpha", "Beta"}, named); !slices.Equal(missing, []string{"Alpha"}) {
		t.Fatalf("getMissingNames = %v", missing)
	}

	// createCandidateNames & appendCandidatePath avoid duplicating exact path matches via base match.
	outNamed := map[string][]string{}
	cands := createCandidateNames([]string{"Alpha", "sub/Alpha"}, outNamed)
	if len(cands.bases) != 1 {
		t.Fatalf("expected deduplicated folded base, got %v", cands.bases)
	}
	folded := domain.NormalizeName(domain.LinkName("Alpha"))
	appendCandidatePath("Alpha.md", folded, cands, outNamed)
	appendCandidatePath("dir/Alpha.md", folded, cands, outNamed)
	if !slices.Equal(outNamed["Alpha"], []string{"Alpha.md", "dir/Alpha.md"}) {
		t.Fatalf("outNamed[Alpha] = %v", outNamed["Alpha"])
	}
	if !slices.Equal(outNamed["sub/Alpha"], []string{"Alpha.md", "dir/Alpha.md"}) {
		t.Fatalf("outNamed[sub/Alpha] = %v", outNamed["sub/Alpha"])
	}
}
