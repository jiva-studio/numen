package synctest_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
)

func newBackend(t *testing.T) (*synctest.Server, *atomic.Int32) {
	t.Helper()
	var ran atomic.Int32
	backend := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ran.Add(1)
		if _, err := io.WriteString(w, "answer to "+r.URL.Path); err != nil {
			t.Error(err)
		}
	})
	return synctest.NewProxy(t, backend), &ran
}

func TestProxy_CountsTheCallsOfEachPath(t *testing.T) {
	server, _ := newBackend(t)

	getStatus(t, server.URL+"/a")
	getStatus(t, server.URL+"/a")
	getStatus(t, server.URL+"/b")

	if server.CountCalls("/a") != 2 || server.CountCalls("/b") != 1 || server.CountRequests() != 3 {
		t.Errorf("calls of /a = %d, of /b = %d, requests = %d; want 2, 1 and 3", server.CountCalls("/a"), server.CountCalls("/b"), server.CountRequests())
	}
}

func TestProxy_AnswersWithoutTheBackendWhileItIsDown(t *testing.T) {
	server, ran := newBackend(t)
	server.SetDown(true)

	status := getStatus(t, server.URL+"/a")

	if status != http.StatusServiceUnavailable || ran.Load() != 0 {
		t.Errorf("status = %d, backend runs = %d; want 503 and no run", status, ran.Load())
	}
}

func TestProxy_RunsTheBackendBeforeItLosesTheResponse(t *testing.T) {
	server, ran := newBackend(t)
	server.LoseNextResponse("/a")

	status := getStatus(t, server.URL+"/a")

	if status != http.StatusServiceUnavailable || ran.Load() != 1 {
		t.Errorf("status = %d, backend runs = %d; want 503 after one run", status, ran.Load())
	}
}

func TestProxy_RunsTheHookOnceAfterTheBackendAnswered(t *testing.T) {
	server, ran := newBackend(t)
	var seen []int32
	server.RunAfterNext("/a", func() { seen = append(seen, ran.Load()) })

	getStatus(t, server.URL+"/a")
	getStatus(t, server.URL+"/a")

	if len(seen) != 1 || seen[0] != 1 {
		t.Errorf("backend runs at each hook = %v, want one hook after the first run", seen)
	}
}

func TestProxy_SendsTheRequestForThePublicAddressToItself(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusAccepted) }))
	t.Cleanup(backend.Close)
	server := synctest.NewRealServer(t, &synctest.Stack{URL: backend.URL, PaymentURL: "", BucketURL: "", Roots: nil})

	computer := synctest.NewPendingComputer(t, server, synctest.NewClock(synctest.GetStart()), "Test", synctest.NewWords(t))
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

func TestRealServer_ForwardsAResponseWhileItReadsTheRequest(t *testing.T) {
	t.Run("WatchChanges", func(t *testing.T) {
		checkResponseWhileReadingRequest(t, syncv1connect.WatchServiceWatchChangesProcedure)
	})
	t.Run("GetChanges", func(t *testing.T) {
		checkResponseWhileReadingRequest(t, syncv1connect.RevisionServiceGetChangesProcedure)
	})
}

func checkResponseWhileReadingRequest(t *testing.T, path string) {
	t.Helper()
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		response := http.NewResponseController(w)
		if err := response.EnableFullDuplex(); err != nil {
			t.Error(err)
			return
		}
		var firstByte [1]byte
		if _, err := io.ReadFull(r.Body, firstByte[:]); err != nil {
			t.Error(err)
			return
		}
		w.WriteHeader(http.StatusOK)
		if err := response.Flush(); err != nil {
			t.Error(err)
			return
		}
		if _, err := io.Copy(w, r.Body); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(backend.Close)
	server := synctest.NewRealServer(t, &synctest.Stack{URL: backend.URL, PaymentURL: "", BucketURL: "", Roots: nil})
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	request, writer := io.Pipe()
	stop := context.AfterFunc(ctx, func() {
		if err := writer.CloseWithError(ctx.Err()); err != nil {
			t.Error(err)
		}
	})
	defer stop()
	defer func() {
		if err := writer.Close(); err != nil {
			t.Error(err)
		}
	}()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+path, request)
	if err != nil {
		t.Fatal(err)
	}
	wroteFirst := make(chan error, 1)
	go func() {
		_, err := io.WriteString(writer, "a")
		wroteFirst <- err
	}()

	res, err := server.NewHTTP().Do(req)

	if err != nil {
		t.Fatalf("open the response: %v", err)
	}
	defer func() {
		if err := res.Body.Close(); err != nil {
			t.Error(err)
		}
	}()
	if err := <-wroteFirst; err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("response status = %d, want 200", res.StatusCode)
	}
	if _, err := io.WriteString(writer, "b"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(res.Body)
	if err != nil || string(got) != "b" {
		t.Errorf("response body = %q, %v, want the rest of the forwarded request", got, err)
	}
}
