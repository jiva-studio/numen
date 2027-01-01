package supervision

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
)

func TestStopProcessIgnoresStaleAndEmptyTokens(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	startInProcess(t, sups, mapsID)
	stopper := &Stopper{sups: sups}
	for _, token := range []string{"", "previous"} {
		if err := stopper.StopProcess(t.Context(), mapsID, token); err != nil {
			t.Fatal(err)
		}
		assertCaller(t, sups, mapsID, mapsID)
		if !sups.IsActive(mapsID) {
			t.Errorf("token %q stopped the current process", token)
		}
	}
}

func TestIdleTargetsExcludeActiveAndRecentlyUsedPlugins(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	startInProcess(t, sups, mapsID, atlasID)
	sups.Release(mapsID, mapsID, getUseLease(), getStartTime())
	if targets := takeIdleTargets(sups, time.Minute, getStartTime().Add(30*time.Second)); len(targets) != 0 {
		t.Fatalf("premature targets = %+v", targets)
	}
	targets := takeIdleTargets(sups, time.Minute, getStartTime().Add(2*time.Minute))
	if len(targets) != 1 || targets[0].ID != mapsID || targets[0].Endpoint.Token != mapsID {
		t.Fatalf("targets = %+v", targets)
	}
	assertCaller(t, sups, mapsID, "")
	assertCaller(t, sups, atlasID, atlasID)
}

func TestShutdownClosesTheEndpointEvenIfClosingStdinFails(t *testing.T) {
	failure := errors.New("stdin failed")
	host := &hostState{err: errors.New("endpoint failed")}
	services := NewServices(host, func() HostEndpoint { return host }, nil)
	processes := &Processes{}
	processes.HoldStdin(mapsID, 1, &countingCloser{err: failure})
	stopper := &Stopper{processes: processes, services: services}
	err := stopper.StopTargets(t.Context(), nil, time.Second)
	if !errors.Is(err, failure) || host.closes != 1 || processes.CountStdins() != 0 {
		t.Errorf("error = %v, endpoint closes = %d, pipes = %d", err, host.closes, processes.CountStdins())
	}
	if err := stopper.StopTargets(t.Context(), nil, time.Second); !errors.Is(err, host.err) {
		t.Errorf("endpoint failure = %v", err)
	}
}

func TestRunningTargetsExcludeDormantPluginsAndInvalidateTokens(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	start := beginStart(sups, mapsToken)
	start.sup.SetDormant(nil)
	start.end()
	startInProcess(t, sups, atlasID)
	sups.Clients().Add(atlasID, transport.NewNetworkTransport())
	stopper := &Stopper{sups: sups}
	if stopper.IsStopping(atlasID) || stopper.IsStopping("") {
		t.Error("active or empty token reported as stopping")
	}
	targets := stopper.TakeRunning()
	if len(targets) != 1 || targets[0].ID != atlasID || !stopper.IsStopping(atlasID) {
		t.Errorf("targets = %+v, stopping = %v", targets, stopper.IsStopping(atlasID))
	}
	sups.Clients().Remove(atlasID)
	if stopper.IsStopping(atlasID) {
		t.Error("removed client reported as stopping")
	}
}

func TestStopTargetsIgnoresAnAlreadyDormantSupervisor(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	start := beginStart(sups, mapsToken)
	start.sup.SetDormant(nil)
	start.end()
	host := &hostState{}
	services := NewServices(host, func() HostEndpoint { return host }, nil)
	stopper := NewStopper(sups, &Processes{}, services, testsupport.NewClock(), func(err error) { t.Error(err) }, nil)
	err := stopper.StopTargets(t.Context(), []Target{{ID: mapsID, Sup: start.sup}}, time.Second)
	if err != nil || host.closes != 1 || !slices.Equal(host.ids, []string{mapsID}) {
		t.Errorf("error = %v, closed = %d, cleared = %v", err, host.closes, host.ids)
	}
}

func TestEvictorStopsIdempotently(t *testing.T) {
	evictor := NewEvictor(nil)
	if !evictor.IsRunning() {
		t.Error("new evictor is inactive")
	}
	evictor.Stop()
	evictor.Stop()
	if evictor.IsRunning() {
		t.Error("stopped evictor is active")
	}
}
