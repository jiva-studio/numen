package cloud

import (
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

func TestSubscriptionHints_CountsTheHintsThatTheSubscriptionChanged(t *testing.T) {
	t.Parallel()
	snapshot := NewSnapshot((&snapshotClock{now: time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)}).Now)
	hints := NewSubscriptionHints(snapshot)
	hints.OpenStream()

	hints.ApplyAccount(ports.AccountHint{ChainLength: 2, IsUsageChanged: true})
	if got := hints.CountSubscriptionChanges(); got != 0 {
		t.Fatalf("changes after a hint of the chain and the usage = %d, want 0", got)
	}
	hints.ApplyAccount(ports.AccountHint{IsEntitlementChanged: true})
	hints.CloseStream()
	hints.ApplyAccount(ports.AccountHint{IsEntitlementChanged: true})

	if got := hints.CountSubscriptionChanges(); got != 2 {
		t.Errorf("changes after two hints of the subscription = %d, want 2", got)
	}
}
