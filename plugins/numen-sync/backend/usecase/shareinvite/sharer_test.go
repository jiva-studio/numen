package shareinvite

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/relay"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/healthkeytest"
)

type relaySendCall struct {
	channelID []byte
	to        relay.Side
	body      []byte
}

type relayWaitCall struct {
	channelID []byte
	reader    relay.Side
	afterSeq  uint32
	wait      time.Duration
}

type unitRelay struct {
	mu          sync.Mutex
	createFn    func(ctx context.Context) (relay.Channel, error)
	sendFn      func(ctx context.Context, channelID []byte, to relay.Side, body []byte) (uint32, error)
	waitFn      func(ctx context.Context, channelID []byte, reader relay.Side, afterSeq uint32, wait time.Duration) (relay.Messages, error)
	closeFn     func(ctx context.Context, channelID []byte) error
	sendCalls   []relaySendCall
	waitCalls   []relayWaitCall
	closeCalls  [][]byte
	nextSendSeq uint32
}

func (r *unitRelay) CreateChannel(ctx context.Context) (relay.Channel, error) {
	if r.createFn != nil {
		return r.createFn(ctx)
	}
	return relay.Channel{ID: bytes.Repeat([]byte{0x42}, idSize), ExpiresAt: time.Date(2026, 6, 16, 12, 0, 0, 0, time.UTC)}, nil
}

func (r *unitRelay) SendMessage(ctx context.Context, channelID []byte, to relay.Side, body []byte) (uint32, error) {
	r.mu.Lock()
	r.sendCalls = append(r.sendCalls, relaySendCall{channelID: bytes.Clone(channelID), to: to, body: bytes.Clone(body)})
	r.nextSendSeq++
	seq := r.nextSendSeq
	fn := r.sendFn
	r.mu.Unlock()
	if fn != nil {
		return fn(ctx, channelID, to, body)
	}
	return seq, nil
}

func (r *unitRelay) WaitMessages(ctx context.Context, channelID []byte, reader relay.Side, afterSeq uint32, wait time.Duration) (relay.Messages, error) {
	r.mu.Lock()
	r.waitCalls = append(r.waitCalls, relayWaitCall{channelID: bytes.Clone(channelID), reader: reader, afterSeq: afterSeq, wait: wait})
	fn := r.waitFn
	r.mu.Unlock()
	if fn != nil {
		return fn(ctx, channelID, reader, afterSeq, wait)
	}
	return relay.Messages{IsClosed: true}, nil
}

func (r *unitRelay) CloseChannel(ctx context.Context, channelID []byte) error {
	r.mu.Lock()
	r.closeCalls = append(r.closeCalls, bytes.Clone(channelID))
	fn := r.closeFn
	r.mu.Unlock()
	if fn != nil {
		return fn(ctx, channelID)
	}
	return nil
}

type unitHealth struct {
	mu           sync.Mutex
	reported     []health.Item
	cleared      []string
	reportErr    error
	clearErr     error
	lastClearCtx error
}

func (h *unitHealth) Report(_ context.Context, item health.Item) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.reported = append(h.reported, item)
	return h.reportErr
}

func (h *unitHealth) Clear(ctx context.Context, key string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.cleared = append(h.cleared, key)
	h.lastClearCtx = ctx.Err()
	return h.clearErr
}

type unitClock struct {
	mu     sync.Mutex
	now    time.Time
	waitFn func(ctx context.Context, d time.Duration) error
	waits  []time.Duration
}

func (c *unitClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *unitClock) Wait(ctx context.Context, d time.Duration) error {
	c.mu.Lock()
	c.waits = append(c.waits, d)
	fn := c.waitFn
	c.mu.Unlock()
	if fn != nil {
		return fn(ctx, d)
	}
	return nil
}

type unitIdentity struct {
	id      session.Identity
	err     error
	signErr error
}

func (i *unitIdentity) GetPublicIdentity(_ context.Context) (session.Identity, error) {
	if i.err != nil {
		return session.Identity{}, i.err
	}
	return i.id, nil
}

func (i *unitIdentity) SignAsDevice(_ context.Context, message []byte) ([]byte, error) {
	if i.signErr != nil {
		return nil, i.signErr
	}
	return slices.Clone(message), nil
}

