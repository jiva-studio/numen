package chaincourier

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"maps"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/devicenotice"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
)

var (
	errFakeCore      = errors.New("fake core failure")
	errFakeChain     = errors.New("fake chain failure")
	errFakeIdentity  = errors.New("fake identity failure")
	errFakeHealth    = errors.New("fake health failure")
	errFakeSightings = errors.New("fake sightings failure")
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
	pending       account.ChainPublish
	getErr        error
	putErr        error
	adoptErr      error
	getCalls      int
	putReports    []publishedReport
	adoptedChains [][]byte
	progress      []revokeReport
	progressErr   error
}

type revokeReport struct {
	device   []byte
	progress account.RevokeProgress
	detail   string
}

func (f *fakeChainCore) GetChainPublish(_ context.Context) (account.ChainPublish, error) {
	f.getCalls++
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

func (f *fakeChainCore) PutRevokeProgress(_ context.Context, device []byte, progress account.RevokeProgress, detail string) error {
	f.progress = append(f.progress, revokeReport{device: bytes.Clone(device), progress: progress, detail: detail})
	return f.progressErr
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

func (f *fakeChain) AppendChain(_ context.Context, chain []byte) ([]byte, error) {
	f.appendCalls++
	f.appended = append(f.appended, bytes.Clone(chain))
	if f.appendErr != nil {
		return nil, f.appendErr
	}
	f.stored = bytes.Clone(chain)
	return bytes.Clone(chain), nil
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
	uc := NewPublish(Deps{Core: core, Chain: chain})

	isPending, err := uc.Execute(ctx)
	if err != nil || isPending {
		t.Fatalf("got (%v, %v), want (false, nil)", isPending, err)
	}
	if chain.appendCalls != 0 || len(core.putReports) != 0 {
		t.Fatalf("unexpected calls when not pending: append=%d put=%d", chain.appendCalls, len(core.putReports))
	}

	core.getErr = errFakeCore
	isPending, err = uc.Execute(ctx)
	if !errors.Is(err, errFakeCore) || isPending {
		t.Fatalf("got (%v, %v), want (false, %v)", isPending, err, errFakeCore)
	}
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

		isPending, err := NewPublish(Deps{Core: core, Chain: chain}).Execute(ctx)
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

		isPending, err := NewPublish(Deps{Core: core, Chain: chain}).Execute(ctx)
		if !errors.Is(err, errFakeCore) || !isPending {
			t.Fatalf("got (%v, %v), want (true, %v)", isPending, err, errFakeCore)
		}
	})

	t.Run("non-stale append error returns false and skips PutChainPublished", func(t *testing.T) {
		core := &fakeChainCore{pending: account.ChainPublish{IsPending: true, Chain: pendingBytes}}
		chain := &fakeChain{stored: storedBytes, appendErr: errFakeChain}

		isPending, err := NewPublish(Deps{Core: core, Chain: chain}).Execute(ctx)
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

		isPending, err := NewPublish(Deps{Core: core, Chain: chain}).Execute(ctx)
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
			uc := NewAdopt(Deps{
				Identity:  &fakeIdentity{pub: session.Identity{Chain: ownBytes, DeviceSignKey: fx.devices["A"].Public().Sign}},
				Chain:     &fakeChain{stored: serverBytes},
				Core:      core,
				Health:    h,
				Clock:     &fakeClock{now: at.Add(time.Hour)},
				Sightings: &fakeSightings{},
			})
			adopted, err := uc.Execute(ctx)
			if err != nil || adopted {
				t.Fatalf("got (%v, %v), want (false, nil)", adopted, err)
			}
			if len(core.adoptedChains) != 0 {
				t.Fatalf("adopted %d chains, want 0", len(core.adoptedChains))
			}
			if len(h.cleared) != 1 || h.cleared[0] != noticeKey {
				t.Fatalf("cleared = %v, want [%s]", h.cleared, noticeKey)
			}
		})
	}
}

