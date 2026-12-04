package serving

import (
	"context"
	"runtime"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/performance"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/mockembedder"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/ports"
)

func TestTheLimitsSetTheProcsAndRetireOnlyAModelOfOtherLimits(t *testing.T) {
	prevProcs := runtime.GOMAXPROCS(0)
	t.Cleanup(func() { runtime.GOMAXPROCS(prevProcs) })

	m := newTestModel(t, openMock)
	m.update(getBalancedValues())
	m.update(getBalancedValues())

	runtime.GOMAXPROCS(4)
	m.update(getEcoValues())
	if got := runtime.GOMAXPROCS(0); got != 1 {
		t.Fatalf("GOMAXPROCS = %d, want 1", got)
	}

	if _, err := m.embed(t.Context(), model.RoleDocument, []string{"a"}); err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	m.applyLimitsLocked(performance.Read(getEcoValues()))
	isLoaded := getLoader(t, m).IsLoaded()
	m.mu.Unlock()
	if !isLoaded {
		t.Fatal("embedder was retired when limits did not change")
	}

	isOpening, canceled, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	t.Cleanup(func() { close(release) })
	var once sync.Once
	m.mu.Lock()
	m.loader.ResetLocked()
	m.open = func(ctx context.Context, _ model.ModelInfo, _ model.LocalModel) (ports.Embedder, error) {
		isFirst := false
		once.Do(func() { isFirst = true; close(isOpening) })
		if isFirst {
			<-ctx.Done()
			close(canceled)
			return nil, ctx.Err()
		}
		<-release
		return mockembedder.Embedder{}, nil
	}
	m.mu.Unlock()
	ended := make(chan error, 1)
	go func() { _, err := m.getEmbedder(t.Context()); ended <- err }()
	<-isOpening

	m.mu.Lock()
	m.applyLimitsLocked(performance.Read(getEcoValues()))
	isOpeningAfterSameLimits := getLoader(t, m).IsOpening()
	m.applyLimitsLocked(performance.Read(getMaximumValues()))
	isOpeningAfterNewLimits := getLoader(t, m).IsOpening()
	m.mu.Unlock()
	if !isOpeningAfterSameLimits {
		t.Fatal("opening was retired when limits did not change")
	}
	if isOpeningAfterNewLimits {
		t.Fatal("opening was not retired when limits changed")
	}
	<-canceled

	runtime.GOMAXPROCS(4)
	m.mu.Lock()
	m.isMock = true
	m.applyLimitsLocked(performance.Read(getEcoValues()))
	m.mu.Unlock()
	if got := runtime.GOMAXPROCS(0); got != 4 {
		t.Fatalf("mock profile changed GOMAXPROCS to %d, want 4", got)
	}
}
