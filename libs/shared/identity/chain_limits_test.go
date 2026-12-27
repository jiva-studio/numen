package identity_test

import (
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
)

// fullChain is a chain that a device key has filled up to the limit of device entries.
type fullChain struct {
	recovery identity.RecoveryKey
	chain    identity.Chain
	keys     identity.AccountKeys
	device   identity.DeviceKey
}

// fillChain has a device add and revoke guests until a pair of entries no longer fits. Each revoke records the heads of many
// logs, so a few entries fill the chain; the number of logs halves whenever a pair is refused, down to a revoke without any.
func fillChain(tb testing.TB) (fullChain, error) {
	tb.Helper()
	a := newChainOf(tb)
	signer := newDeviceOf(tb)
	chain, err := appended(a.chain, a.recovery, signer.Public(), "Signer", epoch())
	if err != nil {
		tb.Fatal(err)
	}
	full := fullChain{recovery: a.recovery, chain: chain, keys: a.keys, device: signer}
	at := epoch()
	for logs := 1024; ; logs /= 2 {
		for {
			at = at.Add(time.Second)
			next, err := addAndRevokeGuest(tb, full, logs, at)
			if err != nil {
				if logs > 0 && errors.Is(err, identity.ErrChainTooLong) {
					break
				}
				return full, err
			}
			full = next
		}
	}
}

func addAndRevokeGuest(tb testing.TB, full fullChain, logs int, at time.Time) (fullChain, error) {
	tb.Helper()
	guest := newDeviceOf(tb).Public()
	chain, err := appended(full.chain, full.device, guest, "Guest", at)
	if err != nil {
		return fullChain{}, err
	}
	full.chain, full.keys, err = chain.RevokeDevice(full.device, full.keys, guest.Sign, createLogPositions(logs), rand.Reader, at)
	return full, err
}

func createLogPositions(count int) []identity.LogPosition {
	positions := make([]identity.LogPosition, count)
	for i := range positions {
		positions[i] = identity.LogPosition{Log: []byte{1, byte(i >> 8), byte(i)}, Version: 1}
	}
	return positions
}

func TestChain_RefusesADeviceEntryThatMakesItLongerThanTheDeviceLimit(t *testing.T) {
	t.Parallel()
	if identity.MaxChainBytes != 192*1024 {
		t.Fatalf("MaxChainBytes = %d, want %d", identity.MaxChainBytes, 192*1024)
	}
	full, err := fillChain(t)
	if !errors.Is(err, identity.ErrChainTooLong) {
		t.Fatalf("error = %v, want ErrChainTooLong", err)
	}
	limit := identity.MaxChainBytes - identity.RecoveryReserveBytes
	if size := len(full.chain.Bytes()); size > limit || size < limit-2048 {
		t.Errorf("the last chain that fits has %d bytes, want just under %d", size, limit)
	}
	if _, err := identity.ParseChain(full.chain.Bytes()); err != nil {
		t.Errorf("a chain at the limit does not parse: %v", err)
	}
}

func TestChain_RecoveryKeyRemovesTheDeviceThatFilledTheChain(t *testing.T) {
	t.Parallel()
	full, err := fillChain(t)
	if !errors.Is(err, identity.ErrChainTooLong) {
		t.Fatalf("error = %v, want ErrChainTooLong", err)
	}
	at := epoch().Add(24 * time.Hour)
	revoked, keys, err := full.chain.RevokeDevice(full.recovery, full.keys, full.device.Public().Sign, nil, rand.Reader, at)
	if err != nil {
		t.Fatalf("a revoke signed by the recovery key does not fit: %v", err)
	}
	if revoked.GetRoster().IsActive(full.device.Public().Sign) {
		t.Error("the device that filled the chain is still active")
	}
	if _, _, err := revoked.RotateKeys(full.recovery, keys, rand.Reader, at.Add(time.Hour)); err != nil {
		t.Errorf("a rotation signed by the recovery key does not fit after the revoke: %v", err)
	}
	if _, err := identity.ParseChain(revoked.Bytes()); err != nil {
		t.Errorf("the chain with the revoke does not parse: %v", err)
	}
}

func TestChain_RefusesADeviceEntryAfterTheRecoveryKeyUsedTheReserve(t *testing.T) {
	t.Parallel()
	full, err := fillChain(t)
	if !errors.Is(err, identity.ErrChainTooLong) {
		t.Fatalf("error = %v, want ErrChainTooLong", err)
	}
	at := epoch().Add(24 * time.Hour)
	chain := full.chain
	for i := 0; len(chain.Bytes()) <= identity.MaxChainBytes-identity.RecoveryReserveBytes; i++ {
		var err error
		if chain, err = appended(chain, full.recovery, newDeviceOf(t).Public(), "Owner", at.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatalf("an entry signed by the recovery key does not fit: %v", err)
		}
	}
	if _, err := appended(chain, full.device, newDeviceOf(t).Public(), "Guest", at.Add(time.Hour)); !errors.Is(err, identity.ErrChainTooLong) {
		t.Errorf("a device entry in the reserve of the recovery key: error = %v, want ErrChainTooLong", err)
	}
}

func TestParseChain_RefusesMoreThanTheHardLimitBeforeReadingIt(t *testing.T) {
	t.Parallel()
	full, err := fillChain(t)
	if !errors.Is(err, identity.ErrChainTooLong) {
		t.Fatal(err)
	}
	oversized := append(full.chain.Bytes(), make([]byte, identity.MaxChainBytes)...)
	if _, err := identity.ParseChain(oversized); !errors.Is(err, identity.ErrChainTooLong) {
		t.Errorf("error = %v, want ErrChainTooLong", err)
	}
}
