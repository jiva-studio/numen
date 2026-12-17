package service

import (
	"context"
	"errors"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/embedding"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/ports"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/usecase/embed"
)

// pluginID is the id of this plugin, which the source of a profile starts with.
const pluginID = "md.numen.connections.compute"

// provider answers llm.embed and llm.profile for a connection of Numen Compute. Only the texts of a call leave
// this device.
type provider struct {
	embed  *embed.Embed
	clock  ports.Clock
	server func() string
}

func (p *provider) roles() connection.Provider {
	return llm.Provide(nil, llm.Roles{
		Completer: nil, Chatter: nil, Embedder: p, Reranker: nil, Profiler: p, Models: nil, Reasoning: nil,
	})
}

// Embed asks the Compute server for one vector for each text.
func (p *provider) Embed(ctx context.Context, _ connection.Call, request *llm.EmbedRequest) (*llm.EmbedResult, error) {
	vectors, err := p.embed.EmbedTexts(ctx, request.GetTexts())
	if err != nil {
		return nil, p.getFailure(ctx, err)
	}
	result := &llm.EmbedResult{Vectors: make([]*llm.Vector, len(vectors))}
	for i, one := range vectors {
		result.Vectors[i] = &llm.Vector{Values: one}
	}
	return result, nil
}

// GetProfile returns the profile of the model of the Compute server, with the prefixes the model expects. The
// source names the address of the server, so vectors of another server are not mixed with these.
func (p *provider) GetProfile(_ context.Context, call connection.Call) (*llm.Profile, error) {
	model := p.embed.GetModel()
	return &llm.Profile{
		Model: model.Name, Source: pluginID + "/" + call.Type + " " + strings.TrimSuffix(p.server(), "/"), Pooling: model.Pooling,
		QueryPrefix: model.QueryPrefix, DocumentPrefix: model.DocumentPrefix,
		Width: checkedint.ClampInt32(model.Dimensions), MaxTokens: checkedint.ClampInt32(model.MaxTokens),
	}, nil
}

// getFailure maps an error of the embedding to the failure the core reads. A reached limit sets the connection
// aside until reset_at of the server; a refused session, a device without an identity and a server that does
// not answer set it aside for a while; settings or a version of Numen the server cannot serve stop the call.
func (p *provider) getFailure(ctx context.Context, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if limit, isLimit := errors.AsType[session.LimitReachedError](err); isLimit {
		return connection.NewTryNextError(connection.ReasonRateLimited, limit.Until.Sub(p.clock.Now()))
	}
	for _, stop := range []error{session.ErrUpdateRequired, session.ErrInsecureAddress, embedding.ErrModelChanged} {
		if errors.Is(err, stop) {
			return connection.NewStopError(connection.ReasonInvalidRequest)
		}
	}
	for _, unavailable := range []error{session.ErrUnreachable, session.ErrUnauthenticated, session.ErrNoIdentity} {
		if errors.Is(err, unavailable) {
			return connection.NewTryNextError(connection.ReasonUnavailable, 0)
		}
	}
	return connection.NewStopError(connection.ReasonUnavailable)
}