type unitDevice struct {
	name string
}

func (d *unitDevice) GetName() string { return d.name }

type shareCall struct {
	vault  domain.VaultID
	folder string
	code   string
	label  string
}

type unitFolderSharer struct {
	checkErr     error
	vaultName    string
	vaultNameErr error
	shareFn      func(ctx context.Context, id domain.VaultID, folder, code, label string) (string, error)
	calls        []shareCall
}

func (s *unitFolderSharer) CheckShareable(_ context.Context, _ domain.VaultID, _ string) error {
	return s.checkErr
}

func (s *unitFolderSharer) GetVaultName(_ context.Context, _ domain.VaultID) (string, error) {
	if s.vaultNameErr != nil {
		return "", s.vaultNameErr
	}
	return s.vaultName, nil
}

func (s *unitFolderSharer) ShareWithReader(ctx context.Context, id domain.VaultID, folder, code, label string) (string, error) {
	s.calls = append(s.calls, shareCall{vault: id, folder: folder, code: code, label: label})
	if s.shareFn != nil {
		return s.shareFn(ctx, id, folder, code, label)
	}
	return "invited-token", nil
}

type unitReceiver struct {
	owner         string
	ownerErr      error
	acceptErr     error
	gotOwnerText  string
	gotAcceptText string
	acceptCalls   int
}

func (r *unitReceiver) GetInvitationOwner(_ context.Context, text string) (string, error) {
	r.gotOwnerText = text
	if r.ownerErr != nil {
		return "", r.ownerErr
	}
	return r.owner, nil
}

func (r *unitReceiver) AcceptInvitation(_ context.Context, text string) error {
	r.acceptCalls++
	r.gotAcceptText = text
	return r.acceptErr
}

type unitFailRandom struct {
	err error
}

func (r unitFailRandom) Read(_ []byte) (int, error) { return 0, r.err }

type unitPerson struct {
	chain       []byte
	fingerprint string
	deviceKey   []byte
}

