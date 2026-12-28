package shareinvite

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/relay"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
)

func buildValidShareLink(t *testing.T, channelID [idSize]byte, server, folder, ownerFingerprint string, expiresAt time.Time) (string, domainshare.LinkInvitation, *identity.LinkDisplayer) {
	t.Helper()
	displayer, payload, err := identity.NewLinkDisplayer(rand.Reader, channelID, server)
	if err != nil {
		t.Fatal(err)
	}
	inv := domainshare.LinkInvitation{
		Payload:     payload,
		Folder:      folder,
		Fingerprint: ownerFingerprint,
		ExpiresAt:   expiresAt.Truncate(time.Second),
	}
	text, err := syncformat.New().NewLink(inv)
	if err != nil {
		t.Fatal(err)
	}
	return text, inv, displayer
}

func TestReadLink_ExecuteValidationAndPreview(t *testing.T) {
	t.Parallel()
	owner := newUnitPerson(t)
	reader := newUnitPerson(t)
	env := newUnitEnv(reader)
	channelID := [idSize]byte{1, 1, 1, 1, 2, 2, 2, 2, 3, 3, 3, 3, 4, 4, 4, 4}
	expiresAt := env.clock.now.Add(time.Hour)
	link, _, _ := buildValidShareLink(t, channelID, env.deps.Server, "Notes", owner.fingerprint, expiresAt)

	t.Run("rejects malformed link, other server, and expired link", func(t *testing.T) {
		t.Parallel()
		e := newUnitEnv(reader)
		if _, err := NewReadLink(e.deps).Execute("not-a-link"); !errors.Is(err, domainshare.ErrBadLink) {
			t.Fatalf("bad link err = %v, want ErrBadLink", err)
		}

		e.deps.Server = "https://other.example.com"
		if _, err := NewReadLink(e.deps).Execute(link); !errors.Is(err, domainshare.ErrLinkOtherServer) {
			t.Fatalf("other server err = %v, want ErrLinkOtherServer", err)
		}

		e.deps.Server = "https://sync.example.com"
		e.clock.now = expiresAt.Add(time.Second)
		if _, err := NewReadLink(e.deps).Execute(link); !errors.Is(err, domainshare.ErrLinkExpired) {
			t.Fatalf("expired err = %v, want ErrLinkExpired", err)
		}
	})

	t.Run("accepts valid link including exact expiry boundary", func(t *testing.T) {
		t.Parallel()
		e := newUnitEnv(reader)
		e.clock.now = expiresAt
		preview, err := NewReadLink(e.deps).Execute(link)
		if err != nil {
			t.Fatalf("Execute = %v, want nil", err)
		}
		if preview.Folder != "Notes" || preview.OwnerFingerprint != owner.fingerprint || !preview.ExpiresAt.Equal(expiresAt) || !preview.IsReadOnly {
			t.Fatalf("preview = %+v", preview)
		}
	})
}

