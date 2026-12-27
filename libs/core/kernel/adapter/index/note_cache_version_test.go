package index_test

import (
	"context"
	"path/filepath"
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
	return db.Notes().Repository().Save(ctx, vaultID, batch)
}

func TestNoteCacheInvalidatesAfterExternalConnectionWrites(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	vaultID := domain.VaultID("01VAULTCACHEVERSION0000000")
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

	if err := writerDB.Vaults().Repository().Register(ctx, vaultID); err != nil {
		t.Fatal(err)
	}
	if err := saveNoteRecords(ctx, writerDB, vaultID, []domain.Note{
		{
			FileStat: domain.FileStat{Path: "alpha.md", Kind: domain.KindNote, Size: 10, ModTime: modTime, Hash: "h1"},
			Title:    "Before",
			Type:     "article",
			ID:       "note-alpha",
		},
	}); err != nil {
		t.Fatal(err)
	}

	queries := readerDB.Notes().Queries()
	notes, err := queries.GetNotes(ctx, vaultID, []string{"alpha.md"})
	if err != nil || notes["alpha.md"].Title != "Before" {
		t.Fatalf("warm GetNotes = %+v, %v", notes, err)
	}

	if err := saveNoteRecords(ctx, writerDB, vaultID, []domain.Note{
		{
			FileStat: domain.FileStat{Path: "alpha.md", Kind: domain.KindNote, Size: 20, ModTime: modTime.Add(time.Minute), Hash: "h2"},
			Title:    "After",
			Type:     "concept",
			ID:       "note-alpha",
		},
	}); err != nil {
		t.Fatal(err)
	}

	notes, err = queries.GetNotes(ctx, vaultID, []string{"alpha.md"})
	if err != nil {
		t.Fatalf("GetNotes after external write: %v", err)
	}
	if got := notes["alpha.md"].Title; got != "After" {
		t.Errorf("GetNotes title = %q, want %q", got, "After")
	}
}
