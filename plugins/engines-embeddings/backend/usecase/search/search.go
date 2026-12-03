// Package search answers a search of a place with the chunks nearest a query: it embeds the query,
// keeping the vectors of the queries it embedded before, and asks the index of the place.
package search

import (
	"context"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	hostdomain "github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/rpcerror"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/searchsource"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/querycache"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/ports"
)

// Chunks finds the chunks of a place nearest a query.
type Chunks struct {
	embed   ports.EmbedTexts
	places  ports.OpenPlace
	queries *querycache.Cache
}

// NewChunks builds the search over what embeds the queries and what opens the index of a place.
func NewChunks(embed ports.EmbedTexts, places ports.OpenPlace) Chunks {
	return Chunks{embed: embed, places: places, queries: querycache.New(querycache.DefaultCapacity)}
}

// Execute embeds the query, or takes its vector from the queries embedded before for the same
// recipe, and returns the chunks of the place nearest it.
func (u Chunks) Execute(ctx context.Context, place searchsource.Place, q searchsource.Query) ([]searchsource.Match, error) {
	vector, err := u.getQueryVector(ctx, place.Recipe, q.Text)
	if err != nil {
		return nil, err
	}
	index, err := u.places(place.VaultID)
	if err != nil {
		return nil, rpcerror.New(rpcerror.Unavailable, err)
	}
	kinds := make([]hostdomain.SourceKind, len(q.Kinds))
	for i, kind := range q.Kinds {
		kinds[i] = hostdomain.SourceKind(kind)
	}
	found, err := index.FindNearestChunks(ctx, host.NearestQuery{
		Recipe: place.Recipe, Vector: vector, Limit: q.Limit, Kinds: kinds, PathPrefix: q.PathPrefix, Floor: q.Floor,
	})
	if err != nil {
		return nil, fmt.Errorf("find the nearest passages: %w", err)
	}
	matches := make([]searchsource.Match, len(found))
	for i, one := range found {
		matches[i] = searchsource.Match{ChunkID: one.ChunkID, Score: one.Similarity}
	}
	return matches, nil
}

func (u Chunks) getQueryVector(ctx context.Context, recipe, query string) ([]float32, error) {
	if cached, ok := u.queries.Get(recipe, query); ok {
		return cached, nil
	}
	vectors, err := u.embed(ctx, model.RoleQuery, []string{query})
	if err != nil {
		return nil, err
	}
	if len(vectors) != 1 {
		return nil, fmt.Errorf("the model answered with %d vectors for one query", len(vectors))
	}
	u.queries.Put(recipe, query, vectors[0])
	return vectors[0], nil
}
