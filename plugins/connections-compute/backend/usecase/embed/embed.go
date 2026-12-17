// Package embed turns the texts of chunks and search queries into vectors on the Compute server, in batches of
// bounded size, with the session of this device.
package embed

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/embedding"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/ports"
)

// Deps are what the embedding needs.
type Deps struct {
	Sessions ports.Sessions
	Server   ports.Embedder
	IDs      ports.RequestIDs
}

// Embed makes the vectors of the model of the Compute server.
type Embed struct {
	deps  Deps
	model embedding.Model
}

// New returns the embedding over the dependencies.
func New(deps Deps) *Embed {
	return &Embed{deps: deps, model: embedding.GetComputeModel()}
}

// IndexTexts returns one vector for each text of a chunk, in order.
func (u *Embed) IndexTexts(ctx context.Context, texts []string) ([][]float32, error) {
	return u.embed(ctx, embedding.PurposePassage, texts)
}

// EmbedQueries returns one vector for each search query, in order.
func (u *Embed) EmbedQueries(ctx context.Context, queries []string) ([][]float32, error) {
	return u.embed(ctx, embedding.PurposeQuery, queries)
}

func (u *Embed) embed(ctx context.Context, purpose embedding.Purpose, texts []string) ([][]float32, error) {
	prepared := embedding.PrepareTexts(purpose, texts)
	vectors := make([][]float32, 0, len(texts))
	for start := 0; start < len(prepared); start += embedding.MaxBatch {
		batch := embedding.Batch{
			RequestID: u.deps.IDs.NewRequestID(), Purpose: purpose,
			Texts: prepared[start:min(start+embedding.MaxBatch, len(prepared))],
		}
		answer, err := u.embedBatch(ctx, batch)
		if err != nil {
			return nil, err
		}
		if err := u.model.CheckVectors(answer.Model, answer.Vectors, len(batch.Texts)); err != nil {
			return nil, err
		}
		vectors = append(vectors, answer.Vectors...)
	}
	return vectors, nil
}

// embedBatch sends the batch with the token of the session, and once more under the same request id after a
// sign-in when the server refused the token.
func (u *Embed) embedBatch(ctx context.Context, batch embedding.Batch) (embedding.Vectors, error) {
	token, err := u.deps.Sessions.GetToken(ctx)
	if err != nil {
		return embedding.Vectors{}, err
	}
	answer, err := u.deps.Server.EmbedTexts(ctx, token, batch)
	if !errors.Is(err, session.ErrUnauthenticated) {
		return answer, err
	}
	if err := u.deps.Sessions.Refresh(ctx, token); err != nil {
		return embedding.Vectors{}, err
	}
	if token, err = u.deps.Sessions.GetToken(ctx); err != nil {
		return embedding.Vectors{}, err
	}
	return u.deps.Server.EmbedTexts(ctx, token, batch)
}
