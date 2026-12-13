package cloud

import (
	"sync/atomic"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// SubscriptionHints passes the hints of the stream to the snapshot and counts the hints that the subscription or the stored
// bytes of the account changed, so the window reads the subscription again.
type SubscriptionHints struct {
	*Snapshot
	changes atomic.Uint64
}

// NewSubscriptionHints returns the hints of the snapshot with no change of the account counted.
func NewSubscriptionHints(snapshot *Snapshot) *SubscriptionHints {
	return &SubscriptionHints{Snapshot: snapshot, changes: atomic.Uint64{}}
}

// ApplyAccount counts a hint that the subscription or the stored bytes changed and passes the hint to the snapshot.
func (h *SubscriptionHints) ApplyAccount(hint ports.AccountHint) {
	if hint.IsEntitlementChanged || hint.IsUsageChanged {
		h.changes.Add(1)
	}
	h.Snapshot.ApplyAccount(hint)
}

// CountSubscriptionChanges returns how many hints named a change of the subscription or of the stored bytes.
func (h *SubscriptionHints) CountSubscriptionChanges() uint64 {
	return h.changes.Load()
}
