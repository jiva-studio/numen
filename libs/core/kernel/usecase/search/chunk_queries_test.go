package search_test

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/chunk"
	sourcedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/search"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// chunkQueries is the groups of chunk queries of an index, asked through one value.
type chunkQueries struct {
	*chunk.Files
	*chunk.Search
	*chunk.Vectors
}

func queriesOf(db *index.DB) chunkQueries {
	return chunkQueries{db.Chunks().Files(), db.Chunks().Search(), db.Chunks().Vectors()}
}

// FindNearest runs the search by meaning over the index and returns the search results enclosing the chunks it finds.
func (c chunkQueries) FindNearest(ctx context.Context, vaultID domain.VaultID, q sourcedomain.NearestQuery) ([]domain.SearchResult, error) {
	matches, err := search.NewFindNearest(c.Search).Execute(ctx, vaultID, q)
	if err != nil {
		return nil, err
	}
	chunks := make([]domain.ChunkID, len(matches))
	for i, one := range matches {
		chunks[i] = one.ChunkID
	}
	return c.Search.GetEnclosingResults(ctx, vaultID, chunks)
}

// GetBestSimilarity reads the similarity of the search result nearest the query.
func (c chunkQueries) GetBestSimilarity(ctx context.Context, vaultID domain.VaultID, recipe string, query []float32) (float64, error) {
	return search.NewGetBestSimilarity(c.Search).Execute(ctx, vaultID, recipe, query)
}
