package chaincourier

import (
	"context"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
)

// fakeChooser records the choice of Numen Sync and how many server calls the chain had taken when it came.
type fakeChooser struct {
	chain       *fakeChain
	calls       int
	serverCalls int
}

func (f *fakeChooser) Execute(context.Context) error {
	f.calls++
	f.serverCalls = f.chain.getCalls + f.chain.appendCalls
	return nil
}

func TestPublish_ChoosesNumenSyncBeforeItSendsARevoke(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, time.December, 8, 12, 0, 0, 0, time.UTC)
	fx := newTestChainFixture(t, at, "A", "B")
	fx.addAt(t, fx.recovery, "A", at)
	fx.addAt(t, fx.devices["A"], "B", at.Add(time.Minute))
	own := fx.chain.Bytes()
	fx.revokeAt(t, fx.devices["A"], "B", at.Add(2*time.Minute))
	chain := &fakeChain{stored: own}
	choice := &fakeChooser{chain: chain}
	core := &fakeChainCore{pending: account.ChainPublish{IsPending: true, Chain: fx.chain.Bytes()}}
	uc := NewPublish(Deps{Identity: &fakeIdentity{pub: session.Identity{Chain: own}}, Core: core, Chain: chain, Endorse: &fakeEndorser{},
		Boundaries: fakeBoundaries{}, Choose: choice})

	if _, err := uc.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if choice.calls != 1 {
		t.Fatalf("Numen Sync was chosen %d times, want once for a revoke", choice.calls)
	}
	if choice.serverCalls != 0 {
		t.Errorf("Numen Sync was chosen after %d calls of the server, want before the first", choice.serverCalls)
	}
	if chain.appendCalls != 1 {
		t.Errorf("the revoke was sent %d times, want once", chain.appendCalls)
	}
}

func TestPublish_ChoosesNumenSyncBeforeItSendsAChainThatAddsADevice(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, time.December, 8, 12, 0, 0, 0, time.UTC)
	fx := newTestChainFixture(t, at, "A", "B")
	fx.addAt(t, fx.recovery, "A", at)
	own := fx.chain.Bytes()
	fx.addAt(t, fx.devices["A"], "B", at.Add(time.Minute))
	chain := &fakeChain{stored: own}
	choice := &fakeChooser{chain: chain}
	core := &fakeChainCore{pending: account.ChainPublish{IsPending: true, Chain: fx.chain.Bytes()}}
	uc := NewPublish(Deps{Identity: &fakeIdentity{pub: session.Identity{Chain: own}}, Core: core, Chain: chain, Endorse: &fakeEndorser{},
		Boundaries: fakeBoundaries{}, Choose: choice})

	if _, err := uc.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if choice.calls != 1 {
		t.Fatalf("Numen Sync was chosen %d times, want once for a chain that adds a device approved on this device", choice.calls)
	}
	if choice.serverCalls != 0 {
		t.Errorf("Numen Sync was chosen after %d calls of the server, want before the first", choice.serverCalls)
	}
	if chain.appendCalls != 1 {
		t.Errorf("the chain was sent %d times, want once", chain.appendCalls)
	}
}

func TestPublish_ChoosesNothingWithoutAPendingChain(t *testing.T) {
	t.Parallel()
	chain := &fakeChain{}
	choice := &fakeChooser{chain: chain}
	uc := NewPublish(Deps{Identity: &fakeIdentity{}, Core: &fakeChainCore{}, Chain: chain, Endorse: &fakeEndorser{}, Boundaries: fakeBoundaries{}, Choose: choice})

	if _, err := uc.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if choice.calls != 0 {
		t.Errorf("Numen Sync was chosen %d times, want never while the core has no chain to publish", choice.calls)
	}
}
