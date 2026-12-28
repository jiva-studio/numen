package service

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/rpcerror"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/searchsource"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/sourcehealth"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/ports"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/usecase/search"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/usecase/serving"
)

// handler answers the calls of the search source service with the model server: it turns texts into the
// vectors the core keeps, and a query into the chunks of the place nearest it. After each call of the
// model it sets the health item source: a precondition the settings do not meet (no connection, a
// connection that fails, a local model that is missing) reports the item with the key of its text, and so
// does a description that every connection refused as rate limited; a call that succeeded clears it; any
// other failure leaves it.
type handler struct {
	model  *serving.Server
	search search.Chunks
	health *sourcehealth.Reporter
}

func newHandler(model *serving.Server, places ports.OpenPlace, health *sourcehealth.Reporter) handler {
	h := handler{model: model, search: search.Chunks{}, health: health}
	h.search = search.NewChunks(h.embedModel, places)
	return h
}

// Describe describes the vectors the plugin makes with the model it serves.
func (h handler) Describe(ctx context.Context) (searchsource.Description, error) {
	info, err := h.model.GetModelInfo(ctx)
	observeSource(ctx, h.health, err)
	observeLimit(ctx, h.health, err)
	if err != nil {
		return searchsource.Description{}, getRPCError(err)
	}
	return searchsource.Description{
		Name:          info.Name,
		Recipe:        info.GetRecipe(),
		Width:         checkedint.ClampInt32(info.Dimensions),
		ChunkTokens:   checkedint.ClampInt32(info.ChunkTokens),
		MinTextLength: checkedint.ClampInt32(info.MinChunkLength),
		Concurrency:   checkedint.ClampInt32(info.Concurrency),
		FloorHint:     info.FloorHint,
	}, nil
}

// IndexTexts returns one vector per text, made for the text as a passage that is searched. While every
// connection is rate limited with a wait, it pauses the indexing until the first of them answers again.
func (h handler) IndexTexts(ctx context.Context, _ searchsource.Place, texts []searchsource.Text) ([][]float32, error) {
	plain := make([]string, len(texts))
	for i, one := range texts {
		plain[i] = one.Text
	}
	vectors, err := h.embedModel(ctx, model.RoleDocument, plain)
	if limit, isLimit := errors.AsType[ports.LimitReachedError](err); isLimit {
		return nil, &searchsource.PauseError{Until: limit.Until}
	}
	if err != nil {
		return nil, getRPCError(err)
	}
	return vectors, nil
}

// EmbedQueries returns one vector per query, made for the query as the question.
func (h handler) EmbedQueries(ctx context.Context, queries []string) ([][]float32, error) {
	return h.embed(ctx, model.RoleQuery, queries)
}

// SearchChunks embeds the query and asks the core for the chunks of the place nearest it.
func (h handler) SearchChunks(ctx context.Context, place searchsource.Place, q searchsource.Query) ([]searchsource.Match, error) {
	matches, err := h.search.Execute(ctx, place, q)
	if err != nil {
		return nil, getRPCError(err)
	}
	return matches, nil
}

func (h handler) embed(ctx context.Context, role model.Role, texts []string) ([][]float32, error) {
	vectors, err := h.embedModel(ctx, role, texts)
	if err != nil {
		return nil, getRPCError(err)
	}
	return vectors, nil
}

func (h handler) embedModel(ctx context.Context, role model.Role, texts []string) ([][]float32, error) {
	vectors, err := h.model.EmbedTexts(ctx, role, texts)
	observeSource(ctx, h.health, err)
	return vectors, err
}

func getRPCError(err error) error {
	if _, isLimit := errors.AsType[ports.LimitReachedError](err); isLimit || errors.Is(err, search.ErrPlaceUnavailable) {
		return rpcerror.New(rpcerror.Unavailable, err)
	}
	if failure, isFailure := errors.AsType[serving.PreconditionError](err); isFailure && failure.Err != nil {
		return rpcerror.New(rpcerror.FailedPrecondition, err)
	}
	return rpcerror.New(rpcerror.Internal, err)
}
