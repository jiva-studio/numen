package search_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/embedqueries"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchpolicy"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	sourcedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/search"
)

func getPluginVault() domain.Vault { return domain.Vault{ID: "01VAULT"} }

func getSourceModel() searchsource.Description {
	return searchsource.Description{Name: "test-model", Width: 4, SourceRecipe: "test"}
}

// stubEmbedder embeds every text as the vector of its length and reports a floor hint.
type stubEmbedder struct {
	mu       sync.Mutex
	model    searchsource.Description
	err      error
	short    bool
	hint     float64
	switchTo *searchsource.Description
	calls    int
	queried  []string
}

func (e *stubEmbedder) Describe() searchsource.Description {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.model
}

func (e *stubEmbedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls++
	if e.err != nil {
		return nil, e.err
	}
	out := make([][]float32, len(texts))
	for i, text := range texts {
		out[i] = []float32{float32(len(text)), 0, 0, 0}
	}
	if e.short {
		out = out[:len(out)-1]
	}
	if e.switchTo != nil {
		e.model = *e.switchTo
	}
	return out, nil
}

// EmbedQueries embeds the texts as queries, and keeps them.
func (e *stubEmbedder) EmbedQueries(ctx context.Context, texts []string) ([][]float32, error) {
	e.mu.Lock()
	e.queried = append(e.queried, texts...)
	e.mu.Unlock()
	return e.Embed(ctx, texts)
}

func (e *stubEmbedder) Concurrency() int { return 1 }
func (e *stubEmbedder) Close() error     { return nil }

func (e *stubEmbedder) GetFloorHint(context.Context) float64 { return e.hint }

// stubSamples answers with n passages of four dimensions, each on a source and a path of its own,
// and records the limit and the recipe it was asked for.
type stubSamples struct {
	vectors      int
	vectorLimit  int
	vectorRecipe string
}

func (s *stubSamples) ListSmallChunkVectors(_ context.Context, _ domain.Vault, recipe string, limit int) ([]searchpolicy.SampledChunk, error) {
	s.vectorLimit, s.vectorRecipe = limit, recipe
	out := make([]searchpolicy.SampledChunk, 0, min(limit, s.vectors))
	for i := range min(limit, s.vectors) {
		out = append(out, searchpolicy.SampledChunk{
			Source: int64(i + 1), Path: fmt.Sprintf("note-%d.md", i+1), Vector: []byte{byte(i), 1, 2, 3},
		})
	}
	return out, nil
}

type stubNearest struct {
	best    float64
	recipes []string
}

func (n *stubNearest) Execute(_ context.Context, _ domain.VaultID, recipe string, _ []float32) (float64, error) {
	n.recipes = append(n.recipes, recipe)
	return n.best, nil
}

type stubProgress struct {
	total, embedded int64
	err             error
}

func (p stubProgress) GetProgress(context.Context, domain.VaultID, string) (int64, int64, error) {
	return p.total, p.embedded, p.err
}

type pluginFloors map[string]float64

func (m pluginFloors) ReadFloor(_ context.Context, v domain.Vault, recipe string) (float64, bool, error) {
	floor, found := m[string(v.ID)+"|"+recipe]
	return floor, found, nil
}

func (m pluginFloors) WriteFloor(_ context.Context, v domain.Vault, recipe string, floor float64) error {
	m[string(v.ID)+"|"+recipe] = floor
	return nil
}

func (m pluginFloors) DeleteFloor(_ context.Context, v domain.Vault, recipe string) error {
	delete(m, string(v.ID)+"|"+recipe)
	return nil
}

type pluginFixture struct {
	deps     search.PluginSearchDeps
	embedder *stubEmbedder
	samples  *stubSamples
	nearest  *stubNearest
	floors   pluginFloors
}

func (f *pluginFixture) search() search.PluginSearch { return search.NewPluginSearch(f.deps) }

