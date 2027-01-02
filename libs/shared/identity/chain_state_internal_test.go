package identity

import (
	"errors"
	"testing"
	"time"
)

func TestForkIndexForEqualChainsAndPrefixes(t *testing.T) {
	t.Parallel()
	chain := Chain{entries: entryLog{
		{Kind: KindGenesis, Genesis: &Genesis{}},
		{Kind: KindAddDevice, AddDevice: &AddDevice{Name: "Phone"}},
	}}
	prefix := Chain{entries: chain.entries[:1]}
	var empty Chain
	for _, pair := range [][2]Chain{{chain, chain}, {chain, prefix}, {prefix, chain}, {empty, empty}} {
		if index := pair[0].getForkIndex(pair[1]); index != -1 {
			t.Errorf("fork index for lengths %d and %d = %d, want -1", pair[0].Len(), pair[1].Len(), index)
		}
	}
}

func TestEmptyChainHasNoRootOrDevices(t *testing.T) {
	t.Parallel()
	for _, chain := range []Chain{{}, {entries: entryLog{{Kind: KindGenesis}}}} {
		if root := chain.Root(); root.Sign != nil || root.Box != [32]byte{} {
			t.Error("a missing genesis has no root")
		}
		if roster := chain.GetRoster(); len(roster.ListActive()) != 0 || len(roster.ListRevoked()) != 0 {
			t.Error("a missing genesis has no devices")
		}
	}
}

func TestNewChainReportsInvalidRecoveryKey(t *testing.T) {
	t.Parallel()
	chain, err := NewChain(RecoveryKey{}, AccountKeys{}, time.Time{})
	if err == nil || chain.Len() != 0 {
		t.Errorf("NewChain = %d entries, %v, want a recovery key error", chain.Len(), err)
	}
}

func TestUnknownDeviceHasNoStatus(t *testing.T) {
	t.Parallel()
	status, err := getStatus(Chain{}.GetRoster(), DeviceKey{})
	if status != 0 || !errors.Is(err, ErrMalformed) {
		t.Errorf("status = %d, error = %v, want zero and ErrMalformed", status, err)
	}
}

func TestRosterIgnoresUnrelatedEntryData(t *testing.T) {
	t.Parallel()
	chain := Chain{entries: entryLog{
		{Kind: KindGenesis, Genesis: &Genesis{}},
		{Kind: KindAddDevice, AddDevice: &AddDevice{Device: DevicePublicKey{Sign: []byte{2}}}},
		{Kind: KindRotateKeys, Revoke: &Revoke{Epoch: 1}, AddDevice: &AddDevice{Device: DevicePublicKey{Sign: []byte{1}}}},
	}}
	roster := chain.GetRoster()
	if len(roster.ListActive()) != 1 || len(roster.ListDeviceAdditions()) != 0 || roster.IsAddedByRestore([]byte{1}) {
		t.Error("the rotation added a device")
	}
	if _, ok := roster.GetBoundaries(nil); ok {
		t.Error("the rotation recorded a revocation")
	}
}

func TestRosterIgnoresMissingEntryData(t *testing.T) {
	t.Parallel()
	chain := Chain{entries: entryLog{
		{Kind: KindGenesis, Genesis: &Genesis{}},
		{Kind: KindAddDevice, Signer: []byte{1}},
		{Kind: KindRevokeDevice},
		{Kind: KindRotateKeys},
	}}
	roster := chain.GetRoster()
	if len(roster.ListActive()) != 0 || len(roster.ListRevoked()) != 0 || len(roster.ListDeviceAdditions()) != 0 {
		t.Error("entries without payloads changed the roster")
	}
	if roster.IsAddedByRestore(nil) || roster.IsKnown(nil) {
		t.Error("an entry without a payload added a device")
	}
	if _, ok := roster.GetBoundaries(nil); ok {
		t.Error("an entry without a payload recorded a boundary")
	}
}

func TestRosterIgnoresRemovalOfAnUnknownDevice(t *testing.T) {
	t.Parallel()
	chain := Chain{entries: entryLog{
		{Kind: KindGenesis, Genesis: &Genesis{}},
		{Kind: KindRevokeDevice, Revoke: &Revoke{Device: []byte{1}, Epoch: 1}},
	}}
	roster := chain.GetRoster()
	if len(roster.ListRevoked()) != 0 || roster.IsKnown([]byte{1}) {
		t.Error("the roster listed an unknown device")
	}
	if _, ok := roster.GetBoundaries([]byte{1}); !ok {
		t.Error("the first revocation is missing from the log")
	}
}
