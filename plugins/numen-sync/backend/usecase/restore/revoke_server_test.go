package restore_test

import (
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/chaintest"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/ownstacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/catalog"
)

// revokedLaptop is an account whose first computer, the laptop (p.a), made the vault and whose desktop connected it. kept is the
// database of the server before the vault was made.
type revokedLaptop struct {
	*pair

	desktop *synctest.Computer
	kept    ownstacktest.Snapshot
}

func newRevokedLaptop(t *testing.T) *revokedLaptop {
	t.Helper()
	p := newOwnFirst(t)
	desktop := synctest.NewSecondComputer(t, p.server, p.clock, target, p.words, p.a)
	kept := p.own.CreateSnapshot(t)
	p.a.Connect(t, source)
	desktop.ConnectExisting(t, target, p.a.Link(t, source).RemoteVaultID)
	return &revokedLaptop{pair: p, desktop: desktop, kept: kept}
}

func (w *revokedLaptop) revoke(t *testing.T) {
	t.Helper()
	if err := w.desktop.Fake.RevokeDevice(w.a.GetDeviceSignKey(t)); err != nil {
		t.Fatal(err)
	}
	if published, err := chaintest.PublishChain(t.Context(), w.desktop); err != nil || !published {
		t.Fatalf("published = %v, error = %v, want the revoke of the laptop published", published, err)
	}
}

// Needs the numen-sync server that takes the replay of a revoked device's entries up to its boundary (numen-cloud #3015 PR 4).
func TestRecoverAccount_SendsTheCachedEntryOfAComputerRevokedWithTheCatalogBoundary(t *testing.T) {
	w := newRevokedLaptop(t)
	w.revoke(t)
	cached := readCache(t, w.desktop)
	if len(cached) != 1 {
		t.Fatalf("the cache of the desktop holds %d entries, want the entry of the laptop", len(cached))
	}
	w.restoreAndAnnounce(t, w.kept)

	err := w.desktop.SyncDeps().Recovery.NewRecoverAccount().Execute(t.Context())

	if err != nil {
		t.Fatalf("Execute = %v, want the cache that reaches the boundary of the revoke kept and sent", err)
	}
	server := w.desktop.ReadCatalog(t)
	if got := readCache(t, w.desktop); len(got) != 1 || len(server) != 1 || !isSameEntry(t, got[0], server[0]) {
		t.Errorf("cache holds %d entries, server %d, want the entry of the laptop in both", len(got), len(server))
	}
	vaults, err := catalog.NewListRemoteVaults(w.desktop.CatalogDeps()).Execute(t.Context())
	if err != nil || len(vaults) != 1 || vaults[0].Name != source {
		t.Errorf("remote vaults = %+v, error = %v, want the vault the laptop made", vaults, err)
	}
}
