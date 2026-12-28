package cloud

import (
	"bytes"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/wiretest"
)

// storageBodySize is the size of each body serveBlobURLs serves for a blob id of 16 bytes: the path of the blob.
const storageBodySize = int64(len("/storage/") + 32)

func serveBlobURLs(t *testing.T, stub *blobStub, base *string, calls *atomic.Int32) {
	t.Helper()
	stub.onGetBlobUrls = func(w http.ResponseWriter, req *syncv1.GetBlobUrlsRequest) {
		calls.Add(1)
		downloads := make([]*syncv1.BlobDownload, 0, len(req.GetBlobIds()))
		for _, blob := range req.GetBlobIds() {
			downloads = append(downloads, &syncv1.BlobDownload{
				BlobId: blob, Url: fmt.Sprintf("%s/storage/%x", *base, blob), Found: true, ExpiresAt: time.Date(2026, 1, 10, 13, 0, 0, 0, time.UTC).Unix(),
			})
		}
		raw, err := wiretest.EncodeMessage(&syncv1.GetBlobUrlsResponse{Downloads: downloads})
		writeProtoBytes(t, w, raw, err)
	}
	stub.onStorage = func(w http.ResponseWriter, r *http.Request) {
		if _, err := w.Write([]byte(r.URL.Path)); err != nil {
			t.Errorf("write blob: %v", err)
		}
	}
}

func TestBlobs_LocateBlobsAsksForTheAddressesOfAPageInOneCall(t *testing.T) {
	t.Parallel()
	vault := []byte{1, 2, 3, 4}
	var calls atomic.Int32
	var base string
	stub := &blobStub{}
	serveBlobURLs(t, stub, &base, &calls)
	rig := newUploaderTestRig(t, stub, nil)
	base = rig.url
	blobs := make([][]byte, 30)
	for i := range blobs {
		blobs[i] = bytes.Repeat([]byte{byte(i + 1)}, 16)
	}

	rig.blobs.LocateBlobs(t.Context(), vault, blobs)
	for _, blob := range blobs {
		body, err := rig.blobs.GetBlobPart(t.Context(), vault, blob, 0, storageBodySize)
		if err != nil || string(body) != fmt.Sprintf("/storage/%x", blob) {
			t.Fatalf("GetBlobPart(%x) = %q, %v, want the body of its address", blob, body, err)
		}
	}

	if got := calls.Load(); got != 1 {
		t.Errorf("30 blobs of a page asked the server for their addresses %d times, want 1", got)
	}
}

func TestBlobs_AsksAgainForAnAddressThatExpired(t *testing.T) {
	t.Parallel()
	vault, blob := []byte{1, 2, 3, 4}, bytes.Repeat([]byte{7}, 16)
	var calls atomic.Int32
	var base string
	stub := &blobStub{}
	serveBlobURLs(t, stub, &base, &calls)
	rig := newUploaderTestRig(t, stub, nil)
	base = rig.url

	rig.blobs.LocateBlobs(t.Context(), vault, [][]byte{blob})
	rig.clock.advance(2 * time.Hour)
	if _, err := rig.blobs.GetBlobPart(t.Context(), vault, blob, 0, storageBodySize); err != nil {
		t.Fatal(err)
	}

	if got := calls.Load(); got != 2 {
		t.Errorf("an expired address was asked for %d times in all, want 2", got)
	}
}

func TestBlobAPI_WaitsAsLongAsABusyServerAsksAndCallsAgain(t *testing.T) {
	t.Parallel()
	vault, blob := []byte{1, 2, 3, 4}, bytes.Repeat([]byte{7}, 16)
	var calls atomic.Int32
	var base string
	stub := &blobStub{}
	serveBlobURLs(t, stub, &base, &calls)
	answer := stub.onGetBlobUrls
	var busy atomic.Int32
	stub.onGetBlobUrls = func(w http.ResponseWriter, req *syncv1.GetBlobUrlsRequest) {
		if busy.Add(1) <= 2 {
			w.Header().Set(accountprotocol.HeaderRetryAfter, "5")
			http.Error(w, "too many requests at once", http.StatusServiceUnavailable)
			return
		}
		answer(w, req)
	}
	rig := newUploaderTestRig(t, stub, nil)
	base = rig.url

	downloads, err := rig.api.GetBlobUrls(t.Context(), vault, [][]byte{blob})

	if err != nil || len(downloads) != 1 {
		t.Fatalf("GetBlobUrls of a server busy twice = %v, %v, want the address", downloads, err)
	}
	rig.clock.mu.Lock()
	defer rig.clock.mu.Unlock()
	if len(rig.clock.waits) != 2 || rig.clock.waits[0] != 5*time.Second || rig.clock.waits[1] != 5*time.Second {
		t.Errorf("waits = %v, want two waits of the 5 seconds the server asked for", rig.clock.waits)
	}
}
