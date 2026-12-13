package cloud

import (
	"sync"
	"sync/atomic"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// SubscriptionHints passes the hints of the stream to the snapshot and counts the hints that the subscription or the stored
// bytes of the account changed, so the window reads the subscription again. It also counts the catalog versions hinted
// past the highest one of the open stream, so the window lists its cloud vaults again; a stream that opens starts from
// none, so the heads it sends first count once.
type SubscriptionHints struct {
	ports.Snapshot
	changes        atomic.Uint64
	mu             sync.Mutex
	catalogVersion uint64
	catalogChanges uint64
}

// NewSubscriptionHints returns the hints of the snapshot with no change counted.
func NewSubscriptionHints(snapshot ports.Snapshot) *SubscriptionHints {
	return &SubscriptionHints{Snapshot: snapshot, changes: atomic.Uint64{}, mu: sync.Mutex{}, catalogVersion: 0, catalogChanges: 0}
}

// OpenStream forgets the highest catalog version hinted and opens the stream of the snapshot.
func (h *SubscriptionHints) OpenStream() {
	h.mu.Lock()
	h.catalogVersion = 0
	h.mu.Unlock()
	h.Snapshot.OpenStream()
}

// ApplyAccount counts a hint that the subscription, the stored bytes or the catalog changed and passes the hint to the
// snapshot.
func (h *SubscriptionHints) ApplyAccount(hint ports.AccountHint) {
	if hint.IsEntitlementChanged || hint.IsUsageChanged {
		h.changes.Add(1)
	}
	h.mu.Lock()
	if hint.CatalogVersion > h.catalogVersion {
		h.catalogVersion = hint.CatalogVersion
		h.catalogChanges++
	}
	h.mu.Unlock()
	h.Snapshot.ApplyAccount(hint)
}

// CountSubscriptionChanges returns how many hints named a change of the subscription or of the stored bytes.
func (h *SubscriptionHints) CountSubscriptionChanges() uint64 {
	return h.changes.Load()
}

// CountCatalogChanges returns how many hints named a catalog version past the highest one of their stream.
func (h *SubscriptionHints) CountCatalogChanges() uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.catalogChanges
}
