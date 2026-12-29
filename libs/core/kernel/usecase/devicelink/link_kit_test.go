package devicelink_test

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"sync"
	"testing"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/devicelink"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

// fakeChainStore is the chain file of one device kept in memory.
type fakeChainStore struct {
	mu     sync.Mutex
	chain  []byte
	writes int
}

func (s *fakeChainStore) Read(context.Context) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.chain == nil {
		return nil, identitydomain.ErrNoChain
	}
	return append([]byte(nil), s.chain...), nil
}

func (s *fakeChainStore) Write(_ context.Context, chain []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.chain = append([]byte(nil), chain...)
	s.writes++
	return nil
}

func (s *fakeChainStore) Delete(context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.chain = nil
	return nil
}

// publisherID is the plugin that carries the chain to the server, and syncID a plugin that keeps logs of the account and answers a revoke.
const (
	publisherID = "md.numen.account"
	syncID      = "md.numen.sync"
)

// answererList is the enabled plugins with the permission identity:revoke.
type answererList []string

func (l answererList) ListRevokeAnswerers() []string { return l }

// linkDevice is one device: its key store, its chain file, the links in progress and the plugins a revoke waits for. The use
// cases are made over its deps at each call; the link use cases reach its identity through the identity use cases.
type linkDevice struct {
	keys      *fakeKeyStore
	chains    *fakeChainStore
	names     fakeNames
	clock     *testsupport.ManualClock
	deps      identity.Deps
	links     *devicelink.Links
	words     []string
	since     uint64
	answerers answererList
}

func newLinkDevice(name string, clock *testsupport.ManualClock) *linkDevice {
	keys, chains, names := newFakeKeyStore(), &fakeChainStore{}, fakeNames{name: name}
	deps := identity.NewDeps(keys, names, clock, testsupport.GetMachineEntropy()).WithChains(chains)
	return &linkDevice{keys: keys, chains: chains, names: names, clock: clock, deps: deps, links: devicelink.NewLinks()}
}

func (d *linkDevice) getLinkDeps() devicelink.Deps {
	return devicelink.NewDeps(identity.NewStoredIdentity(d.deps), d.names, d.clock, testsupport.GetMachineEntropy(), d.links).
		WithKeys(func() pluginport.KeyStore { return d.keys }).WithRevokeAnswerers(d.answerers)
}

func (d *linkDevice) get() *identity.GetIdentity   { return identity.NewGetIdentity(d.deps) }
func (d *linkDevice) start() *devicelink.StartLink { return devicelink.NewStartLink(d.getLinkDeps()) }
func (d *linkDevice) view() *devicelink.GetLink    { return devicelink.NewGetLink(d.getLinkDeps()) }
func (d *linkDevice) decide() *devicelink.DecideLink {
	return devicelink.NewDecideLink(d.getLinkDeps())
}
func (d *linkDevice) confirm() *devicelink.ConfirmJoin {
	return devicelink.NewConfirmJoin(d.getLinkDeps())
}
func (d *linkDevice) cancel() *devicelink.CancelLink {
	return devicelink.NewCancelLink(d.getLinkDeps())
}
func (d *linkDevice) devices() *devicelink.ListDevices {
	return devicelink.NewListDevices(d.getLinkDeps())
}
func (d *linkDevice) revoke() *devicelink.RevokeDevice {
	return devicelink.NewRevokeDevice(d.getLinkDeps())
}
func (d *linkDevice) work() *devicelink.GetLinkWork {
	return devicelink.NewGetLinkWork(d.getLinkDeps())
}
func (d *linkDevice) channel() *devicelink.SetLinkChannel {
	return devicelink.NewSetLinkChannel(d.getLinkDeps())
}
func (d *linkDevice) inbound() *devicelink.PutLinkInbound {
	return devicelink.NewPutLinkInbound(d.getLinkDeps())
}
func (d *linkDevice) publish() *devicelink.GetChainPublish {
	return devicelink.NewGetChainPublish(d.getLinkDeps())
}
func (d *linkDevice) answered() *devicelink.PutPublishedChain {
	return devicelink.NewPutChainPublished(d.getLinkDeps())
}
func (d *linkDevice) adopt() *devicelink.AdoptChain { return devicelink.NewAdoptChain(d.getLinkDeps()) }
func (d *linkDevice) public() *identity.GetPublicIdentity {
	return identity.NewGetPublicIdentity(d.deps)
}
func (d *linkDevice) seal() *identity.SealData { return identity.NewSealData(d.deps) }

func (d *linkDevice) createAccount(tb testing.TB) identitydomain.Identity {
	tb.Helper()
	words, err := identity.NewGenerateRecoveryWords(d.deps).Execute(tb.Context())
	if err != nil {
		tb.Fatalf("generate the recovery words: %v", err)
	}
	made, err := identity.NewCreateIdentity(d.deps).Execute(tb.Context(), words)
	if err != nil {
		tb.Fatalf("create identity: %v", err)
	}
	d.words = words
	return made
}

func (d *linkDevice) backUp(tb testing.TB) {
	tb.Helper()
	answers := []identitydomain.WordAnswer{{Position: 1, Word: d.words[0]}, {Position: 5, Word: d.words[4]}, {Position: 12, Word: d.words[11]}}
	if err := identity.NewConfirmRecoveryWords(d.deps).Execute(tb.Context(), answers); err != nil {
		tb.Fatalf("confirm the recovery words: %v", err)
	}
}

func (d *linkDevice) getRecoveryKey(tb testing.TB) identitylib.RecoveryKey {
	tb.Helper()
	parsed, err := identitylib.ParseRecoveryWords(d.words)
	if err != nil {
		tb.Fatal(err)
	}
	recovery, err := parsed.DeriveRecoveryKey()
	if err != nil {
		tb.Fatal(err)
	}
	return recovery
}

