package notes_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/usecase/notes"
)

func TestList(t *testing.T) {
	errList := errors.New("list failed")
	errRefs := errors.New("refs failed")

	t.Run("validates limit and offset bounds", func(t *testing.T) {
		uc := notes.NewFinder(&stubFileReader{}, &stubNoteLookup{})
		if _, err := uc.List(t.Context(), "", -1, 0); err == nil {
			t.Fatal("expected error for negative limit")
		}
		if _, err := uc.List(t.Context(), "", 501, 0); err == nil {
			t.Fatal("expected error for limit above maximum")
		}
		if _, err := uc.List(t.Context(), "", 10, -1); err == nil {
			t.Fatal("expected error for negative offset")
		}
	})

	t.Run("propagates ListPathsOfType and GetNotes errors", func(t *testing.T) {
		lookupListErr := &stubNoteLookup{
			listPathsOfTypeFn: func(_ context.Context, _ domain.NoteType) ([]string, error) {
				return nil, errList
			},
		}
		uc := notes.NewFinder(&stubFileReader{}, lookupListErr)
		if _, err := uc.List(t.Context(), "", 0, 0); !errors.Is(err, errList) {
			t.Fatalf("got error %v, want %v", err, errList)
		}

		lookupRefsErr := &stubNoteLookup{
			listPathsOfTypeFn: func(_ context.Context, _ domain.NoteType) ([]string, error) {
				return []string{"notes/a.md"}, nil
			},
			getNotesFn: func(_ context.Context, _ []string) (map[string]domain.NoteRef, error) {
				return nil, errRefs
			},
		}
		ucRefs := notes.NewFinder(&stubFileReader{}, lookupRefsErr)
		if _, err := ucRefs.List(t.Context(), "", 0, 0); !errors.Is(err, errRefs) {
			t.Fatalf("got error %v, want %v", err, errRefs)
		}
	})

	t.Run("filters by normalized folder, sorts, and paginates", func(t *testing.T) {
		lookup := &stubNoteLookup{
			listPathsOfTypeFn: func(_ context.Context, _ domain.NoteType) ([]string, error) {
				return []string{
					"cafe\u0301/c.md",
					"other/x.md",
					"caf\u00e9/a.md",
					"caf\u00e9/b.md",
				}, nil
			},
			getNotesFn: func(_ context.Context, paths []string) (map[string]domain.NoteRef, error) {
				out := make(map[string]domain.NoteRef, len(paths))
				for _, p := range paths {
					out[p] = domain.NoteRef{Title: "Title " + p}
				}
				return out, nil
			},
		}
		uc := notes.NewFinder(&stubFileReader{}, lookup)

		page1, err := uc.List(t.Context(), "caf\u00e9", 2, 0)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if page1.Total != 3 || page1.NextOffset != 2 || len(page1.Notes) != 2 {
			t.Fatalf("unexpected page1: %+v", page1)
		}
		if page1.Notes[0].Path != "cafe\u0301/c.md" && page1.Notes[0].Path != "caf\u00e9/a.md" {
			t.Fatalf("unexpected first note: %+v", page1.Notes[0])
		}

		page2, err := uc.List(t.Context(), "caf\u00e9", 2, 2)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if page2.Total != 3 || page2.NextOffset != 0 || len(page2.Notes) != 1 {
			t.Fatalf("unexpected page2: %+v", page2)
		}
	})
}

func TestListReturnsAHundredNotesWithoutALimitAndUpToFiveHundredWithOne(t *testing.T) {
	stored := map[string]string{}
	for i := range 501 {
		stored[fmt.Sprintf("Shells/%03d.md", i)] = "A shell.\n"
	}
	vault := testsupport.NewVault(stored)
	for limit, want := range map[int]int{0: 100, 500: 500} {
		page, err := notes.NewFinder(vault, vault).List(t.Context(), "", limit, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Notes) != want || page.NextOffset != want || page.Total != 501 {
			t.Errorf("List with the limit %d gave %d of %d notes and the next offset %d, want %d of 501",
				limit, len(page.Notes), page.Total, page.NextOffset, want)
		}
	}
}

