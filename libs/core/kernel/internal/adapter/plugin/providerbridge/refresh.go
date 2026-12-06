package providerbridge

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

// RefreshLimit is how long a refresh in the background may take to open the provider and read the options.
const RefreshLimit = 30 * time.Second

// RunRefresh runs work on a goroutine of its own, within RefreshLimit.
func RunRefresh(work func(ctx context.Context)) {
	go func() {
		ctx, cancel := context.WithTimeout(plugin.WithBackground(context.Background(), plugin.WhoConnections), RefreshLimit)
		defer cancel()
		work(ctx)
	}()
}
