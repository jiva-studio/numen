// Package search answers a search of a place with the chunks nearest a query: the server embeds the query and the
// index of the core finds the chunks, so only the query leaves this device.
package search

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	hostdomain "github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/searchsource"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/ports"
)

// ErrPlaceUnavailable means the index of the place could not be opened.
var ErrPlaceUnavailable = errors.New("the index of the place is unavailable")

// Chunks finds the chunks of a place nearest a query.
type Chunks struct {
	queries ports.QueryEmbedder
	places  ports.OpenPlace
}

// New returns the search over the embedding of queries and the index of the places.
func New(queries ports.QueryEmbedder, places ports.OpenPlace) *Chunks {
	return &Chunks{queries: queries, places: places}
}

// Execute returns the chunks of the place nearest the query, nearest first.
func (u *Chunks) Execute(ctx context.Context, place searchsource.Place, q searchsource.Query) ([]searchsource.Match, error) {
	vectors, err := u.queries.EmbedQueries(ctx, []string{q.Text})
	if err != nil {
		return nil, err
	}
	index, err := u.places(place.VaultID)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrPlaceUnavailable, err)
	}
	kinds := make([]hostdomain.SourceKind, len(q.Kinds))
	for i, kind := range q.Kinds {
		kinds[i] = hostdomain.SourceKind(kind)
	}
	found, err := index.FindNearestChunks(ctx, host.NearestQuery{
		Recipe: place.Recipe, Vector: vectors[0], Limit: q.Limit, Kinds: kinds, PathPrefix: q.PathPrefix, Floor: q.Floor,
	})
	if err != nil {
		return nil, fmt.Errorf("find the nearest chunks: %w", err)
	}
	matches := make([]searchsource.Match, len(found))
	for i, one := range found {
		matches[i] = searchsource.Match{ChunkID: one.ChunkID, Score: one.Similarity}
	}
	return matches, nil
}
