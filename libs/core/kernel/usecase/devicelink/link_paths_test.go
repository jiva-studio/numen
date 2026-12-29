package devicelink

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

var errFaulty = errors.New("the identity record failed")

type brokenRandom struct{}

func (brokenRandom) Read([]byte) (int, error) { return 0, errFaulty }

// faultyRecord is an identity record whose answers a test replaces: an error, the state it reads or the state an
// adoption makes.
type faultyRecord struct {
	IdentityRecord
	read, adopt, write, absent error
	state, adopted             *identitylib.State
	isRevoked                  bool
}

func (r faultyRecord) ReadState(ctx context.Context) (identitylib.State, error) {
	if r.read != nil {
		return identitylib.State{}, r.read
	}
	if r.state != nil {
		return *r.state, nil
	}
	return r.IdentityRecord.ReadState(ctx)
}

func (r faultyRecord) ReadIdentity(ctx context.Context) (identitydomain.Identity, error) {
	me, err := r.IdentityRecord.ReadIdentity(ctx)
	me.IsRevoked = me.IsRevoked || r.isRevoked
	return me, err
}

func (r faultyRecord) CheckReplaceable(ctx context.Context) error {
	if r.absent != nil {
		return r.absent
	}
	return r.IdentityRecord.CheckReplaceable(ctx)
}

func (r faultyRecord) AdoptChain(ctx context.Context, state identitylib.State, chain identitylib.Chain) (identitylib.State, error) {
	if r.adopt != nil {
		return identitylib.State{}, r.adopt
	}
	if r.adopted != nil {
		return *r.adopted, nil
	}
	return r.IdentityRecord.AdoptChain(ctx, state, chain)
}

func (r faultyRecord) WriteJoined(ctx context.Context, record identitylib.Record, chain identitylib.Chain) error {
	if r.write != nil {
		return r.write
	}
	return r.IdentityRecord.WriteJoined(ctx, record, chain)
}

func getStart() time.Time { return time.Date(2026, time.November, 22, 12, 0, 0, 0, time.UTC) }

func newEmptyRecord() IdentityRecord {
	deps := identity.NewDeps(&memKeyStore{keys: map[string]string{}}, staticDeviceName{name: "Phone"}, testsupport.NewClockAt(getStart()), testsupport.GetMachineEntropy()).
		WithChains(&memChainStore{})
	return identity.NewStoredIdentity(deps)
}

