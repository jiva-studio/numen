package supervision

import (
	"reflect"
	"slices"
	"testing"
	"time"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

const (
	atlasID   = "org.example.atlas"
	mapsID    = "org.example.maps"
	dormantID = "org.example.dormant"
)

func getUseLease() lifecycle.Lease {
	return lifecycle.Lease{Kind: lifecycle.UseLease, Holder: plugindomain.Holder{Who: plugindomain.WhoWindow, Why: "open view"}}
}

func getQuestionLease() lifecycle.Lease {
	return lifecycle.Lease{Kind: lifecycle.QuestionLease, Holder: plugindomain.Holder{Who: plugindomain.WhoSettings, Why: "list tools"}}
}

func getStartTime() time.Time { return time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC) }

func startInProcess(t *testing.T, sups *Supervisors, ids ...string) {
	t.Helper()
	for _, id := range ids {
		sup := sups.Register(manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: id}})
		start := sup.SetActivating(plugindomain.Holder{})
		endpoint := transport.Endpoint{Host: "127.0.0.1", Port: 4100, Token: id}
		if err := sups.AttachInProcess(id, sup, start, endpoint, getUseLease(), getStartTime()); err != nil {
			t.Fatal(err)
		}
	}
}

func TestListProcessesReturnsTheRunningPluginsWithTheIdleStopTime(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	sups.Register(manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: dormantID}})
	startInProcess(t, sups, mapsID, atlasID)
	sups.Release(mapsID, mapsID, getUseLease(), getStartTime().Add(time.Minute))

	want := []plugindomain.Process{
		{PluginID: atlasID, StartTime: getStartTime(), LastUseTime: getStartTime(), LeaseCount: 1, IsInProcess: true, Holders: []plugindomain.Holder{getUseLease().Holder}},
		{
			PluginID: mapsID, StartTime: getStartTime(), LastUseTime: getStartTime().Add(time.Minute), IsInProcess: true,
			IdleStopTime: getStartTime().Add(time.Minute + IdleThreshold),
		},
	}
	if got := NewRunningProcesses(sups).ListProcesses(); !slices.EqualFunc(got, want, plugindomain.IsSameProcess) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestAWatchIsSignaledWhenAPluginReturnsALease(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	startInProcess(t, sups, mapsID)
	watch := NewRunningProcesses(sups).WatchProcesses(t.Context())

	sups.Release(mapsID, mapsID, getUseLease(), getStartTime().Add(time.Minute))

	select {
	case <-watch:
	default:
		t.Fatal("the watch was not signaled")
	}
}

func TestSignalsTheWatchHasNotReceivedAreMergedIntoOne(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	startInProcess(t, sups, mapsID)
	watch := NewRunningProcesses(sups).WatchProcesses(t.Context())

	sups.Release(mapsID, mapsID, getUseLease(), getStartTime().Add(time.Minute))
	startInProcess(t, sups, atlasID)
	<-watch

	select {
	case <-watch:
		t.Fatal("a second signal was queued")
	default:
	}
}

func TestTheIdleStopTimeFollowsTheIdleLimitOfTheManifest(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	sup := sups.Register(manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: atlasID, Backend: manifest.Backend{Entrypoint: "bin/atlas", IdleStopSeconds: 600}}})
	start := sup.SetActivating(plugindomain.Holder{})
	if err := sups.AttachInProcess(atlasID, sup, start, transport.Endpoint{Host: "127.0.0.1", Port: 4100, Token: atlasID}, getUseLease(), getStartTime()); err != nil {
		t.Fatal(err)
	}
	sups.Release(atlasID, atlasID, getUseLease(), getStartTime().Add(time.Minute))

	got := NewRunningProcesses(sups).ListProcesses()

	if len(got) != 1 || !got[0].IdleStopTime.Equal(getStartTime().Add(time.Minute+600*time.Second)) {
		t.Errorf("got %+v, want the idle stop 600 seconds after the last use", got)
	}
}

func TestAReleasedPluginIsDueToStopAtItsLastUse(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	startInProcess(t, sups, mapsID)
	if targets := takeReleasedTarget(sups, mapsID, getStartTime()); len(targets) != 0 {
		t.Fatalf("a plugin that holds a lease was taken to stop: %+v", targets)
	}
	sups.Release(mapsID, mapsID, getUseLease(), getStartTime().Add(time.Minute))

	got := NewRunningProcesses(sups).ListProcesses()

	if len(got) != 1 || !got[0].IdleStopTime.Equal(getStartTime().Add(time.Minute)) {
		t.Errorf("got %+v, want the idle stop at the last use", got)
	}
}

