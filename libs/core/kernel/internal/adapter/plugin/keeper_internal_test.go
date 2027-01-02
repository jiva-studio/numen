package plugin

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

type keeperProbe struct {
	starts   []string
	stops    []string
	releases []string
	onStart  func()
	onStop   func()
	stopErr  error
	startErr error
}

func (p *keeperProbe) ensureActiveDuringDiscovery(ctx context.Context, id string, lease lifecycle.Lease) (transport.Endpoint, error) {
	if ctx.Err() != nil || getActivationKind(ctx) != activationBackground || lease.Kind != lifecycle.OwnLease ||
		!plugindomain.IsSameHolder(lease.Holder, newPersistentHolder()) {
		return transport.Endpoint{}, errors.New("invalid persistent activation")
	}
	p.starts = append(p.starts, id)
	if p.onStart != nil {
		p.onStart()
	}
	return transport.Endpoint{}, p.startErr
}

func (p *keeperProbe) ReleaseOwn(id, token string, holder plugindomain.Holder) {
	if plugindomain.IsSameHolder(holder, newPersistentHolder()) {
		p.releases = append(p.releases, id+"/"+token)
	}
}

func (p *keeperProbe) StopPlugin(_ context.Context, id string) error {
	p.stops = append(p.stops, id)
	if p.onStop != nil {
		p.onStop()
	}
	return p.stopErr
}

func newTestKeeper(t *testing.T, set *PluginSet, probe *keeperProbe, report func(error)) (*Keeper, *Requirements) {
	t.Helper()
	mode, ok := set.mode.(*Mode)
	if !ok {
		t.Fatal("unexpected host mode")
	}
	requirements := NewRequirements("desktop.notes")
	return NewKeeper(KeeperDeps{
		Set: set, Mode: mode, Supervisors: set.sups, Activation: probe,
		Requirements: requirements, Stopper: probe, Report: report,
	}), requirements
}

func TestKeeperStopsAnActivationWhenThePluginIsDisabledDuringStart(t *testing.T) {
	p := manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: "reader", Backend: manifest.Backend{Lifecycle: manifest.LifecyclePersistent}}}
	set := newTestPluginSet(p)
	set.values.merge(map[string]map[string]any{"reader": {settingKept: true}})
	probe := &keeperProbe{onStart: func() {
		set.values.merge(map[string]map[string]any{"reader": {settingEnabled: false}})
	}}
	k, _ := newTestKeeper(t, set, probe, nil)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	k.Keep(ctx, "reader")
	k.starts.Wait()
	if !slices.Equal(probe.starts, []string{"reader"}) || !slices.Equal(probe.stops, []string{"reader"}) || k.isKept("reader") {
		t.Fatalf("starts: %v, stops: %v, kept: %v", probe.starts, probe.stops, k.isKept("reader"))
	}
}

func TestKeeperRepeatsABusyStartOnceForMultipleRequests(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: "reader", Backend: manifest.Backend{Lifecycle: manifest.LifecyclePersistent}}}
		set := newTestPluginSet(p)
		set.values.merge(map[string]map[string]any{"reader": {settingKept: true}})
		resume := make(chan struct{})
		probe := &keeperProbe{onStart: func() { <-resume }}
		k, _ := newTestKeeper(t, set, probe, nil)
		k.Keep(t.Context(), "reader")
		synctest.Wait()
		k.Keep(t.Context(), "reader")
		k.Keep(t.Context(), "reader")
		synctest.Wait()
		close(resume)
		k.starts.Wait()
		if !slices.Equal(probe.starts, []string{"reader", "reader"}) {
			t.Fatalf("starts: %v, want the original and one retry", probe.starts)
		}
	})
}

func TestKeeperRefreshRechecksRequirementsAfterConcurrentChanges(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: "reader", Backend: manifest.Backend{
			Lifecycle: manifest.LifecyclePersistent, Requires: []manifest.BackendRequirement{{Name: manifest.RequirementIdentity}},
		}}}
		set := newTestPluginSet(p)
		set.values.merge(map[string]map[string]any{"reader": {settingKept: true}})
		resume := make(chan struct{})
		failure := errors.New("stop failed")
		probe := &keeperProbe{onStop: func() { <-resume }, stopErr: failure}
		var reported error
		k, requirements := newTestKeeper(t, set, probe, func(err error) { reported = err })
		k.KeepAll(t.Context())
		k.Refresh(t.Context())
		synctest.Wait()
		requirements.SetMet(manifest.RequirementIdentity, true)
		k.Refresh(t.Context())
		k.Refresh(t.Context())
		close(resume)
		k.starts.Wait()
		if !slices.Equal(probe.stops, []string{"reader"}) || !slices.Equal(probe.starts, []string{"reader"}) ||
			!errors.Is(reported, failure) || !k.isKept("reader") {
			t.Fatalf("starts: %v, stops: %v, error: %v, kept: %v", probe.starts, probe.stops, reported, k.isKept("reader"))
		}
	})
}

