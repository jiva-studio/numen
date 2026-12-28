package cloud_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"

	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/wiretest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
)

func newFailingWatch(t *testing.T, errJSON string) (string, *atomic.Int32) {
	t.Helper()
	var opens atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc(syncv1connect.WatchServiceWatchChangesProcedure, func(w http.ResponseWriter, _ *http.Request) {
		opens.Add(1)
		w.Header().Set("Content-Type", "application/connect+proto")
		w.WriteHeader(http.StatusOK)
		if err := (&watchStreamWriter{w: w, flusher: nil}).end(errJSON); err != nil {
			t.Error(err)
		}
	})
	served := httptest.NewServer(mux)
	t.Cleanup(served.Close)
	return served.URL, &opens
}

func TestWatch_OpensTwiceWhenTheTokenStaysTheSameAfterTheSignIn(t *testing.T) {
	address, opens := newFailingWatch(t, `{"error":{"code":"unauthenticated","message":"the session ended"}}`)
	hints := stacktest.NewCloudFor(cloud.Config{
		Address: address, SignInAddress: address, HTTP: &http.Client{}, Stream: &http.Client{}, Token: func() string { return "the same token" },
		Refresh: func(context.Context, string) error { return nil }, Now: stacktest.NewClock(stacktest.GetStart()).Now,
	})

	_, err := hints.Watch(t.Context())

	if !errors.Is(err, session.ErrUnauthenticated) {
		t.Errorf("Watch = %v, want the error for want of a session", err)
	}
	if got := opens.Load(); got != 2 {
		t.Errorf("opens = %d, want 2: the first and one after the sign-in", got)
	}
}

func TestWatch_ReturnsTheErrorOfTheOpenWithTheTokenOfASignInElsewhere(t *testing.T) {
	address, opens := newFailingWatch(t, `{"error":{"code":"unauthenticated","message":"the session ended"}}`)
	var reads atomic.Int32
	hints := stacktest.NewCloudFor(cloud.Config{
		Address: address, SignInAddress: address, HTTP: &http.Client{}, Stream: &http.Client{},
		Token:   func() string { return "token " + strconv.Itoa(int(reads.Add(1))) },
		Refresh: func(context.Context, string) error { return nil }, Now: stacktest.NewClock(stacktest.GetStart()).Now,
	})

	_, err := hints.Watch(t.Context())

	if !errors.Is(err, session.ErrUnauthenticated) {
		t.Errorf("Watch = %v, want the error read as the error for want of a session", err)
	}
	if got := opens.Load(); got != 3 {
		t.Errorf("opens = %d, want 3: the first, one after the sign-in and one with the token that replaced it", got)
	}
}

func TestWatch_DoesNotOpenAgainAfterAFailureThatIsNotARejectedSession(t *testing.T) {
	address, opens := newFailingWatch(t, `{"error":{"code":"internal","message":"the server failed"}}`)
	var reads atomic.Int32
	hints := stacktest.NewCloudFor(cloud.Config{
		Address: address, SignInAddress: address, HTTP: &http.Client{}, Stream: &http.Client{},
		Token:   func() string { return "token " + strconv.Itoa(int(reads.Add(1))) },
		Refresh: func(context.Context, string) error { return nil }, Now: stacktest.NewClock(stacktest.GetStart()).Now,
	})

	if _, err := hints.Watch(t.Context()); err == nil {
		t.Fatal("Watch of a failing server succeeded, want its failure")
	}

	if got := opens.Load(); got != 1 {
		t.Errorf("opens = %d, want 1", got)
	}
}

func TestWatch_ReadsAShareHintWithARootOfOneByte(t *testing.T) {
	hint, err := wiretest.EncodeMessage(&syncv1.WatchChangesResponse{
		Event: &syncv1.WatchChangesResponse_Share{Share: &syncv1.ShareHint{ShareRootId: []byte{0xcd}, LogVersion: 3, Seq: 4}},
	})
	if err != nil {
		t.Fatal(err)
	}
	c := newFakeWatchCloud(t, func(_ context.Context, stream *watchStreamWriter) string {
		if err := stream.send(encodeStarted(10)); err != nil {
			return ""
		}
		if err := stream.send(hint); err != nil {
			return ""
		}
		return ""
	})
	w, err := c.Watch(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := w.Close(); err != nil {
			t.Error(err)
		}
	})

	event, err := w.Receive(t.Context())

	if err != nil || event.Share == nil || event.Share.ShareRootID != "cd" || event.Share.Seq != 4 {
		t.Errorf("Receive = %+v, %v, want the hint of share cd at seq 4", event, err)
	}
}

func TestWatch_ReceiveReturnsTheEndOfItsContextAfterTheStreamEnded(t *testing.T) {
	c := newFakeWatchCloud(t, func(_ context.Context, stream *watchStreamWriter) string {
		if err := stream.send(encodeStarted(10)); err != nil {
			return ""
		}
		return ""
	})
	w, err := c.Watch(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := w.Close(); err != nil {
			t.Error(err)
		}
	})
	if _, err := w.Receive(t.Context()); !errors.Is(err, io.EOF) {
		t.Fatalf("Receive = %v, want io.EOF at the end of the stream", err)
	}
	ended, cancel := context.WithCancel(t.Context())
	cancel()

	for range 20 {
		if _, err := w.Receive(ended); !errors.Is(err, context.Canceled) {
			t.Fatalf("Receive with an ended context = %v, want context.Canceled", err)
		}
	}
}

func TestWatch_CloseEndsAnOpenStream(t *testing.T) {
	c := newFakeWatchCloud(t, func(ctx context.Context, stream *watchStreamWriter) string {
		if err := stream.send(encodeStarted(10)); err != nil {
			return ""
		}
		<-ctx.Done()
		return ""
	})
	w, err := c.Watch(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := w.Receive(t.Context()); !errors.Is(err, io.EOF) {
		t.Errorf("Receive after Close = %v, want io.EOF", err)
	}
}
