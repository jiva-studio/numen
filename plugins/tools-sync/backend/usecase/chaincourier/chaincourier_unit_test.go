package chaincourier

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"maps"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
)

const deviceNoticeKey = "device-revoked-others"

var (
	errFakeCore      = errors.New("fake core failure")
	errFakeChain     = errors.New("fake chain failure")
	errFakeEndorse   = errors.New("fake endorse failure")
	errFakeIdentity  = errors.New("fake identity failure")
	errFakeHealth    = errors.New("fake health failure")
	errFakeSightings = errors.New("fake sightings failure")
	errFakeWaitStop  = errors.New("fake wait stop")
)

type testChainFixture struct {
	chain    identity.Chain
	recovery identity.RecoveryKey
	keys     identity.AccountKeys
	devices  map[string]identity.DeviceKey
}

func newTestChainFixture(t *testing.T, at time.Time, names ...string) testChainFixture {
	t.Helper()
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
	devices := map[string]identity.DeviceKey{}
	for _, name := range names {
		dev, err := identity.NewDeviceKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		devices[name] = dev
	}
	return testChainFixture{chain: chain, recovery: recovery, keys: keys, devices: devices}
}

func (f *testChainFixture) addAt(t *testing.T, by identity.Signer, name string, at time.Time) {
	t.Helper()
	next, err := f.chain.AppendDevice(by, f.devices[name].Public(), name, at)
	if err != nil {
		t.Fatal(err)
	}
	f.chain = next
}

func (f *testChainFixture) revokeAt(t *testing.T, by identity.Signer, name string, at time.Time) {
	t.Helper()
	next, nextKeys, err := f.chain.RevokeDevice(by, f.keys, f.devices[name].Public().Sign, nil, rand.Reader, at)
	if err != nil {
		t.Fatal(err)
	}
	f.chain = next
	f.keys = nextKeys
}

type fakeIdentity struct {
	pub session.Identity
	err error
}

func (f *fakeIdentity) GetPublicIdentity(_ context.Context) (session.Identity, error) {
	if f.err != nil {
		return session.Identity{}, f.err
	}
	return f.pub, nil
}

func (f *fakeIdentity) SignAsDevice(_ context.Context, _ []byte) ([]byte, error) {
	return nil, nil
}

type publishedReport struct {
	accepted bool
	latest   []byte
}

type fakeChainCore struct {
	pending        account.ChainPublish
	getErr         error
	putErr         error
	adoptErr       error
	getCalls       int
	putReports     []publishedReport
	adoptedChains  [][]byte
	getPublishFunc func(call int) (account.ChainPublish, error)
}

func (f *fakeChainCore) GetChainPublish(_ context.Context) (account.ChainPublish, error) {
	f.getCalls++
	if f.getPublishFunc != nil {
		return f.getPublishFunc(f.getCalls)
	}
	if f.getErr != nil {
		return account.ChainPublish{}, f.getErr
	}
	return f.pending, nil
}

func (f *fakeChainCore) PutChainPublished(_ context.Context, accepted bool, latest []byte) error {
	f.putReports = append(f.putReports, publishedReport{accepted: accepted, latest: bytes.Clone(latest)})
	return f.putErr
}

func (f *fakeChainCore) AdoptChain(_ context.Context, chain []byte) error {
	f.adoptedChains = append(f.adoptedChains, bytes.Clone(chain))
	return f.adoptErr
}

type fakeChain struct {
	stored      []byte
	getErr      error
	appendErr   error
	getCalls    int
	appendCalls int
	appended    [][]byte
}

func (f *fakeChain) GetAccountChain(_ context.Context) ([]byte, error) {
	f.getCalls++
	if f.getErr != nil {
		return nil, f.getErr
	}
	return bytes.Clone(f.stored), nil
}

func (f *fakeChain) SendAccountChain(_ context.Context) error { return nil }

func (f *fakeChain) AppendChain(_ context.Context, chain []byte) ([]byte, error) {
	f.appendCalls++
	f.appended = append(f.appended, bytes.Clone(chain))
	if f.appendErr != nil {
		return nil, f.appendErr
	}
	f.stored = bytes.Clone(chain)
	return bytes.Clone(chain), nil
}

// PutRevokeBoundaries answers with the pending chain, as a core whose revoke records no boundary.
func (f *fakeChainCore) PutRevokeBoundaries(_ context.Context, _ []byte, _ []account.LogPosition) ([]byte, error) {
	return bytes.Clone(f.pending.Chain), nil
}

type fakeBoundaries struct{}

func (fakeBoundaries) Execute(context.Context, []byte) ([]identity.LogPosition, error) {
	return nil, nil
}

type fakeEndorser struct {
	err     error
	calls   int
	revoked [][]byte
}

func (f *fakeEndorser) Execute(_ context.Context, revoked [][]byte) error {
	f.calls++
	f.revoked = revoked
	return f.err
}

type fakeHealth struct {
	reportErr error
	clearErr  error
	reported  []health.Item
	cleared   []string
}

func (f *fakeHealth) Report(_ context.Context, item health.Item) error {
	f.reported = append(f.reported, item)
	return f.reportErr
}

func (f *fakeHealth) Clear(_ context.Context, key string) error {
	f.cleared = append(f.cleared, key)
	return f.clearErr
}

type fakeClock struct {
	now    time.Time
	waits  []time.Duration
	onWait func(call int, d time.Duration) error
}

func (f *fakeClock) Now() time.Time { return f.now }

func (f *fakeClock) Wait(_ context.Context, d time.Duration) error {
	f.waits = append(f.waits, d)
	if f.onWait != nil {
		return f.onWait(len(f.waits), d)
	}
	return nil
}

type fakeSightings struct {
	stored     map[string]int64
	readErr    error
	writeErr   error
	readCalls  int
	writeCalls int
}

