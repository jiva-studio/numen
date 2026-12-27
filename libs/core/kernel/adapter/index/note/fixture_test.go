package note_test

import (
	"database/sql"
	"math"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/note"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const (
	vaultOne     domain.VaultID = "01VAULTNOTEONE000000000000"
	vaultTwo     domain.VaultID = "01VAULTNOTETWO000000000000"
	unknownVault domain.VaultID = "01VAULTUNKNOWN000000000000"
)

func getFixedModTime() time.Time { return time.Date(2025, 3, 15, 10, 0, 0, 0, time.UTC) }

func openNoteDB(t *testing.T) *sql.DB {
	t.Helper()
	path := indexfile.GetPath(t)
	idx, err := index.Open(t.Context(), path, index.DisableSync())
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []domain.VaultID{vaultOne, vaultTwo} {
		if err := idx.Vaults().Repository().Register(t.Context(), v); err != nil {
			t.Fatal(err)
		}
	}
	if err := idx.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)
	return db
}

func seedVault(t *testing.T, repo *note.Repository) {
	t.Helper()
	notes := []domain.NoteChunks{
		{
			Note: domain.Note{
				FileStat: domain.FileStat{Path: "alpha.md", Size: 120, ModTime: getFixedModTime(), Hash: "h-alpha"},
				Title:    "Alpha Guide",
				Type:     "article",
				ID:       "note-alpha",
				Frontmatter: map[string]any{
					"count":   42,
					"ratio":   3.5,
					"active":  true,
					"draft":   false,
					"empty":   nil,
					"author":  "Ada",
					"tags":    []any{"go", 1, 2.5, true, nil, map[string]any{"k": "v"}},
					"nested":  map[string]any{"depth": 2, "scale": 1.25},
					"summary": "intro",
				},
				Links: []domain.Link{
					// Duplicate ref + parent to beta.md exercises dedupe upgrade.
					{Target: domain.Address{Scheme: domain.SchemeName, Value: "beta"}, Role: domain.RoleRef},
					{Target: domain.Address{Scheme: domain.SchemeName, Value: "beta"}, Role: domain.RoleParent, Type: "series", Note: "root", Label: "Beta"},
					// Multiple note-ID targets exercise preloadIdentifiers.
					{Target: domain.Address{Scheme: domain.SchemeNote, Value: "note-beta"}, Role: domain.RoleJump},
					{Target: domain.Address{Scheme: domain.SchemeNote, Value: "note-other-vault"}, Role: domain.RoleRef},
					{Target: domain.Address{Scheme: domain.SchemeNote, Value: "note-missing"}, Role: domain.RoleRef},
					// Unresolved name links (duplicate exercises dedupe of unresolved links).
					{Target: domain.Address{Scheme: domain.SchemeName, Value: "ghost"}, Role: domain.RoleRef},
					{Target: domain.Address{Scheme: domain.SchemeName, Value: "ghost"}, Role: domain.RoleRef},
					// Ambiguous link to dup.md in two folders.
					{Target: domain.Address{Scheme: domain.SchemeName, Value: "dup"}, Role: domain.RoleRef},
					// External URL scheme.
					{Target: domain.Address{Scheme: "https", Value: "example.com"}, Role: domain.RoleRef},
				},
				Problems: []string{"duplicate heading"},
			},
			Headings: []domain.Heading{
				{Line: 1, Level: 1, Text: "Alpha Overview"},
				{Line: 10, Level: 2, Text: "Quick Setup"},
			},
			Chunks: []domain.Chunk{
				{Start: 0, Length: 20, Text: "Alpha body content."},
			},
			Recipe: "v1",
		},
		{
			Note: domain.Note{
				FileStat: domain.FileStat{Path: "sub/beta.md", Size: 80, ModTime: getFixedModTime(), Hash: "h-beta"},
				Title:    "Beta Notes",
				ID:       "note-beta",
				Links: []domain.Link{
					{Target: domain.Address{Scheme: domain.SchemeName, Value: "alpha"}, Role: domain.RoleChild},
					{Target: domain.Address{Scheme: domain.SchemeNote, Value: "note-alpha"}, Role: domain.RoleRef},
				},
			},
			Headings: []domain.Heading{
				{Line: 1, Level: 1, Text: "Beta Section"},
			},
		},
		{
			Note: domain.Note{
				FileStat: domain.FileStat{Path: "a/dup.md", Size: 30, ModTime: getFixedModTime(), Hash: "h-dup1"},
				Title:    "Dup One",
				Type:     "concept",
			},
		},
		{
			Note: domain.Note{
				FileStat: domain.FileStat{Path: "b/dup.md", Size: 30, ModTime: getFixedModTime(), Hash: "h-dup2"},
				Title:    "Dup Two",
				Type:     "concept",
			},
		},
		{
			Note: domain.Note{
				FileStat:       domain.FileStat{Path: "broken.md", Size: 40, ModTime: getFixedModTime(), Hash: "h-broken"},
				Title:          "Broken FM",
				FrontmatterErr: "yaml: invalid syntax",
				Frontmatter:    map[string]any{"bad": math.NaN()},
			},
		},
	}
	if err := repo.Save(t.Context(), vaultOne, notes); err != nil {
		t.Fatal(err)
	}
	if err := repo.Save(t.Context(), vaultTwo, []domain.NoteChunks{
		{
			Note: domain.Note{
				FileStat: domain.FileStat{Path: "other.md", Size: 20, ModTime: getFixedModTime(), Hash: "h-other"},
				Title:    "Other Vault Note",
				ID:       "note-other-vault",
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
}

func newNote(path string) domain.Note {
	return domain.Note{
		FileStat: domain.FileStat{Path: path, Kind: domain.KindNote, Size: 10, ModTime: getFixedModTime()},
		Title:    path,
	}
}

func newTypedNote(path string, noteType domain.NoteType) domain.Note {
	n := newNote(path)
	n.Type = noteType
	return n
}

func newNoteWithFrontmatter(path string, values map[string]any) domain.Note {
	n := newNote(path)
	n.Frontmatter = values
	return n
}

func saveNotes(t *testing.T, repo *note.Repository, vault domain.VaultID, notes ...domain.Note) {
	t.Helper()
	chunks := make([]domain.NoteChunks, 0, len(notes))
	for _, n := range notes {
		chunks = append(chunks, domain.NoteChunks{Note: n})
	}
	if err := repo.Save(t.Context(), vault, chunks); err != nil {
		t.Fatal(err)
	}
}

func saveHeadings(t *testing.T, repo *note.Repository, path string, headings ...domain.Heading) {
	t.Helper()
	if err := repo.Save(t.Context(), vaultOne, []domain.NoteChunks{{Note: newNote(path), Headings: headings}}); err != nil {
		t.Fatal(err)
	}
}

func openSeededQueries(t *testing.T) map[string]*note.Queries {
	t.Helper()
	db := openNoteDB(t)
	seedVault(t, note.NewRepository(db))
	uncached := note.NewQueries(db)
	return map[string]*note.Queries{
		"without a cache": uncached,
		"with a cache":    uncached.WithCache(note.NewCache()),
	}
}

func openSeededQueryReads(t *testing.T) *note.QueryReads {
	t.Helper()
	db := openNoteDB(t)
	seedVault(t, note.NewRepository(db))
	return note.NewQueryReads(db)
}
