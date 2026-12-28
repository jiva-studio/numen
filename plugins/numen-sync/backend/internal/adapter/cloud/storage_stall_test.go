package cloud

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	syncclient "github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
)

const (
	stallLimit = 10 * time.Second
	stallBody  = "the sealed bytes of a note"
)

// stallTimers holds the timers of the storage client. fire ends every transfer whose timer runs, and moved is closed once
// a transfer moved a byte.
type stallTimers struct {
	mu     sync.Mutex
	timers []*stallTimer
	moved  chan struct{}
	once   sync.Once
}

type stallTimer struct {
	owner    *stallTimers
	limit    time.Duration
	call     func()
	isActive bool
}

func (s *stallTimers) StartTimer(d time.Duration, call func()) syncclient.Timer {
	s.mu.Lock()
	defer s.mu.Unlock()
	timer := &stallTimer{owner: s, limit: d, call: call, isActive: true}
	s.timers = append(s.timers, timer)
	return timer
}

func (s *stallTimers) fire() time.Duration {
	s.mu.Lock()
	var due []*stallTimer
	for _, timer := range s.timers {
		if timer.isActive {
			timer.isActive = false
			due = append(due, timer)
		}
	}
	s.mu.Unlock()
	limit := time.Duration(0)
	for _, timer := range due {
		if limit == 0 || timer.limit < limit {
			limit = timer.limit
		}
		timer.call()
	}
	return limit
}

func (t *stallTimer) Reset(d time.Duration) bool {
	t.owner.mu.Lock()
	defer t.owner.mu.Unlock()
	wasActive := t.isActive
	t.limit, t.isActive = d, true
	t.owner.once.Do(func() { close(t.owner.moved) })
	return wasActive
}

func (t *stallTimer) Stop() bool {
	t.owner.mu.Lock()
	defer t.owner.mu.Unlock()
	wasActive := t.isActive
	t.isActive = false
	return wasActive
}

// stallingStorage is a storage on a real server that hangs in its first request after it sent the first sentBytes bytes of the
// body, or before the answer when sentBytes is negative, and answers every later request.
type stallingStorage struct {
	sentBytes int
	hung      chan struct{}
	mu        sync.Mutex
	ranges    []string
	bodies    []string
}

func (s *stallingStorage) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return
	}
	s.mu.Lock()
	s.ranges = append(s.ranges, r.Header.Get("Range"))
	s.bodies = append(s.bodies, string(body))
	isFirst := len(s.ranges) == 1
	s.mu.Unlock()
	if !isFirst {
		if r.Method == http.MethodGet {
			http.ServeContent(w, r, "", time.Time{}, strings.NewReader(stallBody))
		}
		return
	}
	if s.sentBytes >= 0 {
		w.Header().Set("Content-Length", fmt.Sprint(len(stallBody)))
		w.WriteHeader(http.StatusPartialContent)
		if _, err := io.WriteString(w, stallBody[:s.sentBytes]); err != nil {
			return
		}
		if err := http.NewResponseController(w).Flush(); err != nil {
			return
		}
	}
	close(s.hung)
	<-r.Context().Done()
}

type stallRig struct {
	api     *BlobAPI
	storage *stallingStorage
	timers  *stallTimers
	clock   *unitClock
	vault   []byte
	blob    []byte
	url     string
}

func newStallRig(t *testing.T, sentBytes int) stallRig {
	t.Helper()
	storage := &stallingStorage{sentBytes: sentBytes, hung: make(chan struct{})}
	server := httptest.NewServer(storage)
	t.Cleanup(server.Close)
	timers := &stallTimers{moved: make(chan struct{})}
	clock := &unitClock{now: time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)}
	rig := stallRig{storage: storage, timers: timers, clock: clock, vault: []byte{1}, blob: []byte{2}, url: server.URL + "/blob"}
	rig.api = NewBlobAPI(Config{
		Address: server.URL, HTTP: server.Client(), Storage: syncclient.NewBlobHTTPClientWithTimers(server.URL, stallLimit, timers),
		Token: func() string { return "session-token" }, Clock: clock, Jitter: unitJitter{},
	})
	rig.api.urls.keepURLs(rig.vault, []*syncv1.BlobDownload{{BlobId: rig.blob, Url: rig.url, Found: true, ExpiresAt: clock.now.Add(time.Hour).Unix()}}, clock.now)
	return rig
}

