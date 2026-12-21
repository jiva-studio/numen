package cloud

import (
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

func TestSubscriptionHints_CountsTheHintsThatTheSubscriptionOrTheStoredBytesChanged(t *testing.T) {
	t.Parallel()
	snapshot := NewSnapshot((&snapshotClock{now: time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)}).Now)
	hints := NewSubscriptionHints(snapshot)
	hints.OpenStream()

	hints.ApplyAccount(ports.AccountHint{ChainLength: 2, CatalogVersion: 3})
	if got := hints.CountSubscriptionChanges(); got != 0 {
		t.Fatalf("changes after a hint of the chain and the catalog = %d, want 0", got)
	}
	hints.ApplyAccount(ports.AccountHint{IsEntitlementChanged: true})
	hints.ApplyAccount(ports.AccountHint{IsUsageChanged: true})
	hints.CloseStream()
	hints.ApplyAccount(ports.AccountHint{IsEntitlementChanged: true})

	if got := hints.CountSubscriptionChanges(); got != 3 {
		t.Errorf("changes after two hints of the subscription and one of the stored bytes = %d, want 3", got)
	}
}

func TestSubscriptionHints_CountsAHintOfALaterCatalogOnceInAStream(t *testing.T) {
	t.Parallel()
	snapshot := NewSnapshot((&snapshotClock{now: time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)}).Now)
	hints := NewSubscriptionHints(snapshot)
	hints.OpenStream()

	hints.ApplyAccount(ports.AccountHint{CatalogVersion: 4})
	hints.ApplyAccount(ports.AccountHint{CatalogVersion: 4, ChainLength: 1})
	hints.ApplyAccount(ports.AccountHint{IsUsageChanged: true})
	if got := hints.CountCatalogChanges(); got != 1 {
		t.Fatalf("catalog changes after the same version hinted again = %d, want 1", got)
	}

	hints.ApplyAccount(ports.AccountHint{CatalogVersion: 5})

	if got := hints.CountCatalogChanges(); got != 2 {
		t.Errorf("catalog changes after a later version = %d, want 2", got)
	}
}

func TestSubscriptionHints_CountsTheFirstCatalogOfAStreamThatOpensAgain(t *testing.T) {
	t.Parallel()
	snapshot := NewSnapshot((&snapshotClock{now: time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)}).Now)
	hints := NewSubscriptionHints(snapshot)
	hints.OpenStream()
	hints.ApplyAccount(ports.AccountHint{CatalogVersion: 7})

	hints.CloseStream()
	hints.OpenStream()
	hints.ApplyAccount(ports.AccountHint{CatalogVersion: 2})

	if got := hints.CountCatalogChanges(); got != 2 {
		t.Errorf("catalog changes over a stream that opens again = %d, want 2", got)
	}
}

func TestSubscriptionHints_CountsTheFirstCatalogBeforeAnyStreamOpens(t *testing.T) {
	t.Parallel()
	snapshot := NewSnapshot((&snapshotClock{now: time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)}).Now)
	hints := NewSubscriptionHints(snapshot)
	if got := hints.CountCatalogChanges(); got != 0 {
		t.Fatalf("catalog changes before any hint = %d, want 0", got)
	}

	hints.ApplyAccount(ports.AccountHint{CatalogVersion: 1})

	if got := hints.CountCatalogChanges(); got != 1 {
		t.Errorf("catalog changes after a hint of version 1 = %d, want 1", got)
	}
}

func TestSubscriptionHints_CountsVersionOneAgainInAStreamThatOpensAgain(t *testing.T) {
	t.Parallel()
	snapshot := NewSnapshot((&snapshotClock{now: time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)}).Now)
	hints := NewSubscriptionHints(snapshot)
	hints.ApplyAccount(ports.AccountHint{CatalogVersion: 1})

	hints.OpenStream()
	hints.ApplyAccount(ports.AccountHint{CatalogVersion: 1})

	if got := hints.CountCatalogChanges(); got != 2 {
		t.Errorf("catalog changes after version 1 in a new stream = %d, want 2", got)
	}
}

func TestSubscriptionHints_OpensTheStreamOfTheSnapshot(t *testing.T) {
	t.Parallel()
	snapshot := NewSnapshot((&snapshotClock{now: time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)}).Now)
	hints := NewSubscriptionHints(snapshot)

	hints.OpenStream()

	if !snapshot.IsStreamOpen() {
		t.Error("the snapshot stream is closed after OpenStream, want it open")
	}
}
