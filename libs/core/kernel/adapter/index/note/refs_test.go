package note_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/note"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestEmptyReferenceReadsReturnUsableMaps(t *testing.T) {
	t.Parallel()
	q := note.NewQueries(nil).WithCache(note.NewCache())
	ctx := t.Context()
	notes, err := q.GetNotes(ctx, vaultOne, nil)
	if err != nil || notes == nil || len(notes) != 0 {
		t.Errorf("GetNotes = %v, %v, want an empty map", notes, err)
	}
	types, err := q.GetTypes(ctx, vaultOne, nil)
	if err != nil || types == nil || len(types) != 0 {
		t.Errorf("GetTypes = %v, %v, want an empty map", types, err)
	}
	heads, err := q.GetHeads(ctx, vaultOne, nil)
	if err != nil || heads == nil || len(heads) != 0 {
		t.Errorf("GetHeads = %v, %v, want an empty map", heads, err)
	}
	headings, err := q.GetHeadings(ctx, vaultOne, nil)
	if err != nil || headings == nil || len(headings) != 0 {
		t.Errorf("GetHeadings = %v, %v, want an empty map", headings, err)
	}
}

func TestReferenceReadsOfUnknownVaultReturnEmptyResults(t *testing.T) {
	t.Parallel()
	q := note.NewQueries(openNoteDB(t)).WithCache(note.NewCache())
	ctx := t.Context()
	paths := []string{"alpha.md"}
	notes, err := q.GetNotes(ctx, unknownVault, paths)
	if err != nil || notes == nil || len(notes) != 0 {
		t.Errorf("GetNotes = %v, %v, want an empty map", notes, err)
	}
	types, err := q.GetTypes(ctx, unknownVault, paths)
	if err != nil || types == nil || len(types) != 0 {
		t.Errorf("GetTypes = %v, %v, want an empty map", types, err)
	}
	headings, err := q.GetHeadings(ctx, unknownVault, paths)
	if err != nil || headings == nil || len(headings) != 0 {
		t.Errorf("GetHeadings = %v, %v, want an empty map", headings, err)
	}
	opening, found, err := q.GetOpeningNote(ctx, unknownVault)
	if err != nil || found || opening != (domain.NoteRef{}) {
		t.Errorf("GetOpeningNote = %v, %v, %v, want no note", opening, found, err)
	}
}

func TestCachedReferencesIncludeAbsentPathsAndRemainLocalToTheVault(t *testing.T) {
	t.Parallel()
	db := openNoteDB(t)
	repo := note.NewRepository(db)
	seedVault(t, repo)
	saveNotes(t, repo, vaultTwo, newTypedNote("alpha.md", "concept"))
	cache := note.NewCache()
	q := note.NewQueries(db).WithCache(cache)
	ctx := t.Context()
	paths := []string{"alpha.md", "alpha.md", "missing.md"}
	for _, vault := range []domain.VaultID{vaultOne, vaultTwo} {
		if _, err := q.GetNotes(ctx, vault, paths); err != nil {
			t.Fatal(err)
		}
		if _, err := q.GetTypes(ctx, vault, paths); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	for _, example := range []struct {
		vault domain.VaultID
		ref   domain.NoteRef
		kind  domain.NoteType
	}{
		{vaultOne, domain.NoteRef{Path: "alpha.md", Title: "Alpha Guide", ID: "note-alpha"}, "article"},
		{vaultTwo, domain.NoteRef{Path: "alpha.md", Title: "alpha.md"}, "concept"},
	} {
		notes, err := q.GetNotes(ctx, example.vault, paths)
		if err != nil || !reflect.DeepEqual(notes, map[string]domain.NoteRef{"alpha.md": example.ref}) {
			t.Errorf("GetNotes(%s) = %v, %v", example.vault, notes, err)
		}
		types, err := q.GetTypes(ctx, example.vault, paths)
		if err != nil || !reflect.DeepEqual(types, map[string]domain.NoteType{"alpha.md": example.kind}) {
			t.Errorf("GetTypes(%s) = %v, %v", example.vault, types, err)
		}
	}
	cache.Invalidate()
	if _, err := q.GetNotes(ctx, vaultOne, paths); err == nil {
		t.Error("GetNotes used an invalidated cache")
	}
	if _, err := q.GetTypes(ctx, vaultOne, paths); err == nil {
		t.Error("GetTypes used an invalidated cache")
	}
}

func TestReferenceReadsReturnCancellationBeforeAndAfterVaultLookup(t *testing.T) {
	t.Parallel()
	db := openNoteDB(t)
	seedVault(t, note.NewRepository(db))
	q := note.NewQueries(db).WithCache(note.NewCache())
	paths := []string{"alpha.md"}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, stage := range []string{"cold", "vault row cached"} {
		if notes, err := q.GetNotes(ctx, vaultOne, paths); !errors.Is(err, context.Canceled) || notes != nil {
			t.Errorf("%s GetNotes = %v, %v", stage, notes, err)
		}
		if types, err := q.GetTypes(ctx, vaultOne, paths); !errors.Is(err, context.Canceled) || types != nil {
			t.Errorf("%s GetTypes = %v, %v", stage, types, err)
		}
		if heads, err := q.GetHeads(ctx, vaultOne, paths); !errors.Is(err, context.Canceled) || heads != nil {
			t.Errorf("%s GetHeads = %v, %v", stage, heads, err)
		}
		if _, err := q.GetNotes(t.Context(), vaultOne, []string{"other.md"}); err != nil {
			t.Fatalf("load vault row: %v", err)
		}
	}
	if _, err := q.GetHeadings(ctx, vaultOne, paths); !errors.Is(err, context.Canceled) {
		t.Errorf("GetHeadings returned %v", err)
	}
	if _, err := q.ListPathsOfType(ctx, vaultOne, "article"); !errors.Is(err, context.Canceled) {
		t.Errorf("ListPathsOfType returned %v", err)
	}
	if opening, found, err := q.GetOpeningNote(ctx, vaultOne); !errors.Is(err, context.Canceled) || found || opening != (domain.NoteRef{}) {
		t.Errorf("GetOpeningNote = %v, %v, %v", opening, found, err)
	}
}
