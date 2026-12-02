package serving

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/mockembedder"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/profilefiles"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/ports"
)

// recording is a model that keeps the texts it was given.
type recording struct {
	mockembedder.Embedder
	mu    *sync.Mutex
	texts *[]string
}

func (r recording) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	r.mu.Lock()
	*r.texts = append(*r.texts, texts...)
	r.mu.Unlock()
	return r.Embedder.Embed(ctx, texts)
}

func newRecordingServer(t *testing.T) (*Server, *[]string) {
	t.Helper()
	srv := newEmbeddingServer()
	useProfileFolder(t)
	srv.profileSrc = profilefiles.GetDefaultDirectory()
	var mu sync.Mutex
	var received []string
	srv.open = func(context.Context, model.ModelInfo, model.LocalModel) (ports.Embedder, error) {
		return recording{mu: &mu, texts: &received}, nil
	}
	t.Cleanup(func() { closeServer(t, srv) })
	return srv, &received
}

func TestALocalModelReadsDocumentsAndQueriesWithTheirOwnPrefix(t *testing.T) {
	srv, texts := newRecordingServer(t)
	srv.updateConfig(map[string]string{"source": "local", "model": model.DefaultModel})

	if _, err := srv.EmbedTexts(t.Context(), model.RoleDocument, []string{"a note", "another"}); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.EmbedTexts(t.Context(), model.RoleQuery, []string{"a question"}); err != nil {
		t.Fatal(err)
	}
	want := []string{"passage: a note", "passage: another", "query: a question"}
	if !slices.Equal(*texts, want) {
		t.Errorf("the model read %q, want %q", *texts, want)
	}
}

func TestAModelWithAQueryPrefixNeverRunsAQueryWithoutIt(t *testing.T) {
	profiles, err := model.GetShippedProfiles()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range profiles.GetCurated() {
		srv, texts := newRecordingServer(t)
		srv.updateConfig(map[string]string{"source": "local", "model": p.ID})
		if _, err := srv.EmbedTexts(t.Context(), model.RoleQuery, []string{"question"}); err != nil {
			t.Fatalf("%s: %v", p.ID, err)
		}
		if got := (*texts)[0]; got != p.QueryPrefix+"question" {
			t.Errorf("%s: a query ran as %q, want it behind %q", p.ID, got, p.QueryPrefix)
		}
	}
}

func TestAnUnsetRoleIsADocument(t *testing.T) {
	srv, texts := newRecordingServer(t)
	srv.updateConfig(map[string]string{"source": "local", "model": model.DefaultModel})
	var role model.Role
	if _, err := srv.EmbedTexts(t.Context(), role, []string{"text"}); err != nil {
		t.Fatal(err)
	}
	if (*texts)[0] != "passage: text" {
		t.Errorf("the model read %q", (*texts)[0])
	}
}

