package synctest

import (
	"context"

	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/assembly"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault"
)

type EpochClaim struct {
	Revisions
	ID []byte
}

func (e EpochClaim) GetChanges(ctx context.Context, vaultID []byte, sinceSeq uint64, limit uint32) (*syncv1.GetChangesResponse, error) {
	response, err := e.Revisions.GetChanges(ctx, vaultID, sinceSeq, limit)
	if err != nil {
		return nil, err
	}
	response.RestoreEpochId = e.ID
	return response, nil
}

func (c *Computer) NewSyncVaultOver(revisions Revisions) *syncvault.SyncVault {
	return c.NewSyncVaultOverHistory(cloud.NewRevisions(revisions))
}

// NewSyncVaultOverHistory returns the pass of the computer with every read and commit of revisions going through revisions.
func (c *Computer) NewSyncVaultOverHistory(revisions ports.RevisionHistory) *syncvault.SyncVault {
	deps, wired := c.SyncDeps(), c.WireDeps()
	deps.Sharing.Revisions, deps.Recovery.Revisions, wired.Uploads.Revisions, wired.Pull.Revisions = revisions, revisions, revisions, revisions
	return assembly.NewSyncVault(deps, wired)
}
