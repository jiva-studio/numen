package devicelink_test

import (
	"sync/atomic"
	"testing"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
)

func TestIsPresent_IsTrueWhileALinkIsInProgressAndTellsEachChange(t *testing.T) {
	t.Parallel()
	device := newLinkDevice("Phone", newClock())
	changes := &atomic.Int32{}
	device.links.OnChange(func() { changes.Add(1) })
	if device.links.IsPresent(t.Context()) {
		t.Fatal("a device with no link in progress is present")
	}

	if _, err := device.start().Execute(t.Context(), identitydomain.LinkRoleJoiner, identitydomain.LinkModeShow, ""); err != nil {
		t.Fatal(err)
	}
	started, afterStart := device.links.IsPresent(t.Context()), changes.Load()
	if err := device.cancel().Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if !started || afterStart == 0 {
		t.Errorf("during the link present = %v and %d changes told, want present and some", started, afterStart)
	}
	if device.links.IsPresent(t.Context()) || changes.Load() <= afterStart {
		t.Errorf("after the cancel present = %v and %d changes told, want absent and more than %d", device.links.IsPresent(t.Context()), changes.Load(), afterStart)
	}
}
