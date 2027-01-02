package identity_test

import (
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
)

func (m team) firstRecord(tb testing.TB) identity.Record {
	tb.Helper()
	wrapped, err := m.keys.WrapForDevice(m.first.Public())
	if err != nil {
		tb.Fatal(err)
	}
	return identity.Record{Device: m.first, Wrapped: wrapped}
}

func (m team) secondRecord(tb testing.TB) identity.Record {
	tb.Helper()
	wrapped, err := m.keys.WrapForDevice(m.second.Public())
	if err != nil {
		tb.Fatal(err)
	}
	return identity.Record{Device: m.second, Wrapped: wrapped}
}

func TestNewState_JoinsTheRecordToItsChain(t *testing.T) {
	t.Parallel()
	if identity.StatusActive != 1 || identity.StatusRevoked != 2 {
		t.Errorf("status values = %d, %d, want 1, 2", identity.StatusActive, identity.StatusRevoked)
	}
	m := newTeam(t)
	state, err := identity.NewState(m.firstRecord(t), m.chain)
	if err != nil {
		t.Fatalf("NewState() = %v", err)
	}
	if state.Status != identity.StatusActive || state.Chain.Len() != m.chain.Len() {
		t.Errorf("status = %v, chain length = %d, want an active state over the chain", state.Status, state.Chain.Len())
	}
}

func TestNewStateReportsTheErrorOfAnEmptyChain(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	var empty identity.Chain
	state, err := identity.NewState(m.firstRecord(t), empty)
	if !errors.Is(err, identity.ErrMalformed) || err.Error() != empty.Verify().Error() {
		t.Errorf("NewState() = %v, want the error of the empty chain", err)
	}
	if state.Status == identity.StatusActive || state.Status == identity.StatusRevoked || state.Chain.Len() != 0 {
		t.Error("a failed join returned a device state")
	}
}

func TestAdoptDistinguishesUnknownDeviceFromFork(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	state := identity.State{Chain: m.chain, Record: identity.Record{Device: newDevice(t)}}
	_, err := state.Adopt(m.chain)
	if !errors.Is(err, identity.ErrMalformed) || errors.Is(err, identity.ErrDeviceVoided) {
		t.Errorf("Adopt() = %v, want an unknown device error on the same chain", err)
	}
}

func TestNewState_RefusesADeviceThatIsNotInTheChain(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	stranger := newDeviceOf(t)
	wrapped, err := m.keys.WrapForDevice(stranger.Public())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := identity.NewState(identity.Record{Device: stranger, Wrapped: wrapped}, m.chain); !errors.Is(err, identity.ErrMalformed) {
		t.Errorf("error = %v, want ErrMalformed", err)
	}
}

func TestNewState_RefusesWrappedKeysOfAnotherAccount(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	wrapped, err := newAccount(t).WrapForDevice(m.first.Public())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := identity.NewState(identity.Record{Device: m.first, Wrapped: wrapped}, m.chain); !errors.Is(err, identity.ErrMalformed) {
		t.Errorf("error = %v, want ErrMalformed", err)
	}
}

func TestNewStatePreservesTheCauseOfAnUnreadableRecord(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	record := m.firstRecord(t)
	record.Wrapped = m.secondRecord(t).Wrapped
	state, err := identity.NewState(record, m.chain)
	if !errors.Is(err, identity.ErrMalformed) || !errors.Is(err, identity.ErrUnwrap) || state.Chain.Len() != 0 {
		t.Errorf("NewState() = %v, chain length %d, want ErrMalformed with ErrUnwrap and an empty chain", err, state.Chain.Len())
	}
	if _, err := (identity.State{Record: record, Chain: m.chain}).OpenAccountKeys(); !errors.Is(err, identity.ErrUnwrap) {
		t.Errorf("OpenAccountKeys() = %v, want ErrUnwrap", err)
	}
}

func TestNewState_AcceptsWrappedKeysOfAnEarlierEpoch(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	chain, _ := m.revokeSecond(t)
	state, err := identity.NewState(m.firstRecord(t), chain)
	if err != nil || state.Status != identity.StatusActive {
		t.Errorf("status = %v, error = %v, want active", state.Status, err)
	}
}

func TestNewState_ReportsARevokedDeviceAsRevoked(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	chain, _ := m.revokeSecond(t)
	state, err := identity.NewState(m.secondRecord(t), chain)
	if err != nil || state.Status != identity.StatusRevoked {
		t.Errorf("status = %v, error = %v, want revoked", state.Status, err)
	}
}

func TestAdopt_AdoptsNewKeysOfLongerChain(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	state, err := identity.NewState(m.firstRecord(t), m.chain)
	if err != nil {
		t.Fatal(err)
	}
	chain, keys := m.revokeSecond(t)
	next, err := state.Adopt(chain)
	if err != nil {
		t.Fatalf("Adopt() = %v", err)
	}
	opened, err := next.Record.Device.UnwrapAccountKeys(next.Record.Wrapped)
	if err != nil || opened.BoxPublicKey() != keys.BoxPublicKey() {
		t.Errorf("the record does not hold the keys of the new epoch: %v", err)
	}
	if next.Status != identity.StatusActive || next.Chain.GetKeyHistory().Epoch() != 1 {
		t.Errorf("state = %+v, want active at epoch 1", next)
	}
}

