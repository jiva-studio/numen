package devicelink_test

import (
	"testing"
	"time"
)

func expectJoined(t *testing.T, device *linkDevice, want bool, when string) {
	t.Helper()
	work, err := device.work().Execute(t.Context(), 0, 0)
	if err != nil {
		t.Fatalf("%s: GetLinkWork() = %v", when, err)
	}
	if work.IsJoined != want {
		t.Errorf("%s: the work of the %s says joined = %v, want %v", when, device.names.name, work.IsJoined, want)
	}
}

func TestGetLinkWork_TellsTheNewDeviceItJoinedOnceThePersonConfirmedTheAccount(t *testing.T) {
	t.Parallel()
	l := newLinkPair(t)

	expectJoined(t, l.joiner, true, "after the confirm")
	expectJoined(t, l.host, false, "on the device that approved")
}

func TestGetLinkWork_TellsNoJoinBeforeThePersonConfirmsTheAccount(t *testing.T) {
	t.Parallel()
	s := newShownPair(t)
	expectJoined(t, s.joiner, false, "while the host decides")

	approvePeer(t, s.relay, s.host, s.joiner)

	expectJoined(t, s.joiner, false, "while the new device asks the person to confirm the account")
}

func TestGetLinkWork_TellsNoJoinWhenThePersonDeclinesTheAccount(t *testing.T) {
	t.Parallel()
	s := newShownPair(t)
	approvePeer(t, s.relay, s.host, s.joiner)

	if err := s.joiner.confirm().Execute(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	s.relay.settle(t, s.host, s.joiner)

	expectJoined(t, s.joiner, false, "after the decline")
}

func TestGetLinkWork_TellsNoJoinWhenTheHostDeclinesTheDevice(t *testing.T) {
	t.Parallel()
	s := newShownPair(t)

	if err := s.host.decide().Execute(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	s.relay.settle(t, s.host, s.joiner)

	expectJoined(t, s.joiner, false, "after the host declined")
}

func TestGetLinkWork_TellsNoJoinWhenTheLinkExpired(t *testing.T) {
	t.Parallel()
	s := newShownPair(t)

	s.clock.Advance(10*time.Minute + time.Second)

	expectJoined(t, s.joiner, false, "after ten minutes")
}
