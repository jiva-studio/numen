package identity_test

import (
	"context"
	"encoding/base64"
	"sync"
	"testing"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

// fakeChainStore is the chain file of one device kept in memory.
type fakeChainStore struct {
	mu         sync.Mutex
	chain      []byte
	writes     int
	beforeRead func()
}

func (s *fakeChainStore) runBeforeNextRead(hook func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.beforeRead = hook
}

func (s *fakeChainStore) Read(context.Context) ([]byte, error) {
	s.mu.Lock()
	hook := s.beforeRead
	s.beforeRead = nil
	s.mu.Unlock()
	if hook != nil {
		hook()
	}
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

// storedDevice is one device: its key store and its chain file. The use cases are made over its deps at each call.
type storedDevice struct {
	keys   *fakeKeyStore
	chains *fakeChainStore
	deps   identity.Deps
}

func newStoredDevice(name string, clock *testsupport.ManualClock) *storedDevice {
	keys, chains := newFakeKeyStore(), &fakeChainStore{}
	deps := identity.NewDeps(keys, fakeNames{name: name}, clock, testsupport.GetMachineEntropy()).WithChains(chains)
	return &storedDevice{keys: keys, chains: chains, deps: deps}
}

func (d *storedDevice) create() *identity.SeededCreate   { return identity.NewSeededCreate(d.deps) }
func (d *storedDevice) get() *identity.GetIdentity       { return identity.NewGetIdentity(d.deps) }
func (d *storedDevice) stored() *identity.StoredIdentity { return identity.NewStoredIdentity(d.deps) }
func (d *storedDevice) seal() *identity.SealData         { return identity.NewSealData(d.deps) }
func (d *storedDevice) remove() *identity.DeleteIdentity { return identity.NewDeleteIdentity(d.deps) }

func (d *storedDevice) createAccount(tb testing.TB) identitydomain.Identity {
	tb.Helper()
	made, err := d.create().Execute(tb.Context(), getLegalWords())
	if err != nil {
		tb.Fatalf("create identity: %v", err)
	}
	return made
}

func (d *storedDevice) readChain(tb testing.TB) identitylib.Chain {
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

func adoptChain(ctx context.Context, stored *identity.StoredIdentity, raw []byte) error {
	chain, err := identitylib.ParseChain(raw)
	if err != nil {
		return err
	}
	state, err := stored.ReadState(ctx)
	if err != nil {
		return err
	}
	_, err = stored.AdoptChain(ctx, state, chain)
	return err
}

func (d *storedDevice) readRecord(tb testing.TB) identitylib.Record {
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
