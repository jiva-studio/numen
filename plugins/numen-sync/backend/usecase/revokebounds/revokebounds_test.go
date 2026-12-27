package revokebounds_test

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/identity"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/boundarytest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/catalog"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/revokebounds"
)

const (
	owned  domain.VaultID = "Test"
	copied domain.VaultID = "Copy"
	folder                = "Food"
	garden                = "Garden"
)

// world is an account with a vault the first computer made and a second computer that has the vault connected.
type world struct {
	server *synctest.Server
	clock  *synctest.Clock
	words  []string
	first  *synctest.Computer
	second *synctest.Computer
}

func newWorld(t *testing.T) *world {
	t.Helper()
	clock := synctest.NewClock(synctest.GetStart())
	server := synctest.NewServer(t, clock)
	words := synctest.NewWords(t)
	first := synctest.NewFirstComputer(t, server, clock, string(owned), words)
	first.Connect(t, owned)
	second := synctest.NewSecondComputer(t, server, clock, string(copied), words, first)
	second.ConnectExisting(t, copied, first.Link(t, owned).RemoteVaultID)
	return &world{server: server, clock: clock, words: words, first: first, second: second}
}

func (w *world) renameOnSecond(t *testing.T, name string) {
	t.Helper()
	if _, err := w.second.Vaults.RenameVault(t.Context(), copied, name); err != nil {
		t.Fatal(err)
	}
	if renamed, err := catalog.NewRenameRemoteVault(w.second.CatalogDeps()).Execute(t.Context(), copied); err != nil || !renamed {
		t.Fatalf("renamed = %v, error = %v, want the rename appended", renamed, err)
	}
}

func readBoundaries(t *testing.T, by, revoked *synctest.Computer) ([]identity.LogPosition, error) {
	t.Helper()
	return revokebounds.NewReadBoundaries(by.BoundaryDeps()).Execute(t.Context(), revoked.GetDeviceSignKey(t))
}

func sortByLog(positions []identity.LogPosition) []identity.LogPosition {
	sorted := slices.Clone(positions)
	slices.SortFunc(sorted, func(a, b identity.LogPosition) int { return bytes.Compare(a.Log, b.Log) })
	return sorted
}

