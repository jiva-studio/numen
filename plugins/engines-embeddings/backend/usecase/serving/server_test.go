package serving

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/mockembedder"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/ports"
)

func TestEmbeddingServerGetModel(t *testing.T) {
	srv := newEmbeddingServer()
	msg, err := srv.GetModelInfo(t.Context())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if msg.Name != "Xenova/multilingual-e5-small" {
		t.Errorf("expected the default model, got %s", msg.Name)
	}
	if msg.Dimensions != 384 {
		t.Errorf("expected 384 dimensions, got %d", msg.Dimensions)
	}
	if msg.MaxTokens != 512 {
		t.Errorf("expected 512 max tokens, got %d", msg.MaxTokens)
	}
	if msg.Pooling != "mean" {
		t.Errorf("expected mean pooling, got %s", msg.Pooling)
	}
}

func TestEmbeddingServerEnvOverrides(t *testing.T) {
	t.Setenv("NUMEN_EMBEDDING_MODEL", "Xenova/bge-m3")
	t.Setenv("NUMEN_EMBEDDING_DIMENSIONS", "512")
	t.Setenv("NUMEN_EMBEDDING_MAX_TOKENS", "1024")
	t.Setenv("NUMEN_EMBEDDING_POOLING", "mean")

	srv := newEmbeddingServer()
	msg, err := srv.GetModelInfo(t.Context())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if msg.Name != "Xenova/bge-m3" {
		t.Errorf("expected Xenova/bge-m3, got %s", msg.Name)
	}
	if msg.Dimensions != 512 {
		t.Errorf("expected 512 dimensions, got %d", msg.Dimensions)
	}
	if msg.MaxTokens != 1024 {
		t.Errorf("expected 1024 max tokens, got %d", msg.MaxTokens)
	}
	if msg.Pooling != "mean" {
		t.Errorf("expected mean pooling, got %s", msg.Pooling)
	}
}

func TestLifecycleConfigure(t *testing.T) {
	emb := newEmbeddingServer()
	life := server.NewLifecycleServer(make(chan struct{}))
	life.SetUpdateConfig(emb.Update)

	success, err := life.ApplyConfig(t.Context(), map[string]string{
		"model": "Xenova/bge-m3",
	})
	if err != nil {
		t.Fatalf("configure failed: %v", err)
	}
	if !success {
		t.Error("configure success = false, want true")
	}
	info := getModelInfoOf(t, emb)
	if info.Name != "Xenova/bge-m3" {
		t.Errorf("expected model Xenova/bge-m3, got %s", info.Name)
	}
	if info.Dimensions != 1024 {
		t.Errorf("expected 1024 dimensions for Xenova/bge-m3, got %d", info.Dimensions)
	}
}

func TestModelDimensionResolutionAcrossLocalModels(t *testing.T) {
	emb := newEmbeddingServer()
	cases := []struct {
		model    string
		wantDims int
	}{
		{model: "Xenova/bge-m3", wantDims: 1024},
		{model: "Xenova/multilingual-e5-small", wantDims: 384},
	}

	for _, tc := range cases {
		emb.Update(map[string]string{"source": "local", "model": tc.model})
		info, err := emb.GetModelInfo(t.Context())
		if err != nil {
			t.Fatalf("%s: %v", tc.model, err)
		}
		if info.Dimensions != tc.wantDims {
			t.Errorf("%s: got %d dimensions, want %d", tc.model, info.Dimensions, tc.wantDims)
		}
	}
}

func TestEmbeddingServerCustomRepositoryIsNotPinned(t *testing.T) {
	t.Setenv("NUMEN_EMBEDDING_REPO", "owner/repo")
	local := getOpenedLocal(t, func(open ports.OpenEmbedder) *Server { return newServerWith(withOpenLocal(open)) })
	if local.Name != "owner/repo" || local.Revision != "" || local.Sums != nil || local.Dependencies != nil {
		t.Errorf("localModel = %+v", local)
	}
}

