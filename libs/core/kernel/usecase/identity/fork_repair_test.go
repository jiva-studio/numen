package identity_test

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
)

var errDiskFull = errors.New("no space left on device")

// failingRecordWrite is a key store that keeps every key but the identity record, as when the keychain refuses that one write.
type failingRecordWrite struct {
	*fakeKeyStore
}

func (s failingRecordWrite) SetKey(ctx context.Context, name, key string) error {
	if name == keyName {
		return errDiskFull
	}
	return s.fakeKeyStore.SetKey(ctx, name, key)
}

func TestGetIdentity_UpdatesTheRecordKeysOfADiscardedForkToTheWinningFork(t *testing.T) {
	t.Parallel()
	clock := testsupport.NewClockAt(getNow())
	device := newStoredDevice("Laptop", clock)
	device.createAccount(t)
	base := device.readChain(t)
	first, second := rotateWithRecoveryWords(t, base), rotateWithRecoveryWords(t, base)
	discarded, winner := first, second
	if first.IsPreferredOver(second) {
		discarded, winner = second, first
	}
	if err := adoptChain(t.Context(), device.stored(), discarded.Bytes()); err != nil {
		t.Fatal(err)
	}
	healthy := device.deps
	device.deps = identity.NewDeps(failingRecordWrite{device.keys}, fakeNames{name: "Laptop"}, clock, testsupport.GetMachineEntropy()).WithChains(device.chains)
	if err := adoptChain(t.Context(), device.stored(), winner.Bytes()); !errors.Is(err, errDiskFull) {
		t.Fatalf("AdoptChain() of the winning fork = %v, want the injected record write failure", err)
	}
	if got := device.readChain(t); !bytes.Equal(got.Bytes(), winner.Bytes()) {
		t.Fatal("the fixture needs the chain file to hold the winning fork after the interrupted adoption")
	}
	device.deps = healthy

	loaded, err := device.get().Execute(t.Context())
	if err != nil || loaded.KeyEpoch != winner.GetKeyHistory().Epoch() {
		t.Fatalf("GetIdentity() with the winning fork and the record of the discarded rotation = %+v, %v, want key epoch %d", loaded, err, winner.GetKeyHistory().Epoch())
	}
	record := device.readRecord(t)
	held, err := record.Device.UnwrapAccountKeys(record.Wrapped)
	if err != nil {
		t.Fatal(err)
	}
	if held.BoxPublicKey() != winner.GetKeyHistory().AccountBoxKey() {
		t.Error("the record still holds the account keys of the discarded rotation, want the keys the winning fork wrapped for the device")
	}
	if err := adoptChain(t.Context(), device.stored(), winner.Bytes()); err != nil {
		t.Errorf("retried AdoptChain() of the winning fork = %v", err)
	}
}
