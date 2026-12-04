package identity_test

import (
	"context"
	"crypto/rand"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

var errDiskFull = errors.New("no space left on device")

// failingChainWrite is a chain file that reads but cannot be written, as on a full disk.
type failingChainWrite struct {
	*fakeChainStore
}

func (failingChainWrite) Write(context.Context, []byte) error { return errDiskFull }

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

func TestAdoptChain_KeepsAUsableIdentityWhenTheChainWriteFails(t *testing.T) {
	t.Parallel()
	device := newLinkDevice("Laptop", testsupport.NewClockAt(getNow()))
	before := device.createAccount(t)
	rotated := rotateWithRecoveryWords(t, device.readChain(t))
	healthy := device.deps
	device.deps = healthy.WithChains(failingChainWrite{device.chains})
	if err := device.adopt().Execute(t.Context(), rotated.Bytes()); !errors.Is(err, errDiskFull) {
		t.Fatalf("AdoptChain() = %v, want the injected chain write failure", err)
	}
	device.deps = healthy

	loaded, err := device.get().Execute(t.Context())
	if err != nil {
		t.Fatalf("GetIdentity() after the failed chain write = %v, want the identity of before the adoption", err)
	}
	if loaded != before {
		t.Errorf("GetIdentity() = %+v, want %+v as before the adoption", loaded, before)
	}

	if err := device.adopt().Execute(t.Context(), rotated.Bytes()); err != nil {
		t.Fatalf("second AdoptChain() = %v", err)
	}
	if adopted, err := device.get().Execute(t.Context()); err != nil || adopted.KeyEpoch != rotated.GetKeyHistory().Epoch() {
		t.Errorf("GetIdentity() after the second adoption = %+v, %v, want key epoch %d", adopted, err, rotated.GetKeyHistory().Epoch())
	}
}

func TestGetIdentity_UpdatesTheRecordKeysToTheNewerChain(t *testing.T) {
	t.Parallel()
	device := newLinkDevice("Laptop", testsupport.NewClockAt(getNow()))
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
	if err := device.adopt().Execute(t.Context(), rotated.Bytes()); err != nil {
		t.Errorf("AdoptChain() of the same chain again = %v", err)
	}
}
