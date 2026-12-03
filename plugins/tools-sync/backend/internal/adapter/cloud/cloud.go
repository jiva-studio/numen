// Package cloud is the catalog, the revisions, the blobs, the chain, the restore epoch and the subscription of the account on the sync server,
// reached through the protocol library. A call the server refuses for want of a session signs in again once.
package cloud

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncclient "github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/epochtrust"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Config is where the server is, what reaches it, the session token of each call and how to sign in again.
type Config struct {
	Address        string
	HTTP           *http.Client
	Token          func() string
	Refresh        func(ctx context.Context, failed string) error
	Stream         *http.Client
	Storage        *http.Client
	StorageTimeout time.Duration
	Clock          ports.Clock
	Jitter         ports.Jitter
	Roots          Roots
	Now            func() time.Time
	Serials        epochtrust.Serials
}

// Cloud is the sync server at an address.
type Cloud struct {
	http         *http.Client
	storage      *http.Client
	clock        ports.Clock
	jitter       ports.Jitter
	token        func() string
	refresh      func(ctx context.Context, failed string) error
	catalog      *syncclient.CatalogClient
	revisions    *syncclient.RevisionClient
	blobs        *syncclient.BlobClient
	account      *syncclient.AccountClient
	subscription *syncclient.SubscriptionClient
	restore      *syncclient.RestoreClient
	watch        *syncclient.WatchClient
	shares       *syncclient.ShareClient
}

// New returns the server of the config.
func New(cfg Config) *Cloud {
	restore := syncclient.NewRestoreClient(cfg.Address, cfg.HTTP, cfg.Token, cfg.Roots, cfg.Now)
	if cfg.Serials != nil {
		restore.WithSerials(cfg.Serials)
	}
	storage := cfg.Storage
	if storage == nil && cfg.StorageTimeout > 0 {
		storage = syncclient.NewBlobHTTPClient(cfg.Address, cfg.StorageTimeout)
	}
	return &Cloud{
		http:         cfg.HTTP,
		storage:      cmp.Or(storage, cfg.HTTP),
		clock:        cfg.Clock,
		jitter:       cfg.Jitter,
		token:        cfg.Token,
		refresh:      cfg.Refresh,
		catalog:      syncclient.NewCatalogClient(cfg.Address, cfg.HTTP, cfg.Token),
		revisions:    syncclient.NewRevisionClient(cfg.Address, cfg.HTTP, cfg.Token),
		blobs:        syncclient.NewBlobClient(cfg.Address, cfg.HTTP, cfg.Token),
		account:      syncclient.NewAccountClient(cfg.Address, cfg.HTTP, cfg.Token),
		subscription: syncclient.NewSubscriptionClient(cfg.Address, cfg.HTTP, cfg.Token),
		restore:      restore,
		watch:        syncclient.NewWatchClient(cfg.Address, cfg.Stream, cfg.Token),
		shares:       syncclient.NewShareClient(cfg.Address, cfg.HTTP, cfg.Token),
	}
}

func call[T any](ctx context.Context, c *Cloud, do func() (T, error)) (T, error) {
	used := c.token()
	result, err := do()
	if !errors.Is(err, syncprotocol.ErrUnauthenticated) {
		return result, classifyError(err)
	}
	if refreshErr := c.refresh(ctx, used); refreshErr != nil {
		var none T
		return none, classifyError(refreshErr)
	}
	result, err = do()
	return result, classifyError(err)
}

func (c *Cloud) AppendCatalogEntry(ctx context.Context, entry *syncv1.CatalogEntry) (*syncv1.AppendCatalogEntryResponse, error) {
	return call(ctx, c, func() (*syncv1.AppendCatalogEntryResponse, error) { return c.catalog.AppendCatalogEntry(ctx, entry) })
}

// GetCatalog returns every entry after the version.
func (c *Cloud) GetCatalog(ctx context.Context, sinceVersion uint64) ([]*syncv1.CatalogEntry, error) {
	return call(ctx, c, func() ([]*syncv1.CatalogEntry, error) { return c.catalog.GetCatalog(ctx, sinceVersion) })
}

// GetVaultUsage returns the stored bytes of every vault of the account.
func (c *Cloud) GetVaultUsage(ctx context.Context) ([]*syncv1.VaultUsage, error) {
	return call(ctx, c, func() ([]*syncv1.VaultUsage, error) { return c.catalog.GetVaultUsage(ctx) })
}

// DeleteVault removes a synced vault from the server. signature is the one of the device over the message of a challenge
// from GetVaultDeleteChallenge for the same vault.
func (c *Cloud) DeleteVault(ctx context.Context, vaultID, challengeID, signature []byte) (*syncv1.DeleteVaultResponse, error) {
	return call(ctx, c, func() (*syncv1.DeleteVaultResponse, error) {
		return c.catalog.DeleteVault(ctx, vaultID, challengeID, signature)
	})
}

