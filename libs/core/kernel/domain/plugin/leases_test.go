package plugin_test

import (
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

func TestReturningALeaseTheHolderDoesNotHoldRemovesNone(t *testing.T) {
	var leases plugin.Leases
	now := time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)
	leases.Add(plugin.Holder{Who: plugin.WhoWindow, Why: "open view"}, true, now)

	isLast := leases.Remove(plugin.Holder{Who: plugin.WhoSearch, Why: "search notes"}, true, now)

	if isLast || leases.Count() != 1 {
		t.Errorf("after a release by another holder: last %v, %d leases, want the one lease kept", isLast, leases.Count())
	}
}

func TestAReleaseMustMatchEveryPartOfTheHolder(t *testing.T) {
	holder := plugin.Holder{
		Who: plugin.WhoConnections, PluginID: "atlas", ConnectionID: "local",
		Why: "read", Params: map[string]string{"path": "Heat.md"},
	}
	others := []plugin.Holder{
		{Who: plugin.WhoWindow, PluginID: "atlas", ConnectionID: "local", Why: "read", Params: holder.Params},
		{Who: holder.Who, PluginID: "other", ConnectionID: "local", Why: "read", Params: holder.Params},
		{Who: holder.Who, PluginID: "atlas", ConnectionID: "remote", Why: "read", Params: holder.Params},
		{Who: holder.Who, PluginID: "atlas", ConnectionID: "local", Why: "write", Params: holder.Params},
		{Who: holder.Who, PluginID: "atlas", ConnectionID: "local", Why: "read", Params: map[string]string{"path": "Cold.md"}},
	}
	var leases plugin.Leases
	now := time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)
	leases.StartHeld(holder, false, now)
	for _, other := range others {
		if leases.Remove(other, true, now) || leases.Count() != 1 {
			t.Fatalf("release by %+v removed the lease of %+v", other, holder)
		}
	}
	if state := leases.GetState(); !state.LastUseTime.Equal(now) || state.IsUsed {
		t.Errorf("question lease state: %+v, want start time %v and no use", state, now)
	}
	if !leases.Remove(holder, false, now) || !leases.IsDueToStop(time.Minute, now) {
		t.Error("the unused process should stop as soon as the question lease ends")
	}
	leases.AddOwn(holder, now.Add(time.Second))
	if state := leases.GetState(); !state.IsUsed || !state.LastUseTime.Equal(now.Add(time.Second)) {
		t.Errorf("own work state: %+v, want use one second after start", state)
	}
}

func TestTheOwnWorkOfAPluginIsNoCallIntoIt(t *testing.T) {
	var leases plugin.Leases
	now := time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)
	call := plugin.Holder{Who: plugin.WhoWindow, Why: "open view"}
	leases.Add(call, true, now)
	leases.Add(plugin.Holder{Who: plugin.WhoDetection, Why: "detect connections"}, false, now)
	leases.AddOwn(plugin.Holder{PluginID: "md.numen.atlas", Why: "index the atlas"}, now)

	if calls, all := leases.CountCalls(), leases.Count(); calls != 2 || all != 3 {
		t.Errorf("%d calls of %d leases, want 2 of 3", calls, all)
	}
	leases.Remove(call, true, now)
	if calls := leases.CountCalls(); calls != 1 {
		t.Errorf("%d calls after one was returned, want 1", calls)
	}
}
