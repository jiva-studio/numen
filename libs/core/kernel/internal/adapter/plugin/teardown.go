package plugin

import (
	"context"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/supervision"
	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"
)

type pluginStopper interface {
	StopPlugin(ctx context.Context, pluginID string) error
}

// eventCloser stops the delivery of the events of the application.
type eventCloser interface {
	closeBus(ctx context.Context) error
}

// listenerControl syncs the ports bound for the listeners of the plugins with the host, and closes them.
type listenerControl interface {
	syncAll(ctx context.Context)
	closeAll()
}

// startCloser refuses the starts of plugins that would begin from now on and waits for those under way.
type startCloser interface {
	closeStarts()
}

// evictionTimer ends the timer that stops the idle plugins.
type evictionTimer interface {
	Stop()
	IsRunning() bool
}

// Teardown stops the processes of the plugins: one on request, the idle ones on a timer, all of them
// when the host enters safe mode, and all of them when the host shuts down.
type Teardown struct {
	mode      *Mode
	scan      scanHold
	stopper   *supervision.Stopper
	evictor   evictionTimer
	events    eventCloser
	listeners listenerControl
	starts    startCloser
	health    pluginport.HealthSink
	report    func(error)
	releases  *sync.WaitGroup
}

// TeardownDeps are what a Teardown stops and closes.
type TeardownDeps struct {
	Mode      *Mode
	Scan      scanHold
	Stopper   *supervision.Stopper
	Evictor   *supervision.Evictor
	Events    eventCloser
	Listeners listenerControl
	Starts    startCloser
	Health    pluginport.HealthSink
	Report    func(error)
}

func NewTeardown(d TeardownDeps) *Teardown {
	return &Teardown{
		mode: d.Mode, scan: d.Scan, stopper: d.Stopper, evictor: d.Evictor, events: d.Events, listeners: d.Listeners, starts: d.Starts,
		health: d.Health, report: d.Report, releases: &sync.WaitGroup{},
	}
}

// StopPlugin stops the process of the plugin, if one runs, and forgets its endpoint.
func (t *Teardown) StopPlugin(ctx context.Context, pluginID string) error {
	return t.stopper.StopPlugin(ctx, pluginID)
}

// RunStopped stops the process of the plugin and calls run while no plugin can start, neither for the keeper nor for a
// call. It first waits for the starts in progress. run must not call a plugin: that call would wait for ever.
func (t *Teardown) RunStopped(ctx context.Context, pluginID string, run func() error) error {
	t.scan.holdScan()
	defer t.scan.releaseScan()
	if err := t.stopper.StopPlugin(ctx, pluginID); err != nil {
		return err
	}
	return run()
}

// EvictIdle stops the plugins that hold no lease and have been idle for longer than their idle limit.
// defaultLimit is the limit of a plugin whose manifest sets none.
func (t *Teardown) EvictIdle(ctx context.Context, defaultLimit, gracePeriod time.Duration) []string {
	return t.stopper.EvictIdle(ctx, defaultLimit, gracePeriod)
}

// ReleaseProcess stops the process of the plugin where it holds no lease, and else as soon as it returns the
// last; a lease taken before that cancels the release, and a release asked while more than one call holds the
// process is dropped. A process without a lease takes no new call from then
// on and is stopped in the background, so ReleaseProcess returns at once: the plugin asks for the release from
// inside a call it serves, and its process can stop only once that call has its answer. TeardownAll waits for
// the stops.
func (t *Teardown) ReleaseProcess(ctx context.Context, pluginID string) {
	targets := t.stopper.TakeReleased(pluginID)
	if len(targets) == 0 {
		return
	}
	t.releases.Go(func() {
		t.stopper.StopReleased(context.WithoutCancel(ctx), targets)
	})
}

// IsStoppingProcess reports whether the token is that of a process the host stops and that has not exited yet.
// Such a process may still ask for its release while it drains its calls; it has nothing left to release.
func (t *Teardown) IsStoppingProcess(token string) bool {
	return t.stopper.IsStopping(token)
}

// SetSafeMode enables or disables safe recovery mode. Entering it stops every running plugin and takes
// the health items of every plugin out of their list.
func (t *Teardown) SetSafeMode(enabled bool) {
	t.mode.setSafe(enabled)
	if enabled {
		t.health.RemoveAll()
		for _, id := range t.stopper.ListRunning() {
			if err := t.stopper.StopPlugin(context.Background(), id); err != nil {
				t.report(err)
			}
		}
	}
	t.listeners.syncAll(context.Background())
}

// TeardownAll shuts down all active plugin processes.
func (t *Teardown) TeardownAll(ctx context.Context, gracePeriod time.Duration) error {
	t.evictor.Stop()

	firstErr := t.events.closeBus(ctx)

	t.mode.close()
	t.starts.closeStarts()
	t.releases.Wait()
	targets := t.stopper.TakeRunning()
	t.listeners.closeAll()

	if err := t.stopper.StopTargets(ctx, targets, gracePeriod); err != nil && firstErr == nil {
		firstErr = err
	}
	return firstErr
}

// IsEvicting reports whether the idle plugins are stopped on a timer.
func (t *Teardown) IsEvicting() bool {
	return t.evictor.IsRunning()
}
