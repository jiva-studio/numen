package supervision

import (
	"slices"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/localendpoint"
)

// processStart is a start that has not ended: the token its process was given, and what the process has asked
// of the host under it. A process calls the host as soon as it runs, before its ready line is read, so the
// token names the plugin from before the launch. The plugin has no endpoint and takes no lease until it is
// attached: its own leases wait here.
type processStart struct {
	pluginID string
	token    string
	sup      *lifecycle.Supervisor
	details  processDetails
	own      []plugin.Holder
}

// processDetails are the rows a process last reported about itself, and the revision of that report.
type processDetails struct {
	rows     []plugin.ProcessDetail
	revision uint64
}

// RegisterStart makes the token name the plugin while the start, named by its signal, is under way. Attaching the
// process moves the token to the running plugin. The caller calls end when the start has ended, however it ended: a
// token that was not moved names no plugin from then on, and the tasks, turns and vault locks of the process are cleared.
func (s *Supervisors) RegisterStart(pluginID, token string, sup *lifecycle.Supervisor, start <-chan struct{}) (end func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.starts[start] = &processStart{pluginID: pluginID, token: token, sup: sup}
	return func() { endStart(s, start) }
}

func endStart(s *Supervisors, signal <-chan struct{}) {
	s.mu.Lock()
	start, isPending := s.starts[signal]
	delete(s.starts, signal)
	isLast := isPending && !hasProcessLocked(s, start.pluginID)
	s.mu.Unlock()
	if isLast {
		s.handleDrop(start.pluginID)
	}
}

func hasProcess(s *Supervisors, pluginID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return hasProcessLocked(s, pluginID)
}

func hasProcessLocked(s *Supervisors, pluginID string) bool {
	if _, isRunning := s.runs[pluginID]; isRunning {
		return true
	}
	for _, start := range s.starts {
		if start.pluginID == pluginID {
			return true
		}
	}
	return false
}

func findStartLocked(s *Supervisors, token string) *processStart {
	var found *processStart
	for signal, start := range s.starts {
		// The supervisor no longer runs a start that was stopped before its process was attached.
		if localendpoint.IsTokenEqual(start.token, token) && isActivatingFor(start.sup, signal) {
			found = start
		}
	}
	return found
}

func findPluginStartLocked(s *Supervisors, pluginID, token string) *processStart {
	if start := findStartLocked(s, token); start != nil && start.pluginID == pluginID {
		return start
	}
	return nil
}

func (p *processStart) removeOwn(holder plugin.Holder) {
	if i := slices.IndexFunc(p.own, func(one plugin.Holder) bool { return plugin.IsSameHolder(one, holder) }); i >= 0 {
		p.own = slices.Delete(p.own, i, i+1)
	}
}

func takeOverStartLocked(s *Supervisors, signal <-chan struct{}, pluginID string, sup *lifecycle.Supervisor, run *processRun) {
	if start, isPending := s.starts[signal]; isPending {
		run.details = start.details
		for _, holder := range start.own {
			sup.Acquire(lifecycle.Lease{Kind: lifecycle.OwnLease, Holder: holder}, run.startTime)
		}
		delete(s.starts, signal)
	}
	s.runs[pluginID] = run
}
