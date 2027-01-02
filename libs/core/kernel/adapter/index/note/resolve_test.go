package note_test

import (
	"database/sql"
	"maps"
	"slices"
	"testing"

	"golang.org/x/text/unicode/norm"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/note"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/markdown"
)

const targetID = "01M02ACGM0FYMSXNDP29C90JNR"

func saveTexts(t *testing.T, db *sql.DB, vault domain.VaultID, texts map[string]string) {
	t.Helper()
	parsed := make([]domain.Note, 0, len(texts))
	for _, path := range slices.Sorted(maps.Keys(texts)) {
		text := texts[path]
		stat := domain.FileStat{Path: path, Kind: domain.KindNote, Size: int64(len(text)), ModTime: getFixedModTime()}
		parsed = append(parsed, markdown.Parse(stat, []byte(text)))
	}
	saveNotes(t, note.NewRepository(db), vault, parsed...)
}

func listLinks(t *testing.T, db *sql.DB, vault domain.VaultID, from string) []domain.ResolvedLink {
	t.Helper()
	found, err := note.NewQueries(db).WithCache(note.NewCache()).ListLinks(t.Context(), vault, from)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func getSingleLink(t *testing.T, db *sql.DB, vault domain.VaultID, from string) domain.ResolvedLink {
	t.Helper()
	found := listLinks(t, db, vault, from)
	if len(found) != 1 {
		t.Fatalf("the links of %s are %+v, want one", from, found)
	}
	return found[0]
}

func listBacklinks(t *testing.T, db *sql.DB, vault domain.VaultID, to string) []domain.ResolvedLink {
	t.Helper()
	found, err := note.NewQueries(db).WithCache(note.NewCache()).ListBacklinks(t.Context(), vault, to)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func getSources(links []domain.ResolvedLink) []string {
	var sources []string
	for _, l := range links {
		sources = append(sources, l.From)
	}
	return sources
}

func TestListLinks_ResolvesAnAddressToANoteOfTheVault(t *testing.T) {
	t.Parallel()
	const lecture = "Seminar 1.2–1.3 — Lisbon, 9 July 1973"
	composed, decomposed := norm.NFC.String("한글"), norm.NFD.String("한글")
	if composed == decomposed {
		t.Fatal("the two forms of the name are the same bytes")
	}
	for _, one := range []struct {
		name          string
		from, text    string
		targets       []string
		want          string
		wantAmbiguous bool
	}{
		{"a name", "source.md", "[[Entropy]]", []string{"notes/Entropy.md"}, "notes/Entropy.md", false},
		{"a path from the root", "source.md", "[[archive/Entropy]]", []string{"archive/Entropy.md", "notes/Entropy.md"}, "archive/Entropy.md", false},
		{"a name in the folder of the link", "projects/source.md", "[[Entropy]]", []string{"archive/Entropy.md", "projects/Entropy.md"}, "projects/Entropy.md", false},
		{"a name of two notes in other folders", "projects/source.md", "[[Entropy]]", []string{"notes/Entropy.md", "archive/Entropy.md"}, "archive/Entropy.md", true},
		{"a name with dots", "source.md", "[[" + lecture + "]]", []string{"notes/" + lecture + ".md"}, "notes/" + lecture + ".md", false},
		{"a name of no note", "source.md", "[[Nothing At All]]", []string{"Entropy.md"}, "", false},
		{"a name in another case", "source.md", "[[энтропия]]", []string{"Энтропия.md"}, "Энтропия.md", false},
		{"a name in another Unicode form", "source.md", "[[" + composed + "]]", []string{decomposed + ".md"}, decomposed + ".md", false},
		{"a path in another case", "source.md", "[[ЗАМЕТКИ/ЭНТРОПИЯ]]", []string{"Заметки/Энтропия.md", "архив/Энтропия.md"}, "Заметки/Энтропия.md", false},
		{"a name with a dotted capital I", "source.md", "[[İstanbul]]", []string{"istanbul.md"}, "", false},
		{"an identifier of no note", "source.md", "---\nlinks:\n  - to: \"note://" + targetID + "\"\n    role: jump\n---\n", []string{"Entropy.md"}, "", false},
		{"a web address", "source.md", "---\nlinks:\n  - to: \"https://example.org/paper\"\n    role: attachment\n---\n", []string{"paper.md"}, "", false},
	} {
		t.Run(one.name, func(t *testing.T) {
			t.Parallel()
			db := openNoteDB(t)
			texts := map[string]string{one.from: one.text}
			for _, path := range one.targets {
				texts[path] = "A note.\n"
			}
			saveTexts(t, db, vaultOne, texts)
			wantVault := vaultOne
			if one.want == "" {
				wantVault = ""
			}

			link := getSingleLink(t, db, vaultOne, one.from)

			if link.To != one.want || link.ToVault != wantVault || link.IsAmbiguous != one.wantAmbiguous {
				t.Errorf("resolved to %q in vault %q, ambiguous %v; want %q in vault %q, ambiguous %v",
					link.To, link.ToVault, link.IsAmbiguous, one.want, wantVault, one.wantAmbiguous)
			}
		})
	}
}

func TestListLinks_FindsANoteByIdentifierWhateverItsName(t *testing.T) {
	t.Parallel()
	for name, vault := range map[string]domain.VaultID{"in the same vault": vaultOne, "in another vault": vaultTwo} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			db := openNoteDB(t)
			saveTexts(t, db, vaultOne, map[string]string{
				"source.md": "---\nlinks:\n  - to: \"note://" + targetID + "\"\n    role: jump\n---\n",
			})
			saveTexts(t, db, vault, map[string]string{"renamed-since.md": "---\nid: " + targetID + "\n---\n"})

			link := getSingleLink(t, db, vaultOne, "source.md")

			if link.To != "renamed-since.md" || link.ToVault != vault {
				t.Errorf("resolved to %q in vault %q, want renamed-since.md in vault %q", link.To, link.ToVault, vault)
			}
		})
	}
}

