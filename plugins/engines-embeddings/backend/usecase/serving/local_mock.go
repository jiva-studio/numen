package serving

import (
	"context"

	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/ports"
)

// newMockOpener returns the opener of the stand-in for the model, which writes the texts it is given to
// the log the environment names when it is set.
func newMockOpener(env ports.Environment, newMock ports.NewMockEmbedder) ports.OpenEmbedder {
	logPath := env.GetMockLogPath()
	return func(ctx context.Context, _ model.ModelInfo, _ model.LocalModel) (ports.Embedder, error) {
		if err := env.WaitMockOpenHold(ctx); err != nil {
			return nil, err
		}
		return newMock(logPath), nil
	}
}
