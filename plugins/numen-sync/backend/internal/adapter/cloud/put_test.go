package cloud_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
)

// bucket is a stand-in for the S3 storage behind the presigned URLs: it answers each PUT with the next status of its
// list and 200 once the list is used up.
type bucket struct {
	t        *testing.T
	mu       sync.Mutex
	statuses []int
	puts     int
}

func (b *bucket) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if _, err := io.Copy(io.Discard, r.Body); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	b.mu.Lock()
	b.puts++
	status := http.StatusOK
	if len(b.statuses) > 0 {
		status, b.statuses = b.statuses[0], b.statuses[1:]
	}
	b.mu.Unlock()
	w.WriteHeader(status)
	if status != http.StatusOK {
		if _, err := io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><Error><Code>`+http.StatusText(status)+`</Code><Message>the bucket of the test</Message></Error>`); err != nil {
			b.t.Error(err)
		}
	}
}

func (b *bucket) countPuts() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.puts
}

// stepClock moves its time by each wait at once and keeps the waits.
type stepClock struct {
	mu    sync.Mutex
	now   time.Time
	waits []time.Duration
}

func (c *stepClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *stepClock) Wait(ctx context.Context, d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	c.waits = append(c.waits, d)
	return ctx.Err()
}

// storageCloud is a cloud over a storage that answers with the statuses of a test: the cloud, the storage, the clock
// that records the waits and the address of the blob.
type storageCloud struct {
	cloud   *stacktest.Cloud
	storage *bucket
	clock   *stepClock
	url     string
}

func newStorageCloud(t *testing.T, statuses ...int) storageCloud {
	t.Helper()
	storage := &bucket{t: t, statuses: statuses}
	server := httptest.NewServer(storage)
	t.Cleanup(server.Close)
	clock := &stepClock{now: stacktest.GetStart()}
	c := stacktest.NewCloudFor(cloud.Config{Address: server.URL, SignInAddress: server.URL, StorageTimeout: time.Minute, Now: clock.Now, Clock: clock, Jitter: stacktest.NewJitter(1)})
	return storageCloud{cloud: c, storage: storage, clock: clock, url: server.URL + "/blob"}
}

func TestCloud_SendsTheBodyAgainToTheSameURLAfterAFaultOfTheStorage(t *testing.T) {
	world := newStorageCloud(t, http.StatusServiceUnavailable)
	c, storage, clock, url := world.cloud, world.storage, world.clock, world.url
	reservation := transfer.BlobReservation{ID: []byte("blob"), URL: url, Size: 4, ExpiresAt: clock.Now().Add(time.Hour)}

	err := c.PutBlob(t.Context(), reservation, []byte("milk"))

	if err != nil {
		t.Fatalf("PutBlob: %v, want the second attempt to succeed", err)
	}
	if storage.countPuts() != 2 || len(clock.waits) != 1 || clock.waits[0] != time.Second {
		t.Errorf("puts = %d after waits %v, want 2 puts after one wait of a second", storage.countPuts(), clock.waits)
	}
}

func TestCloud_StopsAfterThreeRetriesWithWaitsThatDouble(t *testing.T) {
	world := newStorageCloud(t, http.StatusInternalServerError, http.StatusTooManyRequests, http.StatusRequestTimeout, http.StatusBadGateway)
	c, storage, clock, url := world.cloud, world.storage, world.clock, world.url
	reservation := transfer.BlobReservation{ID: []byte("blob"), URL: url, Size: 4, ExpiresAt: clock.Now().Add(time.Hour)}

	err := c.PutBlob(t.Context(), reservation, []byte("milk"))

	storageError, isStorage := errors.AsType[transfer.StorageError](err)
	if !isStorage || storageError.Status != http.StatusBadGateway {
		t.Fatalf("error = %v, want the StorageError of the last answer", err)
	}
	want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}
	if storage.countPuts() != 4 || len(clock.waits) != len(want) || clock.waits[0] != want[0] || clock.waits[1] != want[1] || clock.waits[2] != want[2] {
		t.Errorf("puts = %d after waits %v, want 4 puts after waits %v", storage.countPuts(), clock.waits, want)
	}
}

func TestCloud_SendsABodyTheStorageRejectsOnlyOnce(t *testing.T) {
	world := newStorageCloud(t, http.StatusBadRequest)
	c, storage, clock, url := world.cloud, world.storage, world.clock, world.url
	reservation := transfer.BlobReservation{ID: []byte("blob"), URL: url, Size: 4, ExpiresAt: clock.Now().Add(time.Hour)}

	err := c.PutBlob(t.Context(), reservation, []byte("milk"))

	if !transfer.IsRejectedByStorage(err) {
		t.Fatalf("error = %v, want a rejection of the storage", err)
	}
	if storageError, _ := errors.AsType[transfer.StorageError](err); storageError.Code != "Bad Request" {
		t.Errorf("code = %q, want the code of the error document", storageError.Code)
	}
	if storage.countPuts() != 1 || len(clock.waits) != 0 {
		t.Errorf("puts = %d after waits %v, want one put and no wait", storage.countPuts(), clock.waits)
	}
}

func TestCloud_StopsRetryingWhenTheURLExpiresBeforeTheNextAttempt(t *testing.T) {
	world := newStorageCloud(t, http.StatusServiceUnavailable)
	c, storage, clock, url := world.cloud, world.storage, world.clock, world.url
	reservation := transfer.BlobReservation{ID: []byte("blob"), URL: url, Size: 4, ExpiresAt: clock.Now().Add(transfer.URLMargin)}

	err := c.PutBlob(t.Context(), reservation, []byte("milk"))

	if storageError, isStorage := errors.AsType[transfer.StorageError](err); !isStorage || storageError.Status != http.StatusServiceUnavailable {
		t.Fatalf("error = %v, want the 503 of the storage", err)
	}
	if storage.countPuts() != 1 {
		t.Errorf("puts = %d, want one: the URL is no longer usable for a second", storage.countPuts())
	}
}

func TestCloud_SendsABodyToAnAddressTheStorageClientRefusesOnlyOnce(t *testing.T) {
	world := newStorageCloud(t)
	reservation := transfer.BlobReservation{ID: []byte("blob"), URL: "http://203.0.113.9/blob", Size: 4, ExpiresAt: world.clock.Now().Add(time.Hour)}

	err := world.cloud.PutBlob(t.Context(), reservation, []byte("milk"))

	if err == nil {
		t.Fatal("PutBlob to an address that is not https succeeded")
	}
	if len(world.clock.waits) != 0 {
		t.Errorf("waits = %v, want none: the same address is refused again", world.clock.waits)
	}
}

func TestCloud_SendsABodyToAStorageWithAnUnsignedCertificateOnlyOnce(t *testing.T) {
	storage := &bucket{t: t, statuses: nil}
	server := httptest.NewTLSServer(storage)
	t.Cleanup(server.Close)
	world := newStorageCloud(t)
	reservation := transfer.BlobReservation{ID: []byte("blob"), URL: server.URL + "/blob", Size: 4, ExpiresAt: world.clock.Now().Add(time.Hour)}

	err := world.cloud.PutBlob(t.Context(), reservation, []byte("milk"))

	if err == nil {
		t.Fatal("PutBlob over a certificate no authority signed succeeded")
	}
	if len(world.clock.waits) != 0 {
		t.Errorf("waits = %v, want none: the same certificate is refused again", world.clock.waits)
	}
}
