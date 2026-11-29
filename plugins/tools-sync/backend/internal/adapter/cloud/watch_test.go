package cloud_test

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
)

type watchStreamWriter struct {
	w       http.ResponseWriter
	flusher http.Flusher
}

func (s *watchStreamWriter) send(msg *syncv1.WatchChangesResponse) error {
	payload, err := proto.Marshal(msg)
	if err != nil {
		return err
	}
	return s.writeFrame(0x00, payload)
}

func (s *watchStreamWriter) end(errJSON string) error {
	if errJSON == "" {
		return s.writeFrame(0x02, []byte("{}"))
	}
	return s.writeFrame(0x02, []byte(errJSON))
}

func (s *watchStreamWriter) writeFrame(flags byte, payload []byte) error {
	var header [5]byte
	header[0] = flags
	binary.BigEndian.PutUint32(header[1:], uint32(len(payload)))
	if _, err := s.w.Write(header[:]); err != nil {
		return err
	}
	if _, err := s.w.Write(payload); err != nil {
		return err
	}
	if s.flusher != nil {
		s.flusher.Flush()
	}
	return nil
}

func newFakeWatchCloud(t *testing.T, fn func(context.Context, *watchStreamWriter) string) *cloud.Cloud {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc(syncv1connect.WatchServiceWatchChangesProcedure, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/connect+proto")
		w.Header().Set("Connect-Protocol-Version", "1")
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)
		sw := &watchStreamWriter{w: w, flusher: flusher}
		errJSON := fn(r.Context(), sw)
		if endErr := sw.end(errJSON); endErr != nil {
			return
		}
	})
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
	c := newFakeWatchCloud(t, func(context.Context, *watchStreamWriter) string {
		return `{"error":{"code":"unavailable","message":"unavailable"}}`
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
	c := newFakeWatchCloud(t, func(_ context.Context, stream *watchStreamWriter) string {
		msgs := []*syncv1.WatchChangesResponse{
			{Event: &syncv1.WatchChangesResponse_Started{Started: &syncv1.Started{HeartbeatSeconds: 15}}},
			{},
			{Event: &syncv1.WatchChangesResponse_Hint{Hint: &syncv1.ChangeHint{VaultId: nil, Seq: 99}}},
			{Event: &syncv1.WatchChangesResponse_Heartbeat{Heartbeat: &syncv1.Heartbeat{}}},
			{Event: &syncv1.WatchChangesResponse_Hint{Hint: &syncv1.ChangeHint{VaultId: []byte{0xab}, Seq: 7}}},
		}
		for _, m := range msgs {
			if err := stream.send(m); err != nil {
				return ""
			}
		}
		return ""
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
	c := newFakeWatchCloud(t, func(_ context.Context, stream *watchStreamWriter) string {
		if err := stream.send(&syncv1.WatchChangesResponse{
			Event: &syncv1.WatchChangesResponse_Started{Started: &syncv1.Started{HeartbeatSeconds: 10}},
		}); err != nil {
			return ""
		}
		return `{"error":{"code":"internal","message":"stream broke"}}`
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
	c := newFakeWatchCloud(t, func(ctx context.Context, stream *watchStreamWriter) string {
		if err := stream.send(&syncv1.WatchChangesResponse{
			Event: &syncv1.WatchChangesResponse_Started{Started: &syncv1.Started{HeartbeatSeconds: 10}},
		}); err != nil {
			return ""
		}
		<-ctx.Done()
		return ""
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

	blockedCtx, cancelBlocked := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancelBlocked()
	ev, err = w.Receive(blockedCtx)
	if !errors.Is(err, context.DeadlineExceeded) || ev != (ports.HintEvent{}) {
		t.Fatalf("blocked Receive = (%+v, %v), want (zero, context.DeadlineExceeded)", ev, err)
	}
}

func TestWatch_ReceivePreCanceledWinsOverReadyEvent(t *testing.T) {
	sent := make(chan struct{})
	c := newFakeWatchCloud(t, func(ctx context.Context, stream *watchStreamWriter) string {
		if err := stream.send(&syncv1.WatchChangesResponse{
			Event: &syncv1.WatchChangesResponse_Started{Started: &syncv1.Started{HeartbeatSeconds: 10}},
		}); err != nil {
			return ""
		}
		if err := stream.send(&syncv1.WatchChangesResponse{
			Event: &syncv1.WatchChangesResponse_Hint{Hint: &syncv1.ChangeHint{VaultId: []byte{0x01}, Seq: 1}},
		}); err != nil {
			return ""
		}
		close(sent)
		<-ctx.Done()
		return ""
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

	<-sent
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
	c := newFakeWatchCloud(t, func(ctx context.Context, stream *watchStreamWriter) string {
		if err := stream.send(&syncv1.WatchChangesResponse{
			Event: &syncv1.WatchChangesResponse_Started{Started: &syncv1.Started{HeartbeatSeconds: 10}},
		}); err != nil {
			return ""
		}
		<-ctx.Done()
		return ""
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
