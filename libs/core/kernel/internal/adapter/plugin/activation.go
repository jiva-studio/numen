package plugin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync/atomic"
	"time"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/supervision"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// PluginEnablement reports whether the settings of a plugin leave it enabled.
type PluginEnablement interface {
	// IsPluginEnabled reports whether the settings of the plugin leave it enabled.
	IsPluginEnabled(pluginID string) bool
}

// activationPlugins is what an activation reads of the set of plugins: which one a start is for, how to launch it and the hold
// against a scan of the folders.
type activationPlugins interface {
	getKnownPlugin(pluginID string) (manifest.DiscoveredPlugin, bool)
	getView() (setView, func())
	getLaunch(p manifest.DiscoveredPlugin) supervision.Launch
}

// hostState reports whether the host is shut down or in safe mode, and signals when it shuts down.
type hostState interface {
	IsClosed() bool
	IsSafeMode() bool
	GetClosedChan() <-chan struct{}
}

// startHold holds the set of plugins against a scan of the folders while a plugin starts.
type startHold interface {
	holdStart()
	releaseStart()
}

// configPusher gives a plugin its configuration around the start of its process.
type configPusher interface {
	awaitFirstConfigure(pluginID string)
	clearFirstConfigure(pluginID string)
	configureActivated(ctx context.Context, pluginID string) error
	waitFirstConfigure(ctx context.Context, pluginID string) error
}

// processStopper stops the process of a plugin that runs under a token.
type processStopper interface {
	StopProcess(ctx context.Context, pluginID, token string) error
}

// requirementReader reports the first unmet requirement for an activation.
type requirementReader interface {
	GetUnmet(backend manifest.Backend, kind string) string
}

// Activation starts the process of a plugin when something asks for it, counts the callers that
// hold it, and says which plugin a caller is.
type Activation struct {
	set        activationPlugins
	enablement PluginEnablement
	scan       startHold
	mode       hostState
	sups       *supervision.Supervisors
	processes  *supervision.Processes
	failures   *supervision.Failures
	config     configPusher
	stopper    processStopper
	clock      machineport.Clock
	requires   requirementReader
	starts     *sharedStarts

	handleStart atomic.Pointer[func(pluginID string)]
}

// ActivationDeps are what an Activation starts a plugin from: the set of plugins, the answer whether a plugin is enabled,
// the gate against a scan, the mode of the host, the supervisors and the processes of the plugins, their failures, the push
// of the configuration, the stop of a process and the clock.
type ActivationDeps struct {
	Set          activationPlugins
	Enablement   PluginEnablement
	Scan         startHold
	Mode         hostState
	Supervisors  *supervision.Supervisors
	Processes    *supervision.Processes
	Failures     *supervision.Failures
	Config       configPusher
	Stopper      processStopper
	Clock        machineport.Clock
	Requirements requirementReader
}

// NewActivation creates the activation of the plugins with none running.
func NewActivation(d ActivationDeps) *Activation {
	return &Activation{
		set: d.Set, enablement: d.Enablement, scan: d.Scan, mode: d.Mode, sups: d.Supervisors, processes: d.Processes,
		failures: d.Failures, config: d.Config, stopper: d.Stopper, clock: d.Clock, requires: d.Requirements,
		starts: newSharedStarts(),
	}
}

// SetOnStart sets what is called after the process of a plugin started and took its configuration; it returns at
// once and does its work on a goroutine of its own. It replaces what was set before.
func (a *Activation) SetOnStart(handleStart func(pluginID string)) {
	a.handleStart.Store(&handleStart)
}

// ClientLookup finds the HTTP client for calls to the plugin process an endpoint belongs to.
func (a *Activation) ClientLookup() transport.ClientLookup {
	return transport.NewClientLookup(a.sups.Clients())
}

// GetClient returns the client that calls the plugin an endpoint belongs to, served in this process or by a process of
// its own. The bridges and the proxies that call a plugin through the activation take it from here.
func (a *Activation) GetClient(endpoint transport.Endpoint) *http.Client {
	return a.ClientLookup().GetClient(endpoint)
}

// CheckPluginPermission verifies that the specified plugin holds the required permission.
func (a *Activation) CheckPluginPermission(pluginID, permission string) error {
	sup, ok := a.sups.Get(pluginID)
	if !ok {
		return errPluginNotFound
	}
	return sup.Permissions.Check(permission)
}

// GetPluginIDByToken returns the id of the plugin whose process was given the token, whether it runs or still
// starts. An empty token names none.
func (a *Activation) GetPluginIDByToken(token string) (string, bool) {
	if token == "" {
		return "", false
	}
	return a.sups.FindByToken(token)
}

