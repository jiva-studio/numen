package cards

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/edit"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/format"
)

// EditCardModel replaces the templates and the field names of a card model that was read at a
// given file stat.
type EditCardModel struct {
	read  Read
	write Write
}

// NewEditCardModel builds the scenario over the read and the write of a card model.
func NewEditCardModel(read Read, write Write) EditCardModel {
	return EditCardModel{read: read, write: write}
}

// EditCardModelResult is what an edit of a card model came to. A note that is not a readable card
// model is written to no file: Outcome and Type say why, and FileStat is empty.
type EditCardModelResult struct {
	Outcome  edit.ReadOutcome
	Type     domain.NoteType
	FileStat domain.FileStat
}

// IsEdited reports whether the card model was written.
func (r EditCardModelResult) IsEdited() bool {
	return r.Outcome == edit.Ok && r.Type == format.TypeCardModel
}

// Execute writes templates and fields into the card model at path, which keeps its preamble and
// its tail. expected is the file stat the caller read; a changed file is not written.
func (u EditCardModel) Execute(
	ctx context.Context, v domain.Vault, path string, templates []format.CardTemplate, fields []string,
	expected domain.FileStat,
) (EditCardModelResult, error) {
	current, err := u.read.ReadCardModel(ctx, v, path)
	if err != nil {
		return EditCardModelResult{}, err
	}
	if current.Outcome != edit.Ok || current.Type != format.TypeCardModel {
		return EditCardModelResult{Outcome: current.Outcome, Type: current.Type, FileStat: domain.FileStat{}}, nil
	}
	body, err := format.BuildCardModelBody(current.Body.Preamble, templates, current.Body.Tail)
	// gomutants:disable-next-line BRANCH_IF reason="CardModelBody on in-memory strings does not fail."
	if err != nil {
		return EditCardModelResult{}, err
	}
	written, err := u.write.WriteCardModel(ctx, v, path, body, fields, expected)
	if err != nil {
		return EditCardModelResult{}, err
	}
	return EditCardModelResult{Outcome: edit.Ok, Type: format.TypeCardModel, FileStat: written}, nil
}
