package cloud

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/wiretest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
)

func writeNoVault(t *testing.T, w http.ResponseWriter) {
	t.Helper()
	writeConnectError(t, w, http.StatusNotFound, "not_found", "no such vault")
}

func TestNewBlobAPI_SendsTheBodiesOverTheClientTheConfigNames(t *testing.T) {
	t.Parallel()
	shortCalls, storage := &http.Client{}, &http.Client{}
	for _, tc := range []struct {
		name    string
		cfg     Config
		isShort bool
		isOwn   bool
	}{
		{name: "no storage client and no timeout", cfg: Config{HTTP: shortCalls}, isShort: true},
		{name: "no storage client and a timeout of one nanosecond", cfg: Config{HTTP: shortCalls, StorageTimeout: time.Nanosecond}},
		{name: "a storage client and a timeout", cfg: Config{HTTP: shortCalls, Storage: storage, StorageTimeout: time.Second}, isOwn: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tc.cfg.Address = "http://127.0.0.1:1"

			var got *http.Client
			if err := NewBlobAPI(tc.cfg).send(t.Context(), time.Time{}, func(client *http.Client) error { got = client; return nil }); err != nil {
				t.Fatal(err)
			}

			if (got == shortCalls) != tc.isShort || (got == storage) != tc.isOwn || got == nil {
				t.Errorf("storage client = %p, want the client of short calls %v, the storage client %v", got, tc.isShort, tc.isOwn)
			}
		})
	}
}

func TestBlobAPI_ReturnsTheErrorOfARejectedReservation(t *testing.T) {
	t.Parallel()
	stub := &blobStub{}
	stub.onReserveBlobs = func(w http.ResponseWriter, _ *syncv1.ReserveBlobsRequest) { writeNoVault(t, w) }
	rig := newUploaderTestRig(t, stub, nil)

	reserved, err := rig.api.ReserveBlobs(t.Context(), []byte{1}, []uint64{10})
	if !errors.Is(err, vaultlink.ErrNoVault) || reserved != nil {
		t.Errorf("ReserveBlobs = %v, %v, want no reservations and ErrNoVault", reserved, err)
	}
	if _, err := rig.uploader.Start(t.Context(), []byte{1}, 10); !errors.Is(err, vaultlink.ErrNoVault) {
		t.Errorf("Start = %v, want ErrNoVault", err)
	}
}

func TestBlobAPI_ReturnsTheStorageErrorOfADownload(t *testing.T) {
	t.Parallel()
	stub := &blobStub{onStorage: func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }}
	rig := newUploaderTestRig(t, stub, nil)

	_, err := rig.api.GetBlobPart(t.Context(), transfer.BlobLocation{URL: rig.url + "/storage/blob"}, 0, 4)

	if storage, isStorage := errors.AsType[transfer.StorageError](err); !isStorage || storage.Status != http.StatusForbidden {
		t.Errorf("GetBlobPart = %v, want the StorageError of status 403", err)
	}
}

func newPartsRig(t *testing.T) (uploaderRig, *blobStub, *[][]uint32) {
	t.Helper()
	var requested [][]uint32
	stub := &blobStub{}
	rig := newUploaderTestRig(t, stub, nil)
	stub.onGetPartUrls = func(w http.ResponseWriter, req *syncv1.GetPartUrlsRequest) {
		requested = append(requested, slices.Clone(req.GetPartNumbers()))
		uploads := make([]*syncv1.PartUpload, 0, len(req.GetPartNumbers()))
		for _, number := range req.GetPartNumbers() {
			uploads = append(uploads, &syncv1.PartUpload{PartNumber: number, Url: rig.url + "/storage/part"})
		}
		raw, err := wiretest.EncodeMessage(&syncv1.GetPartUrlsResponse{Uploads: uploads})
		writeProtoBytes(t, w, raw, err)
	}
	return rig, stub, &requested
}

