package note_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/note"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/frontmatter"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestListFrontmatter_SelectsByPathCursorAndKeys(t *testing.T) {
	reads := openSeededQueryReads(t)

	if notes, err := reads.ListFrontmatter(t.Context(), unknownVault, frontmatter.Query{Limit: 10}); err != nil || len(notes) != 0 {
		t.Fatalf("ListFrontmatter(unknown) = %v, %v", notes, err)
	}
	allFM, err := reads.ListFrontmatter(t.Context(), vaultOne, frontmatter.Query{Limit: 10})
	if err != nil || len(allFM) != 5 {
		t.Fatalf("ListFrontmatter(all) = %d, %v", len(allFM), err)
	}
	byPaths, err := reads.ListFrontmatter(t.Context(), vaultOne, frontmatter.Query{
		Paths: []string{"sub/beta.md", "alpha.md", "alpha.md", "missing.md", "a/dup.md"},
		After: "a/dup.md",
		Keys:  []string{"author", "missing"},
		Limit: 1,
	})
	if err != nil || len(byPaths) != 1 || byPaths[0].Path != "alpha.md" || byPaths[0].Values["author"] != "Ada" {
		t.Fatalf("ListFrontmatter(byPaths) = %+v, %v", byPaths, err)
	}
}

func TestListFrontmatter_ReadsPagesInPathOrder(t *testing.T) {
	db := openNoteDB(t)
	repo := note.NewRepository(db)
	saveNotes(t, repo, vaultOne,
		newNoteWithFrontmatter("c.md", map[string]any{"tags": []any{"c"}, "status": "done"}),
		newNoteWithFrontmatter("a.md", map[string]any{"tags": "a", "status": "open"}),
		newNote("b.md"),
	)
	saveNotes(t, repo, vaultTwo, newNoteWithFrontmatter("a0.md", map[string]any{"tags": "other"}))
	reads := note.NewQueryReads(db)

	first, err := reads.ListFrontmatter(t.Context(), vaultOne, frontmatter.Query{Keys: []string{"tags"}, Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 2 || first[0].Path != "a.md" || first[0].Values["tags"] != "a" || first[0].Values["status"] != nil ||
		first[1].Path != "b.md" || len(first[1].Values) != 0 {
		t.Fatalf("the first page is %+v", first)
	}
	second, err := reads.ListFrontmatter(t.Context(), vaultOne, frontmatter.Query{After: "b.md", Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(second) != 1 || second[0].Path != "c.md" || second[0].Values["status"] != "done" {
		t.Errorf("the second page is %+v", second)
	}
}

func TestListFrontmatter_OmitsNamedPathsWithoutANote(t *testing.T) {
	db := openNoteDB(t)
	saveNotes(t, note.NewRepository(db), vaultOne,
		newNoteWithFrontmatter("a.md", map[string]any{"tags": "a"}),
		newNoteWithFrontmatter("b.md", map[string]any{"tags": "b"}),
	)

	got, err := note.NewQueryReads(db).ListFrontmatter(t.Context(), vaultOne, frontmatter.Query{
		Paths: []string{"b.md", "missing.md", "a.md", "b.md"}, Limit: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Path != "a.md" || got[1].Path != "b.md" || got[1].Values["tags"] != "b" {
		t.Errorf("read %+v, want a.md and b.md", got)
	}
	got, err = note.NewQueryReads(db).ListFrontmatter(t.Context(), vaultOne, frontmatter.Query{
		Paths: []string{"a.md", "b.md", "missing.md"}, After: "a.md", Limit: 2,
	})
	if err != nil || len(got) != 1 || got[0].Path != "b.md" {
		t.Errorf("after a.md: %v, %v, want b.md", got, err)
	}
}

func TestListPropertyValues_ReturnsTheKindOfEachValue(t *testing.T) {
	reads := openSeededQueryReads(t)

	if entries, err := reads.ListPropertyValues(t.Context(), unknownVault, "count"); err != nil || len(entries) != 0 {
		t.Fatalf("ListPropertyValues(unknown) = %v, %v", entries, err)
	}
	wantKinds := map[string]searchquery.PropertyKind{
		"empty":  searchquery.PropertyNull,
		"active": searchquery.PropertyBool,
		"draft":  searchquery.PropertyBool,
		"count":  searchquery.PropertyInt,
		"ratio":  searchquery.PropertyDouble,
		"author": searchquery.PropertyString,
		"tags":   searchquery.PropertyList,
		"nested": searchquery.PropertyMap,
	}
	for key, wantKind := range wantKinds {
		entries, err := reads.ListPropertyValues(t.Context(), vaultOne, key)
		if err != nil || len(entries) != 1 || entries[0].Value.Kind != wantKind {
			t.Errorf("ListPropertyValues(%s) = %+v, %v (want kind %v)", key, entries, err, wantKind)
		}
	}
}

func TestListPropertyValues_ReadsATopLevelKeyByItsExactName(t *testing.T) {
	db := openNoteDB(t)
	saveNotes(t, note.NewRepository(db), vaultOne,
		newNoteWithFrontmatter("a.md", map[string]any{"a.b": 7, "it's": 7.5, "list": []any{"x", 2}}),
		newNoteWithFrontmatter("b.md", map[string]any{"a": map[string]any{"b": 7}}),
		newNote("c.md"),
	)
	reads := note.NewQueryReads(db)

	entries, err := reads.ListPropertyValues(t.Context(), vaultOne, "a.b")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Path != "a.md" || entries[0].Value.Kind != searchquery.PropertyInt || entries[0].Value.Int != 7 {
		t.Errorf("a.b is %+v, want the integer 7 of a.md", entries)
	}
	entries, err = reads.ListPropertyValues(t.Context(), vaultOne, "it's")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Value.Kind != searchquery.PropertyDouble || entries[0].Value.Double != 7.5 {
		t.Errorf("it's is %+v, want the double 7.5", entries)
	}
	entries, err = reads.ListPropertyValues(t.Context(), vaultOne, "list")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Value.Kind != searchquery.PropertyList || len(entries[0].Value.Items) != 2 || entries[0].Value.Items[1].Kind != searchquery.PropertyInt {
		t.Errorf("list is %+v, want a list of a string and an integer", entries)
	}
}

func TestFindHeadings_FindsAPhraseAndListsAllWithoutWords(t *testing.T) {
	reads := openSeededQueryReads(t)

	if h, err := reads.FindHeadings(t.Context(), unknownVault, "alpha"); err != nil || len(h) != 0 {
		t.Fatalf("FindHeadings(unknown) = %v, %v", h, err)
	}
	allHeadings, err := reads.FindHeadings(t.Context(), vaultOne, "   ")
	if err != nil || len(allHeadings) != 3 {
		t.Fatalf("FindHeadings(all) = %+v, %v", allHeadings, err)
	}
	matchedHeadings, err := reads.FindHeadings(t.Context(), vaultOne, "Quick Setup")
	if err != nil || len(matchedHeadings) != 1 || matchedHeadings[0].Path != "alpha.md" {
		t.Fatalf("FindHeadings(phrase) = %+v, %v", matchedHeadings, err)
	}
}

func TestFindHeadings_ReturnsASupersetOfTheWholeHeading(t *testing.T) {
	db := openNoteDB(t)
	repo := note.NewRepository(db)
	adlam := "\U0001E900\U0001E901"
	saveHeadings(t, repo, "a.md", domain.Heading{Level: 2, Text: "summary"})
	saveHeadings(t, repo, "b.md", domain.Heading{Level: 2, Text: "Summary of the week"})
	saveHeadings(t, repo, "c.md", domain.Heading{Level: 2, Text: "Other"})
	saveHeadings(t, repo, "d.md", domain.Heading{Level: 2, Text: adlam})

	for _, one := range []struct {
		name, text string
		want       []string
	}{
		{"a word finds every heading that holds it", "Summary", []string{"a.md", "b.md"}},
		{"a text without a word finds every heading", "—", []string{"a.md", "b.md", "c.md", "d.md"}},
		{"a text in a rare script finds its heading", adlam, []string{"d.md"}},
	} {
		t.Run(one.name, func(t *testing.T) {
			found, err := note.NewQueryReads(db).FindHeadings(t.Context(), vaultOne, one.text)
			if err != nil {
				t.Fatal(err)
			}
			paths := make([]string, 0, len(found))
			for _, entry := range found {
				paths = append(paths, entry.Path)
			}
			if !slices.Equal(paths, one.want) {
				t.Errorf("found %v, want %v", paths, one.want)
			}
		})
	}
}

func TestCountUnreadableFrontmatter_CountsNotesOfTheVault(t *testing.T) {
	reads := openSeededQueryReads(t)

	if n, err := reads.CountUnreadableFrontmatter(t.Context(), unknownVault); err != nil || n != 0 {
		t.Fatalf("CountUnreadableFrontmatter(unknown) = %d, %v", n, err)
	}
	if n, err := reads.CountUnreadableFrontmatter(t.Context(), vaultOne); err != nil || n != 1 {
		t.Fatalf("CountUnreadableFrontmatter = %d, %v", n, err)
	}
}

func TestListLinksOf_AndBacklinksAnswerForSeveralNotes(t *testing.T) {
	db := openNoteDB(t)
	seedVault(t, note.NewRepository(db))
	uncached := note.NewQueryReads(db)
	cached := uncached.WithCache(note.NewCache())
	paths := []string{"alpha.md", "sub/beta.md", "missing.md"}
	wantLinks := make(map[string][]domain.ResolvedLink)
	wantBacklinks := make(map[string][]domain.ResolvedLink)
	for _, path := range paths[:2] {
		wantLinks[path] = listLinks(t, db, vaultOne, path)
		wantBacklinks[path] = listBacklinks(t, db, vaultOne, path)
		if len(wantLinks[path]) == 0 || len(wantBacklinks[path]) == 0 {
			t.Fatalf("expected links and backlinks for %s", path)
		}
	}

	for _, qr := range []*note.QueryReads{uncached, cached, cached} {
		if links, err := qr.ListLinksOf(t.Context(), vaultOne, nil); err != nil || links == nil || len(links) != 0 {
			t.Fatalf("ListLinksOf(nil) = %v, %v", links, err)
		}
		links, err := qr.ListLinksOf(t.Context(), vaultOne, paths)
		if err != nil || !maps.EqualFunc(links, wantLinks, slices.Equal) {
			t.Fatalf("ListLinksOf = %+v, %v, want %+v", links, err, wantLinks)
		}

		if bl, err := qr.ListBacklinksOf(t.Context(), vaultOne, nil); err != nil || bl == nil || len(bl) != 0 {
			t.Fatalf("ListBacklinksOf(nil) = %v, %v", bl, err)
		}
		bl, err := qr.ListBacklinksOf(t.Context(), vaultOne, paths)
		if err != nil || !maps.EqualFunc(bl, wantBacklinks, slices.Equal) {
			t.Fatalf("ListBacklinksOf = %+v, %v, want %+v", bl, err, wantBacklinks)
		}
	}
	if bl, err := uncached.ListBacklinksOf(t.Context(), vaultOne, []string{"missing.md"}); err != nil || bl == nil || len(bl) != 0 {
		t.Errorf("backlinks to absent path = %v, %v", bl, err)
	}
}

func TestGetHeads_ReadsTheGraphLoadedIntoTheCache(t *testing.T) {
	db := openNoteDB(t)
	seedVault(t, note.NewRepository(db))
	cache := note.NewCache()
	if _, err := note.NewQueryReads(db).WithCache(cache).ListLinksOf(t.Context(), vaultOne, []string{"alpha.md"}); err != nil {
		t.Fatal(err)
	}

	queries := note.NewQueries(db).WithCache(cache)
	for range 2 {
		heads, err := queries.GetHeads(t.Context(), vaultOne, []string{"alpha.md", "missing.md"})
		if err != nil || heads["alpha.md"].Type != "article" || heads["alpha.md"].Values["count"] != 42 {
			t.Fatalf("GetHeads after the graph load = %+v, %v", heads, err)
		}
	}
}

func TestGetNoteCandidates_ResolvesIdentifiersAndNames(t *testing.T) {
	reads := openSeededQueryReads(t)

	if cands, err := reads.GetNoteCandidates(t.Context(), vaultOne, domain.Address{Scheme: domain.SchemeNote, Value: "note-alpha"}); err != nil || !slices.Equal(cands, []string{"alpha.md"}) {
		t.Fatalf("GetNoteCandidates(note) = %v, %v", cands, err)
	}
	if cands, err := reads.GetNoteCandidates(t.Context(), vaultOne, domain.Address{Scheme: domain.SchemeName, Value: "dup"}); err != nil || len(cands) != 2 {
		t.Fatalf("GetNoteCandidates(name) = %v, %v", cands, err)
	}
	if cands, err := reads.GetNoteCandidates(t.Context(), vaultOne, domain.Address{Scheme: "https", Value: "example.com"}); err != nil || len(cands) != 0 {
		t.Fatalf("GetNoteCandidates(https) = %v, %v", cands, err)
	}
}

func TestListFilePaths_ReturnsPlainFilesOnly(t *testing.T) {
	db := openNoteDB(t)
	seedVault(t, note.NewRepository(db))

	for path, kind := range map[string]domain.SourceKind{
		"attachments/pic.png": domain.KindFile, "/plugin/example/messages/group/one": domain.KindPlugin,
	} {
		if _, err := db.ExecContext(t.Context(),
			`INSERT INTO sources (vault_id, path, kind, size, modified_at) SELECT id, ?, ?, 10, 0 FROM vaults WHERE identifier = ?`,
			path, string(kind), string(vaultOne),
		); err != nil {
			t.Fatal(err)
		}
	}
	if paths, err := note.NewQueryReads(db).ListFilePaths(t.Context(), vaultOne); err != nil || !slices.Equal(paths, []string{"attachments/pic.png"}) {
		t.Fatalf("ListFilePaths = %v, %v", paths, err)
	}
}

func TestListLinksByName_ReturnsLinksToTheName(t *testing.T) {
	reads := openSeededQueryReads(t)

	if links, err := reads.ListLinksByName(t.Context(), vaultOne, "beta"); err != nil || len(links) == 0 {
		t.Fatalf("ListLinksByName = %+v, %v", links, err)
	}
}
