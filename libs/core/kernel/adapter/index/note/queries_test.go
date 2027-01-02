package note_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/note"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestHas_ReportsRegisteredVaultsOnly(t *testing.T) {
	for name, q := range openSeededQueries(t) {
		t.Run(name, func(t *testing.T) {
			has, err := q.Has(t.Context(), vaultOne)
			if err != nil || !has {
				t.Fatalf("Has(vaultOne) = %v, %v", has, err)
			}
			hasUnknown, err := q.Has(t.Context(), unknownVault)
			if err != nil || hasUnknown {
				t.Fatalf("Has(unknown) = %v, %v", hasUnknown, err)
			}
		})
	}
}

func TestGetFileStats_ReturnsEveryNoteOfTheVault(t *testing.T) {
	for name, q := range openSeededQueries(t) {
		t.Run(name, func(t *testing.T) {
			stats, err := q.GetFileStats(t.Context(), vaultOne)
			if err != nil || len(stats) != 5 {
				t.Fatalf("GetFileStats = %d, %v", len(stats), err)
			}
		})
	}
}

func TestGetSummary_CountsNotesAndHeadings(t *testing.T) {
	for name, q := range openSeededQueries(t) {
		t.Run(name, func(t *testing.T) {
			summary, err := q.GetSummary(t.Context(), vaultOne)
			if err != nil || summary.Notes != 5 || summary.Headings != 3 {
				t.Fatalf("GetSummary = %+v, %v", summary, err)
			}
			if s, err := q.GetSummary(t.Context(), unknownVault); err != nil || s.Notes != 0 {
				t.Fatalf("GetSummary(unknown) = %+v, %v", s, err)
			}
		})
	}
}

func TestListNamedPaths_ReturnsEveryNoteOfTheName(t *testing.T) {
	for name, q := range openSeededQueries(t) {
		t.Run(name, func(t *testing.T) {
			named, err := q.ListNamedPaths(t.Context(), vaultOne, "dup")
			if err != nil || !slices.Equal(named, []string{"a/dup.md", "b/dup.md"}) {
				t.Fatalf("ListNamedPaths(dup) = %v, %v", named, err)
			}
			if named, err := q.ListNamedPaths(t.Context(), vaultOne, "ghost"); err != nil || len(named) != 0 {
				t.Fatalf("ListNamedPaths(ghost) = %v, %v", named, err)
			}
			if named, err := q.ListNamedPaths(t.Context(), unknownVault, "dup"); err != nil || len(named) != 0 {
				t.Fatalf("ListNamedPaths(unknown) = %v, %v", named, err)
			}
		})
	}
}

func TestGetNameMatches_NeedsALimitAndWords(t *testing.T) {
	for name, q := range openSeededQueries(t) {
		t.Run(name, func(t *testing.T) {
			if _, err := q.GetNameMatches(t.Context(), vaultOne, "alpha", 0); err == nil {
				t.Error("GetNameMatches with limit=0 returned nil")
			}
			if matches, err := q.GetNameMatches(t.Context(), vaultOne, "   ", 5); err != nil || len(matches) != 0 {
				t.Fatalf("GetNameMatches(blank) = %v, %v", matches, err)
			}
			if matches, err := q.GetNameMatches(t.Context(), unknownVault, "alpha", 5); err != nil || len(matches) != 0 {
				t.Fatalf("GetNameMatches(unknown) = %v, %v", matches, err)
			}
			matches, err := q.GetNameMatches(t.Context(), vaultOne, "alpha", 10)
			if err != nil || len(matches) == 0 {
				t.Fatalf("GetNameMatches(alpha) = %+v, %v", matches, err)
			}
		})
	}
}

