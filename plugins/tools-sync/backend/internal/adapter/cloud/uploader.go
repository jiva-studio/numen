package cloud

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncclient "github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

const partURLBatch = 50

// Uploader sends a body to the sync server in one request or in parts, the way the server wants it for its size.
type Uploader struct {
	blobs *BlobAPI
	now   func() time.Time

	mu   sync.Mutex
	urls map[string]*syncv1.PartUpload
}

// NewUploader returns the uploader over the server. now reads the clock the expiry of a part URL is judged by.
func NewUploader(blobs *BlobAPI, now func() time.Time) *Uploader {
	return &Uploader{blobs: blobs, now: now, mu: sync.Mutex{}, urls: map[string]*syncv1.PartUpload{}}
}

// Start reserves the blob of a body of the stored size.
func (u *Uploader) Start(ctx context.Context, vault []byte, storedSize int64) (transfer.Upload, error) {
	if storedSize <= syncprotocol.MaxBlobSize {
		reserved, err := u.blobs.ReserveBlobs(ctx, vault, []uint64{checkedint.ClampInt64ToUint64(storedSize)})
		if err != nil {
			return transfer.Upload{}, err
		}
		if len(reserved) != 1 {
			return transfer.Upload{}, fmt.Errorf("reserve a blob: the server made %d reservations for one", len(reserved))
		}
		return transfer.Upload{
			Vault: vault, URL: reserved[0].URL, ExpiresAt: reserved[0].ExpiresAt, Blob: reserved[0].ID, PartSize: storedSize, PartCount: 1, Done: nil,
		}, nil
	}
	partSize := syncprotocol.GetPartSize(storedSize)
	reserved, err := call(ctx, u.blobs.session, func() (*syncv1.ReserveMultipartBlobResponse, error) {
		return u.blobs.blobs.ReserveMultipartBlob(ctx, vault, checkedint.ClampInt64ToUint64(storedSize), checkedint.ClampInt64ToUint64(partSize))
	})
	if err != nil {
		return transfer.Upload{}, err
	}
	return transfer.Upload{
		Vault: vault, URL: "", ExpiresAt: time.Time{}, Blob: reserved.GetBlobId(), PartSize: checkedint.ClampUint64ToInt64(reserved.GetPartSize()), PartCount: int(reserved.GetPartCount()), Done: nil,
	}, nil
}

// Resume asks the server which parts of the blob it holds. A blob the server does not know is transfer.ErrUploadGone.
func (u *Uploader) Resume(ctx context.Context, vault, blob []byte) (transfer.Upload, error) {
	parts, err := call(ctx, u.blobs.session, func() ([]*syncv1.PartInfo, error) { return u.blobs.blobs.ListParts(ctx, vault, blob) })
	if errors.Is(err, syncprotocol.ErrNoVault) {
		return transfer.Upload{}, transfer.ErrUploadGone
	}
	if err != nil {
		return transfer.Upload{}, err
	}
	done := make([]int, len(parts))
	for i, part := range parts {
		done[i] = int(part.GetPartNumber())
	}
	return transfer.Upload{Vault: vault, URL: "", ExpiresAt: time.Time{}, Blob: blob, PartSize: 0, PartCount: 0, Done: done}, nil
}

// PutPart uploads one part, or the whole body of an upload in one request, and sends it again after a transient
// failure while its URL is usable.
func (u *Uploader) PutPart(ctx context.Context, up transfer.Upload, number int, body []byte) error {
	if up.URL != "" {
		return u.blobs.PutBlob(ctx, transfer.BlobReservation{ID: up.Blob, URL: up.URL, Size: uint64(len(body)), ExpiresAt: up.ExpiresAt}, body)
	}
	part, err := u.getPartURL(ctx, up, number)
	if err != nil {
		return err
	}
	return u.blobs.retryStorage(ctx, readExpiry(part.GetExpiresAt()), func() error {
		return classifyError(syncclient.PutPart(ctx, u.blobs.storage, part.GetUrl(), body))
	})
}

