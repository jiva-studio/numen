package supervision

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

const mapsToken = "maps-token"

// startedPlugin is a plugin whose start has begun: its supervisor, the signal of the start and what ends it.
type startedPlugin struct {
	sup    *lifecycle.Supervisor
	signal <-chan struct{}
	end    func()
}

func beginStart(sups *Supervisors, token string) startedPlugin {
	sup := sups.Register(manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: mapsID}})
	signal := sup.SetActivating(plugindomain.Holder{})
	return startedPlugin{sup: sup, signal: signal, end: sups.RegisterStart(mapsID, token, sup, signal)}
}

func (p startedPlugin) attach(t *testing.T, sups *Supervisors, token string) {
	t.Helper()
	endpoint := transport.Endpoint{Host: "127.0.0.1", Port: 4100, Token: token}
	if err := sups.AttachInProcess(mapsID, p.sup, p.signal, endpoint, getUseLease(), getStartTime()); err != nil {
		t.Fatal(err)
	}
}

func assertCaller(t *testing.T, sups *Supervisors, token, want string) {
	t.Helper()
	if got, found := sups.FindByToken(token); got != want || found != (want != "") {
		t.Errorf("the token %s names %q (%v), want %q", token, got, found, want)
	}
}

func getOwnLease() lifecycle.Lease {
	return lifecycle.Lease{Kind: lifecycle.OwnLease, Holder: plugindomain.Holder{PluginID: mapsID, Why: "Draw the map"}}
}

func TestTheTokenNamesThePluginFromItsStartOn(t *testing.T) {
	var dropped []string
	sups := NewSupervisors(func(error) {}, func(id string) { dropped = append(dropped, id) })
	start := beginStart(sups, mapsToken)
	assertCaller(t, sups, mapsToken, mapsID)
	assertCaller(t, sups, "another-token", "")

	start.attach(t, sups, mapsToken)
	assertCaller(t, sups, mapsToken, mapsID)
	start.end()

	assertCaller(t, sups, mapsToken, mapsID)
	if len(dropped) != 0 {
		t.Errorf("dropped %v at the end of a start that succeeded, want nothing", dropped)
	}
}

func TestAStartingPluginIsNotRunning(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	start := beginStart(sups, mapsToken)

	if endpoint, ok := sups.GetEndpoint(mapsID); ok {
		t.Errorf("the starting plugin has the endpoint %+v, want none", endpoint)
	}
	if _, ok := sups.AcquireRunning(mapsID, start.sup, getUseLease(), getStartTime()); ok {
		t.Error("the starting plugin was acquired as a running one")
	}
	if claim := sups.Begin(mapsID, start.sup, getUseLease(), getStartTime()); claim.Running || claim.Started || claim.State != lifecycle.StateActivating {
		t.Errorf("a second caller got %+v, want the start under way", claim)
	}
	if processes := NewRunningProcesses(sups).ListProcesses(); len(processes) != 0 {
		t.Errorf("listed %+v, want no process", processes)
	}
}

func TestTheTokenOfAFailedStartIsRefused(t *testing.T) {
	var dropped []string
	sups := NewSupervisors(func(error) {}, func(id string) { dropped = append(dropped, id) })
	start := beginStart(sups, mapsToken)

	start.end()

	assertCaller(t, sups, mapsToken, "")
	if !slices.Equal(dropped, []string{mapsID}) {
		t.Errorf("dropped %v, want what the host has of %s", dropped, mapsID)
	}
}

func TestTheTokenOfAStoppedStartIsRefusedBeforeTheStartEnds(t *testing.T) {
	var dropped []string
	sups := NewSupervisors(func(error) {}, func(id string) { dropped = append(dropped, id) })
	stopped := beginStart(sups, "stopped-token")
	stopped.sup.SetDormant(nil)
	assertCaller(t, sups, "stopped-token", "")

	next := beginStart(sups, mapsToken)
	stopped.end()

	assertCaller(t, sups, "stopped-token", "")
	assertCaller(t, sups, mapsToken, mapsID)
	if len(dropped) != 0 {
		t.Errorf("dropped %v although the next start is under way", dropped)
	}
	next.attach(t, sups, mapsToken)
	assertCaller(t, sups, mapsToken, mapsID)
}