func TestUploader_AsksForTheAddressesOfFiftyPartsAtOnce(t *testing.T) {
	t.Parallel()
	rig, _, requested := newPartsRig(t)
	up := transfer.Upload{Vault: []byte{1}, Blob: []byte{2}, PartSize: 4, PartCount: 120}

	if err := rig.uploader.PutPart(t.Context(), up, 1, []byte("part")); err != nil {
		t.Fatal(err)
	}
	if err := rig.uploader.PutPart(t.Context(), up, 50, []byte("part")); err != nil {
		t.Fatal(err)
	}
	if err := rig.uploader.PutPart(t.Context(), up, 51, []byte("part")); err != nil {
		t.Fatal(err)
	}

	if len(*requested) != 2 || len((*requested)[0]) != 50 || (*requested)[1][0] != 51 || len((*requested)[1]) != 50 {
		t.Errorf("requested part numbers = %v, want 1 to 50, then 51 to 100", *requested)
	}
}

func TestUploader_RejectsAPartNumberOutsideTheBlob(t *testing.T) {
	t.Parallel()
	rig, _, requested := newPartsRig(t)
	up := transfer.Upload{Vault: []byte{1}, Blob: []byte{2}, PartSize: 4, PartCount: 120}

	err := rig.uploader.PutPart(t.Context(), up, 0, []byte("part"))

	if err == nil || !strings.Contains(err.Error(), "part 0 of 120 is not a part number of a blob") {
		t.Errorf("PutPart of part 0 = %v, want the error of the part number", err)
	}
	if len(*requested) != 0 {
		t.Errorf("requested part numbers = %v, want none", *requested)
	}
}

func TestUploader_ReturnsTheErrorOfRejectedPartAddresses(t *testing.T) {
	t.Parallel()
	rig, stub, _ := newPartsRig(t)
	stub.onGetPartUrls = func(w http.ResponseWriter, _ *syncv1.GetPartUrlsRequest) { writeNoVault(t, w) }
	up := transfer.Upload{Vault: []byte{1}, Blob: []byte{2}, PartSize: 4, PartCount: 120}

	err := rig.uploader.PutPart(t.Context(), up, 3, []byte("part"))

	if !errors.Is(err, vaultlink.ErrNoVault) {
		t.Errorf("PutPart = %v, want ErrNoVault", err)
	}
}

func TestUploader_ReturnsAPartTheServerGaveNoAddressFor(t *testing.T) {
	t.Parallel()
	rig, stub, _ := newPartsRig(t)
	stub.onGetPartUrls = func(w http.ResponseWriter, _ *syncv1.GetPartUrlsRequest) {
		raw, err := wiretest.EncodeMessage(&syncv1.GetPartUrlsResponse{Uploads: []*syncv1.PartUpload{{PartNumber: 4, Url: rig.url + "/storage/part"}}})
		writeProtoBytes(t, w, raw, err)
	}
	up := transfer.Upload{Vault: []byte{1}, Blob: []byte{2}, PartSize: 4, PartCount: 120}

	err := rig.uploader.PutPart(t.Context(), up, 3, []byte("part"))

	if err == nil || !strings.Contains(err.Error(), "the server gave no URL for part 3") {
		t.Errorf("PutPart = %v, want the part with no address named", err)
	}
}

func TestUploader_ReadsAnAbortInAMissingVaultAsAMissingUpload(t *testing.T) {
	t.Parallel()
	stub := &blobStub{}
	stub.onAbortMulti = func(w http.ResponseWriter, _ *syncv1.AbortMultipartBlobRequest) { writeNoVault(t, w) }
	rig := newUploaderTestRig(t, stub, nil)

	err := rig.uploader.Abort(t.Context(), transfer.Upload{Vault: []byte{1}, Blob: []byte{2}, PartSize: 4, PartCount: 3})

	if !errors.Is(err, transfer.ErrUploadGone) {
		t.Errorf("Abort = %v, want ErrUploadGone", err)
	}
}

