package cloud

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/wiretest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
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

func TestSubscriptionHints_CountsAHintOfALaterCatalogOnce(t *testing.T) {
	t.Parallel()
	snapshot := NewSnapshot((&snapshotClock{now: time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)}).Now)
	hints := NewSubscriptionHints(snapshot)
	hints.OpenStream()

	hints.ApplyAccount(ports.AccountHint{CatalogVersion: 4})
	hints.ApplyAccount(ports.AccountHint{CatalogVersion: 4, ChainLength: 1})
	hints.ApplyAccount(ports.AccountHint{IsUsageChanged: true})
	hints.CloseStream()
	hints.OpenStream()
	hints.ApplyAccount(ports.AccountHint{CatalogVersion: 4})
	if got := hints.CountCatalogChanges(); got != 1 {
		t.Fatalf("catalog changes after the same version hinted again = %d, want 1", got)
	}

	hints.ApplyAccount(ports.AccountHint{CatalogVersion: 5})

	if got := hints.CountCatalogChanges(); got != 2 {
		t.Errorf("catalog changes after a later version = %d, want 2", got)
	}
}

func TestSubscriptionHints_CountsAWriteOfThisDeviceToTheCatalog(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc(syncv1connect.CatalogServiceAppendCatalogEntryProcedure, func(w http.ResponseWriter, _ *http.Request) {
		encoded, err := wiretest.EncodeMessage(&syncv1.AppendCatalogEntryResponse{Committed: true})
		writeProtoBytes(t, w, encoded, err)
	})
	served := httptest.NewServer(mux)
	t.Cleanup(served.Close)
	catalog := NewCatalogAPI(Config{Address: served.URL, HTTP: served.Client(), Token: func() string { return "token" }})
	snapshot := NewSnapshot((&snapshotClock{now: time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)}).Now)
	snapshot.Serve(catalog)
	hints := NewSubscriptionHints(snapshot)

	if _, err := catalog.AppendCatalogEntry(t.Context(), &syncv1.CatalogEntry{Version: 1}); err != nil {
		t.Fatalf("AppendCatalogEntry: %v", err)
	}

	if got := hints.CountCatalogChanges(); got != 1 {
		t.Errorf("catalog changes after a write of this device = %d, want 1", got)
	}
}

func TestSubscriptionHints_CountsTheDropOfTheAccountAndTheFirstCatalogOfTheNextOne(t *testing.T) {
	t.Parallel()
	snapshot := NewSnapshot((&snapshotClock{now: time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)}).Now)
	hints := NewSubscriptionHints(snapshot)
	hints.OpenStream()
	hints.ApplyAccount(ports.AccountHint{CatalogVersion: 7})

	hints.DropAccount()
	hints.OpenStream()
	hints.ApplyAccount(ports.AccountHint{CatalogVersion: 2})

	if got := hints.CountCatalogChanges(); got != 3 {
		t.Errorf("catalog changes over a drop of the account = %d, want 3", got)
	}
}
