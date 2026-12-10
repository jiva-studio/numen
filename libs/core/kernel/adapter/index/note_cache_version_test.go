package index_test

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func saveNoteRecords(ctx context.Context, db *index.DB, vaultID domain.VaultID, notes []domain.Note) error {
	batch := make([]domain.NoteChunks, len(notes))
	for i, n := range notes {
		batch[i] = domain.NoteChunks{Note: n}
	}
	return db.Notes().Save(ctx, vaultID, batch)
}

func openSharedIndexPair(t *testing.T, vaultID domain.VaultID) (*index.DB, *index.DB, time.Time) {
	t.Helper()
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "index.db")
	modTime := time.Date(2026, 4, 1, 10, 0, 0, 0, time.UTC)

	readerDB, err := index.Open(ctx, path, index.DisableSync())
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, readerDB)

	writerDB, err := index.Open(ctx, path, index.DisableSync())
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, writerDB)

	if err := writerDB.Vaults().Register(ctx, vaultID); err != nil {
		t.Fatal(err)
	}
	if err := saveNoteRecords(ctx, writerDB, vaultID, []domain.Note{
		{
			FileStat:    domain.FileStat{Path: "alpha.md", Kind: domain.KindNote, Size: 10, ModTime: modTime, Hash: "h1"},
			Title:       "Before",
			Type:        "article",
			ID:          "note-alpha",
			Frontmatter: map[string]any{"status": "draft"},
			Links: []domain.Link{
				{Target: domain.Address{Scheme: domain.SchemeName, Value: "beta"}, Role: domain.RoleRef},
			},
		},
		{
			FileStat: domain.FileStat{Path: "beta.md", Kind: domain.KindNote, Size: 10, ModTime: modTime, Hash: "h2"},
			Title:    "Beta",
			Type:     domain.TypeNote,
			ID:       "note-beta",
		},
	}); err != nil {
		t.Fatal(err)
	}
	return readerDB, writerDB, modTime
}

func writeExternalUpdate(t *testing.T, writerDB *index.DB, vaultID domain.VaultID, modTime time.Time) {
	t.Helper()
	if err := saveNoteRecords(t.Context(), writerDB, vaultID, []domain.Note{
		{
			FileStat:    domain.FileStat{Path: "alpha.md", Kind: domain.KindNote, Size: 20, ModTime: modTime.Add(time.Minute), Hash: "h3"},
			Title:       "After",
			Type:        "concept",
			ID:          "note-alpha",
			Frontmatter: map[string]any{"status": "published"},
			Links: []domain.Link{
				{Target: domain.Address{Scheme: domain.SchemeName, Value: "gamma"}, Role: domain.RoleRef},
			},
		},
		{
			FileStat: domain.FileStat{Path: "gamma.md", Kind: domain.KindNote, Size: 10, ModTime: modTime.Add(time.Minute), Hash: "h4"},
			Title:    "Gamma",
			Type:     domain.TypeNote,
			ID:       "note-gamma",
		},
	}); err != nil {
		t.Fatal(err)
	}
}