func (u *Uploader) getPartURL(ctx context.Context, up transfer.Upload, number int) (*syncv1.PartUpload, error) {
	key := fmt.Sprintf("%x/%d", up.Blob, number)
	if found, ok := u.getFreshURL(key); ok {
		return found, nil
	}
	last := min(up.PartCount, number+partURLBatch-1)
	if number < 1 || last >= math.MaxUint32 {
		return nil, fmt.Errorf("part %d of %d is not a part number of a blob", number, up.PartCount)
	}
	numbers := make([]uint32, 0, partURLBatch)
	for next := checkedint.ClampUint32(number); next <= checkedint.ClampUint32(last); next++ {
		numbers = append(numbers, next)
	}
	uploads, err := call(ctx, u.blobs.session, func() ([]*syncv1.PartUpload, error) {
		return u.blobs.blobs.GetPartUrls(ctx, up.Vault, up.Blob, numbers)
	})
	if err != nil {
		return nil, err
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	for _, part := range uploads {
		u.urls[fmt.Sprintf("%x/%d", up.Blob, part.GetPartNumber())] = part
	}
	found, ok := u.urls[key]
	if !ok {
		return nil, fmt.Errorf("the server gave no URL for part %d", number)
	}
	return found, nil
}

func (u *Uploader) getFreshURL(key string) (*syncv1.PartUpload, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	found, ok := u.urls[key]
	if !ok || !transfer.IsURLUsable(readExpiry(found.GetExpiresAt()), u.now()) {
		return nil, false
	}
	return found, true
}

func (u *Uploader) evictURLs(blob []byte) {
	prefix := fmt.Sprintf("%x/", blob)
	u.mu.Lock()
	defer u.mu.Unlock()
	for key := range u.urls {
		if strings.HasPrefix(key, prefix) {
			delete(u.urls, key)
		}
	}
}

// Finish joins the parts into the blob. A body sent in one request needs nothing.
func (u *Uploader) Finish(ctx context.Context, up transfer.Upload) error {
	if up.URL != "" {
		return nil
	}
	defer u.evictURLs(up.Blob)
	_, err := call(ctx, u.blobs.session, func() (struct{}, error) {
		return struct{}{}, u.blobs.blobs.CompleteMultipartBlob(ctx, up.Vault, up.Blob)
	})
	return err
}

// Abort drops the blob the upload reserved. An upload in a vault the server does not hold is transfer.ErrUploadGone.
func (u *Uploader) Abort(ctx context.Context, up transfer.Upload) error {
	if up.URL != "" {
		return nil
	}
	defer u.evictURLs(up.Blob)
	_, err := call(ctx, u.blobs.session, func() (struct{}, error) {
		return struct{}{}, u.blobs.blobs.AbortMultipartBlob(ctx, up.Vault, up.Blob)
	})
	if errors.Is(err, syncprotocol.ErrNoVault) {
		return transfer.ErrUploadGone
	}
	return err
}

// Blobs reads blobs from the sync server whole or from a byte on.
type Blobs struct{ blobs *BlobAPI }

func NewBlobs(blobs *BlobAPI) *Blobs { return &Blobs{blobs: blobs} }

func (b *Blobs) getURL(ctx context.Context, vault, blob []byte) (string, error) {
	if url, isKept := b.blobs.urls.getURL(vault, blob, b.blobs.getNow()); isKept {
		return url, nil
	}
	downloads, err := b.blobs.GetBlobUrls(ctx, vault, [][]byte{blob})
	if err != nil {
		return "", err
	}
	if len(downloads) != 1 || !downloads[0].GetFound() {
		return "", transfer.ErrBlobMissing
	}
	b.blobs.urls.keepURLs(vault, downloads, b.blobs.getNow())
	return downloads[0].GetUrl(), nil
}

// GetBlob downloads a blob of up to syncprotocol.MaxBlobSize bytes.
func (b *Blobs) GetBlob(ctx context.Context, vault, blob []byte) ([]byte, error) {
	url, err := b.getURL(ctx, vault, blob)
	if err != nil {
		return nil, err
	}
	return b.blobs.GetBlob(ctx, url)
}

func (b *Blobs) OpenBlob(ctx context.Context, vault, blob []byte, from int64) (io.ReadCloser, error) {
	url, err := b.getURL(ctx, vault, blob)
	if err != nil {
		return nil, err
	}
	body, err := syncclient.GetBlobRange(ctx, b.blobs.storage, url, from)
	if err != nil {
		return nil, classifyError(err)
	}
	return blobBody{ReadCloser: body}, nil
}

func (b *Blobs) GetBlobLocations(ctx context.Context, vaultID []byte, ids [][]byte) ([]transfer.BlobLocation, error) {
	downloads, err := b.blobs.GetBlobUrls(ctx, vaultID, ids)
	if gone, isGone := errors.AsType[syncprotocol.BlobMissingError](err); isGone {
		return nil, transfer.LostBlobsError{IDs: gone.IDs, Cause: err}
	}
	if err != nil {
		return nil, err
	}
	locations := make([]transfer.BlobLocation, len(downloads))
	for i, download := range downloads {
		locations[i] = transfer.BlobLocation{
			BlobID: download.GetBlobId(), IsFound: download.GetFound(), URL: download.GetUrl(), ExpiresAt: time.Unix(download.GetExpiresAt(), 0),
		}
	}
	return locations, nil
}

// blobBody classifies failures reported while reading the response body.
type blobBody struct{ io.ReadCloser }

func (b blobBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	return n, classifyError(err)
}
