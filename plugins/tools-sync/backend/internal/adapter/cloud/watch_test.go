package cloud_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"

	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
)

type fakeWatchHandler struct {
	syncv1connect.UnimplementedWatchServiceHandler
	fn func(context.Context, *connect.ServerStream[syncv1.WatchChangesResponse]) error
}

func (h fakeWatchHandler) WatchChanges(
	ctx context.Context,
	_ *connect.Request[syncv1.WatchChangesRequest],
	stream *connect.ServerStream[syncv1.WatchChangesResponse],
) error {
	return h.fn(ctx, stream)
}

func newFakeWatchCloud(t *testing.T, fn func(context.Context, *connect.ServerStream[syncv1.WatchChangesResponse]) error) *cloud.Cloud {
	t.Helper()
	mux := http.NewServeMux()
	path, handler := syncv1connect.NewWatchServiceHandler(fakeWatchHandler{fn: fn})
	mux.Handle(path, handler)
	served := httptest.NewServer(mux)
	t.Cleanup(served.Close)
	return cloud.New(cloud.Config{
		Address: served.URL,
		HTTP:    &http.Client{},
		Stream:  &http.Client{},
		Token:   func() string { return "tok" },
		Now:     synctest.NewClock(synctest.GetStart()).Now,
	})
}

func TestWatch_ReturnsErrorWhenOpenFails(t *testing.T) {
	c := newFakeWatchCloud(t, func(context.Context, *connect.ServerStream[syncv1.WatchChangesResponse]) error {
		return connect.NewError(connect.CodeUnavailable, errors.New("unavailable"))
	})
	w, err := c.Watch(t.Context())
	if err == nil {
		if closeErr := w.Close(); closeErr != nil {
			t.Error(closeErr)
		}
		t.Fatal("expected error when Watch open fails")
	}
}

