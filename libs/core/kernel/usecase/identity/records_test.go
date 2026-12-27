package identity

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

type memKeyStore struct {
	keys     map[string]string
	getErr   error
	setErr   error
	setCalls int
}

func newMemKeyStore() *memKeyStore {
	return &memKeyStore{keys: map[string]string{}}
}

func (s *memKeyStore) GetKey(_ context.Context, name string) (string, error) {
	if s.getErr != nil {
		return "", s.getErr
	}
	v, ok := s.keys[name]
	if !ok {
		return "", plugindomain.ErrNoKey
	}
	return v, nil
}

func (s *memKeyStore) SetKey(_ context.Context, name, value string) error {
	s.setCalls++
	if s.setErr != nil {
		return s.setErr
	}
	s.keys[name] = value
	return nil
}

func (s *memKeyStore) DeleteKey(_ context.Context, name string) error {
	if _, ok := s.keys[name]; !ok {
		return plugindomain.ErrNoKey
	}
	delete(s.keys, name)
	return nil
}

type memChainStore struct {
	data       []byte
	writeErr   error
	writeCalls int
}

func (s *memChainStore) Read(_ context.Context) ([]byte, error) {
	if len(s.data) == 0 {
		return nil, identitydomain.ErrNoChain
	}
	return append([]byte(nil), s.data...), nil
}

func (s *memChainStore) Write(_ context.Context, chain []byte) error {
	s.writeCalls++
	if s.writeErr != nil {
		return s.writeErr
	}
	s.data = append([]byte(nil), chain...)
	return nil
}

func (s *memChainStore) Delete(_ context.Context) error {
	s.data = nil
	return nil
}

type staticDeviceName struct{ name string }

func (n staticDeviceName) GetInstanceName() string { return n.name }

func getTestTime() time.Time { return time.Date(2026, time.November, 22, 12, 0, 0, 0, time.UTC) }

func buildTestState(t *testing.T, name string) (identitylib.RecoveryKey, identitylib.State) {
	t.Helper()
	words, err := identitylib.ParseRecoveryWords(
		strings.Fields("legal winner thank year wave sausage worth useful legal winner thank yellow"),
	)
	if err != nil {
		t.Fatalf("ParseRecoveryWords: %v", err)
	}
	recovery, err := words.DeriveRecoveryKey()
	if err != nil {
		t.Fatalf("DeriveRecoveryKey: %v", err)
	}
	device, err := identitylib.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateDeviceKey: %v", err)
	}
	builder := stateBuilder{
		names:  staticDeviceName{name: name},
		clock:  testsupport.NewClockAt(getTestTime()),
		random: rand.Reader,
	}
	state, err := builder.buildNew(recovery, device)
	if err != nil {
		t.Fatalf("buildNew: %v", err)
	}
	return recovery, state
}

type recordsSetup struct {
	records  records
	keys     *memKeyStore
	chains   *memChainStore
	recovery identitylib.RecoveryKey
	state    identitylib.State
}

func newRecordsSetup(t *testing.T) recordsSetup {
	t.Helper()
	recovery, state := buildTestState(t, "Laptop")
	keys, chains := newMemKeyStore(), &memChainStore{}
	recs := records{keys: keys, chains: chains, clock: testsupport.NewClockAt(getTestTime())}
	if err := recs.writeNewState(t.Context(), state.Record, state.Chain); err != nil {
		t.Fatal(err)
	}
	return recordsSetup{records: recs, keys: keys, chains: chains, recovery: recovery, state: state}
}