func TestListLinks_DoesNotFindANameInAnotherVault(t *testing.T) {
	t.Parallel()
	db := openNoteDB(t)
	saveTexts(t, db, vaultOne, map[string]string{"source.md": "Points at [[Entropy]].\n"})
	saveTexts(t, db, vaultTwo, map[string]string{"Entropy.md": "# Elsewhere\n"})

	if link := getSingleLink(t, db, vaultOne, "source.md"); link.To != "" || link.ToVault != "" {
		t.Errorf("a name resolved to %q in vault %q", link.To, link.ToVault)
	}
}

func TestListLinks_ReturnsOneLinkForTwoAddressesOfOneNote(t *testing.T) {
	t.Parallel()
	db := openNoteDB(t)
	saveTexts(t, db, vaultOne, map[string]string{
		"source.md":        "---\nlinks:\n  - to: \"[[notes/Entropy]]\"\n    role: child\n---\n\nAlso mentioned as [[Entropy]].\n",
		"notes/Entropy.md": "# Entropy\n",
	})

	if link := getSingleLink(t, db, vaultOne, "source.md"); link.Role != domain.RoleChild {
		t.Errorf("role = %q, want the role of the record", link.Role)
	}
}

func TestLinksAndBacklinks_KeepEveryFieldOfTheRecord(t *testing.T) {
	t.Parallel()
	db := openNoteDB(t)
	record := domain.Link{
		Target: domain.Address{Scheme: domain.SchemeName, Value: "Entropy"},
		Role:   domain.RoleParent, Type: "requires", Note: "the second law", Label: "measured by", Marker: domain.MarkerArrow,
	}
	heat := newNote("Heat.md")
	heat.Links = []domain.Link{record}
	saveNotes(t, note.NewRepository(db), vaultOne, heat, newNote("Entropy.md"))

	if link := getSingleLink(t, db, vaultOne, "Heat.md"); link.Link != record {
		t.Errorf("the link is %+v, want %+v", link.Link, record)
	}
	if back := listBacklinks(t, db, vaultOne, "Entropy.md"); len(back) != 1 || back[0].Link != record {
		t.Errorf("the backlinks are %+v, want %+v", back, record)
	}
	reads := note.NewQueryReads(db)
	links, err := reads.ListLinksOf(t.Context(), vaultOne, []string{"Heat.md"})
	if err != nil || len(links["Heat.md"]) != 1 || links["Heat.md"][0].Link != record {
		t.Errorf("batch links = %v, %v, want %+v", links, err, record)
	}
	back, err := reads.ListBacklinksOf(t.Context(), vaultOne, []string{"Entropy.md"})
	if err != nil || len(back["Entropy.md"]) != 1 || back["Entropy.md"][0].Link != record {
		t.Errorf("batch backlinks = %v, %v, want %+v", back, err, record)
	}
	named, err := reads.ListLinksByName(t.Context(), vaultOne, "entropy")
	if err != nil || len(named) != 1 || named[0].Link != record {
		t.Errorf("links by name = %v, %v, want %+v", named, err, record)
	}
}

