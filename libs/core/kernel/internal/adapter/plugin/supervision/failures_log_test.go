package supervision

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/errsink"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

type failureClock struct{}

func (failureClock) Now() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }

type failureHealth struct{}

func (failureHealth) Set(plugin.HealthItem) {}
func (failureHealth) Remove(string, string) {}
func (failureHealth) RemovePlugin(string)   {}
func (failureHealth) RemoveAll()            {}

func TestActivationFailureIsReportedOnceUntilCleared(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	sups.Register(manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: mapsID}})
	health := NewHealthList()
	failures := NewFailures(sups, failureClock{}, &errsink.Sink{}, health)
	var observed, cleared []string
	failures.SetOnFailure(func(f plugin.Failure) { observed = append(observed, f.Detail) })
	failures.SetOnFailureCleared(func(id string) { cleared = append(cleared, id) })
	if failure := failures.RecordActivationFailure("unknown", "Unknown", errors.New("missing")); failure != nil {
		t.Errorf("unknown plugin = %+v", failure)
	}
	if first := failures.RecordActivationFailure(mapsID, "Maps", errors.New("first")); first == nil {
		t.Fatal("missing failure")
	}
	if second := failures.RecordActivationFailure(mapsID, "Maps", errors.New("second")); second != nil {
		t.Errorf("duplicate = %+v", second)
	}
	item := failures.Get(mapsID, "Maps")
	if item == nil || item.Detail != "second" || !failures.IsPluginSuspended(mapsID) || !slices.Equal(observed, []string{"first"}) {
		t.Errorf("failure = %+v, observed = %v", item, observed)
	}
	if list := health.ListItems(); len(list) != 1 || list[0].Key != plugin.HealthKeyStart || list[0].Detail != "first" {
		t.Errorf("health = %+v", list)
	}
	failures.ClearFailure(mapsID)
	failures.ClearFailure(mapsID)
	failures.ClearFailure("unknown")
	if failures.IsPluginSuspended("unknown") || failures.Get("unknown", "Unknown") != nil {
		t.Error("unknown plugin reported a failure")
	}
	if failures.Get(mapsID, "Maps") != nil || failures.IsPluginSuspended(mapsID) || len(health.ListItems()) != 0 || !slices.Equal(cleared, []string{mapsID}) {
		t.Errorf("cleared = %v, health = %+v", cleared, health.ListItems())
	}
}

func TestClearingAFailureResetsTheListenerReport(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	sups.Register(manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: mapsID}})
	failures := NewFailures(sups, failureClock{}, &errsink.Sink{}, NewHealthList())
	failure := errors.New("listener failed")
	if failures.MarkTargetResult(mapsID, failure) || !failures.MarkTargetResult(mapsID, failure) {
		t.Fatal("the second failure should be a duplicate")
	}
	failures.ClearFailure(mapsID)
	if failures.MarkTargetResult(mapsID, failure) {
		t.Error("a previous failure suppressed the next listener report")
	}
}

func TestCanceledAndSupersededActivationsDoNotSuspendThePlugin(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	sup := sups.Register(manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: mapsID}})
	health := NewHealthList()
	failures := NewFailures(sups, failureClock{}, &errsink.Sink{}, health)
	first := sup.SetActivating(plugin.Holder{})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	failures.FailActivation(ctx, mapsID, "Maps", sup, first, context.Canceled)
	next := sup.SetActivating(plugin.Holder{})
	failures.FailActivation(t.Context(), mapsID, "Maps", sup, first, errors.New("late failure"))
	if !isActivatingFor(sup, next) || failures.IsPluginSuspended(mapsID) || len(health.ListItems()) != 0 {
		t.Errorf("state = %v, health = %+v", sup.GetState(), health.ListItems())
	}
}

func TestRecordedActivationFailureNotifiesReporter(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	sup := sups.Register(manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: "example.plugin"}})
	failures := NewFailures(sups, failureClock{}, &errsink.Sink{}, failureHealth{})
	var reported []plugin.Failure
	failures.SetOnFailure(func(failure plugin.Failure) { reported = append(reported, failure) })
	start := sup.SetActivating(plugin.Holder{})
	failures.FailActivation(t.Context(), "example.plugin", "Example", sup, start, errors.New("startup failed"))
	if len(reported) != 1 || reported[0].PluginID != "example.plugin" || reported[0].Detail != "startup failed" {
		t.Fatalf("reported = %+v", reported)
	}
}
