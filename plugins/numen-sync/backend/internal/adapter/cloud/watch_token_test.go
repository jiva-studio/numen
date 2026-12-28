package cloud_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
)

type rotatingTokens struct {
	mu      sync.Mutex
	current string
}

func (r *rotatingTokens) get() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.current
}

func (r *rotatingTokens) set(token string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.current = token
}

func TestWatch_SignInOfTheSessionLoopDuringTheSecondOpen_OpensWithItsToken(t *testing.T) {
	tokens := &rotatingTokens{mu: sync.Mutex{}, current: "first"}
	mux := http.NewServeMux()
	mux.HandleFunc(syncv1connect.WatchServiceWatchChangesProcedure, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/connect+proto")
		w.Header().Set("Connect-Protocol-Version", "1")
		w.WriteHeader(http.StatusOK)
		flusher, isFlusher := w.(http.Flusher)
		if !isFlusher {
			flusher = nil
		}
		stream := &watchStreamWriter{w: w, flusher: flusher}
		switch r.Header.Get("Authorization") {
		case "Bearer of the session loop":
			if err := stream.send(encodeStarted(20)); err != nil {
				t.Error(err)
			}
			<-r.Context().Done()
			return
		case "Bearer of the open":
			// The session loop signs in while this request is refused.
			tokens.set("of the session loop")
		}
		if err := stream.end(`{"error":{"code":"unauthenticated","message":"the session ended"}}`); err != nil {
			t.Error(err)
		}
	})
	served := httptest.NewServer(mux)
	t.Cleanup(served.Close)
	c := stacktest.NewCloudFor(cloud.Config{
		Address: served.URL, SignInAddress: served.URL, HTTP: &http.Client{}, Stream: &http.Client{}, Token: tokens.get,
		Refresh: func(context.Context, string) error {
			tokens.set("of the open")
			return nil
		},
		Now: stacktest.NewClock(stacktest.GetStart()).Now,
	})

	watch, err := c.Watch(t.Context())

	if err != nil {
		t.Fatalf("Watch() error = %v, want the stream opened with the token of the session loop", err)
	}
	if err := watch.Close(); err != nil {
		t.Error(err)
	}
}
