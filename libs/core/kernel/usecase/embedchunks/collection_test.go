package embedchunks

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfake"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/sourcefake"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type collectionFixture struct {
	scope      plugin.CollectionScope
	pending    []plugin.CollectionVectorJob
	text       string
	ownerError error
}

func (f *collectionFixture) GetOwner() (string, error) {
	return f.scope.PluginID, f.ownerError
}

func (f *collectionFixture) GetScope(_ context.Context, vault domain.VaultID, owner, collection string) (plugin.CollectionScope, error) {
	if vault != f.scope.VaultID || owner != f.scope.PluginID || collection != f.scope.Collection {
		return plugin.CollectionScope{}, plugin.ErrCollectionChanged
	}
	return f.scope, nil
}

func (f *collectionFixture) GetPendingEmbeddings(_ context.Context, scope plugin.CollectionScope, recipe string, limit int) ([]plugin.CollectionVectorJob, error) {
	if scope != f.scope || len(f.pending) > 0 && recipe != f.pending[0].Recipe {
		return nil, plugin.ErrCollectionChanged
	}
	return f.pending[:min(limit, len(f.pending))], nil
}

func (f *collectionFixture) Read(_ context.Context, _ plugin.CollectionScope, hits []plugin.CollectionHit) ([]plugin.CollectionText, error) {
	texts := make([]plugin.CollectionText, len(hits))
	for i := range texts {
		texts[i].Text = f.text
	}
	return texts, nil
}

func (f *collectionFixture) Verify(_ context.Context, scope plugin.CollectionScope, _ []plugin.CollectionHit) error {
	if scope != f.scope {
		return plugin.ErrCollectionChanged
	}
	return nil
}

func (f *collectionFixture) SaveEmbedding(_ context.Context, job plugin.CollectionVectorJob, _ []float32) error {
	if job.Scope != f.scope {
		return plugin.ErrCollectionChanged
	}
	f.pending = slices.DeleteFunc(f.pending, func(other plugin.CollectionVectorJob) bool { return job.Hit.Hash == other.Hit.Hash })
	return nil
}

func createCollectionFixture(recipe string) *collectionFixture {
	scope := plugin.CollectionScope{VaultID: indexfake.GetFirst().ID, PluginID: "owner", Collection: "chats", Generation: 1}
	text := "волки"
	job := plugin.CollectionVectorJob{Scope: scope, Recipe: recipe, Hit: plugin.CollectionHit{
		Row: 1, SourceID: "chat", Selector: "message", Revision: 1, Length: int64(len(text)), Hash: indexfake.GetHash(text),
	}}
	duplicate := job
	duplicate.Hit.Row++
	return &collectionFixture{scope: scope, text: text, pending: []plugin.CollectionVectorJob{job, duplicate}}
}

func TestCollectionDocumentsAreEmbeddedOnceWithoutFileChunks(t *testing.T) {
	vault := indexfake.GetFirst()
	index := indexfake.NewStore()
	embed := newEmbed(indexfake.Vaults{vault.ID: indexfake.NewLibrary()}, index, index)
	model := &embedder{dims: 8}
	embed.source = sourcefake.Wrap(model)
	f := createCollectionFixture(model.Describe().Recipe())
	embed.Collections = CollectionWorker{Reader: f, Index: f}
	for _, want := range []int{1, 0} {
		result, err := embed.EmbedWithProgress(t.Context(), vault, nil, nil)
		if err != nil || result.Embedded != want {
			t.Fatalf("embedded %d, error %v, want %d", result.Embedded, err, want)
		}
	}
	if !slices.Equal(model.seenCount, []string{f.text}) {
		t.Fatalf("document inputs: %v", model.seenCount)
	}
}

func TestCollectionPolicyAndTextAreCheckedBeforeInference(t *testing.T) {
	model := &embedder{dims: 8}
	f := createCollectionFixture(model.Describe().Recipe())
	worker := CollectionWorker{Reader: f, Index: f}
	f.ownerError = plugin.ErrPermissionDenied
	if pending, err := worker.HasPending(t.Context(), f.scope.VaultID, model.Describe().Recipe()); err != nil || pending {
		t.Fatalf("disabled collection: %v, %v", pending, err)
	}
	f.ownerError = nil
	f.text = "собаки"
	_, err := worker.embed(t.Context(), f.scope.VaultID, sourcefake.Wrap(model), model.Describe())
	if !errors.Is(err, plugin.ErrCollectionChanged) || model.calls != 0 {
		t.Fatalf("changed passage: %v, model calls %d", err, model.calls)
	}
}

type changingCollectionSource struct {
	*sourcefake.Source
	fixture *collectionFixture
}

func (s changingCollectionSource) IndexTexts(ctx context.Context, place searchsource.Place, texts []searchsource.Text) ([][]float32, error) {
	s.fixture.scope.Generation++
	return s.Source.IndexTexts(ctx, place, texts)
}

func TestCollectionDeletionDuringInferenceRejectsLateVectors(t *testing.T) {
	model := &embedder{dims: 8}
	f := createCollectionFixture(model.Describe().Recipe())
	worker := CollectionWorker{Reader: f, Index: f}
	source := changingCollectionSource{Source: sourcefake.Wrap(model), fixture: f}
	count, err := worker.embed(t.Context(), f.scope.VaultID, source, model.Describe())
	if !errors.Is(err, plugin.ErrCollectionChanged) || count != 0 {
		t.Fatalf("late vectors: %d, %v", count, err)
	}
}
