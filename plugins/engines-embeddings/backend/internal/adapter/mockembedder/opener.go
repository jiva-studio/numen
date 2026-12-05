package mockembedder

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/ports"
)

// Opener opens the mock embedder, after the hold of a model that is still downloading.
type Opener struct {
	// LogPath is the file the embedder appends the texts it is given to; empty for none.
	LogPath string
	// HoldFile is the file that holds every call of the embedder while it exists; empty for none.
	HoldFile string
	// OpenHold is how long an opening waits before it returns the embedder.
	OpenHold time.Duration
}

// Open waits for the hold, which ends early with the error of ctx, and returns the embedder.
func (o Opener) Open(ctx context.Context, _ model.ModelInfo, _ model.LocalModel) (ports.Embedder, error) {
	if o.OpenHold > 0 {
		hold, cancel := context.WithTimeout(ctx, o.OpenHold)
		defer cancel()
		<-hold.Done()
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	return Embedder{LogPath: o.LogPath, HoldFile: o.HoldFile}, nil
}
