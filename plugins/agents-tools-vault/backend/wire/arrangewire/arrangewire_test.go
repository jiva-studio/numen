package arrangewire_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/api"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/usecase/arrange"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/wire/arrangewire"
)

type stubArranger struct {
	renameFn   func(ctx context.Context, path, title string) (host.NoteRename, error)
	moveFn     func(ctx context.Context, paths []string, folder string) ([]host.NoteMove, error)
	removeFn   func(ctx context.Context, paths []string) ([]host.NoteRemoval, error)
	problemsFn func(ctx context.Context, checks []string) (host.VaultProblems, error)
}

func (s *stubArranger) RenameNote(ctx context.Context, path, title string) (host.NoteRename, error) {
	if s.renameFn != nil {
		return s.renameFn(ctx, path, title)
	}
	return host.NoteRename{}, nil
}

func (s *stubArranger) MoveNotes(ctx context.Context, paths []string, folder string) ([]host.NoteMove, error) {
	if s.moveFn != nil {
		return s.moveFn(ctx, paths, folder)
	}
	return nil, nil
}

func (s *stubArranger) RemoveNotes(ctx context.Context, paths []string) ([]host.NoteRemoval, error) {
	if s.removeFn != nil {
		return s.removeFn(ctx, paths)
	}
	return nil, nil
}

func (s *stubArranger) GetProblems(ctx context.Context, checks []string) (host.VaultProblems, error) {
	if s.problemsFn != nil {
		return s.problemsFn(ctx, checks)
	}
	return host.VaultProblems{}, nil
}

func TestRenameNote(t *testing.T) {
	ucErr := arrange.New(&stubArranger{}, &stubArranger{})
	if _, err := arrangewire.RenameNote(t.Context(), ucErr, api.NoteRenameInput{Path: ""}); err == nil {
		t.Fatal("expected error for empty path")
	}

	uc := newArrange(&stubArranger{
		renameFn: func(_ context.Context, _, _ string) (host.NoteRename, error) {
			return host.NoteRename{
				Path:        "notes/new.md",
				Title:       "New",
				IsFilenamed: true,
				Move: &domain.MoveResult{
					From:     "notes/old.md",
					To:       "notes/new.md",
					Repaired: []string{"notes/ref.md"},
					Dangling: nil,
				},
			}, nil
		},
	})
	out, err := arrangewire.RenameNote(t.Context(), uc, api.NoteRenameInput{Path: "notes/old.md", Title: "New"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.NameSource != "filename" || out.Move == nil || out.Move.Path != "notes/new.md" ||
		len(out.Move.RepairedNotes) != 1 || out.Move.BrokenLinks == nil || len(out.Move.BrokenLinks) != 0 {
		t.Fatalf("unexpected output: %+v", out)
	}
}

func TestMoveNotes(t *testing.T) {
	ucErr := arrange.New(&stubArranger{}, &stubArranger{})
	if _, err := arrangewire.MoveNotes(t.Context(), ucErr, api.NoteMoveInput{}); err == nil {
		t.Fatal("expected error for empty paths")
	}

	uc := newArrange(&stubArranger{
		moveFn: func(_ context.Context, _ []string, _ string) ([]host.NoteMove, error) {
			return []host.NoteMove{
				{Move: domain.MoveResult{From: "a.md", To: "dir/a.md", IsMoved: true, Repaired: []string{"r.md"}}},
				{Move: domain.MoveResult{From: "b.md", IsMoved: false}},
				{Move: domain.MoveResult{From: "c.md"}, Err: errors.New("move failed")},
			}, nil
		},
	})
	out, err := arrangewire.MoveNotes(t.Context(), uc, api.NoteMoveInput{Paths: []string{"a.md", "b.md", "c.md"}, Folder: "dir"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(out.Results) != 3 ||
		out.Results[0].Path != "dir/a.md" ||
		out.Results[1].Path != "" ||
		out.Results[2].Error != "move failed" {
		t.Fatalf("unexpected results: %+v", out.Results)
	}
}

func TestRemoveNotes(t *testing.T) {
	ucErr := arrange.New(&stubArranger{}, &stubArranger{})
	if _, err := arrangewire.RemoveNotes(t.Context(), ucErr, api.NoteRemoveInput{}); err == nil {
		t.Fatal("expected error for empty paths")
	}

	uc := newArrange(&stubArranger{
		removeFn: func(_ context.Context, _ []string) ([]host.NoteRemoval, error) {
			return []host.NoteRemoval{
				{Path: "a.md", TrashPath: ".trash/a.md", BrokenLinks: []string{"b.md"}},
				{Path: "c.md", TrashPath: ".trash/c.md", BrokenLinks: []string{"d.md"}, Err: errors.New("remove failed")},
			}, nil
		},
	})
	out, err := arrangewire.RemoveNotes(t.Context(), uc, api.NoteRemoveInput{Paths: []string{"a.md", "c.md"}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(out.Results) != 2 ||
		out.Results[0].TrashPath != ".trash/a.md" ||
		out.Results[1].Error != "remove failed" || out.Results[1].TrashPath != "" || out.Results[1].BrokenLinks != nil {
		t.Fatalf("unexpected results: %+v", out.Results)
	}
}

func TestListProblems(t *testing.T) {
	errCheck := errors.New("check failed")
	ucErr := newArrange(&stubArranger{
		problemsFn: func(_ context.Context, _ []string) (host.VaultProblems, error) {
			return host.VaultProblems{}, errCheck
		},
	})
	if _, err := arrangewire.ListProblems(t.Context(), ucErr, api.VaultProblemListInput{}); !errors.Is(err, errCheck) {
		t.Fatalf("got error %v, want %v", err, errCheck)
	}

	uc := newArrange(&stubArranger{
		problemsFn: func(_ context.Context, _ []string) (host.VaultProblems, error) {
			return host.VaultProblems{
				Checks: nil,
				Found: []domain.VaultProblem{
					{
						Path:       "notes/a.md",
						Kind:       "dangling",
						Detail:     "missing target",
						Target:     domain.ParseAddress("notes/missing.md"),
						Candidates: []string{"notes/other.md"},
					},
					{
						Path:   "notes/b.md",
						Kind:   "orphan",
						Detail: "no links",
					},
				},
			}, nil
		},
	})
	out, err := arrangewire.ListProblems(t.Context(), uc, api.VaultProblemListInput{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Checks == nil || len(out.Problems) != 2 || out.Problems[0].Address == "" || out.Problems[1].Address != "" {
		t.Fatalf("unexpected output: %+v", out)
	}
}

func newArrange(stub *stubArranger) *arrange.UseCase {
	return arrange.New(stub, stub)
}
