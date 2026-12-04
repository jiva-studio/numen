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
	current, err := recovery.UnwrapAccountKeys(base.WrappedForRecovery())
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
	if adopted, err := device.get().Execute(t.Context()); err != nil || adopted.KeyEpoch != rotated.Epoch() {
		t.Errorf("GetIdentity() after the second adoption = %+v, %v, want key epoch %d", adopted, err, rotated.Epoch())
	}
}
