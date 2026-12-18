package sourcebridge

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/bridge"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
)

// WaitForAnnouncements returns once no announcement of a model change is running.
func (b *Source) WaitForAnnouncements() {
	b.announceMu.Lock()
	defer b.announceMu.Unlock()
}

// IsListenerLockFree reports whether the embedder holds the lock that guards its listeners.
func (b *Source) IsListenerLockFree() bool {
	if !b.changeMu.TryLock() {
		return false
	}
	b.changeMu.Unlock()
	return true
}

// OpenWatchingAfter opens the source as OpenWatching does, with gap as the wait after a failed read before a use of
// the source reads it again.
func OpenWatchingAfter(
	ctx context.Context, activator bridge.Activator, plugins WatchedPlugins, kept *Descriptions, handleReadError func(error), clock machineport.Clock, gap time.Duration,
) (*Source, error) {
	return openWithGap(ctx, activator, plugins, kept, handleReadError, retryPolicy{clock: clock, gap: gap})
}
