package chaincourier_test

import (
	"bytes"
	"errors"
	"net/http"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/identity"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/wiretest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/boundarytest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/catalog"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/chaincourier"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/revokebounds"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/rotatevaultkeys"
)

const (
	laptopVault  domain.VaultID = "Test"
	desktopVault domain.VaultID = "Copy"
	tabletVault  domain.VaultID = "Tablet"
	kitchen                     = "Food"
)

// account is three computers of one person with one vault: the laptop made it and shared its folder Food, and the desktop
// and the tablet have it connected. The desktop revokes the laptop.
type account struct {
	server  *synctest.Server
	clock   *synctest.Clock
	laptop  *synctest.Computer
	desktop *synctest.Computer
	tablet  *synctest.Computer
}

func newAccount(t *testing.T) *account {
	t.Helper()
	clock := synctest.NewClock(synctest.GetStart())
	server := synctest.NewServer(t, clock)
	words := synctest.NewWords(t)
	laptop := synctest.NewFirstComputer(t, server, clock, string(laptopVault), words)
	laptop.Connect(t, laptopVault)
	laptop.WriteNote(laptopVault, kitchen+"/Soup.md", "carrots")
	if err := laptop.Sync(t.Context(), laptopVault); err != nil {
		t.Fatalf("pass of the laptop: %v", err)
	}
	if err := laptop.CreateShare(t.Context(), laptopVault, kitchen); err != nil {
		t.Fatal(err)
	}
	remote := laptop.Link(t, laptopVault).RemoteVaultID
	desktop := synctest.NewSecondComputer(t, server, clock, string(desktopVault), words)
	desktop.ConnectExisting(t, desktopVault, remote)
	tablet := synctest.NewSecondComputer(t, server, clock, string(tabletVault), words)
	tablet.ConnectExisting(t, tabletVault, remote)
	if _, err := chaincourier.NewAdopt(desktop.ChainDeps()).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	return &account{server: server, clock: clock, laptop: laptop, desktop: desktop, tablet: tablet}
}

func (a *account) getShareRoot(t *testing.T) []byte {
	t.Helper()
	roots := boundarytest.ListShareRootIDs(t, a.desktop)
	if len(roots) != 1 {
		t.Fatalf("the account has %d shares, want the one of the laptop", len(roots))
	}
	return roots[0]
}

func (a *account) startRevoke(t *testing.T) {
	t.Helper()
	if err := a.desktop.Fake.RevokeDevice(a.laptop.GetDeviceSignKey(t)); err != nil {
		t.Fatal(err)
	}
}