func appendPhone(t *testing.T, state identitylib.State) identitylib.Chain {
	t.Helper()
	peer, err := identitylib.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	extended, err := state.Chain.AppendDevice(state.Record.Device, peer.Public(), "Phone", getTestTime().Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	return extended
}

func TestRecords_ReportARecordThatCannotBeRead(t *testing.T) {
	for name, stored := range map[string]string{
		"not base64":   "!!!not-base64!!!",
		"not a record": base64.RawURLEncoding.EncodeToString([]byte("garbage")),
	} {
		t.Run(name, func(t *testing.T) {
			s := newRecordsSetup(t)
			s.keys.keys[keyName] = stored
			if _, err := s.records.readRecord(t.Context()); !errors.Is(err, identitylib.ErrMalformed) {
				t.Errorf("readRecord = %v, want ErrMalformed", err)
			}
		})
	}
}

func TestRecords_ReportAKeyStoreThatCannotBeRead(t *testing.T) {
	s := newRecordsSetup(t)
	s.keys.getErr = errors.New("boom")
	if _, err := s.records.readRecord(t.Context()); !errors.Is(err, identitydomain.ErrKeyStore) {
		t.Errorf("readRecord = %v, want ErrKeyStore", err)
	}
	if err := s.records.checkAbsent(t.Context()); !errors.Is(err, identitydomain.ErrKeyStore) {
		t.Errorf("checkAbsent = %v, want ErrKeyStore", err)
	}
}

func TestRecords_ReportAChainThatCannotBeRead(t *testing.T) {
	s := newRecordsSetup(t)
	s.chains.data = []byte("not-a-chain")
	if _, err := s.records.readState(t.Context()); !errors.Is(err, identitydomain.ErrNoIdentity) || !errors.Is(err, identitylib.ErrMalformed) {
		t.Fatalf("readState = %v, want ErrNoIdentity and ErrMalformed", err)
	}
}

func TestRecords_ReportAWriteThatFails(t *testing.T) {
	s := newRecordsSetup(t)
	boom := errors.New("boom")
	s.chains.writeErr, s.keys.setErr = boom, boom
	if err := s.records.writeChain(t.Context(), s.state.Chain); !errors.Is(err, identitydomain.ErrKeyStore) {
		t.Errorf("writeChain = %v, want ErrKeyStore", err)
	}
	if err := s.records.writeRecord(t.Context(), s.state.Record); !errors.Is(err, identitydomain.ErrKeyStore) {
		t.Errorf("writeRecord = %v, want ErrKeyStore", err)
	}
}

func TestAdoptState_OfTheSameChainWritesNothing(t *testing.T) {
	s := newRecordsSetup(t)
	sets, writes := s.keys.setCalls, s.chains.writeCalls
	same, err := s.records.adoptState(t.Context(), s.state, s.state.Chain)
	if err != nil || !bytes.Equal(same.Chain.Bytes(), s.state.Chain.Bytes()) {
		t.Fatalf("adoptState = %v", err)
	}
	if s.keys.setCalls != sets || s.chains.writeCalls != writes {
		t.Errorf("adoptState wrote %d keys and %d chains", s.keys.setCalls-sets, s.chains.writeCalls-writes)
	}
}

func TestAdoptState_StoresTheLengthOfTheLongestChain(t *testing.T) {
	s := newRecordsSetup(t)
	adopted, err := s.records.adoptState(t.Context(), s.state, appendPhone(t, s.state))
	if err != nil || adopted.Chain.Len() != 3 {
		t.Fatalf("adoptState = (%d entries, %v), want 3", adopted.Chain.Len(), err)
	}

	fingerprint := s.recovery.Public().Fingerprint().String()
	if err := checkHighWater(t.Context(), s.keys, fingerprint, 2); !errors.Is(err, identitydomain.ErrChainOutdated) {
		t.Errorf("checkHighWater(2) = %v, want ErrChainOutdated", err)
	}
	if err := checkHighWater(t.Context(), s.keys, fingerprint, 3); err != nil {
		t.Errorf("checkHighWater(3) = %v", err)
	}
	s.keys.keys[getHighWaterName(fingerprint)] = "abc"
	if err := checkHighWater(t.Context(), s.keys, fingerprint, 3); !errors.Is(err, identitylib.ErrMalformed) {
		t.Errorf("checkHighWater of a stored length that is no number = %v, want ErrMalformed", err)
	}
}

func TestToIdentity_DescribesTheDeviceOfTheRecord(t *testing.T) {
	recovery, state := buildTestState(t, "Laptop")
	got, err := toIdentity(state)
	if err != nil {
		t.Fatal(err)
	}
	if got.AccountFingerprint != recovery.Public().Fingerprint().String() || got.DeviceName != "Laptop" || got.IsRevoked || got.KeyEpoch != state.KeyEpoch() {
		t.Errorf("toIdentity = %+v", got)
	}
}

func TestToIdentity_RejectsADeviceMissingFromItsChain(t *testing.T) {
	_, state := buildTestState(t, "Laptop")
	orphan, err := identitylib.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	state.Record.Device = orphan
	if _, err := toIdentity(state); !errors.Is(err, identitylib.ErrMalformed) {
		t.Errorf("toIdentity = %v, want ErrMalformed", err)
	}
}