func newUnitPerson(t *testing.T) unitPerson {
	t.Helper()
	at := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	words, err := identity.NewRecoveryWords(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	recovery, err := words.DeriveRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	chain, err := identity.NewChain(recovery, keys, at)
	if err != nil {
		t.Fatal(err)
	}
	dev, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	chain, err = chain.AppendDevice(recovery, dev.Public(), "Device", at.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	return unitPerson{
		chain:       chain.Bytes(),
		fingerprint: chain.Root().Fingerprint().String(),
		deviceKey:   dev.Public().Sign,
	}
}

type unitHandshake struct {
	displayer   *identity.LinkDisplayer
	scanner     *identity.LinkScanner
	payload     identity.LinkPayload
	first       []byte
	reply       []byte
	displayerCh *identity.LinkChannel
	scannerCh   *identity.LinkChannel
}

func buildUnitHandshake(t *testing.T, channelID [idSize]byte, server string) unitHandshake {
	t.Helper()
	displayer, payload, err := identity.NewLinkDisplayer(rand.Reader, channelID, server)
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
	scannerCh, err := scanner.Accept(reply)
	if err != nil {
		t.Fatal(err)
	}
	return unitHandshake{
		displayer: displayer, scanner: scanner, payload: payload,
		first: first, reply: reply, displayerCh: displayerCh, scannerCh: scannerCh,
	}
}

type unitEnv struct {
	relay    *unitRelay
	health   *unitHealth
	clock    *unitClock
	identity *unitIdentity
	device   *unitDevice
	sharing  *unitFolderSharer
	receiver *unitReceiver
	hub      *Hub
	deps     Deps
}

func newUnitEnv(person unitPerson) *unitEnv {
	rel := &unitRelay{}
	hlth := &unitHealth{}
	clk := &unitClock{now: time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)}
	ident := &unitIdentity{id: session.Identity{DeviceSignKey: person.deviceKey, Chain: person.chain}}
	dev := &unitDevice{name: "Workstation"}
	sharing := &unitFolderSharer{vaultName: "My Vault"}
	recv := &unitReceiver{}
	hub := NewHub()
	deps := Deps{
		Relay:         rel,
		Health:        hlth,
		Clock:         clk,
		Identity:      ident,
		Device:        dev,
		Sharing:       sharing,
		Receiving:     recv,
		Links:         syncformat.New(),
		Random:        rand.Reader,
		Server:        "https://sync.example.com",
		IsSameAddress: func(a, b string) bool { return a == b },
	}
	return &unitEnv{
		relay: rel, health: hlth, clock: clk, identity: ident,
		device: dev, sharing: sharing, receiver: recv, hub: hub, deps: deps,
	}
}

func ignoreWarning(string, error) {}

func TestWatchOfferStopsOnExitConditions(t *testing.T) {
	t.Parallel()
	owner := newUnitPerson(t)
	channelID := [idSize]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	key := hex.EncodeToString(channelID[:])

	t.Run("exits immediately when context is canceled and clears health with uncanceled context", func(t *testing.T) {
		t.Parallel()
		env := newUnitEnv(owner)
		o := &offer{id: channelID[:], expiresAt: env.clock.now.Add(time.Hour), request: &domainshare.LinkRequest{Name: "Phone"}}
		env.hub.offers[key] = o
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		newOffers(env.deps, env.hub).watch(ctx, o)

		if len(env.relay.waitCalls) != 0 {
			t.Fatalf("waitCalls = %d, want 0", len(env.relay.waitCalls))
		}
		if !o.isDone || o.request != nil {
			t.Fatalf("offer after finishOffer: isDone=%v request=%v", o.isDone, o.request)
		}
		if _, exists := env.hub.offers[key]; exists {
			t.Fatalf("offer still present in hub after finishOffer")
		}
		if len(env.health.cleared) != 1 || env.health.cleared[0] != HealthKey || env.health.lastClearCtx != nil {
			t.Fatalf("health cleared=%v ctxErr=%v, want [%s] with nil ctxErr", env.health.cleared, env.health.lastClearCtx, HealthKey)
		}
	})

	t.Run("exits immediately when expired or already done, enters loop at exact expiry boundary", func(t *testing.T) {
		t.Parallel()
		env := newUnitEnv(owner)
		expired := &offer{id: channelID[:], expiresAt: env.clock.now.Add(-time.Second)}
		env.hub.offers[key] = expired
		newOffers(env.deps, env.hub).watch(t.Context(), expired)
		if len(env.relay.waitCalls) != 0 {
			t.Fatalf("expired waitCalls = %d, want 0", len(env.relay.waitCalls))
		}

		env2 := newUnitEnv(owner)
		doneOffer := &offer{id: channelID[:], expiresAt: env2.clock.now.Add(time.Hour), isDone: true}
		env2.hub.offers[key] = doneOffer
		newOffers(env2.deps, env2.hub).watch(t.Context(), doneOffer)
		if len(env2.relay.waitCalls) != 0 {
			t.Fatalf("done waitCalls = %d, want 0", len(env2.relay.waitCalls))
		}

		env3 := newUnitEnv(owner)
		exact := &offer{id: channelID[:], expiresAt: env3.clock.now}
		env3.hub.offers[key] = exact
		newOffers(env3.deps, env3.hub).watch(t.Context(), exact)
		if len(env3.relay.waitCalls) != 1 {
			t.Fatalf("exact boundary waitCalls = %d, want 1", len(env3.relay.waitCalls))
		}
	})

	t.Run("stops on ErrChannelGone without waiting, retries on transient error, stops when Clock.Wait fails", func(t *testing.T) {
		t.Parallel()
		sentinel := errors.New("network blip")

		envClosed := newUnitEnv(owner)
		envClosed.relay.waitFn = func(_ context.Context, _ []byte, _ relay.Side, _ uint32, _ time.Duration) (relay.Messages, error) {
			return relay.Messages{}, relay.ErrChannelGone
		}
		oClosed := &offer{id: channelID[:], expiresAt: envClosed.clock.now.Add(time.Hour)}
		envClosed.hub.offers[key] = oClosed
		newOffers(envClosed.deps, envClosed.hub).watch(t.Context(), oClosed)
		if len(envClosed.relay.waitCalls) != 1 || len(envClosed.clock.waits) != 0 {
			t.Fatalf("ErrChannelGone calls = (wait:%d, sleep:%d), want (1, 0)", len(envClosed.relay.waitCalls), len(envClosed.clock.waits))
		}

		envRetry := newUnitEnv(owner)
		envRetry.deps.Random = bytes.NewReader(make([]byte, 64))
		calls := 0
		envRetry.relay.waitFn = func(_ context.Context, _ []byte, _ relay.Side, _ uint32, _ time.Duration) (relay.Messages, error) {
			calls++
			if calls == 1 {
				return relay.Messages{}, sentinel
			}
			return relay.Messages{IsClosed: true}, nil
		}
		oRetry := &offer{id: channelID[:], expiresAt: envRetry.clock.now.Add(time.Hour)}
		envRetry.hub.offers[key] = oRetry
		newOffers(envRetry.deps, envRetry.hub).watch(t.Context(), oRetry)
		if len(envRetry.relay.waitCalls) != 2 || len(envRetry.clock.waits) != 1 || envRetry.clock.waits[0] != firstWait {
			t.Fatalf("retry calls = (wait:%d, sleeps:%v), want (2, [%v])", len(envRetry.relay.waitCalls), envRetry.clock.waits, firstWait)
		}

		envWaitFail := newUnitEnv(owner)
		envWaitFail.relay.waitFn = func(_ context.Context, _ []byte, _ relay.Side, _ uint32, _ time.Duration) (relay.Messages, error) {
			return relay.Messages{}, sentinel
		}
		envWaitFail.clock.waitFn = func(_ context.Context, _ time.Duration) error { return context.Canceled }
		oWaitFail := &offer{id: channelID[:], expiresAt: envWaitFail.clock.now.Add(time.Hour)}
		envWaitFail.hub.offers[key] = oWaitFail
		newOffers(envWaitFail.deps, envWaitFail.hub).watch(t.Context(), oWaitFail)
		if len(envWaitFail.relay.waitCalls) != 1 || len(envWaitFail.clock.waits) != 1 {
			t.Fatalf("wait fail calls = (wait:%d, sleeps:%d), want (1, 1)", len(envWaitFail.relay.waitCalls), len(envWaitFail.clock.waits))
		}
	})

	t.Run("tracks max sequence across polls and uses Displayer side with waitFor", func(t *testing.T) {
		t.Parallel()
		env := newUnitEnv(owner)
		poll := 0
		env.relay.waitFn = func(_ context.Context, _ []byte, _ relay.Side, _ uint32, _ time.Duration) (relay.Messages, error) {
			poll++
			if poll == 1 {
				return relay.Messages{Messages: []relay.Message{{Seq: 5, Body: []byte("bad")}, {Seq: 3, Body: []byte("bad")}}}, nil
			}
			return relay.Messages{IsClosed: true}, nil
		}
		displayer, _, err := identity.NewLinkDisplayer(rand.Reader, channelID, env.deps.Server)
		if err != nil {
			t.Fatal(err)
		}
		o := &offer{id: channelID[:], expiresAt: env.clock.now.Add(time.Hour), displayer: displayer}
		env.hub.offers[key] = o

		newOffers(env.deps, env.hub).watch(t.Context(), o)

		if len(env.relay.waitCalls) != 2 {
			t.Fatalf("waitCalls = %d, want 2", len(env.relay.waitCalls))
		}
		if env.relay.waitCalls[0].reader != relay.Displayer || env.relay.waitCalls[0].afterSeq != 0 || env.relay.waitCalls[0].wait != waitFor {
			t.Fatalf("first waitCall = %+v", env.relay.waitCalls[0])
		}
		if env.relay.waitCalls[1].afterSeq != 5 {
			t.Fatalf("second waitCall afterSeq = %d, want 5", env.relay.waitCalls[1].afterSeq)
		}
	})
}

func TestSharer_BindReadAndHealthReporting(t *testing.T) {
	t.Parallel()
	owner := newUnitPerson(t)
	reader := newUnitPerson(t)
	reader2 := newUnitPerson(t)
	channelID := [idSize]byte{10, 20, 30, 40, 50, 60, 70, 80, 90, 100, 110, 120, 130, 140, 150, 160}
	key := hex.EncodeToString(channelID[:])

	t.Run("bind rejects bad first message and SendMessage error, succeeds on valid handshake", func(t *testing.T) {
		t.Parallel()
		env := newUnitEnv(owner)
		displayer, payload, err := identity.NewLinkDisplayer(rand.Reader, channelID, env.deps.Server)
		if err != nil {
			t.Fatal(err)
		}
		o := &offer{id: channelID[:], vault: "v1", folder: "Docs", name: "My Vault", owner: owner.fingerprint, displayer: displayer}

		// Invalid first message does not send or bind.
		newOffers(env.deps, env.hub).receive(t.Context(), o, []byte("corrupt"))
		if o.channel != nil || len(env.relay.sendCalls) != 0 {
			t.Fatalf("after corrupt first: channel=%v sendCalls=%d", o.channel, len(env.relay.sendCalls))
		}

		// Valid first message when SendMessage fails leaves channel nil.
		_, first, err := identity.NewLinkScanner(rand.Reader, payload)
		if err != nil {
			t.Fatal(err)
		}
		env.relay.sendFn = func(_ context.Context, _ []byte, _ relay.Side, _ []byte) (uint32, error) {
			return 0, errors.New("send failed")
		}
		newOffers(env.deps, env.hub).receive(t.Context(), o, first)
		if o.channel != nil || len(env.relay.sendCalls) != 1 {
			t.Fatalf("after failed send: channel=%v sendCalls=%d", o.channel, len(env.relay.sendCalls))
		}

		// Valid first message with working relay binds channel and sends reply to Scanner.
		displayer2, payload2, err := identity.NewLinkDisplayer(rand.Reader, channelID, env.deps.Server)
		if err != nil {
			t.Fatal(err)
		}
		scanner2, first2, err := identity.NewLinkScanner(rand.Reader, payload2)
		if err != nil {
			t.Fatal(err)
		}
		o2 := &offer{id: channelID[:], vault: "v1", folder: "Docs", name: "My Vault", owner: owner.fingerprint, displayer: displayer2}
		env.relay.sendFn = nil
		env.relay.sendCalls = nil

		newOffers(env.deps, env.hub).receive(t.Context(), o2, first2)
		if o2.channel == nil || len(env.relay.sendCalls) != 1 || env.relay.sendCalls[0].to != relay.Scanner {
			t.Fatalf("after valid bind: channel=%v sendCalls=%+v", o2.channel, env.relay.sendCalls)
		}
		if _, err := scanner2.Accept(env.relay.sendCalls[0].body); err != nil {
			t.Fatalf("scanner failed to accept reply: %v", err)
		}
	})

	t.Run("read ignores bad ciphertext, bad JSON, wrong kind, bad chain, and second join; accepts first valid join", func(t *testing.T) {
		t.Parallel()
		env := newUnitEnv(owner)
		hs := buildUnitHandshake(t, channelID, env.deps.Server)
		o := &offer{
			id: channelID[:], vault: "v1", folder: "", name: "Root Vault",
			owner: owner.fingerprint, channel: hs.displayerCh,
		}
		env.hub.offers[key] = o

		// Bad ciphertext.
		newOffers(env.deps, env.hub).receive(t.Context(), o, []byte("not-sealed"))
		if o.request != nil {
			t.Fatalf("expected nil request on bad ciphertext")
		}

		// Bad JSON.
		newOffers(env.deps, env.hub).receive(t.Context(), o, hs.scannerCh.Seal([]byte("{bad-json")))
		if o.request != nil {
			t.Fatalf("expected nil request on bad JSON")
		}

		// Wrong message kind.
		wrongKind := hs.scannerCh.Seal(syncformat.New().EncodeLinkMessage(domainshare.LinkMessage{
			Kind: domainshare.MessageApproved, Chain: reader.chain, Name: "Phone",
		}))
		newOffers(env.deps, env.hub).receive(t.Context(), o, wrongKind)
		if o.request != nil {
			t.Fatalf("expected nil request on wrong kind")
		}

		// Invalid chain bytes.
		badChain := hs.scannerCh.Seal(syncformat.New().EncodeLinkMessage(domainshare.LinkMessage{
			Kind: domainshare.MessageJoin, Chain: []byte("corrupt-chain"), Name: "Phone",
		}))
		newOffers(env.deps, env.hub).receive(t.Context(), o, badChain)
		if o.request != nil {
			t.Fatalf("expected nil request on corrupt chain")
		}

		// Valid join sets request and reports health warning using vault name label when folder is empty.
		validJoin := hs.scannerCh.Seal(syncformat.New().EncodeLinkMessage(domainshare.LinkMessage{
			Kind: domainshare.MessageJoin, Chain: reader.chain, Name: "  Anna\tLaptop  ",
		}))
		newOffers(env.deps, env.hub).receive(t.Context(), o, validJoin)
		if o.request == nil {
			t.Fatal("expected request to be set")
		}
		wantCode := hs.displayerCh.GetCodeFor(owner.fingerprint, reader.fingerprint)
		if o.request.Name != "AnnaLaptop" || o.request.Fingerprint != reader.fingerprint || o.request.Code != wantCode || o.isRequestBusy {
			t.Fatalf("request = %+v, want name=AnnaLaptop fp=%s code=%s isBusy=false", o.request, reader.fingerprint, wantCode)
		}
		if len(env.health.reported) != 1 {
			t.Fatalf("health reported = %d, want 1", len(env.health.reported))
		}
		item := env.health.reported[0]
		if item.Key != HealthKey || !healthkeytest.IsValid(item.Key) || item.Severity != health.Warning ||
			item.Params["device"] != "AnnaLaptop" || item.Params["folder"] != "Root Vault" || item.Params["code"] != wantCode {
			t.Fatalf("health item = %+v", item)
		}

		// Second valid join does not overwrite existing request.
		secondJoin := hs.scannerCh.Seal(syncformat.New().EncodeLinkMessage(domainshare.LinkMessage{
			Kind: domainshare.MessageJoin, Chain: reader2.chain, Name: "Second Device",
		}))
		newOffers(env.deps, env.hub).receive(t.Context(), o, secondJoin)
		if o.request.Fingerprint != reader.fingerprint || o.request.Name != "AnnaLaptop" {
			t.Fatalf("second join overwrote request: %+v", o.request)
		}
	})

	t.Run("listRequests, getLabel, and reportWaiting error handling", func(t *testing.T) {
		t.Parallel()
		env := newUnitEnv(owner)
		env.health.reportErr = errors.New("report failed")
		env.health.clearErr = errors.New("clear failed")

		env.hub.offers["no-req"] = &offer{id: []byte{1}, vault: "v1", folder: "F1", name: "V1"}
		env.hub.offers["done"] = &offer{id: []byte{2}, vault: "v1", folder: "F2", name: "V1", isDone: true, request: &domainshare.LinkRequest{Name: "Done"}}
		env.hub.offers["active"] = &offer{
			id: []byte{3}, vault: "v2", folder: "Recipes", name: "V2",
			request: &domainshare.LinkRequest{Name: "Tablet", Fingerprint: "FP-1", Code: "123-456"},
		}

		reqs := listRequests(env.hub)
		if len(reqs) != 1 {
			t.Fatalf("listRequests = %+v, want 1 item", reqs)
		}
		if reqs[0].ID != "active" || reqs[0].VaultID != "v2" || reqs[0].Folder != "Recipes" || reqs[0].Label != "Recipes" ||
			reqs[0].DeviceName != "Tablet" || reqs[0].Fingerprint != "FP-1" || reqs[0].Code != "123-456" {
			t.Fatalf("request = %+v", reqs[0])
		}

		// reportWaiting with active request calls Report (and tolerates error).
		newOffers(env.deps, env.hub).reportWaiting(t.Context())
		if len(env.health.reported) != 1 || env.health.reported[0].Params["device"] != "Tablet" || env.health.reported[0].Params["folder"] != "Recipes" {
			t.Fatalf("reported = %+v", env.health.reported)
		}

		// Marking done leaves zero requests -> reportWaiting calls Clear (and tolerates error).
		env.hub.offers["active"].isDone = true
		newOffers(env.deps, env.hub).reportWaiting(t.Context())
		if len(env.health.cleared) != 1 || env.health.cleared[0] != HealthKey {
			t.Fatalf("cleared = %+v, want [%s]", env.health.cleared, HealthKey)
		}
	})
}

func TestSharer_ShortensALongDeviceNameAndFolderInTheHealthItem(t *testing.T) {
	t.Parallel()
	env := newUnitEnv(newUnitPerson(t))
	env.hub.offers["active"] = &offer{
		id: []byte{3}, vault: "v2", folder: "Recipes " + strings.Repeat("of the garden ", 14), name: "V2",
		request: &domainshare.LinkRequest{Name: "Tablet " + strings.Repeat("a", 113), Fingerprint: "FP-1", Code: "123-456"},
	}

	newOffers(env.deps, env.hub).reportWaiting(t.Context())

	if len(env.health.reported) != 1 {
		t.Fatalf("reported = %+v, want one item", env.health.reported)
	}
	params := env.health.reported[0].Params
	if device := params["device"]; utf8.RuneCountInString(device) > maxHealthName || !strings.HasPrefix(device, "Tablet aaa") || !strings.HasSuffix(device, "…") {
		t.Errorf("device = %q, want the start of the name in at most %d characters", device, maxHealthName)
	}
	if folder := params["folder"]; utf8.RuneCountInString(folder) > maxHealthName || !strings.HasPrefix(folder, "Recipes of the garden") {
		t.Errorf("folder = %q, want the start of the name in at most %d characters", folder, maxHealthName)
	}
}

func failRelayAndStopAtFourthWait(env *unitEnv) {
	env.deps.Random = bytes.NewReader(make([]byte, 64))
	env.relay.waitFn = func(context.Context, []byte, relay.Side, uint32, time.Duration) (relay.Messages, error) {
		return relay.Messages{}, errors.New("the relay is away")
	}
	waits := 0
	env.clock.waitFn = func(context.Context, time.Duration) error {
		if waits++; waits == 4 {
			return context.Canceled
		}
		return nil
	}
}

func checkWaitsGrow(t *testing.T, waits []time.Duration) {
	t.Helper()
	if len(waits) < 2 {
		t.Fatalf("waits = %v, want more than one", waits)
	}
	for i := 1; i < len(waits); i++ {
		if waits[i] <= waits[i-1] {
			t.Fatalf("waits = %v, want each longer than the one before", waits)
		}
	}
}

func TestOffers_Watch_RelayFailsInARow_WaitsLongerEachTime(t *testing.T) {
	t.Parallel()
	env := newUnitEnv(newUnitPerson(t))
	failRelayAndStopAtFourthWait(env)
	o := &offer{id: bytes.Repeat([]byte{7}, idSize), expiresAt: env.clock.now.Add(time.Hour)}
	env.hub.offers[hex.EncodeToString(o.id)] = o

	newOffers(env.deps, env.hub).watch(t.Context(), o)

	checkWaitsGrow(t, env.clock.waits)
}

func TestJoin_Watch_RelayFailsInARow_WaitsLongerEachTime(t *testing.T) {
	t.Parallel()
	env := newUnitEnv(newUnitPerson(t))
	failRelayAndStopAtFourthWait(env)
	mine := &join{id: bytes.Repeat([]byte{8}, idSize), invitation: domainshare.LinkInvitation{ExpiresAt: env.clock.now.Add(time.Hour)}, phase: PhaseConnecting}

	NewJoin(env.deps, env.hub, ignoreWarning).watch(t.Context(), mine)

	checkWaitsGrow(t, env.clock.waits)
}

func TestOffers_Watch_ServerNamesAWait_WaitsIt(t *testing.T) {
	t.Parallel()
	env := newUnitEnv(newUnitPerson(t))
	env.relay.waitFn = func(context.Context, []byte, relay.Side, uint32, time.Duration) (relay.Messages, error) {
		return relay.Messages{}, session.RateLimitedError{RetryAfter: time.Minute, Cause: errors.New("too many link calls")}
	}
	env.clock.waitFn = func(context.Context, time.Duration) error { return context.Canceled }
	o := &offer{id: bytes.Repeat([]byte{9}, idSize), expiresAt: env.clock.now.Add(time.Hour)}
	env.hub.offers[hex.EncodeToString(o.id)] = o

	newOffers(env.deps, env.hub).watch(t.Context(), o)

	if len(env.clock.waits) != 1 || env.clock.waits[0] != time.Minute {
		t.Errorf("waits = %v, want the minute the server named", env.clock.waits)
	}
}

const firstWait = 500 * time.Millisecond
