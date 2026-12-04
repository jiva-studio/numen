package serving

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/mockembedder"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/ports"
)

func slowModel(t *testing.T) (srv *Server, started chan struct{}, release chan struct{}) {
	t.Helper()
	started, release = make(chan struct{}), make(chan struct{})
	var once sync.Once
	srv = newServerWith(withOpenLocal(func(ctx context.Context, _ model.ModelInfo, _ model.LocalModel) (ports.Embedder, error) {
		once.Do(func() { close(started) })
		select {
		case <-release:
			return mockembedder.Embedder{}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}))
	t.Cleanup(func() { closeServer(t, srv) })
	return srv, started, release
}

func within(t *testing.T, what string, call func()) {
	t.Helper()
	finished := make(chan struct{})
	go func() { call(); close(finished) }()
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatalf("%s waited for the model to open", what)
	}
}

func TestACallOfTheHostDoesNotWaitForTheModelToOpen(t *testing.T) {
	srv, started, release := slowModel(t)
	defer close(release)

	go func() { embedText(t.Context(), t, srv) }()
	<-started

	within(t, "GetModelInfo", func() {
		if _, err := srv.GetModelInfo(t.Context()); err != nil {
			t.Error(err)
		}
	})
	within(t, "Configure", func() { srv.Update(map[string]string{"source": "local"}) })
}

func TestACanceledBatchDoesNotStopTheOpening(t *testing.T) {
	srv, started, release := slowModel(t)

	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan error, 1)
	go func() { _, err := srv.EmbedTexts(ctx, model.RoleDocument, []string{"text"}); ended <- err }()
	<-started
	cancel()
	if err := <-ended; err == nil {
		t.Fatal("a canceled batch returned vectors")
	}

	close(release)
	vectors, err := srv.EmbedTexts(t.Context(), model.RoleDocument, []string{"text"})
	if err != nil || len(vectors) != 1 {
		t.Fatalf("the next batch: %v, %v", vectors, err)
	}
}

func TestAChangeOfTheModelEndsTheOpeningOfTheOldOne(t *testing.T) {
	names := make(chan string, 2)
	srv := newServerWith(withOpenLocal(func(ctx context.Context, info model.ModelInfo, _ model.LocalModel) (ports.Embedder, error) {
		names <- info.Name
		if info.Name == "Xenova/bge-m3" {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return mockembedder.Embedder{}, nil
	}))
	t.Cleanup(func() { closeServer(t, srv) })

	srv.Update(map[string]string{"source": "local", "model": "Xenova/bge-m3"})
	go func() { embedText(t.Context(), t, srv) }()
	if got := <-names; got != "Xenova/bge-m3" {
		t.Fatalf("opened %q first", got)
	}

	srv.Update(map[string]string{"source": "local", "model": model.DefaultModel})
	vectors, err := srv.EmbedTexts(t.Context(), model.RoleDocument, []string{"text"})
	if err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("the batch after the change: %v", err)
	}
	if err == nil && len(vectors) != 1 {
		t.Fatalf("vectors: %v", vectors)
	}
}

func closeServer(t *testing.T, srv *Server) {
	t.Helper()
	if err := srv.Close(); err != nil {
		t.Error(err)
	}
}

func embedText(ctx context.Context, t *testing.T, srv *Server) {
	t.Helper()
	if vectors, err := srv.EmbedTexts(ctx, model.RoleDocument, []string{"text"}); err == nil && len(vectors) != 1 {
		t.Errorf("vectors: %v", vectors)
	}
}

type stubEmbedder struct {
	mockembedder.Embedder
	concurrency int
	closeErr    error
	onClose     func()
}

func (s stubEmbedder) Concurrency() int { return s.concurrency }

func (s stubEmbedder) Close() error {
	if s.onClose != nil {
		s.onClose()
	}
	return s.closeErr
}