func (a *Activation) GetSupervisor(pluginID string) (*lifecycle.Supervisor, bool) {
	return a.sups.Get(pluginID)
}

// HasEndpoint reports whether a plugin has the endpoint of a running process registered.
func (a *Activation) HasEndpoint(pluginID string) bool {
	_, ok := a.sups.GetEndpoint(pluginID)
	return ok
}

// AcquireOwn takes an own lease of the holder on a plugin whose process runs under the token, for work the
// plugin started on its own. It does not cancel a release of the process. ReleaseOwn returns the lease.
func (a *Activation) AcquireOwn(pluginID, token string, holder plugindomain.Holder) bool {
	return a.sups.AcquireOwn(pluginID, token, holder, a.clock.Now())
}

// ReleaseOwn returns an own lease of the holder on the process of the plugin that runs under the token.
func (a *Activation) ReleaseOwn(pluginID, token string, holder plugindomain.Holder) {
	a.sups.Release(pluginID, token, lifecycle.Lease{Kind: lifecycle.OwnLease, Holder: holder}, a.clock.Now())
}

// AcquireRunningForQuestion takes a question lease of the holder on a plugin whose process runs and returns
// the endpoint of the process. A plugin whose process does not run is not started and returns false.
// ReleaseQuestion returns the lease.
func (a *Activation) AcquireRunningForQuestion(pluginID string, holder plugindomain.Holder) (transport.Endpoint, bool) {
	sup, ok := a.sups.Get(pluginID)
	if !ok {
		return supervision.CreateNoEndpoint(), false
	}
	return a.sups.AcquireRunning(pluginID, sup, createQuestionLease(holder), a.clock.Now())
}

// Release returns a use lease of the holder on the process of a plugin that runs under the token, the token of
// the endpoint the lease was taken with. A released process that holds no lease after it is stopped at once.
func (a *Activation) Release(pluginID, token string, holder plugindomain.Holder) {
	a.sups.Release(pluginID, token, useLease(holder), a.clock.Now())
}

// ReleaseQuestion returns a question lease of the holder on the process of a plugin that runs under the token.
// A process that holds no lease after it and was released or never used since it started is stopped at once.
func (a *Activation) ReleaseQuestion(pluginID, token string, holder plugindomain.Holder) {
	a.sups.Release(pluginID, token, createQuestionLease(holder), a.clock.Now())
}

func useLease(holder plugindomain.Holder) lifecycle.Lease {
	return lifecycle.Lease{Kind: lifecycle.UseLease, Holder: holder}
}

func createQuestionLease(holder plugindomain.Holder) lifecycle.Lease {
	return lifecycle.Lease{Kind: lifecycle.QuestionLease, Holder: holder}
}

func (a *Activation) prepareSupervisor(ctx context.Context, pluginID string) (manifest.DiscoveredPlugin, *lifecycle.Supervisor, error) {
	if a.mode.IsClosed() {
		return manifest.DiscoveredPlugin{}, nil, errHostClosed
	}
	if a.mode.IsSafeMode() {
		return manifest.DiscoveredPlugin{}, nil, &plugindomain.UnavailableError{PluginID: pluginID, Reason: plugindomain.Disabled, Err: plugindomain.ErrSafeMode}
	}

	p, ok := a.set.getKnownPlugin(pluginID)
	if !ok {
		return manifest.DiscoveredPlugin{}, nil, &plugindomain.UnavailableError{
			PluginID: pluginID, Reason: plugindomain.NotInstalled, Err: errPluginNotFound,
		}
	}

	sup := a.sups.Register(p)

	if !a.enablement.IsPluginEnabled(pluginID) {
		return manifest.DiscoveredPlugin{}, nil, &plugindomain.UnavailableError{PluginID: pluginID, Reason: plugindomain.Disabled}
	}
	v, release := a.set.getView()
	hasBackend := v.hasBackend(p)
	release()
	if !hasBackend {
		return manifest.DiscoveredPlugin{}, nil, &plugindomain.UnavailableError{PluginID: pluginID, Reason: plugindomain.WithoutBackend}
	}
	if unmet := a.requires.GetUnmet(p.Manifest.Backend, getActivationKind(ctx)); unmet != "" {
		return manifest.DiscoveredPlugin{}, nil, &plugindomain.UnavailableError{
			PluginID: pluginID, Reason: plugindomain.RequirementUnmet, Requirement: unmet, Err: fmt.Errorf("it requires %s", unmet),
		}
	}

	return p, sup, nil
}

