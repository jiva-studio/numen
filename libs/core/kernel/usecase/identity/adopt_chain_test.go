package identity_test

import (
	"crypto/rand"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

func rotateWithRecoveryWords(tb testing.TB, base identitylib.Chain) identitylib.Chain {
	tb.Helper()
	return rotateWithWords(tb, base, getLegalWords())
}

func rotateWithWords(tb testing.TB, base identitylib.Chain, list []string) identitylib.Chain {
	tb.Helper()
	words, err := identitylib.ParseRecoveryWords(list)
	if err != nil {
		tb.Fatal(err)
	}
	recovery, err := words.DeriveRecoveryKey()
	if err != nil {
		tb.Fatal(err)
	}
	current, err := recovery.UnwrapAccountKeys(base.GetKeyHistory().WrappedForRecovery())
	if err != nil {
		tb.Fatal(err)
	}
	rotated, _, err := base.RotateKeys(recovery, current, rand.Reader, getNow())
	if err != nil {
		tb.Fatal(err)
	}
	return rotated
}

func TestGetIdentity_UpdatesTheRecordKeysToTheNewerChain(t *testing.T) {
	t.Parallel()
	device := newStoredDevice("Laptop", testsupport.NewClockAt(getNow()))
	device.createAccount(t)
	rotated := rotateWithRecoveryWords(t, device.readChain(t))
	if err := device.chains.Write(t.Context(), rotated.Bytes()); err != nil {
		t.Fatal(err)
	}

	loaded, err := device.get().Execute(t.Context())
	if err != nil || loaded.KeyEpoch != rotated.GetKeyHistory().Epoch() {
		t.Fatalf("GetIdentity() with the rotated chain and the record of before = %+v, %v, want key epoch %d", loaded, err, rotated.GetKeyHistory().Epoch())
	}
	if _, err := device.seal().Execute(t.Context(), "md.numen.tools.sync", []byte("c"), []byte("milk")); err != nil {
		t.Errorf("SealData() after the interrupted adoption = %v, want the keys of the rotated chain", err)
	}
	if err := adoptChain(t.Context(), device.stored(), rotated.Bytes()); err != nil {
		t.Errorf("AdoptChain() of the same chain again = %v", err)
	}
}

func TestGetIdentity_ReturnsTheNewerChainWhenTheRepairedRecordDoesNotWrite(t *testing.T) {
	t.Parallel()
	clock := testsupport.NewClockAt(getNow())
	device := newStoredDevice("Laptop", clock)
	device.createAccount(t)
	rotated := rotateWithRecoveryWords(t, device.readChain(t))
	if err := device.chains.Write(t.Context(), rotated.Bytes()); err != nil {
		t.Fatal(err)
	}
	healthy := device.deps
	device.deps = identity.NewDeps(failingRecordWrite{device.keys}, fakeNames{name: "Laptop"}, clock, testsupport.GetMachineEntropy()).WithChains(device.chains)

	loaded, err := device.get().Execute(t.Context())
	if err != nil || loaded.KeyEpoch != rotated.GetKeyHistory().Epoch() {
		t.Fatalf("GetIdentity() with the rotated chain, the record of before and a failing record write = %+v, %v, want key epoch %d", loaded, err, rotated.GetKeyHistory().Epoch())
	}
	device.deps = healthy
	if _, err := device.get().Execute(t.Context()); err != nil {
		t.Fatalf("GetIdentity() once the record writes again = %v", err)
	}
	record := device.readRecord(t)
	held, err := record.Device.UnwrapAccountKeys(record.Wrapped)
	if err != nil {
		t.Fatal(err)
	}
	if held.BoxPublicKey() != rotated.GetKeyHistory().AccountBoxKey() {
		t.Error("the record still holds the account keys of before the rotation, want the keys the rotated chain wrapped for the device")
	}
}

func TestAdoptChain_KeepsTheBackupMadeAfterTheStateWasRead(t *testing.T) {
	t.Parallel()
	k := newBackupKit()
	if _, err := k.getOrCreate.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	words := k.readKeptWords(t)
	stored := identity.NewStoredIdentity(k.deps)
	state, err := stored.ReadState(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := k.confirm.Execute(t.Context(), getAnswers(words, 2, 5, 9)); err != nil {
		t.Fatal(err)
	}

	rotated := rotateWithWords(t, state.Chain, words)
	if _, err := stored.AdoptChain(t.Context(), state, rotated); err != nil {
		t.Fatalf("AdoptChain() with the state read before the check = %v", err)
	}
	if k.readKeptWords(t) != nil {
		t.Error("the adoption wrote back the words the check deleted")
	}
	found, err := k.get.Execute(t.Context())
	if err != nil || !found.IsBackedUp || found.KeyEpoch != rotated.GetKeyHistory().Epoch() {
		t.Errorf("GetIdentity() after the adoption = %+v, %v, want backed up at key epoch %d", found, err, rotated.GetKeyHistory().Epoch())
	}
}

func TestGetIdentity_KeepsTheBackupMadeWhileTheRecordIsRepaired(t *testing.T) {
	t.Parallel()
	device := newStoredDevice("Laptop", testsupport.NewClockAt(getNow()))
	device.createAccount(t)
	rotated := rotateWithRecoveryWords(t, device.readChain(t))
	if err := device.chains.Write(t.Context(), rotated.Bytes()); err != nil {
		t.Fatal(err)
	}
	confirm := identity.NewConfirmRecoveryWords(device.deps)
	device.chains.runBeforeNextRead(func() {
		if err := confirm.Execute(t.Context(), getAnswers(getLegalWords(), 1, 4, 8)); err != nil {
			t.Errorf("ConfirmRecoveryWords() between the read of the record and of the chain = %v", err)
		}
	})

	if _, err := device.get().Execute(t.Context()); err != nil {
		t.Fatalf("GetIdentity() with the rotated chain and the record of before = %v", err)
	}
	if device.readRecord(t).Words != nil {
		t.Error("the repair of the record wrote back the words the check deleted")
	}
	found, err := device.get().Execute(t.Context())
	if err != nil || !found.IsBackedUp || found.KeyEpoch != rotated.GetKeyHistory().Epoch() {
		t.Errorf("GetIdentity() after the repair = %+v, %v, want backed up at key epoch %d", found, err, rotated.GetKeyHistory().Epoch())
	}
}
