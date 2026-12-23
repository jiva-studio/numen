package plugin_test

import (
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/supervision"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/wiretest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	catalogmanifest "github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

const atlasPlugin = "org.example.atlas"

const releaseGrace = 50 * time.Millisecond

func newAtlasHost(t *testing.T, clock *testsupport.ManualClock, idleStopSeconds int) *pluginhost.Host {
	t.Helper()
	return newEventHostWithClock(t, clock,
		map[string]catalogmanifest.Manifest{atlasPlugin: {Backend: catalogmanifest.Backend{IdleStopSeconds: idleStopSeconds}}},
		map[string]int{atlasPlugin: servePlugin(t, nil)},
	)
}

func startAtlas(t *testing.T, management *container.PluginManagement) {
	t.Helper()
	if _, err := management.Activation.EnsureActive(t.Context(), atlasPlugin, getTestHolder()); err != nil {
		t.Fatalf("EnsureActive failed: %v", err)
	}
}

func TestAReleasedPluginWithoutALeaseStopsAtOnce(t *testing.T) {
	host := newAtlasHost(t, testsupport.NewClock(), 0)
	startAtlas(t, host.Management)
	host.Management.Activation.Release(atlasPlugin, endpointOf(host.Management, atlasPlugin).Token, getTestHolder())

	host.Management.Teardown.ReleaseProcess(t.Context(), atlasPlugin)

	if state := supervisorOf(host.Management, atlasPlugin).GetState(); state != lifecycle.StateDeactivating && state != lifecycle.StateDormant {
		t.Errorf("state after the release = %v, want deactivating or dormant", state)
	}
	wiretest.WaitUntil(t, "the released plugin to stop", func() bool {
		return supervisorOf(host.Management, atlasPlugin).GetState() == lifecycle.StateDormant
	})
}

func TestAReleasedPluginWithALeaseStopsWhenTheLeaseIsReturned(t *testing.T) {
	host := newAtlasHost(t, testsupport.NewClock(), 0)
	startAtlas(t, host.Management)

	host.Management.Teardown.ReleaseProcess(t.Context(), atlasPlugin)
	if state := supervisorOf(host.Management, atlasPlugin).GetState(); state != lifecycle.StateActive {
		t.Fatalf("state while the call is open = %v, want active", state)
	}
	host.Management.Activation.Release(atlasPlugin, endpointOf(host.Management, atlasPlugin).Token, getTestHolder())

	wiretest.WaitUntil(t, "the released plugin to stop", func() bool {
		return supervisorOf(host.Management, atlasPlugin).GetState() == lifecycle.StateDormant
	})
}

func TestAUseAfterTheReleaseKeepsThePluginForTheIdleLimit(t *testing.T) {
	host := newAtlasHost(t, testsupport.NewClock(), 0)
	startAtlas(t, host.Management)
	host.Management.Teardown.ReleaseProcess(t.Context(), atlasPlugin)

	startAtlas(t, host.Management)
	host.Management.Activation.Release(atlasPlugin, endpointOf(host.Management, atlasPlugin).Token, getTestHolder())
	host.Management.Activation.Release(atlasPlugin, endpointOf(host.Management, atlasPlugin).Token, getTestHolder())

	if evicted := host.Management.Teardown.EvictIdle(t.Context(), supervision.IdleThreshold, releaseGrace); len(evicted) != 0 {
		t.Errorf("evicted %v, want none before the idle limit", evicted)
	}
}

func TestAPluginStopsAfterTheIdleLimitOfItsManifest(t *testing.T) {
	clock := testsupport.NewClock()
	host := newAtlasHost(t, clock, 600)
	startAtlas(t, host.Management)
	host.Management.Activation.Release(atlasPlugin, endpointOf(host.Management, atlasPlugin).Token, getTestHolder())

	clock.Advance(supervision.IdleThreshold + time.Second)
	if evicted := host.Management.Teardown.EvictIdle(t.Context(), supervision.IdleThreshold, releaseGrace); len(evicted) != 0 {
		t.Fatalf("evicted %v after the default limit, want none before 600 seconds", evicted)
	}

	clock.Advance(600*time.Second - supervision.IdleThreshold)
	if evicted := host.Management.Teardown.EvictIdle(t.Context(), supervision.IdleThreshold, releaseGrace); !slices.Equal(evicted, []string{atlasPlugin}) {
		t.Errorf("evicted %v after 600 seconds, want [%s]", evicted, atlasPlugin)
	}
}

// A plugin asks for its release from inside a listing, when no other call has reached it yet, while the host
// already holds it for a task on its way.
func TestAReleaseAskedFromAListingKeepsThePluginATaskHolds(t *testing.T) {
	host := newAtlasHost(t, testsupport.NewClock(), 0)
	listing, err := host.Management.Activation.EnsureActiveForQuestion(t.Context(), atlasPlugin, getTestHolder())
	if err != nil {
		t.Fatal(err)
	}
	startAtlas(t, host.Management)

	host.Management.Teardown.ReleaseProcess(t.Context(), atlasPlugin)
	host.Management.Activation.ReleaseQuestion(atlasPlugin, listing.Token, getTestHolder())
	host.Management.Activation.Release(atlasPlugin, listing.Token, getTestHolder())

	if evicted := host.Management.Teardown.EvictIdle(t.Context(), supervision.IdleThreshold, releaseGrace); len(evicted) != 0 {
		t.Errorf("evicted %v after the task, want none before the idle limit", evicted)
	}
	if state := supervisorOf(host.Management, atlasPlugin).GetState(); state != lifecycle.StateIdle {
		t.Errorf("state after the task = %v, want idle", state)
	}
}

func TestWorkOfThePluginItselfDoesNotCancelTheReleaseAskedFromACall(t *testing.T) {
	host := newAtlasHost(t, testsupport.NewClock(), 0)
	startAtlas(t, host.Management)
	token := endpointOf(host.Management, atlasPlugin).Token
	work := plugindomain.Holder{PluginID: atlasPlugin, Why: "index the atlas"}
	if !host.Management.Activation.AcquireOwn(atlasPlugin, token, work) {
		t.Fatal("the plugin was not held for its own work")
	}

	host.Management.Teardown.ReleaseProcess(t.Context(), atlasPlugin)
	host.Management.Activation.Release(atlasPlugin, token, getTestHolder())
	host.Management.Activation.ReleaseOwn(atlasPlugin, token, work)

	wiretest.WaitUntil(t, "the released plugin to stop", func() bool {
		return supervisorOf(host.Management, atlasPlugin).GetState() == lifecycle.StateDormant
	})
}
