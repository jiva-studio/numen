package plugin

import (
	"context"
	"time"
)

type pluginTeardown interface {
	StopPlugin(ctx context.Context, pluginID string) error
	TeardownAll(ctx context.Context, gracePeriod time.Duration) error
}

type pluginKeeper interface {
	KeepAll(ctx context.Context)
}

// Lifecycle stops one plugin, stops all when the host shuts down, and starts the ones that stay running.
type Lifecycle struct {
	teardown   pluginTeardown
	keeper     pluginKeeper
	beforeStop []func()
}

func NewLifecycle(teardown pluginTeardown, keeper pluginKeeper, beforeStop ...func()) Lifecycle {
	return Lifecycle{teardown: teardown, keeper: keeper, beforeStop: beforeStop}
}

// StopPlugin stops the process of the plugin, if one runs. A plugin that stays running starts again.
func (l Lifecycle) StopPlugin(ctx context.Context, pluginID string) error {
	return l.teardown.StopPlugin(ctx, pluginID)
}

// TeardownAll stops pre-shutdown hooks and every plugin within the grace period.
func (l Lifecycle) TeardownAll(ctx context.Context, gracePeriod time.Duration) error {
	for _, stop := range l.beforeStop {
		if stop != nil {
			stop()
		}
	}
	return l.teardown.TeardownAll(ctx, gracePeriod)
}

// KeepAll starts every enabled plugin that stays running.
func (l Lifecycle) KeepAll(ctx context.Context) { l.keeper.KeepAll(ctx) }
