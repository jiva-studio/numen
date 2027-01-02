package note_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/note"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func openSeededProblems(t *testing.T) *note.Problems {
	t.Helper()
	db := openNoteDB(t)
	seedVault(t, note.NewRepository(db))
	return note.NewProblems(db)
}

func TestListParseProblems_ReturnsNotesWithProblems(t *testing.T) {
	problems := openSeededProblems(t)

	if p, err := problems.ListParseProblems(t.Context(), unknownVault); err != nil || len(p) != 0 {
		t.Fatalf("ListParseProblems(unknown) = %v, %v", p, err)
	}
	if p, err := problems.ListParseProblems(t.Context(), vaultOne); err != nil || len(p) != 1 || p[0].Path != "alpha.md" {
		t.Fatalf("ListParseProblems = %+v, %v", p, err)
	}
}

func TestGetUnreadable_ReturnsNotesWithInvalidFrontmatter(t *testing.T) {
	problems := openSeededProblems(t)

	if u, err := problems.GetUnreadable(t.Context(), vaultOne); err != nil || len(u) != 1 || u[0].Path != "broken.md" {
		t.Fatalf("GetUnreadable = %+v, %v", u, err)
	}
}

func TestGetDanglingLinks_ReturnsLinksOfTheVault(t *testing.T) {
	problems := openSeededProblems(t)

	if d, err := problems.GetDanglingLinks(t.Context(), unknownVault); err != nil || len(d) != 0 {
		t.Fatalf("GetDanglingLinks(unknown) = %v, %v", d, err)
	}
	if d, err := problems.GetDanglingLinks(t.Context(), vaultOne); err != nil || len(d) == 0 {
		t.Fatalf("GetDanglingLinks = %+v, %v", d, err)
	}
}

func TestGetAmbiguousLinks_ReturnsEveryCandidate(t *testing.T) {
	problems := openSeededProblems(t)

	if a, err := problems.GetAmbiguousLinks(t.Context(), unknownVault); err != nil || len(a) != 0 {
		t.Fatalf("GetAmbiguousLinks(unknown) = %v, %v", a, err)
	}
	ambig, err := problems.GetAmbiguousLinks(t.Context(), vaultOne)
	if err != nil || len(ambig) != 1 || ambig[0].ToVault != vaultOne || ambig[0].Target.Value != "dup" || len(ambig[0].Candidates) != 2 {
		t.Fatalf("GetAmbiguousLinks = %+v, %v", ambig, err)
	}
}

func TestProblemsKeepMarkersAndSkipUnambiguousLinks(t *testing.T) {
	t.Parallel()
	db := openNoteDB(t)
	source := newNote("a/source.md")
	source.Links = []domain.Link{
		{Target: domain.Address{Scheme: domain.SchemeName, Value: "dup"}, Role: domain.RoleChild},
		{Target: domain.Address{Scheme: domain.SchemeName, Value: "missing"}, Role: domain.RoleParent, Marker: domain.MarkerArrow},
	}
	other := newNote("other.md")
	other.Links = []domain.Link{source.Links[0]}
	saveNotes(t, note.NewRepository(db), vaultOne, source, other, newNote("a/dup.md"), newNote("b/dup.md"))
	problems := note.NewProblems(db)
	ambiguous, err := problems.GetAmbiguousLinks(t.Context(), vaultOne)
	if err != nil || len(ambiguous) != 1 || ambiguous[0].From != "other.md" || ambiguous[0].ToVault != vaultOne {
		t.Errorf("ambiguous = %v, %v, want only the link from other.md", ambiguous, err)
	}
	dangling, err := problems.GetDanglingLinks(t.Context(), vaultOne)
	if err != nil || len(dangling) != 1 || dangling[0].Link != source.Links[1] {
		t.Errorf("dangling = %v, %v, want %+v", dangling, err, source.Links[1])
	}
}
