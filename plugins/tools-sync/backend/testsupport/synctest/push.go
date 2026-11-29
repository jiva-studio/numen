package synctest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/loops"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/watchchanges"
)

func (c *Computer) WatchDeps(waker ports.Waker) watchchanges.Deps {
	return watchchanges.Deps{Hints: c.Cloud, Host: c.Host, Links: c.State, Waker: waker, Clock: c.Clock, Jitter: NewJitter(1)}
}

// StartPush runs the sync loop of this computer with the given interval, fed by the stream of change hints as the
// plugin runs them, until the test ends.
func (c *Computer) StartPush(t *testing.T, interval time.Duration) {
	t.Helper()
	wakes := loops.NewWakes(16)
	ctx, cancel := context.WithCancel(t.Context())
	runDeps := c.RunDeps(interval, wakes.WatchVaults())
	runDeps.Report = func(_ context.Context, _ domain.VaultID, failure error) {
		t.Logf("push sync pass error: %T: %v", failure, failure)
	}
	run := syncvault.NewRunSync(runDeps)
	watchDeps := c.WatchDeps(pushWakeTrace{wakes: wakes, t: t})
	watchDeps.Hints = pushHintTrace{Hints: watchDeps.Hints, t: t}
	watch := watchchanges.NewWatchChanges(watchDeps)
	done := make(chan error, 2)
	go func() { done <- run.Execute(ctx) }()
	go func() { done <- watch.Execute(ctx) }()
	t.Cleanup(func() {
		cancel()
		for range 2 {
			if err := <-done; err != nil && !errors.Is(err, context.Canceled) {
				t.Errorf("a loop ended with %v, want the error of its context or none", err)
			}
		}
	})
}

type pushWakeTrace struct {
	wakes *loops.Wakes
	t     *testing.T
}

func (w pushWakeTrace) Wake(id domain.VaultID) {
	w.t.Logf("push enqueues wake for %q", id)
	w.wakes.Wake(id)
}

type pushHintTrace struct {
	ports.Hints
	t *testing.T
}

func (h pushHintTrace) Watch(ctx context.Context) (ports.Watch, error) {
	watch, err := h.Hints.Watch(ctx)
	h.t.Logf("push watch open: %T: %v", err, err)
	if err != nil {
		return nil, err
	}
	return pushWatchTrace{Watch: watch, t: h.t}, nil
}

type pushWatchTrace struct {
	ports.Watch
	t *testing.T
}

func (w pushWatchTrace) Receive(ctx context.Context) (ports.HintEvent, error) {
	event, err := w.Watch.Receive(ctx)
	w.t.Logf("push watch event: heartbeat=%t seq=%d error=%v", event.IsHeartbeat(), event.Seq, err)
	return event, err
}
