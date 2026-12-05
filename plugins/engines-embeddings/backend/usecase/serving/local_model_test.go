package serving

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/ports"
)

func TestAChoiceKeepsTheConcurrencyAndTheOverridesOfTheEnvironment(t *testing.T) {
	m := newTestModel(t, openMock)
	m.concurrency = 7
	t.Setenv("NUMEN_EMBEDDING_DIMENSIONS", "777")
	m.update(map[string]string{"model": model.DefaultModel})
	if err := m.getError(); err != nil {
		t.Fatal(err)
	}
	info := m.getModel()
	if info.Dimensions != 777 {
		t.Fatalf("Dimensions with env override = %d, want 777", info.Dimensions)
	}
	if info.Concurrency != 7 {
		t.Fatalf("Concurrency after the choice = %d, want 7", info.Concurrency)
	}
}

func TestAChoiceFailsWithTheErrorOfTheProfiles(t *testing.T) {
	m := newTestModel(t, openMock)
	c := getCatalog(t, m)
	wantErr := errors.New("profiles broken")
	c.profilesErr = wantErr
	c.Choose(model.DefaultModel)
	if err := c.GetError(); !errors.Is(err, wantErr) || c.key != "error" {
		t.Fatalf("profilesErr state: err=%v, key=%q", err, c.key)
	}
}

func TestAChoiceOfAMissingModelFailsAndTheNextChoiceClosesTheLoadedModel(t *testing.T) {
	closed := make(chan struct{})
	m := newTestModel(t, func(context.Context, model.ModelInfo, model.LocalModel) (ports.Embedder, error) {
		return stubEmbedder{onClose: func() { close(closed) }}, nil
	})
	m.update(map[string]string{"model": "missing/model"})
	c := getCatalog(t, m)
	if err := m.getError(); err == nil || c.key != "error" {
		t.Fatalf("missing model state: err=%v, key=%q", err, c.key)
	}

	if _, err := m.getEmbedder(t.Context()); err != nil {
		t.Fatal(err)
	}
	m.update(map[string]string{"model": model.DefaultModel})
	<-closed
	m.mu.Lock()
	isLoaded := getLoader(t, m).IsLoaded()
	m.mu.Unlock()
	if isLoaded || c.key == "error" {
		t.Fatalf("the choice did not close the retired embedder or update the key: %q", c.key)
	}
}
