package chaincourier

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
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
			if len(h.cleared) != 1 || h.cleared[0] != noticeKey {
				t.Fatalf("cleared = %v, want [%s]", h.cleared, noticeKey)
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
	if len(h.reported) != 1 || h.reported[0].Key != noticeKey || h.reported[0].Severity != health.Warning {
		t.Fatalf("reported = %+v, want single warning under %s", h.reported, noticeKey)
	}
	wantText := devicenotice.GetRevokedNotice(clock.now)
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
	forkKey := devicenotice.GetForkKey(fork)
	if sightings.stored[forkKey] != clock.now.Unix() {
		t.Fatalf("fork sighting = %d, want %d", sightings.stored[forkKey], clock.now.Unix())
	}
	if len(h.reported) != 1 || h.reported[0].Text != devicenotice.GetForkNotice(clock.now) {
		t.Fatalf("reported = %+v, want fork notice %q", h.reported, devicenotice.GetForkNotice(clock.now))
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
	if len(h.cleared) != 1 || h.cleared[0] != noticeKey {
		t.Fatalf("cleared = %v, want [%s] at CoolingOff boundary", h.cleared, noticeKey)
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
		additions := fx.chain.GetRoster().ListDeviceAdditions()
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
		additions := fx.chain.GetRoster().ListDeviceAdditions()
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
		additions := fx.chain.GetRoster().ListDeviceAdditions()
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
		// Now allow writes; the second call writes the sightings the first could not.
		sightings.writeErr = nil
		if _, err := uc.Execute(ctx); err != nil {
			t.Fatal(err)
		}
		if sightings.writeCalls != 2 {
			t.Fatalf("writeCalls = %d, want 2 after retry", sightings.writeCalls)
		}
		// The third call has nothing new and writes nothing.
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

func TestAdopt_ClearsTheNoticeOfAnotherDeviceOnceItIsOld(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	at := time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)
	fx := newTestChainFixture(t, at, "A", "B", "C")
	fx.addAt(t, fx.recovery, "A", at)
	fx.addAt(t, fx.recovery, "B", at.Add(time.Minute))
	baseBytes := fx.chain.Bytes()
	fx.addAt(t, fx.devices["B"], "C", at.Add(2*time.Minute))
	addedBytes := fx.chain.Bytes()
	h := &fakeHealth{}
	clock := &fakeClock{now: at.Add(time.Hour)}
	chain := &fakeChain{stored: baseBytes}
	uc := NewAdopt(Deps{
		Identity:  &fakeIdentity{pub: session.Identity{Chain: baseBytes, DeviceSignKey: fx.devices["A"].Public().Sign}},
		Chain:     chain,
		Core:      &fakeChainCore{},
		Health:    h,
		Clock:     clock,
		Sightings: &fakeSightings{stored: map[string]int64{}},
	})
	if _, err := uc.Execute(ctx); err != nil {
		t.Fatal(err)
	}
	chain.stored = addedBytes
	if _, err := uc.Execute(ctx); err != nil {
		t.Fatal(err)
	}

	clock.now = clock.now.Add(identity.CoolingOff)
	if _, err := uc.Execute(ctx); err != nil {
		t.Fatal(err)
	}

	if len(h.reported) != 1 || len(h.cleared) != 2 {
		t.Errorf("reported %d, cleared %d; want the notice raised once and cleared again once it is old", len(h.reported), len(h.cleared))
	}
}
