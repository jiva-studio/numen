package cloud

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/jiva-studio/numen/libs/shared/netaddr/retry"
	syncclient "github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

const (
	storageTries        = 4
	firstStoragePause   = time.Second
	longestStoragePause = 4 * time.Second
)

// storageSender sends one request to the object storage and sends it again after a transient failure while the
// presigned URL, which expires at expiresAt, is usable. A zero expiresAt never expires. It returns the classified error of
// the last try. The sender alone has the HTTP client of the storage, so every upload and download goes through it. A
// request must be safe to repeat.
type storageSender func(ctx context.Context, expiresAt time.Time, request func(client *http.Client) error) error

func newStorageSender(client *http.Client, clock ports.Clock, jitter ports.Jitter) storageSender {
	loop := retry.Loop{Tries: storageTries, First: firstStoragePause, Longest: longestStoragePause, Clock: clock, Jitter: jitter}
	return func(ctx context.Context, expiresAt time.Time, request func(client *http.Client) error) error {
		return loop.Do(ctx, getUsableEnd(expiresAt), readStorageFailure, func() error { return classifyError(request(client)) })
	}
}

func getUsableEnd(expiresAt time.Time) time.Time {
	if expiresAt.IsZero() {
		return expiresAt
	}
	return expiresAt.Add(-transfer.URLMargin)
}

func readStorageFailure(err error) (named time.Duration, isTransient bool) {
	if storageError, isStorage := errors.AsType[transfer.StorageError](err); isStorage {
		return storageError.RetryAfter, storageError.IsTransient() && storageError.RetryAfter <= longestBusyWait
	}
	return 0, !isRefusedForGood(err)
}

func isRefusedForGood(err error) bool {
	return errors.Is(err, syncclient.ErrBlobAddress) || errors.Is(err, syncclient.ErrPartRange) || errors.As(err, new(*tls.CertificateVerificationError))
}

// storageStream reads a blob from one byte on. A read that fails before it gave a byte is a request of the sender: it
// opens the body again from the byte the stream reached.
type storageStream struct {
	send  func(request func(client *http.Client) error) error
	open  func(client *http.Client, from int64) (io.ReadCloser, error)
	body  io.ReadCloser
	from  int64
	isEnd bool
}

func (s *storageStream) openBody(client *http.Client) error {
	if s.body != nil {
		return nil
	}
	body, err := s.open(client, s.from)
	if err != nil {
		return err
	}
	s.body = body
	return nil
}

// Read reads the next bytes of the blob.
func (s *storageStream) Read(p []byte) (int, error) {
	if s.isEnd {
		return 0, io.EOF
	}
	count := 0
	err := s.send(func(client *http.Client) error {
		if err := s.openBody(client); err != nil {
			return err
		}
		var err error
		count, err = s.body.Read(p)
		s.from += int64(count)
		if err == nil {
			return nil
		}
		if errors.Is(err, io.EOF) {
			s.isEnd = true
			return nil
		}
		err = errors.Join(err, s.Close())
		if count > 0 {
			return nil
		}
		return err
	})
	if err == nil && s.isEnd {
		return count, io.EOF
	}
	return count, err
}

// Close ends the request the stream reads from.
func (s *storageStream) Close() error {
	if s.body == nil {
		return nil
	}
	err := s.body.Close()
	s.body = nil
	return err
}

func readExpiry(unixSeconds int64) time.Time {
	if unixSeconds == 0 {
		return time.Time{}
	}
	return time.Unix(unixSeconds, 0)
}
