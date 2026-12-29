package devicelink_test

import (
	"context"
	"errors"
	"maps"
	"regexp"
	"sync"
	"time"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
)

const keyName = "identity"

var fingerprint = regexp.MustCompile(`^([0-9A-F]{4} ){7}[0-9A-F]{4}$`)

func getNow() time.Time { return time.Date(2026, time.November, 22, 12, 0, 0, 0, time.UTC) }

func newClock() *testsupport.ManualClock { return testsupport.NewClockAt(getNow()) }

var errKeyRefused = errors.New("the key store refused the call")

// fakeKeyStore is the key store of the machine kept in memory, with the answers of the real one: a missing key is
// plugin.ErrNoKey. A write and a deletion of the key named refused fail, and a read of the key named locked.
type fakeKeyStore struct {
	mu      sync.Mutex
	keys    map[string]string
	refused string
	locked  string
}

func newFakeKeyStore() *fakeKeyStore { return &fakeKeyStore{keys: make(map[string]string)} }

func (s *fakeKeyStore) GetKey(_ context.Context, name string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if name == s.locked {
		return "", errKeyRefused
	}
	value, ok := s.keys[name]
	if !ok {
		return "", plugindomain.ErrNoKey
	}
	return value, nil
}

func (s *fakeKeyStore) SetKey(_ context.Context, name, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if name == s.refused {
		return errKeyRefused
	}
	s.keys[name] = key
	return nil
}

func (s *fakeKeyStore) DeleteKey(_ context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if name == s.refused {
		return errKeyRefused
	}
	if _, ok := s.keys[name]; !ok {
		return plugindomain.ErrNoKey
	}
	delete(s.keys, name)
	return nil
}

func (s *fakeKeyStore) snapshot() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]string, len(s.keys))
	maps.Copy(out, s.keys)
	return out
}

type fakeNames struct{ name string }

func (n fakeNames) GetInstanceName() string { return n.name }
