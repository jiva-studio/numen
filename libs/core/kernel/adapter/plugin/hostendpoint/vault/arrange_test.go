package vault

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

type stubArranger struct {
	moveRes     domain.MoveResult
	moveErr     error
	removePath  string
	removeLinks []string
	removeErr   error
}

func (s *stubArranger) RenameNote(_ context.Context, _, _ string) (plugin.NoteRename, error) {
	return plugin.NoteRename{}, nil
}

func (s *stubArranger) MoveNote(_ context.Context, _, _ string) (domain.MoveResult, error) {
	return s.moveRes, s.moveErr
}

func (s *stubArranger) RemoveNote(_ context.Context, _ string) (string, []string, error) {
	return s.removePath, s.removeLinks, s.removeErr
}

func (s *stubArranger) GetProblems(_ context.Context, _ []domain.Check) ([]domain.Check, []domain.VaultProblem, error) {
	return nil, nil, nil
}

func (s *stubArranger) ListParseProblems(_ context.Context) ([]domain.VaultProblem, error) {
	return nil, nil
}

func TestSplitNoteErrorSeparatesTheErrorOfTheCall(t *testing.T) {
	canceled, cancel := context.WithCancel(t.Context())
	cancel()

	if _, _, err := splitNoteError(canceled, errors.New("x")); connect.CodeOf(err) != connect.CodeCanceled {
		t.Errorf("a canceled call returned %v, want canceled", err)
	}
	if note, call, err := splitNoteError(t.Context(), plugin.ErrNoVault); note != 0 || call != noVault || err != nil {
		t.Errorf("ErrNoVault returned %v, %v, %v, want the code of the call", note, call, err)
	}
	if note, call, err := splitNoteError(t.Context(), errors.New("unexpected")); note != v1.ErrorCode_ERROR_CODE_INTERNAL || call != 0 || err != nil {
		t.Errorf("an unknown error returned %v, %v, %v, want the internal code of the note", note, call, err)
	}
}

func TestAMoveResultNamesTheTargetOnlyOfAMovedNote(t *testing.T) {
	result := domain.MoveResult{From: "a.md", To: "b.md", Repaired: []string{"c.md"}, Dangling: []string{"d.md"}}

	if unmoved := writeMove(result); unmoved.GetFrom() != "a.md" || unmoved.GetTo() != "" {
		t.Errorf("unmoved = %+v, want only the source", unmoved)
	}
	result.IsMoved = true
	if moved := writeMove(result); moved.GetTo() != "b.md" || len(moved.GetRepairedNotes()) != 1 || len(moved.GetDanglingNotes()) != 1 {
		t.Errorf("moved = %+v, want the target and the links", moved)
	}
}

func TestABatchOfTheLargestSizeIsAccepted(t *testing.T) {
	if err := checkBatch(make([]string, batchLimit)); err != nil {
		t.Errorf("checkBatch = %v, want nil", err)
	}
}

func TestMoveNoteReturnsTheMoveWhenTheFollowUpFails(t *testing.T) {
	vault := &stubArranger{moveRes: domain.MoveResult{From: "a.md", To: "dir/a.md", IsMoved: true}, moveErr: errors.New("post")}

	entry, code, err := moveNote(t.Context(), vault, "a.md", "dir")

	if err != nil || code != 0 || entry.GetMove().GetTo() != "dir/a.md" {
		t.Errorf("moveNote = %+v, %v, %v, want the move", entry, code, err)
	}
}

func TestMoveNoteWithoutAVaultFailsTheCall(t *testing.T) {
	if _, code, err := moveNote(t.Context(), &stubArranger{moveErr: plugin.ErrNoVault}, "a.md", "dir"); err != nil || code != noVault {
		t.Errorf("moveNote = %v, %v, want no vault", code, err)
	}
}

func TestRemoveNoteReturnsTheTrashPathWhenTheFollowUpFails(t *testing.T) {
	vault := &stubArranger{removePath: ".trash/a.md", removeLinks: []string{"b.md"}, removeErr: errors.New("post")}

	entry, code, err := removeNote(t.Context(), vault, "a.md")

	if err != nil || code != 0 || entry.GetTrashPath() != ".trash/a.md" || len(entry.GetBrokenLinks()) != 1 {
		t.Errorf("removeNote = %+v, %v, %v, want the trash path and the broken link", entry, code, err)
	}
}

func TestRemoveNoteWithoutAVaultFailsTheCall(t *testing.T) {
	if _, code, err := removeNote(t.Context(), &stubArranger{removeErr: plugin.ErrNoVault}, "a.md"); err != nil || code != noVault {
		t.Errorf("removeNote = %v, %v, want no vault", code, err)
	}
}

func TestRemoveNoteOfACanceledCallIsNotAttempted(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	entry, code, err := removeNote(ctx, &stubArranger{}, "a.md")

	if err != nil || code != 0 || entry.GetError() != v1.ErrorCode_ERROR_CODE_NOT_ATTEMPTED {
		t.Errorf("removeNote = %+v, %v, %v, want not attempted", entry, code, err)
	}
}