func wantBoundaries(t *testing.T, got []identity.LogPosition, want ...identity.LogPosition) {
	t.Helper()
	got, want = sortByLog(got), sortByLog(want)
	if len(got) != len(want) {
		t.Fatalf("boundaries = %+v, want %+v", got, want)
	}
	for i := range want {
		if !bytes.Equal(got[i].Log, want[i].Log) || got[i].Version != want[i].Version || got[i].Hash != want[i].Hash {
			t.Errorf("boundary %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestExecute_ReadsTheHeadsOfTheCatalogAndOfTheShareLogTheRevokedComputerWrote(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	if err := w.first.CreateShare(t.Context(), owned, folder); err != nil {
		t.Fatal(err)
	}
	w.renameOnSecond(t, "Work")
	roots := boundarytest.ListShareRootIDs(t, w.second)
	if len(roots) != 1 {
		t.Fatalf("the account has %d shares, want the one of the first computer", len(roots))
	}

	got, err := readBoundaries(t, w.second, w.first)

	if err != nil {
		t.Fatalf("Execute() = %v", err)
	}
	wantBoundaries(t, got, boundarytest.GetCatalogBoundary(t, w.second), boundarytest.GetShareBoundary(t, w.second, roots[0]))
}

func TestExecute_OmitsTheShareLogTheRevokedComputerDidNotWrite(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.second.WriteNote(copied, garden+"/Rose.md", "red")
	if err := w.second.Sync(t.Context(), copied); err != nil {
		t.Fatal(err)
	}
	if err := w.second.CreateShare(t.Context(), copied, garden); err != nil {
		t.Fatal(err)
	}

	got, err := readBoundaries(t, w.second, w.first)

	if err != nil {
		t.Fatalf("Execute() = %v", err)
	}
	wantBoundaries(t, got, boundarytest.GetCatalogBoundary(t, w.second))
}

func TestExecute_ReturnsNoBoundaryForAComputerThatWroteNoLog(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	if err := w.first.CreateShare(t.Context(), owned, folder); err != nil {
		t.Fatal(err)
	}
	tablet := synctest.NewSecondComputer(t, w.server, w.clock, "Tablet", w.words, w.first, w.second)

	got, err := readBoundaries(t, w.second, tablet)

	if err != nil || len(got) != 0 {
		t.Errorf("boundaries = %+v, error = %v, want none for the tablet, which wrote no entry", got, err)
	}
}

func TestExecute_RecordsTheHeadOfAClosedShareLogTheRevokedComputerWrote(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	if err := w.first.CreateShare(t.Context(), owned, folder); err != nil {
		t.Fatal(err)
	}
	if err := w.first.StopShare(t.Context(), owned, folder); err != nil {
		t.Fatal(err)
	}
	roots := boundarytest.ListShareRootIDs(t, w.second)
	if len(roots) != 1 {
		t.Fatalf("the account has %d shares, want the closed one", len(roots))
	}

	got, err := readBoundaries(t, w.second, w.first)

	if err != nil {
		t.Fatalf("Execute() = %v", err)
	}
	wantBoundaries(t, got, boundarytest.GetCatalogBoundary(t, w.second), boundarytest.GetShareBoundary(t, w.second, roots[0]))
}

func TestExecute_RecordsTheHeadOfAShareLogTheRevokedComputerWroteBeforeAnotherComputer(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	if err := w.first.CreateShare(t.Context(), owned, folder); err != nil {
		t.Fatal(err)
	}
	reader := synctest.NewReaderComputer(t, w.server, w.clock, "Reader")
	code, err := reader.GetReaderCode(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.second.AddReader(t.Context(), copied, folder, code.Code, "Anna", false); err != nil {
		t.Fatal(err)
	}
	roots := boundarytest.ListShareRootIDs(t, w.second)
	if len(roots) != 1 {
		t.Fatalf("the account has %d shares, want 1", len(roots))
	}

	got, err := readBoundaries(t, w.second, w.first)

	if err != nil {
		t.Fatalf("Execute() = %v", err)
	}
	head := boundarytest.GetShareBoundary(t, w.second, roots[0])
	if head.Version != 2 {
		t.Fatalf("the share log head is version %d, want 2: the share of the first computer and the reader the second added", head.Version)
	}
	wantBoundaries(t, got, boundarytest.GetCatalogBoundary(t, w.second), head)
}

func TestExecute_StopsAtAShareLogThatDoesNotVerify(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	if err := w.first.CreateShare(t.Context(), owned, folder); err != nil {
		t.Fatal(err)
	}
	deps := w.second.BoundaryDeps()
	deps.Shares = cloud.NewShares(boundarytest.ForgedShareLog{Cloud: w.second.Cloud}, w.second.Cloud)

	got, err := revokebounds.NewReadBoundaries(deps).Execute(t.Context(), w.first.GetDeviceSignKey(t))

	if !errors.Is(err, share.ErrDamagedLog) || got != nil {
		t.Errorf("boundaries = %+v, error = %v, want ErrDamagedLog and no boundary", got, err)
	}
}

func TestExecute_StopsAtACatalogThatDoesNotVerify(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	entries := w.second.ReadCatalog(t)
	forged := w.first.NewCatalogEntry(t, entries[len(entries)-1], entries[0].GetVaultId(), false, entries[0].GetEncBody())
	forged.GetSignature()[0] ^= 0xff
	deps := w.second.BoundaryDeps()
	deps.Catalog = cloud.NewCatalog(boundarytest.ExtendedCatalog{Cloud: w.second.Cloud, Extra: []*syncv1.CatalogEntry{forged}}, w.second.Cloud)

	got, err := revokebounds.NewReadBoundaries(deps).Execute(t.Context(), w.first.GetDeviceSignKey(t))

	if !errors.Is(err, vaultlink.ErrInvalidCatalog) || got != nil {
		t.Errorf("boundaries = %+v, error = %v, want ErrInvalidCatalog and no boundary", got, err)
	}
}
