package supervision

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/exitwatch"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/localendpoint"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

const rpcShutdownGrace = 2 * time.Second

// Supervisors keeps, for each plugin, the supervisor of its process, the idle limit its manifest sets,
// the process that runs, the start that has not ended and the client that calls the process. One lock guards
// them, so that a plugin is never started twice and never stopped half way. The watchers of RunningProcesses are
// signaled under either side of the lock and changed only under the write side.
type Supervisors struct {
	mu         sync.RWMutex
	byPlugin   map[string]registeredPlugin
	runs       map[string]*processRun
	starts     map[<-chan struct{}]*processStart
	clients    *transport.Clients
	report     func(error)
	handleDrop func(pluginID string)
	stopIdle   func(pluginID string)

	Exits    exitwatch.Hook
	watchers []chan struct{}
}

// registeredPlugin is the supervisor of a plugin and the idle limit its manifest sets, zero for none.
type registeredPlugin struct {
	sup       *lifecycle.Supervisor
	idleLimit time.Duration
}

// processRun is the process of a plugin that runs: its endpoint, the ports it reported for its
// listeners, when it started and whether the plugin released it.
type processRun struct {
	endpoint      transport.Endpoint
	listenerPorts map[string]int
	details       processDetails
	startTime     time.Time
	isReleased    bool
}

// NewSupervisors returns the supervisors of a host that has no plugin. report receives the problems
// a supervisor meets, and onDrop is called with the id of a plugin whose process ended.
func NewSupervisors(report func(error), handleDrop func(pluginID string)) *Supervisors {
	return &Supervisors{
		byPlugin:   make(map[string]registeredPlugin),
		runs:       make(map[string]*processRun),
		starts:     make(map[<-chan struct{}]*processStart),
		clients:    transport.NewClients(),
		report:     report,
		handleDrop: handleDrop,
	}
}

// Register returns the supervisor of the plugin, which it makes where there is none, and gives it the
// permissions and the idle limit the manifest declares.
func (s *Supervisors) Register(p manifest.DiscoveredPlugin) *lifecycle.Supervisor {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := p.Manifest.ID
	sup, exists := getSupervisorLocked(s, id)
	if !exists {
		sup = lifecycle.New(s.report)
		sup.SetOnExit(func(lifecycle.Exit) { s.Drop(id) })
	}
	sup.Permissions.Set(p.Manifest.Permissions)
	s.byPlugin[id] = registeredPlugin{sup: sup, idleLimit: p.Manifest.Backend.GetIdleStopTime()}
	return sup
}

func (s *Supervisors) Get(pluginID string) (*lifecycle.Supervisor, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sup, ok := getSupervisorLocked(s, pluginID)
	return sup, ok
}

func getSupervisorLocked(s *Supervisors, pluginID string) (*lifecycle.Supervisor, bool) {
	registered, ok := s.byPlugin[pluginID]
	return registered.sup, ok
}

// Forget removes the supervisor of the plugin.
func (s *Supervisors) Forget(pluginID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.byPlugin, pluginID)
}

// GetEndpoint returns the endpoint of the running process of the plugin.
func (s *Supervisors) GetEndpoint(pluginID string) (transport.Endpoint, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	run, ok := s.runs[pluginID]
	if !ok {
		return transport.Endpoint{}, false
	}
	return run.endpoint, true
}

func getEndpointLocked(s *Supervisors, pluginID string) transport.Endpoint {
	if run, ok := s.runs[pluginID]; ok {
		return run.endpoint
	}
	return transport.Endpoint{}
}

func getStartTimeLocked(s *Supervisors, pluginID string) time.Time {
	if run, ok := s.runs[pluginID]; ok {
		return run.startTime
	}
	return time.Time{}
}

func isReleasedLocked(s *Supervisors, pluginID string) bool {
	run, ok := s.runs[pluginID]
	return ok && run.isReleased
}

// FindByToken returns the id of the plugin whose process was given the token: a running one, or one whose start has
// not ended.
func (s *Supervisors) FindByToken(token string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var pluginID string
	var found bool
	for id, run := range s.runs {
		if localendpoint.IsTokenEqual(run.endpoint.Token, token) {
			pluginID, found = id, true
		}
	}
	if start := findStartLocked(s, token); start != nil {
		return start.pluginID, true
	}
	return pluginID, found
}

// IsActive reports whether the process of the plugin is active or idle.
func (s *Supervisors) IsActive(pluginID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sup, ok := getSupervisorLocked(s, pluginID)
	if !ok {
		return false
	}
	state := sup.GetState()
	return state == lifecycle.StateActive || state == lifecycle.StateIdle
}