func TestAPluginOnlyAskedAQuestionIsDueToStopAtItsStart(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	sup := sups.Register(manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: atlasID}})
	start := sup.SetActivating(plugindomain.Holder{})
	if err := sups.AttachInProcess(atlasID, sup, start, transport.Endpoint{Host: "127.0.0.1", Port: 4100, Token: atlasID}, getQuestionLease(), getStartTime()); err != nil {
		t.Fatal(err)
	}
	sups.Release(atlasID, atlasID, getQuestionLease(), getStartTime().Add(time.Minute))

	want := []plugindomain.Process{{
		PluginID: atlasID, StartTime: getStartTime(), LastUseTime: getStartTime(), IsInProcess: true, IdleStopTime: getStartTime(),
	}}
	if got := NewRunningProcesses(sups).ListProcesses(); !slices.EqualFunc(got, want, plugindomain.IsSameProcess) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestAQuestionDoesNotCancelTheReleaseOfAProcess(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	startInProcess(t, sups, mapsID)
	takeReleasedTarget(sups, mapsID, getStartTime())
	sup, _ := sups.Get(mapsID)

	if _, isRunning := sups.AcquireRunning(mapsID, sup, getQuestionLease(), getStartTime()); !isRunning {
		t.Fatal("the running plugin was not held for the question")
	}
	sups.Release(mapsID, mapsID, getQuestionLease(), getStartTime())
	sups.Release(mapsID, mapsID, getUseLease(), getStartTime())

	if targets := takeIdleTargets(sups, IdleThreshold, getStartTime()); len(targets) != 1 || targets[0].ID != mapsID {
		t.Errorf("got %+v, want the released plugin to stop", targets)
	}
}

func TestListProcessesReturnsTheStarterAndTheHoldersOfEachPlugin(t *testing.T) {
	starter := lifecycle.Lease{Kind: lifecycle.UseLease, Holder: plugindomain.Holder{Who: plugindomain.WhoIndexing, Why: "embed notes"}}
	asker := lifecycle.Lease{Kind: lifecycle.UseLease, Holder: plugindomain.Holder{PluginID: mapsID, Why: "call tool"}}
	sups := NewSupervisors(func(error) {}, func(string) {})
	sup := sups.Register(manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: atlasID}})
	claim := sups.Begin(atlasID, sup, starter, getStartTime())
	if !claim.Started {
		t.Fatalf("the dormant plugin was not started: %+v", claim)
	}
	if err := sups.AttachInProcess(atlasID, sup, claim.Start, transport.Endpoint{Host: "127.0.0.1", Port: 4100, Token: atlasID}, starter, getStartTime()); err != nil {
		t.Fatal(err)
	}
	sups.AcquireRunning(atlasID, sup, asker, getStartTime())
	sups.AcquireRunning(atlasID, sup, getQuestionLease(), getStartTime())
	sups.Release(atlasID, atlasID, starter, getStartTime())

	got := NewRunningProcesses(sups).ListProcesses()

	if len(got) != 1 || !reflect.DeepEqual(got[0].StartedBy, starter.Holder) {
		t.Fatalf("got %+v, want the plugin started by %+v", got, starter.Holder)
	}
	if want := []plugindomain.Holder{asker.Holder, getQuestionLease().Holder}; !reflect.DeepEqual(got[0].Holders, want) {
		t.Errorf("holders %+v, want %+v", got[0].Holders, want)
	}
}

func TestDetailsFollowTheRunningProcess(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	startInProcess(t, sups, mapsID)
	processes := NewRunningProcesses(sups)
	watch := processes.WatchProcesses(t.Context())
	current := []plugindomain.ProcessDetail{{Label: "Layout", Value: "CUDA"}}
	if !processes.SetDetails(mapsID, mapsID, 2, current) {
		t.Fatal("running process could not report models")
	}
	select {
	case <-watch:
	default:
		t.Fatal("watch missed the provider change")
	}
	if processes.SetDetails(mapsID, "earlier-token", 3, nil) {
		t.Fatal("old process changed current provider")
	}
	if !processes.SetDetails(mapsID, mapsID, 1, nil) {
		t.Fatal("live process token rejected")
	}
	if !processes.SetDetails(mapsID, mapsID, 2, nil) {
		t.Fatal("duplicate revision was rejected")
	}
	if got := processes.ListProcesses()[0].Details; !slices.Equal(got, current) {
		t.Fatalf("providers = %v", got)
	}
	sups.Drop(mapsID)
	if processes.SetDetails(mapsID, mapsID, 2, current) {
		t.Fatal("stopped process updated model providers")
	}
	for _, p := range processes.ListProcesses() {
		if len(p.Details) != 0 {
			t.Fatal("stopped process kept model providers")
		}
	}
}

