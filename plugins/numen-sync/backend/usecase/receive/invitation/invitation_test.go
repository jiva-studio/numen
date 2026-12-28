package invitation_test

import (
	"context"
	"encoding/hex"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/receivetest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/receive/invitation"
)

// stubVaults is the vaults of the installation with the links of the connected ones.
type stubVaults struct {
	ports.Host
	ports.Links
	vaults []domain.Vault
	links  map[domain.VaultID]vaultlink.Link
}

func (s *stubVaults) GetVaults(context.Context) ([]domain.Vault, error) { return s.vaults, nil }

func (s *stubVaults) ReadLink(_ context.Context, id domain.VaultID) (vaultlink.Link, error) {
	link, isConnected := s.links[id]
	if !isConnected {
		return vaultlink.Link{}, vaultlink.ErrNotConnected
	}
	return link, nil
}

func TestOpen_FindsTheReceivedVaultAmongTheOtherVaults(t *testing.T) {
	t.Parallel()
	shareID := []byte("share of recipes")
	received := vaultlink.Link{Kind: vaultlink.KindReceived, Received: &vaultlink.ShareRecord{ShareRootID: hex.EncodeToString(shareID)}}
	vaults := &stubVaults{
		vaults: []domain.Vault{{ID: "Not connected"}, {ID: "Own"}, {ID: "Travel"}, {ID: "Recipes"}},
		links: map[domain.VaultID]vaultlink.Link{
			"Own":     {},
			"Travel":  {Kind: vaultlink.KindReceived, Received: &vaultlink.ShareRecord{ShareRootID: hex.EncodeToString([]byte("share of travels"))}},
			"Recipes": received,
		},
	}
	owner, reader := receivetest.NewPerson(t), receivetest.NewPerson(t)
	text := share.NewInvitation(share.Invitation{ShareRootID: shareID, ReaderFingerprint: reader.Chain.Root().Fingerprint(), OwnerChain: owner.Chain.Bytes()})
	invitations := invitation.NewReader(invitation.Deps{
		Identity: &receivetest.Identity{Pub: session.Identity{Chain: reader.Chain.Bytes()}}, Host: vaults, Links: vaults,
	})

	opened, err := invitations.Open(t.Context(), text)
	if err != nil {
		t.Fatal(err)
	}

	if !opened.IsReceived || opened.VaultID != "Recipes" || opened.Link.Received != received.Received {
		t.Errorf("Open = %+v, want the received vault Recipes", opened)
	}
}
