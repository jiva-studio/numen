// Package cardcommands is the commands that make a deck, a card model or a preset, which the
// manifest declares.
package cardcommands

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/api"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/cards"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/wire/apierror"
)

// The commands the manifest declares, and the argument each takes.
const (
	CreateDeck      = "deck.create"
	CreateCardModel = "cardModel.create"
	CreatePreset    = "preset.create"
	ArgumentTitle   = "title"
)

// firstCardModelField is the field a card model created by its command declares, which the user renames.
const firstCardModelField = "Field 1"

// CreateNote makes a note in the current vault through build, and reports how it ended the way
// apierror.ClassifyCreate does.
type CreateNote func(
	ctx context.Context, build func(domain.Vault, cards.New) (cards.CreateNoteResult, error), title, folder string,
) (apierror.CreateOutcome, error)

// kind is one note a command makes: the scenario that makes it, and the fields it starts with.
type kind struct {
	create func(cards.Create, context.Context, domain.Vault, cards.New) (cards.CreateNoteResult, error)
	fields []string
}

// New returns the commands. A command run on a row of the file list makes its note in the folder
// of that row.
func New(create cards.Create, files cards.FileStatter, createNote CreateNote) (*command.Registry, error) {
	registry := command.New()
	for id, one := range map[string]kind{
		CreateDeck:      {create: cards.Create.CreateDeck, fields: nil},
		CreateCardModel: {create: cards.Create.CreateCardModel, fields: []string{firstCardModelField}},
		CreatePreset:    {create: cards.Create.CreatePreset, fields: nil},
	} {
		// gomutants:disable-next-line BRANCH_IF reason="Static command identifiers are non-empty and unique."
		if err := registry.Add(id, newRun(one, create, files, createNote)); err != nil {
			return nil, err
		}
	}
	return registry, nil
}

func newRun(one kind, create cards.Create, files cards.FileStatter, createNote CreateNote) command.Run {
	return func(ctx context.Context, request command.Request) (command.Result, error) {
		folder, err := cards.GetRowFolder(ctx, files, request.Path)
		if err != nil {
			return command.Result{}, convertError(request.Path, err)
		}
		outcome, err := createNote(ctx, func(showing domain.Vault, in cards.New) (cards.CreateNoteResult, error) {
			in.Fields = one.fields
			return one.create(create, ctx, showing, in)
		}, request.Arguments.GetString(ArgumentTitle), folder)
		if err != nil {
			return command.Result{}, convertError(request.Path, err)
		}
		if outcome.Code != api.ErrorCodeUnspecified {
			message, params := apierror.DescribeCreate(outcome.Code)
			return command.Result{}, &command.FailedError{Message: message, Params: params, Err: nil}
		}
		return command.Result{Message: "", OpenedPath: outcome.Made.Path}, nil
	}
}

func convertError(row string, err error) error {
	failure, isFailure := errors.AsType[*server.APIError](err)
	switch {
	case isFailure && failure.Code == server.CodeFailedPrecondition:
		return &command.FailedError{Message: failure.Message, Params: failure.Params, Err: err}
	case errors.Is(err, host.ErrNoVault):
		return &command.FailedError{Message: "error.noVault", Params: nil, Err: err}
	case errors.Is(err, cards.ErrRowGone):
		return &command.FailedError{Message: "create.rowGone", Params: map[string]string{"path": row}, Err: err}
	}
	return &command.FailedError{Message: "create.notMade", Params: nil, Err: err}
}
