package devicelink

import (
	"bytes"
	"context"
	"sync"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

// pendingRevoke is a revoke that waits for the server: the device it removes, its chain signed over the chain base, the answers of
// the plugins that keep logs of the account by plugin id, and how far it went at the server. One read back from the key store has no
// chain and no base until it is offered.
type pendingRevoke struct {
	device   []byte
	chain    identitylib.Chain
	base     []byte
	attempts int
	answers  map[string]revokeAnswer
	progress identitydomain.RevokeProgress
}

// revokeAnswer is the answer of one plugin to a pending revoke.
type revokeAnswer struct {
	boundaries []identitylib.LogPosition
	isDeclined bool
}

// revokeOffer is the revoke a plugin was last given to publish, which its next answer of the server is about.
type revokeOffer struct {
	device []byte
	chain  identitylib.Chain
}

// revokeHold is the revokes that wait for the server, which the use cases take under the lock of the store: hold waits for the
// lock, reads what an earlier run left and returns the store with the function that keeps its changes and gives it back. A use case
// that takes both stores takes the links first.
type revokeHold interface {
	attach(keys func() pluginport.KeyStore)
	hold(ctx context.Context) (*revokeStore, func())
}

// revokeStore keeps the removals of devices, the revoke each plugin was given, and the length of a longer chain the server holds.
type revokeStore struct {
	mu          sync.Mutex
	removals    removalList
	offers      map[string]revokeOffer
	staleLength uint32
	entry       removalEntry
	signal      changeNotifier
}

func newRevokeStore(signal *changeSignal) *revokeStore {
	return &revokeStore{removals: newRemovalList(), offers: map[string]revokeOffer{}, signal: signal}
}

func (s *revokeStore) attach(keys func() pluginport.KeyStore) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.entry.keys == nil {
		s.entry.keys = keys
	}
}

func (s *revokeStore) hold(ctx context.Context) (*revokeStore, func()) {
	s.mu.Lock()
	s.loadRemovalsLocked(ctx)
	return s, func() { s.releaseLocked(ctx) }
}

func (s *revokeStore) releaseLocked(ctx context.Context) {
	defer s.mu.Unlock()
	// A change the key store refused is written by the next release.
	if err := s.saveRemovalsLocked(ctx); err != nil {
		return
	}
}

func (s *revokeStore) notifyLocked() { s.signal.notify() }

func (s *revokeStore) addRevokeLocked(ctx context.Context, revoke *pendingRevoke) error {
	earlier := s.removals.clone()
	s.removals.add(revoke)
	if err := s.saveRemovalsLocked(ctx); err != nil {
		s.removals = earlier
		return err
	}
	s.notifyLocked()
	return nil
}

func (s *revokeStore) failLocked(device []byte, reason string) {
	s.removals.fail(device, reason)
	s.notifyLocked()
}

func (s *revokeStore) clearLocked() {
	hadWork := len(s.removals.pending) > 0
	s.removals, s.offers = newRemovalList(), map[string]revokeOffer{}
	if hadWork {
		s.notifyLocked()
	}
}

func (s *revokeStore) settleLocked(state identitylib.State) {
	if !bytes.Equal(s.removals.owner, state.Record.Device.SignerKey()) || state.Status == identitylib.StatusRevoked {
		s.clearLocked()
		return
	}
	if s.removals.dropInactive(state.Chain.GetRoster()) {
		s.notifyLocked()
	}
}

func (p *pendingRevoke) isHeld() bool { return p.progress == identitydomain.RevokeHeld }

func (p *pendingRevoke) endHold() {
	if p.isHeld() {
		p.progress = identitydomain.RevokeSignedOut
	}
}
