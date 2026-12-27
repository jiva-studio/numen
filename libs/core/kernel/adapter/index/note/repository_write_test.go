package note_test

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/changefeed"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/note"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func watchFrontmatter(t *testing.T, vault domain.VaultID) (repo *note.Repository, reports *[][]string, stop func()) {
	t.Helper()
	changes := &note.FrontmatterChanges{}
	reports = &[][]string{}
	stop = changes.Watch(vault, func(paths []string) { *reports = append(*reports, paths) })
	return note.NewRepository(openNoteDB(t)).SetFrontmatterChanges(changes), reports, stop
}

func TestRepository_RejectsWritesToAnUnknownVault(t *testing.T) {
	repo := note.NewRepository(openNoteDB(t))
	if err := repo.Save(t.Context(), unknownVault, []domain.NoteChunks{{Note: newNote("x.md")}}); err == nil {
		t.Error("expected error saving into unknown vault")
	}
	if err := repo.Remove(t.Context(), unknownVault, []string{"x.md"}); err == nil {
		t.Error("expected error removing from unknown vault")
	}
}

func TestRepository_ReportsEachWriteToTheChangeFeed(t *testing.T) {
	var feed changefeed.Changes
	reported := 0
	t.Cleanup(feed.Watch(vaultOne, func() { reported++ }))
	repo := note.NewRepository(openNoteDB(t)).SetChangeFeed(&feed)

	for _, step := range []struct {
		name  string
		write func() error
		want  int
	}{
		{"an empty save", func() error { return repo.Save(t.Context(), vaultOne, nil) }, 0},
		{"an empty removal", func() error { return repo.Remove(t.Context(), vaultOne, nil) }, 0},
		{"a save", func() error { return repo.Save(t.Context(), vaultOne, []domain.NoteChunks{{Note: newNote("doc.md")}}) }, 1},
		{"a second save", func() error { return repo.Save(t.Context(), vaultOne, []domain.NoteChunks{{Note: newNote("doc.md")}}) }, 2},
		{"a removal", func() error { return repo.Remove(t.Context(), vaultOne, []string{"doc.md", "missing.md"}) }, 3},
	} {
		if err := step.write(); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		if reported != step.want {
			t.Fatalf("after %s the feed reported %d times, want %d", step.name, reported, step.want)
		}
	}
}

func TestSave_ReportsChangedFrontmatter(t *testing.T) {
	repo, reports, stop := watchFrontmatter(t, vaultOne)
	river := newNoteWithFrontmatter("river.md", map[string]any{"tags": []any{"water"}})
	saveNotes(t, repo, vaultOne, river)

	river.Title = "The river flows into the sea"
	saveNotes(t, repo, vaultOne, river)
	saveNotes(t, repo, vaultOne, newNoteWithFrontmatter("river.md", map[string]any{"tags": []any{"water", "delta"}}))
	saveNotes(t, repo, vaultOne, newNoteWithFrontmatter("lake.md", map[string]any{"tags": "still"}))
	saveNotes(t, repo, vaultOne, newNote("plain.md"))
	saveNotes(t, repo, vaultTwo, newNoteWithFrontmatter("other.md", map[string]any{"tags": "other"}))

	want := [][]string{{"river.md"}, {"river.md"}, {"lake.md"}}
	if !slices.EqualFunc(*reports, want, slices.Equal) {
		t.Errorf("reported %v, want %v", *reports, want)
	}

	stop()
	saveNotes(t, repo, vaultOne, newNoteWithFrontmatter("sea.md", map[string]any{"tags": "salt"}))
	if len(*reports) != len(want) {
		t.Errorf("reported %v after the watch ended", *reports)
	}
}

func TestRemove_ReportsOnlyNotesWithFrontmatter(t *testing.T) {
	repo, reports, _ := watchFrontmatter(t, vaultOne)
	saveNotes(t, repo, vaultOne, newNoteWithFrontmatter("river.md", map[string]any{"tags": "water"}), newNote("plain.md"))
	*reports = nil

	if err := repo.Remove(t.Context(), vaultOne, []string{"river.md", "plain.md", "missing.md"}); err != nil {
		t.Fatal(err)
	}

	if want := [][]string{{"river.md"}}; !slices.EqualFunc(*reports, want, slices.Equal) {
		t.Errorf("reported %v, want %v", *reports, want)
	}
}