func newPluginFixture() *pluginFixture {
	f := &pluginFixture{
		embedder: &stubEmbedder{model: getSourceModel(), hint: 0.4},
		samples:  &stubSamples{vectors: 1500},
		nearest:  &stubNearest{best: 0.7},
		floors:   pluginFloors{},
	}
	f.deps = search.PluginSearchDeps{
		Source:       f.embedder,
		EmbedQueries: embedqueries.New(f.embedder).EmbedTexts,
		Samples:      f.samples,
		Nearest:      f.nearest,
		Progress:     stubProgress{total: 10, embedded: 10},
		Policy:       search.NewFloorPolicy(f.floors, func(ctx context.Context) float64 { return f.embedder.GetFloorHint(ctx) }, nil),
	}
	return f
}

func unitQuery(path string) plugin.SimilarityQuery {
	return plugin.SimilarityQuery{Path: path, Vector: []float32{1, 0, 0, 0}}
}

func TestSampleSimilaritiesCapsTheChunks(t *testing.T) {
	f := newPluginFixture()
	got, err := f.search().SampleSimilarities(t.Context(), getPluginVault(), getSourceModel().Recipe(), []plugin.SimilarityQuery{unitQuery("")})
	if err != nil {
		t.Fatal(err)
	}
	if f.samples.vectorLimit != plugin.MaxSampledChunks || got.ChunkCount != plugin.MaxSampledChunks {
		t.Errorf("asked the index for %d and sampled %d, want %d", f.samples.vectorLimit, got.ChunkCount, plugin.MaxSampledChunks)
	}
	if got.SourceCount != plugin.MaxSampledChunks {
		t.Errorf("%d sources, want %d", got.SourceCount, plugin.MaxSampledChunks)
	}
	if len(got.Rows) != 1 || len(got.Rows[0]) != plugin.MaxSampledChunks {
		t.Fatalf("rows %d, want one of %d similarities", len(got.Rows), plugin.MaxSampledChunks)
	}
	// Chunk i holds {i, 1, 2, 3}: its cosine with the first axis is i / sqrt(i*i + 14).
	for _, i := range []int{0, 1, 100, 127} {
		want := float64(i) / math.Sqrt(float64(i)*float64(i)+14)
		if math.Abs(got.Rows[0][i]-want) > 1e-6 {
			t.Errorf("similarity %d is %v, want %v", i, got.Rows[0][i], want)
		}
	}
}

func TestSampleSimilaritiesIsDeterministic(t *testing.T) {
	f := newPluginFixture()
	queries := []plugin.SimilarityQuery{unitQuery("note-3.md"), {Path: "", Vector: []float32{0.5, 0.5, 0.5, 0.5}}}
	first, err := f.search().SampleSimilarities(t.Context(), getPluginVault(), getSourceModel().Recipe(), queries)
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.search().SampleSimilarities(t.Context(), getPluginVault(), getSourceModel().Recipe(), queries)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Error("two samples of one index differ")
	}
}

