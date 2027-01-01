package note_test

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/note"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestCacheWithDataVersionNilOptionsAreSafe(t *testing.T) {
	db := openNoteDB(t)
	seedVault(t, note.NewRepository(db))

	cache := note.NewCache(nil, note.WithDataVersion(nil))
	queries := note.NewQueries(db).WithCache(cache)

	notes, err := queries.GetNotes(t.Context(), vaultOne, []string{"alpha.md"})
	if err != nil || notes["alpha.md"].Title != "Alpha Guide" {
		t.Fatalf("GetNotes = %+v, %v", notes, err)
	}
}

func TestGraphCacheServesRepeatedReadsAndSkipsUnknownVaults(t *testing.T) {
	t.Parallel()
	db := openNoteDB(t)
	seedVault(t, note.NewRepository(db))
	cache := note.NewCache()
	reads := note.NewQueryReads(db).WithCache(cache)
	queries := note.NewQueries(db).WithCache(cache)
	ctx := t.Context()
	paths := []string{"alpha.md", "missing.md"}
	links, err := reads.ListLinksOf(ctx, unknownVault, paths)
	if err != nil || len(links) != 0 {
		t.Fatalf("unknown vault = %v, %v", links, err)
	}
	links, err = reads.ListLinksOf(ctx, vaultOne, paths)
	if err != nil || len(links["alpha.md"]) == 0 {
		t.Fatalf("first read = %v, %v", links, err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	links, err = reads.ListLinksOf(ctx, vaultOne, paths)
	if err != nil || len(links["alpha.md"]) == 0 {
		t.Errorf("cached links = %v, %v", links, err)
	}
	notes, err := queries.GetNotes(ctx, vaultOne, paths)
	if err != nil || len(notes) != 1 || notes["alpha.md"].ID != "note-alpha" {
		t.Errorf("cached notes = %v, %v", notes, err)
	}
	heads, err := queries.GetHeads(ctx, vaultOne, paths)
	if err != nil || len(heads) != 1 || heads["alpha.md"].Values["count"] != 42 {
		t.Errorf("cached heads = %v, %v", heads, err)
	}
	if _, err := reads.ListLinksOf(ctx, unknownVault, paths); err == nil {
		t.Error("an unknown vault was cached as a loaded graph")
	}
}

func TestCacheWithDataVersionReturnsErrorWhenVersionQueryFails(t *testing.T) {
	ctx := t.Context()
	path := indexfile.GetPath(t)
	idx, err := index.Open(ctx, path, index.DisableSync())
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []domain.VaultID{vaultOne, vaultTwo} {
		if err := idx.Vaults().Repository().Register(ctx, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := idx.Close(); err != nil {
		t.Fatal(err)
	}

	dsn := path + "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"
	readDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, readDB)
	seedVault(t, note.NewRepository(readDB))

	versionDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	versionDB.SetMaxOpenConns(1)
	versionDB.SetMaxIdleConns(1)

	cache := note.NewCache(note.WithDataVersion(versionDB))
	testsupport.CloseAfter(t, cache)
	queries := note.NewQueries(readDB).WithCache(cache)

	if notes, err := queries.GetNotes(ctx, vaultOne, []string{"alpha.md"}); err != nil || notes["alpha.md"].Title != "Alpha Guide" {
		t.Fatalf("warm GetNotes = %+v, %v", notes, err)
	}

	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := queries.GetNotes(canceled, vaultOne, []string{"alpha.md"}); !errors.Is(err, context.Canceled) {
		t.Errorf("GetNotes with canceled context returned %v, want context.Canceled", err)
	}

	if err := cache.Close(); err != nil {
		t.Fatal(err)
	}
	if err := versionDB.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := queries.GetNotes(ctx, vaultOne, []string{"alpha.md"}); err == nil {
		t.Error("GetNotes after closing cache and version DB returned nil, want error")
	}
}

func openVersionedCachePair(t *testing.T) (*note.Queries, *note.QueryReads, *note.Repository) {
	t.Helper()
	ctx := t.Context()
	path := indexfile.GetPath(t)
	idx, err := index.Open(ctx, path, index.DisableSync())
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []domain.VaultID{vaultOne, vaultTwo} {
		if err := idx.Vaults().Repository().Register(ctx, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := idx.Close(); err != nil {
		t.Fatal(err)
	}

	dsn := path + "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"
	readDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, readDB)

	versionDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	versionDB.SetMaxOpenConns(1)
	versionDB.SetMaxIdleConns(1)
	testsupport.CloseAfter(t, versionDB)

	writerDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, writerDB)

	writerRepo := note.NewRepository(writerDB)
	if err := writerRepo.Save(ctx, vaultOne, []domain.NoteChunks{
		{
			Note: domain.Note{
				FileStat:    domain.FileStat{Path: "alpha.md", Kind: domain.KindNote, Size: 10, ModTime: getFixedModTime(), Hash: "h1"},
				Title:       "First Title",
				Type:        "article",
				ID:          "note-alpha",
				Frontmatter: map[string]any{"status": "draft"},
				Links: []domain.Link{
					{Target: domain.Address{Scheme: domain.SchemeName, Value: "beta"}, Role: domain.RoleRef},
				},
			},
		},
		{
			Note: domain.Note{
				FileStat: domain.FileStat{Path: "beta.md", Kind: domain.KindNote, Size: 10, ModTime: getFixedModTime(), Hash: "h2"},
				Title:    "Beta",
				Type:     domain.TypeNote,
				ID:       "note-beta",
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	cache := note.NewCache(note.WithDataVersion(versionDB))
	testsupport.CloseAfter(t, cache)
	return note.NewQueries(readDB).WithCache(cache), note.NewQueryReads(readDB).WithCache(cache), writerRepo
}

func saveExternalNoteUpdate(t *testing.T, writerRepo *note.Repository) {
	t.Helper()
	if err := writerRepo.Save(t.Context(), vaultOne, []domain.NoteChunks{
		{
			Note: domain.Note{
				FileStat:    domain.FileStat{Path: "alpha.md", Kind: domain.KindNote, Size: 20, ModTime: getFixedModTime().Add(time.Minute), Hash: "h3"},
				Title:       "Second Title",
				Type:        "concept",
				ID:          "note-alpha",
				Frontmatter: map[string]any{"status": "published"},
				Links: []domain.Link{
					{Target: domain.Address{Scheme: domain.SchemeName, Value: "gamma"}, Role: domain.RoleRef},
				},
			},
		},
		{
			Note: domain.Note{
				FileStat: domain.FileStat{Path: "gamma.md", Kind: domain.KindNote, Size: 10, ModTime: getFixedModTime().Add(time.Minute), Hash: "h4"},
				Title:    "Gamma",
				Type:     domain.TypeNote,
				ID:       "note-gamma",
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
}

func TestCacheWithDataVersionInvalidatesOnSecondSQLiteConnectionWrite(t *testing.T) {
	t.Run("GetNotes", func(t *testing.T) {
		ctx := t.Context()
		queries, _, writerRepo := openVersionedCachePair(t)

		notes, err := queries.GetNotes(ctx, vaultOne, []string{"alpha.md"})
		if err != nil || notes["alpha.md"].Title != "First Title" {
			t.Fatalf("warm GetNotes = %+v, %v", notes, err)
		}
		saveExternalNoteUpdate(t, writerRepo)

		notes, err = queries.GetNotes(ctx, vaultOne, []string{"alpha.md"})
		if err != nil {
			t.Fatalf("GetNotes after external write: %v", err)
		}
		if got := notes["alpha.md"].Title; got != "Second Title" {
			t.Errorf("GetNotes title = %q, want %q", got, "Second Title")
		}
	})

	t.Run("GetTypes", func(t *testing.T) {
		ctx := t.Context()
		queries, _, writerRepo := openVersionedCachePair(t)

		types, err := queries.GetTypes(ctx, vaultOne, []string{"alpha.md"})
		if err != nil || types["alpha.md"] != "article" {
			t.Fatalf("warm GetTypes = %+v, %v", types, err)
		}
		saveExternalNoteUpdate(t, writerRepo)

		types, err = queries.GetTypes(ctx, vaultOne, []string{"alpha.md"})
		if err != nil {
			t.Fatalf("GetTypes after external write: %v", err)
		}
		if got := types["alpha.md"]; got != "concept" {
			t.Errorf("GetTypes type = %q, want %q", got, "concept")
		}
	})

	t.Run("GetHeads", func(t *testing.T) {
		ctx := t.Context()
		queries, _, writerRepo := openVersionedCachePair(t)

		heads, err := queries.GetHeads(ctx, vaultOne, []string{"alpha.md"})
		if err != nil || heads["alpha.md"].Values["status"] != "draft" {
			t.Fatalf("warm GetHeads = %+v, %v", heads, err)
		}
		saveExternalNoteUpdate(t, writerRepo)

		heads, err = queries.GetHeads(ctx, vaultOne, []string{"alpha.md"})
		if err != nil {
			t.Fatalf("GetHeads after external write: %v", err)
		}
		if got := heads["alpha.md"].Values["status"]; got != "published" {
			t.Errorf("GetHeads status = %v, want %q", got, "published")
		}
	})

	t.Run("ListLinksOf", func(t *testing.T) {
		ctx := t.Context()
		_, queryReads, writerRepo := openVersionedCachePair(t)

		links, err := queryReads.ListLinksOf(ctx, vaultOne, []string{"alpha.md"})
		if err != nil || len(links["alpha.md"]) != 1 || links["alpha.md"][0].To != "beta.md" {
			t.Fatalf("warm ListLinksOf = %+v, %v", links, err)
		}
		saveExternalNoteUpdate(t, writerRepo)

		links, err = queryReads.ListLinksOf(ctx, vaultOne, []string{"alpha.md"})
		if err != nil {
			t.Fatalf("ListLinksOf after external write: %v", err)
		}
		if len(links["alpha.md"]) != 1 || links["alpha.md"][0].To != "gamma.md" {
			t.Errorf("ListLinksOf = %+v, want single link to gamma.md", links["alpha.md"])
		}
	})

	t.Run("ListBacklinksOf", func(t *testing.T) {
		ctx := t.Context()
		_, queryReads, writerRepo := openVersionedCachePair(t)

		backlinks, err := queryReads.ListBacklinksOf(ctx, vaultOne, []string{"beta.md"})
		if err != nil || len(backlinks["beta.md"]) != 1 || backlinks["beta.md"][0].From != "alpha.md" {
			t.Fatalf("warm ListBacklinksOf = %+v, %v", backlinks, err)
		}
		saveExternalNoteUpdate(t, writerRepo)

		backlinks, err = queryReads.ListBacklinksOf(ctx, vaultOne, []string{"beta.md", "gamma.md"})
		if err != nil {
			t.Fatalf("ListBacklinksOf after external write: %v", err)
		}
		if len(backlinks["beta.md"]) != 0 {
			t.Errorf("ListBacklinksOf(beta.md) = %+v, want empty", backlinks["beta.md"])
		}
		if len(backlinks["gamma.md"]) != 1 || backlinks["gamma.md"][0].From != "alpha.md" {
			t.Errorf("ListBacklinksOf(gamma.md) = %+v, want backlink from alpha.md", backlinks["gamma.md"])
		}
	})

	t.Run("ResolveLinks", func(t *testing.T) {
		ctx := t.Context()
		queries, _, writerRepo := openVersionedCachePair(t)

		resolved, err := queries.ResolveLinks(ctx, vaultOne, "alpha.md", []string{"gamma"})
		if err != nil || len(resolved) != 0 {
			t.Fatalf("warm ResolveLinks = %+v, %v", resolved, err)
		}
		saveExternalNoteUpdate(t, writerRepo)

		resolved, err = queries.ResolveLinks(ctx, vaultOne, "alpha.md", []string{"gamma"})
		if err != nil {
			t.Fatalf("ResolveLinks after external write: %v", err)
		}
		if got := resolved["gamma"].To; got != "gamma.md" {
			t.Errorf("ResolveLinks(gamma) = %q, want %q", got, "gamma.md")
		}
	})
}

func TestCacheWithDataVersionHandlesConcurrentReadsDuringExternalWrites(t *testing.T) {
	ctx := t.Context()
	queries, _, writerRepo := openVersionedCachePair(t)

	const iterations = 15
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range iterations {
				if _, readErr := queries.GetNotes(ctx, vaultOne, []string{"alpha.md"}); readErr != nil {
					t.Error(readErr)
					return
				}
			}
		})
	}
	for i := 1; i <= iterations; i++ {
		if err := writerRepo.Save(ctx, vaultOne, []domain.NoteChunks{
			{
				Note: domain.Note{
					FileStat: domain.FileStat{Path: "alpha.md", Kind: domain.KindNote, Size: int64(10 + i), ModTime: getFixedModTime().Add(time.Duration(i) * time.Second), Hash: "h"},
					Title:    "Final",
					Type:     domain.TypeNote,
				},
			},
		}); err != nil {
			t.Fatal(err)
		}
	}
	wg.Wait()

	notes, err := queries.GetNotes(ctx, vaultOne, []string{"alpha.md"})
	if err != nil {
		t.Fatal(err)
	}
	if got := notes["alpha.md"].Title; got != "Final" {
		t.Errorf("GetNotes title after concurrent writes = %q, want %q", got, "Final")
	}
}
