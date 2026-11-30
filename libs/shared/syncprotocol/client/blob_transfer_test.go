package client_test

import (
	"bytes"
	"crypto/md5"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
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
		sum := md5.Sum(body)
		if r.Header.Get("Content-MD5") != base64.StdEncoding.EncodeToString(sum[:]) {
			http.Error(w, "missing or wrong Content-MD5", http.StatusBadRequest)
			return
		}
		kept[r.URL.Path] = body
	}))
	t.Cleanup(storage.Close)
	return storage.URL
}

func TestPutBlob_StoresTheBodyInABucketThatRequiresContentMD5(t *testing.T) {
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

func TestPutPart_StoresThePartInABucketThatRequiresContentMD5(t *testing.T) {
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
