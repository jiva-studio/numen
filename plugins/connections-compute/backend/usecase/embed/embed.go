// Package embed turns texts into vectors on the Compute server with the session of this device.
package embed

import (
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/embedding"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/ports"
)

// Deps are what the embedding needs.
type Deps struct {
	Sessions ports.AccessSessions
	Server   ports.Embedder
	Clock    ports.Clock
}

// Embed makes the vectors of the model of the Compute server. Each call goes to the server address its session was
// opened for. A call the server refused the token of is sent once more after a new sign-in.
type Embed struct {
	deps  Deps
	model embedding.Model
}

// New returns the embedding over the dependencies.
func New(deps Deps) *Embed {
	return &Embed{deps: deps, model: embedding.GetComputeModel()}
}

// GetModel returns the model the answers of EmbedTexts are checked against.
func (u *Embed) GetModel() embedding.Model {
	return u.model
}

// GetWaitUntil returns how long from now the Compute server refuses calls when its limit holds until the time.
func (u *Embed) GetWaitUntil(until time.Time) time.Duration {
	return max(until.Sub(u.deps.Clock.Now()), 0)
}

// EmbedTexts returns one vector for each text, in order. The texts are sent as they are: what the model expects
// before a text is added by the caller.
func (u *Embed) EmbedTexts(ctx context.Context, texts []string) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, ctx.Err()
	}
	batch := embedding.Batch{Model: u.model.Name, Texts: texts}
	answer, err := u.embedBatch(ctx, batch)
	if err != nil {
		return nil, err
	}
	if err := u.model.CheckVectors(answer.Model, answer.Vectors, len(texts)); err != nil {
		return nil, err
	}
	return answer.Vectors, nil
}

func (u *Embed) embedBatch(ctx context.Context, batch embedding.Batch) (embedding.Vectors, error) {
	access, err := u.deps.Sessions.GetAccess(ctx)
	if err != nil {
		return embedding.Vectors{}, err
	}
	answer, err := u.deps.Server.EmbedTexts(ctx, access.Addresses.Server, access.Token, batch)
	if !errors.Is(err, session.ErrUnauthenticated) {
		return answer, err
	}
	if err := u.deps.Sessions.Refresh(ctx, access.Token); err != nil {
		return embedding.Vectors{}, err
	}
	if access, err = u.deps.Sessions.GetAccess(ctx); err != nil {
		return embedding.Vectors{}, err
	}
	return u.deps.Server.EmbedTexts(ctx, access.Addresses.Server, access.Token, batch)
}
