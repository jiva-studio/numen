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

func (s *stubArranger) RenameNote(_ context.Context, _, _ string) (string, bool, *domain.MoveResult, error) {
	return "", false, nil, nil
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

func TestArrangeHelpersSplitErrorWriteMoveCheckBatchAndNotes(t *testing.T) {
	ctx := t.Context()

	// splitNoteError: canceled ctx, ErrNoVault, unknown error -> INTERNAL.
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()
	_, _, callErr := splitNoteError(cancelCtx, errors.New("x"))
	if connect.CodeOf(callErr) != connect.CodeCanceled {
		t.Fatalf("canceled splitNoteError = %v", callErr)
	}
	noteCode, callCode, callErr := splitNoteError(ctx, plugin.ErrNoVault)
	if noteCode != 0 || callCode != noVault || callErr != nil {
		t.Fatalf("ErrNoVault = (%v, %v, %v)", noteCode, callCode, callErr)
	}
	noteCode, callCode, callErr = splitNoteError(ctx, errors.New("unexpected"))
	if noteCode != v1.ErrorCode_ERROR_CODE_INTERNAL || callCode != 0 || callErr != nil {
		t.Fatalf("unknown err = (%v, %v, %v)", noteCode, callCode, callErr)
	}

	// writeMove omits To/Repaired/Dangling when !IsMoved, includes them when IsMoved.
	unmoved := writeMove(domain.MoveResult{From: "a.md", To: "b.md", IsMoved: false})
	if unmoved.GetFrom() != "a.md" || unmoved.GetTo() != "" {
		t.Fatalf("unmoved = %+v", unmoved)
	}
	moved := writeMove(domain.MoveResult{From: "a.md", To: "b.md", IsMoved: true, Repaired: []string{"c.md"}, Dangling: []string{"d.md"}})
	if moved.GetTo() != "b.md" || len(moved.GetRepairedNotes()) != 1 || len(moved.GetDanglingNotes()) != 1 {
		t.Fatalf("moved = %+v", moved)
	}

	// checkBatch allows up to batchLimit and rejects batchLimit+1.
	if err := checkBatch(make([]string, batchLimit)); err != nil {
		t.Fatalf("at batchLimit = %v", err)
	}
	if err := checkBatch(make([]string, batchLimit+1)); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("over batchLimit = %v", err)
	}

	// moveNote: pre-canceled, moved despite error, ErrNoVault, generic error.
	entry, code, err := moveNote(cancelCtx, &stubArranger{}, "a.md", "dir")
	if err != nil || code != 0 || entry.GetError() != v1.ErrorCode_ERROR_CODE_NOT_ATTEMPTED {
		t.Fatalf("canceled moveNote = (%+v, %v, %v)", entry, code, err)
	}
	entry, code, err = moveNote(ctx, &stubArranger{moveRes: domain.MoveResult{From: "a.md", To: "dir/a.md", IsMoved: true}, moveErr: errors.New("post")}, "a.md", "dir")
	if err != nil || code != 0 || entry.GetMove().GetTo() != "dir/a.md" {
		t.Fatalf("moved with post err = (%+v, %v, %v)", entry, code, err)
	}
	_, code, err = moveNote(ctx, &stubArranger{moveErr: plugin.ErrNoVault}, "a.md", "dir")
	if err != nil || code != noVault {
		t.Fatalf("moveNote ErrNoVault = (%v, %v)", code, err)
	}
	entry, code, err = moveNote(ctx, &stubArranger{moveErr: errors.New("boom")}, "a.md", "dir")
	if err != nil || code != 0 || entry.GetError() != v1.ErrorCode_ERROR_CODE_INTERNAL {
		t.Fatalf("moveNote generic err = (%+v, %v, %v)", entry, code, err)
	}

	// removeNote: pre-canceled, trashed despite error, ErrNoVault, generic error.
	rem, code, err := removeNote(cancelCtx, &stubArranger{}, "a.md")
	if err != nil || code != 0 || rem.GetError() != v1.ErrorCode_ERROR_CODE_NOT_ATTEMPTED {
		t.Fatalf("canceled removeNote = (%+v, %v, %v)", rem, code, err)
	}
	rem, code, err = removeNote(ctx, &stubArranger{removePath: ".trash/a.md", removeLinks: []string{"b.md"}, removeErr: errors.New("post")}, "a.md")
	if err != nil || code != 0 || rem.GetTrashPath() != ".trash/a.md" || len(rem.GetBrokenLinks()) != 1 {
		t.Fatalf("trashed removeNote = (%+v, %v, %v)", rem, code, err)
	}
	_, code, err = removeNote(ctx, &stubArranger{removeErr: plugin.ErrNoVault}, "a.md")
	if err != nil || code != noVault {
		t.Fatalf("removeNote ErrNoVault = (%v, %v)", code, err)
	}
	rem, code, err = removeNote(ctx, &stubArranger{removeErr: errors.New("boom")}, "a.md")
	if err != nil || code != 0 || rem.GetError() != v1.ErrorCode_ERROR_CODE_INTERNAL {
		t.Fatalf("removeNote generic err = (%+v, %v, %v)", rem, code, err)
	}
}
