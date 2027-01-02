package supervision

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
)

func TestStopProcessIgnoresStaleAndEmptyTokens(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	startInProcess(t, sups, mapsID)
	stopper := &Stopper{sups: sups}
	if err := stopper.StopProcess(t.Context(), "unknown", mapsID); err != nil {
		t.Fatal(err)
	}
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

func TestEmptyTokenCannotStopAProcessWithoutAToken(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	startInProcess(t, sups, mapsID)
	sups.SetEndpoint(mapsID, transport.Endpoint{Host: "inprocess"})
	if _, ok := takeTargetByToken(sups, mapsID, ""); ok {
		t.Error("the empty token selected a process")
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

func TestStopProcessCleansTheClientAndOnlyItsPipe(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	startInProcess(t, sups, mapsID)
	sups.Clients().Add(mapsID, transport.NewInProcessTransport(http.NotFoundHandler()))
	host := &hostState{}
	services := NewServices(host, func() HostEndpoint { return host }, nil)
	processes := &Processes{}
	pipe := &countingCloser{}
	processes.HoldStdin(mapsID, 0, pipe)
	other := &countingCloser{}
	processes.HoldStdin(atlasID, 0, other)
	rec := &outputRecorder{}
	stopper := NewStopper(sups, processes, services, testsupport.NewClock(), func(error) {}, rec.Record)
	watch := NewRunningProcesses(sups).WatchProcesses(t.Context())
	if err := stopper.StopProcess(t.Context(), mapsID, mapsID); err != nil {
		t.Fatal(err)
	}
	if pipe.closes != 1 || other.closes != 0 || sups.Clients().Has(mapsID) || !slices.Equal(host.ids, []string{mapsID}) || len(watch) != 1 {
		t.Errorf("pipe closes = %d, client = %t, cleared = %v, signals = %d", pipe.closes, sups.Clients().Has(mapsID), host.ids, len(watch))
	}
	if got := rec.List(); len(got) != 1 || got[0].Message != "Plugin stopped" {
		t.Errorf("stop log = %+v", got)
	}
}

func TestStopperIgnoresDormantProcessesAndUnknownIDs(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	start := beginStart(sups, mapsToken)
	start.sup.SetDormant(nil)
	start.end()
	sups.SetEndpoint(mapsID, transport.Endpoint{Token: mapsToken})
	host := &hostState{}
	services := NewServices(host, func() HostEndpoint { return host }, nil)
	rec := &outputRecorder{}
	stopper := NewStopper(sups, &Processes{}, services, testsupport.NewClock(), func(error) {}, rec.Record)
	if err := stopper.StopPlugin(t.Context(), "unknown"); err != nil {
		t.Fatal(err)
	}
	if err := stopper.StopProcess(t.Context(), mapsID, mapsToken); err != nil {
		t.Fatal(err)
	}
	if got := rec.List(); len(got) != 0 {
		t.Errorf("dormant process logs = %+v", got)
	}
}

type evictionProbe struct {
	calls    int
	deadline time.Time
	finished <-chan struct{}
	limit    time.Duration
	grace    time.Duration
}

func (p *evictionProbe) EvictIdle(ctx context.Context, limit, grace time.Duration) []string {
	p.calls++
	p.deadline, _ = ctx.Deadline()
	p.finished, p.limit, p.grace = ctx.Done(), limit, grace
	return nil
}

func TestEvictionRunsEveryThirtySecondsUntilShutdown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		probe := &evictionProbe{}
		evictor := NewEvictor(probe)
		defer evictor.Stop()
		tick := <-time.After(30 * time.Second)
		synctest.Wait()
		if probe.calls != 1 || probe.limit != 180*time.Second || probe.grace != 2*time.Second {
			t.Fatalf("eviction = %+v", probe)
		}
		if !probe.deadline.Equal(tick.Add(5 * time.Second)) {
			t.Errorf("eviction deadline = %v, want %v", probe.deadline, tick.Add(5*time.Second))
		}
		select {
		case <-probe.finished:
		default:
			t.Error("the eviction context was not canceled")
		}
		evictor.Stop()
		<-time.After(30 * time.Second)
		if probe.calls != 1 {
			t.Errorf("evictions after shutdown = %d", probe.calls)
		}
	})
}
