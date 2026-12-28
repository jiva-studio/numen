package receive

import (
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

func TestListReceivedShares_ListsTheStateAndTheConflictsOfEachReceivedShare(t *testing.T) {
	t.Parallel()
	h := newInvitationHarness(t, "Recipes")
	h.host.vaults = []domain.Vault{{ID: "local", Name: "Local"}, {ID: "own", Name: "Own"}, {ID: "new", Name: "New"}, {ID: "ready", Name: "Ready"}, {ID: "ended", Name: "Ended"}}
	h.links.byVault["own"] = vaultlink.Link{Kind: vaultlink.KindOwn}
	for _, id := range []domain.VaultID{"new", "ready", "ended"} {
		h.links.byVault[id] = vaultlink.Link{
			Kind: vaultlink.KindReceived, Received: &vaultlink.ShareRecord{OwnerChain: h.owner.Chain.Bytes(), IsEnded: id == "ended"},
		}
	}
	syncedAt := h.clock.now.Add(-time.Hour)
	h.statuses.byVault["ready"] = ports.Status{LastSyncedAt: syncedAt, ConflictCount: 2}
	h.statuses.byVault["ended"] = ports.Status{LastSyncedAt: syncedAt}

	got, err := NewListReceivedShares(h.deps).Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	owner := h.owner.Chain.Root().Fingerprint().String()
	want := []ReceivedShare{
		{VaultID: "new", Name: "New", OwnerFingerprint: owner, State: StateReceiving},
		{VaultID: "ready", Name: "Ready", OwnerFingerprint: owner, State: StateReady, LastSyncedAt: syncedAt, ConflictCount: 2},
		{VaultID: "ended", Name: "Ended", OwnerFingerprint: owner, State: StateEnded, LastSyncedAt: syncedAt},
	}
	if !slices.Equal(got, want) {
		t.Errorf("shares = %+v, want %+v", got, want)
	}
}
