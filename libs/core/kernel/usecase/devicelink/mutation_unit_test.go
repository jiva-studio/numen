package devicelink

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"strings"
	"testing"
	"time"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

/* --------------------------------- Fakes ---------------------------------- */

type memKeyStore struct{ keys map[string]string }

func (s *memKeyStore) GetKey(_ context.Context, name string) (string, error) {
	v, ok := s.keys[name]
	if !ok {
		return "", plugindomain.ErrNoKey
	}
	return v, nil
}

func (s *memKeyStore) SetKey(_ context.Context, name, value string) error {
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

type memChainStore struct{ data []byte }

func (s *memChainStore) Read(_ context.Context) ([]byte, error) {
	if len(s.data) == 0 {
		return nil, identitydomain.ErrNoChain
	}
	return append([]byte(nil), s.data...), nil
}

func (s *memChainStore) Write(_ context.Context, chain []byte) error {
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

// createIdentity creates an identity in memory and returns it as the link use cases reach it, with its state.
func createIdentity(t *testing.T, now time.Time) (IdentityRecord, identitylib.State) {
	t.Helper()
	deps := identity.NewDeps(&memKeyStore{keys: map[string]string{}}, staticDeviceName{name: "Laptop"}, testsupport.NewClockAt(now)).
		WithChains(&memChainStore{})
	words, err := identity.NewGenerateRecoveryWords(deps).Execute(t.Context())
	if err != nil {
		t.Fatalf("GenerateRecoveryWords: %v", err)
	}
	if _, err := identity.NewCreateIdentity(deps).Execute(t.Context(), words); err != nil {
		t.Fatalf("CreateIdentity: %v", err)
	}
	record := identity.NewStoredIdentity(deps)
	state, err := record.ReadState(t.Context())
	if err != nil {
		t.Fatalf("ReadState: %v", err)
	}
	return record, state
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

	// Exact identitydomain.MaxDeviceNameLength length is accepted.
	maxName := strings.Repeat("a", identitydomain.MaxDeviceNameLength)
	maxEncoded := encodeJoin(pub, maxName)
	decoded, err = decodeJoin(maxEncoded[1:])
	if err != nil || decoded.name != maxName {
		t.Fatalf("identitydomain.MaxDeviceNameLength decode = (%q, %v)", decoded.name, err)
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

	// Name longer than identitydomain.MaxDeviceNameLength is rejected.
	tooLong := append(make([]byte, ed25519.PublicKeySize+32), binary.AppendUvarint(nil, identitydomain.MaxDeviceNameLength+1)...)
	tooLong = append(tooLong, bytes.Repeat([]byte{'a'}, identitydomain.MaxDeviceNameLength+1)...)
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

/* ----------------------- link_host and revocation ------------------------ */

func TestLinkHostRevocationAndGetLinkWork(t *testing.T) {
	ctx := t.Context()
	now := time.Date(2026, time.November, 22, 12, 0, 0, 0, time.UTC)
	record, state := createIdentity(t, now)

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
	rev := revocation{record: record, clock: testsupport.NewClockAt(now), random: rand.Reader}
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
