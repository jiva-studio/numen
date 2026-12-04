package identity

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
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

type timerClock struct {
	now      time.Time
	lastWait time.Duration
	ch       chan time.Time
}

func (c *timerClock) Now() time.Time { return c.now }

func (c *timerClock) StartTimer(d time.Duration) <-chan time.Time {
	c.lastWait = d
	return c.ch
}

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

/* ---------------------------- link_message.go ----------------------------- */

func TestLinkMessageJoinRoundTripAndValidation(t *testing.T) {
	device, err := identitylib.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateDeviceKey: %v", err)
	}
	pub := device.Public()

	encoded := encodeJoin(pub, "  Work Laptop  ")
	if len(encoded) == 0 || encoded[0] != messageJoin {
		t.Fatalf("prefix = %v, want %d", encoded, messageJoin)
	}
	decoded, err := decodeJoin(encoded[1:])
	if err != nil {
		t.Fatalf("decodeJoin: %v", err)
	}
	if !bytes.Equal(decoded.device.Sign, pub.Sign) || decoded.device.Box != pub.Box || decoded.name != "Work Laptop" {
		t.Fatalf("decoded = %+v", decoded)
	}

	// Exact maxDeviceName length is accepted.
	maxName := strings.Repeat("a", maxDeviceName)
	maxEncoded := encodeJoin(pub, maxName)
	decoded, err = decodeJoin(maxEncoded[1:])
	if err != nil || decoded.name != maxName {
		t.Fatalf("maxDeviceName decode = (%q, %v)", decoded.name, err)
	}

	// Too short body is rejected.
	if _, err := decodeJoin(make([]byte, ed25519.PublicKeySize+32)); !errors.Is(err, errBadMessage) {
		t.Fatalf("too short: got %v, want errBadMessage", err)
	}

	// Overflowing uvarint is rejected.
	badVarint := append(make([]byte, ed25519.PublicKeySize+32), bytes.Repeat([]byte{0x80}, 12)...)
	if _, err := decodeJoin(badVarint); !errors.Is(err, errBadMessage) {
		t.Fatalf("bad varint: got %v, want errBadMessage", err)
	}

	// Length mismatch is rejected.
	mismatch := append(make([]byte, ed25519.PublicKeySize+32), 5, 'a', 'b')
	if _, err := decodeJoin(mismatch); !errors.Is(err, errBadMessage) {
		t.Fatalf("length mismatch: got %v, want errBadMessage", err)
	}

	// Name longer than maxDeviceName is rejected.
	tooLong := append(make([]byte, ed25519.PublicKeySize+32), binary.AppendUvarint(nil, maxDeviceName+1)...)
	tooLong = append(tooLong, bytes.Repeat([]byte{'a'}, maxDeviceName+1)...)
	if _, err := decodeJoin(tooLong); !errors.Is(err, errBadMessage) {
		t.Fatalf("too long: got %v, want errBadMessage", err)
	}

	// Invalid UTF-8 name is rejected.
	badUTF8 := append(make([]byte, ed25519.PublicKeySize+32), 2, 0xff, 0xfe)
	if _, err := decodeJoin(badUTF8); !errors.Is(err, errBadMessage) {
		t.Fatalf("bad utf8: got %v, want errBadMessage", err)
	}
}