func TestSampleSimilaritiesExcludesTheNoteOfTheQuery(t *testing.T) {
	f := newPluginFixture()
	f.samples.vectors = 10
	got, err := f.search().SampleSimilarities(t.Context(), getPluginVault(), getSourceModel().Recipe(), []plugin.SimilarityQuery{
		unitQuery("note-4.md"), unitQuery("missing.md"), unitQuery(""),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Rows[0]) != 9 || len(got.Rows[1]) != 10 || len(got.Rows[2]) != 10 {
		t.Errorf("rows of %d, %d and %d similarities, want 9, 10 and 10", len(got.Rows[0]), len(got.Rows[1]), len(got.Rows[2]))
	}
	if got.ChunkCount != 10 || got.SourceCount != 10 {
		t.Errorf("%d passages from %d sources, want 10 from 10", got.ChunkCount, got.SourceCount)
	}
}

func TestSampleSimilaritiesReturnsAnEmptyRowWithoutAVector(t *testing.T) {
	f := newPluginFixture()
	got, err := f.search().SampleSimilarities(t.Context(), getPluginVault(), getSourceModel().Recipe(), []plugin.SimilarityQuery{{Path: "a.md"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Rows) != 1 || len(got.Rows[0]) != 0 {
		t.Errorf("rows %v, want one empty row", got.Rows)
	}
}

func TestSampleSimilaritiesRejectsAQueryOfAnotherWidth(t *testing.T) {
	f := newPluginFixture()
	_, err := f.search().SampleSimilarities(t.Context(), getPluginVault(), getSourceModel().Recipe(), []plugin.SimilarityQuery{
		{Vector: []float32{1, 0, 0}},
	})
	if !errors.Is(err, plugin.ErrInvalidQuery) {
		t.Errorf("got %v, want ErrInvalidQuery", err)
	}
}

func TestSimilarityQueriesAtLimitAndAfterCancellation(t *testing.T) {
	f := newPluginFixture()
	f.samples.vectors = 1
	queries := make([]plugin.SimilarityQuery, plugin.MaxSampledQueries)
	got, err := f.search().SampleSimilarities(t.Context(), getPluginVault(), getSourceModel().Recipe(), queries)
	if err != nil || len(got.Rows) != len(queries) {
		t.Errorf("sample = %v, %v, want %d rows", got, err, len(queries))
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := f.search().SampleSimilarities(ctx, getPluginVault(), getSourceModel().Recipe(), queries); !errors.Is(err, context.Canceled) {
		t.Errorf("sample = %v, want cancellation", err)
	}
}

func TestPluginSearchRequiresDescribedModelAndEmbedder(t *testing.T) {
	f := newPluginFixture()
	f.embedder.model = searchsource.Description{}
	if _, err := f.search().EmbedTexts(t.Context(), []string{"river"}); !errors.Is(err, plugin.ErrNoSearchSource) {
		t.Errorf("undescribed model = %v, want no search source", err)
	}
	f.embedder.model = getSourceModel()
	f.deps.EmbedQueries = nil
	if _, err := f.search().EmbedTexts(t.Context(), []string{"river"}); !errors.Is(err, plugin.ErrNoSearchSource) {
		t.Errorf("missing embedder = %v, want no search source", err)
	}
}

func TestPluginNearestRequiresPositiveLimit(t *testing.T) {
	f := newPluginFixture()
	f.deps.Places = search.NewFindNearest(storedPlace{})
	for _, limit := range []int{-1, 0, 1} {
		got, err := f.search().FindNearestChunks(t.Context(), getPluginVault(), sourcedomain.NearestQuery{
			Recipe: getSourceModel().Recipe(), Vector: []float32{1, 0, 0, 0}, Limit: limit,
		})
		if err != nil || len(got) != max(limit, 0) {
			t.Errorf("limit %d: got %v, %v", limit, got, err)
		}
	}
}

func TestSampleSimilaritiesCapsTheQueries(t *testing.T) {
	f := newPluginFixture()
	queries := make([]plugin.SimilarityQuery, plugin.MaxSampledQueries+1)
	_, err := f.search().SampleSimilarities(t.Context(), getPluginVault(), getSourceModel().Recipe(), queries)
	if !errors.Is(err, plugin.ErrLimitExceeded) {
		t.Errorf("got %v, want ErrLimitExceeded", err)
	}
	if f.samples.vectorRecipe != "" {
		t.Error("a call over the limit reached the index")
	}
}

func TestACallWithARecipeOfAnotherModelIsRefused(t *testing.T) {
	f := newPluginFixture()
	other := "another|recipe"
	ctx := t.Context()

	if _, err := f.search().SampleSimilarities(ctx, getPluginVault(), other, nil); !errors.Is(err, plugin.ErrRecipeMismatch) {
		t.Errorf("sampling under another recipe gave %v", err)
	}
	if similarity, err := f.search().GetBestSimilarity(ctx, getPluginVault(), other, []float32{1}); similarity != 0 || !errors.Is(err, plugin.ErrRecipeMismatch) {
		t.Errorf("a best similarity under another recipe gave %v", err)
	}
	if _, err := f.search().GetSearchFloor(ctx, getPluginVault(), other); !errors.Is(err, plugin.ErrRecipeMismatch) {
		t.Errorf("a floor read under another recipe gave %v", err)
	}
	if err := f.search().SetSearchFloor(ctx, getPluginVault(), other, 0.5); !errors.Is(err, plugin.ErrRecipeMismatch) {
		t.Errorf("a floor set under another recipe gave %v", err)
	}
	if len(f.floors) != 0 || len(f.nearest.recipes) != 0 || f.samples.vectorRecipe != "" {
		t.Errorf("a refused call reached the index: floors %v, nearest %v, samples %q", f.floors, f.nearest.recipes, f.samples.vectorRecipe)
	}
}

func TestACallThatNeedsAModelIsRefusedWhereThereIsNone(t *testing.T) {
	f := newPluginFixture()
	f.deps.Source = nil
	ctx := t.Context()

	if _, err := f.search().GetEmbeddingState(ctx, getPluginVault()); !errors.Is(err, plugin.ErrNoSearchSource) {
		t.Errorf("state gave %v", err)
	}
	if _, err := f.search().EmbedTexts(ctx, []string{"a"}); !errors.Is(err, plugin.ErrNoSearchSource) {
		t.Errorf("embedding gave %v", err)
	}
	if _, err := f.search().SampleSimilarities(ctx, getPluginVault(), "r", nil); !errors.Is(err, plugin.ErrNoSearchSource) {
		t.Errorf("sampling gave %v", err)
	}
	if err := f.search().SetSearchFloor(ctx, getPluginVault(), "r", 0.5); !errors.Is(err, plugin.ErrNoSearchSource) {
		t.Errorf("setting a floor gave %v", err)
	}
}

func TestAFloorOutsideTheRangeIsRefusedAndStoresNothing(t *testing.T) {
	f := newPluginFixture()
	recipe := getSourceModel().Recipe()
	for _, floor := range []float64{-0.01, 1.0001, 7} {
		if err := f.search().SetSearchFloor(t.Context(), getPluginVault(), recipe, floor); !errors.Is(err, plugin.ErrInvalidFloor) {
			t.Errorf("floor %v gave %v, want ErrInvalidFloor", floor, err)
		}
	}
	if len(f.floors) != 0 {
		t.Errorf("a refused floor was stored: %v", f.floors)
	}
	if err := f.search().SetSearchFloor(t.Context(), getPluginVault(), recipe, 1); err != nil {
		t.Errorf("a floor of one gave %v", err)
	}
}

func TestSettingTheStoredFloorAgainChangesNothingAndZeroRemovesIt(t *testing.T) {
	f := newPluginFixture()
	recipe := getSourceModel().Recipe()
	ctx := t.Context()
	for range 3 {
		if err := f.search().SetSearchFloor(ctx, getPluginVault(), recipe, 0.55); err != nil {
			t.Fatal(err)
		}
	}
	got, err := f.search().GetSearchFloor(ctx, getPluginVault(), recipe)
	if err != nil {
		t.Fatal(err)
	}
	if got.Floor != 0.55 || got.Source != plugin.FloorStored || got.Stored != 0.55 || got.Hint != 0.4 || got.Default != search.DefaultFloor {
		t.Errorf("floor %+v", got)
	}
	if len(f.floors) != 1 {
		t.Errorf("%d floors are stored after three identical sets, want one", len(f.floors))
	}

	if err := f.search().SetSearchFloor(ctx, getPluginVault(), recipe, 0); err != nil {
		t.Fatal(err)
	}
	got, err = f.search().GetSearchFloor(ctx, getPluginVault(), recipe)
	if err != nil {
		t.Fatal(err)
	}
	if got.Floor != 0.4 || got.Source != plugin.FloorModelHint || got.Stored != 0 {
		t.Errorf("after removing the stored floor: %+v, want the hint", got)
	}
	f.embedder.hint = 0
	got, err = f.search().GetSearchFloor(ctx, getPluginVault(), recipe)
	if err != nil {
		t.Fatal(err)
	}
	if got.Floor != search.DefaultFloor || got.Source != plugin.FloorDefault {
		t.Errorf("with no hint: %+v, want the default", got)
	}
}

func TestTheEmbeddingStateIsReadFromTheIndexAtEachCall(t *testing.T) {
	f := newPluginFixture()
	ctx := t.Context()

	f.deps.Progress = stubProgress{total: 10, embedded: 4}
	state, err := f.search().GetEmbeddingState(ctx, getPluginVault())
	if err != nil {
		t.Fatal(err)
	}
	if state.IsReady() || state.Recipe != getSourceModel().Recipe() || state.Model != "test-model" || state.FloorHint != 0.4 ||
		state.ChunkCount != 10 || state.EmbeddedCount != 4 {
		t.Errorf("state while embedding: %+v", state)
	}

	f.deps.Progress = stubProgress{total: 10, embedded: 10}
	for range 2 {
		state, err = f.search().GetEmbeddingState(ctx, getPluginVault())
		if err != nil {
			t.Fatal(err)
		}
		if !state.IsReady() {
			t.Errorf("state once embedded, read again: %+v", state)
		}
	}

	f.deps.Progress = stubProgress{}
	if state, err = f.search().GetEmbeddingState(ctx, getPluginVault()); err != nil || state.IsReady() {
		t.Errorf("an empty vault is ready: %+v (%v)", state, err)
	}

	progressErr := errors.New("index closed")
	f.deps.Progress = stubProgress{err: progressErr}
	if _, err = f.search().GetEmbeddingState(ctx, getPluginVault()); !errors.Is(err, progressErr) {
		t.Errorf("a progress that cannot be read gave %v", err)
	}
}

func TestTextsAreEmbeddedWithinTheLimits(t *testing.T) {
	f := newPluginFixture()
	ctx := t.Context()

	got, err := f.search().EmbedTexts(ctx, []string{"a", "abc"})
	if err != nil || got.Recipe != getSourceModel().Recipe() || len(got.Vectors) != 2 || got.Vectors[1][0] != 3 {
		t.Fatalf("embedded %+v (%v)", got, err)
	}
	empty, err := f.search().EmbedTexts(ctx, nil)
	if err != nil || len(empty.Vectors) != 0 || empty.Recipe != getSourceModel().Recipe() {
		t.Errorf("no texts gave %+v (%v)", empty, err)
	}

	many := make([]string, plugin.MaxEmbeddedTexts+1)
	if _, err := f.search().EmbedTexts(ctx, many); !errors.Is(err, plugin.ErrLimitExceeded) {
		t.Errorf("%d texts gave %v", len(many), err)
	}
	if _, err := f.search().EmbedTexts(ctx, []string{strings.Repeat("x", plugin.MaxEmbeddedBytes+1)}); !errors.Is(err, plugin.ErrLimitExceeded) {
		t.Errorf("a long text gave %v", err)
	}
	atLimit := make([]string, plugin.MaxEmbeddedTexts)
	for i := range atLimit {
		atLimit[i] = strings.Repeat("x", plugin.MaxEmbeddedBytes)
	}
	if _, err := f.search().EmbedTexts(ctx, atLimit); err != nil {
		t.Errorf("texts at the limit gave %v", err)
	}
}

func TestAnEmbeddingThatFailsOrChangesTheModelIsRefused(t *testing.T) {
	ctx := t.Context()

	f := newPluginFixture()
	f.embedder.err = errors.New("the plugin is not running")
	if _, err := f.search().EmbedTexts(ctx, []string{"a"}); !errors.Is(err, plugin.ErrEmbeddingFailed) {
		t.Errorf("a failed embedding gave %v", err)
	}

	f = newPluginFixture()
	f.embedder.short = true
	if _, err := f.search().EmbedTexts(ctx, []string{"a", "b"}); !errors.Is(err, plugin.ErrEmbeddingFailed) {
		t.Errorf("a short answer gave %v", err)
	}

	f = newPluginFixture()
	changed := searchsource.Description{Name: "other-model", Width: 4, SourceRecipe: "other"}
	f.embedder.switchTo = &changed
	if _, err := f.search().EmbedTexts(ctx, []string{"a"}); !errors.Is(err, plugin.ErrRecipeMismatch) {
		t.Errorf("a model that changed during the call gave %v", err)
	}

	f = newPluginFixture()
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	f.embedder.err = context.Canceled
	if _, err := f.search().EmbedTexts(canceled, []string{"a"}); !errors.Is(err, context.Canceled) {
		t.Errorf("a canceled call gave %v, want the cancellation", err)
	}
}

func TestTheBestSimilarityIsReadForTheModelRecipe(t *testing.T) {
	f := newPluginFixture()
	got, err := f.search().GetBestSimilarity(t.Context(), getPluginVault(), getSourceModel().Recipe(), []float32{1, 0, 0, 0})
	if err != nil || got != 0.7 {
		t.Errorf("got %v (%v)", got, err)
	}
	if len(f.nearest.recipes) != 1 || f.nearest.recipes[0] != getSourceModel().Recipe() {
		t.Errorf("the index was asked under %v", f.nearest.recipes)
	}
}

func TestEmbedTextsEmbedsTheTextsAsQueries(t *testing.T) {
	f := newPluginFixture()
	if _, err := f.search().EmbedTexts(t.Context(), []string{"a", "abc"}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"a", "abc"}; !slices.Equal(f.embedder.queried, want) {
		t.Errorf("embedded as queries %q, want %q: the texts of this call are the questions of a plugin", f.embedder.queried, want)
	}
}

// storedPlace is the vectors of a place: three chunks at a similarity of 1, about 0.7 and 0 with the
// first axis.
type storedPlace struct{}

func (storedPlace) FindCoarseCandidates(context.Context, domain.VaultID, sourcedomain.CoarseQuery) ([]domain.ChunkID, error) {
	return []domain.ChunkID{"along", "aslant", "across"}, nil
}

func (storedPlace) ListStoredVectors(context.Context, sourcedomain.StoredVectorQuery) ([]sourcedomain.StoredVector, error) {
	return []sourcedomain.StoredVector{
		{Chunk: "along", Vector: []byte{127, 0, 0, 0}},
		{Chunk: "aslant", Vector: []byte{90, 90, 0, 0}},
		{Chunk: "across", Vector: []byte{0, 127, 0, 0}},
	}, nil
}

func TestTheNearestChunksOfAPlaceStopAtTheFloorOfTheQueryElseAtTheFloorOfTheVault(t *testing.T) {
	for _, tc := range []struct {
		name  string
		floor float64
		want  []domain.ChunkID
	}{
		{"the floor of the query", 0.8, []domain.ChunkID{"along"}},
		{"the hint of the source where the query names none", 0, []domain.ChunkID{"along", "aslant"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newPluginFixture()
			f.deps.Places = search.NewFindNearest(storedPlace{})
			found, err := f.search().FindNearestChunks(t.Context(), getPluginVault(), sourcedomain.NearestQuery{
				Recipe: getSourceModel().Recipe(), Vector: []float32{1, 0, 0, 0}, Limit: 5, Floor: tc.floor,
			})
			if err != nil {
				t.Fatal(err)
			}
			got := make([]domain.ChunkID, len(found))
			for i, one := range found {
				got[i] = one.ChunkID
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("found %v, want %v", got, tc.want)
			}
		})
	}
}

func TestTheNearestChunksOfAPlaceOfAnotherRecipeAreRefused(t *testing.T) {
	f := newPluginFixture()
	f.deps.Places = search.NewFindNearest(storedPlace{})
	_, err := f.search().FindNearestChunks(t.Context(), getPluginVault(), sourcedomain.NearestQuery{Recipe: "other", Vector: []float32{1, 0, 0, 0}, Limit: 5})
	if !errors.Is(err, plugin.ErrRecipeMismatch) {
		t.Errorf("err = %v, want ErrRecipeMismatch", err)
	}
}
