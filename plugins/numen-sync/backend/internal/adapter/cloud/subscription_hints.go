package cloud

import (
	"sync"
	"sync/atomic"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// SubscriptionHints counts subscription, usage and catalog changes from the hints and passes the hints to the snapshot.
type SubscriptionHints struct {
	ports.Snapshot
	changes        atomic.Uint64
	mu             sync.Mutex
	catalogVersion uint64
	catalogChanges uint64
}

// NewSubscriptionHints returns SubscriptionHints over the snapshot.
func NewSubscriptionHints(snapshot ports.Snapshot) *SubscriptionHints {
	return &SubscriptionHints{Snapshot: snapshot, changes: atomic.Uint64{}, mu: sync.Mutex{}, catalogVersion: 0, catalogChanges: 0}
}

// OpenStream resets the catalog version, so the first hint of a new stream counts.
func (h *SubscriptionHints) OpenStream() {
	h.mu.Lock()
	h.catalogVersion = 0
	h.mu.Unlock()
	h.Snapshot.OpenStream()
}

// ApplyAccount counts the hint and passes it to the snapshot.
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

// CountSubscriptionChanges returns how many hints named an entitlement or usage change.
func (h *SubscriptionHints) CountSubscriptionChanges() uint64 {
	return h.changes.Load()
}

// CountCatalogChanges returns how many hints raised the catalog version of their stream.
func (h *SubscriptionHints) CountCatalogChanges() uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.catalogChanges
}
