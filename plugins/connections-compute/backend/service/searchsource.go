package service

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/rpcerror"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/searchsource"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/embedding"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/usecase/embed"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/usecase/search"
)

const (
	// sourceName is what a person knows the vectors of the source by.
	sourceName = "Numen Compute"
	// sourceConcurrency is how many calls of IndexTexts the source answers at once: each is a call of the server.
	sourceConcurrency = 1
	// sourceChunkTokens is the most tokens of a chunk the core cuts, well within the tokens the model reads with
	// the prefix.
	sourceChunkTokens = 256
)

// sourceHandler answers the calls of the search source service: the server makes the vectors of the texts of
// chunks and of queries, and the index of the core finds the chunks nearest a query. Only the texts and their
// order leave this device; the paths, chunk ids and version ids stay.
type sourceHandler struct {
	embed  *embed.Embed
	search *search.Chunks
}

// Describe describes the vectors of the model of the Compute server.
func (h sourceHandler) Describe(context.Context) (searchsource.Description, error) {
	model := embedding.GetComputeModel()
	return searchsource.Description{
		Name: sourceName, Recipe: model.GetRecipe(), Width: checkedint.ClampInt32(model.Dimensions), ChunkTokens: sourceChunkTokens,
		Concurrency: sourceConcurrency, FloorHint: model.FloorHint,
	}, nil
}

// IndexTexts returns one vector for each text, made for the text as a passage that is searched. A reached limit
// of the account pauses the indexing until the limit resets.
func (h sourceHandler) IndexTexts(ctx context.Context, _ searchsource.Place, texts []searchsource.Text) ([][]float32, error) {
	plain := make([]string, len(texts))
	for i, one := range texts {
		plain[i] = one.Text
	}
	vectors, err := h.embed.IndexTexts(ctx, plain)
	if limit, isLimit := errors.AsType[session.LimitReachedError](err); isLimit {
		return nil, &searchsource.PauseError{Until: limit.Until}
	}
	if err != nil {
		return nil, getSourceError(ctx, err)
	}
	return vectors, nil
}

// EmbedQueries returns one vector for each query.
func (h sourceHandler) EmbedQueries(ctx context.Context, queries []string) ([][]float32, error) {
	vectors, err := h.embed.EmbedQueries(ctx, queries)
	if err != nil {
		return nil, getSourceError(ctx, err)
	}
	return vectors, nil
}

// SearchChunks has the server embed the query and asks the core for the chunks of the place nearest it.
func (h sourceHandler) SearchChunks(ctx context.Context, place searchsource.Place, q searchsource.Query) ([]searchsource.Match, error) {
	matches, err := h.search.Execute(ctx, place, q)
	if err != nil {
		return nil, getSourceError(ctx, err)
	}
	return matches, nil
}

func getSourceError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return rpcerror.New(rpcerror.Canceled, ctx.Err())
	}
	for _, precondition := range []struct {
		err     error
		message string
	}{
		{session.ErrNoIdentity, "Numen Compute needs the identity of this device. Create or restore it in Settings, Identity."},
		{session.ErrUpdateRequired, "Numen Compute needs a newer version of Numen. Update Numen."},
		{embedding.ErrModelChanged, "Numen Compute makes its vectors with another model now. Update Numen."},
		{session.ErrInsecureAddress, "The address of a Numen Compute server must start with https://, or be an http address on this computer."},
	} {
		if errors.Is(err, precondition.err) {
			return rpcerror.New(rpcerror.FailedPrecondition, errors.New(precondition.message))
		}
	}
	return rpcerror.New(rpcerror.Unavailable, err)
}