// stallStorageRequests is each kind of request to the storage; a new kind belongs here.
func stallStorageRequests() map[string]func(ctx context.Context, rig stallRig) ([]byte, error) {
	size := int64(len(stallBody))
	return map[string]func(ctx context.Context, rig stallRig) ([]byte, error){
		"download of a blob": func(ctx context.Context, rig stallRig) ([]byte, error) {
			return NewBlobs(rig.api).GetBlobPart(ctx, rig.vault, rig.blob, 0, size)
		},
		"download of a blob of a share": func(ctx context.Context, rig stallRig) ([]byte, error) {
			client := &stubShareClient{blobDownloads: []*syncv1.BlobDownload{{BlobId: rig.blob, Url: rig.url, Found: true}}}
			return NewShares(client, rig.api).GetShareBlob(ctx, []byte{3}, rig.blob, size)
		},
		"stream of a blob": func(ctx context.Context, rig stallRig) ([]byte, error) {
			stream, err := NewBlobs(rig.api).OpenBlob(ctx, rig.vault, rig.blob, 0)
			if err != nil {
				return nil, err
			}
			body, err := io.ReadAll(stream)
			return body, errors.Join(err, stream.Close())
		},
		"upload of a blob": func(ctx context.Context, rig stallRig) ([]byte, error) {
			reservation := transfer.BlobReservation{ID: rig.blob, URL: rig.url, Size: uint64(len(stallBody)), ExpiresAt: rig.clock.Now().Add(time.Hour)}
			return []byte(stallBody), rig.api.PutBlob(ctx, reservation, []byte(stallBody))
		},
		"upload of a part": func(ctx context.Context, rig stallRig) ([]byte, error) {
			uploader := NewUploader(rig.api, rig.clock.Now)
			uploader.urls["02/1"] = &syncv1.PartUpload{PartNumber: 1, Url: rig.url}
			up := transfer.Upload{Vault: rig.vault, Blob: rig.blob, PartSize: size, PartCount: 1}
			return []byte(stallBody), uploader.PutPart(ctx, up, 1, []byte(stallBody))
		},
	}
}

func TestStorage_EachRequestRecoversFromOneTryWithoutAnAnswer(t *testing.T) {
	t.Parallel()
	for name, request := range stallStorageRequests() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rig := newStallRig(t, -1)

			body, limit, err := runPastStall(t, rig, request)

			if err != nil || string(body) != stallBody {
				t.Fatalf("result = %q, %v, want the whole body", body, err)
			}
			if limit != stallLimit || !slices.Equal(rig.clock.waits, []time.Duration{time.Second}) {
				t.Errorf("the hung try ended after %v and the next came after %v, want %v and one pause of a second", limit, rig.clock.waits, stallLimit)
			}
			if len(rig.storage.ranges) != 2 || rig.storage.ranges[0] != rig.storage.ranges[1] || rig.storage.bodies[0] != rig.storage.bodies[1] {
				t.Errorf("requests with the ranges %q and the bodies %q, want the same request twice", rig.storage.ranges, rig.storage.bodies)
			}
		})
	}
}

func TestStorage_EachDownloadRecoversFromABodyThatStopsHalfway(t *testing.T) {
	t.Parallel()
	const half = len(stallBody) / 2
	for name, request := range stallStorageRequests() {
		if strings.HasPrefix(name, "upload") {
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rig := newStallRig(t, half)

			body, limit, err := runPastStall(t, rig, request)

			if err != nil || string(body) != stallBody {
				t.Fatalf("result = %q, %v, want the whole body", body, err)
			}
			if limit != stallLimit || len(rig.storage.ranges) != 2 {
				t.Errorf("the hung try ended after %v, requests = %q, want %v and two requests", limit, rig.storage.ranges, stallLimit)
			}
		})
	}
}

func TestStorage_AStreamGoesOnFromTheByteItReached(t *testing.T) {
	t.Parallel()
	rig := newStallRig(t, 5)
	stream, err := NewBlobs(rig.api).OpenBlob(t.Context(), rig.vault, rig.blob, 0)
	if err != nil {
		t.Fatal(err)
	}
	first := make([]byte, 5)
	if _, err := io.ReadFull(stream, first); err != nil {
		t.Fatal(err)
	}

	rig.timers.fire()
	rest, err := io.ReadAll(stream)

	if err := errors.Join(err, stream.Close()); err != nil || string(first)+string(rest) != stallBody {
		t.Errorf("stream = %q and %q, %v, want the whole body", first, rest, err)
	}
	if want := []string{"bytes=0-", "bytes=5-"}; !slices.Equal(rig.storage.ranges, want) {
		t.Errorf("ranges = %q, want %q", rig.storage.ranges, want)
	}
}