func TestAdopt_KeepsTheKeysWhenTheEpochDidNotGrow(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	state, err := identity.NewState(m.firstRecord(t), m.chain)
	if err != nil {
		t.Fatal(err)
	}
	longer, err := appended(m.chain, m.first, newDeviceOf(t).Public(), "Tablet", epoch().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	next, err := state.Adopt(longer)
	if err != nil || string(next.Record.Wrapped.Bytes()) != string(state.Record.Wrapped.Bytes()) || next.Chain.Len() != longer.Len() {
		t.Errorf("Adopt() = %+v, %v, want the same wrapped keys over the longer chain", next, err)
	}
}

func TestAdoptAtAcceptsTheNewEntryAtTheClockLimit(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	state, err := identity.NewState(m.firstRecord(t), m.chain)
	if err != nil {
		t.Fatal(err)
	}
	at := epoch().Add(identity.MaxClockSkew + time.Hour)
	extended, err := appended(m.chain, m.first, newDeviceOf(t).Public(), "Tablet", at)
	if err != nil {
		t.Fatal(err)
	}
	rejected, err := state.AdoptAt(extended, epoch())
	if !errors.Is(err, identity.ErrEntryTime) || rejected.Status != 0 || rejected.Chain.Len() != 0 {
		t.Fatalf("AdoptAt() = %v, want ErrEntryTime and no new state", err)
	}
	if state.Chain.Len() != m.chain.Len() || state.Status != identity.StatusActive {
		t.Fatal("the rejected entry changed the current state")
	}
	next, err := state.AdoptAt(extended, at.Add(-identity.MaxClockSkew))
	if err != nil || next.Status != identity.StatusActive || next.Chain.Len() != extended.Len() {
		t.Errorf("AdoptAt() at the clock limit = %v, want the extended chain", err)
	}
}

func TestAdoptReportsTheErrorOfAnEmptyChain(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	state, err := identity.NewState(m.firstRecord(t), m.chain)
	if err != nil {
		t.Fatal(err)
	}
	next, err := state.Adopt(identity.Chain{})
	if !errors.Is(err, identity.ErrMalformed) || next.Status != 0 || next.Chain.Len() != 0 {
		t.Errorf("Adopt() = %v, want ErrMalformed and no new state", err)
	}
}

func TestAdopt_MarksTheDeviceRevokedWhenTheChainRevokesIt(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	state, err := identity.NewState(m.secondRecord(t), m.chain)
	if err != nil {
		t.Fatal(err)
	}
	chain, _ := m.revokeSecond(t)
	next, err := state.Adopt(chain)
	if err != nil || next.Status != identity.StatusRevoked {
		t.Errorf("status = %v, error = %v, want revoked", next.Status, err)
	}
	if string(next.Record.Wrapped.Bytes()) != string(state.Record.Wrapped.Bytes()) {
		t.Error("a revoked device got other keys")
	}
	extended, err := appended(chain, m.first, newDeviceOf(t).Public(), "Tablet", epoch().Add(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	later, err := next.Adopt(extended)
	if err != nil || later.Status != identity.StatusRevoked || later.Chain.Len() != extended.Len() {
		t.Fatalf("Adopt() after adding another device = %v, want the revoked state over the longer chain", err)
	}
	if later.KeyEpoch() != state.KeyEpoch() || string(later.Record.Bytes()) != string(state.Record.Bytes()) {
		t.Error("the later addition changed the revoked device's record or epoch")
	}
}

func TestAdopt_RefusesAChainThatForksFromTheOneOfTheState(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	state, err := identity.NewState(m.firstRecord(t), m.chain)
	if err != nil {
		t.Fatal(err)
	}
	fork, err := appended(m.chain, m.first, newDeviceOf(t).Public(), "Tablet", epoch().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	state, err = state.Adopt(fork)
	if err != nil {
		t.Fatal(err)
	}
	other, err := appended(m.chain, m.first, newDeviceOf(t).Public(), "Desktop", epoch().Add(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := state.Adopt(other); !errors.Is(err, identity.ErrNotExtension) {
		t.Errorf("error = %v, want ErrNotExtension", err)
	}
	if _, err := state.Adopt(m.chain); !errors.Is(err, identity.ErrNotExtension) {
		t.Errorf("a shorter chain: error = %v, want ErrNotExtension", err)
	}
}

func TestAdopt_IsIdempotent(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	state, err := identity.NewState(m.firstRecord(t), m.chain)
	if err != nil {
		t.Fatal(err)
	}
	chain, _, err := m.chain.RevokeDevice(m.first, m.firstKeys, m.second.Public().Sign, nil, rand.Reader, epoch().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	once, err := state.Adopt(chain)
	if err != nil {
		t.Fatal(err)
	}
	twice, err := once.Adopt(chain)
	if err != nil || string(twice.Record.Bytes()) != string(once.Record.Bytes()) {
		t.Errorf("adopting the same chain again: %v", err)
	}
}

func TestKeyEpoch_IsTheChainEpochForAnActiveDeviceAndTheLastGivenEpochForARevokedOne(t *testing.T) {
	t.Parallel()
	m := newTeam(t)
	revoked, keys := m.revokeSecond(t)
	rotated, _, err := revoked.RotateKeys(m.recovery, keys, rand.Reader, epoch().Add(2*time.Hour))
	if err != nil {
		t.Fatalf("RotateKeys() = %v", err)
	}
	laptop, err := identity.NewState(m.firstRecord(t), rotated)
	if err != nil {
		t.Fatal(err)
	}
	phone, err := identity.NewState(m.secondRecord(t), rotated)
	if err != nil {
		t.Fatal(err)
	}

	if got := laptop.KeyEpoch(); got != 2 {
		t.Errorf("KeyEpoch() of the active laptop = %d, want 2", got)
	}
	if got := phone.KeyEpoch(); got != 0 {
		t.Errorf("KeyEpoch() of the revoked phone = %d, want 0", got)
	}
	opened, err := phone.OpenAccountKeys()
	if err != nil || opened.Epoch() != 0 || opened.BoxPublicKey() != m.keys.BoxPublicKey() {
		t.Errorf("revoked phone: epoch %d, error = %v, want the original account keys", opened.Epoch(), err)
	}
}
