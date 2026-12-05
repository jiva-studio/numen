package identity_test

import (
	"crypto/rand"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

func rotateWithRecoveryWords(tb testing.TB, base identitylib.Chain) identitylib.Chain {
	tb.Helper()
	words, err := identitylib.ParseRecoveryWords(getLegalWords())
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