func TestEmbeddingServerWithoutAProfileFailsAndNamesWhereToAddOne(t *testing.T) {
	t.Setenv("NUMEN_EMBEDDING_MODEL", "owner/model")
	srv := newEmbeddingServer()
	_, err := srv.GetModelInfo(t.Context())
	if !isPrecondition(err) || !strings.Contains(err.Error(), "owner/model") || !strings.Contains(err.Error(), "profile") {
		t.Fatalf("GetModelInfo error = %v, want FailedPrecondition that names the model and the profile", err)
	}
	if _, err := srv.EmbedTexts(t.Context(), model.RoleDocument, []string{"text"}); !isPrecondition(err) {
		t.Errorf("EmbedTexts error = %v, want FailedPrecondition", err)
	}
}

func TestEmbeddingServerDefaultModelIsPinned(t *testing.T) {
	t.Setenv("NUMEN_EMBEDDING_MODEL", "bge-m3-int8")
	local := getOpenedLocal(t, func(open ports.OpenEmbedder) *Server { return newServerWith(withOpenLocal(open)) })
	if local.Name != "Xenova/bge-m3" || local.Dependencies == nil {
		t.Errorf("localModel = %+v", local)
	}
}

func TestTheMockEmbedderServesWhereTheEnvironmentAsksForIt(t *testing.T) {
	t.Setenv("NUMEN_TEST_MOCK_ML", "true")
	srv := newEmbeddingServer()

	served, err := srv.GetModelInfo(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if served.From != "mock" {
		t.Errorf("the model is from %q, want mock", served.From)
	}

	vectors, err := srv.EmbedTexts(t.Context(), model.RoleDocument, []string{"boat", "ferry"})
	if err != nil {
		t.Fatal(err)
	}
	if len(vectors) != 2 {
		t.Fatalf("got %d vectors for 2 texts", len(vectors))
	}
	if got := len(vectors[0]); got != int(served.Dimensions) {
		t.Errorf("got %d dimensions, want %d", got, served.Dimensions)
	}
}

func TestUpdateConfigAppliesProfileOfSelectedModel(t *testing.T) {
	srv := newEmbeddingServer()
	steps := []struct {
		values      map[string]string
		name        string
		dimensions  int
		maxTokens   int
		pooling     string
		floorHint   float64
		description string
	}{
		{map[string]string{"source": "local", "model": "Xenova/multilingual-e5-small"}, "Xenova/multilingual-e5-small", 384, 512, "mean", 0.81, "local e5"},
		{map[string]string{"source": "local", "model": "Xenova/bge-m3"}, "Xenova/bge-m3", 1024, 512, "cls", 0.30, "local bge-m3"},
		{map[string]string{"source": "local", "model": "Xenova/multilingual-e5-small"}, "Xenova/multilingual-e5-small", 384, 512, "mean", 0.81, "local e5 again"},
	}
	for _, step := range steps {
		srv.Update(step.values)
		info, err := srv.GetModelInfo(t.Context())
		if err != nil {
			t.Fatalf("%s: %v", step.description, err)
		}
		if info.Name != step.name || info.Dimensions != step.dimensions || info.MaxTokens != step.maxTokens ||
			info.Pooling != step.pooling || info.FloorHint != step.floorHint {
			t.Errorf("%s: got %s/%d/%d/%s/%v, want %s/%d/%d/%s/%v", step.description,
				info.Name, info.Dimensions, info.MaxTokens, info.Pooling, info.FloorHint,
				step.name, step.dimensions, step.maxTokens, step.pooling, step.floorHint)
		}
	}
}

func TestTheEmbedderOpensWithTheProfileOfTheLocalModel(t *testing.T) {
	var openedInfo model.ModelInfo
	srv := newServerWith(withOpenLocal(func(_ context.Context, info model.ModelInfo, _ model.LocalModel) (ports.Embedder, error) {
		openedInfo = info
		return mockembedder.Embedder{}, nil
	}))
	srv.Update(map[string]string{"source": "local", "model": "Xenova/multilingual-e5-small"})
	if _, err := srv.EmbedTexts(t.Context(), model.RoleDocument, []string{"hello"}); err != nil {
		t.Fatal(err)
	}
	if openedInfo.Dimensions != 384 || openedInfo.MaxTokens != 512 || openedInfo.Pooling != "mean" {
		t.Fatalf("opened with %+v, want 384 dimensions, 512 tokens, mean pooling", openedInfo)
	}
}

func TestTheMockModelReportsNoFloorHint(t *testing.T) {
	t.Setenv("NUMEN_TEST_MOCK_ML", "true")
	srv := newEmbeddingServer()
	if initial := getModelInfoOf(t, srv); initial.MinChunkLength != 40 || initial.Name != "mock-embedding" {
		t.Fatalf("initial mock MinChunkLength = %d, name = %q, want 40 and mock-embedding", initial.MinChunkLength, initial.Name)
	}
	srv.Update(map[string]string{"source": "local", "model": "Xenova/multilingual-e5-small"})
	info, err := srv.GetModelInfo(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if info.Name != "mock-embedding" || info.FloorHint != 0 {
		t.Fatalf("mock model = %s with hint %v", info.Name, info.FloorHint)
	}
	if info.MinChunkLength != 40 {
		t.Fatalf("mock MinChunkLength = %d, want 40", info.MinChunkLength)
	}
}

func TestGetModelInfoReportsTheShareOfTheIndexOfThePassesOfTheLoadedModel(t *testing.T) {
	for passes, want := range map[int]int{0: 3, -1: 3, 1: 1, 3: 2} {
		srv := newServerWith(withOpenLocal(func(context.Context, model.ModelInfo, model.LocalModel) (ports.Embedder, error) {
			return stubEmbedder{concurrency: passes}, nil
		}))
		embedText(t.Context(), t, srv)
		info, err := srv.GetModelInfo(t.Context())
		if err != nil || info.Concurrency != want {
			t.Fatalf("Concurrency(%d) = %d, %v, want %d", passes, info.Concurrency, err, want)
		}
	}
	if got := getHandlingHash(model.ModelInfo{}); got != "" {
		t.Fatalf("getHandlingHash(zero) = %q, want empty", got)
	}
}

func TestAConnectionIgnoresALocalModelThatCannotBeResolved(t *testing.T) {
	srv := newConnectionServer(&hostModels{profile: openAIProfile()})
	srv.Update(map[string]string{"source": SourceLocal, "model": "missing/model"})
	if _, err := srv.GetModelInfo(t.Context()); !isPrecondition(err) {
		t.Fatalf("GetModelInfo of the missing local model = %v, want a FailedPrecondition", err)
	}
	srv.Update(map[string]string{"source": SourceConnection, "model": "missing/model"})
	if _, err := srv.GetModelInfo(t.Context()); err != nil {
		t.Fatalf("GetModelInfo of a connection = %v, want no error", err)
	}
}

type funcEmbedder struct {
	embed func(ctx context.Context, texts []string) ([][]float32, error)
}

func (f funcEmbedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	return f.embed(ctx, texts)
}

func (f funcEmbedder) Concurrency() int { return 2 }

func (f funcEmbedder) Close() error { return nil }

func TestEmbedTextsOfNoTextAndAFailingModel(t *testing.T) {
	srv := newEmbeddingServer()
	vecs, err := srv.EmbedTexts(t.Context(), model.RoleDocument, nil)
	if err != nil || vecs != nil {
		t.Fatalf("empty EmbedTexts = %v, %v", vecs, err)
	}

	crashErr := errors.New("onnx crash")
	srv3 := newServerWith(withOpenLocal(func(_ context.Context, _ model.ModelInfo, _ model.LocalModel) (ports.Embedder, error) {
		return funcEmbedder{
			embed: func(_ context.Context, _ []string) ([][]float32, error) {
				return nil, crashErr
			},
		}, nil
	}))
	_, err = srv3.EmbedTexts(t.Context(), model.RoleDocument, []string{"hi"})
	if isPrecondition(err) || !errors.Is(err, crashErr) || !strings.Contains(err.Error(), "embed batch: onnx crash") {
		t.Fatalf("embed error = %v", err)
	}

	srv4 := newServerWith(withOpenLocal(func(_ context.Context, _ model.ModelInfo, _ model.LocalModel) (ports.Embedder, error) {
		return funcEmbedder{
			embed: func(_ context.Context, _ []string) ([][]float32, error) {
				return [][]float32{{1}}, nil
			},
		}, nil
	}))
	_, err = srv4.EmbedTexts(t.Context(), model.RoleDocument, []string{"one", "two"})
	if isPrecondition(err) || !strings.Contains(err.Error(), "expected 2 vectors, got 1") {
		t.Fatalf("vector count mismatch err = %v", err)
	}
}
