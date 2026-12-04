package restore_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/ownstacktest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/catalog"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/chaincourier"
	usecase "github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/restore"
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
	desktop := synctest.NewSecondComputer(t, p.server, p.clock, target, p.words)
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
	if published, err := chaincourier.NewPublish(w.desktop.ChainDeps()).Execute(t.Context()); err != nil || !published {
		t.Fatalf("published = %v, error = %v, want the revoke of the laptop published", published, err)
	}
}

func (w *revokedLaptop) writeCache(t *testing.T, entries ...*syncv1.CatalogEntry) {
	t.Helper()
	encoded := make([][]byte, len(entries))
	for i, entry := range entries {
		var err error
		if encoded[i], err = syncprotocol.EncodeCatalogEntry(entry); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.desktop.State.WriteJournal(t.Context(), restore.Journal{Kind: restore.KindCatalog, Entries: encoded}); err != nil {
		t.Fatal(err)
	}
}

func (w *revokedLaptop) checkCacheDrop(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, usecase.ErrForeignJournal) {
		t.Errorf("Execute = %v, want ErrForeignJournal", err)
	}
	if got := len(readCache(t, w.desktop)); got != 0 {
		t.Errorf("cache holds %d entries, want it dropped", got)
	}
	if got := len(w.desktop.ReadCatalog(t)); got != 0 {
		t.Errorf("server holds %d catalog entries, want none sent", got)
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

	err := usecase.NewRecoverAccount(w.desktop.RecoverAccountDeps()).Execute(t.Context())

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

func TestRecoverAccount_DropsACachedEntryTheRevokedComputerSignedPastItsBoundary(t *testing.T) {
	w := newRevokedLaptop(t)
	w.revoke(t)
	cached := readCache(t, w.desktop)
	if len(cached) != 1 {
		t.Fatalf("the cache of the desktop holds %d entries, want the entry of the laptop", len(cached))
	}
	forged := w.a.NewCatalogEntry(t, cached[0], cached[0].GetVaultId(), false, cached[0].GetEncBody())
	w.writeCache(t, cached[0], forged)
	w.restoreAndAnnounce(t, w.kept)

	err := usecase.NewRecoverAccount(w.desktop.RecoverAccountDeps()).Execute(t.Context())

	w.checkCacheDrop(t, err)
}

func TestRecoverAccount_DropsACachedCatalogThatEndsBeforeTheBoundaryOfTheRevokedComputer(t *testing.T) {
	w := newRevokedLaptop(t)
	if _, err := w.desktop.Vaults.RenameVault(t.Context(), target, "Work"); err != nil {
		t.Fatal(err)
	}
	if renamed, err := catalog.NewRenameRemoteVault(w.desktop.CatalogDeps()).Execute(t.Context(), target); err != nil || !renamed {
		t.Fatalf("renamed = %v, error = %v, want the rename of the desktop appended", renamed, err)
	}
	w.revoke(t)
	cached := readCache(t, w.desktop)
	if len(cached) != 2 {
		t.Fatalf("the cache of the desktop holds %d entries, want the entry of the laptop and the rename", len(cached))
	}
	w.writeCache(t, cached[0])
	w.restoreAndAnnounce(t, w.kept)

	err := usecase.NewRecoverAccount(w.desktop.RecoverAccountDeps()).Execute(t.Context())

	w.checkCacheDrop(t, err)
}