func (d *linkDevice) readChain(tb testing.TB) identitylib.Chain {
	tb.Helper()
	raw, err := d.chains.Read(tb.Context())
	if err != nil {
		tb.Fatalf("read the chain file: %v", err)
	}
	chain, err := identitylib.ParseChain(raw)
	if err != nil {
		tb.Fatal(err)
	}
	return chain
}

func (d *linkDevice) readRecord(tb testing.TB) identitylib.Record {
	tb.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(d.keys.snapshot()[keyName])
	if err != nil {
		tb.Fatal(err)
	}
	record, err := identitylib.ParseRecord(raw)
	if err != nil {
		tb.Fatal(err)
	}
	return record
}

func (d *linkDevice) getLink(tb testing.TB) identitydomain.Link {
	tb.Helper()
	link, err := d.view().Execute(tb.Context())
	if err != nil {
		tb.Fatalf("GetLink() = %v", err)
	}
	return link
}

// relay is the sync server as the courier sees it: it carries the blobs of a link between two devices and
// holds the chain the devices append to.
type relay struct {
	head      identitylib.Chain
	channel   []byte
	isClosed  bool
	published []error
	staleOnce func(head identitylib.Chain) identitylib.Chain
}

func newRelay(tb testing.TB, host *linkDevice) *relay {
	tb.Helper()
	return &relay{head: host.readChain(tb), channel: nil}
}

func (r *relay) settle(tb testing.TB, left, right *linkDevice) {
	tb.Helper()
	for range 30 {
		moved := false
		for _, side := range [][2]*linkDevice{{left, right}, {right, left}} {
			moved = r.carry(tb, side[0], side[1]) || moved
		}
		for _, device := range []*linkDevice{left, right} {
			moved = r.publish(tb, device) || moved
		}
		if !moved {
			return
		}
	}
	tb.Fatal("the link did not settle in 30 passes")
}

func (r *relay) carry(tb testing.TB, from, to *linkDevice) bool {
	tb.Helper()
	work, err := from.work().Execute(tb.Context(), from.since, 0)
	if err != nil {
		tb.Fatalf("GetLinkWork() = %v", err)
	}
	from.since = work.Version
	moved := false
	if work.WantsChannel && r.channel == nil {
		r.channel = []byte("0123456789abcdef")
		if err := from.channel().Execute(tb.Context(), r.channel); err != nil {
			tb.Fatalf("SetLinkChannel() = %v", err)
		}
		moved = true
	}
	for _, blob := range work.Outbound {
		moved = true
		if err := to.inbound().Execute(tb.Context(), blob); err != nil && !r.isClosed {
			tb.Fatalf("PutLinkInbound() = %v", err)
		}
	}
	if work.IsClosed {
		r.isClosed = true
	}
	return moved
}

func (r *relay) publish(tb testing.TB, device *linkDevice) bool {
	tb.Helper()
	pending, err := device.publish().Execute(tb.Context(), publisherID)
	if err != nil {
		tb.Fatalf("GetChainPublish() = %v", err)
	}
	if !pending.IsPending {
		return false
	}
	chain, err := identitylib.ParseChain(pending.Chain)
	if err != nil {
		tb.Fatalf("the core published a chain that does not parse: %v", err)
	}
	if r.staleOnce != nil {
		r.head, r.staleOnce = r.staleOnce(r.head), nil
	}
	if chain.Len() > r.head.Len() && chain.IsExtensionOf(r.head) {
		r.head = chain
		r.published = append(r.published, device.answered().Execute(tb.Context(), publisherID, true, nil))
		return true
	}
	r.published = append(r.published, device.answered().Execute(tb.Context(), publisherID, false, r.head.Bytes()))
	return true
}

// linked is two devices of one account, made by linking through a QR code shown by the first.
type linked struct {
	host, joiner *linkDevice
	relay        *relay
	clock        *testsupport.ManualClock
}

func newLinkPair(tb testing.TB) linked {
	tb.Helper()
	clock := testsupport.NewClockAt(getNow())
	host, joiner := newLinkDevice("Laptop", clock), newLinkDevice("Phone", clock)
	host.createAccount(tb)
	r := newRelay(tb, host)
	shown, err := host.start().Execute(tb.Context(), identitydomain.LinkRoleHost, identitydomain.LinkModeShow, "")
	if err != nil {
		tb.Fatalf("host StartLink() = %v", err)
	}
	r.settle(tb, host, joiner)
	qr := host.getLink(tb).QRText
	if qr == "" || shown.Phase == "" {
		tb.Fatalf("the host shows no QR text: %+v", host.getLink(tb))
	}
	if _, err := joiner.start().Execute(tb.Context(), identitydomain.LinkRoleJoiner, identitydomain.LinkModeScan, qr); err != nil {
		tb.Fatalf("joiner StartLink() = %v", err)
	}
	r.settle(tb, host, joiner)
	approvePeer(tb, r, host, joiner)
	if err := joiner.confirm().Execute(tb.Context(), true); err != nil {
		tb.Fatalf("ConfirmJoin() = %v", err)
	}
	r.settle(tb, host, joiner)
	r.published = nil
	return linked{host: host, joiner: joiner, relay: r, clock: clock}
}

func newDeviceKey(tb testing.TB) identitylib.DeviceKey {
	tb.Helper()
	key, err := identitylib.NewDeviceKey(rand.Reader)
	if err != nil {
		tb.Fatal(err)
	}
	return key
}

func approvePeer(tb testing.TB, r *relay, host, joiner *linkDevice) {
	tb.Helper()
	if err := host.decide().Execute(tb.Context(), true); err != nil {
		tb.Fatalf("DecideLink() = %v", err)
	}
	r.settle(tb, host, joiner)
}
