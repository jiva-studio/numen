package serving

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/ports"
)

// embed returns one vector per text, made for the role: the model reads the texts with the prefix its
// profile names for the role. A query waits for a pass as a person's action, a document in the background.
func (m *localModel) embed(ctx context.Context, role model.Role, texts []string) ([][]float32, error) {
	m.mu.Lock()
	info, _ := m.getIdentityLocked()
	m.mu.Unlock()
	texts = info.Handling.Apply(role, texts)
	emb, err := m.getEmbedder(ctx)
	if err != nil {
		return nil, err
	}

	denseVectors, err := m.embedBatch(ctx, emb, role, texts)
	if errors.Is(err, ports.ErrClosed) {
		// A change of the performance profile retired the model while this batch waited for a pass.
		if emb, err = m.getEmbedder(ctx); err == nil {
			denseVectors, err = m.embedBatch(ctx, emb, role, texts)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("embed batch: %w", err)
	}
	if len(denseVectors) != len(texts) {
		return nil, fmt.Errorf("expected %d vectors, got %d", len(texts), len(denseVectors))
	}
	return denseVectors, nil
}

func (m *localModel) embedBatch(ctx context.Context, emb ports.Embedder, role model.Role, texts []string) (vectors [][]float32, err error) {
	turn, err := m.queue.Acquire(ctx, host.Work{IsUserStarted: role == model.RoleQuery})
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, turn.Release()) }()
	return emb.Embed(ctx, texts)
}