func (a *Activation) settlePluginInState(
	ctx context.Context,
	pluginID string,
	sup *lifecycle.Supervisor,
	state lifecycle.ProcessState,
	lease lifecycle.Lease,
) (transport.Endpoint, bool, error) {
	switch state {
	case lifecycle.StateDeactivating:
		err := sup.WaitWhileDeactivating(ctx)
		return supervision.CreateNoEndpoint(), err != nil, err
	case lifecycle.StateActivating:
		if plugindomain.IsCallingProcess(ctx, pluginID) {
			return supervision.CreateNoEndpoint(), true, &plugindomain.UnavailableError{
				PluginID: pluginID, Reason: plugindomain.NotStarted, Err: errCallsItselfWhileStarting,
			}
		}
		endpoint, ready, err := a.starts.await(ctx, sup, func() (transport.Endpoint, bool) {
			return a.sups.AcquireRunning(pluginID, sup, lease, a.clock.Now())
		})
		return endpoint, ready || err != nil, err
	default:
		if err := sup.Teardown(ctx, 0, nil); err != nil && !errors.Is(err, lifecycle.ErrProcessNotRunning) {
			return supervision.CreateNoEndpoint(), true, fmt.Errorf("retire unreachable plugin %s: %w", pluginID, err)
		}
		return supervision.CreateNoEndpoint(), false, nil
	}
}

// EnsureActive starts the plugin where its process does not run, takes a use lease of the holder on it and
// returns its endpoint. It then downloads what the plugin declares and is not on this machine, unless the context comes from
// withBackgroundActivation; a failed download releases the lease, is returned and is no failure of the plugin. Release returns the lease.
func (a *Activation) EnsureActive(ctx context.Context, pluginID string, holder plugindomain.Holder) (transport.Endpoint, error) {
	endpoint, err := a.ensureActiveDuringDiscovery(ctx, pluginID, useLease(holder))
	if err != nil || getActivationKind(ctx) == activationBackground {
		return endpoint, err
	}
	if err := ensureProvisioned(ctx, a.set, a.processes, pluginID); err != nil {
		a.Release(pluginID, endpoint.Token, holder)
		return supervision.CreateNoEndpoint(), err
	}
	return endpoint, nil
}

// EnsureRunning takes the plugin for a call that must not start it. Where its process runs or is starting it takes a
// question lease, which does not move the idle countdown, so the call does not keep a backend running that nothing
// else uses; where the host keeps the persistent backend and its process does not run it starts it as EnsureActive
// does and takes a use lease. Else it returns an UnavailableError with the reason NotStarted. A plugin whose
// requirement does not hold returns that first. isQuestion tells which lease was taken: ReleaseQuestion returns a
// question lease and Release a use lease.
func (a *Activation) EnsureRunning(
	ctx context.Context, pluginID string, holder plugindomain.Holder,
) (endpoint transport.Endpoint, isQuestion bool, err error) {
	p, sup, err := a.prepareSupervisor(ctx, pluginID)
	if err != nil {
		return supervision.CreateNoEndpoint(), false, err
	}
	if state := sup.GetState(); state != lifecycle.StateDormant && state != lifecycle.StateDeactivating {
		endpoint, err := a.EnsureActiveForQuestion(ctx, pluginID, holder)
		return endpoint, true, err
	}
	v, release := a.set.getView()
	isKept := p.Manifest.Backend.IsPersistent() && v.isKept(pluginID)
	release()
	if !isKept {
		return supervision.CreateNoEndpoint(), false, &plugindomain.UnavailableError{PluginID: pluginID, Reason: plugindomain.NotStarted}
	}
	endpoint, err = a.EnsureActive(ctx, pluginID, holder)
	return endpoint, false, err
}

type backgroundActivationKey struct{}

func withBackgroundActivation(ctx context.Context) context.Context {
	return context.WithValue(ctx, backgroundActivationKey{}, struct{}{})
}

func getActivationKind(ctx context.Context) string {
	if ctx.Value(backgroundActivationKey{}) != nil {
		return activationBackground
	}
	return activationCall
}

func ensureProvisioned(ctx context.Context, set activationPlugins, processes *supervision.Processes, pluginID string) error {
	p, ok := set.getKnownPlugin(pluginID)
	if !ok {
		return nil
	}
	requirements := set.getLaunch(p).Requirements
	if len(requirements) == 0 {
		return nil
	}
	return processes.EnsureProvisioned(ctx, requirements)
}

// EnsureActiveForQuestion starts the plugin where its process does not run, takes a question lease of the
// holder on it and returns its endpoint. ReleaseQuestion returns the lease.
func (a *Activation) EnsureActiveForQuestion(
	ctx context.Context, pluginID string, holder plugindomain.Holder,
) (transport.Endpoint, error) {
	return a.ensureActiveDuringDiscovery(ctx, pluginID, createQuestionLease(holder))
}

