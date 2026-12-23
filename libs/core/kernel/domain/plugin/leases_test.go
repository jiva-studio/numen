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
