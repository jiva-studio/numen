package identity

import (
	"context"
	"encoding/base64"
	"sync"

	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

const pendingRestoreKeyName = "pending-restore"

type pendingRestore struct {
	recovery identitylib.RecoveryKey
	device   identitylib.DeviceKey
	mark     identitylib.Mark
	refusal  error
}

// restoreHold changes the restore that waits for the account chain of a sync plugin: replace and discard take the
// lock of the store themselves, and hold waits for the lock and returns the store with the function that gives it back.
type restoreHold interface {
	replace(next *pendingRestore)
	discard(ctx context.Context)
	hold() (*pendingStore, func())
}

// restoreReader reads the restore that waits for the account chain of a sync plugin; read and readRefusal take the lock of the
// store themselves.
type restoreReader interface {
	read() *pendingRestore
	readRefusal() error
}

// pendingStore keeps the one restore that waits for the account chain of a sync plugin. The key store holds it too, so that a restart of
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

func (s *pendingStore) hold() (*pendingStore, func()) {
	s.mu.Lock()
	s.loadLocked()
	return s, s.mu.Unlock
}

func (s *pendingStore) loadLocked() {
	if s.keys == nil || s.loaded {
		return
	}
	value, err := s.keys.GetKey(context.Background(), pendingRestoreKeyName)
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
	_ = s.keys.DeleteKey(context.Background(), pendingRestoreKeyName)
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

func (s *pendingStore) forgetLocked(ctx context.Context) {
	if s.keys != nil {
		_ = s.keys.DeleteKey(ctx, pendingRestoreKeyName)
	}
}

func (s *pendingStore) clearLocked() { s.current = nil }

func (s *pendingStore) replace(next *pendingRestore) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loaded = true
	s.current = next
	s.signal.notify()
}

func (s *pendingStore) discard(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loaded = true
	s.forgetLocked(ctx)
	if s.current != nil {
		s.clearLocked()
		s.signal.notify()
	}
}

func (s *pendingStore) read() *pendingRestore {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadLocked()
	if s.current == nil || s.current.refusal != nil {
		return nil
	}
	return s.current
}

func (s *pendingStore) readRefusal() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadLocked()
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