func (a *Activation) ensureActiveDuringDiscovery(
	ctx context.Context, pluginID string, lease lifecycle.Lease,
) (transport.Endpoint, error) {
	a.scan.holdStart()
	start, endpoint, err := a.claimActivation(ctx, pluginID, lease)
	if start != nil {
		run := func(startCtx context.Context) (transport.Endpoint, func(), error) {
			return a.startProcess(startCtx, *start, lease)
		}
		return a.starts.run(ctx, start.signal, a.mode.GetClosedChan(), run, a.scan.releaseStart)
	}
	a.scan.releaseStart()
	if err != nil {
		return endpoint, err
	}
	if err := a.config.waitFirstConfigure(ctx, pluginID); err != nil {
		a.sups.Release(pluginID, endpoint.Token, lease, a.clock.Now())
		return supervision.CreateNoEndpoint(), err
	}
	if _, ok := a.sups.FindByToken(endpoint.Token); !ok {
		return supervision.CreateNoEndpoint(), fmt.Errorf("plugin %s stopped before it took its first settings: %w",
			pluginID, lifecycle.ErrActivationAborted)
	}
	return endpoint, nil
}

type claimedStart struct {
	plugin manifest.DiscoveredPlugin
	sup    *lifecycle.Supervisor
	signal <-chan struct{}
}

func (a *Activation) claimActivation(
	ctx context.Context, pluginID string, lease lifecycle.Lease,
) (*claimedStart, transport.Endpoint, error) {
	for {
		p, sup, err := a.prepareSupervisor(ctx, pluginID)
		if err != nil {
			return nil, supervision.CreateNoEndpoint(), err
		}

		claim := a.sups.Begin(pluginID, sup, lease, a.clock.Now())
		if claim.Running {
			return nil, claim.Endpoint, nil
		}
		if !claim.Started {
			endpoint, isDone, err := a.settlePluginInState(ctx, pluginID, sup, claim.State, lease)
			if isDone {
				return nil, endpoint, err
			}
			continue
		}
		if a.mode.IsClosed() {
			sup.SetDormant(errHostClosed)
			return nil, supervision.CreateNoEndpoint(), errHostClosed
		}
		if err := ctx.Err(); err != nil {
			a.failures.FailActivation(ctx, p.Manifest.ID, p.Manifest.Name, sup, claim.Start, err)
			return nil, supervision.CreateNoEndpoint(), err
		}

		return &claimedStart{plugin: p, sup: sup, signal: claim.Start}, supervision.CreateNoEndpoint(), nil
	}
}

func (a *Activation) startProcess(
	ctx context.Context, start claimedStart, lease lifecycle.Lease,
) (transport.Endpoint, func(), error) {
	p := start.plugin
	launch := a.set.getLaunch(p)
	launch.Lease = lease
	launch.Start = start.signal
	// The wait begins before the endpoint is known, so a caller that finds the endpoint waits for the first settings.
	a.config.awaitFirstConfigure(p.Manifest.ID)
	endpoint, err := a.processes.Start(ctx, launch, start.sup)
	if err != nil {
		a.config.clearFirstConfigure(p.Manifest.ID)
		a.failures.FailActivation(ctx, p.Manifest.ID, p.Manifest.Name, start.sup, start.signal, err)
		return endpoint, nil, err
	}
	a.failures.Clear(p.Manifest.ID, start.sup)
	// The process outlives a caller that leaves now; a later caller must find it configured.
	configureCtx, cancel := detachConfigure(ctx, a.processes.GetActivationTimeout(), a.mode.GetClosedChan())
	defer cancel()
	if err := a.config.configureActivated(configureCtx, p.Manifest.ID); err != nil {
		// The process is stopped before the wait for its first settings ends, so no caller gets it without them.
		stopErr := a.stopper.StopProcess(context.WithoutCancel(ctx), p.Manifest.ID, endpoint.Token)
		a.config.clearFirstConfigure(p.Manifest.ID)
		return supervision.CreateNoEndpoint(), nil, errors.Join(err, stopErr)
	}
	if handleStart := a.handleStart.Load(); handleStart != nil && *handleStart != nil {
		(*handleStart)(p.Manifest.ID)
	}
	return endpoint, func() { a.sups.Release(p.Manifest.ID, endpoint.Token, lease, a.clock.Now()) }, nil
}

func detachConfigure(ctx context.Context, timeout time.Duration, closed <-chan struct{}) (context.Context, context.CancelFunc) {
	configureCtx := context.WithoutCancel(ctx)
	var cancel context.CancelFunc
	if timeout > 0 {
		configureCtx, cancel = context.WithTimeout(configureCtx, timeout)
	} else {
		configureCtx, cancel = context.WithCancel(configureCtx)
	}
	go cancelOnClose(configureCtx, cancel, closed)
	return configureCtx, cancel
}