func TestGetNotes_ReturnsTheNotesAtThePaths(t *testing.T) {
	for name, q := range openSeededQueries(t) {
		t.Run(name, func(t *testing.T) {
			if notes, err := q.GetNotes(t.Context(), vaultOne, nil); err != nil || len(notes) != 0 {
				t.Fatalf("GetNotes(nil) = %v, %v", notes, err)
			}
			if notes, err := q.GetNotes(t.Context(), unknownVault, []string{"alpha.md"}); err != nil || len(notes) != 0 {
				t.Fatalf("GetNotes(unknown) = %v, %v", notes, err)
			}
			for range 2 {
				notes, err := q.GetNotes(t.Context(), vaultOne, []string{"alpha.md", "alpha.md", "missing.md"})
				if err != nil || len(notes) != 1 || notes["alpha.md"].Title != "Alpha Guide" {
					t.Fatalf("GetNotes = %+v, %v", notes, err)
				}
			}
		})
	}
}

func TestGetTypes_ReturnsTheTypeOfEachNote(t *testing.T) {
	for name, q := range openSeededQueries(t) {
		t.Run(name, func(t *testing.T) {
			if types, err := q.GetTypes(t.Context(), vaultOne, nil); err != nil || len(types) != 0 {
				t.Fatalf("GetTypes(nil) = %v, %v", types, err)
			}
			if types, err := q.GetTypes(t.Context(), unknownVault, []string{"alpha.md"}); err != nil || len(types) != 0 {
				t.Fatalf("GetTypes(unknown) = %v, %v", types, err)
			}
			for range 2 {
				types, err := q.GetTypes(t.Context(), vaultOne, []string{"alpha.md", "sub/beta.md", "missing.md", "other.md"})
				if err != nil || len(types) != 2 || types["alpha.md"] != "article" || types["sub/beta.md"] != domain.TypeNote {
					t.Fatalf("GetTypes = %+v, %v", types, err)
				}
			}
		})
	}
}

func TestListPathsOfType_ReturnsTheNotesOfTheType(t *testing.T) {
	for name, q := range openSeededQueries(t) {
		t.Run(name, func(t *testing.T) {
			paths, err := q.ListPathsOfType(t.Context(), vaultOne, "concept")
			if err != nil || len(paths) != 2 {
				t.Fatalf("ListPathsOfType = %v, %v", paths, err)
			}
			if paths, err := q.ListPathsOfType(t.Context(), unknownVault, "concept"); err != nil || len(paths) != 0 {
				t.Fatalf("ListPathsOfType(unknown) = %v, %v", paths, err)
			}
		})
	}
}

func TestListPathsOfType_KeepsVaultsApart(t *testing.T) {
	db := openNoteDB(t)
	repo := note.NewRepository(db)
	saveNotes(t, repo, vaultOne, newTypedNote("sheets/animal.md", "form"), newTypedNote("samples/mammals.md", "sample"))
	saveNotes(t, repo, vaultTwo, newTypedNote("patterns/quasar.md", "form"), newTypedNote("collections/pulsars.md", "sample"))

	for vault, want := range map[domain.VaultID]string{vaultOne: "sheets/animal.md", vaultTwo: "patterns/quasar.md"} {
		found, err := note.NewQueries(db).ListPathsOfType(t.Context(), vault, "form")
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(found, []string{want}) {
			t.Errorf("the forms of %s are %v, want %s", vault, found, want)
		}
	}
}

func TestSave_ReplacesTheTypeOfANote(t *testing.T) {
	db := openNoteDB(t)
	repo := note.NewRepository(db)
	saveNotes(t, repo, vaultOne, newTypedNote("mammals.md", domain.TypeNote))
	saveNotes(t, repo, vaultOne, newTypedNote("mammals.md", "sample"))

	types, err := note.NewQueries(db).GetTypes(t.Context(), vaultOne, []string{"mammals.md"})
	if err != nil {
		t.Fatal(err)
	}
	if types["mammals.md"] != "sample" {
		t.Errorf("the type is %q, want sample", types["mammals.md"])
	}
}

