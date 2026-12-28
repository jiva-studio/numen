package revokebounds_test

import (
	"bytes"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/boundarytest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/catalog"
)

const (
	owned  domain.VaultID = "Test"
	copied domain.VaultID = "Copy"
	folder                = "Food"
)

// world is an account with a vault the first computer made and a second computer that has the vault connected.
type world struct {
	server *stacktest.Server
	clock  *stacktest.Clock
	words  []string
	first  *synctest.Computer
	second *synctest.Computer
}

func newWorld(t *testing.T) *world {
	t.Helper()
	clock := stacktest.NewClock(stacktest.GetStart())
	server := stacktest.NewServer(t, clock)
	words := stacktest.NewWords(t)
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
	return by.SyncDeps().Keys.NewReadBoundaries().Execute(t.Context(), revoked.GetDeviceSignKey(t))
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
