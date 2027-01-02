package identity_test

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
)

type takeover struct {
	team
	attacker identity.DeviceKey
	stolen   identity.Chain
	recovery identity.Chain
	fresh    identity.AccountKeys
}

func newTakeover(t *testing.T) takeover {
	t.Helper()
	m := newTeam(t)
	attacker := newDeviceOf(t)
	chain, err := appended(m.chain, m.first, attacker.Public(), "Attacker", epoch().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	stolen, _, err := chain.RevokeDevice(m.first, m.firstKeys, m.second.Public().Sign, nil, rand.Reader, epoch().Add(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	recovery, fresh, err := m.chain.RevokeDevice(m.recovery, m.keys, m.first.Public().Sign, nil, rand.Reader, epoch().Add(3*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	return takeover{team: m, attacker: attacker, stolen: stolen, recovery: recovery, fresh: fresh}
}

func TestAdopt_TheEntrySignedByTheRecoveryKeyWinsAtAFork(t *testing.T) {
	t.Parallel()
	x := newTakeover(t)
	state, err := identity.NewState(x.secondRecord(t), x.chain)
	if err != nil {
		t.Fatal(err)
	}
	state, err = state.Adopt(x.stolen)
	if err != nil || state.Status != identity.StatusRevoked {
		t.Fatalf("after the stolen device cut it out: status = %v, error = %v, want revoked", state.Status, err)
	}

	next, err := state.Adopt(x.recovery)

	if err != nil || next.Status != identity.StatusActive {
		t.Fatalf("Adopt() = %v, status %v, want the device active again", err, next.Status)
	}
	keys, err := next.OpenAccountKeys()
	if err != nil || keys.BoxPublicKey() != x.fresh.BoxPublicKey() {
		t.Errorf("the device does not hold the keys of the recovery chain: %v", err)
	}
	if next.Chain.GetRoster().IsActive(x.attacker.Public().Sign) || next.Chain.GetRoster().IsKnown(x.attacker.Public().Sign) || next.Chain.GetRoster().IsActive(x.first.Public().Sign) {
		t.Error("the chain still lists a device of the voided entries or the stolen device")
	}
}

func TestAdopt_ADeviceEntryDoesNotReplaceTheRecoveryEntryAtAFork(t *testing.T) {
	t.Parallel()
	x := newTakeover(t)
	state, err := identity.NewState(x.secondRecord(t), x.chain)
	if err != nil {
		t.Fatal(err)
	}
	state, err = state.Adopt(x.recovery)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := state.Adopt(x.stolen); !errors.Is(err, identity.ErrNotExtension) {
		t.Errorf("Adopt() = %v, want ErrNotExtension", err)
	}
}

func TestIsPreferredOver_LowerHashWinsBetweenRecoveryEntries(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	one, err := appended(m.chain, m.recovery, newDeviceOf(t).Public(), "Tablet", epoch().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	two, err := appended(m.chain, m.recovery, newDeviceOf(t).Public(), "Desktop", epoch().Add(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	first := sha256.Sum256(split(t, one.Bytes())[m.chain.Len()])
	second := sha256.Sum256(split(t, two.Bytes())[m.chain.Len()])
	if one.IsPreferredOver(two) != (bytes.Compare(first[:], second[:]) < 0) ||
		two.IsPreferredOver(one) != (bytes.Compare(second[:], first[:]) < 0) {
		t.Error("the recovery fork with the lower entry hash must win")
	}
	if one.IsPreferredOver(one) || one.IsPreferredOver(m.chain) || m.chain.IsPreferredOver(one) {
		t.Error("a chain and its prefix have no fork")
	}
}

func TestIsPreferredOverRequiresTheSameGenesis(t *testing.T) {
	t.Parallel()
	first, second := newChain(t), newChain(t)
	if first.chain.IsPreferredOver(second.chain) || second.chain.IsPreferredOver(first.chain) {
		t.Error("chains with distinct genesis entries have no common fork")
	}
}

func TestPreferenceAtTheFirstDeviceAddition(t *testing.T) {
	t.Parallel()
	a := newChain(t)
	one := mustAppend(t, a.chain, a.recovery, newDevice(t).Public(), "Laptop", epoch())
	two := mustAppend(t, a.chain, a.recovery, newDevice(t).Public(), "Phone", epoch())
	if one.IsPreferredOver(two) == two.IsPreferredOver(one) {
		t.Error("exactly one branch must have priority at the first device addition")
	}
}

func TestDeviceBranchesHaveNoPriorityOverEachOther(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	one := mustAppend(t, m.chain, m.first, newDevice(t).Public(), "Laptop", epoch())
	two := mustAppend(t, m.chain, m.second, newDevice(t).Public(), "Phone", epoch())
	if one.IsPreferredOver(two) || two.IsPreferredOver(one) {
		t.Error("neither device branch has priority")
	}
}

func TestAdoptPreservesTheCurrentStateWhenThePreferredChainLacksTheNewEpoch(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	original, err := identity.NewState(m.firstRecord(t), m.chain)
	if err != nil {
		t.Fatal(err)
	}
	revoked, _ := m.revokeSecond(t)
	current, err := original.Adopt(revoked)
	if err != nil {
		t.Fatal(err)
	}
	preferred, err := appended(m.chain, m.recovery, newDeviceOf(t).Public(), "Tablet", epoch().Add(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	next, err := current.Adopt(preferred)
	if !errors.Is(err, identity.ErrUnwrap) || next.Status != 0 || next.Chain.Len() != 0 {
		t.Fatalf("Adopt() = %v, want ErrUnwrap and no new state", err)
	}
	if current.Status != identity.StatusActive || current.KeyEpoch() != 1 || current.Chain.Len() != revoked.Len() {
		t.Error("the failed adoption changed the current state")
	}
}

func TestAdopt_ForkWithoutDeviceRejected(t *testing.T) {
	t.Parallel()
	x := newTakeover(t)
	chain, err := appended(x.chain, x.first, x.attacker.Public(), "Attacker", epoch().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	wrapped, err := x.keys.WrapForDevice(x.attacker.Public())
	if err != nil {
		t.Fatal(err)
	}
	state, err := identity.NewState(identity.Record{Device: x.attacker, Wrapped: wrapped}, chain)
	if err != nil {
		t.Fatal(err)
	}

	next, err := state.Adopt(x.recovery)
	if !errors.Is(err, identity.ErrDeviceVoided) || !errors.Is(err, identity.ErrMalformed) {
		t.Errorf("Adopt() = %v, want ErrDeviceVoided with its cause", err)
	}
	if next.Status != 0 || next.Chain.Len() != 0 {
		t.Error("a device missing from the preferred chain received a state")
	}
}
