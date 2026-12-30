package plugin

import (
	"context"
	"time"
)

type pluginTeardown interface {
	RunStopped(ctx context.Context, pluginID string, run func() error) error
	TeardownAll(ctx context.Context, gracePeriod time.Duration) error
}

type pluginKeeper interface {
	KeepAll(ctx context.Context)
}

// Lifecycle keeps one plugin stopped during a change, stops all when the host shuts down, and starts the ones that stay running.
type Lifecycle struct {
	teardown   pluginTeardown
	keeper     pluginKeeper
	beforeStop []func()
}

func NewLifecycle(teardown pluginTeardown, keeper pluginKeeper, beforeStop ...func()) Lifecycle {
	return Lifecycle{teardown: teardown, keeper: keeper, beforeStop: beforeStop}
}

// RunStopped stops the plugin and calls run before any plugin can start. A plugin that stays running starts after it.
func (l Lifecycle) RunStopped(ctx context.Context, pluginID string, run func() error) error {
	return l.teardown.RunStopped(ctx, pluginID, run)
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
