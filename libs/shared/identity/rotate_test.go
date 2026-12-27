package identity_test

import (
	"crypto/rand"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
)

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
