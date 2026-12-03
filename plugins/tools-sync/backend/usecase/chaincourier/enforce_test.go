package chaincourier_test

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/boundarytest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/catalog"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/chaincourier"
)

// renameAfterRead reads the boundaries and then has the tablet rename its vault, which appends to the catalog after the read and
// before the append of the revoke. It does so for the first times reads.
type renameAfterRead struct {
	chaincourier.Boundaries

	t      *testing.T
	tablet *synctest.Computer
	times  int
	reads  int
}

func (r *renameAfterRead) Execute(ctx context.Context, device []byte) ([]identity.LogPosition, error) {
	boundaries, err := r.Boundaries.Execute(ctx, device)
	if err != nil || r.reads >= r.times {
		return boundaries, err
	}
	r.reads++
	name := "Work " + strconv.Itoa(r.reads)
	if _, err := r.tablet.Vaults.RenameVault(ctx, tabletVault, name); err != nil {
		r.t.Error(err)
		return boundaries, nil
	}
	if renamed, err := catalog.NewRenameRemoteVault(r.tablet.CatalogDeps()).Execute(ctx, tabletVault); err != nil || !renamed {
		r.t.Errorf("renamed = %v, error = %v, want the rename of the tablet appended between the read and the append", renamed, err)
	}
	return boundaries, nil
}

type noBoundaries struct{}

func (noBoundaries) Execute(context.Context, []byte) ([]identity.LogPosition, error) { return nil, nil }

func (a *account) publishWith(t *testing.T, boundaries chaincourier.Boundaries) (bool, error) {
	t.Helper()
	deps := a.desktop.ChainDeps()
	deps.Boundaries = boundaries
	return chaincourier.NewPublish(deps).Execute(t.Context())
}

func (a *account) renameOnReads(t *testing.T, times int) *renameAfterRead {
	t.Helper()
	return &renameAfterRead{Boundaries: a.desktop.ChainDeps().Boundaries, t: t, tablet: a.tablet, times: times, reads: 0}
}

func (a *account) checkLaptopActive(t *testing.T) {
	t.Helper()
	if !a.readServerChain(t).IsActiveDevice(a.laptop.GetDeviceSignKey(t)) {
		t.Error("the server holds the revoke of the laptop, want it refused")
	}
}

// Needs the numen-sync server with the revoke boundary check (numen-cloud #3015 PR 4).
func TestPublish_ReadsTheHeadsAgainWhenTheServerRefusesARevokeWhoseCatalogHeadMoved(t *testing.T) {
	t.Parallel()
	a := newAccount(t)
	a.startRevoke(t)

	published, err := a.publishWith(t, a.renameOnReads(t, 1))

	if err != nil || !published {
		t.Fatalf("published = %v, error = %v, want the revoke published on the second try", published, err)
	}
	if calls := a.server.CountCalls(syncv1connect.AccountServiceAppendChainProcedure); calls != 2 {
		t.Errorf("AppendChain was called %d times, want 2: the server refuses the first revoke, whose catalog head moved", calls)
	}
	wantBoundary(t, a.readStoredBoundaries(t), boundarytest.GetCatalogBoundary(t, a.desktop))
}

// Needs the numen-sync server with the revoke boundary check (numen-cloud #3015 PR 4).
func TestPublish_StopsWhenTheCatalogHeadMovesBeforeEachOfThreeAppends(t *testing.T) {
	t.Parallel()
	a := newAccount(t)
	a.startRevoke(t)

	_, err := a.publishWith(t, a.renameOnReads(t, 3))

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
	a.checkLaptopActive(t)
}

// Needs the numen-sync server with the revoke boundary check (numen-cloud #3015 PR 4).
func TestPublish_TheServerRefusesARevokeThatRecordsNoHeadOfTheLogsTheRevokedComputerWrote(t *testing.T) {
	t.Parallel()
	a := newAccount(t)
	a.startRevoke(t)

	_, err := a.publishWith(t, noBoundaries{})

	if !errors.Is(err, chaincourier.ErrRevokeBusy) {
		t.Errorf("error = %v, want ErrRevokeBusy after the server refused each revoke without the heads", err)
	}
	a.checkLaptopActive(t)
}

func TestAppendCatalogEntry_TheServerRefusesAnEntryTheRevokedComputerSignedAfterTheRevoke(t *testing.T) {
	t.Parallel()
	a := newAccount(t)
	a.revokeLaptop(t)
	entries := a.desktop.ReadCatalog(t)
	head := entries[len(entries)-1]
	forged := a.laptop.NewCatalogEntry(t, head, head.GetVaultId(), false, head.GetEncBody())

	_, err := a.desktop.Cloud.AppendCatalogEntry(t.Context(), forged)

	if !errors.Is(err, transfer.ErrWriteNotAllowed) {
		t.Errorf("error = %v, want the entry of the revoked laptop refused", err)
	}
	if got := len(a.desktop.ReadCatalog(t)); got != len(entries) {
		t.Errorf("the catalog holds %d entries, want %d", got, len(entries))
	}
}

func TestAppendShareLogEntry_TheServerRefusesAnEntryTheRevokedComputerSignedAfterTheRevoke(t *testing.T) {
	t.Parallel()
	a := newAccount(t)
	a.revokeLaptop(t)
	root := a.getShareRoot(t)
	entries := a.readShareLog(t, root)
	forged := newClose(t, a.laptop, entries[len(entries)-1])

	_, err := a.desktop.Cloud.AppendShareLogEntry(t.Context(), forged)

	if !errors.Is(err, transfer.ErrWriteNotAllowed) {
		t.Errorf("error = %v, want the entry of the revoked laptop refused", err)
	}
	if got := len(a.readShareLog(t, root)); got != len(entries) {
		t.Errorf("the share log holds %d entries, want %d", got, len(entries))
	}
}

func (a *account) readShareLog(t *testing.T, root []byte) []*syncv1.ShareLogEntry {
	t.Helper()
	entries, _, err := a.desktop.Cloud.GetShareLog(t.Context(), root, 0)
	if err != nil || len(entries) == 0 {
		t.Fatalf("share log = %d entries, error = %v, want the log of the share", len(entries), err)
	}
	return entries
}

// newClose returns the entry after head that closes the share, signed by the computer.
func newClose(t *testing.T, by *synctest.Computer, head *syncv1.ShareLogEntry) *syncv1.ShareLogEntry {
	t.Helper()
	id := syncprotocol.GetShareLogEntryID(head)
	entry := &syncv1.ShareLogEntry{
		ShareRootId: head.GetShareRootId(), Version: head.GetVersion() + 1, PrevHash: id[:], Kind: syncv1.ShareLogKind_SHARE_LOG_KIND_CLOSE,
		Epoch: head.GetEpoch(), AuthorDeviceSignKey: by.GetDeviceSignKey(t),
	}
	signature, err := by.Account.SignAsDevice(t.Context(), syncprotocol.GetShareLogEntryMessage(entry))
	if err != nil {
		t.Fatal(err)
	}
	entry.Signature = signature
	return entry
}