func (f *fakeSightings) ReadEntrySightings(_ context.Context) (map[string]int64, error) {
	f.readCalls++
	if f.readErr != nil {
		return nil, f.readErr
	}
	if f.stored == nil {
		return nil, nil
	}
	return maps.Clone(f.stored), nil
}

func (f *fakeSightings) WriteEntrySightings(_ context.Context, seen map[string]int64) error {
	f.writeCalls++
	if f.writeErr != nil {
		return f.writeErr
	}
	f.stored = maps.Clone(seen)
	return nil
}

func TestPublish_ReturnsFalseWhenNotPendingOrCoreFails(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	core := &fakeChainCore{pending: account.ChainPublish{IsPending: false}}
	chain := &fakeChain{}
	endorse := &fakeEndorser{}
	uc := NewPublish(Deps{Core: core, Chain: chain, Endorse: endorse})

	isPending, err := uc.Execute(ctx)
	if err != nil || isPending {
		t.Fatalf("got (%v, %v), want (false, nil)", isPending, err)
	}
	if chain.appendCalls != 0 || endorse.calls != 0 || len(core.putReports) != 0 {
		t.Fatalf("unexpected calls when not pending: append=%d endorse=%d put=%d", chain.appendCalls, endorse.calls, len(core.putReports))
	}

	core.getErr = errFakeCore
	isPending, err = uc.Execute(ctx)
	if !errors.Is(err, errFakeCore) || isPending {
		t.Fatalf("got (%v, %v), want (false, %v)", isPending, err, errFakeCore)
	}
}

func TestPublish_EndorsesRevokedDevicesAndReportsAccepted(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	at := time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)
	fx := newTestChainFixture(t, at, "A", "B", "C")
	fx.addAt(t, fx.recovery, "A", at)
	fx.addAt(t, fx.devices["A"], "B", at.Add(time.Minute))
	fx.addAt(t, fx.devices["A"], "C", at.Add(2*time.Minute))
	storedBytes := fx.chain.Bytes()

	fx.revokeAt(t, fx.devices["A"], "B", at.Add(3*time.Minute))
	fx.revokeAt(t, fx.devices["A"], "C", at.Add(4*time.Minute))
	pendingBytes := fx.chain.Bytes()

	core := &fakeChainCore{pending: account.ChainPublish{IsPending: true, Chain: pendingBytes}}
	chain := &fakeChain{stored: storedBytes}
	endorse := &fakeEndorser{}
	uc := NewPublish(Deps{Core: core, Chain: chain, Endorse: endorse, Boundaries: fakeBoundaries{}})

	isPending, err := uc.Execute(ctx)
	if err != nil || !isPending {
		t.Fatalf("got (%v, %v), want (true, nil)", isPending, err)
	}
	if endorse.calls != 1 || len(endorse.revoked) != 2 {
		t.Fatalf("endorse calls=%d revoked=%d, want 1 and 2", endorse.calls, len(endorse.revoked))
	}
	if !bytes.Equal(endorse.revoked[0], fx.devices["B"].Public().Sign) || !bytes.Equal(endorse.revoked[1], fx.devices["C"].Public().Sign) {
		t.Fatalf("unexpected revoked keys passed to endorser")
	}
	if chain.appendCalls != 1 || !bytes.Equal(chain.appended[0], pendingBytes) {
		t.Fatalf("expected AppendChain with pending bytes")
	}
	if len(core.putReports) != 1 || !core.putReports[0].accepted || core.putReports[0].latest != nil {
		t.Fatalf("putReports = %+v, want accepted=true latest=nil", core.putReports)
	}
}

func TestPublish_SkipsEndorseWhenPendingIsNotExtensionOfStored(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	at := time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)

	storedFx := newTestChainFixture(t, at, "A", "B")
	storedFx.addAt(t, storedFx.recovery, "A", at)
	storedFx.addAt(t, storedFx.devices["A"], "B", at.Add(time.Minute))

	pendingFx := newTestChainFixture(t, at, "C")
	pendingFx.addAt(t, pendingFx.recovery, "C", at)

	core := &fakeChainCore{pending: account.ChainPublish{IsPending: true, Chain: pendingFx.chain.Bytes()}}
	chain := &fakeChain{stored: storedFx.chain.Bytes()}
	endorse := &fakeEndorser{}
	uc := NewPublish(Deps{Core: core, Chain: chain, Endorse: endorse})

	isPending, err := uc.Execute(ctx)
	if err != nil || !isPending {
		t.Fatalf("got (%v, %v), want (true, nil)", isPending, err)
	}
	if endorse.calls != 0 {
		t.Fatalf("endorse calls = %d, want 0 when pending does not extend stored", endorse.calls)
	}
	if chain.appendCalls != 1 {
		t.Fatalf("append calls = %d, want 1", chain.appendCalls)
	}
}