func TestNoteCacheInvalidatesAfterExternalConnectionWrites(t *testing.T) {
	vaultID := domain.VaultID("01VAULTCACHEVERSION0000000")

	t.Run("GetNotes", func(t *testing.T) {
		ctx := t.Context()
		readerDB, writerDB, modTime := openSharedIndexPair(t, vaultID)
		queries := readerDB.NoteQueries()

		notes, err := queries.GetNotes(ctx, vaultID, []string{"alpha.md"})
		if err != nil || notes["alpha.md"].Title != "Before" {
			t.Fatalf("warm GetNotes = %+v, %v", notes, err)
		}
		writeExternalUpdate(t, writerDB, vaultID, modTime)

		notes, err = queries.GetNotes(ctx, vaultID, []string{"alpha.md"})
		if err != nil {
			t.Fatalf("GetNotes after external write: %v", err)
		}
		if got := notes["alpha.md"].Title; got != "After" {
			t.Errorf("GetNotes title = %q, want %q", got, "After")
		}
	})

	t.Run("GetTypes", func(t *testing.T) {
		ctx := t.Context()
		readerDB, writerDB, modTime := openSharedIndexPair(t, vaultID)
		queries := readerDB.NoteQueries()

		types, err := queries.GetTypes(ctx, vaultID, []string{"alpha.md"})
		if err != nil || types["alpha.md"] != "article" {
			t.Fatalf("warm GetTypes = %+v, %v", types, err)
		}
		writeExternalUpdate(t, writerDB, vaultID, modTime)

		types, err = queries.GetTypes(ctx, vaultID, []string{"alpha.md"})
		if err != nil {
			t.Fatalf("GetTypes after external write: %v", err)
		}
		if got := types["alpha.md"]; got != "concept" {
			t.Errorf("GetTypes type = %q, want %q", got, "concept")
		}
	})

	t.Run("GetHeads", func(t *testing.T) {
		ctx := t.Context()
		readerDB, writerDB, modTime := openSharedIndexPair(t, vaultID)
		queries := readerDB.NoteQueries()

		heads, err := queries.GetHeads(ctx, vaultID, []string{"alpha.md"})
		if err != nil || heads["alpha.md"].Values["status"] != "draft" {
			t.Fatalf("warm GetHeads = %+v, %v", heads, err)
		}
		writeExternalUpdate(t, writerDB, vaultID, modTime)

		heads, err = queries.GetHeads(ctx, vaultID, []string{"alpha.md"})
		if err != nil {
			t.Fatalf("GetHeads after external write: %v", err)
		}
		if got := heads["alpha.md"].Values["status"]; got != "published" {
			t.Errorf("GetHeads status = %v, want %q", got, "published")
		}
	})

	t.Run("ListLinksOf", func(t *testing.T) {
		ctx := t.Context()
		readerDB, writerDB, modTime := openSharedIndexPair(t, vaultID)
		queryReads := readerDB.NoteQueryReads()

		links, err := queryReads.ListLinksOf(ctx, vaultID, []string{"alpha.md"})
		if err != nil || len(links["alpha.md"]) != 1 || links["alpha.md"][0].To != "beta.md" {
			t.Fatalf("warm ListLinksOf = %+v, %v", links, err)
		}
		writeExternalUpdate(t, writerDB, vaultID, modTime)

		links, err = queryReads.ListLinksOf(ctx, vaultID, []string{"alpha.md"})
		if err != nil {
			t.Fatalf("ListLinksOf after external write: %v", err)
		}
		if len(links["alpha.md"]) != 1 || links["alpha.md"][0].To != "gamma.md" {
			t.Errorf("ListLinksOf = %+v, want single link to gamma.md", links["alpha.md"])
		}
	})

	t.Run("ListBacklinksOf", func(t *testing.T) {
		ctx := t.Context()
		readerDB, writerDB, modTime := openSharedIndexPair(t, vaultID)
		queryReads := readerDB.NoteQueryReads()

		backlinks, err := queryReads.ListBacklinksOf(ctx, vaultID, []string{"beta.md"})
		if err != nil || len(backlinks["beta.md"]) != 1 || backlinks["beta.md"][0].From != "alpha.md" {
			t.Fatalf("warm ListBacklinksOf = %+v, %v", backlinks, err)
		}
		writeExternalUpdate(t, writerDB, vaultID, modTime)

		backlinks, err = queryReads.ListBacklinksOf(ctx, vaultID, []string{"beta.md", "gamma.md"})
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
		readerDB, writerDB, modTime := openSharedIndexPair(t, vaultID)
		queries := readerDB.NoteQueries()

		resolved, err := queries.ResolveLinks(ctx, vaultID, "alpha.md", []string{"gamma"})
		if err != nil || len(resolved) != 0 {
			t.Fatalf("warm ResolveLinks = %+v, %v", resolved, err)
		}
		writeExternalUpdate(t, writerDB, vaultID, modTime)

		resolved, err = queries.ResolveLinks(ctx, vaultID, "alpha.md", []string{"gamma"})
		if err != nil {
			t.Fatalf("ResolveLinks after external write: %v", err)
		}
		if got := resolved["gamma"].To; got != "gamma.md" {
			t.Errorf("ResolveLinks(gamma) = %q, want %q", got, "gamma.md")
		}
	})
}

func TestNoteCacheHandlesConcurrentReadsDuringExternalWrites(t *testing.T) {
	ctx := t.Context()
	vaultID := domain.VaultID("01VAULTCACHERACE0000000000")
	readerDB, writerDB, modTime := openSharedIndexPair(t, vaultID)

	queries := readerDB.NoteQueries()
	const iterations = 15
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range iterations {
				if _, readErr := queries.GetNotes(ctx, vaultID, []string{"alpha.md"}); readErr != nil {
					t.Error(readErr)
					return
				}
			}
		})
	}
	for i := 1; i <= iterations; i++ {
		if err := saveNoteRecords(ctx, writerDB, vaultID, []domain.Note{
			{
				FileStat: domain.FileStat{Path: "alpha.md", Kind: domain.KindNote, Size: int64(10 + i), ModTime: modTime.Add(time.Duration(i) * time.Second), Hash: "h"},
				Title:    "Final",
				Type:     domain.TypeNote,
			},
		}); err != nil {
			t.Fatal(err)
		}
	}
	wg.Wait()

	notes, err := queries.GetNotes(ctx, vaultID, []string{"alpha.md"})
	if err != nil {
		t.Fatal(err)
	}
	if got := notes["alpha.md"].Title; got != "Final" {
		t.Errorf("GetNotes title after concurrent writes = %q, want %q", got, "Final")
	}
}
