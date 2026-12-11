package note_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/note"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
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

func TestCacheWithDataVersionReturnsErrorWhenVersionQueryFails(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "index.db")
	idx, err := index.Open(ctx, path, index.DisableSync())
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []domain.VaultID{vaultOne, vaultTwo} {
		if err := idx.Vaults().Register(ctx, v); err != nil {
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

func TestCacheWithDataVersionInvalidatesOnSecondSQLiteConnectionWrite(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "index.db")
	idx, err := index.Open(ctx, path, index.DisableSync())
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []domain.VaultID{vaultOne, vaultTwo} {
		if err := idx.Vaults().Register(ctx, v); err != nil {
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
				FileStat: domain.FileStat{Path: "alpha.md", Size: 10, ModTime: getFixedModTime(), Hash: "h1"},
				Title:    "First Title",
				Type:     "article",
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	cache := note.NewCache(note.WithDataVersion(versionDB))
	testsupport.CloseAfter(t, cache)
	queries := note.NewQueries(readDB).WithCache(cache)

	notes, err := queries.GetNotes(ctx, vaultOne, []string{"alpha.md"})
	if err != nil || notes["alpha.md"].Title != "First Title" {
		t.Fatalf("warm GetNotes = %+v, %v", notes, err)
	}

	if err := writerRepo.Save(ctx, vaultOne, []domain.NoteChunks{
		{
			Note: domain.Note{
				FileStat: domain.FileStat{Path: "alpha.md", Size: 20, ModTime: getFixedModTime(), Hash: "h2"},
				Title:    "Second Title",
				Type:     "concept",
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	notes, err = queries.GetNotes(ctx, vaultOne, []string{"alpha.md"})
	if err != nil {
		t.Fatalf("GetNotes after external write: %v", err)
	}
	if got := notes["alpha.md"].Title; got != "Second Title" {
		t.Errorf("GetNotes title = %q, want %q", got, "Second Title")
	}
}