func TestPublish_HandlesConfirmRevokedErrors(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	at := time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)
	fx := newTestChainFixture(t, at, "A", "B")
	fx.addAt(t, fx.recovery, "A", at)
	storedBytes := fx.chain.Bytes()
	fx.addAt(t, fx.devices["A"], "B", at.Add(time.Minute))
	pendingBytes := fx.chain.Bytes()

	t.Run("invalid pending chain", func(t *testing.T) {
		core := &fakeChainCore{pending: account.ChainPublish{IsPending: true, Chain: []byte("bad")}}
		chain := &fakeChain{stored: storedBytes}
		endorse := &fakeEndorser{}
		isPending, err := NewPublish(Deps{Core: core, Chain: chain, Endorse: endorse}).Execute(ctx)
		if err == nil || isPending {
			t.Fatalf("got (%v, %v), want (false, error)", isPending, err)
		}
		if chain.getCalls != 0 || chain.appendCalls != 0 {
			t.Fatalf("unexpected chain calls: get=%d append=%d", chain.getCalls, chain.appendCalls)
		}
	})

	t.Run("get account chain error", func(t *testing.T) {
		core := &fakeChainCore{pending: account.ChainPublish{IsPending: true, Chain: pendingBytes}}
		chain := &fakeChain{getErr: errFakeChain}
		endorse := &fakeEndorser{}
		isPending, err := NewPublish(Deps{Core: core, Chain: chain, Endorse: endorse}).Execute(ctx)
		if !errors.Is(err, errFakeChain) || isPending {
			t.Fatalf("got (%v, %v), want (false, %v)", isPending, err, errFakeChain)
		}
		if chain.appendCalls != 0 {
			t.Fatalf("unexpected append call")
		}
	})

	t.Run("invalid stored chain", func(t *testing.T) {
		core := &fakeChainCore{pending: account.ChainPublish{IsPending: true, Chain: pendingBytes}}
		chain := &fakeChain{stored: []byte("bad-stored")}
		endorse := &fakeEndorser{}
		isPending, err := NewPublish(Deps{Core: core, Chain: chain, Endorse: endorse}).Execute(ctx)
		if err == nil || isPending {
			t.Fatalf("got (%v, %v), want (false, error)", isPending, err)
		}
		if endorse.calls != 0 || chain.appendCalls != 0 {
			t.Fatalf("unexpected endorse=%d append=%d", endorse.calls, chain.appendCalls)
		}
	})

	t.Run("endorse error stops append", func(t *testing.T) {
		core := &fakeChainCore{pending: account.ChainPublish{IsPending: true, Chain: pendingBytes}}
		chain := &fakeChain{stored: storedBytes}
		endorse := &fakeEndorser{err: errFakeEndorse}
		isPending, err := NewPublish(Deps{Core: core, Chain: chain, Endorse: endorse}).Execute(ctx)
		if !errors.Is(err, errFakeEndorse) || isPending {
			t.Fatalf("got (%v, %v), want (false, %v)", isPending, err, errFakeEndorse)
		}
		if endorse.calls != 1 || len(endorse.revoked) != 0 {
			t.Fatalf("endorse calls=%d revoked=%d, want 1 and 0", endorse.calls, len(endorse.revoked))
		}
		if chain.appendCalls != 0 {
			t.Fatalf("unexpected append call after endorse error")
		}
	})
}

func TestPublish_HandlesAppendStaleAndError(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	at := time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)
	fx := newTestChainFixture(t, at, "A", "B")
	fx.addAt(t, fx.recovery, "A", at)
	storedBytes := fx.chain.Bytes()
	fx.addAt(t, fx.devices["A"], "B", at.Add(time.Minute))
	pendingBytes := fx.chain.Bytes()

	t.Run("stale chain reports rejected with server head", func(t *testing.T) {
		head := []byte("server-head-bytes")
		core := &fakeChainCore{pending: account.ChainPublish{IsPending: true, Chain: pendingBytes}}
		chain := &fakeChain{stored: storedBytes, appendErr: session.ChainStaleError{Head: head}}
		endorse := &fakeEndorser{}

		isPending, err := NewPublish(Deps{Core: core, Chain: chain, Endorse: endorse}).Execute(ctx)
		if err != nil || !isPending {
			t.Fatalf("got (%v, %v), want (true, nil)", isPending, err)
		}
		if len(core.putReports) != 1 || core.putReports[0].accepted || !bytes.Equal(core.putReports[0].latest, head) {
			t.Fatalf("putReports = %+v, want accepted=false latest=%q", core.putReports, head)
		}
	})

	t.Run("stale chain propagates PutChainPublished error", func(t *testing.T) {
		core := &fakeChainCore{pending: account.ChainPublish{IsPending: true, Chain: pendingBytes}, putErr: errFakeCore}
		chain := &fakeChain{stored: storedBytes, appendErr: session.ChainStaleError{Head: []byte("head")}}
		endorse := &fakeEndorser{}

		isPending, err := NewPublish(Deps{Core: core, Chain: chain, Endorse: endorse}).Execute(ctx)
		if !errors.Is(err, errFakeCore) || !isPending {
			t.Fatalf("got (%v, %v), want (true, %v)", isPending, err, errFakeCore)
		}
	})

	t.Run("non-stale append error returns false and skips PutChainPublished", func(t *testing.T) {
		core := &fakeChainCore{pending: account.ChainPublish{IsPending: true, Chain: pendingBytes}}
		chain := &fakeChain{stored: storedBytes, appendErr: errFakeChain}
		endorse := &fakeEndorser{}

		isPending, err := NewPublish(Deps{Core: core, Chain: chain, Endorse: endorse}).Execute(ctx)
		if !errors.Is(err, errFakeChain) || isPending {
			t.Fatalf("got (%v, %v), want (false, %v)", isPending, err, errFakeChain)
		}
		if len(core.putReports) != 0 {
			t.Fatalf("putReports = %d, want 0", len(core.putReports))
		}
	})

	t.Run("accepted publish propagates PutChainPublished error", func(t *testing.T) {
		core := &fakeChainCore{pending: account.ChainPublish{IsPending: true, Chain: pendingBytes}, putErr: errFakeCore}
		chain := &fakeChain{stored: storedBytes}
		endorse := &fakeEndorser{}

		isPending, err := NewPublish(Deps{Core: core, Chain: chain, Endorse: endorse}).Execute(ctx)
		if !errors.Is(err, errFakeCore) || !isPending {
			t.Fatalf("got (%v, %v), want (true, %v)", isPending, err, errFakeCore)
		}
	})
}