// ListRunning returns the ids of the plugins whose supervisor is not dormant.
func (s *Supervisors) ListRunning() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := make([]string, 0, len(s.byPlugin))
	for id, registered := range s.byPlugin {
		sup := registered.sup
		if sup.GetState() != lifecycle.StateDormant {
			ids = append(ids, id)
		}
	}
	return ids
}

// ListEndpointOwners returns the ids of the plugins that have an endpoint.
func (s *Supervisors) ListEndpointOwners() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := make([]string, 0, len(s.runs))
	for id := range s.runs {
		ids = append(ids, id)
	}
	return ids
}

// GetListenerPort returns the port the process of the plugin reported for a listener.
func (s *Supervisors) GetListenerPort(pluginID, name string) (int, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	run, ok := s.runs[pluginID]
	if !ok {
		return 0, false
	}
	port, ok := run.listenerPorts[name]
	return port, ok
}

// Release gives up the lease on the plugin if its endpoint is still the one the token names: a lease taken
// on an earlier process of the plugin is gone with that process. A process that holds no other lease is
// stopped at once where it was released or never used since it started. A start under the token only forgets an own
// lease the process took: the caller that waits for the start still gets it.
func (s *Supervisors) Release(pluginID, token string, lease lifecycle.Lease, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if start := findPluginStartLocked(s, pluginID, token); start != nil {
		if lease.Kind == lifecycle.OwnLease {
			start.removeOwn(lease.Holder)
		}
		return
	}
	sup, ok := getSupervisorLocked(s, pluginID)
	if !ok || token == "" || getEndpointLocked(s, pluginID).Token != token {
		return
	}
	returnHoldLocked(s, pluginID, sup, lease, now)
}

// AcquireOwn takes an own lease of the holder on the plugin if its endpoint is still the one the token
// names, and reports whether it did. An own lease does not cancel a release of the process. One taken while the plugin
// starts holds the process from the moment it is attached.
func (s *Supervisors) AcquireOwn(pluginID, token string, holder plugin.Holder, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if start := findPluginStartLocked(s, pluginID, token); start != nil {
		start.own = append(start.own, holder)
		return true
	}
	sup, ok := getSupervisorLocked(s, pluginID)
	if !ok || token == "" || getEndpointLocked(s, pluginID).Token != token {
		return false
	}
	_, isTaken := acquireRunningLocked(s, pluginID, sup, lifecycle.Lease{Kind: lifecycle.OwnLease, Holder: holder}, now)
	return isTaken
}

func returnHoldLocked(s *Supervisors, pluginID string, sup *lifecycle.Supervisor, lease lifecycle.Lease, now time.Time) {
	sup.Release(lease, now)
	notifyLocked(s)
	usage, isRunning := sup.GetUsage()
	if isRunning && usage.IsIdle && (isReleasedLocked(s, pluginID) || !usage.IsUsed) && s.stopIdle != nil {
		go s.stopIdle(pluginID)
	}
}

// Clients returns the clients that call the processes, by the token each process was given.
func (s *Supervisors) Clients() *transport.Clients {
	return s.clients
}

// Drop forgets the endpoint and the client of a plugin whose process ended.
func (s *Supervisors) Drop(pluginID string) {
	s.mu.Lock()
	s.clients.Remove(getEndpointLocked(s, pluginID).Token)
	forgetEndpointLocked(s, pluginID)
	s.mu.Unlock()
	s.handleDrop(pluginID)
}

func forgetEndpointLocked(s *Supervisors, pluginID string) {
	delete(s.runs, pluginID)
}

// Claim is what Begin found. Start is the signal of the start Begin began, as SetActivating returned it, and
// names that start to AttachProcess, AttachInProcess and Failures.FailActivation.
type Claim struct {
	Endpoint transport.Endpoint
	Running  bool
	State    lifecycle.ProcessState
	Started  bool
	Start    <-chan struct{}
}

// Begin takes the lease on the running plugin, or reports the state of the supervisor, or sets a dormant
// supervisor to activating with the holder of the lease as its starter.
func (s *Supervisors) Begin(pluginID string, sup *lifecycle.Supervisor, lease lifecycle.Lease, now time.Time) Claim {
	s.mu.Lock()
	defer s.mu.Unlock()
	if endpoint, ok := acquireRunningLocked(s, pluginID, sup, lease, now); ok {
		return Claim{Endpoint: endpoint, Running: true, State: lifecycle.StateDormant, Started: false, Start: nil}
	}
	if state := sup.GetState(); state != lifecycle.StateDormant {
		return Claim{Endpoint: CreateNoEndpoint(), Running: false, State: state, Started: false, Start: nil}
	}
	start := sup.SetActivating(lease.Holder)
	return Claim{Endpoint: CreateNoEndpoint(), Running: false, State: lifecycle.StateDormant, Started: true, Start: start}
}

