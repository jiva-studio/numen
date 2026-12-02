package note

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

// WriteReporter notifies that a write reached a file of the vault, whatever the index did after it.
type WriteReporter func(v domain.VaultID, outcomes ...error)

func (r WriteReporter) report(v domain.VaultID, outcomes ...error) {
	if r != nil {
		r(v, outcomes...)
	}
}

// ReportedMove is Move that reports each file it moved.
type ReportedMove struct {
	move   Move
	report WriteReporter
}

func NewReportedMove(move Move, report WriteReporter) ReportedMove {
	return ReportedMove{move: move, report: report}
}

func (u ReportedMove) Execute(ctx context.Context, v domain.Vault, from, to string) (domain.MoveResult, error) {
	res, err := u.move.Execute(ctx, v, from, to)
	if res.IsMoved {
		u.report.report(v.ID, nil)
	}
	return res, err
}

// ReportedRename is Rename that reports each rename that reached a file.
type ReportedRename struct {
	rename Rename
	report WriteReporter
}

func NewReportedRename(rename Rename, report WriteReporter) ReportedRename {
	return ReportedRename{rename: rename, report: report}
}

func (u ReportedRename) Execute(ctx context.Context, v domain.Vault, path, title string) (RenameResult, error) {
	res, err := u.rename.Execute(ctx, v, path, title)
	if res.Moved != nil {
		u.report.report(v.ID, nil)
	} else {
		u.report.report(v.ID, err)
	}
	return res, err
}

// ReportedRemoveNote is RemoveNote that reports each note it removed and answers a folder with a detail error.
type ReportedRemoveNote struct {
	remove RemoveNote
	report WriteReporter
}

func NewReportedRemoveNote(remove RemoveNote, report WriteReporter) ReportedRemoveNote {
	return ReportedRemoveNote{remove: remove, report: report}
}

func (u ReportedRemoveNote) Execute(
	ctx context.Context, v domain.Vault, path string, shouldDestroy bool,
) (RemoveResult, error) {
	res, err := u.remove.Execute(ctx, v, path, shouldDestroy)
	if errors.Is(err, ErrFolder) {
		return RemoveResult{}, domain.NewDetailError(fmt.Sprintf("%s is a folder; pass the paths of the notes to remove", path), edit.ErrNotANote, err)
	}
	if res.Trashed != "" {
		u.report.report(v.ID, nil)
	}
	return res, err
}