func newKey(t *testing.T) identitylib.DeviceKey {
	t.Helper()
	key, err := identitylib.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// account is a host with an identity, a device that joins it and the chain that lists that device.
type account struct {
	record    IdentityRecord
	state     identitylib.State
	keys      identitylib.AccountKeys
	joiner    identitylib.DeviceKey
	joined    identitylib.Chain
	clock     *testsupport.ManualClock
	hostEnd   linkEnd
	joinerEnd linkEnd
	store     *linkStore
	revokes   *revokeStore
	signal    *changeSignal
	deps      Deps
}

func newAccount(t *testing.T) *account {
	t.Helper()
	record, state := createIdentity(t, getStart())
	keys, err := state.OpenAccountKeys()
	if err != nil {
		t.Fatal(err)
	}
	joiner := newKey(t)
	joined, err := state.Chain.AppendDevice(state.Record.Device, joiner.Public(), "Phone", getStart())
	if err != nil {
		t.Fatal(err)
	}
	hostEnd, joinerEnd := newChannelPair(t)
	clock := testsupport.NewClockAt(getStart())
	signal := &changeSignal{}
	store, revokes := newLinkStore(signal), newRevokeStore(signal)
	return &account{
		record: record, state: state, keys: keys, joiner: joiner, joined: joined, clock: clock,
		hostEnd: hostEnd, joinerEnd: joinerEnd, store: store, revokes: revokes, signal: signal,
		deps: Deps{
			record: record, names: staticDeviceName{name: "Laptop"}, clock: clock, random: rand.Reader, links: store, revokes: revokes,
			answerers: noAnswerers{},
		},
	}
}

func (a *account) withRecord(record IdentityRecord) Deps {
	deps := a.deps
	deps.record = record
	return deps
}

func newChannelPair(t *testing.T) (linkEnd, linkEnd) {
	t.Helper()
	displayer, payload, err := identitylib.NewLinkDisplayer(rand.Reader, [16]byte{1}, "")
	if err != nil {
		t.Fatal(err)
	}
	scanner, first, err := identitylib.NewLinkScanner(rand.Reader, payload)
	if err != nil {
		t.Fatal(err)
	}
	shown := &displayerEnd{displayer: displayer}
	reply, err := shown.accept(first)
	if err != nil {
		t.Fatal(err)
	}
	scanned := &scannerEnd{scanner: scanner}
	if _, err := scanned.accept(reply); err != nil {
		t.Fatal(err)
	}
	return shown, scanned
}

func (a *account) startJoiner(phase identitydomain.LinkPhase) *pendingLink {
	link := &pendingLink{
		progress: identitydomain.LinkProgress{Role: identitydomain.LinkRoleJoiner, Phase: phase, StartedAt: getStart()},
		end:      a.joinerEnd, record: identitylib.Record{Device: a.joiner},
	}
	a.store.current = link
	return link
}

func (a *account) startHost(phase identitydomain.LinkPhase) *pendingLink {
	link := &pendingLink{
		progress: identitydomain.LinkProgress{Role: identitydomain.LinkRoleHost, Phase: phase, StartedAt: getStart(), PeerName: "Phone"},
		end:      a.hostEnd, peer: a.joiner.Public(), chain: a.joined,
	}
	a.store.current = link
	return link
}

func (a *account) wrapFor(t *testing.T, keys identitylib.AccountKeys, device identitylib.DeviceKey) []byte {
	t.Helper()
	wrapped, err := keys.WrapForDevice(device.Public())
	if err != nil {
		t.Fatal(err)
	}
	return wrapped.Bytes()
}

func readSent(t *testing.T, link *pendingLink, other linkEnd) [][]byte {
	t.Helper()
	var sent [][]byte
	for _, item := range link.outbox.Items {
		plain, err := other.open(item.Blob)
		if err != nil {
			t.Fatalf("a blob does not open: %v", err)
		}
		sent = append(sent, plain)
	}
	return sent
}

func TestAJoinWithAnEmptyNameIsRead(t *testing.T) {
	device := newKey(t).Public()

	join, err := decodeJoin(encodeJoin(device, "")[1:])

	if err != nil || join.name != "" || !bytes.Equal(join.device.Sign, device.Sign) {
		t.Errorf("the join is %+v (%v), want the device with no name", join, err)
	}
}

func TestMessagesShorterThanTheyClaimAreNotMessages(t *testing.T) {
	if _, err := decodeJoin(make([]byte, 40)); !errors.Is(err, errBadMessage) {
		t.Errorf("a join of 40 bytes: %v, want errBadMessage", err)
	}
	if _, err := decodeJoin(make([]byte, 10)); !errors.Is(err, errBadMessage) {
		t.Errorf("a join of 10 bytes: %v, want errBadMessage", err)
	}
	if _, err := decodeJoin(make([]byte, 64)); !errors.Is(err, errBadMessage) {
		t.Errorf("a join with no length of the name: %v, want errBadMessage", err)
	}
	if _, _, err := decodeGrant([]byte{2, 'a'}); !errors.Is(err, errBadMessage) {
		t.Errorf("a grant of keys longer than the grant: %v, want errBadMessage", err)
	}
}

func TestDeviceErrorsKeepTheirCause(t *testing.T) {
	cases := map[error]error{
		identitylib.ErrSelfRevoke:    identitydomain.ErrOwnDevice,
		identitylib.ErrUnknownDevice: identitydomain.ErrUnknownDevice,
	}
	for cause, want := range cases {
		if err := mapDeviceError(cause); !errors.Is(err, want) || !errors.Is(err, cause) {
			t.Errorf("%v became %v, want %v with the cause", cause, err, want)
		}
	}
	if err := mapDeviceError(errFaulty); !errors.Is(err, errFaulty) {
		t.Errorf("another error became %v", err)
	}
	if err := mapLinkTextError(errFaulty); !errors.Is(err, errFaulty) {
		t.Errorf("another text error became %v", err)
	}
	if err := mapLinkTextError(identitylib.ErrLinkPayload); !errors.Is(err, identitydomain.ErrLinkText) || !errors.Is(err, identitylib.ErrLinkPayload) {
		t.Errorf("a payload error became %v", err)
	}
}

func TestAGrantTheJoinerCannotUseEndsTheLink(t *testing.T) {
	a := newAccount(t)
	other, _ := createIdentity(t, getStart())
	otherState, err := other.ReadState(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	otherKeys, err := otherState.OpenAccountKeys()
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]func() []byte{
		"no grant":                    func() []byte { return []byte{0x80} },
		"a chain without the joiner":  func() []byte { return getGrantBody(a.wrapFor(t, a.keys, a.joiner), a.state.Chain.Bytes()) },
		"keys that do not parse":      func() []byte { return getGrantBody([]byte("keys"), a.joined.Bytes()) },
		"keys for another device":     func() []byte { return getGrantBody(a.wrapFor(t, a.keys, newKey(t)), a.joined.Bytes()) },
		"the keys of another account": func() []byte { return getGrantBody(a.wrapFor(t, otherKeys, a.joiner), a.joined.Bytes()) },
	}

	for name, grant := range cases {
		a.store = newLinkStore(&changeSignal{})
		link := a.startJoiner(identitydomain.LinkPhaseWaitingForAccept)

		receiveAsJoinerLocked(a.store, link, getStart(), messageGrant, grant())

		if link.progress.Phase != identitydomain.LinkPhaseFailed || link.progress.Reason != identitydomain.LinkReasonInvalid {
			t.Errorf("%s: the link is %+v, want failed as invalid", name, link.progress)
		}
		if sent := readSent(t, link, a.hostEnd); len(sent) != 1 || !bytes.Equal(sent[0], encodeRefuse(identitydomain.LinkReasonStaleChain)) {
			t.Errorf("%s: the joiner sent %v, want one rejection", name, sent)
		}
	}
}

func TestAGrantTheJoinerCanUseShowsTheAccount(t *testing.T) {
	a := newAccount(t)
	link := a.startJoiner(identitydomain.LinkPhaseWaitingForAccept)

	receiveAsJoinerLocked(a.store, link, getStart(), messageGrant, getGrantBody(a.wrapFor(t, a.keys, a.joiner), a.joined.Bytes()))

	if link.progress.Phase != identitydomain.LinkPhaseConfirmAccount || link.progress.AccountFingerprint == "" {
		t.Errorf("the link is %+v, want the account to confirm", link.progress)
	}
}

func TestAGrantAfterTheAccountIsShownIsIgnored(t *testing.T) {
	a := newAccount(t)
	link := a.startJoiner(identitydomain.LinkPhaseConfirmAccount)

	receiveAsJoinerLocked(a.store, link, getStart(), messageGrant, []byte{0x80})

	if link.progress.Phase != identitydomain.LinkPhaseConfirmAccount || len(link.outbox.Items) != 0 {
		t.Errorf("the link is %+v with %d blobs, want it unchanged", link.progress, len(link.outbox.Items))
	}
}

func newInbound(a *account) *PutLinkInbound { return NewPutLinkInbound(a.deps) }

func TestABlobBeforeTheChannelExistsIsDropped(t *testing.T) {
	a := newAccount(t)
	a.store.current = &pendingLink{progress: identitydomain.LinkProgress{
		Role: identitydomain.LinkRoleHost, Phase: identitydomain.LinkPhaseWaitingForChannel, StartedAt: getStart(),
	}}

	if err := newInbound(a).Execute(t.Context(), []byte("blob")); err != nil {
		t.Errorf("the blob failed: %v", err)
	}
}

func TestAnInvalidKeyExchangeReplyIsIgnored(t *testing.T) {
	a := newAccount(t)
	_, payload, err := identitylib.NewLinkDisplayer(rand.Reader, [16]byte{2}, "")
	if err != nil {
		t.Fatal(err)
	}
	scanner, _, err := identitylib.NewLinkScanner(rand.Reader, payload)
	if err != nil {
		t.Fatal(err)
	}
	link := a.startJoiner(identitydomain.LinkPhaseWaitingForAccept)
	link.end = &scannerEnd{scanner: scanner}
	before := a.store.ticker.getVersion()

	if err := newInbound(a).Execute(t.Context(), []byte("not a reply")); err != nil {
		t.Fatal(err)
	}

	if a.store.ticker.getVersion() != before || link.end.isOpen() {
		t.Errorf("the version moved from %d to %d, want no change", before, a.store.ticker.getVersion())
	}
}

func TestABlobThatOpensToNothingIsDropped(t *testing.T) {
	a := newAccount(t)
	link := a.startHost(identitydomain.LinkPhaseWaitingForPeer)

	for name, blob := range map[string][]byte{"an empty message": a.joinerEnd.seal(nil), "noise": []byte("noise")} {
		if err := newInbound(a).Execute(t.Context(), blob); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if link.progress.Phase != identitydomain.LinkPhaseWaitingForPeer {
		t.Errorf("the link is %+v", link.progress)
	}
}

func TestAnEndedLinkIgnoresAMessage(t *testing.T) {
	a := newAccount(t)
	link := a.startHost(identitydomain.LinkPhaseFailed)
	link.progress.Reason = identitydomain.LinkReasonDeclined

	if err := newInbound(a).Execute(t.Context(), a.joinerEnd.seal(encodeRefuse(identitydomain.LinkReasonStaleChain))); err != nil {
		t.Fatal(err)
	}

	if link.progress.Reason != identitydomain.LinkReasonDeclined {
		t.Errorf("the reason is %q, want declined", link.progress.Reason)
	}
}

func TestAnExpiredLinkIgnoresAJoin(t *testing.T) {
	a := newAccount(t)
	link := a.startHost(identitydomain.LinkPhaseWaitingForPeer)
	a.clock.Advance(11 * time.Minute)

	if err := newInbound(a).Execute(t.Context(), a.joinerEnd.seal(encodeJoin(a.joiner.Public(), "Phone"))); err != nil {
		t.Fatal(err)
	}

	if link.progress.PeerFingerprint != "" || link.progress.Reason != identitydomain.LinkReasonExpired {
		t.Errorf("the link is %+v, want it expired without the device", link.progress)
	}
}

func TestAChainTheServerRejectedTwiceEndsTheLink(t *testing.T) {
	a := newAccount(t)
	link := a.startHost(identitydomain.LinkPhasePublishing)
	host := a.deps.getHost()

	if err := host.answerLocked(t.Context(), a.store, link, false, a.state.Chain.Bytes()); err != nil {
		t.Fatal(err)
	}
	if link.progress.Phase != identitydomain.LinkPhasePublishing || !link.progress.IsRebuilt {
		t.Fatalf("after the first rejection the link is %+v, want it rebuilt", link.progress)
	}
	if err := host.answerLocked(t.Context(), a.store, link, false, a.state.Chain.Bytes()); err != nil {
		t.Fatal(err)
	}

	if link.progress.Phase != identitydomain.LinkPhaseFailed || link.progress.Reason != identitydomain.LinkReasonStaleChain {
		t.Errorf("after the second rejection the link is %+v, want failed on a stale chain", link.progress)
	}
}

func TestARejectionWithAnUnusableHeadEndsTheLink(t *testing.T) {
	a := newAccount(t)
	other, _ := createIdentity(t, getStart())
	otherState, err := other.ReadState(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for name, latest := range map[string][]byte{"no chain": []byte("noise"), "another account": otherState.Chain.Bytes()} {
		link := a.startHost(identitydomain.LinkPhasePublishing)

		if err := a.deps.getHost().answerLocked(t.Context(), a.store, link, false, latest); err != nil {
			t.Fatal(err)
		}

		if link.progress.Phase != identitydomain.LinkPhaseFailed || link.progress.Reason != identitydomain.LinkReasonStaleChain {
			t.Errorf("%s: the link is %+v, want failed on a stale chain", name, link.progress)
		}
		if sent := readSent(t, link, a.joinerEnd); len(sent) != 1 || !bytes.Equal(sent[0], encodeRefuse(identitydomain.LinkReasonStaleChain)) {
			t.Errorf("%s: the host sent %v, want one rejection", name, sent)
		}
	}
}

func TestAnAnswerOfTheServerFailsWithTheRecord(t *testing.T) {
	a := newAccount(t)
	noKeys := identitylib.State{Chain: a.joined, Status: identitylib.StatusActive}
	cases := map[string]struct {
		record   faultyRecord
		accepted bool
		want     error
	}{
		"the state":    {record: faultyRecord{read: errFaulty}, want: errFaulty},
		"the adoption": {record: faultyRecord{adopt: errFaulty}, accepted: true, want: errFaulty},
		"the keys":     {record: faultyRecord{adopted: &noKeys}, accepted: true},
	}

	for name, c := range cases {
		c.record.IdentityRecord = a.record
		link := a.startHost(identitydomain.LinkPhasePublishing)

		err := linkHost{record: c.record, clock: a.clock}.answerLocked(t.Context(), a.store, link, c.accepted, nil)

		if err == nil || (c.want != nil && !errors.Is(err, c.want)) || link.progress.Phase != identitydomain.LinkPhasePublishing {
			t.Errorf("%s: the error is %v and the link %+v, want a failure and the link as it was", name, err, link.progress)
		}
	}
}

func TestAPeerWithNoKeyIsNotGranted(t *testing.T) {
	a := newAccount(t)
	link := a.startHost(identitydomain.LinkPhasePublishing)
	link.peer = identitylib.DevicePublicKey{}

	err := a.deps.getHost().answerLocked(t.Context(), a.store, link, true, nil)

	if err == nil || link.progress.Phase != identitydomain.LinkPhasePublishing {
		t.Errorf("the error is %v and the link %+v, want a failure", err, link.progress)
	}
}

func TestDecideLinkAnswersOnlyAHostThatWaitsForTheAnswer(t *testing.T) {
	a := newAccount(t)
	cases := map[string]func(){
		"a joiner": func() { a.startJoiner(identitydomain.LinkPhaseConfirmPeer) },
		"an expired link": func() {
			a.startHost(identitydomain.LinkPhaseConfirmPeer).progress.StartedAt = getStart().Add(-11 * time.Minute)
		},
	}

	for name, arrange := range cases {
		arrange()

		if err := NewDecideLink(a.deps).Execute(t.Context(), true); !errors.Is(err, identitydomain.ErrNoLink) {
			t.Errorf("%s: %v, want ErrNoLink", name, err)
		}
	}
}

func TestADeclinedDeviceEndsTheLinkOfTheHost(t *testing.T) {
	a := newAccount(t)
	link := a.startHost(identitydomain.LinkPhaseConfirmPeer)

	if err := NewDecideLink(a.deps).Execute(t.Context(), false); err != nil {
		t.Fatal(err)
	}

	if link.progress.Phase != identitydomain.LinkPhaseFailed || link.progress.Reason != identitydomain.LinkReasonDeclined {
		t.Errorf("the link is %+v, want failed as declined", link.progress)
	}
}

func TestAnApprovalTheChainCannotTakeEndsTheLink(t *testing.T) {
	a := newAccount(t)
	link := a.startHost(identitydomain.LinkPhaseConfirmPeer)
	link.peer = a.state.Record.Device.Public()

	if err := NewDecideLink(a.deps).Execute(t.Context(), true); err != nil {
		t.Fatal(err)
	}

	if link.progress.Phase != identitydomain.LinkPhaseFailed || link.progress.Reason != identitydomain.LinkReasonStaleChain {
		t.Errorf("the link is %+v, want failed on a stale chain", link.progress)
	}
	if sent := readSent(t, link, a.joinerEnd); len(sent) != 1 || !bytes.Equal(sent[0], encodeRefuse(identitydomain.LinkReasonStaleChain)) {
		t.Errorf("the host sent %v, want one rejection", sent)
	}
}

func TestAnApprovalWhoseStateCannotBeReadFails(t *testing.T) {
	a := newAccount(t)
	a.startHost(identitydomain.LinkPhaseConfirmPeer)

	if err := NewDecideLink(a.withRecord(faultyRecord{IdentityRecord: a.record, read: errFaulty})).Execute(t.Context(), true); !errors.Is(err, errFaulty) {
		t.Errorf("the error is %v, want the one of the record", err)
	}
}

func TestConfirmJoinAnswersOnlyAJoinerThatWaitsForTheAnswer(t *testing.T) {
	a := newAccount(t)
	cases := map[string]func(){
		"a host":             func() { a.startHost(identitydomain.LinkPhaseConfirmAccount) },
		"a joiner too early": func() { a.startJoiner(identitydomain.LinkPhaseWaitingForAccept) },
	}

	for name, arrange := range cases {
		arrange()

		if err := NewConfirmJoin(a.withRecord(newEmptyRecord())).Execute(t.Context(), true); !errors.Is(err, identitydomain.ErrNoLink) {
			t.Errorf("%s: %v, want ErrNoLink", name, err)
		}
	}
}

func TestADeclinedAccountEndsTheLinkOfTheJoiner(t *testing.T) {
	a := newAccount(t)
	link := a.startJoiner(identitydomain.LinkPhaseConfirmAccount)

	if err := NewConfirmJoin(a.withRecord(newEmptyRecord())).Execute(t.Context(), false); err != nil {
		t.Fatal(err)
	}

	if link.progress.Phase != identitydomain.LinkPhaseFailed || link.progress.Reason != identitydomain.LinkReasonDeclined {
		t.Errorf("the link is %+v, want failed as declined", link.progress)
	}
}

func TestConfirmJoinFailsWhenTheJoinCannotBeSaved(t *testing.T) {
	a := newAccount(t)
	cases := map[string]struct {
		record faultyRecord
		chain  identitylib.Chain
		want   []error
	}{
		"an identity appeared": {
			record: faultyRecord{absent: identitydomain.ErrIdentityExists}, chain: a.joined, want: []error{identitydomain.ErrIdentityExists},
		},
		"no chain":       {chain: identitylib.Chain{}, want: []error{identitydomain.ErrInvalidChain, identitylib.ErrMalformed}},
		"a failed write": {record: faultyRecord{write: errFaulty}, chain: a.joined, want: []error{errFaulty}},
	}

	for name, c := range cases {
		c.record.IdentityRecord = newEmptyRecord()
		link := a.startJoiner(identitydomain.LinkPhaseConfirmAccount)
		link.chain = c.chain

		err := NewConfirmJoin(a.withRecord(c.record)).Execute(t.Context(), true)

		if !isEvery(err, c.want) || link.progress.Phase != identitydomain.LinkPhaseConfirmAccount {
			t.Errorf("%s: the error is %v and the link %+v, want %v and the link as it was", name, err, link.progress, c.want)
		}
	}
}

func TestAChannelIsGivenOnlyToALinkThatWaitsForOne(t *testing.T) {
	a := newAccount(t)
	cases := map[string]func(){
		"no link":         func() { a.store.current = nil },
		"an ended link":   func() { a.startHost(identitydomain.LinkPhaseFailed).outbox.WantsChannel = true },
		"a scanning link": func() { a.startJoiner(identitydomain.LinkPhaseWaitingForAccept) },
		"an expired link": func() {
			link := a.startHost(identitydomain.LinkPhaseWaitingForChannel)
			link.outbox.WantsChannel, link.progress.StartedAt = true, getStart().Add(-11*time.Minute)
		},
	}

	for name, arrange := range cases {
		arrange()

		if err := NewSetLinkChannel(a.deps).Execute(t.Context(), make([]byte, 16)); !errors.Is(err, identitydomain.ErrNoLink) {
			t.Errorf("%s: %v, want ErrNoLink", name, err)
		}
	}
}

func (a *account) createShowingLink() *pendingLink {
	link := &pendingLink{progress: identitydomain.LinkProgress{
		Role: identitydomain.LinkRoleHost, Mode: identitydomain.LinkModeShow, Phase: identitydomain.LinkPhaseWaitingForChannel, StartedAt: getStart(),
	}}
	link.outbox.WantsChannel = true
	a.store.current = link
	return link
}

func TestAFailedChannelKeepsTheLinkWaitingForAChannel(t *testing.T) {
	a := newAccount(t)
	deps := a.deps
	deps.random = brokenRandom{}
	cases := map[string]struct {
		deps Deps
		id   []byte
	}{
		"a short id":    {deps: a.deps, id: make([]byte, 15)},
		"no randomness": {deps: deps, id: make([]byte, 16)},
	}

	for name, c := range cases {
		link := a.createShowingLink()

		if err := NewSetLinkChannel(c.deps).Execute(t.Context(), c.id); err == nil || !link.outbox.WantsChannel {
			t.Errorf("%s: the error is %v and the link wants a channel: %v", name, err, link.outbox.WantsChannel)
		}
	}
}

func TestTheCourierGetsTheChannelOnce(t *testing.T) {
	a := newAccount(t)
	a.createShowingLink()
	id := []byte("0123456789abcdef")
	before := a.store.ticker.getVersion()

	if err := NewSetLinkChannel(a.deps).Execute(t.Context(), id); err != nil {
		t.Fatal(err)
	}

	work, err := NewGetLinkWork(a.deps).Execute(t.Context(), before, 0)
	if err != nil || work.Version == before || work.WantsChannel || !bytes.Equal(work.ChannelID, id) {
		t.Errorf("the work is %+v (%v), want the channel %q at a new version", work, err, id)
	}
	if err := NewSetLinkChannel(a.deps).Execute(t.Context(), id); !errors.Is(err, identitydomain.ErrNoLink) {
		t.Errorf("a second channel: %v, want ErrNoLink", err)
	}
}

func TestStartLinkFailsWithoutWhatALinkNeeds(t *testing.T) {
	a := newAccount(t)
	_, payload, err := identitylib.NewLinkDisplayer(rand.Reader, [16]byte{3}, "")
	if err != nil {
		t.Fatal(err)
	}
	noRandom := a.withRecord(newEmptyRecord())
	noRandom.random = brokenRandom{}
	hostNoRandom := a.deps
	hostNoRandom.random = brokenRandom{}
	cases := map[string]struct {
		deps Deps
		role identitydomain.LinkRole
		mode identitydomain.LinkMode
		want error
	}{
		"a revoked host": {
			deps: a.withRecord(faultyRecord{IdentityRecord: a.record, isRevoked: true}),
			role: identitydomain.LinkRoleHost, mode: identitydomain.LinkModeShow, want: identitydomain.ErrDeviceRevoked},
		"a joiner with no key":  {deps: noRandom, role: identitydomain.LinkRoleJoiner, mode: identitydomain.LinkModeShow, want: errFaulty},
		"a scanner with no key": {deps: hostNoRandom, role: identitydomain.LinkRoleHost, mode: identitydomain.LinkModeScan, want: errFaulty},
	}

	for name, c := range cases {
		a.store.current = nil

		_, err := NewStartLink(c.deps).Execute(t.Context(), c.role, c.mode, payload.Text())

		if !errors.Is(err, c.want) || a.store.current != nil {
			t.Errorf("%s: the error is %v, want %v and no link", name, err, c.want)
		}
	}
}

func TestAScannedLinkUsesTheChannelAndTheServerOfTheText(t *testing.T) {
	a := newAccount(t)
	_, payload, err := identitylib.NewLinkDisplayer(rand.Reader, [16]byte{4}, "https://relay.example")
	if err != nil {
		t.Fatal(err)
	}
	cases := map[identitydomain.LinkRole]struct {
		deps  Deps
		phase identitydomain.LinkPhase
	}{
		identitydomain.LinkRoleHost:   {deps: a.deps, phase: identitydomain.LinkPhaseWaitingForPeer},
		identitydomain.LinkRoleJoiner: {deps: a.withRecord(newEmptyRecord()), phase: identitydomain.LinkPhaseWaitingForAccept},
	}

	for role, c := range cases {
		a.store.current = nil

		shown, err := NewStartLink(c.deps).Execute(t.Context(), role, identitydomain.LinkModeScan, payload.Text())

		if err != nil || shown.Phase != c.phase {
			t.Errorf("%s: the link is %+v (%v), want the phase %s", role, shown, err, c.phase)
		}
		work, err := NewGetLinkWork(c.deps).Execute(t.Context(), 0, 0)
		if err != nil || work.Server != "https://relay.example" || !bytes.Equal(work.ChannelID, payload.Channel[:]) {
			t.Errorf("%s: the work is %+v (%v), want the channel and the server of the text", role, work, err)
		}
	}
}

func TestAJoinerShowsTheFingerprintOfItsNewKey(t *testing.T) {
	a := newAccount(t)

	shown, err := NewStartLink(a.withRecord(newEmptyRecord())).Execute(t.Context(), identitydomain.LinkRoleJoiner, identitydomain.LinkModeShow, "")

	if err != nil || shown.DeviceFingerprint != a.store.current.record.Device.Public().Fingerprint().String() {
		t.Errorf("the link is %+v (%v), want the fingerprint of the new key", shown, err)
	}
}

func TestALinkOlderThanTenMinutesMakesWayForANewOne(t *testing.T) {
	a := newAccount(t)
	a.createShowingLink()
	a.clock.Advance(11 * time.Minute)

	if _, err := NewStartLink(a.deps).Execute(t.Context(), identitydomain.LinkRoleHost, identitydomain.LinkModeShow, ""); err != nil {
		t.Errorf("a new link after an expired one: %v", err)
	}
}

func TestCancelingALinkThatEndedForgetsIt(t *testing.T) {
	a := newAccount(t)
	cases := map[string]func(){
		"an ended link": func() { a.startHost(identitydomain.LinkPhaseFailed) },
		"an expired link": func() {
			a.startHost(identitydomain.LinkPhaseWaitingForPeer).progress.StartedAt = getStart().Add(-11 * time.Minute)
		},
	}

	for name, arrange := range cases {
		arrange()
		before := a.store.ticker.getVersion()

		if err := NewCancelLink(a.deps).Execute(t.Context()); err != nil {
			t.Fatal(err)
		}

		if a.store.current != nil || a.store.ticker.getVersion() == before {
			t.Errorf("%s: the link is %+v at the version %d, want none at a new version", name, a.store.current, a.store.ticker.getVersion())
		}
	}
}

func TestAnExpiredLinkPublishesNoChain(t *testing.T) {
	a := newAccount(t)
	a.startHost(identitydomain.LinkPhasePublishing).progress.StartedAt = getStart().Add(-11 * time.Minute)

	pending, err := NewGetChainPublish(a.deps).Execute(t.Context(), "md.numen.account")

	if err != nil || pending.IsPending {
		t.Errorf("the publish is %+v (%v), want none", pending, err)
	}
}

func TestTheCourierWaitsAtMostTwentySeconds(t *testing.T) {
	clock := &timerClock{now: getStart(), ch: make(chan time.Time, 1)}
	clock.ch <- getStart()
	work := &GetLinkWork{links: newLinkStore(&changeSignal{}), clock: clock}

	if _, err := work.Execute(t.Context(), 0, time.Hour); err != nil {
		t.Fatal(err)
	}

	if clock.lastWait != 20*time.Second {
		t.Errorf("the courier waited %v, want 20s", clock.lastWait)
	}
}

func TestTheCourierWakesOnAChange(t *testing.T) {
	cases := map[string]func(a *account){
		"no link": func(*account) {},
		"a link":  func(a *account) { a.createShowingLink(); a.store.bumpLocked() },
	}
	for name, arrange := range cases {
		synctest.Test(t, func(t *testing.T) {
			a := newAccount(t)
			arrange(a)
			since := a.store.ticker.getVersion()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			done := make(chan uint64, 1)
			go func() {
				work, err := NewGetLinkWork(a.deps).Execute(ctx, since, 10*time.Second)
				if err != nil {
					work.Version = since
				}
				done <- work.Version
			}()
			synctest.Wait()

			store, release := a.store.hold()
			store.bumpLocked()
			release()
			synctest.Wait()

			select {
			case version := <-done:
				if version == since {
					t.Errorf("%s: the courier got the version %d, want a new one", name, version)
				}
			default:
				t.Errorf("%s: the courier did not wake on the change", name)
			}
		})
	}
}

func newTwoDevices(t *testing.T) (*account, identitylib.State) {
	t.Helper()
	a := newAccount(t)
	state, err := a.record.AdoptChain(t.Context(), a.state, a.joined)
	if err != nil {
		t.Fatal(err)
	}
	return a, state
}

const publisherID = "md.numen.account"

func (a *account) offerRevoke(t *testing.T) {
	t.Helper()
	offered, err := NewGetChainPublish(a.deps).Execute(t.Context(), publisherID)
	if err != nil || !offered.IsReady || len(offered.RevokedDevice) == 0 {
		t.Fatalf("GetChainPublish() = %+v, %v, want a revoke ready to go out", offered, err)
	}
}

func TestARevokeFailsWithTheRecord(t *testing.T) {
	a, state := newTwoDevices(t)
	noKeys := state
	noKeys.Record.Wrapped = identitylib.WrappedAccountKeys{}
	revoked := state
	revoked.Status = identitylib.StatusRevoked
	target := a.joiner.Public().Fingerprint().String()
	cases := map[string]struct {
		record faultyRecord
		want   error
	}{
		"a revoked device": {record: faultyRecord{state: &revoked}, want: identitydomain.ErrDeviceRevoked},
		"no keys":          {record: faultyRecord{state: &noKeys}},
	}

	for name, c := range cases {
		c.record.IdentityRecord = a.record

		err := NewRevokeDevice(a.withRecord(c.record)).Execute(t.Context(), target)

		if err == nil || (c.want != nil && !errors.Is(err, c.want)) || len(a.revokes.removals.pending) != 0 {
			t.Errorf("%s: the error is %v, want %v and no revoke", name, err, c.want)
		}
	}
}

func TestARevokeIsAChangeOfTheLinks(t *testing.T) {
	a, _ := newTwoDevices(t)
	changes := 0
	a.signal.subscribe(func() { changes++ })

	if err := NewRevokeDevice(a.deps).Execute(t.Context(), a.joiner.Public().Fingerprint().String()); err != nil {
		t.Fatal(err)
	}

	if changes == 0 || len(a.revokes.removals.pending) != 1 {
		t.Errorf("the links changed %d times and the revokes are %+v, want a change and a revoke", changes, a.revokes.removals.pending)
	}
}

func TestARevokeIsBuiltAgainThreeTimesAtMost(t *testing.T) {
	a, state := newTwoDevices(t)
	if err := NewRevokeDevice(a.deps).Execute(t.Context(), a.joiner.Public().Fingerprint().String()); err != nil {
		t.Fatal(err)
	}
	answer := NewPutChainPublished(a.deps)
	changes := 0
	a.signal.subscribe(func() { changes++ })

	for attempt := 1; attempt <= 3; attempt++ {
		a.offerRevoke(t)
		before := changes
		if err := answer.Execute(t.Context(), publisherID, false, state.Chain.Bytes()); err != nil {
			t.Fatalf("rejection %d: %v", attempt, err)
		}
		if len(a.revokes.removals.pending) != 1 || a.revokes.removals.pending[0].attempts != attempt || changes == before {
			t.Fatalf("after rejection %d the revokes are %+v, want it built again", attempt, a.revokes.removals.pending)
		}
	}
	a.offerRevoke(t)
	if err := answer.Execute(t.Context(), publisherID, false, state.Chain.Bytes()); !errors.Is(err, identitydomain.ErrRevokeRaced) {
		t.Errorf("the fourth rejection: %v, want ErrRevokeRaced", err)
	}
}

func TestAnAnswerToARevokeFailsWithTheRecord(t *testing.T) {
	a, state := newTwoDevices(t)
	noKeys := state
	noKeys.Record.Wrapped = identitylib.WrappedAccountKeys{}
	cases := map[string]struct {
		record   faultyRecord
		accepted bool
		latest   []byte
		want     error
	}{
		"the state":                          {record: faultyRecord{read: errFaulty}, accepted: true, want: errFaulty},
		"an accepted chain that is not kept": {record: faultyRecord{adopt: errFaulty}, accepted: true, want: errFaulty},
		"a head that does not parse":         {latest: []byte("noise"), want: identitylib.ErrMalformed},
		"a head that is not kept":            {record: faultyRecord{adopt: errFaulty}, latest: state.Chain.Bytes(), want: errFaulty},
		"a head without keys":                {record: faultyRecord{adopted: &noKeys}, latest: state.Chain.Bytes()},
	}

	for name, c := range cases {
		c.record.IdentityRecord = a.record
		if err := NewRevokeDevice(a.deps).Execute(t.Context(), a.joiner.Public().Fingerprint().String()); err != nil {
			t.Fatal(err)
		}
		a.offerRevoke(t)

		err := NewPutChainPublished(a.withRecord(c.record)).Execute(t.Context(), publisherID, c.accepted, c.latest)

		if err == nil || (c.want != nil && !errors.Is(err, c.want)) {
			t.Errorf("%s: the error is %v, want %v", name, err, c.want)
		}
		a.revokes.clearLocked()
	}
}

func TestARevokeOfADeviceTheHeadNoLongerListsEnds(t *testing.T) {
	a, state := newTwoDevices(t)
	if err := NewRevokeDevice(a.deps).Execute(t.Context(), a.joiner.Public().Fingerprint().String()); err != nil {
		t.Fatal(err)
	}
	a.offerRevoke(t)
	alone := a.state

	err := NewPutChainPublished(a.withRecord(faultyRecord{IdentityRecord: a.record, adopted: &alone})).Execute(t.Context(), publisherID, false, state.Chain.Bytes())

	if err != nil || len(a.revokes.removals.pending) != 0 {
		t.Errorf("the error is %v and the revokes %+v, want no error and no revoke", err, a.revokes.removals.pending)
	}
}

func TestBoundariesNeedTheStateAndTheKeys(t *testing.T) {
	a, state := newTwoDevices(t)
	if err := NewRevokeDevice(a.deps).Execute(t.Context(), a.joiner.Public().Fingerprint().String()); err != nil {
		t.Fatal(err)
	}
	noKeys := state
	noKeys.Record.Wrapped = identitylib.WrappedAccountKeys{}
	for name, record := range map[string]faultyRecord{"the state": {read: errFaulty}, "the keys": {state: &noKeys}} {
		record.IdentityRecord = a.record

		chain, err := NewPutRevokeBoundaries(a.withRecord(record)).Execute(t.Context(), "md.numen.sync", a.joiner.Public().Sign, nil, false)

		if err == nil || chain != nil || (name == "the state" && !errors.Is(err, errFaulty)) {
			t.Errorf("%s: the chain is %x and the error %v, want none and a failure", name, chain, err)
		}
	}
}

func TestAChainIsAdoptedOnlyWhenItParsesAndTheStateIsRead(t *testing.T) {
	a := newAccount(t)

	if err := NewAccountLink(a.deps).AdoptChain(t.Context(), []byte("noise")); !errors.Is(err, identitydomain.ErrInvalidChain) {
		t.Errorf("a chain that does not parse: %v, want ErrInvalidChain", err)
	}
	if err := NewAdoptChain(a.withRecord(faultyRecord{IdentityRecord: a.record, read: errFaulty})).Execute(t.Context(), a.joined.Bytes()); !errors.Is(err, errFaulty) {
		t.Errorf("a state that cannot be read: %v, want the failure of the record", err)
	}
}

func TestTheAccountLinkAnswersThatNoLinkRuns(t *testing.T) {
	a := newAccount(t)
	calls := map[string]func() error{
		"a channel": func() error { return NewAccountLink(a.deps).SetLinkChannel(t.Context(), make([]byte, 16)) },
		"a blob":    func() error { return NewAccountLink(a.deps).PutLinkInbound(t.Context(), []byte("blob")) },
	}

	for name, call := range calls {
		if err := call(); !errors.Is(err, identitydomain.ErrNoLink) {
			t.Errorf("%s: %v, want ErrNoLink", name, err)
		}
	}
}

func TestAnUnknownFingerprintIsNoDeviceOfTheAccount(t *testing.T) {
	a, _ := newTwoDevices(t)

	err := NewRevokeDevice(a.deps).Execute(t.Context(), "0000 0000 0000 0000 0000 0000 0000 0000")

	if !errors.Is(err, identitydomain.ErrUnknownDevice) || len(a.revokes.removals.pending) != 0 {
		t.Errorf("the error is %v, want ErrUnknownDevice and no revoke", err)
	}
}

func getGrantBody(wrapped, chain []byte) []byte { return encodeGrant(wrapped, chain)[1:] }

func isEvery(err error, targets []error) bool {
	for _, target := range targets {
		if !errors.Is(err, target) {
			return false
		}
	}
	return true
}

func TestAChainThatDoesNotParseIsRejectedBeforeTheStateIsRead(t *testing.T) {
	a := newAccount(t)

	err := NewAdoptChain(a.withRecord(faultyRecord{IdentityRecord: a.record, read: errFaulty})).Execute(t.Context(), []byte("noise"))

	if !errors.Is(err, identitydomain.ErrInvalidChain) || errors.Is(err, errFaulty) {
		t.Errorf("the error is %v, want ErrInvalidChain without asking the record", err)
	}
}

func TestAnExpiredLinkCannotBeConfirmed(t *testing.T) {
	a := newAccount(t)
	a.startJoiner(identitydomain.LinkPhaseConfirmAccount).progress.StartedAt = getStart().Add(-11 * time.Minute)

	if err := NewConfirmJoin(a.withRecord(newEmptyRecord())).Execute(t.Context(), true); !errors.Is(err, identitydomain.ErrNoLink) {
		t.Errorf("the error is %v, want ErrNoLink", err)
	}
}

func TestAnExpiredLinkRejectsTheAnswerOfTheServer(t *testing.T) {
	a := newAccount(t)
	a.startHost(identitydomain.LinkPhasePublishing).progress.StartedAt = getStart().Add(-11 * time.Minute)

	if err := NewPutChainPublished(a.deps).Execute(t.Context(), publisherID, true, nil); !errors.Is(err, identitydomain.ErrNoLink) {
		t.Errorf("the error is %v, want ErrNoLink", err)
	}
}

func TestGetLinkWorkReportsAnExpiredLinkAsClosed(t *testing.T) {
	a := newAccount(t)
	a.startHost(identitydomain.LinkPhaseWaitingForPeer).progress.StartedAt = getStart().Add(-11 * time.Minute)

	work, err := NewGetLinkWork(a.deps).Execute(t.Context(), 0, 0)

	if err != nil || !work.IsClosed {
		t.Errorf("the work is %+v (%v), want the link closed", work, err)
	}
}

func TestTheCourierGetsTheVersionWhenTheWaitEnds(t *testing.T) {
	clock := &timerClock{now: getStart(), ch: make(chan time.Time, 1)}
	clock.ch <- getStart()
	store := newLinkStore(&changeSignal{})
	store.bumpLocked()
	since := store.ticker.getVersion()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	work, err := (&GetLinkWork{links: store, clock: clock}).Execute(ctx, since, time.Nanosecond)

	if err != nil || work.Version != since || clock.lastWait != time.Nanosecond {
		t.Errorf("the work is %+v (%v) after a wait of %v, want the version %d after 1ns", work, err, clock.lastWait, since)
	}
}

func TestGetLinkWorkReturnsWhenItsContextIsCanceled(t *testing.T) {
	clock := &timerClock{now: getStart(), ch: make(chan time.Time)}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := (&GetLinkWork{links: newLinkStore(&changeSignal{}), clock: clock}).Execute(ctx, 0, time.Nanosecond)

	if !errors.Is(err, context.Canceled) {
		t.Errorf("the error is %v, want the end of the context", err)
	}
}

func TestAJoinIsTakenOnlyWhileTheHostWaitsForOne(t *testing.T) {
	a := newAccount(t)
	link := a.startHost(identitydomain.LinkPhaseConfirmPeer)

	if err := newInbound(a).Execute(t.Context(), a.joinerEnd.seal(encodeJoin(newKey(t).Public(), "Tablet"))); err != nil {
		t.Fatal(err)
	}

	if link.progress.PeerName != "Phone" || link.progress.PeerFingerprint != "" || link.progress.Phase != identitydomain.LinkPhaseConfirmPeer {
		t.Errorf("the link is %+v, want the device it shows kept", link.progress)
	}
}

func TestAJoinThatIsNoJoinIsDropped(t *testing.T) {
	a := newAccount(t)
	link := a.startHost(identitydomain.LinkPhaseWaitingForPeer)

	if err := newInbound(a).Execute(t.Context(), a.joinerEnd.seal([]byte{messageJoin, 1, 2, 3})); err != nil {
		t.Errorf("the message failed: %v", err)
	}
	if link.progress.Phase != identitydomain.LinkPhaseWaitingForPeer {
		t.Errorf("the link is %+v, want it waiting", link.progress)
	}
}

func TestARebuildOnAHeadThatRevokedTheHostEndsTheLink(t *testing.T) {
	a := newAccount(t)
	revoked := a.state
	revoked.Status = identitylib.StatusRevoked
	cases := map[string]struct {
		adopted *identitylib.State
		latest  []byte
	}{
		"a head that revoked the host": {adopted: &revoked, latest: a.state.Chain.Bytes()},
		"a head that does not parse":   {adopted: &a.state, latest: []byte("noise")},
	}

	for name, c := range cases {
		link := a.startHost(identitydomain.LinkPhasePublishing)
		host := linkHost{record: faultyRecord{IdentityRecord: a.record, adopted: c.adopted}, clock: a.clock}

		if err := host.answerLocked(t.Context(), a.store, link, false, c.latest); err != nil {
			t.Fatal(err)
		}

		if link.progress.Phase != identitydomain.LinkPhaseFailed || link.progress.Reason != identitydomain.LinkReasonStaleChain {
			t.Errorf("%s: the link is %+v, want failed on a stale chain", name, link.progress)
		}
	}
}

func TestTheBoundariesOfARevokeAreAChangeOfTheLinks(t *testing.T) {
	a, _ := newTwoDevices(t)
	if err := NewRevokeDevice(a.deps).Execute(t.Context(), a.joiner.Public().Fingerprint().String()); err != nil {
		t.Fatal(err)
	}
	changes := 0
	a.signal.subscribe(func() { changes++ })

	if _, err := NewPutRevokeBoundaries(a.deps).Execute(t.Context(), "md.numen.sync", a.joiner.Public().Sign, nil, false); err != nil {
		t.Fatal(err)
	}

	if changes == 0 {
		t.Error("the links did not change, want a change")
	}
}

func TestAJoinOneByteShorterThanTheKeysIsNoJoin(t *testing.T) {
	if _, err := decodeJoin(make([]byte, ed25519.PublicKeySize+32-1)); !errors.Is(err, errBadMessage) {
		t.Errorf("a join of %d bytes: %v, want errBadMessage", ed25519.PublicKeySize+32-1, err)
	}
}

func TestGetLinkWorkWithNoWaitStartsNoTimer(t *testing.T) {
	clock := &timerClock{now: getStart(), lastWait: -1, ch: make(chan time.Time)}

	if _, err := (&GetLinkWork{links: newLinkStore(&changeSignal{}), clock: clock}).Execute(t.Context(), 0, 0); err != nil {
		t.Fatal(err)
	}

	if clock.lastWait != -1 {
		t.Errorf("the clock started a timer of %v, want none", clock.lastWait)
	}
}
