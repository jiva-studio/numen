package cloud

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
)

// keptURLLimit is how many download addresses the blobs keep; past it they keep only those not expired.
const keptURLLimit = 4 * syncprotocol.MaxBlobURLs

// blobURLs keeps the download addresses of blobs by vault and blob, so that reading a blob asks the server only for
// one it has not located yet or whose address expired.
type blobURLs struct {
	mu   sync.Mutex
	urls map[string]transfer.BlobLocation
}

func newBlobURLs() *blobURLs {
	return &blobURLs{mu: sync.Mutex{}, urls: map[string]transfer.BlobLocation{}}
}

func getURLKey(vault, blob []byte) string { return fmt.Sprintf("%x/%x", vault, blob) }

func (u *blobURLs) getLocation(vault, blob []byte, now time.Time) (transfer.BlobLocation, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	found, isKept := u.urls[getURLKey(vault, blob)]
	if !isKept || !transfer.IsURLUsable(found.ExpiresAt, now) {
		return transfer.BlobLocation{}, false
	}
	return found, true
}

func (u *blobURLs) keepURLs(vault []byte, downloads []*syncv1.BlobDownload, now time.Time) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if len(u.urls)+len(downloads) > keptURLLimit {
		for key, kept := range u.urls {
			if !transfer.IsURLUsable(kept.ExpiresAt, now) {
				delete(u.urls, key)
			}
		}
	}
	for _, download := range downloads {
		if download.GetFound() && len(u.urls) < keptURLLimit {
			u.urls[getURLKey(vault, download.GetBlobId())] = convertDownload(download)
		}
	}
}

func convertDownload(download *syncv1.BlobDownload) transfer.BlobLocation {
	return transfer.BlobLocation{
		BlobID: download.GetBlobId(), IsFound: download.GetFound(), URL: download.GetUrl(), ExpiresAt: readExpiry(download.GetExpiresAt()),
	}
}

// LocateBlobs asks the server for the download addresses of the blobs, up to syncprotocol.MaxBlobURLs in one call, and
// keeps them for the reads that follow. A batch the server refuses for a blob it no longer has is asked again without
// that blob; any other failure leaves the blobs of the batch to be located when they are read.
func (b *Blobs) LocateBlobs(ctx context.Context, vault []byte, blobs [][]byte) {
	now := b.blobs.getNow()
	missing := slices.DeleteFunc(slices.Clone(blobs), func(blob []byte) bool {
		_, isKept := b.blobs.urls.getLocation(vault, blob, now)
		return isKept
	})
	for batch := range slices.Chunk(missing, syncprotocol.MaxBlobURLs) {
		downloads, err := b.blobs.GetBlobUrls(ctx, vault, batch)
		if gone, isGone := errors.AsType[syncprotocol.BlobMissingError](err); isGone {
			downloads, err = b.blobs.GetBlobUrls(ctx, vault, slices.DeleteFunc(slices.Clone(batch), func(blob []byte) bool {
				return slices.ContainsFunc(gone.IDs, func(id []byte) bool { return bytes.Equal(id, blob) })
			}))
		}
		if err == nil {
			b.blobs.urls.keepURLs(vault, downloads, b.blobs.getNow())
		}
	}
}

// GetBlobPart downloads the size bytes of a blob from the byte from, the whole blob when it is asked for its size from 0.
func (b *Blobs) GetBlobPart(ctx context.Context, vault, blob []byte, from, size int64) ([]byte, error) {
	location, err := b.locateBlob(ctx, vault, blob)
	if err != nil {
		return nil, err
	}
	return b.blobs.GetBlobPart(ctx, location, from, size)
}

func (c *BlobAPI) getNow() time.Time {
	if c.clock == nil {
		return time.Time{}
	}
	return c.clock.Now()
}