func TestBlobs_ReturnsTheErrorOfARejectedBlobAddress(t *testing.T) {
	t.Parallel()
	stub := &blobStub{}
	stub.onGetBlobUrls = func(w http.ResponseWriter, _ *syncv1.GetBlobUrlsRequest) { writeNoVault(t, w) }
	rig := newUploaderTestRig(t, stub, nil)

	_, err := rig.blobs.GetBlobPart(t.Context(), []byte{1}, []byte{2}, 0, 4)

	if !errors.Is(err, vaultlink.ErrNoVault) {
		t.Errorf("GetBlobPart = %v, want ErrNoVault", err)
	}
}

func TestBlobs_AsksForTheAddressOfABlobOnceForTwoReads(t *testing.T) {
	t.Parallel()
	vault, blob := []byte{1, 2, 3, 4}, bytes.Repeat([]byte{7}, 16)
	var calls atomic.Int32
	var base string
	stub := &blobStub{}
	serveBlobURLs(t, stub, &base, &calls)
	rig := newUploaderTestRig(t, stub, nil)
	base = rig.url

	for range 2 {
		if _, err := rig.blobs.GetBlobPart(t.Context(), vault, blob, 0, storageBodySize); err != nil {
			t.Fatal(err)
		}
	}

	if got := calls.Load(); got != 1 {
		t.Errorf("asks for the address = %d, want 1", got)
	}
}

func TestBlobs_LocatesOnlyTheBlobsWithoutAStoredAddress(t *testing.T) {
	t.Parallel()
	vault := []byte{1, 2, 3, 4}
	first, second := bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{2}, 16)
	var calls atomic.Int32
	var base string
	stub := &blobStub{}
	serveBlobURLs(t, stub, &base, &calls)
	answer := stub.onGetBlobUrls
	var requested [][][]byte
	stub.onGetBlobUrls = func(w http.ResponseWriter, req *syncv1.GetBlobUrlsRequest) {
		requested = append(requested, req.GetBlobIds())
		answer(w, req)
	}
	rig := newUploaderTestRig(t, stub, nil)
	base = rig.url

	rig.blobs.LocateBlobs(t.Context(), vault, [][]byte{first})
	rig.blobs.LocateBlobs(t.Context(), vault, [][]byte{first, second})

	if len(requested) != 2 || len(requested[1]) != 1 || !bytes.Equal(requested[1][0], second) {
		t.Errorf("requested blobs = %x, want the first, then only the second", requested)
	}
}

func TestBlobs_LocatesTheOtherBlobsOfABatchWithALostBlob(t *testing.T) {
	t.Parallel()
	vault := []byte{1, 2, 3, 4}
	lost, stored := bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{2}, 16)
	var calls atomic.Int32
	var base string
	stub := &blobStub{}
	serveBlobURLs(t, stub, &base, &calls)
	answer := stub.onGetBlobUrls
	missing, err := wiretest.EncodeMessage(&syncv1.BlobMissing{BlobIds: [][]byte{lost}})
	if err != nil {
		t.Fatal(err)
	}
	stub.onGetBlobUrls = func(w http.ResponseWriter, req *syncv1.GetBlobUrlsRequest) {
		if slices.ContainsFunc(req.GetBlobIds(), func(id []byte) bool { return bytes.Equal(id, lost) }) {
			calls.Add(1)
			writeConnectError(t, w, http.StatusNotFound, "not_found", "blobs missing", connectErrorDetail{
				Type: "numen.sync.v1.BlobMissing", Value: base64.RawStdEncoding.EncodeToString(missing),
			})
			return
		}
		answer(w, req)
	}
	rig := newUploaderTestRig(t, stub, nil)
	base = rig.url

	rig.blobs.LocateBlobs(t.Context(), vault, [][]byte{lost, stored})
	body, err := rig.blobs.GetBlobPart(t.Context(), vault, stored, 0, storageBodySize)

	if err != nil || string(body) != fmt.Sprintf("/storage/%x", stored) {
		t.Fatalf("GetBlobPart = %q, %v, want the body of the located blob", body, err)
	}
	if got := calls.Load(); got != 2 {
		t.Errorf("asks for addresses = %d, want 2: the batch and the batch without the lost blob", got)
	}
}