func (c *Cloud) CommitRevisions(ctx context.Context, vaultID []byte, revisions []*syncv1.Revision) (*syncv1.CommitRevisionsResponse, error) {
	return call(ctx, c, func() (*syncv1.CommitRevisionsResponse, error) {
		return c.revisions.CommitRevisions(ctx, vaultID, revisions)
	})
}

// GetChanges returns a page of the head revisions that changed after the sequence number.
func (c *Cloud) GetChanges(ctx context.Context, vaultID []byte, sinceSeq uint64, limit uint32) (*syncv1.GetChangesResponse, error) {
	return call(ctx, c, func() (*syncv1.GetChangesResponse, error) {
		return c.revisions.GetChanges(ctx, vaultID, sinceSeq, limit)
	})
}

// ReserveBlobs reserves room for blobs of the stored sizes.
func (c *Cloud) ReserveBlobs(ctx context.Context, vaultID []byte, sizes []uint64) ([]transfer.BlobReservation, error) {
	uploads, err := call(ctx, c, func() ([]*syncv1.BlobUpload, error) { return c.blobs.ReserveBlobs(ctx, vaultID, sizes) })
	if err != nil {
		return nil, err
	}
	reservations := make([]transfer.BlobReservation, len(uploads))
	for i, upload := range uploads {
		reservations[i] = transfer.BlobReservation{ID: upload.GetBlobId(), URL: upload.GetUrl(), Size: upload.GetSize(), ExpiresAt: readExpiry(upload.GetExpiresAt())}
	}
	return reservations, nil
}

func (c *Cloud) GetBlobUrls(ctx context.Context, vaultID []byte, blobIDs [][]byte) ([]*syncv1.BlobDownload, error) {
	return call(ctx, c, func() ([]*syncv1.BlobDownload, error) { return c.blobs.GetBlobUrls(ctx, vaultID, blobIDs) })
}

// GetAccountChain returns the chain of the account the server stores.
func (c *Cloud) GetAccountChain(ctx context.Context) ([]byte, error) {
	return call(ctx, c, func() ([]byte, error) { return c.account.GetAccountChain(ctx) })
}

// PutBlob uploads a blob to the URL of its reservation and sends it again after a transient failure while the URL
// is usable. An answer of the storage outside 2xx is a transfer.StorageError.
func (c *Cloud) PutBlob(ctx context.Context, reservation transfer.BlobReservation, body []byte) error {
	return c.putWithRetries(ctx, reservation.ExpiresAt, func() error {
		return classifyError(syncclient.PutBlob(ctx, c.storage, reservation.URL, body))
	})
}

func (c *Cloud) GetBlob(ctx context.Context, url string) ([]byte, error) {
	blob, err := syncclient.GetBlob(ctx, c.storage, url)
	return blob, classifyError(err)
}

func (c *Cloud) GetSubscription(ctx context.Context) (syncprotocol.Subscription, error) {
	return call(ctx, c, func() (syncprotocol.Subscription, error) { return c.subscription.GetSubscription(ctx) })
}

// CreateCheckout returns the address of a payment page for the plan.
func (c *Cloud) CreateCheckout(ctx context.Context, plan string) (string, error) {
	return call(ctx, c, func() (string, error) { return c.subscription.CreateCheckout(ctx, plan) })
}

// ListPlans returns the plans the server sells, ascending by quota.
func (c *Cloud) ListPlans(ctx context.Context) ([]syncprotocol.Plan, error) {
	return call(ctx, c, func() ([]syncprotocol.Plan, error) { return c.subscription.ListPlans(ctx) })
}

// ChangePlan moves the active subscription to the plan and returns the subscription after the change.
func (c *Cloud) ChangePlan(ctx context.Context, plan string) (syncprotocol.Subscription, error) {
	return call(ctx, c, func() (syncprotocol.Subscription, error) { return c.subscription.ChangePlan(ctx, plan) })
}

// CreatePortalSession returns the address of the page where the person manages the subscription.
func (c *Cloud) CreatePortalSession(ctx context.Context) (string, error) {
	return call(ctx, c, func() (string, error) { return c.subscription.CreatePortalSession(ctx) })
}

// GetRestoreID returns the ID of the verified restore, or nil before the first restore.
func (c *Cloud) GetRestoreID(ctx context.Context) ([]byte, error) {
	epoch, _, err := c.GetRestoreEpoch(ctx)
	return epoch.GetId(), err
}

// GetRestoreEpoch returns the current restore epoch, nil before the first restore, and the key that signs epochs.
func (c *Cloud) GetRestoreEpoch(ctx context.Context) (*syncv1.RestoreEpoch, []byte, error) {
	var key []byte
	epoch, err := call(ctx, c, func() (*syncv1.RestoreEpoch, error) {
		found, signKey, err := c.restore.GetRestoreEpoch(ctx)
		key = signKey
		return found, err
	})
	if errors.Is(err, epochtrust.ErrUntrusted) {
		err = fmt.Errorf("%w: %w", restore.ErrEpochUntrusted, err)
	}
	return epoch, key, err
}

