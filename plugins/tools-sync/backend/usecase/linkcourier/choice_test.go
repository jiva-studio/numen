package linkcourier

import (
	"context"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// fakeChooser records each choice of Numen Sync.
type fakeChooser struct{ calls int }

func (f *fakeChooser) Execute(context.Context) error {
	f.calls++
	return nil
}

func newChoosingCourier() (*Courier, *fakeChooser) {
	choice := &fakeChooser{}
	courier := NewCourier(Deps{Core: &fakeLinkCore{}, Relay: &fakeRelay{}, Health: &fakeHealth{}, Clock: &fakeClock{}, Jitter: fakeJitter{},
		Server: "https://sync.example", IsSameAddress: func(a, b string) bool { return a == b }, Choose: choice})
	return courier, choice
}

func carryAll(t *testing.T, courier *Courier, works ...ports.LinkWork) {
	t.Helper()
	var created []byte
	var current channelState
	defer stopWaits(&current)
	for _, work := range works {
		if err := courier.carry(t.Context(), work, &created, &current); err != nil {
			t.Fatalf("carry(%+v) = %v, want no error", work, err)
		}
	}
}

func TestCourier_ChoosesNumenSyncOnceWhenThisDeviceJoinedTheAccount(t *testing.T) {
	t.Parallel()
	courier, choice := newChoosingCourier()
	channel := []byte("chan-scanned-16b")

	carryAll(t, courier,
		ports.LinkWork{Version: 1, IsActive: true, ChannelID: channel},
		ports.LinkWork{Version: 2, IsActive: true, ChannelID: channel, IsJoined: true},
		ports.LinkWork{Version: 3, IsActive: true, ChannelID: channel, IsJoined: true, IsClosed: true},
	)

	if choice.calls != 1 {
		t.Errorf("Numen Sync was chosen %d times, want once for the join", choice.calls)
	}
}

func TestCourier_ChoosesNothingBeforeTheJoin(t *testing.T) {
	t.Parallel()
	courier, choice := newChoosingCourier()

	carryAll(t, courier, ports.LinkWork{Version: 1, IsActive: true, ChannelID: []byte("chan-scanned-16b"), Outbound: [][]byte{[]byte("hello")}})

	if choice.calls != 0 {
		t.Errorf("Numen Sync was chosen %d times, want never while the person has not confirmed the account", choice.calls)
	}
}

func TestCourier_ChoosesNothingForALinkThatEndedWithoutAJoin(t *testing.T) {
	t.Parallel()
	courier, choice := newChoosingCourier()
	channel := []byte("chan-scanned-16b")

	carryAll(t, courier,
		ports.LinkWork{Version: 1, IsActive: true, ChannelID: channel},
		ports.LinkWork{Version: 2, IsActive: false, ChannelID: channel, IsClosed: true},
	)

	if choice.calls != 0 {
		t.Errorf("Numen Sync was chosen %d times, want never for a refused or expired link", choice.calls)
	}
}
