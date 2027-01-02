package identity_test

import (
	"bytes"
	"crypto/rand"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
)

func TestDeviceHistoryAfterReloadPreservesLastEpochPerDevice(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	revoked, keys := m.revokeSecond(t)
	tablet := newDeviceOf(t)
	joined, err := appended(revoked, m.first, tablet.Public(), "Tablet", epoch().Add(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	rotated, _, err := joined.RotateKeys(m.recovery, keys, rand.Reader, epoch().Add(3*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := identity.ParseChain(rotated.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	history := reloaded.GetKeyHistory()
	if history.Epoch() != 2 {
		t.Fatalf("history epoch = %d, want 2", history.Epoch())
	}
	for _, tc := range []struct {
		name   string
		device identity.DeviceKey
		status identity.Status
		epoch  uint32
	}{
		{"Laptop", m.first, identity.StatusActive, 2},
		{"Phone", m.second, identity.StatusRevoked, 0},
		{"Tablet", tablet, identity.StatusActive, 2},
	} {
		wrapped, ok := history.GetWrappedFor(tc.device.Public().Sign)
		if tc.status == identity.StatusRevoked {
			if ok {
				t.Fatal("the phone received a grant after revocation")
			}
			wrapped = m.secondRecord(t).Wrapped
		} else if !ok {
			t.Fatalf("%s has no grant after the rotation", tc.name)
		}
		state, err := identity.NewState(identity.Record{Device: tc.device, Wrapped: wrapped}, reloaded)
		if err != nil {
			t.Fatal(err)
		}
		if state.Status != tc.status || state.KeyEpoch() != tc.epoch {
			t.Errorf("%s: status %v, epoch %d, want %v and %d", tc.name, state.Status, state.KeyEpoch(), tc.status, tc.epoch)
		}
	}
}

func TestKeyHistory_EmptyChainHasNoAccountOrDeviceKeys(t *testing.T) {
	t.Parallel()
	var empty identity.Chain
	history := empty.GetKeyHistory()
	if history.Epoch() != 0 || history.AccountBoxKey() != [32]byte{} || history.HasAccountBoxKey([32]byte{}) {
		t.Error("the empty chain lists an account")
	}
	if len(history.WrappedForRecovery().Bytes()) != 0 {
		t.Error("the empty chain lists recovery keys")
	}
	if wrapped, ok := history.GetWrappedFor(newDeviceOf(t).Public().Sign); ok || len(wrapped.Bytes()) != 0 {
		t.Error("the empty chain lists device keys")
	}
}

func TestKeyHistory_TracksARotationBeforeTheFirstDevice(t *testing.T) {
	t.Parallel()
	a := newChain(t)
	rotated, keys, err := a.chain.RotateKeys(a.recovery, a.keys, rand.Reader, epoch().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	device := newDeviceOf(t)
	chain, err := appended(rotated, a.recovery, device.Public(), "Laptop", epoch().Add(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	history := chain.GetKeyHistory()
	if history.Epoch() != 1 || history.AccountBoxKey() != keys.BoxPublicKey() {
		t.Fatal("adding the first device changed the current epoch")
	}
	if !history.HasAccountBoxKey(a.keys.BoxPublicKey()) || !history.HasAccountBoxKey(keys.BoxPublicKey()) {
		t.Error("the history lost an account box")
	}
	if _, ok := history.GetWrappedFor(device.Public().Sign); ok {
		t.Error("the rotation granted keys to a device that joined later")
	}
	opened, err := history.Open(keys)
	if err != nil || opened.Epoch() != 1 || opened.BoxPublicKey() != keys.BoxPublicKey() {
		t.Errorf("opening the first rotation after pairing: epoch %d, error = %v", opened.Epoch(), err)
	}
	wrapped, err := keys.WrapForDevice(device.Public())
	if err != nil {
		t.Fatal(err)
	}
	state, err := identity.NewState(identity.Record{Device: device, Wrapped: wrapped}, chain)
	if err != nil {
		t.Fatal(err)
	}
	if got := state.KeyEpoch(); got != 1 {
		t.Errorf("KeyEpoch() = %d, want 1", got)
	}
}

func TestKeyHistory_KeepsTheLastGrantForARevokedDevice(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	rotated, keys, err := m.chain.RotateKeys(m.recovery, m.keys, rand.Reader, epoch().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	phone := m.second.Public().Sign
	before, ok := rotated.GetKeyHistory().GetWrappedFor(phone)
	if !ok {
		t.Fatal("the rotation gave the phone no keys")
	}
	joined := mustAppend(t, rotated, m.first, newDeviceOf(t).Public(), "Tablet", epoch().Add(90*time.Minute))
	afterPairing, ok := joined.GetKeyHistory().GetWrappedFor(phone)
	if !ok || !bytes.Equal(afterPairing.Bytes(), before.Bytes()) {
		t.Error("a later pairing hid the phone's grant")
	}
	revoked, _, err := rotated.RevokeDevice(m.first, keys, phone, nil, rand.Reader, epoch().Add(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	history := revoked.GetKeyHistory()
	if !history.HasAccountBoxKey(keys.BoxPublicKey()) {
		t.Error("the history lost the intermediate epoch")
	}
	after, ok := history.GetWrappedFor(phone)
	if !ok || !bytes.Equal(after.Bytes(), before.Bytes()) {
		t.Error("the phone lost its last grant")
	}
	state, err := identity.NewState(identity.Record{Device: m.second, Wrapped: after}, revoked)
	if err != nil {
		t.Fatal(err)
	}
	if state.Status != identity.StatusRevoked || state.KeyEpoch() != 1 {
		t.Errorf("phone status = %v, epoch = %d, want revoked at epoch 1", state.Status, state.KeyEpoch())
	}
	opened, err := state.OpenAccountKeys()
	if err != nil || opened.Epoch() != 1 || opened.BoxPublicKey() != keys.BoxPublicKey() {
		t.Errorf("revoked phone: epoch %d, error = %v, want the account keys from the first rotation", opened.Epoch(), err)
	}
}

func TestKeyEpoch_DeviceRevokedAfterJoiningKeepsItsStartingEpoch(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	chain, keys := m.revokeSecond(t)
	tablet := newDeviceOf(t)
	joined, err := appended(chain, m.first, tablet.Public(), "Tablet", epoch().Add(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	wrapped, err := keys.WrapForDevice(tablet.Public())
	if err != nil {
		t.Fatal(err)
	}
	state, err := identity.NewState(identity.Record{Device: tablet, Wrapped: wrapped}, joined)
	if err != nil {
		t.Fatal(err)
	}
	revoked, _, err := joined.RevokeDevice(m.first, keys, tablet.Public().Sign, nil, rand.Reader, epoch().Add(3*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	next, err := state.Adopt(revoked)
	if err != nil {
		t.Fatal(err)
	}
	if next.Status != identity.StatusRevoked || next.KeyEpoch() != 1 {
		t.Errorf("tablet status = %v, epoch = %d, want revoked at epoch 1", next.Status, next.KeyEpoch())
	}
	if !bytes.Equal(next.Record.Bytes(), state.Record.Bytes()) {
		t.Error("revocation changed the tablet record")
	}
}