func TestListBacklinks_ReturnsTheLinksThatResolveToTheNote(t *testing.T) {
	t.Parallel()
	near := map[string]string{
		"projects/source.md":  "Points at [[Entropy]].\n",
		"projects/Entropy.md": "# The near one\n",
		"archive/Entropy.md":  "# The far one\n",
	}
	for _, one := range []struct {
		name  string
		texts map[string]string
		to    string
		want  []string
	}{
		{
			"by name and by identifier",
			map[string]string{
				"target.md":    "---\nid: " + targetID + "\n---\n",
				"by-name.md":   "Points at [[target]].\n",
				"by-id.md":     "---\nlinks:\n  - to: \"note://" + targetID + "\"\n    role: jump\n---\n",
				"unrelated.md": "# Nothing to do with it\n",
			},
			"target.md",
			[]string{"by-id.md", "by-name.md"},
		},
		{
			"by path",
			map[string]string{"source.md": "Points at [[notes/Entropy]].\n", "notes/Entropy.md": "# Entropy\n"},
			"notes/Entropy.md",
			[]string{"source.md"},
		},
		{
			"by a name with dots",
			map[string]string{"source.md": "Points at [[Seminar 1.2–1.3]].\n", "notes/Seminar 1.2–1.3.md": "# Seminar\n"},
			"notes/Seminar 1.2–1.3.md",
			[]string{"source.md"},
		},
		{
			"by a name in another case",
			map[string]string{"source.md": "Points at [[энтропия]].\n", "Энтропия.md": "# Энтропия\n"},
			"Энтропия.md",
			[]string{"source.md"},
		},
		{"to the near note of two with one name", near, "projects/Entropy.md", []string{"projects/source.md"}},
		{"to the far note of two with one name", near, "archive/Entropy.md", nil},
	} {
		t.Run(one.name, func(t *testing.T) {
			t.Parallel()
			db := openNoteDB(t)
			saveTexts(t, db, vaultOne, one.texts)

			if got := getSources(listBacklinks(t, db, vaultOne, one.to)); !slices.Equal(got, one.want) {
				t.Errorf("backlinks from %v, want %v", got, one.want)
			}
		})
	}
}

func TestListBacklinks_KeepsVaultsApart(t *testing.T) {
	t.Parallel()
	db := openNoteDB(t)
	saveTexts(t, db, vaultOne, map[string]string{"target.md": "# Target\n", "source.md": "Points at [[target]].\n"})
	saveTexts(t, db, vaultTwo, map[string]string{"target.md": "# Another target\n", "elsewhere.md": "Points at [[target]].\n"})

	for vault, want := range map[domain.VaultID]string{vaultOne: "source.md", vaultTwo: "elsewhere.md"} {
		if got := getSources(listBacklinks(t, db, vault, "target.md")); !slices.Equal(got, []string{want}) {
			t.Errorf("backlinks of %s from %v, want %s", vault, got, want)
		}
	}
}