func TestJoin_ExecuteErrorsAndSuccess(t *testing.T) {
	t.Parallel()
	owner := newUnitPerson(t)
	reader := newUnitPerson(t)
	channelID := [idSize]byte{5, 6, 7, 8, 5, 6, 7, 8, 5, 6, 7, 8, 5, 6, 7, 8}
	sentinel := errors.New("join failure")

	t.Run("rejects bad link, identity error, corrupt chain, own identity, random error, relay errors, and full hub", func(t *testing.T) {
		t.Parallel()
		env := newUnitEnv(reader)
		link, _, _ := buildValidShareLink(t, channelID, env.deps.Server, "Docs", owner.fingerprint, env.clock.now.Add(time.Hour))

		if _, err := NewJoin(env.deps, env.hub, ignoreWarning).Execute(t.Context(), "invalid", "Laptop"); !errors.Is(err, domainshare.ErrBadLink) {
			t.Fatalf("bad link err = %v, want ErrBadLink", err)
		}

		env.identity.err = sentinel
		if _, err := NewJoin(env.deps, env.hub, ignoreWarning).Execute(t.Context(), link, "Laptop"); !errors.Is(err, sentinel) {
			t.Fatalf("identity err = %v, want %v", err, sentinel)
		}
		env.identity.err = nil

		env.identity.id.Chain = []byte("corrupt-chain")
		if _, err := NewJoin(env.deps, env.hub, ignoreWarning).Execute(t.Context(), link, "Laptop"); err == nil {
			t.Fatal("expected ParseChain error")
		}
		env.identity.id.Chain = owner.chain
		if _, err := NewJoin(env.deps, env.hub, ignoreWarning).Execute(t.Context(), link, "Laptop"); !errors.Is(err, domainshare.ErrOwnIdentity) {
			t.Fatalf("own identity err = %v, want ErrOwnIdentity", err)
		}
		env.identity.id.Chain = reader.chain

		env.deps.Random = unitFailRandom{err: sentinel}
		if _, err := NewJoin(env.deps, env.hub, ignoreWarning).Execute(t.Context(), link, "Laptop"); !errors.Is(err, domainshare.ErrBadLink) {
			t.Fatalf("scanner random err = %v, want ErrBadLink", err)
		}
		env.deps.Random = rand.Reader

		env.relay.sendFn = func(_ context.Context, _ []byte, _ relay.Side, _ []byte) (uint32, error) {
			return 0, relay.ErrChannelGone
		}
		if _, err := NewJoin(env.deps, env.hub, ignoreWarning).Execute(t.Context(), link, "Laptop"); !errors.Is(err, domainshare.ErrLinkExpired) {
			t.Fatalf("ErrChannelGone err = %v, want ErrLinkExpired", err)
		}

		env.relay.sendFn = func(_ context.Context, _ []byte, _ relay.Side, _ []byte) (uint32, error) {
			return 0, sentinel
		}
		if _, err := NewJoin(env.deps, env.hub, ignoreWarning).Execute(t.Context(), link, "Laptop"); !errors.Is(err, sentinel) {
			t.Fatalf("send err = %v, want %v", err, sentinel)
		}

		// Full hub task queue with canceled context returns ctx.Err().
		env.relay.sendFn = nil
		for range taskBuffer {
			env.hub.tasks <- func(context.Context) {}
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := NewJoin(env.deps, env.hub, ignoreWarning).Execute(ctx, link, "Laptop"); !errors.Is(err, context.Canceled) {
			t.Fatalf("full hub err = %v, want context.Canceled", err)
		}
	})

	t.Run("succeeds with explicit device name and falls back to device port name when empty", func(t *testing.T) {
		t.Parallel()
		env := newUnitEnv(reader)
		link, _, _ := buildValidShareLink(t, channelID, env.deps.Server, "Docs", owner.fingerprint, env.clock.now.Add(time.Hour))

		req, err := NewJoin(env.deps, env.hub, ignoreWarning).Execute(t.Context(), link, "  My\nPhone  ")
		if err != nil {
			t.Fatalf("Execute explicit = %v, want nil", err)
		}
		wantID := hex.EncodeToString(channelID[:])
		if req.ID != wantID || req.Folder != "Docs" || req.OwnerFingerprint != owner.fingerprint {
			t.Fatalf("req = %+v", req)
		}
		stored := env.hub.joins[wantID]
		if stored == nil || stored.phase != PhaseConnecting || stored.name != "MyPhone" || stored.account != reader.fingerprint || stored.hasFinished {
			t.Fatalf("stored join = %+v", stored)
		}
		if len(env.relay.sendCalls) != 1 || env.relay.sendCalls[0].to != relay.Displayer || !bytes.Equal(env.relay.sendCalls[0].channelID, channelID[:]) {
			t.Fatalf("sendCalls = %+v", env.relay.sendCalls)
		}
		if len(env.hub.tasks) != 1 {
			t.Fatalf("queued tasks = %d, want 1", len(env.hub.tasks))
		}

		// Empty deviceName falls back to deps.Device.GetName().
		env2 := newUnitEnv(reader)
		env2.device.name = "Desk Mac"
		req2, err := NewJoin(env2.deps, env2.hub, ignoreWarning).Execute(t.Context(), link, "")
		if err != nil {
			t.Fatalf("Execute fallback = %v, want nil", err)
		}
		if env2.hub.joins[req2.ID].name != "Desk Mac" {
			t.Fatalf("fallback device name = %q, want Desk Mac", env2.hub.joins[req2.ID].name)
		}
	})
}

func TestGetStatus_ExecutePhasesExpiryAndError(t *testing.T) {
	t.Parallel()
	reader := newUnitPerson(t)
	env := newUnitEnv(reader)
	expiresAt := env.clock.now.Add(10 * time.Minute)

	if _, err := NewGetStatus(env.deps, env.hub).Execute("missing"); !errors.Is(err, domainshare.ErrUnknownRequest) {
		t.Fatalf("unknown id err = %v, want ErrUnknownRequest", err)
	}

	env.hub.joins["waiting"] = &join{
		invitation: domainshare.LinkInvitation{Folder: "Notes", Fingerprint: "OWNER-FP", ExpiresAt: expiresAt},
		phase:      PhaseWaiting,
		code:       "111-222",
	}
	status, err := NewGetStatus(env.deps, env.hub).Execute("waiting")
	if err != nil {
		t.Fatalf("Execute waiting = %v", err)
	}
	if status.Phase != PhaseWaiting || status.Code != "111-222" || status.Folder != "Notes" ||
		status.OwnerFingerprint != "OWNER-FP" || !status.ExpiresAt.Equal(expiresAt) || status.Failure != nil {
		t.Fatalf("status = %+v", status)
	}

	// Exact expiry boundary keeps current phase.
	env.clock.now = expiresAt
	status, err = NewGetStatus(env.deps, env.hub).Execute("waiting")
	if err != nil || status.Phase != PhaseWaiting {
		t.Fatalf("exact expiry status = (%+v, %v), want PhaseWaiting", status, err)
	}

	// Past expiry flips unfinished join to PhaseExpired.
	env.clock.now = expiresAt.Add(time.Second)
	status, err = NewGetStatus(env.deps, env.hub).Execute("waiting")
	if err != nil || status.Phase != PhaseExpired {
		t.Fatalf("past expiry status = (%+v, %v), want PhaseExpired", status, err)
	}

	// Finished join after expiry keeps its finished phase and surfaces failure text.
	env.hub.joins["failed"] = &join{
		invitation:  domainshare.LinkInvitation{Folder: "Notes", Fingerprint: "OWNER-FP", ExpiresAt: expiresAt},
		phase:       PhaseFailed,
		failure:     domainshare.ErrLinkMismatch,
		hasFinished: true,
	}
	status, err = NewGetStatus(env.deps, env.hub).Execute("failed")
	if err != nil || status.Phase != PhaseFailed || !errors.Is(status.Failure, domainshare.ErrLinkMismatch) {
		t.Fatalf("finished status = (%+v, %v)", status, err)
	}
}

func TestWatchJoin_LoopRetriesAndTermination(t *testing.T) {
	t.Parallel()
	owner := newUnitPerson(t)
	reader := newUnitPerson(t)
	channelID := [idSize]byte{9, 8, 7, 6, 5, 4, 3, 2, 1, 0, 1, 2, 3, 4, 5, 6}
	sentinel := errors.New("temporary error")

	t.Run("stops on canceled context, finished join, or expiry before polling", func(t *testing.T) {
		t.Parallel()
		env := newUnitEnv(reader)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		m1 := &join{id: channelID[:], invitation: domainshare.LinkInvitation{ExpiresAt: env.clock.now.Add(time.Hour)}, phase: PhaseConnecting}
		NewJoin(env.deps, env.hub, ignoreWarning).watch(ctx, m1)
		if len(env.relay.waitCalls) != 0 || m1.hasFinished {
			t.Fatalf("canceled: waitCalls=%d finished=%v", len(env.relay.waitCalls), m1.hasFinished)
		}

		m2 := &join{id: channelID[:], invitation: domainshare.LinkInvitation{ExpiresAt: env.clock.now.Add(time.Hour)}, phase: PhaseReceived, hasFinished: true}
		NewJoin(env.deps, env.hub, ignoreWarning).watch(t.Context(), m2)
		if len(env.relay.waitCalls) != 0 {
			t.Fatalf("finished: waitCalls=%d", len(env.relay.waitCalls))
		}

		m3 := &join{id: channelID[:], invitation: domainshare.LinkInvitation{ExpiresAt: env.clock.now.Add(-time.Second)}, phase: PhaseConnecting}
		NewJoin(env.deps, env.hub, ignoreWarning).watch(t.Context(), m3)
		if len(env.relay.waitCalls) != 0 || !m3.hasFinished || m3.phase != PhaseExpired || m3.failure != nil {
			t.Fatalf("expired: waitCalls=%d phase=%s finished=%v err=%v", len(env.relay.waitCalls), m3.phase, m3.hasFinished, m3.failure)
		}
	})

	t.Run("retryJoin handles ErrChannelGone, ErrLinkBusy before/after bind, and generic retry", func(t *testing.T) {
		t.Parallel()
		hs := buildUnitHandshake(t, channelID, "https://sync.example.com")

		// ErrChannelGone -> PhaseExpired without waiting.
		env1 := newUnitEnv(reader)
		env1.relay.waitFn = func(_ context.Context, _ []byte, _ relay.Side, _ uint32, _ time.Duration) (relay.Messages, error) {
			return relay.Messages{}, relay.ErrChannelGone
		}
		m1 := &join{id: channelID[:], invitation: domainshare.LinkInvitation{ExpiresAt: env1.clock.now.Add(time.Hour)}, phase: PhaseConnecting}
		NewJoin(env1.deps, env1.hub, ignoreWarning).watch(t.Context(), m1)
		if m1.phase != PhaseExpired || m1.failure != nil || len(env1.clock.waits) != 0 {
			t.Fatalf("ErrChannelGone: phase=%s err=%v waits=%v", m1.phase, m1.failure, env1.clock.waits)
		}

		// ErrLinkBusy before channel bind -> PhaseUsed + ErrLinkUsed without waiting.
		env2 := newUnitEnv(reader)
		env2.relay.waitFn = func(_ context.Context, _ []byte, _ relay.Side, _ uint32, _ time.Duration) (relay.Messages, error) {
			return relay.Messages{}, relay.ErrLinkBusy
		}
		m2 := &join{id: channelID[:], invitation: domainshare.LinkInvitation{ExpiresAt: env2.clock.now.Add(time.Hour)}, phase: PhaseConnecting}
		NewJoin(env2.deps, env2.hub, ignoreWarning).watch(t.Context(), m2)
		if m2.phase != PhaseUsed || !errors.Is(m2.failure, domainshare.ErrLinkUsed) || len(env2.clock.waits) != 0 {
			t.Fatalf("ErrLinkBusy unbound: phase=%s err=%v waits=%v", m2.phase, m2.failure, env2.clock.waits)
		}

		// ErrLinkBusy AFTER channel bind -> retries via Clock.Wait instead of PhaseUsed.
		env3 := newUnitEnv(reader)
		env3.deps.Random = bytes.NewReader(make([]byte, 64))
		calls3 := 0
		env3.relay.waitFn = func(_ context.Context, _ []byte, _ relay.Side, _ uint32, _ time.Duration) (relay.Messages, error) {
			calls3++
			if calls3 == 1 {
				return relay.Messages{}, relay.ErrLinkBusy
			}
			return relay.Messages{IsClosed: true}, nil
		}
		m3 := &join{id: channelID[:], invitation: domainshare.LinkInvitation{ExpiresAt: env3.clock.now.Add(time.Hour)}, channel: hs.scannerCh, phase: PhaseWaiting}
		NewJoin(env3.deps, env3.hub, ignoreWarning).watch(t.Context(), m3)
		if m3.phase != PhaseExpired || len(env3.clock.waits) != 1 || env3.clock.waits[0] != firstWait {
			t.Fatalf("ErrLinkBusy bound: phase=%s waits=%v", m3.phase, env3.clock.waits)
		}

		// Generic error stops when Clock.Wait fails.
		env4 := newUnitEnv(reader)
		env4.relay.waitFn = func(_ context.Context, _ []byte, _ relay.Side, _ uint32, _ time.Duration) (relay.Messages, error) {
			return relay.Messages{}, sentinel
		}
		env4.clock.waitFn = func(_ context.Context, _ time.Duration) error { return context.Canceled }
		m4 := &join{id: channelID[:], invitation: domainshare.LinkInvitation{ExpiresAt: env4.clock.now.Add(time.Hour)}, phase: PhaseConnecting}
		NewJoin(env4.deps, env4.hub, ignoreWarning).watch(t.Context(), m4)
		if len(env4.relay.waitCalls) != 1 || m4.hasFinished {
			t.Fatalf("wait cancel: waitCalls=%d finished=%v", len(env4.relay.waitCalls), m4.hasFinished)
		}
	})

	t.Run("tracks max sequence, polls Scanner side with waitFor, and IsClosed does not overwrite finished phase", func(t *testing.T) {
		t.Parallel()
		env := newUnitEnv(reader)
		hs := buildUnitHandshake(t, channelID, env.deps.Server)
		declinedBody := hs.displayerCh.Seal(syncformat.New().EncodeLinkMessage(domainshare.LinkMessage{Kind: domainshare.MessageDeclined}))
		poll := 0
		env.relay.waitFn = func(_ context.Context, _ []byte, _ relay.Side, _ uint32, _ time.Duration) (relay.Messages, error) {
			poll++
			if poll == 1 {
				return relay.Messages{Messages: []relay.Message{{Seq: 7, Body: []byte("bad")}, {Seq: 2, Body: []byte("bad")}}}, nil
			}
			return relay.Messages{Messages: []relay.Message{{Seq: 8, Body: declinedBody}}, IsClosed: true}, nil
		}
		m := &join{
			id:         channelID[:],
			invitation: domainshare.LinkInvitation{Fingerprint: owner.fingerprint, ExpiresAt: env.clock.now},
			channel:    hs.scannerCh,
			phase:      PhaseWaiting,
		}

		NewJoin(env.deps, env.hub, ignoreWarning).watch(t.Context(), m)

		if len(env.relay.waitCalls) != 2 {
			t.Fatalf("waitCalls = %d, want 2", len(env.relay.waitCalls))
		}
		if env.relay.waitCalls[0].reader != relay.Scanner || env.relay.waitCalls[0].afterSeq != 0 || env.relay.waitCalls[0].wait != waitFor {
			t.Fatalf("first waitCall = %+v", env.relay.waitCalls[0])
		}
		if env.relay.waitCalls[1].afterSeq != 7 {
			t.Fatalf("second waitCall afterSeq = %d, want 7", env.relay.waitCalls[1].afterSeq)
		}
		if m.phase != PhaseDeclined || !errors.Is(m.failure, domainshare.ErrLinkDeclined) {
			t.Fatalf("final phase = (%s, %v), want PhaseDeclined", m.phase, m.failure)
		}
	})
}

func TestJoin_BindAndReceiveMessages(t *testing.T) {
	t.Parallel()
	owner := newUnitPerson(t)
	reader := newUnitPerson(t)
	channelID := [idSize]byte{2, 4, 6, 8, 10, 12, 14, 16, 18, 20, 22, 24, 26, 28, 30, 32}
	sentinel := errors.New("receiver failure")

	t.Run("bindJoin handles bad reply, SendMessage error, and valid bind", func(t *testing.T) {
		t.Parallel()
		env := newUnitEnv(reader)

		// Fresh scanner for testing bindJoin directly.
		displayer, payload, err := identity.NewLinkDisplayer(rand.Reader, channelID, env.deps.Server)
		if err != nil {
			t.Fatal(err)
		}
		scanner, first, err := identity.NewLinkScanner(rand.Reader, payload)
		if err != nil {
			t.Fatal(err)
		}
		reply, displayerCh, err := displayer.Accept(first)
		if err != nil {
			t.Fatal(err)
		}

		m := &join{
			id:         channelID[:],
			invitation: domainshare.LinkInvitation{Fingerprint: owner.fingerprint},
			scanner:    scanner,
			chain:      reader.chain,
			account:    reader.fingerprint,
			name:       "Reader Mac",
			phase:      PhaseConnecting,
		}

		// Invalid reply leaves channel nil.
		NewJoin(env.deps, env.hub, ignoreWarning).receive(t.Context(), m, []byte("corrupt-reply"))
		if m.channel != nil || m.phase != PhaseConnecting || len(env.relay.sendCalls) != 0 {
			t.Fatalf("after corrupt reply: ch=%v phase=%s sends=%d", m.channel, m.phase, len(env.relay.sendCalls))
		}

		// Valid reply when SendMessage fails leaves channel nil.
		displayer2, payload2, err := identity.NewLinkDisplayer(rand.Reader, channelID, env.deps.Server)
		if err != nil {
			t.Fatal(err)
		}
		scanner2, first2, err := identity.NewLinkScanner(rand.Reader, payload2)
		if err != nil {
			t.Fatal(err)
		}
		reply2, _, err := displayer2.Accept(first2)
		if err != nil {
			t.Fatal(err)
		}
		mFail := &join{id: channelID[:], invitation: domainshare.LinkInvitation{Fingerprint: owner.fingerprint}, scanner: scanner2, phase: PhaseConnecting}
		env.relay.sendFn = func(_ context.Context, _ []byte, _ relay.Side, _ []byte) (uint32, error) {
			return 0, sentinel
		}
		NewJoin(env.deps, env.hub, ignoreWarning).receive(t.Context(), mFail, reply2)
		if mFail.channel != nil || mFail.phase != PhaseConnecting {
			t.Fatalf("after send failure: ch=%v phase=%s", mFail.channel, mFail.phase)
		}

		// Valid reply with working SendMessage binds channel, sets PhaseWaiting and code, sends MessageJoin.
		env.relay.sendFn = nil
		env.relay.sendCalls = nil
		NewJoin(env.deps, env.hub, ignoreWarning).receive(t.Context(), m, reply)
		if m.channel == nil || m.phase != PhaseWaiting {
			t.Fatalf("after bind: ch=%v phase=%s", m.channel, m.phase)
		}
		wantCode := displayerCh.GetCodeFor(owner.fingerprint, reader.fingerprint)
		if m.code != wantCode {
			t.Fatalf("code = %q, want %q", m.code, wantCode)
		}
		if len(env.relay.sendCalls) != 1 || env.relay.sendCalls[0].to != relay.Displayer {
			t.Fatalf("sendCalls = %+v", env.relay.sendCalls)
		}
		plain, err := displayerCh.Open(env.relay.sendCalls[0].body)
		if err != nil {
			t.Fatalf("displayer Open = %v", err)
		}
		decoded, err := syncformat.New().DecodeLinkMessage(plain)
		if err != nil || decoded.Kind != domainshare.MessageJoin || !bytes.Equal(decoded.Chain, reader.chain) || decoded.Name != "Reader Mac" {
			t.Fatalf("decoded join message = (%+v, %v)", decoded, err)
		}
	})

	t.Run("receiveAtJoin ignores bad messages and handles MessageDeclined and MessageApproved outcomes", func(t *testing.T) {
		t.Parallel()
		hs := buildUnitHandshake(t, channelID, "https://sync.example.com")

		env := newUnitEnv(reader)
		m := &join{
			id:         channelID[:],
			invitation: domainshare.LinkInvitation{Fingerprint: owner.fingerprint},
			channel:    hs.scannerCh,
			phase:      PhaseWaiting,
		}

		// Bad ciphertext, bad JSON, unknown kind are ignored.
		NewJoin(env.deps, env.hub, ignoreWarning).receive(t.Context(), m, []byte("not-sealed"))
		NewJoin(env.deps, env.hub, ignoreWarning).receive(t.Context(), m, hs.displayerCh.Seal([]byte("{bad")))
		NewJoin(env.deps, env.hub, ignoreWarning).receive(t.Context(), m, hs.displayerCh.Seal(syncformat.New().EncodeLinkMessage(domainshare.LinkMessage{Kind: domainshare.MessageJoin})))
		if m.hasFinished || m.phase != PhaseWaiting {
			t.Fatalf("invalid messages changed state: phase=%s finished=%v", m.phase, m.hasFinished)
		}

		// Approved with GetInvitationOwner error -> PhaseFailed, AcceptInvitation not called.
		sealApproved := func(ch *identity.LinkChannel) []byte {
			return ch.Seal(syncformat.New().EncodeLinkMessage(domainshare.LinkMessage{
				Kind:       domainshare.MessageApproved,
				Invitation: "inv-payload",
			}))
		}
		env.receiver.ownerErr = sentinel
		NewJoin(env.deps, env.hub, ignoreWarning).receive(t.Context(), m, sealApproved(hs.displayerCh))
		if !m.hasFinished || m.phase != PhaseFailed || !errors.Is(m.failure, sentinel) || env.receiver.acceptCalls != 0 {
			t.Fatalf("ownerErr: phase=%s err=%v acceptCalls=%d", m.phase, m.failure, env.receiver.acceptCalls)
		}

		// Approved with owner fingerprint mismatch -> PhaseFailed + ErrLinkMismatch.
		env2 := newUnitEnv(reader)
		env2.receiver.owner = "OTHER-OWNER-FP"
		m2 := &join{id: channelID[:], invitation: domainshare.LinkInvitation{Fingerprint: owner.fingerprint}, channel: hs.scannerCh, phase: PhaseWaiting}
		NewJoin(env2.deps, env2.hub, ignoreWarning).receive(t.Context(), m2, sealApproved(hs.displayerCh))
		if m2.phase != PhaseFailed || !errors.Is(m2.failure, domainshare.ErrLinkMismatch) || env2.receiver.acceptCalls != 0 {
			t.Fatalf("mismatch: phase=%s err=%v acceptCalls=%d", m2.phase, m2.failure, env2.receiver.acceptCalls)
		}

		// Approved with AcceptInvitation error -> PhaseFailed + error.
		env3 := newUnitEnv(reader)
		env3.receiver.owner = owner.fingerprint
		env3.receiver.acceptErr = sentinel
		m3 := &join{id: channelID[:], invitation: domainshare.LinkInvitation{Fingerprint: owner.fingerprint}, channel: hs.scannerCh, phase: PhaseWaiting}
		var warned error
		NewJoin(env3.deps, env3.hub, func(_ string, err error) { warned = err }).receive(t.Context(), m3, sealApproved(hs.displayerCh))
		if !errors.Is(warned, sentinel) {
			t.Errorf("the log got %v, want the failure", warned)
		}
		if m3.phase != PhaseFailed || !errors.Is(m3.failure, sentinel) || env3.receiver.acceptCalls != 1 {
			t.Fatalf("acceptErr: phase=%s err=%v acceptCalls=%d", m3.phase, m3.failure, env3.receiver.acceptCalls)
		}

		// Approved with matching owner and working accept -> PhaseReceived.
		env4 := newUnitEnv(reader)
		env4.receiver.owner = owner.fingerprint
		m4 := &join{id: channelID[:], invitation: domainshare.LinkInvitation{Fingerprint: owner.fingerprint}, channel: hs.scannerCh, phase: PhaseWaiting}
		NewJoin(env4.deps, env4.hub, ignoreWarning).receive(t.Context(), m4, sealApproved(hs.displayerCh))
		if m4.phase != PhaseReceived || m4.failure != nil || env4.receiver.gotOwnerText != "inv-payload" || env4.receiver.gotAcceptText != "inv-payload" {
			t.Fatalf("received: phase=%s err=%v ownerText=%q acceptText=%q", m4.phase, m4.failure, env4.receiver.gotOwnerText, env4.receiver.gotAcceptText)
		}

		// finishJoin is idempotent.
		finishJoin(env4.hub, m4, PhaseExpired, sentinel)
		if m4.phase != PhaseReceived || m4.failure != nil {
			t.Fatalf("finishJoin overwrote phase: phase=%s err=%v", m4.phase, m4.failure)
		}
	})
}