func TestLinkMessageGrantAndRefuse(t *testing.T) {
	encoded := encodeGrant([]byte("wrap"), []byte("chain-bytes"))
	if encoded[0] != messageGrant {
		t.Fatalf("grant prefix = %d", encoded[0])
	}
	wrapped, chain, err := decodeGrant(encoded[1:])
	if err != nil || string(wrapped) != "wrap" || string(chain) != "chain-bytes" {
		t.Fatalf("decodeGrant = (%q, %q, %v)", wrapped, chain, err)
	}

	// Empty body and truncated wrapped length fail.
	if _, _, err := decodeGrant(nil); !errors.Is(err, errBadMessage) {
		t.Fatalf("empty grant: got %v", err)
	}
	if _, _, err := decodeGrant([]byte{10, 'a', 'b'}); !errors.Is(err, errBadMessage) {
		t.Fatalf("truncated grant: got %v", err)
	}

	// Refuse round-trips every known reason and maps empty/unknown to LinkReasonInvalid.
	known := []struct {
		reason identitydomain.LinkReason
		code   byte
	}{
		{identitydomain.LinkReasonDeclined, 1},
		{identitydomain.LinkReasonDeviceHasIdentity, 2},
		{identitydomain.LinkReasonStaleChain, 3},
		{identitydomain.LinkReasonCanceled, 4},
	}
	for _, tc := range known {
		raw := encodeRefuse(tc.reason)
		if len(raw) != 2 || raw[0] != messageRefuse || raw[1] != tc.code {
			t.Fatalf("encodeRefuse(%q) = %v, want [%d %d]", tc.reason, raw, messageRefuse, tc.code)
		}
		if got := decodeRefuse(raw[1:]); got != tc.reason {
			t.Fatalf("decodeRefuse(%d) = %q, want %q", tc.code, got, tc.reason)
		}
	}
	if got := decodeRefuse(nil); got != identitydomain.LinkReasonInvalid {
		t.Fatalf("empty refuse = %q", got)
	}
	if got := decodeRefuse([]byte{99}); got != identitydomain.LinkReasonInvalid {
		t.Fatalf("unknown refuse = %q", got)
	}
	if raw := encodeRefuse(identitydomain.LinkReasonInvalid); raw[1] != 0 {
		t.Fatalf("unknown reason code = %d, want 0", raw[1])
	}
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

	// adoptLatest with invalid bytes returns (state, false).
	if _, ok := recs.adoptLatest(ctx, state, []byte("bad")); ok {
		t.Fatalf("adoptLatest bad bytes should return false")
	}

	// Append a second device (chain length 3 > newIdentityChainLength=2) and adoptLatest updates high-water mark.
	peer, err := identitylib.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateDeviceKey: %v", err)
	}
	extended, err := state.Chain.AppendDevice(state.Record.Device, peer.Public(), "Phone", now.Add(time.Minute))
	if err != nil {
		t.Fatalf("AppendDevice: %v", err)
	}
	adopted, ok := recs.adoptLatest(ctx, state, extended.Bytes())
	if !ok || adopted.Chain.Len() != 3 {
		t.Fatalf("adoptLatest extended = (len=%d, ok=%v)", adopted.Chain.Len(), ok)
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

/* --------------------- link_host, revocation, restore --------------------- */

func TestLinkHostRevocationAndGetLinkWork(t *testing.T) {
	ctx := t.Context()
	now := time.Date(2026, time.November, 22, 12, 0, 0, 0, time.UTC)
	_, state := buildTestState(t, "Laptop")

	// linkHost.receiveLocked handles messageDone only in ConfirmAccount and messageRefuse in any phase.
	store := newLinkStore(&changeSignal{})
	link := &pendingLink{progress: identitydomain.LinkProgress{Phase: identitydomain.LinkPhaseWaitingForPeer}}
	store.current = link
	host := linkHost{clock: testsupport.NewClockAt(now)}

	if err := host.receiveLocked(store, link, messageDone, nil); err != nil {
		t.Fatalf("messageDone early: %v", err)
	}
	if link.progress.Phase != identitydomain.LinkPhaseWaitingForPeer {
		t.Fatalf("early messageDone changed phase to %q", link.progress.Phase)
	}

	link.progress.Phase = identitydomain.LinkPhaseConfirmAccount
	if err := host.receiveLocked(store, link, messageDone, nil); err != nil {
		t.Fatalf("messageDone confirm: %v", err)
	}
	if link.progress.Phase != identitydomain.LinkPhaseLinked {
		t.Fatalf("confirm messageDone phase = %q", link.progress.Phase)
	}

	link2 := &pendingLink{progress: identitydomain.LinkProgress{Phase: identitydomain.LinkPhaseWaitingForPeer}}
	store.current = link2
	if err := host.receiveLocked(store, link2, messageRefuse, []byte{1}); err != nil {
		t.Fatalf("messageRefuse: %v", err)
	}
	if link2.progress.Phase != identitydomain.LinkPhaseFailed || link2.progress.Reason != identitydomain.LinkReasonDeclined {
		t.Fatalf("refuse state = %+v", link2.progress)
	}

	// CompleteRestore guards empty pluginID and nil pending restore.
	complete := &CompleteRestore{pending: newPendingStore(&changeSignal{})}
	if err := complete.Execute(ctx, "", nil); !errors.Is(err, errNoPluginID) {
		t.Fatalf("empty pluginID = %v", err)
	}
	if err := complete.Execute(ctx, "sync", nil); !errors.Is(err, identitydomain.ErrNoPendingRestore) {
		t.Fatalf("nil pending = %v", err)
	}

	// GetLinkWork clamps wait to maxLinkWait, returns immediately on version diff, and respects ctx cancel.
	clock := &timerClock{now: now, ch: make(chan time.Time, 1)}
	hold := newLinkStore(&changeSignal{})
	workUC := &GetLinkWork{links: hold, clock: clock}

	// wait <= 0 returns immediately without starting timer.
	w, err := workUC.Execute(ctx, 0, 0)
	if err != nil || w.Version != 0 || clock.lastWait != 0 {
		t.Fatalf("zero wait = (%+v, %v, lastWait=%v)", w, err, clock.lastWait)
	}

	// wait > maxLinkWait clamps to maxLinkWait and returns on timeout.
	clock.ch <- now
	w, err = workUC.Execute(ctx, 0, time.Hour)
	if err != nil || clock.lastWait != maxLinkWait {
		t.Fatalf("clamped wait = (%+v, %v, lastWait=%v)", w, err, clock.lastWait)
	}

	// Canceled context returns ctx.Err().
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := workUC.Execute(cancelCtx, 0, time.Second); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled GetLinkWork = %v", err)
	}

	// revocation.answerLocked with bad latest bytes returns parse error; accepted adopts chain.
	keys := newMemKeyStore()
	chains := &memChainStore{}
	recs := records{keys: keys, chains: chains, clock: testsupport.NewClockAt(now)}
	if err := recs.writeNewState(ctx, state.Record, state.Chain); err != nil {
		t.Fatalf("writeNewState: %v", err)
	}
	rev := revocation{records: recs, clock: testsupport.NewClockAt(now), random: rand.Reader}
	revStore := newLinkStore(&changeSignal{})
	revStore.revoke = &pendingRevoke{chain: state.Chain, attempts: maxRevokeAttempts}
	if err := rev.answerLocked(ctx, revStore, false, []byte("invalid-chain")); err == nil {
		t.Fatalf("expected parse error for invalid latest chain")
	}
	if err := rev.answerLocked(ctx, revStore, false, state.Chain.Bytes()); !errors.Is(err, identitydomain.ErrRevokeRaced) {
		t.Fatalf("max attempts = %v, want ErrRevokeRaced", err)
	}
	if revStore.revoke != nil {
		t.Fatalf("revoke should be cleared after ErrRevokeRaced")
	}
	revStore.revoke = &pendingRevoke{chain: state.Chain}
	if err := rev.answerLocked(ctx, revStore, true, nil); err != nil || revStore.revoke != nil {
		t.Fatalf("accepted revoke = (%v, revoke=%v)", err, revStore.revoke)
	}
}
