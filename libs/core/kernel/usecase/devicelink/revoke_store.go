package devicelink

import (
	"sync"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

// pendingRevoke is the revoke that waits for the server: its chain, the device it removes, the answers of the plugins that keep
// logs of the account by plugin id, and how far it went at the server.
type pendingRevoke struct {
	chain    identitylib.Chain
	device   []byte
	attempts int
	answers  map[string]revokeAnswer
	progress identitydomain.RevokeProgress
}

// revokeAnswer is the answer of one plugin to a pending revoke.
type revokeAnswer struct {
	boundaries []identitylib.LogPosition
	isDeclined bool
}

// revokeHold is the revoke that waits for the server, which the use cases take under the lock of the store: hold waits for the
// lock and returns the store with the function that gives it back. A use case that takes both stores takes the links first.
type revokeHold interface {
	hold() (*revokeStore, func())
}

// revokeStore keeps the one revoke that waits for the server, the reason of each revoke that ended without the server taking
// it by the key of its device, and the length of a longer chain the server holds.
type revokeStore struct {
	mu          sync.Mutex
	revoke      *pendingRevoke
	failures    map[string]string
	staleLength uint32
	signal      changeNotifier
}

func newRevokeStore(signal *changeSignal) *revokeStore {
	return &revokeStore{revoke: nil, failures: map[string]string{}, staleLength: 0, signal: signal}
}

func (s *revokeStore) hold() (*revokeStore, func()) {
	s.mu.Lock()
	return s, s.mu.Unlock
}

func (s *revokeStore) notifyLocked() { s.signal.notify() }

func (s *revokeStore) failRevokeLocked(reason string) {
	s.failures[string(s.revoke.device)] = reason
	s.revoke = nil
	s.notifyLocked()
}

func (p *pendingRevoke) endHold() {
	if p.progress == identitydomain.RevokeHeld {
		p.progress = identitydomain.RevokeSignedOut
	}
}