func TestAdopt_ReturnsErrorsOnIdentityChainAndCoreFailures(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	at := time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)
	fx := newTestChainFixture(t, at, "A", "B")
	fx.addAt(t, fx.recovery, "A", at)
	ownBytes := fx.chain.Bytes()
	fx.addAt(t, fx.devices["A"], "B", at.Add(time.Minute))
	longerBytes := fx.chain.Bytes()

	t.Run("GetPublicIdentity error", func(t *testing.T) {
		uc := NewAdopt(Deps{Identity: &fakeIdentity{err: errFakeIdentity}})
		adopted, err := uc.Execute(ctx)
		if !errors.Is(err, errFakeIdentity) || adopted {
			t.Fatalf("got (%v, %v), want (false, %v)", adopted, err, errFakeIdentity)
		}
	})

	t.Run("invalid own chain", func(t *testing.T) {
		uc := NewAdopt(Deps{Identity: &fakeIdentity{pub: session.Identity{Chain: []byte("bad")}}})
		adopted, err := uc.Execute(ctx)
		if err == nil || adopted {
			t.Fatalf("got (%v, %v), want (false, error)", adopted, err)
		}
	})

	t.Run("GetAccountChain error", func(t *testing.T) {
		uc := NewAdopt(Deps{
			Identity: &fakeIdentity{pub: session.Identity{Chain: ownBytes, DeviceSignKey: fx.devices["A"].Public().Sign}},
			Chain:    &fakeChain{getErr: errFakeChain},
		})
		adopted, err := uc.Execute(ctx)
		if !errors.Is(err, errFakeChain) || adopted {
			t.Fatalf("got (%v, %v), want (false, %v)", adopted, err, errFakeChain)
		}
	})

	t.Run("invalid stored chain", func(t *testing.T) {
		uc := NewAdopt(Deps{
			Identity: &fakeIdentity{pub: session.Identity{Chain: ownBytes, DeviceSignKey: fx.devices["A"].Public().Sign}},
			Chain:    &fakeChain{stored: []byte("bad")},
		})
		adopted, err := uc.Execute(ctx)
		if err == nil || adopted {
			t.Fatalf("got (%v, %v), want (false, error)", adopted, err)
		}
	})

	t.Run("AdoptChain error stops before notify", func(t *testing.T) {
		h := &fakeHealth{}
		uc := NewAdopt(Deps{
			Identity:  &fakeIdentity{pub: session.Identity{Chain: ownBytes, DeviceSignKey: fx.devices["A"].Public().Sign}},
			Chain:     &fakeChain{stored: longerBytes},
			Core:      &fakeChainCore{adoptErr: errFakeCore},
			Health:    h,
			Clock:     &fakeClock{now: at.Add(time.Hour)},
			Sightings: &fakeSightings{},
		})
		adopted, err := uc.Execute(ctx)
		if !errors.Is(err, errFakeCore) || adopted {
			t.Fatalf("got (%v, %v), want (false, %v)", adopted, err, errFakeCore)
		}
		if len(h.reported) != 0 || len(h.cleared) != 0 {
			t.Fatalf("unexpected health calls after AdoptChain error")
		}
	})
}

func TestAdopt_SkipsAdoptWhenEqualOrShorterAndNotPreferred(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	at := time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)
	fx := newTestChainFixture(t, at, "A", "B")
	fx.addAt(t, fx.recovery, "A", at)
	shorterBytes := fx.chain.Bytes()
	fx.addAt(t, fx.devices["A"], "B", at.Add(time.Minute))
	ownBytes := fx.chain.Bytes()

	for name, serverBytes := range map[string][]byte{"equal": ownBytes, "shorter": shorterBytes} {
		t.Run(name, func(t *testing.T) {
			core := &fakeChainCore{}
			h := &fakeHealth{}
			sightings := &fakeSightings{}
			uc := NewAdopt(Deps{
				Identity:  &fakeIdentity{pub: session.Identity{Chain: ownBytes, DeviceSignKey: fx.devices["A"].Public().Sign}},
				Chain:     &fakeChain{stored: serverBytes},
				Core:      core,
				Health:    h,
				Clock:     &fakeClock{now: at.Add(time.Hour)},
				Sightings: sightings,
			})
			adopted, err := uc.Execute(ctx)
			if err != nil || adopted {
				t.Fatalf("got (%v, %v), want (false, nil)", adopted, err)
			}
			if len(core.adoptedChains) != 0 {
				t.Fatalf("adopted %d chains, want 0", len(core.adoptedChains))
			}
			if len(h.cleared) != 1 || h.cleared[0] != deviceNoticeKey {
				t.Fatalf("cleared = %v, want [%s]", h.cleared, deviceNoticeKey)
			}
			if sightings.writeCalls != 1 {
				t.Fatalf("sightings writeCalls = %d, want 1 on fresh sighting store", sightings.writeCalls)
			}
		})
	}
}

