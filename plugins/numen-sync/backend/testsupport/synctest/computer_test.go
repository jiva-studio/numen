package synctest_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
)

func TestProxy_SendsTheRequestForThePublicAddressToItself(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusAccepted) }))
	t.Cleanup(backend.Close)
	server := stacktest.NewRealServer(t, &stacktest.Stack{URL: backend.URL, PaymentURL: "", BucketURL: "", Roots: nil})

	computer := synctest.NewPendingComputer(t, server, stacktest.NewClock(stacktest.GetStart()), "Test", stacktest.NewWords(t))
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, backend.URL+"/a", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := computer.NewHTTP().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	if err := response.Body.Close(); err != nil {
		t.Fatal(err)
	}

	if response.StatusCode != http.StatusAccepted || server.CountCalls("/a") != 1 {
		t.Errorf("status = %d, calls counted by the proxy = %d; want 202 and 1", response.StatusCode, server.CountCalls("/a"))
	}
}
