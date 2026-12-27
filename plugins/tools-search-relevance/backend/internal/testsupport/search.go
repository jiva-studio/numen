// Package testsupport holds the stubs of the host the tests of the plugin are built with. Like every call to the
// host, a call with a canceled context returns the error of the context.
package testsupport

import (
	"context"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
)

// ModelName and ModelRecipe are those of the model NewSearch has in use.
const (
	ModelName   = "test-model"
	ModelRecipe = "test|test-model|4|0|mean|int8@0.4"
)

const (
	defaultFloor      = 0.30
	defaultSimilarity = 0.5
)

// Search is the search of one vault. It answers with State, with ChunkCount passages of SourceCount files and with
// Best, and keeps one floor for each recipe. A set StateErr, EmbedErr or SampleErr ends the calls it names. GetVector
// gives the vector of a text and GetRow the similarities of a query. EmbeddedBatches, Queries, ProbeVector and
// FloorWriteCount record what the plugin sent.
type Search struct {
	host.SearchIndex

	State    host.EmbeddingState
	StateErr error

	GetVector func(text string) []float32
	EmbedErr  error

	ChunkCount  int
	SourceCount int
	GetRow      func(query host.SimilarityQuery) []float64
	SampleErr   error
	Best        float64

	EmbeddedBatches [][]string
	Queries         []host.SimilarityQuery
	ProbeVector     []float32
	FloorWriteCount int
	floors          map[string]float64
}

// NewSearch returns the search of an embedded vault of 60 passages of 3 files, each at a similarity of 0.5 to every
// title. The model reports the hint as its starting floor.
func NewSearch(hint float64) *Search {
	search := &Search{
		SearchIndex: nil,
		State:       host.EmbeddingState{Recipe: ModelRecipe, Model: ModelName, FloorHint: hint, IsReady: true}, StateErr: nil,
		GetVector: func(string) []float32 { return []float32{1, 0, 0, 0} }, EmbedErr: nil,
		ChunkCount: 60, SourceCount: 3, GetRow: nil, SampleErr: nil, Best: 0,
		EmbeddedBatches: nil, Queries: nil, ProbeVector: nil, FloorWriteCount: 0, floors: map[string]float64{},
	}
	search.GetRow = func(host.SimilarityQuery) []float64 {
		return slices.Repeat([]float64{defaultSimilarity}, search.ChunkCount)
	}
	return search
}

// SetModel puts another model in use. The floors of the first one stay.
func (s *Search) SetModel(name, recipe string, hint float64) {
	s.State.Model, s.State.Recipe, s.State.FloorHint = name, recipe, hint
}

// GetStoredFloor returns the floor set for the recipe, and false when none is.
func (s *Search) GetStoredFloor(recipe string) (float64, bool) {
	floor, isStored := s.floors[recipe]
	return floor, isStored
}

func (s *Search) GetEmbeddingState(ctx context.Context) (host.EmbeddingState, error) {
	if err := ctx.Err(); err != nil {
		return host.EmbeddingState{}, err
	}
	return s.State, s.StateErr
}

func (s *Search) EmbedTexts(ctx context.Context, texts []string) (host.EmbeddedTexts, error) {
	if err := ctx.Err(); err != nil {
		return host.EmbeddedTexts{}, err
	}
	if s.EmbedErr != nil {
		return host.EmbeddedTexts{}, s.EmbedErr
	}
	s.EmbeddedBatches = append(s.EmbeddedBatches, slices.Clone(texts))
	vectors := make([][]float32, len(texts))
	for i, text := range texts {
		vectors[i] = s.GetVector(text)
	}
	return host.EmbeddedTexts{Recipe: s.State.Recipe, Vectors: vectors}, nil
}

// SampleSimilarities refuses a recipe other than the one in use.
func (s *Search) SampleSimilarities(ctx context.Context, recipe string, queries []host.SimilarityQuery) (host.SimilaritySample, error) {
	if err := ctx.Err(); err != nil {
		return host.SimilaritySample{}, err
	}
	if s.SampleErr != nil {
		return host.SimilaritySample{}, s.SampleErr
	}
	if recipe != s.State.Recipe {
		return host.SimilaritySample{}, host.ErrRecipeMismatch
	}
	s.Queries = append(s.Queries, queries...)
	rows := make([][]float64, len(queries))
	for i, query := range queries {
		rows[i] = s.GetRow(query)
	}
	return host.SimilaritySample{ChunkCount: s.ChunkCount, SourceCount: s.SourceCount, Rows: rows}, nil
}

// GetBestSimilarity refuses a recipe other than the one in use.
func (s *Search) GetBestSimilarity(ctx context.Context, recipe string, query []float32) (float64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if recipe != s.State.Recipe {
		return 0, host.ErrRecipeMismatch
	}
	s.ProbeVector = query
	return s.Best, nil
}

// GetSearchFloor returns the stored floor, else the hint of the model, else the default.
func (s *Search) GetSearchFloor(ctx context.Context, recipe string) (host.SearchFloor, error) {
	if err := ctx.Err(); err != nil {
		return host.SearchFloor{}, err
	}
	floor := host.SearchFloor{
		Floor: defaultFloor, Source: host.FloorFromDefault,
		Stored: s.floors[recipe], Hint: s.State.FloorHint, Default: defaultFloor,
	}
	if floor.Hint > 0 {
		floor.Floor, floor.Source = floor.Hint, host.FloorFromModelHint
	}
	if floor.Stored > 0 {
		floor.Floor, floor.Source = floor.Stored, host.FloorFromStore
	}
	return floor, nil
}

// SetSearchFloor stores the floor, or removes the stored one when it is zero.
func (s *Search) SetSearchFloor(ctx context.Context, recipe string, floor float64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.FloorWriteCount++
	if floor == 0 {
		delete(s.floors, recipe)
		return nil
	}
	s.floors[recipe] = floor
	return nil
}
