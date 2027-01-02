package indexing_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/sourcefake"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// announcing is an embedder whose model changes when its plugin says so.
type announcing struct {
	model     searchsource.Description
	listeners []func()
}

func (a *announcing) Describe() searchsource.Description { return a.model }

func (*announcing) Embed(context.Context, []string) ([][]float32, error) { return nil, nil }

func (*announcing) Close() error { return nil }

func (a *announcing) OnModelChange(fn func()) { a.listeners = append(a.listeners, fn) }

func (a *announcing) change(model searchsource.Description) {
	a.model = model
	for _, fn := range a.listeners {
		fn()
	}
}

// silent is an embedder that cannot announce a change.
type silent struct{}

func (silent) Describe() searchsource.Description { return searchsource.Description{} }

func (silent) Embed(context.Context, []string) ([][]float32, error) { return nil, nil }

func (silent) Close() error { return nil }

func watched(embedder *announcing) *sourcefake.Source {
	source := sourcefake.Wrap(embedder)
	source.Watch = embedder.OnModelChange
	return source
}

func newChunking(tokens int) *announcing {
	return &announcing{model: searchsource.Description{Name: "first", Width: 8, SourceRecipe: "mean", ChunkTokens: tokens}}
}

func watchChunkSizes(embedder *announcing, sizes ...int) []bool {
	var changed []bool
	indexing.NewEmbedding(watched(embedder), watched(embedder), nil).SubscribeModelChange(func(isChunkSizeChanged bool) {
		changed = append(changed, isChunkSizeChanged)
	})
	for _, tokens := range sizes {
		next := embedder.model
		next.ChunkTokens = tokens
		embedder.change(next)
	}
	return changed
}

func TestANewChunkSizeIsAnnouncedAsAChange(t *testing.T) {
	t.Parallel()
	got := watchChunkSizes(newChunking(256), 128)

	if len(got) != 1 || !got[0] {
		t.Errorf("announced %v for 256 then 128, want one change", got)
	}
}

func TestAChunkSizeThatStaysIsNotAChange(t *testing.T) {
	t.Parallel()
	embedder := newChunking(256)
	var changed []bool
	indexing.NewEmbedding(watched(embedder), watched(embedder), nil).SubscribeModelChange(func(isChunkSizeChanged bool) {
		changed = append(changed, isChunkSizeChanged)
	})

	embedder.change(embedder.model)
	other := embedder.model
	other.Name = "second"
	embedder.change(other)

	if len(changed) != 2 || changed[0] || changed[1] {
		t.Errorf("announced %v for a model that kept its chunk size, want no change", changed)
	}
}

func TestEachChangeOfTheChunkSizeIsComparedWithTheOneBefore(t *testing.T) {
	t.Parallel()
	got := watchChunkSizes(newChunking(256), 128, 128, 256)

	want := []bool{true, false, true}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Errorf("announced %v for 256, 128, 128, 256; want %v", got, want)
	}
}

func TestAChunkSizeThatBecomesKnownIsAChange(t *testing.T) {
	t.Parallel()
	got := watchChunkSizes(newChunking(0), 256)

	if len(got) != 1 || !got[0] {
		t.Errorf("announced %v for a size that became known, want one change", got)
	}
}

func TestAnEmbedderThatAnnouncesNothingIsNotFollowed(t *testing.T) {
	t.Parallel()
	var absent *indexing.EmbeddingSetup
	absent.SubscribeModelChange(func(bool) { t.Error("a window without an embedder announced a change") })
	indexing.NewEmbedding(sourcefake.Wrap(silent{}), nil, nil).SubscribeModelChange(func(bool) { t.Error("a silent embedder announced a change") })
}

type modelProgress struct {
	vault       domain.VaultID
	recipe      string
	model       string
	modelRecipe string
	err         error
}

func (p *modelProgress) GetProgress(_ context.Context, vault domain.VaultID, recipe string) (int64, int64, error) {
	p.vault, p.recipe = vault, recipe
	return 12, 5, p.err
}

func (p *modelProgress) RecordModel(name, recipe string) {
	p.model, p.modelRecipe = name, recipe
}

func TestEmbeddingReportsUnavailableProgress(t *testing.T) {
	t.Parallel()
	for _, setup := range []*indexing.EmbeddingSetup{nil, indexing.NewEmbedding(nil, nil, nil)} {
		if name, recipe := setup.Describe(); name != "" || recipe != "" {
			t.Errorf("description = %q, %q", name, recipe)
		}
		if setup.HasProgress() {
			t.Error("progress reported without a counter")
		}
		if progress, err := setup.CountProgress(t.Context(), "v1", "recipe"); progress != (indexing.EmbeddingProgress{}) || !errors.Is(err, indexing.ErrNoProgress) {
			t.Errorf("progress = %v, error = %v", progress, err)
		}
		if _, err := indexing.NewVectorCounts(setup, nil).Execute(t.Context(), domain.Vault{ID: "v1"}); !errors.Is(err, indexing.ErrNoProgress) {
			t.Errorf("vector count error = %v", err)
		}
	}
}

func TestEmbeddingReportsModelAndCounts(t *testing.T) {
	t.Parallel()
	model := newChunking(128)
	counts := &modelProgress{}
	setup := indexing.NewEmbedding(watched(model), nil, counts)
	if name, recipe := setup.Describe(); name != model.model.String() || recipe != model.model.Recipe() {
		t.Errorf("description = %q, %q", name, recipe)
	}
	if !setup.HasProgress() {
		t.Error("progress unavailable with a counter")
	}
	progress, err := indexing.NewVectorCounts(setup, counts).Execute(t.Context(), domain.Vault{ID: "v1"})
	if counts.model != model.model.String() || counts.modelRecipe != model.model.Recipe() {
		t.Errorf("recorded model = %q, recipe = %q", counts.model, counts.modelRecipe)
	}
	if err != nil || progress.TotalCount != 12 || progress.EmbeddedCount != 5 || counts.vault != "v1" || counts.recipe != model.model.Recipe() {
		t.Errorf("progress = %v, counter = %v, error = %v", progress, counts, err)
	}
	counts.err = errors.New("counter unavailable")
	if _, err := setup.CountProgress(t.Context(), "v1", "recipe"); !errors.Is(err, counts.err) {
		t.Errorf("counter error = %v", err)
	}
	unknown := indexing.NewEmbedding(sourcefake.Wrap(silent{}), nil, nil)
	if name, recipe := unknown.Describe(); name != "" || recipe != "" {
		t.Errorf("unknown model = %q, %q", name, recipe)
	}
}
