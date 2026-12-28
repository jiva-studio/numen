package cloud

import (
	"cmp"
	"context"
	"net/http"

	syncclient "github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// BlobAPI is the blobs of the vaults of the account on the sync server and the storage that holds their bodies.
type BlobAPI struct {
	session credentials
	blobs   *syncclient.BlobClient
	send    storageSender
	clock   ports.Clock
	urls    *blobURLs
}

// NewBlobAPI returns the blobs of the server of the config.
func NewBlobAPI(cfg Config) *BlobAPI {
	storage := cfg.Storage
	if storage == nil && cfg.StorageTimeout > 0 {
		storage = syncclient.NewBlobHTTPClient(cfg.Address, cfg.StorageTimeout)
	}
	return &BlobAPI{
		session: newCredentials(cfg), blobs: syncclient.NewBlobClient(cfg.Address, cfg.getRPC(), cfg.Token),
		send: newStorageSender(cmp.Or(storage, cfg.HTTP), cfg.Clock, cfg.Jitter), clock: cfg.Clock, urls: newBlobURLs(),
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
	return c.send(ctx, reservation.ExpiresAt, func(client *http.Client) error {
		return syncclient.PutBlob(ctx, client, reservation.URL, body)
	})
}

// GetBlobPart downloads the size bytes of the blob at the location from the byte from, and sends the request again after
// a transient failure while the URL of the location is usable. An answer of the storage outside 2xx is a
// transfer.StorageError.
func (c *BlobAPI) GetBlobPart(ctx context.Context, location transfer.BlobLocation, from, size int64) ([]byte, error) {
	var part []byte
	err := c.send(ctx, location.ExpiresAt, func(client *http.Client) error {
		var err error
		part, err = syncclient.GetBlobPart(ctx, client, location.URL, from, size)
		return err
	})
	return part, err
}
