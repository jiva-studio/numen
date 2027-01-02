package embedchunks

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// versionTexts is the text of each version of one path, by the key of the version.
type versionTexts map[string]string

func (versionTexts) FindLiveVersion(context.Context, string, string) (domain.TextVersionID, error) {
	return "", text.ErrNoText
}

func (versionTexts) GetLiveText(context.Context, string, string) (domain.VersionText, error) {
	return domain.VersionText{}, text.ErrNoText
}

func (v versionTexts) GetVersionText(_ context.Context, path string, id domain.TextVersionID) (domain.VersionText, error) {
	for key, prose := range v {
		version := domain.TextVersion{Path: path, PluginID: "test.books", Key: key}
		if version.GetID() == id {
			return domain.NewVersionText(version, []domain.TextSegment{{Text: prose}}), nil
		}
	}
	return domain.VersionText{}, text.ErrNoText
}

type inferenceSource struct {
	model   searchsource.Description
	vectors [][]float32
}

func (s inferenceSource) Describe() searchsource.Description { return s.model }
func (s inferenceSource) IndexTexts(context.Context, searchsource.Place, []searchsource.Text) ([][]float32, error) {
	return s.vectors, nil
}
func (s inferenceSource) SearchChunks(context.Context, searchsource.Place, searchsource.Query) ([]searchsource.Match, error) {
	return nil, nil
}

func TestInferenceChecksWorkerLimitsAndResponseShape(t *testing.T) {
	model := searchsource.Description{Width: 2, Concurrency: 3}
	source := inferenceSource{model: model}
	for _, tc := range []struct{ configured, reported, want int }{{0, 0, 1}, {-1, 1, 1}, {0, 3, 3}, {1, 3, 1}, {2, 3, 2}} {
		source.model.Concurrency = tc.reported
		if got := (Embed{source: source, Concurrency: tc.configured}).inferWorkers(); got != tc.want {
			t.Errorf("configured %d, reported %d: workers = %d, want %d", tc.configured, tc.reported, got, tc.want)
		}
	}
	batch := preparedBatch{model: model, asking: []searchsource.Text{{Text: "abc"}}}
	for _, vectors := range [][][]float32{nil, {{1, 2}, {1, 2}}, {{1}}} {
		source.vectors = vectors
		if _, err := (inferrer{source: source}).embedAsking(t.Context(), batch); err == nil {
			t.Errorf("accepted vectors %v for one text of width 2", vectors)
		}
	}
}

type failingStore struct {
	noKeptVectors
	err error
}

func (s failingStore) SaveVectors(context.Context, []vector.StoredVector) error { return s.err }

func TestStorageFailureStopsProgressAndPreservesCause(t *testing.T) {
	failure := errors.New("write failure")
	store := storer{vectors: failingStore{err: failure}}
	in := make(chan completedBatch, 2)
	in <- completedBatch{}
	in <- completedBatch{vectors: []vector.StoredVector{{ChunkID: "one"}}}
	close(in)
	updates := 0
	err := store.storeBatches(t.Context(), in, func(completedBatch) { updates++ })
	if !errors.Is(err, failure) || updates != 1 {
		t.Errorf("storage = %v, updates = %d, want failure after empty batch", err, updates)
	}
}

func TestInferenceAndStorageRespectCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := (inferrer{}).runInferWorker(ctx, make(chan preparedBatch), nil); !errors.Is(err, context.Canceled) {
		t.Errorf("worker = %v, want cancellation", err)
	}
	if err := (storer{}).storeBatches(ctx, make(chan completedBatch), nil); !errors.Is(err, context.Canceled) {
		t.Errorf("store = %v, want cancellation", err)
	}
}

func TestSourceReadFailuresAndMissingVersions(t *testing.T) {
	failure := errors.New("read failure")
	src := extractor{files: &batchFiles{err: failure}}
	if _, ok, err := src.readChunkSource(t.Context(), domain.SearchResult{Path: "file.md"}); ok || !errors.Is(err, failure) {
		t.Errorf("file = %v, %v, want read failure", ok, err)
	}
	if _, err := src.readSource(t.Context(), domain.SearchResult{Path: "doc.pdf", VersionID: "v1"}); !errors.Is(err, text.ErrNoText) {
		t.Errorf("version = %v, want missing text", err)
	}
}

func TestReadTextReadsEachVersionOfAPath(t *testing.T) {
	t.Parallel()
	source := extractor{texts: versionTexts{"first": "The first edition.", "second": "The revised second edition."}}
	second := domain.NewTextVersionID("test.books", "second")
	if _, _, err := source.readChunkSource(t.Context(), domain.SearchResult{Path: "Gita.pdf", VersionID: string(domain.NewTextVersionID("test.books", "first"))}); err != nil {
		t.Fatal(err)
	}

	got, isIndexed, err := source.readChunkSource(t.Context(), domain.SearchResult{Path: "Gita.pdf", VersionID: string(second)})

	if err != nil || !isIndexed || got != "The revised second edition." {
		t.Fatalf("the text of version %s = %q, %v, %v, want the text of that version", second, got, isIndexed, err)
	}
}