func runPastStall(t *testing.T, rig stallRig, request func(ctx context.Context, rig stallRig) ([]byte, error)) ([]byte, time.Duration, error) {
	t.Helper()
	type outcome struct {
		body []byte
		err  error
	}
	done := make(chan outcome, 1)
	go func() {
		body, err := request(t.Context(), rig)
		done <- outcome{body: body, err: err}
	}()
	<-rig.storage.hung
	if rig.storage.sentBytes > 0 {
		<-rig.timers.moved
	}
	limit := rig.timers.fire()
	result := <-done
	return result.body, limit, result.err
}

func TestStorage_SendsNoRequestAgainThatIsRefusedForGood(t *testing.T) {
	t.Parallel()
	for name, request := range stallStorageRequests() {
		for _, status := range []int{http.StatusForbidden, http.StatusNotFound} {
			t.Run(fmt.Sprintf("%s, %d", name, status), func(t *testing.T) {
				t.Parallel()
				rig, count := newAnswerRig(t, func(w http.ResponseWriter, _ int) { w.WriteHeader(status) })

				_, err := request(t.Context(), rig)

				if storageError, isStorage := errors.AsType[transfer.StorageError](err); !isStorage || storageError.Status != status {
					t.Errorf("error = %v, want the StorageError of status %d", err, status)
				}
				if got := count(); got != 1 || len(rig.clock.waits) != 0 {
					t.Errorf("requests = %d after waits %v, want one request and no wait", got, rig.clock.waits)
				}
			})
		}
	}
}

func TestStorage_WaitsAsLongAsTheStorageNamesUpToTenSeconds(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		named    string
		requests int
		waits    []time.Duration
	}{
		{name: "a wait of ten seconds", named: "10", requests: 2, waits: []time.Duration{10 * time.Second}},
		{name: "a longer wait", named: "11", requests: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rig, count := newAnswerRig(t, func(w http.ResponseWriter, number int) {
				if number == 1 {
					w.Header().Set("Retry-After", tc.named)
					w.WriteHeader(http.StatusServiceUnavailable)
				}
			})

			_, err := stallStorageRequests()["upload of a blob"](t.Context(), rig)

			if (err == nil) != (tc.requests == 2) || count() != tc.requests || !slices.Equal(rig.clock.waits, tc.waits) {
				t.Errorf("upload = %v after %d requests and waits %v, want %d requests and waits %v", err, count(), rig.clock.waits, tc.requests, tc.waits)
			}
		})
	}
}

func TestStorage_SendsNoDownloadAgainOnceItsURLExpires(t *testing.T) {
	t.Parallel()
	rig, count := newAnswerRig(t, func(w http.ResponseWriter, _ int) { w.WriteHeader(http.StatusServiceUnavailable) })
	location := transfer.BlobLocation{BlobID: rig.blob, IsFound: true, URL: rig.url, ExpiresAt: rig.clock.Now().Add(transfer.URLMargin + time.Second)}

	_, err := rig.api.GetBlobPart(t.Context(), location, 0, 4)

	if storageError, isStorage := errors.AsType[transfer.StorageError](err); !isStorage || storageError.Status != http.StatusServiceUnavailable || count() != 1 {
		t.Errorf("GetBlobPart = %v after %d requests, want the 503 after one", err, count())
	}
}

func TestStorage_SendsNoRequestForBytesThatAreNoPartOfABlob(t *testing.T) {
	t.Parallel()
	rig, count := newAnswerRig(t, func(w http.ResponseWriter, _ int) { w.WriteHeader(http.StatusOK) })

	_, err := NewBlobs(rig.api).GetBlobPart(t.Context(), rig.vault, rig.blob, 0, 0)

	if !errors.Is(err, syncclient.ErrPartRange) || count() != 0 || len(rig.clock.waits) != 0 {
		t.Errorf("GetBlobPart of no bytes = %v after %d requests and waits %v, want ErrPartRange at once", err, count(), rig.clock.waits)
	}
}

func newAnswerRig(t *testing.T, answer func(w http.ResponseWriter, number int)) (stallRig, func() int) {
	t.Helper()
	var mu sync.Mutex
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			return
		}
		mu.Lock()
		requests++
		number := requests
		mu.Unlock()
		answer(w, number)
	}))
	t.Cleanup(server.Close)
	rig := newStallRig(t, -1)
	rig.url = server.URL + "/blob"
	rig.api.urls.keepURLs(rig.vault, []*syncv1.BlobDownload{{BlobId: rig.blob, Url: rig.url, Found: true, ExpiresAt: rig.clock.now.Add(time.Hour).Unix()}}, rig.clock.now)
	return rig, func() int {
		mu.Lock()
		defer mu.Unlock()
		return requests
	}
}
