package synctest_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	syncclient "github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
)

func newBucketComputer(t *testing.T) (*synctest.Computer, string, *atomic.Int32) {
	t.Helper()
	var puts atomic.Int32
	bucket := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			t.Error(err)
		}
		puts.Add(1)
	}))
	t.Cleanup(bucket.Close)
	backend := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(backend.Close)
	server := stacktest.NewRealServer(t, &stacktest.Stack{URL: backend.URL, PaymentURL: "", BucketURL: bucket.URL, Roots: nil})
	computer := synctest.NewPendingComputer(t, server, stacktest.NewClock(stacktest.GetStart()), "Test", stacktest.NewWords(t))
	return computer, bucket.URL, &puts
}

func TestBlobEdge_RefusesAnUploadWithoutTheContentMD5OfItsBody(t *testing.T) {
	computer, bucket, puts := newBucketComputer(t)

	for name, header := range map[string]string{"without Content-MD5": "", "with the Content-MD5 of another body": "1B2M2Y8AsgTpgAmY7PhCfg=="} {
		request, err := http.NewRequestWithContext(t.Context(), http.MethodPut, bucket+"/blob", bytes.NewReader([]byte("sealed")))
		if err != nil {
			t.Fatal(err)
		}
		if header != "" {
			request.Header.Set("Content-MD5", header)
		}
		response, err := computer.NewHTTP().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		if err := response.Body.Close(); err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", name, response.StatusCode)
		}
	}
	if puts.Load() != 0 {
		t.Errorf("the bucket received %d uploads, want none", puts.Load())
	}
}

func TestBlobEdge_PassesTheUploadsOfTheClientToTheBucket(t *testing.T) {
	computer, bucket, puts := newBucketComputer(t)

	if err := syncclient.PutBlob(t.Context(), computer.NewHTTP(), bucket+"/blob", []byte("sealed")); err != nil {
		t.Errorf("PutBlob: %v", err)
	}
	if err := syncclient.PutPart(t.Context(), computer.NewHTTP(), bucket+"/blob?partNumber=1", []byte("sealed part")); err != nil {
		t.Errorf("PutPart: %v", err)
	}
	if puts.Load() != 2 {
		t.Errorf("the bucket received %d uploads, want 2", puts.Load())
	}
}
