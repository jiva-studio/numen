package serving

import (
	"context"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/performance"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/limits"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/mockembedder"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/ports"
)

// openRecord is what the server opened a model with, and the models it closed.
type openRecord struct {
	mu      sync.Mutex
	opened  []model.LocalModel
	closing int
}

type recordedEmbedder struct {
	mockembedder.Embedder
	record *openRecord
}

func (e recordedEmbedder) Close() error {
	e.record.mu.Lock()
	defer e.record.mu.Unlock()
	e.record.closing++
	return nil
}

func newRecordedServer(t *testing.T, edits ...func(p *Ports)) (*Server, *openRecord) {
	t.Helper()
	record := &openRecord{}
	edits = append([]func(p *Ports){withOpenLocal(func(_ context.Context, _ model.ModelInfo, local model.LocalModel) (ports.Embedder, error) {
		record.mu.Lock()
		defer record.mu.Unlock()
		record.opened = append(record.opened, local)
		return recordedEmbedder{record: record}, nil
	})}, edits...)
	return newServerWith(edits...), record
}

func (r *openRecord) openedCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.opened)
}

func TestTheModelOpensWithTheThreadsOfTheProfile(t *testing.T) {
	srv, record := newRecordedServer(t)
	srv.Update(getEcoValues())
	if _, err := srv.EmbedTexts(t.Context(), model.RoleDocument, []string{"a"}); err != nil {
		t.Fatal(err)
	}
	if got := record.opened[0]; got.Threads != 1 || got.BatchTexts != limits.EcoBatchTexts {
		t.Errorf("opened with %d threads and batches of %d, want 1 and %d", got.Threads, got.BatchTexts, limits.EcoBatchTexts)
	}
}

// The profile of a running plugin changes with the next batch: the model that holds the old
// threads closes, and the next batch opens one with the new threads.
func TestAChangeOfTheProfileReachesTheRunningModel(t *testing.T) {
	srv, record := newRecordedServer(t)
	srv.Update(getMaximumValues())
	if _, err := srv.EmbedTexts(t.Context(), model.RoleDocument, []string{"a"}); err != nil {
		t.Fatal(err)
	}
	first := record.opened[0]

	srv.Update(getEcoValues())
	if _, err := srv.EmbedTexts(t.Context(), model.RoleDocument, []string{"a"}); err != nil {
		t.Fatal(err)
	}
	if record.openedCount() != 2 {
		t.Fatalf("%d models opened, want 2", record.openedCount())
	}
	second := record.opened[1]
	if second.Threads != 1 || second.BatchTexts != limits.EcoBatchTexts || first.BatchTexts != model.GetDefaultBatchTexts() {
		t.Errorf("opened %d threads and %d texts after %d texts, want 1 thread and %d texts", second.Threads, second.BatchTexts, first.BatchTexts, limits.EcoBatchTexts)
	}
}

// The same profile in the next Configure call keeps the model.
func TestTheSameProfileKeepsTheRunningModel(t *testing.T) {
	srv, record := newRecordedServer(t)
	values := getEcoValues()
	srv.Update(values)
	if _, err := srv.EmbedTexts(t.Context(), model.RoleDocument, []string{"a"}); err != nil {
		t.Fatal(err)
	}
	srv.Update(values)
	if _, err := srv.EmbedTexts(t.Context(), model.RoleDocument, []string{"a"}); err != nil {
		t.Fatal(err)
	}
	if record.openedCount() != 1 {
		t.Errorf("%d models opened, want 1", record.openedCount())
	}
}

// A thread count the environment sets wins over the profile.
func TestTheThreadsOfTheEnvironmentWinOverTheProfile(t *testing.T) {
	t.Setenv("NUMEN_ONNX_THREADS", "3")
	srv, record := newRecordedServer(t)
	srv.Update(withSource(getEcoValues(), "local"))
	if _, err := srv.EmbedTexts(t.Context(), model.RoleDocument, []string{"a"}); err != nil {
		t.Fatal(err)
	}
	if got := record.opened[0].Threads; got != 3 {
		t.Errorf("opened with %d threads, want 3", got)
	}
}

func getEcoValues() map[string]string {
	return map[string]string{performance.ProfileKey: "eco", performance.ThreadsKey: "1", performance.NiceKey: "19"}
}

func getMaximumValues() map[string]string {
	return map[string]string{performance.ProfileKey: "maximum", performance.ThreadsKey: "8", performance.NiceKey: "0"}
}

func withSource(values map[string]string, source string) map[string]string {
	values["source"] = source
	return values
}

func getBalancedValues() map[string]string {
	return map[string]string{performance.ProfileKey: "balanced", performance.ThreadsKey: "4", performance.NiceKey: "10"}
}