func TestTheRecipeHandlingChangesWithTheProfileAndNotWithMinChunkLength(t *testing.T) {
	srv := newEmbeddingServer()
	dir := useProfileFolder(t)
	srv.profileSrc = profilefiles.GetDefaultDirectory()
	handling := func(values map[string]string) string {
		t.Helper()
		values["source"], values["model"] = "local", model.DefaultModel
		srv.updateConfig(values)
		info, err := srv.GetModelInfo(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return info.Handling
	}

	base := handling(map[string]string{})
	if len(base) != 8 {
		t.Fatalf("handling %q is not a short hash", base)
	}
	if got := handling(map[string]string{"minChunkLength": "500"}); got != base {
		t.Errorf("minChunkLength changed the handling: %s", got)
	}
	writeFile(t, filepath.Join(dir, "e5.json"), `{"id":"Xenova/multilingual-e5-small","queryPrefix":"q: "}`)
	if got := handling(map[string]string{}); got == base {
		t.Error("a new query prefix left the handling as it was")
	}
	writeFile(t, filepath.Join(dir, "e5.json"), `{"id":"Xenova/multilingual-e5-small","onnxFile":"onnx/model_int8.onnx"}`)
	if got := handling(map[string]string{}); got == base {
		t.Error("another model file left the handling as it was")
	}
	if err := os.Remove(filepath.Join(dir, "e5.json")); err != nil {
		t.Fatal(err)
	}
	if got := handling(map[string]string{}); got != base {
		t.Errorf("without the override the handling is %s, want %s", got, base)
	}
}

func TestAChangeOfTheProfileDropsTheLoadedModel(t *testing.T) {
	srv := newEmbeddingServer()
	dir := useProfileFolder(t)
	srv.profileSrc = profilefiles.GetDefaultDirectory()
	openCount := 0
	srv.open = func(context.Context, model.ModelInfo, model.LocalModel) (ports.Embedder, error) {
		openCount++
		return mockembedder.Embedder{}, nil
	}
	t.Cleanup(func() { closeServer(t, srv) })
	srv.updateConfig(map[string]string{"source": "local", "model": model.DefaultModel})
	embedText(t.Context(), t, srv)
	srv.updateConfig(map[string]string{"source": "local", "model": model.DefaultModel})
	embedText(t.Context(), t, srv)
	if openCount != 1 {
		t.Fatalf("an unchanged profile opened the model %d times", openCount)
	}
	writeFile(t, filepath.Join(dir, "e5.json"), `{"id":"Xenova/multilingual-e5-small","documentPrefix":"doc: "}`)
	srv.updateConfig(map[string]string{"source": "local", "model": model.DefaultModel})
	embedText(t.Context(), t, srv)
	if openCount != 2 {
		t.Errorf("a changed profile opened the model %d times in all, want 2", openCount)
	}
}

func TestAChangeOfTheFilesOfTheProfileOpensTheModelAgain(t *testing.T) {
	srv := newEmbeddingServer()
	dir := useProfileFolder(t)
	srv.profileSrc = profilefiles.GetDefaultDirectory()
	var opened []model.LocalModel
	srv.open = func(_ context.Context, _ model.ModelInfo, local model.LocalModel) (ports.Embedder, error) {
		opened = append(opened, local)
		return mockembedder.Embedder{}, nil
	}
	t.Cleanup(func() { closeServer(t, srv) })
	entries := []string{
		`{"id":"Xenova/multilingual-e5-small","dependencies":{"onnx/model_quantized.onnx":"g1","tokenizer.json":"t1"}}`,
		`{"id":"Xenova/multilingual-e5-small","dependencies":{"onnx/model_quantized.onnx":"g2","tokenizer.json":"t1"}}`,
		`{"id":"Xenova/multilingual-e5-small","dependencies":{"onnx/model_quantized.onnx":"g2","tokenizer.json":"t1"},"sha256":{"onnx/model_quantized.onnx":"s2"}}`,
	}

	for _, entry := range entries {
		writeFile(t, filepath.Join(dir, "e5.json"), entry)
		srv.updateConfig(map[string]string{"source": "local", "model": model.DefaultModel})
		embedText(t.Context(), t, srv)
	}

	if len(opened) != 3 {
		t.Fatalf("opened the model %d times, want 3 after the dependencies and then the sums changed", len(opened))
	}
	last := opened[2]
	if last.Dependencies["onnx/model_quantized.onnx"] != "g2" || last.Sums["onnx/model_quantized.onnx"] != "s2" {
		t.Errorf("the last open got dependencies %v and sums %v, want g2 and s2", last.Dependencies, last.Sums)
	}
}

func TestAUserProfileAddsALocalModelWithoutRecompiling(t *testing.T) {
	srv := newEmbeddingServer()
	dir := useProfileFolder(t)
	srv.profileSrc = profilefiles.GetDefaultDirectory()
	var reportedWhat string
	var reportedErr error
	srv.report = func(what string, err error) {
		reportedWhat = what
		reportedErr = err
	}
	writeFile(t, filepath.Join(dir, "mine.json"), `{"id":"owner/mine","dims":96,"maxTokens":300,"pooling":"last","onnxFile":"onnx/model.onnx","tokenizer":"bpe","queryPrefix":"Q: "}`)
	brokenPath := filepath.Join(dir, "broken.json")
	writeFile(t, brokenPath, `{"id":`)
	srv.updateConfig(map[string]string{"source": "local", "model": "owner/mine"})

	if reportedWhat != "embeddings: skipped the model profile "+brokenPath || reportedErr == nil {
		t.Fatalf("reported = %q, %v; want skipped %s", reportedWhat, reportedErr, brokenPath)
	}
	info, err := srv.GetModelInfo(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if info.Name != "owner/mine" || info.Dimensions != 96 || info.MaxTokens != 300 || info.Pooling != "last" {
		t.Errorf("model = %+v", info)
	}
}

func TestTheModelOfAUserProfileThatWasRemovedFailsWithAClearError(t *testing.T) {
	srv := newEmbeddingServer()
	dir := useProfileFolder(t)
	srv.profileSrc = profilefiles.GetDefaultDirectory()
	srv.updateConfig(map[string]string{"source": "local", "model": "owner/gone"})
	_, err := srv.EmbedTexts(t.Context(), model.RoleDocument, []string{"text"})
	if !isPrecondition(err) || !strings.Contains(err.Error(), dir) {
		t.Errorf("error = %v, want FailedPrecondition that names %s", err, dir)
	}
}

func TestTheEnvironmentOverridesTheChosenProfile(t *testing.T) {
	t.Setenv("NUMEN_EMBEDDING_DIMENSIONS", "100")
	t.Setenv("NUMEN_EMBEDDING_MAX_TOKENS", "128")
	t.Setenv("NUMEN_EMBEDDING_POOLING", "last")
	t.Setenv("NUMEN_EMBEDDING_FILE", "model_other.onnx")
	srv := newEmbeddingServer()
	srv.updateConfig(map[string]string{"source": "local", "model": model.DefaultModel})
	info, err := srv.GetModelInfo(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if info.Dimensions != 100 || info.MaxTokens != 128 || info.Pooling != "last" || srv.localModel.File != "model_other.onnx" {
		t.Errorf("info %+v, file %q", info, srv.localModel.File)
	}
	if info.Handling == "" {
		t.Error("the handling is gone")
	}
}

func TestTheMockModelRecordsWhatItIsGiven(t *testing.T) {
	log := filepath.Join(t.TempDir(), "embed.log")
	t.Setenv("NUMEN_TEST_MOCK_ML", "true")
	t.Setenv("NUMEN_TEST_MOCK_EMBED_LOG", log)
	srv := newEmbeddingServer()
	t.Cleanup(func() { closeServer(t, srv) })

	if _, err := srv.EmbedTexts(t.Context(), model.RoleDocument, []string{"a note"}); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.EmbedTexts(t.Context(), model.RoleQuery, []string{"a question"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], `"passage: a note"`) || !strings.Contains(lines[1], `"query: a question"`) {
		t.Errorf("log = %q", lines)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The recipes of the curated models as they were before the tokenizer joined the handling.
const (
	e5RecipeBefore      = "plugin:md.numen.engines.embeddings|Xenova/multilingual-e5-small|384|512|mean|52b6c65b"
	harrierModel        = "onnx-community/harrier-oss-v1-270m-ONNX"
	harrierRecipeBefore = "plugin:md.numen.engines.embeddings|onnx-community/harrier-oss-v1-270m-ONNX|640|512|output|623ccc6f"
)

func newUnopenedServer(t *testing.T, profiles map[string]string) *Server {
	t.Helper()
	dir := useProfileFolder(t)
	for name, content := range profiles {
		writeFile(t, filepath.Join(dir, name), content)
	}
	srv := newEmbeddingServer()
	// The model fails the test when it is opened: the recipe is read from the profile alone.
	srv.open = func(context.Context, model.ModelInfo, model.LocalModel) (ports.Embedder, error) {
		t.Error("reading the recipe opened the model")
		return mockembedder.Embedder{}, nil
	}
	t.Cleanup(func() { closeServer(t, srv) })
	return srv
}

func getRecipeOf(t *testing.T, srv *Server, name string) string {
	t.Helper()
	srv.updateConfig(map[string]string{"source": "local", "model": name})
	return getModelInfoOf(t, srv).GetRecipe()
}

func TestTheRecipeOfALocalModelChangesWithTheVersionOfItsTokenizer(t *testing.T) {
	unigram := getRecipeOf(t, newUnopenedServer(t, nil), model.DefaultModel)
	if unigram == e5RecipeBefore {
		t.Errorf("a model whose profile names the Unigram tokenizer kept the recipe %s it had before", unigram)
	}

	e5 := map[string]string{"e5.json": `{"id":"Xenova/multilingual-e5-small","tokenizer":"bpe"}`}
	if bpe := getRecipeOf(t, newUnopenedServer(t, e5), model.DefaultModel); bpe != e5RecipeBefore {
		t.Errorf("the profile that reads E5 with BPE gives the recipe %s, want %s as before", bpe, e5RecipeBefore)
	}
}

func TestALocalModelWhoseTokenizerHasNoVersionKeepsItsRecipe(t *testing.T) {
	if got := getRecipeOf(t, newUnopenedServer(t, nil), harrierModel); got != harrierRecipeBefore {
		t.Errorf("recipe = %s, want %s as before", got, harrierRecipeBefore)
	}
}
