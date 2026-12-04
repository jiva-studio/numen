package serving

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/environment"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/mockembedder"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/ports"
)

func TestTheModelOpensWithTheResolvedProfileAndTheMockWithItsOwn(t *testing.T) {
	var gotInfo model.ModelInfo
	m := newTestModel(t, func(_ context.Context, info model.ModelInfo, _ model.LocalModel) (ports.Embedder, error) {
		gotInfo = info
		return stubEmbedder{concurrency: 6}, nil
	})
	getCatalog(t, m).info = model.ModelInfo{Name: "local-actual"}
	emb, err := m.getEmbedder(t.Context())
	if err != nil || emb == nil {
		t.Fatalf("getEmbedder = %v, %v", emb, err)
	}
	if gotInfo.Name != "local-actual" {
		t.Fatalf("opened %q, want local-actual", gotInfo.Name)
	}
	if got := getPasses(m); got != 6 {
		t.Fatalf("concurrency = %d, want 6", got)
	}

	mock := newTestModel(t, func(_ context.Context, info model.ModelInfo, _ model.LocalModel) (ports.Embedder, error) {
		gotInfo = info
		return stubEmbedder{concurrency: 4}, nil
	})
	mock.isMock = true
	getCatalog(t, mock).info = model.ModelInfo{Name: "unused-local"}
	if _, err := mock.getEmbedder(t.Context()); err != nil {
		t.Fatalf("mock getEmbedder: %v", err)
	}
	if gotInfo.Name != model.GetMockModel().Name {
		t.Fatalf("mock opened %q, want %q", gotInfo.Name, model.GetMockModel().Name)
	}
}

func TestAFailedOpeningLoadsNoModel(t *testing.T) {
	wantErr := errors.New("boom")
	m := newTestModel(t, func(context.Context, model.ModelInfo, model.LocalModel) (ports.Embedder, error) {
		return stubEmbedder{}, wantErr
	})
	emb, err := m.getEmbedder(t.Context())
	if !errors.Is(err, wantErr) || emb != nil {
		t.Fatalf("getEmbedder = %v, %v, want nil and %v", emb, err, wantErr)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if getLoader(t, m).IsLoaded() {
		t.Fatal("the loader holds a model after the open failed")
	}
}

func TestASupersededOpeningClosesItsModelAndTheCallGetsTheNextOne(t *testing.T) {
	closedRetired := make(chan struct{})
	firstEntered := make(chan struct{})
	releaseFirst := make(chan struct{})
	calls := 0
	m := newTestModel(t, func(_ context.Context, _ model.ModelInfo, _ model.LocalModel) (ports.Embedder, error) {
		calls++
		if calls == 1 {
			close(firstEntered)
			<-releaseFirst
			return stubEmbedder{
				concurrency: 3,
				onClose:     func() { close(closedRetired) },
			}, nil
		}
		return stubEmbedder{concurrency: 5}, nil
	})

	errCh := make(chan error, 1)
	go func() {
		_, err := m.getEmbedder(t.Context())
		errCh <- err
	}()
	<-firstEntered

	m.mu.Lock()
	m.loader.ResetLocked()
	m.mu.Unlock()
	close(releaseFirst)

	if err := <-errCh; err != nil {
		t.Fatalf("getEmbedder after supersede = %v", err)
	}
	<-closedRetired
	if got := getPasses(m); got != 5 {
		t.Fatalf("concurrency = %d, want 5 from the second opening", got)
	}
}

func TestAMockModelOpeningEndsWithItsContextAndALocalModelReportsTheCloseOfItsModel(t *testing.T) {
	t.Setenv("NUMEN_TEST_MOCK_OPEN_HOLD_MS", "60000")
	open := newMockOpener(environment.Variables{}, func(string) ports.Embedder { return mockembedder.Embedder{} })
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := open(ctx, model.ModelInfo{}, model.LocalModel{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("mock opener canceled err = %v, want context.Canceled", err)
	}

	wantCloseErr := errors.New("close failed")
	m := newLocalModel(getTestPorts(withOpenLocal(func(context.Context, model.ModelInfo, model.LocalModel) (ports.Embedder, error) {
		return stubEmbedder{closeErr: wantCloseErr}, nil
	})))
	if _, err := m.getEmbedder(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := m.close(); !errors.Is(err, wantCloseErr) {
		t.Fatalf("Close() err = %v, want %v", err, wantCloseErr)
	}
}

func TestUnloadEndsTheLoadOfTheModel(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	defer close(release)
	var once sync.Once
	m := newTestModel(t, func(ctx context.Context, _ model.ModelInfo, _ model.LocalModel) (ports.Embedder, error) {
		once.Do(func() { close(started) })
		select {
		case <-release:
			return mockembedder.Embedder{}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})

	opened := make(chan error, 1)
	go func() { _, err := m.getEmbedder(t.Context()); opened <- err }()
	<-started
	m.update(map[string]string{"source": SourceConnection})

	m.mu.Lock()
	defer m.mu.Unlock()
	if getLoader(t, m).IsOpening() || getLoader(t, m).IsLoaded() {
		t.Fatal("the local model still loads while a connection serves the embeddings")
	}
}

func TestEmbedRetriesABatchThatMetAClosedModel(t *testing.T) {
	calls := 0
	var m *localModel
	m = newTestModel(t, func(_ context.Context, _ model.ModelInfo, _ model.LocalModel) (ports.Embedder, error) {
		return funcEmbedder{
			embed: func(_ context.Context, _ []string) ([][]float32, error) {
				calls++
				if calls == 1 {
					m.mu.Lock()
					m.loader.ResetLocked()
					m.mu.Unlock()
					return nil, ports.ErrClosed
				}
				return [][]float32{{1, 2, 3}}, nil
			},
		}, nil
	})
	vecs, err := m.embed(t.Context(), model.RoleDocument, []string{"hi"})
	if err != nil || len(vecs) != 1 || calls != 2 {
		t.Fatalf("retry on ErrClosed = %v, %v, calls=%d", vecs, err, calls)
	}
}