func (a *account) revokeLaptop(t *testing.T) {
	t.Helper()
	a.startRevoke(t)
	if published, err := chaincourier.NewPublish(a.desktop.ChainDeps()).Execute(t.Context()); err != nil || !published {
		t.Fatalf("published = %v, error = %v, want the revoke of the laptop published", published, err)
	}
	if _, err := chaincourier.NewAdopt(a.tablet.ChainDeps()).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func (a *account) readServerChain(t *testing.T) identity.Chain {
	t.Helper()
	stored, err := a.desktop.Cloud.GetAccountChain(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	chain, err := identity.ParseChain(stored)
	if err != nil {
		t.Fatal(err)
	}
	return chain
}

func (a *account) readStoredBoundaries(t *testing.T) []identity.LogPosition {
	t.Helper()
	chain := a.readServerChain(t)
	laptop := a.laptop.GetDeviceSignKey(t)
	boundaries, revoked := chain.GetBoundaries(laptop)
	if !revoked || chain.IsActiveDevice(laptop) {
		t.Fatalf("the server chain revokes the laptop = %v and keeps it active = %v, want it revoked", revoked, chain.IsActiveDevice(laptop))
	}
	return boundaries
}

func findBoundary(boundaries []identity.LogPosition, log []byte) (identity.LogPosition, bool) {
	for _, boundary := range boundaries {
		if bytes.Equal(boundary.Log, log) {
			return boundary, true
		}
	}
	return identity.LogPosition{}, false
}

func wantBoundary(t *testing.T, boundaries []identity.LogPosition, want identity.LogPosition) {
	t.Helper()
	got, ok := findBoundary(boundaries, want.Log)
	if !ok || got.Version != want.Version || got.Hash != want.Hash {
		t.Errorf("boundary of log %x = %+v (recorded %v), want version %d with the hash of the head", want.Log, got, ok, want.Version)
	}
}

func TestPublish_RecordsInTheRevokeTheHeadsOfTheCatalogAndOfTheShareLogTheRevokedComputerWrote(t *testing.T) {
	t.Parallel()
	a := newAccount(t)
	catalogHead := boundarytest.GetCatalogBoundary(t, a.desktop)
	shareHead := boundarytest.GetShareBoundary(t, a.desktop, a.getShareRoot(t))

	a.revokeLaptop(t)

	boundaries := a.readStoredBoundaries(t)
	if len(boundaries) != 2 {
		t.Errorf("the revoke records %d boundaries, want the catalog and the share log of the laptop", len(boundaries))
	}
	wantBoundary(t, boundaries, catalogHead)
	wantBoundary(t, boundaries, shareHead)
}

func TestPublish_TheRemainingComputersListRenameAndRotateTheVaultTheRevokedComputerMade(t *testing.T) {
	t.Parallel()
	a := newAccount(t)
	a.revokeLaptop(t)

	for name, c := range map[string]*synctest.Computer{"desktop": a.desktop, "tablet": a.tablet} {
		vaults, err := catalog.NewListRemoteVaults(c.CatalogDeps()).Execute(t.Context())
		if err != nil || len(vaults) != 1 || vaults[0].Name != string(laptopVault) {
			t.Errorf("%s: remote vaults = %+v, error = %v, want the vault the laptop made", name, vaults, err)
		}
	}
	rotated, err := rotatevaultkeys.NewRotateVaultKeys(a.desktop.RotateDeps()).Execute(t.Context())
	if err != nil || rotated != 1 {
		t.Fatalf("rotated = %d, error = %v, want the vault rotated to the epoch of the revoke", rotated, err)
	}
	if _, err := a.tablet.Vaults.RenameVault(t.Context(), tabletVault, "Work"); err != nil {
		t.Fatal(err)
	}
	if renamed, err := catalog.NewRenameRemoteVault(a.tablet.CatalogDeps()).Execute(t.Context(), tabletVault); err != nil || !renamed {
		t.Fatalf("renamed = %v, error = %v, want the rename of the tablet appended", renamed, err)
	}
	vaults, err := catalog.NewListRemoteVaults(a.desktop.CatalogDeps()).Execute(t.Context())
	if err != nil || len(vaults) != 1 || vaults[0].Name != "Work" {
		t.Errorf("remote vaults on the desktop = %+v, error = %v, want the vault named Work", vaults, err)
	}
}

func TestPublish_TheRemainingComputersSyncTheNotesAndTheHeadsOfTheRevokedComputer(t *testing.T) {
	t.Parallel()
	a := newAccount(t)
	a.laptop.WriteNote(laptopVault, "Pie.md", "apples")
	if err := a.laptop.Sync(t.Context(), laptopVault); err != nil {
		t.Fatalf("pass of the laptop: %v", err)
	}
	a.revokeLaptop(t)

	a.desktop.WriteNote(desktopVault, "Tea.md", "green")
	if err := a.desktop.Sync(t.Context(), desktopVault); err != nil {
		t.Fatalf("pass of the desktop: %v", err)
	}
	if err := a.tablet.Sync(t.Context(), tabletVault); err != nil {
		t.Fatalf("pass of the tablet: %v", err)
	}

	for path, text := range map[string]string{kitchen + "/Soup.md": "carrots", "Pie.md": "apples", "Tea.md": "green"} {
		if got, ok := a.tablet.ReadNote(tabletVault, path); !ok || got != text {
			t.Errorf("%s on the tablet = %q (%v), want %q", path, got, ok, text)
		}
	}
	heads, err := a.tablet.PreviewDeps().Heads.Execute(t.Context(), a.laptop.Link(t, laptopVault).RemoteVaultID)
	paths := make([]string, 0, len(heads))
	for _, head := range heads {
		paths = append(paths, head.Path)
	}
	if err != nil || !slices.Contains(paths, "Pie.md") || !slices.Contains(paths, "Tea.md") {
		t.Errorf("heads = %v, error = %v, want the heads of Pie.md, which the revoked laptop wrote, and Tea.md", paths, err)
	}
}

func TestPublish_ANewReaderJoinsAShareWhoseNewestEntryTheRevokedComputerWrote(t *testing.T) {
	t.Parallel()
	a := newAccount(t)
	anna := synctest.NewReaderComputer(t, a.server, a.clock, "Anna")
	code, err := anna.GetReaderCode(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := a.laptop.AddReader(t.Context(), laptopVault, kitchen, code.Code, "Anna", false)
	if err != nil {
		t.Fatal(err)
	}
	a.revokeLaptop(t)

	received, err := anna.AcceptInvitation(t.Context(), invitation.Text)

	if err != nil {
		t.Fatalf("accept: %v, want Anna to follow the share log the revoked laptop wrote up to its head", err)
	}
	if err := anna.Sync(t.Context(), received.VaultID); err != nil {
		t.Fatalf("pass of Anna: %v", err)
	}
	if got, ok := anna.ReadNote(received.VaultID, "Soup.md"); !ok || got != "carrots" {
		t.Errorf("Soup.md for Anna = %q (%v), want carrots", got, ok)
	}
}

func TestPublish_TheOwnerAddsAndRemovesAReaderOfAShareWhoseNewestEntryTheRevokedComputerWrote(t *testing.T) {
	t.Parallel()
	a := newAccount(t)
	a.revokeLaptop(t)
	bob := synctest.NewReaderComputer(t, a.server, a.clock, "Bob")
	code, err := bob.GetReaderCode(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	invitation, err := a.desktop.AddReader(t.Context(), desktopVault, kitchen, code.Code, "Bob", false)

	if err != nil {
		t.Fatalf("add Bob: %v", err)
	}
	if _, err := bob.AcceptInvitation(t.Context(), invitation.Text); err != nil {
		t.Fatalf("Bob accepts: %v", err)
	}
	if err := a.desktop.RemoveReader(t.Context(), desktopVault, kitchen, invitation.ReaderFingerprint); err != nil {
		t.Fatalf("remove Bob: %v", err)
	}
	state, err := a.desktop.GetShare(t.Context(), desktopVault, kitchen)
	if err != nil || state.State != "active" {
		t.Errorf("share = %+v, error = %v, want the active share", state, err)
	}
	for _, reader := range state.Readers {
		if reader.Fingerprint == invitation.ReaderFingerprint && reader.State != "removed" {
			t.Errorf("Bob = %+v, want him removed", reader)
		}
	}
}

func TestPublish_AReaderThatWasOfflineDuringTheRevokeCatchesUp(t *testing.T) {
	t.Parallel()
	a := newAccount(t)
	anna := synctest.NewReaderComputer(t, a.server, a.clock, "Anna")
	code, err := anna.GetReaderCode(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := a.laptop.AddReader(t.Context(), laptopVault, kitchen, code.Code, "Anna", false)
	if err != nil {
		t.Fatal(err)
	}
	received, err := anna.AcceptInvitation(t.Context(), invitation.Text)
	if err != nil {
		t.Fatal(err)
	}
	if err := anna.Sync(t.Context(), received.VaultID); err != nil {
		t.Fatal(err)
	}
	a.laptop.WriteNote(laptopVault, kitchen+"/Bread.md", "flour")
	if err := a.laptop.Sync(t.Context(), laptopVault); err != nil {
		t.Fatal(err)
	}
	a.revokeLaptop(t)
	a.desktop.WriteNote(desktopVault, kitchen+"/Rice.md", "water")
	if err := a.desktop.Sync(t.Context(), desktopVault); err != nil {
		t.Fatalf("pass of the desktop: %v", err)
	}

	err = anna.Sync(t.Context(), received.VaultID)

	if err != nil {
		t.Fatalf("pass of Anna after the revoke: %v", err)
	}
	for path, text := range map[string]string{"Soup.md": "carrots", "Bread.md": "flour", "Rice.md": "water"} {
		if got, ok := anna.ReadNote(received.VaultID, path); !ok || got != text {
			t.Errorf("%s for Anna = %q (%v), want %q", path, got, ok, text)
		}
	}
}

func refuseStale(hook func()) func(http.ResponseWriter, *http.Request) error {
	// The server of the stand stores the boundaries but does not check them yet (numen-cloud enforcement, #3015 PR 4), so these
	// tests answer AppendChain for it, as it answers a revoke whose recorded heads moved.
	return func(w http.ResponseWriter, r *http.Request) error {
		if hook != nil {
			hook()
		}
		return wiretest.WriteRevokeBoundaryStale(w, r)
	}
}

func TestPublish_ReadsTheHeadsAgainAndPublishesWhenTheServerFindsTheBoundariesStale(t *testing.T) {
	t.Parallel()
	a := newAccount(t)
	a.startRevoke(t)
	a.server.RefuseNext(syncv1connect.AccountServiceAppendChainProcedure, 1, refuseStale(func() {
		if _, err := a.tablet.Vaults.RenameVault(t.Context(), tabletVault, "Work"); err != nil {
			t.Error(err)
			return
		}
		if renamed, err := catalog.NewRenameRemoteVault(a.tablet.CatalogDeps()).Execute(t.Context(), tabletVault); err != nil || !renamed {
			t.Errorf("renamed = %v, error = %v, want the rename of the tablet appended between the read and the append", renamed, err)
		}
	}))

	published, err := chaincourier.NewPublish(a.desktop.ChainDeps()).Execute(t.Context())

	if err != nil || !published {
		t.Fatalf("published = %v, error = %v, want the revoke published on the second try", published, err)
	}
	if calls := a.server.CountCalls(syncv1connect.AccountServiceAppendChainProcedure); calls != 2 {
		t.Errorf("AppendChain was called %d times, want 2", calls)
	}
	wantBoundary(t, a.readStoredBoundaries(t), boundarytest.GetCatalogBoundary(t, a.desktop))
}

func TestPublish_StopsAfterThreeStaleAnswersWithTheRevokeStillPending(t *testing.T) {
	t.Parallel()
	a := newAccount(t)
	a.startRevoke(t)
	a.server.RefuseNext(syncv1connect.AccountServiceAppendChainProcedure, 4, refuseStale(nil))

	_, err := chaincourier.NewPublish(a.desktop.ChainDeps()).Execute(t.Context())

	if !errors.Is(err, chaincourier.ErrRevokeBusy) {
		t.Errorf("error = %v, want ErrRevokeBusy", err)
	}
	if calls := a.server.CountCalls(syncv1connect.AccountServiceAppendChainProcedure); calls != 3 {
		t.Errorf("AppendChain was called %d times, want 3", calls)
	}
	pending, err := a.desktop.Client.GetChainPublish(t.Context())
	if err != nil || !pending.IsPending {
		t.Errorf("pending = %v, error = %v, want the revoke still pending for the next round", pending.IsPending, err)
	}
	if !a.readServerChain(t).IsActiveDevice(a.laptop.GetDeviceSignKey(t)) {
		t.Error("the server holds the revoke, want it refused")
	}
}

func TestPublish_DoesNotPublishARevokeWhenAShareLogDoesNotVerify(t *testing.T) {
	t.Parallel()
	a := newAccount(t)
	a.startRevoke(t)
	bounds := a.desktop.BoundaryDeps()
	bounds.Shares = cloud.NewShares(boundarytest.ForgedShareLog{Cloud: a.desktop.Cloud}, a.desktop.Cloud)
	deps := a.desktop.ChainDeps()
	deps.Boundaries = revokebounds.NewReadBoundaries(bounds)

	_, err := chaincourier.NewPublish(deps).Execute(t.Context())

	if !errors.Is(err, share.ErrDamagedLog) {
		t.Errorf("error = %v, want ErrDamagedLog", err)
	}
	if calls := a.server.CountCalls(syncv1connect.AccountServiceAppendChainProcedure); calls != 0 {
		t.Errorf("AppendChain was called %d times, want none", calls)
	}
}

func TestListRemoteVaults_RefusesACatalogEntryTheRevokedComputerSignedAfterThePublishedRevoke(t *testing.T) {
	t.Parallel()
	a := newAccount(t)
	a.revokeLaptop(t)
	entries := a.desktop.ReadCatalog(t)
	forged := a.laptop.NewCatalogEntry(t, entries[len(entries)-1], entries[0].GetVaultId(), false, entries[0].GetEncBody())
	deps := a.desktop.CatalogDeps()
	deps.Catalog = cloud.NewCatalog(boundarytest.ExtendedCatalog{Cloud: a.desktop.Cloud, Extra: []*syncv1.CatalogEntry{forged}}, a.desktop.Cloud)

	_, err := catalog.NewListRemoteVaults(deps).Execute(t.Context())

	if !errors.Is(err, catalog.ErrInvalidCatalog) {
		t.Errorf("error = %v, want ErrInvalidCatalog for the entry the revoked laptop signed past its boundary", err)
	}
}
