package identity

import (
	"context"
	"encoding/base64"
	"sync"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/keyentry"
	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

type pendingRestore struct {
	recovery identitylib.RecoveryKey
	device   identitylib.DeviceKey
	mark     identitylib.Mark
	refusal  error
}

// restoreHold changes the restore that waits for the account chain of an identity:link plugin: discard takes the lock of the
// store itself, and hold waits for the lock and returns the store with the function that gives it back. A call that
// holds the store as well as the creation gate takes the store first.
type restoreHold interface {
	discard(ctx context.Context) error
	attach(keys pluginport.KeyStore)
	hold(ctx context.Context) (*pendingStore, func())
}

// restoreReader reads the restore that waits for the account chain of an identity:link plugin; read and readRefusal take the lock of the
// store themselves.
type restoreReader interface {
	read(ctx context.Context) *pendingRestore
	readRefusal(ctx context.Context) error
}

// pendingStore keeps the one restore that waits for the account chain of an identity:link plugin. The key store holds it too, so that a restart of
// the app does not end it: the first read after the start of the app reads it back.
type pendingStore struct {
	mu      sync.Mutex
	current *pendingRestore
	keys    pluginport.KeyStore
	loaded  bool
	signal  *changeSignal
}

func newPendingStore(signal *changeSignal) *pendingStore { return &pendingStore{signal: signal} }

func (s *pendingStore) attach(keys pluginport.KeyStore) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.keys == nil {
		s.keys = keys
	}
}

func (s *pendingStore) hold(ctx context.Context) (*pendingStore, func()) {
	s.mu.Lock()
	s.loadFromKeyStore(ctx)
	return s, s.mu.Unlock
}

func (s *pendingStore) loadFromKeyStore(ctx context.Context) {
	if s.keys == nil || s.loaded {
		return
	}
	value, err := s.keys.GetKey(ctx, keyentry.PendingRestore)
	if isNoKey(err) {
		s.loaded = true
		return
	}
	if err != nil {
		return
	}
	s.loaded = true
	if restore, ok := readPendingRestore(value); ok {
		s.current = restore
		s.signal.notify()
		return
	}
	if err := s.keys.DeleteKey(ctx, keyentry.PendingRestore); err != nil && !isNoKey(err) {
		s.loaded = false
	}
}

func readPendingRestore(value string) (*pendingRestore, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return nil, false
	}
	pending, err := identitylib.ParsePendingRestore(raw)
	if err != nil {
		return nil, false
	}
	recovery, err := pending.Secret.DeriveRecoveryKey()
	if err != nil {
		return nil, false
	}
	return &pendingRestore{recovery: recovery, device: pending.Device, mark: pending.Mark}, true
}

func (s *pendingStore) forgetLocked(ctx context.Context) error {
	if s.keys == nil {
		return nil
	}
	if err := s.keys.DeleteKey(ctx, keyentry.PendingRestore); err != nil && !isNoKey(err) {
		return err
	}
	return nil
}

func (s *pendingStore) clearLocked() { s.current = nil }

func (s *pendingStore) replaceLocked(next *pendingRestore) {
	s.loaded = true
	s.current = next
	s.signal.notify()
}

func (s *pendingStore) discard(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.discardLocked(ctx)
}

func (s *pendingStore) discardLocked(ctx context.Context) error {
	s.loaded = true
	err := s.forgetLocked(ctx)
	if s.current != nil {
		s.clearLocked()
		s.signal.notify()
	}
	return err
}

func (s *pendingStore) read(ctx context.Context) *pendingRestore {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadFromKeyStore(ctx)
	if s.current == nil || s.current.refusal != nil {
		return nil
	}
	return s.current
}

func (s *pendingStore) readRefusal(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadFromKeyStore(ctx)
	if s.current == nil {
		return nil
	}
	return s.current.refusal
}

func (s *pendingStore) refuseLocked(restore *pendingRestore, reason error) {
	restore.recovery = identitylib.RecoveryKey{}
	restore.device = identitylib.DeviceKey{}
	restore.refusal = reason
	s.signal.notify()
}

func encodePendingRestore(pending identitylib.PendingRestore) string {
	return base64.RawURLEncoding.EncodeToString(pending.Bytes())
}