func TestKeeperReleaseReturnsOnlyItsOwnLease(t *testing.T) {
	set := newTestPluginSet(manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: "reader"}})
	probe := &keeperProbe{}
	k, _ := newTestKeeper(t, set, probe, nil)
	sup, ok := set.sups.Get("reader")
	if !ok {
		t.Fatal("missing supervisor")
	}
	set.sups.SetEndpoint("reader", transport.Endpoint{Token: "current"})
	k.Release(t.Context(), "reader")
	at := time.Unix(0, 0)
	sup.ActivateInProcess(useLease(plugindomain.Holder{Who: "window"}), at)
	k.Release(t.Context(), "reader")
	lease := lifecycle.Lease{Kind: lifecycle.OwnLease, Holder: newPersistentHolder()}
	if !sup.Acquire(lease, at) {
		t.Fatal("could not acquire the keeper lease")
	}
	k.Release(t.Context(), "reader")
	if !slices.Equal(probe.releases, []string{"reader/current"}) {
		t.Fatalf("released: %v", probe.releases)
	}
}

func TestKeeperSkipsDisabledAndNonpersistentPlugins(t *testing.T) {
	reader := manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: "reader", Backend: manifest.Backend{Lifecycle: manifest.LifecyclePersistent}}}
	other := manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: "other"}}
	set := newTestPluginSet(reader, other)
	set.values.merge(map[string]map[string]any{"reader": {settingKept: true}, "other": {settingKept: true}})
	probe := &keeperProbe{}
	k, _ := newTestKeeper(t, set, probe, nil)
	k.KeepAll(t.Context())
	k.starts.Wait()
	if !slices.Equal(probe.starts, []string{"reader"}) || k.isKept("other") {
		t.Errorf("starts = %v, want only the persistent reader", probe.starts)
	}
	k.Drop(t.Context(), "reader")
	k.start(t.Context(), "reader")
	set.values.replace("reader", settingEnabled, false)
	k.Keep(t.Context(), "reader")
	k.starts.Wait()
	if len(probe.starts) != 1 || k.isKept("reader") {
		t.Errorf("starts = %v, want no additional start", probe.starts)
	}
}

func TestKeeperSkipsStartsInSafeModeAndAfterShutdown(t *testing.T) {
	reader := manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: "reader", Backend: manifest.Backend{Lifecycle: manifest.LifecyclePersistent}}}
	set := newTestPluginSet(reader)
	set.values.replace("reader", settingKept, true)
	probe := &keeperProbe{}
	k, _ := newTestKeeper(t, set, probe, nil)
	mode := NewMode()
	k.mode = mode
	mode.setSafe(true)
	k.Keep(t.Context(), "reader")
	k.starts.Wait()
	mode.setSafe(false)
	mode.close()
	k.Keep(t.Context(), "reader")
	k.Refresh(t.Context())
	k.starts.Wait()
	if len(probe.starts) != 0 || k.isKept("reader") {
		t.Errorf("starts = %v, want no starts", probe.starts)
	}
}

func TestKeeperDoesNotRestartAfterAnActivationError(t *testing.T) {
	reader := manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: "reader", Backend: manifest.Backend{Lifecycle: manifest.LifecyclePersistent}}}
	set := newTestPluginSet(reader)
	set.values.replace("reader", settingKept, true)
	probe := &keeperProbe{startErr: errors.New("start failed"), onStart: func() {
		set.values.replace("reader", settingEnabled, false)
	}}
	k, _ := newTestKeeper(t, set, probe, nil)
	k.Keep(t.Context(), "reader")
	k.starts.Wait()
	if len(probe.starts) != 1 || len(probe.stops) != 0 {
		t.Errorf("starts = %v, stops = %v, want one failed start", probe.starts, probe.stops)
	}
	k.closeStarts()
	if k.isKept("reader") {
		t.Error("shutdown retained the plugin")
	}
}

func TestKeeperRestartsOnlyRequestedPluginsAfterExit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		reader := manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: "reader", Backend: manifest.Backend{Lifecycle: manifest.LifecyclePersistent}}}
		set := newTestPluginSet(reader)
		set.values.replace("reader", settingKept, true)
		probe := &keeperProbe{}
		k, _ := newTestKeeper(t, set, probe, nil)
		exited := make(chan struct{})
		k.restartAfterExit("reader", exited)
		k.Keep(t.Context(), "reader")
		k.starts.Wait()
		k.restartAfterExit("reader", exited)
		synctest.Wait()
		if len(probe.starts) != 1 {
			t.Errorf("before exit = %v, want one start", probe.starts)
		}
		close(exited)
		synctest.Wait()
		if len(probe.starts) != 2 {
			t.Errorf("after exit = %v, want two starts", probe.starts)
		}
	})
}