func TestAdopt_AdoptsLongerChainAndReportsRevocationNotice(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	at := time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)
	fx := newTestChainFixture(t, at, "A", "B", "C")
	fx.addAt(t, fx.recovery, "A", at)
	fx.addAt(t, fx.recovery, "B", at.Add(time.Minute))
	fx.addAt(t, fx.recovery, "C", at.Add(2*time.Minute))
	ownBytes := fx.chain.Bytes()

	fx.revokeAt(t, fx.devices["B"], "C", at.Add(3*time.Minute))
	serverBytes := fx.chain.Bytes()

	core := &fakeChainCore{}
	h := &fakeHealth{}
	sightings := &fakeSightings{stored: map[string]int64{}}
	clock := &fakeClock{now: at.Add(time.Hour)}

	uc := NewAdopt(Deps{
		Identity:  &fakeIdentity{pub: session.Identity{Chain: ownBytes, DeviceSignKey: fx.devices["A"].Public().Sign}},
		Chain:     &fakeChain{stored: serverBytes},
		Core:      core,
		Health:    h,
		Clock:     clock,
		Sightings: sightings,
	})

	adopted, err := uc.Execute(ctx)
	if err != nil || !adopted {
		t.Fatalf("got (%v, %v), want (true, nil)", adopted, err)
	}
	if len(core.adoptedChains) != 1 || !bytes.Equal(core.adoptedChains[0], serverBytes) {
		t.Fatalf("expected AdoptChain with serverBytes")
	}
	if len(h.reported) != 1 || h.reported[0].Key != deviceNoticeKey || h.reported[0].Severity != health.Warning {
		t.Fatalf("reported = %+v, want single warning under %s", h.reported, deviceNoticeKey)
	}
	wantText := "A device removed another device from the identity on " + clock.now.Format("2 Jan 2006") + ". If it was not you, restore with the recovery words"
	if h.reported[0].Text != wantText {
		t.Fatalf("notice text = %q, want %q", h.reported[0].Text, wantText)
	}
	if sightings.writeCalls != 1 {
		t.Fatalf("sightings writeCalls = %d, want 1", sightings.writeCalls)
	}

	// Device B (the revoker) receives no revocation notice.
	hRevoker := &fakeHealth{}
	ucRevoker := NewAdopt(Deps{
		Identity:  &fakeIdentity{pub: session.Identity{Chain: serverBytes, DeviceSignKey: fx.devices["B"].Public().Sign}},
		Chain:     &fakeChain{stored: serverBytes},
		Core:      &fakeChainCore{},
		Health:    hRevoker,
		Clock:     clock,
		Sightings: &fakeSightings{stored: map[string]int64{}},
	})
	if _, err := ucRevoker.Execute(ctx); err != nil {
		t.Fatal(err)
	}
	if len(hRevoker.reported) != 0 {
		t.Fatalf("revoker got notices %+v, want none", hRevoker.reported)
	}
}

