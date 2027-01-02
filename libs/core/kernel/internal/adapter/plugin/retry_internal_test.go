package plugin

import (
	"context"
	"errors"
	"slices"
	"testing"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/supervision"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/errsink"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

type retryProbe struct {
	err       error
	releases  []string
	refreshes []string
}

func (p *retryProbe) EnsureActive(context.Context, string, plugindomain.Holder) (transport.Endpoint, error) {
	return transport.Endpoint{Token: "current"}, p.err
}

func (p *retryProbe) Release(id, token string, _ plugindomain.Holder) {
	p.releases = append(p.releases, id+"/"+token)
}

func (p *retryProbe) RefreshListeners(_ context.Context, id string) {
	p.refreshes = append(p.refreshes, id)
}

func TestRetryReleasesOnlySuccessfulActivations(t *testing.T) {
	set := newTestPluginSet(manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: "reader", Name: "Reader"}})
	failures := supervision.NewFailures(set.sups, testsupport.NewClock(), &errsink.Sink{}, supervision.NewHealthList())
	probe := &retryProbe{}
	retry := NewRetry(RetryDeps{Set: set, Failures: failures, Activation: probe, Listeners: probe})
	if _, err := retry.RetryPlugin(t.Context(), "missing"); !errors.Is(err, errPluginNotFound) {
		t.Errorf("missing plugin = %v", err)
	}
	if failure, err := retry.RetryPlugin(t.Context(), "reader"); err != nil || failure != nil {
		t.Errorf("successful activation = %v, %v", failure, err)
	}
	probe.err = &plugindomain.UnavailableError{Reason: plugindomain.Disabled}
	if _, err := retry.RetryPlugin(t.Context(), "reader"); !errors.Is(err, probe.err) {
		t.Errorf("disabled plugin = %v", err)
	}
	probe.err = context.Canceled
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := retry.RetryPlugin(ctx, "reader"); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled activation = %v", err)
	}
	probe.err = errors.New("launch failed")
	failures.RecordActivationFailure("reader", "Reader", probe.err)
	if failure, err := retry.RetryPlugin(t.Context(), "reader"); err != nil || failure == nil || failure.Name != "Reader" {
		t.Errorf("recorded failure = %v, %v", failure, err)
	}
	if !slices.Equal(probe.releases, []string{"reader/current"}) || !slices.Equal(probe.refreshes, []string{"reader", "reader", "reader", "reader"}) {
		t.Errorf("releases = %v, refreshes = %v", probe.releases, probe.refreshes)
	}
}

func TestEventFiltersExcludeUnrequestedPersistentPlugins(t *testing.T) {
	plug := manifest.DiscoveredPlugin{Manifest: manifest.Manifest{
		ID: "reader", Backend: manifest.Backend{Lifecycle: manifest.LifecyclePersistent},
		ActivationEvents: manifest.ActivationEvents{{Event: manifest.ActivationEventIndexChanged}},
	}}
	set := newTestPluginSet(plug)
	mode := NewMode()
	events := NewEvents(EventsDeps{Set: set, Mode: mode, Requirements: NewRequirements("desktop.notes"), Clock: testsupport.NewClock()})
	defer func() {
		if err := events.closeBus(t.Context()); err != nil {
			t.Error(err)
		}
	}()
	if got := events.listActivatedBy(manifest.ActivationEventIndexChanged); len(got) != 0 {
		t.Errorf("unrequested plugin = %v", got)
	}
	set.values.replace("reader", settingKept, true)
	if got := events.listActivatedBy(manifest.ActivationEventIndexChanged); !slices.Equal(got, []string{"reader"}) {
		t.Errorf("requested plugin = %v", got)
	}
	if got := events.listActivatedBy("onFilesChanged:vault"); len(got) != 0 {
		t.Errorf("unmatched event = %v", got)
	}
	mode.setSafe(true)
	events.EmitFilesChanged("vault", nil)
	if len(events.fileTypes) != 0 {
		t.Error("safe mode queued a file change")
	}
	mode.setSafe(false)
	withoutBus := &Events{mode: mode}
	withoutBus.EmitEvent(manifest.ActivationEventIndexChanged)
	withoutBus.EmitFilesChanged("vault", nil)
	if err := withoutBus.closeBus(t.Context()); err != nil {
		t.Error(err)
	}
}
