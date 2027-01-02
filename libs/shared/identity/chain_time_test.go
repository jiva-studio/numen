package identity_test

import (
	"bytes"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
)

func TestDeviceHistoryPreservesNamesAndMonotonicTimesAfterReload(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	const name = "Планшет 📱"
	chain, err := appended(m.chain, m.first, newDeviceOf(t).Public(), name, epoch().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := identity.ParseChain(chain.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	devices := reloaded.GetRoster().ListActive()
	if len(devices) != 3 || devices[2].Name != name || devices[2].AddedAt != epoch().Add(time.Minute) {
		t.Fatalf("reloaded devices: %+v", devices)
	}
	additions := reloaded.GetRoster().ListDeviceAdditions()
	if len(additions) != 2 || additions[1].At != devices[2].AddedAt || !bytes.Equal(additions[1].Device, devices[2].Public.Sign) {
		t.Fatalf("reloaded additions: %+v", additions)
	}
}

func TestChainVerifyAt_RejectsAnEntryFarAfterTheClockOfTheAdopter(t *testing.T) {
	t.Parallel()
	a := newChain(t)
	device := newDevice(t)
	chain, err := a.chain.AppendDevice(a.recovery, device.Public(), "Phone", epoch().Add(identity.MaxClockSkew+time.Hour))
	if err != nil {
		t.Fatal(err)
	}

	if err := chain.VerifyAt(epoch()); !errors.Is(err, identity.ErrEntryTime) {
		t.Errorf("VerifyAt() error = %v, want ErrEntryTime", err)
	}
	if err := chain.VerifyAt(epoch().Add(identity.MaxClockSkew + time.Hour)); err != nil {
		t.Errorf("VerifyAt() at the time of the entry error = %v, want none", err)
	}
}

func TestChainVerifyAt_AcceptsAnEntryWithinTheSkew(t *testing.T) {
	t.Parallel()
	a := newChain(t)
	device := newDevice(t)
	for _, skew := range []time.Duration{identity.MaxClockSkew - time.Minute, 24 * time.Hour} {
		chain := mustAppend(t, a.chain, a.recovery, device.Public(), "Phone", epoch().Add(skew))
		if err := chain.VerifyAt(epoch()); err != nil {
			t.Errorf("VerifyAt() with skew %v: error = %v, want none", skew, err)
		}
		if err := chain.VerifyAt(epoch().Add(skew - 24*time.Hour - time.Second)); !errors.Is(err, identity.ErrEntryTime) {
			t.Errorf("one second beyond the limit: error = %v, want ErrEntryTime", err)
		}
	}
}

func TestParseChainPreservesTheExactTimeOfEachDeviceAddition(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	parsed, err := identity.ParseChain(m.chain.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	active := parsed.GetRoster().ListActive()
	want := []time.Time{epoch(), epoch().Add(time.Minute)}
	if len(active) != len(want) {
		t.Fatalf("active devices = %d, want %d", len(active), len(want))
	}
	for i, device := range active {
		if device.AddedAt != want[i] {
			t.Errorf("%s added at %s, want %s", device.Name, device.AddedAt.Format(time.RFC3339Nano), want[i].Format(time.RFC3339Nano))
		}
	}
}

func TestRosterDistinguishesFirstDeviceRestoreAndPairing(t *testing.T) {
	t.Parallel()
	a := newChain(t)
	first, restored, paired := newDevice(t), newDevice(t), newDevice(t)
	chain, err := appended(a.chain, a.recovery, first.Public(), "Laptop", epoch())
	if err != nil {
		t.Fatal(err)
	}
	chain, err = appended(chain, a.recovery, restored.Public(), "Phone", epoch().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	chain, err = appended(chain, restored, paired.Public(), "Tablet", epoch().Add(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	roster := chain.GetRoster()
	if roster.IsAddedByRestore(first.Public().Sign) || !roster.IsAddedByRestore(restored.Public().Sign) ||
		roster.IsAddedByRestore(paired.Public().Sign) || roster.IsAddedByRestore(newDevice(t).Public().Sign) {
		t.Fatal("only the phone was added by a restore")
	}
	additions := roster.ListDeviceAdditions()
	if len(additions) != 1 || !bytes.Equal(additions[0].By, restored.Public().Sign) ||
		!bytes.Equal(additions[0].Device, paired.Public().Sign) {
		t.Fatalf("device additions: %v", additions)
	}
}

func TestRosterTracksRevocationsAcrossRotations(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	revoked, keys := m.revokeSecond(t)
	rotated, _, err := revoked.RotateKeys(m.recovery, keys, rand.Reader, epoch().Add(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := rotated.Verify(); err != nil {
		t.Fatal(err)
	}
	roster := rotated.GetRoster()
	since := roster.GetRevokedSince(m.chain)
	if len(since) != 1 || !bytes.Equal(since[0], m.second.Public().Sign) {
		t.Fatalf("revocations since pairing: %v", since)
	}
	if len(roster.GetRevokedSince(revoked)) != 0 || len(roster.GetRevokedSince(rotated)) != 0 {
		t.Fatal("rotation introduced a revocation")
	}
	if len(roster.ListDeviceAdditions()) != 1 || !roster.IsKnown(m.second.Public().Sign) ||
		roster.IsActive(m.second.Public().Sign) || !roster.IsActive(m.first.Public().Sign) {
		t.Fatal("rotation changed the roster")
	}
}

func TestListDeviceAdditions_ListsOnlyAdditionsSignedByADevice(t *testing.T) {
	t.Parallel()
	a := newChain(t)
	first, second := newDevice(t), newDevice(t)
	chain, err := a.chain.AppendDevice(a.recovery, first.Public(), "Laptop", epoch())
	if err != nil {
		t.Fatal(err)
	}
	chain, err = chain.AppendDevice(first, second.Public(), "Phone", epoch().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}

	got := chain.GetRoster().ListDeviceAdditions()

	if len(got) != 1 || string(got[0].By) != string(first.Public().Sign) || string(got[0].Device) != string(second.Public().Sign) || !got[0].At.Equal(epoch().Add(time.Hour)) {
		t.Errorf("additions = %+v, want the one the Laptop signed", got)
	}
}
