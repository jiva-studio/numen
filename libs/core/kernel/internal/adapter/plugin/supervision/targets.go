package supervision

import (
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
)

// Target is a plugin whose process is to be stopped, with what stopping it needs.
type Target struct {
	ID       string
	PID      int
	Sup      *lifecycle.Supervisor
	Endpoint transport.Endpoint
}

func takeTargetLocked(s *Supervisors, id string, sup *lifecycle.Supervisor, pid int) Target {
	target := Target{ID: id, PID: pid, Sup: sup, Endpoint: getEndpointLocked(s, id)}
	forgetEndpointLocked(s, id)
	return target
}

func takeTarget(s *Supervisors, pluginID string) (Target, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sup, ok := getSupervisorLocked(s, pluginID)
	if !ok {
		return Target{}, false
	}
	return takeTargetLocked(s, pluginID, sup, sup.Child.GetProcessID()), true
}

func takeTargetByToken(s *Supervisors, pluginID, token string) (Target, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sup, ok := getSupervisorLocked(s, pluginID)
	if !ok || token == "" || getEndpointLocked(s, pluginID).Token != token {
		return Target{}, false
	}
	return takeTargetLocked(s, pluginID, sup, sup.Child.GetProcessID()), true
}

func takeIdleTargets(s *Supervisors, defaultLimit time.Duration, now time.Time) []Target {
	s.mu.Lock()
	defer s.mu.Unlock()
	var targets []Target
	for id, registered := range s.byPlugin {
		sup := registered.sup
		pid := sup.Child.GetProcessID()
		if sup.BeginDeactivation(getIdleLimitLocked(s, id, defaultLimit), now) {
			targets = append(targets, takeTargetLocked(s, id, sup, pid))
		}
	}
	return targets
}

func takeIdleTarget(s *Supervisors, pluginID string, defaultLimit time.Duration, now time.Time) []Target {
	s.mu.Lock()
	defer s.mu.Unlock()
	sup, ok := getSupervisorLocked(s, pluginID)
	if !ok {
		return nil
	}
	pid := sup.Child.GetProcessID()
	if !sup.BeginDeactivation(getIdleLimitLocked(s, pluginID, defaultLimit), now) {
		return nil
	}
	return []Target{takeTargetLocked(s, pluginID, sup, pid)}
}

func takeRunningTargets(s *Supervisors) []Target {
	s.mu.Lock()
	defer s.mu.Unlock()
	var targets []Target
	for id, registered := range s.byPlugin {
		sup := registered.sup
		if sup.GetState() != lifecycle.StateDormant {
			targets = append(targets, takeTargetLocked(s, id, sup, sup.Child.GetProcessID()))
		}
	}
	return targets
}

func takeReleasedTarget(s *Supervisors, pluginID string, now time.Time) []Target {
	s.mu.Lock()
	defer s.mu.Unlock()
	sup, ok := getSupervisorLocked(s, pluginID)
	if !ok {
		return nil
	}
	if _, isRunning := sup.GetUsage(); !isRunning {
		return nil
	}
	// The plugin asks from inside one call. A second one may be on its way, and the plugin has not seen it.
	if sup.CountCalls() > 1 {
		return nil
	}
	if run, ok := s.runs[pluginID]; ok {
		run.isReleased = true
	}
	notifyLocked(s)
	pid := sup.Child.GetProcessID()
	if !sup.BeginDeactivation(0, now) {
		return nil
	}
	return []Target{takeTargetLocked(s, pluginID, sup, pid)}
}

func getIdleLimitLocked(s *Supervisors, pluginID string, defaultLimit time.Duration) time.Duration {
	switch {
	case isReleasedLocked(s, pluginID):
		return 0
	case s.byPlugin[pluginID].idleLimit > 0:
		return s.byPlugin[pluginID].idleLimit
	}
	return defaultLimit
}