func TestListTitlesReadsFiftyPathsAtOnce(t *testing.T) {
	vault := testsupport.NewVault(nil)

	found, missing, err := notes.NewFinder(vault, vault).ListTitles(t.Context(), make([]string, 50))

	if err != nil || len(found) != 0 || len(missing) != 50 {
		t.Errorf("ListTitles of 50 paths gave %d found, %d missing and the error %v, want 50 missing", len(found), len(missing), err)
	}
}

func TestListTitles(t *testing.T) {
	errRefs := errors.New("refs failed")

	t.Run("rejects batch larger than 50", func(t *testing.T) {
		uc := notes.NewFinder(&stubFileReader{}, &stubNoteLookup{})
		tooMany := make([]string, 51)
		_, _, err := uc.ListTitles(t.Context(), tooMany)
		if err == nil || !strings.Contains(err.Error(), "at most 50") {
			t.Fatalf("got error %v, want max batch error", err)
		}
	})

	t.Run("propagates GetNotes error", func(t *testing.T) {
		lookup := &stubNoteLookup{
			getNotesFn: func(_ context.Context, _ []string) (map[string]domain.NoteRef, error) {
				return nil, errRefs
			},
		}
		uc := notes.NewFinder(&stubFileReader{}, lookup)
		if _, _, err := uc.ListTitles(t.Context(), []string{"notes/a.md"}); !errors.Is(err, errRefs) {
			t.Fatalf("got error %v, want %v", err, errRefs)
		}
	})

	t.Run("returns found notes and missing paths", func(t *testing.T) {
		lookup := &stubNoteLookup{
			getNotesFn: func(_ context.Context, _ []string) (map[string]domain.NoteRef, error) {
				return map[string]domain.NoteRef{
					"notes/a.md": {Title: "Alpha", ID: "id-1"},
				}, nil
			},
		}
		uc := notes.NewFinder(&stubFileReader{}, lookup)
		found, missing, err := uc.ListTitles(t.Context(), []string{"notes/a.md", "notes/missing.md"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(found) != 1 || found[0].Title != "Alpha" || found[0].ID != "id-1" {
			t.Fatalf("found = %+v", found)
		}
		if len(missing) != 1 || missing[0] != "notes/missing.md" {
			t.Fatalf("missing = %v", missing)
		}
	})
}

func TestResolveName(t *testing.T) {
	errLookup := errors.New("lookup failed")

	t.Run("rejects empty name", func(t *testing.T) {
		uc := notes.NewFinder(&stubFileReader{}, &stubNoteLookup{})
		if _, err := uc.ResolveName(t.Context(), "   "); err == nil {
			t.Fatal("expected error for empty name")
		}
	})

	t.Run("wraps lookup error", func(t *testing.T) {
		lookup := &stubNoteLookup{
			listNamedPathsFn: func(_ context.Context, _ string) ([]string, error) {
				return nil, errLookup
			},
		}
		uc := notes.NewFinder(&stubFileReader{}, lookup)
		if _, err := uc.ResolveName(t.Context(), "alpha"); !errors.Is(err, errLookup) {
			t.Fatalf("got error %v, want wrapped %v", err, errLookup)
		}
	})

	t.Run("converts nil slice to empty slice and returns matches", func(t *testing.T) {
		ucNil := notes.NewFinder(&stubFileReader{}, &stubNoteLookup{})
		got, err := ucNil.ResolveName(t.Context(), "missing")
		if err != nil || got == nil || len(got) != 0 {
			t.Fatalf("ResolveName(missing) = (%#v, %v), want non-nil empty slice", got, err)
		}

		lookup := &stubNoteLookup{
			listNamedPathsFn: func(_ context.Context, _ string) ([]string, error) {
				return []string{"notes/alpha.md"}, nil
			},
		}
		uc := notes.NewFinder(&stubFileReader{}, lookup)
		got, err = uc.ResolveName(t.Context(), "alpha")
		if err != nil || len(got) != 1 || got[0] != "notes/alpha.md" {
			t.Fatalf("ResolveName(alpha) = (%v, %v)", got, err)
		}
	})
}