func TestGetHeadings_ReturnsTheHeadingsOfEachNote(t *testing.T) {
	for name, q := range openSeededQueries(t) {
		t.Run(name, func(t *testing.T) {
			if h, err := q.GetHeadings(t.Context(), vaultOne, nil); err != nil || len(h) != 0 {
				t.Fatalf("GetHeadings(nil) = %v, %v", h, err)
			}
			if h, err := q.GetHeadings(t.Context(), unknownVault, []string{"alpha.md"}); err != nil || len(h) != 0 {
				t.Fatalf("GetHeadings(unknown) = %v, %v", h, err)
			}
			headings, err := q.GetHeadings(t.Context(), vaultOne, []string{"alpha.md", "sub/beta.md", "a/dup.md", "missing.md"})
			if err != nil || len(headings) != 2 || len(headings["alpha.md"]) != 2 ||
				len(headings["sub/beta.md"]) != 1 || headings["sub/beta.md"][0].Text != "Beta Section" {
				t.Fatalf("GetHeadings = %+v, %v", headings, err)
			}
		})
	}
}

func TestGetHeadings_OrdersByLineWithLevels(t *testing.T) {
	db := openNoteDB(t)
	first := domain.Heading{Level: 1, Text: "First", Line: 2}
	middle := domain.Heading{Level: 3, Text: "Middle", Line: 7}
	last := domain.Heading{Level: 2, Text: "Last", Line: 12}
	saveHeadings(t, note.NewRepository(db), "entropy.md", last, first, middle)

	found, err := note.NewQueries(db).GetHeadings(t.Context(), vaultOne, []string{"entropy.md"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []domain.Heading{first, middle, last}; !slices.Equal(found["entropy.md"], want) {
		t.Errorf("headings = %+v, want %+v", found["entropy.md"], want)
	}
}

func TestGetOpeningNote_ReturnsTheFirstNoteOfTheVault(t *testing.T) {
	want := map[domain.VaultID]domain.NoteRef{
		vaultOne: {Path: "alpha.md", Title: "Alpha Guide", ID: "note-alpha"},
		vaultTwo: {Path: "other.md", Title: "Other Vault Note", ID: "note-other-vault"},
	}
	for name, q := range openSeededQueries(t) {
		t.Run(name, func(t *testing.T) {
			for vault, first := range want {
				ref, found, err := q.GetOpeningNote(t.Context(), vault)
				if err != nil || !found || ref != first {
					t.Fatalf("GetOpeningNote(%s) = %+v, %v, %v; want %+v", vault, ref, found, err, first)
				}
			}
			if _, found, err := q.GetOpeningNote(t.Context(), unknownVault); err != nil || found {
				t.Fatalf("GetOpeningNote(unknown) = %v, %v", found, err)
			}
		})
	}
}

func TestGetOpeningNote_FindsNothingInAnEmptyVault(t *testing.T) {
	if ref, found, err := note.NewQueries(openNoteDB(t)).GetOpeningNote(t.Context(), vaultOne); err != nil || found {
		t.Errorf("GetOpeningNote = %+v, %v, %v", ref, found, err)
	}
}

func TestGetHeads_ReturnsTypeAndFrontmatter(t *testing.T) {
	for name, q := range openSeededQueries(t) {
		t.Run(name, func(t *testing.T) {
			if heads, err := q.GetHeads(t.Context(), vaultOne, nil); err != nil || len(heads) != 0 {
				t.Fatalf("GetHeads(nil) = %v, %v", heads, err)
			}
			if heads, err := q.GetHeads(t.Context(), unknownVault, []string{"alpha.md"}); err != nil || len(heads) != 0 {
				t.Fatalf("GetHeads(unknown) = %v, %v", heads, err)
			}
			for range 2 {
				heads, err := q.GetHeads(t.Context(), vaultOne, []string{"alpha.md", "sub/beta.md", "missing.md"})
				if err != nil || len(heads) != 2 {
					t.Fatalf("GetHeads = %+v, %v", heads, err)
				}
				if heads["alpha.md"].Values["count"] != 42 || heads["alpha.md"].Values["ratio"] != 3.5 {
					t.Fatalf("unexpected head numbers: %+v", heads["alpha.md"].Values)
				}
			}
		})
	}
}

func TestGetHeads_KeepsWholeNumbersWhole(t *testing.T) {
	db := openNoteDB(t)
	deck := newTypedNote("a.md", "deck")
	deck.Frontmatter = map[string]any{"rank": 3, "ratio": 2.5, "tags": []any{"x", 4}, "nested": map[string]any{"first": 5, "second": 6}}
	saveNotes(t, note.NewRepository(db), vaultOne, deck, newNote("plain.md"))

	heads, err := note.NewQueries(db).GetHeads(t.Context(), vaultOne, []string{"a.md", "plain.md", "missing.md"})
	if err != nil {
		t.Fatal(err)
	}

	if len(heads) != 2 {
		t.Fatalf("heads of %v, want a.md and plain.md", heads)
	}
	head := heads["a.md"]
	if head.Type != "deck" || head.Values["rank"] != 3 || head.Values["ratio"] != 2.5 {
		t.Errorf("the deck is %+v", head)
	}
	if tags, ok := head.Values["tags"].([]any); !ok || len(tags) != 2 || tags[1] != 4 {
		t.Errorf("the tags are %v", head.Values["tags"])
	}
	if nested, ok := head.Values["nested"].(map[string]any); !ok || nested["first"] != 5 || nested["second"] != 6 {
		t.Errorf("nested values = %v, want integers 5 and 6", head.Values["nested"])
	}
	if plain := heads["plain.md"]; plain.Type != domain.TypeNote || plain.Values != nil {
		t.Errorf("the plain note is %+v, want no values", plain)
	}
}

func TestListLinks_ReturnsTheLinksOfTheNote(t *testing.T) {
	for name, q := range openSeededQueries(t) {
		t.Run(name, func(t *testing.T) {
			if links, err := q.ListLinks(t.Context(), vaultOne, "missing.md"); err != nil || len(links) != 0 {
				t.Fatalf("ListLinks(missing) = %v, %v", links, err)
			}
			if links, err := q.ListLinks(t.Context(), unknownVault, "alpha.md"); err != nil || len(links) != 0 {
				t.Fatalf("ListLinks(unknown) = %v, %v", links, err)
			}
			links, err := q.ListLinks(t.Context(), vaultOne, "alpha.md")
			if err != nil || len(links) == 0 {
				t.Fatalf("ListLinks(alpha) = %+v, %v", links, err)
			}
		})
	}
}

func TestResolveLinks_FindsNotesByNameAndIdentifier(t *testing.T) {
	for name, q := range openSeededQueries(t) {
		t.Run(name, func(t *testing.T) {
			addresses := []string{"beta", "beta", "note://note-beta", "note://note-other-vault", "note://note-missing", "ghost", "https://example.com"}
			resolved, err := q.ResolveLinks(t.Context(), vaultOne, "alpha.md", addresses)
			if err != nil {
				t.Fatal(err)
			}
			want := map[string]domain.ResolvedLink{
				"beta": {
					Link: domain.Link{Target: domain.Address{Scheme: domain.SchemeName, Value: "beta"}},
					From: "alpha.md", To: "sub/beta.md", ToVault: vaultOne,
				},
				"note://note-beta": {
					Link: domain.Link{Target: domain.Address{Scheme: domain.SchemeNote, Value: "note-beta"}},
					From: "alpha.md", To: "sub/beta.md", ToVault: vaultOne,
				},
				"note://note-other-vault": {
					Link: domain.Link{Target: domain.Address{Scheme: domain.SchemeNote, Value: "note-other-vault"}},
					From: "alpha.md", To: "other.md", ToVault: vaultTwo,
				},
			}
			if !maps.Equal(resolved, want) {
				t.Errorf("ResolveLinks = %+v, want %+v", resolved, want)
			}
		})
	}
}

func TestListBacklinks_ReturnsTheLinksToTheNote(t *testing.T) {
	for name, q := range openSeededQueries(t) {
		t.Run(name, func(t *testing.T) {
			if bl, err := q.ListBacklinks(t.Context(), vaultOne, "missing.md"); err != nil || len(bl) != 0 {
				t.Fatalf("ListBacklinks(missing) = %v, %v", bl, err)
			}
			backlinks, err := q.ListBacklinks(t.Context(), vaultOne, "alpha.md")
			if err != nil || len(backlinks) != 2 {
				t.Fatalf("ListBacklinks(alpha) = %+v, %v", backlinks, err)
			}
		})
	}
}
