package cloud

import (
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

const (
	putRetries    = 3
	firstPutRetry = time.Second
)

func (c *BlobAPI) putWithRetries(ctx context.Context, expiresAt time.Time, put func() error) error {
	limit := firstPutRetry
	for attempt := 0; ; attempt++ {
		err := put()
		if err == nil || attempt == putRetries || !isTransient(ctx, err) {
			return err
		}
		pause := limit/2 + c.jitter.Pick(limit-limit/2)
		if !transfer.IsURLUsable(expiresAt, c.clock.Now().Add(pause)) {
			return err
		}
		if waitErr := c.clock.Wait(ctx, pause); waitErr != nil {
			return errors.Join(err, waitErr)
		}
		limit *= 2
	}
}

func isTransient(ctx context.Context, err error) bool {
	if ctx.Err() != nil {
		return false
	}
	if storageError, isStorage := errors.AsType[transfer.StorageError](err); isStorage {
		return storageError.IsTransient()
	}
	return true
}

func readExpiry(unixSeconds int64) time.Time {
	if unixSeconds == 0 {
		return time.Time{}
	}
	return time.Unix(unixSeconds, 0)
}
