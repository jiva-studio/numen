package note_test

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/note"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const (
	listID  = "note-shopping-list"
	breadID = "note-bread"
)

func createIdentifiedNote(path, id string) domain.NoteChunks {
	return domain.NoteChunks{Note: domain.Note{
		FileStat: domain.FileStat{Path: path, Size: 10, ModTime: getFixedModTime(), Hash: "h-" + path},
		Title:    domain.GetBasename(path),
		ID:       id,
	}}
}

func createLinkingNote(path string, ids ...string) domain.NoteChunks {
	linking := createIdentifiedNote(path, "")
	for _, id := range ids {
		linking.Note.Links = append(linking.Note.Links, domain.Link{
			Target: domain.Address{Scheme: domain.SchemeNote, Value: id}, Role: domain.RoleRef,
		})
	}
	return linking
}

func TestALinkByIdentifierReachesTheSameFileInEveryLookup(t *testing.T) {
	type file struct {
		vault domain.VaultID
		path  string
	}
	cases := []struct {
		name  string
		files []file
		want  file
	}{
		{
			"a note and its conflict copy",
			[]file{{vaultOne, "Shopping list (conflict 2026-12-27).md"}, {vaultOne, "Shopping list.md"}},
			file{vaultOne, "Shopping list.md"},
		},
		{
			"a note moved to a folder after its conflict copy was made",
			[]file{{vaultOne, "Shopping list (conflict 2026-12-27 2).md"}, {vaultOne, "food/week/Shopping list.md"}},
			file{vaultOne, "food/week/Shopping list.md"},
		},
		{
			"a note whose title has a conflict mark and no copy",
			[]file{{vaultOne, "Shopping list (conflict 2026-12-27).md"}},
			file{vaultOne, "Shopping list (conflict 2026-12-27).md"},
		},
		{
			"a note whose title has a conflict mark and its conflict copy",
			[]file{
				{vaultOne, "Shopping list (conflict 2026-12-27) (conflict 2026-12-28).md"},
				{vaultOne, "Shopping list (conflict 2026-12-27).md"},
			},
			file{vaultOne, "Shopping list (conflict 2026-12-27).md"},
		},
		{
			"two files without a conflict mark",
			[]file{{vaultOne, "b/Shopping list.md"}, {vaultOne, "a/Shopping list.md"}},
			file{vaultOne, "a/Shopping list.md"},
		},
		{
			"a conflict copy in one vault and the note in another",
			[]file{{vaultOne, "Shopping list (conflict 2026-12-27).md"}, {vaultTwo, "Shopping list.md"}},
			file{vaultTwo, "Shopping list.md"},
		},
	}
	for _, one := range cases {
		t.Run(one.name, func(t *testing.T) {
			db := openNoteDB(t)
			repo := note.NewRepository(db)
			for _, f := range one.files {
				if err := repo.Save(t.Context(), f.vault, []domain.NoteChunks{createIdentifiedNote(f.path, listID)}); err != nil {
					t.Fatal(err)
				}
			}
			if err := repo.Save(t.Context(), vaultOne, []domain.NoteChunks{
				createIdentifiedNote("Bread.md", breadID),
				createLinkingNote("One link.md", listID),
				createLinkingNote("Two links.md", listID, breadID),
			}); err != nil {
				t.Fatal(err)
			}

			checkLink := func(lookup string, links []domain.ResolvedLink, err error) {
				t.Helper()
				if err != nil {
					t.Fatalf("%s: %v", lookup, err)
				}
				i := slices.IndexFunc(links, func(l domain.ResolvedLink) bool { return l.Target.Value == listID })
				if i < 0 {
					t.Fatalf("%s returned no link to the note", lookup)
				}
				if got := (file{links[i].ToVault, links[i].To}); got != one.want {
					t.Errorf("%s reaches %v, want %v", lookup, got, one.want)
				}
			}

			queries := note.NewQueries(db)
			for _, from := range []string{"One link.md", "Two links.md"} {
				links, err := queries.ListLinks(t.Context(), vaultOne, from)
				checkLink("ListLinks of "+from, links, err)
			}
			address := "note://" + listID
			resolved, err := queries.ResolveLinks(t.Context(), vaultOne, "Bread.md", []string{address})
			checkLink("ResolveLinks", []domain.ResolvedLink{resolved[address]}, err)

			for name, reads := range map[string]*note.QueryReads{
				"without a cache": note.NewQueryReads(db),
				"with a cache":    note.NewQueryReads(db).WithCache(note.NewCache()),
			} {
				for _, from := range []string{"One link.md", "Two links.md"} {
					links, err := reads.ListLinksOf(t.Context(), vaultOne, []string{from})
					checkLink("ListLinksOf "+name+" of "+from, links[from], err)
				}
				backlinks, err := reads.ListBacklinksOf(t.Context(), one.want.vault, []string{one.want.path})
				if err != nil {
					t.Fatal(err)
				}
				if got := len(backlinks[one.want.path]); one.want.vault == vaultOne && got != 2 {
					t.Errorf("ListBacklinksOf %s returned %d links, want 2", name, got)
				}
				candidates, err := reads.GetNoteCandidates(t.Context(), one.want.vault, domain.Address{Scheme: domain.SchemeNote, Value: listID})
				if err != nil {
					t.Fatal(err)
				}
				if len(candidates) == 0 || candidates[0] != one.want.path {
					t.Errorf("GetNoteCandidates %s returned %q, want %q first", name, candidates, one.want.path)
				}
			}
		})
	}
}
