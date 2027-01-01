package identity_test

import (
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
)

func TestRotateKeys_RequiresAnAccountGenesis(t *testing.T) {
	t.Parallel()
	a := newChain(t)
	var empty identity.Chain
	_, _, err := empty.RotateKeys(a.recovery, a.keys, rand.Reader, epoch())
	if !errors.Is(err, identity.ErrMalformed) {
		t.Errorf("RotateKeys() error = %v, want ErrMalformed", err)
	}
}

func TestRotateKeys_ReportsTheRandomSourceFailure(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	broken := errors.New("no entropy")
	_, _, err := m.chain.RotateKeys(m.recovery, m.keys, failingReader{err: broken}, epoch())
	if !errors.Is(err, broken) {
		t.Errorf("RotateKeys() error = %v, want the reader failure", err)
	}
}

func TestRotateKeys_AllowsConsecutiveRotations(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	chain, keys, err := m.chain.RotateKeys(m.recovery, m.keys, rand.Reader, epoch().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	chain, _, err = chain.RotateKeys(m.recovery, keys, rand.Reader, epoch().Add(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if got := chain.GetKeyHistory().Epoch(); got != 2 {
		t.Errorf("epoch = %d, want 2", got)
	}
	if got := chain.GetRoster().GetRevokedSince(m.chain); len(got) != 0 {
		t.Errorf("revocations = %x, want none", got)
	}
}

func TestRotateKeys_StartsTheNextEpochForEveryActiveDeviceAndRemovesNone(t *testing.T) {
	t.Parallel()
	m := newTeam(t)

	chain, fresh, err := m.chain.RotateKeys(m.recovery, m.keys, rand.Reader, epoch().Add(time.Hour))
	if err != nil {
		t.Fatalf("RotateKeys() = %v", err)
	}

	if err := chain.Verify(); err != nil {
		t.Fatalf("Verify() = %v", err)
	}
	if chain.GetKeyHistory().Epoch() != m.chain.GetKeyHistory().Epoch()+1 || fresh.BoxPublicKey() != chain.GetKeyHistory().AccountBoxKey() || fresh.BoxPublicKey() == m.keys.BoxPublicKey() {
		t.Errorf("epoch = %d, box = %x, want the next epoch with new keys", chain.GetKeyHistory().Epoch(), chain.GetKeyHistory().AccountBoxKey())
	}
	if len(chain.GetRoster().ListActive()) != 2 || len(chain.GetRoster().ListRevoked()) != 0 {
		t.Errorf("active = %d, revoked = %d, want 2 and 0", len(chain.GetRoster().ListActive()), len(chain.GetRoster().ListRevoked()))
	}
	for _, device := range []identity.DeviceKey{m.first, m.second} {
		wrapped, ok := chain.GetKeyHistory().GetWrappedFor(device.Public().Sign)
		if !ok {
			t.Fatal("a device has no keys of the new epoch")
		}
		opened, err := device.UnwrapAccountKeys(wrapped)
		if err != nil || opened.BoxPublicKey() != fresh.BoxPublicKey() {
			t.Errorf("a device opened %v with error %v, want the new keys", opened.BoxPublicKey(), err)
		}
	}
	if recovered, err := m.recovery.UnwrapAccountKeys(chain.GetKeyHistory().WrappedForRecovery()); err != nil || recovered.BoxPublicKey() != fresh.BoxPublicKey() {
		t.Errorf("the recovery key opened %v with error %v, want the new keys", recovered.BoxPublicKey(), err)
	}
}
