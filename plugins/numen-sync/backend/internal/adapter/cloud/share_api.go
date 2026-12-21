package cloud

import (
	"context"

	syncclient "github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
)

// ShareAPI is the shares of the account on the sync server.
type ShareAPI struct {
	session  credentials
	shares   *syncclient.ShareClient
	snapshot shareReads
}

// NewShareAPI returns the shares of the server of the config.
func NewShareAPI(cfg Config) *ShareAPI {
	return &ShareAPI{session: newCredentials(cfg), shares: syncclient.NewShareClient(cfg.Address, cfg.getRPC(), cfg.Token), snapshot: nil}
}

// UseSnapshot keeps the list of the shares in the snapshot between its reads; an entry this device appends drops it.
func (c *ShareAPI) UseSnapshot(snapshot *Snapshot) { c.snapshot = snapshot }

func (c *ShareAPI) dropShares() {
	if c.snapshot != nil {
		c.snapshot.dropShares()
	}
}

// AppendShareLogEntry adds an entry to the member log of a share, with the seals beside it. A refused entry is
// returned uncommitted, with the entry at the head of the log.
func (c *ShareAPI) AppendShareLogEntry(ctx context.Context, entry *syncv1.ShareLogEntry, seals []*syncv1.ShareSeal) (*syncv1.AppendShareLogEntryResponse, error) {
	defer c.dropShares()
	return call(ctx, c.session, func() (*syncv1.AppendShareLogEntryResponse, error) {
		return c.shares.AppendShareLogEntry(ctx, entry, seals)
	})
}

// AppendShareLog sends reader_revokes beside the entry and its seals; a refused entry is returned uncommitted with the head.
func (c *ShareAPI) AppendShareLog(ctx context.Context, request *syncv1.AppendShareLogEntryRequest) (*syncv1.AppendShareLogEntryResponse, error) {
	defer c.dropShares()
	return call(ctx, c.session, func() (*syncv1.AppendShareLogEntryResponse, error) { return c.shares.AppendShareLog(ctx, request) })
}

// ListShares returns the share roots of the account.
func (c *ShareAPI) ListShares(ctx context.Context) ([]*syncv1.ShareSummary, error) {
	fetch := func() ([]*syncv1.ShareSummary, error) {
		return call(ctx, c.session, func() ([]*syncv1.ShareSummary, error) { return c.shares.ListShares(ctx) })
	}
	if c.snapshot == nil {
		return fetch()
	}
	return c.snapshot.readShares(ctx, fetch)
}

// GetShareLog returns the entries of the share log after the version, the chain of the owner and the seal of the caller.
func (c *ShareAPI) GetShareLog(ctx context.Context, shareRootID []byte, sinceVersion uint64) (*syncv1.GetShareLogResponse, error) {
	return call(ctx, c.session, func() (*syncv1.GetShareLogResponse, error) {
		return c.shares.GetShareLog(ctx, shareRootID, sinceVersion)
	})
}

// GetShareChanges returns a page of the changes of a share after the sequence number.
func (c *ShareAPI) GetShareChanges(ctx context.Context, shareRootID []byte, sinceSeq uint64, limit uint32) (*syncv1.GetShareChangesResponse, error) {
	return call(ctx, c.session, func() (*syncv1.GetShareChangesResponse, error) {
		return c.shares.GetShareChanges(ctx, shareRootID, sinceSeq, limit)
	})
}

func (c *ShareAPI) GetShareBlobUrls(ctx context.Context, shareRootID []byte, blobIDs [][]byte) ([]*syncv1.BlobDownload, error) {
	return call(ctx, c.session, func() ([]*syncv1.BlobDownload, error) { return c.shares.GetShareBlobUrls(ctx, shareRootID, blobIDs) })
}

// GetShareReaderChains returns the chains the server stores for the active readers of the share among the roots.
func (c *ShareAPI) GetShareReaderChains(ctx context.Context, shareRootID []byte, roots [][]byte) (*syncv1.GetShareReaderChainsResponse, error) {
	return call(ctx, c.session, func() (*syncv1.GetShareReaderChainsResponse, error) {
		return c.shares.GetShareReaderChains(ctx, shareRootID, roots)
	})
}
