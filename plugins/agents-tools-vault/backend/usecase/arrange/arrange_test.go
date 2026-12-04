package arrange_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/usecase/arrange"
)

type stubNoteArranger struct {
	renameFn   func(ctx context.Context, path, title string) (host.NoteRename, error)
	moveFn     func(ctx context.Context, paths []string, folder string) ([]host.NoteMove, error)
	removeFn   func(ctx context.Context, paths []string) ([]host.NoteRemoval, error)
	problemsFn func(ctx context.Context, checks []string) (host.VaultProblems, error)
}

func (s *stubNoteArranger) RenameNote(ctx context.Context, path, title string) (host.NoteRename, error) {
	if s.renameFn != nil {
		return s.renameFn(ctx, path, title)
	}
	return host.NoteRename{}, nil
}

func (s *stubNoteArranger) MoveNotes(ctx context.Context, paths []string, folder string) ([]host.NoteMove, error) {
	if s.moveFn != nil {
		return s.moveFn(ctx, paths, folder)
	}
	return nil, nil
}

func (s *stubNoteArranger) RemoveNotes(ctx context.Context, paths []string) ([]host.NoteRemoval, error) {
	if s.removeFn != nil {
		return s.removeFn(ctx, paths)
	}
	return nil, nil
}

func (s *stubNoteArranger) GetProblems(ctx context.Context, checks []string) (host.VaultProblems, error) {
	if s.problemsFn != nil {
		return s.problemsFn(ctx, checks)
	}
	return host.VaultProblems{}, nil
}

func TestRename(t *testing.T) {
	t.Run("rejects empty path", func(t *testing.T) {
		uc := arrange.New(&stubNoteArranger{}, &stubNoteArranger{})
		if _, err := uc.Rename(t.Context(), "  ", "New Title"); err == nil {
			t.Fatal("expected error for empty path")
		}
	})

	t.Run("delegates to arranger", func(t *testing.T) {
		want := host.NoteRename{Path: "notes/new.md", Title: "New Title"}
		arranger := &stubNoteArranger{
			renameFn: func(_ context.Context, path, title string) (host.NoteRename, error) {
				if path != "notes/old.md" || title != "New Title" {
					t.Fatalf("RenameNote(%q, %q), want (notes/old.md, New Title)", path, title)
				}
				return want, nil
			},
		}
		uc := arrange.New(arranger, arranger)
		got, err := uc.Rename(t.Context(), "notes/old.md", "New Title")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.Path != want.Path || got.Title != want.Title {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})
}

func TestMove(t *testing.T) {
	t.Run("rejects empty paths", func(t *testing.T) {
		uc := arrange.New(&stubNoteArranger{}, &stubNoteArranger{})
		if _, err := uc.Move(t.Context(), nil, "archive"); err == nil {
			t.Fatal("expected error for empty paths")
		}
	})

	t.Run("rejects empty folder", func(t *testing.T) {
		uc := arrange.New(&stubNoteArranger{}, &stubNoteArranger{})
		_, err := uc.Move(t.Context(), []string{"notes/a.md"}, "   ")
		if err == nil || !strings.Contains(err.Error(), "folder is empty") {
			t.Fatalf("got error %v, want empty folder error", err)
		}
	})

	t.Run("trims slashes from folder including root slash", func(t *testing.T) {
		var gotFolder string
		arranger := &stubNoteArranger{
			moveFn: func(_ context.Context, _ []string, folder string) ([]host.NoteMove, error) {
				gotFolder = folder
				return []host.NoteMove{{}}, nil
			},
		}
		uc := arrange.New(arranger, arranger)

		if _, err := uc.Move(t.Context(), []string{"notes/a.md"}, " /archive/sub/ "); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if gotFolder != "archive/sub" {
			t.Fatalf("folder = %q, want archive/sub", gotFolder)
		}

		if _, err := uc.Move(t.Context(), []string{"notes/a.md"}, "/"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if gotFolder != "" {
			t.Fatalf("folder = %q, want empty string for root", gotFolder)
		}
	})
}

func TestRemoveAndListProblems(t *testing.T) {
	errHost := errors.New("host error")

	t.Run("Remove rejects empty paths", func(t *testing.T) {
		uc := arrange.New(&stubNoteArranger{}, &stubNoteArranger{})
		if _, err := uc.Remove(t.Context(), []string{}); err == nil {
			t.Fatal("expected error for empty paths")
		}
	})

	t.Run("Remove delegates to arranger", func(t *testing.T) {
		arranger := &stubNoteArranger{
			removeFn: func(_ context.Context, paths []string) ([]host.NoteRemoval, error) {
				if len(paths) != 1 || paths[0] != "notes/a.md" {
					t.Fatalf("paths = %v, want [notes/a.md]", paths)
				}
				return []host.NoteRemoval{{Path: "notes/a.md", TrashPath: ".trash/a.md"}}, nil
			},
		}
		uc := arrange.New(arranger, arranger)
		got, err := uc.Remove(t.Context(), []string{"notes/a.md"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(got) != 1 || got[0].TrashPath != ".trash/a.md" {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("ListProblems delegates and propagates errors", func(t *testing.T) {
		arranger := &stubNoteArranger{
			problemsFn: func(_ context.Context, checks []string) (host.VaultProblems, error) {
				if len(checks) == 1 && checks[0] == "fail" {
					return host.VaultProblems{}, errHost
				}
				return host.VaultProblems{Checks: checks}, nil
			},
		}
		uc := arrange.New(arranger, arranger)
		got, err := uc.ListProblems(t.Context(), []string{"dangling"})
		if err != nil || len(got.Checks) != 1 || got.Checks[0] != "dangling" {
			t.Fatalf("ListProblems = (%+v, %v), want checks [dangling]", got, err)
		}
		if _, err := uc.ListProblems(t.Context(), []string{"fail"}); !errors.Is(err, errHost) {
			t.Fatalf("got error %v, want %v", err, errHost)
		}
	})
}