func TestAdopt_AdoptsPreferredShorterForkAndRecordsForkNotice(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	at := time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)

	fx := newTestChainFixture(t, at, "A", "B", "C", "D")
	fx.addAt(t, fx.recovery, "A", at)
	baseChain := fx.chain

	// Device A adds B and C -> length 4.
	fx.addAt(t, fx.devices["A"], "B", at.Add(time.Minute))
	fx.addAt(t, fx.devices["A"], "C", at.Add(2*time.Minute))
	ownChain := fx.chain

	// Recovery forks from baseChain by adding D -> length 3, shorter than ownChain but preferred.
	forkChain, err := baseChain.AppendDevice(fx.recovery, fx.devices["D"].Public(), "D", at.Add(3*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	fork, isFork := forkChain.FindFork(ownChain)
	if !isFork {
		t.Fatal("expected forkChain to be a fork of ownChain")
	}

	core := &fakeChainCore{}
	h := &fakeHealth{}
	sightings := &fakeSightings{stored: map[string]int64{}}
	clock := &fakeClock{now: at.Add(2 * time.Hour)}

	uc := NewAdopt(Deps{
		Identity:  &fakeIdentity{pub: session.Identity{Chain: ownChain.Bytes(), DeviceSignKey: fx.devices["A"].Public().Sign}},
		Chain:     &fakeChain{stored: forkChain.Bytes()},
		Core:      core,
		Health:    h,
		Clock:     clock,
		Sightings: sightings,
	})

	adopted, err := uc.Execute(ctx)
	if err != nil || !adopted {
		t.Fatalf("got (%v, %v), want (true, nil)", adopted, err)
	}
	if len(core.adoptedChains) != 1 || !bytes.Equal(core.adoptedChains[0], forkChain.Bytes()) {
		t.Fatalf("expected AdoptChain with forkChain")
	}
	forkKey := "fork:" + hex.EncodeToString(fork.ID[:])
	if sightings.stored[forkKey] != clock.now.Unix() {
		t.Fatalf("fork sighting = %d, want %d", sightings.stored[forkKey], clock.now.Unix())
	}
	wantFork := "On " + clock.now.Format("2 Jan 2006") + " the recovery words undid changes of your devices. If it was not you, someone has your recovery words"
	if len(h.reported) != 1 || h.reported[0].Text != wantFork {
		t.Fatalf("reported = %+v, want fork notice %q", h.reported, wantFork)
	}

	// Re-adopting the same fork later does not overwrite the sighting timestamp.
	later := clock.now.Add(identity.CoolingOff - time.Second)
	clock.now = later
	if _, err := uc.Execute(ctx); err != nil {
		t.Fatal(err)
	}
	if sightings.stored[forkKey] != at.Add(2*time.Hour).Unix() {
		t.Fatalf("fork sighting overwritten to %d", sightings.stored[forkKey])
	}
	if len(h.reported) != 2 {
		t.Fatalf("expected fork notice still raised 1s before CoolingOff, reported=%d", len(h.reported))
	}

	// Exactly at CoolingOff boundary, fork notice is cleared.
	clock.now = at.Add(2 * time.Hour).Add(identity.CoolingOff)
	if _, err := uc.Execute(ctx); err != nil {
		t.Fatal(err)
	}
	if len(h.cleared) != 1 || h.cleared[0] != deviceNoticeKey {
		t.Fatalf("cleared = %v, want [%s] at CoolingOff boundary", h.cleared, deviceNoticeKey)
	}
}

func TestAdopt_SightingsFreshClampingReadErrorAndWriteRetry(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	at := time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)

	t.Run("fresh sightings use signer time when older than now", func(t *testing.T) {
		fx := newTestChainFixture(t, at, "A", "B", "C")
		fx.addAt(t, fx.recovery, "A", at)
		fx.addAt(t, fx.recovery, "B", at.Add(time.Minute))
		fx.addAt(t, fx.devices["B"], "C", at.Add(2*time.Minute))
		chainBytes := fx.chain.Bytes()

		// Now is past CoolingOff from signer time -> fresh sightings record signer time, so no notice.
		h := &fakeHealth{}
		sightings := &fakeSightings{stored: nil}
		clock := &fakeClock{now: at.Add(2*time.Minute + identity.CoolingOff)}
		uc := NewAdopt(Deps{
			Identity:  &fakeIdentity{pub: session.Identity{Chain: chainBytes, DeviceSignKey: fx.devices["A"].Public().Sign}},
			Chain:     &fakeChain{stored: chainBytes},
			Core:      &fakeChainCore{},
			Health:    h,
			Clock:     clock,
			Sightings: sightings,
		})
		if _, err := uc.Execute(ctx); err != nil {
			t.Fatal(err)
		}
		if len(h.reported) != 0 {
			t.Fatalf("expected no notice for old entry on fresh sightings, got %+v", h.reported)
		}
		additions := fx.chain.ListDeviceAdditions()
		idHex := hex.EncodeToString(additions[0].ID[:])
		if sightings.stored[idHex] != additions[0].At.Unix() {
			t.Fatalf("stored sighting = %d, want signer time %d", sightings.stored[idHex], additions[0].At.Unix())
		}
		if sightings.readCalls != 1 || sightings.writeCalls != 1 {
			t.Fatalf("readCalls=%d writeCalls=%d, want 1 and 1", sightings.readCalls, sightings.writeCalls)
		}
		// Second run with no changes does not read or write again.
		if _, err := uc.Execute(ctx); err != nil {
			t.Fatal(err)
		}
		if sightings.readCalls != 1 || sightings.writeCalls != 1 {
			t.Fatalf("after second run readCalls=%d writeCalls=%d, want 1 and 1", sightings.readCalls, sightings.writeCalls)
		}
	})

	t.Run("fresh sightings clamp future signer time to now", func(t *testing.T) {
		fx := newTestChainFixture(t, at, "A", "B", "C")
		fx.addAt(t, fx.recovery, "A", at)
		fx.addAt(t, fx.recovery, "B", at.Add(time.Minute))
		futureAt := at.Add(10 * time.Hour)
		fx.addAt(t, fx.devices["B"], "C", futureAt)
		chainBytes := fx.chain.Bytes()

		h := &fakeHealth{}
		sightings := &fakeSightings{stored: nil}
		clock := &fakeClock{now: at.Add(2 * time.Hour)}
		uc := NewAdopt(Deps{
			Identity:  &fakeIdentity{pub: session.Identity{Chain: chainBytes, DeviceSignKey: fx.devices["A"].Public().Sign}},
			Chain:     &fakeChain{stored: chainBytes},
			Core:      &fakeChainCore{},
			Health:    h,
			Clock:     clock,
			Sightings: sightings,
		})
		if _, err := uc.Execute(ctx); err != nil {
			t.Fatal(err)
		}
		additions := fx.chain.ListDeviceAdditions()
		idHex := hex.EncodeToString(additions[0].ID[:])
		if sightings.stored[idHex] != clock.now.Unix() {
			t.Fatalf("stored sighting = %d, want clamped now %d", sightings.stored[idHex], clock.now.Unix())
		}
		if len(h.reported) != 1 {
			t.Fatalf("expected notice for clamped entry, got %+v", h.reported)
		}
	})

	t.Run("read error treats sightings as non-fresh and records at now", func(t *testing.T) {
		fx := newTestChainFixture(t, at, "A", "B", "C")
		fx.addAt(t, fx.recovery, "A", at)
		fx.addAt(t, fx.recovery, "B", at.Add(time.Minute))
		fx.addAt(t, fx.devices["B"], "C", at.Add(2*time.Minute))
		chainBytes := fx.chain.Bytes()

		h := &fakeHealth{}
		sightings := &fakeSightings{readErr: errFakeSightings}
		clock := &fakeClock{now: at.Add(100 * time.Hour)}
		uc := NewAdopt(Deps{
			Identity:  &fakeIdentity{pub: session.Identity{Chain: chainBytes, DeviceSignKey: fx.devices["A"].Public().Sign}},
			Chain:     &fakeChain{stored: chainBytes},
			Core:      &fakeChainCore{},
			Health:    h,
			Clock:     clock,
			Sightings: sightings,
		})
		if _, err := uc.Execute(ctx); err != nil {
			t.Fatal(err)
		}
		additions := fx.chain.ListDeviceAdditions()
		idHex := hex.EncodeToString(additions[0].ID[:])
		if sightings.stored[idHex] != clock.now.Unix() {
			t.Fatalf("stored sighting = %d, want now %d when read failed", sightings.stored[idHex], clock.now.Unix())
		}
		if len(h.reported) != 1 {
			t.Fatalf("expected notice when sighting read failed, got %+v", h.reported)
		}
	})

	t.Run("write failure sets unsaved and retries on next call", func(t *testing.T) {
		fx := newTestChainFixture(t, at, "A")
		fx.addAt(t, fx.recovery, "A", at)
		chainBytes := fx.chain.Bytes()

		sightings := &fakeSightings{stored: nil, writeErr: errFakeSightings}
		uc := NewAdopt(Deps{
			Identity:  &fakeIdentity{pub: session.Identity{Chain: chainBytes, DeviceSignKey: fx.devices["A"].Public().Sign}},
			Chain:     &fakeChain{stored: chainBytes},
			Core:      &fakeChainCore{},
			Health:    &fakeHealth{},
			Clock:     &fakeClock{now: at.Add(time.Hour)},
			Sightings: sightings,
		})
		if _, err := uc.Execute(ctx); err != nil {
			t.Fatal(err)
		}
		if sightings.writeCalls != 1 {
			t.Fatalf("writeCalls = %d, want 1", sightings.writeCalls)
		}
		// Now allow writes; second call retries because isUnsaved is true.
		sightings.writeErr = nil
		if _, err := uc.Execute(ctx); err != nil {
			t.Fatal(err)
		}
		if sightings.writeCalls != 2 {
			t.Fatalf("writeCalls = %d, want 2 after retry", sightings.writeCalls)
		}
		// Third call sees isUnsaved == false and skips writing.
		if _, err := uc.Execute(ctx); err != nil {
			t.Fatal(err)
		}
		if sightings.writeCalls != 2 {
			t.Fatalf("writeCalls = %d, want 2 after saved", sightings.writeCalls)
		}
	})
}

