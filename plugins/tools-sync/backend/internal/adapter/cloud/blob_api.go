package cloud

import (
	"cmp"
	"context"
	"net/http"

	syncclient "github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// BlobAPI is the blobs of the vaults of the account on the sync server and the storage that holds their bodies.
type BlobAPI struct {
	session credentials
	blobs   *syncclient.BlobClient
	storage *http.Client
	clock   ports.Clock
	jitter  ports.Jitter
	urls    *blobURLs
}

// NewBlobAPI returns the blobs of the server of the config.
func NewBlobAPI(cfg Config) *BlobAPI {
	storage := cfg.Storage
	if storage == nil && cfg.StorageTimeout > 0 {
		storage = syncclient.NewBlobHTTPClient(cfg.Address, cfg.StorageTimeout)
	}
	return &BlobAPI{
		session: newCredentials(cfg), blobs: syncclient.NewBlobClient(cfg.Address, cfg.getRPC(), cfg.Token), storage: cmp.Or(storage, cfg.HTTP),
		clock: cfg.Clock, jitter: cfg.Jitter, urls: newBlobURLs(),
	}
}

// ReserveBlobs reserves room for blobs of the stored sizes.
func (c *BlobAPI) ReserveBlobs(ctx context.Context, vaultID []byte, sizes []uint64) ([]transfer.BlobReservation, error) {
	uploads, err := call(ctx, c.session, func() ([]*syncv1.BlobUpload, error) { return c.blobs.ReserveBlobs(ctx, vaultID, sizes) })
	if err != nil {
		return nil, err
	}
	reservations := make([]transfer.BlobReservation, len(uploads))
	for i, upload := range uploads {
		reservations[i] = transfer.BlobReservation{ID: upload.GetBlobId(), URL: upload.GetUrl(), Size: upload.GetSize(), ExpiresAt: readExpiry(upload.GetExpiresAt())}
	}
	return reservations, nil
}

func (c *BlobAPI) GetBlobUrls(ctx context.Context, vaultID []byte, blobIDs [][]byte) ([]*syncv1.BlobDownload, error) {
	return call(ctx, c.session, func() ([]*syncv1.BlobDownload, error) { return c.blobs.GetBlobUrls(ctx, vaultID, blobIDs) })
}

// PutBlob uploads a blob to the URL of its reservation and sends it again after a transient failure while the URL
// is usable. An answer of the storage outside 2xx is a transfer.StorageError.
func (c *BlobAPI) PutBlob(ctx context.Context, reservation transfer.BlobReservation, body []byte) error {
	return c.retryStorage(ctx, reservation.ExpiresAt, func() error {
		return classifyError(syncclient.PutBlob(ctx, c.storage, reservation.URL, body))
	})
}

func (c *BlobAPI) GetBlob(ctx context.Context, url string) ([]byte, error) {
	blob, err := syncclient.GetBlob(ctx, c.storage, url)
	return blob, classifyError(err)
}