func TestAdopt_AdoptsALongerChainAndRaisesNoNoticeOfTheDevicesAnotherDeviceChanged(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	at := time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)
	fx := newTestChainFixture(t, at, "A", "B", "C", "D")
	fx.addAt(t, fx.recovery, "A", at)
	fx.addAt(t, fx.recovery, "B", at.Add(time.Minute))
	fx.addAt(t, fx.recovery, "C", at.Add(2*time.Minute))
	ownBytes := fx.chain.Bytes()
	fx.revokeAt(t, fx.devices["B"], "C", at.Add(3*time.Minute))
	fx.addAt(t, fx.devices["B"], "D", at.Add(4*time.Minute))
	serverBytes := fx.chain.Bytes()
	core := &fakeChainCore{}
	h := &fakeHealth{}
	uc := NewAdopt(Deps{
		Identity:  &fakeIdentity{pub: session.Identity{Chain: ownBytes, DeviceSignKey: fx.devices["A"].Public().Sign}},
		Chain:     &fakeChain{stored: serverBytes},
		Core:      core,
		Health:    h,
		Clock:     &fakeClock{now: at.Add(time.Hour)},
		Sightings: &fakeSightings{stored: map[string]int64{}},
	})

	adopted, err := uc.Execute(ctx)

	if err != nil || !adopted || len(core.adoptedChains) != 1 || !bytes.Equal(core.adoptedChains[0], serverBytes) {
		t.Fatalf("got (%v, %v), want the chain of the server adopted", adopted, err)
	}
	if len(h.reported) != 0 || len(h.cleared) != 1 {
		t.Errorf("reported %+v, cleared %v; want no notice and the old one cleared", h.reported, h.cleared)
	}
}

type forkFixture struct {
	testChainFixture
	own  identity.Chain
	fork identity.Chain
	at   time.Time
}

