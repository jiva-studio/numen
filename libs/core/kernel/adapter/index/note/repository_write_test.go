package note_test

import (
	"errors"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"modernc.org/sqlite"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/changefeed"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/note"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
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

func TestSaveRollsBackTheBatchWhenAWriteFails(t *testing.T) {
	t.Parallel()
	db := openNoteDB(t)
	ctx := t.Context()
	changes := &note.FrontmatterChanges{}
	var reports [][]string
	t.Cleanup(changes.Watch(vaultOne, func(paths []string) { reports = append(reports, paths) }))
	repo := note.NewRepository(db).SetFrontmatterChanges(changes)
	original := newNote("original.md")
	original.Links = []domain.Link{{Target: domain.Address{Scheme: domain.SchemeName, Value: "old"}, Role: domain.RoleRef}}
	saveNotes(t, repo, vaultOne, original)
	first := newNoteWithFrontmatter("first.md", map[string]any{"title": "new"})
	second := newNoteWithFrontmatter("original.md", map[string]any{"title": "updated"})
	second.Problems = []string{"problem"}
	second.Links = []domain.Link{{Target: domain.Address{Scheme: domain.SchemeName, Value: "new"}, Role: domain.RoleRef}}
	updated := domain.NoteChunks{
		Note:     second,
		Headings: []domain.Heading{{Line: 1, Level: 1, Text: "heading"}},
		Chunks:   []domain.Chunk{{Start: 0, Length: 5, Text: "hello"}},
	}
	for _, operation := range []string{
		"UPDATE ON sources", "UPDATE ON notes", "DELETE ON links", "INSERT ON chunks",
		"INSERT ON headings", "INSERT ON links", "INSERT ON problems",
		"INSERT ON file_changes WHEN NEW.event = 'note.frontmatterChanged' AND NEW.path = 'original.md'",
	} {
		if _, err := db.ExecContext(ctx, "CREATE TRIGGER reject_write BEFORE "+operation+" BEGIN SELECT RAISE(ABORT, 'write failed'); END"); err != nil {
			t.Fatal(err)
		}
		err := repo.Save(ctx, vaultOne, []domain.NoteChunks{{Note: first}, updated})
		if !errors.As(err, new(*sqlite.Error)) {
			t.Fatalf("%s: Save returned %v, want the SQLite failure", operation, err)
		}
		if _, err := db.ExecContext(ctx, "DROP TRIGGER reject_write"); err != nil {
			t.Fatal(err)
		}
		notes, err := note.NewQueries(db).GetNotes(ctx, vaultOne, []string{"first.md", "original.md"})
		if err != nil || len(notes) != 1 || notes["original.md"].Title != original.Title || len(reports) != 0 {
			t.Fatalf("%s: notes = %v, reports = %v, error = %v", operation, notes, reports, err)
		}
	}
}

func TestRemoveRollsBackEarlierPathsWhenDeletionFails(t *testing.T) {
	t.Parallel()
	db := openNoteDB(t)
	repo := note.NewRepository(db)
	saveNotes(t, repo, vaultOne, newNote("a.md"), newNote("b.md"))
	ctx := t.Context()
	if _, err := db.ExecContext(ctx, `CREATE TRIGGER reject_delete BEFORE DELETE ON sources
		WHEN OLD.path = 'b.md' BEGIN SELECT RAISE(ABORT, 'delete failed'); END`); err != nil {
		t.Fatal(err)
	}
	paths := []string{"a.md", "b.md"}
	if err := repo.Remove(ctx, vaultOne, paths); !errors.As(err, new(*sqlite.Error)) {
		t.Fatalf("Remove returned %v, want the SQLite failure", err)
	}
	notes, err := note.NewQueries(db).GetNotes(ctx, vaultOne, paths)
	if err != nil || len(notes) != 2 {
		t.Errorf("notes after failed removal = %v, %v", notes, err)
	}
}

func TestSaveKeepsBothFrontmatterErrors(t *testing.T) {
	t.Parallel()
	db := openNoteDB(t)
	n := newNoteWithFrontmatter("bad.md", map[string]any{"count": math.NaN()})
	n.FrontmatterErr = "parse error"
	saveNotes(t, note.NewRepository(db), vaultOne, n)
	problems, err := note.NewProblems(db).GetUnreadable(t.Context(), vaultOne)
	if err != nil || len(problems) != 1 || !strings.HasPrefix(problems[0].Detail, "parse error\nfrontmatter could not be stored:") {
		t.Errorf("unreadable notes = %v, %v", problems, err)
	}
}

func TestSaveRecordsIndexingWhenTheFileChanges(t *testing.T) {
	t.Parallel()
	db := openNoteDB(t)
	repo := note.NewRepository(db).SetChangeFeed(&changefeed.Changes{})
	feed := changefeed.NewFeed(db)
	ctx := t.Context()
	n := newNote("doc.md")
	n.FileStat.Hash = "first"
	saveNotes(t, repo, vaultOne, n)
	for _, update := range []string{"same", "size", "time", "hash"} {
		switch update {
		case "size":
			n.FileStat.Size++
		case "time":
			n.FileStat.ModTime = n.FileStat.ModTime.Add(time.Second)
		case "hash":
			n.FileStat.Hash = "second"
		}
		before, err := feed.GetHead(ctx, vaultOne)
		if err != nil {
			t.Fatal(err)
		}
		saveNotes(t, repo, vaultOne, n)
		after, err := feed.GetHead(ctx, vaultOne)
		if err != nil {
			t.Fatal(err)
		}
		events, err := feed.ListFileChanges(ctx, vaultOne, []string{manifest.EventFileIndexed}, before.Cursor.Seq, after.Cursor.Seq, 10)
		want := 1
		if update == "same" {
			want = 0
		}
		if err != nil || len(events) != want {
			t.Errorf("%s: indexed events = %v, %v", update, events, err)
		}
	}
}