func TestInvalidTokensCannotAcquireOrReleaseLeases(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	startInProcess(t, sups, mapsID)
	sup, _ := sups.Get(mapsID)
	for _, token := range []string{"", "prior"} {
		if sups.AcquireOwn(mapsID, token, getOwnLease().Holder, getStartTime()) {
			t.Errorf("accepted invalid token %q", token)
		}
		sups.Release(mapsID, token, getUseLease(), getStartTime())
	}
	sups.Release("unknown", mapsID, getUseLease(), getStartTime())
	if sups.AcquireOwn("unknown", mapsID, getOwnLease().Holder, getStartTime()) {
		t.Error("an unknown plugin acquired a lease")
	}
	if usage, _ := sup.GetUsage(); usage.LeaseCount != 1 {
		t.Errorf("lease count = %d, want one", usage.LeaseCount)
	}
	if !sups.AcquireOwn(mapsID, mapsID, getOwnLease().Holder, getStartTime()) {
		t.Fatal("own lease was rejected")
	}
	sups.Release(mapsID, mapsID, getOwnLease(), getStartTime())
	if usage, _ := sup.GetUsage(); usage.LeaseCount != 1 {
		t.Errorf("lease count = %d, want one", usage.LeaseCount)
	}
	sups.SetEndpoint(mapsID, transport.Endpoint{Host: "inprocess"})
	if sups.AcquireOwn(mapsID, "", getOwnLease().Holder, getStartTime()) {
		t.Error("an empty token acquired a lease")
	}
	sups.Release(mapsID, "", getUseLease(), getStartTime())
	if usage, _ := sup.GetUsage(); usage.LeaseCount != 1 {
		t.Errorf("empty token changed the lease count to %d", usage.LeaseCount)
	}
}

func TestUseCancelsReleaseAndConcurrentCallsPreventRelease(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	startInProcess(t, sups, mapsID)
	sup, _ := sups.Get(mapsID)
	takeReleasedTarget(sups, mapsID, getStartTime())
	if _, ok := sups.AcquireRunning(mapsID, sup, getUseLease(), getStartTime()); !ok {
		t.Fatal("use lease was rejected")
	}
	if isReleasedLocked(sups, mapsID) {
		t.Error("the new use did not cancel the release")
	}
	if got := takeReleasedTarget(sups, mapsID, getStartTime()); len(got) != 0 || isReleasedLocked(sups, mapsID) {
		t.Errorf("two calls allowed release = %v", got)
	}
}

func TestAcquisitionRequiresAUsableEndpointAndActiveProcess(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	startInProcess(t, sups, mapsID)
	sup, _ := sups.Get(mapsID)
	for _, endpoint := range []transport.Endpoint{{Token: mapsID}, {Host: "inprocess"}} {
		sups.SetEndpoint(mapsID, endpoint)
		if _, ok := sups.AcquireRunning(mapsID, sup, getUseLease(), getStartTime()); ok {
			t.Errorf("acquired incomplete endpoint %+v", endpoint)
		}
	}
	sups.SetEndpoint(mapsID, transport.Endpoint{Host: "inprocess", Token: mapsID})
	sup.SetDormant(nil)
	if _, ok := sups.AcquireRunning(mapsID, sup, getUseLease(), getStartTime()); ok {
		t.Error("acquired a dormant plugin")
	}
}

func TestTheLastLeaseTriggersEvictionAfterRelease(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	startInProcess(t, sups, mapsID)
	signal := make(chan string, 1)
	sups.stopIdle = func(id string) { signal <- id }
	takeReleasedTarget(sups, mapsID, getStartTime())
	sups.Release(mapsID, mapsID, getUseLease(), getStartTime())
	select {
	case got := <-signal:
		if got != mapsID {
			t.Errorf("evicted %q, want %q", got, mapsID)
		}
	case <-time.After(time.Second):
		t.Fatal("the last lease did not trigger eviction")
	}
}
