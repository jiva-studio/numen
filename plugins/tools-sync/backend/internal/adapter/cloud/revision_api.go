package cloud

import (
	"context"
	"errors"
	"fmt"

	syncclient "github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/epochtrust"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
)

// RevisionAPI is the revisions of the vaults of the account on the sync server.
type RevisionAPI struct {
	session   credentials
	revisions *syncclient.RevisionClient
	snapshot  subscriptionReads
}

// NewRevisionAPI returns the revisions of the server of the config.
func NewRevisionAPI(cfg Config) *RevisionAPI {
	return &RevisionAPI{session: newCredentials(cfg), revisions: syncclient.NewRevisionClient(cfg.Address, cfg.getRPC(), cfg.Token), snapshot: nil}
}

// UseSnapshot drops the subscription of the snapshot at each commit, which changes the stored bytes.
func (c *RevisionAPI) UseSnapshot(snapshot *Snapshot) { c.snapshot = snapshot }

func (c *RevisionAPI) CommitRevisions(ctx context.Context, vaultID []byte, revisions []*syncv1.Revision) (*syncv1.CommitRevisionsResponse, error) {
	if c.snapshot != nil {
		defer c.snapshot.dropSubscription()
	}
	return call(ctx, c.session, func() (*syncv1.CommitRevisionsResponse, error) {
		return c.revisions.CommitRevisions(ctx, vaultID, revisions)
	})
}

// GetChanges returns a page of the head revisions that changed after the sequence number.
func (c *RevisionAPI) GetChanges(ctx context.Context, vaultID []byte, sinceSeq uint64, limit uint32) (*syncv1.GetChangesResponse, error) {
	return call(ctx, c.session, func() (*syncv1.GetChangesResponse, error) {
		return c.revisions.GetChanges(ctx, vaultID, sinceSeq, limit)
	})
}

// RestoreAPI is the restore epoch of the account on the sync server.
type RestoreAPI struct {
	session credentials
	restore *syncclient.RestoreClient
}

// NewRestoreAPI returns the restore epoch of the server of the config, verified against its roots.
func NewRestoreAPI(cfg Config) *RestoreAPI {
	restore := syncclient.NewRestoreClient(cfg.Address, cfg.getRPC(), cfg.Token, cfg.Roots, cfg.Now)
	if cfg.Serials != nil {
		restore.WithSerials(cfg.Serials)
	}
	return &RestoreAPI{session: newCredentials(cfg), restore: restore}
}

// GetRestoreID returns the ID of the verified restore, or nil before the first restore.
func (c *RestoreAPI) GetRestoreID(ctx context.Context) ([]byte, error) {
	epoch, _, err := c.GetRestoreEpoch(ctx)
	return epoch.GetId(), err
}

// GetRestoreEpoch returns the current restore epoch, nil before the first restore, and the key that signs epochs.
func (c *RestoreAPI) GetRestoreEpoch(ctx context.Context) (*syncv1.RestoreEpoch, []byte, error) {
	var key []byte
	epoch, err := call(ctx, c.session, func() (*syncv1.RestoreEpoch, error) {
		found, signKey, err := c.restore.GetRestoreEpoch(ctx)
		key = signKey
		return found, err
	})
	if errors.Is(err, epochtrust.ErrUntrusted) {
		err = fmt.Errorf("%w: %w", restore.ErrEpochUntrusted, err)
	}
	return epoch, key, err
}