func TestAdopt_NotifyHealthClearAndReportStateTransitions(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	at := time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)
	fx := newTestChainFixture(t, at, "A", "B", "C")
	fx.addAt(t, fx.recovery, "A", at)
	fx.addAt(t, fx.recovery, "B", at.Add(time.Minute))
	baseBytes := fx.chain.Bytes()

	fx.addAt(t, fx.devices["B"], "C", at.Add(2*time.Minute))
	addedBytes := fx.chain.Bytes()

	h := &fakeHealth{clearErr: errFakeHealth}
	clock := &fakeClock{now: at.Add(time.Hour)}
	chain := &fakeChain{stored: baseBytes}
	ident := &fakeIdentity{pub: session.Identity{Chain: baseBytes, DeviceSignKey: fx.devices["A"].Public().Sign}}
	uc := NewAdopt(Deps{
		Identity:  ident,
		Chain:     chain,
		Core:      &fakeChainCore{},
		Health:    h,
		Clock:     clock,
		Sightings: &fakeSightings{stored: map[string]int64{}},
	})

	// Clear fails on first run -> isClean stays false, so second run retries Clear.
	if _, err := uc.Execute(ctx); err != nil {
		t.Fatal(err)
	}
	h.clearErr = nil
	if _, err := uc.Execute(ctx); err != nil {
		t.Fatal(err)
	}
	if len(h.cleared) != 2 {
		t.Fatalf("cleared = %d, want 2 (initial failed + retry)", len(h.cleared))
	}
	// Third clean run skips Clear because isClean is now true.
	if _, err := uc.Execute(ctx); err != nil {
		t.Fatal(err)
	}
	if len(h.cleared) != 2 {
		t.Fatalf("cleared = %d, want 2 when already clean", len(h.cleared))
	}

	// Report fails -> isRaised stays false, so when notice expires Clear is NOT called.
	chain.stored = addedBytes
	h.reportErr = errFakeHealth
	if _, err := uc.Execute(ctx); err != nil {
		t.Fatal(err)
	}
	if len(h.reported) != 1 {
		t.Fatalf("reported = %d, want 1", len(h.reported))
	}
	clock.now = clock.now.Add(identity.CoolingOff)
	if _, err := uc.Execute(ctx); err != nil {
		t.Fatal(err)
	}
	if len(h.cleared) != 2 {
		t.Fatalf("cleared = %d, want 2 when Report had failed", len(h.cleared))
	}
}

func TestLoop_RunsAdoptEveryThirtyRounds(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	at := time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)
	fx := newTestChainFixture(t, at, "A")
	fx.addAt(t, fx.recovery, "A", at)
	chainBytes := fx.chain.Bytes()

	core := &fakeChainCore{pending: account.ChainPublish{IsPending: false}}
	chain := &fakeChain{stored: chainBytes}
	ident := &fakeIdentity{pub: session.Identity{Chain: chainBytes, DeviceSignKey: fx.devices["A"].Public().Sign}}
	h := &fakeHealth{}
	sightings := &fakeSightings{stored: map[string]int64{}}

	clock := &fakeClock{
		now: at.Add(time.Hour),
		onWait: func(call int, _ time.Duration) error {
			// Run 31 rounds (rounds 0..30), then stop.
			if call >= 31 {
				return errFakeWaitStop
			}
			return nil
		},
	}

	loop := NewLoop(Deps{
		Identity:  ident,
		Core:      core,
		Chain:     chain,
		Endorse:   &fakeEndorser{},
		Health:    h,
		Clock:     clock,
		Sightings: sightings,
	}, clock)

	err := loop.Execute(ctx)
	if !errors.Is(err, errFakeWaitStop) {
		t.Fatalf("err = %v, want %v", err, errFakeWaitStop)
	}
	if core.getCalls != 31 {
		t.Fatalf("core.getCalls = %d, want 31", core.getCalls)
	}
	// Adopt ran on round 0 and round 30 only.
	if chain.getCalls != 2 {
		t.Fatalf("chain.getCalls = %d, want 2 (round 0 and round 30)", chain.getCalls)
	}
	for i, w := range clock.waits {
		if w != publishInterval {
			t.Fatalf("wait[%d] = %v, want %v", i, w, publishInterval)
		}
	}
}

func TestLoop_BackoffDoublesCapsAtOneMinuteAndResetsOnSuccess(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	at := time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)
	fx := newTestChainFixture(t, at, "A")
	fx.addAt(t, fx.recovery, "A", at)
	chainBytes := fx.chain.Bytes()

	core := &fakeChainCore{
		getPublishFunc: func(call int) (account.ChainPublish, error) {
			// Fail rounds 0..7 (calls 1..8), succeed on round 8 (call 9).
			if call <= 8 {
				return account.ChainPublish{}, errFakeCore
			}
			return account.ChainPublish{IsPending: false}, nil
		},
	}
	chain := &fakeChain{stored: chainBytes}
	ident := &fakeIdentity{pub: session.Identity{Chain: chainBytes, DeviceSignKey: fx.devices["A"].Public().Sign}}
	h := &fakeHealth{}
	clock := &fakeClock{
		now: at.Add(time.Hour),
		onWait: func(call int, _ time.Duration) error {
			if call >= 9 {
				return errFakeWaitStop
			}
			return nil
		},
	}

	loop := NewLoop(Deps{
		Identity:  ident,
		Core:      core,
		Chain:     chain,
		Endorse:   &fakeEndorser{},
		Health:    h,
		Clock:     clock,
		Sightings: &fakeSightings{stored: map[string]int64{}},
	}, clock)

	err := loop.Execute(ctx)
	if !errors.Is(err, errFakeWaitStop) {
		t.Fatalf("err = %v, want %v", err, errFakeWaitStop)
	}

	wantWaits := []time.Duration{
		1 * time.Second,
		2 * time.Second,
		4 * time.Second,
		8 * time.Second,
		16 * time.Second,
		32 * time.Second,
		60 * time.Second,
		60 * time.Second,
		1 * time.Second,
	}
	if len(clock.waits) != len(wantWaits) {
		t.Fatalf("waits = %v, want %v", clock.waits, wantWaits)
	}
	for i, want := range wantWaits {
		if clock.waits[i] != want {
			t.Fatalf("wait[%d] = %v, want %v", i, clock.waits[i], want)
		}
	}
}

