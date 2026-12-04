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

/* --------------------------------- Fakes ---------------------------------- */

type memKeyStore struct {
	keys      map[string]string
	getErr    error
	setErr    error
	setCalls  int
	deleteErr error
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
	if s.deleteErr != nil {
		return s.deleteErr
	}
	if _, ok := s.keys[name]; !ok {
		return plugindomain.ErrNoKey
	}
	delete(s.keys, name)
	return nil
}

type memChainStore struct {
	data       []byte
	readErr    error
	writeErr   error
	writeCalls int
}

func (s *memChainStore) Read(_ context.Context) ([]byte, error) {
	if s.readErr != nil {
		return nil, s.readErr
	}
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

func buildTestState(t *testing.T, name string) (identitylib.RecoveryKey, identitylib.State) {
	t.Helper()
	now := time.Date(2026, time.November, 22, 12, 0, 0, 0, time.UTC)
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
		clock:  testsupport.NewClockAt(now),
		random: rand.Reader,
	}
	state, err := builder.buildNew(recovery, device)
	if err != nil {
		t.Fatalf("buildNew: %v", err)
	}
	return recovery, state
}

/* -------------------------------- state.go -------------------------------- */

func TestRecordsReadWriteAdoptAndHighWater(t *testing.T) {
	ctx := t.Context()
	now := time.Date(2026, time.November, 22, 12, 0, 0, 0, time.UTC)
	boom := errors.New("boom")
	recovery, state := buildTestState(t, "Laptop")

	keys := newMemKeyStore()
	chains := &memChainStore{}
	recs := records{keys: keys, chains: chains, clock: testsupport.NewClockAt(now)}

	// Absent record returns ErrNoKey from readRecord and nil from checkAbsent.
	if _, err := recs.readRecord(ctx); !isNoKey(err) {
		t.Fatalf("empty readRecord = %v", err)
	}
	if err := recs.checkAbsent(ctx); err != nil {
		t.Fatalf("empty checkAbsent = %v", err)
	}

	// KeyStore failure wraps ErrKeyStore.
	keys.getErr = boom
	if _, err := recs.readRecord(ctx); !errors.Is(err, identitydomain.ErrKeyStore) {
		t.Fatalf("getErr readRecord = %v", err)
	}
	if err := recs.checkAbsent(ctx); !errors.Is(err, identitydomain.ErrKeyStore) {
		t.Fatalf("getErr checkAbsent = %v", err)
	}
	keys.getErr = nil

	// Bad base64 and bad record bytes wrap ErrMalformed and are replaceable.
	keys.keys[keyName] = "!!!not-base64!!!"
	if _, err := recs.readRecord(ctx); !errors.Is(err, identitylib.ErrMalformed) {
		t.Fatalf("bad base64 = %v", err)
	}
	if err := recs.checkAbsent(ctx); err != nil {
		t.Fatalf("corrupt record should be replaceable, got %v", err)
	}
	keys.keys[keyName] = base64.RawURLEncoding.EncodeToString([]byte("garbage"))
	if _, err := recs.readRecord(ctx); !errors.Is(err, identitylib.ErrMalformed) {
		t.Fatalf("bad record = %v", err)
	}

	// Write errors wrap ErrKeyStore.
	chains.writeErr = boom
	if err := recs.writeChain(ctx, state.Chain); !errors.Is(err, identitydomain.ErrKeyStore) {
		t.Fatalf("writeChain err = %v", err)
	}
	chains.writeErr = nil
	keys.setErr = boom
	if err := recs.writeRecord(ctx, state.Record); !errors.Is(err, identitydomain.ErrKeyStore) {
		t.Fatalf("writeRecord err = %v", err)
	}
	keys.setErr = nil

	// writeNewState persists chain & record; checkAbsent now returns ErrIdentityExists.
	if err := recs.writeNewState(ctx, state.Record, state.Chain); err != nil {
		t.Fatalf("writeNewState: %v", err)
	}
	if err := recs.checkAbsent(ctx); !errors.Is(err, identitydomain.ErrIdentityExists) {
		t.Fatalf("present checkAbsent = %v, want ErrIdentityExists", err)
	}

	// Missing chain file maps to ErrNoIdentity (replaceable).
	chains.data = nil
	if _, err := recs.readState(ctx); !errors.Is(err, identitydomain.ErrNoIdentity) {
		t.Fatalf("missing chain readState = %v", err)
	}
	if err := recs.checkAbsent(ctx); err != nil {
		t.Fatalf("missing chain should be replaceable, got %v", err)
	}

	// Corrupt chain file maps to ErrNoIdentity wrapping ErrMalformed.
	chains.data = []byte("not-a-chain")
	if _, err := recs.readState(ctx); !errors.Is(err, identitydomain.ErrNoIdentity) || !errors.Is(err, identitylib.ErrMalformed) {
		t.Fatalf("corrupt chain readState = %v", err)
	}
	chains.data = state.Chain.Bytes()

	// adoptState with identical chain does not rewrite key store or chain store.
	prevSets, prevWrites := keys.setCalls, chains.writeCalls
	same, err := recs.adoptState(ctx, state, state.Chain)
	if err != nil || !bytes.Equal(same.Chain.Bytes(), state.Chain.Bytes()) {
		t.Fatalf("adopt same = %v", err)
	}
	if keys.setCalls != prevSets || chains.writeCalls != prevWrites {
		t.Fatalf("identical adopt should not write: sets=%d->%d writes=%d->%d", prevSets, keys.setCalls, prevWrites, chains.writeCalls)
	}

	// Append a second device (chain length 3 > newIdentityChainLength=2) and adoptState updates high-water mark.
	peer, err := identitylib.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateDeviceKey: %v", err)
	}
	extended, err := state.Chain.AppendDevice(state.Record.Device, peer.Public(), "Phone", now.Add(time.Minute))
	if err != nil {
		t.Fatalf("AppendDevice: %v", err)
	}
	adopted, err := recs.adoptState(ctx, state, extended)
	if err != nil || adopted.Chain.Len() != 3 {
		t.Fatalf("adoptState extended = (len=%d, err=%v)", adopted.Chain.Len(), err)
	}

	// High-water mark recorded "3"; length 2 fails with ErrChainOutdated, length 3 succeeds.
	fp := recovery.Public().Fingerprint().String()
	if err := checkHighWater(ctx, keys, fp, 2); !errors.Is(err, identitydomain.ErrChainOutdated) {
		t.Fatalf("checkHighWater(2) = %v, want ErrChainOutdated", err)
	}
	if err := checkHighWater(ctx, keys, fp, 3); err != nil {
		t.Fatalf("checkHighWater(3) = %v", err)
	}

	// Non-numeric high-water value returns ErrMalformed.
	keys.keys[getHighWaterName(fp)] = "abc"
	if err := checkHighWater(ctx, keys, fp, 3); !errors.Is(err, identitylib.ErrMalformed) {
		t.Fatalf("non-numeric high-water = %v", err)
	}
	delete(keys.keys, getHighWaterName(fp))

	// toIdentity populates expected fields for active device.
	id, err := toIdentity(adopted)
	if err != nil {
		t.Fatalf("toIdentity: %v", err)
	}
	if id.AccountFingerprint != fp || id.DeviceName != "Laptop" || id.IsRevoked || id.KeyEpoch != adopted.KeyEpoch() {
		t.Fatalf("toIdentity = %+v", id)
	}

	// Device missing from chain fails toIdentity with ErrMalformed.
	orphan, err := identitylib.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateDeviceKey: %v", err)
	}
	badState := adopted
	badState.Record.Device = orphan
	if _, err := toIdentity(badState); !errors.Is(err, identitylib.ErrMalformed) {
		t.Fatalf("orphan toIdentity = %v", err)
	}
}

/* ---------------------------- complete_restore ---------------------------- */

func TestCompleteRestoreGuards(t *testing.T) {
	ctx := t.Context()

	// CompleteRestore guards empty pluginID and nil pending restore.
	complete := &CompleteRestore{pending: newPendingStore(&changeSignal{})}
	if err := complete.Execute(ctx, "", nil); !errors.Is(err, errNoPluginID) {
		t.Fatalf("empty pluginID = %v", err)
	}
	if err := complete.Execute(ctx, "sync", nil); !errors.Is(err, identitydomain.ErrNoPendingRestore) {
		t.Fatalf("nil pending = %v", err)
	}
}
