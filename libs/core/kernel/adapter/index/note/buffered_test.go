package note_test

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/note"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestBufferedNoteRepository_RecordsEachPathOnce(t *testing.T) {
	db := openNoteDB(t)
	buffered := &note.BufferedNoteRepository{NoteRepository: note.NewRepository(db)}
	buffered.StartRecording()

	n := domain.NoteChunks{Note: domain.Note{FileStat: domain.FileStat{Path: "a.md", Size: 10, ModTime: getFixedModTime()}}}
	if err := buffered.Save(t.Context(), vaultOne, []domain.NoteChunks{n, n}); err != nil {
		t.Fatal(err)
	}
	if err := buffered.Remove(t.Context(), vaultOne, []string{"a.md", "b.md"}); err != nil {
		t.Fatal(err)
	}
	got := buffered.StopRecording()
	if !slices.Equal(got, []string{"a.md", "b.md"}) {
		t.Fatalf("recorded paths = %v, want [a.md b.md]", got)
	}

	// Recording after StopRecording is ignored.
	buffered.Record("c.md")
	if got := buffered.StopRecording(); len(got) != 0 {
		t.Fatalf("expected no paths after stop, got %v", got)
	}
}
