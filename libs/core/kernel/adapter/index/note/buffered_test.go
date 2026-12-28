package note_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/note"
	"github.com/jiva-studio/numen/libs/core/kernel/port/noteport"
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

// failingRepository is a note repository whose writes return err.
type failingRepository struct {
	noteport.NoteRepository
	err error
}

func (r failingRepository) Save(context.Context, domain.VaultID, []domain.NoteChunks) error {
	return r.err
}

func (r failingRepository) Remove(context.Context, domain.VaultID, []string) error {
	return r.err
}

func createNotesAt(paths ...string) []domain.NoteChunks {
	var notes []domain.NoteChunks
	for _, path := range paths {
		notes = append(notes, domain.NoteChunks{Note: domain.Note{FileStat: domain.FileStat{Path: path}}})
	}
	return notes
}

func TestBufferedNoteRepository_RecordsPathsOnceInOrder(t *testing.T) {
	t.Parallel()
	buffered := &note.BufferedNoteRepository{NoteRepository: failingRepository{}}
	buffered.StartRecording()

	if err := buffered.Save(t.Context(), "v", createNotesAt("b.md", "a.md")); err != nil {
		t.Fatal(err)
	}
	if err := buffered.Remove(t.Context(), "v", []string{"a.md", "c.md", "d.md"}); err != nil {
		t.Fatal(err)
	}
	if err := buffered.Save(t.Context(), "v", createNotesAt("c.md", "b.md")); err != nil {
		t.Fatal(err)
	}

	want := []string{"b.md", "a.md", "c.md", "d.md"}
	if got := buffered.StopRecording(); !slices.Equal(got, want) {
		t.Errorf("held %v, want %v", got, want)
	}
	if got := buffered.StopRecording(); len(got) != 0 {
		t.Errorf("held %v after they were taken", got)
	}
}

func TestBufferedNoteRepository_ReturnsWriteError(t *testing.T) {
	t.Parallel()
	broken := errors.New("the index is full")
	buffered := &note.BufferedNoteRepository{NoteRepository: failingRepository{err: broken}}

	if err := buffered.Save(t.Context(), "v", createNotesAt("a.md")); !errors.Is(err, broken) {
		t.Errorf("a save was answered %v", err)
	}
	if err := buffered.Remove(t.Context(), "v", []string{"a.md"}); !errors.Is(err, broken) {
		t.Errorf("a removal was answered %v", err)
	}
}

func TestBufferedNoteRepository_StopsRecordingAfterStop(t *testing.T) {
	t.Parallel()
	buffered := &note.BufferedNoteRepository{NoteRepository: failingRepository{}}
	buffered.StartRecording()
	if err := buffered.Save(t.Context(), "v", createNotesAt("a.md")); err != nil {
		t.Fatal(err)
	}
	if got := buffered.StopRecording(); !slices.Equal(got, []string{"a.md"}) {
		t.Fatalf("held %v", got)
	}

	if err := buffered.Save(t.Context(), "v", createNotesAt("late.md")); err != nil {
		t.Fatal(err)
	}
	if got := buffered.StopRecording(); len(got) != 0 {
		t.Errorf("held %v, written after the walk was over", got)
	}

	buffered.StartRecording()
	if err := buffered.Save(t.Context(), "v", createNotesAt("next.md")); err != nil {
		t.Fatal(err)
	}
	if got := buffered.StopRecording(); !slices.Equal(got, []string{"next.md"}) {
		t.Errorf("the next walk held %v", got)
	}
}
