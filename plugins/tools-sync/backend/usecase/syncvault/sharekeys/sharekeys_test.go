package sharekeys_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault/sharekeys"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault/syncvaulttest"
)

func TestShareKeys_WrapRewrapsOnlyTheOpenSharesJustCreated(t *testing.T) {
	rewrap := &syncvaulttest.Rewrap{}
	keys := sharekeys.NewShareKeys(sharekeys.Deps{Shares: &syncvaulttest.SharesReader{}, Rewrap: rewrap, Rotate: nil, Health: syncvaulttest.NewHealth()})
	shares := []share.Root{
		{ID: []byte{1}, Folder: "closed", IsClosed: true, Phase: share.PhaseCreated},
		{ID: []byte{2}, Folder: "active", IsClosed: false, Phase: share.PhaseActive},
		{ID: []byte{3}, Folder: "creating", IsClosed: false, Phase: share.PhaseCreated},
	}

	if err := keys.Wrap(t.Context(), domain.VaultID("vault-1"), shares); err != nil {
		t.Fatalf("Wrap() err = %v", err)
	}
	if len(rewrap.Roots) != 1 || rewrap.Roots[0].Folder != "creating" {
		t.Errorf("rewrapped roots = %+v, want only creating", rewrap.Roots)
	}

	wantErr := errors.New("rewrap failed")
	rewrap.Err = wantErr
	if err := keys.Wrap(t.Context(), domain.VaultID("vault-1"), shares); !errors.Is(err, wantErr) {
		t.Fatalf("Wrap() err = %v, want %v", err, wantErr)
	}
}
