package synctest

import (
	"context"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/assembly"

	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/cloud"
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
	deps := c.SyncDeps()
	deps.Remote.Revisions = cloud.NewRevisions(revisions)
	return assembly.NewSyncVault(deps, c.WireDeps())
}
