package client_test

import (
	"bytes"
	"crypto/md5" //nolint:gosec // Content-MD5 is the integrity header the Object Lock bucket requires, not a security hash.
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	syncclient "github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
)

func serveLockedStorage(t *testing.T) string {
	t.Helper()
	var mu sync.Mutex
	kept := map[string][]byte{}
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Method == http.MethodGet {
			writeBody(t, w, string(kept[r.URL.Path]))
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		sum := md5.Sum(body) //nolint:gosec // Content-MD5 is the integrity header the Object Lock bucket requires, not a security hash.
		if r.Header.Get("Content-MD5") != base64.StdEncoding.EncodeToString(sum[:]) {
			http.Error(w, "missing or wrong Content-MD5", http.StatusBadRequest)
			return
		}
		kept[r.URL.Path] = body
	}))
	t.Cleanup(storage.Close)
	return storage.URL
}

func TestBlobUpload_StoresTheBodyInABucketThatRequiresContentMD5(t *testing.T) {
	t.Parallel()
	address := serveLockedStorage(t)
	blob := []byte("sealed blob")

	if err := syncclient.PutBlob(t.Context(), http.DefaultClient, address+"/blob", blob); err != nil {
		t.Fatalf("PutBlob: %v", err)
	}
	got, err := syncclient.GetBlob(t.Context(), http.DefaultClient, address+"/blob")

	if err != nil || !bytes.Equal(got, blob) {
		t.Errorf("stored %q, error = %v, want %q", got, err, blob)
	}
}

func TestPartUpload_StoresThePartInABucketThatRequiresContentMD5(t *testing.T) {
	t.Parallel()
	address := serveLockedStorage(t)
	part := []byte("sealed part")

	if err := syncclient.PutPart(t.Context(), http.DefaultClient, address+"/blob?partNumber=1", part); err != nil {
		t.Fatalf("PutPart: %v", err)
	}
	got, err := syncclient.GetBlob(t.Context(), http.DefaultClient, address+"/blob")

	if err != nil || !bytes.Equal(got, part) {
		t.Errorf("stored %q, error = %v, want %q", got, err, part)
	}
}

func TestBlobTransfers_ReportTheS3ErrorCodeAndMessageWithoutTheAddress(t *testing.T) {
	t.Parallel()
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(http.StatusBadRequest)
		writeBody(t, w, `<?xml version="1.0" encoding="UTF-8"?><Error><Code>InvalidRequest</Code>`+
			`<Message>Missing required header for this request: Content-MD5</Message><Resource>`+r.URL.String()+`</Resource></Error>`)
	}))
	t.Cleanup(storage.Close)
	address := storage.URL + "/blob?X-Amz-Signature=secret-signature"

	_, getErr := syncclient.GetBlob(t.Context(), http.DefaultClient, address)
	putErr := syncclient.PutBlob(t.Context(), http.DefaultClient, address, []byte("sealed"))
	partErr := syncclient.PutPart(t.Context(), http.DefaultClient, address, []byte("sealed"))
	_, rangeErr := syncclient.GetBlobRange(t.Context(), http.DefaultClient, address, 10)

	want := "the storage answered 400 InvalidRequest: Missing required header for this request: Content-MD5"
	for name, err := range map[string]error{"GetBlob": getErr, "PutBlob": putErr, "PutPart": partErr, "GetBlobRange": rangeErr} {
		if err == nil || !strings.HasSuffix(err.Error(), want) || strings.Contains(err.Error(), "secret-signature") {
			t.Errorf("%s: error = %v, want one that ends with %q and has no address", name, err, want)
		}
	}
}

func TestBlobUpload_ReportsOnlyTheStatusCodeWhenTheBodyHasNoS3Error(t *testing.T) {
	t.Parallel()
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	t.Cleanup(storage.Close)

	err := syncclient.PutBlob(t.Context(), http.DefaultClient, storage.URL+"/blob", []byte("sealed"))

	if err == nil || err.Error() != "upload a blob: the storage answered 403" {
		t.Errorf("error = %v, want %q", err, "upload a blob: the storage answered 403")
	}
}