func TestLoop_JoinsWaitPublishAndAdoptErrors(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	core := &fakeChainCore{getErr: errFakeCore}
	ident := &fakeIdentity{err: errFakeIdentity}
	h := &fakeHealth{}
	clock := &fakeClock{
		now: time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC),
		onWait: func(_ int, _ time.Duration) error {
			return errFakeWaitStop
		},
	}

	loop := NewLoop(Deps{
		Identity:  ident,
		Core:      core,
		Chain:     &fakeChain{},
		Endorse:   &fakeEndorser{},
		Health:    h,
		Clock:     clock,
		Sightings: &fakeSightings{},
	}, clock)

	err := loop.Execute(ctx)
	if !errors.Is(err, errFakeWaitStop) || !errors.Is(err, errFakeCore) || !errors.Is(err, errFakeIdentity) {
		t.Fatalf("err = %v, want joined wait+publish+adopt errors", err)
	}
}

func TestLoop_BacksOffOnAdoptFailureAlone(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	core := &fakeChainCore{
		getPublishFunc: func(call int) (account.ChainPublish, error) {
			if call == 1 {
				return account.ChainPublish{IsPending: false}, nil
			}
			return account.ChainPublish{}, errFakeCore
		},
	}
	clock := &fakeClock{
		now: time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC),
		onWait: func(call int, _ time.Duration) error {
			if call >= 2 {
				return errFakeWaitStop
			}
			return nil
		},
	}
	loop := NewLoop(Deps{
		Identity:  &fakeIdentity{err: errFakeIdentity},
		Core:      core,
		Chain:     &fakeChain{},
		Endorse:   &fakeEndorser{},
		Health:    &fakeHealth{},
		Clock:     clock,
		Sightings: &fakeSightings{},
	}, clock)

	if err := loop.Execute(ctx); !errors.Is(err, errFakeWaitStop) {
		t.Fatalf("err = %v, want %v", err, errFakeWaitStop)
	}
	// Round 0 adopt failed -> wait doubles to 2s; round 1 publish failed -> wait stays 2s.
	if len(clock.waits) != 2 || clock.waits[0] != time.Second || clock.waits[1] != 2*time.Second {
		t.Fatalf("waits = %v, want [1s 2s]", clock.waits)
	}
}

func TestLoop_ReportPublishHealthStateMachineAndTruncation(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	h := &fakeHealth{clearErr: errFakeHealth}
	loop := NewLoop(Deps{Health: h}, &fakeClock{})

	// First good round tries to clear; Clear fails so isClean stays false.
	loop.reportPublish(ctx, nil)
	if len(h.cleared) != 1 || h.cleared[0] != publishFailedKey {
		t.Fatalf("cleared = %v, want [%s]", h.cleared, publishFailedKey)
	}

	// Second good round retries Clear and succeeds -> isClean becomes true.
	h.clearErr = nil
	loop.reportPublish(ctx, nil)
	if len(h.cleared) != 2 {
		t.Fatalf("cleared = %d, want 2", len(h.cleared))
	}

	// Third good round skips Clear.
	loop.reportPublish(ctx, nil)
	if len(h.cleared) != 2 {
		t.Fatalf("cleared = %d, want 2 when already clean", len(h.cleared))
	}

	// Publish failure with long message truncates detail to maxDetail runes; Report fails so isFailed stays false.
	longErr := errors.New(strings.Repeat("é", maxDetail+20))
	h.reportErr = errFakeHealth
	loop.reportPublish(ctx, longErr)
	if len(h.reported) != 1 {
		t.Fatalf("reported = %d, want 1", len(h.reported))
	}
	got := h.reported[0]
	if got.Key != publishFailedKey || got.Severity != health.Warning || got.Text != publishFailedText {
		t.Fatalf("reported item = %+v", got)
	}
	if utf8.RuneCountInString(got.Detail) != maxDetail {
		t.Fatalf("detail rune count = %d, want %d", utf8.RuneCountInString(got.Detail), maxDetail)
	}

	// Because Report failed, a subsequent good round does not call Clear while isClean is true.
	loop.reportPublish(ctx, nil)
	if len(h.cleared) != 2 {
		t.Fatalf("cleared = %d, want 2 when Report had failed", len(h.cleared))
	}

	// Now Report succeeds -> isFailed becomes true, so next good round calls Clear.
	h.reportErr = nil
	loop.reportPublish(ctx, errFakeCore)
	loop.reportPublish(ctx, nil)
	if len(h.cleared) != 3 {
		t.Fatalf("cleared = %d, want 3 after reported failure cleared", len(h.cleared))
	}
}

func TestTruncate_HandlesExactLimitAndOverLimit(t *testing.T) {
	t.Parallel()
	exact := strings.Repeat("a", maxDetail)
	if got := truncate(exact, maxDetail); got != exact {
		t.Fatalf("exact length string changed: len=%d", len(got))
	}
	short := "short"
	if got := truncate(short, maxDetail); got != short {
		t.Fatalf("short string = %q, want %q", got, short)
	}
	over := strings.Repeat("日", maxDetail+5)
	got := truncate(over, maxDetail)
	if utf8.RuneCountInString(got) != maxDetail || !utf8.ValidString(got) {
		t.Fatalf("truncated rune count = %d, valid = %v", utf8.RuneCountInString(got), utf8.ValidString(got))
	}
}
