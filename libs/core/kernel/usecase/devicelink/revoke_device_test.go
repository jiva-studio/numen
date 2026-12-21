package devicelink_test

import (
	"encoding/binary"
	"errors"
	"testing"
	"time"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

func (l linked) fingerprintOf(tb testing.TB, d *linkDevice) string {
	tb.Helper()
	shown, err := d.get().Execute(tb.Context())
	if err != nil {
		tb.Fatal(err)
	}
	return shown.DeviceFingerprint
}

func TestListDevices_ListsActiveDevicesFirstAndFlagsThisDevice(t *testing.T) {
	t.Parallel()
	l := newLinkPair(t)
	devices, err := l.joiner.devices().Execute(t.Context())
	if err != nil || len(devices) != 2 {
		t.Fatalf("ListDevices() = %+v, %v, want 2 devices", devices, err)
	}
	for _, device := range devices {
		isThis := device.Fingerprint == l.fingerprintOf(t, l.joiner)
		if device.IsThis != isThis || device.IsRevoked || !fingerprint.MatchString(device.Fingerprint) {
			t.Errorf("device = %+v, want IsThis = %v and not revoked", device, isThis)
		}
		// The words added the device that made the account; the host added the joiner.
		if device.IsAddedWithWords == isThis {
			t.Errorf("device = %+v, want IsAddedWithWords = %v", device, !isThis)
		}
	}
}

func TestRevokeDevice_TheNewKeysReplaceTheRecordOnlyAfterTheServerAcceptedTheChain(t *testing.T) {
	t.Parallel()
	l := newLinkPair(t)
	before := l.host.readRecord(t).Wrapped.Bytes()
	if err := l.host.revoke().Execute(t.Context(), l.fingerprintOf(t, l.joiner)); err != nil {
		t.Fatalf("RevokeDevice() = %v", err)
	}
	pending, err := l.host.publish().Execute(t.Context(), publisherID)
	if err != nil || !pending.IsPending {
		t.Fatalf("GetChainPublish() = %+v, %v, want a pending chain", pending, err)
	}
	chain, err := identitylib.ParseChain(pending.Chain)
	if err != nil || chain.GetKeyHistory().Epoch() != 1 || len(chain.GetRoster().ListRevoked()) != 1 {
		t.Fatalf("pending chain: epoch = %d, revoked = %d, error = %v", chain.GetKeyHistory().Epoch(), len(chain.GetRoster().ListRevoked()), err)
	}
	if string(l.host.readRecord(t).Wrapped.Bytes()) != string(before) || l.host.readChain(t).GetKeyHistory().Epoch() != 0 {
		t.Error("the host kept the new keys or the new chain before the server accepted the chain")
	}
	if err := l.host.answered().Execute(t.Context(), true, nil); err != nil {
		t.Fatal(err)
	}
	if string(l.host.readRecord(t).Wrapped.Bytes()) == string(before) || l.host.readChain(t).GetKeyHistory().Epoch() != 1 {
		t.Error("the host did not keep the new keys and the new chain after the accept")
	}
}

func TestRevokeDevice_ListsTheDeviceAsRemovedByThisOneAndNextSealUsesNewEpoch(t *testing.T) {
	t.Parallel()
	l := newLinkPair(t)
	phone := l.fingerprintOf(t, l.joiner)
	if err := l.host.revoke().Execute(t.Context(), phone); err != nil {
		t.Fatal(err)
	}
	l.relay.settle(t, l.host, l.joiner)

	devices, err := l.host.devices().Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 2 || !devices[0].IsThis || devices[0].IsRevoked || !devices[0].RemovedAt.IsZero() {
		t.Fatalf("devices = %+v, want this device first and active", devices)
	}
	if removed := devices[1]; removed.Fingerprint != phone || !removed.IsRevoked || removed.RemovedBy != "Laptop" || removed.RemovedAt.IsZero() {
		t.Errorf("removed device = %+v, want the phone removed by the laptop with the time of the revoke", removed)
	}
	sealed, err := l.host.seal().Execute(t.Context(), "md.numen.sync", []byte("c"), []byte("milk"))
	if err != nil || binary.BigEndian.Uint32(sealed[1:5]) != 1 {
		t.Errorf("SealData() = %x, %v, want a seal of epoch 1", sealed, err)
	}
	shown, err := l.host.get().Execute(t.Context())
	if err != nil || shown.KeyEpoch != 1 || shown.IsRevoked {
		t.Errorf("identity = %+v, %v, want epoch 1 and not revoked", shown, err)
	}
}

func TestRevokeDevice_RefusesThisDeviceAndAnUnknownDevice(t *testing.T) {
	t.Parallel()
	l := newLinkPair(t)
	if err := l.host.revoke().Execute(t.Context(), l.fingerprintOf(t, l.host)); !errors.Is(err, identitydomain.ErrOwnDevice) {
		t.Errorf("this device: error = %v, want ErrOwnDevice", err)
	}
	if err := l.host.revoke().Execute(t.Context(), "0000 0000 0000 0000 0000 0000 0000 0000"); !errors.Is(err, identitydomain.ErrUnknownDevice) {
		t.Errorf("an unknown device: error = %v, want ErrUnknownDevice", err)
	}
	if pending, err := l.host.publish().Execute(t.Context(), publisherID); err != nil || pending.IsPending {
		t.Errorf("a refused revoke left %+v pending: %v", pending, err)
	}
}

func TestRevokeDevice_RefusesToLeaveTheAccountWithoutADevice(t *testing.T) {
	t.Parallel()
	device := newLinkDevice("Laptop", newClock())
	device.createAccount(t)
	shown, err := device.get().Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := device.revoke().Execute(t.Context(), shown.DeviceFingerprint); !errors.Is(err, identitydomain.ErrLastDevice) {
		t.Errorf("error = %v, want ErrLastDevice", err)
	}
}

func TestChainPublished_RevokeAbortsWhenRevokedDeviceAddedDeviceMeanwhile(t *testing.T) {
	t.Parallel()
	l := newLinkPair(t)
	l.relay.staleOnce = func(head identitylib.Chain) identitylib.Chain {
		next, err := head.AppendDevice(l.joiner.readRecord(t).Device, newDeviceKey(t).Public(), "Stolen", getNow().Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		return next
	}
	if err := l.host.revoke().Execute(t.Context(), l.fingerprintOf(t, l.joiner)); err != nil {
		t.Fatal(err)
	}
	l.relay.settle(t, l.host, l.joiner)

	if len(l.relay.published) != 1 || !errors.Is(l.relay.published[0], identitydomain.ErrRevokeRaced) {
		t.Fatalf("answers to the courier = %v, want one ErrRevokeRaced", l.relay.published)
	}
	devices, err := l.host.devices().Execute(t.Context())
	if err != nil || len(devices) != 3 {
		t.Errorf("devices = %+v, %v, want the list of the new head with 3 devices", devices, err)
	}
	for _, device := range devices {
		if device.IsRevoked {
			t.Errorf("%+v is revoked: the revoke was aborted", device)
		}
	}
	if pending, err := l.host.publish().Execute(t.Context(), publisherID); err != nil || pending.IsPending {
		t.Errorf("an aborted revoke is still pending: %+v, %v", pending, err)
	}
}

func TestChainPublished_RevokeRebuildsOnNewHeadWhenAnotherDeviceAppended(t *testing.T) {
	t.Parallel()
	l := newLinkPair(t)
	l.relay.staleOnce = func(head identitylib.Chain) identitylib.Chain {
		next, err := head.AppendDevice(l.host.readRecord(t).Device, newDeviceKey(t).Public(), "Tablet", getNow().Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		return next
	}
	if err := l.host.revoke().Execute(t.Context(), l.fingerprintOf(t, l.joiner)); err != nil {
		t.Fatal(err)
	}
	l.relay.settle(t, l.host, l.joiner)
	if l.relay.head.GetKeyHistory().Epoch() != 1 || len(l.relay.head.GetRoster().ListActive()) != 2 || len(l.relay.head.GetRoster().ListRevoked()) != 1 {
		t.Errorf("server head: epoch %d, %d active, %d revoked, want epoch 1, the host and the tablet active, the phone revoked",
			l.relay.head.GetKeyHistory().Epoch(), len(l.relay.head.GetRoster().ListActive()), len(l.relay.head.GetRoster().ListRevoked()))
	}
}

func TestAdoptChain_ARevokedDeviceLearnsItWasRevokedAndKeepsItsRecord(t *testing.T) {
	t.Parallel()
	l := newLinkPair(t)
	if err := l.host.revoke().Execute(t.Context(), l.fingerprintOf(t, l.joiner)); err != nil {
		t.Fatal(err)
	}
	l.relay.settle(t, l.host, l.joiner)
	before := l.joiner.readRecord(t).Bytes()

	if err := l.joiner.adopt().Execute(t.Context(), l.relay.head.Bytes()); err != nil {
		t.Fatalf("AdoptChain() = %v", err)
	}
	shown, err := l.joiner.get().Execute(t.Context())
	if err != nil || !shown.IsRevoked {
		t.Errorf("identity = %+v, %v, want revoked", shown, err)
	}
	if string(l.joiner.readRecord(t).Bytes()) != string(before) {
		t.Error("the revoked device lost or changed its record")
	}
	if err := l.joiner.adopt().Execute(t.Context(), l.relay.head.Bytes()); err != nil {
		t.Errorf("the second AdoptChain() = %v, want it idempotent", err)
	}
	public, err := l.joiner.public().Execute(t.Context())
	if err != nil || !public.IsRevoked || public.ChainLength != l.relay.head.Len() {
		t.Errorf("public identity = %+v, %v, want revoked over the head", public, err)
	}
}

func TestAdoptChain_RemainingDeviceAdoptsNewKeysOfEpoch(t *testing.T) {
	t.Parallel()
	l := newLinkPair(t)
	if err := l.host.revoke().Execute(t.Context(), l.fingerprintOf(t, l.joiner)); err != nil {
		t.Fatal(err)
	}
	l.relay.settle(t, l.host, l.joiner)
	other := newLinkDevice("Desktop", l.clock)
	other.createAccount(t)
	if err := l.host.adopt().Execute(t.Context(), l.relay.head.Bytes()); err != nil {
		t.Fatalf("AdoptChain() = %v", err)
	}
	if err := l.host.adopt().Execute(t.Context(), other.readChain(t).Bytes()); !errors.Is(err, identitylib.ErrNotExtension) {
		t.Errorf("a chain of another account: error = %v, want ErrNotExtension", err)
	}
	public, err := l.host.public().Execute(t.Context())
	if err != nil || public.KeyEpoch != 1 || public.ChainLength != l.relay.head.Len() || public.IsRevoked {
		t.Errorf("public identity = %+v, %v, want epoch 1 over the head, not revoked", public, err)
	}
}

func TestAdoptChain_RefusesBytesThatAreNotAChain(t *testing.T) {
	t.Parallel()
	l := newLinkPair(t)
	if err := l.host.adopt().Execute(t.Context(), []byte("not a chain")); !errors.Is(err, identitylib.ErrMalformed) {
		t.Errorf("error = %v, want ErrMalformed", err)
	}
}

func TestRevokeDevice_KeepsTheDeviceListedAsPendingUntilTheServerTookTheRevoke(t *testing.T) {
	t.Parallel()
	l := newLinkPair(t)
	phone := l.fingerprintOf(t, l.joiner)
	if err := l.host.revoke().Execute(t.Context(), phone); err != nil {
		t.Fatal(err)
	}
	devices, err := l.host.devices().Execute(t.Context())
	if err != nil || len(devices) != 2 || devices[1].Fingerprint != phone || devices[1].Removal != identitydomain.RemovalPending {
		t.Errorf("devices = %+v, %v, want the phone listed as pending removal while the revoke waits for the server", devices, err)
	}
}
