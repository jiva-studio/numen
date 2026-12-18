package sourcebridge_test

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/sourcebridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"
)

// A source the window follows loses its description when its plugin is switched off, and describes itself again
// when the plugin is switched on, announcing each change.
func TestASourceFollowsItsPluginSwitchedOffAndOn(t *testing.T) {
	mock := &mockSourceServer{}
	host := startConfigurableSource(t, mock)
	roles := pluginhost.Join(host)
	bridge, err := sourcebridge.OpenWatching(t.Context(), roles, roles, nil, func(error) {}, testsupport.GetMachine())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { testsupport.Close(t, bridge) })
	var announced atomic.Int32
	bridge.WatchDescription(func() { announced.Add(1) })

	if err := updateSetting(t.Context(), host, embeddingPluginID, "enabled", false); err != nil {
		t.Fatal(err)
	}
	testsupport.WaitFor(t, func() bool { return !bridge.Describe().IsDescribed() && announced.Load() == 1 })

	if err := updateSetting(t.Context(), host, embeddingPluginID, "enabled", true); err != nil {
		t.Fatal(err)
	}
	testsupport.WaitFor(t, func() bool { return bridge.Describe().IsDescribed() && announced.Load() == 2 })
}

// A source opened while its plugin is switched off has no description and reads nothing, and describes itself once
// the plugin is switched on.
func TestASourceOpenedSwitchedOffDescribesItselfWhenSwitchedOn(t *testing.T) {
	mock := &mockSourceServer{}
	host := startConfigurableSource(t, mock)
	if err := updateSetting(t.Context(), host, embeddingPluginID, "enabled", false); err != nil {
		t.Fatal(err)
	}
	roles := pluginhost.Join(host)
	reports := make(chan error, 8)
	bridge, err := sourcebridge.OpenWatching(t.Context(), roles, roles, nil, func(err error) { reports <- err }, testsupport.GetMachine())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { testsupport.Close(t, bridge) })

	if err := <-reports; err != nil {
		t.Errorf("a source switched off reported %v", err)
	}
	if described := bridge.Describe(); described.IsDescribed() {
		t.Errorf("a source switched off is described as %+v", described)
	}
	if got := mock.describeCalls.Load(); got != 0 {
		t.Errorf("a source switched off was read %d times", got)
	}

	if err := updateSetting(t.Context(), host, embeddingPluginID, "enabled", true); err != nil {
		t.Fatal(err)
	}
	testsupport.WaitFor(t, func() bool { return bridge.Describe().Name == "test-model" })
}

// A source whose description could not be read is read again on a use after the wait, so a failure that has passed,
// such as the plugin of a connection that could not start yet, does not leave it undescribed.
func TestAUseOfASourceThatFailedToDescribeItselfReadsItAgain(t *testing.T) {
	mock := &mockSourceServer{}
	mock.failPrecondition.Store(true)
	roles := pluginhost.Join(startConfigurableSource(t, mock))
	reports := make(chan error, 64)
	clock := testsupport.NewClock()
	bridge, err := sourcebridge.OpenWatchingAfter(t.Context(), roles, roles, nil, func(err error) { reports <- err }, clock, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { testsupport.Close(t, bridge) })
	if err := <-reports; err == nil {
		t.Fatal("the failed read is reported without an error")
	}
	var announced atomic.Int32
	bridge.WatchDescription(func() { announced.Add(1) })

	mock.failPrecondition.Store(false)
	clock.Advance(time.Second)
	testsupport.WaitFor(t, func() bool { return bridge.Describe().IsDescribed() })
	bridge.WaitForAnnouncements()

	if got := announced.Load(); got != 1 {
		t.Errorf("the description was announced %d times, want once", got)
	}
}

func TestSafeModeDoesNotOpenAnInactiveSearchSource(t *testing.T) {
	mock := &mockSourceServer{}
	host := startConfigurableSource(t, mock)
	t.Cleanup(func() { host.Management.Teardown.SetSafeMode(false) })
	host.Management.Teardown.SetSafeMode(true)
	roles := pluginhost.Join(host)

	opened, err := sourcebridge.OpenWatching(t.Context(), roles, roles, nil, nil, testsupport.GetMachine())
	if opened != nil || !errors.Is(err, plugin.ErrSafeMode) {
		t.Fatalf("safe mode opened %v with %v, want no source and the safe mode error", opened, err)
	}
}
