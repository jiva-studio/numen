package identity_test

import (
	"bytes"
	"crypto/rand"
	"testing"
	"time"
)

func TestRosterSkipsRotationsBeforeARestore(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	rotated, _, err := m.chain.RotateKeys(m.recovery, m.keys, rand.Reader, epoch().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	device := newDevice(t)
	chain := mustAppend(t, rotated, m.recovery, device.Public(), "Desktop", epoch().Add(2*time.Hour))
	roster := chain.GetRoster()
	if !roster.IsAddedByRestore(device.Public().Sign) || len(roster.ListDeviceAdditions()) != 1 {
		t.Error("the rotation interrupted the device history")
	}
}

func TestRosterReportsRevocationsAfterEachDeviceSnapshot(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	tablet := newDevice(t)
	paired, err := appended(m.chain, m.first, tablet.Public(), "Tablet", epoch().Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	first, keys, err := paired.RevokeDevice(m.first, m.firstKeys, tablet.Public().Sign, nil, rand.Reader, epoch().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := first.RevokeDevice(m.first, keys, m.second.Public().Sign, nil, rand.Reader, epoch().Add(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	roster := second.GetRoster()
	if active := roster.ListActive(); len(active) != 1 || active[0].Name != "Laptop" {
		t.Fatalf("active devices = %+v, want the laptop", active)
	}
	if revoked := roster.ListRevoked(); len(revoked) != 2 || revoked[0].Name != "Tablet" || revoked[1].Name != "Phone" {
		t.Fatalf("revoked devices = %+v, want tablet then phone", revoked)
	}
	sincePairing := roster.GetRevokedSince(paired)
	if len(sincePairing) != 2 || !bytes.Equal(sincePairing[0], tablet.Public().Sign) || !bytes.Equal(sincePairing[1], m.second.Public().Sign) {
		t.Fatalf("revocations since pairing = %v, want both devices in order", sincePairing)
	}
	if sinceFirst := roster.GetRevokedSince(first); len(sinceFirst) != 1 || !bytes.Equal(sinceFirst[0], m.second.Public().Sign) {
		t.Fatalf("revocations since the first removal = %v, want the phone", sinceFirst)
	}
	if len(first.GetRoster().ListActive()) != 2 || len(paired.GetRoster().ListActive()) != 3 {
		t.Error("a later removal altered an earlier snapshot")
	}
	if !roster.IsKnown(tablet.Public().Sign) || !roster.IsKnown(m.second.Public().Sign) {
		t.Error("a removed device disappeared from the history")
	}
}

func TestRosterReportsPairingOrderAcrossARestore(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	restored, tablet := newDevice(t), newDevice(t)
	chain, err := appended(m.chain, m.recovery, restored.Public(), "Desktop", epoch().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	chain, err = appended(chain, restored, tablet.Public(), "Tablet", epoch().Add(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	roster := chain.GetRoster()
	additions := roster.ListDeviceAdditions()
	if len(additions) != 2 {
		t.Fatalf("device additions = %+v, want the phone and tablet", additions)
	}
	if !bytes.Equal(additions[0].By, m.first.Public().Sign) || !bytes.Equal(additions[0].Device, m.second.Public().Sign) ||
		!additions[0].At.Equal(epoch().Add(time.Minute)) {
		t.Errorf("first pairing = %+v, want the laptop and phone", additions[0])
	}
	if !bytes.Equal(additions[1].By, restored.Public().Sign) || !bytes.Equal(additions[1].Device, tablet.Public().Sign) ||
		!additions[1].At.Equal(epoch().Add(2*time.Hour)) {
		t.Errorf("second pairing = %+v, want the desktop and tablet", additions[1])
	}
	if !roster.IsAddedByRestore(restored.Public().Sign) || roster.IsAddedByRestore(tablet.Public().Sign) {
		t.Error("only the desktop was restored")
	}
}

func TestIsAddedByRestore_ReportsADeviceAddedByTheRecoveryKey(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	restored, unknown := newDevice(t), newDevice(t)
	chain, err := m.chain.AppendDevice(m.recovery, restored.Public(), "Desktop", epoch().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	roster := chain.GetRoster()

	for name, one := range map[string]struct {
		sign []byte
		want bool
	}{
		"the first device of the account":  {sign: m.first.Public().Sign, want: false},
		"a device another device linked":   {sign: m.second.Public().Sign, want: false},
		"a device the words added later":   {sign: restored.Public().Sign, want: true},
		"a device the chain does not list": {sign: unknown.Public().Sign, want: false},
	} {
		if got := roster.IsAddedByRestore(one.sign); got != one.want {
			t.Errorf("%s: IsAddedByRestore() = %v, want %v", name, got, one.want)
		}
	}
}
