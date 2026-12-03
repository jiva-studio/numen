package search

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	sourcedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// EmbedTexts embeds texts as queries of the search source described by describe.
type EmbedTexts func(ctx context.Context, describe func() searchsource.Description, texts []string) (plugin.EmbeddedTexts, error)

// ModelSource is the search source that fills the index.
type ModelSource interface {
	// Describe is the description every vector this source returns belongs to.
	Describe() searchsource.Description
}

// BestSimilarityReader reads the similarity of the best chunk of a vault to a vector.
type BestSimilarityReader interface {
	// Execute returns the cosine similarity of the chunk of the vault nearest the query vector
	// under the recipe, and zero where there is none.
	Execute(ctx context.Context, vaultID domain.VaultID, recipe string, query []float32) (float64, error)
}

// NearestFinder finds the small chunks of a vault nearest a vector.
type NearestFinder interface {
	Execute(ctx context.Context, vaultID domain.VaultID, q sourcedomain.NearestQuery) ([]searchsource.Match, error)
}

// IndexStatsReader reads what the index holds for a vault, with the search source in use.
type IndexStatsReader interface {
	Execute(ctx context.Context, v domain.Vault, model searchsource.Description) (plugin.IndexStats, error)
}

// SearchFloors decides and stores the floors of the vaults.
type SearchFloors interface {
	Get(ctx context.Context, v domain.Vault, recipe string) EffectiveFloor
	GetFloor(ctx context.Context, v domain.Vault, recipe string) float64
	GetEmbeddingState(ctx context.Context, v domain.Vault, progress Progress, model searchsource.Description) (plugin.EmbeddingState, error)
	Set(ctx context.Context, v domain.Vault, recipe string, floor float64) error
}

// PluginSearchDeps are the index of the installation and the search source that fills it, which PluginSearch lends
// to the plugins with the search floors of the vaults. A call that needs the search source fails with
// plugin.ErrNoSearchSource where there is none, and a call that names a recipe other than the one of the source
// fails with plugin.ErrRecipeMismatch.
type PluginSearchDeps struct {
	Source       ModelSource
	EmbedQueries EmbedTexts
	Samples      Samples
	Nearest      BestSimilarityReader
	Places       NearestFinder
	Progress     Progress
	Stats        IndexStatsReader
	Policy       SearchFloors
}

// PluginSearch is the search of the plugins over PluginSearchDeps.
type PluginSearch struct{ d PluginSearchDeps }

// NewPluginSearch returns the search of the plugins over the deps.
func NewPluginSearch(d PluginSearchDeps) PluginSearch { return PluginSearch{d: d} }

func (s PluginSearch) describe() (searchsource.Description, error) {
	if s.d.Source == nil {
		return searchsource.Description{}, plugin.ErrNoSearchSource
	}
	described := s.d.Source.Describe()
	if !described.IsDescribed() {
		return searchsource.Description{}, plugin.ErrNoSearchSource
	}
	return described, nil
}

func (s PluginSearch) getRecipe() (string, error) {
	described, err := s.describe()
	if err != nil {
		return "", err
	}
	return described.Recipe(), nil
}

func (s PluginSearch) checkRecipe(recipe string) error {
	current, err := s.getRecipe()
	if err != nil {
		return err
	}
	if recipe != current {
		return fmt.Errorf("%w: %q is not %q", plugin.ErrRecipeMismatch, recipe, current)
	}
	return nil
}

// GetEmbeddingState reads the search source in use and the progress of the vault under it from the index.
func (s PluginSearch) GetEmbeddingState(ctx context.Context, v domain.Vault) (plugin.EmbeddingState, error) {
	described, err := s.describe()
	if err != nil {
		return plugin.EmbeddingState{}, err
	}
	return s.d.Policy.GetEmbeddingState(ctx, v, s.d.Progress, described)
}