// AcquireRunning takes the lease on the plugin and returns its endpoint if a process of it runs. A use
// lease cancels a release of the process.
func (s *Supervisors) AcquireRunning(
	pluginID string, sup *lifecycle.Supervisor, lease lifecycle.Lease, now time.Time,
) (transport.Endpoint, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return acquireRunningLocked(s, pluginID, sup, lease, now)
}

func acquireRunningLocked(
	s *Supervisors, pluginID string, sup *lifecycle.Supervisor, lease lifecycle.Lease, now time.Time,
) (transport.Endpoint, bool) {
	run, ok := s.runs[pluginID]
	if !ok || IsNoEndpoint(run.endpoint) || run.endpoint.Token == "" || !sup.Acquire(lease, now) {
		return CreateNoEndpoint(), false
	}
	if lease.Kind == lifecycle.UseLease {
		run.isReleased = false
	}
	notifyLocked(s)
	return run.endpoint, true
}

// ProcessAttachment is what AttachProcess records for a started plugin process, with the first
// lease on it and the signal of the start that launched it.
type ProcessAttachment struct {
	PluginID   string
	Supervisor *lifecycle.Supervisor
	Start      <-chan struct{}
	Group      *lifecycle.Group
	Endpoint   transport.Endpoint
	Listeners  map[string]int
	Now        time.Time
	HandleExit func(lifecycle.Exit)
	Lease      lifecycle.Lease
}

// AttachProcess records a process the supervisor now tracks, with its endpoint and the ports of its
// listeners, and takes the first hold on it. It fails where the start was aborted meanwhile, also where
// the supervisor is activating for a later start. onExit runs after the endpoint is forgotten when the
// process exits; it is set before the process is waited on, so the exit of a process that ends at once
// runs it too.
func (s *Supervisors) AttachProcess(ctx context.Context, attach ProcessAttachment) error {
	pluginID, sup, group, endpoint := attach.PluginID, attach.Supervisor, attach.Group, attach.Endpoint
	now, listeners, onExit := attach.Now, attach.Listeners, attach.HandleExit
	s.mu.Lock()
	defer s.mu.Unlock()
	if !isActivatingFor(sup, attach.Start) {
		return lifecycle.ErrActivationAborted
	}
	sup.SetOnExit(func(exit lifecycle.Exit) {
		s.Drop(pluginID)
		onExit(exit)
		s.Exits.Notify(pluginID, sup.GetExitSignal())
	})
	if err := sup.Attach(ctx, group, now); err != nil {
		return fmt.Errorf("attach plugin %s: %w", pluginID, err)
	}
	sup.Acquire(attach.Lease, now)
	takeOverStartLocked(s, attach.Start, pluginID, sup, &processRun{endpoint: endpoint, listenerPorts: listeners, startTime: now, isReleased: false})
	sup.SetRPCShutdown(createRPCShutdown(endpoint, s.clients.Get(endpoint), rpcShutdownGrace))
	sup.FinishActivating()
	exit := sup.GetExitSignal()
	go func() {
		<-exit
		s.NotifyChange()
	}()
	notifyLocked(s)
	return nil
}

// AttachInProcess records the endpoint of a plugin served inside this process and activates it with the first
// lease on it. It fails where the start, named by its signal, was aborted meanwhile.
func (s *Supervisors) AttachInProcess(
	pluginID string, sup *lifecycle.Supervisor, start <-chan struct{}, endpoint transport.Endpoint, lease lifecycle.Lease, now time.Time,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !isActivatingFor(sup, start) {
		return lifecycle.ErrActivationAborted
	}
	sup.ActivateInProcess(lease, now)
	takeOverStartLocked(s, start, pluginID, sup, &processRun{endpoint: endpoint, listenerPorts: nil, startTime: now, isReleased: false})
	notifyLocked(s)
	return nil
}

// SetEndpoint records the endpoint of a plugin as a process of it would have reported it.
func (s *Supervisors) SetEndpoint(pluginID string, endpoint transport.Endpoint) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if run, ok := s.runs[pluginID]; ok {
		run.endpoint = endpoint
		return
	}
	s.runs[pluginID] = &processRun{endpoint: endpoint, listenerPorts: nil, startTime: time.Time{}, isReleased: false}
}

// NotifyChange tells the watchers of RunningProcesses that a plugin took or returned a lease, or
// stopped, outside the calls of the supervisors.
func (s *Supervisors) NotifyChange() {
	s.mu.RLock()
	defer s.mu.RUnlock()
	notifyLocked(s)
}

func notifyLocked(s *Supervisors) {
	for _, watcher := range s.watchers {
		select {
		case watcher <- struct{}{}:
		default:
		}
	}
}

func isActivatingFor(sup *lifecycle.Supervisor, start <-chan struct{}) bool {
	return sup.GetState() == lifecycle.StateActivating && sup.GetActivatingChan() == start
}
