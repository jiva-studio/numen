package client_test

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	syncclient "github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
)

func TestNewBlobHTTPClient_ClosesAConnectionThatStoodIdleForItsTimeout(t *testing.T) {
	t.Parallel()
	closed := make(chan struct{}, 1)
	storage := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { writeBody(t, w, "sealed") }))
	storage.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateClosed {
			closed <- struct{}{}
		}
	}
	storage.Start()
	t.Cleanup(storage.Close)
	const timeout = 200 * time.Millisecond

	if _, err := syncclient.GetBlob(t.Context(), syncclient.NewBlobHTTPClient("http://127.0.0.1:8080", timeout), storage.URL+"/blob"); err != nil {
		t.Fatal(err)
	}

	select {
	case <-closed:
	case <-time.After(20 * timeout):
		t.Errorf("the connection to the storage is still open %v after the transfer, want it closed after %v", 20*timeout, timeout)
	}
}
