package devicelink

import (
	"context"
	"testing"
	"time"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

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

func createIdentity(t *testing.T, now time.Time) (IdentityRecord, identitylib.State) {
	t.Helper()
	deps := identity.NewDeps(&memKeyStore{keys: map[string]string{}}, staticDeviceName{name: "Laptop"}, testsupport.NewClockAt(now), testsupport.GetMachineEntropy()).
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
