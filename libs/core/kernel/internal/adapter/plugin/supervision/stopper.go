package supervision

import (
	"context"
	"errors"
	"fmt"
	"time"

	domainlogs "github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
)

const (
	stopPluginGracePeriod = 2 * time.Second
	stopPluginTimeout     = 5 * time.Second
	evictInterval         = 30 * time.Second
	evictTimeout          = 5 * time.Second
)

// IdleThreshold is how long a plugin without a lease may stay idle before the host stops it, where its
// manifest sets no idle limit.
const IdleThreshold = 180 * time.Second

// stdinHolder closes the pipes the starts of the processes hold open.
type stdinHolder interface {
	CloseStdin(pluginID string, pid int)
	CloseAllStdins() error
}

// serviceEndpoint forgets what the host endpoint holds for a plugin, and closes the endpoint.
type serviceEndpoint interface {
	ClearPlugin(pluginID string)
	CloseHostEndpoint(ctx context.Context) error
}

// Stopper stops the processes of the plugins: one on request, the idle ones when asked, and the ones
// that still run when the host shuts down. It records each stop and how long it took.
type Stopper struct {
	sups      *Supervisors
	processes stdinHolder
	services  serviceEndpoint
	clock     machineport.Clock
	report    func(error)
	record    func(domainlogs.Entry)
}

// NewStopper returns the stopper of the processes the supervisors track. It also stops a process that
// returns its last lease where the process was released or never used since it started.
func NewStopper(
	sups *Supervisors, processes stdinHolder, services serviceEndpoint, clock machineport.Clock, report func(error), record func(domainlogs.Entry),
) *Stopper {
	stopper := &Stopper{sups: sups, processes: processes, services: services, clock: clock, report: report, record: record}
	sups.mu.Lock()
	sups.stopIdle = func(pluginID string) { stopper.evictIdlePlugin(context.Background(), pluginID) }
	sups.mu.Unlock()
	return stopper
}

// StopPlugin stops the process of the plugin, if one runs, and forgets its endpoint.
func (s *Stopper) StopPlugin(ctx context.Context, pluginID string) error {
	target, ok := takeTarget(s.sups, pluginID)
	if !ok {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, stopPluginTimeout)
	defer cancel()
	if err := s.stopTarget(ctx, target, stopPluginGracePeriod); err != nil && !errors.Is(err, lifecycle.ErrProcessNotRunning) {
		return fmt.Errorf("stop plugin %s: %w", pluginID, err)
	}
	return nil
}

// StopProcess stops the process of the plugin that runs under the token and forgets its endpoint. A later
// process of the plugin, under another token, is left running.
func (s *Stopper) StopProcess(ctx context.Context, pluginID, token string) error {
	target, ok := takeTargetByToken(s.sups, pluginID, token)
	if !ok {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, stopPluginTimeout)
	defer cancel()
	if err := s.stopTarget(ctx, target, stopPluginGracePeriod); err != nil && !errors.Is(err, lifecycle.ErrProcessNotRunning) {
		return fmt.Errorf("stop plugin %s: %w", pluginID, err)
	}
	return nil
}

func (s *Stopper) stopTarget(ctx context.Context, target Target, gracePeriod time.Duration) error {
	began := s.clock.Now()
	rpcShutdown := createRPCShutdown(target.Endpoint, s.sups.Clients().Get(target.Endpoint), gracePeriod)
	err := target.Sup.Teardown(ctx, gracePeriod, rpcShutdown)
	if !errors.Is(err, lifecycle.ErrProcessNotRunning) {
		RecordPluginStop(s.record, target.ID, s.clock.Now().Sub(began))
	}
	s.sups.Clients().Remove(target.Endpoint.Token)
	s.processes.CloseStdin(target.ID, target.PID)
	// The next start of a built-in plugin may be under way: its supervisor is dormant during the shutdown call.
	if !hasProcess(s.sups, target.ID) {
		s.services.ClearPlugin(target.ID)
	}
	s.sups.NotifyChange()
	return err
}

// EvictIdle stops the plugins that hold no lease and have been idle for longer than their idle limit.
// defaultLimit is the limit of a plugin whose manifest sets none.
func (s *Stopper) EvictIdle(ctx context.Context, defaultLimit, gracePeriod time.Duration) []string {
	return s.EvictTargets(ctx, takeIdleTargets(s.sups, defaultLimit, s.clock.Now()), gracePeriod)
}

func (s *Stopper) evictIdlePlugin(ctx context.Context, pluginID string) {
	ctx, cancel := context.WithTimeout(ctx, stopPluginTimeout)
	defer cancel()
	s.EvictTargets(ctx, takeIdleTarget(s.sups, pluginID, IdleThreshold, s.clock.Now()), stopPluginGracePeriod)
}

// TakeReleased marks the running plugin released and returns its process as a target to stop where it holds
// no lease: from then on the process takes no new call. A plugin that holds a lease is stopped once it holds
// none. A plugin that more than one call holds is not marked: the release was asked from one of them.
// A plugin that still starts is not marked either: a caller waits for it. StopReleased stops the targets.
func (s *Stopper) TakeReleased(pluginID string) []Target {
	return takeReleasedTarget(s.sups, pluginID, s.clock.Now())
}

// IsStopping reports whether the token is that of a process taken to stop that has not exited: the host no
// longer serves calls under the token but still keeps the client it stops the process through.
func (s *Stopper) IsStopping(token string) bool {
	if _, isRunning := s.sups.FindByToken(token); isRunning || token == "" {
		return false
	}
	return s.sups.Clients().Has(token)
}

// StopReleased stops the targets TakeReleased returned and returns the ids of the ones it stopped.
func (s *Stopper) StopReleased(ctx context.Context, targets []Target) []string {
	ctx, cancel := context.WithTimeout(ctx, stopPluginTimeout)
	defer cancel()
	return s.EvictTargets(ctx, targets, stopPluginGracePeriod)
}

// EvictTargets stops the targets and returns the ids of the ones it stopped. It reports a failure to stop one.
func (s *Stopper) EvictTargets(ctx context.Context, targets []Target, gracePeriod time.Duration) []string {
	evicted := make([]string, 0, len(targets))
	for _, target := range targets {
		if err := s.stopTarget(ctx, target, gracePeriod); err != nil && !errors.Is(err, lifecycle.ErrProcessNotRunning) {
			s.report(fmt.Errorf("evict plugin %s: %w", target.ID, err))
			continue
		}
		evicted = append(evicted, target.ID)
	}
	return evicted
}

// ListRunning returns the ids of the plugins whose supervisor is not dormant.
func (s *Stopper) ListRunning() []string {
	return s.sups.ListRunning()
}

// TakeRunning returns, as targets to stop, the plugins whose supervisor is not dormant, and forgets
// their endpoints.
func (s *Stopper) TakeRunning() []Target {
	return takeRunningTargets(s.sups)
}

// StopTargets stops the targets, closes the pipes held and the endpoint of the host, and returns the
// first failure.
func (s *Stopper) StopTargets(ctx context.Context, targets []Target, gracePeriod time.Duration) error {
	var firstErr error
	for _, target := range targets {
		if err := s.stopTarget(ctx, target, gracePeriod); err != nil && firstErr == nil && !errors.Is(err, lifecycle.ErrProcessNotRunning) {
			firstErr = err
		}
	}
	if err := s.processes.CloseAllStdins(); err != nil && firstErr == nil {
		firstErr = err
	}
	if err := s.services.CloseHostEndpoint(ctx); err != nil && firstErr == nil {
		firstErr = err
	}
	return firstErr
}