func TestAnOwnLeaseOfAStartIsALeaseOnTheRunningPlugin(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	start := beginStart(sups, mapsToken)
	if !sups.AcquireOwn(mapsID, mapsToken, getOwnLease().Holder, getStartTime()) {
		t.Fatal("the starting plugin got no lease for its task")
	}
	if sups.AcquireOwn(atlasID, mapsToken, getOwnLease().Holder, getStartTime()) {
		t.Error("the token of one plugin took a lease on another")
	}

	start.attach(t, sups, mapsToken)
	start.end()
	sups.Release(mapsID, mapsToken, getUseLease(), getStartTime())

	if usage, _ := start.sup.GetUsage(); !reflect.DeepEqual(usage.Holders, []plugindomain.Holder{getOwnLease().Holder}) {
		t.Errorf("the leases are of %+v, want only the task", usage.Holders)
	}
}

func TestAReleaseDuringTheStartLetsTheStartGoOn(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	sups.stopIdle = func(id string) { t.Errorf("stopped %s during its start", id) }
	start := beginStart(sups, mapsToken)
	sups.AcquireOwn(mapsID, mapsToken, getOwnLease().Holder, getStartTime())

	sups.Release(mapsID, mapsToken, getOwnLease(), getStartTime())
	sups.Release(mapsID, mapsToken, getUseLease(), getStartTime())
	if targets := takeReleasedTarget(sups, mapsID, getStartTime()); len(targets) != 0 {
		t.Errorf("the release of a starting plugin stops %+v, want nothing", targets)
	}

	start.attach(t, sups, mapsToken)
	if usage, _ := start.sup.GetUsage(); !reflect.DeepEqual(usage.Holders, []plugindomain.Holder{getUseLease().Holder}) {
		t.Errorf("the leases are of %+v, want only the caller of the start", usage.Holders)
	}
}

func TestReleasingAnUnknownLeasePreservesOtherLeases(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	start := beginStart(sups, mapsToken)
	defer start.end()
	own := getOwnLease()
	sups.AcquireOwn(mapsID, mapsToken, own.Holder, getStartTime())
	other := own
	other.Holder.Why = "other"
	sups.Release(mapsID, mapsToken, other, getStartTime())
	start.attach(t, sups, mapsToken)
	if usage, _ := start.sup.GetUsage(); usage.LeaseCount != 2 {
		t.Errorf("lease count = %d, want two", usage.LeaseCount)
	}
}

func TestLateAttachmentsCannotReplaceTheCurrentStart(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	start := beginStart(sups, mapsToken)
	defer start.end()
	start.sup.SetDormant(nil)
	next := start.sup.SetActivating(plugindomain.Holder{})
	if err := sups.AttachInProcess(mapsID, start.sup, start.signal, transport.Endpoint{}, getUseLease(), getStartTime()); !errors.Is(err, lifecycle.ErrActivationAborted) {
		t.Errorf("late in-process attachment = %v", err)
	}
	if err := sups.AttachProcess(t.Context(), ProcessAttachment{PluginID: mapsID, Supervisor: start.sup, Start: start.signal}); !errors.Is(err, lifecycle.ErrActivationAborted) {
		t.Errorf("late process attachment = %v", err)
	}
	if err := sups.AttachProcess(t.Context(), ProcessAttachment{PluginID: mapsID, Supervisor: start.sup, Start: next}); err == nil {
		t.Error("attached a nil process")
	}
}

func TestSupervisorsDistinguishUnknownAndDormantPlugins(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	sups.Register(manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: mapsID}})
	for _, id := range []string{mapsID, "unknown"} {
		if sups.IsActive(id) {
			t.Errorf("inactive plugin %q reported as active", id)
		}
		if got := takeIdleTarget(sups, id, 0, getStartTime()); len(got) != 0 {
			t.Errorf("idle targets = %+v", got)
		}
		if got := takeReleasedTarget(sups, id, getStartTime()); len(got) != 0 {
			t.Errorf("release targets = %+v", got)
		}
	}
	sups.Forget(mapsID)
	if _, ok := sups.Get(mapsID); ok {
		t.Error("the forgotten plugin is still registered")
	}
}

func TestDetailsReportedDuringTheStartAreListedOnceThePluginRuns(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	processes := NewRunningProcesses(sups)
	start := beginStart(sups, mapsToken)
	details := []plugindomain.ProcessDetail{{Label: "Model", Value: "small"}}
	if !processes.SetDetails(mapsID, mapsToken, 2, details) {
		t.Fatal("the report of the starting plugin was refused")
	}

	start.attach(t, sups, mapsToken)
	processes.SetDetails(mapsID, mapsToken, 1, nil)

	if got := processes.ListProcesses()[0].Details; !slices.Equal(got, details) {
		t.Errorf("listed the details %v, want %v", got, details)
	}
}
