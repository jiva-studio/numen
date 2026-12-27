package tagcache_test

import (
	"context"
	"maps"
	"slices"
	"testing"
)

func (s *scene) getMap(t *testing.T) map[string][]string {
	t.Helper()
	got, err := s.cache.GetMap(t.Context(), "garden")
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestGetMapReturnsTheNotesWithTags(t *testing.T) {
	s := newScene(map[string]any{
		"a.md": []any{"river", "delta"}, "b.md": "river", "c.md": nil,
	})

	got := s.getMap(t)

	want := map[string][]string{"a.md": {"river", "delta"}, "b.md": {"river"}}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("map = %v, want %v", got, want)
	}
}

func TestTheMapIsBroughtUpToDateBeforeItIsGiven(t *testing.T) {
	s := newScene(map[string]any{"a.md": "river"})
	s.getMap(t)

	s.vault.SetTags("a.md", []any{"lake"})
	s.vault.SetTags("b.md", "delta")

	want := map[string][]string{"a.md": {"lake"}, "b.md": {"delta"}}
	if got := s.getMap(t); !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("map = %v, want %v", got, want)
	}
}

func TestTheMapReadsTheNotesOnceForAnyNumberOfAnswers(t *testing.T) {
	s := newScene(map[string]any{"a.md": "river", "b.md": "lake"})
	s.getMap(t)
	s.reads.take()

	s.getMap(t)
	s.getMap(t)

	if asked := s.reads.take(); len(asked) != 0 {
		t.Errorf("answering the map again read %+v", asked)
	}
}

func TestGetMapDropsNoteWithoutTags(t *testing.T) {
	s := newScene(map[string]any{"a.md": "river"})
	s.getMap(t)

	s.vault.SetTags("a.md", nil)

	if got := s.getMap(t); len(got) != 0 {
		t.Errorf("map = %v, want no note", got)
	}
}

func TestGetMapDropsRemovedNote(t *testing.T) {
	s := newScene(map[string]any{"a.md": "river", "b.md": "lake"})
	s.getMap(t)

	s.vault.Remove("a.md")

	want := map[string][]string{"b.md": {"lake"}}
	if got := s.getMap(t); !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("map = %v, want %v", got, want)
	}
}

func TestGetMapUpdatesPathOfMovedNote(t *testing.T) {
	s := newScene(map[string]any{"a.md": "river"})
	s.getMap(t)

	s.vault.Move("a.md", "rivers/a.md")

	want := map[string][]string{"rivers/a.md": {"river"}}
	if got := s.getMap(t); !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("map = %v, want %v", got, want)
	}
}

func TestListTaggedPathsAndStaleFallback(t *testing.T) {
	s := newScene(map[string]any{
		"a.md": []any{"Projects"},
		"b.md": []any{"Projects/Web"},
	})

	paths, isStale, err := s.cache.ListTaggedPaths(t.Context(), "garden", "Projects")
	if err != nil || isStale || !slices.Equal(paths, []string{"a.md", "b.md"}) {
		t.Fatalf("ListTaggedPaths = (%v, %v, %v), want ([a.md b.md], false, nil)", paths, isStale, err)
	}
	exact, isStale, err := s.cache.ListExactlyTaggedPaths(t.Context(), "garden", "Projects")
	if err != nil || isStale || !slices.Equal(exact, []string{"a.md"}) {
		t.Fatalf("ListExactlyTaggedPaths = (%v, %v, %v), want ([a.md], false, nil)", exact, isStale, err)
	}

	s.vault.SetTags("c.md", []any{"Projects"})
	s.reads.failing = true
	stalePaths, isStale, err := s.cache.ListTaggedPaths(t.Context(), "garden", "Projects")
	if err != nil || !isStale || !slices.Equal(stalePaths, []string{"a.md", "b.md"}) {
		t.Fatalf("stale ListTaggedPaths = (%v, %v, %v), want ([a.md b.md], true, nil)", stalePaths, isStale, err)
	}

	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	gotPaths, isStale, err := s.cache.ListTaggedPaths(canceled, "garden", "Projects")
	if err == nil || isStale || gotPaths != nil {
		t.Fatalf("canceled ListTaggedPaths = (%v, %v, %v), want (nil, false, err)", gotPaths, isStale, err)
	}

	empty := newScene(map[string]any{"a.md": []any{"Projects"}})
	empty.reads.failing = true
	gotPaths, isStale, err = empty.cache.ListTaggedPaths(t.Context(), "garden", "Projects")
	if err == nil || isStale || gotPaths != nil {
		t.Fatalf("empty failing ListTaggedPaths = (%v, %v, %v), want (nil, false, err)", gotPaths, isStale, err)
	}
}
