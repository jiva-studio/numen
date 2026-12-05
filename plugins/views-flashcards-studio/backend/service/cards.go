package service

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/api"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/format"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/cards"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/wire/apierror"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/wire/cardwire"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/wire/filewire"
)

// cardsHandler answers about the decks and card models a vault is arranged into.
type cardsHandler struct {
	*vaultSession
	read        cards.Read
	list        cards.List
	write       cards.Write
	create      cards.Create
	renameField cards.RenameField
}

func (b *Backend) newCardsHandler() *cardsHandler {
	cfg := b.getCardsConfig()
	return &cardsHandler{
		vaultSession: b.vaultSession,
		read:         cards.NewRead(cfg.Readers, cfg.Links),
		list:         cards.NewList(cfg.Readers, cfg.CardModels),
		write:        cards.NewWrite(cfg.Readers, cfg.Writers, cfg.Links, cfg.Index, cfg.Now, cfg.Entropy),
		create:       cards.NewCreate(cfg.Writers, cfg.Index, cfg.Now, cfg.Entropy),
		renameField:  cards.NewRenameField(cfg, cards.UnboundedDecks),
	}
}

func (h *cardsHandler) ListCardModels(ctx context.Context, req *api.ListCardModelsRequest) (*api.ListCardModelsResponse, error) {
	showing, err := h.getCurrentVault(ctx)
	if err != nil {
		return nil, err
	}
	found, total, err := h.list.Execute(ctx, showing, cardwire.GetLimit(req.Limit))
	return cardwire.NewListResponse(found, total, err)
}

func (h *cardsHandler) CreateCardModel(ctx context.Context, req *api.CreateCardModelRequest) (*api.CreateCardModelResponse, error) {
	outcome, err := h.createCardNote(ctx, func(showing domain.Vault, in cards.New) (cards.CreateNoteResult, error) {
		in.Fields = req.Fields
		return h.create.CreateCardModel(ctx, showing, in)
	}, req.Title, req.Path)
	if err != nil {
		return nil, err
	}
	return &api.CreateCardModelResponse{Path: outcome.Made.Path, Error: outcome.Code, IsIndexOutdated: outcome.IsIndexOutdated}, nil
}

func (h *cardsHandler) CreateDeck(ctx context.Context, req *api.CreateDeckRequest) (*api.CreateDeckResponse, error) {
	outcome, err := h.createCardNote(ctx, func(showing domain.Vault, in cards.New) (cards.CreateNoteResult, error) {
		return h.create.CreateDeck(ctx, showing, in)
	}, req.Title, req.Path)
	if err != nil {
		return nil, err
	}
	return &api.CreateDeckResponse{Path: outcome.Made.Path, Error: outcome.Code, IsIndexOutdated: outcome.IsIndexOutdated}, nil
}

func (h *cardsHandler) RenameCardModelField(
	ctx context.Context, req *api.RenameCardModelFieldRequest,
) (*api.RenameCardModelFieldResponse, error) {
	showing, err := h.getCurrentVault(ctx)
	if err != nil {
		return nil, err
	}
	renamed, err := h.renameField.Execute(ctx, showing, cards.Rename{
		CardModel: req.Path, From: req.From, To: req.To, FileStat: filewire.GetStat(req.Baseline),
	})
	return cardwire.ConvertRename(renamed, err)
}

func (h *cardsHandler) ReadCardModel(ctx context.Context, req *api.ReadCardModelRequest) (*api.ReadCardModelResponse, error) {
	showing, err := h.getCurrentVault(ctx)
	if err != nil {
		return nil, err
	}
	found, err := h.read.ReadCardModel(ctx, showing, req.Path)
	return cardwire.NewReadCardModelResponse(found, err, h.newTitler(ctx, showing))
}

func (h *cardsHandler) ReadDeck(ctx context.Context, req *api.ReadDeckRequest) (*api.ReadDeckResponse, error) {
	showing, err := h.getCurrentVault(ctx)
	if err != nil {
		return nil, err
	}
	found, err := h.read.ReadDeck(ctx, showing, req.Path)
	return cardwire.NewReadDeckResponse(found, err, h.newTitler(ctx, showing))
}

func (h *cardsHandler) WriteDeck(ctx context.Context, req *api.WriteDeckRequest) (*api.WriteDeckResponse, error) {
	showing, err := h.getCurrentVault(ctx)
	if err != nil {
		return nil, err
	}
	body, err := format.BuildDeckBody(cardwire.NewDeck(req))
	if err != nil {
		return nil, apierror.NewError(server.CodeInvalidArgument, err)
	}
	wrote, err := h.write.WriteDeck(ctx, showing, req.Path, body, filewire.GetStat(req.Baseline))
	return cardwire.NewWriteDeckResponse(wrote.FileStat, err)
}

func (h *cardsHandler) WriteCardModel(ctx context.Context, req *api.WriteCardModelRequest) (*api.WriteCardModelResponse, error) {
	showing, err := h.getCurrentVault(ctx)
	if err != nil {
		return nil, err
	}
	body, err := format.BuildCardModelBody(req.Preamble, cardwire.NewTemplates(req.Templates), req.Tail)
	// gomutants:disable-next-line BRANCH_IF reason="CardModelBody normalizes template names to a single heading line."
	if err != nil {
		return nil, apierror.NewError(server.CodeInvalidArgument, err)
	}
	pos, err := h.write.WriteCardModel(ctx, showing, req.Path, body, req.Fields, filewire.GetStat(req.Baseline))
	return cardwire.NewWriteCardModelResponse(pos, err)
}
