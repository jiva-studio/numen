package cloud

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncclient "github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/wiretest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
)

type unitClock struct {
	mu    sync.Mutex
	now   time.Time
	waits []time.Duration
}

func (c *unitClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *unitClock) Wait(ctx context.Context, d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	c.waits = append(c.waits, d)
	return ctx.Err()
}

func (c *unitClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type unitJitter struct{}

func (unitJitter) Pick(limit time.Duration) time.Duration { return limit }

type blobStub struct {
	t               *testing.T
	onReserveBlobs  func(w http.ResponseWriter, req *syncv1.ReserveBlobsRequest)
	onReserveMulti  func(w http.ResponseWriter, req *syncv1.ReserveMultipartBlobRequest)
	onListParts     func(w http.ResponseWriter, req *syncv1.ListPartsRequest)
	onGetPartUrls   func(w http.ResponseWriter, req *syncv1.GetPartUrlsRequest)
	onCompleteMulti func(w http.ResponseWriter, req *syncv1.CompleteMultipartBlobRequest)
	onAbortMulti    func(w http.ResponseWriter, req *syncv1.AbortMultipartBlobRequest)
	onGetBlobUrls   func(w http.ResponseWriter, req *syncv1.GetBlobUrlsRequest)
	onStorage       func(w http.ResponseWriter, r *http.Request)
}

func (s *blobStub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/storage/") {
		if s.onStorage != nil {
			s.onStorage(w, r)
			return
		}
		w.WriteHeader(http.StatusOK)
		return
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		s.t.Errorf("read request body: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	switch r.URL.Path {
	case syncv1connect.BlobServiceReserveBlobsProcedure:
		var req syncv1.ReserveBlobsRequest
		if err := wiretest.DecodeMessage(raw, &req); err != nil {
			s.t.Errorf("decode ReserveBlobsRequest: %v", err)
		}
		s.onReserveBlobs(w, &req)
	case syncv1connect.BlobServiceReserveMultipartBlobProcedure:
		var req syncv1.ReserveMultipartBlobRequest
		if err := wiretest.DecodeMessage(raw, &req); err != nil {
			s.t.Errorf("decode ReserveMultipartBlobRequest: %v", err)
		}
		s.onReserveMulti(w, &req)
	case syncv1connect.BlobServiceListPartsProcedure:
		var req syncv1.ListPartsRequest
		if err := wiretest.DecodeMessage(raw, &req); err != nil {
			s.t.Errorf("decode ListPartsRequest: %v", err)
		}
		s.onListParts(w, &req)
	case syncv1connect.BlobServiceGetPartUrlsProcedure:
		var req syncv1.GetPartUrlsRequest
		if err := wiretest.DecodeMessage(raw, &req); err != nil {
			s.t.Errorf("decode GetPartUrlsRequest: %v", err)
		}
		s.onGetPartUrls(w, &req)
	case syncv1connect.BlobServiceCompleteMultipartBlobProcedure:
		var req syncv1.CompleteMultipartBlobRequest
		if err := wiretest.DecodeMessage(raw, &req); err != nil {
			s.t.Errorf("decode CompleteMultipartBlobRequest: %v", err)
		}
		s.onCompleteMulti(w, &req)
	case syncv1connect.BlobServiceAbortMultipartBlobProcedure:
		var req syncv1.AbortMultipartBlobRequest
		if err := wiretest.DecodeMessage(raw, &req); err != nil {
			s.t.Errorf("decode AbortMultipartBlobRequest: %v", err)
		}
		s.onAbortMulti(w, &req)
	case syncv1connect.BlobServiceGetBlobUrlsProcedure:
		var req syncv1.GetBlobUrlsRequest
		if err := wiretest.DecodeMessage(raw, &req); err != nil {
			s.t.Errorf("decode GetBlobUrlsRequest: %v", err)
		}
		s.onGetBlobUrls(w, &req)
	default:
		s.t.Errorf("unexpected path %q", r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}
}

func writeProtoBytes(t *testing.T, w http.ResponseWriter, raw []byte, err error) {
	t.Helper()
	if err != nil {
		t.Errorf("encode proto response: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/proto")
	w.WriteHeader(http.StatusOK)
	if _, writeErr := w.Write(raw); writeErr != nil {
		t.Errorf("write proto response: %v", writeErr)
	}
}

type connectErrorDetail struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

type connectErrorBody struct {
	Code    string               `json:"code"`
	Message string               `json:"message"`
	Details []connectErrorDetail `json:"details,omitempty"`
}

func writeConnectError(t *testing.T, w http.ResponseWriter, status int, code, message string, details ...connectErrorDetail) {
	t.Helper()
	raw, err := json.Marshal(connectErrorBody{Code: code, Message: message, Details: details})
	if err != nil {
		t.Errorf("marshal connect error: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if _, writeErr := w.Write(raw); writeErr != nil {
		t.Errorf("write connect error: %v", writeErr)
	}
}

// uploaderRig is an uploader over a stub of the storage: the blob API, the uploader, the blobs, the clock and the
// address of the stub.
type uploaderRig struct {
	api      *BlobAPI
	uploader *Uploader
	blobs    *Blobs
	clock    *unitClock
	url      string
}

func newUploaderTestRig(t *testing.T, stub *blobStub, refresh func(context.Context) error) uploaderRig {
	t.Helper()
	stub.t = t
	srv := httptest.NewServer(stub)
	t.Cleanup(srv.Close)
	clock := &unitClock{now: time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)}
	if refresh == nil {
		refresh = func(context.Context) error { return nil }
	}
	c := NewBlobAPI(Config{
		Address: srv.URL,
		HTTP:    srv.Client(),
		Storage: srv.Client(),
		Token:   func() string { return "session-token" },
		Refresh: func(ctx context.Context, _ string) error { return refresh(ctx) },
		Clock:   clock,
		Jitter:  unitJitter{},
		Now:     clock.Now,
	})
	return uploaderRig{api: c, uploader: NewUploader(c, clock.Now), blobs: NewBlobs(c), clock: clock, url: srv.URL}
}

func TestUploader_StartSingleBlobBoundaryAndErrors(t *testing.T) {
	t.Parallel()
	vault := []byte{1, 2, 3, 4}
	blobID := []byte{9, 8, 7, 6}
	expiry := time.Date(2026, 1, 10, 13, 0, 0, 0, time.UTC)

	var gotVault []byte
	var gotSizes []uint64
	stub := &blobStub{
		onReserveBlobs: func(w http.ResponseWriter, req *syncv1.ReserveBlobsRequest) {
			gotVault = slices.Clone(req.GetVaultId())
			gotSizes = slices.Clone(req.GetSizes())
			raw, err := wiretest.EncodeMessage(&syncv1.ReserveBlobsResponse{
				Uploads: []*syncv1.BlobUpload{{
					BlobId:    blobID,
					Url:       "http://127.0.0.1/storage/single",
					ExpiresAt: expiry.Unix(),
					Size:      uint64(syncprotocol.MaxBlobSize),
				}},
			})
			writeProtoBytes(t, w, raw, err)
		},
	}
	uploader := newUploaderTestRig(t, stub, nil).uploader

	up, err := uploader.Start(t.Context(), vault, syncprotocol.MaxBlobSize)
	if err != nil {
		t.Fatalf("Start at MaxBlobSize: %v", err)
	}
	if !bytes.Equal(gotVault, vault) || !slices.Equal(gotSizes, []uint64{uint64(syncprotocol.MaxBlobSize)}) {
		t.Fatalf("ReserveBlobs request = (%x, %v), want (%x, [%d])", gotVault, gotSizes, vault, syncprotocol.MaxBlobSize)
	}
	if !bytes.Equal(up.Vault, vault) || !bytes.Equal(up.Blob, blobID) || up.URL != "http://127.0.0.1/storage/single" ||
		!up.ExpiresAt.Equal(expiry) || up.PartSize != syncprotocol.MaxBlobSize || up.PartCount != 1 || up.Done != nil {
		t.Errorf("Start upload = %+v, want exact single-blob fields", up)
	}

	// Zero reservations returned.
	stub.onReserveBlobs = func(w http.ResponseWriter, _ *syncv1.ReserveBlobsRequest) {
		raw, err := wiretest.EncodeMessage(&syncv1.ReserveBlobsResponse{Uploads: nil})
		writeProtoBytes(t, w, raw, err)
	}
	if _, err := uploader.Start(t.Context(), vault, 100); err == nil {
		t.Error("Start with 0 reservations returned nil, want error")
	}

	// Two reservations returned.
	stub.onReserveBlobs = func(w http.ResponseWriter, _ *syncv1.ReserveBlobsRequest) {
		raw, err := wiretest.EncodeMessage(&syncv1.ReserveBlobsResponse{
			Uploads: []*syncv1.BlobUpload{{BlobId: []byte{1}}, {BlobId: []byte{2}}},
		})
		writeProtoBytes(t, w, raw, err)
	}
	if _, err := uploader.Start(t.Context(), vault, 100); err == nil {
		t.Error("Start with 2 reservations returned nil, want error")
	}

	// Server error propagated.
	stub.onReserveBlobs = func(w http.ResponseWriter, _ *syncv1.ReserveBlobsRequest) {
		writeConnectError(t, w, http.StatusInternalServerError, "internal", "boom")
	}
	if _, err := uploader.Start(t.Context(), vault, 100); err == nil {
		t.Error("Start with server error returned nil, want error")
	}
}

func TestUploader_StartMultipartAboveMaxBlobSize(t *testing.T) {
	t.Parallel()
	vault := []byte{11, 22, 33, 44}
	blobID := []byte{55, 66, 77, 88}
	storedSize := int64(syncprotocol.MaxBlobSize) + 1
	wantPartSize := checkedint.ClampInt64ToUint64(syncprotocol.GetPartSize(storedSize))

	var attempts int
	var refreshed int
	var gotReq *syncv1.ReserveMultipartBlobRequest
	stub := &blobStub{
		onReserveMulti: func(w http.ResponseWriter, req *syncv1.ReserveMultipartBlobRequest) {
			attempts++
			if attempts == 1 {
				writeConnectError(t, w, http.StatusUnauthorized, "unauthenticated", "expired")
				return
			}
			gotReq = req
			raw, err := wiretest.EncodeMessage(&syncv1.ReserveMultipartBlobResponse{
				BlobId:    blobID,
				PartSize:  wantPartSize,
				PartCount: 14,
				ExpiresAt: 1700000000,
			})
			writeProtoBytes(t, w, raw, err)
		},
	}
	uploader := newUploaderTestRig(t, stub, func(context.Context) error {
		refreshed++
		return nil
	}).uploader

	up, err := uploader.Start(t.Context(), vault, storedSize)
	if err != nil {
		t.Fatalf("Start multipart: %v", err)
	}
	if refreshed != 1 || attempts != 2 {
		t.Errorf("refreshed = %d, attempts = %d, want 1 and 2", refreshed, attempts)
	}
	if !bytes.Equal(gotReq.GetVaultId(), vault) || gotReq.GetSize() != uint64(storedSize) || gotReq.GetPartSize() != wantPartSize {
		t.Errorf("ReserveMultipartBlob request = (%x, %d, %d), want (%x, %d, %d)",
			gotReq.GetVaultId(), gotReq.GetSize(), gotReq.GetPartSize(), vault, storedSize, wantPartSize)
	}
	if !bytes.Equal(up.Vault, vault) || up.URL != "" || !up.ExpiresAt.IsZero() || !bytes.Equal(up.Blob, blobID) ||
		up.PartSize != checkedint.ClampUint64ToInt64(wantPartSize) || up.PartCount != 14 || up.Done != nil {
		t.Errorf("multipart upload = %+v, want expected fields", up)
	}

	stub.onReserveMulti = func(w http.ResponseWriter, _ *syncv1.ReserveMultipartBlobRequest) {
		writeConnectError(t, w, http.StatusInternalServerError, "internal", "failed")
	}
	if _, err := uploader.Start(t.Context(), vault, storedSize); err == nil {
		t.Error("Start multipart error returned nil, want error")
	}
}

func TestUploader_ResumeListsPartsAndMapsNotFound(t *testing.T) {
	t.Parallel()
	vault := []byte{1, 2}
	blob := []byte{3, 4}

	var gotVault, gotBlob []byte
	stub := &blobStub{
		onListParts: func(w http.ResponseWriter, req *syncv1.ListPartsRequest) {
			gotVault = slices.Clone(req.GetVaultId())
			gotBlob = slices.Clone(req.GetBlobId())
			raw, err := wiretest.EncodeMessage(&syncv1.ListPartsResponse{
				Parts: []*syncv1.PartInfo{
					{PartNumber: 1, Size: 100},
					{PartNumber: 3, Size: 100},
					{PartNumber: 5, Size: 50},
				},
			})
			writeProtoBytes(t, w, raw, err)
		},
	}
	uploader := newUploaderTestRig(t, stub, nil).uploader

	up, err := uploader.Resume(t.Context(), vault, blob)
	if err != nil {
		t.Fatalf("Resume: %v", err)
	}
	if !bytes.Equal(gotVault, vault) || !bytes.Equal(gotBlob, blob) {
		t.Errorf("ListParts request = (%x, %x), want (%x, %x)", gotVault, gotBlob, vault, blob)
	}
	if !bytes.Equal(up.Vault, vault) || !bytes.Equal(up.Blob, blob) || up.URL != "" || !up.ExpiresAt.IsZero() ||
		up.PartSize != 0 || up.PartCount != 0 || !slices.Equal(up.Done, []int{1, 3, 5}) {
		t.Errorf("Resume upload = %+v, want Done=[1 3 5] and zeroed metadata", up)
	}

	// Empty parts list.
	stub.onListParts = func(w http.ResponseWriter, _ *syncv1.ListPartsRequest) {
		raw, err := wiretest.EncodeMessage(&syncv1.ListPartsResponse{Parts: nil})
		writeProtoBytes(t, w, raw, err)
	}
	up, err = uploader.Resume(t.Context(), vault, blob)
	if err != nil {
		t.Fatalf("Resume empty: %v", err)
	}
	if len(up.Done) != 0 {
		t.Errorf("Resume empty Done = %v, want empty", up.Done)
	}

	// NotFound maps to transfer.ErrUploadGone.
	stub.onListParts = func(w http.ResponseWriter, _ *syncv1.ListPartsRequest) {
		writeConnectError(t, w, http.StatusNotFound, "not_found", "missing")
	}
	if _, err := uploader.Resume(t.Context(), vault, blob); !errors.Is(err, transfer.ErrUploadGone) {
		t.Errorf("Resume not_found err = %v, want ErrUploadGone", err)
	}

	// Other server errors are not mapped to ErrUploadGone.
	stub.onListParts = func(w http.ResponseWriter, _ *syncv1.ListPartsRequest) {
		writeConnectError(t, w, http.StatusInternalServerError, "internal", "boom")
	}
	if _, err := uploader.Resume(t.Context(), vault, blob); err == nil || errors.Is(err, transfer.ErrUploadGone) {
		t.Errorf("Resume internal err = %v, want non-ErrUploadGone error", err)
	}
}

func TestUploader_SendPartSingleRequestAndMultipartCache(t *testing.T) {
	t.Parallel()
	vault := []byte{10, 20}
	blobA := []byte{0xaa, 0xbb}
	blobB := []byte{0xcc, 0xdd}

	var mu sync.Mutex
	var getPartCalls int
	var lastBodies [][]byte
	var storageStatuses []int
	var baseURL string

	stub := &blobStub{
		onStorage: func(w http.ResponseWriter, r *http.Request) {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read storage body: %v", err)
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			mu.Lock()
			lastBodies = append(lastBodies, body)
			status := http.StatusOK
			if len(storageStatuses) > 0 {
				status, storageStatuses = storageStatuses[0], storageStatuses[1:]
			}
			mu.Unlock()
			w.WriteHeader(status)
		},
	}
	rig := newUploaderTestRig(t, stub, nil)
	uploader, clock, srvURL := rig.uploader, rig.clock, rig.url
	baseURL = srvURL

	// Single-request upload uses up.URL directly, retries transient 503, fails on 400.
	single := transfer.Upload{
		Vault:     vault,
		URL:       baseURL + "/storage/single",
		ExpiresAt: clock.Now().Add(time.Hour),
		Blob:      blobA,
		PartSize:  5,
		PartCount: 1,
	}
	storageStatuses = []int{http.StatusServiceUnavailable, http.StatusOK}
	if err := uploader.PutPart(t.Context(), single, 1, []byte("hello")); err != nil {
		t.Fatalf("PutPart single retry: %v", err)
	}
	if len(lastBodies) != 2 || !bytes.Equal(lastBodies[1], []byte("hello")) {
		t.Fatalf("single bodies = %q, want 2 attempts with 'hello'", lastBodies)
	}
	storageStatuses = []int{http.StatusBadRequest}
	err := uploader.PutPart(t.Context(), single, 1, []byte("bad"))
	if storageErr, isStorage := errors.AsType[transfer.StorageError](err); !isStorage || storageErr.Status != http.StatusBadRequest {
		t.Fatalf("PutPart single 400 err = %v, want StorageError 400", err)
	}

	// Multipart upload: fetches part URLs, reuses fresh cache, refetches after expiry, isolates blobs.
	stub.onGetPartUrls = func(w http.ResponseWriter, req *syncv1.GetPartUrlsRequest) {
		mu.Lock()
		getPartCalls++
		mu.Unlock()
		exp := clock.Now().Add(time.Hour).Unix()
		uploads := make([]*syncv1.PartUpload, 0, len(req.GetPartNumbers()))
		for _, num := range req.GetPartNumbers() {
			uploads = append(uploads, &syncv1.PartUpload{
				PartNumber: num,
				Url:        baseURL + "/storage/part",
				ExpiresAt:  exp,
				Size:       4,
			})
		}
		raw, encodeErr := wiretest.EncodeMessage(&syncv1.GetPartUrlsResponse{Uploads: uploads})
		writeProtoBytes(t, w, raw, encodeErr)
	}

	multiA := transfer.Upload{Vault: vault, Blob: blobA, PartSize: 4, PartCount: 3}
	multiB := transfer.Upload{Vault: vault, Blob: blobB, PartSize: 4, PartCount: 2}

	// Part 1 fetches [1,2,3]; part 2 reuses cached URL (no new GetPartUrls call).
	if err := uploader.PutPart(t.Context(), multiA, 1, []byte("aaa1")); err != nil {
		t.Fatalf("PutPart multiA part 1: %v", err)
	}
	if err := uploader.PutPart(t.Context(), multiA, 2, []byte("aaa2")); err != nil {
		t.Fatalf("PutPart multiA part 2: %v", err)
	}
	if getPartCalls != 1 {
		t.Errorf("GetPartUrls calls after cached part 2 = %d, want 1", getPartCalls)
	}

	// Different blob must not reuse blobA's cached part 1 URL.
	if err := uploader.PutPart(t.Context(), multiB, 1, []byte("bbb1")); err != nil {
		t.Fatalf("PutPart multiB part 1: %v", err)
	}
	if getPartCalls != 2 {
		t.Errorf("GetPartUrls calls after blobB part 1 = %d, want 2", getPartCalls)
	}

	// Advance clock to expiry - URLMargin: cached URL is no longer usable, must refetch.
	clock.advance(time.Hour - transfer.URLMargin)
	if err := uploader.PutPart(t.Context(), multiA, 3, []byte("aaa3")); err != nil {
		t.Fatalf("PutPart multiA part 3 after expiry: %v", err)
	}
	if getPartCalls != 3 {
		t.Errorf("GetPartUrls calls after expiry = %d, want 3", getPartCalls)
	}

	// Multipart transient 503 retry succeeds when URL is still usable.
	storageStatuses = []int{http.StatusServiceUnavailable, http.StatusOK}
	if err := uploader.PutPart(t.Context(), multiA, 3, []byte("aaa3")); err != nil {
		t.Fatalf("PutPart multipart transient retry: %v", err)
	}

	// Multipart non-transient 400 returns classified StorageError without retrying.
	storageStatuses = []int{http.StatusBadRequest}
	err = uploader.PutPart(t.Context(), multiA, 3, []byte("aaa3"))
	if storageErr, isStorage := errors.AsType[transfer.StorageError](err); !isStorage || storageErr.Status != http.StatusBadRequest {
		t.Errorf("PutPart multipart 400 err = %v, want StorageError 400", err)
	}
}

func TestUploader_PartURLBatchingAndValidation(t *testing.T) {
	t.Parallel()
	vault := []byte{1}
	blob := []byte{2}

	var requested [][]uint32
	var srvURL string
	stub := &blobStub{
		onGetPartUrls: func(w http.ResponseWriter, req *syncv1.GetPartUrlsRequest) {
			requested = append(requested, slices.Clone(req.GetPartNumbers()))
			uploads := make([]*syncv1.PartUpload, 0, len(req.GetPartNumbers()))
			for _, num := range req.GetPartNumbers() {
				uploads = append(uploads, &syncv1.PartUpload{PartNumber: num, Url: srvURL + "/storage/p", ExpiresAt: 0})
			}
			raw, err := wiretest.EncodeMessage(&syncv1.GetPartUrlsResponse{Uploads: uploads})
			writeProtoBytes(t, w, raw, err)
		},
	}
	rig := newUploaderTestRig(t, stub, nil)
	uploader, baseURL := rig.uploader, rig.url
	srvURL = baseURL

	// Invalid part numbers must fail before calling server.
	large := transfer.Upload{Vault: vault, Blob: blob, PartSize: 4, PartCount: 120}
	if err := uploader.PutPart(t.Context(), large, 0, []byte("x")); err == nil {
		t.Error("PutPart(number=0) returned nil, want error")
	}
	if err := uploader.PutPart(t.Context(), large, -1, []byte("x")); err == nil {
		t.Error("PutPart(number=-1) returned nil, want error")
	}
	overflow := transfer.Upload{Vault: vault, Blob: blob, PartSize: 4, PartCount: math.MaxUint32}
	if err := uploader.PutPart(t.Context(), overflow, math.MaxUint32, []byte("x")); err == nil {
		t.Error("PutPart(number=MaxUint32) returned nil, want error")
	}
	if len(requested) != 0 {
		t.Fatalf("GetPartUrls called %d times for invalid part numbers, want 0", len(requested))
	}

	// Batch of 50 from part 1 of 120.
	if err := uploader.PutPart(t.Context(), large, 1, []byte("x")); err != nil {
		t.Fatalf("PutPart(1 of 120): %v", err)
	}
	if len(requested) != 1 || len(requested[0]) != partURLBatch || requested[0][0] != 1 || requested[0][partURLBatch-1] != partURLBatch {
		t.Fatalf("first batch = %v, want 1..%d", requested, partURLBatch)
	}

	// Tail batch from part 100 of 120 -> 21 numbers (100..120).
	if err := uploader.PutPart(t.Context(), large, 100, []byte("x")); err != nil {
		t.Fatalf("PutPart(100 of 120): %v", err)
	}
	if len(requested) != 2 || len(requested[1]) != 21 || requested[1][0] != 100 || requested[1][20] != 120 {
		t.Fatalf("tail batch = %v, want 100..120", requested[1])
	}

	// Server error from GetPartUrls.
	stub.onGetPartUrls = func(w http.ResponseWriter, _ *syncv1.GetPartUrlsRequest) {
		writeConnectError(t, w, http.StatusInternalServerError, "internal", "fail")
	}
	if err := uploader.PutPart(t.Context(), large, 60, []byte("x")); err == nil {
		t.Error("PutPart when GetPartUrls fails returned nil, want error")
	}

	// Server omits requested part number from response.
	stub.onGetPartUrls = func(w http.ResponseWriter, _ *syncv1.GetPartUrlsRequest) {
		raw, err := wiretest.EncodeMessage(&syncv1.GetPartUrlsResponse{
			Uploads: []*syncv1.PartUpload{{PartNumber: 99, Url: srvURL + "/storage/p"}},
		})
		writeProtoBytes(t, w, raw, err)
	}
	if err := uploader.PutPart(t.Context(), large, 61, []byte("x")); err == nil {
		t.Error("PutPart when server omits part URL returned nil, want error")
	}
}

func TestUploader_FinishAndAbortEvictOnlyTargetBlob(t *testing.T) {
	t.Parallel()
	vault := []byte{1, 2}
	blobA := []byte{0x01, 0x02}
	blobB := []byte{0x03, 0x04}

	var completeCalls, abortCalls, getPartCalls int
	var failComplete, failAbort bool
	var srvURL string

	stub := &blobStub{
		onGetPartUrls: func(w http.ResponseWriter, req *syncv1.GetPartUrlsRequest) {
			getPartCalls++
			uploads := make([]*syncv1.PartUpload, 0, len(req.GetPartNumbers()))
			for _, num := range req.GetPartNumbers() {
				uploads = append(uploads, &syncv1.PartUpload{PartNumber: num, Url: srvURL + "/storage/p"})
			}
			raw, err := wiretest.EncodeMessage(&syncv1.GetPartUrlsResponse{Uploads: uploads})
			writeProtoBytes(t, w, raw, err)
		},
		onCompleteMulti: func(w http.ResponseWriter, _ *syncv1.CompleteMultipartBlobRequest) {
			completeCalls++
			if failComplete {
				writeConnectError(t, w, http.StatusInternalServerError, "internal", "complete fail")
				return
			}
			raw, err := wiretest.EncodeMessage(&syncv1.CompleteMultipartBlobResponse{})
			writeProtoBytes(t, w, raw, err)
		},
		onAbortMulti: func(w http.ResponseWriter, _ *syncv1.AbortMultipartBlobRequest) {
			abortCalls++
			if failAbort {
				writeConnectError(t, w, http.StatusInternalServerError, "internal", "abort fail")
				return
			}
			raw, err := wiretest.EncodeMessage(&syncv1.AbortMultipartBlobResponse{})
			writeProtoBytes(t, w, raw, err)
		},
	}
	rig := newUploaderTestRig(t, stub, nil)
	uploader, baseURL := rig.uploader, rig.url
	srvURL = baseURL

	// Single-request uploads are no-ops for Finish and Abort.
	single := transfer.Upload{Vault: vault, URL: srvURL + "/storage/single", Blob: blobA}
	if err := uploader.Finish(t.Context(), single); err != nil {
		t.Fatalf("Finish single: %v", err)
	}
	if err := uploader.Abort(t.Context(), single); err != nil {
		t.Fatalf("Abort single: %v", err)
	}
	if completeCalls != 0 || abortCalls != 0 {
		t.Fatalf("single Finish/Abort made RPCs: complete=%d abort=%d", completeCalls, abortCalls)
	}

	// Populate cache for blobA and blobB.
	upA := transfer.Upload{Vault: vault, Blob: blobA, PartSize: 4, PartCount: 2}
	upB := transfer.Upload{Vault: vault, Blob: blobB, PartSize: 4, PartCount: 2}
	if err := uploader.PutPart(t.Context(), upA, 1, []byte("a")); err != nil {
		t.Fatal(err)
	}
	if err := uploader.PutPart(t.Context(), upB, 1, []byte("b")); err != nil {
		t.Fatal(err)
	}
	if getPartCalls != 2 {
		t.Fatalf("initial GetPartUrls calls = %d, want 2", getPartCalls)
	}

	// Finish(upA) evicts blobA only, leaving blobB cached.
	if err := uploader.Finish(t.Context(), upA); err != nil {
		t.Fatalf("Finish(upA): %v", err)
	}
	if completeCalls != 1 {
		t.Errorf("completeCalls = %d, want 1", completeCalls)
	}
	if err := uploader.PutPart(t.Context(), upB, 2, []byte("b")); err != nil {
		t.Fatal(err)
	}
	if getPartCalls != 2 {
		t.Errorf("blobB was evicted by Finish(upA): getPartCalls = %d, want 2", getPartCalls)
	}
	if err := uploader.PutPart(t.Context(), upA, 2, []byte("a")); err != nil {
		t.Fatal(err)
	}
	if getPartCalls != 3 {
		t.Errorf("blobA was not evicted by Finish(upA): getPartCalls = %d, want 3", getPartCalls)
	}

	// Failing Finish still evicts cached URLs via defer.
	failComplete = true
	if err := uploader.Finish(t.Context(), upA); err == nil {
		t.Error("failing Finish returned nil, want error")
	}
	if err := uploader.PutPart(t.Context(), upA, 1, []byte("a")); err != nil {
		t.Fatal(err)
	}
	if getPartCalls != 4 {
		t.Errorf("failing Finish did not evict blobA: getPartCalls = %d, want 4", getPartCalls)
	}

	// Abort(upB) succeeds and evicts blobB, keeping blobA.
	if err := uploader.Abort(t.Context(), upB); err != nil {
		t.Fatalf("Abort(upB): %v", err)
	}
	if abortCalls != 1 {
		t.Errorf("abortCalls = %d, want 1", abortCalls)
	}
	if err := uploader.PutPart(t.Context(), upA, 2, []byte("a")); err != nil {
		t.Fatal(err)
	}
	if getPartCalls != 4 {
		t.Errorf("blobA was evicted by Abort(upB): getPartCalls = %d, want 4", getPartCalls)
	}

	// Failing Abort still evicts cached URLs via defer.
	failAbort = true
	if err := uploader.Abort(t.Context(), upA); err == nil {
		t.Error("failing Abort returned nil, want error")
	}
	if err := uploader.PutPart(t.Context(), upA, 1, []byte("a")); err != nil {
		t.Fatal(err)
	}
	if getPartCalls != 5 {
		t.Errorf("failing Abort did not evict blobA: getPartCalls = %d, want 5", getPartCalls)
	}
}

func TestUploader_SendsAPartOfAnotherUploadWhileARequestForAddressesIsOpen(t *testing.T) {
	t.Parallel()
	entered, release := make(chan struct{}), make(chan struct{})
	var baseURL string
	rig := newUploaderTestRig(t, &blobStub{
		onGetPartUrls: func(w http.ResponseWriter, req *syncv1.GetPartUrlsRequest) {
			if req.GetBlobId()[0] == 1 {
				close(entered)
				<-release
			}
			raw, err := wiretest.EncodeMessage(&syncv1.GetPartUrlsResponse{Uploads: []*syncv1.PartUpload{{PartNumber: 1, Url: baseURL + "/storage/p", ExpiresAt: 0}}})
			writeProtoBytes(t, w, raw, err)
		},
	}, nil)
	baseURL = rig.url
	send := func(blob byte) chan error {
		sent := make(chan error, 1)
		go func() {
			sent <- rig.uploader.PutPart(t.Context(), transfer.Upload{Vault: []byte{1}, Blob: []byte{blob}, PartSize: 4, PartCount: 1}, 1, []byte("x"))
		}()
		return sent
	}
	first := send(1)
	<-entered

	select {
	case err := <-send(2):
		if err != nil {
			t.Errorf("the part of the second upload: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Error("the part of the second upload waited for the addresses of the first")
	}

	close(release)
	if err := <-first; err != nil {
		t.Errorf("the part of the first upload: %v", err)
	}
}

type failingReadCloser struct {
	data []byte
	err  error
}

func (f *failingReadCloser) Read(p []byte) (int, error) {
	n := copy(p, f.data)
	return n, f.err
}

func (f *failingReadCloser) Close() error { return nil }

func TestBlobs_GetBlobOpenBlobLocationsAndBodyError(t *testing.T) {
	t.Parallel()
	vault := []byte{7, 8}
	blob1 := []byte{0x11, 0x22}
	blob2 := []byte{0x33, 0x44}
	payload := []byte("0123456789abcdef")

	var srvURL string
	var storageStatus int
	var gotRange string

	stub := &blobStub{
		onStorage: func(w http.ResponseWriter, r *http.Request) {
			gotRange = r.Header.Get("Range")
			if storageStatus != 0 {
				w.WriteHeader(storageStatus)
				return
			}
			if gotRange == "bytes=5-" {
				w.WriteHeader(http.StatusPartialContent)
				if _, err := w.Write(payload[5:]); err != nil {
					t.Errorf("write partial body: %v", err)
				}
				return
			}
			w.WriteHeader(http.StatusOK)
			if _, err := w.Write(payload); err != nil {
				t.Errorf("write full body: %v", err)
			}
		},
	}
	rig := newUploaderTestRig(t, stub, nil)
	blobs, baseURL := rig.blobs, rig.url
	srvURL = baseURL

	// GetBlob success.
	stub.onGetBlobUrls = func(w http.ResponseWriter, req *syncv1.GetBlobUrlsRequest) {
		if !bytes.Equal(req.GetVaultId(), vault) || len(req.GetBlobIds()) != 1 || !bytes.Equal(req.GetBlobIds()[0], blob1) {
			t.Errorf("GetBlobUrls request = (%x, %x), want (%x, [%x])", req.GetVaultId(), req.GetBlobIds(), vault, blob1)
		}
		raw, err := wiretest.EncodeMessage(&syncv1.GetBlobUrlsResponse{
			Downloads: []*syncv1.BlobDownload{{BlobId: blob1, Url: srvURL + "/storage/b1", Found: true, ExpiresAt: 1700000100}},
		})
		writeProtoBytes(t, w, raw, err)
	}
	got, err := blobs.GetBlob(t.Context(), vault, blob1)
	if err != nil {
		t.Fatalf("GetBlob: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Errorf("GetBlob = %q, want %q", got, payload)
	}

	// OpenBlob from 0 (200 OK) and from 5 (206 Partial Content).
	rc, err := blobs.OpenBlob(t.Context(), vault, blob1, 0)
	if err != nil {
		t.Fatalf("OpenBlob(0): %v", err)
	}
	readAll, err := io.ReadAll(rc)
	if closeErr := rc.Close(); closeErr != nil {
		t.Errorf("close OpenBlob(0): %v", closeErr)
	}
	if err != nil || !bytes.Equal(readAll, payload) || gotRange != "bytes=0-" {
		t.Errorf("OpenBlob(0) = (%q, %v, range=%q), want (%q, nil, bytes=0-)", readAll, err, gotRange, payload)
	}

	rc, err = blobs.OpenBlob(t.Context(), vault, blob1, 5)
	if err != nil {
		t.Fatalf("OpenBlob(5): %v", err)
	}
	readSlice, err := io.ReadAll(rc)
	if closeErr := rc.Close(); closeErr != nil {
		t.Errorf("close OpenBlob(5): %v", closeErr)
	}
	if err != nil || !bytes.Equal(readSlice, payload[5:]) || gotRange != "bytes=5-" {
		t.Errorf("OpenBlob(5) = (%q, %v, range=%q), want (%q, nil, bytes=5-)", readSlice, err, gotRange, payload[5:])
	}

	// OpenBlob storage error is classified as StorageError.
	storageStatus = http.StatusNotFound
	_, err = blobs.OpenBlob(t.Context(), vault, blob1, 0)
	if storageErr, isStorage := errors.AsType[transfer.StorageError](err); !isStorage || storageErr.Status != http.StatusNotFound {
		t.Errorf("OpenBlob 404 err = %v, want StorageError 404", err)
	}
	storageStatus = 0

	// GetBlob and OpenBlob when server returns Found=false, 0 downloads, 2 downloads, or RPC error.
	stub.onGetBlobUrls = func(w http.ResponseWriter, _ *syncv1.GetBlobUrlsRequest) {
		raw, encodeErr := wiretest.EncodeMessage(&syncv1.GetBlobUrlsResponse{
			Downloads: []*syncv1.BlobDownload{{BlobId: blob1, Found: false}},
		})
		writeProtoBytes(t, w, raw, encodeErr)
	}
	if _, err := blobs.GetBlob(t.Context(), vault, blob1); !errors.Is(err, transfer.ErrBlobMissing) {
		t.Errorf("GetBlob Found=false err = %v, want ErrBlobMissing", err)
	}
	if _, err := blobs.OpenBlob(t.Context(), vault, blob1, 0); !errors.Is(err, transfer.ErrBlobMissing) {
		t.Errorf("OpenBlob Found=false err = %v, want ErrBlobMissing", err)
	}

	stub.onGetBlobUrls = func(w http.ResponseWriter, _ *syncv1.GetBlobUrlsRequest) {
		raw, encodeErr := wiretest.EncodeMessage(&syncv1.GetBlobUrlsResponse{Downloads: nil})
		writeProtoBytes(t, w, raw, encodeErr)
	}
	if _, err := blobs.GetBlob(t.Context(), vault, blob1); !errors.Is(err, transfer.ErrBlobMissing) {
		t.Errorf("GetBlob 0 downloads err = %v, want ErrBlobMissing", err)
	}

	stub.onGetBlobUrls = func(w http.ResponseWriter, _ *syncv1.GetBlobUrlsRequest) {
		raw, encodeErr := wiretest.EncodeMessage(&syncv1.GetBlobUrlsResponse{
			Downloads: []*syncv1.BlobDownload{{Found: true, Url: srvURL + "/storage/a"}, {Found: true, Url: srvURL + "/storage/b"}},
		})
		writeProtoBytes(t, w, raw, encodeErr)
	}
	if _, err := blobs.GetBlob(t.Context(), vault, blob1); !errors.Is(err, transfer.ErrBlobMissing) {
		t.Errorf("GetBlob 2 downloads err = %v, want ErrBlobMissing", err)
	}

	stub.onGetBlobUrls = func(w http.ResponseWriter, _ *syncv1.GetBlobUrlsRequest) {
		writeConnectError(t, w, http.StatusInternalServerError, "internal", "rpc fail")
	}
	if _, err := blobs.GetBlob(t.Context(), vault, blob1); err == nil || errors.Is(err, transfer.ErrBlobMissing) {
		t.Errorf("GetBlob rpc error = %v, want non-ErrBlobMissing error", err)
	}

	// GetBlobLocations success.
	stub.onGetBlobUrls = func(w http.ResponseWriter, _ *syncv1.GetBlobUrlsRequest) {
		raw, encodeErr := wiretest.EncodeMessage(&syncv1.GetBlobUrlsResponse{
			Downloads: []*syncv1.BlobDownload{
				{BlobId: blob1, Url: srvURL + "/storage/b1", Found: true, ExpiresAt: 1700000100},
				{BlobId: blob2, Url: "", Found: false, ExpiresAt: 0},
			},
		})
		writeProtoBytes(t, w, raw, encodeErr)
	}
	locs, err := blobs.GetBlobLocations(t.Context(), vault, [][]byte{blob1, blob2})
	if err != nil {
		t.Fatalf("GetBlobLocations: %v", err)
	}
	if len(locs) != 2 ||
		!bytes.Equal(locs[0].BlobID, blob1) || !locs[0].IsFound || locs[0].URL != srvURL+"/storage/b1" || !locs[0].ExpiresAt.Equal(time.Unix(1700000100, 0)) ||
		!bytes.Equal(locs[1].BlobID, blob2) || locs[1].IsFound || locs[1].URL != "" || !locs[1].ExpiresAt.Equal(time.Unix(0, 0)) {
		t.Errorf("GetBlobLocations = %+v, want exact mapped locations", locs)
	}

	// GetBlobLocations maps syncprotocol.BlobMissingError to transfer.LostBlobsError.
	missingDetail, err := wiretest.EncodeMessage(&syncv1.BlobMissing{BlobIds: [][]byte{blob1, blob2}})
	if err != nil {
		t.Fatalf("encode BlobMissing: %v", err)
	}
	stub.onGetBlobUrls = func(w http.ResponseWriter, _ *syncv1.GetBlobUrlsRequest) {
		writeConnectError(t, w, http.StatusNotFound, "not_found", "blobs missing", connectErrorDetail{
			Type:  "numen.sync.v1.BlobMissing",
			Value: base64.RawStdEncoding.EncodeToString(missingDetail),
		})
	}
	_, err = blobs.GetBlobLocations(t.Context(), vault, [][]byte{blob1, blob2})
	lost, isLost := errors.AsType[transfer.LostBlobsError](err)
	if !isLost || len(lost.IDs) != 2 || !bytes.Equal(lost.IDs[0], blob1) || !bytes.Equal(lost.IDs[1], blob2) || lost.Cause == nil {
		t.Errorf("GetBlobLocations missing err = %v, want LostBlobsError with both IDs", err)
	}

	// GetBlobLocations propagates non-missing errors without wrapping in LostBlobsError.
	stub.onGetBlobUrls = func(w http.ResponseWriter, _ *syncv1.GetBlobUrlsRequest) {
		writeConnectError(t, w, http.StatusInternalServerError, "internal", "boom")
	}
	_, err = blobs.GetBlobLocations(t.Context(), vault, [][]byte{blob1})
	lostErr, isLost := errors.AsType[transfer.LostBlobsError](err)
	if err == nil || isLost {
		t.Errorf("GetBlobLocations internal err = %v (lost=%v), want non-LostBlobsError", err, lostErr)
	}

	// blobBody classifies read errors and preserves bytes read.
	body := blobBody{ReadCloser: &failingReadCloser{data: []byte("abc"), err: syncclient.ErrTransferStalled}}
	buf := make([]byte, 8)
	n, readErr := body.Read(buf)
	if n != 3 || string(buf[:n]) != "abc" || !errors.Is(readErr, transfer.ErrTransferStalled) {
		t.Errorf("blobBody.Read = (%d, %q, %v), want (3, 'abc', ErrTransferStalled)", n, buf[:n], readErr)
	}
}
