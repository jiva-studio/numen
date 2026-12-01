package client_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	syncclient "github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
)

func serveStatus(t *testing.T, status int, body string) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			t.Error(err)
		}
		w.WriteHeader(status)
		if _, err := io.WriteString(w, body); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func TestUploadBlob_ReturnsTheStatusAndTheS3CodeOfTheStorage(t *testing.T) {
	t.Parallel()
	const document = `<?xml version="1.0" encoding="UTF-8"?><Error><Code>InvalidRequest</Code><Message>Missing required header for this request: Content-MD5</Message></Error>`
	address := serveStatus(t, http.StatusBadRequest, document)

	err := syncclient.PutBlob(t.Context(), syncclient.NewBlobHTTPClient(address, time.Minute), address+"/blob", []byte("note"))

	storageError, isStorage := errors.AsType[syncclient.StorageError](err)
	if !isStorage {
		t.Fatalf("error = %v, want a StorageError", err)
	}
	if storageError.Status != http.StatusBadRequest || storageError.Code != "InvalidRequest" {
		t.Errorf("status and code = %d %q, want 400 InvalidRequest", storageError.Status, storageError.Code)
	}
	if want := "upload a blob: the storage answered 400 InvalidRequest: Missing required header for this request: Content-MD5"; err.Error() != want {
		t.Errorf("error text = %q, want %q", err.Error(), want)
	}
}

func TestUploadPart_ReturnsTheStatusOfAStorageThatSendsNoErrorDocument(t *testing.T) {
	t.Parallel()
	address := serveStatus(t, http.StatusServiceUnavailable, "busy")

	err := syncclient.PutPart(t.Context(), syncclient.NewBlobHTTPClient(address, time.Minute), address+"/part", []byte("part"))

	storageError, isStorage := errors.AsType[syncclient.StorageError](err)
	if !isStorage || storageError.Status != http.StatusServiceUnavailable || storageError.Code != "" {
		t.Fatalf("error = %#v, want a StorageError of 503 with no code", err)
	}
	if want := "upload a part: the storage answered 503"; err.Error() != want {
		t.Errorf("error text = %q, want %q", err.Error(), want)
	}
}