// SendAccountChain signs in again, which sends the chain of this device, so a server that lost devices of the chain
// takes the longer one.
func (c *Cloud) SendAccountChain(ctx context.Context) error { return c.refresh(ctx, c.token()) }

// AppendChain presents a longer chain of the account and returns the chain the server stores after the call.
func (c *Cloud) AppendChain(ctx context.Context, chain []byte) ([]byte, error) {
	return call(ctx, c, func() ([]byte, error) { return c.account.AppendChain(ctx, chain) })
}

// AppendShareLogEntry adds an entry to the member log of a share, with the seals beside it. A refused entry is
// returned uncommitted, with the entry at the head of the log.
func (c *Cloud) AppendShareLogEntry(ctx context.Context, entry *syncv1.ShareLogEntry, seals []*syncv1.ShareSeal) (*syncv1.AppendShareLogEntryResponse, error) {
	return call(ctx, c, func() (*syncv1.AppendShareLogEntryResponse, error) {
		return c.shares.AppendShareLogEntry(ctx, entry, seals)
	})
}

// AppendShareLog carries reader_revokes beside the entry and its seals; a refused entry comes back uncommitted with the head.
func (c *Cloud) AppendShareLog(ctx context.Context, request *syncv1.AppendShareLogEntryRequest) (*syncv1.AppendShareLogEntryResponse, error) {
	return call(ctx, c, func() (*syncv1.AppendShareLogEntryResponse, error) { return c.shares.AppendShareLog(ctx, request) })
}

// ListShares returns the share roots of the account.
func (c *Cloud) ListShares(ctx context.Context) ([]*syncv1.ShareSummary, error) {
	return call(ctx, c, func() ([]*syncv1.ShareSummary, error) { return c.shares.ListShares(ctx) })
}

// GetShareLog returns the entries of the share log after the version, the chain of the owner and the seal of the caller.
func (c *Cloud) GetShareLog(ctx context.Context, shareRootID []byte, sinceVersion uint64) (*syncv1.GetShareLogResponse, error) {
	return call(ctx, c, func() (*syncv1.GetShareLogResponse, error) {
		return c.shares.GetShareLog(ctx, shareRootID, sinceVersion)
	})
}

// GetShareChanges returns a page of the changes of a share after the sequence number.
func (c *Cloud) GetShareChanges(ctx context.Context, shareRootID []byte, sinceSeq uint64, limit uint32) (*syncv1.GetShareChangesResponse, error) {
	return call(ctx, c, func() (*syncv1.GetShareChangesResponse, error) {
		return c.shares.GetShareChanges(ctx, shareRootID, sinceSeq, limit)
	})
}

func (c *Cloud) GetShareBlobUrls(ctx context.Context, shareRootID []byte, blobIDs [][]byte) ([]*syncv1.BlobDownload, error) {
	return call(ctx, c, func() ([]*syncv1.BlobDownload, error) { return c.shares.GetShareBlobUrls(ctx, shareRootID, blobIDs) })
}

// GetShareReaderChains returns the chains the server stores for the active readers of the share among the roots.
func (c *Cloud) GetShareReaderChains(ctx context.Context, shareRootID []byte, roots [][]byte) (*syncv1.GetShareReaderChainsResponse, error) {
	return call(ctx, c, func() (*syncv1.GetShareReaderChainsResponse, error) {
		return c.shares.GetShareReaderChains(ctx, shareRootID, roots)
	})
}

// DeleteAccount asks the server to delete the account; nothing restores it.
func (c *Cloud) DeleteAccount(ctx context.Context, challengeID, signature []byte) error {
	_, err := call(ctx, c, func() (struct{}, error) { return struct{}{}, c.account.DeleteAccount(ctx, challengeID, signature) })
	return err
}

// ExportAccount returns the JSON document of what the server holds of the account.
func (c *Cloud) ExportAccount(ctx context.Context) ([]byte, error) {
	return call(ctx, c, func() ([]byte, error) { return c.account.ExportAccount(ctx) })
}

// UnlinkSubscription releases the subscription the account was given and returns the subscription of the account.
func (c *Cloud) UnlinkSubscription(ctx context.Context) (syncprotocol.Subscription, error) {
	return call(ctx, c, func() (syncprotocol.Subscription, error) { return c.subscription.UnlinkSubscription(ctx) })
}

// LinkSubscription gives the subscription of the license key to the account and returns the subscription of the account.
func (c *Cloud) LinkSubscription(ctx context.Context, licenseKey string) (syncprotocol.Subscription, error) {
	return call(ctx, c, func() (syncprotocol.Subscription, error) { return c.subscription.LinkSubscription(ctx, licenseKey) })
}
