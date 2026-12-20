package rotatevaultkeys

import (
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

func newRotatedAccountChain(t *testing.T) (chainBytes, deviceSignKey []byte) {
	t.Helper()
	words, err := identity.NewRecoveryWords(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	recovery, err := words.DeriveRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	chain, err := identity.NewChain(recovery, keys, at)
	if err != nil {
		t.Fatal(err)
	}
	device, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if chain, err = chain.AppendDevice(recovery, device.Public(), "Laptop", at.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if chain, _, err = chain.RotateKeys(recovery, keys, rand.Reader, at.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	return chain.Bytes(), device.Public().Sign
}

// newRotatedFixture is a vault with its key of epoch 0 on an account whose chain moved to epoch 1, on a device that holds
// the account keys of keyEpoch.
func newRotatedFixture(t *testing.T, keyEpoch uint32) *rotateFixture {
	t.Helper()
	f := newRotateFixture(t, keyEpoch)
	chain, signKey := newRotatedAccountChain(t)
	f.chain.bytes = chain
	f.identity.identity.Chain, f.identity.identity.DeviceSignKey, f.identity.identity.ChainLength = chain, signKey, 3
	f.catalog.entries = nil
	f.addSignedEntry(t, f.remoteID, vaultlink.CatalogBody{LocalID: "v1", Name: "Notes", Key: f.key0}, true)
	return f
}

func TestRotateVault_ReportsPendingWhileThisDeviceHoldsNoKeysOfTheEpochOfTheChain(t *testing.T) {
	t.Parallel()
	f := newRotatedFixture(t, 0)

	state, err := NewRotateVaultKeys(f.deps()).RotateVault(t.Context(), "v1")

	if err != nil || state != (ports.VaultKeyState{IsChanged: false, IsPending: true}) {
		t.Fatalf("got (%+v, %v), want the key pending and unchanged", state, err)
	}
	if len(f.catalog.appended) != 0 {
		t.Errorf("appended = %d, want none without the keys of the epoch", len(f.catalog.appended))
	}
}

func TestRotateVault_GivesTheVaultTheKeyOfTheEpochOfTheChain(t *testing.T) {
	t.Parallel()
	f := newRotatedFixture(t, 1)

	state, err := NewRotateVaultKeys(f.deps()).RotateVault(t.Context(), "v1")

	if err != nil || state != (ports.VaultKeyState{IsChanged: true, IsPending: false}) {
		t.Fatalf("got (%+v, %v), want the key changed and current", state, err)
	}
	if len(f.catalog.appended) != 1 {
		t.Fatalf("appended = %d, want the entry of the new key", len(f.catalog.appended))
	}
	if link := f.links.links["v1"]; link.GetNewestKeyEpoch() != 1 {
		t.Errorf("newest epoch of the link = %d, want 1", link.GetNewestKeyEpoch())
	}
}

func TestRotateVault_TakesTheKeyAnotherDeviceAddedToTheCatalog(t *testing.T) {
	t.Parallel()
	f := newRotatedFixture(t, 1)
	later := []vaultlink.VaultKey{{Epoch: 0, Key: f.key0}, {Epoch: 1, Key: make([]byte, keySize)}}
	f.addSignedEntry(t, f.remoteID, vaultlink.CatalogBody{LocalID: "v1", Name: "Notes", Key: f.key0, Keys: later}, false)

	state, err := NewRotateVaultKeys(f.deps()).RotateVault(t.Context(), "v1")

	if err != nil || state != (ports.VaultKeyState{IsChanged: true, IsPending: false}) {
		t.Fatalf("got (%+v, %v), want the key changed and current", state, err)
	}
	if len(f.catalog.appended) != 0 {
		t.Errorf("appended = %d, want the key of the other device taken as is", len(f.catalog.appended))
	}
}

func TestRotateVault_LeavesACurrentKeyWithoutCatalogCalls(t *testing.T) {
	t.Parallel()
	f := newRotateFixture(t, 0)

	state, err := NewRotateVaultKeys(f.deps()).RotateVault(t.Context(), "v1")

	if err != nil || state != (ports.VaultKeyState{IsChanged: false, IsPending: false}) {
		t.Fatalf("got (%+v, %v), want the key current and unchanged", state, err)
	}
	if f.catalog.getCalls != 0 {
		t.Errorf("catalog calls = %d, want none", f.catalog.getCalls)
	}
}

func TestRotateVault_NeverHoldsAReceivedShare(t *testing.T) {
	t.Parallel()
	f := newRotatedFixture(t, 0)
	link := f.links.links["v1"]
	link.Kind = vaultlink.KindReceived
	f.links.links["v1"] = link

	state, err := NewRotateVaultKeys(f.deps()).RotateVault(t.Context(), "v1")

	if err != nil || state != (ports.VaultKeyState{IsChanged: false, IsPending: false}) {
		t.Fatalf("got (%+v, %v), want a received share never pending", state, err)
	}
}

func TestRotateVault_ReturnsTheErrorOfTheChainRead(t *testing.T) {
	t.Parallel()
	f := newRotatedFixture(t, 1)
	f.chain.getErr = errors.New("server down")

	if _, err := NewRotateVaultKeys(f.deps()).RotateVault(t.Context(), "v1"); !errors.Is(err, f.chain.getErr) {
		t.Fatalf("err = %v, want the failure of the chain read", err)
	}
}

type countingWaker struct{ wakes int }

func (w *countingWaker) WakeAll() { w.wakes++ }

func TestLoop_WakesThePassesOnceItGaveAVaultANewKey(t *testing.T) {
	t.Parallel()
	f := newRotateFixture(t, 1)
	waker := &countingWaker{}
	stop := errors.New("stop loop")
	clock := &fakeClock{onNth: func(call int, _ time.Duration) error {
		if call == 2 {
			return stop
		}
		return nil
	}}

	err := NewLoop(LoopDeps{Deps: f.deps(), Health: &fakeHealth{}, Jitter: stubJitter{}, SignIns: stubSignIns{}, Waker: waker}, clock).Execute(t.Context())

	if !errors.Is(err, stop) {
		t.Fatalf("err = %v, want the stop", err)
	}
	if waker.wakes != 1 {
		t.Errorf("wakes = %d, want one after the round that rotated and none after the round that did not", waker.wakes)
	}
}
