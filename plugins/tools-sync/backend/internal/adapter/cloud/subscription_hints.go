package cloud

import (
	"sync/atomic"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// SubscriptionHints passes the hints of the stream to the snapshot and counts the hints that the subscription changed,
// so the window reads the subscription again.
type SubscriptionHints struct {
	ports.Snapshot
	changes atomic.Uint64
}

// NewSubscriptionHints returns the hints of the snapshot with no change of the subscription counted.
func NewSubscriptionHints(snapshot ports.Snapshot) *SubscriptionHints {
	return &SubscriptionHints{Snapshot: snapshot, changes: atomic.Uint64{}}
}

// ApplyAccount counts a hint that the subscription changed and passes the hint to the snapshot.
func (h *SubscriptionHints) ApplyAccount(hint ports.AccountHint) {
	if hint.IsEntitlementChanged {
		h.changes.Add(1)
	}
	h.Snapshot.ApplyAccount(hint)
}

// CountSubscriptionChanges returns how many hints named a change of the subscription.
func (h *SubscriptionHints) CountSubscriptionChanges() uint64 {
	return h.changes.Load()
}