func newForkFixture(t *testing.T) forkFixture {
	t.Helper()
	at := time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)
	fx := newTestChainFixture(t, at, "A", "B", "C", "D")
	fx.addAt(t, fx.recovery, "A", at)
	base := fx.chain
	// Device A adds B and C; the recovery words fork from before them by adding D, a shorter chain that is preferred.
	fx.addAt(t, fx.devices["A"], "B", at.Add(time.Minute))
	fx.addAt(t, fx.devices["A"], "C", at.Add(2*time.Minute))
	fork, err := base.AppendDevice(fx.recovery, fx.devices["D"].Public(), "D", at.Add(3*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	return forkFixture{testChainFixture: fx, own: fx.chain, fork: fork, at: at}
}

func TestAdopt_AdoptsPreferredShorterForkAndRecordsForkNotice(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	fx := newForkFixture(t)
	fork, isFork := fx.fork.FindFork(fx.own)
	if !isFork {
		t.Fatal("expected the chain of the recovery words to be a fork of the own chain")
	}
	core := &fakeChainCore{}
	h := &fakeHealth{}
	sightings := &fakeSightings{stored: map[string]int64{}}
	seenAt := fx.at.Add(2 * time.Hour)
	clock := &fakeClock{now: seenAt}
	uc := NewAdopt(Deps{
		Identity:  &fakeIdentity{pub: session.Identity{Chain: fx.own.Bytes(), DeviceSignKey: fx.devices["A"].Public().Sign}},
		Chain:     &fakeChain{stored: fx.fork.Bytes()},
		Core:      core,
		Health:    h,
		Clock:     clock,
		Sightings: sightings,
	})

	adopted, err := uc.Execute(ctx)
	if err != nil || !adopted {
		t.Fatalf("got (%v, %v), want (true, nil)", adopted, err)
	}
	if len(core.adoptedChains) != 1 || !bytes.Equal(core.adoptedChains[0], fx.fork.Bytes()) {
		t.Fatalf("expected AdoptChain with the fork")
	}
	forkKey := devicenotice.GetForkKey(fork)
	if sightings.stored[forkKey] != seenAt.Unix() {
		t.Fatalf("fork sighting = %d, want %d", sightings.stored[forkKey], seenAt.Unix())
	}
	if len(h.reported) != 1 || h.reported[0].Key != noticeKey || h.reported[0].Severity != health.Warning || h.reported[0].Text != devicenotice.GetForkNotice(seenAt) {
		t.Fatalf("reported = %+v, want the fork notice %q", h.reported, devicenotice.GetForkNotice(seenAt))
	}

	// Adopting the same fork later keeps the first sighting.
	clock.now = seenAt.Add(identity.CoolingOff - time.Second)
	if _, err := uc.Execute(ctx); err != nil {
		t.Fatal(err)
	}
	if sightings.stored[forkKey] != seenAt.Unix() {
		t.Fatalf("fork sighting overwritten to %d", sightings.stored[forkKey])
	}
	if len(h.reported) != 2 {
		t.Fatalf("expected fork notice still raised 1s before CoolingOff, reported=%d", len(h.reported))
	}

	// Exactly at CoolingOff boundary, fork notice is cleared.
	clock.now = seenAt.Add(identity.CoolingOff)
	if _, err := uc.Execute(ctx); err != nil {
		t.Fatal(err)
	}
	if len(h.cleared) != 1 || h.cleared[0] != noticeKey {
		t.Fatalf("cleared = %v, want [%s] at CoolingOff boundary", h.cleared, noticeKey)
	}
}

func TestAdopt_WritesTheSightingsAgainAfterAFailedWrite(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	fx := newForkFixture(t)
	sightings := &fakeSightings{readErr: errFakeSightings, writeErr: errFakeSightings}
	uc := NewAdopt(Deps{
		Identity:  &fakeIdentity{pub: session.Identity{Chain: fx.own.Bytes(), DeviceSignKey: fx.devices["A"].Public().Sign}},
		Chain:     &fakeChain{stored: fx.fork.Bytes()},
		Core:      &fakeChainCore{},
		Health:    &fakeHealth{},
		Clock:     &fakeClock{now: fx.at.Add(time.Hour)},
		Sightings: sightings,
	})
	if _, err := uc.Execute(ctx); err != nil {
		t.Fatal(err)
	}
	sightings.writeErr = nil
	if _, err := uc.Execute(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := uc.Execute(ctx); err != nil {
		t.Fatal(err)
	}

	if sightings.readCalls != 1 || sightings.writeCalls != 2 {
		t.Errorf("readCalls=%d writeCalls=%d, want one read, the failed write and its retry", sightings.readCalls, sightings.writeCalls)
	}
}

func TestAdopt_NotifyHealthClearAndReportStateTransitions(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	fx := newForkFixture(t)
	h := &fakeHealth{clearErr: errFakeHealth}
	clock := &fakeClock{now: fx.at.Add(time.Hour)}
	chain := &fakeChain{stored: fx.own.Bytes()}
	uc := NewAdopt(Deps{
		Identity:  &fakeIdentity{pub: session.Identity{Chain: fx.own.Bytes(), DeviceSignKey: fx.devices["A"].Public().Sign}},
		Chain:     chain,
		Core:      &fakeChainCore{},
		Health:    h,
		Clock:     clock,
		Sightings: &fakeSightings{stored: map[string]int64{}},
	})

	// Clear fails on first run, so the second run retries Clear.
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
	// A third clean run skips Clear.
	if _, err := uc.Execute(ctx); err != nil {
		t.Fatal(err)
	}
	if len(h.cleared) != 2 {
		t.Fatalf("cleared = %d, want 2 when already clean", len(h.cleared))
	}

	// Report fails, so when the notice expires Clear is not called.
	chain.stored = fx.fork.Bytes()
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