// GetIndexStats reads what the index holds for the vault and the space it takes, with the search source in use.
func (s PluginSearch) GetIndexStats(ctx context.Context, v domain.Vault) (plugin.IndexStats, error) {
	described, err := s.describe()
	if err != nil {
		return plugin.IndexStats{}, err
	}
	return s.d.Stats.Execute(ctx, v, described)
}

// EmbedTexts embeds the texts as queries of the search source in use. More than MaxEmbeddedTexts texts, or
// a text longer than MaxEmbeddedBytes, returns ErrLimitExceeded.
func (s PluginSearch) EmbedTexts(ctx context.Context, texts []string) (plugin.EmbeddedTexts, error) {
	if _, err := s.describe(); err != nil || s.d.EmbedQueries == nil {
		return plugin.EmbeddedTexts{}, plugin.ErrNoSearchSource
	}
	return s.d.EmbedQueries(ctx, s.d.Source.Describe, texts)
}

// SampleSimilarities compares each query with the sampled small chunks of the vault. At most
// MaxSampledQueries queries are taken, else ErrLimitExceeded. A query whose dimension count differs
// from a chunk's returns ErrInvalidQuery.
func (s PluginSearch) SampleSimilarities(ctx context.Context, v domain.Vault, recipe string, queries []plugin.SimilarityQuery) (plugin.SimilaritySample, error) {
	if err := s.checkRecipe(recipe); err != nil {
		return plugin.SimilaritySample{}, err
	}
	return SampleSimilarities(ctx, s.d.Samples, v, recipe, queries)
}

// GetBestSimilarity is the similarity of the chunk of the vault nearest the query.
func (s PluginSearch) GetBestSimilarity(ctx context.Context, v domain.Vault, recipe string, query []float32) (float64, error) {
	if err := s.checkRecipe(recipe); err != nil {
		return 0, err
	}
	return s.d.Nearest.Execute(ctx, v.ID, recipe, query)
}

// FindNearestChunks returns the small chunks of the vault nearest the vector under the recipe of the place,
// nearest first, at or above the floor the query names, else the effective floor of the vault. A query
// with no positive limit finds nothing, where FindNearest refuses it.
func (s PluginSearch) FindNearestChunks(ctx context.Context, v domain.Vault, q sourcedomain.NearestQuery) ([]searchsource.Match, error) {
	if err := s.checkRecipe(q.Recipe); err != nil {
		return nil, err
	}
	if q.Limit <= 0 {
		return nil, nil
	}
	if q.Floor <= 0 {
		q.Floor = s.d.Policy.GetFloor(ctx, v, q.Recipe)
	}
	return s.d.Places.Execute(ctx, v.ID, q)
}

// GetSearchFloor is the floor a search applies to the vault under the recipe.
func (s PluginSearch) GetSearchFloor(ctx context.Context, v domain.Vault, recipe string) (plugin.SearchFloor, error) {
	if err := s.checkRecipe(recipe); err != nil {
		return plugin.SearchFloor{}, err
	}
	got := s.d.Policy.Get(ctx, v, recipe)
	return plugin.SearchFloor{
		Floor: got.Floor, Source: getFloorSource(got.Source),
		Stored: got.Stored, Hint: got.Hint, Default: got.Default,
	}, nil
}

// SetSearchFloor stores the floor of the vault under the recipe. A floor outside the range returns
// plugin.ErrInvalidFloor.
func (s PluginSearch) SetSearchFloor(ctx context.Context, v domain.Vault, recipe string, floor float64) error {
	if err := s.checkRecipe(recipe); err != nil {
		return err
	}
	if err := s.d.Policy.Set(ctx, v, recipe, floor); err != nil {
		if errors.Is(err, ErrInvalidFloor) {
			return fmt.Errorf("%w: %w", plugin.ErrInvalidFloor, err)
		}
		return err
	}
	return nil
}

func getFloorSource(source FloorSourceKind) plugin.FloorSource {
	switch source {
	case FloorFromStore:
		return plugin.FloorStored
	case FloorFromModel:
		return plugin.FloorModelHint
	default:
		return plugin.FloorDefault
	}
}
