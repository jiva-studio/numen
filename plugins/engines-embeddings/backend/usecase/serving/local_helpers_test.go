package serving

import (
	"context"
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/mockembedder"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/ports"
)

// newTestModel returns the local model of the ports of the plugin, opened with open, and closes it at the
// end of the test.
func newTestModel(t *testing.T, open ports.OpenEmbedder) *localModel {
	t.Helper()
	m := newLocalModel(getTestPorts(withOpenLocal(open)))
	t.Cleanup(func() {
		if err := m.close(); err != nil {
			t.Error(err)
		}
	})
	return m
}

func openMock(context.Context, model.ModelInfo, model.LocalModel) (ports.Embedder, error) {
	return mockembedder.Embedder{}, nil
}

func getCatalog(t *testing.T, m *localModel) *catalog {
	t.Helper()
	c, ok := m.catalog.(*catalog)
	if !ok {
		t.Fatalf("the catalog is %T", m.catalog)
	}
	return c
}

// getLoader returns the loader of m; the caller holds the lock of m.
func getLoader(t *testing.T, m *localModel) *modelLoader[modelSpec] {
	t.Helper()
	l, ok := m.loader.(*modelLoader[modelSpec])
	if !ok {
		t.Fatalf("the loader is %T", m.loader)
	}
	return l
}

func getPasses(m *localModel) int {
	info, _ := m.getInfo()
	return info.Concurrency
}
