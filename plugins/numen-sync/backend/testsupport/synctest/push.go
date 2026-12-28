package synctest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/loops"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/watchchanges"
)

func (c *Computer) WatchDeps(waker ports.Waker) watchchanges.Deps {
	return watchchanges.Deps{Hints: c.Cloud, SignIns: c.signIns, Host: c.Host, Links: c.State, Waker: waker, Snapshot: cloud.NewSnapshot(c.Clock.Now),
		Chain: c.Client, Clock: c.Clock, Jitter: stacktest.NewJitter(1)}
}

// StartPush runs the sync loop and the stream of hints of this computer, as the plugin runs them, until the test ends.
func (c *Computer) StartPush(t *testing.T, interval time.Duration) {
	t.Helper()
	wakes := loops.NewWakes(c.Clock)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 2)
	go func() { done <- syncvault.NewRunSync(c.RunDeps(interval, wakes)).Execute(ctx) }()
	go func() { done <- watchchanges.NewWatchChanges(c.WatchDeps(wakes)).Execute(ctx) }()
	t.Cleanup(func() {
		cancel()
		for range 2 {
			if err := <-done; err != nil && !errors.Is(err, context.Canceled) {
				t.Errorf("a loop ended with %v, want the error of its context or none", err)
			}
		}
	})
}

// NewWakes returns the wakes of a sync loop of the computer, as the plugin keeps them.
func (c *Computer) NewWakes() *loops.Wakes { return loops.NewWakes(c.Clock) }

// GetSignIns returns the counter that increments each time this computer signs in to the server.
func (c *Computer) GetSignIns() ports.SignIns { return c.signIns }
