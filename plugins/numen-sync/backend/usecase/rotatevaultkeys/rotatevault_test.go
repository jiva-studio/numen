package rotatevaultkeys

import (
	"bytes"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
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

func TestRotateVault_AdoptsTheChainOfTheServerForTheAccountKeysOfItsEpoch(t *testing.T) {
	t.Parallel()
	f := newRotatedFixture(t, 0)

	state, err := NewRotateVaultKeys(f.deps()).RotateVault(t.Context(), "v1")

	if err != nil || state != (ports.VaultKeyState{IsChanged: true, IsPending: false}) {
		t.Fatalf("got (%+v, %v), want the key changed and current", state, err)
	}
	if len(f.core.adopted) != 1 || !bytes.Equal(f.core.adopted[0], f.chain.bytes) {
		t.Errorf("chains the core took = %d, want the chain of the server once", len(f.core.adopted))
	}
}

func TestRotateVault_AdoptsNoChainWhenItCannotChangeTheKeyOfTheVault(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(*rotateFixture){
		"the device holds the account keys of the epoch": func(f *rotateFixture) { f.identity.identity.KeyEpoch = 1 },
		"the device is revoked":                          func(f *rotateFixture) { f.identity.identity.IsRevoked = true },
	} {
		f := newRotatedFixture(t, 0)
		change(f)
		if _, err := NewRotateVaultKeys(f.deps()).RotateVault(t.Context(), "v1"); err != nil {
			t.Fatalf("%s: err = %v", name, err)
		}
		if len(f.core.adopted) != 0 {
			t.Errorf("%s: the core took %d chains, want none", name, len(f.core.adopted))
		}
	}
}

func TestRotateVault_ReportsPendingWithoutTheAccountKeysOfTheChainEpoch(t *testing.T) {
	t.Parallel()
	f := newRotatedFixture(t, 0)
	f.core.err = errors.New("the core refuses the chain")

	state, err := NewRotateVaultKeys(f.deps()).RotateVault(t.Context(), "v1")

	if err != nil || state != (ports.VaultKeyState{IsChanged: false, IsPending: true}) {
		t.Fatalf("got (%+v, %v), want the key pending and unchanged", state, err)
	}
	if len(f.catalog.appended) != 0 {
		t.Errorf("appended = %d, want none without the keys of the epoch", len(f.catalog.appended))
	}
}

func TestRotateVault_AppendsTheKeyOfTheChainEpoch(t *testing.T) {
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

func TestRotateVault_StoresTheKeyAnotherDeviceAppended(t *testing.T) {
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

func TestRotateVault_SkipsTheCatalogForACurrentKey(t *testing.T) {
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

func TestRotateVault_NeverReportsAReceivedSharePending(t *testing.T) {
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

func TestLoop_WakesThePassesAfterARotation(t *testing.T) {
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

	err := NewLoop(LoopDeps{Rotate: NewRotateVaultKeys(f.deps()), Health: &fakeHealth{}, Jitter: stubJitter{}, SignIns: stubSignIns{}}, clock, waker).Execute(t.Context())

	if !errors.Is(err, stop) {
		t.Fatalf("err = %v, want the stop", err)
	}
	if waker.wakes != 1 {
		t.Errorf("wakes = %d, want one after the round that rotated and none after the round that did not", waker.wakes)
	}
}

func TestRotateRemote_AddsAKeyOfTheAccountEpochToAVaultThatIsNotConnected(t *testing.T) {
	t.Parallel()
	f := newRotatedFixture(t, 1)
	f.links.links = map[domain.VaultID]vaultlink.Link{}

	keys, err := NewRotateVaultKeys(f.deps()).RotateRemote(t.Context(), f.remoteID)

	if err != nil || len(keys) != 2 || !bytes.Equal(keys[0].Key, f.key0) || keys[1].Epoch != 1 || len(keys[1].Key) != keySize {
		t.Fatalf("RotateRemote() = %+v, %v, want the first key and a new key of epoch 1", keys, err)
	}
	if stored := f.readLastKeys(t); len(stored) != 2 || !bytes.Equal(stored[1].Key, keys[1].Key) {
		t.Errorf("keys of the catalog = %+v, want the keys returned", stored)
	}
	if len(f.links.links) != 0 {
		t.Errorf("links = %+v, want none", f.links.links)
	}
}

func TestRotateRemote_ReturnsTheKeysOfAVaultThatHasAKeyOfTheAccountEpoch(t *testing.T) {
	t.Parallel()
	f := newRotatedFixture(t, 0)

	keys, err := NewRotateVaultKeys(f.deps()).RotateRemote(t.Context(), f.remoteID)

	if err != nil || len(keys) != 1 || !bytes.Equal(keys[0].Key, f.key0) || f.catalog.appendCall != 0 {
		t.Fatalf("RotateRemote() = %+v, %v with %d entries appended, want the stored key and no entry", keys, err, f.catalog.appendCall)
	}
}

func TestRotateRemote_ReturnsErrNoVaultForAVaultTheCatalogDoesNotList(t *testing.T) {
	t.Parallel()
	f := newRotatedFixture(t, 1)
	if _, err := NewRotateVaultKeys(f.deps()).RotateRemote(t.Context(), bytes.Repeat([]byte{0x99}, 16)); !errors.Is(err, vaultlink.ErrNoVault) {
		t.Errorf("RotateRemote() of an unknown vault = %v, want ErrNoVault", err)
	}
	f.addSignedEntry(t, f.remoteID, vaultlink.CatalogBody{LocalID: "v1", Name: "Notes", Key: f.key0, Removed: true}, false)
	if _, err := NewRotateVaultKeys(f.deps()).RotateRemote(t.Context(), f.remoteID); !errors.Is(err, vaultlink.ErrNoVault) {
		t.Errorf("RotateRemote() of a removed vault = %v, want ErrNoVault", err)
	}
}

func TestRotateRemote_TriesAgainWhenAnotherDeviceAppendedFirst(t *testing.T) {
	t.Parallel()
	f := newRotatedFixture(t, 1)
	f.catalog.commitSeq = []bool{false, true}

	keys, err := NewRotateVaultKeys(f.deps()).RotateRemote(t.Context(), f.remoteID)

	if err != nil || len(keys) != 2 || f.catalog.appendCall != 2 {
		t.Fatalf("RotateRemote() = %+v, %v after %d tries, want two keys after the second try", keys, err, f.catalog.appendCall)
	}
	f = newRotatedFixture(t, 1)
	f.catalog.commitSeq = []bool{false, false, false}
	if _, err := NewRotateVaultKeys(f.deps()).RotateRemote(t.Context(), f.remoteID); !errors.Is(err, ErrCatalogBusy) {
		t.Errorf("RotateRemote() = %v, want ErrCatalogBusy", err)
	}
}

func TestLoop_WakesThePassesAfterAnotherDeviceMadeTheNewKey(t *testing.T) {
	t.Parallel()
	f := newRotateFixture(t, 1)
	later := []vaultlink.VaultKey{{Epoch: 0, Key: f.key0}, {Epoch: 1, Key: make([]byte, keySize)}}
	f.addSignedEntry(t, f.remoteID, vaultlink.CatalogBody{LocalID: "v1", Name: "Notes", Key: f.key0, Keys: later}, false)
	waker := &countingWaker{}
	stop := errors.New("stop loop")
	clock := &fakeClock{onNth: func(int, time.Duration) error { return stop }}

	err := NewLoop(LoopDeps{Rotate: NewRotateVaultKeys(f.deps()), Health: &fakeHealth{}, Jitter: stubJitter{}, SignIns: stubSignIns{}}, clock, waker).Execute(t.Context())

	if !errors.Is(err, stop) {
		t.Fatalf("err = %v, want the stop", err)
	}
	if waker.wakes != 1 {
		t.Errorf("wakes = %d, want one, so a vault that held its changes for the key sends them", waker.wakes)
	}
}
