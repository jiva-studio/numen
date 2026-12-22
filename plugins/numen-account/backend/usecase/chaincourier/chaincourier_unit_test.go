package chaincourier

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
)

var (
	errFakeCore     = errors.New("fake core failure")
	errFakeChain    = errors.New("fake chain failure")
	errFakeIdentity = errors.New("fake identity failure")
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

	t.Run("AdoptChain error", func(t *testing.T) {
		uc := NewAdopt(Deps{
			Identity: &fakeIdentity{pub: session.Identity{Chain: ownBytes, DeviceSignKey: fx.devices["A"].Public().Sign}},
			Chain:    &fakeChain{stored: longerBytes},
			Core:     &fakeChainCore{adoptErr: errFakeCore},
		})
		adopted, err := uc.Execute(ctx)
		if !errors.Is(err, errFakeCore) || adopted {
			t.Fatalf("got (%v, %v), want (false, %v)", adopted, err, errFakeCore)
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
			uc := NewAdopt(Deps{
				Identity: &fakeIdentity{pub: session.Identity{Chain: ownBytes, DeviceSignKey: fx.devices["A"].Public().Sign}},
				Chain:    &fakeChain{stored: serverBytes},
				Core:     core,
			})
			adopted, err := uc.Execute(ctx)
			if err != nil || adopted {
				t.Fatalf("got (%v, %v), want (false, nil)", adopted, err)
			}
			if len(core.adoptedChains) != 0 {
				t.Fatalf("adopted %d chains, want 0", len(core.adoptedChains))
			}
		})
	}
}

func TestAdopt_AdoptsALongerChain(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)
	fx := newTestChainFixture(t, at, "A", "B", "C")
	fx.addAt(t, fx.recovery, "A", at)
	fx.addAt(t, fx.recovery, "B", at.Add(time.Minute))
	fx.addAt(t, fx.recovery, "C", at.Add(2*time.Minute))
	ownBytes := fx.chain.Bytes()
	fx.revokeAt(t, fx.devices["B"], "C", at.Add(3*time.Minute))
	serverBytes := fx.chain.Bytes()
	core := &fakeChainCore{}

	adopted, err := NewAdopt(Deps{
		Identity: &fakeIdentity{pub: session.Identity{Chain: ownBytes, DeviceSignKey: fx.devices["A"].Public().Sign}},
		Chain:    &fakeChain{stored: serverBytes},
		Core:     core,
	}).Execute(t.Context())

	if err != nil || !adopted {
		t.Fatalf("got (%v, %v), want (true, nil)", adopted, err)
	}
	if len(core.adoptedChains) != 1 || !bytes.Equal(core.adoptedChains[0], serverBytes) {
		t.Fatalf("adopted = %d chains, want the chain of the server", len(core.adoptedChains))
	}
}

func TestAdopt_AdoptsAShorterChainOfTheRecoveryWordsThatOutranksItsOwn(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)
	fx := newTestChainFixture(t, at, "A", "B", "C", "D")
	fx.addAt(t, fx.recovery, "A", at)
	baseChain := fx.chain
	fx.addAt(t, fx.devices["A"], "B", at.Add(time.Minute))
	fx.addAt(t, fx.devices["A"], "C", at.Add(2*time.Minute))
	ownChain := fx.chain
	forkChain, err := baseChain.AppendDevice(fx.recovery, fx.devices["D"].Public(), "D", at.Add(3*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	core := &fakeChainCore{}

	adopted, err := NewAdopt(Deps{
		Identity: &fakeIdentity{pub: session.Identity{Chain: ownChain.Bytes(), DeviceSignKey: fx.devices["A"].Public().Sign}},
		Chain:    &fakeChain{stored: forkChain.Bytes()},
		Core:     core,
	}).Execute(t.Context())

	if err != nil || !adopted {
		t.Fatalf("got (%v, %v), want (true, nil)", adopted, err)
	}
	if len(core.adoptedChains) != 1 || !bytes.Equal(core.adoptedChains[0], forkChain.Bytes()) {
		t.Fatalf("adopted = %d chains, want the chain of the recovery words", len(core.adoptedChains))
	}
}
