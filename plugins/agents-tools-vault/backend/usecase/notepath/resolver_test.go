package notepath_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/usecase/notepath"
)

type stubNoteLookup struct {
	listNamedPathsFn func(ctx context.Context, name string) ([]string, error)
}

func (s *stubNoteLookup) GetNotes(_ context.Context, _ []string) (map[string]domain.NoteRef, error) {
	return map[string]domain.NoteRef{}, nil
}

func (s *stubNoteLookup) ListNamedPaths(ctx context.Context, name string) ([]string, error) {
	if s.listNamedPathsFn != nil {
		return s.listNamedPathsFn(ctx, name)
	}
	return nil, nil
}

func (s *stubNoteLookup) ListPathsOfType(_ context.Context, _ domain.NoteType) ([]string, error) {
	return nil, nil
}

type stubFileReader struct {
	statFn func(ctx context.Context, path string) (domain.FileStat, error)
}

func (s *stubFileReader) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	if s.statFn != nil {
		return s.statFn(ctx, path)
	}
	return domain.FileStat{}, errors.New("not found")
}

func (s *stubFileReader) Read(_ context.Context, _ string) ([]byte, domain.FileStat, error) {
	return nil, domain.FileStat{}, nil
}

func (s *stubFileReader) ReadRange(_ context.Context, _ string, _, _ int) (host.FileRange, error) {
	return host.FileRange{}, nil
}

func TestResolve(t *testing.T) {
	t.Run("blank name is returned unchanged", func(t *testing.T) {
		r := notepath.NewResolver(&stubNoteLookup{}, &stubFileReader{})
		if got := r.Resolve(t.Context(), "   "); got != "   " {
			t.Fatalf("Resolve = %q, want %q", got, "   ")
		}
	})

	t.Run("trimmed path ending in .md is returned directly", func(t *testing.T) {
		called := false
		lookup := &stubNoteLookup{
			listNamedPathsFn: func(_ context.Context, _ string) ([]string, error) {
				called = true
				return nil, nil
			},
		}
		r := notepath.NewResolver(lookup, &stubFileReader{})
		if got := r.Resolve(t.Context(), "  notes/alpha.md  "); got != "notes/alpha.md" {
			t.Fatalf("Resolve = %q, want notes/alpha.md", got)
		}
		if called {
			t.Fatal("ListNamedPaths must not be called for .md paths")
		}
	})

	t.Run("returns first matching named path from lookup", func(t *testing.T) {
		lookup := &stubNoteLookup{
			listNamedPathsFn: func(_ context.Context, name string) ([]string, error) {
				if name != "alpha" {
					t.Fatalf("ListNamedPaths name = %q, want alpha", name)
				}
				return []string{"notes/alpha.md", "archive/alpha.md"}, nil
			},
		}
		r := notepath.NewResolver(lookup, &stubFileReader{})
		if got := r.Resolve(t.Context(), " alpha "); got != "notes/alpha.md" {
			t.Fatalf("Resolve = %q, want notes/alpha.md", got)
		}
	})

	t.Run("falls back to stat with .md suffix when lookup returns nothing", func(t *testing.T) {
		files := &stubFileReader{
			statFn: func(_ context.Context, path string) (domain.FileStat, error) {
				if path == "notes/beta.md" {
					return domain.FileStat{Path: path}, nil
				}
				return domain.FileStat{}, errors.New("not found")
			},
		}
		r := notepath.NewResolver(&stubNoteLookup{}, files)
		if got := r.Resolve(t.Context(), "notes/beta"); got != "notes/beta.md" {
			t.Fatalf("Resolve = %q, want notes/beta.md", got)
		}
	})

	t.Run("falls back to stat when lookup errors", func(t *testing.T) {
		lookup := &stubNoteLookup{
			listNamedPathsFn: func(_ context.Context, _ string) ([]string, error) {
				return nil, errors.New("index error")
			},
		}
		files := &stubFileReader{
			statFn: func(_ context.Context, path string) (domain.FileStat, error) {
				return domain.FileStat{Path: path}, nil
			},
		}
		r := notepath.NewResolver(lookup, files)
		if got := r.Resolve(t.Context(), "gamma"); got != "gamma.md" {
			t.Fatalf("Resolve = %q, want gamma.md", got)
		}
	})

	t.Run("returns trimmed name when neither lookup nor stat finds a file", func(t *testing.T) {
		r := notepath.NewResolver(&stubNoteLookup{}, &stubFileReader{})
		if got := r.Resolve(t.Context(), "  missing  "); got != "missing" {
			t.Fatalf("Resolve = %q, want missing", got)
		}
	})
}