func TestBlobs_ReadsABlobWithoutAClock(t *testing.T) {
	t.Parallel()
	vault, blob := []byte{1, 2, 3, 4}, bytes.Repeat([]byte{7}, 16)
	var calls atomic.Int32
	var base string
	stub := &blobStub{}
	serveBlobURLs(t, stub, &base, &calls)
	rig := newUploaderTestRig(t, stub, nil)
	base = rig.url
	blobs := NewBlobs(NewBlobAPI(Config{Address: rig.url, HTTP: &http.Client{}, Token: func() string { return "session-token" }}))

	body, err := blobs.GetBlobPart(t.Context(), vault, blob, 0, storageBodySize)

	if err != nil || string(body) != fmt.Sprintf("/storage/%x", blob) {
		t.Errorf("GetBlobPart = %q, %v, want the body of its address", body, err)
	}
}

func newDownloads(found bool, ids ...byte) []*syncv1.BlobDownload {
	downloads := make([]*syncv1.BlobDownload, len(ids))
	for i, id := range ids {
		downloads[i] = &syncv1.BlobDownload{BlobId: []byte{id}, Url: fmt.Sprintf("https://bucket.example/%d", id), Found: found}
	}
	return downloads
}

func newDownloadRange(from, count int, expiresAt int64) []*syncv1.BlobDownload {
	downloads := make([]*syncv1.BlobDownload, count)
	for i := range downloads {
		id := []byte(fmt.Sprintf("blob-%d", from+i))
		downloads[i] = &syncv1.BlobDownload{BlobId: id, Url: "https://bucket.example/" + string(id), Found: true, ExpiresAt: expiresAt}
	}
	return downloads
}

func TestBlobURLs_KeepsFourHundredAddressesAndNoMore(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)
	urls, vault := newBlobURLs(), []byte{1}

	urls.keepURLs(vault, newDownloadRange(0, 399, 0), now)
	urls.keepURLs(vault, newDownloadRange(399, 2, 0), now)

	if _, isStored := urls.getLocation(vault, []byte("blob-399"), now); !isStored {
		t.Error("the address 400 is not stored, want it stored")
	}
	if _, isStored := urls.getLocation(vault, []byte("blob-400"), now); isStored {
		t.Error("the address 401 is stored, want it dropped past the limit of 400")
	}
}

func TestBlobURLs_KeepsNoAddressOfABlobTheServerDidNotFind(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)
	urls, vault := newBlobURLs(), []byte{1}

	urls.keepURLs(vault, newDownloads(false, 7), now)

	if location, isStored := urls.getLocation(vault, []byte{7}, now); isStored {
		t.Errorf("address %q of a blob the server did not find is stored, want none", location.URL)
	}
}

func TestBlobURLs_DropsTheExpiredAddressesOnlyPastTheLimit(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)
	urls, vault := newBlobURLs(), []byte{1}
	urls.keepURLs(vault, newDownloadRange(0, 399, now.Add(time.Minute).Unix()), now)
	later := now.Add(time.Hour)

	urls.keepURLs(vault, newDownloadRange(399, 1, 0), later)
	if len(urls.urls) != 400 {
		t.Fatalf("stored addresses at the limit = %d, want 400 with the expired ones", len(urls.urls))
	}
	urls.keepURLs(vault, newDownloadRange(400, 1, 0), later)

	if len(urls.urls) != 2 {
		t.Errorf("stored addresses past the limit = %d, want the 2 that did not expire", len(urls.urls))
	}
	if _, isStored := urls.getLocation(vault, []byte("blob-400"), later); !isStored {
		t.Error("the new address is not stored after the expired ones were dropped")
	}
}

func TestBlobURLs_KeepsTheExpiredAddressesOfABatchBelowTheLimit(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)
	urls, vault := newBlobURLs(), []byte{1}
	urls.keepURLs(vault, newDownloadRange(0, 1, now.Add(time.Minute).Unix()), now)

	urls.keepURLs(vault, newDownloadRange(1, 1, 0), now.Add(time.Hour))

	if len(urls.urls) != 2 {
		t.Errorf("stored addresses = %d, want 2: an expired one is dropped only past the limit", len(urls.urls))
	}
}