func TestWatch_ForwardsHeartbeatsAndHintsAndSkipsUnknownOrEmptyVault(t *testing.T) {
	c := newFakeWatchCloud(t, func(_ context.Context, stream *connect.ServerStream[syncv1.WatchChangesResponse]) error {
		msgs := []*syncv1.WatchChangesResponse{
			{Event: &syncv1.WatchChangesResponse_Started{Started: &syncv1.Started{HeartbeatSeconds: 15}}},
			{},
			{Event: &syncv1.WatchChangesResponse_Hint{Hint: &syncv1.ChangeHint{VaultId: nil, Seq: 99}}},
			{Event: &syncv1.WatchChangesResponse_Heartbeat{Heartbeat: &syncv1.Heartbeat{}}},
			{Event: &syncv1.WatchChangesResponse_Hint{Hint: &syncv1.ChangeHint{VaultId: []byte{0xab}, Seq: 7}}},
		}
		for _, m := range msgs {
			if err := stream.Send(m); err != nil {
				return err
			}
		}
		return nil
	})

	w, err := c.Watch(t.Context())
	if err != nil {
		t.Fatalf("Watch: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := w.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})

	if got := w.GetHeartbeat(); got != 15*time.Second {
		t.Fatalf("GetHeartbeat() = %v, want 15s", got)
	}

	ev, err := w.Receive(t.Context())
	if err != nil || ev != (ports.HintEvent{}) {
		t.Fatalf("heartbeat Receive = (%+v, %v), want (zero, nil)", ev, err)
	}

	ev, err = w.Receive(t.Context())
	if err != nil || ev.RemoteVaultID != "ab" || ev.Seq != 7 {
		t.Fatalf("hint Receive = (%+v, %v), want ({ab 7}, nil)", ev, err)
	}

	ev, err = w.Receive(t.Context())
	if !errors.Is(err, io.EOF) || ev != (ports.HintEvent{}) {
		t.Fatalf("EOF Receive = (%+v, %v), want (zero, io.EOF)", ev, err)
	}

	ev, err = w.Receive(t.Context())
	if !errors.Is(err, io.EOF) || ev != (ports.HintEvent{}) {
		t.Fatalf("post-EOF Receive = (%+v, %v), want (zero, io.EOF)", ev, err)
	}
}

func TestWatch_PropagatesStreamErrorAndEndsStream(t *testing.T) {
	c := newFakeWatchCloud(t, func(_ context.Context, stream *connect.ServerStream[syncv1.WatchChangesResponse]) error {
		if err := stream.Send(&syncv1.WatchChangesResponse{
			Event: &syncv1.WatchChangesResponse_Started{Started: &syncv1.Started{HeartbeatSeconds: 10}},
		}); err != nil {
			return err
		}
		return connect.NewError(connect.CodeInternal, errors.New("stream broke"))
	})

	w, err := c.Watch(t.Context())
	if err != nil {
		t.Fatalf("Watch: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := w.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})

	ev, err := w.Receive(t.Context())
	if err == nil || errors.Is(err, io.EOF) || ev != (ports.HintEvent{}) {
		t.Fatalf("Receive on error = (%+v, %v), want (zero, non-EOF error)", ev, err)
	}

	ev, err = w.Receive(t.Context())
	if !errors.Is(err, io.EOF) || ev != (ports.HintEvent{}) {
		t.Fatalf("Receive after error = (%+v, %v), want (zero, io.EOF)", ev, err)
	}
}

func TestWatch_ReceiveReturnsCanceledContextWhileBlockedAndBeforeSelect(t *testing.T) {
	c := newFakeWatchCloud(t, func(ctx context.Context, stream *connect.ServerStream[syncv1.WatchChangesResponse]) error {
		if err := stream.Send(&syncv1.WatchChangesResponse{
			Event: &syncv1.WatchChangesResponse_Started{Started: &syncv1.Started{HeartbeatSeconds: 10}},
		}); err != nil {
			return err
		}
		<-ctx.Done()
		return nil
	})

	w, err := c.Watch(t.Context())
	if err != nil {
		t.Fatalf("Watch: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := w.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})

	preCanceled, cancelPre := context.WithCancel(t.Context())
	cancelPre()
	ev, err := w.Receive(preCanceled)
	if !errors.Is(err, context.Canceled) || ev != (ports.HintEvent{}) {
		t.Fatalf("pre-canceled Receive = (%+v, %v), want (zero, context.Canceled)", ev, err)
	}

	blockedCtx, cancelBlocked := context.WithCancel(t.Context())
	go func() {
		time.Sleep(20 * time.Millisecond)
		cancelBlocked()
	}()
	ev, err = w.Receive(blockedCtx)
	if !errors.Is(err, context.Canceled) || ev != (ports.HintEvent{}) {
		t.Fatalf("blocked Receive = (%+v, %v), want (zero, context.Canceled)", ev, err)
	}
}

func TestWatch_ReceivePreCanceledWinsOverReadyEvent(t *testing.T) {
	c := newFakeWatchCloud(t, func(ctx context.Context, stream *connect.ServerStream[syncv1.WatchChangesResponse]) error {
		if err := stream.Send(&syncv1.WatchChangesResponse{
			Event: &syncv1.WatchChangesResponse_Started{Started: &syncv1.Started{HeartbeatSeconds: 10}},
		}); err != nil {
			return err
		}
		if err := stream.Send(&syncv1.WatchChangesResponse{
			Event: &syncv1.WatchChangesResponse_Hint{Hint: &syncv1.ChangeHint{VaultId: []byte{0x01}, Seq: 1}},
		}); err != nil {
			return err
		}
		<-ctx.Done()
		return nil
	})

	w, err := c.Watch(t.Context())
	if err != nil {
		t.Fatalf("Watch: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := w.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})

	time.Sleep(20 * time.Millisecond)
	preCanceled, cancelPre := context.WithCancel(t.Context())
	cancelPre()
	for range 20 {
		ev, err := w.Receive(preCanceled)
		if !errors.Is(err, context.Canceled) || ev != (ports.HintEvent{}) {
			t.Fatalf("pre-canceled Receive with ready event = (%+v, %v), want (zero, context.Canceled)", ev, err)
		}
	}
}

func TestWatch_CloseStopsReaderAndMakesReceiveReturnEOF(t *testing.T) {
	c := newFakeWatchCloud(t, func(ctx context.Context, stream *connect.ServerStream[syncv1.WatchChangesResponse]) error {
		if err := stream.Send(&syncv1.WatchChangesResponse{
			Event: &syncv1.WatchChangesResponse_Started{Started: &syncv1.Started{HeartbeatSeconds: 10}},
		}); err != nil {
			return err
		}
		<-ctx.Done()
		return nil
	})

	w, err := c.Watch(t.Context())
	if err != nil {
		t.Fatalf("Watch: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	ev, err := w.Receive(t.Context())
	if !errors.Is(err, io.EOF) || ev != (ports.HintEvent{}) {
		t.Fatalf("Receive after Close = (%+v, %v), want (zero, io.EOF)", ev, err)
	}
}
